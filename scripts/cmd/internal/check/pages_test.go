package check

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestCheckFeaturePages(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "cap.services")
	copyMeta(t, root, "cap.lifecycles")
	copyMeta(t, root, "feature.pages")
	copyMeta(t, root, "feature.routes")
	widgets, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", string(widgets))
	stylesDoc, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", string(stylesDoc))
	writeCapFile(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
states:
  values: [active, deleted]
  initial: active
  final: [deleted]
create:
  requires: [ ]
  implemented_by: [cap.services.x.services.create.steps.step]
destroy:
  requires: [ ]
  implemented_by: [cap.services.x.services.delete.steps.step]
transitions:
  - { name: activate, description: "a", from: [active], to: deleted, requires: [ ], implemented_by: [cap.services.x.services.create.steps.step] }
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: create
    params:
      - { id: ctx, type: context.Context }
      - { id: status, type: _types.basics.string }
      - { id: count, type: _types.basics.integer.32 }
      - { id: bucket, type: _types.basics.string }
  - id: delete
`)
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: []
app: x
layout: { default: default, auth: blank }
routes:
  - { id: x, path: /x, name: x, page: feature.pages.x, layout: default }
`)
	writeCapFile(t, root, "contracts/index.yaml", `schema_version: 1
entries:
  - { id: feature.routes, path: features/routes.yaml }
`)
	writeCapFile(t, root, "contracts/platform/security/permissions.yaml", `id: platform.security.permissions
summary: "x"
schema_version: 1
stability: draft
do_not: []
naming: { pattern: "<resource>_<action>", actions: [ read, write, delete, manage ] }
permissions:
  - { id: account_read, resource: account, action: read, description: "查看账号" }
`)
	valid := `id: feature.pages.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
page:
  name: x
  presentation: route
  refs:
    inbound: []
    outbound: []
  view_states:
    states:
      loading: {}
      empty: {}
      error: {}
      forbidden: {}
ui:
  header: []
  footer:
    - { id: delete_btn, widget: button, variant: danger, props: { label: "删除" }, triggers: [ { on: click, action: delete } ] }
    - { id: pager, widget: pagination, props: { source: detail, limit_default: 20, limit_max: 100 } }
  nav: []
  aside: []
  body:
    - { id: detail_fields, widget: detail, props: { source: detail, fields: [ status ] } }
    - { id: status_chart, widget: chart, variant: default, props: { source: detail, x: bucket, series: [ count ] } }
    - { id: loading_skeleton, widget: skeleton, states: [ loading ] }
    - { id: empty_state, widget: empty_state, states: [ empty ] }
    - { id: error_panel, widget: alert, variant: error, states: [ error ] }
    - { id: forbidden_panel, widget: alert, variant: forbidden, states: [ forbidden ] }

sources:
  data:
    detail:
      capability: cap.services.x.services.create
      operation: cap.protocols.http.x.paths./x.get
      params:
        status: { from: query.status, enum: cap.lifecycles.x.states.values }
        count: { from: query.count, type: _types.basics.integer.32 }
        bucket: { from: query.bucket, type: _types.basics.string }
  fields:
    - id: status
      widget: string
      minLength: 1
      maxLength: 10
      bind:
        read: [ { source: detail, field: status } ]
        mode: read
        to: [ { widget: detail_fields, prop: fields } ]
    - id: count
      render: text
      bind:
        read: [ { source: detail, field: count } ]
        mode: read
        to: [ { widget: status_chart, prop: series } ]
    - id: bucket
      render: text
      bind:
        read: [ { source: detail, field: bucket } ]
        mode: read
        to: [ { widget: status_chart, prop: x } ]
actions:
  delete:
    summary: "删除"
    operation: feature.flows.x.operations.delete
    permission: platform.security.permissions.permissions.account_read
    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }
    steps:
      - id: call
        kind: backend
        summary: "调用删除接口"
        capability: cap.services.x.services.delete
        operation: cap.protocols.http.x.paths./x.delete
        output: [ ]
        errors: [ ]
        goto: $end
`
	check := func(body string) string {
		writeCapFile(t, root, "contracts/features/pages/x.yaml", body)
		c := &Checker{root: root, httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.paths./x.get": {
				Path: "/x", Method: "get", Service: "cap.services.x.services.create",
				Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
			},
			"cap.protocols.http.x.paths./x.delete": {
				Path: "/x", Method: "delete", Service: "cap.services.x.services.delete",
				Statuses: map[int]bool{204: true}, UsedBy: []string{"feature.pages.x"},
			},
		}, entities: map[string]*entityInfo{
			"data.entities.x": {Fields: []entityFieldInfo{
				{JSONName: "status", Sensitivity: "public"},
				{JSONName: "count", Sensitivity: "public"},
				{JSONName: "bucket", Sensitivity: "public"},
			}},
		}, methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.create": {"x": {typ: "data.entities.x"}},
		}}
		c.checkFeaturePages()
		return strings.Join(c.errs, "\n")
	}
	if got := check(valid); got != "" {
		t.Fatalf("valid page reported: %s", got)
	}
	cases := []struct {
		name string
		body string
		want string
		rule string
	}{
		{"unknown transition", strings.Replace(valid, "cap.lifecycles.x.destroy", "cap.lifecycles.x.missing", 1), "unknown lifecycle action", "page-refs"},
		{"unknown state", strings.Replace(valid, "state_not: [deleted]", "state_not: [missing]", 1), "unknown state missing", "page-refs"},
		{"unknown capability", strings.Replace(valid, "capability: cap.services.x.services.create", "capability: cap.services.x.services.missing", 1), "unknown capability", "page-refs"},
		{"unknown permission", strings.Replace(valid, "platform.security.permissions.permissions.account_read", "platform.security.permissions.permissions.missing", 1), "unknown permission", "page-refs"},
		{"unknown enum reference", strings.Replace(valid, "enum: cap.lifecycles.x.states.values", "enum: garbage", 1), "must be a data.enums.* or cap.lifecycles.* reference", "page-refs"},
		{"missing forbidden state", strings.Replace(valid, "      forbidden: {}\n", "", 1), "page.view_states.states missing forbidden", "page-structure"},
		{"page mismatch", strings.Replace(valid, "  name: x", "  name: y", 1), `page.name "y" must be "x"`, "page-structure"},
		{"id mismatch", strings.Replace(valid, "id: feature.pages.x", "id: feature.pages.y", 1), `id "feature.pages.y" must be "feature.pages.x"`, "page-structure"},
		{"top-level order", strings.Replace(valid, "id: feature.pages.x\nsummary: \"x\"", "summary: \"x\"\nid: feature.pages.x", 1), "must come before", "schema.field-order"},
		{"limits", strings.Replace(strings.Replace(valid, "limit_default: 20", "limit_default: 200", 1), "minLength: 1", "minLength: 20", 1), "must be <=", "page-limits"},
		{"unbound action", strings.Replace(valid, "    - { id: delete_btn, widget: button, variant: danger, props: { label: \"删除\" }, triggers: [ { on: click, action: delete } ] }\n", "", 1), "action delete must be bound", "page-widget-binding"},
		{"unplaced field", strings.Replace(valid, "props: { source: detail, fields: [ status ] }", "props: { source: detail, fields: [ count ] }", 1), "field status is not placed", "page-widget-shape"},
		{"chart missing series", strings.Replace(valid, ", series: [ count ]", "", 1), "requires at least one series", "page-widget-shape"},
		{"chart x reused as series", strings.Replace(valid, "series: [ count ]", "series: [ bucket ]", 1), "must not also be a series", "page-widget-shape"},
		{"unbound state", strings.Replace(valid, "states: [ loading ]", "states: [ ]", 1), "view_state loading is not bound", "page-widget-binding"},
		{"span removed", strings.Replace(valid, "{ id: delete_btn, widget: button", "{ id: delete_btn, widget: button, span: half", 1), `unknown field "span"`, "schema.unknown-field"},
		{"duplicate widget id", strings.Replace(valid, "id: status_chart", "id: detail_fields", 1), "duplicate widget id", "page-structure"},
		{"container as widget", strings.Replace(valid, "widget: skeleton", "widget: page", 1), "is a presentation container", "page-renderer"},
		{"legacy layout field", strings.Replace(valid, "  refs:\n", "  layout: list\n  refs:\n", 1), `unknown field "layout"`, "schema.unknown-field"},
		{"legacy ui.sources", strings.Replace(valid, "ui:\n", "ui:\n  sources: { }\n", 1), `unknown field "sources"`, "schema.unknown-field"},
		{"legacy ui.widgets", strings.Replace(valid, "  body:\n", "  widgets: [ ]\n  body:\n", 1), `unknown field "widgets"`, "schema.unknown-field"},
		{"legacy regions", strings.Replace(valid, "actions:\n", "regions:\n  body: [ ]\nactions:\n", 1), `unknown field "regions"`, "schema.unknown-field"},
		{"unknown slot", strings.Replace(valid, "  body:\n", "  sidebar: [ ]\n  body:\n", 1), `unknown field "sidebar"`, "schema.unknown-field"},
		{"action operation missing", strings.Replace(valid, "    operation: feature.flows.x.operations.delete\n", "", 1), "does not declare operation", "page-action-flow"},
		{"bad refresh source", strings.Replace(valid, "        goto: $end\n", "        goto: refresh\n      - { id: refresh, kind: refresh, summary: \"刷新\", sources: [ missing ], goto: $end }\n", 1), "unknown source missing", "page-action-effects"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := check(tc.body)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got %q", tc.want, got)
			}
			if !strings.Contains(got, "["+tc.rule+"]") {
				t.Fatalf("want rule [%s], got %q", tc.rule, got)
			}
		})
	}

	t.Run("unknown widget is rejected", func(t *testing.T) {
		got := check(strings.Replace(valid, "widget: skeleton", "widget: unknown_skeleton", 1))
		if !strings.Contains(got, "[page-widget-registry]") || !strings.Contains(got, "unknown_skeleton is not registered") {
			t.Fatalf("unknown widget must be a registry error: %s", got)
		}
	})

	t.Run("undeclared props are rejected", func(t *testing.T) {
		got := check(strings.Replace(valid, "props: { source: detail, fields: [ status ] }", "props: { source: detail, fields: [ status ], arbitrary: { nested: true } }", 1))
		if !strings.Contains(got, "[page-widget-props]") || !strings.Contains(got, "arbitrary is not declared") {
			t.Fatalf("undeclared prop must be a contract error: %s", got)
		}
	})

	t.Run("unknown presentation is rejected", func(t *testing.T) {
		got := check(strings.Replace(valid, "presentation: route", "presentation: missing", 1))
		if !strings.Contains(got, "[schema.enum]") || !strings.Contains(got, "presentation") {
			t.Fatalf("unknown presentation must be a contract error: %s", got)
		}
	})

	t.Run("undeclared trigger is rejected", func(t *testing.T) {
		got := check(strings.Replace(valid, "props: { source: detail, fields: [ status ] }", "props: { source: detail, fields: [ status ] }, triggers: [ { on: click, action: delete } ]", 1))
		if !strings.Contains(got, "[page-widget-binding]") || !strings.Contains(got, "trigger click is not declared") {
			t.Fatalf("undeclared trigger must be a contract error: %s", got)
		}
	})

	t.Run("disabled view_state skips widget binding", func(t *testing.T) {
		body := strings.Replace(valid, "    - { id: empty_state, widget: empty_state, states: [ empty ] }\n", "    - { id: empty_state, widget: empty_state }\n", 1)
		body = strings.Replace(body, "    empty: {}\n", "    empty: { enabled: false }\n", 1)
		if got := check(body); got != "" {
			t.Fatalf("disabled view_state reported: %s", got)
		}
		enabled := strings.Replace(body, "    empty: { enabled: false }\n", "    empty: {}\n", 1)
		got := check(enabled)
		if !strings.Contains(got, "enabled view_state empty is not bound") {
			t.Fatalf("enabled unbound view_state not reported: %s", got)
		}
	})

	t.Run("widget style overrides are rejected", func(t *testing.T) {
		got := check(strings.Replace(valid, "props: { source: detail, fields: [ status ] }", "props: { source: detail, fields: [ status ] }, style: { nonsense: \"x\" }", 1))
		if !strings.Contains(got, "[schema.unknown-field]") || !strings.Contains(got, `unknown field "style"`) {
			t.Fatalf("widget style override must be a contract error: %s", got)
		}
	})

	t.Run("page style overrides are rejected", func(t *testing.T) {
		got := check(strings.Replace(valid, "  refs:\n", "  style: { nonsense: \"x\" }\n  refs:\n", 1))
		if !strings.Contains(got, "[schema.unknown-field]") || !strings.Contains(got, `unknown field "style"`) {
			t.Fatalf("page style override must be a contract error: %s", got)
		}
	})

	t.Run("limits must be positive", func(t *testing.T) {
		metaPath := filepath.Join(root, "contracts/_meta/feature.pages.yaml")
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(metaPath, []byte(strings.Replace(string(raw), "max_widget_depth: 32", "max_widget_depth: 0", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := check(valid); !strings.Contains(got, "[schema.required]") || !strings.Contains(got, "max_widget_depth") {
			t.Fatalf("zero max_widget_depth must fail: %s", got)
		}
	})

	t.Run("limits must be declared", func(t *testing.T) {
		metaPath := filepath.Join(root, "contracts/_meta/feature.pages.yaml")
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.Replace(strings.Replace(string(raw), "max_widget_depth: 0", "max_widget_depth: 32", 1), "limits:\n  max_widget_depth: 32\n\n", "", 1)
		if err := os.WriteFile(metaPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := check(valid); !strings.Contains(got, "[schema.required]") || !strings.Contains(got, "max_widget_depth") {
			t.Fatalf("missing max_widget_depth must fail: %s", got)
		}
	})
}

func TestPageTypeCompatibleIntegerWidth(t *testing.T) {
	c := &Checker{
		pageTypeFamilies: map[string]string{"page_limit": "integer", "id": "integer"},
		valueTypes: ValueTypes{CustomTypes: map[string]contractspec.CustomValueType{
			"id":         {Type: "_types.basics.integer.64"},
			"page_limit": {Type: "_types.basics.integer.32"},
		}},
	}
	if c.pageTypeCompatible("_types.basics.integer.32", "_types.customs.id") {
		t.Fatal("integer.32 must not bind to id (integer.64)")
	}
	if !c.pageTypeCompatible("_types.basics.integer.64", "_types.customs.id") {
		t.Fatal("integer.64 must bind to id")
	}
	if !c.pageTypeCompatible("_types.customs.page_limit", "_types.basics.integer.32") {
		t.Fatal("page_limit (integer.32) must bind to integer.32")
	}
	if c.pageTypeCompatible("_types.customs.page_limit", "_types.customs.id") {
		t.Fatal("page_limit (integer.32) must not bind to id (integer.64)")
	}
}

func TestPageProtocolRules(t *testing.T) {
	c := &Checker{httpOps: map[string]httpOpInfo{
		"cap.protocols.http.x.get": {
			Path: "/x", Method: "get", Service: "cap.services.x.services.get",
			Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
		},
	}}
	pi := &pageInfo{ID: "feature.pages.x", Sources: map[string]pageSourceInfo{}, Actions: map[string]pageActionInfo{}}
	c.checkPageProtocol("pages/x.yaml", pi)
	mustContainRule(t, c.errs, "page-protocol")
}

func pageWithTabs(tabs ...pageTabInfo) *pageInfo {
	return &pageInfo{
		Widgets:     map[string]pageWidgetInfo{"tabs": {ID: "tabs", Widget: "tabs", Tabs: tabs}},
		WidgetOrder: []string{"tabs"},
	}
}

func pageWithCommands(commands ...pageCommandInfo) *pageInfo {
	return &pageInfo{
		Widgets:     map[string]pageWidgetInfo{"commands": {ID: "commands", Widget: "command_palette", Commands: commands}},
		WidgetOrder: []string{"commands"},
		Actions:     map[string]pageActionInfo{"refresh": {}},
	}
}

func TestCheckPageCommands(t *testing.T) {
	c := &Checker{}
	c.checkPageCommands("contracts/features/pages/x.yaml", pageWithCommands(
		pageCommandInfo{Value: "refresh"},
		pageCommandInfo{Value: "missing"},
	))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-commands]") || !strings.Contains(errs, "missing") {
		t.Fatalf("missing command not reported:\n%s", errs)
	}
}

func TestCheckPageTabs(t *testing.T) {
	c := &Checker{}
	c.checkPageTabs("contracts/features/pages/x.yaml", pageWithTabs(
		pageTabInfo{Value: "overview"},
		pageTabInfo{Value: "overview"},
	))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-tabs]") || !strings.Contains(errs, "overview") {
		t.Fatalf("duplicate tab not reported:\n%s", errs)
	}
}

