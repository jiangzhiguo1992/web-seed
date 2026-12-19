// architecture.go 校验 platform.architecture：
// apps 源码文件/目录树（id/props/children，规则隐式文件 + 显式特殊文件）、忽略模式、
// 目录增长规则、public 访问与 apps 内模式化级联映射。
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

	"go.yaml.in/yaml/v4"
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
	Derived     string

	HasCanCreateFiles bool
	CanCreateFiles    bool
	FileNaming        string
	FileFormats       []string

	HasCanCreateDirs bool
	CanCreateDirs    bool
	DirNaming        string
	DirFileFormats   []string

	Children []*archNode
	Raw      map[string]any

	// effectiveIgnored 表示自身或祖先处于 ignore=git/all 子树，按契约跳过校验与扫描。
	effectiveIgnored bool
	// Implicit 表示由父目录 can_create_files=true 的 file_naming/file_formats 规则从真实文件系统推断出的文件节点。
	Implicit bool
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
	props, _ := asMap(m["props"])
	if props == nil {
		props = map[string]any{}
	}
	n := &archNode{
		ID:          id,
		Path:        archJoin(parentPath, id),
		Description: stringValue(props["description"]),
		Kind:        stringValue(props["kind"]),
		Ignore:      stringValue(props["ignore"]),
		Derived:     stringValue(props["derived"]),
		Raw:         props,
	}
	n.Fixed, _ = props["fixed"].(bool)
	n.Public, _ = props["public"].(bool)
	n.effectiveIgnored = inheritedIgnored || n.Ignore == "git" || n.Ignore == "all"

	if v, ok := props["can_create_files"]; ok {
		n.HasCanCreateFiles = true
		n.CanCreateFiles, _ = v.(bool)
	}
	n.FileNaming = stringValue(props["file_naming"])
	n.FileFormats = archStringList(props["file_formats"])
	if v, ok := props["can_create_dirs"]; ok {
		n.HasCanCreateDirs = true
		n.CanCreateDirs, _ = v.(bool)
	}
	n.DirNaming = stringValue(props["dir_naming"])
	n.DirFileFormats = archStringList(props["dir_file_formats"])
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

// loadExpandedArchTree 加载契约树并补充由目录规则隐式声明的规则内文件/子目录节点。
func (c *Checker) loadExpandedArchTree(doc map[string]any) *archTree {
	t := c.loadArchTreeFromDoc(doc)
	c.expandArchImplicitFiles(t)
	return t
}

// expandArchImplicitFiles 遍历未被忽略的目录：
//   - can_create_files=true 时，未显式声明且同时命中 file_naming 与 file_formats 的文件成为隐式文件节点；
//   - can_create_dirs=true 时，未显式声明且命中 dir_naming 的子目录成为隐式目录节点，其整棵规则域内
//     的隐式子目录继续按 dir_naming 命名、隐式文件按 dir_file_formats 约束；
//   - .gitkeep 不参与 tree 统计与任何校验；显式声明的文件/目录是特殊节点，允许在规则外。
//
// 隐式节点默认 kind 按类型、fixed=false、ignore=none、public=true。
func (c *Checker) expandArchImplicitFiles(t *archTree) {
	if t == nil {
		return
	}
	addNode := func(parent *archNode, name, kind, description string) *archNode {
		n := &archNode{
			ID:          name,
			Path:        archJoin(parent.Path, name),
			Description: description,
			Kind:        kind,
			Ignore:      "none",
			Public:      true,
			Raw:         map[string]any{},
			Implicit:    true,
		}
		parent.Children = append(parent.Children, n)
		t.ordered = append(t.ordered, n)
		if _, dup := t.byPath[n.Path]; !dup {
			t.byPath[n.Path] = n
		}
		return n
	}

	// expandImplicitDir 展开一个隐式目录：子目录按规则祖先的 dir_naming，文件按 dir_file_formats。
	var expandImplicitDir func(ruleDir, implicitDir *archNode)
	expandImplicitDir = func(ruleDir, implicitDir *archNode) {
		var dirRe *regexp.Regexp
		if ruleDir.DirNaming != "" {
			if compiled, err := regexp.Compile(ruleDir.DirNaming); err == nil {
				dirRe = compiled
			}
		}
		entries, err := os.ReadDir(filepath.Join(c.root, implicitDir.Path))
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if isIgnoredArchLocalFile(name) {
				continue
			}
			if entry.IsDir() {
				if dirRe != nil && dirRe.MatchString(name) {
					child := addNode(implicitDir, name, "dir", "由祖先目录 can_create_dirs/dir_naming 规则隐式声明的目录")
					child.DirNaming = ruleDir.DirNaming
					child.DirFileFormats = ruleDir.DirFileFormats
					expandImplicitDir(ruleDir, child)
				}
				continue
			}
			if archFormatListMatches(name, ruleDir.DirFileFormats) {
				addNode(implicitDir, name, "file", "由祖先目录 can_create_dirs/dir_file_formats 规则隐式声明的文件")
			}
		}
	}

	var walk func(n *archNode)
	walk = func(n *archNode) {
		if n.Kind != "dir" || n.effectiveIgnored {
			return
		}
		declared := map[string]bool{}
		for _, ch := range n.Children {
			declared[ch.ID] = true
		}
		var fileRe, dirRe *regexp.Regexp
		if n.CanCreateFiles && n.FileNaming != "" {
			if compiled, err := regexp.Compile(n.FileNaming); err == nil {
				fileRe = compiled
			}
		}
		if n.CanCreateDirs && n.DirNaming != "" {
			if compiled, err := regexp.Compile(n.DirNaming); err == nil {
				dirRe = compiled
			}
		}
		if entries, err := os.ReadDir(filepath.Join(c.root, n.Path)); err == nil {
			for _, entry := range entries {
				name := entry.Name()
				if isIgnoredArchLocalFile(name) || declared[name] {
					continue
				}
				if entry.IsDir() {
					if dirRe != nil && dirRe.MatchString(name) {
						child := addNode(n, name, "dir", "由父目录 can_create_dirs/dir_naming 规则隐式声明的目录")
						child.DirNaming = n.DirNaming
						child.DirFileFormats = n.DirFileFormats
						declared[name] = true
						expandImplicitDir(n, child)
					}
					continue
				}
				if fileRe != nil && fileRe.MatchString(name) && archFormatListMatches(name, n.FileFormats) {
					addNode(n, name, "file", "由父目录 file_naming/file_formats 规则隐式声明的文件")
					declared[name] = true
				}
			}
		}

		for _, ch := range n.Children {
			if ch.Kind == "dir" && !ch.Implicit {
				walk(ch)
			}
		}
	}
	for _, r := range t.roots {
		walk(r)
	}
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
	t := c.loadExpandedArchTree(doc)
	c.checkArchTree(t)
	c.checkArchNodeStyle()
	c.checkArchIgnore(t)
	c.checkArchGrowth(t)
	c.checkArchDerived(t)
	c.checkArchRelations(t, doc)
	deps := c.checkArchDependencyDefs(t, doc)
	c.checkArchImports(t, deps)
}

