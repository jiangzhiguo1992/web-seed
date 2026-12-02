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
journeys:
  - { id: main, summary: "x", path: [ create ] }
kinds:
  - id: create
    summary: "x"
    input:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
    output:
      - { id: result, description: "x" }
    steps:
      - id: create
        summary: "x"
        layer: backend
        protocols: [ cap.protocols.http.x.paths./x.post ]
        rules: [ feature.flows.x.rules.r1 ]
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
    kind: feature.flows.x.kinds.create
    calls:
      - capability: cap.services.x.services.create
        operation: cap.protocols.http.x.paths./x.post
`
}

func TestFlowKindStructureAndUsageRules(t *testing.T) {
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

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "\n        rules: [ feature.flows.x.rules.r1 ]", "", 1))
	reload()
	mustContainRule(t, c.errs, "flow-rule-usage")

	writeCapFile(t, root, "contracts/features/pages/x.yaml", strings.Replace(validFlowPageYAML(), "\n    kind: feature.flows.x.kinds.create", "", 1))
	writeCapFile(t, root, "contracts/features/flows/x.yaml", validFlowYAML())
	reload()
	mustContainRule(t, c.errs, "flow-kind")

	writeCapFile(t, root, "contracts/features/pages/x.yaml", validFlowPageYAML())
	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "protocols: [ cap.protocols.http.x.paths./x.post ]", "protocols: [ cap.protocols.http.x.paths./x/other.post ]", 1))
	reload()
	mustContainRule(t, c.errs, "flow-kind")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "        protocols: [ cap.protocols.http.x.paths./x.post ]\n", "", 1))
	reload()
	mustContainRule(t, c.errs, "flow-kind-steps")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "- { id: id,", "- { id: missing,", 1))
	reload()
	mustContainRule(t, c.errs, "flow-kind-io")

	writeCapFile(t, root, "contracts/features/flows/x.yaml", strings.Replace(validFlowYAML(), "implemented_by: [ cap.services.x.services.create ]", "implemented_by: [ cap.services.x.services.other ]", 1))
	reload()
	mustContainRule(t, c.errs, "flow-rule-usage")
	if !strings.Contains(strings.Join(c.errs, "\n"), "not implemented by any service") {
		t.Fatalf("rule implementation outside kind chain not reported: %v", c.errs)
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
journeys:
  - { id: example, summary: "x", path: [ example ] }
kinds:
  - id: example
    summary: "x"
    input:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
    output:
      - { id: result, description: "x" }
    steps:
      - { id: example, summary: "x", layer: backend, protocols: [ cap.protocols.http.x.paths./x.get ] }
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
