package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/spectest"
)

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
    - { name: Accept, source: server, cors: true, description: "x" }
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
		"Accept source must be client",
		"response Content-Type source must be server",
		"X-Request-Id source must be server",
		"X-Request-Id cors must be false",
		"X-Request-Id must not be registered in response headers",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPRequestPolicyCaseAndResponseDuplicate(t *testing.T) {
	root := t.TempDir()
	writeHTTPPolicyLegacy(t, root, `headers:
  request:
    - { name: authorization, source: server, cors: true, description: "x" }
    - { name: content-type, source: server, cors: true, description: "x" }
    - { name: Accept, source: client, cors: true, description: "x" }
    - { name: X-Request-Id, source: server, cors: false, description: "x" }
  response:
    - { name: Content-Type, source: server, cors: false, description: "x" }
    - { name: content-type, source: server, cors: false, description: "dup" }
transport_headers: [ ]
forbidden: [ "Host" ]
`)
	doc, _ := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/request.yaml"))
	c := &Checker{root: root}
	c.checkHTTPRequestPolicy("request.yaml", doc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"Authorization source must be client",
		"Content-Type source must be client",
		"headers duplicate response header content-type",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, c.errs, "http-headers")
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

func TestHTTPRoutingShape(t *testing.T) {
	c := &Checker{}
	c.checkHTTPPathStyle("http-routing", "x.yaml", "get /Bad_Path/file.json/", "/Bad_Path/file.json/")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[http-routing]",
		"trailing slash is forbidden",
		"must not contain an extension",
		"must match",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	c = &Checker{}
	op := map[string]any{
		"requestBody": map[string]any{"content": map[string]any{}},
		"responses": map[string]any{
			"201": map[string]any{},
		},
	}
	c.checkHTTPRouteShape("x.yaml", "get", "/x", op)
	got = strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[http-routing]",
		"must not declare a request body",
		"status 201 is not allowed for get",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	c = &Checker{}
	c.checkHTTPRouteShape("x.yaml", "head", "/x", map[string]any{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "method head is not allowed") {
		t.Fatalf("HEAD not rejected: %v", c.errs)
	}
}

func TestHTTPMiddlewareRulesComplete(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"auth", "authorization", "rate_limit", "timeouts", "limits", "https", "cors", "security_headers", "csrf", "xss"} {
		if doc[removed] != nil {
			t.Fatalf("middleware contract must not declare %s below chain", removed)
		}
	}
	items := map[string]map[string]any{}
	ruleTexts := map[string]string{}
	for i, raw := range asList(doc["chain"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			t.Fatalf("chain[%d] missing id", i)
		}
		if _, dup := items[id]; dup {
			t.Fatalf("duplicate middleware id %s", id)
		}
		description, _ := item["description"].(string)
		if description == "" {
			t.Fatalf("middleware %s description must not be empty", id)
		}
		rules := asList(item["rules"])
		if len(rules) < 2 {
			t.Fatalf("middleware %s must declare its rules in multiple steps, got %d", id, len(rules))
		}
		var parts []string
		for j, rawRule := range rules {
			text, ok := rawRule.(string)
			if !ok || text == "" {
				t.Fatalf("middleware %s rules[%d] must be a non-empty string", id, j)
			}
			parts = append(parts, text)
		}
		items[id] = item
		ruleTexts[id] = strings.Join(parts, "\n")
	}
	if _, ok := items["request_validation"]; ok {
		t.Fatal("middleware chain must not keep legacy request_validation; use validate")
	}
	want := map[string][]string{
		"request_id":       {"request_id", "X-Request-Id", "context"},
		"trace_id":         {"trace_id", "W3C", "traceparent"},
		"problem_writer":   {"Retry-After", "code", "platform.protocol.http.response.status", "null"},
		"real_ip":          {"RealIP", "TLS", "staging/prod", "3xx", "min_version"},
		"access_log":       {"Authorization", "platform.logs.fields.protocols", "路由模板"},
		"recoverer":        {"COMMON_INTERNAL", "堆栈", "panic"},
		"security_headers": {"X-Content-Type-Options", "Content-Security-Policy", "Strict-Transport-Security", "text/html", "nosniff"},
		"cors":             {"allow_credentials", "platform.configs.backend.protocols.http.cors", "platform.env.backend[].http_cors_origins", "headers[].cors", "预检"},
		"body_limit":       {"platform.configs.backend.protocols.http.limits", "COMMON_PAYLOAD_TOO_LARGE"},
		"timeout":          {"platform.configs.backend.protocols.http.server", "external_call_timeout", "handler_timeout"},
		"authentication":   {"Authorization", "account_id", "access_token", "securityScheme", "Bearer", "Cookie", "CSRF"},
		"authorization":    {"角色", "有效权限", "permission"},
		"audits":           {"platform.access.audits", "cap.queues.queues.audit_event", "成功", "失败", "anonymous", "access_log", "不影响"},
		"permission":       {"cap.routes", "默认拒绝", "COMMON_FORBIDDEN", "platform.rbac.requirements.protocols", "auth=None"},
		"rate_limit":       {"滑动窗口", "platform.access.limits", "kind", "count", "window_seconds", "ip", "account", "失败关闭", "COMMON_RATE_LIMITED", "Retry-After"},
		"validate":         {"strict-server", "400/422", "path/query/header/body/form/file", "未知字段", "路径穿越", "控制字符", "magic bytes", "不得进入 service"},
	}
	for id, tokens := range want {
		if _, ok := items[id]; !ok {
			t.Fatalf("middleware chain missing %s", id)
		}
		for _, token := range tokens {
			if !strings.Contains(ruleTexts[id], token) {
				t.Fatalf("middleware %s rules missing %q: %s", id, token, ruleTexts[id])
			}
		}
	}
}

func TestHTTPMiddlewareChainFieldsAndOpenVocabulary(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "platform.protocol.http.middleware")
	if err != nil {
		t.Fatal(err)
	}
	chain := mustFindField(t, schema.Fields, "chain")
	if chain.UniqueKey != "id" {
		t.Fatalf("chain.unique_key = %q, want id", chain.UniqueKey)
	}
	id := mustFindField(t, chain.ItemFields, "id")
	if len(id.Enum) != 0 {
		t.Fatalf("chain.id must not constrain values with enum: %v", id.Enum)
	}
	rules := mustFindField(t, chain.ItemFields, "rules")
	if !rules.Required {
		t.Fatal("chain.rules must be required")
	}
	if n, ok := toInt(rules.MinItems); !ok || n != 1 {
		t.Fatalf("chain.rules min_items = %v, want 1", rules.MinItems)
	}
	if rules.Type != "_types.structures.list<_types.basics.string>" {
		t.Fatalf("chain.rules type = %q, want list<string>", rules.Type)
	}
	if _, ok := contractspec.FindField(chain.ItemFields, "name"); ok {
		t.Fatal("chain.name must be removed in favor of id")
	}
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/middleware.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	items := append(asList(doc["chain"]), map[string]any{"id": "compression", "description": "压缩响应体", "rules": []any{"gzip"}})
	doc["chain"] = items
	c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	c.validateDoc(doc, schema.Fields, "contracts/platform/protocol/http/middleware.yaml")
	if len(c.errs) != 0 {
		t.Fatalf("custom middleware chain id rejected: %v", c.errs)
	}
}

