package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigLineage(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "contracts/plug/configs.yaml", `backend:
  runtime:
    - { id: app_env, description: "x", kind: string, default: dev, persist: public, applies_to: [ plug.env, plug.protocol.http.middleware ] }
frontend:
  security.token:
    - { id: access_storage, description: "x", kind: string, default: memory, persist: public, applies_to: [ plug.protocol.http.middleware ] }
remote:
  runtime:
    - { id: maintenance_enabled, description: "x", kind: boolean, default: false, persist: public, applies_to: [ plug.protocol.http.middleware ] }
`)
	snap, err := Compute(root)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	if len(snap.ConfigParams) != 3 {
		t.Fatalf("ConfigParams = %d, want 3", len(snap.ConfigParams))
	}
	md := string(snap.configLineageMarkdown())
	for _, want := range []string{
		"| `plug.configs.backend.runtime.app_env` | string | public | `plug.env`, `plug.protocol.http.middleware` |",
		"| `plug.configs.frontend.security.token.access_storage` | string | public | `plug.protocol.http.middleware` |",
		"| `plug.configs.remote.runtime.maintenance_enabled` | boolean | public | `plug.protocol.http.middleware` |",
		"| `plug.env` | `plug.configs.backend.runtime.app_env` |",
		"| `plug.protocol.http.middleware` | `plug.configs.backend.runtime.app_env`, `plug.configs.frontend.security.token.access_storage`, `plug.configs.remote.runtime.maintenance_enabled` |",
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
