// Package spectest 提供契约测试夹具：把合并式 HTTP 策略文档拆分为
// request / response / route / middleware / openapi 五个单例契约。
//
// 仅用于测试；生产代码不依赖本包。
package spectest

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

func defaultRequestHeaders() []any {
	return []any{
		map[string]any{"name": "X-Request-Id", "source": "server", "cors": false, "description": "x"},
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

func defaultStatusMappingRules() map[string]any {
	names := map[string]string{
		"400": "BadRequest", "401": "Unauthorized", "403": "Forbidden", "404": "NotFound",
		"405": "MethodNotAllowed", "409": "Conflict", "410": "Gone", "413": "PayloadTooLarge",
		"415": "UnsupportedMediaType", "422": "UnprocessableEntity", "423": "Locked",
		"429": "TooManyRequests", "500": "Internal", "503": "ServiceUnavailable",
	}
	out := map[string]any{}
	for _, status := range []string{"200", "201", "202", "204"} {
		out[status] = map[string]any{"when": "x"}
	}
	for status, response := range names {
		out[status] = map[string]any{"when": "x", "response": response}
	}
	return out
}

// WriteHTTPPolicy 把合并式 fixture 拆分写入新的 platform HTTP 契约文件。
// write 收到相对仓库根的路径与文件内容；测试用 writeCapFile/writeFixture 落盘。
func WriteHTTPPolicy(legacy string, write func(rel, body string)) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(legacy), &doc); err != nil {
		panic(fmt.Sprintf("spectest: invalid fixture: %v", err))
	}

	legacyPagination, _ := asMap(doc["pagination"])
	requestDoc := map[string]any{}
	responseDoc := map[string]any{}

	for _, key := range []string{"response", "body_types"} {
		if value, ok := doc[key]; ok {
			responseDoc[key] = value
		}
	}
	envelope := map[string]any{"success_code": 0}
	if raw, ok := asMap(doc["envelope"]); ok {
		if value, exists := raw["success_code"]; exists {
			envelope["success_code"] = value
		}
	}
	responseDoc["envelope"] = envelope
	if _, ok := responseDoc["body_types"]; !ok {
		responseDoc["body_types"] = map[string]any{
			"json": "application/json", "form": "application/x-www-form-urlencoded",
			"multipart": "multipart/form-data", "text": "text/plain", "binary": "application/octet-stream",
		}
	}
	if _, ok := responseDoc["response"]; !ok {
		responseDoc["response"] = map[string]any{"empty_status": 204}
	}
	if value, ok := doc["error_responses"]; ok {
		responseDoc["error_responses"] = value
	} else {
		responseDoc["error_responses"] = map[string]any{
			"always": []any{400, 405, 429, 500, 503}, "secured": []any{401, 403},
			"body": []any{413, 415}, "deprecated": []any{410},
		}
	}
	if value, ok := legacyPagination["style"]; ok {
		requestDoc["pagination"] = map[string]any{"style": value}
		if request, ok := legacyPagination["request"]; ok {
			requestDoc["pagination"].(map[string]any)["request"] = request
		}
	} else {
		requestDoc["pagination"] = map[string]any{
			"style": "offset",
			"request": []any{
				map[string]any{"name": "offset", "in": "query", "required": false, "type": "_types.customs.page_offset"},
				map[string]any{"name": "limit", "in": "query", "required": false, "type": "_types.customs.page_limit"},
			},
		}
	}
	if response, ok := legacyPagination["response"]; ok {
		responseDoc["pagination"] = map[string]any{"response": response}
	} else {
		responseDoc["pagination"] = map[string]any{
			"response": map[string]any{"page_suffix": "Page", "fields": []any{"items", "offset", "limit", "has_more"}},
		}
	}

	headers := map[string]any{}
	if value, ok := doc["transport_headers"]; ok {
		headers["transport"] = value
	}
	if value, ok := doc["headers"]; ok {
		if block, ok := value.(map[string]any); ok {
			if request, ok := block["request"]; ok {
				headers["request"] = request
			}
			if response, ok := block["response"]; ok {
				headers["response"] = response
			}
		}
	}
	if _, ok := headers["request"]; !ok {
		headers["request"] = defaultRequestHeaders()
	}
	if _, ok := headers["response"]; !ok {
		headers["response"] = defaultResponseHeaders()
	}
	if _, ok := headers["transport"]; !ok {
		headers["transport"] = []any{"Connection", "Content-Length", "Expect", "Keep-Alive", "Transfer-Encoding"}
	}
	if value, ok := doc["forbidden"]; ok {
		headers["forbidden"] = value
	}
	if _, ok := headers["forbidden"]; !ok {
		headers["forbidden"] = []any{"Host", "Cookie", "Set-Cookie", "X-Forwarded-For", "X-Real-IP"}
	}
	requestDoc["headers"] = headers["request"]
	requestDoc["transport"] = headers["transport"]
	requestDoc["forbidden"] = headers["forbidden"]
	responseDoc["headers"] = headers["response"]

	statusRules := defaultStatusMappingRules()
	codeMapping := map[string]any{}
	ranges := map[string]any{}
	codes := map[string]any{}
	fallback := "platform.errors.base.COMMON_INTERNAL"
	wireMappings := map[string]any{}
	if raw, ok := asMap(doc["error_codes"]); ok {
		if status, ok := asMap(raw["code_mapping_rules"]); ok {
			for key, value := range status {
				statusRules[key] = value
			}
		}
		if explicit, ok := asMap(raw["code_biz_ranges"]); ok {
			for module, bounds := range explicit {
				ranges[module] = bounds
			}
		}
		if rawCodes, ok := asMap(raw["codes"]); ok {
			for id, rawItem := range rawCodes {
				item, _ := asMap(rawItem)
				biz, _ := intValue(item["biz_code"])
				if biz == 0 {
					biz, _ = intValue(item["code"])
				}
				status, _ := intValue(item["status"])
				codes[id] = map[string]any{"code": biz, "status": status}
			}
		}
		if value, ok := raw["wire_mapping_fallback"]; ok {
			fallback = fmt.Sprint(value)
		}
		if mappings, ok := asMap(raw["wire_mappings"]); ok {
			wireMappings = mappings
		}
	}
	// 从 codes 反推模块码表与缺失区间。
	moduleCodes := map[string][]map[string]any{}
	for id, rawItem := range codes {
		item, _ := asMap(rawItem)
		biz, _ := intValue(item["code"])
		module := errorModule(id)
		if module == "" || biz == 0 {
			continue
		}
		moduleCodes[module] = append(moduleCodes[module], map[string]any{"code": biz, "description": "x"})
	}
	for module, items := range moduleCodes {
		sort.Slice(items, func(i, j int) bool {
			a, _ := intValue(items[i]["code"])
			b, _ := intValue(items[j]["code"])
			return a < b
		})
		if _, ok := ranges[module]; !ok {
			first, _ := intValue(items[0]["code"])
			last, _ := intValue(items[len(items)-1]["code"])
			ranges[module] = map[string]any{"min": first, "max": last}
		}
		codeMapping[module] = map[string]any{"ranges": ranges[module], "codes": items}
	}
	responseDoc["status_mapping_rules"] = statusRules
	responseDoc["code_mapping_rules"] = codeMapping
	responseDoc["codes"] = codes
	responseDoc["wire_mapping_fallback"] = fallback
	responseDoc["wire_mappings"] = wireMappings

	routeDoc := map[string]any{}
	for _, key := range []string{"path", "mount", "methods", "access", "overview", "api", "contract", "compatibility", "deprecation", "detection"} {
		if value, ok := doc[key]; ok {
			routeDoc[key] = value
		}
	}
	if _, ok := routeDoc["path"]; !ok {
		routeDoc["path"] = map[string]any{"case": "lower", "separator": "-", "trailing_slash": false, "segment": "^[a-z0-9]+(-[a-z0-9]+)*$", "parameter": "^[a-z][a-z0-9_]*$"}
	}
	if _, ok := routeDoc["mount"]; !ok {
		routeDoc["mount"] = map[string]any{"version_prefix": "forbidden", "client_segment": "paths"}
	}
	if _, ok := routeDoc["methods"]; !ok {
		routeDoc["methods"] = map[string]any{
			"get":    map[string]any{"body": false, "statuses": []any{200, 204}},
			"post":   map[string]any{"body": true, "statuses": []any{200, 201, 202, 204}},
			"put":    map[string]any{"body": true, "statuses": []any{200, 204}},
			"patch":  map[string]any{"body": true, "statuses": []any{200, 204}},
			"delete": map[string]any{"body": false, "statuses": []any{204}},
		}
	}
	if _, ok := routeDoc["access"]; !ok {
		routeDoc["access"] = map[string]any{"binding_source": "platform.security.access", "deny_by_default": true}
	}
	if _, ok := routeDoc["overview"]; !ok {
		routeDoc["overview"] = map[string]any{"generated": "docs/contracts/generated/http-routes.md", "columns": []any{"method", "path", "service", "owner", "auth", "permissions", "audit", "rate_limit", "success", "errors", "deprecated"}}
	}
	if _, ok := routeDoc["api"]; !ok {
		routeDoc["api"] = map[string]any{
			"scheme": "url_major", "current": "v1", "supported": []any{"v1"},
			"stability_levels": []any{map[string]any{"level": "stable", "note": "x"}},
		}
	}

	middlewareDoc := map[string]any{}
	for _, key := range []string{"chain", "auth", "authorization", "rate_limit", "timeouts", "limits", "https", "cors", "security_headers", "csrf", "xss"} {
		if value, ok := doc[key]; ok {
			middlewareDoc[key] = value
		}
	}
	if _, ok := middlewareDoc["chain"]; !ok {
		middlewareDoc["chain"] = defaultChain()
	}
	if _, ok := middlewareDoc["auth"]; !ok {
		middlewareDoc["auth"] = map[string]any{
			"scheme": "Bearer", "header": "Authorization", "security_scheme": "Bearer",
			"injected_params": []any{"account_id", "access_token"},
		}
	}
	if _, ok := middlewareDoc["authorization"]; !ok {
		middlewareDoc["authorization"] = map[string]any{"binding_source": "platform.security.access", "deny_by_default": true}
	}
	if _, ok := middlewareDoc["rate_limit"]; !ok {
		middlewareDoc["rate_limit"] = map[string]any{
			"algorithm": "sliding_window", "key_by": []any{"ip", "account"}, "fail_open": false,
			"headers": []any{"Retry-After", "X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset"},
			"error":   "platform.errors.base.COMMON_RATE_LIMITED",
		}
	}
	if _, ok := middlewareDoc["timeouts"]; !ok {
		middlewareDoc["timeouts"] = map[string]any{
			"server_read_header": "5s", "server_read": "15s", "server_write": "30s",
			"server_idle": "60s", "handler": "10s", "external_call": "3s",
		}
	}
	if _, ok := middlewareDoc["limits"]; !ok {
		middlewareDoc["limits"] = map[string]any{"max_body_bytes": 1048576, "max_upload_bytes": 10485760, "max_header_bytes": 16384}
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
		"request": requestDoc, "response": responseDoc, "route": routeDoc,
		"middleware": middlewareDoc, "openapi": openapi,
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

func asMap(v any) (map[string]any, bool) {
	switch value := v.(type) {
	case map[string]any:
		return value, true
	case map[any]any:
		out := map[string]any{}
		for key, child := range value {
			out[fmt.Sprint(key)] = child
		}
		return out, true
	}
	return nil, false
}

func intValue(v any) (int, bool) {
	switch value := v.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	case string:
		if value == "" {
			return 0, false
		}
		var n int
		if _, err := fmt.Sscanf(value, "%d", &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

func errorModule(id string) string {
	parts := strings.Split(id, ".")
	if len(parts) != 4 || parts[0] != "platform" || parts[1] != "errors" {
		return ""
	}
	return parts[2]
}
