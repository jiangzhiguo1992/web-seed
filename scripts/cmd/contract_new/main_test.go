package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/check"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/graph"
	"go.yaml.in/yaml/v4"
)

// addPageWidgetUsage 把新页面用到的 widget 合并进临时仓库的 view/widgets.yaml，
// 模拟开发者新增页面后同步全局使用注册表的动作。只改 Node，保留原有引号与排版。
func addPageWidgetUsage(t *testing.T, root string, page []byte) {
	t.Helper()
	var pageDoc map[string]any
	if err := yaml.Unmarshal(page, &pageDoc); err != nil {
		t.Fatalf("parse page scaffold: %v", err)
	}
	pageID, _ := pageDoc["id"].(string)
	if pageID == "" {
		t.Fatal("page scaffold has no id")
	}
	ui, _ := pageDoc["ui"].(map[string]any)
	refs := map[string][]string{}
	var walk func([]any, string)
	walk = func(items []any, prefix string) {
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			if item == nil {
				continue
			}
			id, _ := item["id"].(string)
			path := prefix + "." + id
			ref, _ := item["widget"].(string)
			parts := strings.Split(ref, ".")
			if len(parts) >= 5 && parts[0] == "_widgets" {
				key := parts[1] + "." + parts[2] + "." + parts[4]
				refs[key] = append(refs[key], pageID+"."+path)
			}
			children, _ := item["children"].([]any)
			walk(children, path+".children")
		}
	}
	pageRef, _ := ui["page"].(string)
	if parts := strings.Split(pageRef, "."); len(parts) >= 5 && parts[0] == "_widgets" && parts[3] == "variants" {
		key := parts[1] + "." + parts[2] + "." + parts[4]
		refs[key] = append(refs[key], pageID+".ui.page")
	}
	for _, slot := range []string{"header", "footer", "nav", "aside", "body"} {
		items, _ := ui[slot].([]any)
		walk(items, "ui."+slot)
	}

	path := filepath.Join(root, "contracts/view/widgets.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read widgets.yaml: %v", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("parse widgets.yaml: %v", err)
	}
	widgetsNode := yamlMappingValue(&doc, "widgets")
	for key, paths := range refs {
		parts := strings.Split(key, ".")
		if len(parts) != 3 {
			t.Fatalf("bad widget key %s", key)
		}
		group, widget, variant := parts[0], parts[1], parts[2]
		groupNode := yamlMappingValue(widgetsNode, group)
		if groupNode == nil {
			groupNode = &yaml.Node{Kind: yaml.MappingNode}
			widgetsNode.Content = append(widgetsNode.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: group}, groupNode)
		}
		widgetNode := yamlMappingValue(groupNode, widget)
		if widgetNode == nil {
			widgetNode = &yaml.Node{Kind: yaml.MappingNode}
			groupNode.Content = append(groupNode.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: widget}, widgetNode)
		}
		variantNode := yamlMappingValue(widgetNode, variant)
		if variantNode == nil {
			variantNode = &yaml.Node{Kind: yaml.SequenceNode}
			widgetNode.Content = append(widgetNode.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: variant}, variantNode)
		}
		for _, widgetPath := range paths {
			appendYAMLString(variantNode, widgetPath)
		}
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		t.Fatalf("marshal widgets.yaml: %v", err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write widgets.yaml: %v", err)
	}
}

func yamlMappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil
		}
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func appendYAMLString(seq *yaml.Node, value string) {
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return
	}
	for _, item := range seq.Content {
		if item.Value == value {
			return
		}
	}
	seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}

func tableSchemaForTest() *contractspec.Schema {
	return &contractspec.Schema{Contract: "data.tables",
		Targets: contractspec.Targets{Dir: "contracts/data/tables", Glob: "*.yaml", ID: "data.tables.<file>"},
	}
}

func writeTable(t *testing.T, root, name, body string) {
	t.Helper()
	dir := filepath.Join(root, "contracts/data/tables")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadTableContract(t *testing.T) {
	root := t.TempDir()
	writeTable(t, root, "_base", `columns:
  - id: id
  - id: status
`)
	writeTable(t, root, "note", `id: data.tables.note
owner_module: plug.registry.modules.notes
columns:
  - id: title
`)
	owner, tableID, columns, err := loadTableContract(root, tableSchemaForTest(), "note")
	if err != nil {
		t.Fatal(err)
	}
	if owner != "plug.registry.modules.notes" || tableID != "data.tables.note" {
		t.Fatalf("owner/tableID = %q/%q, want plug.registry.modules.notes/data.tables.note", owner, tableID)
	}
	if strings.Join(columns, ",") != "id,status,title" {
		t.Fatalf("columns = %v, want [id status title]", columns)
	}

	if _, _, _, err := loadTableContract(root, tableSchemaForTest(), "missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing table not reported: %v", err)
	}

	writeTable(t, root, "bad", "id: data.tables.other\n")
	if _, _, _, err := loadTableContract(root, tableSchemaForTest(), "bad"); err == nil || !strings.Contains(err.Error(), "id must be") {
		t.Fatalf("id mismatch not reported: %v", err)
	}
}

