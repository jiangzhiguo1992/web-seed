package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStepClosureWriteAndCheck(t *testing.T) {
	root := t.TempDir()
	for _, meta := range []struct {
		name string
		id   string
		dir  string
	}{
		{"cap.services", "cap.services", "contracts/capabilities/services"},
		{"data.queries", "data.queries", "contracts/data/queries"},
		{"data.entities", "data.entities", "contracts/data/entities"},
		{"cap.lifecycles", "cap.lifecycles", "contracts/capabilities/lifecycles"},
		{"cap.events", "cap.events", "contracts/capabilities/events"},
	} {
		writeFixture(t, root, "contracts/_meta/"+meta.name+".yaml", "id: meta."+meta.id+"\ntargets:\n  dir: "+meta.dir+"\n  glob: \"*.yaml\"\n  id: \""+meta.id+".<file>\"\n")
	}
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: child
    steps:
      - id: load
        kind: query
        query: data.queries.x.queries.get
        lifecycles: [ cap.lifecycles.x.create ]
        rules: [ ]
        errors: [ ]
      - id: own
        kind: logic
        rules:
          - { rule: feature.flows.x.rules.r2, source: [ self ] }
        errors: [ ]
  - id: parent
    steps:
      - id: call
        kind: service
        service: cap.services.x.services.child
        rules:
          - { rule: feature.flows.x.rules.r2, source: [ cap.services.x.services.child.steps.own ] }
        errors: [ ]
`)
	writeFixture(t, root, "contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - { id: get, errors: [ platform.errors.common.errors.QUERY ] }
`)
	writeFixture(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
states:
  values: [ pending, active ]
create:
  requires:
    - rules: [ feature.flows.x.rules.r1 ]
      on_violation: platform.errors.common.errors.COMMON_INTERNAL
`)
	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if a.StepClosure == nil {
		t.Fatal("step closure not loaded")
	}
	if got := a.Rules["feature.flows.x.rules.r2"]; len(got) != 1 || got[0] != "cap.services.x.services.child.steps.own" {
		t.Fatalf("rules = %v", got)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	drift, err := a.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("drift after write: %v", drift)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/services/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		`- { rule: feature.flows.x.rules.r1, source: [ cap.lifecycles.x.create ] }`,
		`- { error: platform.errors.common.errors.COMMON_INTERNAL, sources: [ cap.lifecycles.x.create ] }`,
		`- { error: platform.errors.common.errors.QUERY, sources: [ data.queries.x.queries.get ] }`,
		`- { rule: feature.flows.x.rules.r1, source: [ cap.services.x.services.child.steps.load ] }`,
		`- { error: platform.errors.common.errors.COMMON_INTERNAL, sources: [ cap.services.x.services.child.steps.load ] }`,
		`- { error: platform.errors.common.errors.QUERY, sources: [ cap.services.x.services.child.steps.load ] }`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q:\n%s", want, text)
		}
	}
}
