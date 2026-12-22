package check

import (
	"strings"
	"testing"
)

func validFlowModelYAML() string {
	return `id: feature.flows.x
summary: "x"
owner_client: platform.registry.clients.web
schema_version: 1
stability: draft
do_not: ["x"]
info:
  name: X
  pages: [feature.pages.x]
  iframes: []
  popups: []
  protocols: []
  exports: [feature.flows.x.operations.create]
  pipelines:
    - id: main
      summary: "x"
      path:
        - { operation: create }
operations:
  - id: create
    summary: "x"
    export: true
    params: []
    returns:
      - { id: err, type: error, value: '*', nullable: false, description: "x" }
    steps:
      - id: create
        summary: "x"
        kind: frontend
        input: []
        output: []
        errors: []
        rules: [ feature.flows.x.rules.r1 ]
        goto: $end
    used_by: [feature.pages.x.actions.submit.steps.call]
rules:
  - id: r1
    summary: "x"
    used_by: [feature.flows.x.operations.create.steps.create]
`
}

func validFlowModelPageYAML() string {
	return `id: feature.pages.x
actions:
  submit:
    steps:
      - id: call
        kind: operations
        operation: feature.flows.x.operations.create
`
}

func newFlowModelChecker(t *testing.T, flow string) *Checker {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients:\n  web: {}\n")
	copyMeta(t, root, "feature.flows")
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/pages/x.yaml", validFlowModelPageYAML())
	writeCapFile(t, root, "contracts/features/flows/x.yaml", flow)
	c := &Checker{root: root}
	c.checkFeatureFlows()
	return c
}

func TestFlowModelFixtureValid(t *testing.T) {
	c := newFlowModelChecker(t, validFlowModelYAML())
	if len(c.errs) != 0 {
		t.Fatalf("valid flow model fixture reported: %v", c.errs)
	}
}

func TestFlowInfoNameRequired(t *testing.T) {
	c := newFlowModelChecker(t, strings.Replace(validFlowModelYAML(), "  name: X\n", "", 1))
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, `missing required field "name"`) {
		t.Fatalf("flow info.name must be required: %v", c.errs)
	}
}
