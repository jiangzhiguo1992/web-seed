package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQueryGeneratedStorageServicesAndIndexes(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "contracts/data/storage.yaml", `id: data.storage
tables:
  postgres:
    webseed:
      a: { table: data.tables.a, description: "a" }
      a_archive: { archive_of: data.tables.a, description: "a archive", promotable: false, age_by: created_at, after_unit: days, after: 30 }
caches:
  redis:
    web-seed-a: { key: [ data.tables.a.columns.id ], cache_of: data.tables.a, retention: true, unit: days, ttl: 1 }
`)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	text = strings.Replace(text,
		"      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }",
		"      - { index: data.tables.a.indexes.uq_a_code, columns: [ stale ] }", 1)
	text = strings.Replace(text, "  - id: get_b", `  - id: touch_a
    tables:
      - { table: data.tables.a, kind: update, columns: [ code ] }
    returns:
      - { id: err, kind: error }
    used_by: []
  - id: get_b`, 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if drift, err := snap.Check(root); err != nil || len(drift) == 0 {
		t.Fatalf("expected generated field drift before write, got %v, %v", drift, err)
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	generated := string(out)
	if !strings.Contains(generated, "  services:\n    - cap.services.x.services.get.steps.load\n") {
		t.Fatalf("crud.services not generated:\n%s", generated)
	}
	if !strings.Contains(generated, "indexes.uq_a_code, columns: [ code ] }") {
		t.Fatalf("index_ref.columns not regenerated:\n%s", generated)
	}
	block := func(id string) string {
		start := strings.Index(generated, "  - id: "+id+"\n")
		if start < 0 {
			t.Fatalf("query %s missing:\n%s", id, generated)
		}
		next := strings.Index(generated[start+1:], "\n  - id: ")
		if next < 0 {
			return generated[start:]
		}
		return generated[start : start+1+next]
	}
	getA := block("get_a")
	if !strings.Contains(getA, "archive:\n      - data.storage.tables.postgres.webseed.a_archive") ||
		!strings.Contains(getA, "caches:\n      - data.storage.caches.redis.web-seed-a") {
		t.Fatalf("get_a archive/caches not generated:\n%s", getA)
	}
	getB := block("get_b")
	if strings.Contains(getB, "archive:") || strings.Contains(getB, "caches:") {
		t.Fatalf("get_b must omit empty archive/caches:\n%s", getB)
	}
	touchA := block("touch_a")
	if strings.Contains(touchA, "archive:") || !strings.Contains(touchA, "caches:\n      - data.storage.caches.redis.web-seed-a") {
		t.Fatalf("touch_a must generate only caches:\n%s", touchA)
	}
	if drift, err := snap.Check(root); err != nil || len(drift) != 0 {
		t.Fatalf("unexpected drift after write: %v, %v", drift, err)
	}

	// 生成的 archive/caches 被删改时，check 必须报告漂移。
	broken := strings.Replace(generated, "    archive:\n      - data.storage.tables.postgres.webseed.a_archive\n", "", 1)
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if drift, err := snap.Check(root); err != nil || !strings.Contains(strings.Join(drift, "\n"), "get_a archive is stale") {
		t.Fatalf("missing archive drift not detected: %v, %v", drift, err)
	}
}

func TestComputeEntityQueriesIncludeReturnedEntity(t *testing.T) {
	root := fixtureRoot(t)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(src), `  - id: get_b
    returns:
      - { id: exists, kind: scalar, type: boolean }`, `  - id: get_b
    returns:
      - { id: e1, kind: entity, type: data.entities.e1 }`, 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entityID := range []string{"data.entities.e1", "data.entities.e2"} {
		found := false
		for _, qid := range snap.Entities[entityID].Queries {
			if qid == "data.queries.q.queries.get_b" {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s model.queries missing returned entity usage: %v", entityID, snap.Entities[entityID].Queries)
		}
	}
}

func TestComputePreservesUnknownIndexColumns(t *testing.T) {
	root := fixtureRoot(t)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(src),
		"      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }",
		"      - { index: data.tables.a.indexes.missing_index, columns: [ keep_me ] }", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	fields := snap.QueryTableFields["contracts/data/queries/q.yaml"]
	if len(fields) == 0 || len(fields[0].IndexRef) != 1 ||
		!sameOrderedStrings(fields[0].IndexRef[0].Columns, []string{"keep_me"}) {
		t.Fatalf("unknown index columns must be preserved, got %#v", fields)
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "indexes.missing_index, columns: [ keep_me ] }") {
		t.Fatalf("unknown index_ref columns were destructively rewritten:\n%s", out)
	}
}

func TestComputeRejectsDanglingQueryEntityRef(t *testing.T) {
	root := fixtureRoot(t)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(src),
		"- { id: e1, kind: entity, type: data.entities.e1 }",
		"- { id: e1, kind: entity, type: data.entities.missing }", 1)
	if text == string(src) {
		t.Fatal("entity return fixture anchor not found")
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Compute(root); err == nil || !strings.Contains(err.Error(), "data.entities.missing") {
		t.Fatalf("dangling query entity reference must fail Compute, got %v", err)
	}
}

func TestSyncQueryUsedByInsertsAfterIndexRef(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "q.yaml")
	src := `queries:
  - id: get_a
    tables:
      - { table: data.tables.a, kind: read, columns: [ code ] }
    archive:
      - data.storage.tables.postgres.webseed.a_archive
    caches:
      - data.storage.caches.redis.web-seed-a
    params:
      - { id: ctx, type: context.Context, description: "ctx" }
    returns:
      - { id: err, kind: error, description: "错误" }
    errors: [ ]
    index_ref:
      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	usedBy := [][]string{{"cap.services.x.services.get.steps.load"}}
	changed, err := syncQueryUsedByFile(path, usedBy)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("missing used_by was not inserted")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, "    index_ref:\n      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }\n    used_by:\n      - cap.services.x.services.get.steps.load\n") {
		t.Fatalf("used_by was not inserted after index_ref:\n%s", text)
	}
	changed, err = syncQueryUsedByFile(path, usedBy)
	if err != nil || changed {
		t.Fatalf("second sync must be idempotent: changed=%v err=%v", changed, err)
	}
}
