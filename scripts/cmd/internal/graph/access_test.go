package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccessStorageUsedBySync(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, accessFile, `id: platform.access
audits:
  backend:
    - { id: audit_a, table: audit_backend_log }
    - { id: audit_c, table: audit_backend_log }
  frontend:
    - { id: audit_f, table: audit_frontend_log }
storage:
  tables:
    - table: audit_backend_log
      used_by:
        - stale
    - table: audit_frontend_log
      used_by: [ ]
`)
	used, err := loadAccessStorageTableUsedBy(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(used["audit_backend_log"], ","); got != "audit_a,audit_c" {
		t.Fatalf("backend used_by = %v", used["audit_backend_log"])
	}
	if got := strings.Join(used["audit_frontend_log"], ","); got != "audit_f" {
		t.Fatalf("frontend used_by = %v", used["audit_frontend_log"])
	}
	s := &Snapshot{StorageTableUsedBy: used}
	drift, err := s.accessStorageTableUsedByDrift(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 2 {
		t.Fatalf("used_by drift = %v, want 2 entries", drift)
	}
	changed, err := s.syncAccessStorageTableUsedBy(root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("access used_by write not reported")
	}
	got, err := os.ReadFile(filepath.Join(root, accessFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"    - table: audit_backend_log\n      used_by:\n        - audit_a\n        - audit_c\n",
		"    - table: audit_frontend_log\n      used_by:\n        - audit_f\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	drift, err = s.accessStorageTableUsedByDrift(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("used_by drift after sync: %v", drift)
	}
	changed, err = s.syncAccessStorageTableUsedBy(root)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("access used_by sync not idempotent")
	}
}
