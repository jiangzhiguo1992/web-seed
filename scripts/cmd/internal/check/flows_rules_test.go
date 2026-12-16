package check

import (
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
)

func validFlowYAML() string {
	return `id: feature.flows.x
summary: "x"
owner_client: platform.registry.clients.web
schema_version: 1
stability: draft
do_not: ["x"]
info:
  pages: [ feature.pages.x ]
  protocols: [ cap.protocols.http.x.paths.admin.v1.x.post ]
  pipelines:
    - id: main
      summary: "x"
      path:
        - { operation: create }
operations:
  - id: create
    summary: "x"
    params:
      - { id: id, type: _types.customs.id, description: "x" }
    returns:
      - { id: result, type: _types.basics.string, value: feature.flows.x.operations.create.steps.create.output.result, nullable: false, description: "x" }
      - { id: err, type: error, value: '*', nullable: false, description: "x" }
    steps:
      - id: create
        summary: "x"
        kind: backend
        input:
          - { id: id, value: params.id, description: "x" }
        output:
          - { id: result, type: _types.basics.string, nullable: false, description: "x" }
        errors: []
        protocol: cap.protocols.http.x.paths.admin.v1.x.post
        rules:
          - { rule: feature.flows.x.rules.r1, implemented_by: [ cap.services.x.services.create.steps.create ] }
        goto: $end
    implemented_by: [ feature.pages.x.actions.submit.steps.call ]
rules:
  - id: r1
    summary: "x"
    used_by: [ cap.services.x.services.create.steps.create, feature.flows.x.operations.create.steps.create ]
`
}

func validFlowPageYAML() string {
	return `id: feature.pages.x
summary: "x"
page: { name: x, presentation: route }
ui:
  body:
    - { id: submit_form, widget: form, props: { fields: [ id ] }, triggers: [ { on: submit, action: submit } ] }
  fields:
    - id: id
      widget: string
      bind:
        write: form.id
        mode: write
        to: [ { widget: submit_form, prop: fields } ]
actions:
  submit:
    summary: "提交"
    params: []
    returns: []
    steps:
      - id: call
        kind: operations
        summary: "调用创建接口"
        input:
          - { id: id, value: form.id, description: "id" }
        output: [ ]
        errors: [ ]
        operation: feature.flows.x.operations.create
        goto: $end
`
}

func newFlowChecker(t *testing.T, flow, page string) *Checker {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "scripts/cmd/.keep", "")
	copyMeta(t, root, "feature.flows")
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/pages/x.yaml", page)
	writeCapFile(t, root, "contracts/features/flows/x.yaml", flow)
	c := &Checker{
		root: root,
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.paths.admin.v1.x.post": {
				Path: "/x", Method: "post", Service: "cap.services.x.services.create",
				Statuses:    map[int]bool{201: true},
				Query:       map[string]bool{"id": true, "name": true},
				UsedBy:      []string{"feature.pages.x"},
				OwnerClient: "platform.registry.clients.web",
			},
		},
		pageParamTypes: map[string]map[string]string{
			"cap.services.x.services.create": {"id": "_types.customs.id"},
		},
		methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.create": {"result": {typ: "_types.basics.string"}},
		},
		serviceStepRules: map[string]map[string]bool{
			"cap.services.x.services.create.steps.create": {"feature.flows.x.rules.r1": true},
		},
		serviceStepErrors: map[string]map[string]bool{
			"cap.services.x.services.create.steps.create": {},
		},
		serviceErrorClosure: map[string]map[string]bool{
			"cap.services.x.services.create": {},
		},
		errorUsedBy: map[string][]i18nusage.Ref{},
	}
	c.pages = nil
	c.errs = nil
	c.checkFeatureFlows()
	return c
}

func reloadFlow(t *testing.T, c *Checker, flow string) {
	writeCapFile(t, c.root, "contracts/features/flows/x.yaml", flow)
	c.pages = nil
	c.errs = nil
	c.checkFeatureFlows()
}

func mustReplace(t *testing.T, s, old, new string) string {
	t.Helper()
	if !strings.Contains(s, old) {
		t.Fatalf("fixture anchor %q not found", old)
	}
	return strings.Replace(s, old, new, 1)
}

func TestFlowValid(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	if len(c.errs) != 0 {
		t.Fatalf("valid flow reported: %v", c.errs)
	}
}

func TestFlowParamValueGrammar(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "value: params.id", "value: operation.input.id"))
	mustContainRule(t, c.errs, "flow-step-io")
}

func TestFlowOperationAndRuleUsedBy(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "implemented_by: [ feature.pages.x.actions.submit.steps.call ]", "implemented_by: [ feature.pages.other ]"))
	mustContainRule(t, c.errs, "flow-operation-used-by")

	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "used_by: [ cap.services.x.services.create.steps.create, feature.flows.x.operations.create.steps.create ]", "used_by: [ feature.flows.x.operations.other ]"))
	mustContainRule(t, c.errs, "flow-rule-anchor")
}

func TestFlowBackendRuleAnchor(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "implemented_by: [ cap.services.x.services.create.steps.create ]", "implemented_by: [ cap.services.x.services.create.steps.other ]"))
	mustContainRule(t, c.errs, "flow-operation-rule-anchor")
}

