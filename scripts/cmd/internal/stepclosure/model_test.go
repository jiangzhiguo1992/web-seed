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
	services := writeFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: a
    steps:
      - { id: call_b, kind: service, service: cap.services.x.services.b, rules: [], errors: [] }
  - id: b
    steps:
      - { id: call_a, kind: service, service: cap.services.x.services.a, rules: [], errors: [] }
`)
	model, err := Load(Sources{Services: []string{services}})
	if err != nil {
		t.Fatal(err)
	}
	if len(model.ServiceErrors()["cap.services.x.services.a"]) != 0 {
		t.Fatalf("cycle must not add errors: %v", model.ServiceErrors())
	}
}

func TestServiceClosure(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: child
    steps:
      - { id: a, kind: logic, errors: [platform.errors.CHILD], rules: [{ rule: feature.flows.x.rules.child }] }
      - { id: b, kind: logic, errors: [], rules: [{ rule: feature.flows.x.rules.own }] }
  - id: parent
    steps:
      - { id: c, kind: service, service: cap.services.x.services.child }
      - { id: d, kind: query, query: { ref: data.queries.x.queries.get, tx: none } }
`)
	queries := writeFile(t, root, "contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - { id: get, errors: [platform.errors.QUERY] }
`)
	model, err := Load(Sources{Services: []string{services}, Queries: []string{queries}})
	if err != nil {
		t.Fatal(err)
	}
	childErrors := model.ServiceErrors()["cap.services.x.services.child"]
	for _, want := range []string{"platform.errors.CHILD"} {
		if !childErrors[want] {
			t.Fatalf("child missing %s: %v", want, childErrors)
		}
	}
	parentErrors := model.ServiceErrors()["cap.services.x.services.parent"]
	for _, want := range []string{"platform.errors.CHILD", "platform.errors.QUERY"} {
		if !parentErrors[want] {
			t.Fatalf("parent missing %s: %v", want, parentErrors)
		}
	}
	parentRules := model.ServiceRules()["cap.services.x.services.parent"]
	for _, want := range []string{"feature.flows.x.rules.child", "feature.flows.x.rules.own"} {
		if !parentRules[want] {
			t.Fatalf("parent missing rule %s: %v", want, parentRules)
		}
	}
	expected := model.ExpectedRules("cap.services.x.services.parent", "c")
	if !expected["feature.flows.x.rules.child"]["cap.services.x.services.child.steps.a"] {
		t.Fatalf("expected child rule from sub-service step a, got %v", expected)
	}
	if !expected["feature.flows.x.rules.own"]["cap.services.x.services.child.steps.b"] {
		t.Fatalf("expected child rule from sub-service step b, got %v", expected)
	}
	expectedErrors := model.ExpectedErrors("cap.services.x.services.parent", "c")
	for _, source := range []string{
		"cap.services.x.services.child.steps.a",
	} {
		if !expectedErrors["platform.errors.CHILD"][source] {
			t.Fatalf("expected child error from %s, got %v", source, expectedErrors)
		}
	}
}

func TestQueryConstraintErrorsInClosure(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: s
    steps:
      - { id: write, kind: query, query: { ref: data.queries.x.queries.create, tx: none }, errors: [], rules: [] }
`)
	queries := writeFile(t, root, "contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - { id: create, errors: [ ], constraints: [ data.tables.x.constraints.ck_x_state ] }
`)
	tables := writeFile(t, root, "contracts/data/tables/x.yaml", `id: data.tables.x
constraints:
  - { id: ck_x_state, on_violation: platform.errors.account.errors.STATE_INVALID }
`)
	model, err := Load(Sources{Services: []string{services}, Queries: []string{queries}, Tables: []string{tables}})
	if err != nil {
		t.Fatal(err)
	}
	errs := model.ServiceErrors()["cap.services.x.services.s"]
	if !errs["platform.errors.account.errors.STATE_INVALID"] {
		t.Fatalf("constraint error missing from service closure: %v", errs)
	}
	expected := model.ExpectedErrors("cap.services.x.services.s", "write")
	if !expected["platform.errors.account.errors.STATE_INVALID"]["data.queries.x.queries.create"] {
		t.Fatalf("constraint error source missing: %v", expected)
	}
}

func TestRuleImplementations(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: s
    steps:
      - { id: own, kind: logic, rules: [{ rule: feature.flows.x.rules.r1, source: [self] }], errors: [] }
      - { id: lc, kind: query, lifecycles: [cap.lifecycles.x.create], rules: [], errors: [] }
      - { id: lc2, kind: query, lifecycles: [cap.lifecycles.x.create], rules: [], errors: [] }
`)
	lifecycles := writeFile(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
states:
  values: [ pending, active ]
create:
  requires:
    - rules: [ feature.flows.x.rules.r2 ]
  implemented_by: [ cap.services.x.services.s.steps.lc, cap.services.x.services.s.steps.lc, cap.services.x.services.s.steps.lc2 ]
`)
	model, err := Load(Sources{Services: []string{services}, Lifecycles: []string{lifecycles}})
	if err != nil {
		t.Fatal(err)
	}
	if got := model.RuleImplementations("feature.flows.x.rules.r1"); len(got) != 1 || got[0] != "cap.services.x.services.s.steps.own" {
		t.Fatalf("r1 implementations = %v", got)
	}
	if got := model.RuleImplementations("feature.flows.x.rules.r2"); len(got) != 2 || got[0] != "cap.services.x.services.s.steps.lc" || got[1] != "cap.services.x.services.s.steps.lc2" {
		t.Fatalf("r2 implementations = %v", got)
	}
}

func TestStepSourceSelf(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: s
    steps:
      - id: own
        kind: logic
        errors: [platform.errors.OWN]
        rules: [{ rule: feature.flows.x.rules.own }]
`)
	model, err := Load(Sources{Services: []string{services}})
	if err != nil {
		t.Fatal(err)
	}
	rules := model.MergedRules("cap.services.x.services.s", "own")
	if len(rules) != 1 || len(rules[0].Sources) != 1 || rules[0].Sources[0] != "self" {
		t.Fatalf("rules = %+v", rules)
	}
	errs := model.MergedErrors("cap.services.x.services.s", "own")
	if len(errs) != 1 || len(errs[0].Sources) != 1 || errs[0].Sources[0] != "self" {
		t.Fatalf("errors = %+v", errs)
	}
}

