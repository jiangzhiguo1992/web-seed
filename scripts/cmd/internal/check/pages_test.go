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
  implemented_by: [cap.services.x.create.step]
destroy:
  requires: [ ]
  implemented_by: [cap.services.x.delete.step]
transitions:
  - { name: activate, description: "a", from: [active], to: deleted, requires: [ ], implemented_by: [cap.services.x.create.step] }
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - name: create
    params:
      - { name: ctx, type: context.Context }
      - { name: status, type: _types.basics.string }
      - { name: count, type: _types.basics.integer.32 }
      - { name: bucket, type: _types.basics.string }
  - name: delete
`)
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
routes:
  - { id: feature.routes.x, page: feature.pages.x }
`)
	writeCapFile(t, root, "contracts/index.yaml", `schema_version: 1
entries:
  - { id: feature.routes, path: features/routes.yaml }
`)
	writeCapFile(t, root, "contracts/platform/security/permissions.yaml", `id: platform.security.permissions
permissions:
  - { code: account_read }
`)
	valid := `id: feature.pages.x
summary: "x"
schema_version: 2
stability: draft
do_not: []
page: x
template: detail
route: feature.routes.x
data:
  detail:
    capability: cap.services.x.create
    operation: cap.protocols.http.x.get
    params:
      status: { from: query.status, enum: cap.lifecycles.x.states.values }
      count: { from: query.count, type: _types.basics.integer.32 }
      bucket: { from: query.bucket, type: _types.basics.string }
ui:
  widgets:
    - { id: page_root, widget: page }
    - { id: detail_fields, widget: detail, fields: [ status ], data: detail }
    - { id: status_chart, widget: chart, data: detail, x: bucket, series: [ count ] }
    - { id: delete_btn, widget: button, variant: danger, events: { click: delete } }
    - { id: pager, widget: pagination, data: detail }
    - { id: loading_skeleton, widget: skeleton, states: [ loading ] }
    - { id: empty_state, widget: empty_state, states: [ empty ] }
    - { id: error_panel, widget: alert, variant: error, states: [ error ] }
    - { id: forbidden_panel, widget: alert, variant: forbidden, states: [ forbidden ] }
  fields:
    - name: status
      widget: string
      minLength: 1
      maxLength: 10
    - name: count
      render: text
    - name: bucket
      render: text
  pagination:
    style: offset
    param: offset
    limit_default: 20
    limit_max: 100
  view_states:
    loading: { when: "true" }
    empty: { when: "false" }
    error: { when: "false" }
    forbidden: { when: "false" }
actions:
  delete:
    flow: feature.flows.x.delete
    calls:
      - capability: cap.services.x.delete
        operation: cap.protocols.http.x.delete
    permission: platform.security.permissions.account_read
    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }
layout:
  - id: default
    regions:
      body:
        - { widget: detail_fields }
        - { widget: status_chart }
        - { widget: loading_skeleton }
        - { widget: empty_state }
        - { widget: error_panel }
        - { widget: forbidden_panel }
      footer:
        - { widget: delete_btn }
        - { widget: pager }
`
	check := func(body string) string {
		writeCapFile(t, root, "contracts/features/pages/x.yaml", body)
		c := &Checker{root: root, httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.get": {
				Path: "/x", Method: "get", Service: "cap.services.x.create",
				Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
			},
			"cap.protocols.http.x.delete": {
				Path: "/x", Method: "delete", Service: "cap.services.x.delete",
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
		{"unknown capability", strings.Replace(valid, "capability: cap.services.x.create", "capability: cap.services.x.missing", 1), "unknown capability", "page-refs"},
		{"unknown permission", strings.Replace(valid, "platform.security.permissions.account_read", "platform.security.permissions.missing", 1), "unknown permission", "page-refs"},
		{"unknown enum reference", strings.Replace(valid, "enum: cap.lifecycles.x.states.values", "enum: garbage", 1), "must be a data.enums.* or cap.lifecycles.* reference", "page-refs"},
		{"unknown route", strings.Replace(valid, "route: feature.routes.x", "route: feature.routes.missing", 1), "unknown route", "page-refs"},
		{"missing forbidden state", strings.Replace(valid, "    forbidden: { when: \"false\" }\n", "", 1), "view_states missing forbidden", "page-structure"},
		{"page mismatch", strings.Replace(valid, "page: x", "page: y", 1), `page "y" must be "x"`, "page-structure"},
		{"id mismatch", strings.Replace(valid, "id: feature.pages.x", "id: feature.pages.y", 1), `id "feature.pages.y" must be "feature.pages.x"`, "page-structure"},
		{"top-level order", strings.Replace(valid, "id: feature.pages.x\nsummary: \"x\"", "summary: \"x\"\nid: feature.pages.x", 1), "must come before", "schema.field-order"},
		{"limits", strings.Replace(strings.Replace(valid, "limit_default: 20", "limit_default: 200", 1), "minLength: 1", "minLength: 20", 1), "must be <=", "page-limits"},
		{"unbound action", strings.Replace(valid, "    - { id: delete_btn, widget: button, variant: danger, events: { click: delete } }\n", "", 1), "action delete must be bound", "page-widget-binding"},
		{"unplaced field", strings.Replace(valid, "fields: [ status ]", "fields: [ ]", 1), "field status is not placed", "page-widget-shape"},
		{"chart missing series", strings.Replace(valid, ", x: bucket, series: [ count ]", "", 1), "chart requires data, x and series", "page-widget-shape"},
		{"chart x reused as series", strings.Replace(valid, "x: bucket, series: [ count ]", "x: bucket, series: [ bucket ]", 1), "must not also be a series", "page-widget-shape"},
		{"unknown widget", strings.Replace(valid, "widget: detail", "widget: missing", 1), "is not registered", "page-widget-registry"},
		{"unbound state", strings.Replace(valid, "states: [ loading ]", "states: [ ]", 1), "view_state loading is not bound", "page-widget-binding"},
		{"layout missing widget", strings.Replace(valid, "        - { widget: empty_state }\n", "", 1), "top-level widget empty_state must be placed exactly once", "page-layout"},
		{"action flow missing", strings.Replace(valid, "    flow: feature.flows.x.delete\n", "", 1), "does not declare flow", "page-action-flow"},
		{"bad effect", strings.Replace(valid, "    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }\n", "    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }\n    effects: [ { effect: refresh, data: [ missing ] } ]\n", 1), "unknown data key missing", "page-action-effects"},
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
}

func TestPageAnalyticsRefs(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	for _, name := range []string{"_widgets.yaml", "_styles.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", name))
		if err != nil {
			t.Fatal(err)
		}
		writeCapFile(t, root, "contracts/_meta/"+name, string(b))
	}
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `events:
  - { name: page.x_viewed, description: "x", trigger: mount, properties: [] }
`)
	writeCapFile(t, root, "contracts/features/pages/x.yaml", `id: feature.pages.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
page: x
route: null
view_states:
  loading: { when: "true" }
  empty: { when: "false" }
  error: { when: "false" }
  forbidden: { when: "false" }
analytics:
  page_view: page.missing_viewed
  actions:
    create: page.x_viewed
    delete: page.missing_clicked
`)
	c := &Checker{root: root}
	c.checkFeaturePages()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown analytics event page.missing_viewed",
		"actions.delete references unknown event page.missing_clicked",
		"[page-refs]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "page.x_viewed") && strings.Contains(got, "unknown analytics event page.x_viewed") {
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
	if c.pageTypeCompatible("_types.basics.integer.32", "_types.basics.id") {
		t.Fatal("integer.32 must not bind to id (integer.64)")
	}
	if !c.pageTypeCompatible("_types.basics.integer.64", "_types.basics.id") {
		t.Fatal("integer.64 must bind to id")
	}
	if !c.pageTypeCompatible("_types.basics.page_limit", "_types.basics.integer.32") {
		t.Fatal("page_limit (integer.32) must bind to integer.32")
	}
	if c.pageTypeCompatible("_types.basics.page_limit", "_types.basics.id") {
		t.Fatal("page_limit (integer.32) must not bind to id (integer.64)")
	}
}

