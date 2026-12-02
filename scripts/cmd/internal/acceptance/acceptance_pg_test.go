package acceptance_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/acceptance"
)

// TestPGRunnerAgainstTestServer 需要一次性 PostgreSQL：
//
//	ACCEPTANCE_DATABASE_URL=postgres://webseed:webseed@localhost:5432/webseed_acceptance \
//	go test ./internal/acceptance -run TestPGRunnerAgainstTestServer -count=1
//
// 没有该环境变量时跳过。它验证 runner 的真实 PG reset/seed/snapshot/diff 与 HTTP 断言。
func TestPGRunnerAgainstTestServer(t *testing.T) {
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
	ctx := context.Background()
	store, err := acceptance.NewPGStore(ctx, databaseURL, tableNames, string(schema))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close(ctx)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/account/admin" {
			http.NotFound(w, r)
			return
		}
		clock := r.Header.Get("X-Acceptance-Clock")
		var input map[string]any
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		row := map[string]any{
			"id":         int64(1001),
			"status":     int64(0),
			"number":     input["number"],
			"nickname":   input["nickname"],
			"user_id":    nil,
			"created_at": clock,
			"updated_at": clock,
			"deleted_at": nil,
		}
		if err := store.Seed(ctx, map[string][]map[string]any{"data.tables.account": {row}}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"msg":  "ok",
			"data": map[string]any{
				"id":         1001,
				"status":     "pending",
				"number":     input["number"],
				"nickname":   input["nickname"],
				"user_id":    nil,
				"created_at": clock,
				"updated_at": clock,
				"deleted_at": nil,
			},
		})
	}))
	defer server.Close()

	runner := &acceptance.Runner{BaseURL: server.URL, Client: server.Client(), Store: store, Tables: store.AllTables()}
	manifest := acceptance.Manifest{Scenarios: []acceptance.Scenario{{
		ID:   "scenario.protocols.http.x.scenarios.create",
		Flow: "feature.flows.x",
		Given: acceptance.Given{
			Clock: "2026-01-01T00:00:00Z",
			IDSeq: []int64{1001},
			DB:    map[string][]map[string]any{"data.tables.account": {}},
		},
		Steps: []acceptance.Step{{
			ID:        "create",
			Kind:      "create",
			Operation: "cap.protocols.http.x.create",
			HTTP:      acceptance.HTTPInfo{Method: "post", Path: "/account/admin"},
			When:      acceptance.When{Body: map[string]any{"number": "A-001", "nickname": "Alice", "user_id": nil}},
			Then: acceptance.Then{
				Response: acceptance.Response{
					Status:  201,
					Headers: map[string]any{"Content-Type": "application/json"},
					Body: map[string]any{
						"code": 0,
						"msg":  "ok",
						"data": map[string]any{
							"id":         1001,
							"status":     "pending",
							"number":     "A-001",
							"nickname":   "Alice",
							"user_id":    nil,
							"created_at": "2026-01-01T00:00:00Z",
							"updated_at": "2026-01-01T00:00:00Z",
							"deleted_at": nil,
						},
					},
				},
				DB: acceptance.DBExpect{
					Added: map[string][]map[string]any{"data.tables.account": {{
						"id":         int64(1001),
						"status":     int64(0),
						"number":     "A-001",
						"nickname":   "Alice",
						"user_id":    nil,
						"created_at": "2026-01-01T00:00:00Z",
						"updated_at": "2026-01-01T00:00:00Z",
						"deleted_at": nil,
					}}},
					Changed:   map[string][]map[string]any{},
					Removed:   map[string][]map[string]any{},
					Unchanged: "strict",
				},
			},
		}},
	}}}
	report, err := runner.RunAll(ctx, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK() {
		t.Fatalf("report not ok: %+v", report)
	}
}
