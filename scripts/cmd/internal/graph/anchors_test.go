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
		{ID: "cap.protocols.http.x.paths.admin.v1.x.get", Count: 1},
		{ID: "cap.protocols.http.x.paths.admin.v1.x.get", Count: 2},
	})
	if len(refs) != 1 || refs[0].Count != 3 {
		t.Fatalf("mergeRefs = %v", refs)
	}
}

func TestCronStartStopWriteAndCheck(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.crons.yaml", `id: meta.cap.crons
targets:
  dir: contracts/capabilities
  glob: crons.yaml
  id: cap.crons
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: cleanup
    steps:
      - id: run
        kind: logic
        input: [ ]
        output: [ ]
        errors: [ ]
        rules: [ ]
        goto: $end
  - id: watch
    steps:
      - id: start
        kind: cron_start
        input: [ ]
        output: [ ]
        errors: [ ]
        cron: cap.crons.crons.cleanup
        rules: [ ]
        goto: $end
      - id: stop
        kind: cron_stop
        input: [ ]
        output: [ ]
        errors: [ ]
        cron: cap.crons.crons.cleanup
        rules: [ ]
        goto: $end
`)
	writeFixture(t, root, "contracts/capabilities/crons.yaml", `id: cap.crons
crons:
  - id: cleanup
    summary: "x"
    service: cap.services.x.services.cleanup
    start_by:
      - cap.services.x.services.watch.steps.start
    stop_by: []
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	wantStarts := []string{"cap.services.x.services.watch.steps.start"}
	wantStops := []string{"cap.services.x.services.watch.steps.stop"}
	if !sameSet(a.CronStarts["cap.crons.crons.cleanup"], wantStarts) {
		t.Fatalf("cron starts = %v, want %v", a.CronStarts["cap.crons.crons.cleanup"], wantStarts)
	}
	if !sameSet(a.CronStops["cap.crons.crons.cleanup"], wantStops) {
		t.Fatalf("cron stops = %v, want %v", a.CronStops["cap.crons.crons.cleanup"], wantStops)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/crons.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "    start_by:\n      - cap.services.x.services.watch.steps.start\n    stop_by:\n      - cap.services.x.services.watch.steps.stop") {
		t.Fatalf("cron start_by/stop_by were not written:\n%s", b)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("unexpected cron drift after write: %v", drift)
	}
	svc, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/services/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svc), "        errors: [ ]\n        cron: cap.crons.crons.cleanup\n") {
		t.Fatalf("cron field order changed after write:\n%s", svc)
	}

}