// TestScaffoldPassesStructureCheck 验证 contract-new 的产物能通过结构、字段顺序与文件名校验。
// generated 字段在 gen-graph 前允许为空；跨契约引用不在本测试范围。
// TestQueryFileOwningTable 校验数据查询脚手架不会为已归属其他文件的表再建第二个查询集。
func TestQueryFileOwningTable(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/data/queries/account.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`id: data.queries.account
crud:
  tables:
    - table: data.storage.tables.postgres.webseed.account
      archives: [ ]
      caches: [ ]
queries: []
`), 0o644); err != nil {
		t.Fatal(err)
	}
	owner, err := queryFileOwningTable(root, "data.tables.account")
	if err != nil {
		t.Fatal(err)
	}
	if owner != "contracts/data/queries/account.yaml" {
		t.Fatalf("owner = %q", owner)
	}
	owner, err = queryFileOwningTable(root, "data.tables.token")
	if err != nil {
		t.Fatal(err)
	}
	if owner != "" {
		t.Fatalf("unexpected owner for token: %q", owner)
	}
}

func TestScaffoldPassesStructureCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		typ      string
		fileName string
		render   func(*contractspec.Schema) ([]byte, error)
	}{
		{"data.tables", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderTable(s, "scaffold_note", "notes", "备注表")
		}},
		{"data.entities", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderEntity(s, "scaffold_note", "data.tables.account", "account", "备注实体")
		}},
		{"data.queries", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderQuery(s, "scaffold_note", "account", "data.tables.account", "备注查询", []string{"id", "status", "created_at", "updated_at", "deleted_at", "number", "nickname", "user_id"})
		}},
		{"biz.services", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderService(s, "scaffold_note", "account", "备注服务")
		}},
		{"biz.lifecycles", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderLifecycle(s, "scaffold_note", "account", "备注生命周期")
		}},
		{"view.flows", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderFlow(s, "scaffold_note", "account", "备注规则")
		}},
		{"view.pages", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderPage(s, "scaffold_note", "备注页面", "admin")
		}},
		{"biz.protocols.http", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderHTTP(s, "scaffold_note", "account", "备注HTTP", "biz.services.account.services.Get", "scaffold_note", "get")
		}},
		{"plug.configs", "configs.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderConfigs(s, "平台配置参数")
		}},
		{"biz.protocols.external", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderExternalProtocol(s, "scaffold_note", "account", "备注外部协议")
		}},
		{"plug.errors", "note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderErrorsModule(s, "note", "note", "备注错误码")
		}},
		{"plug.i18n", "note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderI18nModule(s, "note", "note", "备注文案")
		}},
		{"view.iframes", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderListView(s, "scaffold_note", "备注内联视图", "admin")
		}},
		{"view.popups", "scaffold_note.yaml", func(s *contractspec.Schema) ([]byte, error) {
			return contractspec.RenderListView(s, "scaffold_note", "备注弹框", "admin")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			schema, _, err := contractspec.LoadSchemaByType(root, tc.typ)
			if err != nil {
				t.Fatal(err)
			}
			b, err := tc.render(schema)
			if err != nil {
				t.Fatal(err)
			}
			if errs := check.ValidateScaffold(root, tc.typ, b, tc.fileName); len(errs) != 0 {
				t.Fatalf("%s scaffold failed:\n%s", tc.typ, strings.Join(errs, "\n"))
			}
		})
	}
}

func TestScaffoldQueueItem(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "biz.queues")
	if err != nil {
		t.Fatal(err)
	}
	b, err := contractspec.RenderQueueItem(schema, "scaffold_note", "account", "备注队列")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(b), "\n\n", 2)
	if len(parts) != 2 {
		t.Fatalf("queue scaffold must have header and body:\n%s", b)
	}
	body := strings.TrimSpace(parts[1])
	var item map[string]any
	if err := yaml.Unmarshal([]byte(body), &item); err != nil {
		t.Fatal(err)
	}
	if item["id"] != "ScaffoldNote" || item["kind"] != "event" {
		t.Fatalf("unexpected queue item: %#v", item)
	}
	if _, exists := item["ordering"]; exists {
		t.Fatalf("queue scaffold must omit ordering when no sort key is declared: %#v", item["ordering"])
	}
	payload, _ := item["payload"].([]any)
	if len(payload) == 0 {
		t.Fatalf("queue scaffold must declare payload: %#v", item["payload"])
	}
	firstPayload, _ := payload[0].(map[string]any)
	if firstPayload["id"] != "id" {
		t.Fatalf("queue scaffold payload must start with id: %#v", firstPayload)
	}
	consumers, _ := item["consumers"].([]any)
	if len(consumers) != 1 {
		t.Fatalf("queue scaffold must have one example consumer: %#v", item["consumers"])
	}
	consumer, _ := consumers[0].(map[string]any)
	if consumer["service"] != "biz.services.account.services.ScaffoldNote" {
		t.Fatalf("unexpected consumer service: %#v", consumer)
	}

	var sb strings.Builder
	sb.WriteString("id: biz.queues\nsummary: \"x\"\nschema_version: 1\nstability: draft\ndo_not: []\nqueues:\n")
	for i, line := range strings.Split(body, "\n") {
		if i == 0 {
			sb.WriteString("  - " + line + "\n")
			continue
		}
		sb.WriteString("    " + line + "\n")
	}
	if errs := check.ValidateScaffold(root, "biz.queues", []byte(sb.String()), "scaffold_note.yaml"); len(errs) != 0 {
		t.Fatalf("biz.queues scaffold failed:\n%s", strings.Join(errs, "\n"))
	}
}

func TestScaffoldLifecycleIncludesGates(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "biz.lifecycles")
	if err != nil {
		t.Fatal(err)
	}
	b, err := contractspec.RenderLifecycle(schema, "scaffold_note", "account", "备注生命周期")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if gates, ok := doc["gates"].([]any); !ok || len(gates) != 0 {
		t.Fatalf("lifecycle scaffold must declare required gates: %#v", doc["gates"])
	}
}

