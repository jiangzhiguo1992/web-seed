package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrateTableGenerated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "table.yaml")
	write(t, path, `id: data.tables.x
table:
  name: x
  extends: [ data.tables.base ]
  queries: [ data.queries.x.queries.get ]
`)
	changed, err := migrateTableGenerated(path)
	if err != nil || !changed {
		t.Fatalf("migrate: changed=%v err=%v", changed, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	want := "  entities: [ ]\n  references: [ ]\n  referenced_by: [ ]\n  queries:"
	if !strings.Contains(got, want) {
		t.Fatalf("table generated fields not inserted in order:\n%s", got)
	}
}

func TestMigrateEntityGenerated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entity.yaml")
	write(t, path, `id: data.entities.x
model:
  name: X
  tables: [ data.tables.x ]
  queries: [ data.queries.x.queries.get ]
`)
	changed, err := migrateEntityGenerated(path)
	if err != nil || !changed {
		t.Fatalf("migrate: changed=%v err=%v", changed, err)
	}
	b, _ := os.ReadFile(path)
	got := string(b)
	want := "  includes: [ ]\n  included_by: [ ]\n  queries:"
	if !strings.Contains(got, want) {
		t.Fatalf("entity generated fields not inserted in order:\n%s", got)
	}
}
