package check

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// ---------- 构造 platform.architecture 测试文档的辅助函数 ----------

func archTestNode(id, kind string) map[string]any {
	props := map[string]any{
		"description": "测试节点用途说明",
		"kind":        kind,
		"fixed":       false,
		"ignore":      "none",
		"public":      true,
	}
	if kind == "dir" {
		props["can_create_files"] = false
		props["can_create_dirs"] = false
	}
	return map[string]any{"id": id, "props": props}
}

func archProps(n map[string]any) map[string]any {
	p, _ := n["props"].(map[string]any)
	return p
}

func archSet(n map[string]any, kv ...any) map[string]any {
	for i := 0; i+1 < len(kv); i += 2 {
		key := kv[i].(string)
		value := kv[i+1]
		switch key {
		case "id":
			n["id"] = value
		case "props":
			n["props"] = value
		case "children":
			n["children"] = value
		default:
			archProps(n)[key] = value
		}
	}
	return n
}

func archChildren(n map[string]any, children ...map[string]any) map[string]any {
	list := make([]any, 0, len(children))
	for _, c := range children {
		list = append(list, c)
	}
	n["children"] = list
	return n
}

// archAppsTree 把子节点包在唯一的 apps 根节点下（tree 只允许约束 apps 源码目录）。
func archAppsTree(children ...map[string]any) []map[string]any {
	return []map[string]any{archChildren(archTestNode("apps", "dir"), children...)}
}

func archDoc(tree []map[string]any, relations, deps []map[string]any) map[string]any {
	tlist := make([]any, 0, len(tree))
	for _, n := range tree {
		tlist = append(tlist, n)
	}
	doc := map[string]any{"tree": tlist}
	if relations != nil {
		list := make([]any, 0, len(relations))
		for _, r := range relations {
			list = append(list, r)
		}
		doc["relations"] = list
	}
	if deps != nil {
		list := make([]any, 0, len(deps))
		for _, d := range deps {
			list = append(list, d)
		}
		doc["dependencies"] = list
	}
	return doc
}

func archRel(id, primary string, mapped ...string) map[string]any {
	list := make([]any, 0, len(mapped))
	for _, m := range mapped {
		list = append(list, m)
	}
	return map[string]any{
		"id": id, "description": "测试关系说明", "primary": primary, "mapped": list,
	}
}

func archDep(id string, children ...map[string]any) map[string]any {
	node := map[string]any{"id": id, "description": "测试依赖说明"}
	if len(children) > 0 {
		archChildren(node, children...)
	}
	return node
}

type archTrie struct {
	children map[string]*archTrie
	file     bool
}

// archFileTree 根据文件路径构造 tree 夹具（自动补齐中间目录节点）。
func archFileTree(paths ...string) []map[string]any {
	root := &archTrie{children: map[string]*archTrie{}}
	for _, p := range paths {
		cur := root
		parts := strings.Split(p, "/")
		for i, part := range parts {
			next := cur.children[part]
			if next == nil {
				next = &archTrie{children: map[string]*archTrie{}}
				cur.children[part] = next
			}
			cur = next
			if i == len(parts)-1 {
				cur.file = true
			}
		}
	}
	var build func(t *archTrie) []map[string]any
	build = func(t *archTrie) []map[string]any {
		names := make([]string, 0, len(t.children))
		for name := range t.children {
			names = append(names, name)
		}
		sort.Strings(names)
		out := make([]map[string]any, 0, len(names))
		for _, name := range names {
			child := t.children[name]
			kind := "dir"
			if child.file {
				kind = "file"
			}
			node := archTestNode(name, kind)
			if kind == "dir" {
				archChildren(node, build(child)...)
			}
			out = append(out, node)
		}
		return out
	}
	return build(root)
}

func archTreeOf(doc map[string]any) *archTree {
	c := &Checker{}
	return c.loadArchTreeFromDoc(doc)
}

func checkArchTreeFixture(t *testing.T, root string, doc map[string]any) []string {
	t.Helper()
	c := &Checker{root: root}
	c.checkArchTree(c.loadArchTreeFromDoc(doc))
	return c.errs
}

func checkArchGrowthFixture(t *testing.T, doc map[string]any) []string {
	t.Helper()
	c := &Checker{}
	c.checkArchGrowth(c.loadArchTreeFromDoc(doc))
	return c.errs
}

func checkArchRelationsFixture(t *testing.T, root string, doc map[string]any) []string {
	t.Helper()
	c := &Checker{root: root}
	tr := c.loadArchTreeFromDoc(doc)
	c.checkArchRelations(tr, doc)
	return c.errs
}

func checkArchDepsFixture(t *testing.T, root string, doc map[string]any) ([]string, []archDependency) {
	t.Helper()
	c := &Checker{root: root}
	tr := c.loadArchTreeFromDoc(doc)
	deps := c.checkArchDependencyDefs(tr, doc)
	return c.errs, deps
}

func checkArchImportsFixture(t *testing.T, root string, doc map[string]any) []string {
	t.Helper()
	c := &Checker{root: root}
	tr := c.loadArchTreeFromDoc(doc)
	deps := c.checkArchDependencyDefs(tr, doc)
	c.errs = nil
	c.checkArchImports(tr, deps)
	return c.errs
}

func archWriteFiles(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		body := "x\n"
		switch filepath.Ext(p) {
		case ".go":
			body = "package fixture\n"
		case ".ts", ".vue":
			body = "export {}\n"
		}
		writeCapFile(t, root, p, body)
	}
}

// ---------- tree / ignore ----------

func TestArchitectureTreeValidAndUndeclared(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/a.go", "package src\n")
	tree := archAppsTree(
		archChildren(archTestNode("src", "dir"),
			archTestNode("a.go", "file"),
		),
	)
	doc := archDoc(tree, nil, nil)
	if errs := checkArchTreeFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid tree fixture reported: %v", errs)
	}
	writeCapFile(t, root, "apps/src/ghost.go", "package src\n")
	writeCapFile(t, root, "apps/unexpected.txt", "x\n")
	errs := checkArchTreeFixture(t, root, doc)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"[architecture-tree]", "apps/src/ghost.go", "apps/unexpected.txt"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, got)
		}
	}
}

func TestArchitectureTreeRequiresAppsRoot(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "README.md", "# x\n")
	writeCapFile(t, root, "apps/a.txt", "x\n")
	c := &Checker{root: root}
	bad := c.loadArchTreeFromDoc(archDoc([]map[string]any{archTestNode("README.md", "file")}, nil, nil))
	c.checkArchTree(bad)
	if !strings.Contains(strings.Join(c.errs, "\n"), "tree must contain exactly one root node apps") {
		t.Fatalf("non-apps root must be rejected: %v", c.errs)
	}
	// apps 之外的仓库条目不再被 tree 约束；apps 根节点为唯一允许的根。
	writeCapFile(t, root, "docs/guide.md", "# x\n")
	valid := archDoc(archAppsTree(archTestNode("a.txt", "file")), nil, nil)
	if errs := checkArchTreeFixture(t, root, valid); len(errs) != 0 {
		t.Fatalf("non-apps repository entries must not be reported: %v", errs)
	}
}

