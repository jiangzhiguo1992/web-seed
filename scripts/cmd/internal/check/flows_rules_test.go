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
operations:
  - id: create
    summary: "x"
    params:
      - { id: id, type: _types.customs.Id, description: "x", validation: "必须为正整数 ID" }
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
        rules: [ feature.flows.x.rules.r1 ]
        goto: $end
    implemented_by: [ feature.pages.x.actions.submit.steps.call ]
rules:
  - id: r1
    summary: "x"
    used_by: [ feature.flows.x.operations.create.steps.create ]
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
			"cap.services.x.services.create": {"id": "_types.customs.Id"},
		},
		methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.create": {"result": {typ: "_types.basics.string"}},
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

func TestFlowStepRuleDuplicateOwnedBySchema(t *testing.T) {
	line := "        rules: [ feature.flows.x.rules.r1 ]\n"
	flow := mustReplace(t, validFlowYAML(), line, "        rules: [ feature.flows.x.rules.r1, feature.flows.x.rules.r1 ]\n")
	c := newFlowChecker(t, flow, validFlowPageYAML())
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, "feature.flows.x.rules.r1") {
		t.Fatalf("duplicate step rule must be owned by schema.unique: %v", c.errs)
	}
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
operations:
  - id: create
    summary: "x"
    params:
      - { id: name, type: _types.basics.string, description: "x", validation: "必须为非空字符串" }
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
        rules: [ feature.flows.x.rules.r1 ]
        goto: create
      - id: create
        summary: "x"
        kind: backend
        input:
          - { id: name, value: params.name, description: "x" }
        output: []
        errors: []
        protocol: cap.protocols.http.x.paths.admin.v1.x.post
        rules: [ feature.flows.x.rules.r2 ]
        goto: $end
    implemented_by: [ feature.pages.x.actions.submit.steps.call ]
rules:
  - id: r1
    summary: "x"
    used_by: [ feature.flows.x.operations.create.steps.validateForm ]
  - id: r2
    summary: "x"
    used_by: [ feature.flows.x.operations.create.steps.create ]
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

