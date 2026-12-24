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
		{"biz.services", "biz.services", "contracts/biz/services"},
		{"data.queries", "data.queries", "contracts/data/queries"},
		{"data.entities", "data.entities", "contracts/data/entities"},
		{"data.tables", "data.tables", "contracts/data/tables"},
		{"biz.lifecycles", "biz.lifecycles", "contracts/biz/lifecycles"},
	} {
		writeFixture(t, root, "contracts/_meta/"+meta.name+".yaml", "id: meta."+meta.id+"\ntargets:\n  dir: "+meta.dir+"\n  glob: \"*.yaml\"\n  id: \""+meta.id+".<file>\"\n")
	}
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: child
    steps:
      - id: load
        kind: query
        query: { ref: data.queries.x.queries.Get, tx: none }
        lifecycles: [ biz.lifecycles.x.create ]
        rules: [ ]
        errors: [ ]
      - id: own
        kind: logic
        rules: [ ]
        errors: [ ]
  - id: parent
    steps:
      - id: call
        kind: service
        service: biz.services.x.services.child
        rules: [ ]
        errors: [ ]
`)
	writeFixture(t, root, "contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - { id: Get, errors: [ plug.errors.QUERY ] }
`)
	writeFixture(t, root, "contracts/biz/lifecycles/x.yaml", `id: biz.lifecycles.x
states:
  values: [ pending, active ]
create:
  requires:
    - lifecycle: biz.lifecycles.other
      description: "前置条件说明"
      subject: [ other_status ]
      states: [ pending ]
      on_violation: plug.errors.COMMON_INTERNAL
`)
	target, err := resolveTarget(root, "biz.services")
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
	b, err := os.ReadFile(filepath.Join(root, "contracts/biz/services/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		`- { error: plug.errors.COMMON_INTERNAL, sources: [ biz.lifecycles.x.create ] }`,
		`- { error: plug.errors.QUERY, sources: [ data.queries.x.queries.Get ] }`,
		`- { error: plug.errors.COMMON_INTERNAL, sources: [ biz.services.x.services.child.steps.load ] }`,
		`- { error: plug.errors.QUERY, sources: [ biz.services.x.services.child.steps.load ] }`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q:\n%s", want, text)
		}
	}
}
