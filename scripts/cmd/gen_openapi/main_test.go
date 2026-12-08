package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteSpecsRemovesStaleSpecs(t *testing.T) {
	out := t.TempDir()
	if err := os.MkdirAll(filepath.Join(out, "openapi"), 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(out, "openapi", "user.yaml")
	if err := os.WriteFile(stale, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	specs := map[string][]byte{"openapi/admin.yaml": []byte("admin")}
	if err := writeSpecs(out, specs); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale spec was not removed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(out, "openapi", "admin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "admin" {
		t.Fatalf("admin spec = %q", got)
	}
}