func TestFlowStepErrors(t *testing.T) {
	flow := mustReplace(t, validFlowModelYAML(), "        errors: []", "        errors: [ { error: platform.errors.base.errors.Missing, sources: [ self ] } ]")
	c := newFlowModelChecker(t, flow)
	mustContainRule(t, c.errs, "flow-step-errors")

	c = newFlowChecker(t, validFlowYAML(), validFlowPageYAML())
	c.errorUsedBy = map[string][]i18nusage.Ref{"platform.errors.base.errors.CommonInternal": {{ID: "wrong", Count: 1}}}
	reloadFlow(t, c, mustReplace(t, validFlowYAML(), "        errors: []", "        errors: [ { error: platform.errors.base.errors.CommonInternal, sources: [ 'cap.protocols.http.x.paths.admin.v1.x.post.response.201' ] } ]"))
	c.errCodeSet = map[string]bool{"CommonInternal": true}
	c.errorUsedBy = map[string][]i18nusage.Ref{"platform.errors.base.errors.CommonInternal": {{ID: "wrong", Count: 1}}}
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
	c := &Checker{errCodeSet: map[string]bool{}}
	c.pageFlowOps = map[string]pageFlowOp{
		"feature.flows.x.operations.go": {ID: "feature.flows.x.operations.go", Errors: map[string]bool{"platform.errors.x.errors.Nope": true}},
	}
	lifecycleDoc := map[string]any{
		"actions": map[string]any{
			"submit": map[string]any{
				"summary": "submit",
				"steps": []any{map[string]any{
					"id": "call", "kind": "operations", "summary": "call",
					"operation": "feature.flows.x.operations.go", "goto": "$end",
					"errors": []any{map[string]any{"error": "platform.errors.x.errors.Nope", "show": "toast"}},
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
			"load": map[string]any{"summary": "load", "params": []any{}, "returns": []any{map[string]any{"id": "page", "type": "data.entities.x", "description": "x"}}, "steps": []any{map[string]any{"id": "load", "kind": "when", "summary": "load", "input": []any{map[string]any{"id": "x", "value": "params.x"}}, "when": []any{map[string]any{"inputs": []any{"x"}, "description": "x 非空时跳转", "goto": "$end"}}, "goto": "$end"}}},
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
			"load": map[string]any{"summary": "load", "params": []any{}, "returns": []any{map[string]any{"id": "page", "type": "data.entities.x", "description": "x"}}, "steps": []any{map[string]any{"id": "load", "kind": "when", "summary": "load", "input": []any{map[string]any{"id": "x", "value": "params.x"}}, "when": []any{map[string]any{"inputs": []any{"x"}, "description": "x 非空时跳转", "goto": "$end"}}, "goto": "$end"}}},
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
		errCodeSet:          map[string]bool{"CommonInternal": true},
		serviceErrorClosure: map[string]map[string]bool{"cap.services.x.services.create": {"platform.errors.base.errors.CommonInternal": true}},
	}
	steps := []flowStep{{
		ID:     "validate",
		Kind:   "frontend",
		Rules:  []string{"feature.flows.x.rules.r1"},
		Errors: []flowStepError{{Code: "platform.errors.base.errors.CommonInternal"}},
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
	code := "platform.errors.base.errors.CommonInternal"
	protocol := "cap.protocols.http.x.paths.admin.v1.x.post"
	stepID := "cap.services.x.services.create.steps.do"
	c := &Checker{
		errCodeSet:          map[string]bool{"CommonInternal": true},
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
	code := "platform.errors.base.errors.CommonInternal"
	protocol := "cap.protocols.http.x.paths.admin.v1.x.post"
	c := &Checker{
		errCodeSet:          map[string]bool{"CommonInternal": true},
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
		errCodeSet:          map[string]bool{"CommonInternal": true},
		serviceErrorClosure: map[string]map[string]bool{"cap.services.x.services.create": {"platform.errors.base.errors.CommonInternal": true}},
	}
	steps := []flowStep{{
		ID:     "create",
		Kind:   "backend",
		Errors: []flowStepError{{Code: "platform.errors.base.errors.CommonInternal"}},
	}}
	c.checkFlowOperationErrors("contracts/features/flows/x.yaml", "feature.flows.x", "create", steps,
		map[string]bool{"cap.services.x.services.create": true}, "cap.protocols.http.x.paths.admin.v1.x.post")
	mustContainRule(t, c.errs, "flow-step-errors")
}

func TestFlowParamDefaultTypeMismatch(t *testing.T) {
	c := &Checker{}
	c.checkDefaultType("x.operations.create.params.id", "text", "_types.basics.integer.32")
	mustContainRule(t, c.errs, "schema.type")
}

func TestSplitFlowRootIndex(t *testing.T) {
	root, rest := splitFlowRoot("ids[0].name")
	if root != "ids" || rest != "[0].name" {
		t.Fatalf("splitFlowRoot(ids[0].name) = %q, %q", root, rest)
	}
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

func TestFlowModelGotoAndAsync(t *testing.T) {
	c := newFlowModelChecker(t, mustReplace(t, validFlowModelYAML(), "        goto: $end", "        async: { open: true, goto: create }\n        goto: $end"))
	mustContainRule(t, c.errs, "flow-step-goto")
}

func TestFlowModelUsedByAndUnknownRule(t *testing.T) {
	c := newFlowModelChecker(t, mustReplace(t, validFlowModelYAML(), "    used_by: [feature.pages.x.actions.submit.steps.call]", "    used_by: []"))
	mustContainRule(t, c.errs, "flow-operation-used-by")
	c = newFlowModelChecker(t, mustReplace(t, validFlowModelYAML(), "feature.flows.x.rules.r1", "feature.flows.missing.rules.r1"))
	mustContainRule(t, c.errs, "flow-operation-rules")
}

func TestFlowModelUnknownOperation(t *testing.T) {
	flow := mustReplace(t, validFlowModelYAML(), "        rules:", "        operation: feature.flows.x.operations.ghost\n        rules:")
	c := newFlowModelChecker(t, flow)
	mustContainRule(t, c.errs, "flow-step-operation")
}

func TestFlowModelProtocolsInfo(t *testing.T) {
	c := newFlowModelChecker(t, mustReplace(t, validFlowModelYAML(), "  protocols: []", "  protocols: [cap.protocols.http.x.paths.admin.v1.x.post]"))
	mustContainRule(t, c.errs, "flow-info")
}

func TestFlowModelErrorSourceCode(t *testing.T) {
	flow := mustReplace(t, validFlowModelYAML(), "        errors: []", "        errors:\n          - error: platform.errors.account.errors.AccountNotFound\n            sources:\n              - code: 99999\n                err: platform.i18n.account.strings.NotFound")
	// Backend step with a protocol and code-bearing error source.
	flow = mustReplace(t, flow, "        kind: frontend", "        kind: backend\n        protocol: cap.protocols.http.account.paths.admin.v1.account/{id}.get")
	c := newFlowModelChecker(t, flow)
	c.httpOps = map[string]httpOpInfo{"cap.protocols.http.account.paths.admin.v1.account/{id}.get": {Codes: map[string]bool{"platform.errors.account.errors.AccountNotFound": true}, StatusErrors: map[int]map[string]bool{404: {"platform.errors.account.errors.AccountNotFound": true}}}}
	c.errs = nil
	c.checkFeatureFlows()
	if len(c.errs) == 0 {
		t.Fatal("bad protocol error source code was not reported")
	}
}
