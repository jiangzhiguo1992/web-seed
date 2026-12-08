package check

import (
	"strings"
	"testing"
)

func TestPageInitsMustDeclarePageParams(t *testing.T) {
	pi := &pageInfo{
		ID: "feature.pages.x",
		Params: map[string]map[string]string{
			"default": {"id": "_types.customs.id"},
		},
		ParamRequired: map[string]map[string]bool{
			"default": {"id": true},
		},
		InitRefs: []string{"feature.pages.x.actions.load"},
		Actions: map[string]pageActionInfo{
			"load": {Params: []pageActionParam{}},
		},
	}
	c := &Checker{}
	c.checkPageInits("x.yaml", pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "init action must declare page param id") {
		t.Fatalf("missing init param not reported: %v", c.errs)
	}

	pi.Actions["load"] = pageActionInfo{Params: []pageActionParam{{ID: "id", Type: "_types.customs.id", Required: true}}}
	c.errs = nil
	c.checkPageInits("x.yaml", pi)
	if len(c.errs) != 0 {
		t.Fatalf("valid init params reported: %v", c.errs)
	}
}

func TestPageOutboundMustPointToCloseStep(t *testing.T) {
	pi := &pageInfo{
		ID: "feature.pages.dialog",
		Params: map[string]map[string]string{
			"default": {},
		},
		ParamRequired: map[string]map[string]bool{"default": {}},
		Returns: map[string]map[string]pageReturnInfo{
			"default": {"id": {Type: "_types.customs.id", Required: true}},
		},
		InfoDoc: map[string]any{
			"routes": map[string]any{
				"entry": []any{
					map[string]any{"action": "feature.pages.host.actions.open.steps.open", "value": "default"},
				},
				"exit": []any{
					map[string]any{"action": "feature.pages.dialog.actions.save.steps.close", "value": "default"},
				},
			},
		},
		Actions: map[string]pageActionInfo{
			"save": {Steps: []pageStepInfo{{
				ID: "close", Kind: "views", Views: pageStepView{Kind: "close_self"},
				Output: []pageStepOutput{{ID: "id", Type: "_types.customs.id"}},
			}}},
		},
	}
	host := &pageInfo{ID: "feature.pages.host", Actions: map[string]pageActionInfo{
		"open": {Steps: []pageStepInfo{{ID: "open", Kind: "views", Views: pageStepView{Kind: "open_page", Target: pi.ID}}}},
	}}
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi, host.ID: host}}
	c.checkPageRefs("dialog.yaml", pi)
	if len(c.errs) != 0 {
		t.Fatalf("valid outbound reported: %v", c.errs)
	}

	pi.Actions["save"] = pageActionInfo{Steps: []pageStepInfo{{
		ID: "close", Kind: "views", Views: pageStepView{Kind: "refresh"},
		Output: []pageStepOutput{{ID: "id", Type: "_types.customs.id"}},
	}}}
	c.errs = nil
	c.checkPageRefs("dialog.yaml", pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be kind=views close_self") {
		t.Fatalf("non-close outbound not reported: %v", c.errs)
	}
}

