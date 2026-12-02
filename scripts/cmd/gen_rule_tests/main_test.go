package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/ruletests"
)

func TestLoadRowsIncludesStyleRegistryRules(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `id: meta.styles
rules:
  - { id: style-a, text: "a", implemented_by: [style-a] }
  - { id: style-b, text: "b", implemented_by: [style-b] }
`
	if err := os.WriteFile(filepath.Join(dir, "_styles.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := loadRows(root, map[string]ruletests.Ref{
		"style-a": {Asserted: 1},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want 2", rows)
	}
	if rows[0].Type != "meta.styles" || rows[0].Rule != "style-a" || rows[0].Asserted != 1 {
		t.Fatalf("first row = %+v", rows[0])
	}
	if rows[1].Rule != "style-b" || rows[1].Asserted != 0 {
		t.Fatalf("second row = %+v", rows[1])
	}
}

func TestLoadTestRefs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scripts/cmd/internal/check")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("rule_ids_gen.go", `var knownRuleIDs = map[string]bool{
  "rule-a": true,
  "rule-b": true,
  "rule-c": true,
  "rule-d": true,
}`)
	write("assert_test.go", `package check

func TestAssert(t *testing.T) {
  mustContainRule(t, errs, "rule-a")
  _ = "[rule-b]"
  rule := "rule-c"
  _ = "[" + rule + "]"
}`)
	write("mention_test.go", `package check

func TestMention(t *testing.T) {
  // rule-d is mentioned but never asserted
}`)

	refs := ruletests.Refs(root, []string{"rule-a", "rule-b", "rule-c", "rule-d"})
	if got := refs["rule-a"].Asserted; got != 1 {
		t.Fatalf("rule-a asserted = %d, want 1", got)
	}
	if got := refs["rule-b"].Asserted; got != 1 {
		t.Fatalf("rule-b asserted = %d, want 1", got)
	}
	if got := refs["rule-c"].Dynamic; got != 1 {
		t.Fatalf("rule-c dynamic = %d, want 1", got)
	}
	if got := refs["rule-d"]; got.Asserted != 0 || got.Dynamic != 0 {
		t.Fatalf("rule-d refs = %+v, want zero", got)
	}
}
