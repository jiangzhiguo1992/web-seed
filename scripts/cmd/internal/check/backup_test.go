package check

import (
	"strconv"
	"strings"
	"testing"
)

func backupConfigs(rpo int) string {
	return `backend:
  operations.backup.postgres:
    - { name: schedule, kind: string, default: "0 2 * * *", description: "x", used_by: [ platform.runtime.backup ], sensitive: false, persist: committed, status: planned }
    - { name: retention_days, kind: integer, default: 30, min: 1, description: "x", used_by: [ platform.runtime.backup ], sensitive: false, persist: committed, status: planned }
    - { name: rpo_minutes, kind: integer, default: ` + strconv.Itoa(rpo) + `, min: 1, description: "x", used_by: [ platform.runtime.backup ], sensitive: false, persist: committed, status: planned }
    - { name: rto_minutes, kind: integer, default: 240, min: 1, description: "x", used_by: [ platform.runtime.backup ], sensitive: false, persist: committed, status: planned }
`
}

func TestBackupRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/data/storage.yaml", "supported_engines: [ postgres ]\n")
	writeCapFile(t, root, "contracts/platform/runtime/backup.yaml", "targets:\n  - { engine: postgres }\nrestore_drill: { cadence: quarterly, last_verified: null }\n")
	writeCapFile(t, root, "contracts/platform/configs.yaml", backupConfigs(60))
	c := &Checker{root: root}
	c.checkBackup()
	if len(c.errs) != 0 {
		t.Fatalf("valid backup rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/configs.yaml", backupConfigs(300))
	c = &Checker{root: root}
	c.checkBackup()
	if !strings.Contains(strings.Join(c.errs, "\n"), "rpo_minutes must be less") {
		t.Fatalf("rpo/rto not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "backup-refs")

	c.errs = nil
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend: { }\n")
	c = &Checker{root: root}
	c.checkBackup()
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires backend.operations.backup.postgres.rpo_minutes") {
		t.Fatalf("missing config params not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "backup-refs")
}
