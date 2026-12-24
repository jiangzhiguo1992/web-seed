package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlugOpenAPIVersionReadsContract(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/plug/versions.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("id: plug.versions\nspecs:\n  - { id: openapi, description: \"x\", version: 3.1.7 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := PlugOpenAPIVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != "3.1.7" {
		t.Fatalf("PlugOpenAPIVersion = %q, want 3.1.7", got)
	}
}

func TestPlugOpenAPIVersionMissingSpecFails(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/plug/versions.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("id: plug.versions\nspecs: [ ]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := PlugOpenAPIVersion(root)
	if err == nil || !strings.Contains(err.Error(), "specs missing openapi version") {
		t.Fatalf("missing openapi spec error = %v", err)
	}
}