// checkArchTree 校验树结构、id/path 唯一性、真实文件系统存在性与完整性。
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
		if n.ID == ".gitkeep" {
			c.rulef("architecture-tree", "%s: %s must not be declared in tree; .gitkeep is ignored by architecture checks", rel, n.Path)
		}
		if n.Kind != "file" && n.Kind != "dir" {
			c.rulef("architecture-tree", "%s: node %s has invalid kind %q", rel, n.Path, n.Kind)
		}
		if n.Kind == "file" && len(n.Children) > 0 {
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

	// tree 只描述 apps 源码目录：唯一根节点必须是 apps，且其 children 对齐 <repo>/apps。
	if len(t.roots) != 1 || t.roots[0].ID != "apps" || t.roots[0].Kind != "dir" {
		c.rulef("architecture-tree", "%s: tree must contain exactly one root node apps (kind dir); non-apps paths are not allowed", rel)
		return
	}
	root := t.roots[0]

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
			if isIgnoredArchLocalFile(entry.Name()) {
				continue
			}
			if _, ok := declared[entry.Name()]; !ok {
				p := archJoin(n.Path, entry.Name())
				switch {
				case n.Implicit && entry.IsDir():
					c.rulef("architecture-tree", "%s: actual directory %s is outside inherited dir_naming %q; declare directory %s explicitly in its parent to add a special subdirectory", rel, p, n.DirNaming, n.Path)
				case n.Implicit:
					c.rulef("architecture-tree", "%s: actual file %s is outside inherited dir_file_formats %v; match the rule or declare directory %s explicitly in its parent to add special files/rules", rel, p, n.DirFileFormats, n.Path)
				case entry.IsDir() && n.CanCreateDirs:
					c.rulef("architecture-tree", "%s: actual directory %s is not declared under %s and does not match dir_naming %q; declare it explicitly for a special directory", rel, p, n.Path, n.DirNaming)
				case !entry.IsDir() && n.CanCreateFiles:
					c.rulef("architecture-tree", "%s: actual file %s is not declared under %s and does not match file_naming %q/file_formats %v; match the rule or declare it explicitly as a special file", rel, p, n.Path, n.FileNaming, n.FileFormats)
				default:
					c.rulef("architecture-tree", "%s: actual entry %s is not declared under %s", rel, p, n.Path)
				}
			}
		}
		for _, ch := range n.Children {
			verify(ch, filepath.Join(full, ch.ID))
		}
	}
	verify(root, filepath.Join(c.root, root.Path))
}

