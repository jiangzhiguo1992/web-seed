package stepclosure

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) string {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServiceClosureCycle(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: a
    steps:
      - { id: call_b, kind: service, service: biz.services.x.services.b, rules: [], errors: [] }
  - id: b
    steps:
      - { id: call_a, kind: service, service: biz.services.x.services.a, rules: [], errors: [] }
`)
	model, err := Load(Sources{Services: []string{services}})
	if err != nil {
		t.Fatal(err)
	}
	if len(model.ServiceErrors()["biz.services.x.services.a"]) != 0 {
		t.Fatalf("cycle must not add errors: %v", model.ServiceErrors())
	}
}

func TestServiceClosure(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: child
    steps:
      - { id: a, kind: logic, errors: [plug.errors.CHILD], rules: [] }
      - { id: b, kind: logic, errors: [], rules: [] }
  - id: parent
    steps:
      - { id: c, kind: service, service: biz.services.x.services.child }
      - { id: d, kind: query, query: { ref: data.queries.x.queries.Get, tx: none } }
`)
	queries := writeFile(t, root, "contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - { id: Get, errors: [plug.errors.QUERY] }
`)
	model, err := Load(Sources{Services: []string{services}, Queries: []string{queries}})
	if err != nil {
		t.Fatal(err)
	}
	childErrors := model.ServiceErrors()["biz.services.x.services.child"]
	for _, want := range []string{"plug.errors.CHILD"} {
		if !childErrors[want] {
			t.Fatalf("child missing %s: %v", want, childErrors)
		}
	}
	parentErrors := model.ServiceErrors()["biz.services.x.services.parent"]
	for _, want := range []string{"plug.errors.CHILD", "plug.errors.QUERY"} {
		if !parentErrors[want] {
			t.Fatalf("parent missing %s: %v", want, parentErrors)
		}
	}
	expectedErrors := model.ExpectedErrors("biz.services.x.services.parent", "c")
	for _, source := range []string{
		"biz.services.x.services.child.steps.a",
	} {
		if !expectedErrors["plug.errors.CHILD"][source] {
			t.Fatalf("expected child error from %s, got %v", source, expectedErrors)
		}
	}
}

func TestQueryConstraintErrorsInClosure(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: s
    steps:
      - { id: write, kind: query, query: { ref: data.queries.x.queries.Create, tx: none }, errors: [], rules: [] }
`)
	queries := writeFile(t, root, "contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - { id: Create, errors: [ ], constraints: [ data.tables.x.constraints.ck_x_state ] }
`)
	tables := writeFile(t, root, "contracts/data/tables/x.yaml", `id: data.tables.x
constraints:
  - { id: ck_x_state, on_violation: plug.errors.account.errors.STATE_INVALID }
`)
	model, err := Load(Sources{Services: []string{services}, Queries: []string{queries}, Tables: []string{tables}})
	if err != nil {
		t.Fatal(err)
	}
	errs := model.ServiceErrors()["biz.services.x.services.s"]
	if !errs["plug.errors.account.errors.STATE_INVALID"] {
		t.Fatalf("constraint error missing from service closure: %v", errs)
	}
	expected := model.ExpectedErrors("biz.services.x.services.s", "write")
	if !expected["plug.errors.account.errors.STATE_INVALID"]["data.queries.x.queries.Create"] {
		t.Fatalf("constraint error source missing: %v", expected)
	}
}

func TestStepSourceSelf(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: s
    steps:
      - id: own
        kind: logic
        errors: [plug.errors.OWN]
        rules: []
`)
	model, err := Load(Sources{Services: []string{services}})
	if err != nil {
		t.Fatal(err)
	}
	errs := model.MergedErrors("biz.services.x.services.s", "own")
	if len(errs) != 1 || len(errs[0].Sources) != 1 || errs[0].Sources[0] != "self" {
		t.Fatalf("errors = %+v", errs)
	}
}

func TestMergedDropsStaleSource(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: s
    steps:
      - id: st
        kind: logic
        rules: []
        errors: [ { error: plug.errors.GONE, sources: biz.services.x.services.gone } ]
`)
	model, err := Load(Sources{Services: []string{services}})
	if err != nil {
		t.Fatal(err)
	}
	if got := model.MergedErrors("biz.services.x.services.s", "st"); len(got) != 0 {
		t.Fatalf("stale error kept: %v", got)
	}
}

func TestQueueCronAndProtocolErrorsInStepClosure(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: s
    steps:
      - { id: emit, kind: queue, queue: biz.queues.queues.q, rules: [], errors: [] }
      - { id: start, kind: cron_start, cron: biz.crons.crons.C, rules: [], errors: [] }
      - { id: call, kind: protocol, protocol: biz.protocols.external.ext.operations.op, rules: [], errors: [] }
  - id: consumer
    steps:
      - { id: consume, kind: logic, errors: [ { error: plug.errors.base.errors.QUEUE_SYNC, sources: [ self ] } ], rules: [] }
  - id: job
    steps:
      - { id: run, kind: logic, errors: [ { error: plug.errors.base.errors.CRON_SYNC, sources: [ self ] } ], rules: [] }
`)
	queues := writeFile(t, root, "contracts/biz/queues.yaml", `id: biz.queues
queues:
  - { id: q, consumers: [ { id: c, service: biz.services.x.services.consumer } ] }
`)
	crons := writeFile(t, root, "contracts/biz/crons.yaml", `id: biz.crons
crons:
  - { id: C, service: biz.services.x.services.job }
`)
	external := writeFile(t, root, "contracts/biz/protocols/external/ext.yaml", `id: biz.protocols.external.ext
operations:
  - id: op
    errors:
      - { code: E1, plug_error: plug.errors.base.errors.PROTOCOL_SYNC }
`)
	model, err := Load(Sources{
		Services:          []string{services},
		Queues:            []string{queues},
		Crons:             []string{crons},
		ExternalProtocols: []string{external},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ step, code, source string }{
		{"emit", "plug.errors.base.errors.QUEUE_SYNC", "biz.queues.queues.q"},
		{"start", "plug.errors.base.errors.CRON_SYNC", "biz.crons.crons.C"},
		{"call", "plug.errors.base.errors.PROTOCOL_SYNC", "biz.protocols.external.ext.operations.op"},
	} {
		expected := model.ExpectedErrors("biz.services.x.services.s", tc.step)
		if !expected[tc.code][tc.source] {
			t.Fatalf("step %s expected errors = %v, want %s from %s", tc.step, expected, tc.code, tc.source)
		}
		if !model.ServiceErrors()["biz.services.x.services.s"][tc.code] {
			t.Fatalf("service closure missing %s: %v", tc.code, model.ServiceErrors())
		}
	}
}
