package check

import (
	"path/filepath"
	"strings"
	"testing"
)

func validFlowYAML() string {
	return `id: feature.flows.x
summary: "x"
owner_module: x
schema_version: 1
stability: draft
do_not: []
pipelines:
  - { id: main, summary: "x", path: [ create ] }
operations:
  - id: create
    summary: "x"
    input:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
    output:
      - { id: result, type: _types.basics.string, value: step.create.result, description: "x" }
    steps:
      - id: create
        summary: "x"
        layer: backend
        input:
          - { id: id, value: operation.input.id, description: "x" }
        output:
          - { id: result, type: _types.basics.string, description: "x" }
        protocols: [ cap.protocols.http.x.paths./x.post ]
        rules:
          - rule: feature.flows.x.rules.r1
            implemented_by: [ cap.services.x.services.create ]
rules:
  - id: r1
    kind: constraint
    layers: [ backend ]
    summary: "x"
    errors: [ platform.errors.common.errors.X ]
    entity: data.entities.x
    field: name
    op: pattern
    value: "^x$"
    implemented_by: [ cap.services.x.services.create ]
`
}

func validFlowPageYAML() string {
	return `id: feature.pages.x
summary: "x"
actions:
  submit:
    operation: feature.flows.x.operations.create
    calls:
      - capability: cap.services.x.services.create
        operation: cap.protocols.http.x.paths./x.post
`
}

func TestFlowOperationStructureAndUsageRules(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "scripts/cmd/.keep", "")
	copyMeta(t, root, "feature.flows")
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/pages/x.yaml", validFlowPageYAML())
	writeCapFile(t, root, "contracts/features/flows/x.yaml", validFlowYAML())
	c := &Checker{
		root: root,
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.paths./x.post": {
				Path: "/x", Method: "post", Service: "cap.services.x.services.create",
				Statuses: map[int]bool{201: true},
				UsedBy:   []string{"feature.pages.x"},
			},
			"cap.protocols.http.x.paths./x/other.post": {
				Path: "/x/other", Method: "post", Service: "cap.services.x.services.other",
				Statuses: map[int]bool{200: true},
			},
		},
		pageParamTypes: map[string]map[string]string{
			"cap.services.x.services.create": {"id": "_types.customs.id"},
		},
		methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.create": {"result": {typ: "_types.basics.string"}},
			"cap.services.x.services.other":  {"result": {typ: "_types.basics.string"}},
		},
		serviceRules: map[string]map[string]bool{
			"cap.services.x.services.create": {"feature.flows.x.rules.r1": true},
		},
	}
	reload := func() {
		c.pages = nil
		c.errs = nil
		c.checkFeatureFlows()
	}
	reload()
	if len(c.errs) != 0 {
		t.Fatalf("valid flow reported: %v", c.errs)
	}

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "path: [ create ]", "path: [ other ]", 1))
	reload()
	mustContainRule(t, c.errs, "flow-structure")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), `        rules:
          - rule: feature.flows.x.rules.r1
            implemented_by: [ cap.services.x.services.create ]
`, "", 1))
	reload()
	mustContainRule(t, c.errs, "flow-operation-rules")
	mustContainRule(t, c.errs, "flow-operation-steps")

	extraRule := strings.Replace(validFlowYAML(), `rules:
  - id: r1`, `rules:
  - id: r2
    kind: constraint
    layers: [ backend ]
    summary: "x"
    errors: [ platform.errors.common.errors.X ]
    entity: data.entities.x
    field: name
    op: pattern
    value: "^x$"
    implemented_by: [ cap.services.x.services.create ]
  - id: r1`, 1)
	writeCapFile(t, root, "contracts/features/flows/x.yaml", extraRule)
	reload()
	mustContainRule(t, c.errs, "flow-rule-usage")

	writeCapFile(t, root, "contracts/features/pages/x.yaml", strings.Replace(validFlowPageYAML(), "\n    operation: feature.flows.x.operations.create", "", 1))
	writeCapFile(t, root, "contracts/features/flows/x.yaml", validFlowYAML())
	reload()
	mustContainRule(t, c.errs, "flow-operation")

	writeCapFile(t, root, "contracts/features/pages/x.yaml", validFlowPageYAML())
	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "protocols: [ cap.protocols.http.x.paths./x.post ]", "protocols: [ cap.protocols.http.x.paths./x/other.post ]", 1))
	reload()
	mustContainRule(t, c.errs, "flow-operation")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "        protocols: [ cap.protocols.http.x.paths./x.post ]\n", "", 1))
	reload()
	mustContainRule(t, c.errs, "flow-operation-steps")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "- { id: id,", "- { id: missing,", 1))
	reload()
	mustContainRule(t, c.errs, "flow-operation-io")

	frontend := strings.Replace(validFlowYAML(), "        layer: backend\n", "        layer: frontend\n", 1)
	frontend = strings.Replace(frontend, `        rules:
          - rule: feature.flows.x.rules.r1
            implemented_by: [ cap.services.x.services.create ]
`, "", 1)
	writeCapFile(t, root, "contracts/features/flows/x.yaml", frontend)
	reload()
	mustContainRule(t, c.errs, "flow-operation-steps")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "value: operation.input.id", "value: step.create.result", 1))
	reload()
	mustContainRule(t, c.errs, "flow-step-io")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "value: step.create.result", "value: operation.input.id", 1))
	reload()
	mustContainRule(t, c.errs, "flow-step-io")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "value: operation.input.id", "value: operation.input.missing", 1))
	reload()
	mustContainRule(t, c.errs, "flow-step-io")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), `          - rule: feature.flows.x.rules.r1
            implemented_by: [ cap.services.x.services.create ]`, `          - rule: feature.flows.x.rules.r1
            implemented_by: [ ]`, 1))
	reload()
	mustContainRule(t, c.errs, "flow-operation-rule-anchor")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), `    value: "^x$"
    implemented_by: [ cap.services.x.services.create ]`, `    value: "^x$"
    implemented_by: [ cap.services.x.services.other ]`, 1))
	reload()
	mustContainRule(t, c.errs, "flow-rule-usage")
	mustContainRule(t, c.errs, "flow-rule-anchor")
	if !strings.Contains(strings.Join(c.errs, "\n"), "not implemented by any service") {
		t.Fatalf("rule implementation outside operation chain not reported: %v", c.errs)
	}
}

