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
		{ID: "biz.protocols.http.x.paths.admin.v1.x.get", Count: 1},
		{ID: "biz.protocols.http.x.paths.admin.v1.x.get", Count: 2},
	})
	if len(refs) != 1 || refs[0].Count != 3 {
		t.Fatalf("mergeRefs = %v", refs)
	}
}

func TestCronStartStopWriteAndCheck(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/biz.services.yaml", `id: meta.biz.services
targets:
  dir: contracts/biz/services
  glob: "*.yaml"
  id: "biz.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.crons.yaml", `id: meta.biz.crons
targets:
  dir: contracts/biz
  glob: crons.yaml
  id: biz.crons
`)
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: Cleanup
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
        cron: biz.crons.crons.Cleanup
        rules: [ ]
        goto: $end
      - id: stop
        kind: cron_stop
        input: [ ]
        output: [ ]
        errors: [ ]
        cron: biz.crons.crons.Cleanup
        rules: [ ]
        goto: $end
`)
	writeFixture(t, root, "contracts/biz/crons.yaml", `id: biz.crons
crons:
  - id: Cleanup
    summary: "x"
    service: biz.services.x.services.cleanup
    start_by:
      - biz.services.x.services.watch.steps.start
    stop_by: []
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	target, err := resolveTarget(root, "biz.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	wantStarts := []string{"biz.services.x.services.watch.steps.start"}
	wantStops := []string{"biz.services.x.services.watch.steps.stop"}
	if !sameSet(a.CronStarts["biz.crons.crons.Cleanup"], wantStarts) {
		t.Fatalf("cron starts = %v, want %v", a.CronStarts["biz.crons.crons.Cleanup"], wantStarts)
	}
	if !sameSet(a.CronStops["biz.crons.crons.Cleanup"], wantStops) {
		t.Fatalf("cron stops = %v, want %v", a.CronStops["biz.crons.crons.Cleanup"], wantStops)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/biz/crons.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "    start_by:\n      - biz.services.x.services.watch.steps.start\n    stop_by:\n      - biz.services.x.services.watch.steps.stop") {
		t.Fatalf("cron start_by/stop_by were not written:\n%s", b)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("unexpected cron drift after write: %v", drift)
	}
	svc, err := os.ReadFile(filepath.Join(root, "contracts/biz/services/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svc), "        errors: [ ]\n        cron: biz.crons.crons.Cleanup\n") {
		t.Fatalf("cron field order changed after write:\n%s", svc)
	}

}

func TestCronStartStopStale(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/biz.services.yaml", `id: meta.biz.services
targets:
  dir: contracts/biz/services
  glob: "*.yaml"
  id: "biz.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.crons.yaml", `id: meta.biz.crons
targets:
  dir: contracts/biz
  glob: crons.yaml
  id: biz.crons
`)
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: Cleanup
    steps:
      - id: run
        kind: logic
        input: [ ]
        output: [ ]
        errors: [ ]
        rules: [ ]
        goto: $end
`)
	writeFixture(t, root, "contracts/biz/crons.yaml", `id: biz.crons
crons:
  - id: Cleanup
    summary: "x"
    service: biz.services.x.services.cleanup
    start_by:
      - biz.services.x.services.cleanup.steps.missing
    stop_by: []
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	target, err := resolveTarget(root, "biz.services")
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
	writeFixture(t, root, "contracts/biz/crons.yaml", `id: biz.crons
crons:
  - id: Cleanup
    summary: "x"
    service: biz.services.x.services.cleanup
    start_by:
      - biz.services.x.services.cleanup.steps.missing
      - biz.services.x.services.cleanup.steps.other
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
	writeFixture(t, root, "contracts/_meta/biz.services.yaml", `id: meta.biz.services
targets:
  dir: contracts/biz/services
  glob: "*.yaml"
  id: "biz.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.crons.yaml", `id: meta.biz.crons
targets:
  dir: contracts/biz
  glob: crons.yaml
  id: biz.crons
`)
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: Cleanup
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
        cron: biz.crons.crons.Cleanup
        rules: [ ]
        goto: $end
      - id: stop
        kind: cron_stop
        input: [ ]
        output: [ ]
        errors: [ ]
        cron: biz.crons.crons.Cleanup
        rules: [ ]
        goto: $end
`)
	writeFixture(t, root, "contracts/biz/crons.yaml", `id: biz.crons
crons:
  - id: Cleanup
    summary: "x"
    service: biz.services.x.services.cleanup
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	target, err := resolveTarget(root, "biz.services")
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
	path := filepath.Join(root, "contracts/biz/crons.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	want := `    service: biz.services.x.services.cleanup
    start_by:
      - biz.services.x.services.watch.steps.start
    stop_by:
      - biz.services.x.services.watch.steps.stop
    schedule: "*/5 * * * *"`
	if !strings.Contains(got, want) {
		t.Fatalf("cron fields inserted at wrong position:\n%s", got)
	}
	doc, err := loadYAML(path)
	if err != nil {
		t.Fatalf("generated cron file is invalid YAML: %v\n%s", err, got)
	}
	item, _ := asMap(asList(doc["crons"])[0])
	if !sameSet(stringList(item["start_by"]), []string{"biz.services.x.services.watch.steps.start"}) {
		t.Fatalf("start_by = %v", item["start_by"])
	}
	if !sameSet(stringList(item["stop_by"]), []string{"biz.services.x.services.watch.steps.stop"}) {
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
	writeFixture(t, root, "contracts/_meta/biz.services.yaml", `id: meta.biz.services
targets:
  dir: contracts/biz/services
  glob: "*.yaml"
  id: "biz.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.protocols.http.yaml", `id: meta.biz.protocols.http
targets:
  dir: contracts/biz/protocols/http
  glob: "*.yaml"
  id: "biz.protocols.http.<file>"
`)
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: create
    steps:
      - { id: run, kind: logic, output: [], errors: [], rules: [], goto: $end }
  - id: consume
    steps:
      - { id: run, kind: logic, output: [], errors: [], rules: [], goto: $end }
`)
	writeFixture(t, root, "contracts/biz/protocols/http/x.yaml", `id: biz.protocols.http.x
mount:

paths:
  admin:
    v1:
      a:
        get:
          service: biz.services.x.services.create
      b:
        post:
          service: biz.services.x.services.consume
`)
	target, err := resolveTarget(root, "biz.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"biz.services.x.services.consume", "biz.services.x.services.create"}
	if got := a.MountServices["contracts/biz/protocols/http/x.yaml"]; !sameSet(got, want) {
		t.Fatalf("MountServices = %v, want %v", got, want)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/biz/protocols/http/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, "mount:\n  services:\n    - biz.services.x.services.consume\n    - biz.services.x.services.create\n  flows: [ ]\n\npaths:") {
		t.Fatalf("mount.services was not inserted before the block separator:\n%s", got)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("unexpected drift after write: %v", drift)
	}
	writeFixture(t, root, "contracts/biz/protocols/http/x.yaml", strings.Replace(got, "    - biz.services.x.services.create", "    - biz.services.x.services.missing", 1))
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) == 0 {
		t.Fatal("mount.services drift was not detected")
	}
}

func TestAnchorsWriteAndCheck(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/biz.services.yaml", `id: meta.biz.services
targets:
  dir: contracts/biz/services
  glob: "*.yaml"
  id: "biz.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/view.flows.yaml", `id: meta.view.flows
targets:
  dir: contracts/view/flows
  glob: "*.yaml"
  id: "view.flows.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.lifecycles.yaml", `id: meta.biz.lifecycles
targets:
  dir: contracts/biz/lifecycles
  glob: "*.yaml"
  id: "biz.lifecycles.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.queues.yaml", `id: meta.biz.queues
targets:
  dir: contracts/biz
  glob: "queues.yaml"
  id: "biz.queues"
`)
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
owner_module: plug.registry.modules.x
services:
  - id: create
    steps:
      - id: create
        kind: logic
        rules: [ biz.services.x.rules.r1 ]
        lifecycles: [ biz.lifecycles.x.create ]
      - id: emit_created
        kind: queue
        queue: biz.queues.queues.created
  - id: activate
    steps:
      - id: transition
        kind: logic
        rules: [ biz.services.x.rules.r1 ]
        lifecycles:
          - biz.lifecycles.x.transitions.activate
          - biz.lifecycles.x.gates.from_pending
      - id: emit_activated
        kind: queue
        queue: biz.queues.queues.activated
  - id: delete
    steps:
      - id: soft_delete
        kind: logic
        lifecycles:
          - biz.lifecycles.x.destroy
          - biz.lifecycles.x.gates.from_pending_active
  - id: consume
    steps:
      - id: handle
        kind: logic
