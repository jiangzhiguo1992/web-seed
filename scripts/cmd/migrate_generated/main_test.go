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
	if !strings.Contains(got, `- { id: A, message: "a", used_by: [ ] }`) {
		t.Fatalf("missing used_by not inserted:\n%s", got)
	}
	if strings.Count(got, "used_by:") != 2 {
		t.Fatalf("existing used_by was duplicated:\n%s", got)
	}
}

func TestMigrateQueryCRUDTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.yaml")
	write(t, path, `id: data.queries.q
crud:
  tables:
    - data.storage.tables.postgres.webseed.a
    - data.tables.b
  read:
    a.id: [ ]
queries: []
`)
	changed, err := migrateQueryCRUDTables(path)
	if err != nil || !changed {
		t.Fatalf("migrate: changed=%v err=%v", changed, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	want := `crud:
  tables:
    - table: data.storage.tables.postgres.webseed.a
      archives: [ ]
      caches: [ ]
    - table: data.tables.b
      archives: [ ]
      caches: [ ]
  read:
    a.id: [ ]
queries: []`
	if !strings.Contains(got, want) {
		t.Fatalf("crud.tables not migrated:\n%s", got)
	}
	changed, err = migrateQueryCRUDTables(path)
	if err != nil || changed {
		t.Fatalf("second run must be a no-op: changed=%v err=%v", changed, err)
	}

	write(t, path, `id: data.queries.q
crud:
  tables:
  - data.tables.a
queries: []
`)
	changed, err = migrateQueryCRUDTables(path)
	if err != nil || !changed {
		t.Fatalf("two-space list: changed=%v err=%v", changed, err)
	}
	b, _ = os.ReadFile(path)
	if !strings.Contains(string(b), "    - table: data.tables.a") {
		t.Fatalf("two-space list not migrated:\n%s", b)
	}

	write(t, path, `id: data.queries.q
crud:
  tables: [ data.tables.a ]
queries: []
`)
	if _, err := migrateQueryCRUDTables(path); err == nil || !strings.Contains(err.Error(), "migrate manually") {
		t.Fatalf("inline tables must fail with a migration hint: %v", err)
	}
}

func TestMigrateEnumLifecycles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "enums.yaml")
	write(t, path, `enums:
  - id: status
    description: "x"
    values: []
    used_by: []
  - id: other
    description: "y"
    lifecycles: []
    values: []
    used_by: []
`)
	changed, err := migrateEnumLifecycles(path)
	if err != nil || !changed {
		t.Fatalf("migrate: changed=%v err=%v", changed, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	if !strings.Contains(got, "  - id: status\n    description: \"x\"\n    lifecycles: [ ]\n    values: []") {
		t.Fatalf("lifecycles not inserted after description:\n%s", got)
	}
	if strings.Count(got, "lifecycles:") != 2 {
		t.Fatalf("existing lifecycles was duplicated:\n%s", got)
	}
}
