package check

import (
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pagedef"
)

func TestFeatureRoutes(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/pages/account_list.yaml", `id: feature.pages.account_list
summary: "x"
schema_version: 1
stability: draft
do_not: []
page: account_list
route: null
`)
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: []
app: web/admin
layout: { default: default, auth: blank }
routes:
  - id: feature.routes.routes.account_list
    path: /account
    name: account-list
    page: feature.pages.account_list
    layout: default
    permission: platform.security.permissions.missing
    menu: null
    meta: { public: true }
redirects:
  - { from: /, to: /account }
not_found: { page: feature.pages.missing, layout: default }
`)
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/platform/security/permissions.yaml", `id: platform.security.permissions
summary: "x"
schema_version: 1
stability: draft
do_not: []
permissions: []
`)
	writeCapFile(t, root, "contracts/index.yaml", `entries:
  - { id: feature.routes, consumers: [ web/other ] }
`)
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"unknown permission", "public route must not declare permission", "app web/admin is not in contracts/index.yaml", "unknown not_found page", "[route-structure]", "[route-redirect]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestPageActionEffects(t *testing.T) {
	c := &Checker{
		pages: map[string]*pageInfo{},
		pageDoc: &pagedef.Doc{Presentations: map[string]pagedef.Presentation{
			"route":  {Container: "page", Route: "required"},
			"dialog": {Container: "page", Route: "forbidden"},
		}},
	}
	doc := map[string]any{
		"presentation": "route",
		"actions": map[string]any{
			"go": map[string]any{
				"effects": []any{
					map[string]any{"effect": "navigate", "route": "feature.routes.routes.missing"},
					map[string]any{"effect": "open_page", "page": "feature.pages.missing"},
					map[string]any{"effect": "refresh", "sources": []any{"missing"}},
					map[string]any{"effect": "close_page"},
				},
			},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	c.checkPageActionEffects("x.yaml", doc, pi, map[string]bool{"feature.routes.routes.account_list": true}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "[page-action-effects]") != 4 {
		t.Fatalf("page action effect errors = %v", c.errs)
	}
}

func TestPageParams(t *testing.T) {
	c := &Checker{pageParamTypes: map[string]map[string]string{
		"cap.services.x.services.get": {"id": "_types.basics.integer"},
	}}
	c.checkPageParams("x.yaml", "cap.services.x.services.get", map[string]any{
		"params": map[string]any{
			"bad": map[string]any{"type": "_types.basics.string"},
			"id":  map[string]any{"type": "_types.basics.string"},
		},
	})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"is not a parameter", "type _types.basics.string does not match", "[page-params]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestPageParamEnumShape(t *testing.T) {
	c := &Checker{pageParamTypes: map[string]map[string]string{
		"cap.services.x.services.get": {"id": "_types.basics.integer", "status": "_types.basics.string"},
	}}
	c.checkPageParams("x.yaml", "cap.services.x.services.get", map[string]any{
		"params": map[string]any{
			"id":     map[string]any{"enum": 1},
			"status": map[string]any{"enum": []any{}},
		},
	})
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "[page-params]") != 2 {
		t.Fatalf("enum shape not reported: %v", c.errs)
	}
}

func TestServicePageSchema(t *testing.T) {
	c := &Checker{}
	c.checkPageSchemas(map[string]any{
		"BadPage": map[string]any{"properties": []any{}},
	}, "x.yaml")
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-page-schema]") {
		t.Fatalf("page schema not reported: %v", c.errs)
	}
}

func TestEnvironmentShape(t *testing.T) {
	c := &Checker{}
	c.checkEnvironmentShape("x.yaml", map[string]any{
		"environments": []any{
			map[string]any{"name": "dev"},
			map[string]any{"name": "prod"},
		},
		"differences": []any{map[string]any{
			"key":          "debug",
			"environments": []any{"ghost"},
		}},
		"secrets_source": map[string]any{"staging": "x"},
	})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown environment ghost",
		"secrets_source.staging is not a declared environment",
		"missing environment dev",
		"missing environment prod",
		"[environment-shape]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestQualityRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/quality.yaml", `schema_version: 1
id: platform.quality
summary: "x"
stability: draft
do_not: []
coverage: {}
must_test:
  - { id: x }
  - { id: x }
