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

func TestHTTPRequestPolicyHeaders(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `headers:
  request:
    - { name: X-Request-Id, source: client, cors: true, description: "x" }
    - { name: Authorization, source: server, cors: true, description: "x" }
    - { name: Content-Type, source: server, cors: true, description: "x" }
  response:
    - { name: X-Request-Id, source: server, cors: false, description: "x" }
    - { name: Content-Type, source: client, cors: false, description: "x" }
transport_headers: [ Connection ]
cors:
  allowed_headers: [ X-Request-Id ]
  exposed_headers: [ X-Request-Id ]
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/request.yaml"))
	c := &Checker{root: root}
	c.checkHTTPRequestPolicy("request.yaml", doc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"Authorization source must be client",
		"Content-Type source must be client",
		"response Content-Type source must be server",
		"X-Request-Id source must be server",
		"X-Request-Id cors must be false",
		"X-Request-Id must not be registered in response headers",
		"X-Request-Id must not appear in CORS allowed/exposed headers",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPRequestPolicyRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `headers:
  request: [ { name: Accept, source: client, cors: true, description: "x" } ]
  response: [ ]
transport_headers: [ Accept ]
forbidden: [ "Host" ]
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/request.yaml"))
	c := &Checker{root: root}
	c.checkHTTPRequestPolicy("request.yaml", doc)
	mustContainRule(t, c.errs, "http-headers")
}

func TestHTTPResponsePolicyStatusComponents(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/protocol/http/response.yaml", `status_mapping_rules:
  400: { when: "bad", openapi_components: BadRequest }
  500: { when: "internal", openapi_components: BadRequest }
  503: { when: "unavailable", openapi_components: Missing }
headers: [ ]
code_mapping_rules: { }
codes: { }
wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
wire_mappings: { }
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/request.yaml", `headers: [ ]
transport: [ Connection ]
forbidden: [ Host ]
header_values:
  accepts: [ application/json ]
  content-types: [ application/json ]
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/route.yaml", `methods: { get: { body: false, statuses: [ 200 ] } }
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", `{}`)
	writeCapFile(t, root, "contracts/platform/protocol/http/openapi.yaml", `components:
  responses:
    BadRequest: { description: "bad" }
    NotFound: { description: "unused" }
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/response.yaml"))
	c := &Checker{root: root}
	c.checkHTTPResponsePolicy("response.yaml", doc)
	mustContainRule(t, c.errs, "http-response-statuses")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"status_mapping_rules.503 references missing component Missing",
		"components.responses.BadRequest is used by multiple status_mapping_rules entries",
		"components.responses.NotFound is not used by any status_mapping_rules entry",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPMiddlewareAuthHeaderSource(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `headers:
  request: [ { name: X-Auth, source: server, cors: true, description: "x" } ]
  response: [ ]
auth: { scheme: Bearer, header: X-Auth, security_scheme: Bearer, injected_params: [ account_id ] }
cors: { allowed_headers: [ X-Auth ] }
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c := &Checker{root: root}
	c.checkHTTPMiddleware("middleware.yaml", doc)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "auth.header X-Auth must be registered with source client") {
		t.Fatalf("missing auth header source check: %v", c.errs)
	}
	writeHTTPPolicyLegacy(t, root, `headers:
  request: [ { name: X-Auth, source: client, cors: true, description: "x" } ]
  response: [ ]
auth: { scheme: Bearer, header: X-Auth, security_scheme: Bearer, injected_params: [ account_id ] }
cors: { allowed_headers: [ X-Auth ] }
`)
	doc, _ = loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c = &Checker{root: root}
	c.checkHTTPMiddleware("middleware.yaml", doc)
	for _, item := range c.errs {
		if strings.Contains(item, "source client") {
			t.Fatalf("auth source rejected: %v", c.errs)
		}
	}
}

