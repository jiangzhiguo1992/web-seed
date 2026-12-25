package check

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/skeleton"
)

func writeIndexMetaFixture(t *testing.T, root string) {
	t.Helper()
	body := mustRead(t, filepath.Join(repoRoot(t), "contracts", "_meta", "index.yaml"))
	writeFixtureFile(t, root, "contracts/_meta/index.yaml", string(body))
}

// writeIndexFixture 写入带合法 header/meta 的 index；contractsBody 必须包含 index 叶与 _meta.index 模板。
func writeIndexFixture(t *testing.T, root, contractsBody, appsBody string) {
	t.Helper()
	writeIndexMetaFixture(t, root)
	body := "id: index\n" +
		"summary: \"索引测试\"\n" +
		"do_not:\n  - \"索引测试\"\n" +
		"contracts:\n" + contractsBody +
		"apps:\n" + appsBody
	writeFixtureFile(t, root, "contracts/index.yaml", body)
}

const indexBaseContract = `  index: { id: index, desc: "本文件", meta: meta.index }
`
const indexBaseMeta = `  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
`
const indexBaseApps = `  placeholder: { desc: "占位", kind: infra, ignore: none }
`

func newIndexChecker(root string) *Checker {
	return &Checker{root: root, skipCodeLayout: true}
}

func TestIndexMinimalValid(t *testing.T) {
	root := t.TempDir()
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("minimal index reported: %v", c.errs)
	}
}

func TestIndexMetaHeaderFields(t *testing.T) {
	c := &Checker{root: repoRoot(t)}
	schema, err := c.loadSchemaByType("index")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"id", "summary", "do_not", "contracts", "apps"} {
		if _, ok := contractspec.FindField(schema.Fields, name); !ok {
			t.Fatalf("meta.index must declare top-level field %q", name)
		}
	}
	for _, name := range []string{"owner_module", "schema_version", "stability"} {
		if _, ok := contractspec.FindField(schema.Fields, name); ok {
			t.Fatalf("meta.index must not declare top-level field %q", name)
		}
	}
}

func TestIndexRejectsLegacyShape(t *testing.T) {
	root := t.TempDir()
	writeIndexMetaFixture(t, root)
	writeFixtureFile(t, root, "contracts/index.yaml", `schema_version: 1
routes: []
entries:
  - { path: index.yaml, summary: "x" }
`)
	c := newIndexChecker(root)
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`unknown top-level field "schema_version"`,
		`unknown top-level field "routes"`,
		`unknown top-level field "entries"`,
		`contracts must be a non-empty mapping`,
		`apps must be a non-empty mapping`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing legacy-shape error %q in:\n%s", want, got)
		}
	}
}

