package check

import (
	"strings"
	"testing"
)

// referenceTestChecker 构造引用校验所需的最小物理表视图：
// a 是被引用表（id 主键 + code 非唯一列），b 是声明 references 的子表。
func referenceTestChecker(column map[string]any, referencedBy []any) *Checker {
	if name, _ := column["name"].(string); strings.HasSuffix(name, "_id") {
		if _, ok := column["bits"]; !ok {
			column["bits"] = 64
		}
	}
	outgoing := []any{}
	if ref, ok := asMap(column["references"]); ok {
		if target, _ := ref["column"].(string); target != "" {
			outgoing = append(outgoing, target)
		}
	}
	return &Checker{
		baseID: "data.tables.base",
		inheritedCols: map[string]map[string]bool{
			"data.tables.a": {"id": true, "status": true},
			"data.tables.b": {"id": true, "status": true},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.a": {
				"id":   {typ: "integer", primaryKey: true},
				"code": {typ: "string"},
			},
			"data.tables.b": {
				"id":     {typ: "integer", primaryKey: true},
				"a_id":   {typ: "integer"},
				"a_code": {typ: "string"},
				"opt_id": {typ: "integer", nullable: true},
			},
		},
		tableDocs: map[string]map[string]any{
			"data.tables.a": {
				"table":   map[string]any{"references": []any{}, "referenced_by": referencedBy},
				"columns": []any{map[string]any{"id": "code", "type": "string"}},
			},
			"data.tables.b": {
				"table":   map[string]any{"references": outgoing, "referenced_by": []any{}},
				"columns": []any{column},
			},
		},
		tableIndexes: map[string][]tableIndex{},
	}
}

func referenceTestTables() map[string]string {
	return map[string]string{
		"data.tables.a": "contracts/data/tables/a.yaml",
		"data.tables.b": "contracts/data/tables/b.yaml",
	}
}

func TestReferencesValidWithJoin(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_id",
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.a_id"})
	c.entities = map[string]*entityInfo{
		"data.entities.a": {
			ID:  "data.entities.a",
			Rel: "contracts/data/entities/a.yaml",
			Fields: []entityFieldInfo{
				relationField("Items", "data.entities.b", "data.tables.a", "id", "data.tables.b", "a_id", "lazy"),
			},
		},
	}
	c.entityOrder = []string{"data.entities.a"}
	c.checkReferences(referenceTestTables())
	if len(c.errs) != 0 {
		t.Fatalf("valid references reported: %v", c.errs)
	}
}

func TestReferencesTargetRejectsIntegerWidthMismatch(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_id",
		"type":       "_types.basics.integer",
		"bits":       32,
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.a_id"})
	c.checkReferences(referenceTestTables())
	if got := entityErrs(c); !strings.Contains(got, "integer bits 32 must equal target data.tables.a.columns.id bits 64") || !strings.Contains(got, "[reference-target]") {
		t.Fatalf("integer width mismatch not reported: %v", c.errs)
	}
}

func TestReferencesTargetMustBeUnique(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_code",
		"references": map[string]any{"column": "data.tables.a.columns.code", "group": "g", "on_delete": "set_null"},
	}, []any{"data.tables.b.columns.a_code"})
	c.checkReferences(referenceTestTables())
	if got := entityErrs(c); !strings.Contains(got, "target column data.tables.a.columns.code must be a primary key or globally unique single-column index") || !strings.Contains(got, "[reference-target]") {
		t.Fatalf("non-unique target not reported: %v", c.errs)
	}
	if got := entityErrs(c); !strings.Contains(got, "set_null requires nullable source column data.tables.b.columns.a_code") || !strings.Contains(got, "[reference-on-delete]") {
		t.Fatalf("set_null on non-null source not reported: %v", c.errs)
	}
}

func TestReferencesTargetRejectsLiveOnlyUnique(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_code",
		"references": map[string]any{"column": "data.tables.a.columns.code", "group": "g", "on_delete": "no_action"},
	}, []any{"data.tables.b.columns.a_code"})
	c.tableIndexes["data.tables.a"] = []tableIndex{
		{name: "uq_a_code", columns: []string{"code"}, unique: true, liveOnly: true},
	}
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "globally unique single-column index") {
		t.Fatalf("live_only unique target not rejected: %v", c.errs)
	}
}

func TestReferencesTargetAcceptsGlobalUnique(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_code",
		"references": map[string]any{"column": "data.tables.a.columns.code", "group": "g", "on_delete": "no_action"},
	}, []any{"data.tables.b.columns.a_code"})
	c.tableIndexes["data.tables.a"] = []tableIndex{
		{name: "uq_a_code", columns: []string{"code"}, unique: true, liveOnly: false},
	}
	c.entities = map[string]*entityInfo{
		"data.entities.a": {
			ID:  "data.entities.a",
			Rel: "contracts/data/entities/a.yaml",
			Fields: []entityFieldInfo{
				relationField("Codes", "data.entities.b", "data.tables.a", "code", "data.tables.b", "a_code", "lazy"),
			},
		},
	}
	c.entityOrder = []string{"data.entities.a"}
	c.checkReferences(referenceTestTables())
	if len(c.errs) != 0 {
		t.Fatalf("global unique target reported: %v", c.errs)
	}
}

