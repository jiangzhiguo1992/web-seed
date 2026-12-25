package check

import (
	"strings"
	"testing"
)

func TestDoNotCategoryFor(t *testing.T) {
	cases := []struct {
		text string
		cat  string
		body string
		ok   bool
	}{
		{"[设计] 页面只绑定实际字段", "设计", "页面只绑定实际字段", true},
		{"[流程] 升级后核对版本", "流程", "升级后核对版本", true},
		{"[安全] 不得泄露密钥", "安全", "不得泄露密钥", true},
		{"  [设计] 前导空格", "", "", false},
		{"[设计] ", "", "", false},
		{"[其他] 未知分类", "", "", false},
		{"缺少分类前缀", "", "", false},
	}
	for _, tc := range cases {
		cat, body, ok := doNotCategoryFor(tc.text)
		if ok != tc.ok || cat != tc.cat || body != tc.body {
			t.Errorf("doNotCategoryFor(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.text, cat, body, ok, tc.cat, tc.body, tc.ok)
		}
	}
}

func TestNormalizeDoNotText(t *testing.T) {
	got := normalizeDoNotText("[设计] Use `Foo` / 不重复** Markdown.\n")
	if got != "usefoo不重复markdown" {
		t.Fatalf("normalizeDoNotText() = %q", got)
	}
	if same := normalizeDoNotText("Use `Foo` / 不重复 Markdown."); got != same {
		t.Fatalf("category prefix must not affect duplicate comparison: %q != %q", got, same)
	}
}

func TestDoNotDuplicatesAcrossFiles(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\ndo_not:\n  - \"[设计] 页面只绑定 `sources` 字段\"\n")
	writeFixtureFile(t, root, "contracts/view/pages/a.yaml", "id: view.pages.a\ndo_not:\n  - \"页面只绑定 sources 字段\"\n")
	c := &Checker{root: root}
	c.checkDoNotDuplicates()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "contracts/view/pages/a.yaml: do_not duplicates contracts/_meta/x.yaml: 页面只绑定 sources 字段") {
		t.Fatalf("cross-scope duplicate not reported: %s", got)
	}
}

func TestDoNotDuplicateWithReadme(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\ndo_not:\n  - \"[设计] 页面只绑定实际展示字段\"\n")
	writeFixtureFile(t, root, "contracts/README.md", "# x\n\n- 页面只绑定实际展示字段\n")
	c := &Checker{root: root}
	c.checkDoNotDuplicates()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "contracts/_meta/x.yaml: do_not duplicates README guidance contracts/README.md:3: [设计] 页面只绑定实际展示字段") {
		t.Fatalf("README duplicate not reported: %s", got)
	}
}

func TestAuditDoNotNearDuplicates(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/x.yaml", "id: meta.x\ndo_not:\n  - \"[设计] 页面只绑定实际展示或编辑所需的字段，不要把整张表无差别搬进来源\"\n")
	writeFixtureFile(t, root, "contracts/view/pages/a.yaml", "id: view.pages.a\ndo_not:\n  - \"页面只绑定实际展示与编辑所需的字段，不要把整张表无差别搬进来源\"\n")
	writeFixtureFile(t, root, "contracts/README.md", "# x\n")
	res, err := AuditDoNot(root, DefaultDoNotThreshold, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.MetaCount != 1 || res.InstanceCount != 1 || res.ReadmeCount != 0 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	if res.ByCategory["设计"] != 1 {
		t.Fatalf("unexpected categories: %v", res.ByCategory)
	}
	if len(res.Hints) != 1 {
		t.Fatalf("expected one near-duplicate hint, got %+v", res.Hints)
	}
	h := res.Hints[0]
	if h.Similarity < DefaultDoNotThreshold || h.Left.Scope == h.Right.Scope {
		t.Fatalf("unexpected near-duplicate hint: %+v", h)
	}
}

func TestAuditDoNotSameInstanceOptIn(t *testing.T) {
	root := t.TempDir()
	text := "页面只绑定实际展示字段，不要把整表无差别搬进来源"
	writeFixtureFile(t, root, "contracts/view/pages/a.yaml", "id: view.pages.a\ndo_not:\n  - \""+text+"\"\n")
	writeFixtureFile(t, root, "contracts/view/pages/b.yaml", "id: view.pages.b\ndo_not:\n  - \""+text+"\"\n")
	res, err := AuditDoNot(root, DefaultDoNotThreshold, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hints) != 0 {
		t.Fatalf("same-scope instance hints should be off by default: %+v", res.Hints)
	}
	res, err = AuditDoNot(root, DefaultDoNotThreshold, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hints) != 1 {
		t.Fatalf("same-scope instance hints should appear with opt-in: %+v", res.Hints)
	}
}

func TestAuditDoNotCountsCurrentRepository(t *testing.T) {
	res, err := AuditDoNot(repoRoot(t), DefaultDoNotThreshold, false)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, n := range res.ByCategory {
		total += n
	}
	if total != res.MetaCount {
		t.Fatalf("category counts %v do not sum to meta entries %d", res.ByCategory, res.MetaCount)
	}
	if res.MetaCount == 0 || res.InstanceCount == 0 || res.ReadmeCount == 0 {
		t.Fatalf("audit scanned no content: %+v", res)
	}
	if len(res.Hints) != 0 {
		t.Fatalf("unexpected near-duplicate hints in current repo: %+v", res.Hints)
	}
}
