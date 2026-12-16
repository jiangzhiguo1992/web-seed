package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------- 构造 platform.architecture 测试文档的辅助函数 ----------

func archTestNode(id, kind, role string) map[string]any {
	n := map[string]any{
		"id":          id,
		"description": "测试节点用途说明",
		"kind":        kind,
		"fixed":       false,
		"ignore":      "none",
		"public":      true,
		"role":        role,
	}
	if kind == "dir" {
		n["can_create_files"] = false
		n["can_create_dirs"] = false
	}
	return n
}

func archSet(n map[string]any, kv ...any) map[string]any {
	for i := 0; i+1 < len(kv); i += 2 {
		n[kv[i].(string)] = kv[i+1]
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

func archRel(id string, kinds, sources, targets []string) map[string]any {
	return map[string]any{
		"id": id, "description": "测试关系说明", "kinds": kinds,
		"sources": sources, "targets": targets,
	}
}

func archDep(id, target string, dependsOn, dependedBy, forbiddenDependsOn, forbiddenDependedBy, imports []string) map[string]any {
	return map[string]any{
		"id": id, "description": "测试依赖说明", "target": target,
		"depends_on": dependsOn, "depended_by": dependedBy,
		"forbidden_depends_on": forbiddenDependsOn, "forbidden_depended_by": forbiddenDependedBy,
		"imports": imports,
	}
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

// ---------- tree / ignore ----------

func TestArchitectureTreeValidAndUndeclared(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "src/a.go", "package src\n")
	tree := []map[string]any{
		archChildren(archTestNode("src", "dir", "directory"),
			archTestNode("a.go", "file", "source"),
		),
	}
	doc := archDoc(tree, nil, nil)
	if errs := checkArchTreeFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid tree fixture reported: %v", errs)
	}
	writeCapFile(t, root, "src/ghost.go", "package src\n")
	writeCapFile(t, root, "unexpected.txt", "x\n")
	errs := checkArchTreeFixture(t, root, doc)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"[architecture-tree]", "src/ghost.go", "unexpected.txt"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, got)
		}
	}
}

func TestArchitectureTreeMissingWrongKindAndRole(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "src/a.go", "package src\n")
	tree := []map[string]any{
		archChildren(archSet(archTestNode("src", "dir", "directory"), "fixed", true),
			archTestNode("missing.go", "file", "source"),
			archTestNode("a.go", "dir", "directory"),
		),
		archTestNode("LICENSE", "file", "contract"),
	}
	errs := checkArchTreeFixture(t, root, archDoc(tree, nil, nil))
	got := strings.Join(errs, "\n")
	for _, want := range []string{
		"[architecture-tree]", "missing.go", "does not exist",
		"declared src/a.go as dir", "contract role is only allowed under contracts/",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureTreeDuplicateIDAndInvalidName(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "a/b", "")
	tree := []map[string]any{
		archChildren(archTestNode("a", "dir", "directory"),
			archTestNode("b", "file", "source"), archTestNode("b", "file", "source"),
		),
		archChildren(archTestNode("bad/name", "dir", "directory")),
	}
	got := strings.Join(checkArchTreeFixture(t, root, archDoc(tree, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-tree]") || !strings.Contains(got, "duplicate sibling id") || !strings.Contains(got, "invalid id") {
		t.Fatalf("duplicate/invalid tree node not reported: %s", got)
	}
}

func TestArchitectureIgnoreModesAndFixed(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "a.txt", "x")
	writeCapFile(t, root, "node_modules/x.js", "x")
	// ignore=all 的目录可以缺席/跳过子树；fixed 节点必须 ignore=none、role 必须自洽。
	tree := []map[string]any{
		archSet(archTestNode("a.txt", "file", "source"), "fixed", true),
		archSet(archTestNode("node_modules", "dir", "local"), "ignore", "all"),
	}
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
	// fixed 不允许 ignore=all；ignored 节点 role 必须是 local。
	bad := archDoc([]map[string]any{
		archSet(archTestNode("a.txt", "file", "source"), "fixed", true, "ignore", "all"),
		archTestNode("node_modules", "dir", "directory"),
	}, nil, nil)
	c2 := &Checker{root: root}
	tr2 := c2.loadArchTreeFromDoc(bad)
	c2.checkArchTree(tr2)
	c2.checkArchIgnore(tr2)
	got := strings.Join(c2.errs, "\n")
	for _, want := range []string{"[architecture-ignore]", "fixed node a.txt must have ignore none", "must have role local"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureIgnoreRoleLocalOnlyWhenIgnored(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "x.txt", "x")
	doc := archDoc([]map[string]any{archTestNode("x.txt", "file", "local")}, nil, nil)
	c := &Checker{root: root}
	tr := c.loadArchTreeFromDoc(doc)
	c.checkArchTree(tr)
	c.checkArchIgnore(tr)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[architecture-ignore]") || !strings.Contains(got, "role local node x.txt must have ignore git or all") {
		t.Fatalf("non-ignored local role not reported: %s", got)
	}
}

