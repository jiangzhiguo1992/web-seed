// audit_architecture 只读巡检 platform.architecture 的 tree 与真实文件系统的差异，
// 输出缺失节点、未声明条目、kind 不符，并给出可直接粘贴到契约的节点建议。
// 本命令不修改任何文件；契约源的更新仍由人工完成并交给 contract-check 校验。
package main

import (
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

const contractRel = "contracts/platform/architecture.yaml"

type archNode struct {
	ID              string     `yaml:"id"`
	Description     string     `yaml:"description"`
	Kind            string     `yaml:"kind"`
	Fixed           bool       `yaml:"fixed"`
	Ignore          string     `yaml:"ignore"`
	Public          bool       `yaml:"public"`
	Role            string     `yaml:"role"`
	CanCreateFiles  bool       `yaml:"can_create_files"`
	FileNamePattern string     `yaml:"file_naming"`
	FileFormats     []string   `yaml:"file_formats"`
	CanCreateDirs   bool       `yaml:"can_create_dirs"`
	DirNamePattern  string     `yaml:"dir_naming"`
	DirFileFormats  []string   `yaml:"dir_file_formats"`
	Children        []archNode `yaml:"children"`
	Path            string     `yaml:"-"`
	Ignored         bool       `yaml:"-"`
}

type contractDoc struct {
	Tree []archNode `yaml:"tree"`
}

type Drift struct {
	Kind       string // missing / undeclared / kind-mismatch
	Path       string
	Detail     string
	Suggestion *Suggestion
}

type Suggestion struct {
	YAML    string
	Warning string
}

type Report struct {
	Declared int
	Drifts   []Drift
}

func (r *Report) add(d Drift) { r.Drifts = append(r.Drifts, d) }

func loadTree(root string) ([]archNode, map[string]*archNode, error) {
	raw, err := os.ReadFile(filepath.Join(root, contractRel))
	if err != nil {
		return nil, nil, err
	}
	var doc contractDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, err
	}
	byPath := map[string]*archNode{}
	var walk func(n *archNode, parent string, inheritedIgnored bool)
	walk = func(n *archNode, parent string, inheritedIgnored bool) {
		n.Path = n.ID
		if parent != "" {
			n.Path = parent + "/" + n.ID
		}
		n.Ignored = inheritedIgnored || n.Ignore == "git" || n.Ignore == "all"
		byPath[n.Path] = n
		for i := range n.Children {
			walk(&n.Children[i], n.Path, n.Ignored)
		}
	}
	for i := range doc.Tree {
		walk(&doc.Tree[i], "", false)
	}
	return doc.Tree, byPath, nil
}

func isIgnoredNode(n *archNode) bool { return n != nil && n.Ignored }

func parentPath(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}

func audit(root string) (*Report, error) {
	roots, byPath, err := loadTree(root)
	if err != nil {
		return nil, err
	}
	rep := &Report{Declared: len(byPath)}

	var checkNode func(abs, rel string, n *archNode)
	checkNode = func(abs, rel string, n *archNode) {
		if isIgnoredNode(n) {
			return
		}
		info, err := os.Stat(abs)
		if err != nil {
			rep.add(Drift{Kind: "missing", Path: rel, Detail: fmt.Sprintf("declared %s not found on disk", n.Kind)})
			return
		}
		if n.Kind == "dir" && !info.IsDir() {
			rep.add(Drift{Kind: "kind-mismatch", Path: rel, Detail: "declared dir but filesystem is file"})
			return
		}
		if n.Kind == "file" && info.IsDir() {
			rep.add(Drift{Kind: "kind-mismatch", Path: rel, Detail: "declared file but filesystem is dir"})
			return
		}
		if n.Kind != "dir" {
			return
		}
		entries, err := os.ReadDir(abs)
		if err != nil {
			rep.add(Drift{Kind: "missing", Path: rel, Detail: fmt.Sprintf("read dir: %v", err)})
			return
		}
		declared := map[string]*archNode{}
		for i := range n.Children {
			declared[n.Children[i].ID] = &n.Children[i]
		}
		actual := map[string]bool{}
		for _, entry := range entries {
			name := entry.Name()
			actual[name] = true
			childRel := rel + "/" + name
			if cn, ok := declared[name]; ok {
				checkNode(filepath.Join(abs, name), childRel, cn)
				continue
			}
			info, err := entry.Info()
			if err != nil {
				rep.add(Drift{Kind: "undeclared", Path: childRel, Detail: err.Error()})
				continue
			}
			sug := suggestNode(childRel, info.IsDir(), n)
			rep.add(Drift{Kind: "undeclared", Path: childRel, Detail: "actual entry is not declared in tree", Suggestion: sug})
		}
		var missing []string
		for name := range declared {
			if !actual[name] {
				missing = append(missing, name)
			}
		}
		sort.Strings(missing)
		for _, name := range missing {
			child := declared[name]
			if isIgnoredNode(child) {
				continue
			}
			rep.add(Drift{Kind: "missing", Path: rel + "/" + name, Detail: fmt.Sprintf("declared %s not found on disk", child.Kind)})
		}
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	rootDeclared := map[string]*archNode{}
	for i := range roots {
		rootDeclared[roots[i].ID] = &roots[i]
	}
	actualRoot := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		actualRoot[name] = true
		if n, ok := rootDeclared[name]; ok {
			checkNode(filepath.Join(root, name), name, n)
			continue
		}
		info, err := entry.Info()
		if err != nil {
			rep.add(Drift{Kind: "undeclared", Path: name, Detail: err.Error()})
			continue
		}
		rep.add(Drift{Kind: "undeclared", Path: name, Detail: "actual root entry is not declared in tree", Suggestion: suggestNode(name, info.IsDir(), nil)})
	}
	var missingRoot []string
	for name := range rootDeclared {
		if !actualRoot[name] {
			missingRoot = append(missingRoot, name)
		}
	}
	sort.Strings(missingRoot)
	for _, name := range missingRoot {
		n := rootDeclared[name]
		if isIgnoredNode(n) {
			continue
		}
		rep.add(Drift{Kind: "missing", Path: name, Detail: fmt.Sprintf("declared %s not found on disk", n.Kind)})
	}
	return rep, nil
}