func validFlowFrontendYAML() string {
	return `id: feature.flows.x
summary: "x"
owner_module: x
schema_version: 1
stability: draft
do_not: []
pipelines:
  - { id: main, summary: "x", path: [ create ] }
operations:
  - id: create
    summary: "x"
    input:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
    output:
      - { id: result, type: _types.basics.string, value: step.create.result, description: "x" }
    steps:
      - id: validateForm
        summary: "x"
        layer: frontend
        input:
          - { id: id, value: operation.input.id, description: "x" }
        output: [ ]
        rules:
          - rule: feature.flows.x.rules.r2
            implemented_by: [ ]
      - id: create
        summary: "x"
        layer: backend
        input:
          - { id: id, value: operation.input.id, description: "x" }
        output:
          - { id: result, type: _types.basics.string, description: "x" }
        protocols: [ cap.protocols.http.x.paths./x.post ]
        rules:
          - rule: feature.flows.x.rules.r1
            implemented_by: [ cap.services.x.services.create ]
rules:
  - id: r1
    kind: constraint
    layers: [ backend ]
    summary: "x"
    errors: [ platform.errors.common.errors.X ]
    entity: data.entities.x
    field: name
    op: pattern
    value: "^x$"
    implemented_by: [ cap.services.x.services.create ]
  - id: r2
    kind: constraint
    layers: [ frontend ]
    summary: "x"
    entity: data.entities.x
    field: name
    op: pattern
    value: "^x$"
    implemented_by: [ ]
`
}

func validFlowFrontendPageYAML() string {
	return `id: feature.pages.x
summary: "x"
actions:
  submit:
    operation: feature.flows.x.operations.create
    calls:
      - capability: cap.services.x.services.create
        operation: cap.protocols.http.x.paths./x.post
    rules: [ feature.flows.x.rules.r2 ]
`
}

