// audit_architecture 只读巡检 platform.architecture 的 apps 源码 tree 与真实文件系统的差异，
// 输出缺失节点、未声明条目、kind 不符、relations 双向完整性差异，并给出修复提示。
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

	"github.com/yourorg/web-seed/scripts/cmd/internal/check"
	"go.yaml.in/yaml/v4"
)

const contractRel = "contracts/platform/architecture.yaml"

type archProps struct {
	Description     string   `yaml:"description"`
	Kind            string   `yaml:"kind"`
	Fixed           bool     `yaml:"fixed"`
	Ignore          string   `yaml:"ignore"`
	Public          bool     `yaml:"public"`
	CanCreateFiles  bool     `yaml:"can_create_files"`
	FileNamePattern string   `yaml:"file_naming"`
	FileFormats     []string `yaml:"file_formats"`
	CanCreateDirs   bool     `yaml:"can_create_dirs"`
	DirNamePattern  string   `yaml:"dir_naming"`
	DirFileFormats  []string `yaml:"dir_file_formats"`
}

type archNode struct {
	ID       string     `yaml:"id"`
	Props    archProps  `yaml:"props"`
	Children []archNode `yaml:"children"`
	Path     string     `yaml:"-"`
	Ignored  bool       `yaml:"-"`
}

type contractDoc struct {
	Tree []archNode `yaml:"tree"`
}

type Drift struct {
	Kind       string // missing / undeclared / kind-mismatch / relation-mapped-missing / relation-orphan-mapped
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
		n.Ignored = inheritedIgnored || n.Props.Ignore == "git" || n.Props.Ignore == "all"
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
	if len(roots) != 1 || roots[0].ID != "apps" || roots[0].Props.Kind != "dir" {
		return nil, fmt.Errorf("architecture tree must contain exactly one root node apps (kind dir)")
	}

	var auditImplicitDir func(abs, rel string, rule *archNode)
	auditImplicitDir = func(abs, rel string, rule *archNode) {
		entries, err := os.ReadDir(abs)
		if err != nil {
			rep.add(Drift{Kind: "missing", Path: rel, Detail: fmt.Sprintf("read implicit dir: %v", err)})
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if name == ".gitkeep" {
				continue
			}
			childRel := rel + "/" + name
			if entry.IsDir() {
				if auditImplicitDirAllowed(rule, name) {
					auditImplicitDir(filepath.Join(abs, name), childRel, rule)
					continue
				}
			} else if auditImplicitDirFileAllowed(rule, name) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				rep.add(Drift{Kind: "undeclared", Path: childRel, Detail: err.Error()})
				continue
			}
			detail := fmt.Sprintf("actual file is outside inherited dir_file_formats %v; match the rule or declare the enclosing directory explicitly to add special files/rules", rule.Props.DirFileFormats)
			if info.IsDir() {
				detail = fmt.Sprintf("actual directory is outside inherited dir_naming %q; declare the enclosing directory explicitly to add a special subdirectory", rule.Props.DirNamePattern)
			}
			sug := suggestNode(childRel, info.IsDir(), rule)
			rep.add(Drift{Kind: "undeclared", Path: childRel, Detail: detail, Suggestion: sug})
		}
	}

	var checkNode func(abs, rel string, n *archNode)
	checkNode = func(abs, rel string, n *archNode) {
		if isIgnoredNode(n) {
			return
		}
		info, err := os.Stat(abs)
		if err != nil {
			rep.add(Drift{Kind: "missing", Path: rel, Detail: fmt.Sprintf("declared %s not found on disk", n.Props.Kind)})
			return
		}
		if n.Props.Kind == "dir" && !info.IsDir() {
			rep.add(Drift{Kind: "kind-mismatch", Path: rel, Detail: "declared dir but filesystem is file"})
			return
		}
		if n.Props.Kind == "file" && info.IsDir() {
			rep.add(Drift{Kind: "kind-mismatch", Path: rel, Detail: "declared file but filesystem is dir"})
			return
		}
		if n.Props.Kind != "dir" {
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
			if name == ".gitkeep" {
				// .gitkeep 不进入 tree、不参与任何 architecture 校验。
				continue
			}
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
			if info.IsDir() && auditImplicitDirAllowed(n, name) {
				auditImplicitDir(filepath.Join(abs, name), childRel, n)
				continue
			}
			// can_create_files=true 的目录按 file_naming/file_formats 隐式声明普通文件，无需在 tree 枚举。
			if !info.IsDir() && auditImplicitFileAllowed(n, name) {
				continue
			}
			detail := "actual entry is not declared in tree"
			if info.IsDir() && n.Props.CanCreateDirs {
				detail = fmt.Sprintf("actual directory does not match dir_naming %q and is not declared explicitly; declare it explicitly for a special directory", n.Props.DirNamePattern)
			} else if !info.IsDir() && n.Props.CanCreateFiles {
				detail = fmt.Sprintf("actual file does not match file_naming %q/file_formats %v and is not declared explicitly; match the rule or declare it explicitly as a special file", n.Props.FileNamePattern, n.Props.FileFormats)
			}
			sug := suggestNode(childRel, info.IsDir(), n)
			rep.add(Drift{Kind: "undeclared", Path: childRel, Detail: detail, Suggestion: sug})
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
			rep.add(Drift{Kind: "missing", Path: rel + "/" + name, Detail: fmt.Sprintf("declared %s not found on disk", child.Props.Kind)})
		}
	}

	checkNode(filepath.Join(root, "apps"), "apps", &roots[0])
	for _, f := range check.ArchitectureRelationFindings(root) {
		kind := "relation-orphan-mapped"
		if f.Kind == "mapped-missing" {
			kind = "relation-mapped-missing"
		}
		rep.add(Drift{Kind: kind, Path: f.Mapped, Detail: f.Detail})
	}
	return rep, nil
}

