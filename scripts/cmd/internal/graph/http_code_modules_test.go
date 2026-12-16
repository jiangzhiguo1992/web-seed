package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeHTTPCodeFixture(t *testing.T, root, response, registry string) {
	t.Helper()
	files := map[string]string{
		httpResponseContract:               response,
		"contracts/platform/registry.yaml": registry,
	}
	for rel, body := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const httpCodeResponseFixture = `id: platform.protocol.http.response
summary: "x"
schema_version: 1
stability: draft
do_not: []
headers: []
status_mapping_rules:
  200: { when: "ok" }
code_mapping_rules:
  base:
    ranges: { min: 10000, max: 19999 }
    codes:
      - { code: 10001, description: "x" }
  system:
    ranges:
      min: 20000
      max: 29999
    codes: [ ]
    reserved:
      - { code: 20001, description: "retired" }
  stale:
    ranges: { min: 40000, max: 49999 }
    codes: [ ]
codes: { }
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
wire_mappings: { }
`

func TestSyncHTTPResponseModulesKeepsManualTables(t *testing.T) {
	root := t.TempDir()
	writeHTTPCodeFixture(t, root, httpCodeResponseFixture, "modules:\n  account: { }\n  system: { }\n")
	changed, err := SyncHTTPResponseModules(root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("missing account module must be generated")
	}
	b, err := os.ReadFile(filepath.Join(root, httpResponseContract))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		"  base:\n    ranges: { min: 10000, max: 19999 }\n    codes:\n      - { code: 10001, description: \"x\" }\n",
		"  account:\n    ranges: { min: 30000, max: 39999 }\n    codes: [ ]\n",
		"  system:\n    ranges: { min: 20000, max: 29999 }\n    codes: [ ]\n    reserved:\n      - { code: 20001, description: \"retired\" }\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "stale:") {
		t.Fatalf("stale module must be removed:\n%s", got)
	}
	if strings.Index(got, "  account:") > strings.Index(got, "  system:") {
		t.Fatalf("module order must follow registry:\n%s", got)
	}
	drift, err := CheckHTTPResponseModules(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("synced contract drifted: %v", drift)
	}
	changed, err = SyncHTTPResponseModules(root)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("second sync must be a no-op")
	}
}

func TestCheckHTTPResponseModulesReportsMissingKey(t *testing.T) {
	root := t.TempDir()
	writeHTTPCodeFixture(t, root, httpCodeResponseFixture, "modules:\n  account: { }\n")
	drift, err := CheckHTTPResponseModules(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 1 || !strings.Contains(drift[0], "code_mapping_rules module keys/ranges") {
		t.Fatalf("missing module key not reported: %v", drift)
	}
}

func TestAllocateModuleRangesFillsLowestFreeBand(t *testing.T) {
	got := allocateModuleRanges([]string{"base", "account", "system", "new"}, map[string][2]int{
		"base":    {10000, 19999},
		"account": {60000, 69999},
		"system":  {30000, 39999},
	})
	if got["base"] != [2]int{10000, 19999} || got["account"] != [2]int{60000, 69999} || got["system"] != [2]int{30000, 39999} {
		t.Fatalf("existing ranges changed: %v", got)
	}
	if got["new"] != [2]int{20000, 29999} {
		t.Fatalf("new module must take the lowest free band: %v", got)
	}
}

func TestAllocateModuleRangesScalesPastFiveDigits(t *testing.T) {
	order := []string{"base"}
	for i := 0; i < 100; i++ {
		order = append(order, fmt.Sprintf("module_%03d", i))
	}
	got := allocateModuleRanges(order, map[string][2]int{})
	if got["base"] != [2]int{10000, 19999} {
		t.Fatalf("base range = %v", got["base"])
	}
	seen := map[int]bool{}
	for _, module := range order {
		bounds, ok := got[module]
		if !ok {
			t.Fatalf("missing range for %s", module)
		}
		if bounds[0] <= 0 || bounds[1]-bounds[0]+1 != 10000 {
			t.Fatalf("%s range = %v", module, bounds)
		}
		if seen[bounds[0]] {
			t.Fatalf("%s overlaps existing band at %d", module, bounds[0])
		}
		seen[bounds[0]] = true
	}
	if got["module_099"][1] <= 99999 {
		t.Fatalf("100 modules must be able to exceed five digits: %v", got["module_099"])
	}
}