func TestCheckPageCommandsDuplicate(t *testing.T) {
	c := &Checker{}
	c.checkPageCommands("contracts/features/pages/x.yaml", pageWithCommands(
		pageCommandInfo{Value: "refresh"},
		pageCommandInfo{Value: "refresh"},
	))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-commands]") || !strings.Contains(errs, "duplicate") {
		t.Fatalf("duplicate command not reported:\n%s", errs)
	}
}

func TestCheckPageTabsLabel(t *testing.T) {
	c := &Checker{}
	c.checkPageTabs("contracts/features/pages/x.yaml", pageWithTabs(
		pageTabInfo{Value: "overview", Label: "概览"},
		pageTabInfo{Value: "security"},
	))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-tabs]") || !strings.Contains(errs, "label") {
		t.Fatalf("empty tab label not reported:\n%s", errs)
	}
}

func TestCheckPageCommandsLabel(t *testing.T) {
	c := &Checker{}
	c.checkPageCommands("contracts/features/pages/x.yaml", pageWithCommands(
		pageCommandInfo{Value: "refresh"},
	))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-commands]") || !strings.Contains(errs, "label") {
		t.Fatalf("empty command label not reported:\n%s", errs)
	}
}

func TestCheckPageTabsDuplicateLabel(t *testing.T) {
	c := &Checker{}
	c.checkPageTabs("contracts/features/pages/x.yaml", pageWithTabs(
		pageTabInfo{Value: "overview", Label: "概览"},
		pageTabInfo{Value: "security", Label: "概览"},
	))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-tabs]") || !strings.Contains(errs, "duplicate tab label") {
		t.Fatalf("duplicate tab label not reported:\n%s", errs)
	}
}

