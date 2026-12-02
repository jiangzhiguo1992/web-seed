package check

import (
	"path/filepath"
	"strings"
	"testing"
)

func policyFlowEnvelope() string {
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
    rules: [ ]
    steps:
      - id: example
        summary: "x"
        layer: backend
        input: [ ]
        output: [ ]
        protocols: [ cap.protocols.http.x.paths./x.get ]
`
}

func policyDecisionDoc(decision string) string {
	return policyFlowEnvelope() + `rules:
  - id: p1
    kind: policy
    layers: [ backend ]
    summary: "p"
    errors: [ platform.errors.common.errors.COMMON_FORBIDDEN ]
` + decision + `
    implemented_by: [ cap.services.x.services.create ]
`
}

func TestPolicyDecisionRules(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "feature.flows")
	rel := "contracts/features/flows/x.yaml"
	services := map[string]bool{"cap.services.x.services.create": true, "cap.services.x.services.call": true}
	cases := []struct {
		name     string
		decision string
		rule     string
		want     bool
	}{
		{"missing", "", "policy-decision", true},
		{"deny without error", `    decision:
      - when: "true"
        effect: deny
`, "policy-decision", true},
		{"bad when", `    decision:
      - when: "len("
        effect: deny
        error: platform.errors.common.errors.COMMON_FORBIDDEN
`, "flow-rule-dsl", true},
		{"unknown call service", `    decision:
      - when: "true"
        effect: call
        service: cap.services.x.services.missing
`, "policy-decision", true},
		{"bad forbid value", `    decision:
      - when: "true"
        effect: forbid
        entity: data.entities.x
        value: patch
`, "policy-decision", true},
		{"allow with service", `    decision:
      - when: "true"
        effect: allow
        service: cap.services.x.services.call
`, "policy-decision", true},
		{"deny with service", `    decision:
      - when: "true"
        effect: deny
        error: platform.errors.common.errors.COMMON_FORBIDDEN
        service: cap.services.x.services.call
`, "policy-decision", true},
		{"call with error", `    decision:
      - when: "true"
        effect: call
        service: cap.services.x.services.call
        error: platform.errors.common.errors.COMMON_FORBIDDEN
`, "policy-decision", true},
		{"deny with on_failure", `    decision:
      - when: "true"
        effect: deny
        error: platform.errors.common.errors.COMMON_FORBIDDEN
        on_failure: rollback
`, "policy-decision", true},
		{"valid deny", `    decision:
      - when: "true"
        effect: deny
        error: platform.errors.common.errors.COMMON_FORBIDDEN
`, "policy-decision", false},
		{"valid call", `    decision:
      - when: "true"
        effect: call
        service: cap.services.x.services.call
        on_failure: rollback
`, "policy-decision", false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			writeCapFile(t, root, rel, policyDecisionDoc(tc.decision))
			doc, err := loadYAML(filepath.Join(root, rel))
			if err != nil {
				t.Fatal(err)
			}
			c := &Checker{
				root:       root,
				errCodeSet: map[string]bool{"COMMON_FORBIDDEN": true},
				entities: map[string]*entityInfo{
					"data.entities.x": {ID: "data.entities.x", Fields: []entityFieldInfo{{JSONName: "status", Name: "Status"}}},
				},
			}
			c.checkRuleDoc(doc, rel, schema, services)
			got := strings.Contains(strings.Join(c.errs, "\n"), tc.rule)
			if tc.want {
				mustContainRule(t, c.errs, tc.rule)
			} else if got {
				t.Fatalf("%s reported: %s", tc.rule, strings.Join(c.errs, "\n"))
			}
		})
	}
}

func TestPolicyDecisionTargetFields(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "feature.flows")
	rel := "contracts/features/flows/x.yaml"
	c := &Checker{
		root:       root,
		errCodeSet: map[string]bool{"COMMON_INTERNAL": true},
		entities: map[string]*entityInfo{
			"data.entities.x": {ID: "data.entities.x", Fields: []entityFieldInfo{{JSONName: "status", Name: "Status"}}},
		},
	}
	doc := func(decision string) string {
		return policyFlowEnvelope() + `rules:
  - id: p1
    kind: policy
    layers: [ backend ]
    summary: "p"
    errors: [ platform.errors.common.errors.COMMON_INTERNAL ]
    decision:
` + decision + `
    implemented_by: [ cap.services.x.services.create ]
`
	}
	cases := []struct {
		name     string
		decision string
		want     bool
	}{
		{"valid field", `      - when: "true"
        effect: set
        field: data.entities.x.fields.status
        value: "active"
`, false},
		{"unknown field", `      - when: "true"
        effect: set
        field: data.entities.x.fields.missing
        value: "active"
`, true},
		{"unknown entity", `      - when: "true"
        effect: set
        field: data.entities.missing.fields.status
        value: "active"
`, true},
		{"set without value", `      - when: "true"
        effect: set
        field: data.entities.x.fields.status
`, true},
		{"normalize with value", `      - when: "true"
        effect: normalize
        field: data.entities.x.fields.status
        value: "active"
`, true},
		{"record with field", `      - when: "true"
        effect: record
        entity: data.entities.x
        field: data.entities.x.fields.status
`, true},
		{"valid entity", `      - when: "true"
        effect: record
        entity: data.entities.x
`, false},
		{"unknown entity for record", `      - when: "true"
        effect: record
        entity: data.entities.missing
`, true},
		{"allow with field", `      - when: "true"
        effect: allow
        field: data.entities.x.fields.status
`, true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			writeCapFile(t, root, rel, doc(tc.decision))
			d, err := loadYAML(filepath.Join(root, rel))
			if err != nil {
				t.Fatal(err)
			}
			c.errs = nil
			c.checkRuleDoc(d, rel, schema, map[string]bool{"cap.services.x.services.create": true})
			got := strings.Contains(strings.Join(c.errs, "\n"), "policy-decision")
			if got != tc.want {
				t.Fatalf("policy-decision = %v, want %v: %s", got, tc.want, strings.Join(c.errs, "\n"))
			}
			if tc.want {
				mustContainRule(t, c.errs, "policy-decision")
			}
		})
	}
}