e2e:
  required_scenarios: [scenario.protocols.http.x.scenarios.missing]
forbidden: [x]
gates:
  - { name: x, command: "make missing-target", blocking: true }
`)
	writeCapFile(t, root, "Makefile", "present:\n\ttrue\n")
	c := &Checker{root: root}
	c.checkQuality()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"unknown scenario.protocols.http.x.scenarios.missing", "missing-target", "duplicate id", "[quality-refs]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	writeCapFile(t, root, "contracts/platform/quality.yaml", `schema_version: 1
id: platform.quality
summary: "x"
stability: draft
do_not: []
coverage: {}
must_test: [ { id: x } ]
e2e: { required_scenarios: [scenario.protocols.http.x.scenarios.missing] }
forbidden: [x]
gates:
  - { name: x, command: "make present", blocking: false }
`)
	c.errs = nil
	c.checkQuality()
	if !strings.Contains(strings.Join(c.errs, "\n"), "at least one blocking gate") {
		t.Fatalf("missing blocking gate not reported: %v", c.errs)
	}
}

func TestAnalyticsRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `schema_version: 1
id: platform.analytics.events
summary: "x"
stability: draft
do_not: []
naming: { pattern: '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$', property_case: snake_case, id_policy: x }
common_properties: []
events:
  - id: BadName
    description: "x"
    trigger: api_success
    ref: cap.protocols.http.x.missing
    properties:
      - { name: email, type: _types.basics.string, pii: false }
forbidden_properties: [email]
provider: { default: ghost, options: [noop] }
`)
	c := &Checker{root: root}
	c.checkAnalytics()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"does not match naming.pattern", "not an HTTP operation", "forbidden", "provider.default ghost", "[analytics-refs]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestVersioningRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/project.yaml", `apps:
  admin: { kind: api, api_version: v1, audience: admin, timeout_ms: 5000, includes: [] }
`)
	writeCapFile(t, root, "contracts/platform/http_conventions.yaml", `headers: { response: [ { name: Deprecation } ] }
`)
	writeCapFile(t, root, "Makefile", "present:\n\ttrue\n")
	writeCapFile(t, root, "contracts/platform/versioning.yaml", `schema_version: 1
id: platform.versioning
summary: "x"
stability: draft
do_not: []
api: { current: v9 }
type: {}
compatibility: {}
deprecation: { headers: [ { name: Sunset } ] }
detection: { command: "make missing" }
client_requirements: [x]
`)
	c := &Checker{root: root}
	c.checkVersioning()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"api.current v9", "target missing", "header Sunset", "[versioning-refs]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestObservabilityRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/observability/log_fields.yaml", `fields:
  - { name: x, required_for: [bogus] }
  - { name: x }
level_field: ghost
`)
	writeCapFile(t, root, "contracts/platform/observability/metrics.yaml", `label_rules: { forbidden_labels: [user_id] }
metrics:
  - { name: x, kind: gauge, labels: [user_id] }
  - { name: x, kind: bogus }
exporter: { default: ghost, options: [none] }
`)
	c := &Checker{root: root}
	c.checkLogFields()
	c.checkMetrics()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[log-field-refs]", "[metric-shape]", "level_field ghost", "exporter.default ghost"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArchitectureRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/modules.yaml", `modules: [ { name: account, summary: "x" } ]
