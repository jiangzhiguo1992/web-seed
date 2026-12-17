package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlatformOpenAPIVersionReadsContract(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/platform/versions.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("id: platform.versions\nspecs:\n  - { id: openapi, description: \"x\", version: 3.1.7 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := PlatformOpenAPIVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != "3.1.7" {
		t.Fatalf("PlatformOpenAPIVersion = %q, want 3.1.7", got)
	}
}

func TestPlatformOpenAPIVersionMissingSpecFails(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/platform/versions.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("id: platform.versions\nspecs: [ ]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := PlatformOpenAPIVersion(root)
	if err == nil || !strings.Contains(err.Error(), "specs missing openapi version") {
		t.Fatalf("missing openapi spec error = %v", err)
	}
}