func TestFlowRulesClosureIncludesOtherFlows(t *testing.T) {
	c := &Checker{
		serviceRules: map[string]map[string]bool{
			"cap.services.x.services.create": {
				"feature.flows.x.rules.r1":     true,
				"feature.flows.other.rules.r2": true,
			},
		},
	}
	flowRuleIDs := map[string]bool{
		"feature.flows.x.rules.r1":     true,
		"feature.flows.other.rules.r2": true,
	}
	closure := map[string]bool{"cap.services.x.services.create": true}
	steps := []flowStep{{
		ID: "create", Kind: "backend",
		Rules: []flowOperationRule{{
			Rule:          "feature.flows.x.rules.r1",
			ImplementedBy: []string{"cap.services.x.services.create"},
		}},
	}}
	c.checkFlowOperationRules("x.operations.create", steps, closure, flowRuleIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "feature.flows.other.rules.r2") {
		t.Fatalf("cross-flow rule must be required in step.rules: %v", c.errs)
	}

	c.errs = nil
	steps[0].Rules = append(steps[0].Rules, flowOperationRule{
		Rule:          "feature.flows.other.rules.r2",
		ImplementedBy: []string{"cap.services.x.services.create"},
	})
	c.checkFlowOperationRules("x.operations.create", steps, closure, flowRuleIDs)
	if len(c.errs) != 0 {
		t.Fatalf("cross-flow rule in step.rules reported: %v", c.errs)
	}
}

func TestFlowBackendRuleListsAreOrderInsensitive(t *testing.T) {
	c := &Checker{
		serviceStepRules: map[string]map[string]bool{
			"cap.services.x.services.create.steps.a": {"feature.flows.x.rules.r1": true},
			"cap.services.x.services.create.steps.b": {"feature.flows.x.rules.r1": true},
		},
	}
	steps := []flowStep{{
		ID:   "create",
		Kind: "backend",
		Rules: []flowOperationRule{{
			Rule:          "feature.flows.x.rules.r1",
			ImplementedBy: []string{"cap.services.x.services.create.steps.b", "cap.services.x.services.create.steps.a"},
		}},
	}}
	closure := map[string]bool{"cap.services.x.services.create": true}
	c.checkFlowOperationRules("x.operations.create", steps, closure, map[string]bool{"feature.flows.x.rules.r1": true})
	if len(c.errs) != 0 {
		t.Fatalf("order should not matter: %v", c.errs)
	}
}

