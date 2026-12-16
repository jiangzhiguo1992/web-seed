package acceptance_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/acceptance"
	"go.yaml.in/yaml/v4"
)

// TestGeneratedScenarioSeeds 校验生成场景的 given.db 能通过真实 schema 约束。
// 它不启动 API，只验证 seed 数据本身；没有 ACCEPTANCE_DATABASE_URL 时跳过。
func TestGeneratedScenarioSeeds(t *testing.T) {
	databaseURL := os.Getenv("ACCEPTANCE_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ACCEPTANCE_DATABASE_URL not set")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	tableNames, err := acceptance.LoadTableNames(root)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join(root, "apps/api/schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "build/contracts/scenarios/protocols/http/manifest.yaml"))
	if os.IsNotExist(err) {
		t.Skip("build/contracts/scenarios missing; run make gen-scenarios")
	}
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := acceptance.ParseManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	store, err := acceptance.NewPGStore(ctx, databaseURL, tableNames, string(schema))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close(ctx)
	for _, scenario := range manifest.Scenarios {
		if scenario.Pending {
			continue
		}
		if err := store.Reset(ctx, scenario.Given.Clock); err != nil {
			t.Fatalf("%s reset: %v", scenario.ID, err)
		}
		if err := store.Seed(ctx, scenario.Given.DB); err != nil {
			t.Fatalf("%s seed: %v", scenario.ID, err)
		}
	}
}

type tableManifest struct {
	Scenarios []struct {
		ID    string `yaml:"id"`
		Cases []struct {
			ID    string `yaml:"id"`
			Given struct {
				Clock string                      `yaml:"clock"`
				DB    map[string][]map[string]any `yaml:"db"`
			} `yaml:"given"`
		} `yaml:"cases"`
	} `yaml:"scenarios"`
}

func loadTableManifest(t *testing.T, root string) tableManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "build/contracts/scenarios/tables.yaml"))
	if os.IsNotExist(err) {
		t.Skip("build/contracts/scenarios missing; run make gen-scenarios")
	}
	if err != nil {
		t.Fatal(err)
	}
	var manifest tableManifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Scenarios) == 0 {
		t.Fatal("table manifest has no scenarios")
	}
	return manifest
}

func TestTableManifestTablesExist(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	tableNames, err := acceptance.LoadTableNames(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest := loadTableManifest(t, root)
	for _, scenario := range manifest.Scenarios {
		for _, c := range scenario.Cases {
			for table := range c.Given.DB {
				if _, ok := tableNames[table]; !ok {
					t.Fatalf("%s.%s: unknown table %s", scenario.ID, c.ID, table)
				}
			}
		}
	}
}

// TestGeneratedTableScenarioSeeds 用真实 schema 验证 table 场景的 given.db 可 seed。
func TestGeneratedTableScenarioSeeds(t *testing.T) {
	databaseURL := os.Getenv("ACCEPTANCE_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ACCEPTANCE_DATABASE_URL not set")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	tableNames, err := acceptance.LoadTableNames(root)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(filepath.Join(root, "apps/api/schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := loadTableManifest(t, root)
	ctx := context.Background()
	store, err := acceptance.NewPGStore(ctx, databaseURL, tableNames, string(schema))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close(ctx)
	for _, scenario := range manifest.Scenarios {
		for _, c := range scenario.Cases {
			if err := store.Reset(ctx, c.Given.Clock); err != nil {
				t.Fatalf("%s.%s reset: %v", scenario.ID, c.ID, err)
			}
			if err := store.Seed(ctx, c.Given.DB); err != nil {
				t.Fatalf("%s.%s seed: %v", scenario.ID, c.ID, err)
			}
		}
	}
}