func TestPageContainerItemsMatchChildren(t *testing.T) {
	doc := map[string]any{
		"ui": map[string]any{
			"body": []any{
				map[string]any{
					"id":        "layout",
					"widget":    "_widgets.layout.flex.variants.column",
					"container": map[string]any{"scroll": "none", "overflow": "clip", "stretch": false, "items": []any{map[string]any{"id": "detail", "layout": "fill"}}},
					"children": []any{
						map[string]any{"id": "other", "widget": "_widgets.display.text.variants.body"},
					},
				},
			},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageWidgets("x.yaml", doc, pi)
	joined := strings.Join(c.errs, "\n")
	if !strings.Contains(joined, "container is missing child other") || !strings.Contains(joined, "container lists unknown child detail") {
		t.Fatalf("container mismatch not reported: %v", c.errs)
	}
}

func TestPageViewsOtherRequiresDescription(t *testing.T) {
	c := &Checker{}
	step := pageStepInfo{Kind: "views", Summary: "x", Views: pageStepView{Kind: "other"}, Goto: "$end"}
	c.checkPageViewStep("x.yaml", step, &pageInfo{ID: "feature.pages.x"}, "act", nil, 0)
	if !strings.Contains(strings.Join(c.errs, "\n"), "views.kind other requires description") {
		t.Fatalf("other without description not reported: %v", c.errs)
	}

	c.errs = nil
	step.Views.Description = "第三方地图控件打开"
	c.checkPageViewStep("x.yaml", step, &pageInfo{ID: "feature.pages.x"}, "act", nil, 0)
	if len(c.errs) != 0 {
		t.Fatalf("valid other view reported: %v", c.errs)
	}
}

func TestPageRefreshTargetRequiresOnRefreshed(t *testing.T) {
	doc := map[string]any{
		"ui": map[string]any{
			"body": []any{
				map[string]any{"id": "detail", "widget": "_widgets.display.detail.variants.default"},
			},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	step := pageStepInfo{ID: "refresh", Kind: "views", Summary: "refresh", Views: pageStepView{Kind: "refresh", Target: "feature.pages.x.ui.body.detail"}, Goto: "$end"}
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageViewStep("x.yaml", step, pi, "act", []pageStepInfo{step}, 0)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must declare on_refreshed") {
		t.Fatalf("refresh target without on_refreshed not reported: %v", c.errs)
	}

	c.errs = nil
	pi.Widgets["detail"] = pageWidgetInfo{ID: "detail", OnRefreshed: "feature.pages.x.actions.load"}
	c.checkPageViewStep("x.yaml", step, pi, "act", []pageStepInfo{step}, 0)
	if len(c.errs) != 0 {
		t.Fatalf("valid on_refreshed reported: %v", c.errs)
	}
}

func TestPageRefreshTargetMustBeWidgetPath(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", map[string]any{
		"ui": map[string]any{"body": []any{
			map[string]any{"id": "detail", "widget": "_widgets.display.detail.variants.default", "on_refreshed": "feature.pages.x.actions.load"},
		}},
	})
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	for _, target := range []string{"detail", "feature.routes.web-admin.account_list"} {
		c.errs = nil
		step := pageStepInfo{ID: "refresh", Kind: "views", Summary: "refresh", Views: pageStepView{Kind: "refresh", Target: target}, Goto: "$end"}
		c.checkPageViewStep("x.yaml", step, pi, "act", []pageStepInfo{step}, 0)
		if !strings.Contains(strings.Join(c.errs, "\n"), "must be a widget path from feature.pages") {
			t.Fatalf("refresh target %s not reported: %v", target, c.errs)
		}
	}
}

func TestPageOnRefreshedReferenceSatisfiesActionUse(t *testing.T) {
	const body = `
ui:
  body:
    - id: detail
      summary: "详情文案"
      widget: _widgets.display.text.variants.body
%s      props:
        - bind: info
          type: _types.structures.object
          fields:
            - { description: "页面名称", name: name, type: _types.basics.string, nullable: false }
actions:
  reload:
    summary: "重新加载"
    params: [ ]
    returns: [ ]
    steps:
      - { id: run, kind: providers, summary: "获取设备数据", input: [ ], output: [ ], errors: [ ], goto: $end }
`
	forbidden := "must be bound by exactly one trigger"
	refreshedDoc := buildTestPage(t, strings.Replace(body, "%s", "      on_refreshed: feature.pages.x.actions.reload\n", 1))
	pi := buildPageInfo("feature.pages.x", refreshedDoc)
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageWidgets("x.yaml", refreshedDoc, pi)
	if strings.Contains(strings.Join(c.errs, "\n"), forbidden) {
		t.Fatalf("on_refreshed reference must satisfy action use: %v", c.errs)
	}

	plainDoc := buildTestPage(t, strings.Replace(body, "%s", "", 1))
	pi = buildPageInfo("feature.pages.x", plainDoc)
	c = &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageWidgets("x.yaml", plainDoc, pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), forbidden) {
		t.Fatalf("unbound action not reported: %v", c.errs)
	}
}

func TestPageOnRefreshedMustBeFullActionRef(t *testing.T) {
	doc := buildTestPage(t, `
ui:
  body:
    - id: detail
      summary: "详情文案"
      widget: _widgets.display.text.variants.body
      on_refreshed: reload
      props:
        - bind: info
          type: _types.structures.object
          fields:
            - { description: "页面名称", name: name, type: _types.basics.string, nullable: false }
actions:
  reload:
    summary: "重新加载"
    params: [ ]
    returns: [ ]
    steps:
      - { id: run, kind: providers, summary: "获取设备数据", input: [ ], output: [ ], errors: [ ], goto: $end }
`)
	pi := buildPageInfo("feature.pages.x", doc)
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageWidgets("x.yaml", doc, pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be a full action ID of this page") {
		t.Fatalf("bare on_refreshed ref not reported: %v", c.errs)
	}
}