func TestCronStartStopStale(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.crons.yaml", `id: meta.cap.crons
targets:
  dir: contracts/capabilities
  glob: crons.yaml
  id: cap.crons
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: cleanup
    steps:
      - id: run
        kind: logic
        input: [ ]
        output: [ ]
        errors: [ ]
        rules: [ ]
        goto: $end
`)
	writeFixture(t, root, "contracts/capabilities/crons.yaml", `id: cap.crons
crons:
  - id: cleanup
    summary: "x"
    service: cap.services.x.services.cleanup
    start_by:
      - cap.services.x.services.cleanup.steps.missing
    stop_by: []
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	if changed, err := a.Write(root); err != nil {
		t.Fatal(err)
	} else if len(changed) != 0 {
		t.Fatalf("second write must be idempotent: %v", changed)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("unexpected drift: %v", drift)
	}
	writeFixture(t, root, "contracts/capabilities/crons.yaml", `id: cap.crons
crons:
  - id: cleanup
    summary: "x"
    service: cap.services.x.services.cleanup
    start_by:
      - cap.services.x.services.cleanup.steps.missing
      - cap.services.x.services.cleanup.steps.other
    stop_by: []
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) == 0 {
		t.Fatal("stale start_by entry was not reported")
	}
}

func TestCronStartStopInsertMissingFields(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.crons.yaml", `id: meta.cap.crons
targets:
  dir: contracts/capabilities
  glob: crons.yaml
  id: cap.crons
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: cleanup
    steps:
      - id: run
        kind: logic
        input: [ ]
        output: [ ]
        errors: [ ]
        rules: [ ]
        goto: $end
  - id: watch
    steps:
      - id: start
        kind: cron_start
        input: [ ]
        output: [ ]
        errors: [ ]
        cron: cap.crons.crons.cleanup
        rules: [ ]
        goto: $end
      - id: stop
        kind: cron_stop
        input: [ ]
        output: [ ]
        errors: [ ]
        cron: cap.crons.crons.cleanup
        rules: [ ]
        goto: $end
`)
	writeFixture(t, root, "contracts/capabilities/crons.yaml", `id: cap.crons
crons:
  - id: cleanup
    summary: "x"
    service: cap.services.x.services.cleanup
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "contracts/capabilities/crons.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	want := `    service: cap.services.x.services.cleanup
    start_by:
      - cap.services.x.services.watch.steps.start
    stop_by:
      - cap.services.x.services.watch.steps.stop
    schedule: "*/5 * * * *"`
	if !strings.Contains(got, want) {
		t.Fatalf("cron fields inserted at wrong position:\n%s", got)
	}
	doc, err := loadYAML(path)
	if err != nil {
		t.Fatalf("generated cron file is invalid YAML: %v\n%s", err, got)
	}
	item, _ := asMap(asList(doc["crons"])[0])
	if !sameSet(stringList(item["start_by"]), []string{"cap.services.x.services.watch.steps.start"}) {
		t.Fatalf("start_by = %v", item["start_by"])
	}
	if !sameSet(stringList(item["stop_by"]), []string{"cap.services.x.services.watch.steps.stop"}) {
		t.Fatalf("stop_by = %v", item["stop_by"])
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("unexpected drift after insert: %v", drift)
	}
}

func TestMountServicesWriteAndCheck(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.protocols.http.yaml", `id: meta.cap.protocols.http
targets:
  dir: contracts/capabilities/protocols/http
  glob: "*.yaml"
  id: "cap.protocols.http.<file>"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: create
    steps:
      - { id: run, kind: logic, output: [], errors: [], rules: [], goto: $end }
  - id: consume
    steps:
      - { id: run, kind: logic, output: [], errors: [], rules: [], goto: $end }
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
mount:

paths:
  admin:
    v1:
      a:
        get:
          service: cap.services.x.services.create
      b:
        post:
          service: cap.services.x.services.consume
`)
	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cap.services.x.services.consume", "cap.services.x.services.create"}
	if got := a.MountServices["contracts/capabilities/protocols/http/x.yaml"]; !sameSet(got, want) {
		t.Fatalf("MountServices = %v, want %v", got, want)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/protocols/http/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, "mount:\n  services:\n    - cap.services.x.services.consume\n    - cap.services.x.services.create\n  sub_modules: [ a, b ]\n\npaths:") {
		t.Fatalf("mount.services was not inserted before the block separator:\n%s", got)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("unexpected drift after write: %v", drift)
	}
	writeFixture(t, root, "contracts/capabilities/protocols/http/x.yaml", strings.Replace(got, "    - cap.services.x.services.create", "    - cap.services.x.services.missing", 1))
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) == 0 {
		t.Fatal("mount.services drift was not detected")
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
	writeFixture(t, root, "contracts/_meta/cap.queues.yaml", `id: meta.cap.queues
targets:
  dir: contracts/capabilities
  glob: "queues.yaml"
  id: "cap.queues"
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
        kind: queue
        queue: cap.queues.queues.created
  - id: activate
    steps:
      - id: transition
        kind: logic
        rules: [ { rule: feature.flows.x.rules.r1 } ]
        lifecycles:
          - cap.lifecycles.x.transitions.activate
          - cap.lifecycles.x.gates.from_pending
      - id: emit_activated
        kind: queue
        queue: cap.queues.queues.activated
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
    description: "检查状态是否允许"
    values: [pending]
    implemented_by: []
  - id: from_pending_active
    description: "检查状态是否允许"
    values: [pending, active]
    implemented_by: []
`)
	writeFixture(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
queues:
  - id: created
    summary: "x"
    kind: event
    payload: [ { id: id, type: _types.customs.id, required: true, description: "消息 ID" }, { id: value, type: _types.basics.integer, required: true, description: "x" } ]
    emitted_by: []
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.consume

  - id: activated
    summary: "x"
    kind: event
    payload: [ { id: id, type: _types.customs.id, required: true, description: "消息 ID" }, { id: value, type: _types.basics.integer, required: true, description: "x" } ]
    emitted_by: []
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.consume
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
		"  - id: from_pending\n    description: \"检查状态是否允许\"\n    values: [pending]\n    implemented_by:\n      - cap.services.x.services.activate.steps.transition",
		"  - id: from_pending_active\n    description: \"检查状态是否允许\"\n    values: [pending, active]\n    implemented_by:\n      - cap.services.x.services.delete.steps.soft_delete",
	} {
		if !strings.Contains(string(lifecycle), want) {
			t.Fatalf("lifecycle missing %q:\n%s", want, lifecycle)
		}
	}
	queues, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/queues.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"emitted_by:\n      - cap.services.x.services.create.steps.emit_created",
		"emitted_by:\n      - cap.services.x.services.activate.steps.emit_activated",
	} {
		if !strings.Contains(string(queues), want) {
			t.Fatalf("queues missing %q:\n%s", want, queues)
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

func TestInitsBackendAnchors(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/cap.crons.yaml", `id: meta.cap.crons
targets:
  dir: contracts/capabilities
  glob: crons.yaml
  id: cap.crons
`)
	writeFixture(t, root, "contracts/_meta/platform.inits.yaml", `id: meta.platform.inits
targets:
  dir: contracts/platform
  glob: inits.yaml
  id: platform.inits
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: init_cache
    steps:
      - id: run
        kind: logic
        input: [ ]
        output: [ ]
        errors: [ ]
        rules: [ ]
        goto: $end
`)
	writeFixture(t, root, "contracts/capabilities/crons.yaml", `id: cap.crons
crons:
  - id: cleanup
    summary: "x"
    service: cap.services.x.services.init_cache
    start_by: [ ]
    stop_by: [ ]
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	writeFixture(t, root, "contracts/platform/inits.yaml", `id: platform.inits
backend:
  - { id: init_cache, summary: "x", service: cap.services.x.services.init_cache }
  - { id: start_cleanup, summary: "x", cron: cap.crons.crons.cleanup }
frontend:
  admin: [ ]
`)
	target, err := resolveTarget(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(a.CronStarts["cap.crons.crons.cleanup"], []string{"platform.inits.backend.start_cleanup"}) {
		t.Fatalf("cron starts = %v", a.CronStarts["cap.crons.crons.cleanup"])
	}
	if !sameSet(a.ServiceUsedBy["cap.services.x.services.init_cache"], []string{"cap.crons.crons.cleanup", "platform.inits.backend.init_cache"}) {
		t.Fatalf("service used_by = %v", a.ServiceUsedBy["cap.services.x.services.init_cache"])
	}
}
