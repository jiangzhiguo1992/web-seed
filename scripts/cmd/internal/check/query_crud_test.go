package check

import (
	"strings"
	"testing"
)

func crudChecker(crud *queryCRUD, refs []queryTableRef) *Checker {
	doc := map[string]any{
		"queries": []any{map[string]any{"id": "q1"}},
	}
	return &Checker{
		baseID: "data.tables.base",
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {
				"id":   {typ: "integer", primaryKey: true},
				"name": {typ: "string"},
			},
		},
		queryOrder: []string{"data.queries.x.queries.q1"},
		queries: map[string]*queryInfo{
			"data.queries.x.queries.q1": {
				ID: "data.queries.x.queries.q1", Name: "q1", File: "contracts/data/queries/x.yaml",
				Targets: []string{"data.tables.x"}, TableRefs: refs,
			},
		},
		queryDocs: []queryDoc{{
			rel:  "contracts/data/queries/x.yaml",
			doc:  doc,
			crud: crud,
		}},
	}
}

// testCRUD 返回完整的列映射：每个 kind 都显式声明 x.id / x.name。
func testCRUD() *queryCRUD {
	return &queryCRUD{
		Tables: []string{"data.tables.x"},
		Kinds: map[string]map[string][]string{
			"create": {"x.id": {"q1"}, "x.name": {"q1"}},
			"delete": {"x.id": {}, "x.name": {}},
			"update": {"x.id": {}, "x.name": {}},
			"read":   {"x.id": {"q1"}, "x.name": {}},
		},
	}
}

func TestQueryCRUDValid(t *testing.T) {
	c := crudChecker(testCRUD(), []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.checkQueryCRUD()
	if len(c.errs) != 0 {
		t.Fatalf("valid crud reported: %v", c.errs)
	}
}

func TestQueryCRUDCoverage(t *testing.T) {
	crud := testCRUD()
	crud.Kinds["create"] = map[string][]string{"x.id": {"q1"}}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "crud does not place column x.name in kind(s) create") || !strings.Contains(got, "[query-crud-coverage]") {
		t.Fatalf("missing column in kind not reported: %v", c.errs)
	}
}

func TestQueryCRUDQueryNotPlaced(t *testing.T) {
	crud := testCRUD()
	crud.Kinds["create"] = map[string][]string{"x.id": {}, "x.name": {}}
	crud.Kinds["read"] = map[string][]string{"x.id": {}, "x.name": {}}
	c := crudChecker(crud, nil)
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "query q1 is not placed in any crud kind") || !strings.Contains(got, "[query-crud-coverage]") {
		t.Fatalf("unplaced query not reported: %v", c.errs)
	}
}

func TestQueryCRUDKindMismatch(t *testing.T) {
	c := crudChecker(testCRUD(), []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"name"}},
	})
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "query q1 x read mismatch") || !strings.Contains(got, "[query-table-kind]") {
		t.Fatalf("kind/column mismatch not reported: %v", c.errs)
	}
	if got := entityErrs(c); !strings.Contains(got, "crud missing columns [id]") || !strings.Contains(got, "extra columns [name]") {
		t.Fatalf("mismatch details missing: %v", c.errs)
	}
}

func TestQueryCRUDScope(t *testing.T) {
	crud := testCRUD()
	crud.Kinds["update"] = map[string][]string{
		"x.id":      {},
		"x.name":    {"ghost"},
		"y.id":      {"q1"},
		"x.missing": {"q1"},
	}
	c := crudChecker(crud, []queryTableRef{{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}}})
	c.checkQueryCRUD()
	got := entityErrs(c)
	for _, want := range []string{"does not resolve to any crud.tables entry", "column missing not found", "unknown query ghost"} {
		if !strings.Contains(got, want) {
			t.Fatalf("scope error %q missing from: %v", want, c.errs)
		}
	}
	if !strings.Contains(got, "[query-crud-scope]") {
		t.Fatalf("scope rule id missing: %v", c.errs)
	}
}

func TestQueryCRUDStorageTableIDs(t *testing.T) {
	crud := testCRUD()
	crud.Tables = []string{"data.storage.tables.postgres.x"}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.storage.tables.postgres.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.storage.tables.postgres.x", Kind: "read", Columns: []string{"id"}},
	})
	c.storageTables = map[string]string{"data.storage.tables.postgres.x": "data.tables.x"}
	c.checkQueryCRUD()
	if len(c.errs) != 0 {
		t.Fatalf("storage table IDs must resolve: %v", c.errs)
	}
}

func TestQueryCRUDUnknownTable(t *testing.T) {
	crud := testCRUD()
	crud.Tables = append(crud.Tables, "data.tables.missing")
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "crud.tables target data.tables.missing not found") || !strings.Contains(got, "[query-crud-scope]") {
		t.Fatalf("unknown crud table not reported: %v", c.errs)
	}
}

func TestQueryCRUDDuplicateTableName(t *testing.T) {
	crud := testCRUD()
	crud.Tables = []string{"data.tables.x", "data.storage.tables.postgres.x"}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.storageTables = map[string]string{"data.storage.tables.postgres.x": "data.tables.x"}
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "duplicate table name x") || !strings.Contains(got, "[query-crud-scope]") {
		t.Fatalf("duplicate short table name not reported: %v", c.errs)
	}
}

func TestQueryCRUDDuplicateQuery(t *testing.T) {
	crud := testCRUD()
	crud.Kinds["create"] = map[string][]string{"x.id": {"q1", "q1"}, "x.name": {"q1"}}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "lists query q1 twice") || !strings.Contains(got, "[query-crud-scope]") {
		t.Fatalf("duplicate query in crud list not reported: %v", c.errs)
	}
}

func TestQueryCRUDTableScope(t *testing.T) {
	crud := testCRUD()
	c := crudChecker(crud, []queryTableRef{{Table: "data.tables.y", Kind: "read", Columns: []string{"id"}}})
	c.checkQueryCRUD()
	got := entityErrs(c)
	if !strings.Contains(got, "operates on data.tables.y not listed in crud.tables") {
		t.Fatalf("table outside crud.tables not reported: %v", c.errs)
	}
	if !strings.Contains(got, "crud.tables lists x but no query targets it") {
		t.Fatalf("unused crud.tables entry not reported: %v", c.errs)
	}
}