func TestPageOperationsErrorsMustCoverOperation(t *testing.T) {
	op := "feature.flows.x.operations.op"
	c := &Checker{
		pageFlowOps: map[string]pageFlowOp{
			op: {Errors: map[string]bool{"platform.errors.x.errors.E1": true, "platform.errors.x.errors.E2": true}},
		},
	}
	step := pageStepInfo{
		ID: "call", Kind: "operations", Summary: "x", Operation: op, Goto: "$end",
		Errors: []pageErrorInfo{{Code: "platform.errors.x.errors.E1", Show: "alert", Description: "x", Sources: []string{"self"}}},
	}
	c.checkPageOperationsStep("x.yaml", step, &pageInfo{ID: "feature.pages.x"}, "act", []pageStepInfo{step}, 0)
	if !strings.Contains(strings.Join(c.errs, "\n"), "error platform.errors.x.errors.E2 from operation") {
		t.Fatalf("missing operation error not reported: %v", c.errs)
	}
}

func TestPageOutboundRejectsNavigate(t *testing.T) {
	pi := &pageInfo{
		ID:            "feature.pages.source",
		Params:        map[string]map[string]string{"default": {}},
		ParamRequired: map[string]map[string]bool{"default": {}},
		InfoDoc: map[string]any{
			"routes": map[string]any{
				"entry": []any{
					map[string]any{"action": "feature.pages.host.actions.open.steps.open", "value": "default"},
				},
				"exit": []any{
					map[string]any{"action": "feature.pages.source.actions.go.steps.navigate", "value": "default"},
				},
			},
		},
		Actions: map[string]pageActionInfo{
			"go": {Steps: []pageStepInfo{{
				ID:    "navigate",
				Kind:  "views",
				Views: pageStepView{Kind: "navigate", Target: "feature.routes.web-admin.target"},
			}}},
		},
	}
	host := &pageInfo{ID: "feature.pages.host", Actions: map[string]pageActionInfo{
		"open": {Steps: []pageStepInfo{{ID: "open", Kind: "views", Views: pageStepView{Kind: "open_page", Target: pi.ID}}}},
	}}
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi, host.ID: host}}
	c.checkPageRefs("source.yaml", pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be kind=views close_self") {
		t.Fatalf("navigate outbound not reported: %v", c.errs)
	}
}

func TestPageWildcardInboundOnlyNotFound(t *testing.T) {
	pi := &pageInfo{
		ID:            "feature.pages.source",
		Params:        map[string]map[string]string{"default": {}},
		ParamRequired: map[string]map[string]bool{"default": {}},
		InfoDoc: map[string]any{
			"routes": map[string]any{
				"entry": []any{map[string]any{"action": "*"}},
				"exit":  []any{map[string]any{"action": "index"}},
			},
		},
	}
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageRefs("source.yaml", pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "entry * is only allowed for the declared not_found page") {
		t.Fatalf("wildcard inbound not reported: %v", c.errs)
	}
}

func TestPageFieldRefsRequiresEditableField(t *testing.T) {
	pi := buildPageInfo("feature.pages.x", buildTestPage(t, `
info: {name: x, summary: x}
ui:
  body:
    - id: form
      summary: "表单"
      widget: _widgets.input.form.variants.default
      props:
        - bind: form
          type: _types.structures.object
          fields:
            - {description: "邮箱", name: email, type: _types.basics.string, nullable: false, edit: true}
      triggers:
        - {event: click, action: feature.pages.x.actions.go, summary: "提交"}
sources:
  form:
    actions:
      - {action: feature.pages.x.actions.go, from: params}
    widgets:
      - ui.body.form
actions:
  go:
    summary: "go"
    params:
      - {id: q, type: _types.basics.string, nullable: false, description: "q"}
    steps:
      - {id: call, kind: operations, summary: "call", input: [{id: q, value: params.q, description: "q"}], output: [], errors: [], operation: feature.flows.x.operations.get, goto: $end}
`))
	c := &Checker{}
	c.checkPageWidgets("x.yaml", nil, pi)
	mustContainRule(t, c.errs, "page-field-refs")
}