func TestHTTPCodeFieldsHaveNoFixedBounds(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	responseSchema, _, err := contractspec.LoadSchemaByType(root, "platform.protocol.http.response")
	if err != nil {
		t.Fatal(err)
	}
	rules := mustFindField(t, responseSchema.Fields, "codes")
	ranges := mustFindField(t, rules.ItemFields, "ranges")
	moduleCodes := mustFindField(t, rules.ItemFields, "codes")
	if _, ok := contractspec.FindField(rules.ItemFields, "reserved"); ok {
		t.Fatal("codes.reserved must be removed")
	}
	topErrors := mustFindField(t, responseSchema.Fields, "errors")
	if _, ok := contractspec.FindField(responseSchema.Fields, "status_mapping_rules"); ok {
		t.Fatal("status_mapping_rules must be renamed to status")
	}
	if _, ok := contractspec.FindField(responseSchema.Fields, "code_mapping_rules"); ok {
		t.Fatal("code_mapping_rules must be renamed to codes")
	}
	fields := []struct {
		name  string
		field Field
	}{
		{"ranges.min", mustFindField(t, ranges.Fields, "min")},
		{"ranges.max", mustFindField(t, ranges.Fields, "max")},
		{"codes.codes.code", mustFindField(t, moduleCodes.ItemFields, "code")},
		{"errors.code", mustFindField(t, topErrors.ItemFields, "code")},
	}
	httpSchema, _, err := contractspec.LoadSchemaByType(root, "cap.protocols.http")
	if err != nil {
		t.Fatal(err)
	}
	paths := mustFindField(t, httpSchema.Fields, "paths")
	get := mustFindField(t, paths.ItemFields, "get")
	response := mustFindField(t, get.Fields, "response")
	fields = append(fields, struct {
		name  string
		field Field
	}{"cap.protocols.http.response.code", mustFindField(t, response.ItemFields, "code")})
	for _, tc := range fields {
		if tc.field.Min != nil || tc.field.Max != nil {
			t.Fatalf("%s must not declare fixed min/max bounds: min=%v max=%v", tc.name, tc.field.Min, tc.field.Max)
		}
	}
}