func pageWithMenu(items ...pageTabInfo) *pageInfo {
	return &pageInfo{
		Widgets:     map[string]pageWidgetInfo{"menu": {ID: "menu", Widget: "menu", Items: items, Props: map[string]any{}}},
		WidgetOrder: []string{"menu"},
		Actions:     map[string]pageActionInfo{"refresh": {}},
	}
}

func TestCheckPageMenuSelected(t *testing.T) {
	pi := pageWithMenu(pageTabInfo{Value: "account", Label: "账号"})
	pi.Widgets["menu"].Props["selected"] = "missing"
	c := &Checker{}
	c.checkPageMenu("contracts/features/pages/x.yaml", pi)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-menu]") || !strings.Contains(errs, "selected") {
		t.Fatalf("missing menu selection not reported:\n%s", errs)
	}
}

func TestCheckPageMenuChildrenDuplicate(t *testing.T) {
	c := &Checker{}
	c.checkPageMenu("contracts/features/pages/x.yaml", pageWithMenu(pageTabInfo{
		Value: "account", Label: "账号",
		Children: []pageTabInfo{
			{Value: "detail", Label: "详情"},
			{Value: "detail", Label: "详情"},
		},
	}))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-menu]") || !strings.Contains(errs, "duplicate menu value") {
		t.Fatalf("duplicate child menu not reported:\n%s", errs)
	}
}