func TestHTTPSecurityDoubleSubmitRequiresRegistration(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `https: { termination: edge, required_environments: [], tls_min_version: "1.2", plaintext: forbidden, api_redirect: forbidden }
cors: { allowed_origins_source: platform.environments, allow_credentials: true, max_age_seconds: 1, allowed_methods: [ GET ], allowed_headers: [ Authorization ], exposed_headers: [] }
security_headers: [ { name: X-Test, value: x, environments: [ dev ] } ]
csrf: { mode: double_submit, reason: "x", token_header: X-CSRF-Token, token_cookie: csrf, safe_methods: [ GET ] }
xss: { response_media_types: [ application/json ], html: forbidden }
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c := &Checker{root: root}
	c.checkHTTPSecurity("middleware.yaml", doc)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "double_submit requires Cookie in platform.http.request.headers and Set-Cookie in platform.http.response.headers") {
		t.Fatalf("missing double_submit registration check: %v", c.errs)
	}
	writeHTTPPolicyLegacy(t, root, `headers:
  request: [ { name: Cookie, source: client, cors: false, description: "x" }, { name: Authorization, source: client, cors: true, description: "x" }, { name: Content-Type, source: client, cors: true, description: "x" } ]
  response: [ { name: Set-Cookie, source: server, cors: false, description: "x" } ]
forbidden: [ "Host" ]
https: { termination: edge, required_environments: [], tls_min_version: "1.2", plaintext: forbidden, api_redirect: forbidden }
cors: { allowed_origins_source: platform.environments, allow_credentials: true, max_age_seconds: 1, allowed_methods: [ GET ], allowed_headers: [ Authorization, Content-Type ], exposed_headers: [] }
security_headers: [ { name: X-Test, value: x, environments: [ dev ] } ]
csrf: { mode: double_submit, reason: "x", token_header: X-CSRF-Token, token_cookie: csrf, safe_methods: [ GET ] }
xss: { response_media_types: [ application/json ], html: forbidden }
`)
	doc, _ = loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c = &Checker{root: root}
	c.checkHTTPSecurity("middleware.yaml", doc)
	for _, item := range c.errs {
		if strings.Contains(item, "double_submit requires Cookie") {
			t.Fatalf("registered double_submit rejected: %v", c.errs)
		}
	}
}

func TestHTTPSecurityRule(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/environments.yaml", "environments: [ { name: prod, security: { require_https: true } } ]\n")
	writeHTTPPolicyLegacy(t, root, `https: { termination: edge, required_environments: [ dev ], tls_min_version: "1.2", plaintext: forbidden, api_redirect: forbidden }
cors: { allowed_origins_source: platform.environments, allow_credentials: true, max_age_seconds: 1, allowed_methods: [ GET ], allowed_headers: [ Accept ], exposed_headers: [ ] }
security_headers: [ ]
csrf: { mode: not_applicable, reason: "x" }
xss: { response_media_types: [ text/html ], html: forbidden }
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c := &Checker{root: root}
	c.checkHTTPSecurity("middleware.yaml", doc)
	mustContainRule(t, c.errs, "https-policy")
	mustContainRule(t, c.errs, "cors-policy")
	mustContainRule(t, c.errs, "csrf-policy")
	mustContainRule(t, c.errs, "xss-policy")
	mustContainRule(t, c.errs, "http-security-headers")
}

func TestHTTPMiddlewareRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `chain: [ { name: request_id, description: "x" } ]
auth: { scheme: Bearer, header: Authorization, security_scheme: Bearer, injected_params: [ account_id ] }
authorization: { binding_source: platform.security.access, deny_by_default: true }
rate_limit: { algorithm: sliding_window, key_by: [ ip ], fail_open: false, headers: [ Retry-After ], error: platform.errors.base.COMMON_RATE_LIMITED }
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	c := &Checker{root: root}
	c.checkHTTPMiddleware("middleware.yaml", doc)
	mustContainRule(t, c.errs, "http-middleware")
}

func TestHTTPRoutingRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `path: { case: lower, separator: "-", trailing_slash: true, segment: "^[a-z]+$", parameter: "^[a-z]+$" }
methods:
  get: { body: false, statuses: [ 200 ] }
access: { binding_source: ghost, deny_by_default: false }
overview: { generated: wrong.md, columns: [ method ] }
api: { scheme: url_major, current: v1, supported: [ v1 ], stability_levels: [ { level: stable, note: "x" } ] }
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/route.yaml"))
	c := &Checker{root: root}
	c.checkHTTPRoutingPolicy("route.yaml", doc)
	mustContainRule(t, c.errs, "http-routing")
}

