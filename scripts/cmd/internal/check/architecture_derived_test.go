package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func archDerivedDoc(derived string, children ...map[string]any) map[string]any {
	node := archTestNode("src", "dir")
	archProps(node)["derived"] = derived
	if len(children) > 0 {
		archChildren(node, children...)
	}
	return archDoc(archAppsTree(node), nil, nil)
}

func checkArchDerivedFixture(t *testing.T, root string, doc map[string]any) []string {
	t.Helper()
	c := &Checker{root: root}
	c.checkArchDerived(c.loadArchTreeFromDoc(doc))
	return c.errs
}

func archDerivedWriteModules(t *testing.T, root string, names ...string) {
	t.Helper()
	body := "modules:\n"
	for _, name := range names {
		body += "  " + name + ": {}\n"
	}
	writeCapFile(t, root, "contracts/platform/registry.yaml", body)
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(root, "apps/src", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArchDerivedAllKindsResolveFromContracts(t *testing.T) {
	c := &Checker{root: repoRoot(t)}
	for _, kind := range archDerivedKinds {
		got, err := c.archDerivedExpected(kind)
		if err != nil {
			t.Fatalf("derived=%s resolve: %v", kind, err)
		}
		if got == nil {
			t.Fatalf("derived=%s returned nil set", kind)
		}
	}
	cases := map[string]string{
		"storage": "postgres", "table": "account", "enum": "account", "entity": "account",
		"query": "account", "lifecycle": "account", "http": "account", "external": "huawei_sms",
		"flow": "account", "page": "login", "widget": "button", "module": "account", "client": "admin",
	}
	for kind, id := range cases {
		got, err := c.archDerivedExpected(kind)
		if err != nil {
			t.Fatalf("derived=%s resolve: %v", kind, err)
		}
		if !got[id] {
			t.Errorf("derived=%s missing expected contract item %q; got %v", kind, id, sortedKeys(got))
		}
	}
	for _, kind := range []string{"table", "entity", "enum", "http"} {
		got, _ := c.archDerivedExpected(kind)
		if got["_base"] {
			t.Errorf("derived=%s must exclude _base contract file", kind)
		}
	}
}

func TestArchDerivedModuleBijectionAndExplicitException(t *testing.T) {
	root := t.TempDir()
	archDerivedWriteModules(t, root, "alpha", "beta")
	doc := archDerivedDoc("module")
	if errs := checkArchDerivedFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("valid module derived rejected: %v", errs)
	}

	if err := os.RemoveAll(filepath.Join(root, "apps/src/beta")); err != nil {
		t.Fatal(err)
	}
	errs := checkArchDerivedFixture(t, root, doc)
	if !strings.Contains(strings.Join(errs, "\n"), "missing entry for contract item beta") {
		t.Fatalf("missing module directory not reported: %v", errs)
	}
	mustContainRule(t, errs, "architecture-derived")

	if err := os.MkdirAll(filepath.Join(root, "apps/src/beta"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 显式声明的同项 child 可满足存在性，且不受 derived 的其他规则追加报错。
	if errs := checkArchDerivedFixture(t, root, archDerivedDoc("module", archTestNode("beta", "dir"))); len(errs) != 0 {
		t.Fatalf("explicit contract-matching child must satisfy derived coverage: %v", errs)
	}
	if err := os.MkdirAll(filepath.Join(root, "apps/src/gamma"), 0o755); err != nil {
		t.Fatal(err)
	}
	errs = checkArchDerivedFixture(t, root, doc)
	if !strings.Contains(strings.Join(errs, "\n"), `unexpected entry "gamma" maps to "gamma"`) {
		t.Fatalf("extra module directory not reported: %v", errs)
	}

	special := archDerivedDoc("module", archTestNode("gamma", "dir"))
	if errs := checkArchDerivedFixture(t, root, special); len(errs) != 0 {
		t.Fatalf("explicit child exception must be ignored by derived: %v", errs)
	}
}

func TestArchDerivedPageNormalizationAndDuplicates(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/pages/account_list.yaml", "id: feature.pages.account_list\n")
	writeCapFile(t, root, "apps/src/AccountListPage.generated.ts", "export {}\n")
	doc := archDerivedDoc("page")
	if errs := checkArchDerivedFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("generated page renderer rejected: %v", errs)
	}

	writeCapFile(t, root, "apps/src/AccountList.vue", "<template />\n")
	errs := checkArchDerivedFixture(t, root, doc)
	if !strings.Contains(strings.Join(errs, "\n"), "duplicate entries for account_list") {
		t.Fatalf("duplicate normalized page entry not reported: %v", errs)
	}
	mustContainRule(t, errs, "architecture-derived")

	if err := os.Remove(filepath.Join(root, "apps/src/AccountList.vue")); err != nil {
		t.Fatal(err)
	}
	writeCapFile(t, root, "apps/src/WidgetHarness.vue", "<template />\n")
	doc = archDerivedDoc("page", archTestNode("WidgetHarness.vue", "file"))
	if errs := checkArchDerivedFixture(t, root, doc); len(errs) != 0 {
		t.Fatalf("explicit page exception rejected: %v", errs)
	}
}

func TestArchDerivedShapeValidation(t *testing.T) {
	root := t.TempDir()
	file := archTestNode("x", "file")
	archProps(file)["derived"] = "page"
	errs := checkArchDerivedFixture(t, root, archDoc(archAppsTree(file), nil, nil))
	if !strings.Contains(strings.Join(errs, "\n"), "only allowed on kind=dir") {
		t.Fatalf("derived on file not rejected: %v", errs)
	}

	doc := archDerivedDoc("not-a-kind")
	errs = checkArchDerivedFixture(t, root, doc)
	if !strings.Contains(strings.Join(errs, "\n"), "must be one of") {
		t.Fatalf("unknown derived value not rejected: %v", errs)
	}
	mustContainRule(t, errs, "architecture-derived")
}

func TestArchDerivedEntryID(t *testing.T) {
	cases := []struct {
		kind  string
		name  string
		isDir bool
		want  string
		ok    bool
	}{
		{"page", "AccountListPage.generated.ts", false, "account_list", true},
		{"page", "account_list.vue", false, "account_list", true},
		{"page", "account_list", true, "account_list", true},
		{"page", "Page.vue", false, "page", true},
		{"module", "account", true, "account", true},
		{"client", "web-admin", true, "web-admin", true},
		{"table", "account.go", false, "account", true},
		{"table", "Account", false, "account", true},
		{"widget", "date_picker.ts", false, "date_picker", true},
		{"table", ".hidden", false, "", false},
	}
	for _, tc := range cases {
		got, ok := archDerivedEntryID(tc.kind, tc.name, tc.isDir)
		if got != tc.want || ok != tc.ok {
			t.Errorf("archDerivedEntryID(%q,%q,%v)=(%q,%v), want (%q,%v)", tc.kind, tc.name, tc.isDir, got, ok, tc.want, tc.ok)
		}
	}
}
