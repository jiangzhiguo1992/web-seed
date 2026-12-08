package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMetaHeaderMustBeOneLine(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.yaml"), []byte("# first\n# second\nid: meta.bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "good.yaml"), []byte("# one line\nid: meta.good\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	c.checkFieldPlacement()
	joined := strings.Join(c.errs, "\n")
	if !strings.Contains(joined, "[schema.meta-header]") || !strings.Contains(joined, "bad.yaml") {
		t.Fatalf("multi-line meta header not reported: %v", c.errs)
	}
	if strings.Contains(joined, "good.yaml") {
		t.Fatalf("single-line meta header must pass: %v", c.errs)
	}
}