func TestActionConsumesFormFieldAcceptsParams(t *testing.T) {
	for _, value := range []string{"params.email", "params.email.value"} {
		pi := &pageInfo{Actions: map[string]pageActionInfo{
			"submit": {Steps: []pageStepInfo{{Input: []pageStepInput{{Value: value}}}}},
		}}
		if !actionConsumesFormField(pi, "email") {
			t.Fatalf("%q must consume form field email", value)
		}
	}
	pi := &pageInfo{Actions: map[string]pageActionInfo{
		"submit": {Steps: []pageStepInfo{{Input: []pageStepInput{{Value: "form.email"}}}}},
	}}
	if actionConsumesFormField(pi, "email") {
		t.Fatal("form.email is not a step input source")
	}
}

func TestPageInboundMustListAllNavigationSteps(t *testing.T) {
	target := &pageInfo{
		ID:            "feature.pages.target",
		Params:        map[string]map[string]string{"default": {}},
		ParamRequired: map[string]map[string]bool{"default": {}},
		InfoDoc: map[string]any{"routes": map[string]any{
			"entry": []any{}, "exit": []any{},
		}},
	}
	source := &pageInfo{
		ID: "feature.pages.source",
		Actions: map[string]pageActionInfo{
			"open": {Steps: []pageStepInfo{{
				ID: "go", Kind: "views", Views: pageStepView{Kind: "navigate", Target: "feature.routes.web-admin.target"},
			}}},
		},
	}
	c := &Checker{
		pages:           map[string]*pageInfo{target.ID: target, source.ID: source},
		pageRouteByPage: map[string]string{target.ID: "feature.routes.web-admin.target"},
	}
	c.checkPageRefs("source.yaml", target)
	if !strings.Contains(strings.Join(c.errs, "\n"), "entry is missing step") {
		t.Fatalf("missing inbound not reported: %v", c.errs)
	}
}

func TestPageInboundMayOmitOptionalParams(t *testing.T) {
	target := &pageInfo{
		ID:            "feature.pages.target",
		Params:        map[string]map[string]string{"default": {"q": "_types.basics.string"}},
		ParamRequired: map[string]map[string]bool{"default": {}},
	}
	source := &pageInfo{
		ID: "feature.pages.source",
		Actions: map[string]pageActionInfo{
			"open": {Steps: []pageStepInfo{{
				ID: "go", Kind: "views", Views: pageStepView{Kind: "navigate", Target: "feature.routes.web-admin.target"},
			}}},
		},
		InfoDoc: map[string]any{"routes": map[string]any{
			"nav": []any{map[string]any{"action": "feature.pages.source.actions.open.steps.go", "target": "feature.routes.web-admin.target"}},
		}},
	}
	target.InfoDoc = map[string]any{"routes": map[string]any{
		"entry": []any{map[string]any{"action": source.ID + ".actions.open.steps.go", "value": "default"}},
		"exit":  []any{},
	}}
	c := &Checker{
		pages:           map[string]*pageInfo{target.ID: target, source.ID: source},
		pageRouteByPage: map[string]string{target.ID: "feature.routes.web-admin.target"},
	}
	c.checkPageRefs("source.yaml", target)
	if len(c.errs) != 0 {
		t.Fatalf("optional params omission reported: %v", c.errs)
	}
}

func TestPageOutboundMayOmitOptionalReturns(t *testing.T) {
	pi := &pageInfo{
		ID:     "feature.pages.target",
		Params: map[string]map[string]string{"default": {}},
		Returns: map[string]map[string]pageReturnInfo{
			"default": {"q": {Type: "_types.basics.string", Required: false}},
		},
		ParamRequired: map[string]map[string]bool{"default": {}},
		Actions: map[string]pageActionInfo{
			"close": {Steps: []pageStepInfo{{
				ID: "close", Kind: "views", Views: pageStepView{Kind: "close_self"},
			}}},
		},
	}
	pi.InfoDoc = map[string]any{"routes": map[string]any{
		"entry": []any{},
		"exit":  []any{map[string]any{"action": pi.ID + ".actions.close.steps.close", "value": "default"}},
	}}
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageRefs("target.yaml", pi)
	if len(c.errs) != 0 {
		t.Fatalf("optional returns omission reported: %v", c.errs)
	}
}

