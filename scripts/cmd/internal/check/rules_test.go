package check

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

func typeField(t *testing.T, root, typ string, path ...string) Field {
	t.Helper()
	schema, _, err := contractspec.LoadSchemaByType(root, typ)
	if err != nil {
		t.Fatal(err)
	}
	fields := schema.Fields
	var field Field
	for i, name := range path {
		var ok bool
		field, ok = contractspec.FindField(fields, name)
		if !ok {
			t.Fatalf("%s: field %s not found (path %v)", typ, name, path)
		}
		if i < len(path)-1 {
			fields = field.ItemFields
		}
	}
	if field.Pattern == "" {
		t.Fatalf("%s: field %v has no pattern", typ, path)
	}
	return field
}

func TestTypeExpressionPatterns(t *testing.T) {
	root := repoRoot(t)
	cases := []struct {
		name   string
		typ    string
		path   []string
		accept []string
		reject []string
	}{
		{
			name: "service param type",
			typ:  "cap.services",
			path: []string{"services", "params", "type"},
			accept: []string{
				"_types.basics.string", "*_types.basics.string", "_types.structures.list<_types.basics.string>",
				"data.enums.account.enums.account_status", "_types.structures.list<data.enums.account.enums.account_status>",
				"data.entities.account", "*data.entities.account",
				"cap.services.account.schemas.AccountPage",
				"*cap.services.account.schemas.AccountPage",
				"_types.structures.list<cap.services.account.schemas.AccountPage>",
				"context.Context", "time.Duration", "_types.structures.list<time.Duration>",
			},
			reject: []string{
				"string", "List<string>", "data.tables.account", "@inline/1",
				"*List<string>", "List<*string>", "List<List<string>>", "**string",
				"List<string", "cap.services.account.schemas.steps.bad-name",
				"data.enums.AccountStatus",
			},
		},
		{
			name: "entity field type",
			typ:  "data.entities",
			path: []string{"fields", "type"},
			accept: []string{
				"_types.basics.string", "*_types.basics.timestamp", "data.enums.account.enums.account_status",
				"data.entities.account", "_types.structures.list<data.entities.account>",
			},
			reject: []string{
				"string", "List<data.entities.account>", "data.tables.account",
				"_types.structures.list<data.enums.account.enums.account_status>", "@inline/1",
				"data.enums.AccountStatus",
			},
		},
		{
			name: "query param type",
			typ:  "data.queries",
			path: []string{"queries", "params", "type"},
			accept: []string{
				"_types.basics.string", "*_types.basics.string", "_types.structures.list<_types.basics.string>",
				"data.enums.account.enums.account_status",
				"_types.structures.list<data.enums.account.enums.account_status>", "context.Context",
			},
			reject: []string{
				"string", "bigint", "List<string>", "data.tables.account",
				"List<data.entities.account>", "@inline/1",
				"*List<string>", "List<*string>",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			field := typeField(t, root, tc.typ, tc.path...)
			for _, value := range tc.accept {
				if !match(field.Pattern, value) {
					t.Errorf("pattern rejected %q: %s", value, field.Pattern)
				}
			}
			for _, value := range tc.reject {
				if match(field.Pattern, value) {
					t.Errorf("pattern accepted %q: %s", value, field.Pattern)
				}
			}
		})
	}
}

func TestSoftZonesMarked(t *testing.T) {
	root := repoRoot(t)
	httpSchema, _, err := contractspec.LoadSchemaByType(root, "cap.protocols.http")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := contractspec.FindField(httpSchema.Fields, "components"); ok {
		t.Fatalf("cap.protocols.http.components must be removed; use shared")
	}
	lifecycleSchema, _, err := contractspec.LoadSchemaByType(root, "cap.lifecycles")
	if err != nil {
		t.Fatal(err)
	}
	transitions, ok := contractspec.FindField(lifecycleSchema.Fields, "transitions")
	if !ok {
		t.Fatal("cap.lifecycles.transitions missing")
	}
	for _, soft := range []string{"guard", "on_violation"} {
		if _, ok := contractspec.FindField(transitions.ItemFields, soft); ok {
			t.Fatalf("cap.lifecycles.transitions.%s must not exist", soft)
		}
	}
	entitySchema, _, err := contractspec.LoadSchemaByType(root, "data.entities")
	if err != nil {
		t.Fatal(err)
	}
	validation, ok := contractspec.FindField(entitySchema.Fields, "validation")
	if !ok {
		t.Fatal("data.entities.validation missing")
	}
	expr, ok := contractspec.FindField(validation.ItemFields, "expr")
	if !ok || !expr.Soft {
		t.Fatalf("data.entities.validation.expr must be marked soft")
	}
	tableSchema, _, err := contractspec.LoadSchemaByType(root, "data.tables")
	if err != nil {
		t.Fatal(err)
	}
	constraints, ok := contractspec.FindField(tableSchema.Fields, "constraints")
	if !ok {
		t.Fatal("data.tables.constraints missing")
	}
	constraintDesc, ok := contractspec.FindField(constraints.ItemFields, "description")
	if !ok || constraintDesc.Soft || !constraintDesc.Required {
		t.Fatalf("data.tables.constraints.description must be required and non-soft")
	}
	indexes, ok := contractspec.FindField(tableSchema.Fields, "indexes")
	if !ok {
		t.Fatal("data.tables.indexes missing")
	}
	if _, ok := contractspec.FindField(indexes.ItemFields, "description"); ok {
		t.Fatal("data.tables.indexes.description must be removed")
	}
	indexComment, ok := contractspec.FindField(indexes.ItemFields, "comment")
	if !ok || !indexComment.Required {
		t.Fatal("data.tables.indexes.comment must be required")
	}
}

