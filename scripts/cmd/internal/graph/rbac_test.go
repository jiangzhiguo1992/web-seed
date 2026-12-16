package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rbacCountFixture = `id: platform.rbac
permissions:
  - { id: x_read, resource: x, action: read, description: "x" }
  - { id: x_update, resource: x, action: update, description: "x" }
requirements:
  actions:
    - { action: feature.pages.p.actions.a.steps.s, permissions: [ platform.rbac.permissions.x_read ] }
  protocols:
    - { protocol: 'cap.protocols.http.x.paths.admin.v1.x/{id}.patch', permissions: [ platform.rbac.permissions.x_update, platform.rbac.permissions.x_read ] }
  services: [ ]
`

func TestPermissionUsedCountSync(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, rbacFile, rbacCountFixture)
	counts, err := loadPermissionUsedCount(root)
	if err != nil {
		t.Fatal(err)
	}
	if counts["platform.rbac.permissions.x_read"] != 2 || counts["platform.rbac.permissions.x_update"] != 1 {
		t.Fatalf("unexpected counts: %v", counts)
	}
	s := &Snapshot{PermissionUsedCount: counts}
	drift, err := s.permissionUsedCountDrift(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 2 {
		t.Fatalf("missing used_count drift = %v, want 2 entries", drift)
	}
	changed, err := s.syncPermissionUsedCount(root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("used_count write not reported")
	}
	got, err := os.ReadFile(filepath.Join(root, rbacFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`- { id: x_read, resource: x, action: read, description: "x", used_count: 2 }`,
		`- { id: x_update, resource: x, action: update, description: "x", used_count: 1 }`,
	} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	drift, err = s.permissionUsedCountDrift(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("used_count drift after sync: %v", drift)
	}
	changed, err = s.syncPermissionUsedCount(root)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("used_count sync not idempotent")
	}
}

func TestPermissionUsedCountEdgeCases(t *testing.T) {
	write := func(t *testing.T, body string) (string, map[string]int) {
		t.Helper()
		root := t.TempDir()
		writeFixture(t, root, rbacFile, body)
		counts, err := loadPermissionUsedCount(root)
		if err != nil {
			t.Fatal(err)
		}
		return root, counts
	}

	t.Run("removed requirement drops count to zero", func(t *testing.T) {
		body := strings.Replace(rbacCountFixture,
			"    - { action: feature.pages.p.actions.a.steps.s, permissions: [ platform.rbac.permissions.x_read ] }\n", "", 1)
		if body == rbacCountFixture {
			t.Fatal("action requirement fixture not removed")
		}
		_, counts := write(t, body)
		if got := counts["platform.rbac.permissions.x_read"]; got != 1 {
			t.Fatalf("x_read count after removing action requirement = %d, want 1", got)
		}
		body = strings.Replace(body,
			"    - { protocol: 'cap.protocols.http.x.paths.admin.v1.x/{id}.patch', permissions: [ platform.rbac.permissions.x_update, platform.rbac.permissions.x_read ] }\n", "", 1)
		root, counts := write(t, body)
		if len(counts) != 0 {
			t.Fatalf("counts after removing all requirements = %v, want empty", counts)
		}
		changed, err := (&Snapshot{PermissionUsedCount: counts}).syncPermissionUsedCount(root)
		if err != nil {
			t.Fatal(err)
		}
		if !changed {
			t.Fatal("zero counts after removing all requirements not written")
		}
		raw, err := os.ReadFile(filepath.Join(root, rbacFile))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), "used_count: 0") != 2 {
			t.Fatalf("removed requirements must write used_count: 0:\n%s", raw)
		}
	})

	t.Run("renamed requirement target keeps count", func(t *testing.T) {
		body := strings.Replace(rbacCountFixture,
			"feature.pages.p.actions.a.steps.s", "feature.pages.p.actions.a.steps.renamed", 1)
		_, counts := write(t, body)
		if got := counts["platform.rbac.permissions.x_read"]; got != 2 {
			t.Fatalf("x_read count after target rename = %d, want 2", got)
		}
	})

	t.Run("duplicate reference counts occurrences", func(t *testing.T) {
		body := strings.Replace(rbacCountFixture,
			"permissions: [ platform.rbac.permissions.x_read ] }",
			"permissions: [ platform.rbac.permissions.x_read, platform.rbac.permissions.x_read ] }", 1)
		_, counts := write(t, body)
		if got := counts["platform.rbac.permissions.x_read"]; got != 3 {
			t.Fatalf("x_read count with duplicate permission = %d, want 3", got)
		}
	})

	t.Run("duplicate requirement target counts both entries", func(t *testing.T) {
		line := "    - { action: feature.pages.p.actions.a.steps.s, permissions: [ platform.rbac.permissions.x_read ] }\n"
		body := strings.Replace(rbacCountFixture, line, line+line, 1)
		_, counts := write(t, body)
		if got := counts["platform.rbac.permissions.x_read"]; got != 3 {
			t.Fatalf("x_read count with duplicate requirement = %d, want 3", got)
		}
	})

	t.Run("empty permission catalog", func(t *testing.T) {
		body := "permissions: [ ]\nrequirements:\n  actions: [ ]\n  protocols: [ ]\n  services: [ ]\n"
		root, counts := write(t, body)
		if len(counts) != 0 {
			t.Fatalf("empty permission catalog counts = %v", counts)
		}
		changed, err := (&Snapshot{PermissionUsedCount: counts}).syncPermissionUsedCount(root)
		if err != nil {
			t.Fatal(err)
		}
		if changed {
			t.Fatal("empty permission catalog must not be rewritten")
		}
	})
}