func TestArchitectureTreeMissingWrongKind(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/a.go", "package src\n")
	writeCapFile(t, root, "apps/LICENSE", "MIT\n")
	tree := archAppsTree(
		archChildren(archSet(archTestNode("src", "dir"), "fixed", true),
			archTestNode("missing.go", "file"),
			archTestNode("a.go", "dir"),
		),
		archTestNode("LICENSE", "file"),
		archTestNode("ghost", "file"),
	)
	errs := checkArchTreeFixture(t, root, archDoc(tree, nil, nil))
	got := strings.Join(errs, "\n")
	for _, want := range []string{
		"[architecture-tree]", "missing.go", "does not exist",
		"declared apps/src/a.go as dir", "apps/ghost does not exist",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureTreeDuplicateIDAndInvalidName(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/a/b", "")
	tree := archAppsTree(
		archChildren(archTestNode("a", "dir"),
			archTestNode("b", "file"), archTestNode("b", "file"),
		),
		archChildren(archTestNode("bad/name", "dir")),
	)
	got := strings.Join(checkArchTreeFixture(t, root, archDoc(tree, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-tree]") || !strings.Contains(got, "duplicate sibling id") || !strings.Contains(got, "invalid id") {
		t.Fatalf("duplicate/invalid tree node not reported: %s", got)
	}
}

func TestArchitectureIgnoreModesAndFixed(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/a.txt", "x")
	writeCapFile(t, root, "apps/node_modules/x.js", "x")
	// ignore=all 的目录可以缺席/跳过子树；fixed 节点必须 ignore=none。
	tree := archAppsTree(
		archSet(archTestNode("a.txt", "file"), "fixed", true),
		archChildren(archSet(archTestNode("node_modules", "dir"), "ignore", "all")),
	)
	doc := archDoc(tree, nil, nil)
	if errs := checkArchTreeFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid ignore/fixed fixture reported: %v", errs)
	}
	c := &Checker{root: root}
	tr := c.loadArchTreeFromDoc(doc)
	c.checkArchIgnore(tr)
	if len(c.errs) != 0 {
		t.Fatalf("valid ignore/fixed fixture reported by ignore rule: %v", c.errs)
	}
	// fixed 不允许 ignore=all。
	bad := archDoc(archAppsTree(
		archSet(archTestNode("a.txt", "file"), "fixed", true, "ignore", "all"),
		archTestNode("node_modules", "dir"),
	), nil, nil)
	c2 := &Checker{root: root}
	tr2 := c2.loadArchTreeFromDoc(bad)
	c2.checkArchTree(tr2)
	c2.checkArchIgnore(tr2)
	got := strings.Join(c2.errs, "\n")
	for _, want := range []string{"[architecture-ignore]", "fixed node apps/a.txt must have ignore none"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureFixedMissing(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "apps"), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := archDoc(archAppsTree(archSet(archTestNode("README.md", "file"), "fixed", true)), nil, nil)
	errs := checkArchTreeFixture(t, root, doc)
	if !strings.Contains(strings.Join(errs, "\n"), "[architecture-tree]") || !strings.Contains(strings.Join(errs, "\n"), "apps/README.md does not exist") {
		t.Fatalf("missing fixed path not reported: %v", errs)
	}
}

// ---------- growth ----------

func TestArchitectureGrowthFileRules(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/ok.go", "package src\n")
	writeCapFile(t, root, "apps/src/special.txt", "x\n")
	src := archSet(archTestNode("src", "dir"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]go$",
		"file_formats", []string{".go"},
	)
	archChildren(src, archTestNode("ok.go", "file"), archTestNode("special.txt", "file"))
	doc := archDoc(archAppsTree(src), nil, nil)
	c := &Checker{root: root}
	tr := c.loadExpandedArchTree(doc)
	c.checkArchTree(tr)
	c.checkArchGrowth(tr)
	if len(c.errs) != 0 {
		t.Fatalf("explicit special files outside parent rule must be allowed: %v", c.errs)
	}

	// 未显式声明且不命中规则的文件由 architecture-tree 拒绝，不允许用 .gitkeep 等名字绕过规则。
	writeCapFile(t, root, "apps/src/Bad-Name.go", "package src\n")
	writeCapFile(t, root, "apps/src/extra.txt", "x\n")
	c2 := &Checker{root: root}
	tr2 := c2.loadExpandedArchTree(doc)
	c2.checkArchTree(tr2)
	c2.checkArchGrowth(tr2)
	got := strings.Join(c2.errs, "\n")
	for _, want := range []string{"[architecture-tree]", "apps/src/Bad-Name.go", "apps/src/extra.txt"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "[architecture-growth]") {
		t.Fatalf("explicit special file must not trigger growth rule: %s", got)
	}
}

func TestArchitectureGrowthRequiredFieldsAndForbiddenWhenFalse(t *testing.T) {
	missing := archTestNode("src", "dir")
	delete(archProps(missing), "can_create_files")
	doc := archDoc([]map[string]any{missing}, nil, nil)
	got := strings.Join(checkArchGrowthFixture(t, doc), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "must declare can_create_files") {
		t.Fatalf("missing can_create_files not reported: %s", got)
	}
	bad := archSet(archTestNode("src", "dir"), "can_create_files", false, "file_formats", []string{".go"})
	got = strings.Join(checkArchGrowthFixture(t, archDoc([]map[string]any{bad}, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "must not declare file_naming/file_formats") {
		t.Fatalf("forbidden field when can_create_files=false not reported: %s", got)
	}
	bad2 := archSet(archTestNode("src", "dir"), "can_create_dirs", true)
	got = strings.Join(checkArchGrowthFixture(t, archDoc([]map[string]any{bad2}, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "requires dir_naming") {
		t.Fatalf("missing dir_naming not reported: %s", got)
	}
}

func TestArchitectureImplicitDirsAndSpecialExplicit(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/modules/account/account.go", "package account\n")
	writeCapFile(t, root, "apps/src/modules/other/x.go", "package other\n")
	writeCapFile(t, root, "apps/src/modules/Special/settings.json", "{}")
	writeCapFile(t, root, "apps/src/modules/.gitkeep", "")
	writeCapFile(t, root, "apps/src/modules/account/.gitkeep", "")
	modules := archSet(archTestNode("modules", "dir"),
		"can_create_dirs", true,
		"dir_naming", "^[a-z][a-z0-9_]*$",
		"dir_file_formats", []string{".go"},
	)
	// Special 是显式声明的特殊目录，可位于 dir_naming 规则之外，也是独立规则域边界：
	// 父目录 dir_file_formats 只允许 .go，但 Special 自身规则允许 .json，不应被父域误伤。
	archChildren(modules, archChildren(archSet(archTestNode("Special", "dir"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]json$",
		"file_formats", []string{".json"},
	)))
	doc := archDoc(archAppsTree(archChildren(archTestNode("src", "dir"), modules)), nil, nil)
	c := &Checker{root: root}
	tr := c.loadExpandedArchTree(doc)
	c.checkArchTree(tr)
	c.checkArchGrowth(tr)
	if len(c.errs) != 0 {
		t.Fatalf("rule-covered implicit dirs/files and explicit special dir should pass: %v", c.errs)
	}
	if n := tr.byPath["apps/src/modules/account/account.go"]; n == nil || !n.Implicit {
		t.Fatalf("module dir/file must be expanded implicitly: %+v", n)
	}
	// account 不再需要在 tree 中声明；依赖节点仍可引用其隐式目录 path ID。
	deps := c.checkArchDependencyDefs(tr, archDoc(nil, nil, []map[string]any{
		archDep("apps/src/modules/account"),
		archDep("apps/src/modules/other"),
		archDep("apps/src/modules/Special"),
	}))
	if len(c.errs) != 0 || len(deps) != 3 {
		t.Fatalf("implicit module dir should be a valid dependency scope: %v", c.errs)
	}
	if _, ok := tr.byPath["apps/src/modules/.gitkeep"]; ok {
		t.Fatal(".gitkeep must not be expanded into tree")
	}

	writeCapFile(t, root, "apps/src/modules/Bad-Name/x.go", "package bad\n")
	writeCapFile(t, root, "apps/src/modules/other/bad.md", "# x\n")
	c2 := &Checker{root: root}
	tr2 := c2.loadExpandedArchTree(doc)
	c2.checkArchTree(tr2)
	c2.checkArchGrowth(tr2)
	got := strings.Join(c2.errs, "\n")
	for _, want := range []string{
		"[architecture-tree]", "apps/src/modules/Bad-Name", "does not match dir_naming",
		"apps/src/modules/other/bad.md", "outside inherited dir_file_formats",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureExplicitDirectoryPromotesOutOfRuleZone(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/modules/account/README.md", "# account\n")
	modules := archSet(archTestNode("modules", "dir"),
		"can_create_dirs", true,
		"dir_naming", "^[a-z][a-z0-9_]*$",
		"dir_file_formats", []string{".go"},
	)
	// account 由规则隐式覆盖，README.md 不在 dir_file_formats 内：报错并提示显式提升目录。
	implicitDoc := archDoc(archAppsTree(archChildren(archTestNode("src", "dir"), modules)), nil, nil)
	c := &Checker{root: root}
	tr := c.loadExpandedArchTree(implicitDoc)
	c.checkArchTree(tr)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"apps/src/modules/account/README.md",
		"outside inherited dir_file_formats",
		"declare directory apps/src/modules/account explicitly",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// 显式声明 account 目录后成为独立规则域：不再受 modules 的 [.go] 限制，可声明自己的 .md 规则。
	explicitAccount := archChildren(archSet(archTestNode("account", "dir"),
		"can_create_files", true,
		"file_naming", "^[A-Za-z][A-Za-z0-9_.-]*[.]md$",
		"file_formats", []string{".md"},
	))
	archChildren(modules, explicitAccount)
	c2 := &Checker{root: root}
	tr2 := c2.loadExpandedArchTree(implicitDoc)
	c2.checkArchTree(tr2)
	c2.checkArchGrowth(tr2)
	if len(c2.errs) != 0 {
		t.Fatalf("explicitly promoted directory must be its own rule zone: %v", c2.errs)
	}
	if n := tr2.byPath["apps/src/modules/account/README.md"]; n == nil || !n.Implicit {
		t.Fatalf("README.md should be implicit inside explicit account dir: %+v", n)
	}
}

func TestArchitectureGitkeepIgnoredAndForbiddenInTree(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/.gitkeep", "")
	writeCapFile(t, root, "apps/src/.DS_Store", "finder metadata")
	writeCapFile(t, root, "apps/src/ok.go", "package src\n")
	dir := archSet(archTestNode("src", "dir"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]go$",
		"file_formats", []string{".go"},
	)
	doc := archDoc(archAppsTree(dir), nil, nil)
	c := &Checker{root: root}
	tr := c.loadExpandedArchTree(doc)
	c.checkArchTree(tr)
	if len(c.errs) != 0 {
		t.Fatalf(".gitkeep and .DS_Store must be ignored by tree/expansion checks: %v", c.errs)
	}
	if _, ok := tr.byPath["apps/src/.gitkeep"]; ok {
		t.Fatal(".gitkeep must not be counted in expanded tree")
	}
	if _, ok := tr.byPath["apps/src/.DS_Store"]; ok {
		t.Fatal(".DS_Store must not be counted in expanded tree")
	}
	// tree 中显式声明 .gitkeep 必须报错。
	badDir := archSet(archTestNode("src", "dir"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]go$",
		"file_formats", []string{".go"},
	)
	archChildren(badDir, archTestNode(".gitkeep", "file"))
	badDoc := archDoc(archAppsTree(badDir), nil, nil)
	c2 := &Checker{root: root}
	tr2 := c2.loadExpandedArchTree(badDoc)
	c2.checkArchTree(tr2)
	got := strings.Join(c2.errs, "\n")
	if !strings.Contains(got, "[architecture-tree]") || !strings.Contains(got, "must not be declared in tree") {
		t.Fatalf("explicit .gitkeep in tree must be rejected: %s", got)
	}
}

func TestArchitectureGrowthFileMustNotHaveDirFields(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "a.go", "package a\n")
	f := archSet(archTestNode("a.go", "file"), "can_create_files", false)
	got := strings.Join(checkArchGrowthFixture(t, archDoc([]map[string]any{f}, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "must not declare directory field can_create_files") {
		t.Fatalf("file directory fields not reported: %s", got)
	}
}

// ---------- public ----------

func TestArchitecturePublicFileAndDirAccess(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "src/a/main.ts", "import { b } from '../b/lib'\nconsole.log(b)\n")
	writeCapFile(t, root, "src/b/lib.ts", "export const b = 1\n")
	writeCapFile(t, root, "src/b/local.ts", "export const c = 1\n")
	writeCapFile(t, root, "src/b/same.ts", "import { c } from './local'\nconsole.log(c)\n")
	aDir := archSet(archTestNode("src", "dir"), "public", true)
	aDir = archChildren(aDir,
		archChildren(archTestNode("a", "dir"), archTestNode("main.ts", "file")),
		archChildren(archSet(archTestNode("b", "dir"), "public", false),
			archSet(archTestNode("lib.ts", "file"), "public", false),
			archSet(archTestNode("local.ts", "file"), "public", false),
			archTestNode("same.ts", "file"),
		),
	)
	doc := archDoc([]map[string]any{aDir}, nil, nil)
	c := &Checker{root: root}
	tr := c.loadArchTreeFromDoc(doc)
	c.archCheckPublic(tr, "src/a/main.ts", "src/b/lib.ts", false, "x")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[architecture-public]") || !strings.Contains(got, "non-public") {
		t.Fatalf("non-public target not reported: %s", got)
	}
	// 同目录访问不受 public=false 限制。
	c2 := &Checker{root: root}
	c2.archCheckPublic(tr, "src/b/same.ts", "src/b/local.ts", false, "x")
	if len(c2.errs) != 0 {
		t.Fatalf("same-directory access must be allowed: %v", c2.errs)
	}
	tr2 := c.loadArchTreeFromDoc(doc)
	c3 := &Checker{root: root}
	c3.archCheckPublic(tr2, "src/a/main.ts", "src/b/lib.ts", false, "x")
	if len(c3.errs) == 0 {
		t.Fatal("expected public violation for private dir")
	}
}

func TestArchitecturePublicDirectoryFlagForGoImport(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "apps/api/pkg/main.go", "package pkg\n\nimport \"example.com/demo/internal/x\"\n\nvar _ = x.V\n")
	writeCapFile(t, root, "apps/api/internal/x/x.go", "package x\n\nconst V = 1\n")
	tree := archAppsTree(
		archChildren(archTestNode("api", "dir"),
			archTestNode("go.mod", "file"),
			archChildren(archTestNode("pkg", "dir"), archTestNode("main.go", "file")),
			archChildren(archSet(archTestNode("internal", "dir"), "public", false),
				archChildren(archSet(archTestNode("x", "dir"), "public", true), archTestNode("x.go", "file")),
			),
		),
	)
	doc := archDoc(tree, nil, []map[string]any{
		archDep("apps/api"),
	})
	got := strings.Join(checkArchImportsFixture(t, root, doc), "\n")
	if !strings.Contains(got, "[architecture-public]") || !strings.Contains(got, "non-public directory apps/api/internal") {
		t.Fatalf("non-public Go package path not reported: %s", got)
	}
}

// ---------- news relations ----------

func TestArchitectureRelationCaseFilters(t *testing.T) {
	cases := map[string]string{
		"pascal": "FooBarBaz",
		"camel":  "fooBarBaz",
		"snake":  "foo_bar_baz",
		"kebab":  "foo-bar-baz",
	}
	for filter, want := range cases {
		got, err := archApplyCase("foo_bar_baz", filter)
		if err != nil || got != want {
			t.Fatalf("archApplyCase(%q) = %q, %v; want %q", filter, got, err, want)
		}
	}
	if got, err := archApplyCase("foo_bar_baz", ""); err != nil || got != "foo_bar_baz" {
		t.Fatalf("empty filter should keep raw value: %q, %v", got, err)
	}
}

func TestArchitectureRelationPatternCascade(t *testing.T) {
	root := t.TempDir()
	primary := []string{
		"apps/contracts/features/pages/account_create.yaml",
		"apps/contracts/features/pages/login.yaml",
	}
	mapped := []string{
		"apps/web/admin/src/generated/AccountCreatePage.generated.ts",
		"apps/web/admin/src/generated/LoginPage.generated.ts",
	}
	all := append(append([]string{}, primary...), mapped...)
	archWriteFiles(t, root, all...)
	rel := archRel("page-renderer", "apps/contracts/features/pages/{name}.yaml", "apps/web/admin/src/generated/{name:pascal}Page.generated.ts")
	doc := archDoc(archFileTree(all...), []map[string]any{rel}, nil)
	if errs := checkArchRelationsFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid pattern relation reported: %v", errs)
	}

	// 主文件存在但映射文件缺失：必须从 primary 重建。
	missingMapped := append(append([]string{}, primary...), mapped[1:]...)
	root2 := t.TempDir()
	archWriteFiles(t, root2, missingMapped...)
	got := strings.Join(checkArchRelationsFixture(t, root2, archDoc(archFileTree(missingMapped...), []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "mapped file") || !strings.Contains(got, "recreated from primary") {
		t.Fatalf("missing mapped file not reported: %s", got)
	}

	// primary 已删除但 mapped 还在：mapped 必须跟随 primary 删除。
	root3 := t.TempDir()
	archWriteFiles(t, root3, mapped...)
	got = strings.Join(checkArchRelationsFixture(t, root3, archDoc(archFileTree(mapped...), []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "is missing; mapped file") || !strings.Contains(got, "must be deleted") {
		t.Fatalf("orphaned mapped file not reported: %s", got)
	}
}

func TestArchitectureRelationPrimaryMissingOnDiskAndMappedMissingOnDisk(t *testing.T) {
	root := t.TempDir()
	p := "apps/contracts/data/tables/account.yaml"
	m := "apps/contracts/data/entities/account.yaml"
	rel := archRel("table-entity", "apps/contracts/data/tables/{name}.yaml", "apps/contracts/data/entities/{name}.yaml")
	archWriteFiles(t, root, m)
	// tree 仍声明 primary + mapped，但 primary 文件已从磁盘消失。
	doc := archDoc(archFileTree(p, m), []map[string]any{rel}, nil)
	got := strings.Join(checkArchRelationsFixture(t, root, doc), "\n")
	if !strings.Contains(got, "primary "+p+" is missing") || !strings.Contains(got, "orphaned and must be deleted") {
		t.Fatalf("missing primary on disk not reported: %s", got)
	}

	root2 := t.TempDir()
	archWriteFiles(t, root2, p)
	got = strings.Join(checkArchRelationsFixture(t, root2, archDoc(archFileTree(p, m), []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "primary "+p+" exists but mapped file "+m+" is missing") || !strings.Contains(got, "recreated from primary") {
		t.Fatalf("missing mapped on disk not reported: %s", got)
	}
}

func TestArchitectureRelationBasenameWildcardTemplate(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"apps/contracts/data/tables/_base.yaml",
		"apps/contracts/data/tables/account.yaml",
		"apps/contracts/data/tables/.gitkeep",
		"apps/contracts/data/entities/_base.yaml",
		"apps/contracts/data/entities/account.yaml",
		"apps/contracts/data/entities/.gitkeep",
	}
	archWriteFiles(t, root, files...)
	rel := archRel("table-entity", "apps/contracts/data/tables/{name}", "apps/contracts/data/entities/{name}")
	doc := archDoc(nil, []map[string]any{rel}, nil)
	if errs := checkArchRelationsFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid basename wildcard relation reported: %v", errs)
	}

	// primary 文件存在而 mapped 同名文件缺失。
	root2 := t.TempDir()
	archWriteFiles(t, root2, "apps/contracts/data/tables/account.yaml", "apps/contracts/data/entities/_base.yaml")
	got := strings.Join(checkArchRelationsFixture(t, root2, doc), "\n")
	if !strings.Contains(got, "primary apps/contracts/data/tables/account.yaml exists but mapped file apps/contracts/data/entities/account.yaml is missing") || !strings.Contains(got, "recreated from primary") {
		t.Fatalf("missing mapped wildcard file not reported: %s", got)
	}

	// mapped 存在多余文件：primary 缺失，孤儿文件必须删除。
	root3 := t.TempDir()
	archWriteFiles(t, root3, "apps/contracts/data/tables/account.yaml", "apps/contracts/data/entities/account.yaml", "apps/contracts/data/entities/orphan.yaml")
	got = strings.Join(checkArchRelationsFixture(t, root3, doc), "\n")
	if !strings.Contains(got, "primary apps/contracts/data/tables/orphan.yaml is missing; mapped file apps/contracts/data/entities/orphan.yaml is orphaned and must be deleted") {
		t.Fatalf("orphan mapped wildcard file not reported: %s", got)
	}

	// primary 文件删除后 mapped 文件必须清理，即使 primary 目录仍在。
	root4 := t.TempDir()
	archWriteFiles(t, root4, "apps/contracts/data/tables/_base.yaml", "apps/contracts/data/entities/_base.yaml", "apps/contracts/data/entities/account.yaml")
	got = strings.Join(checkArchRelationsFixture(t, root4, doc), "\n")
	if !strings.Contains(got, "mapped file apps/contracts/data/entities/account.yaml is orphaned") {
		t.Fatalf("orphan after primary file deletion not reported: %s", got)
	}
}

func TestArchitectureRelationDirectoryEndpointRejected(t *testing.T) {
	root := t.TempDir()
	archWriteFiles(t, root, "apps/contracts/data/tables/account.yaml", "apps/contracts/data/entities/account.yaml")
	doc := archDoc(nil, []map[string]any{
		archRel("dir-endpoint", "apps/contracts/data/tables", "apps/contracts/data/entities"),
	}, nil)
	got := strings.Join(checkArchRelationsFixture(t, root, doc), "\n")
	for _, want := range []string{
		"primary apps/contracts/data/tables is a directory",
		"use a {name} wildcard template such as apps/contracts/data/tables/{name}",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("directory endpoint must be rejected with guidance; missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureRelationLiteralSpecialCase(t *testing.T) {
	root := t.TempDir()
	archWriteFiles(t, root, "apps/a.txt", "apps/b.txt")
	rel := archRel("special", "apps/a.txt", "apps/b.txt")
	if errs := checkArchRelationsFixture(t, root, archDoc(archFileTree("apps/a.txt", "apps/b.txt"), []map[string]any{rel}, nil)); len(errs) != 0 {
		t.Fatalf("literal relation reported: %v", errs)
	}
	root2 := t.TempDir()
	archWriteFiles(t, root2, "apps/a.txt")
	got := strings.Join(checkArchRelationsFixture(t, root2, archDoc(archFileTree("apps/a.txt"), []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "mapped file apps/b.txt is missing") {
		t.Fatalf("missing literal mapped file not reported: %s", got)
	}
}

func TestArchitectureRelationTemplateValidation(t *testing.T) {
	root := t.TempDir()
	doc := func(rels ...map[string]any) map[string]any {
		return archDoc(archFileTree("apps/a.txt"), rels, nil)
	}
	cases := []struct {
		name string
		rel  map[string]any
		want string
	}{
		{"placeholder-mismatch", archRel("bad-placeholders", "apps/contracts/{name}.yaml", "apps/out/{other}.yaml"), "must use the same placeholders"},
		{"unknown-filter", archRel("bad-filter", "apps/contracts/{name}.yaml", "apps/out/{name:upper}.yaml"), "unknown placeholder filter"},
		{"primary-filter", archRel("bad-primary", "apps/contracts/{name:pascal}.yaml", "apps/out/{name}.yaml"), "must not use a filter"},
		{"duplicate-mapped", archRel("dup-mapped", "apps/contracts/{name}.yaml", "apps/out/{name}.yaml", "apps/out/{name}.yaml"), "duplicate mapped template"},
		{"unmatched-brace", archRel("bad-brace", "apps/contracts/{name}.yaml", "apps/out/{name.yaml"), "unmatched brace"},
		{"bad-id", archRel("Bad_ID", "apps/contracts/{name}.yaml", "apps/out/{name}.yaml"), "id must be kebab-case"},
		{"primary-outside-apps", archRel("primary-outside", "contracts/{name}.yaml", "apps/out/{name}.yaml"), "must stay within apps/"},
		{"mapped-outside-apps", archRel("mapped-outside", "apps/contracts/{name}.yaml", "out/{name}.yaml"), "must stay within apps/"},
	}
	for _, tc := range cases {
		got := strings.Join(checkArchRelationsFixture(t, root, doc(tc.rel)), "\n")
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s: missing %q in %s", tc.name, tc.want, got)
		}
	}
	// 重复 relation id。
	got := strings.Join(checkArchRelationsFixture(t, root, doc(
		archRel("dup", "apps/contracts/{name}.yaml", "apps/out/{name}.yaml"),
		archRel("dup", "apps/contracts/{name}.yaml", "apps/out/{name}.yaml"),
	)), "\n")
	if !strings.Contains(got, "duplicate relation id") {
		t.Fatalf("duplicate relation id not reported: %s", got)
	}
}

func TestArchitectureRelationMultiPlaceholderCascade(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"apps/contracts/account/user_profile.yaml",
		"apps/contracts/account/unused.yaml",
		"apps/out/account/UserProfile.txt",
		"apps/out/account/Unused.txt",
	}
	archWriteFiles(t, root, files...)
	rel := archRel("multi", "apps/contracts/{domain}/{name}.yaml", "apps/out/{domain}/{name:pascal}.txt")
	doc := archDoc(archFileTree(files...), []map[string]any{rel}, nil)
	if errs := checkArchRelationsFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid multi-placeholder relation reported: %v", errs)
	}
	// 删除第二个 mapped：只有对应的 primary 命中缺失提示，另一个实例保持合法。
	root2 := t.TempDir()
	missing := files[:3]
	archWriteFiles(t, root2, missing...)
	got := strings.Join(checkArchRelationsFixture(t, root2, archDoc(archFileTree(missing...), []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "apps/out/account/Unused.txt is missing") || strings.Contains(got, "UserProfile.txt is missing") {
		t.Fatalf("multi-placeholder missing mapped attribution wrong: %s", got)
	}
}

func TestArchitectureRelationInverseCandidatesAvoidFalseOrphan(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"apps/contracts/foo-bar.yaml",
		"apps/out/FooBar.txt",
	}
	archWriteFiles(t, root, files...)
	rel := archRel("ambiguous-case", "apps/contracts/{name}.yaml", "apps/out/{name:pascal}.txt")
	got := strings.Join(checkArchRelationsFixture(t, root, archDoc(archFileTree(files...), []map[string]any{rel}, nil)), "\n")
	if got != "" {
		t.Fatalf("kebab primary must be recognized while snake candidate is absent: %s", got)
	}
	// 真正缺失 primary 时仍报告孤儿。
	root2 := t.TempDir()
	archWriteFiles(t, root2, "apps/out/FooBar.txt")
	got = strings.Join(checkArchRelationsFixture(t, root2, archDoc(archFileTree("apps/out/FooBar.txt"), []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "orphaned and must be deleted") {
		t.Fatalf("orphan mapped file not reported when all primary candidates missing: %s", got)
	}
}

func TestArchitectureRelationMappedCollisionAndDuplicateRender(t *testing.T) {
	root := t.TempDir()
	files := []string{
		"apps/contracts/foo_bar.yaml",
		"apps/contracts/foo-bar.yaml",
		"apps/out/FooBar.txt",
	}
	archWriteFiles(t, root, files...)
	rel := archRel("collision", "apps/contracts/{name}.yaml", "apps/out/{name:pascal}.txt")
	got := strings.Join(checkArchRelationsFixture(t, root, archDoc(archFileTree(files...), []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "mapped path apps/out/FooBar.txt is produced by both") {
		t.Fatalf("mapped collision not reported: %s", got)
	}

	root2 := t.TempDir()
	files2 := []string{"apps/contracts/foo_bar.yaml", "apps/out/foo_bar.txt"}
	archWriteFiles(t, root2, files2...)
	rel2 := archRel("dup-render", "apps/contracts/{name}.yaml", "apps/out/{name}.txt", "apps/out/{name:snake}.txt")
	got = strings.Join(checkArchRelationsFixture(t, root2, archDoc(archFileTree(files2...), []map[string]any{rel2}, nil)), "\n")
	if !strings.Contains(got, "mapped path apps/out/foo_bar.txt is rendered more than once") {
		t.Fatalf("duplicate mapped render from same primary not reported: %s", got)
	}
}

// ---------- node layout style ----------

func TestArchitectureNodeStyleEnforced(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture.yaml", `id: platform.architecture
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
tree:
  - id: a.txt
    props:
      description: "测试节点用途说明"
      kind: "file"
      fixed: false
      ignore: "none"
      public: true
dependencies:
  - id: a.txt
    description: "测试依赖说明"
`)
	c := &Checker{root: root}
	c.checkArchNodeStyle()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"props must be a single-line flow mapping", "props.kind must not be quoted", "props.ignore must not be quoted"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	writeCapFile(t, root, "contracts/platform/architecture.yaml", `id: platform.architecture
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
tree:
  - id: a.txt
    props: { description: "测试节点用途说明", kind: file, fixed: false, ignore: none, public: true }
dependencies:
  - id: a.txt
    description: "测试依赖说明"
`)
	c2 := &Checker{root: root}
	c2.checkArchNodeStyle()
	if len(c2.errs) != 0 {
		t.Fatalf("valid inline style reported: %v", c2.errs)
	}
}

func TestArchitectureMappedFlowStyleEnforced(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture.yaml", `id: platform.architecture
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
relations:
  - id: rel
    description: "测试关系说明"
    primary: "a/{name}.yaml"
    mapped:
      - "b/{name}.yaml"
`)
	c := &Checker{root: root}
	c.checkArchNodeStyle()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "mapped must be a single-line flow sequence") {
		t.Fatalf("block mapped sequence not reported: %s", got)
	}
	writeCapFile(t, root, "contracts/platform/architecture.yaml", `id: platform.architecture
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
relations:
  - id: rel
    description: "测试关系说明"
    primary: "a/{name}.yaml"
    mapped: [ "b/{name}.yaml", "c/{name}.yaml" ]
`)
	c2 := &Checker{root: root}
	c2.checkArchNodeStyle()
	if len(c2.errs) != 0 {
		t.Fatalf("valid inline mapped flow sequence reported: %v", c2.errs)
	}
}

func TestArchitectureQuotedIDsRejected(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture.yaml", `id: "platform.architecture"
summary: "x"
schema_version: 1
stability: "draft"
do_not: [ "x" ]
tree:
  - id: "apps"
    props: { description: "测试节点用途说明", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: false }
dependencies:
  - id: "apps"
    description: "测试依赖说明"
relations:
  - { id: "rel", description: "测试关系说明", primary: "apps/{name}.txt", mapped: [ "apps/{name}.out" ] }
`)
	c := &Checker{root: root}
	c.checkArchNodeStyle()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"contract id must not be quoted",
		"stability must not be quoted",
		"apps node id must not be quoted",
		"relations[rel] id must not be quoted",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

// ---------- dependencies ----------

func TestArchitectureDependencyCoverageAndDefinitions(t *testing.T) {
	root := t.TempDir()
	tree := archFileTree("apps/src/a/main.go", "apps/src/b/b.go")
	doc := archDoc(tree, nil, []map[string]any{
		archDep("apps/src/a"),
	})
	errs, _ := checkArchDepsFixture(t, root, doc)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "[architecture-dependency]") || !strings.Contains(got, "apps/src/b/b.go is not covered by any dependency directory scope") {
		t.Fatalf("uncovered source not reported: %s", got)
	}
	legacy := map[string]any{"id": "apps/src/b", "description": "旧模型", "props": map[string]any{"description": "旧属性"}}
	fileLevel := map[string]any{"id": "apps/src/a/main.go", "description": "文件级依赖"}
	emptyDesc := map[string]any{"id": "apps/src/c", "description": ""}
	doc2 := archDoc(tree, nil, []map[string]any{
		archDep("missing"),
		archDep("apps/src/a"),
		archDep("apps/src/a"),
		legacy,
		fileLevel,
		emptyDesc,
	})
	errs, _ = checkArchDepsFixture(t, root, doc2)
	got = strings.Join(errs, "\n")
	for _, want := range []string{
		"[architecture-dependency]", "id is not declared in tree",
		"duplicate dependency id", "props is not allowed",
		"must be a directory in tree; file-level dependencies are not allowed",
		"description must not be empty",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	ignTree := archAppsTree(
		archChildren(archSet(archTestNode("node_modules", "dir"), "ignore", "all"), archTestNode("x.js", "file")),
		archChildren(archTestNode("src", "dir"), archChildren(archTestNode("a", "dir"), archTestNode("main.go", "file"))),
	)
	errs, _ = checkArchDepsFixture(t, root, archDoc(ignTree, nil, []map[string]any{
		archDep("apps/src"),
		archDep("apps/node_modules"),
		archDep("apps/src/a/missing.go"),
	}))
	got = strings.Join(errs, "\n")
	for _, want := range []string{"id apps/node_modules must not be ignored", "id is not declared in tree"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// apps 之外的依赖 id 必须被拒绝。
	errs, _ = checkArchDepsFixture(t, root, archDoc(archAppsTree(archTestNode("src", "dir")), nil, []map[string]any{
		archDep("contracts/platform"),
	}))
	if !strings.Contains(strings.Join(errs, "\n"), "must be a directory under apps/") {
		t.Fatalf("non-apps dependency id not reported: %v", errs)
	}
}

func TestArchitectureDependencyMostSpecificDirectoryWins(t *testing.T) {
	root := t.TempDir()
	tree := archFileTree("apps/src/main.go", "apps/src/sub/special.go")
	doc := archDoc(tree, nil, []map[string]any{
		archDep("apps/src", archDep("apps/src/sub")),
	})
	errs, deps := checkArchDepsFixture(t, root, doc)
	if len(errs) != 0 {
		t.Fatalf("specific target fixture reported: %v", errs)
	}
	if got := archOwnerDependency("apps/src/main.go", deps); got == nil || got.ID != "apps/src" {
		t.Fatalf("main.go owner = %v, want apps/src", got)
	}
	if got := archOwnerDependency("apps/src/sub/special.go", deps); got == nil || got.ID != "apps/src/sub" {
		t.Fatalf("special.go owner = %v, want apps/src/sub", got)
	}
}

// ---------- implicit files in open directories ----------

func TestArchitectureOpenDirectoryImplicitFiles(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/ok.go", "package src\n")
	writeCapFile(t, root, "apps/src/extra.txt", "x\n")
	writeCapFile(t, root, "apps/src/sub/ghost.go", "package sub\n")
	dir := archSet(archTestNode("src", "dir"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]go$",
		"file_formats", []string{".go"},
	)
	doc := archDoc(archAppsTree(dir), nil, nil)
	c := &Checker{root: root}
	tr := c.loadExpandedArchTree(doc)
	if _, ok := tr.byPath["apps/src/ok.go"]; !ok {
		t.Fatalf("matching open-directory file was not expanded as implicit node")
	}
	if n := tr.byPath["apps/src/ok.go"]; n != nil && (!n.Implicit || !n.Public || n.Kind != "file") {
		t.Fatalf("implicit node defaults wrong: %+v", n)
	}
	c.checkArchTree(tr)
	c.checkArchGrowth(tr)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[architecture-tree]") || !strings.Contains(got, "apps/src/extra.txt") {
		t.Fatalf("non-matching undeclared file not reported by tree rule: %s", got)
	}
	if !strings.Contains(got, "[architecture-tree]") || !strings.Contains(got, "apps/src/sub") {
		t.Fatalf("undeclared directory not reported: %s", got)
	}
	if strings.Contains(got, "apps/src/ok.go") {
		t.Fatalf("matching implicit file must be accepted: %s", got)
	}
}

func TestArchitectureImplicitFilesSatisfyRelationsAndDependencies(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/a.go", "package src\n")
	writeCapFile(t, root, "apps/out/a.txt", "x\n")
	src := archSet(archTestNode("src", "dir"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]go$",
		"file_formats", []string{".go"},
	)
	outDir := archSet(archTestNode("out", "dir"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]txt$",
		"file_formats", []string{".txt"},
	)
	doc := archDoc(archAppsTree(src, outDir), []map[string]any{
		archRel("go-txt", "apps/src/{name}.go", "apps/out/{name}.txt"),
	}, []map[string]any{
		archDep("apps/src", archDep("apps/out")),
	})
	c := &Checker{root: root}
	tr := c.loadExpandedArchTree(doc)
	c.checkArchTree(tr)
	c.checkArchGrowth(tr)
	c.checkArchRelations(tr, doc)
	deps := c.checkArchDependencyDefs(tr, doc)
	c.checkArchImports(tr, deps)
	if len(c.errs) != 0 {
		t.Fatalf("implicit files should satisfy tree/growth/relations/dependencies: %v", c.errs)
	}
}

func TestArchitectureImplicitRuleZoneBoundaries(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/web/admin/src/App.vue", "<script setup lang=\"ts\">\nimport { layout } from './app/layouts/layout'\nconsole.log(layout)\n</script>\n")
	writeCapFile(t, root, "apps/web/admin/src/app/layouts/layout.ts", "export const layout = 1\n")
	buildDoc := func(appPublic bool) map[string]any {
		app := archSet(archTestNode("app", "dir"),
			"public", appPublic,
			"can_create_dirs", true,
			"dir_naming", "^[a-z][a-z0-9-]*$",
			"dir_file_formats", []string{".ts"},
		)
		src := archChildren(archSet(archTestNode("src", "dir"), "public", true),
			archTestNode("App.vue", "file"),
			archChildren(app),
		)
		return archDoc(archAppsTree(
			archChildren(archTestNode("web", "dir"),
				archChildren(archTestNode("admin", "dir"), src),
			),
		), nil, []map[string]any{archDep("apps/web/admin/src")})
	}
	doc := buildDoc(true)
	c := &Checker{root: root}
	tr := c.loadExpandedArchTree(doc)
	if n := tr.byPath["apps/web/admin/src/app/layouts/layout.ts"]; n == nil || !n.Implicit || !n.Public {
		t.Fatalf("implicit nested file must default public=true: %+v", n)
	}
	if n := tr.byPath["apps/web/admin/src/app/layouts"]; n == nil || !n.Implicit || n.Kind != "dir" || !n.Public {
		t.Fatalf("implicit dir must default public=true: %+v", n)
	}
	c.checkArchTree(tr)
	c.checkArchGrowth(tr)
	deps := c.checkArchDependencyDefs(tr, doc)
	c.checkArchImports(tr, deps)
	if len(c.errs) != 0 {
		t.Fatalf("import into implicit public dir/file from public parent should be allowed: %v", c.errs)
	}
	// 父显式目录 public=false 时，规则域内的隐式目录不能绕过父目录访问边界。
	c2 := &Checker{root: root}
	doc2 := buildDoc(false)
	tr2 := c2.loadExpandedArchTree(doc2)
	deps2 := c2.checkArchDependencyDefs(tr2, doc2)
	c2.checkArchImports(tr2, deps2)
	got := strings.Join(c2.errs, "\n")
	if !strings.Contains(got, "[architecture-public]") || !strings.Contains(got, "apps/web/admin/src/app") {
		t.Fatalf("non-public explicit parent dir must block implicit subtree import: %s", got)
	}
}

func TestArchitectureDependencyCoversFutureImplicitModules(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/account/account.go", "package account\n")
	writeCapFile(t, root, "apps/api/internal/modules/user/user.go", "package user\n")
	c := &Checker{root: root}
	doc := archDoc(archAppsTree(
		archChildren(archTestNode("api", "dir"),
			archChildren(archTestNode("internal", "dir"),
				archChildren(archSet(archTestNode("modules", "dir"),
					"can_create_dirs", true,
					"dir_naming", "^[a-z][a-z0-9_]*$",
					"dir_file_formats", []string{".go"},
				)),
			),
		),
	), nil, []map[string]any{archDep("apps/api/internal/modules")})
	tr := c.loadExpandedArchTree(doc)
	c.checkArchTree(tr)
	c.checkArchGrowth(tr)
	deps := c.checkArchDependencyDefs(tr, doc)
	if len(c.errs) != 0 || len(deps) != 1 {
		t.Fatalf("future implicit modules must be covered by parent dependency scope: %v", c.errs)
	}
	for _, p := range []string{
		"apps/api/internal/modules/account/account.go",
		"apps/api/internal/modules/user/user.go",
	} {
		if n := tr.byPath[p]; n == nil || !n.Implicit {
			t.Fatalf("expected implicit file %s", p)
		}
		if owner := archOwnerDependency(p, deps); owner == nil || owner.ID != "apps/api/internal/modules" {
			t.Fatalf("%s owner = %+v, want apps/api/internal/modules", p, owner)
		}
	}
}

// ---------- boundary / import ----------

func TestArchitectureBoundaryGoImports(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "apps/api/a/a.go", "package a\n\nimport \"example.com/demo/b\"\n\nvar _ = b.V\n")
	writeCapFile(t, root, "apps/api/b/b.go", "package b\n\nconst V = 1\n")
	tree := archFileTree("apps/api/go.mod", "apps/api/a/a.go", "apps/api/b/b.go")
	// 兄弟节点互不可依赖。
	siblings := []map[string]any{
		archDep("apps/api/a"),
		archDep("apps/api/b"),
	}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, siblings)), "\n")
	if !strings.Contains(got, "[architecture-boundary]") || !strings.Contains(got, "may not depend on dependency apps/api/b") {
		t.Fatalf("disallowed Go dependency not reported: %s", got)
	}
	// apps/api/a 作为 apps/api/b 的子节点可以沿父链依赖 apps/api/b。
	allowed := []map[string]any{
		archDep("apps/api/b", archDep("apps/api/a")),
	}
	if errs := checkArchImportsFixture(t, root, archDoc(tree, nil, allowed)); len(errs) != 0 {
		t.Fatalf("allowed ancestor Go dependency reported: %v", errs)
	}
	// 父节点不得反向依赖后代节点。
	reverse := []map[string]any{
		archDep("apps/api/a", archDep("apps/api/b")),
	}
	got = strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, reverse)), "\n")
	if !strings.Contains(got, "may not depend on dependency apps/api/b") {
		t.Fatalf("descendant dependency must be rejected: %s", got)
	}
}

func TestArchitectureBoundaryWebRelativeImports(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/src/a/main.ts", "import { b } from '../b/lib'\nimport { missing } from './nope'\nconsole.log(b, missing)\n")
	writeCapFile(t, root, "apps/src/b/lib.ts", "export const b = 1\n")
	tree := archFileTree("apps/src/a/main.ts", "apps/src/b/lib.ts")
	siblings := []map[string]any{
		archDep("apps/src/a"),
		archDep("apps/src/b"),
	}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, siblings)), "\n")
	if !strings.Contains(got, "[architecture-boundary]") || !strings.Contains(got, "may not depend on dependency apps/src/b") || !strings.Contains(got, "cannot resolve relative import ./nope") {
		t.Fatalf("web boundary violations not reported: %s", got)
	}
	root2 := t.TempDir()
	writeCapFile(t, root2, "apps/src/a/main.ts", "import { b } from '../b/lib'\nconsole.log(b)\n")
	writeCapFile(t, root2, "apps/src/b/lib.ts", "export const b = 1\n")
	allowed := []map[string]any{
		archDep("apps/src/b", archDep("apps/src/a")),
	}
	if errs := checkArchImportsFixture(t, root2, archDoc(archFileTree("apps/src/a/main.ts", "apps/src/b/lib.ts"), nil, allowed)); len(errs) != 0 {
		t.Fatalf("valid web relative dependency reported: %v", errs)
	}
}

func TestArchitectureExternalImportsNotRestricted(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "apps/api/a/a.go", "package a\n\nimport (\n\t\"net/http\"\n\t\"example.com/third/pkg\"\n)\n\nvar _ = http.MethodGet\nvar _ = pkg.V\n")
	writeCapFile(t, root, "apps/web/main.ts", "import { x } from 'axios'\nconsole.log(x)\n")
	tree := archFileTree("apps/api/go.mod", "apps/api/a/a.go", "apps/web/main.ts")
	deps := []map[string]any{
		archDep("apps/api/a"),
		archDep("apps/web"),
	}
	if errs := checkArchImportsFixture(t, root, archDoc(tree, nil, deps)); len(errs) != 0 {
		t.Fatalf("external imports must not be restricted by architecture: %v", errs)
	}
}

func TestArchitectureImportParseFailure(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/a/bad.go", "package a\n\nimport (\n")
	tree := archFileTree("apps/a/bad.go")
	deps := []map[string]any{archDep("apps/a")}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps)), "\n")
	if !strings.Contains(got, "[architecture-boundary]") || !strings.Contains(got, "parse imports") {
		t.Fatalf("Go import parse failure not reported: %s", got)
	}
}

// ---------- 仓库真实契约 ----------

func TestArchitectureContractOnRepo(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkArchitecture()
	for _, e := range c.errs {
		if strings.Contains(e, "[architecture-") {
			t.Fatalf("platform.architecture failed: %s", e)
		}
	}
	// 确保旧契约实例/元规范目录已完全移除。
	for _, rel := range []string{
		"contracts/platform/architecture",
		"contracts/_meta/platform.architecture.layout.yaml",
		"contracts/_meta/platform.architecture.dependencies.yaml",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("legacy architecture path still exists: %s", rel)
		}
	}
	doc, err := loadYAML(filepath.Join(root, archContractRel))
	if err != nil {
		t.Fatalf("load architecture contract: %v", err)
	}
	if fmt.Sprint(doc["schema_version"]) != "1" {
		t.Fatalf("schema_version = %v, want 1", doc["schema_version"])
	}
	tr := c.loadArchTreeFromDoc(doc)
	if len(tr.roots) != 1 || tr.roots[0].ID != "apps" || tr.roots[0].Kind != "dir" {
		t.Fatalf("tree must contain only the apps root: %+v", tr.roots)
	}
	for _, n := range tr.ordered {
		if n.Path != "apps" && !strings.HasPrefix(n.Path, "apps/") {
			t.Fatalf("tree node outside apps: %s", n.Path)
		}
	}
	// 规则外的特殊文件必须显式列出；.gitkeep 不进入 tree，也不参与校验。
	for _, p := range []string{
		"apps/api/.dockerignore",
		"apps/api/go.mod",
		"apps/api/schema.sql",
		"apps/web/admin/src/shared/frontend-error.test.mjs",
		"apps/web/packages/design-system/design-system.json",
		"apps/web/packages/ui-kit/src/chart-slices.test.mjs",
	} {
		n, ok := tr.byPath[p]
		if !ok || n.Kind != "file" || n.Implicit {
			t.Fatalf("special file %s must be explicitly listed in tree", p)
		}
	}
	for _, n := range tr.ordered {
		if n.ID == ".gitkeep" {
			t.Fatalf(".gitkeep must not be declared in tree: %s", n.Path)
		}
		if n.Path == "apps/api/internal/modules/account" {
			t.Fatalf("module dir must be rule-covered, not explicitly listed: %s", n.Path)
		}
	}
	expanded := c.loadExpandedArchTree(doc)
	if n := expanded.byPath["apps/api/internal/modules/account"]; n == nil || !n.Implicit || n.Kind != "dir" {
		t.Fatalf("module account dir must be expanded from modules dir rules: %+v", n)
	}
	for _, n := range expanded.ordered {
		if n.ID == ".gitkeep" {
			t.Fatalf(".gitkeep must never appear in expanded tree: %s", n.Path)
		}
	}
	// platform.architecture 只约束 apps：tree、dependencies、relations 都不得出现 apps 外路径。
	relByID := map[string]map[string]any{}
	for _, raw := range asList(doc["relations"]) {
		r, _ := asMap(raw)
		id := stringValue(r["id"])
		relByID[id] = r
		if !strings.HasPrefix(stringValue(r["primary"]), "apps/") {
			t.Fatalf("relation %s primary must stay within apps/: %v", id, r["primary"])
		}
		for _, mapped := range archStringList(r["mapped"]) {
			if !strings.HasPrefix(mapped, "apps/") {
				t.Fatalf("relation %s mapped %q must stay within apps/", id, mapped)
			}
		}
	}
	for _, id := range []string{"table-entity", "error-i18n", "service-query", "page-renderer", "config-output", "rbac-output"} {
		if relByID[id] != nil {
			t.Fatalf("non-apps relation %s must not be declared in platform.architecture", id)
		}
	}
	for _, id := range []string{"model-outputs", "db-outputs", "error-outputs", "style-outputs", "page-aggregate-outputs", "widget-outputs"} {
		if relByID[id] == nil {
			t.Fatalf("apps-internal same-generator relation %s must remain declared", id)
		}
	}
	if relByID["api-client-outputs"] != nil {
		t.Fatal("api-client-outputs comes from different generators/inputs and must not be declared as primary->mapped relation")
	}
	forbidden := map[string]bool{
		"role": true, "max_files": true, "max_dirs": true,
		"kinds": true, "sources": true, "targets": true, "source": true,
		"command": true, "cardinality": true,
		"target": true, "depends_on": true, "depended_by": true,
		"forbidden_depends_on": true, "forbidden_depended_by": true,
		"imports": true, "forbidden_imports": true,
	}
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, child := range x {
				if forbidden[k] {
					t.Fatalf("legacy architecture field %q still present", k)
				}
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(doc)
	var checkDeps func(any)
	checkDeps = func(v any) {
		for _, raw := range asList(v) {
			node, _ := asMap(raw)
			if id := stringValue(node["id"]); !strings.HasPrefix(id, "apps/") {
				t.Fatalf("dependencies node %q must stay within apps/", id)
			}
			for k := range node {
				if k != "id" && k != "description" && k != "children" {
					t.Fatalf("dependencies node has legacy field %q; only id/description/children are allowed", k)
				}
			}
			checkDeps(node["children"])
		}
	}
	checkDeps(doc["dependencies"])
}
