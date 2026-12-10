package check

import (
	"strings"
	"testing"
)

func TestPageOwnerClientRegistered(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", `clients:
  admin: { status: preview }
`)
	c := &Checker{root: root}
	c.checkPageClients("x.yaml", &pageInfo{OwnerClient: "platform.registry.clients.ghost"})
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be a registered platform client") {
		t.Fatalf("unregistered page owner not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkPageClients("x.yaml", &pageInfo{OwnerClient: "platform.registry.clients.admin"})
	if len(c.errs) != 0 {
		t.Fatalf("registered page owner reported: %v", c.errs)
	}
}

func TestFeatureRoutesOwnerClientMismatch(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/pages/account_list.yaml", `id: feature.pages.account_list
summary: "x"
owner_client: platform.registry.clients.admin
schema_version: 1
stability: draft
do_not: []
info:
  name: account_list
  summary: "x"
  params: {}
  returns: {}
  routes: {entry: [], exit: [], nav: [], overlay: []}
  topics: []
  inits: []
`)
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.account_list
redirects: []
web-other:
  - {title: "x", id: account_list, path: /account, page: feature.pages.account_list}
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", `clients:
  admin: { status: preview }
  web-other: { status: preview }
`)
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	if !strings.Contains(strings.Join(c.errs, "\n"), "owner_client platform.registry.clients.admin must equal route client web-other") {
		t.Fatalf("owner mismatch not reported: %v", c.errs)
	}
}

func TestFeatureRoutes(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/pages/account_list.yaml", `id: feature.pages.account_list
summary: "x"
schema_version: 1
stability: draft
do_not: []
owner_client: platform.registry.clients.admin
info:
  name: account_list
  summary: "x"
  params: {}
  returns: {}
  routes: {entry: [], exit: [], nav: [], overlay: []}
  topics: []
  inits: []
`)
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.missing
redirects:
  - { from: /, to: /account }
admin:
  - {title: "账号列表", id: account_list, path: /account, page: feature.pages.account_list}
  - {title: "x", id: missing, path: /missing, page: feature.pages.missing}
  - {title: "x", id: shape_a, path: /account/:id, page: feature.pages.account_list}
  - {title: "x", id: shape_b, path: /account/:name, page: feature.pages.account_list}
  - {title: "x", id: repeated, path: /repeated/:id/:id, page: feature.pages.account_list}
web-other:
  - {title: "x", id: orphan, path: /orphan, page: feature.pages.missing}
`)
	writeCapFile(t, root, "contracts/project.yaml", `apps:
  admin-web: { kind: web, routes: feature.routes }
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", `clients:
  admin: { status: preview }
  web-other: { status: planning }
`)
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown page feature.pages.missing",
		"unknown not_found page feature.pages.missing",
		"route pattern /account/:name collides with /account/:id",
		"route path /repeated/:id/:id repeats parameter id",
		"[route-structure]", "[route-redirect]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestFeatureRoutesRequiresWebClient(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
redirects: []
not_found: feature.pages.missing
admin:
  - {id: account, path: /account, page: feature.pages.account}
`)
	writeCapFile(t, root, "contracts/project.yaml", "apps: {}\n")
	copyMeta(t, root, "feature.routes")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	if !strings.Contains(strings.Join(c.errs, "\n"), "platform.registry.clients must declare a client") {
		t.Fatalf("missing web client not reported: %v", c.errs)
	}
}

func TestRouteRedirectTargetsAndCycles(t *testing.T) {
	c := &Checker{}
	c.checkRouteRedirects("routes.yaml", []any{
		map[string]any{"from": "/account", "to": "/account"},
		map[string]any{"from": "/missing", "to": "/nope"},
		map[string]any{"from": "/a", "to": "/b"},
		map[string]any{"from": "/b", "to": "/a"},
		map[string]any{"from": "/account/42", "to": "/account"},
	}, map[string]bool{"/account": true, "/account/:id": true})
	joined := strings.Join(c.errs, "\n")
	for _, want := range []string{"conflicts with a route path", "target /nope is not a route path", "contains a cycle"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}
}

