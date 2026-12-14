package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestRoles(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  security.roles:
    - { name: max_inheritance_depth, description: "x", kind: integer, default: 1, min: 0, persist: public, used_by: [ platform.security.roles ] }
`)
	writeCapFile(t, root, "contracts/platform/security/permissions.yaml", `id: platform.security.permissions
summary: "x"
schema_version: 1
stability: draft
do_not: []
permissions: []
boundaries:
  wildcard:
    allowed_for: [platform.security.roles.roles.admin]
`)
	writeCapFile(t, root, "contracts/platform/security/roles.yaml", `id: platform.security.roles
summary: "x"
schema_version: 1
stability: draft
do_not: []
roles:
  - { id: admin, name: "x", description: "x", inherits: [], permissions: ["*"] }
  - { id: a, name: "x", description: "x", inherits: [platform.security.roles.roles.b], permissions: [platform.security.permissions.permissions.missing] }
  - { id: b, name: "x", description: "x", inherits: [platform.security.roles.roles.a], permissions: ["*"] }
constraints: { cycle_forbidden: true, unknown_permission_forbidden: true }
default_role: platform.security.roles.roles.missing
`)
	c := &Checker{root: root}
	c.checkRoles()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"cycle", "unknown permission", "uses wildcard", "default_role", "[role-inheritance]", "[role-permissions]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRolesRequiresMaxDepthConfig(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/permissions.yaml", `id: platform.security.permissions
summary: "x"
schema_version: 1
stability: draft
do_not: []
permissions: []
boundaries:
  wildcard:
    allowed_for: [platform.security.roles.roles.admin]
`)
	writeCapFile(t, root, "contracts/platform/security/roles.yaml", `id: platform.security.roles
summary: "x"
schema_version: 1
stability: draft
do_not: []
roles:
  - { id: admin, name: "x", description: "x", inherits: [], permissions: ["*"] }
  - { id: viewer, name: "x", description: "x", inherits: [], permissions: [platform.security.permissions.permissions.read] }
  - { id: op, name: "x", description: "x", inherits: [platform.security.roles.roles.viewer], permissions: [platform.security.permissions.permissions.read] }
  - { id: lead, name: "x", description: "x", inherits: [platform.security.roles.roles.op], permissions: [platform.security.permissions.permissions.read] }
constraints: { cycle_forbidden: true, unknown_permission_forbidden: true }
default_role: platform.security.roles.roles.viewer
`)
	c := &Checker{root: root}
	c.checkRoles()
	if !strings.Contains(strings.Join(c.errs, "\n"), "backend.security.roles.max_inheritance_depth is required") {
		t.Fatalf("missing config param not reported: %v", c.errs)
	}

	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  security.roles:
    - { name: max_inheritance_depth, description: "x", kind: integer, default: 1, min: 0, persist: public, used_by: [ platform.security.roles ] }
`)
	c = &Checker{root: root}
	c.checkRoles()
	if !strings.Contains(strings.Join(c.errs, "\n"), "inheritance depth 2 exceeds 1") {
		t.Fatalf("depth limit from configs not enforced: %v", c.errs)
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
		{"platform.quality", "contracts/platform/quality/quality.yaml", func(doc map[string]any) {
			coverage, _ := asMap(doc["coverage"])
			coverage["bogus"] = true
		}},
		{"platform.observability.log_fields", "contracts/platform/observability/log_fields.yaml", func(doc map[string]any) {
			fields := asList(doc["fields"])
			item, _ := asMap(fields[0])
			item["bogus"] = true
		}},
		{"platform.observability.metrics", "contracts/platform/observability/metrics.yaml", func(doc map[string]any) {
			metrics := asList(doc["metrics"])
			item, _ := asMap(metrics[0])
			item["bogus"] = true
		}},
		{"platform.architecture.go_arch", "contracts/platform/architecture/go_arch.yaml", func(doc map[string]any) {
			layers := asList(doc["layers"])
			item, _ := asMap(layers[0])
			item["bogus"] = true
		}},
		{"platform.environments", "contracts/platform/runtime/environments.yaml", func(doc map[string]any) {
			envs := asList(doc["environments"])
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