func TestFlowBackendRuleImplementedByMustListAllDirectImplementations(t *testing.T) {
	c := &Checker{
		serviceStepRules: map[string]map[string]bool{
			"cap.services.x.services.create.steps.a": {"feature.flows.x.rules.r1": true},
			"cap.services.x.services.create.steps.b": {"feature.flows.x.rules.r1": true},
		},
	}
	steps := []flowStep{{
		ID:   "create",
		Kind: "backend",
		Rules: []flowOperationRule{{
			Rule:          "feature.flows.x.rules.r1",
			ImplementedBy: []string{"cap.services.x.services.create.steps.a"},
		}},
	}}
	closure := map[string]bool{"cap.services.x.services.create": true}
	c.checkFlowOperationRules("x.operations.create", steps, closure, map[string]bool{"feature.flows.x.rules.r1": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "must equal direct implementations") {
		t.Fatalf("missing direct implementation list error: %v", c.errs)
	}
}

func TestFlowRuleUsageIsGlobal(t *testing.T) {
	owners := map[string]string{"feature.flows.x.rules.r1": "contracts/features/flows/x.yaml"}
	c := &Checker{}
	c.checkFlowRuleUsage(owners, map[string]bool{"feature.flows.x.rules.r1": true})
	if len(c.errs) != 0 {
		t.Fatalf("rule used by another flow reported: %v", c.errs)
	}
	c.checkFlowRuleUsage(owners, map[string]bool{})
	mustContainRule(t, c.errs, "flow-rule-usage")
}

func validFrontendFlowYAML() string {
	return `id: feature.flows.x
summary: "x"
owner_client: platform.registry.clients.web
schema_version: 1
stability: draft
do_not: ["x"]
info:
  pages: [ feature.pages.x ]
  protocols: [ cap.protocols.http.x.paths.admin.v1.x.post ]
  pipelines:
    - id: main
      summary: "x"
      path:
        - { operation: create }
operations:
  - id: create
    summary: "x"
    params:
      - { id: name, type: _types.basics.string, description: "x" }
    returns:
      - { id: err, type: error, value: '*', nullable: false, description: "x" }
    steps:
      - id: validateForm
        summary: "x"
        kind: frontend
        input:
          - { id: name, value: params.name, description: "x" }
        output: []
        errors: []
        rules:
          - { rule: feature.flows.x.rules.r1, implemented_by: [ self ] }
        goto: create
      - id: create
        summary: "x"
        kind: backend
        input:
          - { id: name, value: params.name, description: "x" }
        output: []
        errors: []
        protocol: cap.protocols.http.x.paths.admin.v1.x.post
        rules:
          - { rule: feature.flows.x.rules.r2, implemented_by: [ cap.services.x.services.create.steps.create ] }
        goto: $end
    implemented_by: [ feature.pages.x.actions.submit.steps.call ]
rules:
  - id: r1
    summary: "x"
    used_by: [ feature.flows.x.operations.create.steps.validateForm ]
  - id: r2
    summary: "x"
    used_by: [ cap.services.x.services.create.steps.create, feature.flows.x.operations.create.steps.create ]
`
}

func validFrontendPageYAML() string {
	return `id: feature.pages.x
summary: "x"
page: { name: x, presentation: route }
actions:
  submit:
    summary: "提交"
    params: []
    returns: []
    steps:
      - id: call
        kind: operations
        summary: "调用创建接口"
        input:
          - { id: name, value: form.name, description: "name" }
        output: [ ]
        errors: [ ]
        operation: feature.flows.x.operations.create
        goto: $end
`
}

func TestFlowFrontendRule(t *testing.T) {
	c := newFlowChecker(t, validFrontendFlowYAML(), validFrontendPageYAML())
	c.pageParamTypes["cap.services.x.services.create"] = map[string]string{"name": "_types.basics.string"}
	c.serviceStepRules["cap.services.x.services.create.steps.create"] = map[string]bool{"feature.flows.x.rules.r2": true}
	c.errs = nil
	c.pages = nil
	c.checkFeatureFlows()
	if len(c.errs) != 0 {
		t.Fatalf("valid frontend flow reported: %v", c.errs)
	}

	reloadFlow(t, c, mustReplace(t, validFrontendFlowYAML(), "          - { rule: feature.flows.x.rules.r1, implemented_by: [ self ] }", "          - { rule: feature.flows.x.rules.r1, implemented_by: [ cap.services.x.services.create.steps.create ] }"))
	c.pageParamTypes["cap.services.x.services.create"] = map[string]string{"name": "_types.basics.string"}
	c.serviceStepRules["cap.services.x.services.create.steps.create"] = map[string]bool{"feature.flows.x.rules.r2": true}
	c.errs = nil
	c.pages = nil
	c.checkFeatureFlows()
	mustContainRule(t, c.errs, "flow-operation-rule-anchor")

}

func TestFlowStepErrors(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	proto := "cap.protocols.http.x.paths.admin.v1.x.post"
	op := c.httpOps[proto]
	op.StatusErrors = map[int]map[string]bool{201: {"platform.errors.base.errors.COMMON_INTERNAL": true}}
	c.httpOps[proto] = op
	c.errCodeSet = map[string]bool{"COMMON_INTERNAL": true}
	c.pages = nil
	c.errs = nil
	c.checkFeatureFlows()
	mustContainRule(t, c.errs, "flow-step-errors")

	c.errorUsedBy = map[string][]i18nusage.Ref{"platform.errors.base.errors.COMMON_INTERNAL": {{ID: "wrong", Count: 1}}}
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "        errors: []", "        errors: [ { error: platform.errors.base.errors.COMMON_INTERNAL, sources: [ 'cap.protocols.http.x.paths.admin.v1.x.post.response.201' ] } ]"))
	c.errCodeSet = map[string]bool{"COMMON_INTERNAL": true}
	op = c.httpOps[proto]
	op.StatusErrors = map[int]map[string]bool{201: {"platform.errors.base.errors.COMMON_INTERNAL": true}}
	c.httpOps[proto] = op
	c.errorUsedBy = map[string][]i18nusage.Ref{"platform.errors.base.errors.COMMON_INTERNAL": {{ID: "wrong", Count: 1}}}
	c.errs = nil
	c.checkErrorUsedBy()
	mustContainRule(t, c.errs, "error-used-by")
}

func TestFlowDataBoundaryTextIsProse(t *testing.T) {
	c := &Checker{}
	c.scanDataRefs("x.yaml", "", map[string]any{
		"text": "data.tables.account 只出现在软约束正文",
	})
	if len(c.errs) != 0 {
		t.Fatalf("rule text must be treated as prose: %v", c.errs)
	}
}

