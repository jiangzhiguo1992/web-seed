package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestQueryErrorsMustCoverConstraintAndIndexErrors(t *testing.T) {
	c := &Checker{
		errCodeSet: map[string]bool{
			"ACCOUNT_NUMBER_TAKEN":       true,
			"ACCOUNT_ILLEGAL_TRANSITION": true,
		},
		storageTables: map[string]string{
			"data.storage.tables.postgres.webseed.account": "data.tables.account",
		},
		constraintViolationErrors: map[string]string{
			"data.tables.account.constraints.ck_account_deleted_consistent": "platform.errors.account.errors.ACCOUNT_ILLEGAL_TRANSITION",
		},
		tableIndexes: map[string][]tableIndex{
			"data.tables.account": {{
				name: "uq_account_number", columns: []string{"number"}, unique: true,
				errors: []string{"platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN"},
			}},
		},
	}
	q := &queryInfo{
		ID:          "data.queries.account.queries.create_account",
		File:        "contracts/data/queries/account.yaml",
		OwnerModule: "platform.registry.modules.account",
		TableRefs: []queryTableRef{{
			Table: "data.storage.tables.postgres.webseed.account", Kind: "create", Columns: []string{"number"},
		}},
		IndexRef:    []queryIndexRef{{Index: "data.tables.account.indexes.uq_account_number", Columns: []string{"number"}}},
		Constraints: []string{"data.tables.account.constraints.ck_account_deleted_consistent"},
	}
	c.checkQueryErrors(q)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[query-error-sources]", "ACCOUNT_NUMBER_TAKEN", "ACCOUNT_ILLEGAL_TRANSITION"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}

	c.errs = nil
	q.Errors = []string{
		"platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN",
		"platform.errors.account.errors.ACCOUNT_ILLEGAL_TRANSITION",
	}
	c.checkQueryErrors(q)
	if len(c.errs) != 0 {
		t.Fatalf("covered errors reported: %v", c.errs)
	}

	// read 查询同样必须覆盖 index_ref 索引的 errors。
	c.errs = nil
	readQ := &queryInfo{
		ID:          "data.queries.account.queries.get_account_by_number",
		File:        "contracts/data/queries/account.yaml",
		OwnerModule: "platform.registry.modules.account",
		TableRefs:   []queryTableRef{{Table: "data.storage.tables.postgres.webseed.account", Kind: "read", Columns: []string{"number"}}},
		IndexRef:    []queryIndexRef{{Index: "data.tables.account.indexes.uq_account_number", Columns: []string{"number"}}},
	}
	c.checkQueryErrors(readQ)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[query-error-sources]") || !strings.Contains(got, "ACCOUNT_NUMBER_TAKEN") {
		t.Fatalf("read query index errors not required: %v", c.errs)
	}
	readQ.Errors = []string{"platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN"}
	c.errs = nil
	c.checkQueryErrors(readQ)
	if len(c.errs) != 0 {
		t.Fatalf("covered read errors reported: %v", c.errs)
	}
}

func TestQueryErrorOwnerScope(t *testing.T) {
	c := &Checker{errCodeSet: map[string]bool{"COMMON_X": true, "SYS_X": true, "OTHER_X": true}}
	q := &queryInfo{
		ID:          "data.queries.account.queries.q",
		File:        "contracts/data/queries/account.yaml",
		OwnerModule: "platform.registry.modules.account",
	}
	q.Errors = []string{"platform.errors.common.errors.COMMON_X"}
	c.checkQueryErrors(q)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[query-error-owner]") {
		t.Fatalf("cross-module error not reported: %v", c.errs)
	}

	c.errs = nil
	q.Errors = []string{"platform.errors.system.errors.SYS_X", "platform.errors.account.errors.OTHER_X"}
	c.checkQueryErrors(q)
	if len(c.errs) != 0 {
		t.Fatalf("system/own error reported: %v", c.errs)
	}
}

