package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQueryTableGeneratedFieldsSyncAndCheck(t *testing.T) {
	root := fixtureRoot(t)
	aPath := filepath.Join(root, "contracts/data/tables/a.yaml")
	aSrc, err := os.ReadFile(aPath)
	if err != nil {
		t.Fatal(err)
	}
	aSrc = []byte(strings.Replace(string(aSrc),
		"- { id: code, type: _types.basics.string }",
		"- { id: code, type: _types.basics.string, redundancy: [ { column: data.tables.a.columns.code, group: g, source: true }, { column: data.tables.b.columns.code, group: g, source: false } ] }", 1))
	if err := os.WriteFile(aPath, aSrc, 0o644); err != nil {
		t.Fatal(err)
	}
	bPath := filepath.Join(root, "contracts/data/tables/b.yaml")
	bSrc, err := os.ReadFile(bPath)
	if err != nil {
		t.Fatal(err)
	}
	bSrc = []byte(strings.Replace(string(bSrc),
		"  - { id: account_id, type: integer, references: { column: data.tables.a.columns.id, on_delete: cascade } }",
		"  - { id: account_id, type: integer, references: { column: data.tables.a.columns.id, group: fk_a, on_delete: cascade } }\n  - { id: code, type: _types.basics.string, redundancy: [ { column: data.tables.a.columns.code, group: g, source: true }, { column: data.tables.b.columns.code, group: g, source: false } ] }", 1))
	if err := os.WriteFile(bPath, bSrc, 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	extra := `  - id: update_a
    tables:
      - { table: data.tables.a, kind: update, columns: [ code ] }
    returns:
      - { id: err, kind: error }
    used_by: []
  - id: update_a_id
    tables:
      - { table: data.tables.a, kind: update, columns: [ id ], redundancy: [ data.tables.b ] }
    returns:
      - { id: err, kind: error }
    used_by: []
  - id: delete_a
    tables:
      - { table: data.tables.a, kind: delete, columns: [ code ] }
    returns:
      - { id: err, kind: error }
    used_by: []
`
	src = []byte(strings.Replace(string(src), "  - id: get_b", extra+"  - id: get_b", 1))
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	var sawUpdate, sawDelete, sawNoTouch bool
	for _, q := range snap.QueryTableFields["contracts/data/queries/q.yaml"] {
		switch q.ID {
		case "update_a":
			sawUpdate = true
			if len(q.Tables) != 1 || !q.Tables[0].EmitRedundancy || len(q.Tables[0].Redundancy) != 1 || q.Tables[0].Redundancy[0] != "data.tables.b" {
				t.Fatalf("update_a generated fields = %#v", q.Tables)
			}
		case "update_a_id":
			sawNoTouch = true
			if len(q.Tables) != 1 || q.Tables[0].EmitRedundancy || len(q.Tables[0].Redundancy) != 0 {
				t.Fatalf("update_a_id generated fields = %#v", q.Tables)
			}
		case "delete_a":
			sawDelete = true
			if len(q.Tables) != 1 || len(q.Tables[0].References) != 1 || q.Tables[0].References[0] != "data.tables.b" {
				t.Fatalf("delete_a generated fields = %#v", q.Tables)
			}
		}
	}
	if !sawUpdate || !sawDelete || !sawNoTouch {
		t.Fatalf("missing generated query entries: %#v", snap.QueryTableFields)
	}
	drift, err := snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) == 0 || !strings.Contains(strings.Join(drift, "\n"), "query tables[].references/redundancy or index_ref.columns is stale") {
		t.Fatalf("expected query table fields drift, got %v", drift)
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	for _, want := range []string{
		"redundancy: [ data.tables.b ]",
		"references: [ data.tables.b ]",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("generated field %q not written:\n%s", want, text)
		}
	}
	for _, forbidden := range []string{
		"columns: [ id ], redundancy",
		"columns: [ id ], join",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("unexpected field %q remained:\n%s", forbidden, text)
		}
	}
	drift, err = snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("unexpected drift after write: %v", drift)
	}
	changed, err := snap.Write(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 0 {
		t.Fatalf("write not idempotent: %v", changed)
	}
}