func TestHTTPVersioningRefs(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `api:
  scheme: url_major
  current: v2
  supported: [ v1 ]
  stability_levels: [ { level: stable, note: "x" } ]
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/route.yaml"))
	c := &Checker{root: root}
	c.checkVersioning()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "api.current v2 is not in api.supported") {
		t.Fatalf("versioning ref not reported: %v\n%s", c.errs, doc)
	}
}

func TestHTTPOpenAPIRule(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `version: "3.0.0"
servers: { from: wrong, path: "/x" }
naming: { schema: "[A-Z", response: "x", header: "x", security_scheme: "x" }
components: {}
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/openapi.yaml"))
	c := &Checker{root: root}
	c.checkHTTPOpenAPI("openapi.yaml", doc)
	mustContainRule(t, c.errs, "http-openapi")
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

func TestHTTPOpenAPINamingSections(t *testing.T) {
	for _, section := range []string{"parameters", "examples", "requestBodies", "links", "callbacks", "pathItems"} {
		if got := sectionPattern(section); got != "schema" {
			t.Fatalf("sectionPattern(%s) = %q, want schema", section, got)
		}
	}
}

// writeHTTPPolicyLegacy 把旧式合并 fixture 拆分写入新的 5 个单例契约。
func writeHTTPPolicyLegacy(t *testing.T, root, body string) {
	t.Helper()
	spectest.WriteHTTPPolicy(body, func(rel, content string) {
		writeCapFile(t, root, rel, content)
	})
}

func TestHTTPStatusCoverage(t *testing.T) {
	c := &Checker{httpOps: map[string]httpOpInfo{
		"op": {Statuses: map[int]bool{200: true}},
	}}
	policy := httpPolicy{
		Always: []int{500},
		ErrorCodes: openapispec.ErrorCodePolicy{StatusMappingRules: map[int]openapispec.StatusMappingRule{
			200: {When: "ok"},
			500: {When: "internal", OpenAPIComponents: "Internal"},
			410: {When: "gone", OpenAPIComponents: "Gone"},
		}},
	}
	c.checkHTTPStatusCoverage(policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "status 410 is not used") {
		t.Fatalf("unused status not reported: %v", c.errs)
	}
}

func TestHTTPHeaderRegistryForwardAndUsage(t *testing.T) {
	policy := openapispec.HTTPPolicy{HeaderValues: openapispec.HeaderValues{Accepts: []string{"application/json"}, ContentTypes: []string{"application/json"}}, Headers: openapispec.HeaderPolicy{
		Request: []openapispec.HeaderDef{
			{Name: "Accept", Source: "client", CORS: true},
			{Name: "X-Request-Id", Source: "server", CORS: false},
		},
		Response: []openapispec.HeaderDef{
			{Name: "Content-Type", Source: "server", CORS: false},
			{Name: "ETag", Source: "server", CORS: false},
		},
	}}
	doc := map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"get": map[string]any{
		"request": map[string]any{"headers": []any{
			map[string]any{"name": "Accept", "value": "application/json"},
			map[string]any{"name": "X-Request-Id"},
			map[string]any{"name": "X-Unknown"},
		}},
		"response": map[string]any{"200": []any{map[string]any{"headers": []any{
			map[string]any{"name": "Content-Type", "value": "application/json"},
			map[string]any{"name": "X-Unknown-Response"},
		}}}},
	}}}}}}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", doc, policy)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"X-Unknown is not registered", "X-Unknown-Response is not registered"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	if !c.httpUsedRequestHeaders["accept"] || !c.httpUsedResponseHeaders["content-type"] {
		t.Fatalf("usage not recorded: %v %v", c.httpUsedRequestHeaders, c.httpUsedResponseHeaders)
	}
	if c.httpUsedRequestHeaders["etag"] {
		t.Fatalf("unexpected response header in request usage")
	}
	c.errs = nil
	c.checkHTTPHeaderUsage(policy)
	got = strings.Join(c.errs, "\n")
	if !strings.Contains(got, "platform.http.request.headers.X-Request-Id is platform-managed") {
		t.Fatalf("platform-managed request header not reported: %v", c.errs)
	}
}

func TestHTTPHeaderUsageAndPlatformEcho(t *testing.T) {
	policy := openapispec.HTTPPolicy{Headers: openapispec.HeaderPolicy{
		Request:  []openapispec.HeaderDef{{Name: "Accept", Source: "client", CORS: true}},
		Response: []openapispec.HeaderDef{{Name: "X-Correlation-Id", Source: "client", CORS: false}},
	}}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderUsage(policy)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "request.headers.Accept is registered but not used") {
		t.Fatalf("unused request header not reported: %v", c.errs)
	}
	if strings.Contains(got, "X-Correlation-Id") {
		t.Fatalf("unused platform echo must not be reported: %v", c.errs)
	}
	c.errs = nil
	c.httpUsedResponseHeaders["x-correlation-id"] = true
	c.checkHTTPHeaderUsage(policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "X-Correlation-Id is platform-echoed and must not be declared") {
		t.Fatalf("declared platform echo not reported: %v", c.errs)
	}
}

