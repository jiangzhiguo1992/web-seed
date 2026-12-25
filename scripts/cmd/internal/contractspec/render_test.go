package contractspec

import (
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func loadTestSchema(t *testing.T) *Schema {
	t.Helper()
	path, err := filepath.Abs("../../../../contracts/_meta/data.tables.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s, err := LoadSchema(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRenderTableUsesSchemaDefaults(t *testing.T) {
	s := loadTestSchema(t)
	for i := range s.Fields {
		switch s.Fields[i].Name {
		case "stability":
			s.Fields[i].Default = "stable"
		case "columns":
			for j := range s.Fields[i].ItemFields {
				if s.Fields[i].ItemFields[j].Name == "name" {
					s.Fields[i].ItemFields[j].Examples = []any{"custom_name"}
				}
			}
		}
	}

	b, err := RenderTable(s, "note", "notes", "备注表")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	if doc["id"] != "data.tables.note" || doc["stability"] != "draft" {
		t.Fatalf("scaffold stability must stay draft even if meta default is stable: %#v", doc)
	}
	if _, ok := doc["extends"]; ok {
		t.Fatalf("extends must live under table: %#v", doc)
	}
	table, _ := doc["table"].(map[string]any)
	if table["name"] != "note" {
		t.Fatalf("table.name must be scaffolded: %#v", table)
	}
	extends, _ := table["extends"].([]any)
	if len(extends) != 1 || extends[0] != "data.tables.base" {
		t.Fatalf("table.extends must be hardcoded to [data.tables.base]: %#v", table["extends"])
	}
	if !strings.Contains(string(b), "  extends:\n    - data.tables.base\n") {
		t.Fatalf("table.extends must be block style:\n%s", b)
	}
	cols, _ := doc["columns"].([]any)
	if len(cols) != 1 {
		t.Fatalf("want 1 column, got %d", len(cols))
	}
	first, _ := cols[0].(map[string]any)
	if first["id"] != "name" {
		t.Fatalf("column id not from schema examples: %#v", first)
	}
	if strings.Contains(string(b), "data.enums.") {
		t.Fatalf("table scaffold must not reference enums:\n%s", b)
	}
	if _, ok := table["comment"]; ok {
		t.Fatalf("table.comment must not be scaffolded:\n%s", b)
	}
	if !strings.Contains(string(b), `summary: "备注表"`) {
		t.Fatalf("scaffold summary must be double-quoted:\n%s", b)
	}
}

func loadSchemaByType(t *testing.T, typ string) *Schema {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := LoadSchemaByType(root, typ)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRenderEntity(t *testing.T) {
	s := loadSchemaByType(t, "data.entities")
	b, err := RenderEntity(s, "account_preview", "data.tables.account", "account", "账号预览")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	if doc["id"] != "data.entities.account_preview" || doc["owner_module"] != "plug.registry.modules.account" {
		t.Fatalf("unexpected top-level: %#v", doc)
	}
	if _, ok := doc["do_not"]; !ok {
		t.Fatalf("do_not is required and must be scaffolded: %#v", doc)
	}
	model, _ := doc["model"].(map[string]any)
	if model["name"] != "AccountPreview" {
		t.Fatalf("model.name not scaffolded: %#v", model)
	}
	tables, _ := model["tables"].([]any)
	if len(tables) != 1 || tables[0] != "data.tables.account" {
		t.Fatalf("model.tables not scaffolded: %#v", model["tables"])
	}
	if _, ok := doc["table"]; ok {
		t.Fatalf("single table field must not be generated: %#v", doc)
	}
	if _, ok := doc["identity"]; ok {
		t.Fatalf("identity must not be generated: %#v", doc)
	}
	extends, _ := model["extends"].([]any)
	if len(extends) != 1 || extends[0] != "data.entities.base" {
		t.Fatalf("model.extends must be [data.entities.base]: %#v", model["extends"])
	}
	if !strings.Contains(string(b), "  extends:\n    - data.entities.base\n") {
		t.Fatalf("model.extends must be block style:\n%s", b)
	}
	fields, _ := doc["fields"].([]any)
	if len(fields) != 0 {
		t.Fatalf("entity scaffold must not repeat base fields: %#v", fields)
	}
	queries, ok := model["queries"]
	if !ok {
		t.Fatalf("model.queries missing: %#v", model)
	}
	if got, ok := queries.([]any); !ok || len(got) != 0 {
		t.Fatalf("model.queries must be an empty list: %#v", queries)
	}
}

func TestRenderQuery(t *testing.T) {
	s := loadSchemaByType(t, "data.queries")
	b, err := RenderQuery(s, "account", "account", "data.tables.account", "账号查询", []string{"id", "number"})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	if doc["id"] != "data.queries.account" || doc["owner_module"] != "plug.registry.modules.account" {
		t.Fatalf("unexpected top-level: %#v", doc)
	}
	if _, ok := doc["do_not"]; !ok {
		t.Fatalf("do_not is required and must be scaffolded: %#v", doc)
	}
	if strings.Index(string(b), "id: data.queries.account") > strings.Index(string(b), "schema_version") {
		t.Fatalf("query scaffold must follow template order (id before schema_version):\n%s", b)
	}
	queries, _ := doc["queries"].([]any)
	if len(queries) != 1 {
		t.Fatalf("want 1 query, got %d", len(queries))
	}
	q, _ := queries[0].(map[string]any)
	if q["id"] != "ExistsAccount" {
		t.Fatalf("query id not scaffolded: %#v", q)
	}
	if _, ok := q["id"]; !ok {
		t.Fatalf("query item name must not be scaffolded: %#v", q)
	}
	returns, _ := q["returns"].([]any)
	if len(returns) != 2 {
		t.Fatalf("query returns not scaffolded: %#v", q)
	}
	errRet, _ := returns[1].(map[string]any)
	if errRet["id"] != "err" || errRet["kind"] != "error" {
		t.Fatalf("query err return not scaffolded: %#v", q["returns"])
	}
	params, _ := q["params"].([]any)
	if len(params) != 2 {
		t.Fatalf("query params not scaffolded: %#v", q)
	}
	ctxParam, _ := params[0].(map[string]any)
	if ctxParam["id"] != "ctx" || ctxParam["type"] != "context.Context" {
		t.Fatalf("query ctx param not scaffolded: %#v", q["params"])
	}
	param, _ := params[1].(map[string]any)
	if param["type"] != "_types.customs.Id" {
		t.Fatalf("query id param must bind the 64-bit primary key: %#v", param)
	}
	ret, _ := returns[0].(map[string]any)
	if ret["kind"] != "scalar" || ret["type"] != "_types.basics.boolean" {
		t.Fatalf("query return shape not scaffolded: %#v", ret)
	}
	targets, _ := q["tables"].([]any)
	if len(targets) != 1 {
		t.Fatalf("tables not scaffolded as {table, kind, columns}: %#v", q["tables"])
	}
	firstTarget, _ := targets[0].(map[string]any)
	if firstTarget["table"] != "data.tables.account" || firstTarget["kind"] != "read" {
		t.Fatalf("tables not scaffolded as {table, kind, columns}: %#v", q["tables"])
	}
	targetCols, _ := firstTarget["columns"].([]any)
	if len(targetCols) != 1 || targetCols[0] != "id" {
		t.Fatalf("table columns not scaffolded: %#v", firstTarget)
	}
	crudDoc, _ := doc["crud"].(map[string]any)
	if crudDoc == nil {
		t.Fatalf("crud not scaffolded: %#v", doc)
	}
	crudObjs, _ := crudDoc["tables"].([]any)
	if len(crudObjs) != 1 {
		t.Fatalf("crud.tables not scaffolded: %#v", crudDoc["tables"])
	}
	firstObj, _ := crudObjs[0].(map[string]any)
	if firstObj["table"] != "data.tables.account" {
		t.Fatalf("crud.tables table not scaffolded: %#v", firstObj)
	}
	if archives, ok := firstObj["archives"].([]any); !ok || len(archives) != 0 {
		t.Fatalf("crud.tables archives must be empty at scaffold time: %#v", firstObj)
	}
	if caches, ok := firstObj["caches"].([]any); !ok || len(caches) != 0 {
		t.Fatalf("crud.tables caches must be empty at scaffold time: %#v", firstObj)
	}
	for _, kind := range []string{"create", "delete", "update"} {
		m, ok := crudDoc[kind].(map[string]any)
		if !ok {
			t.Fatalf("crud.%s must be a complete map: %#v", kind, crudDoc[kind])
		}
		for _, column := range []string{"id", "number"} {
			got, ok := m["account."+column].([]any)
			if !ok || len(got) != 0 {
				t.Fatalf("crud.%s must declare account.%s with an empty list: %#v", kind, column, crudDoc[kind])
			}
		}
	}
	read, _ := crudDoc["read"].(map[string]any)
	if got, _ := read["account.id"].([]any); len(got) != 1 || got[0] != "ExistsAccount" {
		t.Fatalf("crud.read does not cover id: %#v", read)
	}
	if got, ok := read["account.number"].([]any); !ok || len(got) != 0 {
		t.Fatalf("crud.read must declare untouched columns with an empty list: %#v", read)
	}
	if _, ok := q["access"]; ok {
		t.Fatalf("access must be omitted for read scaffold: %#v", q)
	}
	if _, ok := q["kind"]; ok {
		t.Fatalf("query kind must not be scaffolded: %#v", q)
	}
	refs, _ := q["index_ref"].([]any)
	if len(refs) != 1 {
		t.Fatalf("index_ref not scaffolded: %#v", q["index_ref"])
	}
	ref, _ := refs[0].(map[string]any)
	cols, _ := ref["columns"].([]any)
	if ref["index"] != "data.tables.account.indexes.pk" || len(cols) != 1 || cols[0] != "id" {
		t.Fatalf("index_ref must scaffold {index, columns}: %#v", q["index_ref"])
	}
	if _, ok := q["sql"]; ok {
		t.Fatalf("query must not scaffold sql: %#v", q)
	}
	if _, err := RenderQuery(s, "note", "notes", "", "x", []string{"id"}); err == nil {
		t.Fatal("empty table ID should fail")
	}
}

func TestRenderEntityRejectsUnsupportedModelRequired(t *testing.T) {
	s := loadSchemaByType(t, "data.entities")
	for i := range s.Fields {
		if s.Fields[i].Name == "model" {
			s.Fields[i].Fields = append(s.Fields[i].Fields, Field{Name: "new_required", Type: "string", Required: true})
		}
	}
	if _, err := RenderEntity(s, "note", "data.tables.note", "notes", "备注实体"); err == nil || !strings.Contains(err.Error(), "new_required") {
		t.Fatalf("expected unsupported required model field to fail with field name, got %v", err)
	}
}

func TestRenderQueryRejectsUnsupportedReturnRequired(t *testing.T) {
	s := loadSchemaByType(t, "data.queries")
	for i := range s.Fields {
		if s.Fields[i].Name != "queries" {
			continue
		}
		for j := range s.Fields[i].ItemFields {
			if s.Fields[i].ItemFields[j].Name == "returns" {
				s.Fields[i].ItemFields[j].ItemFields = append(s.Fields[i].ItemFields[j].ItemFields, Field{Name: "new_required", Type: "string", Required: true})
			}
		}
	}
	if _, err := RenderQuery(s, "note", "notes", "data.tables.note", "备注查询", []string{"id"}); err == nil || !strings.Contains(err.Error(), "new_required") {
		t.Fatalf("expected unsupported required return field to fail with field name, got %v", err)
	}
}

func TestRenderTableDecimalFamilyParams(t *testing.T) {
	s := loadTestSchema(t)
	b, err := RenderTableWithColumnType(s, "note", "notes", "备注表", "decimal")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	cols, _ := doc["columns"].([]any)
	first, _ := cols[0].(map[string]any)
	if first["type"] != "_types.basics.decimal" {
		t.Fatalf("column type not overridden: %#v", first)
	}
	if first["precision"] != 19 {
		t.Fatalf("precision not scaffolded: %#v", first)
	}
	if first["scale"] != 0 {
		t.Fatalf("scale not scaffolded: %#v", first)
	}
}

func TestRenderTableScaffoldRequiresParamValue(t *testing.T) {
	s := loadTestSchema(t)
	s.ValueTypes.TypeFamilies["weird"] = ValueTypeFamily{Params: map[string]Field{
		"missing": {Type: "integer", Required: true},
	}}
	if _, err := RenderTableWithColumnType(s, "note", "notes", "备注表", "weird"); err == nil {
		t.Fatal("expected required param without default/examples to fail")
	}
}

func TestRenderTableValidatesInput(t *testing.T) {
	s := loadTestSchema(t)
	if _, err := RenderTable(s, "Bad-Name", "notes", "备注表"); err == nil {
		t.Fatal("expected invalid name to fail")
	}
	if _, err := RenderTable(s, "note", "Bad-Module", "备注表"); err == nil {
		t.Fatal("expected invalid module to fail")
	}
	if _, err := RenderTable(s, "note", "notes", "  "); err == nil {
		t.Fatal("expected empty summary to fail")
	}
}

func TestRenderTableRejectsUnsupportedRequired(t *testing.T) {
	s := loadTestSchema(t)
	s.Fields = append(s.Fields, Field{Name: "new_required", Type: "string", Required: true})
	if _, err := RenderTable(s, "note", "notes", "备注表"); err == nil {
		t.Fatal("expected unsupported required field to fail")
	}
}

func TestRenderTableOmitsInheritedStatus(t *testing.T) {
	s := loadTestSchema(t)
	b, err := RenderTable(s, "note", "notes", "备注表")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	cols, _ := doc["columns"].([]any)
	for _, raw := range cols {
		col, _ := raw.(map[string]any)
		if col["name"] == "status" {
			t.Fatalf("status is inherited from base and must not be scaffolded: %#v", col)
		}
	}
}

func TestRenderTableFallbacks(t *testing.T) {
	s := loadSchemaByType(t, "data.tables")
	b, err := RenderTable(s, "note", "notes", "备注表")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["stability"] != "draft" {
		t.Fatalf("stability fallback must be draft: %#v", doc["stability"])
	}
	cols, _ := doc["columns"].([]any)
	if len(cols) != 1 {
		t.Fatalf("want one column: %#v", doc["columns"])
	}
	first, _ := cols[0].(map[string]any)
	if first["type"] != "_types.basics.string" {
		t.Fatalf("column type fallback must be _types.basics.string: %#v", first)
	}
}

func TestScaffoldsNeverEmitStable(t *testing.T) {
	cases := []struct {
		typ    string
		render func(*Schema) ([]byte, error)
	}{
		{"data.tables", func(s *Schema) ([]byte, error) { return RenderTable(s, "note", "notes", "备注表") }},
		{"data.entities", func(s *Schema) ([]byte, error) {
			return RenderEntity(s, "note", "data.tables.account", "account", "备注实体")
		}},
		{"data.queries", func(s *Schema) ([]byte, error) {
			return RenderQuery(s, "note", "notes", "data.tables.account", "备注查询", []string{"id"})
		}},
		{"view.pages", func(s *Schema) ([]byte, error) {
			return RenderPage(s, "note_list", "备注列表页", "admin")
		}},
	}
	for _, tc := range cases {
		s := loadSchemaByType(t, tc.typ)
		for i := range s.Fields {
			if s.Fields[i].Name == "stability" {
				s.Fields[i].Default = "stable"
			}
		}
		b, err := tc.render(s)
		if err != nil {
			t.Fatalf("%s: %v", tc.typ, err)
		}
		var doc map[string]any
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: generated YAML invalid: %v", tc.typ, err)
		}
		if doc["stability"] != "draft" {
			t.Fatalf("%s: scaffold must emit draft, got %#v", tc.typ, doc["stability"])
		}
	}
}

func TestRenderEnumItemRejectsInvalidName(t *testing.T) {
	enumSchema := &Schema{Contract: "data.enums"}
	if _, err := RenderEnumItem(enumSchema, "Bad-Name", "account"); err == nil {
		t.Fatal("expected invalid enum name to fail")
	}
}

func TestRenderEnumItem(t *testing.T) {
	path, err := filepath.Abs("../../../../contracts/_meta/data.enums.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s, err := LoadSchema(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := RenderEnumItem(s, "note_status", "account")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	if doc["id"] != "NoteStatus" {
		t.Fatalf("enum item must carry id: %#v", doc)
	}
	values, _ := doc["values"].([]any)
	if len(values) != 1 {
		t.Fatalf("enum item must carry one scaffold value: %#v", doc["values"])
	}
	if value, _ := values[0].(map[string]any)["value"].(string); value != "NoteStatus" {
		t.Fatalf("enum scaffold value must follow enum id naming, got %#v", doc["values"])
	}
	if code, _ := values[0].(map[string]any)["code"].(int); code < 0 {
		t.Fatalf("enum scaffold code must satisfy meta range (>= 0), got %#v", doc["values"])
	}
	if _, ok := doc["go_type"]; ok {
		t.Fatalf("enum item must not carry go_type: %#v", doc)
	}
	if _, ok := doc["ts_type"]; ok {
		t.Fatalf("enum item must not carry ts_type: %#v", doc)
	}
}

func TestRenderEnumItemUsesNameAsIDSource(t *testing.T) {
	s := &Schema{Contract: "data.enums", Targets: Targets{ID: "data.enums.<file>", Dir: "contracts/data/enums"}}
	b, err := RenderEnumItem(s, "note_status", "account")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	if doc["id"] != "NoteStatus" {
		t.Fatalf("enum item id must be rendered: %#v", doc)
	}
	usedBy, ok := doc["used_by"].([]any)
	if !ok || len(usedBy) != 0 {
		t.Fatalf("used_by list must be scaffolded empty for manual fill: %#v", doc)
	}
	if strings.Index(string(b), "values:") > strings.Index(string(b), "used_by:") {
		t.Fatalf("scaffold must follow template order (values before used_by):\n%s", b)
	}
}

func TestRenderEnumItemRequiresTargets(t *testing.T) {
	if _, err := RenderEnumItem(&Schema{Contract: "data.enums"}, "note_status", "account"); err == nil {
		t.Fatal("expected missing targets to fail")
	}
}

func TestRenderService(t *testing.T) {
	s := loadSchemaByType(t, "biz.services")
	b, err := RenderService(s, "invoice", "invoice", "发票服务")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["id"] != "biz.services.invoice" {
		t.Fatalf("id = %v", doc["id"])
	}
	if _, ok := doc["interface"]; ok {
		t.Fatalf("interface scaffold must be removed, got %#v", doc["interface"])
	}
	services, _ := doc["services"].([]any)
	if len(services) != 1 {
		t.Fatalf("services = %#v", services)
	}
	m, _ := services[0].(map[string]any)
	if m["id"] != "Get" || m["kind"] != "protocol" {
		t.Fatalf("service = %#v", m)
	}
	steps, _ := m["steps"].([]any)
	if len(steps) != 1 {
		t.Fatalf("steps = %#v", steps)
	}
	step, _ := steps[0].(map[string]any)
	if step["kind"] != "logic" {
		t.Fatalf("step = %#v", step)
	}
}

func TestRenderPage(t *testing.T) {
	s := loadSchemaByType(t, "view.pages")
	b, err := RenderPage(s, "note_list", "备注列表页", "admin")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["id"] != "view.pages.note_list" {
		t.Fatalf("id = %v", doc["id"])
	}
	info, _ := doc["info"].(map[string]any)
	if info["name"] != "NoteListPage" || doc["summary"] != "备注列表页" {
		t.Fatalf("info = %#v summary = %#v, want NoteListPage/备注列表页", info, doc["summary"])
	}
	refs, _ := info["routes"].(map[string]any)
	if _, ok := refs["entry"].([]any); !ok {
		t.Fatalf("info.routes.entry missing: %#v", info["refs"])
	}
	if _, ok := refs["exit"].([]any); !ok {
		t.Fatalf("info.routes.exit missing: %#v", info["refs"])
	}
	if _, ok := info["params"]; ok {
		t.Fatalf("info.params must be omitted when empty: %#v", info["params"])
	}
	if _, ok := info["returns"]; ok {
		t.Fatalf("info.returns must be omitted when empty: %#v", info["returns"])
	}
	if inits, ok := info["inits"].([]any); !ok || len(inits) != 0 {
		t.Fatalf("info.inits must be an empty list: %#v", info["inits"])
	}
	for _, legacy := range []string{"page", "route", "layout", "regions", "style"} {
		if _, ok := doc[legacy]; ok {
			t.Fatalf("scaffold must not emit top-level %s", legacy)
		}
	}
	ui, _ := doc["ui"].(map[string]any)
	body, _ := ui["body"].([]any)
	if len(body) == 0 {
		t.Fatalf("ui.body missing")
	}
	found := false
	for _, raw := range body {
		widget, _ := raw.(map[string]any)
		if widget["widget"] == "_widgets.feedback.empty_state.variants.default" {
			found = true
		}
		if widget["widget"] == "copy" {
			t.Fatalf("scaffold must not use unregistered widget copy: %#v", widget)
		}
	}
	if !found {
		t.Fatalf("empty scaffold must include a non-data feedback widget in body")
	}
	if _, ok := info["view_states"]; ok {
		t.Fatalf("scaffold must not emit view_states: %#v", info)
	}
}

func TestRenderPagePresetList(t *testing.T) {
	s := loadSchemaByType(t, "view.pages")
	b, err := RenderPagePreset(s, "list", "note_list", "备注列表", "admin")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	sources, _ := doc["sources"].(map[string]any)
	itemSource, _ := sources["items"].(map[string]any)
	if _, ok := itemSource["actions"]; !ok {
		t.Fatalf("list scaffold missing sources.items.actions: %#v", doc["sources"])
	}
	found := map[string]bool{}
	for _, slot := range []string{"header", "nav", "body", "aside", "footer"} {
		items, _ := doc["ui"].(map[string]any)[slot].([]any)
		for _, raw := range items {
			widget, _ := raw.(map[string]any)
			if name, _ := widget["widget"].(string); name != "" {
				found[name] = true
			}
		}
	}
	for _, want := range []string{"_widgets.display.table.variants.default", "_widgets.action.button.variants.primary", "_widgets.navigation.pagination.variants.default"} {
		if !found[want] {
			t.Errorf("list scaffold missing widget %s: %#v", want, found)
		}
	}
	if found["_widgets.display.text.variants.body"] {
		t.Errorf("list scaffold must not emit a data-less display widget: %#v", found)
	}
}

func TestRenderPagePresetScaffoldShape(t *testing.T) {
	s := loadSchemaByType(t, "view.pages")
	allowedSlots := map[string]bool{"header": true, "nav": true, "body": true, "aside": true, "footer": true}
	for _, preset := range []string{"list", "detail", "form", "dashboard", "activity", "auth", "dialog", "empty"} {
		t.Run(preset, func(t *testing.T) {
			b, err := RenderPagePreset(s, preset, "probe_"+preset, "probe", "admin")
			if err != nil {
				t.Fatalf("preset %s: %v", preset, err)
			}
			var doc map[string]any
			if err := yaml.Unmarshal(b, &doc); err != nil {
				t.Fatalf("preset %s: %v", preset, err)
			}
			for _, legacy := range []string{"route", "layout", "regions", "style"} {
				if _, ok := doc[legacy]; ok {
					t.Fatalf("preset %s: scaffold must not emit top-level %s", preset, legacy)
				}
			}
			info, _ := doc["info"].(map[string]any)
			if info["name"] != Pascal("probe_"+preset)+"Page" {
				t.Fatalf("preset %s: info = %#v", preset, info)
			}
			if doc["summary"] != "probe" {
				t.Fatalf("preset %s: summary = %#v", preset, doc["summary"])
			}
			if _, ok := info["summary"]; ok {
				t.Fatalf("preset %s: info.summary must not be emitted", preset)
			}
			for _, key := range []string{"routes", "topics", "flows", "inits"} {
				if _, ok := info[key]; !ok {
					t.Fatalf("preset %s: info.%s missing: %#v", preset, key, info)
				}
			}
			for _, key := range []string{"params", "returns"} {
				if _, ok := info[key]; ok {
					t.Fatalf("preset %s: empty info.%s must be omitted: %#v", preset, key, info)
				}
			}
			sources, _ := doc["sources"].(map[string]any)
			for sourceKey, rawSource := range sources {
				source, _ := rawSource.(map[string]any)
				schemas, _ := source["schemas"].([]any)
				if len(schemas) == 0 {
					t.Fatalf("preset %s: source %s schemas missing", preset, sourceKey)
				}
				schemaIDs := map[string]bool{}
				for _, rawSchema := range schemas {
					schema, _ := rawSchema.(map[string]any)
					id, _ := schema["id"].(string)
					if id == "" {
						t.Fatalf("preset %s: source %s schema id missing: %#v", preset, sourceKey, schema)
					}
					schemaIDs[id] = true
				}
				sourceActions, _ := source["actions"].([]any)
				for _, rawBinding := range sourceActions {
					binding, _ := rawBinding.(map[string]any)
					values, _ := binding["values"].([]any)
					if len(values) == 0 {
						t.Fatalf("preset %s: source %s binding values missing: %#v", preset, sourceKey, binding)
					}
					for _, rawValue := range values {
						value, _ := rawValue.(string)
						if !strings.HasPrefix(value, "sources."+sourceKey+".schemas.") {
							t.Fatalf("preset %s: source %s bad value path %q", preset, sourceKey, value)
						}
						if !schemaIDs[strings.TrimPrefix(value, "sources."+sourceKey+".schemas.")] {
							t.Fatalf("preset %s: source %s value %q references missing schema", preset, sourceKey, value)
						}
					}
				}
			}
			ui, _ := doc["ui"].(map[string]any)
			slots := map[string][]any{}
			for slot, raw := range ui {
				if !allowedSlots[slot] {
					continue
				}
				if items, ok := raw.([]any); ok {
					slots[slot] = items
				}
			}
			if len(slots) != len(allowedSlots) {
				t.Fatalf("preset %s: ui must declare all five slots: %#v", preset, slots)
			}
			for slot, items := range slots {
				for _, raw := range items {
					widget, _ := raw.(map[string]any)
					if widget["id"] == "" || widget["widget"] == "" {
						t.Fatalf("preset %s: slot %s has incomplete widget %#v", preset, slot, widget)
					}
					if ref, _ := widget["widget"].(string); !strings.Contains(ref, ".variants.") {
						t.Fatalf("preset %s: widget %q is not a full reference", preset, ref)
					}
				}
			}
			body := slots["body"]
			if len(body) == 0 {
				t.Fatalf("preset %s: body must be non-empty", preset)
			}
			if preset == "dialog" {
				actions, _ := doc["actions"].(map[string]any)
				cancel, _ := actions["cancel"].(map[string]any)
				if cancel == nil {
					t.Fatalf("dialog scaffold must declare cancel action")
				}
				steps, _ := cancel["steps"].([]any)
				if len(steps) != 1 {
					t.Fatalf("dialog cancel must close the dialog: %#v", steps)
				}
				step := steps[0].(map[string]any)
				views, _ := step["views"].(map[string]any)
				if step["kind"] != "views" || views["kind"] != "page_out" || views["target"] != "view.pages.probe_dialog" {
					t.Fatalf("dialog cancel must close the dialog with typed page_out: %#v", steps)
				}
			}
		})
	}
}

func TestRenderPagePresetRejectsUnknown(t *testing.T) {
	s := loadSchemaByType(t, "view.pages")
	_, err := RenderPagePreset(s, "settings", "x", "x", "admin")
	if err == nil || !strings.Contains(err.Error(), "unsupported page preset") {
		t.Fatalf("unknown preset must fail, got %v", err)
	}
}

func TestRenderConfigsIncludesRemote(t *testing.T) {
	s := loadSchemaByType(t, "plug.configs")
	b, err := RenderConfigs(s, "")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("generated YAML invalid: %v\n%s", err, b)
	}
	for _, domain := range []string{"backend", "frontend", "remote"} {
		if _, ok := doc[domain]; !ok {
			t.Fatalf("scaffold missing %s domain:\n%s", domain, b)
		}
	}
	if summary, _ := doc["summary"].(string); !strings.Contains(summary, "remote") {
		t.Fatalf("scaffold summary should mention remote: %q", summary)
	}
}
