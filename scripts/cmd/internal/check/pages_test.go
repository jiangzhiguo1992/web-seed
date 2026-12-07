package check

import (
	"fmt"
	"path/filepath"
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
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not declared in feature.topics") {
		t.Fatalf("undeclared broadcast not reported: %v", c.errs)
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
      children:
        - id: inner_layout
          widget: _widgets.layout.flex.variants.row
          container: flex
          children:
            - id: title_copy
              widget: _widgets.display.text.variants.body
              states:
                panel:
                  initial: hidden
                  effects:
                    on_changed: {hidden: [], shown: []}
                    description: {hidden: "隐藏", shown: "显示"}
              triggers:
                - {event: click, action: open, summary: "打开"}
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
	if _, ok := state.OnChanged["shown"]; !ok {
		t.Fatalf("state effects not parsed: %#v", state.OnChanged)
	}
}

func TestBuildPageInfoStopsAtWidgetDepthLimit(t *testing.T) {
	leaf := map[string]any{"id": "leaf", "widget": "_widgets.display.text.variants.body"}
	child := leaf
	for i := 0; i < pageMaxWidgetDepth+10; i++ {
		child = map[string]any{"id": fmt.Sprintf("flex_%d", i), "widget": "_widgets.layout.flex.variants.column", "container": []any{}, "children": []any{child}}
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

func TestPageRefsRejectUnknownSourcePage(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", map[string]any{"info": map[string]any{"routes": map[string]any{
		"inbound":  []any{map[string]any{"from": "feature.pages.missing.actions.open", "value": "default"}},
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
          - {error: platform.errors.common.errors.X, show: field, description: "", sources: [self]}
`))
	c := &Checker{}
	c.checkPageBinds("x.yaml", map[string]any{}, pi)
	mustContainRule(t, c.errs, "page-field-refs")
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires description") {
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
    returns: [{id: page, type: data.entities.x, value: step.load.output.page, description: "x"}]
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
    widgets: [ui.body.layout.children.detail]
actions:
  load:
    summary: "load"
    params: []
    returns: [{id: account, type: data.entities.account, value: step.call.output.account, description: "x"}]
    steps:
      - {id: call, kind: operations, summary: "call", operation: feature.flows.x.operations.get, input: [], output: [{id: account, type: data.entities.account, nullable: false}], errors: [], goto: $end}
ui:
  body:
    - id: layout
      widget: _widgets.layout.flex.variants.column
      container: [{id: detail, layout: "x"}]
      children:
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
    returns: [{id: account, type: data.entities.account, value: step.call.output.account, description: "x"}]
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

func TestPageRoutesRequireExactInputSignature(t *testing.T) {
	target := buildPageInfo("feature.pages.target", buildTestPage(t, `
info:
  name: target
  summary: "target"
  params:
    default:
      - {id: id, type: _types.customs.id, required: true, description: "id"}
ui:
  body:
    - {id: title, widget: _widgets.display.text.variants.body, props: [{bind: info, type: _types.structures.object, fields: [{description: "标题", name: summary, type: _types.basics.string, nullable: false, edit: false}]}]}
`))
	source := buildPageInfo("feature.pages.source", buildTestPage(t, `
info: {name: source, summary: "source"}
ui:
  body:
    - {id: open, widget: _widgets.action.button.variants.primary, triggers: [{event: click, action: feature.pages.source.actions.open, summary: "open"}]}
actions:
  open:
    summary: "open"
    params: []
    returns: []
    steps:
      - id: open
        kind: views
        summary: "open"
        input: [{id: id, value: route.params.id, description: "id"}, {id: extra, value: query.extra, description: "extra"}]
        output: []
        errors: []
        views: {kind: open_page, target: feature.pages.target}
        goto: $end
`))
	target.InfoDoc["routes"] = map[string]any{"inbound": []any{map[string]any{"from": "feature.pages.source.actions.open", "value": "default"}}, "outbound": []any{}}
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.target": target,
		"feature.pages.source": source,
	}}
	c.checkPageRefs("x.yaml", target)
	mustContainRule(t, c.errs, "page-refs")
}

func TestPageRoutesRequireExactOutputSignature(t *testing.T) {
	dialog := buildPageInfo("feature.pages.dialog", buildTestPage(t, `
info:
  name: dialog
  summary: "dialog"
  params: {default: []}
  returns:
    default:
      - {id: id, type: _types.customs.id, required: true, description: "id"}
ui:
  body:
    - {id: title, widget: _widgets.display.text.variants.body, props: [{bind: info, type: _types.structures.object, fields: [{description: "标题", name: summary, type: _types.basics.string, nullable: false, edit: false}]}]}
`))
	host := buildPageInfo("feature.pages.host", buildTestPage(t, `
info: {name: host, summary: "host"}
ui:
  body:
    - {id: open, widget: _widgets.action.button.variants.primary, triggers: [{event: click, action: feature.pages.host.actions.open, summary: "open"}]}
actions:
  open:
    summary: "open"
    params: []
    returns: []
    steps:
      - id: open
        kind: views
        summary: "open"
        input: []
        output: [{id: id, type: _types.customs.id, nullable: false}, {id: extra, type: _types.basics.string, nullable: true}]
        errors: []
        views: {kind: open_page, target: feature.pages.dialog}
        goto: $end
`))
	dialog.InfoDoc["routes"] = map[string]any{"inbound": []any{}, "outbound": []any{map[string]any{"to": "feature.pages.host.actions.open", "value": "default"}}}
	c := &Checker{pages: map[string]*pageInfo{
		"feature.pages.dialog": dialog,
		"feature.pages.host":   host,
	}}
	c.checkPageRefs("x.yaml", dialog)
	mustContainRule(t, c.errs, "page-refs")
}

func TestPageActionReturnsRequireStepOutput(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
actions:
  submit:
    summary: "x"
    params: []
    returns:
      - {id: account, type: data.entities.account, value: step.call.output.account, nullable: false, description: "x"}
    steps:
      - {id: call, kind: content_provider, summary: "x", input: [], output: [{id: account, type: data.entities.account, nullable: false}], errors: [], goto: $end}
`))
	c := &Checker{}
	c.checkPageActionReturns("x.yaml", "submit", pi.Actions["submit"])
	if len(c.errs) != 0 {
		t.Fatalf("valid return reported: %v", c.errs)
	}

	pi.Actions["submit"].Returns[0].Value = "step.ghost.output.account"
	c.errs = nil
	c.checkPageActionReturns("x.yaml", "submit", pi.Actions["submit"])
	mustContainRule(t, c.errs, "page-returns")
}