func TestArchitectureFixedMissing(t *testing.T) {
	root := t.TempDir()
	doc := archDoc([]map[string]any{archSet(archTestNode("README.md", "file", "doc"), "fixed", true)}, nil, nil)
	errs := checkArchTreeFixture(t, root, doc)
	if !strings.Contains(strings.Join(errs, "\n"), "[architecture-tree]") || !strings.Contains(strings.Join(errs, "\n"), "README.md does not exist") {
		t.Fatalf("missing fixed path not reported: %v", errs)
	}
}

// ---------- growth ----------

func TestArchitectureGrowthFileRules(t *testing.T) {
	dir := archSet(archTestNode("src", "dir", "directory"),
		"can_create_files", true,
		"file_naming", "^[a-z][a-z0-9_]*[.]go$",
		"file_formats", []string{".go"},
	)
	archChildren(dir, archTestNode("Bad-Name.go", "file", "source"), archTestNode("ok.txt", "file", "doc"))
	doc := archDoc([]map[string]any{dir}, nil, nil)
	got := strings.Join(checkArchGrowthFixture(t, doc), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "does not match parent file_naming") || !strings.Contains(got, "does not match parent file_formats") {
		t.Fatalf("growth naming/format violations not reported: %s", got)
	}
}

func TestArchitectureGrowthRequiredFieldsAndForbiddenWhenFalse(t *testing.T) {
	missing := archTestNode("src", "dir", "directory")
	delete(missing, "can_create_files")
	doc := archDoc([]map[string]any{missing}, nil, nil)
	got := strings.Join(checkArchGrowthFixture(t, doc), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "must declare can_create_files") {
		t.Fatalf("missing can_create_files not reported: %s", got)
	}
	bad := archSet(archTestNode("src", "dir", "directory"), "can_create_files", false, "file_formats", []string{".go"})
	got = strings.Join(checkArchGrowthFixture(t, archDoc([]map[string]any{bad}, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "must not declare file_naming/file_formats") {
		t.Fatalf("forbidden field when can_create_files=false not reported: %s", got)
	}
	bad2 := archSet(archTestNode("src", "dir", "directory"), "can_create_dirs", true)
	got = strings.Join(checkArchGrowthFixture(t, archDoc([]map[string]any{bad2}, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "requires dir_naming") {
		t.Fatalf("missing dir_naming not reported: %s", got)
	}
}

func TestArchitectureGrowthDirRulesAndLimits(t *testing.T) {
	dir := archSet(archTestNode("src", "dir", "directory"),
		"can_create_dirs", true,
		"dir_naming", "^[a-z][a-z0-9_]*$",
		"dir_file_formats", []string{".go"},
		"max_files", 0,
		"max_dirs", 1,
	)
	archChildren(dir,
		archChildren(archTestNode("BadDir", "dir", "directory"), archTestNode("x.md", "file", "doc")),
		archChildren(archTestNode("other", "dir", "directory")),
	)
	got := strings.Join(checkArchGrowthFixture(t, archDoc([]map[string]any{dir}, nil, nil)), "\n")
	for _, want := range []string{
		"[architecture-growth]", "does not match parent dir_naming",
		"does not match dir_file_formats", "exceeding max_dirs",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// max_files 只统计直接子文件；在上面的嵌套中 src 的直接子文件为 0，不触发。
	flat := archSet(archTestNode("flat", "dir", "directory"), "max_files", 1)
	archChildren(flat, archTestNode("a.go", "file", "source"), archTestNode("b.go", "file", "source"))
	got = strings.Join(checkArchGrowthFixture(t, archDoc([]map[string]any{flat}, nil, nil)), "\n")
	if !strings.Contains(got, "[architecture-growth]") || !strings.Contains(got, "exceeding max_files 1") {
		t.Fatalf("max_files violation not reported: %s", got)
	}
}

func TestArchitectureGrowthFileMustNotHaveDirFields(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "a.go", "package a\n")
	f := archSet(archTestNode("a.go", "file", "source"), "can_create_files", false)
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
	aDir := archSet(archTestNode("src", "dir", "directory"), "public", true)
	aDir = archChildren(aDir,
		archChildren(archTestNode("a", "dir", "directory"), archTestNode("main.ts", "file", "source")),
		archChildren(archSet(archTestNode("b", "dir", "directory"), "public", false),
			archSet(archTestNode("lib.ts", "file", "source"), "public", false),
			archSet(archTestNode("local.ts", "file", "source"), "public", false),
			archTestNode("same.ts", "file", "source"),
		),
	)
	doc := archDoc([]map[string]any{aDir}, nil, nil)
	c := &Checker{root: root}
	tr := c.loadArchTreeFromDoc(doc)
	deps := []archDependency{{ID: "all", Target: "src", Imports: []string{"*"}}}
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
	// 通过 public 目录/文件后可访问。
	_ = deps
	tr2 := c.loadArchTreeFromDoc(doc)
	c3 := &Checker{root: root}
	c3.archCheckPublic(tr2, "src/a/main.ts", "src/b/lib.ts", false, "x")
	if len(c3.errs) == 0 {
		t.Fatal("expected public violation for private dir")
	}
}

func TestArchitecturePublicDirectoryFlagForGoImport(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "api/pkg/main.go", "package pkg\n\nimport \"example.com/demo/internal/x\"\n\nvar _ = x.V\n")
	writeCapFile(t, root, "api/internal/x/x.go", "package x\n\nconst V = 1\n")
	tree := []map[string]any{
		archChildren(archTestNode("api", "dir", "directory"),
			archTestNode("go.mod", "file", "config"),
			archChildren(archTestNode("pkg", "dir", "directory"), archTestNode("main.go", "file", "source")),
			archChildren(archSet(archTestNode("internal", "dir", "directory"), "public", false),
				archChildren(archSet(archTestNode("x", "dir", "directory"), "public", true), archTestNode("x.go", "file", "source")),
			),
		),
	}
	doc := archDoc(tree, nil, []map[string]any{
		archDep("all", "api", nil, nil, nil, nil, []string{"std"}),
	})
	got := strings.Join(checkArchImportsFixture(t, root, doc), "\n")
	if !strings.Contains(got, "[architecture-public]") || !strings.Contains(got, "non-public directory api/internal") {
		t.Fatalf("non-public Go package path not reported: %s", got)
	}
}

// ---------- relations ----------

func TestArchitectureRelationValidAndDerives(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "Makefile", "gen:\n\t$(MAKE) gen-x\ngen-x:\n\t@true\n")
	tree := []map[string]any{
		archChildren(archTestNode("contracts", "dir", "directory"),
			archTestNode("in.yaml", "file", "contract"),
		),
		archChildren(archTestNode("out", "dir", "directory"),
			archTestNode("result.txt", "file", "generated"),
		),
	}
	rel := archRel("derive-x", []string{"derives"}, []string{"contracts/in.yaml"}, []string{"out/result.txt"})
	rel["command"] = "make gen-x"
	rel["cardinality"] = "one_to_one"
	doc := archDoc(tree, []map[string]any{rel}, nil)
	if errs := checkArchRelationsFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid relation reported: %v", errs)
	}
	// 目标不是 generated 角色。
	noRole := archRel("derive-x", []string{"derives"}, []string{"contracts/in.yaml"}, []string{"out/result.txt"})
	noRole["command"] = "make gen-x"
	tree2 := []map[string]any{
		tree[0],
		archChildren(archTestNode("out", "dir", "directory"), archTestNode("result.txt", "file", "source")),
	}
	got := strings.Join(checkArchRelationsFixture(t, root, archDoc(tree2, []map[string]any{noRole}, nil)), "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "must have role generated") {
		t.Fatalf("derives target role violation not reported: %s", got)
	}
	// 未覆盖的 generated 节点。
	orphanTree := []map[string]any{
		tree[0],
		archChildren(archTestNode("out", "dir", "directory"), archTestNode("result.txt", "file", "generated")),
	}
	got = strings.Join(checkArchRelationsFixture(t, root, archDoc(orphanTree, []map[string]any{archRel("a", []string{"associates"}, []string{"contracts/in.yaml"}, []string{"out/result.txt"})}, nil)), "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "role generated node out/result.txt is not covered") {
		t.Fatalf("uncovered generated node not reported: %s", got)
	}
}

func TestArchitectureRelationDerivesCommandAndPaths(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "Makefile", "gen:\n\t$(MAKE) gen-other\ngen-other:\n\t@true\nother:\n\t@true\n")
	tree := []map[string]any{
		archChildren(archTestNode("contracts", "dir", "directory"), archTestNode("in.yaml", "file", "contract")),
		archChildren(archTestNode("out", "dir", "directory"), archTestNode("result.txt", "file", "generated")),
		archTestNode("loose.yaml", "file", "contract"),
	}
	rel := archRel("derive-x", []string{"derives"}, []string{"loose.yaml", "missing.yaml"}, []string{"contracts/result.txt"})
	rel["command"] = "make other"
	got := strings.Join(checkArchRelationsFixture(t, root, archDoc(tree, []map[string]any{rel}, nil)), "\n")
	for _, want := range []string{
		"[architecture-relation]", "is not declared in tree",
		"must not be inside contracts/",
		"not wired into make gen",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// 缺失 command。
	rel2 := archRel("derive-y", []string{"derives"}, []string{"contracts/in.yaml"}, []string{"out/result.txt"})
	got = strings.Join(checkArchRelationsFixture(t, root, archDoc(tree, []map[string]any{rel2}, nil)), "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "requires command") {
		t.Fatalf("missing command not reported: %s", got)
	}
}

func TestArchitectureRelationCascadeSemantics(t *testing.T) {
	root := t.TempDir()
	tree := []map[string]any{
		archChildren(archSet(archTestNode("src", "dir", "directory"), "fixed", true),
			archSet(archTestNode("a.ts", "file", "source"), "fixed", true),
			archTestNode("b.ts", "file", "source"),
		),
		archChildren(archTestNode("gen", "dir", "directory"), archTestNode("c.ts", "file", "source")),
	}
	rel := archRel("cascade", []string{"cascade_delete", "cascade_update"}, []string{"src"}, []string{"src/b.ts", "gen/c.ts"})
	rel["source"] = "src"
	got := strings.Join(checkArchRelationsFixture(t, root, archDoc(tree, []map[string]any{rel}, nil)), "\n")
	for _, want := range []string{"[architecture-relation]", "cascade_delete source src must not be fixed", "must not be the same or ancestor/descendant"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// target fixed 与缺 source。
	rel2 := archRel("cascade2", []string{"cascade_delete"}, []string{"src/b.ts"}, []string{"gen/c.ts"})
	rel2["source"] = "src/b.ts"
	tree2 := []map[string]any{
		tree[0],
		archChildren(archSet(archTestNode("gen", "dir", "directory"), "fixed", true),
			archSet(archTestNode("c.ts", "file", "source"), "fixed", true),
		),
	}
	got = strings.Join(checkArchRelationsFixture(t, root, archDoc(tree2, []map[string]any{rel2}, nil)), "\n")
	if !strings.Contains(got, "cascade_delete target gen/c.ts must not be fixed") {
		t.Fatalf("fixed cascade target not reported: %s", got)
	}
	rel3 := archRel("cascade3", []string{"cascade_update"}, []string{"src/b.ts"}, []string{"gen/c.ts"})
	got = strings.Join(checkArchRelationsFixture(t, root, archDoc(tree, []map[string]any{rel3}, nil)), "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "cascade kinds require source") && !strings.Contains(got, "requires source") {
		t.Fatalf("missing cascade source not reported: %s", got)
	}
}

func TestArchitectureRelationCardinality(t *testing.T) {
	root := t.TempDir()
	tree := []map[string]any{
		archTestNode("a.txt", "file", "doc"), archTestNode("b.txt", "file", "doc"),
	}
	rel := archRel("assoc", []string{"associates"}, []string{"a.txt"}, []string{"b.txt"})
	rel["cardinality"] = "one_to_one"
	// 需要两个合法路径即可；这里一个 source 一个 target 应为 one_to_one，先断言错误用例。
	ok := checkArchRelationsFixture(t, root, archDoc(tree, []map[string]any{rel}, nil))
	if len(ok) != 0 {
		t.Fatalf("valid cardinality reported: %v", ok)
	}
	rel["cardinality"] = "many_to_many"
	got := strings.Join(checkArchRelationsFixture(t, root, archDoc(tree, []map[string]any{rel}, nil)), "\n")
	if !strings.Contains(got, "[architecture-relation]") || !strings.Contains(got, "does not match sources=1 targets=1") {
		t.Fatalf("cardinality mismatch not reported: %s", got)
	}
}

// ---------- dependencies ----------

func TestArchitectureDependencyCoverageAndDefinitions(t *testing.T) {
	root := t.TempDir()
	tree := []map[string]any{
		archChildren(archTestNode("src", "dir", "directory"),
			archChildren(archTestNode("a", "dir", "directory"), archTestNode("main.go", "file", "source")),
			archChildren(archTestNode("b", "dir", "directory"), archTestNode("b.go", "file", "source")),
		),
	}
	doc := archDoc(tree, nil, []map[string]any{
		archDep("a", "src/a", nil, nil, nil, nil, []string{"std"}),
	})
	errs, _ := checkArchDepsFixture(t, root, doc)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "[architecture-dependency]") || !strings.Contains(got, "src/b/b.go is not covered by any dependency target") {
		t.Fatalf("uncovered source not reported: %s", got)
	}
	// 无效路径、自身、允许/禁止重叠、非法 imports。
	doc2 := archDoc(tree, nil, []map[string]any{
		archDep("a", "src/a", []string{"missing", "src/b"}, []string{"src/a"}, []string{"src/b", "src/a"}, []string{"src/b"}, []string{"bad pattern"}),
		archDep("b", "src/b", nil, nil, nil, nil, nil),
	})
	errs, _ = checkArchDepsFixture(t, root, doc2)
	got = strings.Join(errs, "\n")
	for _, want := range []string{
		"[architecture-dependency]", "is not declared in tree",
		"must not contain target src/a itself",
		"appears in both depends_on and forbidden_depends_on",
		"invalid imports pattern",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// target 在 ignored 子树、重复 target。
	ignTree := []map[string]any{
		archSet(archTestNode("node_modules", "dir", "local"), "ignore", "all"),
		archChildren(archTestNode("src", "dir", "directory"), archTestNode("a.go", "file", "source")),
	}
	doc3 := archDoc(ignTree, nil, []map[string]any{
		archDep("a", "src", nil, nil, nil, nil, []string{"std"}),
		archDep("dup", "src", nil, nil, nil, nil, []string{"std"}),
		archDep("ign", "node_modules", nil, nil, nil, nil, []string{"std"}),
	})
	errs, _ = checkArchDepsFixture(t, root, doc3)
	got = strings.Join(errs, "\n")
	for _, want := range []string{"duplicate target src", "target node_modules must not be ignored"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureDependencyMostSpecificTargetWins(t *testing.T) {
	root := t.TempDir()
	tree := []map[string]any{
		archChildren(archTestNode("src", "dir", "directory"),
			archTestNode("main.go", "file", "source"),
			archTestNode("special.go", "file", "source"),
		),
	}
	doc := archDoc(tree, nil, []map[string]any{
		archDep("base", "src", nil, nil, nil, nil, []string{"std"}),
		archDep("special", "src/special.go", nil, nil, nil, nil, []string{"std", "net/http"}),
	})
	errs, deps := checkArchDepsFixture(t, root, doc)
	if len(errs) != 0 {
		t.Fatalf("specific target fixture reported: %v", errs)
	}
	if got := archOwnerDependency("src/main.go", deps); got == nil || got.ID != "base" {
		t.Fatalf("main.go owner = %v, want base", got)
	}
	if got := archOwnerDependency("src/special.go", deps); got == nil || got.ID != "special" {
		t.Fatalf("special.go owner = %v, want special", got)
	}
}

// ---------- boundary / import ----------

func TestArchitectureBoundaryGoImports(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "api/a/a.go", "package a\n\nimport \"example.com/demo/b\"\n\nvar _ = b.V\n")
	writeCapFile(t, root, "api/b/b.go", "package b\n\nconst V = 1\n")
	tree := []map[string]any{
		archChildren(archTestNode("api", "dir", "directory"),
			archTestNode("go.mod", "file", "config"),
			archChildren(archTestNode("a", "dir", "directory"), archTestNode("a.go", "file", "source")),
			archChildren(archTestNode("b", "dir", "directory"), archTestNode("b.go", "file", "source")),
		),
	}
	baseDeps := []map[string]any{
		archDep("a", "api/a", nil, nil, nil, nil, []string{"std"}),
		archDep("b", "api/b", nil, nil, nil, nil, []string{"std"}),
	}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, baseDeps)), "\n")
	if !strings.Contains(got, "[architecture-boundary]") || !strings.Contains(got, "may not depend on dependency b") {
		t.Fatalf("disallowed Go dependency not reported: %s", got)
	}
	// depends_on 放行。
	deps2 := []map[string]any{
		archDep("a", "api/a", []string{"api/b"}, nil, nil, nil, []string{"std"}),
		archDep("b", "api/b", nil, nil, nil, nil, []string{"std"}),
	}
	if errs := checkArchImportsFixture(t, root, archDoc(tree, nil, deps2)); len(errs) != 0 {
		t.Fatalf("allowed Go dependency reported: %v", errs)
	}
	// depended_by 反向放行。
	deps3 := []map[string]any{
		archDep("a", "api/a", nil, nil, nil, nil, []string{"std"}),
		archDep("b", "api/b", nil, []string{"api/a"}, nil, nil, []string{"std"}),
	}
	if errs := checkArchImportsFixture(t, root, archDoc(tree, nil, deps3)); len(errs) != 0 {
		t.Fatalf("allowed via depended_by reported: %v", errs)
	}
	// forbidden 优先。
	deps4 := []map[string]any{
		archDep("a", "api/a", []string{"api/b"}, nil, []string{"api/b"}, nil, []string{"std"}),
		archDep("b", "api/b", nil, []string{"api/a"}, nil, nil, []string{"std"}),
	}
	got = strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps4)), "\n")
	if !strings.Contains(got, "[architecture-boundary]") || !strings.Contains(got, "forbids depending on api/b") {
		t.Fatalf("forbidden_depends_on not reported: %s", got)
	}
	deps5 := []map[string]any{
		archDep("a", "api/a", []string{"api/b"}, nil, nil, nil, []string{"std"}),
		archDep("b", "api/b", nil, []string{"api/a"}, nil, []string{"api/a"}, []string{"std"}),
	}
	got = strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps5)), "\n")
	if !strings.Contains(got, "[architecture-boundary]") || !strings.Contains(got, "forbids being depended on by api/a/a.go") {
		t.Fatalf("forbidden_depended_by not reported: %s", got)
	}
}

