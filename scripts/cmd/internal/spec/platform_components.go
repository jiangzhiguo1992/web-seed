// platform_components.go 从 platform.protocol.http.response 派生平台级 OpenAPI 组件。
//
// 标准错误组件不再有独立契约：组件集合由 status_mapping_rules 决定，
// 错误信封与安全方案是平台固定协议常量。
package spec

import (
	"fmt"
	"net/http"
	"strings"
)

// PlatformOpenAPIVersion 是平台固定输出的 OpenAPI 版本。
const PlatformOpenAPIVersion = "3.1.0"

// defaultErrorCodeMin/Max 是没有声明码表区间时的平台兜底范围。
const (
	defaultErrorCodeMin = 10000
	defaultErrorCodeMax = 69999
)

// retryAfterStatuses 是需要 Retry-After 的锁定/限流/不可用状态。
var retryAfterStatuses = map[int]bool{423: true, 429: true, 503: true}

// PlatformHTTPComponents 返回生成 OpenAPI 所需的平台组件。
func PlatformHTTPComponents(policy HTTPPolicy) map[string]any {
	responses := map[string]any{}
	for status, rule := range policy.ErrorCodes.StatusMappingRules {
		name := rule.OpenAPIComponents
		if name == "" {
			continue
		}
		description := strings.TrimSpace(rule.When)
		if description == "" {
			description = http.StatusText(status)
		}
		if description == "" {
			description = fmt.Sprintf("HTTP %d", status)
		}
		response := map[string]any{
			"description": description,
			"content": map[string]any{
				"application/json": map[string]any{
					"schema": map[string]any{"$ref": "#/components/schemas/ApiErrorResponse"},
				},
			},
		}
		if retryAfterStatuses[status] {
			response["headers"] = map[string]any{
				"Retry-After": map[string]any{"$ref": "#/components/headers/RetryAfter"},
			}
		}
		responses[name] = response
	}

	minCode, maxCode := policy.CodeMin, policy.CodeMax
	if maxCode <= 0 {
		minCode, maxCode = defaultErrorCodeMin, defaultErrorCodeMax
	}

	return map[string]any{
		"schemas": map[string]any{
			"ApiErrorResponse": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []any{"code", "msg", "data"},
				"properties": map[string]any{
					"code": map[string]any{"type": "integer", "minimum": minCode, "maximum": maxCode},
					"msg":  map[string]any{"type": "string"},
					"data": map[string]any{"type": "null"},
				},
			},
		},
		"headers": map[string]any{
			"RetryAfter": map[string]any{
				"description": retryAfterDescription(policy),
				"schema":      map[string]any{"type": "string"},
			},
		},
		"responses": responses,
		"securitySchemes": map[string]any{
			"Bearer": map[string]any{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"},
		},
	}
}

func retryAfterDescription(policy HTTPPolicy) string {
	for _, header := range policy.Headers.Response {
		if strings.EqualFold(header.Name, "Retry-After") && strings.TrimSpace(header.Description) != "" {
			return header.Description
		}
	}
	return "423/429/503 必填；值为秒数或 HTTP-date"
}