`)
	writeCapFile(t, root, "contracts/platform/architecture/go_arch.yaml", `layers:
  - { name: modules, in: internal/modules/** }
rules:
  modules: { may_depend_on: [missing] }
module_dependencies: { ghost: [missing] }
forbidden_imports:
  - { path: x, in: [missing] }
`)
	c := &Checker{root: root}
	c.checkArchitecture()
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "[architecture-refs]") < 3 {
		t.Fatalf("architecture refs not reported: %v", c.errs)
	}
}

func TestAuthPolicyRefs(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/features/pages/login.yaml", `id: feature.pages.login
summary: "x"
schema_version: 1
stability: draft
do_not: []
page: login
route: null
fields:
  - { name: password, widget: string, minLength: 6 }
`)
	writeCapFile(t, root, "contracts/platform/http_conventions.yaml", `audiences: [admin]
`)
	writeCapFile(t, root, "contracts/platform/security/auth_policy.yaml", `token:
  persistence: data.tables.missing
  issuer: ""
  access: { format: opaque, audience: [ghost], pii_in_token: true, claims_required: [] }
  refresh: { format: opaque, table: data.tables.missing, pii_in_token: true, claims_required: [] }
  revocation: { strategy: server, note: "x" }
password: { min_length: 12, hash_field: data.tables.missing.columns.password_hash }
verification: { table: data.tables.missing }
mfa: { required_for_roles: [ghost] }
`)
	c := &Checker{root: root}
	c.checkAuthPolicy()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[auth-policy-jwt]", "[auth-policy-audience]", "[auth-policy-password]", "[auth-policy-storage]", "[auth-policy-mfa]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestConfigEnvValid(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/config/env.json", `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": ["APP_ENV", "HTTP_ADDR"],
  "properties": {
    "APP_ENV": { "type": "string", "enum": ["dev"] },
    "HTTP_ADDR": { "type": "string" },
    "LOG_LEVEL": { "type": "string", "enum": ["info"] }
  }
}`)
	writeCapFile(t, root, "contracts/platform/environments.yaml", `environments: [ { name: dev } ]
`)
	writeCapFile(t, root, "contracts/platform/observability/log_fields.yaml", `required: [ { name: level, enum: [info] } ]
`)
	c := &Checker{root: root}
	c.checkConfigEnv()
	if len(c.errs) != 0 {
		t.Fatalf("valid config env reported: %v", c.errs)
	}
}

func TestWebDepsValid(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/web_deps.json", `{
  "$comment": "x",
  "id": "platform.architecture.web_deps",
  "summary": "x",
  "stability": "draft",
  "enforcement": "generated+tested",
  "consumers": ["tools"],
  "generates": [".dependency-cruiser.js"],
  "do_not": [],
  "layers": [ { "name": "app", "in": "src/app/**" }, { "name": "shared", "in": "src/shared/**" } ],
  "rules": [ { "from": "app", "mayDependOn": ["shared"] } ],
  "forbiddenModules": [ { "name": "no-fetch", "from": { "path": "src/**" }, "to": { "path": "**/fetch" } } ]
}`)
	c := &Checker{root: root}
	c.checkWebDeps()
	if len(c.errs) != 0 {
		t.Fatalf("valid web deps reported: %v", c.errs)
	}
}

func TestConfigEnvInvalid(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/config/env.json", `{
  "type": "object",
  "properties": { "APP_ENV": { "type": "string", "enum": ["ghost"] } }
}`)
	writeCapFile(t, root, "contracts/platform/environments.yaml", `environments: [ { name: dev } ]
`)
	c := &Checker{root: root}
	c.checkConfigEnv()
	if !strings.Contains(strings.Join(c.errs, "\n"), "APP_ENV enum ghost") {
		t.Fatalf("invalid config env not reported: %v", c.errs)
	}
}

func TestWebDepsInvalid(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/web_deps.json", `{
  "$comment": "x",
  "id": "platform.architecture.web_deps",
  "summary": "x",
  "stability": "draft",
  "enforcement": "tested",
  "consumers": ["tools"],
  "generates": ["x"],
  "do_not": [],
  "layers": [ { "name": "app", "in": "src/app/**" } ],
  "rules": [ { "from": "app", "mayDependOn": ["missing"], "forbid": ["missing"] } ],
  "forbiddenModules": [
    { "name": "x", "from": { "path": "src/**" }, "to": { "path": "src/x/**" } },
    { "name": "x", "from": { "path": "src/**" }, "to": { "path": "src/y/**" } }
  ]
}`)
	c := &Checker{root: root}
	c.checkWebDeps()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "mayDependOn missing") || !strings.Contains(got, "duplicate x") {
		t.Fatalf("invalid web deps not reported: %v", c.errs)
	}
}

func TestAnalyticsExtra(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `schema_version: 1
id: platform.analytics.events
summary: "x"
stability: draft
do_not: []
naming: { pattern: '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$', property_case: snake_case, id_policy: x }
common_properties:
  - { name: email, type: _types.basics.string, pii: false }
  - { name: email, type: _types.basics.string, pii: false }
