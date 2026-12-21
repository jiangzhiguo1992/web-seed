package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func sampleQueryCRUD() *QueryCRUD {
	return &QueryCRUD{
		Tables: []QueryCRUDTable{{Table: "data.tables.a"}},
		Kinds: map[string]map[string][]string{
			"create": {"a.id": {"q"}},
			"delete": {"a.id": {}},
			"update": {"a.id": {}},
			"read":   {"a.id": {"q"}},
		},
		Keys: map[string][]string{
			"create": {"a.id"},
			"delete": {"a.id"},
			"update": {"a.id"},
			"read":   {"a.id"},
		},
		Services: []string{"cap.services.x.services.q.steps.load"},
	}
}

func TestSyncQueryCRUDFileFlowAndInsertion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "q.yaml")
	canonical := strings.Join(renderQueryCRUDBlock(sampleQueryCRUD()), "\n")
	flow := `# top
id: data.queries.q
crud: {
  tables: [ { table: data.tables.a, archives: [], caches: [] } ],
  create: { a.id: [ q ] },
  delete: { a.id: [] },
  update: { a.id: [] },
  read: { a.id: [ q ] },
  services: [ cap.services.x.services.q.steps.load ]
}
queries:
  - id: q
`
	if err := os.WriteFile(path, []byte(flow), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := queryCRUDDrift(path, "q.yaml", sampleQueryCRUD()); err != nil || !strings.Contains(msg, "crud is stale") {
		t.Fatalf("flow crud must be stale, got %q, %v", msg, err)
	}
	changed, err := syncQueryCRUDFile(path, sampleQueryCRUD())
	if err != nil || !changed {
		t.Fatalf("flow crud sync failed: changed=%v err=%v", changed, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, canonical) {
		t.Fatalf("crud block not canonicalized:\n%s", text)
	}
	if !strings.Contains(text, "# top\n") || !strings.HasSuffix(text, "queries:\n  - id: q\n") {
		t.Fatalf("surrounding content not preserved:\n%s", text)
	}
	if strings.Contains(text, "\n}\n") {
		t.Fatalf("flow closing brace left behind:\n%s", text)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("rewritten document invalid: %v\n%s", err, text)
	}
	if msg, err := queryCRUDDrift(path, "q.yaml", sampleQueryCRUD()); err != nil || msg != "" {
		t.Fatalf("drift after sync: %q, %v", msg, err)
	}
	if changed, err := syncQueryCRUDFile(path, sampleQueryCRUD()); err != nil || changed {
		t.Fatalf("second crud sync must be idempotent: changed=%v err=%v", changed, err)
	}

	// crud 缺失时必须插到 queries 之前。
	missing := "id: data.queries.q\nqueries:\n  - id: q\n"
	if err := os.WriteFile(path, []byte(missing), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := queryCRUDDrift(path, "q.yaml", sampleQueryCRUD()); err != nil || !strings.Contains(msg, "crud is missing") {
		t.Fatalf("missing crud drift = %q, %v", msg, err)
	}
	if changed, err := syncQueryCRUDFile(path, sampleQueryCRUD()); err != nil || !changed {
		t.Fatalf("missing crud insert failed: changed=%v err=%v", changed, err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text = string(got)
	if !(strings.Index(text, "crud:") < strings.Index(text, "queries:")) {
		t.Fatalf("crud not inserted before queries:\n%s", text)
	}
	if err := yaml.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("inserted document invalid: %v\n%s", err, text)
	}
}

func TestSyncQueryCRUDCommentAfterBlockPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "q.yaml")
	crud := sampleQueryCRUD()
	commentSrc := strings.Join(renderQueryCRUDBlock(crud), "\n") + "\n\n# keep me\nqueries:\n  - id: q\n"
	if err := os.WriteFile(path, []byte(commentSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	crud.Kinds["create"]["a.id"] = []string{"q", "q2"}
	changed, err := syncQueryCRUDFile(path, crud)
	if err != nil || !changed {
		t.Fatalf("crud update failed: changed=%v err=%v", changed, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "\n\n# keep me\nqueries:") {
		t.Fatalf("comment after crud block lost:\n%s", got)
	}
}