func TestPageActionAndFieldRules(t *testing.T) {
	c := &Checker{ruleIDSet: map[string]bool{}, errCodeSet: map[string]bool{}}
	c.pageFlowOps = map[string]pageFlowOp{
		"feature.flows.x.operations.go": {ID: "feature.flows.x.operations.go", Errors: map[string]bool{"platform.errors.x.errors.NOPE": true}},
	}
	lifecycleDoc := map[string]any{
		"actions": map[string]any{
			"submit": map[string]any{
				"summary": "submit",
				"steps": []any{map[string]any{
					"id": "call", "kind": "operations", "summary": "call",
					"operation": "feature.flows.x.operations.go", "goto": "$end",
					"errors": []any{map[string]any{"error": "platform.errors.x.errors.NOPE", "show": "toast"}},
				}},
			},
		},
	}
	c.checkPageActionSteps("x.yaml", buildPageInfo("feature.pages.x", lifecycleDoc))
	mustContainRule(t, c.errs, "page-lifecycle")

	c = &Checker{
		entities: map[string]*entityInfo{
			"data.entities.x": {Fields: []entityFieldInfo{
				{JSONName: "known", Sensitivity: "public"},
				{JSONName: "password", Sensitivity: "secret"},
			}},
		},
		pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.get": {ID: "feature.flows.x.operations.get"},
		},
	}
	ghostDoc := map[string]any{
		"info": map[string]any{"name": "x", "summary": "x"},
		"sources": map[string]any{
			"detail": map[string]any{
				"actions": []any{map[string]any{"action": "feature.pages.x.actions.load", "from": "returns", "field": "page"}},
				"widgets": []any{"detail"},
			},
		},
		"actions": map[string]any{
			"load": map[string]any{"summary": "load", "params": []any{}, "returns": []any{map[string]any{"id": "page", "type": "data.entities.x", "description": "x"}}, "steps": []any{map[string]any{"id": "load", "kind": "when", "summary": "load", "input": []any{map[string]any{"id": "x", "value": "params.x"}}, "when": []any{map[string]any{"input": "x", "expr": "input.x != ''", "goto": "$end"}}, "goto": "$end"}}},
		},
		"ui": map[string]any{
			"body": []any{map[string]any{"id": "detail", "widget": "_widgets.display.detail.variants.default", "props": []any{map[string]any{"bind": "detail", "type": "data.entities.x", "fields": []any{map[string]any{"name": "ghost", "type": "_types.basics.string", "nullable": true, "edit": false}}}}}},
		},
	}
	ghostPi := buildPageInfo("feature.pages.x", ghostDoc)
	c.checkWidgetProps("x.yaml", "ui.detail", ghostPi.Widgets["detail"], ghostPi)
	mustContainRule(t, c.errs, "page-widget-binds")

	c.errs = nil
	secretDoc := map[string]any{
		"info": map[string]any{"name": "x", "summary": "x"},
		"sources": map[string]any{
			"detail": map[string]any{
				"actions": []any{map[string]any{"action": "feature.pages.x.actions.load", "from": "returns", "field": "page"}},
				"widgets": []any{"detail"},
			},
		},
		"actions": map[string]any{
			"load": map[string]any{"summary": "load", "params": []any{}, "returns": []any{map[string]any{"id": "page", "type": "data.entities.x", "description": "x"}}, "steps": []any{map[string]any{"id": "load", "kind": "when", "summary": "load", "input": []any{map[string]any{"id": "x", "value": "params.x"}}, "when": []any{map[string]any{"input": "x", "expr": "input.x != ''", "goto": "$end"}}, "goto": "$end"}}},
		},
		"ui": map[string]any{
			"body": []any{map[string]any{"id": "detail", "widget": "_widgets.display.detail.variants.default", "props": []any{map[string]any{"bind": "detail", "type": "data.entities.x", "fields": []any{map[string]any{"name": "password", "type": "_types.basics.string", "nullable": true, "edit": false}}}}}},
		},
	}
	secretPi := buildPageInfo("feature.pages.x", secretDoc)
	c.checkWidgetProps("x.yaml", "ui.detail", secretPi.Widgets["detail"], secretPi)
	mustContainRule(t, c.errs, "page-field-sensitivity")

	c.errs = nil
	if got := strings.Join(c.errs, "\n"); strings.Contains(got, "known") {
		t.Fatalf("known field should not be reported: %s", got)
	}
}

func TestFlowPathTypeIndex(t *testing.T) {
	c := &Checker{methodTypeDefs: map[string]map[string]any{
		"cap.services.x.schemas.Page": {"properties": []any{
			map[string]any{
				"id": "items",
				"schema": map[string]any{
					"kind":  "_types.schemas.array",
					"items": map[string]any{"type": "_types.basics.string"},
				},
			},
		}},
	}}
	got, err := c.flowPathType("cap.services.x.schemas.Page", "items[0]")
	if err != nil {
		t.Fatal(err)
	}
	if got != "string" {
		t.Fatalf("indexed path type = %q", got)
	}
}

func TestFlowPathTypeLeadingIndex(t *testing.T) {
	c := &Checker{}
	got, err := c.flowPathType("_types.structures.list<_types.basics.string>", "[0]")
	if err != nil {
		t.Fatal(err)
	}
	if got != "string" {
		t.Fatalf("leading index type = %q", got)
	}
	ref, ok := parseFlowStepValue("step.list.output.items[0].name")
	if !ok || ref.out != "items" || ref.path != "[0].name" {
		t.Fatalf("parsed ref = %+v, ok=%v", ref, ok)
	}
}