func TestPageErrorSourceMustBeStepOperation(t *testing.T) {
	c := &Checker{
		pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.a": {Errors: map[string]bool{"platform.errors.x.errors.E": true}},
			"feature.flows.x.operations.b": {},
		},
		errCodeSet: map[string]bool{"E": true},
	}
	step := pageStepInfo{
		ID: "call", Kind: "operations", Operation: "feature.flows.x.operations.a",
		Errors: []pageErrorInfo{{Code: "platform.errors.x.errors.E", Show: "toast", Sources: []string{"feature.flows.x.operations.b"}}},
	}
	c.checkPageOperationsStep("x.yaml", step, &pageInfo{ID: "feature.pages.x"}, "go", []pageStepInfo{step}, 0)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be a flow step") {
		t.Fatalf("foreign error source not reported: %v", c.errs)
	}
}

func TestPageIndexMustMatchRootRedirect(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.routes")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
redirects:
  - { from: /, to: /home }
not_found: feature.pages.missing
web-admin:
  - {id: account, path: /account, page: feature.pages.index}
`)
	pi := &pageInfo{ID: "feature.pages.index", InfoDoc: map[string]any{"routes": map[string]any{
		"entry": []any{map[string]any{"action": "index"}},
		"exit":  []any{map[string]any{"action": "index"}},
	}}}
	c := &Checker{root: root, pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkIndexPageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be the target of the \"/\" redirect") {
		t.Fatalf("index/root mismatch not reported: %v", c.errs)
	}
}

func TestPageIndexRefsMustPair(t *testing.T) {
	index := &pageInfo{ID: "feature.pages.index", InfoDoc: map[string]any{
		"routes": map[string]any{
			"entry": []any{map[string]any{"action": "index"}},
			"exit":  []any{map[string]any{"action": "index"}},
		},
	}}
	other := &pageInfo{ID: "feature.pages.other", InfoDoc: map[string]any{
		"routes": map[string]any{
			"entry": []any{map[string]any{"action": "index"}},
			"exit":  []any{map[string]any{"action": "index"}},
		},
	}}
	c := &Checker{pages: map[string]*pageInfo{index.ID: index, other.ID: other}}
	c.checkIndexPageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "index must be declared exactly once") {
		t.Fatalf("duplicate index not reported: %v", c.errs)
	}
}

func TestPageCloseSelfMustBeOutbound(t *testing.T) {
	pi := &pageInfo{
		ID:            "feature.pages.dialog",
		Params:        map[string]map[string]string{"default": {}},
		ParamRequired: map[string]map[string]bool{"default": {}},
		Returns:       map[string]map[string]pageReturnInfo{},
		InfoDoc: map[string]any{
			"routes": map[string]any{
				"entry": []any{map[string]any{"action": "feature.pages.host.actions.open.steps.open", "value": "default"}},
				"exit":  []any{},
			},
		},
		Actions: map[string]pageActionInfo{
			"cancel": {Steps: []pageStepInfo{{ID: "close", Kind: "views", Views: pageStepView{Kind: "close_self"}}}},
		},
	}
	host := &pageInfo{ID: "feature.pages.host", Actions: map[string]pageActionInfo{
		"open": {Steps: []pageStepInfo{{ID: "open", Kind: "views", Views: pageStepView{Kind: "open_page", Target: pi.ID}}}},
	}}
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi, host.ID: host}}
	c.checkPageRefs("dialog.yaml", pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "close_self step feature.pages.dialog.actions.cancel.steps.close must be listed") {
		t.Fatalf("missing close_self outbound not reported: %v", c.errs)
	}
}

func TestPageNavRequiresTargetEntry(t *testing.T) {
	target := &pageInfo{ID: "feature.pages.target", InfoDoc: map[string]any{"routes": map[string]any{"entry": []any{}, "exit": []any{}, "nav": []any{}, "overlay": []any{}}}}
	source := &pageInfo{
		ID: "feature.pages.source",
		Actions: map[string]pageActionInfo{"open": {Steps: []pageStepInfo{{
			ID: "go", Kind: "views", Views: pageStepView{Kind: "navigate", Target: "feature.routes.web-admin.target"},
		}}}},
		InfoDoc: map[string]any{"routes": map[string]any{
			"nav": []any{map[string]any{"action": "feature.pages.source.actions.open.steps.go", "target": "feature.routes.web-admin.target"}},
		}},
	}
	c := &Checker{pages: map[string]*pageInfo{target.ID: target, source.ID: source}, pageRouteByPage: map[string]string{target.ID: "feature.routes.web-admin.target"}}
	c.checkPageRefs("target.yaml", target)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must list the same action") {
		t.Fatalf("nav without target entry not reported: %v", c.errs)
	}
}