func mustFindField(t *testing.T, fields []Field, name string) Field {
	t.Helper()
	field, ok := contractspec.FindField(fields, name)
	if !ok {
		t.Fatalf("field %s not found", name)
	}
	return field
}

func TestHTTPHeadersRetryAfterStatuses(t *testing.T) {
	c := &Checker{}
	op := map[string]any{"responses": map[string]any{
		"423": map[string]any{"headers": map[string]any{"Retry-After": map[string]any{"schema": map[string]any{"type": "string"}}}},
		"429": map[string]any{"headers": map[string]any{"Retry-After": map[string]any{"schema": map[string]any{"type": "string"}}}},
		"503": map[string]any{"headers": map[string]any{"Retry-After": map[string]any{"schema": map[string]any{"type": "string"}}}},
		"500": map[string]any{"headers": map[string]any{"Retry-After": map[string]any{"schema": map[string]any{"type": "string"}}}},
	}}
	c.checkHTTPHeaders("x.yaml", "get", "/x", op, openapispec.HTTPPolicy{}, false)
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "Retry-After is only allowed on 423/429/503") != 1 {
		t.Fatalf("Retry-After status validation = %v", c.errs)
	}
	if !strings.Contains(got, "get /x: Retry-After is only allowed on 423/429/503") {
		t.Fatalf("500 Retry-After not reported: %v", c.errs)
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

func writeHTTPPolicyLegacy(t *testing.T, root, body string) {
	t.Helper()
	spectest.WriteHTTPPolicy(repoRoot(t), body, func(rel, content string) {
		writeCapFile(t, root, rel, content)
	})
}

func TestHTTPStatusCoverage(t *testing.T) {
	c := &Checker{httpOps: map[string]httpOpInfo{
		"op": {Statuses: map[int]bool{200: true}},
	}}
	policy := httpPolicy{
		Always: []int{500},
		ErrorCodes: openapispec.ErrorCodePolicy{Status: map[int]openapispec.StatusMappingRule{
			200: {When: "ok"},
			500: {When: "internal", OpenAPIComponents: "Internal"},
			410: {When: "gone", OpenAPIComponents: "Gone"},
		}},
	}
	c.checkHTTPStatusCoverage(policy)
	mustContainRule(t, c.errs, "http-response-statuses")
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
	if !strings.Contains(got, "platform.protocol.http.request.headers.X-Request-Id is platform-managed") {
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
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "Accept value application/xml is not in platform.protocol.http.request.headers[Accept].enum") {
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
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "Content-Type text/plain is not in platform.protocol.http.response.headers[Content-Type].enum") {
		t.Fatalf("unregistered response Content-Type not reported: %v", c.errs)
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
	variant := map[string]any{"data": map[string]any{"kind": kind}}
	if contentType != "" {
		variant["headers"] = []any{map[string]any{"name": "Content-Type", "value": contentType}}
	}
	op := map[string]any{"request": map[string]any{"headers": headers}, "response": map[string]any{"200": []any{variant}}}
	return map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"get": op}}}}}
}

