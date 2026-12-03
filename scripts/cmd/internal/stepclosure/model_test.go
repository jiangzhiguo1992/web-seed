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
      - { id: a, kind: logic, errors: [platform.errors.common.errors.CHILD], rules: [{ rule: feature.flows.x.rules.child, source: "" }] }
      - { id: b, kind: logic, errors: [], rules: [{ rule: feature.flows.x.rules.own, source: "" }] }
  - id: parent
    steps:
      - { id: c, kind: service, service: cap.services.x.services.child }
      - { id: d, kind: query, query: data.queries.x.queries.get }
`)
	queries := writeFile(t, root, "contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - { id: get, errors: [platform.errors.common.errors.QUERY] }
`)
	model, err := Load(Sources{Services: []string{services}, Queries: []string{queries}})
	if err != nil {
		t.Fatal(err)
	}
	childErrors := model.ServiceErrors()["cap.services.x.services.child"]
	for _, want := range []string{"platform.errors.common.errors.CHILD"} {
		if !childErrors[want] {
			t.Fatalf("child missing %s: %v", want, childErrors)
		}
	}
	parentErrors := model.ServiceErrors()["cap.services.x.services.parent"]
	for _, want := range []string{"platform.errors.common.errors.CHILD", "platform.errors.common.errors.QUERY"} {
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
	if !expected["feature.flows.x.rules.child"]["cap.services.x.services.child"] {
		t.Fatalf("expected child rule from sub-service, got %v", expected)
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
        errors: [ { error: platform.errors.common.errors.GONE, source: cap.services.x.services.gone } ]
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
