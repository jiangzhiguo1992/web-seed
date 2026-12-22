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
		queryOrder: []string{"data.queries.x.queries.Q1"},
		queries: map[string]*queryInfo{
			"data.queries.x.queries.Q1": {
				ID: "data.queries.x.queries.Q1", Name: "q1", File: "contracts/data/queries/x.yaml",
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
		Tables: []queryCRUDTable{{Table: "data.tables.x"}},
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
	for _, want := range []string{"does not resolve to any crud.tables table", "column missing not found", "unknown query ghost"} {
		if !strings.Contains(got, want) {
			t.Fatalf("scope error %q missing from: %v", want, c.errs)
		}
	}
	if !strings.Contains(got, "[query-crud-scope]") {
		t.Fatalf("scope rule id missing: %v", c.errs)
	}
}

func TestQueryCRUDStorageMirror(t *testing.T) {
	crud := testCRUD()
	crud.Tables = []queryCRUDTable{{
		Table:    "data.tables.x",
		Archives: []string{"data.storage.tables.postgres.webseed.x_archive"},
		Caches:   []string{"data.storage.caches.redis.web-seed-x"},
	}}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.archiveEntries = map[string]storageArchiveEntry{
		"data.storage.tables.postgres.webseed.x_archive": {ref: "data.storage.tables.postgres.webseed.x_archive", source: "data.tables.x"},
	}
	c.cacheEntries = map[string]storageCacheEntry{
		"data.storage.caches.redis.web-seed-x": {ref: "data.storage.caches.redis.web-seed-x", table: "data.tables.x"},
	}
	c.checkQueryCRUD()
	if len(c.errs) != 0 {
		t.Fatalf("valid crud storage mirror reported: %v", c.errs)
	}

	// storage 多出一条归档：crud.tables 必须列出。
	c.errs = nil
	c.archiveEntries["data.storage.tables.postgres.webseed.x_extra"] = storageArchiveEntry{ref: "data.storage.tables.postgres.webseed.x_extra", source: "data.tables.x"}
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "archives must include data.storage.tables.postgres.webseed.x_extra") || !strings.Contains(got, "[query-crud-storage]") {
		t.Fatalf("missing archive not reported: %v", c.errs)
	}

	// 归档反向不指向本表：必须报错。
	c.errs = nil
	delete(c.archiveEntries, "data.storage.tables.postgres.webseed.x_extra")
	c.cacheEntries["data.storage.caches.redis.web-seed-x"] = storageCacheEntry{ref: "data.storage.caches.redis.web-seed-x", table: "data.tables.y"}
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "caches data.storage.caches.redis.web-seed-x has cache_of data.tables.y") || !strings.Contains(got, "[query-crud-storage]") {
		t.Fatalf("wrong cache_of not reported: %v", c.errs)
	}
}

func TestQueryCRUDTableOwnedByOneFile(t *testing.T) {
	c := crudChecker(testCRUD(), nil)
	c.tableColumns["data.tables.y"] = map[string]columnMeta{"id": {typ: "integer", primaryKey: true}}
	c.queryDocs = append(c.queryDocs, queryDoc{
		rel:  "contracts/data/queries/y.yaml",
		doc:  map[string]any{"queries": []any{}},
		crud: &queryCRUD{Tables: []queryCRUDTable{{Table: "data.tables.x"}}, Kinds: map[string]map[string][]string{}},
	})
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "table data.tables.x is already declared by contracts/data/queries/x.yaml") || !strings.Contains(got, "[query-crud-scope]") {
		t.Fatalf("table owned by two query files not reported: %v", c.errs)
	}
}

func TestQueryTableDerived(t *testing.T) {
	c := &Checker{
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {
				"id":   {typ: "integer", primaryKey: true},
				"code": {typ: "string"},
			},
		},
	}
	q := &queryInfo{
		ID:       "q",
		File:     "q.yaml",
		IndexRef: []queryIndexRef{{Index: "data.tables.x.indexes.pk", Columns: []string{"id"}}},
		TableRefs: []queryTableRef{
			{Table: "data.tables.x", Kind: "read", Columns: []string{"code"}},
		},
	}
	c.checkQueryTableDerived(q)
	if got := entityErrs(c); !strings.Contains(got, "read columns must include derived column id") || !strings.Contains(got, "[query-table-derived]") {
		t.Fatalf("derived read column not reported: %v", c.errs)
	}

	c.errs = nil
	q.TableRefs[0].Columns = []string{"id", "code"}
	c.checkQueryTableDerived(q)
	if len(c.errs) != 0 {
		t.Fatalf("valid derived read reported: %v", c.errs)
	}

}

func TestQueryTableDerivedStorageAlias(t *testing.T) {
	c := &Checker{
		storageTables: map[string]string{
			"data.storage.tables.postgres.webseed.x": "data.tables.x",
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {
				"id":   {typ: "integer", primaryKey: true},
				"code": {typ: "string"},
			},
		},
		entities: map[string]*entityInfo{
			"data.entities.e": {Tables: []string{"data.tables.x"}},
		},
	}
	q := &queryInfo{
		ID:   "q",
		File: "q.yaml",
		TableRefs: []queryTableRef{
			{Table: "data.storage.tables.postgres.webseed.x", Kind: "read", Columns: []string{"id"}},
		},
		Returns: []queryReturn{{Kind: "entity", Entity: "data.entities.e"}},
	}
	c.checkQueryTableDerived(q)
	if got := entityErrs(c); !strings.Contains(got, "read columns must include derived column code") {
		t.Fatalf("storage alias entity columns not derived: %v", c.errs)
	}
}

