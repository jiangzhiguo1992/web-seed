package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncModelIncludesFormatsAndInsertionOrder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "e.yaml")
	src := `model:
  name: e1
  tables:
    - data.tables.a
  includes:
    - index: not-relation
  included_by: [ ]
  queries: [ ]
`
	// includes 是生成字段：块式/非标准字段内容应被替换为标准 flow relation list。
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	rels := []EntityRelation{{Field: "E2", Entity: "data.entities.e2", Cardinality: "one_to_one"}}
	changed, err := syncNestedRelationListFile(path, "model", "tables", "includes", rels, true)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("stale model.includes was not rewritten")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "  includes:\n    - { field: E2, entity: data.entities.e2, cardinality: one_to_one }\n") {
		t.Fatalf("model.includes malformed rewrite:\n%s", got)
	}
	changed, err = syncNestedRelationListFile(path, "model", "tables", "includes", rels, true)
	if err != nil || changed {
		t.Fatalf("model.includes must be idempotent: changed=%v err=%v", changed, err)
	}

	// 缺失 model.includes 时必须插在 tables 与 included_by 之间，维持字段顺序。
	missing := `model:
  name: e1
  tables:
    - data.tables.a
  included_by: [ ]
  queries: [ ]
`
	if err := os.WriteFile(path, []byte(missing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := syncNestedRelationListFile(path, "model", "tables", "includes", rels, true); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !(strings.Index(text, "  tables:") < strings.Index(text, "  includes:") &&
		strings.Index(text, "  includes:") < strings.Index(text, "  included_by:")) {
		t.Fatalf("model.includes insertion order wrong:\n%s", text)
	}
}

func TestApplyNestedListReplacesNonEmptyFlowList(t *testing.T) {
	src := []byte("table:\n  name: a\n  entities: [ data.entities.old ]\n  queries: [ ]\n")
	out, err := applyNestedList(src, "table", "extends", "entities", []string{"data.entities.new"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "  entities:\n    - data.entities.new\n") || strings.Contains(string(out), "data.entities.old") {
		t.Fatalf("flow list replacement failed:\n%s", out)
	}
}