func TestPageWhenExprMustReferenceBranchInput(t *testing.T) {
	c := &Checker{}
	step := pageStepInfo{
		ID:    "check",
		Kind:  "when",
		Input: []pageStepInput{{ID: "x", Value: "params.x"}},
		When:  []pageStepWhen{{Input: "x", Expr: "input.y != ''", Goto: "$end"}},
	}
	c.checkPageWhenStep("x.yaml", step, map[string]int{"check": 0, "$end": 1}, 0)
	mustContainRule(t, c.errs, "page-action-steps")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must reference input.x") {
		t.Fatalf("missing branch reference error: %v", c.errs)
	}
}

func TestClosePageInputMustBeReturn(t *testing.T) {
	target := &pageInfo{
		ID:      "feature.pages.dialog",
		Returns: map[string]map[string]pageReturnInfo{"default": {"id": {Type: "_types.customs.id", Required: true}}},
	}
	c := &Checker{}
	c.checkStepReturnsByOutputs("x.yaml", target, []pageStepOutput{{ID: "id", Type: "_types.customs.id"}},
		[]pageStepInput{{ID: "other", Value: "params.other"}}, true, nil, "", nil, 0)
	mustContainRule(t, c.errs, "page-returns")
}

func TestDefaultTypeMismatch(t *testing.T) {
	c := &Checker{}
	c.checkDefaultType("x.yaml", "text", "_types.basics.integer.32")
	mustContainRule(t, c.errs, "schema.type")
}

func TestPageStructureRequiresWidgets(t *testing.T) {
	c := &Checker{}
	c.checkPageWidgets("x.yaml", map[string]any{}, &pageInfo{})
	mustContainRule(t, c.errs, "page-structure")
}

