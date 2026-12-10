package check

import (
	"path/filepath"
	"strings"
	"testing"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/spectest"
)

func TestHTTPTimeoutBudgetOrdering(t *testing.T) {
	c := &Checker{}
	policy := openapispec.HTTPPolicy{}
	policy.Middleware.Timeouts = map[string]string{
		"server_read_header": "10s",
		"server_read":        "5s",
		"server_write":       "4s",
		"server_idle":        "60s",
		"handler":            "4s",
		"external_call":      "6s",
	}
	c.checkHTTPTimeouts("h.yaml", policy)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"server_read_header must be < server_read",
		"server_read must be <= server_write",
		"handler must be < server_write",
		"external_call must be <= handler",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	mustContainRule(t, c.errs, "http-timeouts")
}

func TestHTTPLimitBudgetOrdering(t *testing.T) {
	c := &Checker{}
	policy := openapispec.HTTPPolicy{}
	policy.Middleware.Limits = map[string]int{
		"max_body_bytes":   10,
		"max_upload_bytes": 5,
		"max_header_bytes": 0,
	}
	c.checkHTTPLimits("h.yaml", policy)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"max_header_bytes must be positive", "max_body_bytes must be <= max_upload_bytes"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	mustContainRule(t, c.errs, "http-limits")
}

func TestHTTPHeaderNameSet(t *testing.T) {
	set := headerNameSet([]openapispec.HeaderDef{{Name: "Authorization"}, {Name: "Content-Type"}})
	if !set["authorization"] || !set["content-type"] || set["accept"] {
		t.Fatalf("unexpected header set %v", set)
	}
	if !containsFold([]string{"Retry-After"}, "retry-after") {
		t.Fatal("containsFold must be case-insensitive")
	}
}

func TestHTTPPaginationRule(t *testing.T) {
	c := &Checker{}
	op := map[string]any{
		"parameters": []any{
			map[string]any{"name": "offset", "in": "query", "schema": map[string]any{"type": "integer"}},
		},
		"responses": map[string]any{},
	}
	c.checkHTTPPagination("x.yaml", "get", "/x", op, serviceMeta{}, map[string]any{})
	mustContainRule(t, c.errs, "http-pagination")
}

