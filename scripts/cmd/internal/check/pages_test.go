package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"gopkg.in/yaml.v3"
)

func buildTestPage(t *testing.T, body string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte("id: feature.pages.x\n"+body), &doc); err != nil {
		t.Fatal(err)
	}
	return normalizeYAMLKeys(doc).(map[string]any)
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

func TestPageActionStepsRejectsBackwardGoto(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
actions:
  go:
    summary: "go"
    steps:
      - {id: first, kind: when, summary: "first", input: [{id: x, value: form.x}], when: [{input: x, expr: "input.x == true", goto: $end}], goto: second}
      - {id: second, kind: when, summary: "second", input: [{id: x, value: form.x}], when: [{input: x, expr: "input.x == true", goto: $end}], goto: first}
`))
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-action-steps")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be later") {
		t.Fatalf("backward goto not reported: %v", c.errs)
	}
}

func TestPageActionStepsValidatesWhenExpr(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
actions:
  go:
    summary: "go"
    steps:
      - {id: branch, kind: when, summary: "branch", input: [{id: count, value: form.count}], when: [{input: count, expr: "input.count + 1", goto: $end}], goto: $end}
`))
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-action-steps")
}

func TestPageActionStepsRequiresTargetParams(t *testing.T) {
	target := &pageInfo{ID: "feature.pages.detail", IsRoute: true, Params: map[string]map[string]string{"default": {"id": ""}}, ParamRequired: map[string]map[string]bool{"default": {"id": true}}}
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
actions:
  go:
    summary: "go"
    steps:
      - {id: nav, kind: views, summary: "nav", views: {type: navigate, route: feature.routes.routes.detail, params: default}, goto: $end}
`))
	c := &Checker{
		pages:           map[string]*pageInfo{"feature.pages.detail": target},
		pageRouteByPage: map[string]string{"feature.pages.detail": "feature.routes.routes.detail"},
	}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-action-effects")
}

func TestPageBroadcastRequiresDeclaredTopicAndPayload(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info:
  name: x
  topics:
    changed:
      summary: "changed"
      payload: [{id: id, type: _types.customs.id, required: true, description: "id"}]
actions:
  go:
    summary: "go"
    steps:
      - {id: notify, kind: broadcasts, summary: "notify", broadcast: changed, input: [{id: id, value: route.params.id}], goto: $end}
`))
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "must declare type") || !strings.Contains(got, "must set required: true") {
		t.Fatalf("typed required payload not enforced: %v", c.errs)
	}
}

func TestPageTopicGlobalRequiresReceiverAndSender(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.dialog": {
			ID: "feature.pages.dialog",
			Topics: map[string]pageTopicInfo{
				"account_deleted": {Payload: map[string]pageTopicPayload{"id": {Type: "_types.customs.id", Required: true}}},
			},
			TopicPublishes: map[string][]pageTopicEmit{"account_deleted": {{Page: "feature.pages.dialog", Action: "confirm", Step: "notify"}}},
		},
	}}
	c.checkTopicGlobal()
	mustContainRule(t, c.errs, "page-topics")
	if !strings.Contains(strings.Join(c.errs, "\n"), "has no receivers") {
		t.Fatalf("missing receiver not reported: %v", c.errs)
	}
}

func TestTopicRefreshOverlap(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.host": {
			ID:        "feature.pages.host",
			Receivers: map[string]pageReceiverInfo{"account_deleted": {Actions: []string{"refresh"}}},
			Actions: map[string]pageActionInfo{
				"open": {Steps: []pageStepInfo{{Kind: "views", Views: pageStepView{Type: "open_page", Page: "feature.pages.dialog", RefreshOnClose: []string{"list"}}}}},
			},
		},
		"feature.pages.dialog": {
			ID:             "feature.pages.dialog",
			TopicPublishes: map[string][]pageTopicEmit{"account_deleted": {{Page: "feature.pages.dialog"}}},
		},
	}}
	c.checkTopicRefreshOverlap()
	mustContainRule(t, c.errs, "page-topics")
}