// checkArchIgnore 校验 ignore 语义与 fixed 约束，并在 git 仓库中校验 ignored 路径未被跟踪。
func (c *Checker) checkArchIgnore(t *archTree) {
	rel := t.rel
	for _, n := range t.ordered {
		if n.Fixed && n.Ignore != "none" {
			c.rulef("architecture-ignore", "%s: fixed node %s must have ignore none", rel, n.Path)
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
	dirOnlyKeys := []string{"can_create_files", "file_naming", "file_formats", "can_create_dirs", "dir_naming", "dir_file_formats"}
	for _, n := range t.ordered {
		if n.Implicit {
			// 隐式文件/目录由祖先目录规则展开并校验，不再声明自身 props。
			continue
		}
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
			if n.FileNaming == "" {
				c.rulef("architecture-growth", "%s: directory %s can_create_files=true requires file_naming", rel, n.Path)
			} else if _, err := regexp.Compile(n.FileNaming); err != nil {
				c.rulef("architecture-growth", "%s: directory %s file_naming %q is not a valid regex: %v", rel, n.Path, n.FileNaming, err)
			}
			if len(n.FileFormats) == 0 {
				c.rulef("architecture-growth", "%s: directory %s can_create_files=true requires non-empty file_formats", rel, n.Path)
			}
			for _, f := range n.FileFormats {
				if !archFormatRe.MatchString(f) {
					c.rulef("architecture-growth", "%s: directory %s has invalid file format %q", rel, n.Path, f)
				}
			}
			// file_naming / file_formats 只约束未显式声明、由真实文件系统推导的隐式文件；
			// children 中显式声明的文件是特殊文件，允许位于规则之外。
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
				if ch.Kind == "dir" && ch.Implicit && re != nil && !re.MatchString(ch.ID) {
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
							// 显式声明的特殊目录是独立规则域边界，父目录的 dir_file_formats 不向下穿透；
							// 仅隐式展开的规则域子目录继续递归校验。
							if ch.Implicit {
								checkFiles(ch)
							}
							continue
						}
						if !ch.Implicit {
							// 显式声明的特殊文件不受目录级格式白名单约束。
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

	}
}

type archRelation struct {
	ID          string
	Description string
	Primary     string
	Mapped      []string
}

type archPattern struct {
	Raw     string
	Re      *regexp.Regexp
	Names   []string
	Filters map[string]string
}

var (
	archTemplatePlaceholderRe = regexp.MustCompile(`\{([^{}]*)\}`)
	archPlaceholderNameRe     = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	archWordRe                = regexp.MustCompile(`[A-Z]+[a-z0-9]*|[a-z0-9]+`)
)

var archCaseFilters = map[string]bool{"pascal": true, "camel": true, "snake": true, "kebab": true}

// compileArchPattern 把 `contracts/x/{name}.yaml` 这类路径模板编译为锚定正则。
// primary 不允许带大小写过滤；mapped 可用 {name:pascal|camel|snake|kebab}。
func compileArchPattern(raw string, primary bool) (*archPattern, error) {
	if raw == "" {
		return nil, fmt.Errorf("empty path template")
	}
	var b strings.Builder
	b.WriteString("^")
	names := make([]string, 0)
	filters := map[string]string{}
	pos := 0
	for _, loc := range archTemplatePlaceholderRe.FindAllStringSubmatchIndex(raw, -1) {
		lit := raw[pos:loc[0]]
		if strings.ContainsAny(lit, "{}") {
			return nil, fmt.Errorf("template %q has an unmatched brace", raw)
		}
		b.WriteString(regexp.QuoteMeta(lit))
		spec := raw[loc[2]:loc[3]]
		name, filter, hasFilter := strings.Cut(spec, ":")
		if !archPlaceholderNameRe.MatchString(name) {
			return nil, fmt.Errorf("placeholder {%s} must use a snake_case name", spec)
		}
		if _, dup := filters[name]; dup {
			return nil, fmt.Errorf("duplicate placeholder {%s}", name)
		}
		if hasFilter {
			if primary {
				return nil, fmt.Errorf("primary placeholder {%s} must not use a filter", spec)
			}
			if !archCaseFilters[filter] {
				return nil, fmt.Errorf("unknown placeholder filter %q", filter)
			}
		}
		filters[name] = filter
		names = append(names, name)
		b.WriteString("(?P<" + name + ">[^/]+)")
		pos = loc[1]
	}
	tail := raw[pos:]
	if strings.ContainsAny(tail, "{}") {
		return nil, fmt.Errorf("template %q has an unmatched brace", raw)
	}
	b.WriteString(regexp.QuoteMeta(tail))
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, err
	}
	skeleton := archTemplatePlaceholderRe.ReplaceAllString(raw, "x")
	if !validRepoPath(skeleton) {
		return nil, fmt.Errorf("template %q is not a repository-relative path", raw)
	}
	return &archPattern{Raw: raw, Re: re, Names: names, Filters: filters}, nil
}

func (p *archPattern) match(value string) (map[string]string, bool) {
	m := p.Re.FindStringSubmatch(value)
	if m == nil {
		return nil, false
	}
	caps := map[string]string{}
	for i, name := range p.Re.SubexpNames() {
		if name != "" {
			caps[name] = m[i]
		}
	}
	return caps, true
}

func (p *archPattern) render(caps map[string]string) (string, error) {
	var b strings.Builder
	pos := 0
	for _, loc := range archTemplatePlaceholderRe.FindAllStringSubmatchIndex(p.Raw, -1) {
		b.WriteString(p.Raw[pos:loc[0]])
		spec := p.Raw[loc[2]:loc[3]]
		name, filter, _ := strings.Cut(spec, ":")
		value, ok := caps[name]
		if !ok {
			return "", fmt.Errorf("missing capture %q", name)
		}
		out, err := archApplyCase(value, filter)
		if err != nil {
			return "", err
		}
		b.WriteString(out)
		pos = loc[1]
	}
	b.WriteString(p.Raw[pos:])
	return b.String(), nil
}

func archWordTokens(v string) []string {
	matches := archWordRe.FindAllString(v, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, strings.ToLower(m))
	}
	return out
}

func archApplyCase(value, filter string) (string, error) {
	if filter == "" {
		return value, nil
	}
	words := archWordTokens(value)
	if len(words) == 0 {
		return "", fmt.Errorf("cannot apply %s to %q", filter, value)
	}
	upperFirst := func(s string) string {
		if s == "" {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	}
	switch filter {
	case "pascal":
		var b strings.Builder
		for _, w := range words {
			b.WriteString(upperFirst(w))
		}
		return b.String(), nil
	case "camel":
		var b strings.Builder
		b.WriteString(words[0])
		for _, w := range words[1:] {
			b.WriteString(upperFirst(w))
		}
		return b.String(), nil
	case "snake":
		return strings.Join(words, "_"), nil
	case "kebab":
		return strings.Join(words, "-"), nil
	}
	return "", fmt.Errorf("unknown placeholder filter %q", filter)
}

// archInverseCandidates 把 mapped 的值还原为 primary 可能使用的原始写法。
// 支持 snake_case / kebab-case 等常见命名；最终由“primary 能匹配且正向渲染后等于 mapped”校验。
func archInverseCandidates(p *archPattern, caps map[string]string) []map[string]string {
	combos := []map[string]string{{}}
	for _, name := range p.Names {
		value := caps[name]
		var candidates []string
		if p.Filters[name] == "" {
			candidates = []string{value}
		} else {
			words := archWordTokens(value)
			candidates = []string{strings.Join(words, "_"), strings.Join(words, "-"), value}
		}
		seen := map[string]bool{}
		uniq := candidates[:0]
		for _, cand := range candidates {
			if cand != "" && !seen[cand] {
				seen[cand] = true
				uniq = append(uniq, cand)
			}
		}
		next := make([]map[string]string, 0, len(combos)*len(uniq))
		for _, combo := range combos {
			for _, cand := range uniq {
				cp := make(map[string]string, len(combo)+1)
				for k, v := range combo {
					cp[k] = v
				}
				cp[name] = cand
				next = append(next, cp)
			}
		}
		combos = next
	}
	return combos
}

func archSameNameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]bool{}
	for _, v := range a {
		seen[v] = true
	}
	for _, v := range b {
		if !seen[v] {
			return false
		}
	}
	return true
}