func TestPageActionEffects(t *testing.T) {
	c := &Checker{pages: map[string]*pageInfo{}}
	doc := map[string]any{
		"info": map[string]any{"name": "x", "summary": "x"},
		"actions": map[string]any{
			"go": map[string]any{
				"steps": []any{
					map[string]any{"id": "nav", "kind": "views", "summary": "nav", "views": map[string]any{"kind": "navigate", "target": "feature.routes.admin.missing"}, "goto": "$end"},
					map[string]any{"id": "open", "kind": "views", "summary": "open", "views": map[string]any{"kind": "open_page", "target": "feature.pages.missing"}, "goto": "$end"},
					map[string]any{"id": "refresh", "kind": "views", "summary": "refresh", "views": map[string]any{"kind": "refresh", "target": "missing"}, "goto": "$end"},
					map[string]any{"id": "close", "kind": "views", "summary": "close", "views": map[string]any{"kind": "close_self"}, "goto": "$end"},
				},
			},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	pi.IsRoute = true
	c.pages = map[string]*pageInfo{"feature.pages.x": pi}
	c.checkPageActionSteps("x.yaml", pi)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"unknown route", "unknown page", "must be a widget path from feature.pages"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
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
	writeCapFile(t, root, "contracts/platform/quality/quality.yaml", `schema_version: 1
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

	writeCapFile(t, root, "contracts/platform/quality/quality.yaml", `schema_version: 1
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

func TestVersioningRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/project.yaml", `apps:
  admin: { kind: api, api_version: v1, client: admin, timeout_ms: 5000, includes: [] }
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/headers.yaml", `response: [ { name: Deprecation, source: server, cors: true, description: "x" } ]
`)
	writeCapFile(t, root, "Makefile", "present:\n\ttrue\n")
	writeCapFile(t, root, "contracts/platform/protocol/http/versioning.yaml", `schema_version: 1
id: platform.http.versioning
summary: "x"
stability: draft
do_not: []
api: { scheme: url_major, current: v9, supported: [ v1 ] }
compatibility: {}
deprecation: { headers: [ { name: Sunset, format: HTTP-date, example: "Wed, 11 Mar 2027 00:00:00 GMT" } ] }
detection: { command: "make missing" }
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
	writeCapFile(t, root, "contracts/platform/registry.yaml", `modules:
  account:
    summary: "x"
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
	writeCapFile(t, root, "contracts/platform/registry.yaml", `clients:
  admin: { }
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
	for _, want := range []string{"[auth-policy-jwt]", "[auth-policy-audience]", "[auth-policy-storage]", "[auth-policy-mfa]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestConfigEnvValid(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/env.json", `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": ["APP_ENV", "HTTP_ADDR"],
  "properties": {
    "APP_ENV": { "type": "string", "enum": ["dev"], "x-status": "active" },
    "HTTP_ADDR": { "type": "string", "x-status": "active" },
    "LOG_LEVEL": { "type": "string", "enum": ["info"], "x-status": "planned" }
  }
}`)
	writeCapFile(t, root, "contracts/platform/runtime/environments.yaml", `environments: [ { name: dev } ]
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
	writeCapFile(t, root, "contracts/platform/runtime/env.json", `{
  "type": "object",
  "properties": { "APP_ENV": { "type": "string", "enum": ["ghost"] } }
}`)
	writeCapFile(t, root, "contracts/platform/runtime/environments.yaml", `environments: [ { name: dev } ]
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
			"feature.pages.dialog": {ID: "feature.pages.dialog"},
		},
	}
	c.checkOpenPageClosure()
	if !strings.Contains(strings.Join(c.errs, "\n"), "non-route page must be opened by an open_page step") {
		t.Fatalf("orphan dialog page not reported: %v", c.errs)
	}
	c.errs = nil
	c.pages["feature.pages.host"] = &pageInfo{
		ID:      "feature.pages.host",
		IsRoute: true,
		Actions: map[string]pageActionInfo{
			"open": {Steps: []pageStepInfo{{Kind: "views", Views: pageStepView{Kind: "open_page", Target: "feature.pages.dialog"}}}},
		},
	}
	c.checkOpenPageClosure()
	if len(c.errs) != 0 {
		t.Fatalf("opened dialog page reported: %v", c.errs)
	}
}

func TestOpenPageDialogEffects(t *testing.T) {
	c := &Checker{
		pages: map[string]*pageInfo{
			"feature.pages.dialog": {ID: "feature.pages.dialog"},
		},
	}
	host := map[string]any{
		"info": map[string]any{"name": "host", "summary": "host"},
		"actions": map[string]any{
			"open": map[string]any{"steps": []any{
				map[string]any{"id": "open", "kind": "views", "summary": "open", "views": map[string]any{"kind": "open_page", "target": "feature.pages.dialog"}, "goto": "$end"},
			}},
		},
	}
	c.checkPageActionSteps("host.yaml", buildPageInfo("feature.pages.host", host))
	if len(c.errs) != 0 {
		t.Fatalf("valid open_page reported: %v", c.errs)
	}

	dialog := map[string]any{
		"info": map[string]any{"name": "dialog", "summary": "dialog"},
		"actions": map[string]any{
			"cancel": map[string]any{"steps": []any{map[string]any{"id": "close", "kind": "views", "summary": "close", "views": map[string]any{"kind": "close_self"}, "goto": "$end"}}},
		},
	}
	c.errs = nil
	pi := buildPageInfo("feature.pages.dialog", dialog)
	c.checkPageActionSteps("dialog.yaml", pi)
	if len(c.errs) != 0 {
		t.Fatalf("valid close_self reported: %v", c.errs)
	}
}
