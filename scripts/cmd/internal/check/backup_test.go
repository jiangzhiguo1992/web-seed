package check

import (
	"strings"
	"testing"
)

func TestBackupRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/data/storage.yaml", "supported_engines: [ postgres ]\n")
	valid := `targets:
  - { engine: postgres, schedule: "0 2 * * *", retention_days: 30, rpo_minutes: 60, rto_minutes: 240 }
restore_drill: { cadence: quarterly, last_verified: null }
`
	writeCapFile(t, root, "contracts/platform/runtime/backup.yaml", valid)
	c := &Checker{root: root}
	c.checkBackup()
	if len(c.errs) != 0 {
		t.Fatalf("valid backup rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/runtime/backup.yaml", strings.Replace(valid, "rpo_minutes: 60", "rpo_minutes: 300", 1))
	c = &Checker{root: root}
	c.checkBackup()
	if !strings.Contains(strings.Join(c.errs, "\n"), "rpo_minutes must be less") {
		t.Fatalf("rpo/rto not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "backup-refs")
}