// archTemplateInApps 要求路径或路径模板的静态骨架位于 apps/ 内（占位符按单段名替换后判断）。
func archTemplateInApps(raw string) bool {
	skeleton := archTemplatePlaceholderRe.ReplaceAllString(raw, "x")
	return validRepoPath(skeleton) && strings.HasPrefix(skeleton, "apps/")
}

func archFileExistsAt(root, p string) bool {
	info, err := os.Stat(filepath.Join(root, p))
	return err == nil && !info.IsDir()
}

func archPathInList(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// archInversePrimaryPaths 从 mapped 路径反推所有能正向还原到该 mapped 的 primary 路径。
// 解析大小写变换时保留全部候选，避免 snake/kebab 等不同原写法被误判为孤儿。
func archInversePrimaryPaths(primary, mapped *archPattern, mappedPath string) []string {
	mappedCaps, ok := mapped.match(mappedPath)
	if !ok {
		return nil
	}
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, cand := range archInverseCandidates(mapped, mappedCaps) {
		primaryPath, err := primary.render(cand)
		if err != nil || !validRepoPath(primaryPath) {
			continue
		}
		gotCaps, ok := primary.match(primaryPath)
		if !ok || len(gotCaps) != len(cand) {
			continue
		}
		same := true
		for k, v := range cand {
			if gotCaps[k] != v {
				same = false
				break
			}
		}
		if !same {
			continue
		}
		forward, err := mapped.render(gotCaps)
		if err != nil || forward != mappedPath {
			continue
		}
		if !seen[primaryPath] {
			seen[primaryPath] = true
			out = append(out, primaryPath)
		}
	}
	return out
}

// checkArchNodeStyle 校验 tree 与 dependencies 的 props 必须写成单行 flow mapping，
// 契约 id、tree/dependencies/relations 节点 id、tree.props.kind/ignore 的值不得加引号，
// relations.mapped 必须单行 flow sequence。
// 展示约束是契约的一部分，交给 contract-check 固化。

func (c *Checker) checkArchNodeStyle() {
	rel := archContractRel
	full := filepath.Join(c.root, rel)
	root, err := loadYAMLNode(full)
	if err != nil {
		return
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return
	}
	lines := strings.Split(string(raw), "\n")
	mappingGet := func(n *yaml.Node, key string) *yaml.Node {
		if n == nil || n.Kind != yaml.MappingNode {
			return nil
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
		return nil
	}
	if idNode := mappingGet(root, "id"); idNode != nil && idNode.Kind == yaml.ScalarNode && idNode.Style != 0 {
		c.rulef("architecture-tree", "%s: contract id must not be quoted", rel)
	}
	if stability := mappingGet(root, "stability"); stability != nil && stability.Kind == yaml.ScalarNode && stability.Style != 0 {
		c.rulef("architecture-tree", "%s: stability must not be quoted", rel)
	}
	checkProps := func(props *yaml.Node, where string, checkKindIgnore bool) {
		if props == nil {
			return
		}
		if props.Kind != yaml.MappingNode || props.Style != yaml.FlowStyle {
			c.rulef("architecture-tree", "%s: %s props must be a single-line flow mapping", rel, where)
		} else if props.Line-1 >= 0 && props.Line-1 < len(lines) && !archFlowMappingOnOneLine(lines[props.Line-1], archColumnByteOffset(lines[props.Line-1], props.Column)) {
			c.rulef("architecture-tree", "%s: %s props must be a single-line flow mapping", rel, where)
		}
		if checkKindIgnore {
			for _, key := range []string{"kind", "ignore", "derived"} {
				if v := mappingGet(props, key); v != nil && v.Kind == yaml.ScalarNode && v.Style != 0 {
					c.rulef("architecture-tree", "%s: %s props.%s must not be quoted", rel, where, key)
				}
			}
			kindAt, derivedAt := -1, -1
			for i := 0; i+1 < len(props.Content); i += 2 {
				switch props.Content[i].Value {
				case "kind":
					kindAt = i
				case "derived":
					derivedAt = i
				}
			}
			if derivedAt >= 0 && (kindAt < 0 || derivedAt != kindAt+2) {
				c.rulef("architecture-derived", "%s: %s props.derived must immediately follow kind", rel, where)
			}
		}
	}
	var walk func(seq *yaml.Node, parent string, tree bool)
	walk = func(seq *yaml.Node, parent string, tree bool) {
		if seq == nil || seq.Kind != yaml.SequenceNode {
			return
		}
		for i, item := range seq.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			id := ""
			if idNode := mappingGet(item, "id"); idNode != nil {
				id = idNode.Value
			}
			where := id
			if tree {
				where = archJoin(parent, id)
			}
			if where == "" {
				where = fmt.Sprintf("node[%d]", i)
			}
			if idNode := mappingGet(item, "id"); idNode != nil && idNode.Kind == yaml.ScalarNode && idNode.Style != 0 {
				if tree {
					c.rulef("architecture-tree", "%s: %s node id must not be quoted", rel, where)
				} else {
					c.rulef("architecture-dependency", "%s: %s node id must not be quoted", rel, where)
				}
			}
			checkProps(mappingGet(item, "props"), where, tree)
			if children := mappingGet(item, "children"); children != nil {
				walk(children, where, tree)
			}
		}
	}
	walk(mappingGet(root, "tree"), "", true)
	walk(mappingGet(root, "dependencies"), "", false)
	if rels := mappingGet(root, "relations"); rels != nil && rels.Kind == yaml.SequenceNode {
		for i, item := range rels.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			where := ""
			if idNode := mappingGet(item, "id"); idNode != nil {
				where = idNode.Value
			}
			if where == "" {
				where = fmt.Sprintf("relations[%d]", i)
			}
			if idNode := mappingGet(item, "id"); idNode != nil && idNode.Kind == yaml.ScalarNode && idNode.Style != 0 {
				c.rulef("architecture-relation", "%s: relations[%s] id must not be quoted", rel, where)
			}
			mapped := mappingGet(item, "mapped")
			if mapped == nil {
				continue
			}
			if mapped.Kind != yaml.SequenceNode || mapped.Style != yaml.FlowStyle {
				c.rulef("architecture-relation", "%s: relations[%s] mapped must be a single-line flow sequence", rel, where)
				continue
			}
			if mapped.Line-1 >= 0 && mapped.Line-1 < len(lines) && !archFlowSequenceOnOneLine(lines[mapped.Line-1], archColumnByteOffset(lines[mapped.Line-1], mapped.Column)) {
				c.rulef("architecture-relation", "%s: relations[%s] mapped must be a single-line flow sequence", rel, where)
			}
		}
	}
}

