package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestTypesFieldRejectsIgnoredAttributes(t *testing.T) {
	for _, f := range []Field{
		{Name: "x", Types: []string{"_types.schemas.object"}, Default: "x"},
		{Name: "x", Types: []string{"_types.schemas.object"}, Fields: []Field{{Name: "id"}}},
		{Name: "x", Types: []string{"_types.schemas.object"}, ItemFields: []Field{{Name: "id"}}},
		{Name: "x", Types: []string{"_types.schemas.object"}, Examples: []any{"x"}},
	} {
		if err := validateFieldTypes([]Field{f}, testValueTypes(), false); err == nil {
			t.Fatalf("types with ignored attribute %#v must fail", f)
		}
	}
	if err := validateFieldTypes([]Field{{Name: "x", Type: "_types.structures.map", Types: []string{"_types.schemas.object"}, KeyPatterns: []string{"^[a-z]+$"}}}, testValueTypes(), false); err != nil {
		t.Fatalf("types with key_patterns must pass: %v", err)
	}
}

func TestRootMapHonorsItemBounds(t *testing.T) {
	c := &Checker{valueTypes: testValueTypes()}
	field := Field{Name: "clients", Type: "_types.basics.string", RootMap: true, Required: true, MinItems: 2}
	c.validateDoc(map[string]any{"a": "x"}, []Field{field}, "contracts/features/routes.yaml")
	mustContainRule(t, c.errs, "schema.range")
}

func TestBooleanEnumIsChecked(t *testing.T) {
	c := &Checker{}
	c.validateExpr(true, Field{Name: "x", Enum: []any{"false"}}, typeExpr{Base: "boolean"}, "x")
	mustContainRule(t, c.errs, "schema.enum")
}

func TestCustomDecimalColumnDoesNotRequireParams(t *testing.T) {
	root := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(root, "data.tables")
	if err != nil {
		t.Fatal(err)
	}
	schema.ValueTypes.CustomTypes["money"] = contractspec.CustomValueType{
		Type:        "_types.basics.decimal",
		Description: "金额",
		Params:      map[string]any{"precision": 19, "scale": 4},
	}
	c := &Checker{root: root, valueTypes: schema.ValueTypes}
	c.checkFamilyParams(map[string]any{
		"id": "amount", "type": "_types.customs.money", "nullable": false,
	}, "_types.customs.money", "x", 0, "amount", schema)
	if len(c.errs) != 0 {
		t.Fatalf("custom decimal must inherit params: %v", c.errs)
	}
}

func TestBatchParamSourceFromStepOutput(t *testing.T) {
	c := &Checker{
		valueTypes: testValueTypes(),
		methodTypeDefs: map[string]map[string]any{
			"cap.services.x.schemas.Items": {"kind": "array", "items": map[string]any{"type": "cap.services.x.schemas.Item"}},
			"cap.services.x.schemas.Item": {"kind": "_types.schemas.object", "properties": []any{
				map[string]any{"id": "code", "schema": map[string]any{"type": "_types.basics.string"}, "required": true},
			}},
		},
	}
	q := &queryInfo{
		ID: "data.queries.x.queries.q",
		Params: []queryParam{
			{Name: "ctx", Type: "context.Context"},
			{Name: "items", Type: "_types.structures.list<_types.structures.object>", HasFields: true, Fields: []queryParamField{
				{Name: "code", Type: "_types.basics.string", Required: true},
			}},
		},
	}
	tc := stepTypeContext{
		doc:       map[string]any{"params": []any{}},
		stepIndex: map[string]int{"load": 0},
		steps: []any{map[string]any{
			"id": "load", "kind": "logic",
			"output": []any{map[string]any{"id": "items", "type": "cap.services.x.schemas.Items"}},
		}},
		stepOutputs: []map[string]returnType{{"items": {typ: "cap.services.x.schemas.Items"}}},
	}
	c.checkQueryInput(map[string]any{"items": "step.load.output.items"}, q, q.ID, "f", "s", tc)
	if len(c.errs) != 0 {
		t.Fatalf("step-output batch source reported: %v", c.errs)
	}
}

