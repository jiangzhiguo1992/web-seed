package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
)

func TestMergeRefsSumsCounts(t *testing.T) {
	refs := mergeRefs([]i18nusage.Ref{
		{ID: "cap.protocols.http.x.paths./x.get", Count: 1},
		{ID: "cap.protocols.http.x.paths./x.get", Count: 2},
	})
	if len(refs) != 1 || refs[0].Count != 3 {
		t.Fatalf("mergeRefs = %v", refs)
	}
}

func TestAnchorsWriteAndCheck(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/feature.flows.yaml", `id: meta.feature.flows
targets:
  dir: contracts/features/flows
  glob: "*.yaml"
  id: "feature.flows.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.lifecycles.yaml", `id: meta.cap.lifecycles
targets:
  dir: contracts/capabilities/lifecycles
  glob: "*.yaml"
  id: "cap.lifecycles.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.events.yaml", `id: meta.cap.events
targets:
  dir: contracts/capabilities/events
  glob: "*.yaml"
  id: "cap.events.<file>"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
owner_module: platform.registry.modules.x
services:
  - id: create
    steps:
      - id: create
        kind: logic
        rules: [ { rule: feature.flows.x.rules.r1 } ]
        lifecycles: [ cap.lifecycles.x.create ]
      - id: emit_created
        kind: events
        events: [ cap.events.x.topics.created ]
  - id: activate
    steps:
      - id: transition
        kind: logic
        rules: [ { rule: feature.flows.x.rules.r1 } ]
        lifecycles:
          - cap.lifecycles.x.transitions.activate
          - cap.lifecycles.x.gates.from_pending
      - id: emit_activated
        kind: events
        events: [ cap.events.x.topics.activated ]
  - id: delete
    steps:
      - id: soft_delete
        kind: logic
        lifecycles:
          - cap.lifecycles.x.destroy
          - cap.lifecycles.x.gates.from_pending_active
  - id: consume
    steps:
      - id: handle
        kind: logic
`)
	writeFixture(t, root, "contracts/features/flows/x.yaml", `id: feature.flows.x
operations:
  - id: create
    steps:
      - id: create
        kind: backend
        rules:
          - rule: feature.flows.x.rules.r1
            implemented_by: []
rules:
  - id: r1
    used_by: []
`)
	writeFixture(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
subjects:
  - { entity: data.entities.x, field: status }
states:
  values: [pending, active, deleted]
  initial: pending
  final: [deleted]
create:
  implemented_by: []
destroy:
  implemented_by: []
transitions:
  - id: activate
    description: "a"
    from: [pending]
    to: active
    implemented_by: []
gates:
  - id: from_pending
    values: [pending]
    implemented_by: []
  - id: from_pending_active
    values: [pending, active]
    implemented_by: []
`)
	writeFixture(t, root, "contracts/capabilities/events/x.yaml", `id: cap.events.x
topics:
  - id: created
    summary: "x"
    publish:
      payload: [ { id: value, type: _types.basics.integer, required: true, description: "x" } ]
      emitted_by: []

  - id: activated
    summary: "x"
    publish:
      payload: [ { id: value, type: _types.basics.integer, required: true, description: "x" } ]
      emitted_by: []
`)

	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	drift, err := a.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) == 0 {
		t.Fatal("expected drift before write")
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	drift, err = a.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("drift after write: %v", drift)
	}

	checks := map[string]string{
		"contracts/features/flows/x.yaml": "used_by:\n      - feature.flows.x.operations.create.steps.create",
	}
	for file, want := range checks {
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), want) {
			t.Fatalf("%s missing %q:\n%s", file, want, b)
		}
	}
	flowText, err := os.ReadFile(filepath.Join(root, "contracts/features/flows/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(flowText), "    implemented_by: []") {
		t.Fatalf("flow missing operation implemented_by block:\n%s", flowText)
	}
	lifecycle, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/lifecycles/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"implemented_by:\n    - cap.services.x.services.create.steps.create",
		"implemented_by:\n    - cap.services.x.services.delete.steps.soft_delete",
		"implemented_by:\n      - cap.services.x.services.activate.steps.transition",
		"  - id: from_pending\n    values: [pending]\n    implemented_by:\n      - cap.services.x.services.activate.steps.transition",
		"  - id: from_pending_active\n    values: [pending, active]\n    implemented_by:\n      - cap.services.x.services.delete.steps.soft_delete",
	} {
		if !strings.Contains(string(lifecycle), want) {
			t.Fatalf("lifecycle missing %q:\n%s", want, lifecycle)
		}
	}
	events, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/events/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"emitted_by:\n        - cap.services.x.services.create.steps.emit_created",
		"emitted_by:\n        - cap.services.x.services.activate.steps.emit_activated",
		"emitted_by:\n        - cap.services.x.services.create.steps.emit_created\n\n  - id: activated",
	} {
		if !strings.Contains(string(events), want) {
			t.Fatalf("events missing %q:\n%s", want, events)
		}
	}
}