func TestFlowFrontendStepRules(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "scripts/cmd/.keep", "")
	copyMeta(t, root, "feature.flows")
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/pages/x.yaml", validFlowFrontendPageYAML())
	writeCapFile(t, root, "contracts/features/flows/x.yaml", validFlowFrontendYAML())
	c := &Checker{
		root: root,
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.paths./x.post": {
				Path: "/x", Method: "post", Service: "cap.services.x.services.create",
				Statuses: map[int]bool{201: true},
				UsedBy:   []string{"feature.pages.x"},
			},
		},
		pageParamTypes: map[string]map[string]string{
			"cap.services.x.services.create": {"id": "_types.customs.id"},
		},
		methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.create": {"result": {typ: "_types.basics.string"}},
		},
		serviceRules: map[string]map[string]bool{
			"cap.services.x.services.create": {"feature.flows.x.rules.r1": true},
		},
	}
	reload := func() {
		c.pages = nil
		c.errs = nil
		c.checkFeatureFlows()
	}
	reload()
	if len(c.errs) != 0 {
		t.Fatalf("valid frontend flow reported: %v", c.errs)
	}

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowFrontendYAML(), `          - rule: feature.flows.x.rules.r2
            implemented_by: [ ]`, `          - rule: feature.flows.x.rules.r2
            implemented_by: [ cap.services.x.services.create ]`, 1))
	reload()
	mustContainRule(t, c.errs, "flow-operation-rule-anchor")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", validFlowFrontendYAML())
	writeCapFile(t, root, "contracts/features/pages/x.yaml", strings.Replace(validFlowFrontendPageYAML(), "\n    rules: [ feature.flows.x.rules.r2 ]", "", 1))
	reload()
	mustContainRule(t, c.errs, "flow-operation-rules")
	mustContainRule(t, c.errs, "flow-rule-usage")
}

func TestFlowRuleVerificationScenario(t *testing.T) {
	c := &Checker{root: "../../../.."}
	doc := map[string]any{
		"id": "feature.flows.x",
		"rules": []any{
			map[string]any{
				"id":          "feature.flows.x.rules.r1",
				"kind":        "invariant",
				"verified_by": []any{"scenario.protocols.http.x.scenarios.s1"},
			},
		},
	}
	c.checkFlowRuleVerification("x.yaml", doc, map[string]map[string]bool{
		"scenario.protocols.http.x.scenarios.s1": {"feature.flows.x.rules.r1": true},
	})
	if len(c.errs) != 0 {
		t.Fatalf("scenario verification reported: %v", c.errs)
	}
	c.errs = nil
	c.checkFlowRuleVerification("x.yaml", doc, map[string]map[string]bool{})
	mustContainRule(t, c.errs, "flow-rule-verified")
}