func TestEnumCodeAnyArrayMatched(t *testing.T) {
	m := enumCheckAnyRe.FindAllStringSubmatch("status = ANY (ARRAY[1, 99])", -1)
	if len(m) != 1 || m[0][1] != "status" || !strings.Contains(m[0][4], "99") {
		t.Fatalf("ANY(ARRAY[...]) not matched: %#v", m)
	}
}

func TestEventPayloadListTypeMatchesConsumer(t *testing.T) {
	c := &Checker{}
	fields := map[string]eventField{"items": {typ: "_types.structures.list<data.entities.x>", required: true}}
	meta := serviceMeta{
		params:         map[string]bool{"items": true},
		requiredParams: map[string]bool{"items": true},
		paramDecls:     map[string]string{"items": "_types.structures.list<data.entities.x>"},
	}
	c.checkPayloadConsumer("dispatch-structure", "f", "d", fields, "cap.services.x.services.s", map[string]serviceMeta{"cap.services.x.services.s": meta}, true)
	if len(c.errs) != 0 {
		t.Fatalf("equivalent list types reported: %v", c.errs)
	}
}

func TestServiceSelfSourceCannotReplaceDerivedSource(t *testing.T) {
	queryID := "data.queries.x.queries.q"
	c := &Checker{
		errCodeSet: map[string]bool{"E": true},
		queries: map[string]*queryInfo{
			queryID: {ID: queryID, File: "x", Errors: []string{"platform.errors.x.E"}},
		},
	}
	step := map[string]any{
		"id": "s", "kind": "query", "summary": "x", "query": queryID,
		"input": []any{}, "output": []any{}, "rules": []any{}, "goto": "$end",
		"errors": []any{map[string]any{"error": "platform.errors.x.E", "sources": []any{"self"}}},
	}
	doc := map[string]any{
		"id": "get", "summary": "x", "visibility": "public", "tx_mode": "read_only",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{map[string]any{"id": "err", "type": "error", "value": "*"}},
		"steps":   []any{step},
	}
	c.checkServiceItem(doc, "contracts/capabilities/services/x.yaml", "cap.services.x.services.get", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[service-errors]") || !strings.Contains(got, "missing source "+queryID) {
		t.Fatalf("self must not replace derived query source: %v", c.errs)
	}
}

func TestColumnBitsResolvesCustomInteger(t *testing.T) {
	c := &Checker{
		baseID: "data.tables.base",
		valueTypes: ValueTypes{CustomTypes: map[string]contractspec.CustomValueType{
			"id": {Type: "_types.basics.integer.64"},
		}},
		tableDocs: map[string]map[string]any{
			"data.tables.x": {"columns": []any{
				map[string]any{"id": "id", "type": "_types.customs.id"},
			}},
		},
	}
	bits, ok := c.columnBits("data.tables.x", "id")
	if !ok || bits != 64 {
		t.Fatalf("custom integer bits = %d, ok=%t; want 64", bits, ok)
	}
}

func TestQueryPaginationAcceptsCustomInteger(t *testing.T) {
	c := &Checker{valueTypes: ValueTypes{CustomTypes: map[string]contractspec.CustomValueType{
		"page_limit": {Type: "_types.basics.integer.32"},
	}}}
	c.checkPaginationParam("limit", queryParam{Type: "_types.customs.page_limit", Nullable: true, HasDefault: true, DefaultValue: 20}, "x")
	if len(c.errs) != 0 {
		t.Fatalf("custom integer pagination param reported: %v", c.errs)
	}
}

func TestMetaRegistryRejectsUnloadedType(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "foo.yaml"), []byte("# x\nid: meta.foo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, loadedMeta: map[string]bool{"data.tables": true}}
	c.checkMetaRegistry()
	mustContainRule(t, c.errs, "schema.meta-registry")
	if !strings.Contains(strings.Join(c.errs, "\n"), `meta type "foo"`) {
		t.Fatalf("unloaded meta type not reported: %v", c.errs)
	}
}