func TestHTTPAcceptMapsResponseContentTypes(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{
			Accepts:                    []string{"application/json"},
			ContentTypes:               []string{"application/json", "text/plain", "application/x-www-form-urlencoded"},
			AcceptResponseContentTypes: map[string][]string{"application/json": {"application/json"}},
			ContentTypeKinds:           map[string]string{"application/json": "json", "text/plain": "text", "application/x-www-form-urlencoded": "form"},
		},
		BodyTypes: map[string]string{"json": "application/json", "text": "text/plain", "form": "application/x-www-form-urlencoded"},
		Headers: openapispec.HeaderPolicy{
			Request:  []openapispec.HeaderDef{{Name: "Accept", Source: "client"}, {Name: "Content-Type", Source: "client"}},
			Response: []openapispec.HeaderDef{{Name: "Content-Type", Source: "server"}},
		},
	}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("application/json", "text/plain"), policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "response Content-Type text/plain is not accepted by request Accept") {
		t.Fatalf("mapped accept mismatch not reported: %v", c.errs)
	}
	doc := bodyRequestDoc("application/x-www-form-urlencoded", "json")
	c = &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", doc, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "maps to kind form, must equal request.body.kind json") {
		t.Fatalf("request content-type/body kind mismatch not reported: %v", c.errs)
	}
}

func bodyRequestDoc(contentType, kind string) map[string]any {
	op := map[string]any{
		"request": map[string]any{
			"headers": []any{map[string]any{"name": "Content-Type", "value": contentType}},
			"body":    map[string]any{"kind": kind},
		},
		"response": map[string]any{"204": []any{map[string]any{}}},
	}
	return map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"post": op}}}}}
}

func TestHTTPResponseContentTypeFromSharedTable(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{
			Accepts:      []string{"application/json"},
			ContentTypes: []string{"application/json"},
		},
		Headers: openapispec.HeaderPolicy{
			Request:  []openapispec.HeaderDef{{Name: "Accept", Source: "client"}},
			Response: []openapispec.HeaderDef{{Name: "Content-Type", Source: "server"}},
		},
	}
	doc := acceptDoc("application/json", "text/plain")
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", doc, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "response.200[0].headers[0]: Content-Type text/plain is not in platform.protocol.http.response.headers[Content-Type].enum") {
		t.Fatalf("unregistered response Content-Type not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "http-headers")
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
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "request.headers[0]: Content-Type application/x-www-form-urlencoded is not in platform.protocol.http.request.headers[Content-Type].enum") {
		t.Fatalf("unregistered form content type not reported: %v", c.errs)
	}
}

func TestHTTPHeaderEnumReconciliation(t *testing.T) {
	c := &Checker{}
	c.checkHeaderEnum("x.yaml", "request Content-Type", openapispec.HeaderDef{Name: "Content-Type", Enum: []string{"application/json", "text/plain"}}, []string{"application/json"}, false)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "request Content-Type enum value text/plain is not in header_values") {
		t.Fatalf("extra enum value not reported: %v", c.errs)
	}
	c = &Checker{}
	c.checkHeaderEnum("x.yaml", "request Accept", openapispec.HeaderDef{Name: "Accept", Enum: []string{"application/json"}}, []string{"application/json", "text/plain"}, false)
	got = strings.Join(c.errs, "\n")
	if !strings.Contains(got, "request Accept enum is missing header_values value text/plain") {
		t.Fatalf("missing enum value not reported: %v", c.errs)
	}
	c = &Checker{}
	c.checkHeaderEnum("x.yaml", "response Content-Type", openapispec.HeaderDef{Name: "Content-Type"}, []string{"application/json"}, true)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "response Content-Type must declare enum") {
		t.Fatalf("missing response enum not reported: %v", c.errs)
	}
}

func TestHTTPRegistryValuesComeFromHeaderEnums(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{
			Accepts:      []string{"application/json", "text/plain"},
			ContentTypes: []string{"application/json", "text/plain"},
		},
		Headers: openapispec.HeaderPolicy{
			Request: []openapispec.HeaderDef{
				{Name: "Accept", Source: "client", Enum: []string{"application/json"}},
				{Name: "Content-Type", Source: "client", Enum: []string{"application/json"}},
			},
			Response: []openapispec.HeaderDef{
				{Name: "Content-Type", Source: "server", Enum: []string{"application/json"}},
			},
		},
	}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("application/json", "text/plain"), policy)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "response.200[0].headers[0]: Content-Type text/plain is not in platform.protocol.http.response.headers[Content-Type].enum") {
		t.Fatalf("response header value outside enum accepted: %v", c.errs)
	}
	c = &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", bodyRequestDoc("text/plain", "text"), policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "request.headers[0]: Content-Type text/plain is not in platform.protocol.http.request.headers[Content-Type].enum") {
		t.Fatalf("request header value outside enum accepted: %v", c.errs)
	}
}