func TestIndexRequiresHeader(t *testing.T) {
	root := t.TempDir()
	writeIndexMetaFixture(t, root)
	writeFixtureFile(t, root, "contracts/index.yaml", `contracts:
  index: { id: index, desc: "本文件", meta: meta.index }
  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
apps:
  placeholder: { desc: "占位", kind: infra, ignore: none }
`)
	c := newIndexChecker(root)
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{`missing required field "id"`, `missing required field "summary"`, `missing required field "do_not"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing header error %q in:\n%s", want, got)
		}
	}
}

func TestIndexDirectoryAndCoverage(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/data/tables/x.yaml", "id: data.tables.x\n")
	writeFixtureFile(t, root, "contracts/.gitkeep", "")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"missing entry for data/",
		"missing entry for data/tables/",
		"missing entry for data/tables/x.yaml",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing coverage error %q in:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "[index-contracts-tree]") {
		t.Fatalf("missing contracts rule id in:\n%s", got)
	}
	if strings.Contains(got, ".gitkeep") {
		t.Fatalf("hidden placeholder must not require an index entry: %s", got)
	}

	writeIndexFixture(t, root, indexBaseContract+`  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
  data:
    tables:
      x: { desc: "缺目录描述" }
`, indexBaseApps)
	c = newIndexChecker(root)
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "contracts.data.tables.$desc is required") {
		t.Fatalf("missing directory description not reported: %s", got)
	}
}

func writeAssociatedIndexFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\n")
	writeFixtureFile(t, root, "contracts/x/a.yaml", "id: x.a\n")
	writeFixtureFile(t, root, "contracts/x/b.yaml", "id: x.b\n")
	writeFixtureFile(t, root, "Makefile", "gen-x:\n\t@true\n")
	writeFixtureFile(t, root, "scripts/cmd/internal/check/x_test.go", "package check\n")
	writeFixtureFile(t, root, "apps/a.txt", "a\n")
	writeIndexFixture(t, root, `  index: { id: index, desc: "本文件", meta: meta.index }
  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
    x: { id: meta.x, desc: "模板", apps: [ "apps/a.txt" ] }
  x:
    $desc: "契约文件"
    a: { id: x.a, desc: "A", meta: meta.x, gen: ["make gen-x"], test: ["scripts/cmd/internal/check/x_test.go"] }
    b: { id: x.b, desc: "B", meta: meta.x }
`, `  a.txt: { desc: "A 实现", kind: contract, ignore: none, contracts: [ "meta.x", "x.a", "x.b" ] }
`)
	return root
}

func TestIndexAssociationsValid(t *testing.T) {
	root := writeAssociatedIndexFixture(t)
	c := newIndexChecker(root)
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("valid index associations reported: %v", c.errs)
	}
}

func TestIndexAssociationErrors(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "template apps misses referencing path",
			old:  `x: { id: meta.x, desc: "模板", apps: [ "apps/a.txt" ] }`,
			new:  `x: { id: meta.x, desc: "模板", apps: [  ] }`,
			want: "[index-template-apps] contracts/index.yaml: template meta.x must have at least one apps path",
		},
		{
			name: "template apps points to unknown path",
			old:  `apps: [ "apps/a.txt" ] }`,
			new:  `apps: [ "apps/nope.txt" ] }`,
			want: "is not in the apps tree",
		},
		{
			name: "template apps lists path that does not reference it",
			old:  `contracts: [ "meta.x", "x.a", "x.b" ] }`,
			new:  `contracts: [ "x.a", "x.b" ] }`,
			want: "does not include meta.x",
		},
		{
			name: "meta points to unknown template",
			old:  `a: { id: x.a, desc: "A", meta: meta.x`,
			new:  `a: { id: x.a, desc: "A", meta: meta.y`,
			want: "meta points to unknown template meta.y",
		},
		{
			name: "missing meta",
			old:  `b: { id: x.b, desc: "B", meta: meta.x }`,
			new:  `b: { id: x.b, desc: "B" }`,
			want: "b meta must be a non-empty template id",
		},
		{
			name: "missing id",
			old:  `a: { id: x.a, desc: "A", meta: meta.x`,
			new:  `a: { desc: "A", meta: meta.x`,
			want: "missing id (file id is x.a)",
		},
		{
			name: "mismatched id",
			old:  `a: { id: x.a, desc: "A", meta: meta.x`,
			new:  `a: { id: x.wrong, desc: "A", meta: meta.x`,
			want: "id x.wrong does not match file id x.a",
		},
		{
			name: "missing desc",
			old:  `a: { id: x.a, desc: "A", meta: meta.x`,
			new:  `a: { id: x.a, meta: meta.x`,
			want: "contracts.x.a desc must be a non-empty string",
		},
		{
			name: "missing gen target",
			old:  `gen: ["make gen-x"]`,
			new:  `gen: ["make gen-missing"]`,
			want: `target "gen-missing" is not in Makefile`,
		},
		{
			name: "missing test file",
			old:  `test: ["scripts/cmd/internal/check/x_test.go"]`,
			new:  `test: ["scripts/cmd/internal/check/missing_test.go"]`,
			want: "file scripts/cmd/internal/check/missing_test.go does not exist",
		},
		{
			name: "unknown leaf field",
			old:  `desc: "A", meta:`,
			new:  `desc: "A", summary: "x", meta:`,
			want: `unknown field "summary"`,
		},
		{
			name: "empty gen list",
			old:  `gen: ["make gen-x"]`,
			new:  `gen: []`,
			want: "gen must not be empty when present",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := writeAssociatedIndexFixture(t)
			body, err := os.ReadFile(root + "/contracts/index.yaml")
			if err != nil {
				t.Fatal(err)
			}
			text := string(body)
			if !strings.Contains(text, tc.old) {
				t.Fatalf("fixture anchor missing: %q", tc.old)
			}
			writeFixtureFile(t, root, "contracts/index.yaml", strings.Replace(text, tc.old, tc.new, 1))
			c := newIndexChecker(root)
			c.checkIndex()
			if got := strings.Join(c.errs, "\n"); !strings.Contains(got, tc.want) {
				t.Fatalf("missing error %q in:\n%s", tc.want, got)
			}
		})
	}
}

func TestIndexRequiresFileTopLevelID(t *testing.T) {
	root := writeAssociatedIndexFixture(t)
	writeFixtureFile(t, root, "contracts/x/a.yaml", "summary: A\n")
	c := newIndexChecker(root)
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "contracts.x.a file has no top-level id") {
		t.Fatalf("missing top-level file id not reported: %s", got)
	}
}

func TestIndexHiddenEntriesRejected(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/.hidden", "x\n")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta+`  .hidden: { desc: "隐藏文件" }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "must not name a hidden file or directory") {
		t.Fatalf("hidden index entry not rejected: %s", got)
	}
	if strings.Contains(got, "missing entry for .hidden") {
		t.Fatalf("hidden file must not be required in coverage: %s", got)
	}
}

func TestIndexNonYAMLFileIsDocument(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/notes.txt", "notes\n")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta+`  notes: { desc: "说明文本" }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("non-YAML document leaf reported: %v", c.errs)
	}
}

func TestIndexYMLFileIsTemplateContract(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\n")
	writeFixtureFile(t, root, "contracts/x/a.yml", "id: x.a\n")
	writeFixtureFile(t, root, "apps/a.txt", "a\n")
	writeIndexFixture(t, root, `  index: { id: index, desc: "本文件", meta: meta.index }
  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
    x: { id: meta.x, desc: "模板", apps: [ "apps/a.txt" ] }
  x:
    $desc: "契约"
    a: { id: x.a, desc: "A", meta: meta.x }
`, `  a.txt: { desc: "A 实现", kind: contract, ignore: none, contracts: [ "meta.x", "x.a" ] }
`)
	c := newIndexChecker(root)
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf(".yml contract file was not treated as YAML: %v", c.errs)
	}
}

func TestIndexReportsYAMLLoadError(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/x/a.yaml", "id: [\n")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta+`  x:
    $desc: "契约"
    a: { id: x.a, desc: "A", meta: meta.x }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.load] contracts/index.yaml: load contracts/x/a.yaml") {
		t.Fatalf("YAML load error in index leaf not reported: %s", got)
	}
}

func TestIndexReportsEmptyYAMLLoadError(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/x/a.yaml", "\n")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta+`  x:
    $desc: "契约"
    a: { id: x.a, desc: "A", meta: meta.x }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.load] contracts/index.yaml: load contracts/x/a.yaml") {
		t.Fatalf("empty YAML in index leaf not reported as load error: %s", got)
	}
}

func TestIndexRejectsPathLikeKeys(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/data/tables/x.yaml", "id: data.tables.x\n")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta+`  data/tables:
    $desc: "路径式 key"
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "has invalid entry key") {
		t.Fatalf("path-like index key not rejected: %s", got)
	}
}

