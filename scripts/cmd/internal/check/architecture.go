// architecture.go 校验 platform.architecture：
// 仓库全量文件/目录树、条目角色与忽略模式、目录增长规则、public 访问与关系定义。
package check

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const archContractRel = "contracts/platform/architecture.yaml"

var archEntryIDRe = regexp.MustCompile(`^[^/\\\s]+$`)
var archKebabRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var archFormatRe = regexp.MustCompile(`^(\.[A-Za-z0-9][A-Za-z0-9_.-]*|[A-Za-z][A-Za-z0-9_.-]*)$`)

// archNode 是 platform.architecture.tree 的一个节点；Path 为从根拼接的 path ID。
type archNode struct {
	ID          string
	Path        string
	Description string
	Kind        string
	Fixed       bool
	Ignore      string
	Public      bool
	Role        string

	HasCanCreateFiles bool
	CanCreateFiles    bool
	FileNaming        string
	FileFormats       []string

	HasCanCreateDirs bool
	CanCreateDirs    bool
	DirNaming        string
	DirFileFormats   []string

	MaxFiles *int
	MaxDirs  *int

	Children []*archNode
	Raw      map[string]any

	// effectiveIgnored 表示自身或祖先处于 ignore=git/all 子树，按契约跳过校验与扫描。
	effectiveIgnored bool
}

type archTree struct {
	rel     string
	roots   []*archNode
	byPath  map[string]*archNode
	ordered []*archNode
}

func archJoin(parent, id string) string {
	if parent == "" {
		return id
	}
	return parent + "/" + id
}

func archStringList(v any) []string {
	out := make([]string, 0)
	if list, ok := v.([]string); ok {
		for _, s := range list {
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	for _, raw := range asList(v) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// archMatch 用仓库相对路径的 glob 匹配：逐段支持 * ? []，** 匹配零个或多个整段。
func archMatch(pattern, name string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	name = strings.TrimPrefix(filepath.ToSlash(name), "./")
	if pattern == "" || name == "" {
		return pattern == name
	}
	ps := strings.Split(pattern, "/")
	ns := strings.Split(name, "/")
	type key struct{ i, j int }
	memo := map[key]bool{}
	var walk func(i, j int) bool
	walk = func(i, j int) bool {
		if i == len(ps) {
			return j == len(ns)
		}
		k := key{i, j}
		if v, ok := memo[k]; ok {
			return v
		}
		ok := false
		if ps[i] == "**" {
			ok = walk(i+1, j) || (j < len(ns) && walk(i, j+1))
		} else if j < len(ns) {
			if matched, err := path.Match(ps[i], ns[j]); err == nil && matched {
				ok = walk(i+1, j+1)
			}
		}
		memo[k] = ok
		return ok
	}
	return walk(0, 0)
}

func archMatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if archMatch(p, name) {
			return true
		}
	}
	return false
}

// validRepoPath 拒绝绝对路径与向上逃逸。
func validRepoPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// validRepoGlob 在 validRepoPath 的基础上允许 * ? [] 与 ** 段。
func validRepoGlob(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		if part == "**" {
			continue
		}
		if _, err := path.Match(part, ""); err != nil {
			return false
		}
	}
	return true
}

func makefileHasTarget(root, target string) bool {
	b, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return false
	}
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(target) + `\s*:`)
	return re.Match(b)
}

// makefileGenTargets 收集 `gen:` recipe 通过 $(MAKE) 直接调用的目标。
func makefileGenTargets(root string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return out
	}
	callRe := regexp.MustCompile(`\$\(MAKE\)\s+([A-Za-z0-9_.-]+)`)
	inGen := false
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "gen:") {
			inGen = true
			continue
		}
		if !inGen {
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			break
		}
		for _, m := range callRe.FindAllStringSubmatch(line, -1) {
			out[m[1]] = true
		}
	}
	return out
}