rules:
  - id: r1
    summary: "服务端规则"
    used_by: []
`)
	writeFixture(t, root, "contracts/view/flows/x.yaml", `id: view.flows.x
operations:
  - id: create
    steps:
      - id: create
        kind: backend
        rules: [ view.flows.x.rules.r1 ]
rules:
  - id: r1
    used_by: []
`)
	writeFixture(t, root, "contracts/biz/lifecycles/x.yaml", `id: biz.lifecycles.x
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
	writeFixture(t, root, "contracts/biz/queues.yaml", `id: biz.queues
queues:
  - id: created
    summary: "x"
    kind: event
    payload: [ { id: id, type: _types.customs.Id, required: true, description: "消息 ID" }, { id: value, type: _types.basics.integer, required: true, description: "x" } ]
    emitted_by: [ plug.protocol.http.middleware.notreal ]
    consumers:
      - id: consume
        summary: "x"
        service: biz.services.x.services.consume

  - id: activated
    summary: "x"
    kind: event
    payload: [ { id: id, type: _types.customs.Id, required: true, description: "消息 ID" }, { id: value, type: _types.basics.integer, required: true, description: "x" } ]
    emitted_by: []
    consumers:
      - id: consume
        summary: "x"
        service: biz.services.x.services.consume
`)

	target, err := resolveTarget(root, "biz.services")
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
		"contracts/view/flows/x.yaml": "used_by:\n      - view.flows.x.operations.create.steps.create",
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
	flowText, err := os.ReadFile(filepath.Join(root, "contracts/view/flows/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(flowText), "    used_by: [ ]") {
		t.Fatalf("flow missing operation used_by block:\n%s", flowText)
	}
	lifecycle, err := os.ReadFile(filepath.Join(root, "contracts/biz/lifecycles/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"implemented_by:\n    - biz.services.x.services.create.steps.create",
		"implemented_by:\n    - biz.services.x.services.delete.steps.soft_delete",
		"implemented_by:\n      - biz.services.x.services.activate.steps.transition",
		"  - id: from_pending\n    description: \"检查状态是否允许\"\n    values: [pending]\n    implemented_by:\n      - biz.services.x.services.activate.steps.transition",
		"  - id: from_pending_active\n    description: \"检查状态是否允许\"\n    values: [pending, active]\n    implemented_by:\n      - biz.services.x.services.delete.steps.soft_delete",
	} {
		if !strings.Contains(string(lifecycle), want) {
			t.Fatalf("lifecycle missing %q:\n%s", want, lifecycle)
		}
	}
	queues, err := os.ReadFile(filepath.Join(root, "contracts/biz/queues.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"emitted_by:\n      - biz.services.x.services.create.steps.emit_created",
		"emitted_by:\n      - biz.services.x.services.activate.steps.emit_activated",
	} {
		if !strings.Contains(string(queues), want) {
			t.Fatalf("queues missing %q:\n%s", want, queues)
		}
	}
	if strings.Contains(string(queues), "middleware.notreal") {
		t.Fatalf("graph absorbed forged platform emitter instead of removing it:\n%s", queues)
	}
}

func TestAnchorsReplaceMultilineFields(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/biz.services.yaml", `id: meta.biz.services
targets:
  dir: contracts/biz/services
  glob: "*.yaml"
  id: "biz.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.lifecycles.yaml", `id: meta.biz.lifecycles
targets:
  dir: contracts/biz/lifecycles
  glob: "*.yaml"
  id: "biz.lifecycles.<file>"
`)
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
owner_module: plug.registry.modules.x
services:
  - id: create
    steps:
      - id: create
        kind: logic
        lifecycles: [ biz.lifecycles.x.create ]
  - id: activate
    steps:
      - id: transition
        kind: logic
        lifecycles:
          - biz.lifecycles.x.transitions.activate
          - biz.lifecycles.x.gates.from_pending
  - id: delete
    steps:
      - id: soft_delete
        kind: logic
        lifecycles:
          - biz.lifecycles.x.destroy
          - biz.lifecycles.x.gates.from_pending_active
`)
	writeFixture(t, root, "contracts/biz/lifecycles/x.yaml", `id: biz.lifecycles.x
subjects:
  - { entity: data.entities.x, field: status }
states:
  values: [pending, active, deleted]
  initial: pending
  final: [deleted]
create:
  implemented_by:
    - biz.services.x.services.create.steps.old
destroy:
  implemented_by:
    - biz.services.x.services.delete.steps.old
transitions:
  - id: activate
    description: "a"
    from: [pending]
    to: active
    implemented_by:
      - biz.services.x.services.activate.steps.old
gates:
  - id: from_pending
    values: [pending]
    implemented_by: []
  - id: from_pending_active
    values: [pending, active]
    implemented_by: []
`)

	target, err := resolveTarget(root, "biz.services")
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
	lifecycle, err := os.ReadFile(filepath.Join(root, "contracts/biz/lifecycles/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(lifecycle)
	for _, want := range []string{
		"implemented_by:\n    - biz.services.x.services.create.steps.create",
		"implemented_by:\n    - biz.services.x.services.delete.steps.soft_delete",
		"implemented_by:\n      - biz.services.x.services.activate.steps.transition",
		"  - id: from_pending\n    values: [pending]\n    implemented_by:\n      - biz.services.x.services.activate.steps.transition",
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

func TestInitsBackendAnchors(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/biz.services.yaml", `id: meta.biz.services
targets:
  dir: contracts/biz/services
  glob: "*.yaml"
  id: "biz.services.<file>"
`)
	writeFixture(t, root, "contracts/_meta/biz.crons.yaml", `id: meta.biz.crons
targets:
  dir: contracts/biz
  glob: crons.yaml
  id: biz.crons
`)
	writeFixture(t, root, "contracts/_meta/plug.inits.yaml", `id: meta.plug.inits
targets:
  dir: contracts/plug
  glob: inits.yaml
  id: plug.inits
`)
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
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
	writeFixture(t, root, "contracts/biz/crons.yaml", `id: biz.crons
crons:
  - id: Cleanup
    summary: "x"
    service: biz.services.x.services.init_cache
    start_by: [ ]
    stop_by: [ ]
    schedule: "*/5 * * * *"
    overlap: forbid
`)
	writeFixture(t, root, "contracts/plug/inits.yaml", `id: plug.inits
backend:
  - { id: initCache, summary: "x", service: biz.services.x.services.init_cache }
  - { id: startCleanup, summary: "x", cron: biz.crons.crons.Cleanup }
frontend:
  admin: [ ]
`)
	target, err := resolveTarget(root, "biz.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(a.CronStarts["biz.crons.crons.Cleanup"], []string{"plug.inits.backend.startCleanup"}) {
		t.Fatalf("cron starts = %v", a.CronStarts["biz.crons.crons.Cleanup"])
	}
	if !sameSet(a.ServiceUsedBy["biz.services.x.services.init_cache"], []string{"biz.crons.crons.Cleanup", "plug.inits.backend.initCache"}) {
		t.Fatalf("service used_by = %v", a.ServiceUsedBy["biz.services.x.services.init_cache"])
	}
}