func TestQueryOrderByValidation(t *testing.T) {
	c := &Checker{}
	q := &queryInfo{
		ID:   "data.queries.x.queries.q",
		File: "contracts/data/queries/x.yaml",
		TableRefs: []queryTableRef{{
			Table: "data.tables.x", Kind: "read", Columns: []string{"id", "status", "created_at", "deleted_at"},
		}},
		IndexRef: []queryIndexRef{{
			Index: "data.tables.x.indexes.idx_x_created", Columns: []string{"deleted_at", "created_at", "id"},
		}},
		OrderBy: []string{"created_at", "id"},
	}
	c.checkQueryOrderBy(q)
	if len(c.errs) != 0 {
		t.Fatalf("valid order_by reported: %v", c.errs)
	}

	c.errs = nil
	q.OrderBy = []string{"id", "created_at"}
	c.checkQueryOrderBy(q)
	mustContainRule(t, c.errs, "query-order-by")

	c.errs = nil
	q.OrderBy = []string{"created_at", "id"}
	q.Params = []queryParam{{Name: "created_at", Column: "data.tables.x.columns.created_at"}}
	c.checkQueryOrderBy(q)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "conflicts with filter param") {
		t.Fatalf("where/order conflict not reported: %v", c.errs)
	}

	c.errs = nil
	q.Params = nil
	q.OrderBy = []string{"missing"}
	c.checkQueryOrderBy(q)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "not in tables[].columns") {
		t.Fatalf("unknown order_by column not reported: %v", c.errs)
	}
}

func TestQueryTableGeneratedFields(t *testing.T) {
	c := &Checker{tableDocs: map[string]map[string]any{
		"data.tables.a": {"columns": []any{
			map[string]any{"id": "id"},
			map[string]any{"id": "x", "redundancy": []any{
				map[string]any{"column": "data.tables.a.columns.x", "group": "rg", "source": true},
				map[string]any{"column": "data.tables.c.columns.x", "group": "rg", "source": false},
			}},
		}},
		"data.tables.b": {"columns": []any{
			map[string]any{"id": "a_id", "references": map[string]any{
				"column": "data.tables.a.columns.id", "group": "fk_b_a", "on_delete": "cascade",
			}},
			map[string]any{"id": "x"},
		}},
		"data.tables.c": {"columns": []any{
			map[string]any{"id": "x", "redundancy": []any{
				map[string]any{"column": "data.tables.a.columns.x", "group": "rg", "source": true},
				map[string]any{"column": "data.tables.c.columns.x", "group": "rg", "source": false},
			}},
		}},
	}}
	q := &queryInfo{
		ID:   "data.queries.x.queries.q",
		File: "contracts/data/queries/x.yaml",
		TableRefs: []queryTableRef{
			{Table: "data.tables.a", Kind: "delete", Columns: []string{"id"}, References: []string{"data.tables.b"}, HasReferences: true},
			{Table: "data.tables.a", Kind: "update", Columns: []string{"x"}, Redundancy: []string{"data.tables.c"}, HasRedundancy: true},
		},
	}
	c.checkQueryTableGenerated(q)
	if len(c.errs) != 0 {
		t.Fatalf("valid generated fields reported: %v", c.errs)
	}

	c.errs = nil
	q.TableRefs[0].References = []string{"data.tables.c"}
	q.TableRefs[1].Redundancy = nil
	q.TableRefs[1].HasRedundancy = false
	q.TableRefs = append(q.TableRefs, queryTableRef{Table: "data.tables.b", Kind: "read", Columns: []string{"x"}, References: []string{"x"}, HasReferences: true})
	c.checkQueryTableGenerated(q)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[query-table-references]", "[query-table-redundancy]", "only allowed on kind=delete"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}

	// update 未触及冗余列时不得带 redundancy 字段；触及冗余列才要求带。
	c.errs = nil
	noTouch := &queryInfo{
		ID:   "data.queries.x.queries.update_id",
		File: "contracts/data/queries/x.yaml",
		TableRefs: []queryTableRef{
			{Table: "data.tables.a", Kind: "update", Columns: []string{"id"}},
		},
	}
	c.checkQueryTableGenerated(noTouch)
	if len(c.errs) != 0 {
		t.Fatalf("update without redundancy columns reported: %v", c.errs)
	}
	noTouch.TableRefs[0].Redundancy = []string{"data.tables.c"}
	noTouch.TableRefs[0].HasRedundancy = true
	c.checkQueryTableGenerated(noTouch)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "does not touch redundancy columns") {
		t.Fatalf("stale redundancy on non-touch update not reported: %v", c.errs)
	}
}