func TestPageStepInputSourceRoots(t *testing.T) {
	pi := &pageInfo{
		Actions: map[string]pageActionInfo{"submit": {}},
		Params:  map[string]map[string]string{"default": {"id": "_types.basics.string"}},
		Topics:  []pageTopicRef{{ID: "t", Consumer: "feature.pages.x.actions.listen"}},
	}
	c := &Checker{
		topicsLoaded:  true,
		topicRegistry: map[string]*topicInfo{"t": {ID: "t", Payload: map[string]string{"id": "_types.basics.string"}}},
	}
	for _, tc := range []struct {
		name  string
		input pageStepInput
		want  string
	}{
		{"missing params", pageStepInput{ID: "id", Value: "params.missing"}, "unknown action param missing"},
		{"missing route param", pageStepInput{ID: "id", Value: "route.params.missing"}, "unknown route param missing"},
		{"topic outside consumer", pageStepInput{ID: "id", Value: "topic.id"}, "outside a topic consumer action"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.errs = nil
			c.checkPageStepInputSource("x.yaml", tc.input, pi, "submit")
			if !strings.Contains(strings.Join(c.errs, "\n"), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, c.errs)
			}
		})
	}
}

func TestPageTopicPayloadTypeMismatch(t *testing.T) {
	pi := &pageInfo{
		Actions: map[string]pageActionInfo{"broadcast": {Params: []pageActionParam{{ID: "id", Type: "_types.basics.integer.32"}}}},
	}
	c := &Checker{
		topicsLoaded:  true,
		topicRegistry: map[string]*topicInfo{"t": {ID: "t", Payload: map[string]string{"id": "_types.basics.string"}, PayloadRequired: map[string]bool{"id": true}}},
	}
	step := pageStepInfo{ID: "broadcast", Kind: "broadcasts", Broadcast: "t", Input: []pageStepInput{{ID: "id", Value: "params.id"}}}
	c.checkPageBroadcastStep("x.yaml", step, pi, "broadcast", nil, 0)
	joined := strings.Join(c.errs, "\n")
	if !strings.Contains(joined, "does not match payload id type") {
		t.Fatalf("missing type mismatch: %v", c.errs)
	}
}

func TestPageWhenUndeclaredInputReportsOnce(t *testing.T) {
	c := &Checker{}
	step := pageStepInfo{
		ID:   "branch",
		Kind: "when",
		When: []pageStepWhen{{Input: "x", Expr: `input.x == "y"`, Goto: "$end"}},
		Goto: "$end",
	}
	c.checkPageWhenStep("x.yaml", step, map[string]int{"branch": 0}, 0)
	joined := strings.Join(c.errs, "\n")
	if strings.Count(joined, "is not declared") != 1 {
		t.Fatalf("want one undeclared error, got %v", c.errs)
	}
}

func TestPageTopicInputUnknownPayload(t *testing.T) {
	pi := &pageInfo{
		Topics: []pageTopicRef{{ID: "t", Consumer: "feature.pages.x.actions.listen"}},
	}
	c := &Checker{
		topicsLoaded:  true,
		topicRegistry: map[string]*topicInfo{"t": {ID: "t", Payload: map[string]string{"id": "_types.basics.string"}}},
	}
	c.checkPageStepInputSource("x.yaml", pageStepInput{ID: "id", Value: "topic.missing"}, pi, "listen")
	if !strings.Contains(strings.Join(c.errs, "\n"), "unknown topic payload missing") {
		t.Fatalf("missing payload error: %v", c.errs)
	}
}

func TestPageOperationInputTypeMismatch(t *testing.T) {
	pi := &pageInfo{
		Actions: map[string]pageActionInfo{
			"submit": {Params: []pageActionParam{{ID: "id", Type: "_types.basics.integer.32"}}},
		},
	}
	c := &Checker{
		pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.go": {
				ID:     "feature.flows.x.operations.go",
				Params: map[string]string{"id": "_types.basics.string"},
			},
		},
	}
	step := pageStepInfo{
		ID: "call", Kind: "operations", Operation: "feature.flows.x.operations.go",
		Input: []pageStepInput{{ID: "id", Value: "params.id"}},
	}
	c.checkPageOperationsStep("x.yaml", step, pi, "submit", nil, 0)
	if !strings.Contains(strings.Join(c.errs, "\n"), "does not match operation param id type") {
		t.Fatalf("missing type mismatch: %v", c.errs)
	}
}