// archColumnByteOffset 把 YAML 解析器的 1-based 字符列号转换为字节下标（行内含中文时两者不同）。
func archColumnByteOffset(line string, column int) int {
	if column <= 1 {
		return 0
	}
	count := 1
	for i := range line {
		if count == column {
			return i
		}
		count++
	}
	return len(line)
}

// archFlowMappingOnOneLine 从 `{` 所在列起检查该映射在同一物理行内闭合。
func archFlowMappingOnOneLine(line string, start int) bool {
	return archFlowDelimitedOnOneLine(line, start, '{', '}')
}

// archFlowSequenceOnOneLine 从 `[` 所在列起检查该数组在同一物理行内闭合。
func archFlowSequenceOnOneLine(line string, start int) bool {
	return archFlowDelimitedOnOneLine(line, start, '[', ']')
}

func archFlowDelimitedOnOneLine(line string, start int, open, close byte) bool {
	if start < 0 || start >= len(line) || line[start] != open {
		return false
	}
	depth := 0
	var quote byte
	for i := start; i < len(line); i++ {
		ch := line[i]
		if quote != 0 {
			if ch == '\\' && quote == '"' {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			quote = ch
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				rest := strings.TrimSpace(line[i+1:])
				// flow mapping 内嵌的 flow 序列在闭合后还有外层 `}`（或逗号），同样是单行。
				return rest == "" || strings.Trim(rest, ",}] \t") == ""
			}
		}
	}
	return false
}

