package check

import (
	"strings"
	"testing"
)

func TestAccessAuditAndRateLimitPolicy(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/access.yaml", `bindings:
  - { target: cap.services.x.services.y, audit: true, rate_limit: platform.configs.backend.security.rate_limit.small }
`)
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  security.rate_limit.small:
    - { name: requests, kind: integer, default: 1, description: "x", applies_to: [ platform.security.access ], sensitive: false, persist: committed, status: planned }
    - { name: window_seconds, kind: integer, default: 60, description: "x", applies_to: [ platform.security.access ], sensitive: false, persist: committed, status: planned }
`)
	c := &Checker{root: root}
	c.checkAccess(map[string]bool{"cap.services.x.services.y": true})
	got := strings.Join(c.errs, "\n")
	for _, rule := range []string{"access-audit-policy", "access-rate-limit-policy"} {
		if !strings.Contains(got, "["+rule+"]") {
			t.Fatalf("missing %s in:\n%s", rule, got)
		}
	}
	if strings.Contains(got, "[access-rate-limit-profile]") {
		t.Fatalf("valid profile reported:\n%s", got)
	}
}

func TestAccessRateLimitProfileMissing(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/access.yaml", `bindings:
  - { target: cap.services.x.services.y, rate_limit: platform.configs.backend.security.rate_limit.ghost }
`)
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend: { }\n")
	c := &Checker{root: root}
	c.checkAccess(map[string]bool{"cap.services.x.services.y": true})
	mustContainRule(t, c.errs, "access-rate-limit-profile")
}