func TestBuildPageInfoFlattensNestedWidgets(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - id: body_layout
      widget: _widgets.layout.flex.variants.column
      widgets:
        - id: inner_layout
          widget: _widgets.layout.flex.variants.row
          widgets:
            - id: title_copy
              widget: _widgets.display.text.variants.body
              states:
                panel:
                  initial: hidden
                  values: {hidden: {}, shown: {visible: true}}
              triggers:
                - {on: click, action: open, summary: "打开"}
`))
	if len(pi.WidgetOrder) != 3 || pi.WidgetOrder[0] != "body_layout" || pi.WidgetOrder[1] != "inner_layout" || pi.WidgetOrder[2] != "title_copy" {
		t.Fatalf("nested widgets were not flattened: %v", pi.WidgetOrder)
	}
	if !pi.Widgets["body_layout"].Nested || !pi.Widgets["inner_layout"].Nested {
		t.Fatal("container widgets must be marked nested")
	}
	if len(pi.Widgets["title_copy"].Triggers) != 1 {
		t.Fatalf("nested trigger not parsed: %#v", pi.Widgets["title_copy"])
	}
	state, ok := pi.Widgets["title_copy"].States["panel"]
	if !ok {
		t.Fatalf("nested states not parsed: %#v", pi.Widgets["title_copy"].States)
	}
	if effect, ok := state.Values["shown"]; !ok || effect.Visible == nil || !*effect.Visible {
		t.Fatalf("state effects not parsed: %#v", state.Values)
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
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - id: hint
      widget: _widgets.display.text.variants.body
      states:
        panel:
          initial: hidden
          values: {hidden: {}, shown: {}}
actions:
  show:
    summary: "show"
    steps:
      - {id: set, kind: views, summary: "show", views: {type: set_state, widget: hint, state: panel, value: missing}, goto: $end}
`))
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
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
actions:
  go:
    summary: "go"
    steps:
      - {id: call, kind: operations, summary: "call", operation: feature.flows.x.operations.missing, goto: $end}
`))
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-protocol")
}

func TestPageFieldLimitsRejectInvertedRange(t *testing.T) {
	c := &Checker{}
	c.checkPageLimits("x.yaml", map[string]any{"sources": map[string]any{
		"fields": []any{map[string]any{"id": "name", "minLength": 10, "maxLength": 5}},
	}})
	mustContainRule(t, c.errs, "page-limits")
}

func TestPageRefsRejectUnknownSourcePage(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", map[string]any{"info": map[string]any{"refs": map[string]any{
		"inbound":  []any{map[string]any{"from": "feature.pages.missing.actions.open"}},
		"outbound": []any{},
	}}})
	c := &Checker{pages: map[string]*pageInfo{"feature.pages.x": pi}}
	c.checkPageRefs("x.yaml", pi)
	mustContainRule(t, c.errs, "page-refs")
}

func TestPageBindsOnlyReferenceSources(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - id: title
      widget: _widgets.display.text.variants.body
      binds: [{field: summary, value: info.summary}]
`))
	c := &Checker{}
	c.checkPageBinds("x.yaml", map[string]any{}, pi)
	mustContainRule(t, c.errs, "page-widget-binds")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be a sources.* reference") {
		t.Fatalf("non-sources bind not reported: %v", c.errs)
	}
}

