package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/qualityconfig"
)

func TestTotalCoverage(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "cover.out")
	body := `mode: set
example/a.go:1.1,2.2 2 1
example/b.go:1.1,2.2 2 0
`
	if err := os.WriteFile(profile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := totalCoverage(profile)
	if err != nil {
		t.Fatal(err)
	}
	if got != 50 {
		t.Fatalf("coverage = %v, want 50", got)
	}
}

func writeQualityConfig(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "scripts/quality/quality.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

const qualityConfig = `schema_version: 1
coverage:
  api:
    packages: [ internal/modules, internal/plug ]
    line: 70
must_test:
  - { id: x, why: "x", where: apps/api/x_test.go, status: planned }
`

func TestThreshold(t *testing.T) {
	root := writeQualityConfig(t, qualityConfig)
	policy, err := qualityconfig.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := threshold(policy, "api")
	if err != nil {
		t.Fatal(err)
	}
	if got != 70 {
		t.Fatalf("threshold = %d, want 70", got)
	}
	if _, err := threshold(policy, "web"); err == nil || !strings.Contains(err.Error(), `coverage kind "web" is not configured`) {
		t.Fatalf("web coverage must not be configured yet, got %v", err)
	}
}

func TestPackagePatterns(t *testing.T) {
	root := writeQualityConfig(t, qualityConfig)
	policy, err := qualityconfig.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := packagePatterns(policy, "api")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != "./internal/modules/... ./internal/plug/..." {
		t.Fatalf("package patterns = %v", got)
	}
}