func TestPageProtocolRules(t *testing.T) {
	c := &Checker{httpOps: map[string]httpOpInfo{
		"cap.protocols.http.x.get": {
			Path: "/x", Method: "get", Service: "cap.services.x.get",
			Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
		},
	}}
	pi := &pageInfo{ID: "feature.pages.x", Data: map[string]pageDataInfo{}, Actions: map[string]pageActionInfo{}}
	c.checkPageProtocol("pages/x.yaml", pi)
	mustContainRule(t, c.errs, "page-protocol")
}

func TestCheckPageCommands(t *testing.T) {
	c := &Checker{}
	c.checkPageCommands("contracts/features/pages/x.yaml", map[string]any{
		"actions": map[string]any{"refresh": map[string]any{}},
		"ui": map[string]any{"widgets": []any{
			map[string]any{"widget": "command_palette", "commands": []any{
				map[string]any{"value": "refresh"},
				map[string]any{"value": "missing"},
			}},
		}},
	})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-commands]") || !strings.Contains(errs, "missing") {
		t.Fatalf("missing command not reported:\n%s", errs)
	}
}

func TestCheckPageTabs(t *testing.T) {
	c := &Checker{}
	c.checkPageTabs("contracts/features/pages/x.yaml", map[string]any{
		"ui": map[string]any{"widgets": []any{
			map[string]any{"widget": "tabs", "tabs": []any{
				map[string]any{"value": "overview"},
				map[string]any{"value": "overview"},
			}},
		}},
	})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-tabs]") || !strings.Contains(errs, "overview") {
		t.Fatalf("duplicate tab not reported:\n%s", errs)
	}
}