func TestHTTPRuntimeHeadersBelongToTransport(t *testing.T) {
	root := repoRoot(t)
	policy, err := openapispec.LoadHTTPPolicy(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Host", "User-Agent"} {
		if !containsFold(policy.Headers.Transport, name) {
			t.Fatalf("%s must be registered in transport: %v", name, policy.Headers.Transport)
		}
		if containsFold(policy.Headers.Forbidden, name) {
			t.Fatalf("%s must not be in forbidden: %v", name, policy.Headers.Forbidden)
		}
	}
}

func TestHTTPRegistryRequiresFixedHeaderEnumValue(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{
			Accepts:      []string{"application/json"},
			ContentTypes: []string{"application/json"},
		},
		Headers: openapispec.HeaderPolicy{
			Request: []openapispec.HeaderDef{
				{Name: "Accept", Source: "client", Enum: []string{"application/json"}},
				{Name: "Content-Type", Source: "client", Enum: []string{"application/json"}},
			},
			Response: []openapispec.HeaderDef{
				{Name: "Content-Type", Source: "server", Enum: []string{"application/json"}},
			},
		},
	}
	docFor := func(requestHeader map[string]any, responseValue string) map[string]any {
		op := map[string]any{
			"request": map[string]any{"headers": []any{requestHeader}},
			"response": map[string]any{"200": []any{map[string]any{
				"headers": []any{map[string]any{"name": "Content-Type", "value": responseValue}},
				"data":    map[string]any{"kind": "json"},
			}}},
		}
		return map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"post": op}}}}}
	}
	run := func(doc map[string]any) []string {
		c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
		c.checkHTTPHeaderRegistry("x.yaml", doc, policy)
		return c.errs
	}
	for _, tc := range []struct {
		name string
		hdr  map[string]any
		want string
	}{
		{"accept type", map[string]any{"name": "Accept", "type": "_types.basics.string"}, "Accept must declare a fixed value from platform.protocol.http.request.headers[Accept].enum, not type"},
		{"content-type type", map[string]any{"name": "Content-Type", "type": "_types.basics.string"}, "Content-Type must declare a fixed value from platform.protocol.http.request.headers[Content-Type].enum, not type"},
		{"accept parameters", map[string]any{"name": "Accept", "value": "application/json; charset=utf-8"}, "Accept value application/json; charset=utf-8 is not in platform.protocol.http.request.headers[Accept].enum"},
		{"request content-type parameters", map[string]any{"name": "Content-Type", "value": "application/json; charset=utf-8"}, "Content-Type application/json; charset=utf-8 is not in platform.protocol.http.request.headers[Content-Type].enum"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(run(docFor(tc.hdr, "application/json")), "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("missing %q in %v", tc.want, got)
			}
		})
	}
	t.Run("response content-type parameters", func(t *testing.T) {
		got := strings.Join(run(docFor(map[string]any{"name": "Accept", "value": "application/json"}, "application/json; charset=utf-8")), "\n")
		if !strings.Contains(got, "response.200[0].headers[0]: Content-Type application/json; charset=utf-8 is not in platform.protocol.http.response.headers[Content-Type].enum") {
			t.Fatalf("parameterized response Content-Type accepted: %v", got)
		}
	})
}

func TestHTTPResponseContentTypeErrorReportedOnce(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{Accepts: []string{"application/json"}, ContentTypes: []string{"application/json"}},
		Headers: openapispec.HeaderPolicy{
			Request:  []openapispec.HeaderDef{{Name: "Accept", Source: "client"}},
			Response: []openapispec.HeaderDef{{Name: "Content-Type", Source: "server"}},
		},
	}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("application/json", "text/plain"), policy)
	if n := strings.Count(strings.Join(c.errs, "\n"), "response.200[0].headers[0]: Content-Type text/plain is not in platform.protocol.http.response.headers[Content-Type].enum"); n != 1 {
		t.Fatalf("response Content-Type enum error count = %d, want 1: %v", n, c.errs)
	}
}

