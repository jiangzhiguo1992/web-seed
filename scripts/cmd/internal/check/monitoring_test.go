package check

import (
	"strings"
	"testing"
)

func TestMonitoringMetricShape(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  runtime:
    - { name: otel_exporter, kind: string, default: none, values: [ none ], description: "x", used_by: [ platform.monitoring ], persist: public }
`)
	writeCapFile(t, root, "contracts/platform/monitoring.yaml", `naming: { pattern: "<subsystem>_<name>[_<unit>]", unit_suffixes: [_total, _seconds] }
label_rules: { forbidden_labels: [user_id] }
metrics:
  - { name: bad_counter, kind: counter, labels: [], description: "x" }
  - { name: bad_histogram, kind: histogram, labels: [], buckets: [1, 0], description: "x" }
  - { name: good_counter_total, kind: counter, labels: [], description: "x" }
  - { name: good_duration_seconds, kind: histogram, labels: [], buckets: [0.1, 1], description: "x" }
  - { name: bad_histogram_total, kind: histogram, labels: [], description: "x" }
  - { name: dup_labels, kind: counter, labels: [a, a, user_id], description: "x" }
  - { name: bogus_kind, kind: bogus, labels: [], description: "x" }
exporter: { default: ghost, options: [none], config_source: platform.configs.backend.runtime.otel_exporter }
slis: []
alerts: []
`)
	c := &Checker{root: root}
	c.checkMonitoring()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"metrics[0]: counter name must end with _total",
		"metrics[1]: histogram name must end with a unit suffix",
		"metrics[1]: buckets[1] must be positive and strictly increasing",
		"metrics[4]: histogram name must end with a unit suffix",
		"duplicate label a",
		"forbidden label user_id",
		"unknown kind bogus",
		"exporter.default ghost is not in exporter.options",
		"[metric-shape]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	if strings.Contains(got, "good_counter_total") || strings.Contains(got, "good_duration_seconds") {
		t.Fatalf("valid metric reported: %v", c.errs)
	}
}

func TestMonitoringExporterSourceAndMetricName(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  runtime:
    - { name: otel_exporter, kind: string, default: none, values: [ none ], description: "x", used_by: [ platform.monitoring ], persist: public }
`)
	body := `naming: { pattern: "<subsystem>_<name>[_<unit>]", unit_suffixes: [_total, _seconds] }
label_rules: { forbidden_labels: [] }
metrics:
  - { name: http_requests_total, kind: counter, labels: [], description: "x" }
  - { name: bad, kind: gauge, labels: [], description: "x" }
exporter: { default: none, options: [ none ], config_source: platform.configs.backend.runtime.missing }
slis: []
alerts: []
`
	writeCapFile(t, root, "contracts/platform/monitoring.yaml", body)
	c := &Checker{root: root}
	c.checkMonitoring()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"metric name bad must match naming.pattern",
		"exporter.config_source platform.configs.backend.runtime.missing is not declared in platform.configs",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, c.errs, "metric-shape")
}

func sloConfigs(fastBurn string) string {
	return `backend:
  runtime:
    - { name: otel_exporter, kind: string, default: none, values: [ none ], description: "x", used_by: [ platform.monitoring ], persist: public }
  operations.slo.http_availability:
    - { name: objective, kind: number, default: 99.9, min: 0, max: 100, description: "x", used_by: [ platform.monitoring ] , persist: public }
    - { name: window, kind: duration, default: 30d, description: "x", used_by: [ platform.monitoring ] , persist: public }
  operations.slo.http_latency:
    - { name: objective, kind: number, default: 99.0, min: 0, max: 100, description: "x", used_by: [ platform.monitoring ] , persist: public }
    - { name: window, kind: duration, default: 30d, description: "x", used_by: [ platform.monitoring ] , persist: public }
    - { name: threshold, kind: duration, default: 500ms, description: "x", used_by: [ platform.monitoring ] , persist: public }
  operations.slo.error_budget:
    - { name: fast_burn, kind: number, default: ` + fastBurn + `, min: 1, description: "x", used_by: [ platform.monitoring ] , persist: public }
    - { name: slow_burn, kind: number, default: 6, min: 1, description: "x", used_by: [ platform.monitoring ] , persist: public }
`
}

func TestMonitoringSLORefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", sloConfigs("14.4"))
	valid := `naming: { pattern: "<subsystem>_<name>[_<unit>]", unit_suffixes: [_total, _seconds] }
label_rules: { forbidden_labels: [] }
metrics:
  - { name: http_requests_total, kind: counter, labels: [], description: "x" }
  - { name: http_request_duration_seconds, kind: histogram, labels: [], buckets: [0.1, 1], description: "x" }
exporter: { default: none, options: [none], config_source: platform.configs.backend.runtime.otel_exporter }
slis:
  - { id: http_availability, metric: http_requests_total }
  - { id: http_latency, metric: http_request_duration_seconds }
error_budget: { policy: burn_rate }
alerts: [ { name: high_error_rate, severity: page, condition: "x", runbook: "x" } ]
`
	writeCapFile(t, root, "contracts/platform/monitoring.yaml", valid)
	c := &Checker{root: root}
	c.checkMonitoring()
	if len(c.errs) != 0 {
		t.Fatalf("valid monitoring rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/monitoring.yaml", strings.Replace(valid, "http_requests_total", "missing_metric", 1))
	c = &Checker{root: root}
	c.checkMonitoring()
	if !strings.Contains(strings.Join(c.errs, "\n"), "not in platform.monitoring metrics") {
		t.Fatalf("unknown metric not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "slo-refs")
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/configs.yaml", sloConfigs("1"))
	c = &Checker{root: root}
	c.checkMonitoring()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be greater") {
		t.Fatalf("bad burn ratio not reported: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend: { }\n")
	c = &Checker{root: root}
	c.checkMonitoring()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"requires backend.operations.slo.http_availability.objective", "requires backend.operations.slo.http_availability.window", "requires backend.operations.slo.error_budget.{fast_burn,slow_burn}"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, c.errs, "slo-refs")
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/configs.yaml", sloConfigs("14.4"))
	writeCapFile(t, root, "contracts/platform/monitoring.yaml", strings.Replace(valid, "alerts: [ { name: high_error_rate, severity: page, condition: \"x\", runbook: \"x\" } ]", "alerts:\n  - { name: dup, severity: page, condition: \"x\", runbook: \"x\" }\n  - { name: dup, severity: warn, condition: \"y\", runbook: \"y\" }", 1))
	c = &Checker{root: root}
	c.checkMonitoring()
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate dup") {
		t.Fatalf("duplicate alert not reported: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/configs.yaml", strings.Replace(sloConfigs("14.4"), "name: fast_burn, kind: number, default: 14.4,", "name: fast_burn, kind: number,", 1))
	c = &Checker{root: root}
	c.checkMonitoring()
	if !strings.Contains(strings.Join(c.errs, "\n"), "fast_burn must declare a numeric default") {
		t.Fatalf("missing SLO default not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "slo-refs")
}
