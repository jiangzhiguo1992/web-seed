package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestQualityContractRemoved 防止 plug.quality 作为契约或旧覆盖率配置被重新引入。
func TestQualityContractRemoved(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{
		"contracts/plug/quality.yaml",
		"contracts/_meta/plug.quality.yaml",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s must stay removed", rel)
		}
	}
	index := string(mustRead(t, filepath.Join(root, "contracts/index.yaml")))
	for _, needle := range []string{"plug.quality", "plug/quality.yaml"} {
		if strings.Contains(index, needle) {
			t.Fatalf("contracts/index.yaml still references quality via %q", needle)
		}
	}
	configs := string(mustRead(t, filepath.Join(root, "contracts/plug/configs.yaml")))
	for _, needle := range []string{"operations.quality", "coverage_api_line", "coverage_web_line"} {
		if strings.Contains(configs, needle) {
			t.Fatalf("contracts/plug/configs.yaml still contains quality tool config %q", needle)
		}
	}
	access := string(mustRead(t, filepath.Join(root, "contracts/_meta/plug.access.yaml")))
	if strings.Contains(access, "plug.quality") {
		t.Fatalf("access contract still depends on plug.quality")
	}
}

// TestQualityToolEntryPoints 确认有效校验迁移到了独立工具，且仍在完整检查入口中。
func TestQualityToolEntryPoints(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{
		"scripts/quality/quality.yaml",
		"scripts/cmd/quality_check/main.go",
		"scripts/cmd/internal/qualityconfig/config.go",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("quality tool file %s missing: %v", rel, err)
		}
	}
	makefile := string(mustRead(t, filepath.Join(root, "Makefile")))
	if !strings.Contains(makeRecipe(makefile, "gen-check-core"), "quality-check") {
		t.Fatal("gen-check-core must invoke quality-check")
	}
	doctor := string(mustRead(t, filepath.Join(root, "scripts/doctor.sh")))
	if !strings.Contains(doctor, "quality-check") {
		t.Fatal("doctor must invoke quality-check")
	}
}