func TestCheckPageMenuDropdownAction(t *testing.T) {
	pi := &pageInfo{
		Widgets: map[string]pageWidgetInfo{
			"menu": {ID: "menu", Widget: "dropdown_menu", Items: []pageTabInfo{{Value: "missing", Label: "缺失"}}},
		},
		WidgetOrder: []string{"menu"},
		Actions:     map[string]pageActionInfo{"refresh": {}},
	}
	c := &Checker{}
	c.checkPageMenu("contracts/features/pages/x.yaml", pi)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-menu]") || !strings.Contains(errs, "not declared in page actions") {
		t.Fatalf("missing dropdown action not reported:\n%s", errs)
	}
}

func pageWithSteps(steps ...pageTabInfo) *pageInfo {
	return &pageInfo{
		Widgets:     map[string]pageWidgetInfo{"steps": {ID: "steps", Widget: "steps", Steps: steps}},
		WidgetOrder: []string{"steps"},
	}
}

func TestCheckPageSteps(t *testing.T) {
	c := &Checker{}
	c.checkPageSteps("contracts/features/pages/x.yaml", pageWithSteps(
		pageTabInfo{Value: "account", Label: "账号"},
		pageTabInfo{Value: "account", Label: "账号"},
	))
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-steps]") || !strings.Contains(errs, "duplicate step value") {
		t.Fatalf("duplicate step not reported:\n%s", errs)
	}
}