func TestArchitectureBoundaryWebRelativeImports(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "src/a/main.ts", "import { b } from '../b/lib'\nimport { missing } from './nope'\nconsole.log(b, missing)\n")
	writeCapFile(t, root, "src/b/lib.ts", "export const b = 1\n")
	tree := []map[string]any{
		archChildren(archTestNode("src", "dir", "directory"),
			archChildren(archTestNode("a", "dir", "directory"), archTestNode("main.ts", "file", "source")),
			archChildren(archTestNode("b", "dir", "directory"), archTestNode("lib.ts", "file", "source")),
		),
	}
	deps := []map[string]any{
		archDep("a", "src/a", nil, nil, nil, nil, []string{}),
		archDep("b", "src/b", nil, nil, nil, nil, []string{}),
	}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps)), "\n")
	if !strings.Contains(got, "[architecture-boundary]") || !strings.Contains(got, "may not depend on dependency b") || !strings.Contains(got, "cannot resolve relative import ./nope") {
		t.Fatalf("web boundary violations not reported: %s", got)
	}
}

func TestArchitectureBoundaryGoPackageConsistencyRemoved(t *testing.T) {
	// 同一 Go 目录允许通过单文件 target 做显式例外（最长 target 覆盖）。
	root := t.TempDir()
	writeCapFile(t, root, "api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "api/p/a.go", "package p\n\nimport \"net/http\"\n\nvar _ = http.MethodGet\n")
	writeCapFile(t, root, "api/p/special.go", "package p\n\nimport \"net/http\"\n\nvar _ = http.MethodPost\n")
	tree := []map[string]any{
		archChildren(archTestNode("api", "dir", "directory"),
			archTestNode("go.mod", "file", "config"),
			archChildren(archTestNode("p", "dir", "directory"),
				archTestNode("a.go", "file", "source"), archTestNode("special.go", "file", "source"),
			),
		),
	}
	deps := []map[string]any{
		archSet(archDep("p", "api/p", nil, nil, nil, nil, []string{"std"}), "forbidden_imports", []string{"net/http"}),
		archDep("special", "api/p/special.go", nil, nil, nil, nil, []string{"std"}),
	}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps)), "\n")
	if !strings.Contains(got, "[architecture-import]") || !strings.Contains(got, "api/p/a.go") || strings.Contains(got, "api/p/special.go") {
		t.Fatalf("file-level forbidden_imports exception not applied correctly: %s", got)
	}
}