func TestSoftFieldTypes(t *testing.T) {
	if err := validateFieldTypes([]Field{{Name: "x", Type: "_types.basics.string", Soft: true}}, testValueTypes(), false); err != nil {
		t.Fatalf("soft string field rejected: %v", err)
	}
	if err := validateFieldTypes([]Field{{Name: "x", Type: "_types.basics.any", Soft: true}}, testValueTypes(), false); err != nil {
		t.Fatalf("soft any field rejected: %v", err)
	}
	if err := validateFieldTypes([]Field{{Name: "x", Type: "_types.basics.integer", Soft: true}}, testValueTypes(), false); err == nil {
		t.Fatal("soft on integer field must fail")
	}
}

func TestEnumUsageUsesConcreteOwner(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `clients: [admin]
body_types: { json: application/json, form: application/x-www-form-urlencoded, multipart: multipart/form-data, text: text/plain, binary: application/octet-stream }
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
schemas:
  Filter:
    kind: _types.schemas.object
    properties:
      - { name: status, schema: { type: data.enums.x.enums.x_status }, required: true, description: "status" }
services:
  - id: get
    summary: "x"
    visibility: public
    tx_mode: readonly
    params:
      - { id: ctx, type: context.Context }
      - { id: filter, type: cap.services.x.schemas.Filter }
    returns:
      - { id: err, type: error }
    steps:
      - id: load
        summary: "x"
        kind: logic
        input:
          - { id: filter, value: params.filter, description: "x" }
        output: []
`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
owner_client: platform.registry.clients.admin
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
mount:
  sub_modules: [ x ]
  services: [ cap.services.x.services.get ]
paths:
  admin:
    v1:
      x:
        get:
          summary: "x"
          service: cap.services.x.services.get
          request:
            query:
              - name: status
                type: data.enums.x.enums.x_status
                required: false
                description: "status"
                to: params.filter.status
          response:
            204:
              - { code: 0, msg: platform.i18n.base.strings.no_content }
          used_by: []
`)
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    payload:
      - { id: id, type: _types.basics.integer, required: true, description: "message id" }
      - { id: status, type: data.enums.x.enums.x_status, required: true, description: "status" }
    emitted_by: []
    consumers:
      - { id: consume, summary: "x", service: cap.services.x.services.get }
`)
	c := &Checker{root: root}
	u := c.enumUsages()["data.enums.x.enums.x_status"]
	if u == nil {
		t.Fatal("enum usage not recorded")
	}
	if !u.capabilities["cap.services.x.services.get.steps.load"] {
		t.Fatalf("service step usage missing: %v", u.capabilities)
	}
	if u.capabilities["cap.services.x"] {
		t.Fatalf("file-level service usage must not be recorded: %v", u.capabilities)
	}
	if !u.capabilities["cap.queues.queues.created"] {
		t.Fatalf("queue usage missing: %v", u.capabilities)
	}
	if u.capabilities["cap.queues"] {
		t.Fatalf("file-level queue usage must not be recorded: %v", u.capabilities)
	}
	if !u.capabilities["cap.protocols.http.x.paths.admin.v1.x.get"] {
		t.Fatalf("http operation usage missing: %v", u.capabilities)
	}
	if u.capabilities["cap.protocols.http.x"] {
		t.Fatalf("file-level http usage must not be recorded: %v", u.capabilities)
	}
}