// checkArchRelations 校验 relations：支持字面文件对与按占位符通配的文件路径模板。
// 目录不是关系端点；目录下同名/通配文件映射用 {name} 模板表达（如 contracts/data/tables/{name}）。
// primary 是权威侧，mapped 跟随 primary 的存在性；primary 缺失时 mapped 必须删除或重新生成，
// primary 存在而 mapped 缺失时 mapped 必须重建。
func (c *Checker) checkArchRelations(t *archTree, doc map[string]any) {
	problems, findings := archAnalyzeRelations(c.root, doc)
	for _, p := range problems {
		c.rulef("architecture-relation", "%s: %s", t.rel, p)
	}
	for _, f := range findings {
		c.rulef("architecture-relation", "%s: %s", t.rel, f.Detail)
	}
}

// archAnalyzeRelations 返回 relations 的配置问题与完整性差异（只读，不依赖 apps tree）。
func archAnalyzeRelations(root string, doc map[string]any) ([]string, []ArchRelationFinding) {
	problems := make([]string, 0)
	findings := make([]ArchRelationFinding, 0)
	seenFinding := map[string]bool{}
	addFinding := func(f ArchRelationFinding) {
		key := f.Relation + "\x00" + f.Kind + "\x00" + f.Primary + "\x00" + f.Mapped
		if seenFinding[key] {
			return
		}
		seenFinding[key] = true
		findings = append(findings, f)
	}
	seenID := map[string]bool{}
	for i, raw := range asList(doc["relations"]) {
		item, _ := asMap(raw)
		r := archRelation{
			ID:          stringValue(item["id"]),
			Description: stringValue(item["description"]),
			Primary:     stringValue(item["primary"]),
			Mapped:      archStringList(item["mapped"]),
		}
		where := fmt.Sprintf("relations[%d] (%s)", i, r.ID)
		addProblem := func(format string, args ...any) {
			problems = append(problems, where+": "+fmt.Sprintf(format, args...))
		}
		if r.ID == "" || !archKebabRe.MatchString(r.ID) {
			addProblem("id must be kebab-case")
		}
		if seenID[r.ID] {
			addProblem("duplicate relation id")
		}
		seenID[r.ID] = true
		if strings.TrimSpace(r.Description) == "" {
			addProblem("description must not be empty")
		}
		if len(r.Mapped) == 0 {
			addProblem("mapped must not be empty")
			continue
		}
		primary, err := compileArchPattern(r.Primary, true)
		if err != nil {
			addProblem("invalid primary template %q: %v", r.Primary, err)
			continue
		}
		if !archTemplateInApps(r.Primary) {
			addProblem("primary %q must stay within apps/; platform.architecture only governs apps/", r.Primary)
			continue
		}
		mappedPatterns := make([]*archPattern, 0, len(r.Mapped))
		seenMapped := map[string]bool{}
		badPattern := false
		for _, rawMapped := range r.Mapped {
			if seenMapped[rawMapped] {
				addProblem("duplicate mapped template %q", rawMapped)
			}
			seenMapped[rawMapped] = true
			mp, err := compileArchPattern(rawMapped, false)
			if err != nil {
				addProblem("invalid mapped template %q: %v", rawMapped, err)
				badPattern = true
				continue
			}
			if !archTemplateInApps(rawMapped) {
				addProblem("mapped %q must stay within apps/; platform.architecture only governs apps/", rawMapped)
				badPattern = true
				continue
			}
			if !archSameNameSet(primary.Names, mp.Names) {
				addProblem("mapped template %q must use the same placeholders as primary %q", rawMapped, r.Primary)
				badPattern = true
				continue
			}
			mappedPatterns = append(mappedPatterns, mp)
		}
		if badPattern {
			continue
		}
		if len(primary.Names) > 0 {
			archAnalyzeTemplateRelation(root, r, primary, mappedPatterns, addProblem, addFinding)
			continue
		}
		archAnalyzePathRelation(root, r, addProblem, addFinding)
	}
	return problems, findings
}