func TestPageSourceRequiredParamOnlyExemptsAccessToken(t *testing.T) {
	check := func(params string) string {
		t.Helper()
		pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x, init: [load]}
sources:
  data:
    detail:
      operation: feature.flows.x.operations.get
      params:
`+params+`
actions:
  load:
    summary: "load"
    steps:
      - {id: load, kind: operations, summary: "load", source: detail, goto: $end}
`))
		c := &Checker{pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.get": {ID: "feature.flows.x.operations.get", ParamRequired: map[string]bool{"id": true, "access_token": true}},
		}}
		c.checkPageActionSteps("x.yaml", pi)
		return strings.Join(c.errs, "\n")
	}
	if got := check("        id: {from: route.params.id, type: _types.customs.id, required: true}"); strings.Contains(got, "missing required param access_token") {
		t.Fatalf("access_token should be auth-injected: %s", got)
	}
	if got := check("        access_token: {from: auth.access_token, type: _types.basics.string, required: true}"); !strings.Contains(got, "missing required param id") {
		t.Fatalf("missing operation required param not reported: %s", got)
	}
}

func TestPageParamsRequiredCannotBeOptional(t *testing.T) {
	c := &Checker{pageFlowOps: map[string]pageFlowOp{
		"feature.flows.x.operations.get": {ID: "feature.flows.x.operations.get", Params: map[string]string{"id": "_types.customs.id"}, ParamRequired: map[string]bool{"id": true}},
	}}
	c.checkPageParams("x.yaml", "feature.flows.x.operations.get", map[string]any{
		"id": map[string]any{"from": "route.params.id", "optional": true},
	})
	mustContainRule(t, c.errs, "page-params")
	if !strings.Contains(strings.Join(c.errs, "\n"), "cannot be optional") {
		t.Fatalf("required param marked optional not reported: %v", c.errs)
	}
}

func TestPageWidgetRefRejectsNonCanonicalReference(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - {id: panel, widget: alert}
`))
	c := &Checker{}
	c.checkPageWidgets("x.yaml", nil, pi)
	mustContainRule(t, c.errs, "page-widget-ref")
}

func TestPageWidgetShapeRejectsFormWithoutBinds(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - {id: form, widget: _widgets.input.form.variants.default}
`))
	c := &Checker{}
	c.checkPageWidgets("x.yaml", nil, pi)
	mustContainRule(t, c.errs, "page-widget-shape")
}

func TestPageWidgetBindingRejectsUnboundAction(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - {id: panel, widget: _widgets.feedback.alert.variants.default}
actions:
  go:
    summary: "go"
    steps:
      - {id: nav, kind: views, summary: "nav", views: {type: navigate, route: feature.routes.routes.x}, goto: $end}
`))
	c := &Checker{}
	c.checkPageWidgets("x.yaml", nil, pi)
	mustContainRule(t, c.errs, "page-widget-binding")
}

func TestPageFieldBindingRejectsUnconsumedSource(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x, init: []}
sources:
  data:
    detail:
      operation: feature.flows.x.operations.get
actions:
  go:
    summary: "go"
    steps:
      - {id: nav, kind: views, summary: "nav", views: {type: navigate, route: feature.routes.routes.x}, goto: $end}
`))
	c := &Checker{pageFlowOps: map[string]pageFlowOp{
		"feature.flows.x.operations.get": {ID: "feature.flows.x.operations.get", Protocols: []string{"cap.protocols.http.x.paths./x.get"}, ImplementedBy: []string{"feature.pages.x"}},
	}}
	c.checkPageActionFlow("x.yaml", pi)
	mustContainRule(t, c.errs, "page-field-binding")
}

func TestPageActionFlowRejectsMissingImplementedBy(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
actions:
  go:
    summary: "go"
    steps:
      - {id: call, kind: operations, summary: "call", operation: feature.flows.x.operations.get, goto: $end}
`))
	c := &Checker{pageFlowOps: map[string]pageFlowOp{
		"feature.flows.x.operations.get": {ID: "feature.flows.x.operations.get", Protocols: []string{"cap.protocols.http.x.paths./x.get"}},
	}}
	c.checkPageActionFlow("x.yaml", pi)
	mustContainRule(t, c.errs, "page-action-flow")
}

func TestPageReturnsRequiresCloseOutput(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info:
  name: x
  summary: x
  returns:
    default:
      - {id: id, type: _types.customs.id, required: true}
actions:
  close:
    summary: "close"
    steps:
      - {id: close, kind: views, summary: "close", views: {type: close_page, returns: default}, goto: $end}
`))
	action := pi.Actions["close"]
	c := &Checker{}
	c.resolvePageStep(pi, &action.Steps[0])
	pi.Actions["close"] = action
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-returns")
}

func TestPageRendererCoverageRejectsUnsupportedGeneratedWidget(t *testing.T) {
	c := &Checker{}
	pi := &pageInfo{
		Widgets:     map[string]pageWidgetInfo{"x": {ID: "x", Widget: "unknown_widget"}},
		WidgetOrder: []string{"x"},
	}
	c.checkPageRendererCoverage("x.yaml", pi)
	mustContainRule(t, c.errs, "page-renderer")
}