func isArchPathWithin(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

func archParent(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}

// archLCA 返回两个目录路径的最近公共祖先目录（可能为空串表示仓库根）。
func archLCA(a, b string) string {
	pa := []string{}
	pb := []string{}
	if a != "" {
		pa = strings.Split(a, "/")
	}
	if b != "" {
		pb = strings.Split(b, "/")
	}
	i := 0
	for i < len(pa) && i < len(pb) && pa[i] == pb[i] {
		i++
	}
	return strings.Join(pa[:i], "/")
}

func archFormatMatches(name, format string) bool {
	if strings.HasPrefix(format, ".") {
		return strings.HasSuffix(name, format)
	}
	return name == format
}

func archFormatListMatches(name string, formats []string) bool {
	for _, f := range formats {
		if archFormatMatches(name, f) {
			return true
		}
	}
	return false
}

// loadArchNode 递归解析 tree 节点；parentPath 为空表示根节点。
func loadArchNode(raw any, parentPath string, inheritedIgnored bool) *archNode {
	m, ok := asMap(raw)
	if !ok || m == nil {
		return nil
	}
	id := stringValue(m["id"])
	n := &archNode{
		ID:          id,
		Path:        archJoin(parentPath, id),
		Description: stringValue(m["description"]),
		Kind:        stringValue(m["kind"]),
		Ignore:      stringValue(m["ignore"]),
		Role:        stringValue(m["role"]),
		Raw:         m,
	}
	n.Fixed, _ = m["fixed"].(bool)
	n.Public, _ = m["public"].(bool)
	n.effectiveIgnored = inheritedIgnored || n.Ignore == "git" || n.Ignore == "all"

	if v, ok := m["can_create_files"]; ok {
		n.HasCanCreateFiles = true
		n.CanCreateFiles, _ = v.(bool)
	}
	n.FileNaming = stringValue(m["file_naming"])
	n.FileFormats = archStringList(m["file_formats"])
	if v, ok := m["can_create_dirs"]; ok {
		n.HasCanCreateDirs = true
		n.CanCreateDirs, _ = v.(bool)
	}
	n.DirNaming = stringValue(m["dir_naming"])
	n.DirFileFormats = archStringList(m["dir_file_formats"])
	if v, ok := m["max_files"]; ok {
		if i, ok := toInt(v); ok {
			n.MaxFiles = &i
		}
	}
	if v, ok := m["max_dirs"]; ok {
		if i, ok := toInt(v); ok {
			n.MaxDirs = &i
		}
	}
	for _, childRaw := range asList(m["children"]) {
		if child := loadArchNode(childRaw, n.Path, n.effectiveIgnored); child != nil {
			n.Children = append(n.Children, child)
		}
	}
	return n
}

func (c *Checker) loadArchTreeFromDoc(doc map[string]any) *archTree {
	t := &archTree{
		rel:    archContractRel,
		byPath: map[string]*archNode{},
	}
	for _, raw := range asList(doc["tree"]) {
		if n := loadArchNode(raw, "", false); n != nil {
			t.roots = append(t.roots, n)
		}
	}
	var walk func(n *archNode)
	walk = func(n *archNode) {
		t.ordered = append(t.ordered, n)
		if _, dup := t.byPath[n.Path]; !dup {
			t.byPath[n.Path] = n
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	for _, r := range t.roots {
		walk(r)
	}
	return t
}

// loadArchitectureDoc 读取 platform.architecture 实例；不存在时返回 nil。
func (c *Checker) loadArchitectureDoc() map[string]any {
	doc, err := loadYAML(filepath.Join(c.root, archContractRel))
	if err != nil {
		return nil
	}
	return doc
}

// archManagedFilePaths 返回树中受约束的（非 ignore=git/all 子树）文件 path ID。
// 若 architecture 契约缺失，退回按常见产物目录名过滤的文件遍历，供局部单测使用。
func (c *Checker) archManagedFilePaths() []string {
	if doc := c.loadArchitectureDoc(); doc != nil {
		t := c.loadArchTreeFromDoc(doc)
		out := make([]string, 0, len(t.ordered))
		for _, n := range t.ordered {
			if n.Kind == "file" && !n.effectiveIgnored {
				out = append(out, n.Path)
			}
		}
		sort.Strings(out)
		return out
	}
	return archFallbackWalkFiles(c.root)
}

// archDependencyImportItem 是 platform.versions 覆盖校验需要的依赖项导入视图。
type archDependencyImportItem struct {
	ID       string
	Target   string
	Language string
	Imports  []string
}

// archDependencyImportItems 返回 dependencies[].imports 与目标语言，供 platform.versions 覆盖校验。
// 目标语言由 target 子树中的受管源码扩展名推导；Go 标准库包名不应进入版本矩阵。
func (c *Checker) archDependencyImportItems() []archDependencyImportItem {
	doc := c.loadArchitectureDoc()
	if doc == nil {
		return nil
	}
	t := c.loadArchTreeFromDoc(doc)
	out := make([]archDependencyImportItem, 0)
	for _, raw := range asList(doc["dependencies"]) {
		item, _ := asMap(raw)
		target := stringValue(item["target"])
		lang := ""
		if n, ok := t.byPath[target]; ok {
			var findLang func(x *archNode) string
			findLang = func(x *archNode) string {
				if x.effectiveIgnored {
					return ""
				}
				if x.Kind == "file" {
					return archLanguageForPath(x.Path)
				}
				for _, ch := range x.Children {
					if got := findLang(ch); got != "" {
						return got
					}
				}
				return ""
			}
			lang = findLang(n)
		}
		out = append(out, archDependencyImportItem{
			ID:       stringValue(item["id"]),
			Target:   target,
			Language: lang,
			Imports:  archStringList(item["imports"]),
		})
	}
	return out
}

// archFallbackWalkFiles 仅用于缺少 architecture 契约的独立单测夹具。
func archFallbackWalkFiles(root string) []string {
	out := make([]string, 0)
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "dist": true, "build": true, "coverage": true,
		"test-results": true, "playwright-report": true, ".vite": true, ".cache": true,
		".idea": true, ".playwright-mcp": true, ".ruff_cache": true,
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, e := filepath.Rel(root, p)
		if e != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		base := path.Base(rel)
		if base == ".DS_Store" || base == ".gitkeep" || strings.HasSuffix(base, ".tsbuildinfo") || strings.HasSuffix(base, ".out") {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	sort.Strings(out)
	return out
}

// checkArchitecture 是 platform.architecture 的统一入口。
func (c *Checker) checkArchitecture() {
	if c.skipCodeLayout {
		return
	}
	doc := c.loadArchitectureDoc()
	if doc == nil {
		return
	}
	t := c.loadArchTreeFromDoc(doc)
	c.checkArchTree(t)
	c.checkArchIgnore(t)
	c.checkArchGrowth(t)
	c.checkArchRelations(t, doc)
	deps := c.checkArchDependencyDefs(t, doc)
	c.checkArchImports(t, deps)
}

// checkArchTree 校验树结构、id/path 唯一性、真实文件系统存在性与完整性、role 自洽。
func (c *Checker) checkArchTree(t *archTree) {
	rel := t.rel
	parentSeen := map[string]bool{}
	var walk func(n *archNode, parentKey string)
	walk = func(n *archNode, parentKey string) {
		key := parentKey + "\x00" + n.ID
		if parentSeen[key] {
			c.rulef("architecture-tree", "%s: duplicate sibling id %q under %s", rel, n.ID, parentKey)
		}
		parentSeen[key] = true

		if n.ID == "" || !archEntryIDRe.MatchString(n.ID) || n.ID == "." || n.ID == ".." {
			c.rulef("architecture-tree", "%s: node %q has invalid id (single path segment required)", rel, n.Path)
		}
		if n.Kind != "file" && n.Kind != "dir" {
			c.rulef("architecture-tree", "%s: node %s has invalid kind %q", rel, n.Path, n.Kind)
		}
		if n.Kind == "file" && len(asList(n.Raw["children"])) > 0 {
			c.rulef("architecture-tree", "%s: file node %s must not declare children", rel, n.Path)
		}
		for _, ch := range n.Children {
			walk(ch, n.Path)
		}
	}
	for _, r := range t.roots {
		walk(r, "")
	}

	// 重复 path 检测（不同父节点但拼接相同只能因 id 含 / 或空，已被上面的 id 规则覆盖）。
	for i, n := range t.ordered {
		for _, m := range t.ordered[i+1:] {
			if n.Path == m.Path {
				c.rulef("architecture-tree", "%s: duplicate tree path %q", rel, n.Path)
			}
		}
	}

	// 真实文件系统：根目录与树完全一致。
	declaredRoots := map[string]*archNode{}
	for _, r := range t.roots {
		declaredRoots[r.ID] = r
	}
	actualRoots, err := os.ReadDir(c.root)
	if err != nil {
		c.rulef("architecture-tree", "%s: read repository root: %v", rel, err)
	} else {
		for _, item := range actualRoots {
			if _, ok := declaredRoots[item.Name()]; !ok {
				c.rulef("architecture-tree", "%s: actual root entry %q is not declared in tree", rel, item.Name())
			}
		}
	}

	var verify func(n *archNode, full string)
	verify = func(n *archNode, full string) {
		if n.effectiveIgnored {
			return
		}
		info, err := os.Stat(full)
		if err != nil {
			c.rulef("architecture-tree", "%s: declared path %s does not exist", rel, n.Path)
			return
		}
		if n.Kind == "dir" && !info.IsDir() {
			c.rulef("architecture-tree", "%s: declared %s as dir but filesystem is not a directory", rel, n.Path)
			return
		}
		if n.Kind == "file" && info.IsDir() {
			c.rulef("architecture-tree", "%s: declared %s as file but filesystem is a directory", rel, n.Path)
			return
		}
		if n.Kind != "dir" {
			return
		}
		entries, err := os.ReadDir(full)
		if err != nil {
			c.rulef("architecture-tree", "%s: read directory %s: %v", rel, n.Path, err)
			return
		}
		declared := map[string]*archNode{}
		for _, ch := range n.Children {
			declared[ch.ID] = ch
		}
		for _, entry := range entries {
			if _, ok := declared[entry.Name()]; !ok {
				p := archJoin(n.Path, entry.Name())
				c.rulef("architecture-tree", "%s: actual entry %s is not declared under %s", rel, p, n.Path)
			}
		}
		for _, ch := range n.Children {
			verify(ch, filepath.Join(full, ch.ID))
		}
	}
	if _, err := os.Stat(c.root); err == nil {
		actualRootMap := map[string]bool{}
		for _, item := range actualRoots {
			actualRootMap[item.Name()] = true
		}
		for _, r := range t.roots {
			if r.effectiveIgnored {
				continue
			}
			if !actualRootMap[r.ID] {
				c.rulef("architecture-tree", "%s: declared path %s does not exist", rel, r.Path)
				continue
			}
			verify(r, filepath.Join(c.root, r.ID))
		}
	}

	// role 与 kind/路径自洽（ignore/local 的对账在 architecture-ignore）。
	for _, n := range t.ordered {
		if n.Role == "local" || n.Ignore == "git" || n.Ignore == "all" {
			continue
		}
		switch n.Kind {
		case "dir":
			if n.Role != "directory" {
				c.rulef("architecture-tree", "%s: directory %s must have role directory, got %q", rel, n.Path, n.Role)
			}
		case "file":
			if n.Role == "directory" {
				c.rulef("architecture-tree", "%s: file %s must not have role directory", rel, n.Path)
			}
		}
		base := path.Base(n.Path)
		if (n.Role == "placeholder") != (base == ".gitkeep") {
			c.rulef("architecture-tree", "%s: placeholder role must be used exactly for .gitkeep (%s)", rel, n.Path)
		}
		if n.Role == "contract" && !strings.HasPrefix(n.Path, "contracts/") {
			c.rulef("architecture-tree", "%s: contract role is only allowed under contracts/ (%s)", rel, n.Path)
		}
	}
}

// checkArchIgnore 校验 ignore 语义与 fixed 约束，并在 git 仓库中校验 ignored 路径未被跟踪。
func (c *Checker) checkArchIgnore(t *archTree) {
	rel := t.rel
	for _, n := range t.ordered {
		ignored := n.Ignore == "git" || n.Ignore == "all"
		if n.Fixed && n.Ignore != "none" {
			c.rulef("architecture-ignore", "%s: fixed node %s must have ignore none", rel, n.Path)
		}
		if ignored && n.Role != "local" {
			c.rulef("architecture-ignore", "%s: ignored node %s (ignore=%s) must have role local", rel, n.Path, n.Ignore)
		}
		if !ignored && n.Role == "local" {
			c.rulef("architecture-ignore", "%s: role local node %s must have ignore git or all", rel, n.Path)
		}
		if n.Fixed && n.Ignore == "none" {
			if _, err := os.Stat(filepath.Join(c.root, n.Path)); err != nil {
				c.rulef("architecture-tree", "%s: fixed path %s does not exist", rel, n.Path)
			}
		}
	}
	tracked, ok := archGitTracked(c.root)
	if !ok {
		return
	}
	for _, n := range t.ordered {
		if n.Ignore != "git" && n.Ignore != "all" {
			continue
		}
		for p := range tracked {
			if isArchPathWithin(p, n.Path) {
				c.rulef("architecture-ignore", "%s: ignored node %s (ignore=%s) contains git-tracked file %s", rel, n.Path, n.Ignore, p)
				break
			}
		}
	}
}

func archGitTracked(root string) (map[string]bool, bool) {
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return nil, false
	}
	cmd := exec.Command("git", "-C", root, "ls-files", "-z")
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	set := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			set[p] = true
		}
	}
	return set, true
}

// checkArchGrowth 校验目录增长规则：创建开关、命名正则、格式白名单与数量上限。
func (c *Checker) checkArchGrowth(t *archTree) {
	rel := t.rel
	dirOnlyKeys := []string{"can_create_files", "file_naming", "file_formats", "can_create_dirs", "dir_naming", "dir_file_formats", "max_files", "max_dirs"}
	for _, n := range t.ordered {
		if n.Kind != "dir" {
			for _, k := range dirOnlyKeys {
				if _, ok := n.Raw[k]; ok {
					c.rulef("architecture-growth", "%s: file %s must not declare directory field %s", rel, n.Path, k)
				}
			}
			continue
		}
		if !n.HasCanCreateFiles {
			c.rulef("architecture-growth", "%s: directory %s must declare can_create_files", rel, n.Path)
		}
		if !n.HasCanCreateDirs {
			c.rulef("architecture-growth", "%s: directory %s must declare can_create_dirs", rel, n.Path)
		}
		_, hasFileNaming := n.Raw["file_naming"]
		_, hasFileFormats := n.Raw["file_formats"]
		_, hasDirNaming := n.Raw["dir_naming"]
		_, hasDirFormats := n.Raw["dir_file_formats"]

		if n.CanCreateFiles {
			var re *regexp.Regexp
			if n.FileNaming == "" {
				c.rulef("architecture-growth", "%s: directory %s can_create_files=true requires file_naming", rel, n.Path)
			} else if compiled, err := regexp.Compile(n.FileNaming); err != nil {
				c.rulef("architecture-growth", "%s: directory %s file_naming %q is not a valid regex: %v", rel, n.Path, n.FileNaming, err)
			} else {
				re = compiled
			}
			if len(n.FileFormats) == 0 {
				c.rulef("architecture-growth", "%s: directory %s can_create_files=true requires non-empty file_formats", rel, n.Path)
			}
			for _, f := range n.FileFormats {
				if !archFormatRe.MatchString(f) {
					c.rulef("architecture-growth", "%s: directory %s has invalid file format %q", rel, n.Path, f)
				}
			}
			for _, ch := range n.Children {
				if ch.Kind != "file" || ch.Role == "placeholder" || ch.Role == "local" {
					continue
				}
				if re != nil && !re.MatchString(ch.ID) {
					c.rulef("architecture-growth", "%s: file %s does not match parent file_naming %q", rel, ch.Path, n.FileNaming)
				}
				if len(n.FileFormats) > 0 && !archFormatListMatches(ch.ID, n.FileFormats) {
					c.rulef("architecture-growth", "%s: file %s does not match parent file_formats %v", rel, ch.Path, n.FileFormats)
				}
			}
		} else {
			if hasFileNaming || hasFileFormats {
				c.rulef("architecture-growth", "%s: directory %s can_create_files=false must not declare file_naming/file_formats", rel, n.Path)
			}
		}

		if n.CanCreateDirs {
			var re *regexp.Regexp
			if n.DirNaming == "" {
				c.rulef("architecture-growth", "%s: directory %s can_create_dirs=true requires dir_naming", rel, n.Path)
			} else if compiled, err := regexp.Compile(n.DirNaming); err != nil {
				c.rulef("architecture-growth", "%s: directory %s dir_naming %q is not a valid regex: %v", rel, n.Path, n.DirNaming, err)
			} else {
				re = compiled
			}
			if len(n.DirFileFormats) == 0 {
				c.rulef("architecture-growth", "%s: directory %s can_create_dirs=true requires non-empty dir_file_formats", rel, n.Path)
			}
			for _, f := range n.DirFileFormats {
				if !archFormatRe.MatchString(f) {
					c.rulef("architecture-growth", "%s: directory %s has invalid dir file format %q", rel, n.Path, f)
				}
			}
			for _, ch := range n.Children {
				if ch.Kind == "dir" && re != nil && !re.MatchString(ch.ID) {
					c.rulef("architecture-growth", "%s: directory %s does not match parent dir_naming %q", rel, ch.Path, n.DirNaming)
				}
			}
			if len(n.DirFileFormats) > 0 {
				var checkFiles func(x *archNode)
				checkFiles = func(x *archNode) {
					for _, ch := range x.Children {
						if ch.effectiveIgnored {
							continue
						}
						if ch.Kind == "dir" {
							checkFiles(ch)
							continue
						}
						if ch.Role == "placeholder" || ch.Role == "local" {
							continue
						}
						if !archFormatListMatches(ch.ID, n.DirFileFormats) {
							c.rulef("architecture-growth", "%s: file %s in %s subtree does not match dir_file_formats %v", rel, ch.Path, n.Path, n.DirFileFormats)
						}
					}
				}
				checkFiles(n)
			}
		} else {
			if hasDirNaming || hasDirFormats {
				c.rulef("architecture-growth", "%s: directory %s can_create_dirs=false must not declare dir_naming/dir_file_formats", rel, n.Path)
			}
		}

		fileCount, dirCount := 0, 0
		for _, ch := range n.Children {
			if ch.Kind == "dir" {
				dirCount++
			} else {
				fileCount++
			}
		}
		if n.MaxFiles != nil && fileCount > *n.MaxFiles {
			c.rulef("architecture-growth", "%s: directory %s has %d direct files, exceeding max_files %d", rel, n.Path, fileCount, *n.MaxFiles)
		}
		if n.MaxDirs != nil && dirCount > *n.MaxDirs {
			c.rulef("architecture-growth", "%s: directory %s has %d direct dirs, exceeding max_dirs %d", rel, n.Path, dirCount, *n.MaxDirs)
		}
	}
}

type archRelation struct {
	ID          string
	Description string
	Kinds       []string
	Sources     []string
	Targets     []string
	Source      string
	Command     string
	Cardinality string
}

func archHasKind(kinds []string, want string) bool {
	return containsString(kinds, want)
}

// checkArchRelations 校验 relations 定义、派生命令、级联语义与 generated 角色覆盖。
func (c *Checker) checkArchRelations(t *archTree, doc map[string]any) {
	rel := t.rel
	seenID := map[string]bool{}
	generatedTargets := map[string]bool{}
	for i, raw := range asList(doc["relations"]) {
		item, _ := asMap(raw)
		r := archRelation{
			ID:          stringValue(item["id"]),
			Description: stringValue(item["description"]),
			Kinds:       archStringList(item["kinds"]),
			Sources:     archStringList(item["sources"]),
			Targets:     archStringList(item["targets"]),
			Source:      stringValue(item["source"]),
			Command:     stringValue(item["command"]),
			Cardinality: stringValue(item["cardinality"]),
		}
		where := fmt.Sprintf("%s: relations[%d] (%s)", rel, i, r.ID)
		if r.ID == "" || !archKebabRe.MatchString(r.ID) {
			c.rulef("architecture-relation", "%s: id must be kebab-case", where)
		}
		if seenID[r.ID] {
			c.rulef("architecture-relation", "%s: duplicate relation id", where)
		}
		seenID[r.ID] = true
		if strings.TrimSpace(r.Description) == "" {
			c.rulef("architecture-relation", "%s: description must not be empty", where)
		}
		if len(r.Kinds) == 0 {
			c.rulef("architecture-relation", "%s: kinds must not be empty", where)
		}
		validKinds := map[string]bool{"derives": true, "associates": true, "cascade_delete": true, "cascade_update": true}
		for _, k := range r.Kinds {
			if !validKinds[k] {
				c.rulef("architecture-relation", "%s: unknown kind %q", where, k)
			}
		}
		if len(r.Sources) == 0 || len(r.Targets) == 0 {
			c.rulef("architecture-relation", "%s: sources and targets must be non-empty", where)
		}
		checkPaths := func(field string, paths []string) {
			for _, p := range paths {
				if _, ok := t.byPath[p]; !ok {
					c.rulef("architecture-relation", "%s: %s path %q is not declared in tree", where, field, p)
				}
			}
		}
		checkPaths("sources", r.Sources)
		checkPaths("targets", r.Targets)
		if r.Source != "" && !containsString(r.Sources, r.Source) {
			c.rulef("architecture-relation", "%s: source %s must be included in sources", where, r.Source)
		}

		derives := archHasKind(r.Kinds, "derives")
		cascadeDelete := archHasKind(r.Kinds, "cascade_delete")
		cascadeUpdate := archHasKind(r.Kinds, "cascade_update")
		if r.Command != "" && !derives {
			c.rulef("architecture-relation", "%s: command is only allowed with derives", where)
		}
		if derives {
			fields := strings.Fields(r.Command)
			if len(fields) != 2 || fields[0] != "make" {
				c.rulef("architecture-relation", "%s: derives requires command \"make <target>\"", where)
			} else {
				if !makefileHasTarget(c.root, fields[1]) {
					c.rulef("architecture-relation", "%s: command target %s is not in Makefile", where, fields[1])
				} else if !makefileGenTargets(c.root)[fields[1]] {
					c.rulef("architecture-relation", "%s: command target %s is not wired into make gen", where, fields[1])
				}
			}
			for _, tg := range r.Targets {
				if strings.HasPrefix(tg, "contracts/") {
					c.rulef("architecture-relation", "%s: derives target %s must not be inside contracts/", where, tg)
				}
				if n, ok := t.byPath[tg]; ok {
					if n.effectiveIgnored {
						// 忽略的生成投影（如 build/）允许不存在/非 generated 角色，由 role local 表示。
						continue
					}
					var markTargets func(x *archNode)
					markTargets = func(x *archNode) {
						if x.effectiveIgnored {
							return
						}
						if x.Kind == "file" {
							if x.Role != "generated" {
								c.rulef("architecture-relation", "%s: derives target %s must have role generated, got %q", where, x.Path, x.Role)
							}
							generatedTargets[x.Path] = true
						}
						for _, ch := range x.Children {
							markTargets(ch)
						}
					}
					markTargets(n)
				}
			}
		}
		if cascadeDelete || cascadeUpdate {
			if r.Source == "" {
				c.rulef("architecture-relation", "%s: cascade kinds require source", where)
			} else if !containsString(r.Sources, r.Source) {
				c.rulef("architecture-relation", "%s: source %s must be included in sources", where, r.Source)
			}
			if len(r.Targets) == 0 {
				c.rulef("architecture-relation", "%s: cascade kinds require targets", where)
			}
			if r.Source != "" {
				for _, tg := range r.Targets {
					if r.Source == tg || isArchPathWithin(tg, r.Source) || isArchPathWithin(r.Source, tg) {
						c.rulef("architecture-relation", "%s: cascade source %s and target %s must not be the same or ancestor/descendant", where, r.Source, tg)
					}
				}
			}
		}
		if cascadeDelete && r.Source != "" {
			if sn, ok := t.byPath[r.Source]; ok && sn.Fixed {
				c.rulef("architecture-relation", "%s: cascade_delete source %s must not be fixed", where, r.Source)
			}
			for _, tg := range r.Targets {
				if tn, ok := t.byPath[tg]; ok && tn.Fixed {
					c.rulef("architecture-relation", "%s: cascade_delete target %s must not be fixed", where, tg)
				}
			}
		}
		if r.Cardinality != "" {
			ns, nt := len(r.Sources), len(r.Targets)
			ok := false
			switch r.Cardinality {
			case "one_to_one":
				ok = ns == 1 && nt == 1
			case "one_to_many":
				ok = ns == 1 && nt > 1
			case "many_to_one":
				ok = ns > 1 && nt == 1
			case "many_to_many":
				ok = ns > 1 && nt > 1
			default:
				c.rulef("architecture-relation", "%s: unknown cardinality %q", where, r.Cardinality)
				ok = true
			}
			if !ok {
				c.rulef("architecture-relation", "%s: cardinality %s does not match sources=%d targets=%d", where, r.Cardinality, ns, nt)
			}
		}
	}
	// 每个 role=generated 的节点必须被某个 derives 的 target（自身或祖先目录）覆盖。
	for _, n := range t.ordered {
		if n.Kind != "file" || n.Role != "generated" || n.effectiveIgnored {
			continue
		}
		covered := false
		for tp := range generatedTargets {
			if isArchPathWithin(n.Path, tp) {
				covered = true
				break
			}
		}
		if !covered {
			c.rulef("architecture-relation", "%s: role generated node %s is not covered by any derives target", rel, n.Path)
		}
	}
}

// validNameGlob 校验只匹配单个目录项名的 glob（不能含路径分隔符）。
func validNameGlob(p string) bool {
	if p == "" || strings.Contains(p, "/") {
		return false
	}
	_, err := path.Match(p, "")
	return err == nil
}
