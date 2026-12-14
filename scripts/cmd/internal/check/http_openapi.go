// http_openapi.go 校验 platform.http.openapi 的文档级约定与平台组件对齐。
package check

import (
	"regexp"
	"strings"
)

func (c *Checker) checkHTTPOpenAPI(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	if policy.OpenAPI.Version != "3.1.0" {
		c.rulef("http-openapi", "%s: version must be 3.1.0", rel)
	}
	if policy.OpenAPI.ServersFrom != "platform.http.route.api.current" {
		c.rulef("http-openapi", "%s: servers.from must be platform.http.route.api.current", rel)
	}
	if policy.OpenAPI.ServersPath != "/<api_version>" {
		c.rulef("http-openapi", "%s: servers.path must be /<api_version>", rel)
	}
	naming := map[string]string{
		"schema":          policy.OpenAPI.NamingSchema,
		"response":        policy.OpenAPI.NamingResponse,
		"header":          policy.OpenAPI.NamingHeader,
		"security_scheme": policy.OpenAPI.NamingSecurityScheme,
	}
	for label, raw := range naming {
		re, err := regexp.Compile(raw)
		if err != nil || !strings.HasPrefix(raw, "^") || !strings.HasSuffix(raw, "$") {
			c.rulef("http-openapi", "%s: naming.%s must compile and be anchored", rel, label)
			continue
		}
		_ = re
	}
	components := asMapValue(policy.Components)
	if components == nil {
		c.rulef("http-openapi", "%s: components is required", rel)
		return
	}
	for section, raw := range components {
		names := asMapValue(raw)
		for name := range names {
			rawPattern := naming[sectionPattern(section)]
			if rawPattern == "" {
				continue
			}
			re, err := regexp.Compile(rawPattern)
			if err == nil && !re.MatchString(name) {
				c.rulef("http-openapi", "%s: components.%s.%s does not match %s", rel, section, name, rawPattern)
			}
		}
	}
	bearer := asMapValue(asMapValue(components["securitySchemes"])["Bearer"])
	if bearer == nil {
		c.rulef("http-openapi", "%s: components.securitySchemes.Bearer is required", rel)
	} else {
		if okType := componentType(bearer); okType != "http" {
			c.rulef("http-openapi", "%s: Bearer type must be http", rel)
		}
		if scheme, _ := bearer["scheme"].(string); scheme != "bearer" {
			c.rulef("http-openapi", "%s: Bearer scheme must be bearer", rel)
		}
		if format, _ := bearer["bearerFormat"].(string); format != "JWT" {
			c.rulef("http-openapi", "%s: Bearer bearerFormat must be JWT", rel)
		}
	}
	errorSchema := asMapValue(asMapValue(components["schemas"])["ApiErrorResponse"])
	if errorSchema == nil {
		c.rulef("http-openapi", "%s: components.schemas.ApiErrorResponse is required", rel)
	} else {
		if additional, ok := errorSchema["additionalProperties"].(bool); !ok || additional {
			c.rulef("http-openapi", "%s: ApiErrorResponse must be a closed object", rel)
		}
		required := lowerStringSet(toStrings(asList(errorSchema["required"])))
		for _, field := range []string{"code", "msg", "data"} {
			if !required[field] {
				c.rulef("http-openapi", "%s: ApiErrorResponse.required missing %s", rel, field)
			}
		}
		code := asMapValue(asMapValue(errorSchema["properties"])["code"])
		if minimum, ok := toInt(code["minimum"]); !ok || minimum != policy.CodeMin {
			c.rulef("http-openapi", "%s: ApiErrorResponse.code.minimum must be %d", rel, policy.CodeMin)
		}
		if maximum, ok := toInt(code["maximum"]); !ok || maximum != policy.CodeMax {
			c.rulef("http-openapi", "%s: ApiErrorResponse.code.maximum must be %d", rel, policy.CodeMax)
		}
		data := asMapValue(asMapValue(errorSchema["properties"])["data"])
		if data != nil {
			if componentType(data) != "null" {
				c.rulef("http-openapi", "%s: ApiErrorResponse.data must be null", rel)
			}
		}
	}
	retryAfter := asMapValue(asMapValue(components["headers"])["RetryAfter"])
	if retryAfter == nil {
		c.rulef("http-openapi", "%s: components.headers.RetryAfter is required", rel)
	} else if componentType(asMapValue(retryAfter["schema"])) != "string" {
		c.rulef("http-openapi", "%s: components.headers.RetryAfter.schema must be string", rel)
	}
	for status, rule := range policy.ErrorCodes.StatusMappingRules {
		name := rule.OpenAPIComponents
		response := asMapValue(asMapValue(components["responses"])[name])
		if response == nil {
			continue // http-response-components 报
		}
		if description, _ := response["description"].(string); strings.TrimSpace(description) == "" {
			c.rulef("http-openapi", "%s: components.responses.%s.description required", rel, name)
		}
		content := asMapValue(response["content"])
		media := asMapValue(content["application/json"])
		schema := asMapValue(media["schema"])
		if ref, _ := schema["$ref"].(string); ref != "#/components/schemas/ApiErrorResponse" {
			c.rulef("http-openapi", "%s: components.responses.%s must reference ApiErrorResponse", rel, name)
		}
		if status == 429 || status == 503 {
			if asMapValue(asMapValue(response["headers"])["Retry-After"]) == nil {
				c.rulef("http-openapi", "%s: components.responses.%s must declare Retry-After", rel, name)
			}
		}
	}
}

func sectionPattern(section string) string {
	switch section {
	case "schemas":
		return "schema"
	case "responses":
		return "response"
	case "headers":
		return "header"
	case "securitySchemes":
		return "security_scheme"
	case "parameters", "examples", "requestBodies", "links", "callbacks", "pathItems":
		return "schema"
	}
	return ""
}

func toStrings(raw []any) []string {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if value, ok := item.(string); ok {
			out = append(out, value)
		}
	}
	return out
}

func componentType(node map[string]any) string {
	if typ, _ := node["type"].(string); typ != "" {
		return typ
	}
	if typ, _ := node["json_type"].(string); typ != "" {
		return typ
	}
	return ""
}