func TestTableErrorOwnerAndIndexErrors(t *testing.T) {
	c := &Checker{
		errCodeSet: map[string]bool{"DICTIONARY_INVALID": true},
		queryIDs:   map[string]string{"data.queries.x.queries.q": "contracts/data/queries/x.yaml"},
		queryTables: map[string]map[string]bool{
			"data.queries.x.queries.q": {"data.tables.x": true},
		},
	}
	doc := minimalTableDoc()
	doc["owner_module"] = "platform.registry.modules.account"
	doc["constraints"] = []any{map[string]any{
		"id": "ck_x_code", "expr": "code IS NOT NULL",
		"on_violation": "platform.errors.common.errors.DICTIONARY_INVALID",
		"used_by":      []any{"data.queries.x.queries.q"},
	}}
	doc["indexes"] = []any{
		map[string]any{
			"id": "uq_x_code", "columns": []any{"code"}, "unique": true, "comment": "x",
			"errors":  []any{"platform.errors.common.errors.DICTIONARY_INVALID"},
			"used_by": []any{"data.queries.x.queries.q"},
		},
		map[string]any{
			"id": "idx_x_missing", "columns": []any{"code"}, "comment": "x",
			"errors":  []any{"platform.errors.account.errors.MISSING"},
			"used_by": []any{"data.queries.x.queries.q"},
		},
	}
	c.checkTableRules(doc, "contracts/data/tables/x.yaml", minimalTableSchema())
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[table-error-owner]", "[index-errors]", "MISSING"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
}

func TestEntityErrorOwner(t *testing.T) {
	c := &Checker{errCodeSet: map[string]bool{"DICTIONARY_INVALID": true}}
	e := &entityInfo{
		Rel:         "contracts/data/entities/x.yaml",
		OwnerModule: "platform.registry.modules.account",
		Doc: map[string]any{"validation": []any{map[string]any{
			"id": "v", "expr": "x > 0",
			"on_violation": "platform.errors.common.errors.DICTIONARY_INVALID",
			"used_by":      []any{"cap.services.x.services.s.steps.step"},
		}}},
	}
	c.checkEntityValidation(e)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[entity-error-owner]") {
		t.Fatalf("entity cross-module error not reported: %v", c.errs)
	}
}

func TestEnumErrorOwnerScan(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "data.enums")
	writeCapFile(t, root, "contracts/data/enums/account.yaml", `id: data.enums.account
summary: "账号域枚举"
owner_module: platform.registry.modules.account
schema_version: 1
stability: draft
do_not:
  - "data.enums.account 的 value 删除后 code 不得复用"
enums:
  - id: account_status
    description: "uses platform.errors.common.errors.DICTIONARY_INVALID"
    lifecycles: []
    values:
      - { value: active, code: 0, description: "有效" }
    used_by:
      - data.entities.account
`)
	writeCapFile(t, root, "contracts/index.yaml", `schema_version: 1
entries:
  - { id: data.enums.account, path: data/enums/account.yaml, summary: "账号域枚举", consumers: [api], enforcement: tested, stability: draft }
`)
	c := &Checker{
		root: root,
		entities: map[string]*entityInfo{
			"data.entities.account": {ID: "data.entities.account", Fields: []entityFieldInfo{{
				Name: "Status", Type: "data.enums.account.enums.account_status",
			}}},
		},
	}
	c.checkEnums(schema)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[enum-error-owner]") {
		t.Fatalf("enum cross-module error not reported: %v", c.errs)
	}
	if !c.errorOwnerMismatch("platform.errors.common.errors.DICTIONARY_INVALID", "platform.registry.modules.account") {
		t.Fatal("common error on account owner must mismatch")
	}
	if c.errorOwnerMismatch("platform.errors.system.errors.INFRA_X", "platform.registry.modules.account") {
		t.Fatal("system error must be allowed")
	}
	if c.errorOwnerMismatch("platform.errors.base.errors.COMMON_X", "platform.registry.modules.account") {
		t.Fatal("base error must be allowed")
	}
}