func TestReferencesTypeMismatch(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "opt_id",
		"references": map[string]any{"column": "data.tables.a.columns.code", "group": "g", "on_delete": "no_action"},
	}, []any{"data.tables.b.columns.opt_id"})
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "does not match target data.tables.a.columns.code type string") {
		t.Fatalf("type mismatch not reported: %v", c.errs)
	}
}

func TestReferencesSourceMustBeOwnColumn(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "id",
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.id"})
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "source data.tables.b.columns.id must be declared on its own table") {
		t.Fatalf("inherited source not reported: %v", c.errs)
	}
}

func TestReferencesTargetMustExist(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_id",
		"references": map[string]any{"column": "data.tables.a.columns.missing", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.a_id"})
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "target column data.tables.a.columns.missing not found") {
		t.Fatalf("missing target not reported: %v", c.errs)
	}
}

func TestReferencesRequireEntityJoin(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_id",
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.a_id"})
	c.checkReferences(referenceTestTables())
	if got := entityErrs(c); !strings.Contains(got, "no entity relation join covers data.tables.b.columns.a_id -> data.tables.a.columns.id") || !strings.Contains(got, "[reference-join]") {
		t.Fatalf("orphan references not reported: %v", c.errs)
	}
}

func TestEntityJoinRequiresReferences(t *testing.T) {
	c := referenceTestChecker(map[string]any{"id": "a_id"}, []any{})
	c.entities = map[string]*entityInfo{
		"data.entities.a": {
			ID:  "data.entities.a",
			Rel: "contracts/data/entities/a.yaml",
			Fields: []entityFieldInfo{
				relationField("Items", "data.entities.b", "data.tables.a", "id", "data.tables.b", "a_id", "lazy"),
			},
		},
	}
	c.entityOrder = []string{"data.entities.a"}
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "join columns have no matching columns[].references") {
		t.Fatalf("orphan join not reported: %v", c.errs)
	}
}

func TestTableReferencedByMismatch(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_id",
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{})
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "table.referenced_by must be [data.tables.b.columns.a_id], got []") {
		t.Fatalf("missing referenced_by not reported: %v", c.errs)
	}

	c = referenceTestChecker(map[string]any{
		"id":         "a_id",
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.opt_id"})
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "table.referenced_by must be [data.tables.b.columns.a_id], got [data.tables.b.columns.opt_id]") {
		t.Fatalf("extra referenced_by not reported: %v", c.errs)
	}
}

func TestTableReferencesMismatch(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_id",
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.a_id"})
	c.tableDocs["data.tables.b"]["table"] = map[string]any{
		"references":    []any{"data.tables.a.columns.code"},
		"referenced_by": []any{},
	}
	c.checkReferences(referenceTestTables())
	if got := entityErrs(c); !strings.Contains(got, "table.references must be [data.tables.a.columns.id], got [data.tables.a.columns.code]") || !strings.Contains(got, "[table-referenced-by]") {
		t.Fatalf("table.references mismatch not reported: %v", c.errs)
	}
}

func TestReferencesCoexistWithRedundancy(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id": "a_id",
		"redundancy": []any{
			map[string]any{"column": "data.tables.a.columns.id", "source": true},
			map[string]any{"column": "data.tables.b.columns.a_id", "source": false},
		},
		"references": map[string]any{"column": "data.tables.a.columns.id", "group": "g", "on_delete": "cascade"},
	}, []any{"data.tables.b.columns.a_id"})
	c.entities = map[string]*entityInfo{
		"data.entities.a": {
			ID:  "data.entities.a",
			Rel: "contracts/data/entities/a.yaml",
			Fields: []entityFieldInfo{
				relationField("Items", "data.entities.b", "data.tables.a", "id", "data.tables.b", "a_id", "lazy"),
			},
		},
	}
	c.entityOrder = []string{"data.entities.a"}
	c.checkReferences(referenceTestTables())
	if len(c.errs) != 0 {
		t.Fatalf("redundancy + references reported: %v", c.errs)
	}
}

func TestReferencesTargetRejectsExpressionUnique(t *testing.T) {
	c := referenceTestChecker(map[string]any{
		"id":         "a_code",
		"references": map[string]any{"column": "data.tables.a.columns.code", "group": "g", "on_delete": "no_action"},
	}, []any{"data.tables.b.columns.a_code"})
	c.tableIndexes["data.tables.a"] = []tableIndex{
		{name: "uq_a_code", columns: []string{"code"}, expression: "lower(code)", unique: true},
	}
	c.checkReferences(referenceTestTables())
	if !strings.Contains(entityErrs(c), "globally unique single-column index") {
		t.Fatalf("expression unique target not rejected: %v", c.errs)
	}
}