// auditImplicitFileAllowed 判断 can_create_files 目录下的实际文件是否被 file_naming/file_formats 规则隐式覆盖。
func auditImplicitFileAllowed(parent *archNode, name string) bool {
	if parent == nil || !parent.Props.CanCreateFiles {
		return false
	}
	if parent.Props.FileNamePattern == "" || len(parent.Props.FileFormats) == 0 {
		return false
	}
	re, err := regexp.Compile(parent.Props.FileNamePattern)
	if err != nil || !re.MatchString(name) {
		return false
	}
	for _, f := range parent.Props.FileFormats {
		if formatMatches(name, f) {
			return true
		}
	}
	return false
}

func auditImplicitDirAllowed(parent *archNode, name string) bool {
	if parent == nil || !parent.Props.CanCreateDirs || parent.Props.DirNamePattern == "" || len(parent.Props.DirFileFormats) == 0 {
		return false
	}
	re, err := regexp.Compile(parent.Props.DirNamePattern)
	return err == nil && re.MatchString(name)
}

func auditImplicitDirFileAllowed(rule *archNode, name string) bool {
	if rule == nil || len(rule.Props.DirFileFormats) == 0 {
		return false
	}
	for _, f := range rule.Props.DirFileFormats {
		if formatMatches(name, f) {
			return true
		}
	}
	return false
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
	kind := "file"
	if isDir {
		kind = "dir"
	}
	props := fmt.Sprintf("description: %s, kind: %s, fixed: false, ignore: none, public: false", quoteYAML("待补充：说明 "+rel+" 的职责边界与内容约束"), kind)
	if isDir {
		props += ", can_create_files: false, can_create_dirs: false"
	}
	yamlText := "- id: " + name + "\n  props: { " + props + " }\n"
	sug := &Suggestion{YAML: yamlText}
	if parent == nil {
		return sug
	}
	if isDir {
		if !parent.Props.CanCreateDirs {
			sug.Warning = fmt.Sprintf("parent %s has can_create_dirs=false; declare the directory explicitly instead of widening the parent rule", parent.Path)
		} else if parent.Props.DirNamePattern != "" {
			if re, err := regexp.Compile(parent.Props.DirNamePattern); err == nil && !re.MatchString(name) {
				sug.Warning = fmt.Sprintf("dir name %q does not match parent dir_naming %q", name, parent.Props.DirNamePattern)
			}
		}
		return sug
	}
	if !parent.Props.CanCreateFiles {
		sug.Warning = fmt.Sprintf("parent %s has can_create_files=false; declare this special file explicitly instead of widening the parent rule", parent.Path)
		return sug
	}
	if parent.Props.FileNamePattern != "" {
		if re, err := regexp.Compile(parent.Props.FileNamePattern); err == nil && !re.MatchString(name) {
			sug.Warning = fmt.Sprintf("file name %q does not match parent file_naming %q; declare this special file explicitly instead of widening the rule", name, parent.Props.FileNamePattern)
			return sug
		}
	}
	if len(parent.Props.FileFormats) > 0 {
		ok := false
		for _, f := range parent.Props.FileFormats {
			if formatMatches(name, f) {
				ok = true
				break
			}
		}
		if !ok {
			sug.Warning = fmt.Sprintf("file name %q does not match parent file_formats %v; declare this special file explicitly instead of widening the rule", name, parent.Props.FileFormats)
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