func TestIndexMultipleFilesSameStem(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/foo.yaml", "id: foo\n")
	writeFixtureFile(t, root, "contracts/foo.md", "foo\n")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta+`  foo: { desc: "同名文件" }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "resolves to multiple files") {
		t.Fatalf("multiple files with same stem not reported: %s", got)
	}
}

func TestIndexRejectsDottedKeysOutsideMeta(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/data/x.y.yaml", "id: data.x.y\n")
	writeIndexFixture(t, root, indexBaseContract+indexBaseMeta+`  data:
    $desc: "数据"
    x.y: { id: data.x.y, desc: "含点 key" }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "dotted key is only allowed for _meta files") {
		t.Fatalf("dotted contract key not reported: %s", got)
	}
}

func TestIndexRejectsNestedMetaDirectory(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/nested/t.yaml", "id: meta.t\n")
	writeIndexFixture(t, root, indexBaseContract+`  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
    nested:
      $desc: "嵌套目录"
      t: { id: meta.t, desc: "模板" }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "nested directory is not allowed under _meta") {
		t.Fatalf("nested _meta directory not reported: %s", got)
	}
}

func TestIndexDottedMetaKeyDisplay(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/data.tables.yaml", "id: meta.data.tables\n")
	writeFixtureFile(t, root, "contracts/data/tables/x.yaml", "id: data.tables.x\n")
	writeIndexFixture(t, root, indexBaseContract+`  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
    data.tables: { id: meta.data.tables, apps: [  ] }
  data:
    $desc: "数据"
    tables:
      $desc: "表"
      x: { id: data.tables.x, desc: "表", meta: meta.data.tables }
`, indexBaseApps)
	c := newIndexChecker(root)
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, `contracts._meta["data.tables"] desc must be a non-empty string`) {
		t.Fatalf("dotted meta key was not quoted in diagnostic: %s", got)
	}
}

func TestIndexCoversCurrentRepository(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("contracts/index.yaml is incomplete or inconsistent:\n%s", strings.Join(c.errs, "\n"))
	}
	c.errs = nil
	c.checkMetaDoNotCoverage()
	if len(c.errs) != 0 {
		t.Fatalf("contracts/_meta do_not coverage is incomplete:\n%s", strings.Join(c.errs, "\n"))
	}
}

func TestIndexAppsDescUsesDoubleQuotes(t *testing.T) {
	text := mustReadText(t, filepath.Join(repoRoot(t), "contracts/index.yaml"))
	idx := strings.Index(text, "\napps:\n")
	if idx < 0 {
		t.Fatal("contracts/index.yaml has no apps section")
	}
	for i, line := range strings.Split(text[idx:], "\n") {
		if strings.Contains(line, "desc:") && !strings.Contains(line, `desc: "`) {
			t.Fatalf("apps desc must use double quotes at apps section line %d: %s", i+1, line)
		}
	}
}