func TestFlowFrontendErrorRequiresSource(t *testing.T) {
	c := &Checker{
		errCodeSet:          map[string]bool{"COMMON_INTERNAL": true},
		serviceErrorClosure: map[string]map[string]bool{"cap.services.x.services.create": {"platform.errors.base.errors.COMMON_INTERNAL": true}},
	}
	steps := []flowStep{{
		ID:     "validate",
		Kind:   "frontend",
		Rules:  []flowOperationRule{{Rule: "feature.flows.x.rules.r1"}},
		Errors: []flowStepError{{Code: "platform.errors.base.errors.COMMON_INTERNAL"}},
	}}
	c.checkFlowOperationErrors("contracts/features/flows/x.yaml", "feature.flows.x", "create", steps,
		map[string]bool{"cap.services.x.services.create": true}, "cap.protocols.http.x.paths.admin.v1.x.post")
	mustContainRule(t, c.errs, "flow-step-errors")

	c.errs = nil
	steps[0].Errors[0].Sources = []string{"self"}
	c.checkFlowOperationErrors("contracts/features/flows/x.yaml", "feature.flows.x", "create", steps,
		map[string]bool{"cap.services.x.services.create": true}, "cap.protocols.http.x.paths.admin.v1.x.post")
	if len(c.errs) != 0 {
		t.Fatalf("frontend self error rejected: %v", c.errs)
	}
}

func TestFlowBackendProtocolSourceRedundant(t *testing.T) {
	code := "platform.errors.base.errors.COMMON_INTERNAL"
	protocol := "cap.protocols.http.x.paths.admin.v1.x.post"
	stepID := "cap.services.x.services.create.steps.do"
	c := &Checker{
		errCodeSet:          map[string]bool{"COMMON_INTERNAL": true},
		serviceErrorClosure: map[string]map[string]bool{"cap.services.x.services.create": {code: true}},
		serviceStepErrors:   map[string]map[string]bool{stepID: {code: true}},
		serviceCalls:        map[string]map[string]bool{},
		httpOps:             map[string]httpOpInfo{protocol: {Service: "cap.services.x.services.create"}},
	}
	steps := []flowStep{{
		ID:       "create",
		Kind:     "backend",
		Protocol: protocol,
		Errors:   []flowStepError{{Code: code, Sources: []string{protocol}}},
	}}
	c.checkFlowOperationErrors("contracts/features/flows/x.yaml", "feature.flows.x", "create", steps,
		map[string]bool{"cap.services.x.services.create": true}, "cap.protocols.http.x.paths.admin.v1.x.post")
	mustContainRule(t, c.errs, "flow-step-errors")
}

func TestFlowBackendProtocolOnlySourceAllowed(t *testing.T) {
	code := "platform.errors.base.errors.COMMON_INTERNAL"
	protocol := "cap.protocols.http.x.paths.admin.v1.x.post"
	c := &Checker{
		errCodeSet:          map[string]bool{"COMMON_INTERNAL": true},
		serviceErrorClosure: map[string]map[string]bool{"cap.services.x.services.create": {code: true}},
		serviceCalls:        map[string]map[string]bool{},
		httpOps:             map[string]httpOpInfo{protocol: {Service: "cap.services.x.services.create"}},
	}
	steps := []flowStep{{
		ID:       "create",
		Kind:     "backend",
		Protocol: protocol,
		Errors:   []flowStepError{{Code: code, Sources: []string{protocol + ".response.201"}}},
	}}
	c.httpOps[protocol] = httpOpInfo{Service: "cap.services.x.services.create", Statuses: map[int]bool{201: true}, StatusErrors: map[int]map[string]bool{201: {code: true}}}
	c.checkFlowOperationErrors("contracts/features/flows/x.yaml", "feature.flows.x", "create", steps,
		map[string]bool{"cap.services.x.services.create": true}, "cap.protocols.http.x.paths.admin.v1.x.post")
	if len(c.errs) != 0 {
		t.Fatalf("protocol response source rejected: %v", c.errs)
	}
}

func TestFlowBackendErrorRequiresSource(t *testing.T) {
	c := &Checker{
		errCodeSet:          map[string]bool{"COMMON_INTERNAL": true},
		serviceErrorClosure: map[string]map[string]bool{"cap.services.x.services.create": {"platform.errors.base.errors.COMMON_INTERNAL": true}},
	}
	steps := []flowStep{{
		ID:     "create",
		Kind:   "backend",
		Errors: []flowStepError{{Code: "platform.errors.base.errors.COMMON_INTERNAL"}},
	}}
	c.checkFlowOperationErrors("contracts/features/flows/x.yaml", "feature.flows.x", "create", steps,
		map[string]bool{"cap.services.x.services.create": true}, "cap.protocols.http.x.paths.admin.v1.x.post")
	mustContainRule(t, c.errs, "flow-step-errors")
}

func TestFlowWhenExprMustReferenceBranchInput(t *testing.T) {
	c := &Checker{}
	steps := []flowStep{{
		ID:    "check",
		Kind:  "when",
		Input: []flowStepInput{{ID: "x", Value: "params.x"}},
		When:  []flowStepWhen{{Input: "x", Expr: "input.y != ''", Goto: "$end"}},
		Goto:  "$end",
	}}
	c.checkFlowGoto("x.operations.create", steps)
	mustContainRule(t, c.errs, "flow-step-when")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must reference input.x") {
		t.Fatalf("missing branch reference error: %v", c.errs)
	}
}

func TestFlowParamDefaultTypeMismatch(t *testing.T) {
	c := &Checker{}
	c.checkDefaultType("x.operations.create.params.id", "text", "_types.basics.integer.32")
	mustContainRule(t, c.errs, "schema.type")
}

