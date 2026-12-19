package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFlowStepValidationAndLifecycleAnchors 验证 flow step 与 service step 共用
// validation.used_by 和 lifecycle implemented_by 反向索引，且 Write 会真正落盘。
func TestFlowStepValidationAndLifecycleAnchors(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "contracts/_meta/feature.flows.yaml", `id: meta.feature.flows
targets:
  dir: "contracts/features/flows"
  glob: "*.yaml"
  id: "feature.flows.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.lifecycles.yaml", `id: meta.cap.lifecycles
targets:
  dir: "contracts/capabilities/lifecycles"
  glob: "*.yaml"
  id: "cap.lifecycles.<file>"
`)
	writeFixture(t, root, "contracts/features/flows/x.yaml", `id: feature.flows.x
operations:
  - id: submit
    steps:
      - id: guard
        kind: backend
        validations: [ data.entities.e1.validation.v ]
        lifecycles:
          - cap.lifecycles.x.create
          - cap.lifecycles.x.transitions.go
          - cap.lifecycles.x.gates.ready
`)
	writeFixture(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
create:
  implemented_by: []
transitions:
  - id: go
    implemented_by: []
gates:
  - id: ready
    implemented_by: []
`)

	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	const flowStep = "feature.flows.x.operations.submit.steps.guard"
	got := snap.Validations["data.entities.e1.validation.v"]
	if len(got) != 2 {
		t.Fatalf("validation used_by = %v, want service and flow step", got)
	}
	foundFlow := false
	for _, id := range got {
		if id == flowStep {
			foundFlow = true
		}
	}
	if !foundFlow {
		t.Fatalf("validation used_by %v does not contain %s", got, flowStep)
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}

	entity, _ := os.ReadFile(filepath.Join(root, "contracts/data/entities/e1.yaml"))
	if !strings.Contains(string(entity), "- "+flowStep) {
		t.Fatalf("flow step was not written to validation.used_by:\n%s", entity)
	}
	lc, _ := os.ReadFile(filepath.Join(root, "contracts/capabilities/lifecycles/x.yaml"))
	for _, want := range []string{"create:\n  implemented_by:\n    - " + flowStep, "  - id: go\n    implemented_by:\n      - " + flowStep, "  - id: ready\n    implemented_by:\n      - " + flowStep} {
		if !strings.Contains(string(lc), want) {
			t.Fatalf("flow step was not written to lifecycle anchor %q:\n%s", want, lc)
		}
	}
	drift, err := snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("unexpected drift after Write: %v", drift)
	}
}