func TestMetaDoNotCoverage(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/a.yaml", "id: meta.a\ndo_not:\n  - \"[设计] a 的禁止项\"\n")
	writeFixtureFile(t, root, "contracts/_meta/b.yaml", "id: meta.b\ndo_not: []\n")
	writeFixtureFile(t, root, "contracts/_meta/c.yaml", "id: meta.c\ndo_not:\n  - \"a 的禁止项\"\n")
	writeFixtureFile(t, root, "contracts/_meta/d.yaml", "id: meta.d\n")
	writeFixtureFile(t, root, "contracts/_meta/e.yaml", "id: meta.e\ndo_not:\n  - \"[设计]\"\n")
	c := &Checker{root: root}
	c.checkMetaDoNotCoverage()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"contracts/_meta/b.yaml: do_not must not be empty",
		"contracts/_meta/c.yaml: do_not[0] must start with [设计], [流程] or [安全]",
		"contracts/_meta/d.yaml: do_not is required",
		"contracts/_meta/e.yaml: do_not[0] must start with [设计], [流程] or [安全]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing meta-do_not error %q in:\n%s", want, got)
		}
	}
}

func writeAppsFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "apps/a.txt", "a\n")
	writeFixtureFile(t, root, "apps/dir/b.go", "package dir\n")
	writeFixtureFile(t, root, "apps/dir/node_modules/x.js", "x\n")
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\n")
	writeFixtureFile(t, root, "contracts/x/a.yaml", "id: x.a\n")
	writeFixtureFile(t, root, "Makefile", "gen-x:\n\t@true\n")
	writeFixtureFile(t, root, "scripts/cmd/internal/check/x_test.go", "package check\n")
	bDigest, err := skeleton.Digest("b.go", []byte("package dir\n"))
	if err != nil {
		t.Fatal(err)
	}
	writeIndexFixture(t, root, indexBaseContract+`  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
    x: { id: meta.x, desc: "模板", apps: [ "apps/dir", "apps/dir/b.go" ] }
  x:
    $desc: "契约"
    a: { id: x.a, desc: "X 契约", meta: meta.x }
`, `  a.txt: { desc: "A 文件", kind: infra, ignore: none }
  dir:
    $props: { desc: "契约目录", kind: contract, ignore: none, contracts: [ "meta.x", "x.a" ], gen: [ "make gen-x" ], test: [ "scripts/cmd/internal/check/x_test.go" ] }
    b.go: { desc: "B 文件", kind: contract, ignore: none, contracts: [ "meta.x", "x.a" ], gen: [ "make gen-x" ], test: [ "scripts/cmd/internal/check/x_test.go" ], skeleton: "`+bDigest+`" }
    node_modules:
      $props: { desc: "依赖目录", kind: free, ignore: all }
`)
	return root
}