func TestCheckPageCommandsDuplicate(t *testing.T) {
	c := &Checker{}
	c.checkPageCommands("contracts/features/pages/x.yaml", map[string]any{
		"actions": map[string]any{"refresh": map[string]any{}},
		"ui": map[string]any{"widgets": []any{
			map[string]any{"widget": "command_palette", "commands": []any{
				map[string]any{"value": "refresh"},
				map[string]any{"value": "refresh"},
			}},
		}},
	})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-commands]") || !strings.Contains(errs, "duplicate") {
		t.Fatalf("duplicate command not reported:\n%s", errs)
	}
}

func TestCheckPageTabsLabel(t *testing.T) {
	c := &Checker{}
	c.checkPageTabs("contracts/features/pages/x.yaml", map[string]any{
		"ui": map[string]any{"widgets": []any{
			map[string]any{"widget": "tabs", "tabs": []any{
				map[string]any{"value": "overview", "label": "概览"},
				map[string]any{"value": "security", "label": ""},
			}},
		}},
	})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-tabs]") || !strings.Contains(errs, "label") {
		t.Fatalf("empty tab label not reported:\n%s", errs)
	}
}

func TestCheckPageCommandsLabel(t *testing.T) {
	c := &Checker{}
	c.checkPageCommands("contracts/features/pages/x.yaml", map[string]any{
		"actions": map[string]any{"refresh": map[string]any{}},
		"ui": map[string]any{"widgets": []any{
			map[string]any{"widget": "command_palette", "commands": []any{
				map[string]any{"value": "refresh", "label": ""},
			}},
		}},
	})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-commands]") || !strings.Contains(errs, "label") {
		t.Fatalf("empty command label not reported:\n%s", errs)
	}
}

func TestCheckPageTabsDuplicateLabel(t *testing.T) {
	c := &Checker{}
	c.checkPageTabs("contracts/features/pages/x.yaml", map[string]any{
		"ui": map[string]any{"widgets": []any{
			map[string]any{"widget": "tabs", "tabs": []any{
				map[string]any{"value": "overview", "label": "概览"},
				map[string]any{"value": "security", "label": "概览"},
			}},
		}},
	})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-tabs]") || !strings.Contains(errs, "duplicate tab label") {
		t.Fatalf("duplicate tab label not reported:\n%s", errs)
	}
}
