// Package spectest 提供契约测试夹具：把合并式 HTTP 策略文档拆分为
// request / response / route / middleware / openapi 五个单例契约。
//
// 仅用于测试；生产代码不依赖本包。
package spectest

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

func defaultRequestHeaders() []any {
	return []any{
		map[string]any{"name": "X-Request-Id", "source": "server", "cors": false, "description": "x"},
		map[string]any{"name": "Authorization", "source": "client", "cors": true, "description": "x"},
		map[string]any{"name": "Content-Type", "source": "client", "cors": true, "enum": []any{"application/json", "application/x-www-form-urlencoded", "multipart/form-data", "text/plain", "application/octet-stream"}, "description": "x"},
		map[string]any{"name": "Accept", "source": "client", "cors": true, "enum": []any{"application/json", "text/plain", "application/octet-stream"}, "description": "x"},
	}
}

func defaultResponseHeaders() []any {
	return []any{
		map[string]any{"name": "Content-Type", "source": "server", "cors": false, "enum": []any{"application/json", "text/plain", "application/octet-stream"}, "description": "x"},
		map[string]any{"name": "Location", "source": "server", "cors": false, "description": "x"},
		map[string]any{"name": "Retry-After", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "Deprecation", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "Sunset", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "X-RateLimit-Limit", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "X-RateLimit-Remaining", "source": "server", "cors": true, "description": "x"},
		map[string]any{"name": "X-RateLimit-Reset", "source": "server", "cors": true, "description": "x"},
	}
}

// loadMiddlewareChain 从实际契约读取默认 chain，避免测试夹具维护第二份中间件词表。
func loadMiddlewareChain(sourceRoot string) []any {
	path := filepath.Join(sourceRoot, "contracts/platform/protocol/http/middleware.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		panic(fmt.Sprintf("spectest: read middleware contract: %v", err))
	}
	var doc struct {
		Chain []any `yaml:"chain"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		panic(fmt.Sprintf("spectest: parse middleware contract: %v", err))
	}
	return doc.Chain
}

func defaultStatus() map[string]any {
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
		out[status] = map[string]any{"when": "x", "openapi_components": response}
	}
	return out
}

// WriteHTTPPolicy 把合并式 fixture 拆分写入新的 platform HTTP 契约文件。
// sourceRoot 是仓库根：fixture 未显式声明 chain 时读取实际的 middleware.yaml 契约。
// write 收到相对仓库根的路径与文件内容；测试用 writeCapFile/writeFixture 落盘。
func WriteHTTPPolicy(sourceRoot, legacy string, write func(rel, body string)) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(legacy), &doc); err != nil {
		panic(fmt.Sprintf("spectest: invalid fixture: %v", err))
	}

	requestDoc := map[string]any{}
	responseDoc := map[string]any{}
	requestDoc["header_values"] = map[string]any{
		"accepts": []any{
			map[string]any{"value": "application/json", "response_content_types": []any{"application/json"}},
			map[string]any{"value": "text/plain", "response_content_types": []any{"text/plain"}},
			map[string]any{"value": "application/octet-stream", "response_content_types": []any{"application/octet-stream"}},
		},
		"content-types": []any{
			map[string]any{"value": "application/json", "kind": "json"},
			map[string]any{"value": "application/x-www-form-urlencoded", "kind": "form"},
			map[string]any{"value": "multipart/form-data", "kind": "multipart"},
			map[string]any{"value": "text/plain", "kind": "text"},
			map[string]any{"value": "application/octet-stream", "kind": "binary"},
		},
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
		headers["transport"] = []any{"Connection", "Content-Length", "Expect", "Keep-Alive", "Transfer-Encoding", "Host", "User-Agent"}
	}
	if value, ok := doc["forbidden"]; ok {
		headers["forbidden"] = value
	}
	if _, ok := headers["forbidden"]; !ok {
		headers["forbidden"] = []any{"Cookie", "Set-Cookie", "X-Forwarded-For", "X-Real-IP"}
	}
	requestDoc["headers"] = headers["request"]
	requestDoc["transport"] = headers["transport"]
	requestDoc["forbidden"] = headers["forbidden"]
	responseDoc["headers"] = headers["response"]

	statusRules := defaultStatus()
	codeMapping := map[string]any{}
	ranges := map[string]any{}
	codes := map[string]any{}
	fallback := "platform.errors.base.errors.COMMON_INTERNAL"
	wireMappings := map[string]any{}
	if raw, ok := asMap(doc["error_codes"]); ok {
		if status, ok := asMap(raw["status"]); ok {
			for key, value := range status {
				statusRules[key] = value
			}
		}
		if explicit, ok := asMap(raw["code_biz_ranges"]); ok {
			for module, bounds := range explicit {
				ranges[module] = bounds
			}
		}
		if rawErrors, ok := asMap(raw["errors"]); ok {
			for id, rawItem := range rawErrors {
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
	responseDoc["status"] = statusRules
	responseDoc["codes"] = codeMapping
	responseDoc["errors"] = codes
	responseDoc["wire_mapping_fallback"] = fallback
	responseDoc["wire_mappings"] = wireMappings

	middlewareDoc := map[string]any{}
	if value, ok := doc["chain"]; ok {
		middlewareDoc["chain"] = value
	}
	if _, ok := middlewareDoc["chain"]; !ok {
		middlewareDoc["chain"] = loadMiddlewareChain(sourceRoot)
	}

	files := map[string]map[string]any{
		"request": requestDoc, "response": responseDoc,
		"middleware": middlewareDoc,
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
	if len(parts) != 5 || parts[0] != "platform" || parts[1] != "errors" || parts[3] != "errors" {
		return ""
	}
	return parts[2]
}