func TestHTTPAcceptCorrespondence(t *testing.T) {
	policy := openapispec.HTTPPolicy{HeaderValues: openapispec.HeaderValues{Accepts: []string{"application/json", "text/plain"}, ContentTypes: []string{"application/json", "text/plain"}}, Headers: openapispec.HeaderPolicy{
		Request:  []openapispec.HeaderDef{{Name: "Accept", Source: "client"}},
		Response: []openapispec.HeaderDef{{Name: "Content-Type", Source: "server"}},
	}}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("application/json", "text/plain"), policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "response Content-Type text/plain is not accepted by request Accept") {
		t.Fatalf("content-type mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("application/xml", ""), policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "Accept value application/xml is not in platform.http.request.header_values.accepts") {
		t.Fatalf("unknown Accept not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("", "application/json"), policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "operation declares response Content-Type but request.headers has no Accept") {
		t.Fatalf("missing Accept not reported: %v", c.errs)
	}
	c.errs = nil
	narrow := openapispec.HTTPPolicy{HeaderValues: openapispec.HeaderValues{
		Accepts:      []string{"text/plain"},
		ContentTypes: []string{"application/json"},
	}, Headers: policy.Headers}
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("text/plain", "text/plain"), narrow)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "Content-Type text/plain is not in platform.http.request.header_values.content-types") {
		t.Fatalf("unregistered Content-Type not reported: %v", c.errs)
	}
}

func acceptDoc(accept, contentType string) map[string]any {
	headers := []any{}
	if accept != "" {
		headers = append(headers, map[string]any{"name": "Accept", "value": accept})
	}
	response := map[string]any{"204": []any{map[string]any{}}}
	if contentType != "" {
		response = map[string]any{"200": []any{map[string]any{"headers": []any{map[string]any{"name": "Content-Type", "value": contentType}}}}}
	}
	op := map[string]any{"request": map[string]any{"headers": headers}, "response": response}
	return map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"get": op}}}}}
}

func TestHTTPHeaderValuesBodyKind(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{
			Accepts:      []string{"application/json", "text/plain"},
			ContentTypes: []string{"application/json", "text/plain"},
		},
		BodyTypes: map[string]string{"json": "application/json", "text": "text/plain"},
		Headers: openapispec.HeaderPolicy{
			Request:  []openapispec.HeaderDef{{Name: "Accept", Source: "client"}},
			Response: []openapispec.HeaderDef{{Name: "Content-Type", Source: "server"}},
		},
	}
	check := func(doc map[string]any) []string {
		c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
		c.checkHTTPHeaderRegistry("x.yaml", doc, policy)
		return c.errs
	}
	if errs := check(bodyDoc("application/json", "application/json", "text")); !strings.Contains(strings.Join(errs, "\n"), "must equal body kind media type text/plain") {
		t.Fatalf("body kind mismatch not reported: %v", errs)
	}
	if errs := check(bodyDoc("application/json", "text/plain", "text")); !strings.Contains(strings.Join(errs, "\n"), "response Content-Type text/plain is not accepted by request Accept") {
		t.Fatalf("text body not checked against Accept: %v", errs)
	}
	if errs := check(bodyDoc("text/plain", "text/plain", "text")); len(errs) != 0 {
		t.Fatalf("valid text body rejected: %v", errs)
	}
}

func bodyDoc(accept, contentType, kind string) map[string]any {
	headers := []any{}
	if accept != "" {
		headers = append(headers, map[string]any{"name": "Accept", "value": accept})
	}
	variant := map[string]any{"body": map[string]any{"kind": kind}}
	if contentType != "" {
		variant["headers"] = []any{map[string]any{"name": "Content-Type", "value": contentType}}
	}
	op := map[string]any{"request": map[string]any{"headers": headers}, "response": map[string]any{"200": []any{variant}}}
	return map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"get": op}}}}}
}

func TestHTTPHeaderValuesRequestContentType(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{
			Accepts:      []string{"application/json"},
			ContentTypes: []string{"application/json", "application/x-www-form-urlencoded"},
		},
		Headers: openapispec.HeaderPolicy{
			Request: []openapispec.HeaderDef{{Name: "Content-Type", Source: "client"}},
		},
	}
	doc := func(contentType string) map[string]any {
		op := map[string]any{
			"request":  map[string]any{"headers": []any{map[string]any{"name": "Content-Type", "value": contentType}}},
			"response": map[string]any{"204": []any{map[string]any{}}},
		}
		return map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"post": op}}}}}
	}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", doc("application/x-www-form-urlencoded"), policy)
	if len(c.errs) != 0 {
		t.Fatalf("registered form content type rejected: %v", c.errs)
	}
	policy.HeaderValues.ContentTypes = []string{"application/json"}
	c = &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", doc("application/x-www-form-urlencoded"), policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "request.headers[0]: Content-Type application/x-www-form-urlencoded is not in platform.http.request.header_values.content-types") {
		t.Fatalf("unregistered form content type not reported: %v", c.errs)
	}
}