func TestPageOperationMissingRequiredInput(t *testing.T) {
	c := &Checker{
		pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.go": {
				ID:            "feature.flows.x.operations.go",
				Params:        map[string]string{"id": "_types.basics.string"},
				ParamRequired: map[string]bool{"id": true},
				Protocols:     []string{"cap.protocols.http.x.paths./go.post"},
			},
		},
	}
	step := pageStepInfo{ID: "call", Kind: "operations", Operation: "feature.flows.x.operations.go"}
	c.checkPageOperationsStep("x.yaml", step, &pageInfo{Actions: map[string]pageActionInfo{}}, "submit", nil, 0)
	if !strings.Contains(strings.Join(c.errs, "\n"), "missing required input id") {
		t.Fatalf("missing required input error: %v", c.errs)
	}
}

func TestPageTopicInputDefaultType(t *testing.T) {
	pi := &pageInfo{
		Topics: []pageTopicRef{{ID: "t", Consumer: "feature.pages.x.actions.listen"}},
	}
	c := &Checker{
		topicsLoaded:  true,
		topicRegistry: map[string]*topicInfo{"t": {ID: "t", Payload: map[string]string{"id": "_types.basics.integer.32"}}},
	}
	in := pageStepInput{ID: "id", Value: "topic.id", Default: "x"}
	c.checkPageStepInputDefault("x.yaml", in, pi, "listen", nil, 0)
	mustContainRule(t, c.errs, "schema.type")
}

func TestPageOperationOptionalInput(t *testing.T) {
	c := &Checker{
		pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.go": {
				ID:            "feature.flows.x.operations.go",
				Params:        map[string]string{"id": "_types.basics.string"},
				ParamRequired: map[string]bool{"id": false},
				Protocols:     []string{"cap.protocols.http.x.paths./go.post"},
			},
		},
	}
	step := pageStepInfo{ID: "call", Kind: "operations", Operation: "feature.flows.x.operations.go"}
	c.checkPageOperationsStep("x.yaml", step, &pageInfo{Actions: map[string]pageActionInfo{}}, "submit", nil, 0)
	if len(c.errs) != 0 {
		t.Fatalf("optional input reported required: %v", c.errs)
	}
}

func TestLoadPageFlowOpsParamRequired(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	ops := c.loadPageFlowOps()
	op, ok := ops["feature.flows.account.operations.create"]
	if !ok {
		t.Fatal("account create operation not loaded")
	}
	if !op.ParamRequired["number"] {
		t.Errorf("number should be required when default is absent")
	}
	if op.ParamRequired["user_id"] {
		t.Errorf("user_id should be optional because default: null is declared")
	}
}

func TestPageWidgetSummaryRequired(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{
		"id": "feature.pages.x", "summary": "x", "schema_version": 1, "stability": "draft", "do_not": []any{},
		"info": map[string]any{"name": "x", "summary": "x", "params": map[string]any{}, "returns": map[string]any{}, "routes": map[string]any{"inbound": []any{}, "outbound": []any{}}, "topics": []any{}, "inits": []any{}},
		"ui":   map[string]any{"body": []any{map[string]any{"id": "x", "widget": "_widgets.display.text.variants.body"}}},
	}
	c.validateDoc(doc, schema.Fields, "x.yaml")
	joined := strings.Join(c.errs, "\n")
	if !strings.Contains(joined, "ui.body[0]") || !strings.Contains(joined, `missing required field "summary"`) || !strings.Contains(joined, "schema.required") {
		t.Fatalf("missing widget summary required error: %v", c.errs)
	}
}

func TestActionReturnProducedUsesValue(t *testing.T) {
	action := pageActionInfo{
		Returns: []pageActionReturn{{ID: "view", Value: "step.call.output.account"}},
		Steps:   []pageStepInfo{{ID: "call", Output: []pageStepOutput{{ID: "account"}}}},
	}
	if !actionReturnProduced(action, "view") {
		t.Fatal("return value should resolve to step output")
	}
	action.Returns = []pageActionReturn{{ID: "account", Value: "step.call.output.missing"}}
	if actionReturnProduced(action, "account") {
		t.Fatal("return id must not be used as output name")
	}
}

func TestPageSourceRootTypeUsesParamField(t *testing.T) {
	pi := &pageInfo{
		Sources: map[string]pageSourceInfo{
			"form": {Actions: []pageSourceAction{{Action: "feature.pages.x.actions.update", From: "params", Field: "extra"}}},
		},
		Actions: map[string]pageActionInfo{
			"update": {Params: []pageActionParam{{ID: "extra", Type: "_types.basics.json"}}},
		},
	}
	if got := (&Checker{}).pageSourceRootType("form", pi); got != "_types.basics.json" {
		t.Fatalf("source root type = %q, want json", got)
	}
}

