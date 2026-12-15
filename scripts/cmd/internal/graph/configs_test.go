package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigLineage(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "contracts/platform/configs.yaml", `backend:
  runtime:
    - { name: app_env, description: "x", kind: string, default: dev, persist: public, applies_to: [ platform.env, platform.protocol.http.middleware ] }
frontend:
  security.token:
    - { name: access_storage, description: "x", kind: string, default: memory, persist: public, applies_to: [ platform.protocol.http.middleware ] }
`)
	snap, err := Compute(root)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if len(snap.ConfigParams) != 2 {
		t.Fatalf("ConfigParams = %d, want 2", len(snap.ConfigParams))
	}
	md := string(snap.configLineageMarkdown())
	for _, want := range []string{
		"| `platform.configs.backend.runtime.app_env` | string | public | `platform.env`, `platform.protocol.http.middleware` |",
		"| `platform.configs.frontend.security.token.access_storage` | string | public | `platform.protocol.http.middleware` |",
		"| `platform.env` | `platform.configs.backend.runtime.app_env` |",
		"| `platform.protocol.http.middleware` | `platform.configs.backend.runtime.app_env`, `platform.configs.frontend.security.token.access_storage` |",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("lineage missing %q:\n%s", want, md)
		}
	}

	changed, err := snap.WriteConfigLineage(root)
	if err != nil || !changed {
		t.Fatalf("WriteConfigLineage changed=%v err=%v, want changed", changed, err)
	}
	changed, err = snap.WriteConfigLineage(root)
	if err != nil || changed {
		t.Fatalf("second WriteConfigLineage changed=%v err=%v, want unchanged", changed, err)
	}
	if drift, err := snap.CheckConfigLineage(root); err != nil || len(drift) != 0 {
		t.Fatalf("CheckConfigLineage drift=%v err=%v, want clean", drift, err)
	}

	if err := os.WriteFile(filepath.Join(root, ConfigLineageFile), []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err := snap.CheckConfigLineage(root)
	if err != nil || len(drift) == 0 || !strings.Contains(drift[0], "stale") {
		t.Fatalf("stale lineage not reported: drift=%v err=%v", drift, err)
	}
	if err := os.Remove(filepath.Join(root, ConfigLineageFile)); err != nil {
		t.Fatal(err)
	}
	drift, err = snap.CheckConfigLineage(root)
	if err != nil || len(drift) == 0 || !strings.Contains(drift[0], "missing") {
		t.Fatalf("missing lineage not reported: drift=%v err=%v", drift, err)
	}
}

func TestConfigLineageWithoutConfigs(t *testing.T) {
	root := fixtureRoot(t)
	snap, err := Compute(root)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if len(snap.ConfigParams) != 0 {
		t.Fatalf("ConfigParams = %v, want empty", snap.ConfigParams)
	}
}
