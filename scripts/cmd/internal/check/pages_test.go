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
      - {id: nav, kind: views, summary: "nav", views: {kind: navigate, target: feature.routes.routes.detail}, goto: $end}
`))
	c := &Checker{
		pages:           map[string]*pageInfo{"feature.pages.detail": target},
		pageRouteByPage: map[string]string{"feature.pages.detail": "feature.routes.routes.detail"},
	}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-action-effects")
}

func TestPageBroadcastRequiresDeclaredTopic(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info:
  name: x
  topics: [changed]
actions:
  go:
    summary: "go"
    steps:
      - {id: notify, kind: broadcasts, summary: "notify", broadcast: missing, input: [{id: id, value: route.params.id}], goto: $end}
`))
	c := &Checker{}
	c.checkPageActionSteps("x.yaml", pi)
	mustContainRule(t, c.errs, "page-topics")
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not declared in info.topics") {
		t.Fatalf("undeclared broadcast not reported: %v", c.errs)
	}
}

func TestPageTopicGlobalRequiresReceiverAndSender(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.dialog": {
			ID:             "feature.pages.dialog",
			Topics:         map[string]bool{"account_deleted": true},
			TopicPublishes: map[string][]pageTopicEmit{"account_deleted": {{Page: "feature.pages.dialog", Action: "confirm", Step: "notify"}}},
		},
	}}
	c.checkTopicGlobal()
	mustContainRule(t, c.errs, "page-topics")
	if !strings.Contains(strings.Join(c.errs, "\n"), "has no receivers") {
		t.Fatalf("missing receiver not reported: %v", c.errs)
	}
}

func TestBuildPageInfoFlattensNestedWidgets(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - id: body_layout
      widget: _widgets.layout.flex.variants.column
      container: flex
      childrens:
        - id: inner_layout
          widget: _widgets.layout.flex.variants.row
          container: flex
          childrens:
            - id: title_copy
              widget: _widgets.display.text.variants.body
              states:
                panel:
                  initial: hidden
                  on_changed: {hidden: [], shown: []}
                  effects: {hidden: {}, shown: {visible: true}}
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
	if effect, ok := state.Effects["shown"]; !ok || effect.Visible == nil || !*effect.Visible {
		t.Fatalf("state effects not parsed: %#v", state.Effects)
	}
}

func TestBuildPageInfoStopsAtWidgetDepthLimit(t *testing.T) {
	leaf := map[string]any{"id": "leaf", "widget": "_widgets.display.text.variants.body"}
	child := leaf
	for i := 0; i < pageMaxWidgetDepth+10; i++ {
		child = map[string]any{"id": fmt.Sprintf("flex_%d", i), "widget": "_widgets.layout.flex.variants.column", "container": "flex", "childrens": []any{child}}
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
          on_changed: {hidden: [], shown: []}
actions:
  show:
    summary: "show"
    steps:
      - {id: set, kind: views, summary: "show", views: {kind: set_state, target: hint, state: panel.missing}, goto: $end}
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
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - id: title
      widget: _widgets.display.text.variants.body
      props:
        - bind: info
          type: _types.structures.object
          fields:
            - {name: summary, type: _types.basics.string, nullable: false, edit: false, minLength: 10, maxLength: 5}
`))
	c := &Checker{}
	c.checkWidgetProps("x.yaml", "ui.title", pi.Widgets["title"], pi)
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
      props:
        - bind: missing
          type: _types.structures.object
          fields: [{name: summary, type: _types.basics.string, nullable: true, edit: false}]
`))
	c := &Checker{}
	c.checkWidgetProps("x.yaml", "ui.title", pi.Widgets["title"], pi)
	mustContainRule(t, c.errs, "page-widget-binds")
	if !strings.Contains(strings.Join(c.errs, "\n"), "source missing is not declared") {
		t.Fatalf("non-sources bind not reported: %v", c.errs)
	}
}

func TestPageSourceRequiredParamOnlyExemptsAccessToken(t *testing.T) {
	check := func(input string) string {
		t.Helper()
		pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
actions:
  load:
    summary: "load"
    params:
      - {id: id, type: _types.customs.id, required: true, description: "ID"}
      - {id: access_token, type: _types.basics.string, required: true, description: "令牌"}
    steps:
      - id: load
        kind: operations
        summary: "load"
        operation: feature.flows.x.operations.get
`+input+`
`))
		c := &Checker{pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.get": {ID: "feature.flows.x.operations.get", Params: map[string]string{"id": "_types.customs.id", "access_token": "_types.basics.string"}, ParamRequired: map[string]bool{"id": true, "access_token": true}},
		}}
		c.checkPageActionSteps("x.yaml", pi)
		return strings.Join(c.errs, "\n")
	}
	if got := check("        input:\n          - {id: id, value: route.params.id, type: _types.customs.id, required: true}\n        goto: $end"); strings.Contains(got, "missing required input access_token") {
		t.Fatalf("access_token should be auth-injected: %s", got)
	}
	if got := check("        input:\n          - {id: access_token, value: auth.access_token, type: _types.basics.string, required: true}\n        goto: $end"); !strings.Contains(got, "missing required input id") {
		t.Fatalf("missing operation required param not reported: %s", got)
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
      - {id: nav, kind: views, summary: "nav", views: {kind: navigate, target: feature.routes.routes.x}, goto: $end}
`))
	c := &Checker{}
	c.checkPageWidgets("x.yaml", nil, pi)
	mustContainRule(t, c.errs, "page-widget-binding")
}

