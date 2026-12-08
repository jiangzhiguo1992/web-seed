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
    - {id: panel, widget: _widgets.feedback.alert.variants.default}
actions:
  go:
    summary: "go"
    params:
      - {id: q, type: _types.basics.string, nullable: false, description: "q"}
    steps:
      - {id: call, kind: operations, summary: "call", input: [{id: q, value: form.q, description: "q"}], output: [], errors: [], operation: feature.flows.x.operations.get, goto: $end}
`))
	c := &Checker{}
	c.checkPageWidgets("x.yaml", nil, pi)
	mustContainRule(t, c.errs, "page-field-refs")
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