func TestRedundancyGroupSourceConsistency(t *testing.T) {
	tables := map[string]string{
		"data.tables.a": "contracts/data/tables/a.yaml",
		"data.tables.b": "contracts/data/tables/b.yaml",
	}
	c := &Checker{
		tableDocs: map[string]map[string]any{
			"data.tables.a": {"columns": []any{map[string]any{"id": "x", "redundancy": []any{
				map[string]any{"column": "data.tables.a.columns.x", "group": "g", "source": true},
				map[string]any{"column": "data.tables.b.columns.x", "group": "g", "source": false},
			}}}},
			"data.tables.b": {"columns": []any{map[string]any{"id": "x", "redundancy": []any{
				map[string]any{"column": "data.tables.a.columns.x", "group": "g", "source": false},
				map[string]any{"column": "data.tables.b.columns.x", "group": "g", "source": true},
			}}}},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.a": {"x": {typ: "string"}},
			"data.tables.b": {"x": {typ: "string"}},
		},
	}
	c.checkRedundancy(tables)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "source flags") || !strings.Contains(got, "[redundant-group]") {
		t.Fatalf("group source inconsistency not reported: %v", c.errs)
	}
}

func TestReferenceGroupValidation(t *testing.T) {
	c := &Checker{
		tableIndexes: map[string][]tableIndex{
			"data.tables.a": {{name: "uq_a_code_region", columns: []string{"code", "region"}, unique: true}},
		},
	}
	decls := []referenceDecl{
		{source: "data.tables.b.columns.a_code", target: "data.tables.a.columns.code", onDelete: "cascade", group: "fk_a", where: "b.a_code"},
		{source: "data.tables.b.columns.a_region", target: "data.tables.a.columns.region", onDelete: "cascade", group: "fk_a", where: "b.a_region"},
	}
	c.checkReferenceGroups(decls)
	if len(c.errs) != 0 {
		t.Fatalf("valid composite reference group reported: %v", c.errs)
	}

	c.errs = nil
	decls[1].onDelete = "restrict"
	c.checkReferenceGroups(decls)
	mustContainRule(t, c.errs, "reference-group")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "on_delete") {
		t.Fatalf("on_delete mismatch not reported: %v", c.errs)
	}

	c.errs = nil
	decls[1].onDelete = "cascade"
	c.tableIndexes["data.tables.a"] = []tableIndex{{name: "uq_a_code", columns: []string{"code"}, unique: true}}
	c.checkReferenceGroups(decls)
	mustContainRule(t, c.errs, "reference-target")
}