func TestFlowWhenBranchTargetIsReachable(t *testing.T) {
	c := &Checker{}
	steps := []flowStep{
		{ID: "start", Kind: "backend", Goto: "branch"},
		{ID: "branch", Kind: "when", Goto: "$end", Input: []flowStepInput{{ID: "x"}}, When: []flowStepWhen{{Input: "x", Expr: `input.x == "y"`, Goto: "target"}}},
		{ID: "target", Kind: "backend", Goto: "$end"},
	}
	c.checkFlowGoto("x.operations.create", steps)
	for _, err := range c.errs {
		if strings.Contains(err, "unreachable") {
			t.Fatalf("branch target reported unreachable: %v", c.errs)
		}
	}
}

func TestFlowWhenUndeclaredInputReportsOnce(t *testing.T) {
	c := &Checker{}
	steps := []flowStep{{
		ID:   "branch",
		Kind: "when",
		When: []flowStepWhen{{Input: "x", Expr: `input.x == "y"`, Goto: "$end"}},
		Goto: "$end",
	}}
	c.checkFlowGoto("x.operations.create", steps)
	joined := strings.Join(c.errs, "\n")
	if strings.Count(joined, "is not declared") != 1 {
		t.Fatalf("want one undeclared error, got %v", c.errs)
	}
}

func TestFlowGotoBackwardTarget(t *testing.T) {
	c := &Checker{}
	steps := []flowStep{
		{ID: "a", Kind: "backend", Goto: "b"},
		{ID: "b", Kind: "backend", Goto: "a"},
	}
	c.checkFlowGoto("x.operations.create", steps)
	mustContainRule(t, c.errs, "flow-step-goto")
}

func TestFlowGotoUnreachableStep(t *testing.T) {
	c := &Checker{}
	steps := []flowStep{
		{ID: "a", Kind: "backend", Goto: "$end"},
		{ID: "b", Kind: "backend", Goto: "$end"},
	}
	c.checkFlowGoto("x.operations.create", steps)
	joined := strings.Join(c.errs, "\n")
	if !strings.Contains(joined, "b is unreachable") {
		t.Fatalf("missing unreachable error: %v", c.errs)
	}
}

func TestSplitFlowRootIndex(t *testing.T) {
	root, rest := splitFlowRoot("ids[0].name")
	if root != "ids" || rest != "[0].name" {
		t.Fatalf("splitFlowRoot(ids[0].name) = %q, %q", root, rest)
	}
}

func TestFlowParamDefaultNullRequiresNullable(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	reloadFlow(t, c, mustReplace(t, validFlowYAML(),
		`{ id: id, type: _types.customs.id, description: "x" }`,
		`{ id: id, type: _types.customs.id, nullable: false, default: null, description: "x" }`))
	mustContainRule(t, c.errs, "schema.type")
}

func TestFlowServiceRefMustBeInOperationClosure(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	c.serviceStepReturns = map[string]map[string]returnType{
		"cap.services.other.services.get": {"result": {typ: "_types.basics.string"}},
	}
	reloadFlow(t, c, mustReplace(t, validFlowYAML(),
		"value: feature.flows.x.operations.create.steps.create.output.result",
		"value: cap.services.other.services.get.steps.fetch.output.result"))
	mustContainRule(t, c.errs, "flow-step-io")
}

func TestFlowReturnTypeUsesFieldTypes(t *testing.T) {
	c := &Checker{
		entities: map[string]*entityInfo{
			"data.entities.x": {Fields: []entityFieldInfo{{JSONName: "name", Type: "_types.basics.string", Sensitivity: "pii"}}},
		},
		methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.get": {"result": {typ: "data.entities.x"}},
		},
		pageParamTypes: map[string]map[string]string{"cap.services.x.services.get": {}},
	}
	op := map[string]any{
		"params": []any{},
		"returns": []any{
			map[string]any{"id": "name", "type": "_types.basics.string"},
			map[string]any{"id": "err", "type": "error", "value": "*"},
		},
	}
	c.checkFlowOperationIO("x", op, map[string]bool{"cap.services.x.services.get": true})
	if len(c.errs) != 0 {
		t.Fatalf("field type should be used, not sensitivity: %v", c.errs)
	}
}

func TestFlowOperationIOConflictingParamTypes(t *testing.T) {
	c := &Checker{
		valueTypes: testValueTypes(),
		pageParamTypes: map[string]map[string]string{
			"cap.services.a.services.x": {"id": "_types.basics.string"},
			"cap.services.b.services.y": {"id": "_types.basics.integer"},
		},
		methodReturns: map[string]map[string]returnType{},
	}
	op := map[string]any{
		"params":  []any{map[string]any{"id": "id", "type": "_types.basics.string"}},
		"returns": []any{map[string]any{"id": "err", "type": "error", "value": "*"}},
	}
	c.checkFlowOperationIO("x", op, map[string]bool{
		"cap.services.a.services.x": true,
		"cap.services.b.services.y": true,
	})
	mustContainRule(t, c.errs, "flow-operation-io")
}