func TestRenderHTTPRejectsPatch(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "biz.protocols.http")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contractspec.RenderHTTP(schema, "scaffold_note", "account", "备注HTTP", "biz.services.account.services.Get", "scaffold_note", "patch"); err == nil {
		t.Fatal("RenderHTTP must reject the removed patch method")
	}
}

func TestRenderRoutes(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "biz.routes")
	if err != nil {
		t.Fatal(err)
	}
	b, err := contractspec.RenderRoutes(schema, "路由")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "admin:") || !strings.Contains(string(b), "v1:") || !strings.Contains(string(b), "auth: None") {
		t.Fatalf("unexpected routes scaffold:\n%s", b)
	}
	if errs := check.ValidateScaffold(root, "biz.routes", b, "routes.yaml"); len(errs) != 0 {
		t.Fatalf("biz.routes scaffold failed:\n%s", strings.Join(errs, "\n"))
	}
}

func TestRenderInits(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "plug.inits")
	if err != nil {
		t.Fatal(err)
	}
	b, err := contractspec.RenderInits(schema, "启动")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "backend:") || !strings.Contains(string(b), "frontend:") || !strings.Contains(string(b), "admin:") {
		t.Fatalf("unexpected inits scaffold:\n%s", b)
	}
	if errs := check.ValidateScaffold(root, "plug.inits", b, "inits.yaml"); len(errs) != 0 {
		t.Fatalf("plug.inits scaffold failed:\n%s", strings.Join(errs, "\n"))
	}
}

