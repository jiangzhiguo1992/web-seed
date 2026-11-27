package acceptance_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/acceptance"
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
	data, err := os.ReadFile(filepath.Join(root, "contracts/generated/scenarios/http.yaml"))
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
		if err := store.Reset(ctx, scenario.Given.Clock); err != nil {
			t.Fatalf("%s reset: %v", scenario.ID, err)
		}
		if err := store.Seed(ctx, scenario.Given.DB); err != nil {
			t.Fatalf("%s seed: %v", scenario.ID, err)
		}
	}
}
