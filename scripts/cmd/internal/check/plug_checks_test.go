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
		"contracts/plug/monitoring.yaml",
		"contracts/_meta/plug.monitoring.yaml",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s must be removed while monitoring is deferred", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "contracts/plug/monitoring/.gitkeep")); err != nil {
		t.Fatalf("contracts/plug/monitoring/.gitkeep must keep the placeholder directory: %v", err)
	}
}

func TestProjectContractRemoved(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{
		"contracts/project.yaml",
		"contracts/_meta/project.yaml",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s must be removed", rel)
		}
	}
	index := string(mustRead(t, filepath.Join(root, "contracts/index.yaml")))
	for _, needle := range []string{"id: project", "path: project.yaml", "orphan_whitelist:\n  - project"} {
		if strings.Contains(index, needle) {
			t.Fatalf("contracts/index.yaml still references project via %q", needle)
		}
	}
}

func TestPlugMetaRejectsUnknownNestedField(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		typ, rel string
		mutate   func(map[string]any)
	}{
		{"plug.logs", "contracts/plug/logs.yaml", func(doc map[string]any) {
			fields, _ := asMap(doc["fields"])
			queries := asList(fields["queries"])
			item, _ := asMap(queries[0])
			item["bogus"] = true
		}},
		{"plug.architecture", "contracts/plug/architecture.yaml", func(doc map[string]any) {
			tree := asList(doc["tree"])
			item, _ := asMap(tree[0])
			item["bogus"] = true
		}},
		{"plug.env", "contracts/plug/env.yaml", func(doc map[string]any) {
			envs := asList(doc["backend"])
			item, _ := asMap(envs[0])
			item["bogus"] = true
		}},
		{"plug.errors", "contracts/plug/errors/account.yaml", func(doc map[string]any) {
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

func TestPlugEnvHasNoTracingOrObjectStorageBucketFields(t *testing.T) {
	root := repoRoot(t)
	removed := []string{"otel_exporter", "otel_exporter_otlp_endpoint", "object_storage_bucket"}
	schema, _, err := contractspec.LoadSchemaByType(root, "plug.env")
	if err != nil {
		t.Fatal(err)
	}
	configs := mustFindField(t, schema.Fields, "backend")
	doc, err := loadYAML(filepath.Join(root, "contracts/plug/env.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range removed {
		if _, ok := contractspec.FindField(configs.ItemFields, name); ok {
			t.Fatalf("plug.env schema still declares %s", name)
		}
		for i, raw := range asList(doc["backend"]) {
			item, _ := asMap(raw)
			if _, ok := item[name]; ok {
				t.Fatalf("plug.env.backend[%d] still declares %s", i, name)
			}
		}
	}
}

func TestPlugEnvHasNoAccountNotifyEndpoint(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(filepath.Join(root, "contracts/plug/env.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for i, raw := range asList(doc["backend"]) {
		item, _ := asMap(raw)
		if _, ok := item["account_notify_endpoint"]; ok {
			t.Fatalf("plug.env.backend[%d] still declares account_notify_endpoint", i)
		}
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "plug.env")
	if err != nil {
		t.Fatal(err)
	}
	configs := mustFindField(t, schema.Fields, "backend")
	if _, ok := contractspec.FindField(configs.ItemFields, "account_notify_endpoint"); ok {
		t.Fatal("plug.env schema still declares account_notify_endpoint")
	}
}
