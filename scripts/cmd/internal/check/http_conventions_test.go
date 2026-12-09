package check

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPSecurityHeaders(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/environments.yaml", "environments: [ { name: dev }, { name: staging }, { name: prod } ]\n")
	path := filepath.Join(root, "h.yaml")
	writeCapFile(t, root, "h.yaml", `cors: { allowed_headers: [ Authorization, Content-Type ] }
security_headers:
  - { name: Strict-Transport-Security, value: "max-age=1", environments: [ staging, prod ] }
`)
	c := &Checker{root: root}
	doc, err := loadYAML(path)
	if err != nil {
		t.Fatal(err)
	}
	c.checkHTTPConventions("h.yaml", doc)
	if len(c.errs) != 0 {
		t.Fatalf("valid headers rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "h.yaml", `cors: { allowed_headers: [ Accept ] }
security_headers: [ ]
`)
	doc, _ = loadYAML(path)
	c = &Checker{root: root}
	c.checkHTTPConventions("h.yaml", doc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "allowed_headers must include authorization") {
		t.Fatalf("missing cors headers not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "http-security-headers")
}
