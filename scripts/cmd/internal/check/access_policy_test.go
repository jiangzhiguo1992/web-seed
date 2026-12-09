package check

import (
	"strings"
	"testing"
)

func TestAccessAuditAndRateLimitPolicy(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/access.yaml", `bindings:
  - { target: cap.services.x.services.y, audit: true, rate_limit: { requests: 1, window_seconds: 60 } }
`)
	c := &Checker{root: root}
	c.checkAccess(map[string]bool{"cap.services.x.services.y": true})
	got := strings.Join(c.errs, "\n")
	for _, rule := range []string{"access-audit-policy", "access-rate-limit-policy"} {
		if !strings.Contains(got, "["+rule+"]") {
			t.Fatalf("missing %s in:\n%s", rule, got)
		}
	}
}
