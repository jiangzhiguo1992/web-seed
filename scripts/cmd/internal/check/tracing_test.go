package check

import (
	"strings"
	"testing"
)

func TestTracingRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/observability/tracing.yaml", `propagation: w3c_tracecontext
spans:
  - { name: "http.server", kind: server, attributes: [ http.method ] }
redaction: { forbidden: [ "password" ] }
`)
	c := &Checker{root: root}
	c.checkTracing()
	if len(c.errs) != 0 {
		t.Fatalf("valid tracing rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/observability/tracing.yaml", `propagation: b3
spans:
  - { name: "http.server", kind: server, attributes: [ http.method, http.method ] }
redaction: { forbidden: [ "password" ] }
`)
	c = &Checker{root: root}
	c.checkTracing()
	if !strings.Contains(strings.Join(c.errs, "\n"), "propagation") || !strings.Contains(strings.Join(c.errs, "\n"), "duplicate attribute") {
		t.Fatalf("tracing errors not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "tracing-refs")
}