events:
  - { id: page.x_viewed, description: "x", trigger: mount, properties: [] }
  - { id: auth.login_succeeded, description: "x", trigger: api_success, properties: [ { name: x, type: _types.basics.string, pii: false }, { name: x, type: _types.basics.string, pii: false } ] }
forbidden_properties: [email]
provider: { default: noop, options: [noop] }
`)
	c := &Checker{root: root}
	c.checkAnalytics()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"common property email is forbidden", "requires page", "requires ref", "duplicate common property", "duplicate property x"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestAnalyticsTypes(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/_meta/_types.yaml", `basics:
  string: { description: "x" }
  integer: { description: "x" }
`)
	writeCapFile(t, root, "contracts/data/types.yaml", `id: _types
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
customs:
  account_number: { type: _types.basics.string, description: "x" }
`)
	writeCapFile(t, root, "contracts/data/enums/account.yaml", `id: data.enums.account
enums:
  - id: account_status
    values: [ { value: active, code: 1 } ]
`)
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `schema_version: 1
id: platform.analytics.events
summary: "x"
stability: draft
do_not: []
naming: { pattern: '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$', property_case: snake_case, id_policy: x }
common_properties: []
events:
  - id: auth.login_clicked
    description: "x"
    trigger: click
    properties:
      - { name: a, type: _types.basics.string, pii: false }
      - { name: b, type: _types.customs.account_number, pii: false }
      - { name: c, type: data.enums.account.enums.account_status, pii: false }
      - { name: d, type: _types.basics.ghost, pii: false }
      - { name: e, type: _types.customs.ghost, pii: false }
forbidden_properties: []
provider: { default: noop, options: [noop] }
`)
	c := &Checker{root: root}
	c.checkAnalytics()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"_types.basics.ghost", "_types.customs.ghost"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Count(got, "[analytics-types]") != 2 {
		t.Fatalf("analytics type errors = %v", c.errs)
	}
}

func TestAnalyticsAnyJSON(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/_meta/_types.yaml", `basics:
  string: { description: "x" }
  any: { description: "x" }
  json: { description: "x" }
`)
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `schema_version: 1
id: platform.analytics.events
summary: "x"
stability: draft
do_not: []
naming: { pattern: '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$', property_case: snake_case, id_policy: x }
common_properties: []
events:
  - id: auth.login_clicked
    description: "x"
    trigger: click
    properties:
      - { name: a, type: _types.basics.any, pii: false }
      - { name: b, type: _types.basics.json, pii: false }
forbidden_properties: []
provider: { default: noop, options: [noop] }
`)
	c := &Checker{root: root}
	c.checkAnalytics()
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "[analytics-types]") != 2 {
		t.Fatalf("any/json not rejected: %v", c.errs)
	}
}

func TestAnalyticsPII(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/_meta/_types.yaml", `basics:
  string: { description: "x" }
`)
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `schema_version: 1
id: platform.analytics.events
summary: "x"
stability: draft
do_not: []
naming: { pattern: '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$', property_case: snake_case, id_policy: x }
common_properties:
  - { name: email, type: _types.basics.string, pii: true }
events:
  - id: auth.login_clicked
    description: "x"
    trigger: click
    properties:
      - { name: email, type: _types.basics.string, pii: false }
forbidden_properties: [email, "Email Address"]
provider: { default: noop, options: [noop] }
`)
	c := &Checker{root: root}
	c.checkAnalytics()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"cannot be pii: true", "pii false conflicts", "must be snake_case"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "[analytics-pii]") {
		t.Fatalf("missing analytics-pii rule: %v", c.errs)
	}
}

func TestLogFieldsNeverLog(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/observability/log_fields.yaml", `fields:
  - { name: password, type: _types.basics.string, pii: false }
never_log: [password, "*_hash", "Email Address"]
`)
	writeCapFile(t, root, "contracts/data/tables/x.yaml", `id: data.tables.x
columns:
  - { id: request_ip, sensitivity: pii }
  - { id: password_hash, sensitivity: secret }
