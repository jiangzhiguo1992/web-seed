package check

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMetaHeaderFormattingIsNotAnError(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "multi.yaml"), []byte("# first\n# second\nid: meta.multi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	c.checkFieldPlacement()
	if len(c.errs) != 0 {
		t.Fatalf("comment layout must not be reported: %v", c.errs)
	}
}

func TestMetaDoNotIsTypeGuidance(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/_meta/data.tables.yaml", `id: meta.data.tables
do_not:
  - "表契约只描述持久化形状。"
fields:
  - { name: id, type: _types.basics.string }
`)
	c := &Checker{root: root}
	c.checkFieldPlacement()
	if len(c.errs) != 0 {
		t.Fatalf("meta-level do_not must be allowed: %v", c.errs)
	}
}