func TestQueryTableJoinSchemaOmitsNone(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, err := loadSchema(filepath.Join(root, "contracts/_meta/data.queries.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	queriesField, ok := contractspec.FindField(schema.Fields, "queries")
	if !ok {
		t.Fatal("queries field missing")
	}
	tablesField, ok := contractspec.FindField(queriesField.ItemFields, "tables")
	if !ok {
		t.Fatal("tables field missing")
	}
	joinField, ok := contractspec.FindField(tablesField.ItemFields, "join")
	if !ok {
		t.Fatal("join field missing")
	}
	if joinField.Required {
		t.Fatal("join must be optional")
	}
	for _, value := range joinField.Enum {
		if value == "none" {
			t.Fatalf("join enum must not include none: %v", joinField.Enum)
		}
	}

	c := &Checker{valueTypes: schema.ValueTypes}
	c.validateValue([]any{map[string]any{"table": "data.tables.x", "kind": "read", "columns": []any{"id"}, "join": "none"}}, tablesField, "tables")
	mustContainRule(t, c.errs, "schema.enum")
	c.errs = nil
	c.validateValue([]any{map[string]any{"table": "data.tables.x", "kind": "read", "columns": []any{"id"}}}, tablesField, "tables")
	if len(c.errs) != 0 {
		t.Fatalf("omitted join reported: %v", c.errs)
	}
}

func TestQueryTableUpdateRedundancyGroups(t *testing.T) {
	docs := map[string]map[string]any{
		"data.tables.a": {"columns": []any{
			map[string]any{"id": "id"},
			map[string]any{"id": "x", "redundancy": []any{
				map[string]any{"column": "data.tables.a.columns.x", "group": "g1", "source": true},
				map[string]any{"column": "data.tables.b.columns.y", "group": "g1", "source": false},
			}},
			map[string]any{"id": "w", "redundancy": []any{
				map[string]any{"column": "data.tables.a.columns.w", "group": "g2", "source": true},
				map[string]any{"column": "data.tables.c.columns.z", "group": "g2", "source": false},
			}},
		}},
		"data.tables.b": {"columns": []any{
			map[string]any{"id": "y", "redundancy": []any{
				map[string]any{"column": "data.tables.a.columns.x", "group": "g1", "source": true},
				map[string]any{"column": "data.tables.b.columns.y", "group": "g1", "source": false},
				map[string]any{"column": "data.tables.d.columns.q", "group": "g1", "source": false},
			}},
		}},
		"data.tables.c": {"columns": []any{map[string]any{"id": "z"}}},
		"data.tables.d": {"columns": []any{map[string]any{"id": "q"}}},
	}
	got, touched := QueryTableUpdateRedundancy(docs, map[string]string{}, "data.tables.a", []string{"x"})
	if !touched || len(got) != 2 || got[0] != "data.tables.b" || got[1] != "data.tables.d" {
		t.Fatalf("non-target group declaration not covered: touched=%v got=%v", touched, got)
	}
	got, touched = QueryTableUpdateRedundancy(docs, map[string]string{}, "data.tables.a", []string{"id"})
	if touched || len(got) != 0 {
		t.Fatalf("non-redundancy column touched: touched=%v got=%v", touched, got)
	}
	got, touched = QueryTableUpdateRedundancy(docs, map[string]string{}, "data.tables.a", []string{"x", "w"})
	if !touched || len(got) != 3 || got[0] != "data.tables.b" || got[1] != "data.tables.c" || got[2] != "data.tables.d" {
		t.Fatalf("multi-group union mismatch: touched=%v got=%v", touched, got)
	}
}

func TestQueryTableDeleteReferencesCompositeGroup(t *testing.T) {
	docs := map[string]map[string]any{
		"data.tables.a": {"columns": []any{
			map[string]any{"id": "id"},
			map[string]any{"id": "code"},
			map[string]any{"id": "region"},
		}},
		"data.tables.b": {"columns": []any{
			map[string]any{"id": "id"},
			map[string]any{"id": "a_code", "references": map[string]any{
				"column": "data.tables.a.columns.code", "group": "fk_a", "on_delete": "cascade",
			}},
			map[string]any{"id": "a_region", "references": map[string]any{
				"column": "data.tables.a.columns.region", "group": "fk_a", "on_delete": "cascade",
			}},
		}},
		"data.tables.c": {"columns": []any{map[string]any{"id": "id"}}},
	}
	got := QueryTableDeleteReferences(docs, StorageRefByTable(map[string]string{
		"data.storage.tables.postgres.webseed.b": "data.tables.b",
	}), "data.tables.a")
	if len(got) != 1 || got[0] != "data.storage.tables.postgres.webseed.b" {
		t.Fatalf("composite reference group delete references = %v", got)
	}
}

func TestQueryOrderByMultiColumnWherePrefix(t *testing.T) {
	c := &Checker{}
	q := &queryInfo{
		ID:   "data.queries.x.queries.list",
		File: "contracts/data/queries/x.yaml",
		TableRefs: []queryTableRef{
			{Table: "data.tables.x", Kind: "read", Columns: []string{"id", "tenant_id", "status", "created_at"}},
			{Table: "data.tables.y", Kind: "read", Columns: []string{"id", "created_at"}},
		},
		IndexRef: []queryIndexRef{{
			Index: "data.tables.x.indexes.idx_x_list", Columns: []string{"deleted_at", "tenant_id", "status", "created_at", "id"},
		}},
		Params: []queryParam{
			{Name: "tenant_id", Column: "data.tables.x.columns.tenant_id"},
			{Name: "status", Column: "data.tables.x.columns.status"},
			{Name: "other_created_at", Column: "data.tables.y.columns.created_at"},
		},
		OrderBy: []string{"created_at", "id"},
	}
	c.checkQueryOrderBy(q)
	if len(c.errs) != 0 {
		t.Fatalf("multi-column where prefix + order_by tail reported: %v", c.errs)
	}

	c.errs = nil
	q.OrderBy = []string{"created_at"}
	c.checkQueryOrderBy(q)
	mustContainRule(t, c.errs, "query-order-by")

	c.errs = nil
	q.OrderBy = []string{"created_at", "id"}
	q.Params = append(q.Params, queryParam{Name: "status", Column: "data.tables.x.columns.status"})
	q.OrderBy = []string{"status", "created_at", "id"}
	c.checkQueryOrderBy(q)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "conflicts with filter param") {
		t.Fatalf("where/order conflict on same table not reported: %v", c.errs)
	}
}

func TestCompositeReferenceJoinsAndCardinality(t *testing.T) {
	field := parseEntityField(map[string]any{
		"id": "Items", "type": "_types.structures.list<data.entities.b>", "description": "items",
		"source": map[string]any{"join": map[string]any{
			"from": []any{"data.tables.a.columns.code", "data.tables.a.columns.region"},
			"to":   []any{"data.tables.b.columns.a_code", "data.tables.b.columns.a_region"},
		}},
	})
	cols := map[string]map[string]columnMeta{
		"data.tables.a": {"code": {typ: "string"}, "region": {typ: "string"}},
		"data.tables.b": {"a_code": {typ: "string"}, "a_region": {typ: "string"}},
	}
	c := &Checker{
		tableColumns: cols,
		entities: map[string]*entityInfo{
			"data.entities.a": {ID: "data.entities.a", Rel: "a.yaml", Fields: []entityFieldInfo{*field}},
		},
		entityOrder: []string{"data.entities.a"},
	}
	decls := []referenceDecl{
		{group: "fk_a_code_region", source: "data.tables.b.columns.a_code", target: "data.tables.a.columns.code", where: "t1"},
		{group: "fk_a_code_region", source: "data.tables.b.columns.a_region", target: "data.tables.a.columns.region", where: "t2"},
	}
	c.checkReferenceJoins(decls)
	if len(c.errs) != 0 {
		t.Fatalf("valid composite join reported: %v", c.errs)
	}

	c.errs = nil
	c.entities["data.entities.a"].Fields[0].JoinFromRefs = []string{"data.tables.a.columns.code"}
	c.entities["data.entities.a"].Fields[0].JoinToRefs = []string{"data.tables.b.columns.a_code"}
	c.entities["data.entities.a"].Fields[0].JoinPairs = []entityJoinPair{{
		FromRef: "data.tables.a.columns.code", FromTable: "data.tables.a", FromColumn: "code",
		ToRef: "data.tables.b.columns.a_code", ToTable: "data.tables.b", ToColumn: "a_code",
	}}
	c.checkReferenceJoins(decls)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must cover full reference group fk_a_code_region") {
		t.Fatalf("partial composite join not reported: %v", c.errs)
	}

	c2 := &Checker{
		tableColumns: cols,
		tableIndexes: map[string][]tableIndex{
			"data.tables.a": {{name: "uq_a_code_region", columns: []string{"code", "region"}, unique: true}},
		},
	}
	if !c2.joinSideUnique([]string{"data.tables.a.columns.code", "data.tables.a.columns.region"}) {
		t.Fatal("composite unique join side should be unique")
	}
	if c2.joinSideUnique([]string{"data.tables.a.columns.code"}) {
		t.Fatal("single column of composite unique index must not be unique")
	}
	rel := &entityFieldInfo{
		JoinFromRefs: []string{"data.tables.a.columns.code", "data.tables.a.columns.region"},
		JoinToRefs:   []string{"data.tables.b.columns.a_code", "data.tables.b.columns.a_region"},
	}
	if got := c2.relationCardinality(rel); got != "one_to_many" {
		t.Fatalf("composite cardinality = %q", got)
	}
}

