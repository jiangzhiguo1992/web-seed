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

func TestIndexRefNonSingleLineFormatting(t *testing.T) {
	root := fixtureRoot(t)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const old = "    index_ref:\n      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }\n"
	const blockStyle = `    index_ref:
      - index: data.tables.a.indexes.uq_a_code
        columns:
          - code
`
	const staleBlockStyle = `    index_ref:
      - index: data.tables.a.indexes.uq_a_code
        columns:
          - stale
`
	const multiLineFlow = `    index_ref:
      - { index: data.tables.a.indexes.uq_a_code,
          columns: [ stale ] }
`
	const multiLineFlowSeparateClose = `    index_ref:
      - {
        index: data.tables.a.indexes.uq_a_code,
        columns: [ stale ]
      }
`
	if !strings.Contains(string(src), old) {
		t.Fatal("index_ref fixture anchor not found")
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 非单行 block 排版且值正确：不应误报漂移，也不应重写排版。
	write(strings.Replace(string(src), old, blockStyle, 1))
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if drift, err := snap.Check(root); err != nil || strings.Contains(strings.Join(drift, "\n"), "index_ref.columns is stale") {
		t.Fatalf("valid block-style index_ref reported index drift: %v, %v", drift, err)
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unchanged), blockStyle) {
		t.Fatalf("valid block-style index_ref was rewritten:\n%s", unchanged)
	}
	if drift, err := snap.Check(root); err != nil || len(drift) != 0 {
		t.Fatalf("unexpected drift after filling other generated fields: %v, %v", drift, err)
	}

	// 非单行 block/flow mapping 排版且值过期：check 报漂移，write 规范化写回。
	for name, style := range map[string]string{"block": staleBlockStyle, "multiline-flow": multiLineFlow, "multiline-flow-separate-close": multiLineFlowSeparateClose} {
		t.Run(name, func(t *testing.T) {
			write(strings.Replace(string(src), old, style, 1))
			snap, err := Compute(root)
			if err != nil {
				t.Fatal(err)
			}
			drift, err := snap.Check(root)
			if err != nil || !strings.Contains(strings.Join(drift, "\n"), "index_ref.columns is stale") {
				t.Fatalf("stale %s index_ref not reported: %v, %v", name, drift, err)
			}
			if _, err := snap.Write(root); err != nil {
				t.Fatal(err)
			}
			out, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), "- { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }") {
				t.Fatalf("stale %s index_ref not normalized:\n%s", name, out)
			}
			if drift, err := snap.Check(root); err != nil || len(drift) != 0 {
				t.Fatalf("%s index_ref still drifts after write: %v, %v", name, drift, err)
			}
		})
	}
}

func TestIndexRefTransformErrorsAreActionable(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "wrong index",
			old:  "      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }\n",
			new:  "      - { index: data.tables.a.indexes.pk, columns: [ id ] }\n",
			want: `index_ref[0] index "data.tables.a.indexes.pk" does not align`,
		},
		{
			name: "extra entry",
			old:  "      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }\n",
			new:  "      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }\n      - { index: data.tables.a.indexes.pk, columns: [ id ] }\n",
			want: "index_ref has 2 entries, derived 1",
		},
		{
			name: "missing field",
			old:  "    index_ref:\n      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }\n",
			new:  "",
			want: "query get_a: index_ref is missing; derived 1 entries",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtureRoot(t)
			path := filepath.Join(root, "contracts/data/queries/q.yaml")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(src), tc.old) {
				t.Fatalf("fixture anchor not found: %q", tc.old)
			}
			snap, err := Compute(root)
			if err != nil {
				t.Fatal(err)
			}
			fields := snap.QueryTableFields["contracts/data/queries/q.yaml"]
			mutated := []byte(strings.Replace(string(src), tc.old, tc.new, 1))
			_, _, err = transformQueryTableFields(mutated, fields)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("transform error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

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