// archTemplateSearchDir 返回模板第一个占位符之前的静态目录（用于缩小实际文件扫描范围）。
func archTemplateSearchDir(raw string) string {
	idx := strings.Index(raw, "{")
	if idx < 0 {
		return ""
	}
	prefix := raw[:idx]
	if strings.HasSuffix(prefix, "/") {
		return strings.TrimSuffix(prefix, "/")
	}
	dir := path.Dir(prefix)
	if dir == "." {
		return ""
	}
	return dir
}

// archWalkFiles 列出 root 下 relDir 内的实际文件（相对 relDir 的斜杠路径），跳过 .gitkeep 与常见本地产物目录。
func archWalkFiles(root, relDir string) []string {
	fullDir := filepath.Join(root, filepath.FromSlash(relDir))
	if info, err := os.Stat(fullDir); err != nil || !info.IsDir() {
		return nil
	}
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "dist": true, "build": true, "coverage": true,
		"test-results": true, "playwright-report": true, ".vite": true, ".cache": true,
		".idea": true, ".playwright-mcp": true, ".ruff_cache": true,
	}
	out := make([]string, 0)
	_ = filepath.WalkDir(fullDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] && p != fullDir {
				return fs.SkipDir
			}
			return nil
		}
		if isIgnoredArchLocalFile(d.Name()) {
			return nil
		}
		rel, e := filepath.Rel(fullDir, p)
		if e != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out
}

// isIgnoredArchLocalFile 忽略不属于架构声明的本地占位/系统产物。
// 这类文件已被 .gitignore 排除，不能因出现于开发者工作树而改变架构校验结果。
func isIgnoredArchLocalFile(name string) bool {
	return name == ".gitkeep" || name == ".DS_Store"
}

func archListFiles(root, relDir string) []string {
	relFiles := archWalkFiles(root, relDir)
	out := make([]string, 0, len(relFiles))
	for _, rel := range relFiles {
		if relDir == "" || relDir == "." {
			out = append(out, rel)
		} else {
			out = append(out, path.Join(relDir, rel))
		}
	}
	return out
}

