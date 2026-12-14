package check

import (
	"path/filepath"
	"strings"
	"testing"
)

func authSecretDoc(name string) map[string]any {
	return map[string]any{"verification": map[string]any{"code": map[string]any{"secret_env": name}}}
}

func TestAuthSecretEnv(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  runtime:
    - { name: auth_x, env: AUTH_X, kind: string, description: "x", applies_to: [ platform.security.auth_policy ], sensitive: true, persist: encrypted, status: planned }
    - { name: plain, env: PLAIN, kind: string, description: "x", applies_to: [ platform.security.auth_policy ], sensitive: false, persist: committed, status: planned }
`)
	c := &Checker{root: root}
	c.checkAuthSecretEnv("x.yaml", authSecretDoc("AUTH_X"))
	if len(c.errs) != 0 {
		t.Fatalf("valid secret env rejected: %v", c.errs)
	}
	c.errs = nil
	c.checkAuthSecretEnv("x.yaml", authSecretDoc("PLAIN"))
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be sensitive: true") {
		t.Fatalf("non-sensitive env not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkAuthSecretEnv("x.yaml", authSecretDoc("MISSING"))
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not declared in platform.configs") {
		t.Fatalf("unknown env not reported: %v", c.errs)
	}
}

func TestAuthHashFieldSensitivity(t *testing.T) {
	c := &Checker{
		root:        t.TempDir(),
		tableOwners: map[string]string{"data.tables.x": "platform.registry.modules.x"},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"h": {sensitivity: "public"}},
		},
	}
	doc := map[string]any{"password": map[string]any{"hash_field": "data.tables.x.columns.h"}}
	c.checkAuthStorage("x.yaml", doc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must have sensitivity: secret") {
		t.Fatalf("public hash field not reported: %v", c.errs)
	}
	c.errs = nil
	c.tableColumns["data.tables.x"]["h"] = columnMeta{sensitivity: "pii"}
	c.checkAuthStorage("x.yaml", doc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must have sensitivity: secret") {
		t.Fatalf("pii hash field not reported: %v", c.errs)
	}
	c.errs = nil
	c.tableColumns["data.tables.x"]["h"] = columnMeta{sensitivity: "secret"}
	c.checkAuthStorage("x.yaml", doc)
	if len(c.errs) != 0 {
		t.Fatalf("secret hash field rejected: %v", c.errs)
	}
}

func TestQualityBaseURLSource(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/index.yaml", "entries:\n  - { id: platform.environments }\n")
	body := "e2e:\n  required_scenarios: []\n  base_url_source: platform.environments\ngates: []\nmust_test: []\n"
	writeCapFile(t, root, "contracts/platform/quality/quality.yaml", body)
	c := &Checker{root: root}
	c.checkQuality()
	if len(c.errs) != 0 {
		t.Fatalf("valid base_url_source rejected: %v", c.errs)
	}
	writeCapFile(t, root, "contracts/platform/quality/quality.yaml", strings.Replace(body, "platform.environments", "platform.missing", 1))
	c = &Checker{root: root}
	c.checkQuality()
	if !strings.Contains(strings.Join(c.errs, "\n"), "e2e.base_url_source references unknown contract") {
		t.Fatalf("unknown base_url_source not reported: %v", c.errs)
	}
}

func TestMetricsDuplicateLabel(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/observability/metrics.yaml", `label_rules: { forbidden_labels: [] }
metrics:
  - { name: x, kind: counter, labels: [a, a], description: "x" }
exporter: { default: none, options: [none] }
`)
	c := &Checker{root: root}
	c.checkMetrics()
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate label a") {
		t.Fatalf("duplicate label not reported: %v", c.errs)
	}
}

func TestProjectContractRejectsUnknownField(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"contracts/_meta/_types.yaml",
		"contracts/_meta/project.yaml",
	} {
		writeCapFile(t, root, rel, string(mustRead(t, filepath.Join("..", "..", "..", "..", rel))))
	}
	project := string(mustRead(t, filepath.Join("..", "..", "..", "..", "contracts/project.yaml")))
	writeCapFile(t, root, "contracts/project.yaml", project+"\nbogus: 1\n")
	c := &Checker{root: root}
	c.checkPlatformContracts()
	if !strings.Contains(strings.Join(c.errs, "\n"), "contracts/project.yaml: unknown field \"bogus\"") {
		t.Fatalf("project unknown field not reported: %v", c.errs)
	}
}

func TestAuthPolicyHardening(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/auth_policy.yaml", `token:
  persistence: data.tables.token
  storage: hash
  issuer: web-seed
  access: { format: jwt, algorithm: HS256, audience: [admin], pii_in_token: false, claims_required: [iss, sub, aud, exp, iat, jti] }
  refresh: { format: jwt, algorithm: RS256, storage: none, audience: [admin], pii_in_token: false, claims_required: [iss, sub, aud, exp, iat, jti], rotation: false, reuse_detection: true, table: data.tables.token }
  revocation: { strategy: server }
password: { require_mixed_case: false }
verification: { }
mfa: { }
authorization: { deny_by_default: false }
`)
	c := &Checker{root: root}
	c.checkAuthPolicy()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[auth-policy-hardening]") || !strings.Contains(got, "access.algorithm and token.refresh.algorithm must match") || !strings.Contains(got, "token.storage and token.refresh.storage must match") || !strings.Contains(got, "reuse_detection requires refresh.rotation") || !strings.Contains(got, "deny_by_default must be true") {
		t.Fatalf("auth hardening not reported: %v", c.errs)
	}
}

func TestAuthPolicyProjectAudience(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/project.yaml", `apps:
  admin: { kind: api, client: platform.registry.clients.admin, generated: { spec: openapi/admin.yaml } }
`)
	writeHTTPPolicyLegacy(t, root, "clients: [admin]\n")
	writeCapFile(t, root, "contracts/platform/security/auth_policy.yaml", `token:
  persistence: data.tables.missing
  issuer: ""
  access: { format: opaque, audience: [ platform.registry.clients.ghost ], pii_in_token: true, claims_required: [] }
  refresh: { format: opaque, table: data.tables.missing, pii_in_token: true, claims_required: [] }
  revocation: { strategy: none }
password: { min_length: 12, hash_field: data.tables.missing.columns.password_hash }
verification: { table: data.tables.missing }
mfa: { required_for_roles: [] }
`)
	c := &Checker{root: root}
	c.checkAuthPolicy()
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not a project api app client") {
		t.Fatalf("unknown project client not reported: %v", c.errs)
	}
}

func TestMetricNaming(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/observability/metrics.yaml", `naming: { pattern: "x", unit_suffixes: [_total, _seconds] }
label_rules: { forbidden_labels: [] }
metrics:
  - { name: bad_counter, kind: counter, labels: [], description: "x" }
  - { name: bad_histogram, kind: histogram, labels: [], buckets: [1, 0], description: "x" }
  - { name: good_counter_total, kind: counter, labels: [], description: "x" }
  - { name: good_duration_seconds, kind: histogram, labels: [], buckets: [0.1, 1], description: "x" }
  - { name: bad_histogram_total, kind: histogram, labels: [], description: "x" }
exporter: { default: none, options: [none] }
`)
	c := &Checker{root: root}
	c.checkMetrics()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"metrics[0]: counter name must end with _total", "metrics[1]: histogram name must end with a unit suffix", "metrics[1]: buckets[1] must be positive and strictly increasing", "metrics[4]: histogram name must end with a unit suffix"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	if strings.Contains(got, "good_counter_total") || strings.Contains(got, "good_duration_seconds") {
		t.Fatalf("valid metric reported: %v", c.errs)
	}
}

func TestQualityCoverageAndMustTest(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/.keep", "")
	writeCapFile(t, root, "apps/web/admin/.keep", "")
	writeCapFile(t, root, "contracts/index.yaml", "entries: []\n")
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  operations.quality:
    - { name: coverage_api_line, kind: integer, default: 70, description: "x", used_by: [ platform.quality ], sensitive: false, persist: committed, status: active }
    - { name: coverage_web_line, kind: integer, default: 60, description: "x", used_by: [ platform.quality ], sensitive: false, persist: committed, status: active }
`)
	writeCapFile(t, root, "contracts/platform/quality/quality.yaml", `coverage:
  api: { packages: [internal/missing] }
  web: { packages: [src/missing] }
  exclude: []
must_test:
  - { id: required_missing, why: "x", where: apps/api/missing_test.go, status: required }
  - { id: planned_missing, why: "x", where: apps/api/planned_test.go, status: planned }
e2e: { tool: playwright, required_scenarios: [], base_url_source: platform.foo }
gates: []
`)
	c := &Checker{root: root}
	c.checkQuality()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"coverage.api.packages internal/missing does not exist",
		"coverage.web.packages src/missing does not exist",
		"must_test[0] where apps/api/missing_test.go does not match any file",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	if strings.Contains(got, "planned_missing") {
		t.Fatalf("planned test reported: %v", c.errs)
	}
}
