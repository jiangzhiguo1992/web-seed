package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQueryTableEntryNonSingleLineFormatting(t *testing.T) {
	root := fixtureRoot(t)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	base := string(src)
	withQueries := func(deleteBlock, updateFlow string) string {
		return strings.Replace(base, "  - id: get_b", deleteBlock+updateFlow+"  - id: get_b", 1)
	}
	const deleteGood = `  - id: delete_a
    tables:
      - table: data.tables.a
        kind: delete
        columns:
          - code
        references:
          - data.tables.b
    returns:
      - { id: err, kind: error, description: "错误" }
    used_by: []
`
	const deleteStale = `  - id: delete_a
    tables:
      - table: data.tables.a
        kind: delete
        columns:
          - code
        references:
          - stale
    returns:
      - { id: err, kind: error, description: "错误" }
    used_by: []
`
	const updateFlow = `  - id: update_a
    tables:
      - { table: data.tables.a,
          kind: update,
          columns: [ code ],
          join: inner,
          redundancy: [ stale ] }
    returns:
      - { id: err, kind: error, description: "错误" }
    used_by: []
`
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 块式 delete 条目且 references 正确：必须保持原排版、不报告漂移。
	write(withQueries(deleteGood, ""))
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	fields := snap.QueryTableFields["contracts/data/queries/q.yaml"]
	if _, changed, err := transformQueryTableFields([]byte(withQueries(deleteGood, "")), fields); err != nil || changed {
		t.Fatalf("valid block table entry must not be rewritten: changed=%v err=%v", changed, err)
	}
	if drift, err := snap.Check(root); err != nil || strings.Contains(strings.Join(drift, "\n"), "index_ref.columns is stale") {
		t.Fatalf("unexpected index drift: %v, %v", drift, err)
	}

	// 块式 delete 条目 references 过期：规范化为单行 flow，写回 expected references。
	write(withQueries(deleteStale, ""))
	snap, err = Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	fields = snap.QueryTableFields["contracts/data/queries/q.yaml"]
	out, changed, err := transformQueryTableFields([]byte(withQueries(deleteStale, "")), fields)
	if err != nil || !changed {
		t.Fatalf("stale block delete not rewritten: changed=%v err=%v", changed, err)
	}
	if !strings.Contains(string(out), "- { table: data.tables.a, kind: delete, columns: [ code ], references: [ data.tables.b ] }") {
		t.Fatalf("block delete not canonicalized:\n%s", out)
	}
	if strings.Contains(string(out), "references:\n") {
		t.Fatalf("block delete references block remained:\n%s", out)
	}

	// 多行 flow update 条目：保留手写 join，移除错误的 redundancy 字段。
	write(withQueries("", updateFlow))
	snap, err = Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	fields = snap.QueryTableFields["contracts/data/queries/q.yaml"]
	out, changed, err = transformQueryTableFields([]byte(withQueries("", updateFlow)), fields)
	if err != nil || !changed {
		t.Fatalf("stale multiline update not rewritten: changed=%v err=%v", changed, err)
	}
	if !strings.Contains(string(out), "- { table: data.tables.a, kind: update, columns: [ code ], join: inner }") {
		t.Fatalf("multiline update not canonicalized with join preserved:\n%s", out)
	}
	if strings.Contains(string(out), "redundancy") {
		t.Fatalf("stale redundancy must be removed:\n%s", out)
	}
}

func TestValidateQueryTableEntryGeneratedFields(t *testing.T) {
	deleteWant := QueryTableFieldsEntry{Kind: "delete", References: []string{"data.tables.a", "data.tables.b"}}
	cases := []struct {
		name  string
		tm    map[string]any
		want  QueryTableFieldsEntry
		stale bool
	}{
		{"delete complete ordered", map[string]any{"kind": "delete", "references": []any{"data.tables.a", "data.tables.b"}}, deleteWant, false},
		{"delete wrong order", map[string]any{"kind": "delete", "references": []any{"data.tables.b", "data.tables.a"}}, deleteWant, true},
		{"delete duplicate", map[string]any{"kind": "delete", "references": []any{"data.tables.a", "data.tables.a"}}, deleteWant, true},
		{"delete missing references", map[string]any{"kind": "delete"}, deleteWant, true},
		{"delete extra redundancy", map[string]any{"kind": "delete", "references": []any{"data.tables.a", "data.tables.b"}, "redundancy": []any{"x"}}, deleteWant, true},
		{"read clean", map[string]any{"kind": "read"}, QueryTableFieldsEntry{Kind: "read"}, false},
		{"read with references", map[string]any{"kind": "read", "references": []any{}}, QueryTableFieldsEntry{Kind: "read"}, true},
		{"read with redundancy", map[string]any{"kind": "read", "redundancy": []any{}}, QueryTableFieldsEntry{Kind: "read"}, true},
		{"update without redundancy", map[string]any{"kind": "update"}, QueryTableFieldsEntry{Kind: "update"}, false},
		{"update with unexpected redundancy", map[string]any{"kind": "update", "redundancy": []any{"x"}}, QueryTableFieldsEntry{Kind: "update"}, true},
		{"update redundancy ordered", map[string]any{"kind": "update", "redundancy": []any{"a", "b"}}, QueryTableFieldsEntry{Kind: "update", EmitRedundancy: true, Redundancy: []string{"a", "b"}}, false},
		{"update redundancy wrong order", map[string]any{"kind": "update", "redundancy": []any{"b", "a"}}, QueryTableFieldsEntry{Kind: "update", EmitRedundancy: true, Redundancy: []string{"a", "b"}}, true},
		{"update redundancy missing", map[string]any{"kind": "update"}, QueryTableFieldsEntry{Kind: "update", EmitRedundancy: true, Redundancy: []string{"a", "b"}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stale, err := validateQueryTableEntry("q", 0, tc.tm, tc.want)
			if err != nil {
				t.Fatal(err)
			}
			if stale != tc.stale {
				t.Fatalf("stale = %v, want %v", stale, tc.stale)
			}
		})
	}
	if _, err := validateQueryTableEntry("q", 0, map[string]any{"kind": "read"}, QueryTableFieldsEntry{Kind: "delete", References: []string{"x"}}); err == nil || !strings.Contains(err.Error(), "does not align") {
		t.Fatalf("kind mismatch must be reported, got %v", err)
	}
}
