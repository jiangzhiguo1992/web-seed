package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestEntityFieldExportContractRules(t *testing.T) {
	valid := &entityInfo{Rel: "x.yaml", Fields: []entityFieldInfo{
		*parseEntityField(map[string]any{"id": "Name", "description": "name", "export": true}),
		*parseEntityField(map[string]any{"id": "secret", "description": "secret", "export": false}),
	}}
	c := &Checker{}
	c.checkEntityFieldMetadata(valid)
	if len(c.errs) != 0 {
		t.Fatalf("valid export declarations reported: %v", c.errs)
	}

	cases := []struct {
		name  string
		field map[string]any
		want  string
	}{
		{"export true lowercase", map[string]any{"id": "name", "description": "x", "export": true}, "start uppercase"},
		{"export false uppercase", map[string]any{"id": "Name", "description": "x", "export": false}, "start lowercase"},
		{"unexported json_name", map[string]any{"id": "secret", "description": "x", "export": false, "json_name": "secret_value"}, "must not declare json_name"},
	}
	for _, tc := range cases {
		c := &Checker{}
		c.checkEntityFieldMetadata(&entityInfo{Rel: "x.yaml", Fields: []entityFieldInfo{*parseEntityField(tc.field)}})
		got := entityErrs(c)
		if !strings.Contains(got, "[entity-field-export]") || !strings.Contains(got, tc.want) {
			t.Fatalf("%s: missing %q/[entity-field-export] in %v", tc.name, tc.want, c.errs)
		}
	}
}

func TestEntityQueriesUnionTablesAndEntityRefs(t *testing.T) {
	qid := "data.queries.x.queries.q"
	c := &Checker{
		entityOrder: []string{"data.entities.e1", "data.entities.e2"},
		entities: map[string]*entityInfo{
			"data.entities.e1": {
				ID: "data.entities.e1", Rel: "e1.yaml", Tables: []string{"data.tables.t1"},
				Doc: map[string]any{"model": map[string]any{"queries": []any{qid}}},
			},
			"data.entities.e2": {
				ID: "data.entities.e2", Rel: "e2.yaml", Tables: []string{"data.tables.t2"},
				Doc: map[string]any{"model": map[string]any{"queries": []any{qid}}},
			},
		},
		queries: map[string]*queryInfo{
			qid: {ID: qid, File: "x.yaml", Targets: []string{"data.tables.t1"},
				Returns: []queryReturn{{Name: "result", Kind: "entity", Entity: "data.entities.e2"}}},
		},
	}
	c.checkEntityUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("params/returns entity usage not included in model.queries: %v", c.errs)
	}

	c.entities["data.entities.e2"].Doc["model"] = map[string]any{"queries": []any{"data.queries.other.queries.stale"}}
	c.errs = nil
	c.checkEntityUsedBy()
	if got := entityErrs(c); !strings.Contains(got, "[entity-used-by]") {
		t.Fatalf("missing returned entity query drift not reported: %v", c.errs)
	}
}

func TestQueryEntityRefRejectsUnknownEntity(t *testing.T) {
	c := &Checker{
		queries: map[string]*queryInfo{
			"data.queries.x.queries.q": {ID: "data.queries.x.queries.q", File: "x.yaml",
				Params: []queryParam{{Name: "input", Type: "data.entities.missing"}}},
		},
		entities: map[string]*entityInfo{},
	}
	c.checkEntityUsedBy()
	if got := entityErrs(c); !strings.Contains(got, "[query-entity-ref]") || !strings.Contains(got, "data.entities.missing") {
		t.Fatalf("dangling entity ref not reported: %v", c.errs)
	}
}

func TestQueryCRUDServicesReconcile(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: get
    steps:
      - { id: load, kind: query, query: { ref: data.queries.x.queries.q1, tx: none } }
`)
	qid := "data.queries.x.queries.q1"
	stepID := "cap.services.x.services.get.steps.load"
	c := &Checker{
		root:       root,
		queryOrder: []string{qid},
		queries: map[string]*queryInfo{
			qid: {ID: qid, Name: "q1", File: "contracts/data/queries/x.yaml"},
		},
	}
	qd := queryDoc{rel: "contracts/data/queries/x.yaml", crud: &queryCRUD{Services: []string{stepID}}}
	local := map[string]*queryInfo{"q1": c.queries[qid]}
	c.checkCRUDServices(qd.rel, qd, local)
	if len(c.errs) != 0 {
		t.Fatalf("valid crud.services reported: %v", c.errs)
	}

	c.errs = nil
	qd.crud.Services = []string{"cap.services.x.services.get.steps.missing"}
	c.checkCRUDServices(qd.rel, qd, local)
	if got := entityErrs(c); !strings.Contains(got, "[query-crud-services]") || !strings.Contains(got, "not a kind=query service step") {
		t.Fatalf("dangling crud.services not reported: %v", c.errs)
	}

	c.errs = nil
	qd.crud.Services = nil
	c.checkCRUDServices(qd.rel, qd, local)
	if got := entityErrs(c); !strings.Contains(got, "[query-crud-services]") || !strings.Contains(got, "must include") {
		t.Fatalf("missing crud.services not reported: %v", c.errs)
	}
}

func TestEnumValuesMustNotBeEmpty(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "data.enums")
	if err != nil {
		t.Fatal(err)
	}
	enumsField, _ := contractspec.FindField(schema.Fields, "enums")
	valuesField, ok := contractspec.FindField(enumsField.ItemFields, "values")
	if !ok || valuesField.MinItems == nil {
		t.Fatalf("data.enums.enums.values min_items missing: %+v", valuesField)
	}
	c := &Checker{}
	c.validateValue([]any{}, valuesField, "enums[0].values")
	got := entityErrs(c)
	if !strings.Contains(got, "[schema.range]") || !strings.Contains(got, "0 items < min_items 1") {
		t.Fatalf("empty enum values not rejected: %v", c.errs)
	}
}