func TestArchitectureImportWhitelistAndForbidden(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "api/a/a.go", "package a\n\nimport (\n\t\"net/http\"\n\t\"example.com/third/pkg\"\n)\n\nvar _ = http.MethodGet\nvar _ = pkg.V\n")
	writeCapFile(t, root, "web/main.ts", "import { x } from 'axios'\nimport { y } from 'vue'\nconsole.log(x, y)\n")
	tree := []map[string]any{
		archChildren(archTestNode("api", "dir", "directory"),
			archTestNode("go.mod", "file", "config"),
			archChildren(archTestNode("a", "dir", "directory"), archTestNode("a.go", "file", "source")),
		),
		archChildren(archTestNode("web", "dir", "directory"), archTestNode("main.ts", "file", "source")),
	}
	deps := []map[string]any{
		archDep("api-a", "api/a", nil, nil, nil, nil, []string{"std"}),
		archDep("web-main", "web", nil, nil, nil, nil, []string{"vue"}),
	}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps)), "\n")
	if !strings.Contains(got, "[architecture-import]") || !strings.Contains(got, "not allowed by dependency api-a") || !strings.Contains(got, "not allowed by dependency web-main") {
		t.Fatalf("import whitelist violations not reported: %s", got)
	}
	// forbidden_imports 优先于 imports，std 允许的库也可被显式禁止。
	deps2 := []map[string]any{
		archSet(archDep("api-a", "api/a", nil, nil, nil, nil, []string{"std"}), "forbidden_imports", []string{"net/http"}),
		archDep("web-main", "web", nil, nil, nil, nil, []string{"vue", "axios"}),
	}
	got = strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps2)), "\n")
	if !strings.Contains(got, "[architecture-import]") || !strings.Contains(got, "imports net/http in dependency api-a") {
		t.Fatalf("forbidden_imports not reported: %s", got)
	}
	if strings.Contains(got, "axios") {
		t.Fatalf("allowed axios import must not be reported: %s", got)
	}
}

