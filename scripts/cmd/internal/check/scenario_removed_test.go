package check

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScenarioContractChainRemoved 锁定已整体删除的 scenario 契约与工具链，
// 防止后续合并或模板复制把它们带回工作区；contracts/scenarios 仅允许保留占位目录和 .gitkeep。
func TestScenarioContractChainRemoved(t *testing.T) {
	root := repoRoot(t)
	for _, rel := range []string{
		"scripts/cmd/gen_scenarios",
		"scripts/cmd/acceptance_http",
		"scripts/cmd/internal/acceptance",
		"scripts/cmd/internal/check/scenario.go",
		"scripts/cmd/internal/check/scenario_test.go",
		"apps/api/internal/platform/acceptancefaults",
		"apps/web/admin/e2e/scenario.spec.ts",
		"apps/web/admin/e2e/manifest.ts",
		"apps/web/admin/e2e/db.ts",
		"apps/web/admin/e2e/db.spec.ts",
		"docs/playbooks/acceptance-pages.md",
		"docs/playbooks/acceptance-protocols.md",
		"docs/playbooks/acceptance-tables.md",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s must stay removed while scenario contracts are not implemented", rel)
		}
	}

	scenarioPlaceholders := filepath.Join(root, "contracts/scenarios")
	if _, err := os.Stat(scenarioPlaceholders); err != nil {
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	} else if err := filepath.WalkDir(scenarioPlaceholders, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Name() == ".gitkeep" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		t.Errorf("%s must not exist while scenario contracts are not implemented; contracts/scenarios only allows .gitkeep placeholders", filepath.ToSlash(rel))
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	matches, err := filepath.Glob(filepath.Join(root, "contracts/_meta/scenario.*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("scenario meta contracts must stay removed: %v", matches)
	}

	for _, rel := range []string{"contracts/index.yaml", "contracts/platform/quality.yaml", "Makefile"} {
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(body)), "scenario") {
			t.Fatalf("%s must not reintroduce scenario entries", rel)
		}
	}
}
