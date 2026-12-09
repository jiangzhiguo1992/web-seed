package check

import (
	"strings"
	"testing"
)

func TestSLORefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/observability/metrics.yaml", "metrics:\n  - { name: http_requests_total }\n")
	valid := `slis:
  - { id: availability, metric: http_requests_total, objective: 99.9, window: 30d }
error_budget: { policy: burn_rate, fast_burn: 14.4, slow_burn: 6 }
alerts: []
`
	writeCapFile(t, root, "contracts/platform/observability/slo.yaml", valid)
	c := &Checker{root: root}
	c.checkSLO()
	if len(c.errs) != 0 {
		t.Fatalf("valid slo rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/observability/slo.yaml", strings.Replace(valid, "http_requests_total", "missing_metric", 1))
	c = &Checker{root: root}
	c.checkSLO()
	if !strings.Contains(strings.Join(c.errs, "\n"), "not in platform.observability.metrics") {
		t.Fatalf("unknown metric not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "slo-refs")
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/observability/slo.yaml", strings.Replace(valid, "fast_burn: 14.4", "fast_burn: 1", 1))
	c = &Checker{root: root}
	c.checkSLO()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be greater") {
		t.Fatalf("bad burn ratio not reported: %v", c.errs)
	}
}