func TestHTTPPaginationRequiresBounds(t *testing.T) {
	c := &Checker{}
	op := map[string]any{
		"parameters": []any{
			map[string]any{"name": "offset", "in": "query", "schema": map[string]any{"type": "integer"}},
			map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer"}},
		},
		"responses": map[string]any{},
	}
	c.checkHTTPPagination("x.yaml", "get", "/x", op, serviceMeta{}, map[string]any{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"offset minimum must be 0",
		"offset default must be 0",
		"limit minimum must be 1",
		"limit maximum must be 100",
		"limit default must be 20",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
}

func TestHTTPPaginationAcceptsCanonicalBounds(t *testing.T) {
	c := &Checker{}
	op := map[string]any{
		"parameters": []any{
			map[string]any{"name": "offset", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 0, "default": 0}},
			map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": 100, "default": 20}},
		},
		"responses": map[string]any{},
	}
	c.checkHTTPPagination("x.yaml", "get", "/x", op, serviceMeta{}, map[string]any{})
	for _, item := range c.errs {
		if strings.Contains(item, "minimum must") || strings.Contains(item, "maximum must") || strings.Contains(item, "default must") {
			t.Fatalf("canonical bounds rejected: %v", c.errs)
		}
	}
}

func TestHTTPSecurityDoubleSubmitRequiresRegistration(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, map[string]string{
		"security.yaml": `https: { termination: edge, required_environments: [], tls_min_version: "1.2", plaintext: forbidden, api_redirect: forbidden }
cors: { allowed_origins_source: platform.environments, allow_credentials: true, max_age_seconds: 1, allowed_methods: [ GET ], allowed_headers: [ Authorization ], exposed_headers: [] }
security_headers: [ { name: X-Test, value: x, environments: [ dev ] } ]
csrf: { mode: double_submit, reason: "x", token_header: X-CSRF-Token, token_cookie: csrf, safe_methods: [ GET ] }
xss: { response_media_types: [ application/json ], html: forbidden }
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/security.yaml"))
	c := &Checker{root: root}
	c.checkHTTPSecurity("security.yaml", doc)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "double_submit requires Cookie in headers.request and Set-Cookie in headers.response") {
		t.Fatalf("missing double_submit registration check: %v", c.errs)
	}
	writeCapFile(t, root, "contracts/platform/protocol/http/headers.yaml", `request: [ { name: Cookie, source: client, cors: false, description: "x" } ]
response: [ { name: Set-Cookie, source: server, cors: false, description: "x" } ]
`)
	doc, _ = loadYAML(filepath.Join(root, "contracts/platform/protocol/http/security.yaml"))
	c = &Checker{root: root}
	c.checkHTTPSecurity("security.yaml", doc)
	for _, item := range c.errs {
		if strings.Contains(item, "double_submit requires Cookie") {
			t.Fatalf("registered double_submit rejected: %v", c.errs)
		}
	}
}

func TestHTTPMiddlewareAuthHeaderSource(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, map[string]string{
		"headers.yaml": `request: [ { name: X-Auth, source: client, cors: true, description: "x" } ]
`,
		"openapi.yaml": `components:
  securitySchemes:
    Bearer: { type: http, scheme: bearer, bearerFormat: JWT }
`,
		"security.yaml": `security_headers: [ { name: X-Test, value: x, environments: [ dev ] } ]
cors: { allowed_headers: [ X-Auth ] }
`,
		"middleware.yaml": `chain:
  - { name: request_id, description: x }
  - { name: problem_writer, description: x }
  - { name: real_ip, description: x }
  - { name: access_log, description: x }
  - { name: recoverer, description: x }
  - { name: security_headers, description: x }
  - { name: cors, description: x }
  - { name: body_limit, description: x }
  - { name: timeout, description: x }
  - { name: authentication, description: x }
  - { name: authorization, description: x }
  - { name: rate_limit, description: x }
  - { name: request_validation, description: x }
auth: { scheme: Bearer, header: X-Auth, security_scheme: Bearer, injected_params: [ account_id ] }
authorization: { binding_source: platform.security.access, deny_by_default: true }
rate_limit: { algorithm: sliding_window, key_by: [ ip ], fail_open: false, headers: [ Retry-After ], error: platform.errors.base.COMMON_RATE_LIMITED }
timeouts: { server_read_header: 5s, server_read: 15s, server_write: 30s, server_idle: 60s, handler: 10s, external_call: 3s }
limits: { max_body_bytes: 10, max_upload_bytes: 20, max_header_bytes: 30 }
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c := &Checker{root: root}
	c.checkHTTPMiddleware("middleware.yaml", doc)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "auth.header X-Auth must be registered with source auth") {
		t.Fatalf("missing auth header source check: %v", c.errs)
	}
	writeCapFile(t, root, "contracts/platform/protocol/http/headers.yaml", `request: [ { name: X-Auth, source: auth, cors: true, description: "x" } ]
`)
	doc, _ = loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c = &Checker{root: root}
	c.checkHTTPMiddleware("middleware.yaml", doc)
	for _, item := range c.errs {
		if strings.Contains(item, "source auth") {
			t.Fatalf("auth source rejected: %v", c.errs)
		}
	}
}

func TestHTTPWireEmptyStatusInSuccess(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, map[string]string{
		"errors.yaml": `wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
`,
		"wire.yaml": `response: { empty_status: 204 }
envelope: { success_code: 0, code_min: 1000, code_max: 9999, code_source: platform.http.errors }
status_codes: { success: [ 200 ], client_error: [ 400 ], server_error: [ 500 ], forbidden_usage: [ x ] }
error_responses: { always: [ 400 ], secured: [], body: [], deprecated: [] }
body_types: { json: application/json, form: application/x-www-form-urlencoded, multipart: multipart/form-data, text: text/plain, binary: application/octet-stream }
pagination:
  style: offset
  request:
    - { name: offset, in: query, required: false, type: _types.customs.page_offset }
    - { name: limit, in: query, required: false, type: _types.customs.page_limit }
  response: { page_suffix: Page, fields: [ items, offset, limit, has_more ] }
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/wire.yaml"))
	c := &Checker{root: root}
	c.checkHTTPWire("wire.yaml", doc)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "response.empty_status 204 must be in status_codes.success") {
		t.Fatalf("missing empty status success check: %v", c.errs)
	}
}

func TestHTTPOpenAPINamingSections(t *testing.T) {
	for _, section := range []string{"parameters", "examples", "requestBodies", "links", "callbacks", "pathItems"} {
		if got := sectionPattern(section); got != "schema" {
			t.Fatalf("sectionPattern(%s) = %q, want schema", section, got)
		}
	}
}

func TestHTTPWireRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, nil)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/wire.yaml"))
	c := &Checker{root: root}
	c.checkHTTPWire("wire.yaml", doc)
	mustContainRule(t, c.errs, "http-wire")
}

func TestHTTPErrorPolicyRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, nil)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/errors.yaml"))
	c := &Checker{root: root}
	c.checkHTTPErrorPolicy("errors.yaml", doc)
	mustContainRule(t, c.errs, "http-response-components")
}

func TestHTTPErrorPolicyResponseComponents(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, map[string]string{
		"errors.yaml": `code_mapping_rules:
  "400": { when: "bad", response: BadRequest }
  "500": { when: "internal", response: BadRequest }
  "503": { when: "unavailable", response: Missing }
`,
		"openapi.yaml": `components:
  responses:
    BadRequest: { description: "bad" }
    NotFound: { description: "unused" }
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/errors.yaml"))
	c := &Checker{root: root}
	c.checkHTTPErrorPolicy("errors.yaml", doc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"code_mapping_rules.503 references missing component Missing",
		"components.responses.BadRequest is used by multiple code_mapping_rules entries",
		"components.responses.NotFound is not used by any code_mapping_rules entry",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPHeaderRequestIDNotParameter(t *testing.T) {
	c := &Checker{}
	op := map[string]any{
		"parameters": []any{
			map[string]any{"name": "X-Request-Id", "in": "header", "required": true},
		},
	}
	policy := openapispec.HTTPPolicy{Headers: openapispec.HeaderPolicy{
		Request: []openapispec.HeaderDef{{Name: "X-Request-Id", Source: "server", CORS: false}},
	}}
	c.checkHTTPHeaders("x.yaml", "get", "/x", op, policy, false)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "X-Request-Id is server-generated and must not be a header parameter") {
		t.Fatalf("X-Request-Id header parameter not reported: %v", c.errs)
	}
}

func TestHTTPHeaderRegistryRequestID(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, map[string]string{
		"headers.yaml": `request:
  - { name: X-Request-Id, source: client, cors: true, description: "x" }
response:
  - { name: X-Request-Id, source: server, cors: false, description: "x" }
transport: [ Connection ]
forbidden: [ Host ]
`,
		"security.yaml": `cors:
  allowed_headers: [ X-Request-Id ]
  exposed_headers: [ X-Request-Id ]
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/headers.yaml"))
	c := &Checker{root: root}
	c.checkHTTPHeaderRegistry("headers.yaml", doc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"X-Request-Id source must be server",
		"X-Request-Id cors must be false",
		"X-Request-Id must not be registered in headers.response",
		"X-Request-Id must not appear in CORS allowed/exposed headers",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPHeaderRegistryRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, map[string]string{
		"headers.yaml": `request: [ { name: Accept, source: client, cors: true, description: "x" } ]
response: [ ]
transport: [ Accept ]
forbidden: [ "Host" ]
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/headers.yaml"))
	c := &Checker{root: root}
	c.checkHTTPHeaderRegistry("headers.yaml", doc)
	mustContainRule(t, c.errs, "http-headers")
}

func TestHTTPMiddlewareRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, map[string]string{
		"middleware.yaml": `chain: [ { name: request_id, description: "x" } ]
auth: { scheme: Bearer, header: Authorization, security_scheme: Bearer, injected_params: [ account_id ] }
authorization: { binding_source: platform.security.access, deny_by_default: true }
rate_limit: { algorithm: sliding_window, key_by: [ ip ], fail_open: false, headers: [ Retry-After ], error: platform.errors.base.COMMON_RATE_LIMITED }
timeouts: { server_read_header: 5s, server_read: 15s, server_write: 30s, server_idle: 60s, handler: 10s, external_call: 3s }
limits: { max_body_bytes: 10, max_upload_bytes: 20, max_header_bytes: 30 }
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c := &Checker{root: root}
	c.checkHTTPMiddleware("middleware.yaml", doc)
	mustContainRule(t, c.errs, "http-middleware")
}

func TestHTTPSecurityRule(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/environments.yaml", "environments: [ { name: prod, security: { require_https: true } } ]\n")
	writeHTTPPolicy(t, root, map[string]string{
		"security.yaml": `https: { termination: edge, required_environments: [ dev ], tls_min_version: "1.2", plaintext: forbidden, api_redirect: forbidden }
cors: { allowed_origins_source: platform.environments, allow_credentials: true, max_age_seconds: 1, allowed_methods: [ GET ], allowed_headers: [ Accept ], exposed_headers: [ ] }
security_headers: [ ]
csrf: { mode: not_applicable, reason: "x" }
xss: { response_media_types: [ text/html ], html: forbidden }
`,
	})
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/security.yaml"))
	c := &Checker{root: root}
	c.checkHTTPSecurity("security.yaml", doc)
	mustContainRule(t, c.errs, "https-policy")
	mustContainRule(t, c.errs, "cors-policy")
	mustContainRule(t, c.errs, "csrf-policy")
	mustContainRule(t, c.errs, "xss-policy")
	mustContainRule(t, c.errs, "http-security-headers")
}

func TestHTTPRoutingRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, nil)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/routing.yaml"))
	c := &Checker{root: root}
	c.checkHTTPRoutingPolicy("routing.yaml", doc)
	mustContainRule(t, c.errs, "http-routing")
}

func TestHTTPOpenAPIRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicy(t, root, nil)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/openapi.yaml"))
	c := &Checker{root: root}
	c.checkHTTPOpenAPI("openapi.yaml", doc)
	mustContainRule(t, c.errs, "http-openapi")
}

// writeHTTPPolicyLegacy 把旧式合并 fixture 拆分写入新的 8 个单例契约。
func writeHTTPPolicyLegacy(t *testing.T, root, body string) {
	t.Helper()
	spectest.WriteHTTPPolicy(body, func(rel, content string) {
		writeCapFile(t, root, rel, content)
	})
}

// writeHTTPPolicy 写入 8 个单例契约的最小夹具；overrides 覆盖指定文件。
func writeHTTPPolicy(t *testing.T, root string, overrides map[string]string) {
	t.Helper()
	files := []string{"wire.yaml", "errors.yaml", "headers.yaml", "middleware.yaml", "security.yaml", "routing.yaml", "versioning.yaml", "openapi.yaml"}
	for _, name := range files {
		body := "{}\n"
		if overrides[name] != "" {
			body = overrides[name]
		}
		writeCapFile(t, root, "contracts/platform/protocol/http/"+name, body)
	}
}
