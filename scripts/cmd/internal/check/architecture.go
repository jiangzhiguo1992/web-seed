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

// loadExpandedArchTree 加载契约树并补充 can_create_files 目录下由 file_naming/file_formats 隐式声明的规则内文件节点。
func (c *Checker) loadExpandedArchTree(doc map[string]any) *archTree {
	t := c.loadArchTreeFromDoc(doc)
	c.expandArchImplicitFiles(t)
	return t
}

// expandArchImplicitFiles 遍历 can_create_files=true 且未被忽略的目录：
// 真实文件系统中未在 children 显式声明、且同时命中父目录 file_naming 与 file_formats 的
// 普通文件成为隐式文件节点，默认 kind=file、fixed=false、ignore=none、public=true。
// .gitkeep 等不命中规则的文件不会自动成为隐式节点；未声明的真实子目录同样不隐式添加。
func (c *Checker) expandArchImplicitFiles(t *archTree) {
	if t == nil {
		return
	}
	var walk func(n *archNode)
	walk = func(n *archNode) {
		if n.Kind != "dir" || n.effectiveIgnored {
			return
		}
		if n.CanCreateFiles && n.FileNaming != "" && len(n.FileFormats) > 0 {
			re, err := regexp.Compile(n.FileNaming)
			if err != nil {
				// 非法正则由 architecture-growth 报告，这里不做隐式展开。
				re = nil
			}
			declared := map[string]bool{}
			for _, ch := range n.Children {
				declared[ch.ID] = true
			}
			entries, err := os.ReadDir(filepath.Join(c.root, n.Path))
			if re != nil && err == nil {
				for _, entry := range entries {
					name := entry.Name()
					if declared[name] || entry.IsDir() {
						continue
					}
					if !re.MatchString(name) || !archFormatListMatches(name, n.FileFormats) {
						// 规则外的实际文件留给 architecture-tree 报未声明/未命中规则。
						continue
					}
					implicit := &archNode{
						ID:          name,
						Path:        archJoin(n.Path, name),
						Description: "由父目录 file_naming/file_formats 规则隐式声明的文件",
						Kind:        "file",
						Ignore:      "none",
						Public:      true,
						Raw:         map[string]any{},
						Implicit:    true,
					}
					n.Children = append(n.Children, implicit)
					t.ordered = append(t.ordered, implicit)
					if _, dup := t.byPath[implicit.Path]; !dup {
						t.byPath[implicit.Path] = implicit
					}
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
			if _, ok := declared[entry.Name()]; !ok {
				p := archJoin(n.Path, entry.Name())
				c.rulef("architecture-tree", "%s: actual entry %s is not declared under %s", rel, p, n.Path)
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

// archTemplateInApps 要求路径模板的静态骨架位于 apps/ 内（占位符按单段名替换后判断）。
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
			for _, key := range []string{"kind", "ignore"} {
				if v := mappingGet(props, key); v != nil && v.Kind == yaml.ScalarNode && v.Style != 0 {
					c.rulef("architecture-tree", "%s: %s props.%s must not be quoted", rel, where, key)
				}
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

// checkArchRelations 校验模式化级联映射：primary 是权威侧，mapped 跟随 primary 的存在性。
// primary 缺失时 mapped 必须删除；primary 存在而 mapped 缺失时 mapped 必须重建。
func (c *Checker) checkArchRelations(t *archTree, doc map[string]any) {
	rel := t.rel
	seenID := map[string]bool{}
	files := make([]string, 0, len(t.ordered))
	fileSet := map[string]bool{}
	for _, n := range t.ordered {
		if n.Kind == "file" && !n.effectiveIgnored {
			files = append(files, n.Path)
			fileSet[n.Path] = true
		}
	}
	mappedOwners := map[string]string{}
	coveredMapped := map[string]bool{}
	reportedPairs := map[string]bool{}
	for i, raw := range asList(doc["relations"]) {
		item, _ := asMap(raw)
		r := archRelation{
			ID:          stringValue(item["id"]),
			Description: stringValue(item["description"]),
			Primary:     stringValue(item["primary"]),
			Mapped:      archStringList(item["mapped"]),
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
		if len(r.Mapped) == 0 {
			c.rulef("architecture-relation", "%s: mapped must not be empty", where)
		}
		primary, err := compileArchPattern(r.Primary, true)
		if err != nil {
			c.rulef("architecture-relation", "%s: invalid primary template %q: %v", where, r.Primary, err)
			continue
		}
		if !archTemplateInApps(r.Primary) {
			c.rulef("architecture-relation", "%s: primary template %q must stay within apps/", where, r.Primary)
			continue
		}
		mappedPatterns := make([]*archPattern, 0, len(r.Mapped))
		seenMapped := map[string]bool{}
		badPattern := false
		for _, rawMapped := range r.Mapped {
			if seenMapped[rawMapped] {
				c.rulef("architecture-relation", "%s: duplicate mapped template %q", where, rawMapped)
			}
			seenMapped[rawMapped] = true
			mp, err := compileArchPattern(rawMapped, false)
			if err != nil {
				c.rulef("architecture-relation", "%s: invalid mapped template %q: %v", where, rawMapped, err)
				badPattern = true
				continue
			}
			if !archTemplateInApps(rawMapped) {
				c.rulef("architecture-relation", "%s: mapped template %q must stay within apps/", where, rawMapped)
				badPattern = true
				continue
			}
			if !archSameNameSet(primary.Names, mp.Names) {
				c.rulef("architecture-relation", "%s: mapped template %q must use the same placeholders as primary %q", where, rawMapped, r.Primary)
				badPattern = true
				continue
			}
			mappedPatterns = append(mappedPatterns, mp)
		}
		if badPattern {
			continue
		}
		for _, primaryPath := range files {
			caps, ok := primary.match(primaryPath)
			if !ok {
				continue
			}
			primaryOnDisk := archFileExistsAt(c.root, primaryPath)
			seenForPrimary := map[string]bool{}
			for _, mp := range mappedPatterns {
				mappedPath, err := mp.render(caps)
				if err != nil {
					c.rulef("architecture-relation", "%s: render mapped from primary %s: %v", where, primaryPath, err)
					continue
				}
				if !validRepoPath(mappedPath) {
					c.rulef("architecture-relation", "%s: rendered mapped path %q is invalid", where, mappedPath)
					continue
				}
				if !strings.HasPrefix(mappedPath, "apps/") {
					c.rulef("architecture-relation", "%s: rendered mapped path %q must stay within apps/", where, mappedPath)
					continue
				}
				if seenForPrimary[mappedPath] {
					c.rulef("architecture-relation", "%s: mapped path %s is rendered more than once for primary %s", where, mappedPath, primaryPath)
					continue
				}
				seenForPrimary[mappedPath] = true
				if prev, ok := mappedOwners[mappedPath]; ok {
					if prev != primaryPath {
						c.rulef("architecture-relation", "%s: mapped path %s is produced by both %s and %s", where, mappedPath, prev, primaryPath)
					}
				} else {
					mappedOwners[mappedPath] = primaryPath
				}
				coveredMapped[mappedPath] = true
				mn, declared := t.byPath[mappedPath]
				declared = declared && mn.Kind == "file"
				mappedOnDisk := archFileExistsAt(c.root, mappedPath)
				pairKey := primaryPath + "\x00" + mappedPath
				if !primaryOnDisk {
					if declared || mappedOnDisk {
						c.rulef("architecture-relation", "%s: primary %s is missing; mapped file %s is orphaned and must be deleted with primary", where, primaryPath, mappedPath)
						reportedPairs[pairKey] = true
					}
					continue
				}
				if !declared {
					c.rulef("architecture-relation", "%s: primary %s exists but mapped file %s is missing from tree and must be recreated from primary", where, primaryPath, mappedPath)
					continue
				}
				if !mappedOnDisk {
					c.rulef("architecture-relation", "%s: primary %s exists but mapped file %s is missing; recreate it from primary", where, primaryPath, mappedPath)
				}
			}
		}
		// 反向扫描：primary 已从 tree/磁盘消失时，残存的 mapped 文件必须删除。
		for _, mp := range mappedPatterns {
			for _, mappedPath := range files {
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
					if fileSet[primaryPath] || archFileExistsAt(c.root, primaryPath) {
						anyExists = true
						break
					}
				}
				if anyExists {
					continue
				}
				foundPrimary := candidates[0]
				pairKey := foundPrimary + "\x00" + mappedPath
				if reportedPairs[pairKey] {
					continue
				}
				reportedPairs[pairKey] = true
				c.rulef("architecture-relation", "%s: primary %s is missing; mapped file %s is orphaned and must be deleted", where, foundPrimary, mappedPath)
			}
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
	t := c.loadArchTreeFromDoc(doc)
	files := c.archActualManagedFiles(t)
	fileSet := make(map[string]bool, len(files))
	for _, f := range files {
		fileSet[f] = true
	}
	findings := make([]ArchRelationFinding, 0)
	reported := map[string]bool{}
	add := func(f ArchRelationFinding) {
		key := f.Relation + "\x00" + f.Kind + "\x00" + f.Mapped
		if reported[key] {
			return
		}
		reported[key] = true
		findings = append(findings, f)
	}
	coveredMapped := map[string]bool{}
	for _, raw := range asList(doc["relations"]) {
		item, _ := asMap(raw)
		r := archRelation{
			ID:          stringValue(item["id"]),
			Description: stringValue(item["description"]),
			Primary:     stringValue(item["primary"]),
			Mapped:      archStringList(item["mapped"]),
		}
		primary, err := compileArchPattern(r.Primary, true)
		if err != nil || !archTemplateInApps(r.Primary) {
			continue
		}
		mappedPatterns := make([]*archPattern, 0, len(r.Mapped))
		for _, rawMapped := range r.Mapped {
			mp, err := compileArchPattern(rawMapped, false)
			if err != nil {
				continue
			}
			if !archTemplateInApps(rawMapped) {
				continue
			}
			if !archSameNameSet(primary.Names, mp.Names) {
				continue
			}
			mappedPatterns = append(mappedPatterns, mp)
		}
		for _, primaryPath := range files {
			caps, ok := primary.match(primaryPath)
			if !ok {
				continue
			}
			for _, mp := range mappedPatterns {
				mappedPath, err := mp.render(caps)
				if err != nil || !validRepoPath(mappedPath) {
					continue
				}
				coveredMapped[mappedPath] = true
				if fileSet[mappedPath] {
					continue
				}
				add(ArchRelationFinding{
					Relation: r.ID,
					Kind:     "mapped-missing",
					Primary:  primaryPath,
					Mapped:   mappedPath,
					Detail:   fmt.Sprintf("relation %s: primary %s exists but mapped file %s is missing; recreate it from primary", r.ID, primaryPath, mappedPath),
				})
			}
		}
		for _, mp := range mappedPatterns {
			for _, mappedPath := range files {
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
					if fileSet[primaryPath] {
						anyExists = true
						break
					}
				}
				if anyExists {
					continue
				}
				primaryPath := candidates[0]
				add(ArchRelationFinding{
					Relation: r.ID,
					Kind:     "orphan-mapped",
					Primary:  primaryPath,
					Mapped:   mappedPath,
					Detail:   fmt.Sprintf("relation %s: primary %s is missing; mapped file %s is orphaned and must be deleted", r.ID, primaryPath, mappedPath),
				})
			}
		}
	}
	return findings
}

// archActualManagedFiles 返回 apps 源码真实文件系统中未落入 ignore=git/all 子树的文件 path ID。
func (c *Checker) archActualManagedFiles(t *archTree) []string {
	ignored := make([]string, 0)
	for _, n := range t.ordered {
		if n.Ignore == "git" || n.Ignore == "all" {
			ignored = append(ignored, n.Path)
		}
	}
	out := make([]string, 0)
	appsRoot := filepath.Join(c.root, "apps")
	_ = filepath.WalkDir(appsRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, e := filepath.Rel(c.root, p)
		if e != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		for _, prefix := range ignored {
			if isArchPathWithin(rel, prefix) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		if d.IsDir() {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	sort.Strings(out)
	return out
}
