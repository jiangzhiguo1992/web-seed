package check

import (
	"strings"
	"testing"
)

func sloConfigs(fastBurn string) string {
	return `backend:
  operations.slo.http_availability:
    - { name: objective, kind: number, default: 99.9, min: 0, max: 100, description: "x", used_by: [ platform.observability.slo ], sensitive: false, persist: committed, status: planned }
    - { name: window, kind: duration, default: 30d, description: "x", used_by: [ platform.observability.slo ], sensitive: false, persist: committed, status: planned }
  operations.slo.http_latency:
    - { name: objective, kind: number, default: 99.0, min: 0, max: 100, description: "x", used_by: [ platform.observability.slo ], sensitive: false, persist: committed, status: planned }
    - { name: window, kind: duration, default: 30d, description: "x", used_by: [ platform.observability.slo ], sensitive: false, persist: committed, status: planned }
    - { name: threshold, kind: duration, default: 500ms, description: "x", used_by: [ platform.observability.slo ], sensitive: false, persist: committed, status: planned }
  operations.slo.error_budget:
    - { name: fast_burn, kind: number, default: ` + fastBurn + `, min: 1, description: "x", used_by: [ platform.observability.slo ], sensitive: false, persist: committed, status: planned }
    - { name: slow_burn, kind: number, default: 6, min: 1, description: "x", used_by: [ platform.observability.slo ], sensitive: false, persist: committed, status: planned }
`
}

func TestSLORefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/observability/metrics.yaml", "metrics:\n  - { name: http_requests_total }\n  - { name: http_request_duration_seconds }\n")
	writeCapFile(t, root, "contracts/platform/configs.yaml", sloConfigs("14.4"))
	valid := `slis:
  - { id: http_availability, metric: http_requests_total }
  - { id: http_latency, metric: http_request_duration_seconds }
error_budget: { policy: burn_rate }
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
	writeCapFile(t, root, "contracts/platform/configs.yaml", sloConfigs("1"))
	c = &Checker{root: root}
	c.checkSLO()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be greater") {
		t.Fatalf("bad burn ratio not reported: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend: { }\n")
	c = &Checker{root: root}
	c.checkSLO()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"requires backend.operations.slo.http_availability.objective", "requires backend.operations.slo.http_availability.window", "requires backend.operations.slo.error_budget.{fast_burn,slow_burn}"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, c.errs, "slo-refs")
}
