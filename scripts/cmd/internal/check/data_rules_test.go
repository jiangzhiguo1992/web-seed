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
			"data.storage.tables.postgres.account": "data.tables.account",
		},
		constraintViolationErrors: map[string]string{
			"data.tables.account.constraints.ck_account_deleted_consistent": "platform.errors.account.ACCOUNT_ILLEGAL_TRANSITION",
		},
		tableIndexes: map[string][]tableIndex{
			"data.tables.account": {{
				name: "uq_account_number", columns: []string{"number"}, unique: true,
				errors: []string{"platform.errors.account.ACCOUNT_NUMBER_TAKEN"},
			}},
		},
	}
	q := &queryInfo{
		ID:          "data.queries.account.queries.create_account",
		File:        "contracts/data/queries/account.yaml",
		OwnerModule: "platform.registry.modules.account",
		TableRefs: []queryTableRef{{
			Table: "data.storage.tables.postgres.account", Kind: "create", Columns: []string{"number"},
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
		"platform.errors.account.ACCOUNT_NUMBER_TAKEN",
		"platform.errors.account.ACCOUNT_ILLEGAL_TRANSITION",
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
		TableRefs:   []queryTableRef{{Table: "data.storage.tables.postgres.account", Kind: "read", Columns: []string{"number"}}},
		IndexRef:    []queryIndexRef{{Index: "data.tables.account.indexes.uq_account_number", Columns: []string{"number"}}},
	}
	c.checkQueryErrors(readQ)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[query-error-sources]") || !strings.Contains(got, "ACCOUNT_NUMBER_TAKEN") {
		t.Fatalf("read query index errors not required: %v", c.errs)
	}
	readQ.Errors = []string{"platform.errors.account.ACCOUNT_NUMBER_TAKEN"}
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
	q.Errors = []string{"platform.errors.common.COMMON_X"}
	c.checkQueryErrors(q)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[query-error-owner]") {
		t.Fatalf("cross-module error not reported: %v", c.errs)
	}

	c.errs = nil
	q.Errors = []string{"platform.errors.system.SYS_X", "platform.errors.account.OTHER_X"}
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
		"on_violation": "platform.errors.common.DICTIONARY_INVALID",
		"used_by":      []any{"data.queries.x.queries.q"},
	}}
	doc["indexes"] = []any{
		map[string]any{
			"id": "uq_x_code", "columns": []any{"code"}, "unique": true, "comment": "x",
			"errors":  []any{"platform.errors.common.DICTIONARY_INVALID"},
			"used_by": []any{"data.queries.x.queries.q"},
		},
		map[string]any{
			"id": "idx_x_missing", "columns": []any{"code"}, "comment": "x",
			"errors":  []any{"platform.errors.account.MISSING"},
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
			"on_violation": "platform.errors.common.DICTIONARY_INVALID",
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
    description: "uses platform.errors.common.DICTIONARY_INVALID"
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
	if !c.errorOwnerMismatch("platform.errors.common.DICTIONARY_INVALID", "platform.registry.modules.account") {
		t.Fatal("common error on account owner must mismatch")
	}
	if c.errorOwnerMismatch("platform.errors.system.INFRA_X", "platform.registry.modules.account") {
		t.Fatal("system error must be allowed")
	}
	if c.errorOwnerMismatch("platform.errors.base.COMMON_X", "platform.registry.modules.account") {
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
