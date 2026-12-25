package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validPolicy = `schema_version: 1
coverage:
  api:
    packages: [ internal/modules, internal/plug ]
    line: 70
must_test:
  - { id: required_case, why: "x", where: apps/api/required_test.go, status: required }
  - { id: planned_case, why: "x", where: apps/api/planned/*_test.go, status: planned }
`

func writeQualityFixture(t *testing.T, policy string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/quality/quality.yaml", policy)
	write("apps/api/internal/modules/.keep", "")
	write("apps/api/internal/plug/.keep", "")
	write("apps/api/required_test.go", "package api\n")
	return root
}

func TestCheckValid(t *testing.T) {
	root := writeQualityFixture(t, validPolicy)
	if errs := check(root); len(errs) != 0 {
		t.Fatalf("valid quality policy rejected: %v", errs)
	}
}

func TestCheckMissingRequiredTest(t *testing.T) {
	root := writeQualityFixture(t, validPolicy)
	if err := os.Remove(filepath.Join(root, "apps/api/required_test.go")); err != nil {
		t.Fatal(err)
	}
	errs := check(root)
	if !strings.Contains(strings.Join(errs, "\n"), "must_test[0] (required_case) where apps/api/required_test.go does not match any file") {
		t.Fatalf("missing required test not reported: %v", errs)
	}
	if strings.Contains(strings.Join(errs, "\n"), "planned_case") {
		t.Fatalf("planned missing test must not be reported: %v", errs)
	}
}

func TestCheckRequiredTestMustBeFile(t *testing.T) {
	root := writeQualityFixture(t, validPolicy)
	path := filepath.Join(root, "apps/api/required_test.go")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	errs := check(root)
	if !strings.Contains(strings.Join(errs, "\n"), "does not match any file") {
		t.Fatalf("directory matching required glob must not pass: %v", errs)
	}
}

func TestCheckMissingCoveragePackage(t *testing.T) {
	root := writeQualityFixture(t, validPolicy)
	if err := os.RemoveAll(filepath.Join(root, "apps/api/internal/plug")); err != nil {
		t.Fatal(err)
	}
	errs := check(root)
	if !strings.Contains(strings.Join(errs, "\n"), "coverage.api.packages internal/plug does not exist under apps/api") {
		t.Fatalf("missing coverage package not reported: %v", errs)
	}
}
