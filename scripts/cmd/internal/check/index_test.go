package check

import (
	"os"
	"strings"
	"testing"
)

func TestIndexMinimalValid(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
`)
	c := &Checker{root: root}
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("minimal index reported: %v", c.errs)
	}
}

func TestIndexRejectsLegacyShape(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/index.yaml", `schema_version: 1
routes: []
entries:
  - { path: index.yaml, summary: "x" }
`)
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`unknown top-level field "schema_version"`,
		`unknown top-level field "routes"`,
		`entries must be a non-empty mapping`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing legacy-shape error %q in:\n%s", want, got)
		}
	}
}

func TestIndexDirectoryAndCoverage(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/data/tables/x.yaml", "id: data.tables.x\n")
	writeFixtureFile(t, root, "contracts/.gitkeep", "")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
`)
	c := &Checker{root: root}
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
	if strings.Contains(got, ".gitkeep") {
		t.Fatalf("hidden placeholder must not require an index entry: %s", got)
	}

	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  data:
    tables:
      x: { desc: "缺目录描述" }
`)
	c = &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "entries.data.$desc is required") {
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
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  _meta:
    $desc: "模板"
    x: { id: meta.x, desc: "模板", impl: x }
  x:
    $desc: "契约文件"
    a: { id: x.a, desc: "A", meta: meta.x, gen: ["make gen-x"], test: ["scripts/cmd/internal/check/x_test.go"] }
    b: { id: x.b, desc: "B", meta: meta.x }
`)
	return root
}

func TestIndexAssociationsValid(t *testing.T) {
	root := writeAssociatedIndexFixture(t)
	c := &Checker{root: root}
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
			name: "impl misses one leaf",
			old:  "impl: x }",
			new:  "impl: x.a }",
			want: "does not cover entries.x.b",
		},
		{
			name: "missing impl",
			old:  `x: { id: meta.x, desc: "模板", impl: x }`,
			new:  `x: { id: meta.x, desc: "模板" }`,
			want: "does not cover entries.x.a",
		},
		{
			name: "unknown impl",
			old:  "impl: x }",
			new:  "impl: nope }",
			want: `impl "nope" is not an entries node`,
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
			want: "entries.x.a desc must be a non-empty string",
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
			c := &Checker{root: root}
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
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "entries.x.a file has no top-level id") {
		t.Fatalf("missing top-level file id not reported: %s", got)
	}
}

func TestIndexHiddenEntriesRejected(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/.hidden", "x\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  .hidden: { desc: "隐藏文件" }
`)
	c := &Checker{root: root}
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
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  notes: { desc: "说明文本" }
`)
	c := &Checker{root: root}
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf("non-YAML document leaf reported: %v", c.errs)
	}
}

func TestIndexYMLFileIsTemplateContract(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\n")
	writeFixtureFile(t, root, "contracts/x/a.yml", "id: x.a\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  _meta:
    $desc: "模板"
    x: { id: meta.x, desc: "模板", impl: x }
  x:
    $desc: "契约"
    a: { id: x.a, desc: "A", meta: meta.x }
`)
	c := &Checker{root: root}
	c.checkIndex()
	if len(c.errs) != 0 {
		t.Fatalf(".yml contract file was not treated as YAML: %v", c.errs)
	}
}

func TestIndexReportsYAMLLoadError(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/x/a.yaml", "id: [\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  x:
    $desc: "契约"
    a: { id: x.a, desc: "A", meta: meta.x }
`)
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.load] contracts/index.yaml: load contracts/x/a.yaml") {
		t.Fatalf("YAML load error in index leaf not reported: %s", got)
	}
}

func TestIndexReportsEmptyYAMLLoadError(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/x/a.yaml", "\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  x:
    $desc: "契约"
    a: { id: x.a, desc: "A", meta: meta.x }
`)
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.load] contracts/index.yaml: load contracts/x/a.yaml") {
		t.Fatalf("empty YAML in index leaf not reported as load error: %s", got)
	}
}

func TestIndexRejectsPathLikeKeys(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/data/tables/x.yaml", "id: data.tables.x\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  data/tables:
    $desc: "路径式 key"
`)
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "has invalid entry key") {
		t.Fatalf("path-like index key not rejected: %s", got)
	}
}

func TestIndexMultipleFilesSameStem(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/foo.yaml", "id: foo\n")
	writeFixtureFile(t, root, "contracts/foo.md", "foo\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  foo: { desc: "同名文件" }
`)
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "resolves to multiple files") {
		t.Fatalf("multiple files with same stem not reported: %s", got)
	}
}

func TestIndexRejectsDottedKeysOutsideMeta(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/data/x.y.yaml", "id: data.x.y\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  data:
    $desc: "数据"
    x.y: { id: data.x.y, desc: "含点 key" }
`)
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "dotted key is only allowed for _meta files") {
		t.Fatalf("dotted contract key not reported: %s", got)
	}
}

func TestIndexRejectsNestedMetaDirectory(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/nested/t.yaml", "id: meta.t\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  _meta:
    $desc: "模板"
    nested:
      $desc: "嵌套目录"
      t: { id: meta.t, desc: "模板" }
`)
	c := &Checker{root: root}
	c.checkIndex()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "nested directory is not allowed under _meta") {
		t.Fatalf("nested _meta directory not reported: %s", got)
	}
}

func TestIndexDottedMetaKeyDisplay(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/data.tables.yaml", "id: meta.data.tables\n")
	writeFixtureFile(t, root, "contracts/data/tables/x.yaml", "id: data.tables.x\n")
	writeFixtureFile(t, root, "contracts/index.yaml", `entries:
  index: { desc: "本文件" }
  _meta:
    $desc: "模板"
    data.tables: { id: meta.data.tables, impl: data.tables }
  data:
    $desc: "数据"
    tables:
      $desc: "表"
      x: { id: data.tables.x, desc: "表", meta: meta.data.tables }
`)
	c := &Checker{root: root}
	c.checkIndex()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, `entries._meta["data.tables"] desc must be a non-empty string`) {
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
