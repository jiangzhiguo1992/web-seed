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
				"inbound": []any{
					map[string]any{"action": "feature.pages.host.actions.open.steps.open", "value": "default"},
				},
				"outbound": []any{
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
				"inbound": []any{
					map[string]any{"action": "feature.pages.host.actions.open.steps.open", "value": "default"},
				},
				"outbound": []any{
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
				"inbound":  []any{map[string]any{"action": "*"}},
				"outbound": []any{map[string]any{"action": "index"}},
			},
		},
	}
	c := &Checker{pages: map[string]*pageInfo{pi.ID: pi}}
	c.checkPageRefs("source.yaml", pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "inbound * is only allowed for feature.pages.not_found") {
		t.Fatalf("wildcard inbound not reported: %v", c.errs)
	}
}

func TestPageIndexRefsMustPair(t *testing.T) {
	index := &pageInfo{ID: "feature.pages.index", InfoDoc: map[string]any{
		"routes": map[string]any{
			"inbound":  []any{map[string]any{"action": "index"}},
			"outbound": []any{map[string]any{"action": "index"}},
		},
	}}
	other := &pageInfo{ID: "feature.pages.other", InfoDoc: map[string]any{
		"routes": map[string]any{
			"inbound":  []any{map[string]any{"action": "index"}},
			"outbound": []any{map[string]any{"action": "index"}},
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
				"inbound":  []any{map[string]any{"action": "feature.pages.host.actions.open.steps.open", "value": "default"}},
				"outbound": []any{},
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