func TestIndexContractSkeletonRejectsStaleDigest(t *testing.T) {
	root := writeAppsFixture(t)
	writeFixtureFile(t, root, "apps/dir/b.go", "package dir\n\nfunc AddedExported() {}\n")
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[index-contract-skeleton]") || !strings.Contains(got, "skeleton is stale or edited") {
		t.Fatalf("stale skeleton not rejected: %s", got)
	}
	if _, err := skeleton.Digest("b.go", []byte("package dir\n\nfunc AddedExported() {}\n")); err != nil {
		t.Fatal(err)
	}
}

func TestIndexAppsValid(t *testing.T) {
	root := writeAppsFixture(t)
	c := &Checker{root: root}
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("valid apps tree reported: %v", c.errs)
	}
}

func TestIndexAppsCoverageAndExistence(t *testing.T) {
	root := writeAppsFixture(t)
	writeFixtureFile(t, root, "apps/extra.txt", "extra\n")
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[index-apps-tree]") || !strings.Contains(got, "missing apps entry for apps/extra.txt") {
		t.Fatalf("missing apps coverage not reported: %s", got)
	}

	body := strings.Replace(mustReadText(t, filepath.Join(root, "contracts/index.yaml")), "apps:\n", "apps:\n  ghost.txt: { desc: \"不存在的文件\", kind: infra, ignore: none }\n", 1)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c = &Checker{root: root}
	c.checkIndex()
	got = strings.Join(c.errs, "\n")
	if !strings.Contains(got, "does not exist") {
		t.Fatalf("missing declared app entry not reported: %s", got)
	}
}

func TestIndexAppsIgnoreAllowsMissing(t *testing.T) {
	root := writeAppsFixture(t)
	body := strings.Replace(mustReadText(t, filepath.Join(root, "contracts/index.yaml")), "apps:\n", "apps:\n  cache: { desc: \"本地产物\", kind: free, ignore: all }\n", 1)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c := &Checker{root: root}
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("ignore=all missing entry must be allowed: %v", c.errs)
	}
}

func TestIndexAppsMissingDirectoryReported(t *testing.T) {
	root := writeAppsFixture(t)
	writeFixtureFile(t, root, "apps/extra/nested.txt", "extra\n")
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[index-apps-tree]") || !strings.Contains(got, "missing apps entry for apps/extra") {
		t.Fatalf("missing apps directory entry not reported: %s", got)
	}
}

func TestIndexAppsHiddenFileMustBeListed(t *testing.T) {
	root := writeAppsFixture(t)
	writeFixtureFile(t, root, "apps/.hidden", "hidden\n")
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "missing apps entry for apps/.hidden") {
		t.Fatalf("hidden apps file must be covered: %s", got)
	}
}