func TestFlowReturnMustCoverNullableStepOutput(t *testing.T) {
	flow := mustReplace(t, validFlowYAML(), "output:\n          - { id: result, type: _types.basics.string, nullable: false", "output:\n          - { id: result, type: _types.basics.string, nullable: true")
	c := newFlowChecker(t, flow, validFlowPageYAML())
	mustContainRule(t, c.errs, "flow-step-io")
}

func TestFlowOperationCycle(t *testing.T) {
	a := "feature.flows.x.operations.a"
	b := "feature.flows.x.operations.b"
	ops := map[string]*rawFlowOp{
		a: {ID: a, Steps: []flowStep{{ID: "call_b", Kind: "frontend", Operation: b}}},
		b: {ID: b, Steps: []flowStep{{ID: "call_a", Kind: "frontend", Operation: a}}},
	}
	c := &Checker{}
	c.checkOperationCycles(ops)
	mustContainRule(t, c.errs, "flow-step-operation")
}

func TestFlowFrontendErrorMustComeFromCallee(t *testing.T) {
	calleeID := "feature.flows.x.operations.b"
	callee := &rawFlowOp{ID: calleeID}
	caller := &rawFlowOp{ID: "feature.flows.x.operations.a"}
	step := flowStep{
		ID: "call", Kind: "frontend", Operation: calleeID,
		Errors: []flowStepError{{Code: "platform.errors.x.errors.E", Sources: []string{calleeID + ".steps.emit"}}},
	}
	c := &Checker{}
	c.checkFrontendOperationStep("where", caller, step, map[string]*rawFlowOp{calleeID: callee})
	mustContainRule(t, c.errs, "flow-step-operation")
}

func TestFlowMalformedStepSourceDoesNotPanic(t *testing.T) {
	op := &rawFlowOp{ID: "feature.flows.x.operations.a"}
	if got := (&Checker{}).flowStepSourceType(op, "feature.flows.x.operations.a.steps.call"); got != "" {
		t.Fatalf("malformed source resolved to %q", got)
	}
}

func TestFlowInfoMismatch(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	c.errs = nil
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "owner_client: platform.registry.clients.web", "owner_client: platform.registry.clients.other"))
	if !strings.Contains(strings.Join(c.errs, "\n"), "[flow-info]") {
		t.Fatalf("owner_client mismatch not reported: %v", c.errs)
	}
}

func TestFlowInfoPagesMismatch(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	c.errs = nil
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "pages: [ feature.pages.x ]", "pages: [ feature.pages.y ]"))
	if !strings.Contains(strings.Join(c.errs, "\n"), "[flow-info]") {
		t.Fatalf("info.pages mismatch not reported: %v", c.errs)
	}
}

func TestFlowInfoProtocolsMismatch(t *testing.T) {
	c := newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	c.errs = nil
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "protocols: [ cap.protocols.http.x.paths.admin.v1.x.post ]", "protocols: [ cap.protocols.http.x.paths.admin.v1.y.post ]"))
	if !strings.Contains(strings.Join(c.errs, "\n"), "[flow-info]") {
		t.Fatalf("info.protocols mismatch not reported: %v", c.errs)
	}
}

func TestCheckFlowPipelinesComposition(t *testing.T) {
	c := &Checker{}
	pipelines := map[string][]flowPipelineDef{
		"feature.flows.a": {
			{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{
				{Operation: "a1"},
				{Pipeline: "shared"},
				{Operation: "feature.flows.b.operations.b1"},
			}},
			{Flow: "feature.flows.a", ID: "shared", Rel: "a.yaml", Path: []flowPathItem{{Operation: "a2"}}},
		},
		"feature.flows.b": {
			{Flow: "feature.flows.b", ID: "main", Rel: "b.yaml", Path: []flowPathItem{{Operation: "b1"}}},
		},
	}
	operations := map[string]map[string]bool{
		"feature.flows.a": {"a1": true, "a2": true},
		"feature.flows.b": {"b1": true},
	}
	c.checkFlowPipelines(pipelines, operations, map[string]string{
		"feature.flows.a": "a.yaml", "feature.flows.b": "b.yaml",
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid composition reported: %v", c.errs)
	}
}

func TestLoadFlowPipelinesYAML(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "feature.flows")
	writeCapFile(t, root, "contracts/features/flows/a.yaml", `id: feature.flows.a
summary: "x"
owner_client: platform.registry.clients.web
schema_version: 1
stability: draft
do_not: ["x"]
info:
  pages: [feature.pages.x]
  protocols: [cap.protocols.http.x.paths.admin.v1.x.post]
  pipelines:
    - id: main
      summary: "x"
      path:
        - { operation: a1 }
        - { pipeline: feature.flows.b.info.pipelines.main }
operations:
  - id: a1
    summary: "x"
    params: []
    returns: []
    steps: []
`)
	pipelines, operations, _ := (&Checker{root: root}).loadFlowPipelines(schema)
	if !operations["feature.flows.a"]["a1"] {
		t.Fatalf("operation a1 not loaded: %v", operations)
	}
	if got := pipelines["feature.flows.a"]; len(got) != 1 || got[0].ID != "main" || len(got[0].Path) != 2 || got[0].Path[1].Pipeline == "" {
		t.Fatalf("pipeline path not loaded: %+v", got)
	}
}

