package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateNoGeneratedDir(t *testing.T) {
	root := t.TempDir()
	if got := validateNoGeneratedDir(root); len(got) != 0 {
		t.Fatalf("missing dir reported: %v", got)
	}
	if err := os.MkdirAll(filepath.Join(root, "contracts", "generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := validateNoGeneratedDir(root); len(got) != 1 {
		t.Fatalf("generated dir not reported: %v", got)
	}
}