func TestPageFieldRefsRequiresDeclaredErrorField(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
actions:
  go:
    summary: "go"
    steps:
      - id: call
        kind: operations
        summary: "call"
        operation: feature.flows.x.operations.get
        errors:
          - {error: platform.errors.common.errors.X, show: field, field: ghost}
`))
	c := &Checker{}
	c.checkPageBinds("x.yaml", map[string]any{}, pi)
	mustContainRule(t, c.errs, "page-field-refs")
	if !strings.Contains(strings.Join(c.errs, "\n"), "field ghost is not declared") {
		t.Fatalf("unknown error field not reported: %v", c.errs)
	}
}

func TestPageParamsRejectsInvalidFieldExpr(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
sources:
  detail:
    actions:
      - {action: feature.pages.x.actions.load, from: returns, field: page}
    widgets: [detail]
actions:
  load:
    summary: "load"
    params: []
    returns: [{id: page, type: data.entities.x, description: "x"}]
    steps:
      - {id: load, kind: when, summary: "load", input: [{id: x, value: params.x}], when: [{input: x, expr: "input.x != ''", goto: $end}], goto: $end}
ui:
  body:
    - id: detail
      widget: _widgets.display.detail.variants.default
      props:
        - bind: detail
          type: data.entities.x
          fields:
            - {name: known, type: _types.basics.string, nullable: true, edit: false, expr: "field.ghost + 1"}
`))
	c := &Checker{entities: map[string]*entityInfo{
		"data.entities.x": {Fields: []entityFieldInfo{{JSONName: "known", Sensitivity: "public"}}},
	}}
	c.checkWidgetProps("x.yaml", "ui.detail", pi.Widgets["detail"], pi)
	mustContainRule(t, c.errs, "page-params")
	if !strings.Contains(strings.Join(c.errs, "\n"), "references unknown field ghost") {
		t.Fatalf("invalid expr not reported: %v", c.errs)
	}
}

func TestPageSourceRequiresActionBinding(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
sources:
  detail:
    actions: []
    widgets: [detail]
ui:
  body:
    - id: detail
      widget: _widgets.display.detail.variants.default
      props:
        - bind: detail
          type: _types.structures.object
          fields: [{name: id, type: _types.basics.string, nullable: true, edit: false}]
`))
	c := &Checker{}
	c.checkPageSources("x.yaml", pi)
	mustContainRule(t, c.errs, "page-field-binding")
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires at least one action binding") {
		t.Fatalf("source without action not reported: %v", c.errs)
	}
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
      - {id: close, kind: views, summary: "close", views: {kind: close_page}, goto: $end}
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

func TestPageSourcesBidirectionalValid(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
sources:
  detail:
    actions:
      - {action: feature.pages.x.actions.load, from: returns, field: account}
    widgets: [detail]
actions:
  load:
    summary: "load"
    params: []
    returns: [{id: account, type: data.entities.account, description: "x"}]
    steps:
      - {id: call, kind: operations, summary: "call", operation: feature.flows.x.operations.get, output: [{id: account, type: data.entities.account}], goto: $end}
ui:
  body:
    - id: detail
      widget: _widgets.display.detail.variants.default
      props:
        - bind: detail
          type: data.entities.account
          fields: [{name: id, type: _types.basics.string, nullable: true, edit: false}]
`))
	c := &Checker{}
	c.checkPageSources("x.yaml", pi)
	if len(c.errs) != 0 {
		t.Fatalf("valid source reported: %v", c.errs)
	}
}

func TestPageSourcesRejectsWidgetNotListed(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
sources:
  detail:
    actions:
      - {action: feature.pages.x.actions.load, from: returns, field: account}
    widgets: [detail]
actions:
  load:
    summary: "load"
    params: []
    returns: [{id: account, type: data.entities.account, description: "x"}]
    steps:
      - {id: call, kind: operations, summary: "call", operation: feature.flows.x.operations.get, output: [{id: account, type: data.entities.account}], goto: $end}
ui:
  body:
    - id: detail
      widget: _widgets.display.detail.variants.default
      props:
        - bind: detail
          type: data.entities.account
          fields: [{name: id, type: _types.basics.string, nullable: true, edit: false}]
    - id: extra
      widget: _widgets.display.detail.variants.default
      props:
        - bind: detail
          type: data.entities.account
          fields: [{name: name, type: _types.basics.string, nullable: true, edit: false}]
`))
	c := &Checker{}
	c.checkPageSources("x.yaml", pi)
	mustContainRule(t, c.errs, "page-widget-binds")
	if !strings.Contains(strings.Join(c.errs, "\n"), "does not list") {
		t.Fatalf("unlisted widget not reported: %v", c.errs)
	}
}
