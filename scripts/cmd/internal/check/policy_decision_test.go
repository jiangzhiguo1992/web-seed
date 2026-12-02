package check

import (
	"path/filepath"
	"strings"
	"testing"
)

func policyDecisionDoc(decision string) string {
	return `id: feature.flows.x
summary: "x"
owner_module: x
schema_version: 1
stability: draft
do_not: []
scope: api
steps: [ ]
rules:
  - id: p1
    kind: policy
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
		{"unknown call target", `    decision:
      - when: "true"
        effect: call
        target: cap.services.x.services.missing
`, "policy-decision", true},
		{"bad forbid value", `    decision:
      - when: "true"
        effect: forbid
        target: verification_action
        value: patch
`, "policy-decision", true},
		{"allow with target", `    decision:
      - when: "true"
        effect: allow
        target: cap.services.x.services.call
`, "policy-decision", true},
		{"valid deny", `    decision:
      - when: "true"
        effect: deny
        error: platform.errors.common.errors.COMMON_FORBIDDEN
`, "policy-decision", false},
		{"valid call", `    decision:
      - when: "true"
        effect: call
        target: cap.services.x.services.call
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
			c := &Checker{root: root, errCodeSet: map[string]bool{"COMMON_FORBIDDEN": true}}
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

func TestPolicyTargetRules(t *testing.T) {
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
	doc := func(targets, target string) string {
		return `id: feature.flows.x
summary: "x"
owner_module: x
schema_version: 1
stability: draft
do_not: []
scope: api
steps: [ ]
` + targets + `
rules:
  - id: p1
    kind: policy
    summary: "p"
    errors: [ platform.errors.common.errors.COMMON_INTERNAL ]
    decision:
      - when: "true"
        effect: set
        target: ` + target + `
    implemented_by: [ cap.services.x.services.create ]
`
	}
	validTargets := `policy_targets:
  - id: x.status
    entity: data.entities.x
    field: status`
	cases := []struct {
		name    string
		targets string
		target  string
		want    bool
	}{
		{"registered", validTargets, "x.status", false},
		{"unregistered", validTargets, "x.missing", true},
		{"unknown entity", `policy_targets:
  - id: x.status
    entity: data.entities.missing
    field: status`, "x.status", true},
		{"unknown field", validTargets, "x.missing", true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			writeCapFile(t, root, rel, doc(tc.targets, tc.target))
			d, err := loadYAML(filepath.Join(root, rel))
			if err != nil {
				t.Fatal(err)
			}
			c.errs = nil
			c.checkRuleDoc(d, rel, schema, map[string]bool{"cap.services.x.services.create": true})
			got := strings.Contains(strings.Join(c.errs, "\n"), "policy-target")
			if got != tc.want {
				t.Fatalf("policy-target = %v, want %v: %s", got, tc.want, strings.Join(c.errs, "\n"))
			}
			if tc.want {
				mustContainRule(t, c.errs, "policy-target")
			}
		})
	}
}