func TestFlowRuleTarget(t *testing.T) {
	c := &Checker{serviceQueryClosure: map[string]map[string]bool{}}
	rule := map[string]any{
		"id":   "feature.flows.x.rules.r1",
		"kind": "policy",
		"decision": []any{
			map[string]any{"when": "true", "effect": "call", "service": "cap.services.x.services.other"},
		},
	}
	c.checkFlowRuleTargets("x.yaml", "step", rule, map[string]bool{})
	mustContainRule(t, c.errs, "flow-rule-target")

	c.errs = nil
	c.entities = map[string]*entityInfo{"data.entities.other": {ID: "data.entities.other"}}
	setRule := map[string]any{
		"id":   "feature.flows.x.rules.r2",
		"kind": "policy",
		"decision": []any{
			map[string]any{"when": "true", "effect": "set", "field": "data.entities.other.fields.status"},
		},
	}
	c.checkFlowRuleTargets("x.yaml", "step", setRule, map[string]bool{})
	mustContainRule(t, c.errs, "flow-rule-target")

	c.errs = nil
	c.queries = map[string]*queryInfo{
		"data.queries.x.q": {Targets: []string{"data.storage.tables.postgres.inside"}},
	}
	c.serviceQueryClosure = map[string]map[string]bool{
		"cap.services.x.services.inside": {"data.queries.x.q": true},
	}
	c.entities = map[string]*entityInfo{
		"data.entities.inside": {ID: "data.entities.inside", Tables: []string{"data.storage.tables.postgres.inside"}},
		"data.entities.other":  {ID: "data.entities.other", Tables: []string{"data.storage.tables.postgres.other"}},
	}
	alsoRule := map[string]any{
		"id":   "feature.flows.x.rules.r3",
		"kind": "policy",
		"decision": []any{
			map[string]any{
				"when":   "true",
				"effect": "set",
				"field":  "data.entities.inside.fields.status",
				"also":   []any{"data.entities.other.fields.status"},
			},
		},
	}
	c.checkFlowRuleTargets("x.yaml", "step", alsoRule, map[string]bool{"cap.services.x.services.inside": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "also") {
		t.Fatalf("also target outside closure not reported: %v", c.errs)
	}
}

func TestOperationEntitySetIncludesQueryTargets(t *testing.T) {
	c := &Checker{
		queries: map[string]*queryInfo{
			"data.queries.x.q": {Targets: []string{
				"data.storage.tables.postgres.account",
				"data.storage.tables.postgres.auth_phone",
			}},
		},
		serviceQueryClosure: map[string]map[string]bool{
			"cap.services.x.services.get": {"data.queries.x.q": true},
		},
		entities: map[string]*entityInfo{
			"data.entities.account":    {ID: "data.entities.account", Tables: []string{"data.storage.tables.postgres.account"}},
			"data.entities.auth_phone": {ID: "data.entities.auth_phone", Tables: []string{"data.storage.tables.postgres.auth_phone"}},
			"data.entities.other":      {ID: "data.entities.other", Tables: []string{"data.storage.tables.postgres.other"}},
		},
	}
	got := c.operationEntitySet(map[string]bool{"cap.services.x.services.get": true})
	if !got["data.entities.account"] || !got["data.entities.auth_phone"] {
		t.Fatalf("query targets missing from entity closure: %v", got)
	}
	if got["data.entities.other"] {
		t.Fatalf("unrelated entity leaked into closure: %v", got)
	}
}

func TestFlowServiceInputAssembly(t *testing.T) {
	c := &Checker{
		serviceRequiredParams: map[string]map[string]bool{
			"cap.services.x.services.get": {"input": true},
		},
		serviceParamDecls: map[string]map[string]string{
			"cap.services.x.services.get": {"input": "cap.services.x.schemas.In"},
		},
		methodTypeDefs: map[string]map[string]any{
			"cap.services.x.schemas.In": {"properties": []any{
				map[string]any{"id": "id", "required": true},
				map[string]any{"id": "note", "required": false},
			}},
		},
	}
	if required, ok := c.serviceInputFieldRequired("cap.services.x.services.get", "id"); !ok || !required {
		t.Fatalf("id required = %v,%v", required, ok)
	}
	if required, ok := c.serviceInputFieldRequired("cap.services.x.services.get", "note"); !ok || required {
		t.Fatalf("note required = %v,%v", required, ok)
	}
	if missing := c.missingRequiredFlowInputs("cap.services.x.services.get", map[string]bool{}); len(missing) != 1 || missing[0] != "id" {
		t.Fatalf("missing = %v, want [id]", missing)
	}
	if missing := c.missingRequiredFlowInputs("cap.services.x.services.get", map[string]bool{"id": true}); len(missing) != 0 {
		t.Fatalf("missing with id = %v", missing)
	}
}

func TestFlowDataBoundary(t *testing.T) {
	c := &Checker{}
	c.scanDataRefs("x.yaml", "", map[string]any{
		"data": map[string]any{
			"bad": map[string]any{"capability": "data.tables.account"},
		},
	})
	mustContainRule(t, c.errs, "flow-data-boundary")
}

func TestPageActionAndFieldRules(t *testing.T) {
	c := &Checker{ruleIDSet: map[string]bool{}, errCodeSet: map[string]bool{}}
	c.checkPageActionLifecycle("x.yaml", map[string]any{
		"actions": map[string]any{
			"submit": map[string]any{
				"rules":          []any{"feature.flows.x.rules.missing"},
				"available_when": map[string]any{"rules": []any{"feature.flows.x.rules.missing"}},
				"on_error":       []any{map[string]any{"error": "platform.errors.common.errors.NOPE", "ui": "toast"}},
			},
		},
	})
	mustContainRule(t, c.errs, "page-action-lifecycle")

	c = &Checker{
		entities: map[string]*entityInfo{
			"data.entities.x": {Fields: []entityFieldInfo{
				{JSONName: "known", Sensitivity: "public"},
				{JSONName: "password", Sensitivity: "secret"},
			}},
		},
		methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.get": {"x": {typ: "data.entities.x"}},
		},
	}
	c.checkPageFieldRefs("x.yaml", map[string]any{
		"sources": map[string]any{"detail": map[string]any{"capability": "cap.services.x.services.get"}},
		"ui":      map[string]any{"fields": []any{map[string]any{"id": "ghost"}}},
	})
	mustContainRule(t, c.errs, "page-field-refs")

	c.errs = nil
	c.checkPageFieldRefs("x.yaml", map[string]any{
		"sources": map[string]any{"detail": map[string]any{"capability": "cap.services.x.services.get"}},
		"ui":      map[string]any{"fields": []any{map[string]any{"id": "password"}}},
	})
	mustContainRule(t, c.errs, "page-field-sensitivity")

	c.errs = nil
	c.checkPageFieldRefs("x.yaml", map[string]any{
		"sources": map[string]any{"detail": map[string]any{
			"capability": "cap.services.x.services.get",
			"params":     map[string]any{"q": map[string]any{"from": "form.q"}},
		}},
		"ui": map[string]any{"filters": []any{map[string]any{"id": "q"}}},
	})
	mustContainRule(t, c.errs, "page-field-refs")

	if got := strings.Join(c.errs, "\n"); strings.Contains(got, "known") {
		t.Fatalf("known field should not be reported: %s", got)
	}
}