func TestArchitectureImportExplicitStdlibWhitelist(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "api/go.mod", "module example.com/demo\n\ngo 1.27.0\n")
	writeCapFile(t, root, "api/a/a.go", "package a\n\nimport (\n\t\"context\"\n\t\"os/exec\"\n)\n\nvar _ = context.Background\nvar _ = exec.Command\n")
	tree := []map[string]any{
		archChildren(archTestNode("api", "dir", "directory"),
			archTestNode("go.mod", "file", "config"),
			archChildren(archTestNode("a", "dir", "directory"), archTestNode("a.go", "file", "source")),
		),
	}
	deps := []map[string]any{
		archDep("api-a", "api/a", nil, nil, nil, nil, []string{"context"}),
	}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps)), "\n")
	if !strings.Contains(got, "[architecture-import]") || !strings.Contains(got, "imports package os/exec not allowed") || strings.Contains(got, "imports package context") {
		t.Fatalf("explicit stdlib whitelist not enforced correctly: %s", got)
	}
	// std 聚合别名与逐项标准库包不能同时出现；否则不能达到收紧目的。
	depsBoth := []map[string]any{
		archDep("api-a", "api/a", nil, nil, nil, nil, []string{"std", "context"}),
	}
	got = strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, depsBoth)), "\n")
	if strings.Contains(got, "imports package os/exec") {
		t.Fatalf("std alias should allow stdlib in this fixture: %s", got)
	}
}

func TestArchitectureImportParseFailure(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "a/bad.go", "package a\n\nimport (\n")
	tree := []map[string]any{
		archChildren(archTestNode("a", "dir", "directory"), archTestNode("bad.go", "file", "source")),
	}
	deps := []map[string]any{archDep("a", "a", nil, nil, nil, nil, []string{"std"})}
	got := strings.Join(checkArchImportsFixture(t, root, archDoc(tree, nil, deps)), "\n")
	if !strings.Contains(got, "[architecture-import]") || !strings.Contains(got, "parse imports") {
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
}