func TestQueryTableDerivedMultiTableEntity(t *testing.T) {
	c := &Checker{
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {
				"id":   {typ: "integer", primaryKey: true},
				"code": {typ: "string"},
			},
			"data.tables.y": {
				"id":   {typ: "integer", primaryKey: true},
				"code": {typ: "string"},
			},
		},
		entities: map[string]*entityInfo{
			"data.entities.e": {Tables: []string{"data.tables.x", "data.tables.y"}},
		},
	}
	q := &queryInfo{
		ID:   "q",
		File: "q.yaml",
		TableRefs: []queryTableRef{
			{Table: "data.tables.x", Kind: "read", Columns: []string{"id", "code"}},
			{Table: "data.tables.y", Kind: "read", Columns: []string{"id"}},
		},
		Returns: []queryReturn{{Kind: "entity", Entity: "data.entities.e"}},
	}
	c.checkQueryTableDerived(q)
	got := entityErrs(c)
	if strings.Contains(got, "table data.tables.x read columns") {
		t.Fatalf("covered entity table reported: %v", c.errs)
	}
	if !strings.Contains(got, "table data.tables.y read columns must include derived column code") {
		t.Fatalf("second entity table column not derived: %v", c.errs)
	}
}

func TestQueryTableDerivedCreateIndexRef(t *testing.T) {
	c := &Checker{
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {
				"id":   {typ: "integer", primaryKey: true},
				"code": {typ: "string"},
			},
		},
	}
	q := &queryInfo{
		ID:       "q",
		File:     "q.yaml",
		IndexRef: []queryIndexRef{{Index: "data.tables.x.indexes.uq_code", Columns: []string{"code"}}},
		TableRefs: []queryTableRef{
			{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "code"}},
		},
		Writes: []string{"data.tables.x"},
	}
	c.checkQueryTableDerived(q)
	if len(c.errs) != 0 {
		t.Fatalf("create-only index_ref must not require a read entry: %v", c.errs)
	}
}

func TestQueryTableDerivedCreateReadConflictIndex(t *testing.T) {
	c := &Checker{
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {
				"id":   {typ: "integer", primaryKey: true},
				"code": {typ: "string"},
			},
		},
	}
	q := &queryInfo{
		ID:       "q",
		File:     "q.yaml",
		IndexRef: []queryIndexRef{{Index: "data.tables.x.indexes.uq_code", Columns: []string{"code"}}},
		TableRefs: []queryTableRef{
			{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "code"}},
			{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
		},
		Writes: []string{"data.tables.x"},
	}
	c.checkQueryTableDerived(q)
	if len(c.errs) != 0 {
		t.Fatalf("create+read conflict index must not force a read column: %v", c.errs)
	}
}

func TestQueryCRUDStorageTableIDs(t *testing.T) {
	crud := testCRUD()
	crud.Tables[0] = queryCRUDTable{Table: "data.storage.tables.postgres.webseed.x"}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.storage.tables.postgres.webseed.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.storage.tables.postgres.webseed.x", Kind: "read", Columns: []string{"id"}},
	})
	c.storageTables = map[string]string{"data.storage.tables.postgres.webseed.x": "data.tables.x"}
	c.checkQueryCRUD()
	if len(c.errs) != 0 {
		t.Fatalf("storage table IDs must resolve: %v", c.errs)
	}
}

func TestQueryCRUDUnknownTable(t *testing.T) {
	crud := testCRUD()
	crud.Tables = append(crud.Tables, queryCRUDTable{Table: "data.tables.missing"})
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.checkQueryCRUD()
	if got := entityErrs(c); !strings.Contains(got, "crud.tables table data.tables.missing not found") || !strings.Contains(got, "[query-crud-scope]") {
		t.Fatalf("unknown crud table not reported: %v", c.errs)
	}
}

func TestQueryCRUDDuplicateTableName(t *testing.T) {
	crud := testCRUD()
	crud.Tables = []queryCRUDTable{{Table: "data.tables.x"}, {Table: "data.storage.tables.postgres.webseed.x"}}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.storageTables = map[string]string{"data.storage.tables.postgres.webseed.x": "data.tables.x"}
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
	if got := entityErrs(c); !strings.Contains(got, "operates on data.tables.y not listed in crud.tables") {
		t.Fatalf("table outside crud.tables not reported: %v", c.errs)
	}
}

func TestQueryCRUDReservedTable(t *testing.T) {
	crud := testCRUD()
	crud.Tables = append(crud.Tables, queryCRUDTable{Table: "data.tables.y"})
	for _, kind := range queryCRUDKinds {
		crud.Kinds[kind]["y.id"] = []string{}
		crud.Kinds[kind]["y.name"] = []string{}
	}
	c := crudChecker(crud, []queryTableRef{
		{Table: "data.tables.x", Kind: "create", Columns: []string{"id", "name"}},
		{Table: "data.tables.x", Kind: "read", Columns: []string{"id"}},
	})
	c.tableColumns["data.tables.y"] = map[string]columnMeta{
		"id":   {typ: "integer", primaryKey: true},
		"name": {typ: "string"},
	}
	c.checkQueryCRUD()
	if len(c.errs) != 0 {
		t.Fatalf("reserved crud.tables entry must be allowed: %v", c.errs)
	}
}

func TestQueryCRUDServicesReconcile(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: get
    steps:
      - { id: load, kind: query, query: { ref: data.queries.x.queries.Q1, tx: none } }
`)
	qid := "data.queries.x.queries.Q1"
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
