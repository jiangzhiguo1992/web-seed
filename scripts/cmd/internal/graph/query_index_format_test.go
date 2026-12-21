package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
