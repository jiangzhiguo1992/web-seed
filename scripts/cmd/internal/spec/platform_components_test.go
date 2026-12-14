package spec

import "testing"

func TestPlatformHTTPComponentsDeriveFromResponse(t *testing.T) {
	policy := HTTPPolicy{
		CodeMin: 1000,
		CodeMax: 1999,
		Headers: HeaderPolicy{Response: []HeaderDef{{Name: "Retry-After", Description: "423/429/503 必填"}}},
		ErrorCodes: ErrorCodePolicy{StatusMappingRules: map[int]StatusMappingRule{
			400: {When: "请求非法", OpenAPIComponents: "BadRequest"},
			423: {When: "认证锁定中", OpenAPIComponents: "Locked"},
			429: {When: "触发限流", OpenAPIComponents: "TooManyRequests"},
			503: {When: "服务不可用", OpenAPIComponents: "ServiceUnavailable"},
		}},
	}
	components := PlatformHTTPComponents(policy)
	responses := asMap(components["responses"])
	for _, name := range []string{"BadRequest", "Locked", "TooManyRequests", "ServiceUnavailable"} {
		if responses[name] == nil {
			t.Fatalf("missing response component %s", name)
		}
	}
	if responses["BadRequest"].(map[string]any)["description"] != "请求非法" {
		t.Fatalf("response description not derived from when: %v", responses["BadRequest"])
	}
	if asMap(asMap(responses["Locked"])["headers"])["Retry-After"] == nil {
		t.Fatalf("423 must declare Retry-After")
	}
	if asMap(asMap(responses["TooManyRequests"])["headers"])["Retry-After"] == nil {
		t.Fatalf("429 must declare Retry-After")
	}
	if asMap(asMap(responses["ServiceUnavailable"])["headers"])["Retry-After"] == nil {
		t.Fatalf("503 must declare Retry-After")
	}
	schema := asMap(asMap(components["schemas"])["ApiErrorResponse"])
	code := asMap(asMap(schema["properties"])["code"])
	if code["minimum"] != 1000 || code["maximum"] != 1999 {
		t.Fatalf("code bounds not derived: %v", code)
	}
	if asMap(asMap(components["securitySchemes"])["Bearer"])["scheme"] != "bearer" {
		t.Fatalf("Bearer security scheme missing")
	}
	if asMap(asMap(components["headers"])["RetryAfter"])["schema"] == nil {
		t.Fatalf("RetryAfter header missing")
	}
}

func TestPlatformHTTPComponentsFallbackCodeBounds(t *testing.T) {
	components := PlatformHTTPComponents(HTTPPolicy{})
	schema := asMap(asMap(components["schemas"])["ApiErrorResponse"])
	code := asMap(asMap(schema["properties"])["code"])
	if code["minimum"] != defaultErrorCodeMin || code["maximum"] != defaultErrorCodeMax {
		t.Fatalf("fallback code bounds = %v", code)
	}
}