func TestCheckPageStepsCurrent(t *testing.T) {
	pi := pageWithSteps(pageTabInfo{Value: "account", Label: "账号"})
	pi.Widgets["steps"] = pageWidgetInfo{ID: "steps", Widget: "steps", Steps: pi.Widgets["steps"].Steps, Current: "security"}
	c := &Checker{}
	c.checkPageSteps("contracts/features/pages/x.yaml", pi)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-steps]") || !strings.Contains(errs, "current step") {
		t.Fatalf("unknown current step not reported:\n%s", errs)
	}
}

func TestPageRendererCoverageRejectsUnsupportedGeneratedWidget(t *testing.T) {
	root := t.TempDir()
	pageDir := filepath.Join(root, "apps/web/admin/src/pages")
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pageDir, "Foo.vue"), []byte("<template />"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	pi := &pageInfo{
		Widgets:     map[string]pageWidgetInfo{"x": {ID: "x", Widget: "unknown_widget"}},
		WidgetOrder: []string{"x"},
	}
	c.checkPageRendererCoverage("x.yaml", pi)
	if len(c.errs) == 0 || !strings.Contains(strings.Join(c.errs, "\n"), "[page-renderer]") {
		t.Fatalf("unsupported generated page widget not reported: %v", c.errs)
	}
}

func TestPageOperationBidirectional(t *testing.T) {
	c := &Checker{httpOps: map[string]httpOpInfo{
		"cap.protocols.http.x.paths./x.get": {
			Path: "/x", Method: "get", Service: "cap.services.x.services.get",
			Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
		},
	}}
	c.checkPageOperation("pages/x.yaml", "sources.items", "cap.protocols.http.x.paths./x.get", "cap.services.x.services.other", "feature.pages.x")
	c.checkPageOperation("pages/x.yaml", "sources.items", "cap.protocols.http.x.paths./x.get", "cap.services.x.services.get", "feature.pages.other")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "not cap.services.x.services.other") || !strings.Contains(got, "does not declare used_by") {
		t.Fatalf("page operation binding must reject both directions: %v", c.errs)
	}
}

func TestPageActionStepsRejectsBackwardGoto(t *testing.T) {
	doc := map[string]any{
		"actions": map[string]any{
			"go": map[string]any{
				"steps": []any{
					map[string]any{"id": "first", "kind": "frontend", "summary": "first", "goto": "second"},
					map[string]any{"id": "second", "kind": "frontend", "summary": "second", "goto": "first"},
				},
			},
		},
	}
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", buildPageInfo("feature.pages.x", doc))
	mustContainRule(t, c.errs, "page-action-steps")
}

