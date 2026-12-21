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