func TestCheckFlowPipelinesCrossFlowPipeline(t *testing.T) {
	c := &Checker{}
	pipelines := map[string][]flowPipelineDef{
		"feature.flows.a": {
			{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{
				{Operation: "a1"},
				{Pipeline: "feature.flows.b.info.pipelines.main"},
			}},
		},
		"feature.flows.b": {
			{Flow: "feature.flows.b", ID: "main", Rel: "b.yaml", Path: []flowPathItem{{Operation: "b1"}}},
		},
	}
	operations := map[string]map[string]bool{
		"feature.flows.a": {"a1": true},
		"feature.flows.b": {"b1": true},
	}
	c.checkFlowPipelines(pipelines, operations, map[string]string{
		"feature.flows.a": "a.yaml", "feature.flows.b": "b.yaml",
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid cross-flow pipeline reported: %v", c.errs)
	}
}

func TestCheckFlowPipelinesPerFlowCoverage(t *testing.T) {
	c := &Checker{}
	pipelines := map[string][]flowPipelineDef{
		"feature.flows.a": {
			{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{
				{Operation: "a1"},
				{Operation: "feature.flows.b.operations.b1"},
			}},
		},
		"feature.flows.b": {
			{Flow: "feature.flows.b", ID: "main", Rel: "b.yaml", Path: []flowPathItem{{Operation: "b2"}}},
		},
	}
	operations := map[string]map[string]bool{
		"feature.flows.a": {"a1": true},
		"feature.flows.b": {"b1": true, "b2": true},
	}
	c.checkFlowPipelines(pipelines, operations, map[string]string{
		"feature.flows.a": "a.yaml", "feature.flows.b": "b.yaml",
	})
	if !strings.Contains(strings.Join(c.errs, "\n"), "operation b1 is missing from every pipelines path in its own flow") {
		t.Fatalf("cross-flow reference incorrectly covered b1: %v", c.errs)
	}
}

func TestCheckFlowPipelinesInvalidItems(t *testing.T) {
	operations := map[string]map[string]bool{"feature.flows.a": {"a1": true, "a2": true}}
	cases := []struct {
		name      string
		pipelines []flowPipelineDef
		want      string
	}{
		{
			name:      "unknown operation",
			pipelines: []flowPipelineDef{{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{{Operation: "missing"}}}},
			want:      "unknown operation missing",
		},
		{
			name:      "unknown pipeline",
			pipelines: []flowPipelineDef{{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{{Pipeline: "missing"}}}},
			want:      "unknown pipeline missing",
		},
		{
			name:      "duplicate operation",
			pipelines: []flowPipelineDef{{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{{Operation: "a1"}, {Operation: "a1"}}}},
			want:      "repeats operation feature.flows.a.operations.a1",
		},
		{
			name:      "exactly one",
			pipelines: []flowPipelineDef{{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{{Operation: "a1", Pipeline: "main"}}}},
			want:      "must declare exactly one of operation/pipeline",
		},
		{
			name:      "empty path",
			pipelines: []flowPipelineDef{{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml"}},
			want:      "expands to an empty path",
		},
		{
			name: "duplicate signature",
			pipelines: []flowPipelineDef{
				{Flow: "feature.flows.a", ID: "one", Rel: "a.yaml", Path: []flowPathItem{{Operation: "a1"}}},
				{Flow: "feature.flows.a", ID: "two", Rel: "a.yaml", Path: []flowPathItem{{Operation: "a1"}}},
			},
			want: "duplicate pipelines path feature.flows.a.operations.a1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{}
			c.checkFlowPipelines(map[string][]flowPipelineDef{"feature.flows.a": tc.pipelines}, operations, map[string]string{"feature.flows.a": "a.yaml"})
			if !strings.Contains(strings.Join(c.errs, "\n"), tc.want) {
				t.Fatalf("missing %q: %v", tc.want, c.errs)
			}
		})
	}
}

func TestCheckFlowPipelinesCycle(t *testing.T) {
	c := &Checker{}
	pipelines := map[string][]flowPipelineDef{
		"feature.flows.a": {
			{Flow: "feature.flows.a", ID: "main", Rel: "a.yaml", Path: []flowPathItem{{Pipeline: "feature.flows.b.info.pipelines.main"}}},
		},
		"feature.flows.b": {
			{Flow: "feature.flows.b", ID: "main", Rel: "b.yaml", Path: []flowPathItem{{Pipeline: "feature.flows.a.info.pipelines.main"}}},
		},
	}
	operations := map[string]map[string]bool{"feature.flows.a": {}, "feature.flows.b": {}}
	c.checkFlowPipelines(pipelines, operations, map[string]string{
		"feature.flows.a": "a.yaml", "feature.flows.b": "b.yaml",
	})
	mustContainRule(t, c.errs, "flow-structure")
	if !strings.Contains(strings.Join(c.errs, "\n"), "forms a cycle") {
		t.Fatalf("cycle not reported: %v", c.errs)
	}
}