func TestPageActionStepsValidatesWhenExpr(t *testing.T) {
	doc := map[string]any{
		"actions": map[string]any{
			"go": map[string]any{
				"steps": []any{
					map[string]any{
						"id": "branch", "kind": "frontend", "summary": "branch",
						"input": []any{map[string]any{"id": "count", "value": "form.count"}},
						"when":  []any{map[string]any{"input": "count", "expr": "input.count + 1", "goto": "$end"}},
					},
				},
			},
		},
	}
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", buildPageInfo("feature.pages.x", doc))
	mustContainRule(t, c.errs, "page-action-steps")
}

func TestPageActionStepsRequiresTargetParams(t *testing.T) {
	target := &pageInfo{ID: "feature.pages.detail", Presentation: "route", PageParamRequired: map[string]map[string]bool{"route": {"id": true}}}
	doc := map[string]any{
		"actions": map[string]any{
			"go": map[string]any{
				"steps": []any{map[string]any{
					"id": "nav", "kind": "navigate", "summary": "nav", "route": "feature.routes.routes.detail",
				}},
			},
		},
	}
	c := &Checker{
		pages:           map[string]*pageInfo{"feature.pages.detail": target},
		pageRouteByPage: map[string]string{"feature.pages.detail": "feature.routes.routes.detail"},
	}
	c.checkPageActionSteps("x.yaml", buildPageInfo("feature.pages.x", doc))
	mustContainRule(t, c.errs, "page-action-effects")
}

func TestPageTopicsRejectsUnknownEmitTopic(t *testing.T) {
	doc := map[string]any{
		"actions": map[string]any{
			"go": map[string]any{
				"steps": []any{map[string]any{
					"id": "emit", "kind": "emit", "summary": "emit", "topic": "missing",
				}},
			},
		},
	}
	c := &Checker{}
	c.checkPageTopics("x.yaml", buildPageInfo("feature.pages.x", doc))
	mustContainRule(t, c.errs, "page-topics")
}

func TestPageTopicsRequireTypedRequiredPayload(t *testing.T) {
	doc := map[string]any{
		"topics": map[string]any{
			"changed": map[string]any{
				"summary": "changed",
				"payload": []any{map[string]any{"id": "id", "type": "_types.customs.id", "required": true, "description": "id"}},
			},
		},
		"actions": map[string]any{
			"go": map[string]any{
				"steps": []any{map[string]any{
					"id": "emit", "kind": "emit", "summary": "emit", "topic": "changed",
					"input": []any{map[string]any{"id": "id", "value": "route.params.id"}},
				}},
			},
		},
	}
	c := &Checker{}
	c.checkPageTopics("x.yaml", buildPageInfo("feature.pages.x", doc))
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "must declare type") || !strings.Contains(got, "must set required: true") {
		t.Fatalf("typed required payload not enforced: %v", c.errs)
	}
}

func TestPageTopicClosureRequiresPublisherAndSubscriber(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.host": {
			ID: "feature.pages.host",
			Topics: map[string]pageTopicInfo{
				"account_deleted": {Subscribe: []string{"refresh"}},
			},
		},
	}}
	c.checkTopicClosure()
	mustContainRule(t, c.errs, "page-topics")
}

func TestPageTopicClosureRejectsUnrelatedPages(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.list": {
			ID: "feature.pages.list",
			Topics: map[string]pageTopicInfo{
				"account_deleted": {Subscribe: []string{"refresh"}},
			},
		},
		"feature.pages.dialog": {
			ID: "feature.pages.dialog",
			TopicPublishes: map[string][]pageTopicEmit{
				"account_deleted": {{Page: "feature.pages.dialog"}},
			},
		},
	}}
	c.checkTopicClosure()
	mustContainRule(t, c.errs, "page-topics")
}

func TestPageTopicClosureAllowsHostDialogPages(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.host": {
			ID: "feature.pages.host",
			Topics: map[string]pageTopicInfo{
				"account_deleted": {Subscribe: []string{"refresh"}},
			},
			Actions: map[string]pageActionInfo{
				"open": {Steps: []pageStepInfo{{Kind: "open_page", Page: "feature.pages.dialog"}}},
			},
		},
		"feature.pages.dialog": {
			ID: "feature.pages.dialog",
			TopicPublishes: map[string][]pageTopicEmit{
				"account_deleted": {{Page: "feature.pages.dialog"}},
			},
		},
	}}
	c.checkTopicClosure()
	if len(c.errs) != 0 {
		t.Fatalf("host/dialog topic must be allowed: %v", c.errs)
	}
}

func TestPageReturnsRequireCloseOutput(t *testing.T) {
	doc := map[string]any{
		"page": map[string]any{
			"name": "x", "presentation": "dialog",
			"refs":    map[string]any{"inbound": []any{map[string]any{"from": "feature.pages.list", "kind": "dialog", "value": "feature.pages.list"}}, "outbound": []any{}},
			"returns": map[string]any{"feature.pages.list": []any{map[string]any{"id": "id", "type": "_types.customs.id", "required": true}}},
		},
		"actions": map[string]any{
			"close": map[string]any{
				"steps": []any{map[string]any{"id": "close", "kind": "close_page", "summary": "close"}},
			},
		},
	}
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", buildPageInfo("feature.pages.x", doc))
	mustContainRule(t, c.errs, "page-returns")
}