func TestCompositeReferenceJoinSharingAndSplit(t *testing.T) {
	mkField := func(name string, fromCols, toCols []string) entityFieldInfo {
		src := map[string]any{
			"join": map[string]any{
				"from": toAnySlice(fromCols),
				"to":   toAnySlice(toCols),
			},
		}
		return *parseEntityField(map[string]any{
			"id": name, "type": "data.entities.b", "description": name,
			"source": src,
		})
	}
	cols := map[string]map[string]columnMeta{
		"data.tables.a": {"code": {typ: "string"}, "region": {typ: "string"}},
		"data.tables.b": {"a_code": {typ: "string"}, "a_region": {typ: "string"}},
	}
	decls := []referenceDecl{
		{group: "fk_a_code_region", source: "data.tables.b.columns.a_code", target: "data.tables.a.columns.code", where: "t1"},
		{group: "fk_a_code_region", source: "data.tables.b.columns.a_region", target: "data.tables.a.columns.region", where: "t2"},
	}
	newChecker := func(fields ...entityFieldInfo) *Checker {
		return &Checker{
			tableColumns: cols,
			entities: map[string]*entityInfo{
				"data.entities.a": {ID: "data.entities.a", Rel: "a.yaml", Fields: fields},
			},
			entityOrder: []string{"data.entities.a"},
		}
	}
	fullFrom := []string{"data.tables.a.columns.code", "data.tables.a.columns.region"}
	fullTo := []string{"data.tables.b.columns.a_code", "data.tables.b.columns.a_region"}

	// 多个关系字段各自完整覆盖同一复合组：允许共享。
	c := newChecker(
		mkField("Primary", fullFrom, fullTo),
		mkField("Alias", fullFrom, fullTo),
	)
	c.checkReferenceJoins(decls)
	if len(c.errs) != 0 {
		t.Fatalf("shared full group fields reported: %v", c.errs)
	}

	// 按字段拆分覆盖同一复合组：每个字段都只部分覆盖，必须拒绝。
	c = newChecker(
		mkField("CodeOnly", []string{"data.tables.a.columns.code"}, []string{"data.tables.b.columns.a_code"}),
		mkField("RegionOnly", []string{"data.tables.a.columns.region"}, []string{"data.tables.b.columns.a_region"}),
	)
	c.checkReferenceJoins(decls)
	got := strings.Join(c.errs, "\n")
	if n := strings.Count(got, "must cover full reference group fk_a_code_region"); n != 2 {
		t.Fatalf("split partial fields must each be reported, got %d: %v", n, c.errs)
	}
}