func TestIndexAppsIgnoreAIIsNotIgnored(t *testing.T) {
	root := writeAppsFixture(t)
	body := strings.Replace(
		mustReadText(t, filepath.Join(root, "contracts/index.yaml")),
		"apps:\n",
		"apps:\n  secret.txt: { desc: \"AI 隐藏但受约束的文件\", kind: infra, ignore: ai }\n",
		1,
	)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "does not exist") {
		t.Fatalf("ignore=ai missing file must still fail existence: %s", got)
	}

	writeFixtureFile(t, root, "apps/secret.txt", "secret\n")
	writeFixtureFile(t, root, "apps/ai_dir/child.txt", "child\n")
	body = strings.Replace(
		body,
		"apps:\n",
		"apps:\n  ai_dir: { $props: { desc: \"AI 隐藏但受约束的目录\", kind: infra, ignore: ai } }\n",
		1,
	)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c = &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "missing apps entry for apps/ai_dir/child.txt") {
		t.Fatalf("ignore=ai directory children must still be covered: %s", got)
	}
}

func TestIndexAppsRejectsDotSegments(t *testing.T) {
	for _, key := range []string{".", ".."} {
		t.Run(key, func(t *testing.T) {
			root := writeAppsFixture(t)
			body := strings.Replace(
				mustReadText(t, filepath.Join(root, "contracts/index.yaml")),
				"apps:\n",
				"apps:\n  \""+key+"\": { desc: \"路径穿越\", kind: infra, ignore: none }\n",
				1,
			)
			writeFixtureFile(t, root, "contracts/index.yaml", body)
			c := &Checker{root: root}
			c.checkIndex()
			if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "has invalid apps entry key") {
				t.Fatalf("dot segment %q must be rejected: %s", key, got)
			}
		})
	}
}

func TestIndexAppsDirectoryDeclaredAsFile(t *testing.T) {
	root := writeAppsFixture(t)
	writeFixtureFile(t, root, "apps/ops/readme.txt", "x\n")
	body := strings.Replace(
		mustReadText(t, filepath.Join(root, "contracts/index.yaml")),
		"apps:\n",
		"apps:\n  ops: { desc: \"被误声明为文件\", kind: infra, ignore: none }\n",
		1,
	)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "is declared as file but is dir on disk") {
		t.Fatalf("directory declared as file not reported: %s", got)
	}
}