func TestTopicRefreshOverlap(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.host": {
			ID: "feature.pages.host",
			Topics: map[string]pageTopicInfo{
				"account_deleted": {Subscribe: []string{"refresh"}},
			},
			Actions: map[string]pageActionInfo{
				"open": {Steps: []pageStepInfo{{Kind: "open_page", Page: "feature.pages.dialog", RefreshOnClose: []string{"list"}}}},
			},
		},
		"feature.pages.dialog": {
			ID: "feature.pages.dialog",
			TopicPublishes: map[string][]pageTopicEmit{
				"account_deleted": {{Page: "feature.pages.dialog"}},
			},
		},
	}}
	c.checkTopicRefreshOverlap()
	mustContainRule(t, c.errs, "page-topics")
}

func TestBuildPageInfoFlattensNestedWidgets(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", map[string]any{
		"page": map[string]any{"name": "x", "presentation": "route"},
		"ui": map[string]any{
			"body": []any{
				map[string]any{
					"id": "body_layout", "widget": "flex",
					"widgets": []any{map[string]any{
						"id": "inner_layout", "widget": "flex",
						"widgets": []any{map[string]any{
							"id": "title_copy", "widget": "text",
							"when":     []any{map[string]any{"state": "panel", "value": "shown"}},
							"triggers": []any{map[string]any{"on": "click", "action": "open"}},
						}},
					}},
				},
			},
		},
	})
	if len(pi.WidgetOrder) != 3 || pi.WidgetOrder[0] != "body_layout" || pi.WidgetOrder[1] != "inner_layout" || pi.WidgetOrder[2] != "title_copy" {
		t.Fatalf("nested widgets were not flattened: %v", pi.WidgetOrder)
	}
	if !pi.Widgets["body_layout"].Nested || !pi.Widgets["inner_layout"].Nested {
		t.Fatal("container widgets must be marked nested")
	}
	if len(pi.Widgets["title_copy"].When) != 1 || len(pi.Widgets["title_copy"].Triggers) != 1 {
		t.Fatalf("nested when/trigger not parsed: %#v", pi.Widgets["title_copy"])
	}
}

func TestPageOptionalReturnAllowsMissingCloseInput(t *testing.T) {
	doc := map[string]any{
		"page": map[string]any{
			"name": "x", "presentation": "dialog",
			"refs":    map[string]any{"inbound": []any{map[string]any{"from": "feature.pages.list", "kind": "dialog", "value": "feature.pages.list"}}, "outbound": []any{}},
			"returns": map[string]any{"feature.pages.list": []any{map[string]any{"id": "id", "type": "_types.customs.id", "required": false}}},
		},
		"actions": map[string]any{
			"close": map[string]any{
				"steps": []any{map[string]any{
					"id": "close", "kind": "close_page", "summary": "close",
					"output": []any{map[string]any{"id": "id", "type": "_types.customs.id"}},
				}},
			},
		},
	}
	c := &Checker{}
	pi := buildPageInfo("feature.pages.x", doc)
	c.checkPagePageParams("x.yaml", doc, pi)
	c.checkPageActionSteps("x.yaml", pi)
	if strings.Contains(strings.Join(c.errs, "\n"), "[page-returns]") {
		t.Fatalf("optional return must not require close input: %v", c.errs)
	}
}

func TestBuildPageInfoParsesWidgetStates(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", map[string]any{
		"page": map[string]any{"name": "x", "presentation": "route"},
		"ui": map[string]any{
			"body": []any{map[string]any{
				"id": "hint", "widget": "text",
				"widget_states": map[string]any{"panel": map[string]any{"initial": "hidden", "values": []any{"hidden", "shown"}}},
				"when":          []any{map[string]any{"state": "panel", "value": "shown"}},
			}},
		},
	})
	widget := pi.Widgets["hint"]
	state, ok := widget.WidgetStates["panel"]
	if !ok || state.Initial != "hidden" || !state.Values["shown"] {
		t.Fatalf("widget_states not parsed: %#v", widget.WidgetStates)
	}
	if len(pi.Widgets["hint"].When) != 1 || pi.Widgets["hint"].When[0].State != "panel" {
		t.Fatalf("when not parsed: %#v", pi.Widgets["hint"].When)
	}
}

