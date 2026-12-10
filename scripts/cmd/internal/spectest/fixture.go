// Package spectest 提供契约测试夹具：把旧的合并式 HTTP 策略文档拆分到 8 个单例契约。
//
// 仅用于测试；生产代码不依赖本包。
package spectest

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

func defaultRequestHeaders() []any {
	return []any{
		map[string]any{"name": "Authorization", "source": "auth", "cors": true, "description": "x"},
		map[string]any{"name": "Content-Type", "source": "body", "cors": true, "description": "x"},
		map[string]any{"name": "Accept", "source": "client", "cors": true, "description": "x"},
	}
}

func defaultResponseHeaders() []any {
	return []any{
		map[string]any{"name": "Content-Type", "source": "body", "cors": false, "description": "x"},
		map[string]any{"name": "Location", "source": "server", "cors": false, "description": "x"},
		map[string]any{"name": "Retry-After", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "Deprecation", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "Sunset", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "X-RateLimit-Limit", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "X-RateLimit-Remaining", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "X-RateLimit-Reset", "source": "server", "cors": true, "description": "x"},
	}
}

func defaultChain() []any {
	names := []string{"request_id", "problem_writer", "real_ip", "access_log", "recoverer", "security_headers", "cors", "body_limit", "timeout", "authentication", "authorization", "rate_limit", "request_validation"}
	out := make([]any, 0, len(names))
	for _, name := range names {
		out = append(out, map[string]any{"name": name, "description": name})
	}
	return out
}

func defaultResponses() map[string]any {
	return map[string]any{
		"400": "BadRequest", "401": "Unauthorized", "403": "Forbidden", "404": "NotFound",
		"405": "MethodNotAllowed", "409": "Conflict", "410": "Gone", "413": "PayloadTooLarge",
		"415": "UnsupportedMediaType", "422": "UnprocessableEntity", "423": "Locked",
		"429": "TooManyRequests", "500": "Internal", "503": "ServiceUnavailable",
	}
}

