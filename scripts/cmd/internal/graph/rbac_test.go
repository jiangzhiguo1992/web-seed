package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPermissionUsedByFlowSync(t *testing.T) {
	root := t.TempDir()
	body := `id: platform.rbac
permissions:
  - { id: x_read, resource: x, action: read, description: "x" }
  - { id: x_update, resource: x, action: update, description: "x" }
requirements:
  actions:
    - { action: feature.pages.p.actions.a.steps.s, permissions: [ platform.rbac.permissions.x_read ] }
  protocols:
    - { protocol: 'cap.protocols.http.x.paths.admin.v1.x/{id}.patch', permissions: [ platform.rbac.permissions.x_update ] }
  services: [ ]
`
	writeFixture(t, root, rbacFile, body)
	used, err := loadPermissionUsedBy(root)
	if err != nil {
		t.Fatal(err)
	}
	wantRead := []string{"platform.rbac.requirements.actions.feature.pages.p.actions.a.steps.s"}
	wantUpdate := []string{"platform.rbac.requirements.protocols.cap.protocols.http.x.paths.admin.v1.x/{id}.patch"}
	if got := used["platform.rbac.permissions.x_read"]; len(got) != 1 || got[0] != wantRead[0] {
		t.Fatalf("used_by[x_read] = %v, want %v", got, wantRead)
	}
	if got := used["platform.rbac.permissions.x_update"]; len(got) != 1 || got[0] != wantUpdate[0] {
		t.Fatalf("used_by[x_update] = %v, want %v", got, wantUpdate)
	}
	s := &Snapshot{PermissionUsedBy: used}
	drift, err := s.permissionUsedByDrift(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 2 {
		t.Fatalf("missing used_by drift = %v, want 2 entries", drift)
	}
	changed, err := s.syncPermissionUsedBy(root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("used_by write not reported")
	}
	got, err := os.ReadFile(filepath.Join(root, rbacFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `used_by: [ platform.rbac.requirements.actions.feature.pages.p.actions.a.steps.s ]`) {
		t.Fatalf("action used_by not written: %s", got)
	}
	if !strings.Contains(string(got), `"platform.rbac.requirements.protocols.cap.protocols.http.x.paths.admin.v1.x/{id}.patch"`) {
		t.Fatalf("protocol used_by with braces not quoted safely: %s", got)
	}
	drift, err = s.permissionUsedByDrift(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("used_by drift after sync: %v", drift)
	}
	changed, err = s.syncPermissionUsedBy(root)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("used_by sync not idempotent")
	}
}