func TestPageStepInputTypeResolvesStepOutput(t *testing.T) {
	pi := &pageInfo{Actions: map[string]pageActionInfo{"submit": {}}}
	steps := []pageStepInfo{{ID: "call", Output: []pageStepOutput{{ID: "id", Type: "_types.customs.id"}}}}
	in := pageStepInput{ID: "id", Value: "step.call.output.id"}
	if got := (&Checker{}).pageStepInputType(in, pi, "submit", steps, 1); got != "_types.customs.id" {
		t.Fatalf("step input type = %q", got)
	}
	if got := (&Checker{}).pageStepInputType(in, pi, "submit", steps, 0); got != "" {
		t.Fatalf("same-step output should not resolve, got %q", got)
	}
}

func TestPageWidgetPropsFieldDuplicateAcrossProps(t *testing.T) {
	pi := &pageInfo{
		Sources: map[string]pageSourceInfo{
			"detail": {Actions: []pageSourceAction{{Action: "feature.pages.x.actions.load", From: "returns", Field: "page"}}},
		},
		Actions: map[string]pageActionInfo{
			"load": {Returns: []pageActionReturn{{ID: "page", Type: "data.entities.x"}}},
		},
		FormFields: map[string]bool{},
	}
	w := pageWidgetInfo{
		ID: "x",
		Props: []pageProp{
			{Bind: "detail", Type: "data.entities.x", Fields: []pagePropField{{Name: "id", Type: "_types.basics.string"}}},
			{Bind: "detail", Type: "data.entities.x", Fields: []pagePropField{{Name: "id", Type: "_types.basics.string"}}},
		},
	}
	c := &Checker{}
	c.checkWidgetProps("x.yaml", "ui.body.x", w, pi)
	mustContainRule(t, c.errs, "page-widget-shape")
}

func TestResolveTypeFieldNullableUsesExplicitNullable(t *testing.T) {
	c := &Checker{entities: map[string]*entityInfo{
		"data.entities.x": {Fields: []entityFieldInfo{{Name: "note", Type: "_types.basics.string", Nullable: true, HasNullable: true}}},
	}}
	if nullable, known := c.resolveTypeFieldNullable("data.entities.x", "note"); !known || !nullable {
		t.Fatalf("explicit nullable not used: nullable=%v known=%v", nullable, known)
	}
}

func TestPageReturnMustCoverNullableStepOutput(t *testing.T) {
	action := pageActionInfo{
		Returns: []pageActionReturn{{ID: "value", Type: "_types.basics.string", Value: "step.call.output.value", Nullable: false}},
		Steps: []pageStepInfo{{
			ID:     "call",
			Output: []pageStepOutput{{ID: "value", Type: "_types.basics.string", Nullable: true}},
		}},
	}
	c := &Checker{}
	c.checkPageActionReturns("x.yaml", "load", action)
	mustContainRule(t, c.errs, "page-returns")
}

func TestPageInfoParamDefaultMustMatchNullable(t *testing.T) {
	doc := map[string]any{
		"info": map[string]any{
			"name": "x", "summary": "x",
			"params": map[string]any{
				"default": []any{map[string]any{
					"id": "id", "type": "_types.basics.string",
					"required": false, "nullable": false, "default": nil,
					"description": "x",
				}},
			},
			"returns": map[string]any{},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	pi.ParamsUsed["default"] = true
	c := &Checker{valueTypes: testValueTypes()}
	c.checkPagePageParams("x.yaml", doc, pi)
	mustContainRule(t, c.errs, "schema.type")
}

func TestPageTargetNullableReturnRequiresNullableOutput(t *testing.T) {
	target := &pageInfo{
		ID: "feature.pages.dialog",
		Returns: map[string]map[string]pageReturnInfo{
			"default": {"value": {Type: "_types.basics.string", Required: true, Nullable: true}},
		},
	}
	c := &Checker{}
	c.checkStepReturnsByOutputs("x.yaml", target,
		[]pageStepOutput{{ID: "value", Type: "_types.basics.string", Nullable: false}}, nil, true, nil, "", nil, 0)
	mustContainRule(t, c.errs, "page-returns")
}