// archAnalyzeTemplateRelation 处理含 {name} 占位符的文件级一对多映射（一对多 mapped）。
func archAnalyzeTemplateRelation(root string, r archRelation, primary *archPattern, mappedPatterns []*archPattern,
	addProblem func(string, ...any), addFinding func(ArchRelationFinding)) {
	coveredMapped := map[string]bool{}
	mappedOwners := map[string]string{}
	for _, primaryPath := range archListFiles(root, archTemplateSearchDir(r.Primary)) {
		caps, ok := primary.match(primaryPath)
		if !ok {
			continue
		}
		seenForPrimary := map[string]bool{}
		for _, mp := range mappedPatterns {
			mappedPath, err := mp.render(caps)
			if err != nil {
				addProblem("render mapped from primary %s: %v", primaryPath, err)
				continue
			}
			if !validRepoPath(mappedPath) {
				addProblem("rendered mapped path %q is invalid", mappedPath)
				continue
			}
			if !strings.HasPrefix(mappedPath, "apps/") {
				addProblem("rendered mapped path %q must stay within apps/", mappedPath)
				continue
			}
			if seenForPrimary[mappedPath] {
				addProblem("mapped path %s is rendered more than once for primary %s", mappedPath, primaryPath)
				continue
			}
			seenForPrimary[mappedPath] = true
			if prev, ok := mappedOwners[mappedPath]; ok {
				if prev != primaryPath {
					addProblem("mapped path %s is produced by both %s and %s", mappedPath, prev, primaryPath)
				}
			} else {
				mappedOwners[mappedPath] = primaryPath
			}
			coveredMapped[mappedPath] = true
			if !archFileExistsAt(root, mappedPath) {
				addFinding(ArchRelationFinding{
					Relation: r.ID,
					Kind:     "mapped-missing",
					Primary:  primaryPath,
					Mapped:   mappedPath,
					Detail:   fmt.Sprintf("relation %s: primary %s exists but mapped file %s is missing and must be recreated from primary", r.ID, primaryPath, mappedPath),
				})
			}
		}
	}
	for _, mp := range mappedPatterns {
		for _, mappedPath := range archListFiles(root, archTemplateSearchDir(mp.Raw)) {
			if coveredMapped[mappedPath] {
				continue
			}
			if _, ok := mp.match(mappedPath); !ok {
				continue
			}
			candidates := archInversePrimaryPaths(primary, mp, mappedPath)
			if len(candidates) == 0 {
				continue
			}
			anyExists := false
			for _, primaryPath := range candidates {
				if archFileExistsAt(root, primaryPath) {
					anyExists = true
					break
				}
			}
			if anyExists {
				continue
			}
			addFinding(ArchRelationFinding{
				Relation: r.ID,
				Kind:     "orphan-mapped",
				Primary:  candidates[0],
				Mapped:   mappedPath,
				Detail:   fmt.Sprintf("relation %s: primary %s is missing; mapped file %s is orphaned and must be deleted", r.ID, candidates[0], mappedPath),
			})
		}
	}
}

// archAnalyzePathRelation 处理无占位符的字面文件关系；目录不是合法的关系端点。
func archAnalyzePathRelation(root string, r archRelation, addProblem func(string, ...any), addFinding func(ArchRelationFinding)) {
	if !strings.HasPrefix(r.Primary, "apps/") {
		addProblem("primary %q must stay within apps/; platform.architecture only governs apps/", r.Primary)
		return
	}
	for _, mappedRaw := range r.Mapped {
		if !strings.HasPrefix(mappedRaw, "apps/") {
			addProblem("mapped %q must stay within apps/; platform.architecture only governs apps/", mappedRaw)
			return
		}
	}
	if archDirExistsAt(root, r.Primary) {
		addProblem("primary %s is a directory; relations map files (use a {name} wildcard template such as %s/{name})", r.Primary, r.Primary)
		return
	}
	for _, mappedRaw := range r.Mapped {
		if archDirExistsAt(root, mappedRaw) {
			addProblem("mapped %s is a directory; relations map files (use a {name} wildcard template such as %s/{name})", mappedRaw, mappedRaw)
			return
		}
	}
	primaryExists := archFileExistsAt(root, r.Primary)
	for _, mappedRaw := range r.Mapped {
		mappedExists := archFileExistsAt(root, mappedRaw)
		if primaryExists {
			if !mappedExists {
				addFinding(ArchRelationFinding{
					Relation: r.ID,
					Kind:     "mapped-missing",
					Primary:  r.Primary,
					Mapped:   mappedRaw,
					Detail:   fmt.Sprintf("relation %s: primary %s exists but mapped file %s is missing and must be recreated from primary", r.ID, r.Primary, mappedRaw),
				})
			}
			continue
		}
		if mappedExists {
			addFinding(ArchRelationFinding{
				Relation: r.ID,
				Kind:     "orphan-mapped",
				Primary:  r.Primary,
				Mapped:   mappedRaw,
				Detail:   fmt.Sprintf("relation %s: primary %s is missing; mapped file %s is orphaned and must be deleted", r.ID, r.Primary, mappedRaw),
			})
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

// ArchRelationFinding 是只读巡检发现的一条 relations 完整性差异。
type ArchRelationFinding struct {
	Relation string
	Kind     string // mapped-missing / orphan-mapped
	Primary  string
	Mapped   string
	Detail   string
}

// ArchitectureRelationFindings 只读巡检 platform.architecture.relations：
// primary 存在而 mapped 缺失时给出“按 primary 重建”的提示；
// primary 缺失而 mapped 仍存在时给出“跟随 primary 删除”的提示。
func ArchitectureRelationFindings(root string) []ArchRelationFinding {
	c := &Checker{root: root}
	doc := c.loadArchitectureDoc()
	if doc == nil {
		return nil
	}
	_, findings := archAnalyzeRelations(root, doc)
	return findings
}

func archPathExistsAt(root, p string) bool {
	_, err := os.Stat(filepath.Join(root, p))
	return err == nil
}

func archDirExistsAt(root, p string) bool {
	info, err := os.Stat(filepath.Join(root, p))
	return err == nil && info.IsDir()
}