`)
	c := &Checker{root: root}
	c.checkLogFields()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"request_ip", "not covered", "must be snake_case", "pii=false but is covered by never_log"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestAnalyticsNeverLog(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/_meta/_types.yaml", `basics:
  string: { description: "x" }
`)
	writeCapFile(t, root, "contracts/platform/observability/log_fields.yaml", `never_log: [secret_code]
`)
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `schema_version: 1
id: platform.analytics.events
summary: "x"
stability: draft
do_not: []
naming: { pattern: '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$', property_case: snake_case, id_policy: x }
common_properties:
  - { name: secret_code, type: _types.basics.string, pii: true }
events:
  - id: auth.login_clicked
    description: "x"
    trigger: click
    properties:
      - { name: other_pii, type: _types.basics.string, pii: true }
      - { name: secret_code, type: _types.basics.string, pii: false }
forbidden_properties: []
provider: { default: noop, options: [noop] }
`)
	c := &Checker{root: root}
	c.checkAnalytics()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"other_pii must be listed", "secret_code is in log_fields.never_log"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestNeverLogPatterns(t *testing.T) {
	patterns := []string{"*_body", "*_hash", "*_token", "*_password", "*_email", "*_phone", "email"}
	cases := map[string]bool{
		"has_body":       true,
		"body_count":     false,
		"password_hash":  true,
		"access_token":   true,
		"token_type":     false,
		"old_password":   true,
		"contact_email":  true,
		"email_verified": false,
		"primary_phone":  true,
		"phone_code":     false,
	}
	for name, want := range cases {
		if got := matchesNeverLog(name, patterns); got != want {
			t.Fatalf("matchesNeverLog(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestWebDepsUnknownField(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/web_deps.json", `{
  "$comment": "x",
  "id": "platform.architecture.web_deps",
  "summary": "x",
  "stability": "draft",
  "enforcement": "tested",
  "consumers": ["tools"],
  "generates": ["x"],
  "do_not": [],
  "layers": [ { "name": "app", "in": "src/app/**", "bogus": 1 } ],
  "rules": [ { "from": "app", "mayDependOn": [], "bogus": 1 } ],
  "forbiddenModules": [ { "name": "x", "from": { "path": "src/**", "bogus": 1 }, "to": { "path": "src/x/**" }, "bogus": 1 } ],
  "bogus": 1
}`)
	c := &Checker{root: root}
	c.checkWebDeps()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`web_deps has unknown field "bogus"`,
		`layers[0] has unknown field "bogus"`,
		`rules[0] has unknown field "bogus"`,
		`forbiddenModules[0] has unknown field "bogus"`,
		`forbiddenModules[0].from has unknown field "bogus"`,
		"[schema.unknown-field]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestWebDepsRequiredAndTypes(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/web_deps.json", `{
  "stability": "ghost",
  "enforcement": "nope",
  "layers": [],
  "rules": [ { "from": "" } ],
  "generates": [],
  "forbiddenModules": [
    { "name": "x" },
    { "name": "y", "from": {}, "to": { "path": "" } }
  ]
}`)
	c := &Checker{root: root}
	c.checkWebDeps()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`web_deps missing required field "id"`,
		`web_deps missing required field "summary"`,
		`web_deps missing required field "consumers"`,
		`web_deps missing required field "do_not"`,
		"web_deps.stability must be one of",
		"web_deps.enforcement must be one of",
		"web_deps.layers must not be empty",
		`rules[0].from must be a non-empty string`,
		"web_deps.generates must not be empty",
		`forbiddenModules[0] missing required field "from"`,
		`forbiddenModules[0] missing required field "to"`,
		"forbiddenModules[1].from requires path or pathNot",
		"forbiddenModules[1].to.path must be a non-empty string",
		"forbiddenModules[1].to requires path or pathNot",
		"[schema.required]",
		"[schema.type]",
		"[schema.enum]",
		"[schema.range]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestWebDepsNullAndEmpty(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/architecture/web_deps.json", `{
  "id": "platform.architecture.web_deps",
  "summary": "x",
  "stability": "draft",
  "enforcement": "tested",
  "consumers": ["tools"],
  "generates": ["x"],
  "do_not": [],
  "layers": null,
  "rules": [ { "from": "app", "mayDependOn": null } ],
  "forbiddenModules": [
    { "name": "x", "from": null, "to": { "path": null, "pathNot": "" } }
  ]
}`)
	c := &Checker{root: root}
	c.checkWebDeps()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"web_deps.layers must be a list",
		"rules[0].mayDependOn must be a list",
		"forbiddenModules[0].from must be an object",
		"forbiddenModules[0].to.path must be a non-empty string",
		"forbiddenModules[0].to.pathNot must be a non-empty string",
		"forbiddenModules[0].to requires path or pathNot",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	writeCapFile(t, root, "contracts/platform/architecture/web_deps.json", `{
  "id": "platform.architecture.web_deps",
  "summary": "x",
  "stability": "draft",
  "enforcement": "tested",
  "consumers": ["tools"],
  "generates": ["x"],
  "do_not": [],
  "layers": [ { "name": "app", "in": "src/app/**" } ],
  "rules": [],
  "forbiddenModules": null
}`)
	c.errs = nil
	c.checkWebDeps()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "web_deps.forbiddenModules must be a list") {
		t.Fatalf("null forbiddenModules not reported: %s", got)
	}
}

func TestOpenPageClosure(t *testing.T) {
	c := &Checker{
		pages: map[string]*pageInfo{
			"feature.pages.dialog": {ID: "feature.pages.dialog", Presentation: "dialog"},
		},
		pageDoc: &pagedef.Doc{Presentations: map[string]pagedef.Presentation{
			"route":  {Container: "page", Route: "required"},
			"dialog": {Container: "page", Route: "forbidden"},
		}},
	}
	c.checkOpenPageClosure(map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "non-route page must be opened by an open_page effect") {
		t.Fatalf("orphan dialog page not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkOpenPageClosure(map[string]bool{"feature.pages.dialog": true})
	if len(c.errs) != 0 {
		t.Fatalf("opened dialog page reported: %v", c.errs)
	}
}

func TestOpenPageDialogEffects(t *testing.T) {
	c := &Checker{
		pages: map[string]*pageInfo{
			"feature.pages.dialog": {ID: "feature.pages.dialog", Presentation: "dialog"},
		},
		pageDoc: &pagedef.Doc{Presentations: map[string]pagedef.Presentation{
			"route":  {Container: "page", Route: "required"},
			"dialog": {Container: "dialog", Route: "forbidden"},
		}},
	}
	host := map[string]any{
		"presentation": "route",
		"sources": map[string]any{
			"detail": map[string]any{"capability": "cap.services.x.services.get"},
		},
		"actions": map[string]any{
			"open": map[string]any{"effects": []any{
				map[string]any{"effect": "open_page", "page": "feature.pages.dialog", "refresh_on_close": []any{"detail"}},
			}},
		},
	}
	opened := map[string]bool{}
	c.checkPageActionEffects("host.yaml", host, buildPageInfo("feature.pages.host", host), nil, opened)
	if !opened["feature.pages.dialog"] {
		t.Fatalf("open_page target not recorded: %v", c.errs)
	}
	if len(c.errs) != 0 {
		t.Fatalf("valid open_page reported: %v", c.errs)
	}

	dialog := map[string]any{
		"presentation": "dialog",
		"actions": map[string]any{
			"cancel": map[string]any{"effects": []any{map[string]any{"effect": "close_page"}}},
		},
	}
	c.errs = nil
	c.checkPageActionEffects("dialog.yaml", dialog, buildPageInfo("feature.pages.dialog", dialog), nil, map[string]bool{})
	if len(c.errs) != 0 {
		t.Fatalf("valid close_page reported: %v", c.errs)
	}
}

func TestPageParamsBidirectional(t *testing.T) {
	c := &Checker{pageParamTypes: map[string]map[string]string{
		"cap.services.x.services.get": {"id": "_types.basics.integer", "name": "_types.basics.string"},
	}}
	c.checkPageParams("x.yaml", "cap.services.x.services.get", map[string]any{
		"params": map[string]any{
			"id":   map[string]any{"type": "_types.basics.string"},
			"name": map[string]any{"type": "_types.basics.integer"},
		},
	})
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "[page-params]") != 2 {
		t.Fatalf("page params must reject both directions: %v", c.errs)
	}
}