func TestMergedDropsStaleSource(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: s
    steps:
      - id: st
        kind: logic
        rules: [ { rule: feature.flows.x.rules.stale, source: cap.services.x.services.gone } ]
        errors: [ { error: platform.errors.GONE, sources: cap.services.x.services.gone } ]
`)
	model, err := Load(Sources{Services: []string{services}})
	if err != nil {
		t.Fatal(err)
	}
	if got := model.MergedRules("cap.services.x.services.s", "st"); len(got) != 0 {
		t.Fatalf("stale rule kept: %v", got)
	}
	if got := model.MergedErrors("cap.services.x.services.s", "st"); len(got) != 0 {
		t.Fatalf("stale error kept: %v", got)
	}
}

func TestQueueCronAndProtocolErrorsInStepClosure(t *testing.T) {
	root := t.TempDir()
	services := writeFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: s
    steps:
      - { id: emit, kind: queue, queue: cap.queues.queues.q, rules: [], errors: [] }
      - { id: start, kind: cron_start, cron: cap.crons.crons.c, rules: [], errors: [] }
      - { id: call, kind: protocol, protocol: cap.protocols.external.ext.operations.op, rules: [], errors: [] }
  - id: consumer
    steps:
      - { id: consume, kind: logic, errors: [ { error: platform.errors.base.errors.QUEUE_SYNC, sources: [ self ] } ], rules: [] }
  - id: job
    steps:
      - { id: run, kind: logic, errors: [ { error: platform.errors.base.errors.CRON_SYNC, sources: [ self ] } ], rules: [] }
`)
	queues := writeFile(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
queues:
  - { id: q, consumers: [ { id: c, service: cap.services.x.services.consumer } ] }
`)
	crons := writeFile(t, root, "contracts/capabilities/crons.yaml", `id: cap.crons
crons:
  - { id: c, service: cap.services.x.services.job }
`)
	external := writeFile(t, root, "contracts/capabilities/protocols/external/ext.yaml", `id: cap.protocols.external.ext
operations:
  - id: op
    errors:
      - { code: E1, platform_error: platform.errors.base.errors.PROTOCOL_SYNC }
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
		{"emit", "platform.errors.base.errors.QUEUE_SYNC", "cap.queues.queues.q"},
		{"start", "platform.errors.base.errors.CRON_SYNC", "cap.crons.crons.c"},
		{"call", "platform.errors.base.errors.PROTOCOL_SYNC", "cap.protocols.external.ext.operations.op"},
	} {
		expected := model.ExpectedErrors("cap.services.x.services.s", tc.step)
		if !expected[tc.code][tc.source] {
			t.Fatalf("step %s expected errors = %v, want %s from %s", tc.step, expected, tc.code, tc.source)
		}
		if !model.ServiceErrors()["cap.services.x.services.s"][tc.code] {
			t.Fatalf("service closure missing %s: %v", tc.code, model.ServiceErrors())
		}
	}
}
