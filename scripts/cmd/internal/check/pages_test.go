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
transitions: []
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: create
    params:
      - { id: ctx, type: context.Context }
      - { id: status, type: _types.basics.string }
  - id: delete
    params:
      - { id: ctx, type: context.Context }
      - { id: id, type: _types.customs.id }
`)
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: []
app: x
layout: { default: default, auth: blank }
routes:
  - { id: x, path: "/x/{id}", name: x, page: feature.pages.x, layout: default }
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
info:
  name: x
  summary: "x"
  params:
    default:
      - { id: id, type: _types.customs.id, required: true, description: "id" }
  returns: {}
  refs: { inbound: [], outbound: [] }
  init:
    - { id: load, kind: backend, summary: "加载", source: detail }
ui:
  header: []
  footer:
    - { id: delete_btn, widget: _widgets.action.button.variants.danger, triggers: [ { on: click, action: delete, summary: "删除" } ] }
  nav: []
  aside: []
  body:
    - { id: detail_fields, widget: _widgets.display.detail.variants.default, datas: [ { field: status, value: init.returns.detail } ] }
sources:
  data:
    detail:
      capability: cap.services.x.services.create
      operation: cap.protocols.http.x.paths./x.get
      params:
        status: { from: route.params.id }
  fields:
    - { id: status, render: text }
actions:
  delete:
    summary: "删除"
    operation: feature.flows.x.operations.delete
    permission: platform.security.permissions.permissions.account_read
    steps:
      - id: call
        kind: backend
        summary: "调用删除接口"
        capability: cap.services.x.services.delete
        operation: cap.protocols.http.x.paths./x.delete
        input:
          - { id: id, value: route.params.id, type: _types.customs.id, required: true }
        goto: $end
`
	check := func(body string) string {
		writeCapFile(t, root, "contracts/features/pages/x.yaml", body)
		c := &Checker{root: root, httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.paths./x.get": {
				Path: "/x/{id}", Method: "get", Service: "cap.services.x.services.create",
				Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
			},
			"cap.protocols.http.x.paths./x.delete": {
				Path: "/x/{id}", Method: "delete", Service: "cap.services.x.services.delete",
				Statuses: map[int]bool{204: true}, UsedBy: []string{"feature.pages.x"},
			},
		}, entities: map[string]*entityInfo{
			"data.entities.x": {Fields: []entityFieldInfo{
				{JSONName: "status", Sensitivity: "public"},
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
		{"unknown widget ref", strings.Replace(valid, "_widgets.display.detail.variants.default", "detail", 1), "not a valid full reference", "page-widget-ref"},
		{"undeclared variant", strings.Replace(valid, "_widgets.action.button.variants.danger", "_widgets.action.button.variants.missing", 1), "not a valid full reference", "page-widget-ref"},
		{"missing trigger summary", strings.Replace(valid, `, summary: "删除"`, "", 1), "requires summary", "page-widget-binding"},
		{"unknown datas field", strings.Replace(valid, "field: status", "field: missing", 1), "unknown field missing", "page-widget-shape"},
		{"datas not returned", strings.Replace(valid, "value: init.returns.detail", "value: init.returns.missing", 1), "not a declared return", "page-widget-datas"},
		{"unbound action", strings.Replace(valid, "    - { id: delete_btn, widget: _widgets.action.button.variants.danger, triggers: [ { on: click, action: delete, summary: \"删除\" } ] }\n", "", 1), "action delete must be bound", "page-widget-binding"},
		{"source not consumed", strings.Replace(valid, "    - { id: load, kind: backend, summary: \"加载\", source: detail }\n", "", 1), "not consumed by any init.source", "page-field-binding"},
		{"field not placed", strings.Replace(valid, "{ field: status, value: init.returns.detail }", "{ field: status, value: init.returns.detail }, { field: status, value: init.returns.detail }", 1), "duplicate datas field", "page-widget-datas"},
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
	target := &pageInfo{ID: "feature.pages.detail", IsRoute: true, Params: map[string]map[string]string{"default": {"id": ""}}, ParamRequired: map[string]map[string]bool{"default": {"id": true}}}
	doc := map[string]any{
		"actions": map[string]any{
			"go": map[string]any{
				"steps": []any{map[string]any{
					"id": "nav", "kind": "navigate", "summary": "nav", "route": "feature.routes.routes.detail",
					"params": "default",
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
		"info": map[string]any{
			"name": "x",
			"returns": map[string]any{"default": []any{
				map[string]any{"id": "id", "type": "_types.customs.id", "required": true},
			}},
		},
		"actions": map[string]any{
			"close": map[string]any{
				"steps": []any{map[string]any{"id": "close", "kind": "close_page", "summary": "close", "returns": "default"}},
			},
		},
	}
	c := &Checker{}
	pi := buildPageInfo("feature.pages.x", doc)
	action := pi.Actions["close"]
	c.resolvePageStep(pi, &action.Steps[0])
	pi.Actions["close"] = action
	c.checkPageActionSteps("x.yaml", pi)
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
		"info": map[string]any{"name": "x", "summary": "x"},
		"ui": map[string]any{
			"body": []any{
				map[string]any{
					"id": "body_layout", "widget": "_widgets.layout.flex.variants.column",
					"widgets": []any{map[string]any{
						"id": "inner_layout", "widget": "_widgets.layout.flex.variants.row",
						"widgets": []any{map[string]any{
							"id": "title_copy", "widget": "_widgets.display.text.variants.body",
							"states":   map[string]any{"panel": map[string]any{"initial": "hidden", "values": []any{"hidden", "shown"}}},
							"triggers": []any{map[string]any{"on": "click", "action": "open", "summary": "打开"}},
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
	if len(pi.Widgets["title_copy"].Triggers) != 1 {
		t.Fatalf("nested trigger not parsed: %#v", pi.Widgets["title_copy"])
	}
	if state, ok := pi.Widgets["title_copy"].States["panel"]; !ok || !state.Values["shown"] {
		t.Fatalf("nested states not parsed: %#v", pi.Widgets["title_copy"].States)
	}
}

func TestBuildPageInfoStopsAtWidgetDepthLimit(t *testing.T) {
	leaf := map[string]any{"id": "leaf", "widget": "_widgets.display.text.variants.body"}
	child := leaf
	for i := 0; i < pageMaxWidgetDepth+10; i++ {
		child = map[string]any{"id": fmt.Sprintf("flex_%d", i), "widget": "_widgets.layout.flex.variants.column", "widgets": []any{child}}
	}
	pi := buildPageInfo("feature.pages.x", map[string]any{
		"info": map[string]any{"name": "x", "summary": "x"},
		"ui":   map[string]any{"body": []any{child}},
	})
	if !pi.WidgetDepthExceeded {
		t.Fatal("deep widget tree must mark WidgetDepthExceeded")
	}
	if len(pi.WidgetOrder) > pageMaxWidgetDepth {
		t.Fatalf("deep widget tree was not truncated: %d", len(pi.WidgetOrder))
	}
}

func TestPageSetStateValidatesDeclaredValue(t *testing.T) {
	doc := map[string]any{
		"info": map[string]any{"name": "x", "summary": "x"},
		"ui": map[string]any{
			"body": []any{map[string]any{
				"id": "hint", "widget": "_widgets.display.text.variants.body",
				"states": map[string]any{"panel": map[string]any{"initial": "hidden", "values": []any{"hidden", "shown"}}},
			}},
		},
		"actions": map[string]any{
			"show": map[string]any{"steps": []any{map[string]any{
				"id": "set", "kind": "set_state", "summary": "show", "widget": "hint", "state": "panel", "value": "missing",
			}}},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-action-steps")
}

func TestPageStructureRejectsEmptyBody(t *testing.T) {
	c := &Checker{}
	c.checkPageSlots("x.yaml", map[string]any{"ui": map[string]any{"body": []any{}}})
	mustContainRule(t, c.errs, "page-structure")
}

func TestPageActionFlowRequiresOperation(t *testing.T) {
	doc := map[string]any{"actions": map[string]any{
		"go": map[string]any{"summary": "go", "steps": []any{map[string]any{
			"id": "call", "kind": "backend", "summary": "call",
			"capability": "cap.services.x.services.go", "operation": "cap.protocols.http.x.paths./go.post",
		}}},
	}}
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{}
	c.checkPageActionEffects("x.yaml", doc, pi, nil)
	mustContainRule(t, c.errs, "page-action-flow")
}

func TestPageFieldLimitsRejectInvertedRange(t *testing.T) {
	c := &Checker{}
	c.checkPageLimits("x.yaml", map[string]any{"sources": map[string]any{
		"fields": []any{map[string]any{"id": "name", "minLength": 10, "maxLength": 5}},
	}})
	mustContainRule(t, c.errs, "page-limits")
}

func TestPageRefsRejectUnknownSourcePage(t *testing.T) {
	doc := map[string]any{"info": map[string]any{"refs": map[string]any{
		"inbound":  []any{map[string]any{"from": "feature.pages.missing.actions.open"}},
		"outbound": []any{},
	}}}
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{pages: map[string]*pageInfo{"feature.pages.x": pi}}
	c.checkPageRefs("x.yaml", pi)
	mustContainRule(t, c.errs, "page-refs")
}
