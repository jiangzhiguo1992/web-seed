// acceptance_http 执行 scenario.protocols.http 清单。
//
// 前置：
//   - 一个一次性 PostgreSQL 库（库名含 acceptance/test，或显式 ACCEPTANCE_ALLOW_DESTRUCTIVE=1）
//   - 一个运行中的 API（实现需识别 X-Acceptance-* 注入头）
//
// 用法（在 scripts/cmd 下）：
//
//	ACCEPTANCE_BASE_URL=http://localhost:8080 \
//	ACCEPTANCE_DATABASE_URL=postgres://webseed:webseed@localhost:5432/webseed_acceptance \
//	go run ./acceptance_http -root ../..
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yourorg/web-seed/scripts/cmd/internal/acceptance"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	manifestPath := flag.String("manifest", "", "scenario manifest (default contracts/generated/scenarios/protocols/http/manifest.yaml)")
	baseURL := flag.String("base-url", "", "API base URL (env ACCEPTANCE_BASE_URL)")
	databaseURL := flag.String("database-url", "", "disposable PostgreSQL URL (env ACCEPTANCE_DATABASE_URL)")
	scenarioFilter := flag.String("scenario", "", "only run scenario ID")
	includePending := flag.Bool("include-pending", false, "run structural pending scenarios too")
	dryRun := flag.Bool("dry-run", false, "print requests without connecting to PG/API")
	timeout := flag.Duration("timeout", 10*time.Minute, "overall acceptance run timeout")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	if *manifestPath == "" {
		*manifestPath = filepath.Join(abs, "contracts/generated/scenarios/protocols/http/manifest.yaml")
	}
	if *baseURL == "" {
		*baseURL = os.Getenv("ACCEPTANCE_BASE_URL")
	}
	if *databaseURL == "" {
		*databaseURL = os.Getenv("ACCEPTANCE_DATABASE_URL")
	}
	b, err := os.ReadFile(*manifestPath)
	if err != nil {
		fail(err)
	}
	manifest, err := acceptance.ParseManifest(b)
	if err != nil {
		fail(err)
	}
	filtered := manifest.Scenarios[:0]
	for _, sc := range manifest.Scenarios {
		if sc.Pending && !*includePending {
			continue
		}
		if *scenarioFilter != "" && sc.ID != *scenarioFilter {
			continue
		}
		filtered = append(filtered, sc)
	}
	manifest.Scenarios = filtered
	if *scenarioFilter != "" && len(manifest.Scenarios) == 0 {
		fail(fmt.Errorf("scenario %s not found (pending scenarios need -include-pending)", *scenarioFilter))
	}
	if *dryRun {
		printDryRun(*baseURL, manifest)
		return
	}
	if *baseURL == "" {
		fail(fmt.Errorf("ACCEPTANCE_BASE_URL is required"))
	}
	if *databaseURL == "" {
		fail(fmt.Errorf("ACCEPTANCE_DATABASE_URL is required"))
	}
	if err := guardDatabase(*databaseURL); err != nil {
		fail(err)
	}
	tableNames, err := acceptance.LoadTableNames(abs)
	if err != nil {
		fail(err)
	}
	schema, err := os.ReadFile(filepath.Join(abs, "apps/api/schema.sql"))
	if err != nil {
		fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	store, err := acceptance.NewPGStore(ctx, *databaseURL, tableNames, string(schema))
	if err != nil {
		fail(err)
	}
	defer store.Close(ctx)
	runner := &acceptance.Runner{BaseURL: *baseURL, Client: &http.Client{Timeout: 30 * time.Second}, Store: store, Tables: store.AllTables()}
	report, err := runner.RunAll(ctx, manifest)
	if err != nil {
		fail(err)
	}
	printReport(report)
	if !report.OK() {
		os.Exit(1)
	}
}

func printDryRun(base string, manifest acceptance.Manifest) {
	for _, sc := range manifest.Scenarios {
		fmt.Printf("scenario %s (%s)\n", sc.ID, sc.Flow)
		for _, step := range sc.Steps {
			fmt.Printf("  %-12s %-6s %s%s\n", step.ID, strings.ToUpper(step.HTTP.Method), base, step.HTTP.Path)
		}
	}
}

func printReport(report acceptance.Report) {
	for _, sc := range report.Scenarios {
		fmt.Printf("scenario %s (%s)\n", sc.ID, sc.Flow)
		if sc.Err != nil {
			fmt.Printf("  ERROR %v\n", sc.Err)
			continue
		}
		for _, step := range sc.Steps {
			status := "PASS"
			if len(step.Errors) > 0 {
				status = "FAIL"
			}
			fmt.Printf("  %s %-12s status=%d want=%d\n", status, step.StepID, step.Status, step.WantStatus)
			for _, err := range step.Errors {
				fmt.Printf("       %s\n", err)
			}
			for _, warning := range step.Warnings {
				fmt.Printf("       warning: %s\n", warning)
			}
		}
	}
}

func guardDatabase(raw string) error {
	if os.Getenv("ACCEPTANCE_ALLOW_DESTRUCTIVE") == "1" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	name := strings.TrimPrefix(u.Path, "/")
	if strings.Contains(name, "acceptance") || strings.Contains(name, "test") {
		return nil
	}
	return fmt.Errorf("refusing to reset database %q: name must contain acceptance/test or set ACCEPTANCE_ALLOW_DESTRUCTIVE=1", name)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "acceptance-http:", err)
	os.Exit(1)
}