func TestHTTPHeaderEnumDiagnosticsSplitBetweenSchemaAndChecker(t *testing.T) {
	expected := []string{"application/json"}
	// 缺失 enum 是 checker 的业务必填约束，归 http-headers。
	c := &Checker{}
	c.checkHeaderEnum("x.yaml", "request Content-Type", openapispec.HeaderDef{Name: "Content-Type"}, expected, false)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[http-headers]") || !strings.Contains(got, "must declare enum") {
		t.Fatalf("missing enum not attributed to http-headers: %v", c.errs)
	}
	// 显式空列表由 meta 的 min_items: 1 报 schema.range，checker 不重复报。
	c = &Checker{}
	c.checkHeaderEnum("x.yaml", "request Content-Type", openapispec.HeaderDef{Name: "Content-Type", Enum: []string{}}, expected, false)
	if len(c.errs) != 0 {
		t.Fatalf("explicit empty enum must be left to schema.range, got %v", c.errs)
	}
	// 完全相同的重复值由 meta unique: true 报 schema.unique，checker 不重复报。
	c = &Checker{}
	c.checkHeaderEnum("x.yaml", "request Content-Type", openapispec.HeaderDef{Name: "Content-Type", Enum: []string{"application/json", "application/json"}}, expected, false)
	if len(c.errs) != 0 {
		t.Fatalf("exact duplicate enum must be left to schema.unique, got %v", c.errs)
	}
	// 仅大小写/空白不同的值 schema.unique 发现不了，由 checker 以 http-headers 补报。
	c = &Checker{}
	c.checkHeaderEnum("x.yaml", "request Content-Type", openapispec.HeaderDef{Name: "Content-Type", Enum: []string{"application/json", "Application/JSON"}}, expected, false)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[http-headers]") || !strings.Contains(got, "duplicate value application/json") {
		t.Fatalf("normalized duplicate not reported by http-headers: %v", c.errs)
	}
}

func TestHTTPHeaderNormalizeCascadeClassification(t *testing.T) {
	cases := map[string]bool{
		"post /account: Content-Type header requires value":                                                            true,
		"post /account: Content-Type application/json; charset=utf-8 does not match body.kind json (application/json)": true,
		"get /account: response 200 Content-Type text/plain does not match data.kind json (application/json)":          true,
		"post /account: Content-Type header declared without request body":                                             false,
		"post /account: request body requires Content-Type header":                                                     false,
		"get /account: response 200 data requires Content-Type header":                                                 false,
	}
	for msg, want := range cases {
		if got := isHTTPHeaderNormalizeDuplicate(msg); got != want {
			t.Fatalf("isHTTPHeaderNormalizeDuplicate(%q) = %v, want %v", msg, got, want)
		}
	}
}

func TestHTTPHeaderRegistryEnumErrorsAreNotDuplicated(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HeaderValues: openapispec.HeaderValues{Accepts: []string{"application/json"}, ContentTypes: []string{"application/json"}},
		Headers: openapispec.HeaderPolicy{
			Request: []openapispec.HeaderDef{
				{Name: "Accept", Source: "client", Enum: []string{"application/json"}},
				{Name: "Content-Type", Source: "client", Enum: []string{"application/json"}},
			},
			Response: []openapispec.HeaderDef{{Name: "Content-Type", Source: "server", Enum: []string{"application/json"}}},
		},
	}
	c := &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	c.checkHTTPHeaderRegistry("x.yaml", acceptDoc("application/json", "application/json; charset=utf-8"), policy)
	if len(c.errs) != 1 || !strings.Contains(c.errs[0], "[http-headers]") || !strings.Contains(c.errs[0], "is not in platform.protocol.http.response.headers[Content-Type].enum") {
		t.Fatalf("response enum violation must produce exactly one http-headers error: %v", c.errs)
	}
	c = &Checker{httpUsedRequestHeaders: map[string]bool{}, httpUsedResponseHeaders: map[string]bool{}}
	// request Accept 声明 type：只报固定 value 约束，不再级联“必须声明 value”/“响应不被接受”。
	op := map[string]any{
		"request":  map[string]any{"headers": []any{map[string]any{"name": "Accept", "type": "_types.basics.string"}}},
		"response": map[string]any{"204": []any{map[string]any{}}},
	}
	doc := map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{"get": op}}}}}
	c.checkHTTPHeaderRegistry("x.yaml", doc, policy)
	if len(c.errs) != 1 || !strings.Contains(c.errs[0], "Accept must declare a fixed value") {
		t.Fatalf("Accept type-only must produce exactly one http-headers error: %v", c.errs)
	}
}
