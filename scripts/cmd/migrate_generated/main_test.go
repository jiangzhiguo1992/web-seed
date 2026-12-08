package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateErrorUsedBy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "errors.yaml")
	write(t, path, `errors:
  - { id: A, message: "a" }
  - { id: B, message: "b", used_by: [ feature.flows.x.operations.y.steps.z ] }
`)
	changed, err := migrateErrorUsedBy(path)
	if err != nil || !changed {
		t.Fatalf("migrate: changed=%v err=%v", changed, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	if !strings.Contains(got, `- { id: A, message: "a", used_by: [] }`) {
		t.Fatalf("missing used_by not inserted:\n%s", got)
	}
	if strings.Count(got, "used_by:") != 2 {
		t.Fatalf("existing used_by was duplicated:\n%s", got)
	}
}

func TestMigrateEnumLifecycles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "enums.yaml")
	write(t, path, `enums:
  - id: status
    description: "x"
    go_type: Status
    ts_type: Status
    values: []
    used_by: []
  - id: other
    description: "y"
    lifecycles: []
    go_type: Other
    ts_type: Other
    values: []
    used_by: []
`)
	changed, err := migrateEnumLifecycles(path)
	if err != nil || !changed {
		t.Fatalf("migrate: changed=%v err=%v", changed, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	if !strings.Contains(got, "  - id: status\n    description: \"x\"\n    lifecycles: []\n    go_type: Status") {
		t.Fatalf("lifecycles not inserted after description:\n%s", got)
	}
	if strings.Count(got, "lifecycles:") != 2 {
		t.Fatalf("existing lifecycles was duplicated:\n%s", got)
	}
}