func TestJoinSideUniqueBoundaries(t *testing.T) {
	c := &Checker{
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.a": {
				"id":       {typ: "integer", primaryKey: true},
				"code":     {typ: "string"},
				"region":   {typ: "string", nullable: true},
				"live":     {typ: "string"},
				"live_a":   {typ: "string"},
				"live_b":   {typ: "string", nullable: true},
				"nullable": {typ: "string", nullable: true},
				"expr_col": {typ: "string"},
				"expr_a":   {typ: "string"},
				"expr_b":   {typ: "string"},
			},
			"data.tables.b": {"code": {typ: "string"}},
		},
		tableIndexes: map[string][]tableIndex{
			"data.tables.a": {
				{name: "uq_code", columns: []string{"code"}, unique: true},
				{name: "uq_code_region", columns: []string{"code", "region"}, unique: true},
				{name: "uq_nullable", columns: []string{"nullable"}, unique: true},
				{name: "uq_live", columns: []string{"live"}, unique: true, liveOnly: true},
				{name: "uq_live_ab", columns: []string{"live_a", "live_b"}, unique: true, liveOnly: true},
				{name: "uq_expr_col", columns: []string{"expr_col"}, unique: true, expression: "lower(expr_col)"},
				{name: "uq_expr_ab", columns: []string{"expr_a", "expr_b"}, unique: true, expression: "lower(expr_a)"},
			},
		},
	}
	refs := func(cols ...string) []string {
		out := make([]string, 0, len(cols))
		for _, col := range cols {
			out = append(out, "data.tables.a.columns."+col)
		}
		return out
	}
	for _, tc := range []struct {
		name string
		cols []string
		want bool
	}{
		{"primary key", refs("id"), true},
		{"global single unique", refs("code"), true},
		{"global composite unique ignores order", refs("region", "code"), true},
		{"nullable global unique", refs("nullable"), true},
		{"nullable composite global unique", refs("region", "code"), true},
		{"live_only single unique excluded", refs("live"), false},
		{"live_only composite unique excluded", refs("live_a", "live_b"), false},
		{"expression single unique excluded", refs("expr_col"), false},
		{"expression composite unique excluded", refs("expr_a", "expr_b"), false},
		{"non-unique", refs("region"), false},
		{"duplicate column", refs("code", "code"), false},
		{"cross-table columns", []string{"data.tables.a.columns.code", "data.tables.b.columns.code"}, false},
	} {
		if got := c.joinSideUnique(tc.cols); got != tc.want {
			t.Fatalf("%s: joinSideUnique(%v) = %v, want %v", tc.name, tc.cols, got, tc.want)
		}
	}
}

func toAnySlice(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}