func TestPageSetStateValidatesDeclaredValue(t *testing.T) {
	doc := map[string]any{
		"page": map[string]any{"name": "x", "presentation": "route"},
		"ui": map[string]any{
			"body": []any{map[string]any{
				"id": "hint", "widget": "text",
				"widget_states": map[string]any{"panel": map[string]any{"initial": "hidden", "values": []any{"hidden", "shown"}}},
				"when":          []any{map[string]any{"state": "panel", "value": "shown"}},
			}},
		},
		"actions": map[string]any{
			"show": map[string]any{"steps": []any{map[string]any{
				"id": "set", "kind": "set_state", "summary": "show", "target": "widget", "widget": "hint", "state": "panel", "value": "missing",
			}}},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-action-steps")
}

func TestBuildPageInfoStopsAtWidgetDepthLimit(t *testing.T) {
	leaf := map[string]any{"id": "leaf", "widget": "text"}
	child := leaf
	for i := 0; i < 40; i++ {
		child = map[string]any{"id": fmt.Sprintf("flex_%d", i), "widget": "flex", "widgets": []any{child}}
	}
	pi := buildPageInfo("feature.pages.x", map[string]any{
		"page": map[string]any{"name": "x", "presentation": "route"},
		"ui":   map[string]any{"body": []any{child}},
	}, 32)
	if !pi.WidgetDepthExceeded {
		t.Fatal("deep widget tree must mark WidgetDepthExceeded")
	}
	if len(pi.WidgetOrder) > 32 {
		t.Fatalf("deep widget tree was not truncated: %d", len(pi.WidgetOrder))
	}
}

func TestPageFieldBindTargetsNestedWidget(t *testing.T) {
	doc := map[string]any{
		"page": map[string]any{"name": "x", "presentation": "route"},
		"ui": map[string]any{
			"body": []any{map[string]any{
				"id": "outer", "widget": "flex",
				"widgets": []any{map[string]any{
					"id": "inner_form", "widget": "form", "props": map[string]any{"fields": []any{"nickname"}},
				}},
			}},
		},
		"sources": map[string]any{
			"fields": []any{map[string]any{
				"id": "nickname",
				"bind": map[string]any{
					"write": "form.nickname",
					"mode":  "write",
					"to":    []any{map[string]any{"widget": "inner_form", "prop": "fields"}},
				},
			}},
		},
		"actions": map[string]any{
			"submit": map[string]any{"steps": []any{map[string]any{
				"id": "call", "kind": "backend", "summary": "submit",
				"input": []any{map[string]any{"id": "nickname", "value": "form.nickname"}},
			}}},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{}
	c.checkPageFieldBind("x.yaml", doc, pi)
	if strings.Contains(strings.Join(c.errs, "\n"), "[page-field-bind]") {
		t.Fatalf("nested field bind must resolve: %v", c.errs)
	}
}

func TestPageInitStepsUseActionStepRules(t *testing.T) {
	doc := map[string]any{
		"page": map[string]any{
			"name": "x", "presentation": "route",
			"view_states": map[string]any{"states": map[string]any{
				"loading": map[string]any{}, "idle": map[string]any{}, "error": map[string]any{}, "forbidden": map[string]any{},
			}},
			"init": []any{
				map[string]any{"id": "set", "kind": "set_state", "summary": "进入就绪", "target": "page", "value": "idle", "goto": "$end"},
			},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	if len(c.errs) != 0 {
		t.Fatalf("valid page.init set_state reported: %v", c.errs)
	}

	doc["page"].(map[string]any)["init"] = []any{
		map[string]any{"id": "call", "kind": "backend", "summary": "加载", "goto": "$end"},
	}
	c.errs = nil
	c.checkPageActionSteps("x.yaml", buildPageInfo("feature.pages.x", doc))
	mustContainRule(t, c.errs, "page-action-steps")

	doc["page"].(map[string]any)["init"] = []any{
		map[string]any{"id": "refresh", "kind": "refresh", "summary": "刷新", "sources": []any{"missing"}, "goto": "$end"},
	}
	c.errs = nil
	pi = buildPageInfo("feature.pages.x", doc)
	c.checkPageActionEffects("x.yaml", doc, pi, nil, map[string]bool{})
	mustContainRule(t, c.errs, "page-action-effects")
}

func TestPageActionErrorsMustBelongToStep(t *testing.T) {
	doc := map[string]any{
		"page": map[string]any{
			"name": "x", "presentation": "route",
			"view_states": map[string]any{"states": map[string]any{
				"loading": map[string]any{}, "idle": map[string]any{}, "error": map[string]any{}, "forbidden": map[string]any{},
			}},
		},
		"actions": map[string]any{
			"submit": map[string]any{
				"summary": "提交",
				"steps": []any{map[string]any{
					"id": "call", "kind": "backend", "summary": "调用",
					"capability": "cap.services.x.services.go", "operation": "cap.protocols.http.x.paths./go.post",
					"errors": []any{"platform.errors.x.errors.A"}, "goto": "$end",
				}},
				"errors": []any{
					map[string]any{"error": "platform.errors.x.errors.A", "show": "toast"},
					map[string]any{"error": "platform.errors.x.errors.B", "show": "toast"},
				},
			},
		},
	}
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", buildPageInfo("feature.pages.x", doc))
	mustContainRule(t, c.errs, "page-action-steps")
}
