package check

import (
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
page: x
presentation: route
ui:
  sources:
    detail:
      capability: cap.services.x.services.create
      operation: cap.protocols.http.x.paths./x.get
      params:
        status: { from: query.status, enum: cap.lifecycles.x.states.values }
        count: { from: query.count, type: _types.basics.integer.32 }
        bucket: { from: query.bucket, type: _types.basics.string }
  slots:
    body:
      - { id: detail_fields, widget: detail, props: { source: detail, fields: [ status ] } }
      - { id: status_chart, widget: chart, variant: default, props: { source: detail, x: bucket, series: [ count ] } }
      - { id: loading_skeleton, widget: skeleton, states: [ loading ] }
      - { id: empty_state, widget: empty_state, states: [ empty ] }
      - { id: error_panel, widget: alert, variant: error, states: [ error ] }
      - { id: forbidden_panel, widget: alert, variant: forbidden, states: [ forbidden ] }
    footer:
      - { id: delete_btn, widget: button, variant: danger, triggers: [ { on: click, action: delete } ] }
      - { id: pager, widget: pagination, props: { source: detail } }
  fields:
    - id: status
      widget: string
      minLength: 1
      maxLength: 10
    - id: count
      render: text
    - id: bucket
      render: text
  pagination:
    limit_default: 20
    limit_max: 100
  view_states:
    loading: {}
    empty: {}
    error: {}
    forbidden: {}
actions:
  delete:
    operation: feature.flows.x.operations.delete
    calls:
      - capability: cap.services.x.services.delete
        operation: cap.protocols.http.x.paths./x.delete
    permission: platform.security.permissions.permissions.account_read
    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }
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
		{"missing forbidden state", strings.Replace(valid, "    forbidden: {}\n", "", 1), "view_states missing forbidden", "page-structure"},
		{"page mismatch", strings.Replace(valid, "page: x", "page: y", 1), `page "y" must be "x"`, "page-structure"},
		{"id mismatch", strings.Replace(valid, "id: feature.pages.x", "id: feature.pages.y", 1), `id "feature.pages.y" must be "feature.pages.x"`, "page-structure"},
		{"top-level order", strings.Replace(valid, "id: feature.pages.x\nsummary: \"x\"", "summary: \"x\"\nid: feature.pages.x", 1), "must come before", "schema.field-order"},
		{"limits", strings.Replace(strings.Replace(valid, "limit_default: 20", "limit_default: 200", 1), "minLength: 1", "minLength: 20", 1), "must be <=", "page-limits"},
		{"unbound action", strings.Replace(valid, "    - { id: delete_btn, widget: button, variant: danger, triggers: [ { on: click, action: delete } ] }\n", "", 1), "action delete must be bound", "page-widget-binding"},
		{"unplaced field", strings.Replace(valid, "props: { source: detail, fields: [ status ] }", "props: { source: detail, fields: [ count ] }", 1), "field status is not placed", "page-widget-shape"},
		{"chart missing series", strings.Replace(valid, ", series: [ count ]", "", 1), "requires at least one series", "page-widget-shape"},
		{"chart x reused as series", strings.Replace(valid, "series: [ count ]", "series: [ bucket ]", 1), "must not also be a series", "page-widget-shape"},
		{"unbound state", strings.Replace(valid, "states: [ loading ]", "states: [ ]", 1), "view_state loading is not bound", "page-widget-binding"},
		{"span removed", strings.Replace(valid, "{ id: delete_btn, widget: button", "{ id: delete_btn, widget: button, span: half", 1), `unknown field "span"`, "schema.unknown-field"},
		{"duplicate widget id", strings.Replace(valid, "id: status_chart", "id: detail_fields", 1), "duplicate widget id", "page-structure"},
		{"container as widget", strings.Replace(valid, "widget: skeleton", "widget: page", 1), "is a presentation container", "page-renderer"},
		{"legacy layout field", strings.Replace(valid, "presentation: route\n", "presentation: route\nlayout: list\n", 1), `unknown field "layout"`, "schema.unknown-field"},
		{"legacy top-level sources", strings.Replace(valid, "ui:\n", "sources:\n  old: { }\nui:\n", 1), `unknown field "sources"`, "schema.unknown-field"},
		{"legacy ui.widgets", strings.Replace(valid, "  slots:\n", "  widgets:\n", 1), `unknown field "widgets"`, "schema.unknown-field"},
		{"legacy regions", strings.Replace(valid, "actions:\n", "regions:\n  body: [ ]\nactions:\n", 1), `unknown field "regions"`, "schema.unknown-field"},
		{"unknown slot", strings.Replace(valid, "  slots:\n    body:\n", "  slots:\n    sidebar:\n      - { id: extra, widget: button }\n    body:\n", 1), `map key "sidebar" does not match`, "schema.pattern"},
		{"action operation missing", strings.Replace(valid, "    operation: feature.flows.x.operations.delete\n", "", 1), "does not declare operation", "page-action-flow"},
		{"bad effect", strings.Replace(valid, "    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }\n", "    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }\n    effects: [ { effect: refresh, sources: [ missing ] } ]\n", 1), "unknown source missing", "page-action-effects"},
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
		got := check(strings.Replace(valid, "presentation: route\n", "presentation: route\nstyle: { nonsense: \"x\" }\n", 1))
		if !strings.Contains(got, "[schema.unknown-field]") || !strings.Contains(got, `unknown field "style"`) {
			t.Fatalf("page style override must be a contract error: %s", got)
		}
	})
}

func TestPageAnalyticsRefs(t *testing.T) {
	doc := map[string]any{
		"analytics": map[string]any{
			"page_view": "page.missing_viewed",
			"actions": map[string]any{
				"create": "page.x_viewed",
				"delete": "page.missing_clicked",
			},
		},
		"actions": map[string]any{
			"create": map[string]any{},
			"delete": map[string]any{},
		},
	}
	c := &Checker{}
	c.checkPageAnalytics("contracts/features/pages/x.yaml", doc, map[string]bool{"page.x_viewed": true})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown analytics event page.missing_viewed",
		"analytics.actions.delete references unknown event page.missing_clicked",
		"[page-refs]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "unknown analytics event page.x_viewed") {
		t.Fatalf("declared event reported as unknown: %v", c.errs)
	}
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

func TestPageFieldSourcesAllowsAuthPrefix(t *testing.T) {
	c := &Checker{}
	doc := map[string]any{
		"ui": map[string]any{},
		"actions": map[string]any{
			"login": map[string]any{
				"calls": []any{map[string]any{
					"params": map[string]any{
						"token": map[string]any{"from": "auth.refresh_token"},
					},
				}},
			},
		},
	}
	allowed, _ := c.pageFieldSources(doc)
	if _, ok := allowed["refresh_token"]; !ok {
		t.Fatalf("auth.refresh_token must be accepted as a field source: %#v", allowed)
	}
}