func guessRole(rel string, isDir bool) string {
	if isDir {
		return "directory"
	}
	name := path.Base(rel)
	ext := strings.ToLower(filepath.Ext(name))
	if name == ".gitkeep" {
		return "placeholder"
	}
	if strings.HasPrefix(rel, "contracts/") && ext == ".yaml" {
		return "contract"
	}
	switch ext {
	case ".md":
		return "doc"
	case ".sh":
		return "script"
	case ".go":
		if strings.HasSuffix(name, "_test.go") {
			return "test"
		}
		return "source"
	case ".ts", ".tsx", ".vue", ".js", ".jsx", ".mjs", ".cjs":
		if strings.HasSuffix(name, ".config.ts") || name == "vite.config.ts" || name == "playwright.config.ts" {
			return "config"
		}
		if regexp.MustCompile(`\.(test|spec)\.[^.]+$`).MatchString(name) || strings.Contains(rel, "/e2e/") || strings.Contains(rel, "/testing/") {
			return "test"
		}
		return "source"
	case ".yaml", ".yml", ".json", ".mod", ".sum", ".lock", ".toml":
		return "config"
	case ".css", ".html", ".svg", ".png":
		return "asset"
	default:
		return "config"
	}
}

func formatMatches(name, format string) bool {
	if strings.HasPrefix(format, ".") {
		return strings.HasSuffix(name, format)
	}
	return name == format
}

// suggestNode 根据父目录的增长规则生成保守的建议节点与违规提示。
func suggestNode(rel string, isDir bool, parent *archNode) *Suggestion {
	name := path.Base(rel)
	role := guessRole(rel, isDir)
	kind := "file"
	if isDir {
		kind = "dir"
	}
	var b strings.Builder
	b.WriteString("- id: " + quoteYAML(name) + "\n")
	b.WriteString("  description: " + quoteYAML("待补充：说明 "+rel+" 的职责边界与内容约束") + "\n")
	b.WriteString("  kind: " + kind + "\n")
	b.WriteString("  fixed: false\n")
	b.WriteString("  ignore: none\n")
	b.WriteString("  public: false\n")
	b.WriteString("  role: " + role + "\n")
	if isDir {
		b.WriteString("  can_create_files: false\n")
		b.WriteString("  can_create_dirs: false\n")
	}
	sug := &Suggestion{YAML: b.String()}
	if parent == nil {
		return sug
	}
	if isDir {
		if !parent.CanCreateDirs {
			sug.Warning = fmt.Sprintf("parent %s has can_create_dirs=false; widen the parent rule before adding a directory", parent.Path)
		} else if parent.DirNamePattern != "" {
			if re, err := regexp.Compile(parent.DirNamePattern); err == nil && !re.MatchString(name) {
				sug.Warning = fmt.Sprintf("dir name %q does not match parent dir_naming %q", name, parent.DirNamePattern)
			}
		}
		return sug
	}
	if !parent.CanCreateFiles {
		sug.Warning = fmt.Sprintf("parent %s has can_create_files=false; widen the parent rule before adding a file", parent.Path)
		return sug
	}
	if parent.FileNamePattern != "" {
		if re, err := regexp.Compile(parent.FileNamePattern); err == nil && !re.MatchString(name) {
			sug.Warning = fmt.Sprintf("file name %q does not match parent file_naming %q", name, parent.FileNamePattern)
			return sug
		}
	}
	if len(parent.FileFormats) > 0 {
		ok := false
		for _, f := range parent.FileFormats {
			if formatMatches(name, f) {
				ok = true
				break
			}
		}
		if !ok {
			sug.Warning = fmt.Sprintf("file name %q does not match parent file_formats %v", name, parent.FileFormats)
		}
	}
	return sug
}

func quoteYAML(s string) string {
	return fmt.Sprintf("%q", s)
}

func printReport(w *os.File, rep *Report) {
	fmt.Fprintf(w, "architecture tree audit (read-only)\ncontract: %s\ndeclared nodes: %d\ndrift: %d\n", contractRel, rep.Declared, len(rep.Drifts))
	for _, d := range rep.Drifts {
		fmt.Fprintf(w, "\n[%s] %s: %s\n", d.Kind, d.Path, d.Detail)
		if d.Suggestion != nil {
			if d.Suggestion.Warning != "" {
				fmt.Fprintf(w, "warning: %s\n", d.Suggestion.Warning)
			}
			fmt.Fprintf(w, "suggested node:\n%s", d.Suggestion.YAML)
		}
	}
}

func main() {
	root := flag.String("root", "../..", "repo root")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "audit_architecture:", err)
		os.Exit(1)
	}
	rep, err := audit(abs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "audit_architecture:", err)
		os.Exit(1)
	}
	printReport(os.Stdout, rep)
	if len(rep.Drifts) > 0 {
		os.Exit(1)
	}
}