func TestAnchorsReplaceMultilineFields(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.lifecycles.yaml", `id: meta.cap.lifecycles
targets:
  dir: contracts/capabilities/lifecycles
  glob: "*.yaml"
  id: "cap.lifecycles.<file>"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
owner_module: platform.registry.modules.x
services:
  - id: create
    steps:
      - id: create
        kind: logic
        lifecycles: [ cap.lifecycles.x.create ]
  - id: activate
    steps:
      - id: transition
        kind: logic
        lifecycles:
          - cap.lifecycles.x.transitions.activate
          - cap.lifecycles.x.gates.from_pending
  - id: delete
    steps:
      - id: soft_delete
        kind: logic
        lifecycles:
          - cap.lifecycles.x.destroy
          - cap.lifecycles.x.gates.from_pending_active
`)
	writeFixture(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
subjects:
  - { entity: data.entities.x, field: status }
states:
  values: [pending, active, deleted]
  initial: pending
  final: [deleted]
create:
  implemented_by:
    - cap.services.x.services.create.steps.old
destroy:
  implemented_by:
    - cap.services.x.services.delete.steps.old
transitions:
  - id: activate
    description: "a"
    from: [pending]
    to: active
    implemented_by:
      - cap.services.x.services.activate.steps.old
gates:
  - id: from_pending
    values: [pending]
    implemented_by: []
  - id: from_pending_active
    values: [pending, active]
    implemented_by: []
`)

	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) == 0 {
		t.Fatal("expected drift before write")
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("drift after write: %v", drift)
	}
	lifecycle, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/lifecycles/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(lifecycle)
	for _, want := range []string{
		"implemented_by:\n    - cap.services.x.services.create.steps.create",
		"implemented_by:\n    - cap.services.x.services.delete.steps.soft_delete",
		"implemented_by:\n      - cap.services.x.services.activate.steps.transition",
		"  - id: from_pending\n    values: [pending]\n    implemented_by:\n      - cap.services.x.services.activate.steps.transition",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("lifecycle missing %q:\n%s", want, text)
		}
	}
	for _, stale := range []string{"create.old", "delete.old", "activate.old"} {
		if strings.Contains(text, stale) {
			t.Fatalf("lifecycle still contains %q:\n%s", stale, text)
		}
	}
}

func TestSyncStepRuleFieldInlineRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow.yaml")
	body := `operations:
  - id: op
    steps:
      - id: step
        rules:
          - { rule: feature.flows.x.rules.r1 }
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncStepRuleField(path, "op", "step", "feature.flows.x.rules.r1", []string{"cap.services.x.services.create"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected write")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if !strings.Contains(text, "          - { rule: feature.flows.x.rules.r1, implemented_by: [ cap.services.x.services.create ] }") {
		t.Fatalf("inline rule not updated:\n%s", text)
	}
}