func TestIndexAppsGitTrackingSemantics(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}

	t.Run("ignore all cannot hide tracked files", func(t *testing.T) {
		root := writeAppsFixture(t)
		runGit(t, root, "init", "-q")
		runGit(t, root, "add", "apps/a.txt")
		body := strings.Replace(
			mustReadText(t, filepath.Join(root, "contracts/index.yaml")),
			`a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			`a.txt: { desc: "A 文件", kind: free, ignore: all }`,
			1,
		)
		writeFixtureFile(t, root, "contracts/index.yaml", body)
		c := &Checker{root: root}
		c.checkIndex()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "contains git-tracked file apps/a.txt") {
			t.Fatalf("git-tracked ignore=all file not rejected: %s", got)
		}
	})

	t.Run("ignore ai must be tracked", func(t *testing.T) {
		root := writeAppsFixture(t)
		runGit(t, root, "init", "-q")
		writeFixtureFile(t, root, "apps/secret.txt", "secret\n")
		body := strings.Replace(
			mustReadText(t, filepath.Join(root, "contracts/index.yaml")),
			"apps:\n",
			"apps:\n  secret.txt: { desc: \"AI 隐藏但受约束的文件\", kind: infra, ignore: ai }\n",
			1,
		)
		writeFixtureFile(t, root, "contracts/index.yaml", body)
		c := &Checker{root: root}
		c.checkIndex()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must be git-tracked") {
			t.Fatalf("untracked ignore=ai file not rejected: %s", got)
		}

		runGit(t, root, "add", "apps/secret.txt")
		c = &Checker{root: root}
		c.checkIndex()
		if len(c.errs) != 0 {
			t.Fatalf("tracked ignore=ai file rejected: %v", c.errs)
		}
	})
}

func TestIndexAppsFieldRules(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "invalid kind",
			old:  `a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			new:  `a.txt: { desc: "A 文件", kind: misc, ignore: none }`,
			want: `not in enum [infra generated contract free]`,
		},
		{
			name: "invalid ignore",
			old:  `a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			new:  `a.txt: { desc: "A 文件", kind: infra, ignore: weird }`,
			want: `not in enum [none git ai all]`,
		},
		{
			name: "extension field removed",
			old:  `a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			new:  `a.txt: { desc: "A 文件", kind: infra, ignore: none, extension: weird }`,
			want: `unknown field "extension"`,
		},
		{
			name: "infra cannot own contracts",
			old:  `a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			new:  `a.txt: { desc: "A 文件", kind: infra, ignore: none, contracts: [ "x.a" ] }`,
			want: "kind=infra must not declare contracts",
		},
		{
			name: "generated requires gen",
			old:  `kind: contract, ignore: none, contracts: [ "meta.x", "x.a" ], gen: [ "make gen-x" ], test: [ "scripts/cmd/internal/check/x_test.go" ], skeleton:`,
			new:  `kind: generated, ignore: none, contracts: [ "meta.x", "x.a" ], test: [ "scripts/cmd/internal/check/x_test.go" ], skeleton:`,
			want: "kind=generated must declare gen",
		},
		{
			name: "free must be ignored",
			old:  `a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			new:  `a.txt: { desc: "A 文件", kind: free, ignore: none }`,
			want: "kind=free must use ignore=git or all",
		},
		{
			name: "contract kind requires contracts and gen",
			old:  `b.go: { desc: "B 文件", kind: contract, ignore: none, contracts: [ "meta.x", "x.a" ], gen: [ "make gen-x" ], test: [ "scripts/cmd/internal/check/x_test.go" ], skeleton:`,
			new:  `b.go: { desc: "B 文件", kind: contract, ignore: none, skeleton:`,
			want: "kind=contract must declare contracts",
		},
		{
			name: "contract ref must exist",
			old:  `contracts: [ "meta.x", "x.a" ]`,
			new:  `contracts: [ "meta.x", "missing.contract" ]`,
			want: `"missing.contract" is not a contract or template id`,
		},
		{
			name: "gen must point at Makefile target",
			old:  `gen: [ "make gen-x" ]`,
			new:  `gen: [ "make gen-missing" ]`,
			want: `target "gen-missing" is not in Makefile`,
		},
		{
			name: "test file must exist",
			old:  `test: [ "scripts/cmd/internal/check/x_test.go" ]`,
			new:  `test: [ "scripts/cmd/internal/check/missing_test.go" ]`,
			want: "file scripts/cmd/internal/check/missing_test.go does not exist",
		},
		{
			name: "wrong file type",
			old:  `a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			new:  `a.txt: { $props: { desc: "A 文件", kind: infra, ignore: none } }`,
			want: "is declared as dir but is file on disk",
		},
		{
			name: "invalid path key",
			old:  `a.txt: { desc: "A 文件", kind: infra, ignore: none }`,
			new:  `a/b: { desc: "A 文件", kind: infra, ignore: none }`,
			want: "has invalid apps entry key",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := writeAppsFixture(t)
			body := mustReadText(t, filepath.Join(root, "contracts/index.yaml"))
			if !strings.Contains(body, tc.old) {
				t.Fatalf("fixture anchor missing: %q", tc.old)
			}
			writeFixtureFile(t, root, "contracts/index.yaml", strings.Replace(body, tc.old, tc.new, 1))
			c := &Checker{root: root}
			c.checkIndex()
			got := strings.Join(c.errs, "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("missing error %q in:\n%s", tc.want, got)
			}
		})
	}
}

func writeContractCoverageFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\n")
	writeFixtureFile(t, root, "contracts/x/a.yaml", "id: x.a\n")
	writeFixtureFile(t, root, "apps/a.txt", "a\n")
	writeIndexFixture(t, root, indexBaseContract+`  _meta:
    $desc: "模板"
    index: { id: meta.index, desc: "索引模板", apps: [  ] }
    x: { id: meta.x, desc: "X 模板", apps: [ "apps/a.txt" ] }
  x:
    $desc: "X 契约组"
    a: { id: x.a, desc: "X 契约", meta: meta.x }
`, `  a.txt: { desc: "A 实现", kind: infra, ignore: none }
`)
	return root
}

func TestIndexContractCoverageRequiresAppsImplementation(t *testing.T) {
	root := writeContractCoverageFixture(t)
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[index-contract-coverage]") || !strings.Contains(got, "contract x.a has no implementation") {
		t.Fatalf("missing contract coverage error: %s", got)
	}

	body := mustReadText(t, filepath.Join(root, "contracts/index.yaml"))
	body = strings.Replace(
		body,
		`a.txt: { desc: "A 实现", kind: infra, ignore: none }`,
		`a.txt: { desc: "A 实现", kind: contract, ignore: none, contracts: [ "meta.x", "x.a" ] }`,
		1,
	)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c = &Checker{root: root}
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("contract coverage should pass once a real app node references x.a: %v", c.errs)
	}
}

func TestIndexRejectsIgnoredImplementationAsCoverage(t *testing.T) {
	root := writeContractCoverageFixture(t)
	body := mustReadText(t, filepath.Join(root, "contracts/index.yaml"))
	body = strings.Replace(
		body,
		`a.txt: { desc: "A 实现", kind: infra, ignore: none }`,
		`a.txt: { desc: "A 实现", kind: free, ignore: all, contracts: [ "x.a" ] }`,
		1,
	)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "must not declare contracts") {
		t.Fatalf("ignored app entry must not declare contracts: %s", got)
	}
	if !strings.Contains(got, "[index-contract-coverage]") || !strings.Contains(got, "contract x.a has no implementation") {
		t.Fatalf("ignored app entry must not count as implementation coverage: %s", got)
	}
}

func mustReadText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLegacyArchitectureContractRemoved(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{
		"contracts/plug/architecture.yaml",
		"contracts/_meta/plug.architecture.yaml",
		"scripts/cmd/audit_architecture",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s must be removed", rel)
		}
	}
	index := mustReadText(t, filepath.Join(root, "contracts/index.yaml"))
	for _, needle := range []string{"plug.architecture", "plug/architecture", "architecture.yaml"} {
		if strings.Contains(index, needle) {
			t.Fatalf("contracts/index.yaml still references %q", needle)
		}
	}
}

func TestAPILayoutFollowsProjectLayout(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{"api", "init", "scripts", "tools", "third_party", "assets"} {
		info, err := os.Stat(filepath.Join(root, "apps", "api", rel))
		if err != nil || !info.IsDir() {
			t.Fatalf("apps/api/%s must be a directory: %v", rel, err)
		}
	}
	for _, rel := range []string{
		"api/README.md",
		"init/README.md",
		"init/systemd/admin.service.example",
		"scripts/README.md",
		"scripts/schema.sql",
		"scripts/migrations/0001_baseline.sql",
		"tools/README.md",
		"third_party/README.md",
		"assets/README.md",
	} {
		if _, err := os.Stat(filepath.Join(root, "apps", "api", rel)); err != nil {
			t.Fatalf("apps/api/%s must exist: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "apps", "api", "db")); !os.IsNotExist(err) {
		t.Fatalf("apps/api/db must be renamed to scripts: %v", err)
	}
	ignore := mustReadText(t, filepath.Join(root, ".gitignore"))
	if !strings.Contains(ignore, "/apps/api/vendor/") {
		t.Fatal(".gitignore must ignore generated apps/api/vendor/")
	}
}

func TestIndexTemplateAppsRuleReported(t *testing.T) {
	root := writeAssociatedIndexFixture(t)
	body := mustReadText(t, filepath.Join(root, "contracts/index.yaml"))
	body = strings.Replace(body, `apps: [ "apps/a.txt" ]`, `apps: [  ]`, 1)
	writeFixtureFile(t, root, "contracts/index.yaml", body)
	c := newIndexChecker(root)
	c.checkIndex()
	mustContainRule(t, c.errs, "index-template-apps")
}
