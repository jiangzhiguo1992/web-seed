package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestMonitoringContractDeferred(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{
		"contracts/platform/monitoring.yaml",
		"contracts/_meta/platform.monitoring.yaml",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s must be removed while monitoring is deferred", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "contracts/platform/monitoring/.gitkeep")); err != nil {
		t.Fatalf("contracts/platform/monitoring/.gitkeep must keep the placeholder directory: %v", err)
	}
}

func TestQualityBaseURLSource(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/index.yaml", "entries:\n  - { id: platform.env }\n")
	body := "e2e:\n  tool: playwright\n  base_url_source: platform.env\ngates: []\nmust_test: []\n"
	writeCapFile(t, root, "contracts/platform/quality.yaml", body)
	c := &Checker{root: root}
	c.checkQuality()
	if len(c.errs) != 0 {
		t.Fatalf("valid base_url_source rejected: %v", c.errs)
	}
	writeCapFile(t, root, "contracts/platform/quality.yaml", strings.Replace(body, "platform.env", "platform.missing", 1))
	c = &Checker{root: root}
	c.checkQuality()
	if !strings.Contains(strings.Join(c.errs, "\n"), "e2e.base_url_source references unknown contract") {
		t.Fatalf("unknown base_url_source not reported: %v", c.errs)
	}
}

func TestProjectContractRejectsUnknownField(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"contracts/_meta/_types.yaml",
		"contracts/_meta/project.yaml",
	} {
		writeCapFile(t, root, rel, string(mustRead(t, filepath.Join("..", "..", "..", "..", rel))))
	}
	project := string(mustRead(t, filepath.Join("..", "..", "..", "..", "contracts/project.yaml")))
	writeCapFile(t, root, "contracts/project.yaml", project+"\nbogus: 1\n")
	c := &Checker{root: root}
	c.checkPlatformContracts()
	if !strings.Contains(strings.Join(c.errs, "\n"), "contracts/project.yaml: unknown field \"bogus\"") {
		t.Fatalf("project unknown field not reported: %v", c.errs)
	}
}

func TestPlatformMetaRejectsUnknownNestedField(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		typ, rel string
		mutate   func(map[string]any)
	}{
		{"platform.quality", "contracts/platform/quality.yaml", func(doc map[string]any) {
			coverage, _ := asMap(doc["coverage"])
			coverage["bogus"] = true
		}},
		{"platform.logs", "contracts/platform/logs.yaml", func(doc map[string]any) {
			fields, _ := asMap(doc["fields"])
			queries := asList(fields["queries"])
			item, _ := asMap(queries[0])
			item["bogus"] = true
		}},
		{"platform.architecture", "contracts/platform/architecture.yaml", func(doc map[string]any) {
			tree := asList(doc["tree"])
			item, _ := asMap(tree[0])
			item["bogus"] = true
		}},
		{"platform.env", "contracts/platform/env.yaml", func(doc map[string]any) {
			envs := asList(doc["configs"])
			item, _ := asMap(envs[0])
			item["bogus"] = true
		}},
		{"platform.errors", "contracts/platform/errors/account.yaml", func(doc map[string]any) {
			errs := asList(doc["errors"])
			item, _ := asMap(errs[0])
			item["bogus"] = true
		}},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			schema, _, err := contractspec.LoadSchemaByType(root, tc.typ)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := loadYAML(filepath.Join(root, tc.rel))
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(doc)
			c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
			c.validateDoc(doc, schema.Fields, tc.rel)
			if !strings.Contains(strings.Join(c.errs, "\n"), "schema.unknown-field") {
				t.Fatalf("unknown nested field was accepted: %v", c.errs)
			}
		})
	}
}

func TestQualityCoverageAndMustTest(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/.keep", "")
	writeCapFile(t, root, "apps/web/admin/.keep", "")
	writeCapFile(t, root, "contracts/index.yaml", "entries: []\n")
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  operations.quality:
    - { name: coverage_api_line, kind: integer, default: 70, description: "x", applies_to: [ platform.quality ] , persist: public }
    - { name: coverage_web_line, kind: integer, default: 60, description: "x", applies_to: [ platform.quality ] , persist: public }
`)
	writeCapFile(t, root, "contracts/platform/quality.yaml", `coverage:
  api: { packages: [internal/missing] }
  web: { packages: [src/missing] }
  exclude: []
must_test:
  - { id: required_missing, why: "x", where: apps/api/missing_test.go, status: required }
  - { id: planned_missing, why: "x", where: apps/api/planned_test.go, status: planned }
e2e: { tool: playwright, base_url_source: platform.foo }
gates: []
`)
	c := &Checker{root: root}
	c.checkQuality()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"coverage.api.packages internal/missing does not exist",
		"coverage.web.packages src/missing does not exist",
		"must_test[0] where apps/api/missing_test.go does not match any file",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	if strings.Contains(got, "planned_missing") {
		t.Fatalf("planned test reported: %v", c.errs)
	}
}

func TestPlatformEnvHasNoTracingOrObjectStorageBucketFields(t *testing.T) {
	root := repoRoot(t)
	removed := []string{"otel_exporter", "otel_exporter_otlp_endpoint", "object_storage_bucket"}
	schema, _, err := contractspec.LoadSchemaByType(root, "platform.env")
	if err != nil {
		t.Fatal(err)
	}
	configs := mustFindField(t, schema.Fields, "configs")
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/env.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range removed {
		if _, ok := contractspec.FindField(configs.ItemFields, name); ok {
			t.Fatalf("platform.env schema still declares %s", name)
		}
		for i, raw := range asList(doc["configs"]) {
			item, _ := asMap(raw)
			if _, ok := item[name]; ok {
				t.Fatalf("platform.env.configs[%d] still declares %s", i, name)
			}
		}
	}
}

func TestPlatformEnvHasNoAccountNotifyEndpoint(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/env.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for i, raw := range asList(doc["configs"]) {
		item, _ := asMap(raw)
		if _, ok := item["account_notify_endpoint"]; ok {
			t.Fatalf("platform.env.configs[%d] still declares account_notify_endpoint", i)
		}
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "platform.env")
	if err != nil {
		t.Fatal(err)
	}
	configs := mustFindField(t, schema.Fields, "configs")
	if _, ok := contractspec.FindField(configs.ItemFields, "account_notify_endpoint"); ok {
		t.Fatal("platform.env schema still declares account_notify_endpoint")
	}
}
