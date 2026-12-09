package check

import (
	"strings"
	"testing"
)

func TestSessionPolicy(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/session.yaml", "idle_timeout: 30m\nabsolute_timeout: 30d\n")
	c := &Checker{root: root}
	c.checkSession()
	if len(c.errs) != 0 {
		t.Fatalf("valid session rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/security/session.yaml", "idle_timeout: 30d\nabsolute_timeout: 30m\n")
	c = &Checker{root: root}
	c.checkSession()
	if !strings.Contains(strings.Join(c.errs, "\n"), "idle_timeout must be shorter") {
		t.Fatalf("bad session not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "session-policy")
}