// TestScaffoldGenGraphSmoke 验证 gen-graph 能解析 contract-new 生成的 query / view.flows 骨架。
// 生成字段在无 service 引用时保持空列表，不应导致 graph 失败。
func TestScaffoldGenGraphSmoke(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyContracts(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))

	qs, _, err := contractspec.LoadSchemaByType(root, "data.queries")
	if err != nil {
		t.Fatal(err)
	}
	tableID := addScaffoldTable(t, tmp)
	qb, err := contractspec.RenderQuery(qs, "scaffold", "account", tableID, "备注查询", []string{"id", "status", "created_at", "updated_at", "deleted_at", "code"})
	if err != nil {
		t.Fatal(err)
	}
	qb = []byte(strings.ReplaceAll(string(qb), "TODO", "说明"))
	if err := os.WriteFile(filepath.Join(tmp, "contracts/data/queries/scaffold.yaml"), qb, 0o644); err != nil {
		t.Fatal(err)
	}

	rs, _, err := contractspec.LoadSchemaByType(root, "view.flows")
	if err != nil {
		t.Fatal(err)
	}
	rb, err := contractspec.RenderFlow(rs, "scaffold", "account", "备注规则")
	if err != nil {
		t.Fatal(err)
	}
	rb = []byte(strings.ReplaceAll(string(rb), "TODO", "说明"))
	if err := os.WriteFile(filepath.Join(tmp, "contracts/view/flows/scaffold.yaml"), rb, 0o644); err != nil {
		t.Fatal(err)
	}
	page := `id: view.pages.scaffold
summary: "x"
owner_client: plug.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["page"]
info:
  name: ScaffoldPage
  routes:
    entry: []
    exit: []
    pages: []
    iframes: []
    popups: []
  topics: []
  flows: []
  exports: []
  inits:
    - view.pages.scaffold.actions.load
ui:
  page: _widgets.page.page.variants.default
  header: []
  footer:
    - id: openBtn
      summary: "打开自身"
      kind: action
      widget: _widgets.action.button.variants.secondary
      bind: []
      triggers:
        - { event: click, summary: "打开自身", action: view.pages.scaffold.actions.open, params: [ ] }
    - id: closeBtn
      summary: "关闭自身"
      kind: action
      widget: _widgets.action.button.variants.secondary
      bind: []
      triggers:
        - { event: click, summary: "关闭自身", action: view.pages.scaffold.actions.close, params: [ ] }
  nav: []
  aside: []
  body:
    - id: emptyState
      summary: "页面空态提示"
      kind: feedback
      widget: _widgets.feedback.empty_state.variants.default
sources: {}
actions:
  load:
    summary: "加载"
    params: []
    returns: []
    steps:
      - id: call
        kind: operations
        summary: "调用流程"
        input: []
        output: []
        errors: []
        operation: view.flows.scaffold.operations.example
        goto: $end
  open:
    summary: "打开自身"
    params: []
    returns: []
    steps:
      - id: open
        kind: views
        summary: "打开自身"
        input: []
        output: []
        errors: []
        views: {kind: page_in, target: view.pages.scaffold}
        goto: $end
  close:
    summary: "关闭自身"
    params: []
    returns: []
    steps:
      - id: close
        kind: views
        summary: "关闭自身"
        input: []
        output: []
        errors: []
        views: {kind: page_out, target: view.pages.scaffold}
        goto: $end
`
	if err := os.WriteFile(filepath.Join(tmp, "contracts/view/pages/scaffold.yaml"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	addPageWidgetUsage(t, tmp, []byte(page))

	snap, err := graph.Compute(tmp)
	if err != nil {
		t.Fatalf("gen-graph compute: %v", err)
	}
	if _, err := snap.Write(tmp); err != nil {
		t.Fatalf("gen-graph write: %v", err)
	}

	var qdoc map[string]any
	if b, err := os.ReadFile(filepath.Join(tmp, "contracts/data/queries/scaffold.yaml")); err != nil {
		t.Fatal(err)
	} else if err := yaml.Unmarshal(b, &qdoc); err != nil {
		t.Fatal(err)
	}
	qitems, _ := qdoc["queries"].([]any)
	if len(qitems) != 1 {
		t.Fatalf("query scaffold lost: %v", qdoc)
	}
	qitem, _ := qitems[0].(map[string]any)
	if _, ok := qitem["used_by"]; !ok {
		t.Fatalf("query.used_by missing after graph write: %v", qitem)
	}

	var rdoc map[string]any
	if b, err := os.ReadFile(filepath.Join(tmp, "contracts/view/flows/scaffold.yaml")); err != nil {
		t.Fatal(err)
	} else if err := yaml.Unmarshal(b, &rdoc); err != nil {
		t.Fatal(err)
	}
	ritems, _ := rdoc["rules"].([]any)
	if len(ritems) != 1 {
		t.Fatalf("rule scaffold lost: %v", rdoc)
	}
	ritem, _ := ritems[0].(map[string]any)
	usedBy, _ := ritem["used_by"].([]any)
	if len(usedBy) != 1 || usedBy[0] != "view.flows.scaffold.operations.example.steps.example" {
		t.Fatalf("rule.used_by missing after graph write: %v", ritem)
	}
}

func copyContracts(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// addRegistryItem 在临时仓库的 registry 中向指定模块的列表追加 ID。
// addScaffoldTable 在临时仓库新增一张独立表及实体、storage 登记与 index 条目。
// data.queries 一张表只能属于一个查询集，脚手架必须使用自己的表。
func addScaffoldTable(t *testing.T, root string) string {
	t.Helper()
	table := `id: data.tables.scaffold_note
summary: "脚手架表"
owner_module: plug.registry.modules.account
schema_version: 1
stability: draft
do_not: [ ]
table:
  name: scaffold_note
  extends:
    - data.tables.base
  entities: [ ]
  references: [ ]
  referenced_by: [ ]
  queries: [ ]
columns:
  - { id: code, type: _types.basics.string, nullable: false, comment: "编码" }
constraints: [ ]
indexes: [ ]
`
	entity := `id: data.entities.scaffold_note
summary: "脚手架实体"
owner_module: plug.registry.modules.account
schema_version: 1
stability: draft
do_not: [ ]
model:
  name: ScaffoldNote
  extends:
    - data.entities.base
  tables:
    - data.tables.scaffold_note
  includes: [ ]
  included_by: [ ]
  queries: [ ]
fields:
  - id: Code
    description: "编码"
    export: true
    source: { column: data.tables.scaffold_note.columns.code }
validation: [ ]
`
	for rel, body := range map[string]string{
		"contracts/data/tables/scaffold_note.yaml":   table,
		"contracts/data/entities/scaffold_note.yaml": entity,
	} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	replaceFile := func(rel, old, new string) {
		t.Helper()
		path := filepath.Join(root, rel)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), old) {
			t.Fatalf("%s: fixture anchor %q not found", rel, old)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	replaceFile("contracts/data/storage.yaml",
		`      unit: { table: data.tables.unit, description: "计量单位表", id_generation: auto_increment }`,
		`      unit: { table: data.tables.unit, description: "计量单位表", id_generation: auto_increment }
      scaffold_note: { table: data.tables.scaffold_note, description: "脚手架表", id_generation: auto_increment }`)
	replaceFile("contracts/index.yaml", "  # ---------- biz ----------", `  - { id: data.tables.scaffold_note, path: data/tables/scaffold_note.yaml, summary: "脚手架表", consumers: [ api ], enforcement: generated+tested, stability: draft }
  - { id: data.entities.scaffold_note, path: data/entities/scaffold_note.yaml, summary: "脚手架实体", consumers: [ api ], enforcement: generated+tested, stability: draft }
  # ---------- biz ----------`)
	addRegistryItem(t, root, "account", "tables", "data.tables.scaffold_note")
	addRegistryItem(t, root, "account", "entities", "data.entities.scaffold_note")
	return "data.tables.scaffold_note"
}

func addRegistryItem(t *testing.T, root, module, field, id string) {
	t.Helper()
	path := filepath.Join(root, "contracts/plug/registry.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	rootMap := doc.Content[0]
	find := func(n *yaml.Node, key string) *yaml.Node {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
		return nil
	}
	mod := find(find(rootMap, "clients"), module)
	if mod == nil {
		mod = find(find(rootMap, "modules"), module)
	}
	if mod == nil {
		t.Fatalf("registry owner %s missing", module)
	}
	parts := strings.Split(field, ".")
	container := mod
	for _, part := range parts {
		next := find(container, part)
		if next == nil {
			key := &yaml.Node{Kind: yaml.ScalarNode, Value: part}
			next = &yaml.Node{Kind: yaml.MappingNode}
			container.Content = append(container.Content, key, next)
		}
		container = next
	}
	container.Kind = yaml.SequenceNode
	container.Style = 0
	container.Content = append(container.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: id})
	out, err := yaml.Marshal(&doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestScaffoldCheckRun 验证 contract-new 产物在 service 引用后能通过完整 check.RunWithOptions。
func TestScaffoldCheckRun(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyContracts(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))

	qs, _, err := contractspec.LoadSchemaByType(root, "data.queries")
	if err != nil {
		t.Fatal(err)
	}
	tableID := addScaffoldTable(t, tmp)
	qb, err := contractspec.RenderQuery(qs, "scaffold", "account", tableID, "备注查询", []string{"id", "status", "created_at", "updated_at", "deleted_at", "code"})
	if err != nil {
		t.Fatal(err)
	}
	qb = []byte(strings.ReplaceAll(string(qb), "TODO", "说明"))
	if err := os.WriteFile(filepath.Join(tmp, "contracts/data/queries/scaffold.yaml"), qb, 0o644); err != nil {
		t.Fatal(err)
	}

	rs, _, err := contractspec.LoadSchemaByType(root, "view.flows")
	if err != nil {
		t.Fatal(err)
	}
	rb, err := contractspec.RenderFlow(rs, "scaffold", "account", "备注规则")
	if err != nil {
		t.Fatal(err)
	}
	rb = []byte(strings.ReplaceAll(string(rb), "TODO", "说明"))
	if err := os.WriteFile(filepath.Join(tmp, "contracts/view/flows/scaffold.yaml"), rb, 0o644); err != nil {
		t.Fatal(err)
	}
	page := `id: view.pages.scaffold
summary: "x"
owner_client: plug.registry.clients.admin
schema_version: 1
stability: draft
do_not: ["page"]
info:
  name: ScaffoldPage
  routes:
    entry: []
    exit: []
    pages: []
    iframes: []
    popups: []
  topics: []
  flows: []
  exports: []
  inits:
    - view.pages.scaffold.actions.load
ui:
  page: _widgets.page.page.variants.default
  header: []
  footer:
    - id: openBtn
      summary: "打开自身"
      kind: action
      widget: _widgets.action.button.variants.secondary
      bind: []
      triggers:
        - { event: click, summary: "打开自身", action: view.pages.scaffold.actions.open, params: [ ] }
    - id: closeBtn
      summary: "关闭自身"
      kind: action
      widget: _widgets.action.button.variants.secondary
      bind: []
      triggers:
        - { event: click, summary: "关闭自身", action: view.pages.scaffold.actions.close, params: [ ] }
  nav: []
  aside: []
  body:
    - id: emptyState
      summary: "页面空态提示"
      kind: feedback
      widget: _widgets.feedback.empty_state.variants.default
sources: {}
actions:
  load:
    summary: "加载"
    params: []
    returns: []
    steps:
      - id: call
        kind: operations
        summary: "调用流程"
        input: []
        output: []
        errors: []
        operation: view.flows.scaffold.operations.example
        goto: $end
  open:
    summary: "打开自身"
    params: []
    returns: []
    steps:
      - id: open
        kind: views
        summary: "打开自身"
        input: []
        output: []
        errors: []
        views: {kind: page_in, target: view.pages.scaffold}
        goto: $end
  close:
    summary: "关闭自身"
    params: []
    returns: []
    steps:
      - id: close
        kind: views
        summary: "关闭自身"
        input: []
        output: []
        errors: []
        views: {kind: page_out, target: view.pages.scaffold}
        goto: $end
`
	if err := os.WriteFile(filepath.Join(tmp, "contracts/view/pages/scaffold.yaml"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	addPageWidgetUsage(t, tmp, []byte(page))

	service := `id: biz.services.scaffold
summary: "脚手架服务"
owner_module: plug.registry.modules.account
schema_version: 1
stability: draft
do_not: ["service"]
mount:
  name: Scaffold
schemas:
  GetInput:
    kind: _types.schemas.object
    properties:
      - { id: id, schema: { type: _types.customs.Id }, required: true, description: "主键" }
  GetOutput:
    kind: _types.schemas.object
    properties:
      - { id: value, schema: { type: _types.basics.any }, required: true, description: "结果" }
services:
  - id: Get
    summary: "读取脚手架查询"
    kind: protocol
    params:
      - { id: ctx, type: context.Context, description: "请求上下文", validation: "由框架注入请求上下文，无需业务校验。" }
      - { id: input, type: biz.services.scaffold.schemas.GetInput, description: "服务入参", validation: "必须按 biz.services.scaffold.schemas.GetInput 的字段定义校验全部必填、类型、长度、格式与枚举约束，任何缺失或非法值都拒绝。" }
    returns:
      - { id: value, type: biz.services.scaffold.schemas.GetOutput, value: step.wrap.value, description: "执行结果" }
      - { id: err, type: error, value: "*", description: "错误" }
    steps:
      - id: load
        summary: "调用脚手架查询"
        kind: query
        input:
          - { id: id, value: params.input.id, description: "主键" }
        output:
          - { id: exists, type: _types.basics.boolean, description: "是否存在" }
        errors: []
        rules: [ biz.services.scaffold.rules.example ]
        query: { ref: data.queries.scaffold.queries.ExistsScaffold, tx: none }
        goto: wrap
      - id: wrap
        summary: "包装结果"
        kind: logic
        input:
          - { id: exists, value: step.load.exists, description: "是否存在" }
        output:
          - { id: value, type: biz.services.scaffold.schemas.GetOutput, description: "结果" }
        errors: []
        rules: [ biz.services.scaffold.rules.example ]
        goto: note
      - id: note
        summary: "引用脚手架规则"
        kind: logic
        input: []
        output: []
        errors: []
        rules: [ biz.services.scaffold.rules.example ]
        goto: "$end"
rules:
  - id: example
    summary: "服务端示例规则"
    used_by: []
`
	if err := os.WriteFile(filepath.Join(tmp, "contracts/biz/services/scaffold.yaml"), []byte(service), 0o644); err != nil {
		t.Fatal(err)
	}

	httpContract := `id: biz.protocols.http.scaffold
summary: "脚手架 HTTP 接口"
owner_client: plug.registry.clients.admin
owner_module: plug.registry.modules.account
schema_version: 1
stability: draft
do_not:
  - "只用于脚手架校验；不要暴露写操作"
mount:
  name: Scaffold
  services:
    - biz.services.scaffold.services.Get
  flows: [ ]
paths:
  admin:
    v1:
      scaffold:
        get:
          summary: "读取脚手架查询"
          service: biz.services.scaffold.services.Get
          request:
            headers:
              - { name: Authorization, type: _types.basics.string, description: "Bearer 访问令牌" }
              - { name: Accept, value: application/json, description: "期望响应媒体类型" }
            query:
              - { name: id, type: _types.customs.Id, description: "主键", to: biz.services.scaffold.services.Get.params.input.id }
          response:
            200:
              - headers:
                  - { name: Content-Type, value: application/json, description: "响应体媒体类型" }
                code: 0
                msg: plug.i18n.base.strings.Ok
                data:
                  kind: json
                  type: biz.services.scaffold.schemas.GetOutput
                  from: biz.services.scaffold.services.Get.returns.value
          used_by: []
`
	if err := os.WriteFile(filepath.Join(tmp, "contracts/biz/protocols/http/scaffold.yaml"), []byte(httpContract), 0o644); err != nil {
		t.Fatal(err)
	}
	replaceFile := func(rel, old, new string) {
		t.Helper()
		path := filepath.Join(tmp, rel)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), old) {
			t.Fatalf("%s: fixture anchor %q not found", rel, old)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	replaceFile("contracts/plug/access.yaml", "limits:\n", "limits:\n  - { id: scaffoldLimit, kind: global, count: 100, window_seconds: 60, protocols: [ biz.protocols.http.scaffold.paths.admin.v1.scaffold.get ] }\n")
	replaceFile("contracts/biz/routes.yaml", "  admin:\n    v1:\n", "  admin:\n    v1:\n      scaffold:\n        get: { auth: Bearer }\n")
	replaceFile("contracts/plug/access.yaml", "auths:\n  http:\n", "auths:\n  http:\n    - biz.protocols.http.scaffold.paths.admin.v1.scaffold.get\n")
	replaceFile("contracts/view/routes.yaml", "  pages:\n    - { title: \"字典列表\"", "  pages:\n    - {title: \"脚手架\", id: scaffold, path: /scaffold, page: view.pages.scaffold, deprecated: false}\n    - { title: \"字典列表\"")
	for field, id := range map[string]string{
		"pages": "view.pages.scaffold", "flows": "view.flows.scaffold",
	} {
		addRegistryItem(t, tmp, "admin", field, id)
	}
	addRegistryItem(t, tmp, "admin", "protocols.http", "biz.protocols.http.scaffold")
	addRegistryItem(t, tmp, "account", "protocols.http", "biz.protocols.http.scaffold")
	for field, id := range map[string]string{
		"services": "biz.services.scaffold", "queries": "data.queries.scaffold",
	} {
		addRegistryItem(t, tmp, "account", field, id)
	}

	indexPath := filepath.Join(tmp, "contracts/index.yaml")
	indexBytes, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	indexText := string(indexBytes)
	indexText = strings.Replace(indexText, "\nglobal_notes:", "\n  - { id: data.queries.scaffold, path: data/queries/scaffold.yaml, summary: \"x\", consumers: [tools], enforcement: tested, stability: draft }\n  - { id: view.flows.scaffold, path: view/flows/scaffold.yaml, summary: \"x\", consumers: [tools], enforcement: tested, stability: draft }\n  - { id: view.pages.scaffold, path: view/pages/scaffold.yaml, summary: \"x\", consumers: [web/admin], enforcement: tested, stability: draft }\n  - { id: biz.services.scaffold, path: biz/services/scaffold.yaml, summary: \"x\", consumers: [api], enforcement: tested, stability: draft }\n  - { id: biz.protocols.http.scaffold, path: biz/protocols/http/scaffold.yaml, summary: \"x\", consumers: [api], enforcement: tested, stability: draft }\nglobal_notes:", 1)
	if err := os.WriteFile(indexPath, []byte(indexText), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := graph.Compute(tmp)
	if err != nil {
		t.Fatalf("gen-graph compute: %v", err)
	}
	if _, err := snap.Write(tmp); err != nil {
		t.Fatalf("gen-graph write: %v", err)
	}

	i18nPath := filepath.Join(tmp, "contracts/plug/i18n/_base.yaml")
	i18nBytes, err := os.ReadFile(i18nPath)
	if err != nil {
		t.Fatal(err)
	}
	i18nText := strings.Replace(string(i18nBytes), "      - { id: biz.protocols.http.unit, count: 3 }", "      - { id: biz.protocols.http.scaffold, count: 1 }\n      - { id: biz.protocols.http.unit, count: 3 }", 1)
	if !strings.Contains(i18nText, "biz.protocols.http.scaffold") {
		t.Fatalf("i18n scaffold usage injection failed:\n%s", i18nText)
	}
	if err := os.WriteFile(i18nPath, []byte(i18nText), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err = graph.Compute(tmp)
	if err != nil {
		t.Fatalf("gen-graph compute: %v", err)
	}
	if _, err := snap.Write(tmp); err != nil {
		t.Fatalf("gen-graph write: %v", err)
	}

	var unexpected []string
	for _, err := range check.RunWithOptions(tmp, check.Options{AllowMissingRuleTests: true, SkipCodeLayout: true}) {
		if strings.Contains(err, "routes.entry: 0 items < min_items 1") || strings.Contains(err, "routes.exit: 0 items < min_items 1") || strings.Contains(err, "must be listed in info.routes.exit") || strings.Contains(err, "must be listed in info.routes.nav") {
			continue
		}
		unexpected = append(unexpected, err)
	}
	if len(unexpected) != 0 {
		t.Fatalf("check.RunWithOptions failed:\n%s", strings.Join(unexpected, "\n"))
	}
}

// TestTypeVocabularyCrossFileCheckRun 验证完整 check.RunWithOptions 下两个文件引用同一缺失类型都会报错，不跨文件去重。
func TestTypeVocabularyCrossFileCheckRun(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyContracts(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	dir := filepath.Join(tmp, "contracts/plug")
	for _, name := range []string{"zz_probe_a.yaml", "zz_probe_b.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("probe:\n  type: string\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	errs := check.RunWithOptions(tmp, check.Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	var hits []string
	for _, e := range errs {
		if strings.Contains(e, "[schema.type-vocabulary]") && strings.Contains(e, "zz_probe_") {
			hits = append(hits, e)
		}
	}
	if len(hits) != 2 {
		t.Fatalf("want 2 cross-file vocabulary errors, got %d:\n%s", len(hits), strings.Join(errs, "\n"))
	}
}

// TestViewPageScaffoldCheck 端到端验证 view.pages 骨架 + index 登记能通过完整 checker。
func TestViewPageScaffoldCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyContracts(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))

	schema, _, err := contractspec.LoadSchemaByType(root, "view.pages")
	if err != nil {
		t.Fatal(err)
	}
	page, err := contractspec.RenderPagePreset(schema, "empty", "smoke_page", "临时页面", "admin")
	if err != nil {
		t.Fatal(err)
	}
	page = []byte(strings.ReplaceAll(string(page), "TODO", "说明"))
	pagePath := filepath.Join(tmp, "contracts/view/pages/smoke_page.yaml")
	if err := os.WriteFile(pagePath, page, 0o644); err != nil {
		t.Fatal(err)
	}
	addPageWidgetUsage(t, tmp, page)
	addRegistryItem(t, tmp, "admin", "pages", "view.pages.smoke_page")

	indexPath := filepath.Join(tmp, "contracts/index.yaml")
	indexBytes, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	entry := "  - { id: view.pages.smoke_page, path: view/pages/smoke_page.yaml, summary: \"临时页面\", consumers: [web/admin], enforcement: review-only, stability: draft }\n"
	indexText := strings.Replace(string(indexBytes), "\n  # ---------- plug ----------", "\n"+entry+"\n  # ---------- plug ----------", 1)
	if err := os.WriteFile(indexPath, []byte(indexText), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := graph.Compute(tmp)
	if err != nil {
		t.Fatalf("gen-graph compute: %v", err)
	}
	if _, err := snap.Write(tmp); err != nil {
		t.Fatalf("gen-graph write: %v", err)
	}

	var unexpected []string
	for _, err := range check.RunWithOptions(tmp, check.Options{AllowMissingRuleTests: true, SkipCodeLayout: true}) {
		if strings.Contains(err, "[page-container]") ||
			strings.Contains(err, "routes.entry: 0 items < min_items 1") || strings.Contains(err, "routes.exit: 0 items < min_items 1") ||
			strings.Contains(err, "must be listed in info.routes.exit") || strings.Contains(err, "must be listed in info.routes.nav") {
			continue
		}
		unexpected = append(unexpected, err)
	}
	if len(unexpected) != 0 {
		t.Fatalf("view.pages scaffold check failed:\n%s", strings.Join(unexpected, "\n"))
	}
}

// TestViewPageNonEmptyScaffoldsCheck 端到端验证非 empty 页面骨架的结构约束；
// TODO biz/operation 的跨引用解析留给人工替换，因此只过滤未知引用错误。
func TestViewPageNonEmptyScaffoldsCheck(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyContracts(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))

	schema, _, err := contractspec.LoadSchemaByType(root, "view.pages")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ preset, name string }{
		{"list", "probe_list"},
		{"detail", "probe_detail"},
		{"form", "probe_form"},
		{"dashboard", "probe_dashboard"},
		{"activity", "probe_activity"},
		{"auth", "probe_auth"},
		{"dialog", "probe_dialog"},
	}
	entries := ""
	for _, tc := range cases {
		b, err := contractspec.RenderPagePreset(schema, tc.preset, tc.name, "临时页面", "admin")
		if err != nil {
			t.Fatalf("%s: %v", tc.preset, err)
		}
		var scaffold map[string]any
		if err := yaml.Unmarshal(b, &scaffold); err != nil {
			t.Fatalf("%s: %v", tc.preset, err)
		}
		info, _ := scaffold["info"].(map[string]any)
		if info["name"] != contractspec.Pascal(tc.name)+"Page" || scaffold["summary"] != "临时页面" {
			t.Fatalf("%s: info = %#v summary = %#v", tc.preset, info, scaffold["summary"])
		}
		if _, ok := info["summary"]; ok {
			t.Fatalf("%s: info.summary must not be emitted", tc.preset)
		}
		b = []byte(strings.ReplaceAll(string(b), "TODO", "说明"))
		path := filepath.Join(tmp, "contracts/view/pages", tc.name+".yaml")
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		addPageWidgetUsage(t, tmp, b)
		id := schema.Targets.FileID(tc.name + ".yaml")
		addRegistryItem(t, tmp, "admin", "pages", id)
		entries += fmt.Sprintf("  - { id: %s, path: view/pages/%s.yaml, summary: \"临时页面\", consumers: [web/admin], enforcement: review-only, stability: draft }\n", id, tc.name)
	}

	indexPath := filepath.Join(tmp, "contracts/index.yaml")
	indexBytes, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	indexText := strings.Replace(string(indexBytes), "\n  # ---------- plug ----------", "\n"+entries+"\n  # ---------- plug ----------", 1)
	if err := os.WriteFile(indexPath, []byte(indexText), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := graph.Compute(tmp)
	if err != nil {
		t.Fatalf("gen-graph compute: %v", err)
	}
	if _, err := snap.Write(tmp); err != nil {
		t.Fatalf("gen-graph write: %v", err)
	}
	var unexpected []string
	for _, err := range check.RunWithOptions(tmp, check.Options{AllowMissingRuleTests: true, SkipCodeLayout: true}) {
		// 骨架故意保留 TODO biz/operation 占位；跨引用解析留给人工替换。
		if strings.Contains(err, "unknown biz") || strings.Contains(err, "unknown operation") || strings.Contains(err, "unknown flow operation") || strings.Contains(err, "unknown route view.routes.client_admin.todo") || strings.Contains(err, "is not a registered route") || strings.Contains(err, "has no http operation") || strings.Contains(err, "route page must be mounted") || strings.Contains(err, "non-route page must be opened") ||
			strings.Contains(err, "routes.entry: 0 items < min_items 1") || strings.Contains(err, "routes.exit: 0 items < min_items 1") ||
			strings.Contains(err, "must be listed in info.routes.exit") || strings.Contains(err, "must be listed in info.routes.nav") ||
			strings.Contains(err, "is not returned by biz.services.todo") || strings.Contains(err, "is not returned by") ||
			strings.Contains(err, "is not consumed by any call step") ||
			strings.Contains(err, "is not consumed by any ui.fields[].bind.read") {
			continue
		}
		unexpected = append(unexpected, err)
	}
	if len(unexpected) != 0 {
		t.Fatalf("non-empty view.pages scaffolds failed structural check:\n%s", strings.Join(unexpected, "\n"))
	}
}

func TestScaffoldScriptUsesPresetFlag(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(root, "scripts/contract/scaffold.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(script), "-layout") {
		t.Fatalf("scaffold.sh must not pass the removed -layout flag")
	}
	if !strings.Contains(string(script), `-preset "$preset"`) {
		t.Fatalf("scaffold.sh must pass -preset to contract_new")
	}
	if !strings.Contains(string(script), `preset="${preset:-empty}"`) {
		t.Fatalf("scaffold.sh must default preset to empty")
	}
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(makefile), `layout="$(layout)"`) {
		t.Fatalf("Makefile must not forward the removed layout variable")
	}
	if !strings.Contains(string(makefile), `preset="$(preset)"`) {
		t.Fatalf("Makefile must forward preset to scaffold.sh")
	}
}

// TestGenGraphWritesLifecycleAndCheckerAccepts 验证枚举 lifecycles 的
// gen-graph 写回能被 checker 重新读取并接受，防止生产端和校验端同时读错旧键。
func TestGenGraphWritesLifecycleAndCheckerAccepts(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	copyContracts(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))

	enumPath := filepath.Join(tmp, "contracts/data/enums/account.yaml")
	data, err := os.ReadFile(enumPath)
	if err != nil {
		t.Fatal(err)
	}
	stale := "    lifecycles:\n      - biz.lifecycles.account"
	staleContact := "    lifecycles:\n      - biz.lifecycles.auth_contact"
	stalePwd := "    lifecycles:\n      - biz.lifecycles.auth_pwd"
	updated := string(data)
	for _, anchor := range []string{stale, staleContact, stalePwd} {
		if !strings.Contains(updated, anchor) {
			t.Fatalf("fixture anchor %q not found", anchor)
		}
		updated = strings.Replace(updated, anchor, "    lifecycles: []", 1)
	}
	if err := os.WriteFile(enumPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	attachmentEnumPath := filepath.Join(tmp, "contracts/data/enums/common.yaml")
	attachmentData, err := os.ReadFile(attachmentEnumPath)
	if err != nil {
		t.Fatal(err)
	}
	staleAttachment := "    lifecycles:\n      - biz.lifecycles.attachment"
	if !strings.Contains(string(attachmentData), staleAttachment) {
		t.Fatalf("fixture anchor %q not found", staleAttachment)
	}
	if err := os.WriteFile(attachmentEnumPath, []byte(strings.Replace(string(attachmentData), staleAttachment, "    lifecycles: []", 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := graph.Compute(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if err := snap.AddEnums(tmp); err != nil {
		t.Fatal(err)
	}
	if _, err := snap.Write(tmp); err != nil {
		t.Fatal(err)
	}

	data, err = os.ReadFile(enumPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"    lifecycles:\n      - biz.lifecycles.account",
		"    lifecycles:\n      - biz.lifecycles.auth_contact",
		"    lifecycles:\n      - biz.lifecycles.auth_pwd",
	} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("account enum lifecycle ref %q was not written back:\n%s", want, data)
		}
	}
	attachmentData, err = os.ReadFile(attachmentEnumPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(attachmentData), "    lifecycles:\n      - biz.lifecycles.attachment") {
		t.Fatalf("attachment enum lifecycle ref was not written back:\n%s", attachmentData)
	}
	if _, _, err := check.EnumRefs(tmp); err != nil {
		t.Fatalf("checker rejected generated lifecycle refs: %v", err)
	}
	drift, err := snap.Check(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("generated fields still drift after write:\n%s", strings.Join(drift, "\n"))
	}

	// 删除已生成的 lifecycles 后 Check 必须报 drift。
	data, err = os.ReadFile(enumPath)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("    lifecycles:\n      - biz.lifecycles.account\n"), nil, 1)
	if err := os.WriteFile(enumPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err = snap.Check(tmp)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(drift, "\n")
	if !strings.Contains(joined, "lifecycles") {
		t.Fatalf("missing generated fields not reported:\n%s", joined)
	}
}