// WriteHTTPPolicy 把旧式合并 fixture 拆分写入新的 platform HTTP 契约文件。
// write 收到相对仓库根的路径与文件内容；测试用 writeCapFile/writeFixture 落盘。
func WriteHTTPPolicy(legacy string, write func(rel, body string)) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(legacy), &doc); err != nil {
		panic(fmt.Sprintf("spectest: invalid fixture: %v", err))
	}
	wire := map[string]any{}
	for _, key := range []string{"response", "envelope", "status_codes", "error_responses", "body_types", "pagination"} {
		if value, ok := doc[key]; ok {
			wire[key] = value
		}
	}
	errorsDoc := map[string]any{}
	hasErrorCodes := false
	if raw, ok := doc["error_codes"]; ok {
		hasErrorCodes = true
		if block, ok := raw.(map[string]any); ok {
			for key, value := range block {
				errorsDoc[key] = value
			}
		}
	}
	if _, ok := errorsDoc["internal_fallback"]; !ok && hasErrorCodes {
		errorsDoc["internal_fallback"] = "platform.errors.base.COMMON_INTERNAL"
	}
	if value, ok := doc["responses"]; ok {
		errorsDoc["responses"] = value
	} else if _, ok := errorsDoc["responses"]; !ok {
		errorsDoc["responses"] = defaultResponses()
	}
	if hasErrorCodes {
		envelope, _ := wire["envelope"].(map[string]any)
		if envelope == nil {
			envelope = map[string]any{}
			wire["envelope"] = envelope
		}
		if _, ok := envelope["success_code"]; !ok {
			envelope["success_code"] = 0
		}
		if _, ok := envelope["code_min"]; !ok {
			envelope["code_min"] = 1000
		}
		if _, ok := envelope["code_max"]; !ok {
			envelope["code_max"] = 9999
		}
		if _, ok := envelope["code_source"]; !ok {
			envelope["code_source"] = "platform.http.errors"
		}
	}
	if _, ok := wire["body_types"]; !ok {
		wire["body_types"] = map[string]any{
			"json": "application/json", "form": "application/x-www-form-urlencoded",
			"multipart": "multipart/form-data", "text": "text/plain", "binary": "application/octet-stream",
		}
	}
	if _, ok := wire["status_codes"]; !ok {
		wire["status_codes"] = map[string]any{
			"success":         []any{200, 201, 202, 204},
			"client_error":    []any{400, 401, 403, 404, 405, 409, 410, 413, 415, 422, 423, 429},
			"server_error":    []any{500, 502, 503, 504},
			"forbidden_usage": []any{"200 for errors"},
		}
	}
	if _, ok := wire["error_responses"]; !ok {
		wire["error_responses"] = map[string]any{
			"always": []any{400, 405, 429, 500, 503}, "secured": []any{401, 403},
			"body": []any{413, 415}, "deprecated": []any{410},
		}
	}
	if _, ok := wire["pagination"]; !ok {
		wire["pagination"] = map[string]any{
			"style": "offset",
			"request": []any{
				map[string]any{"name": "offset", "in": "query", "required": false, "type": "_types.customs.page_offset"},
				map[string]any{"name": "limit", "in": "query", "required": false, "type": "_types.customs.page_limit"},
			},
			"response": map[string]any{"page_suffix": "Page", "fields": []any{"items", "offset", "limit", "has_more"}},
		}
	}
	headers := map[string]any{}
	if value, ok := doc["transport_headers"]; ok {
		headers["transport"] = value
	}
	if value, ok := doc["headers"]; ok {
		headers["request"] = nil
		headers["response"] = nil
		if block, ok := value.(map[string]any); ok {
			if request, ok := block["request"]; ok {
				headers["request"] = request
			}
			if response, ok := block["response"]; ok {
				headers["response"] = response
			}
		}
	}
	if value, ok := doc["request_id"]; ok {
		headers["request_id"] = value
	}
	if _, ok := headers["request"]; !ok || headers["request"] == nil {
		headers["request"] = defaultRequestHeaders()
	}
	if _, ok := headers["response"]; !ok || headers["response"] == nil {
		headers["response"] = defaultResponseHeaders()
	}
	if _, ok := headers["transport"]; !ok {
		headers["transport"] = []any{"Connection", "Content-Length", "Expect", "Keep-Alive", "Transfer-Encoding"}
	}
	if _, ok := headers["forbidden"]; !ok {
		headers["forbidden"] = []any{"Host", "Cookie", "Set-Cookie", "X-Forwarded-For", "X-Real-IP"}
	}
	if _, ok := headers["request_id"]; !ok {
		headers["request_id"] = map[string]any{"source": "server", "header": "X-Request-Id", "echo": false, "log_field": "request_id"}
	}
	security := map[string]any{}
	for _, key := range []string{"https", "cors", "security_headers", "csrf", "xss"} {
		if value, ok := doc[key]; ok {
			security[key] = value
		}
	}
	middleware := map[string]any{}
	for _, key := range []string{"chain", "auth", "authorization", "rate_limit", "timeouts", "limits"} {
		if value, ok := doc[key]; ok {
			middleware[key] = value
		}
	}
	if _, ok := middleware["chain"]; !ok {
		middleware["chain"] = defaultChain()
	}
	if _, ok := middleware["auth"]; !ok {
		middleware["auth"] = map[string]any{
			"scheme": "Bearer", "header": "Authorization", "security_scheme": "Bearer",
			"injected_params": []any{"account_id", "access_token"},
		}
	}
	if _, ok := middleware["authorization"]; !ok {
		middleware["authorization"] = map[string]any{"binding_source": "platform.security.access", "deny_by_default": true}
	}
	if _, ok := middleware["rate_limit"]; !ok {
		middleware["rate_limit"] = map[string]any{
			"algorithm": "sliding_window", "key_by": []any{"ip", "account"}, "fail_open": false,
			"headers": []any{"Retry-After", "X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset"},
			"error":   "platform.errors.base.COMMON_RATE_LIMITED",
		}
	}
	if _, ok := middleware["timeouts"]; !ok {
		middleware["timeouts"] = map[string]any{
			"server_read_header": "5s", "server_read": "15s", "server_write": "30s",
			"server_idle": "60s", "handler": "10s", "external_call": "3s",
		}
	}
	if _, ok := middleware["limits"]; !ok {
		middleware["limits"] = map[string]any{"max_body_bytes": 1048576, "max_upload_bytes": 10485760, "max_header_bytes": 16384}
	}
	routing := map[string]any{}
	for _, key := range []string{"path", "mount", "methods", "access", "overview"} {
		if value, ok := doc[key]; ok {
			routing[key] = value
		}
	}
	if _, ok := routing["path"]; !ok {
		routing["path"] = map[string]any{"case": "lower", "separator": "-", "trailing_slash": false, "segment": "^[a-z0-9]+(-[a-z0-9]+)*$", "parameter": "^[a-z][a-z0-9_]*$"}
	}
	if _, ok := routing["mount"]; !ok {
		routing["mount"] = map[string]any{"version_prefix": "forbidden", "client_segment": "paths"}
	}
	if _, ok := routing["methods"]; !ok {
		routing["methods"] = map[string]any{
			"get":    map[string]any{"body": false, "statuses": []any{200, 204}},
			"post":   map[string]any{"body": true, "statuses": []any{200, 201, 202, 204}},
			"put":    map[string]any{"body": true, "statuses": []any{200, 204}},
			"patch":  map[string]any{"body": true, "statuses": []any{200, 204}},
			"delete": map[string]any{"body": false, "statuses": []any{204}},
		}
	}
	if _, ok := routing["access"]; !ok {
		routing["access"] = map[string]any{"binding_source": "platform.security.access", "deny_by_default": true}
	}
	if _, ok := routing["overview"]; !ok {
		routing["overview"] = map[string]any{"generated": "docs/contracts/generated/http-routes.md", "columns": []any{"method", "path", "service", "owner", "auth", "permissions", "audit", "rate_limit", "success", "errors", "deprecated"}}
	}
	versioning := map[string]any{}
	for _, key := range []string{"api", "contract", "compatibility", "deprecation", "detection"} {
		if value, ok := doc[key]; ok {
			versioning[key] = value
		}
	}
	openapi := map[string]any{}
	if value, ok := doc["components"]; ok {
		openapi["components"] = value
	} else {
		openapi["components"] = map[string]any{
			"securitySchemes": map[string]any{"Bearer": map[string]any{"json_type": "http", "scheme": "bearer", "bearerFormat": "JWT"}},
		}
	}
	files := map[string]map[string]any{
		"wire": wire, "errors": errorsDoc, "headers": headers, "middleware": middleware,
		"security": security, "routing": routing, "versioning": versioning, "openapi": openapi,
	}
	for name, content := range files {
		b, err := yaml.Marshal(content)
		if err != nil {
			panic(fmt.Sprintf("spectest: marshal %s: %v", name, err))
		}
		write("contracts/platform/protocol/http/"+name+".yaml", string(b))
	}
	if clients, ok := doc["clients"]; ok {
		registry := map[string]any{}
		if list, ok := clients.([]any); ok {
			for _, raw := range list {
				registry[fmt.Sprint(raw)] = map[string]any{}
			}
		}
		b, _ := yaml.Marshal(map[string]any{"clients": registry})
		write("contracts/platform/registry.yaml", string(b))
	}
}