func flowRuleDoc(rules string) string {
	rules = strings.ReplaceAll(rules, "  - name: ", "  - id: ")
	return `id: feature.flows.x
summary: "x"
owner_module: x
schema_version: 1
stability: draft
do_not: []
pipelines:
  - { id: example, summary: "x", path: [ example ] }
operations:
  - id: example
    summary: "x"
    input:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
    output:
      - { id: result, type: _types.basics.string, description: "x" }
    steps:
      - id: example
        summary: "x"
        layer: backend
        input: [ ]
        output: [ ]
        protocols: [ cap.protocols.http.x.paths./x.get ]
        rules:
          - rule: feature.flows.x.rules.example
            implemented_by: [ ]
rules:
` + rules
}

func TestFlowRuleDSL(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "feature.flows")
	rel := "contracts/features/flows/x.yaml"
	writeCapFile(t, root, rel, flowRuleDoc(`  - id: feature.flows.x.kinds.i1
    kind: invariant
    layers: [ backend ]
    summary: "bad"
    assert: "len("
    implemented_by: [ cap.services.x.services.create ]
`))
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, errCodeSet: map[string]bool{}}
	c.checkRuleDoc(doc, rel, schema, map[string]bool{"cap.services.x.services.create": true})
	mustContainRule(t, c.errs, "flow-rule-dsl")
}

func TestFlowRuleRegistry(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "scripts/cmd/.keep", "")
	ref := "scripts/cmd/internal/check/fake_test.go"
	doc := map[string]any{
		"rules": []any{map[string]any{
			"id":          "feature.flows.x.kinds.p1",
			"kind":        "policy",
			"verified_by": []any{ref},
		}},
	}

	writeCapFile(t, root, ref, `package check
var policyExpectations = map[string]struct{}{"other": {}}
`)
	c := &Checker{root: root}
	c.errs = nil
	c.checkFlowRuleVerification("x.yaml", doc, nil)
	mustContainRule(t, c.errs, "flow-rule-verified")

	writeCapFile(t, root, ref, `package check
var policyExpectations = map[string]struct{}{"feature.flows.x.kinds.p1": {}}
`)
	c.errs = nil
	c.checkFlowRuleVerification("x.yaml", doc, nil)
	if got := strings.Join(c.errs, "\n"); strings.Contains(got, "flow-rule-verified") {
		t.Fatalf("registered policy still reported: %s", got)
	}
}

func TestFlowRuleVerificationRequiresToolchain(t *testing.T) {
	root := t.TempDir()
	doc := map[string]any{
		"rules": []any{map[string]any{
			"id":          "feature.flows.x.kinds.p1",
			"kind":        "policy",
			"decision":    []any{map[string]any{"when": "true", "effect": "allow"}},
			"verified_by": []any{"scripts/cmd/internal/check/fake_test.go"},
		}},
	}
	c := &Checker{root: root}
	c.checkFlowRuleVerification("x.yaml", doc, nil)
	mustContainRule(t, c.errs, "flow-rule-verified")

	c = &Checker{root: root, allowMissingRuleTests: true}
	c.checkFlowRuleVerification("x.yaml", doc, nil)
	if len(c.errs) != 0 {
		t.Fatalf("fixture opt-in should skip toolchain requirement: %v", c.errs)
	}
}
