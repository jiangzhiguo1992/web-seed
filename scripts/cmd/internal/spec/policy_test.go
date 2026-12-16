package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePolicyFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	names := []string{"request", "response", "route", "middleware", "openapi"}
	for _, name := range names {
		body := "{}\n"
		if files[name] != "" {
			body = files[name]
		}
		if name == "request" {
			if strings.TrimSpace(body) == "{}" {
				body = ""
			}
			if !strings.Contains(body, "header_values:") {
				body += `header_values:
  accepts:
    - { value: application/json, response_content_types: [ application/json ] }
    - { value: text/plain, response_content_types: [ text/plain ] }
    - { value: application/octet-stream, response_content_types: [ application/octet-stream ] }
  content-types:
    - { value: application/json, kind: json }
    - { value: application/x-www-form-urlencoded, kind: form }
    - { value: multipart/form-data, kind: multipart }
    - { value: text/plain, kind: text }
    - { value: application/octet-stream, kind: binary }
`
			}
		}
		path := filepath.Join(root, "contracts/platform/protocol/http", name+".yaml")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if files["registry"] != "" {
		path := filepath.Join(root, "contracts/platform/registry.yaml")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(files["registry"]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadHTTPPolicy(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"request": "transport: [Connection, Content-Length, Expect]\n",
		"response": `envelope: { success_code: 0 }
status_mapping_rules:
  201: { when: "created" }
  400: { when: "bad", openapi_components: BadRequest }
  401: { when: "unauthorized", openapi_components: Unauthorized }
  413: { when: "large", openapi_components: PayloadTooLarge }
  410: { when: "gone", openapi_components: Gone }
  500: { when: "internal", openapi_components: Internal }
error_responses:
  always: [400, 500]
  secured: [401]
  body: [413]
  deprecated: [410]
body_types:
  json: application/json
  text: text/plain
`,
		"registry": "clients: { admin: {}, user: {} }\n",
	})
	policy, err := LoadHTTPPolicy(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(policy.Clients) != 2 || policy.Clients[0] != "admin" {
		t.Fatalf("clients = %v", policy.Clients)
	}
	if len(policy.TransportHeaders) != 3 || policy.TransportHeaders[2] != "Expect" {
		t.Fatalf("transport_headers = %v", policy.TransportHeaders)
	}
	if len(policy.BodyTypes) != 5 || policy.BodyTypes["json"] != "application/json" {
		t.Fatalf("body_types = %v", policy.BodyTypes)
	}
	if policy.ErrorSuccessCode != 0 {
		t.Fatalf("success code = %d", policy.ErrorSuccessCode)
	}
}

func TestLoadHTTPPolicyWireMappings(t *testing.T) {
	root := t.TempDir()
	response := func(extra string) string {
		return `status_mapping_rules:
  503: { when: "unavailable", openapi_components: ServiceUnavailable }
code_mapping_rules:
  base:
    ranges: { min: 10000, max: 19999 }
    codes: [ { code: 10010, description: "x" } ]
codes:
  platform.errors.base.errors.COMMON_UNAVAILABLE: { code: 10010, status: 503 }
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
wire_mappings:
` + extra
	}
	writePolicyFixture(t, root, map[string]string{
		"response": response(`  platform.errors.base.errors.COMMON_UNAVAILABLE:
    - platform.errors.system.errors.INFRA_DB_UNAVAILABLE
`),
	})
	policy, err := LoadHTTPPolicy(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.ErrorCodes.WireMappings["platform.errors.base.errors.COMMON_UNAVAILABLE"]; len(got) != 1 || got[0] != "platform.errors.system.errors.INFRA_DB_UNAVAILABLE" {
		t.Fatalf("wire mappings = %v", policy.ErrorCodes.WireMappings)
	}
	if name, ok := policy.ResponseName(503); !ok || name != "ServiceUnavailable" {
		t.Fatalf("response name = %q, %v", name, ok)
	}
	writePolicyFixture(t, root, map[string]string{
		"response": response(`  platform.errors.base.errors.COMMON_UNAVAILABLE:
    - platform.errors.system.errors.INFRA_DB_UNAVAILABLE
  platform.errors.base.errors.COMMON_INTERNAL:
    - platform.errors.system.errors.INFRA_DB_UNAVAILABLE
`),
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "mapped to both") {
		t.Fatalf("duplicate wire mapping not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyAcceptsBizRanges(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": `status_mapping_rules:
  200: { when: "ok" }
code_mapping_rules:
  base:
    ranges: { min: 10000, max: 19999 }
    codes: [ ]
  account:
    ranges: { min: 20000, max: 29999 }
    codes: [ ]
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err != nil {
		t.Fatalf("valid biz ranges rejected: %v", err)
	}
}

func TestLoadHTTPPolicyRejectsInvalidBizRange(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": `status_mapping_rules:
  200: { when: "ok" }
code_mapping_rules:
  common:
    ranges: { min: 20000, max: 19999 }
    codes: [ ]
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "max must be >= min") {
		t.Fatalf("invalid biz range not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyRejectsOverlappingRanges(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": `status_mapping_rules:
  200: { when: "ok" }
code_mapping_rules:
  base:
    ranges: { min: 10000, max: 19999 }
    codes: [ ]
  account:
    ranges: { min: 15000, max: 24999 }
    codes: [ ]
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Fatalf("overlapping ranges not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyRejectsStatusRuleWithoutOpenAPIComponents(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": `status_mapping_rules:
  500: { when: "internal" }
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "requires openapi_components") {
		t.Fatalf("missing openapi_components not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyReservedCodes(t *testing.T) {
	response := func(reserved string) string {
		return `status_mapping_rules:
  409: { when: "conflict", openapi_components: Conflict }
code_mapping_rules:
  base:
    ranges: { min: 10000, max: 19999 }
    codes: [ { code: 10001, description: "x" } ]
` + reserved + `
codes:
  platform.errors.base.errors.COMMON_CONFLICT: { code: 10001, status: 409 }
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`
	}
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": response(`    reserved: [ { code: 10002, description: "retired" } ]`),
	})
	policy, err := LoadHTTPPolicy(root)
	if err != nil {
		t.Fatal(err)
	}
	reserved := policy.ErrorCodes.CodeMappingRules.Reserved["base"]
	if len(reserved) != 1 || reserved[0].Code != 10002 || reserved[0].Description != "retired" {
		t.Fatalf("reserved = %v", reserved)
	}
	for _, tc := range []struct {
		name      string
		reserved  string
		wantError string
	}{
		{"missing description", `    reserved: [ { code: 10002 } ]`, "requires description"},
		{"outside range", `    reserved: [ { code: 20001, description: "x" } ]`, "outside range"},
		{"duplicate", `    reserved: [ { code: 10002, description: "x" }, { code: 10002, description: "y" } ]`, "duplicated"},
		{"active code", `    reserved: [ { code: 10001, description: "x" } ]`, "collides with an active code"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writePolicyFixture(t, root, map[string]string{"response": response(tc.reserved)})
			if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("want %q, got %v", tc.wantError, err)
			}
		})
	}
}

func TestLoadHTTPPolicyValidatesTransportHeaders(t *testing.T) {
	for _, tc := range []struct {
		name      string
		headers   string
		wantError string
	}{
		{"invalid token", "[Connection, \"Bad Header\"]", "invalid header token"},
		{"duplicate case insensitive", "[Connection, connection]", "duplicate header"},
		{"empty name", "[Connection, \"\"]", "invalid header token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writePolicyFixture(t, root, map[string]string{
				"request": "transport: " + tc.headers + "\n",
			})
			_, err := LoadHTTPPolicy(root)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("want %q, got %v", tc.wantError, err)
			}
		})
	}
}

func TestLoadHTTPPolicyHeaderValues(t *testing.T) {
	response := "status_mapping_rules: { 200: { when: \"ok\" } }\n"
	base := `  content-types:
    - { value: application/json, kind: json }
`
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": response,
		"request":  "header_values:\n  accepts:\n    - { value: application/xml, response_content_types: [ application/json ] }\n" + base,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "not declared in content-types") {
		t.Fatalf("invalid accepts not rejected: %v", err)
	}
	root = t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": response,
		"request":  "header_values:\n  accepts:\n    - { value: application/json, response_content_types: [ application/xml ] }\n" + base,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "not declared in content-types") {
		t.Fatalf("invalid content type accepted: %v", err)
	}
	root = t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": response,
		"request":  "header_values:\n  accepts:\n    - { value: application/json, response_content_types: [ application/json ] }\n    - { value: application/json, response_content_types: [ application/json ] }\n" + base,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "duplicate value") {
		t.Fatalf("duplicate accepts not rejected: %v", err)
	}
	root = t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": response,
		"request":  "header_values:\n  accepts:\n    - { value: application/json, response_content_types: [ application/json ] }\n  content-types:\n    - { value: application/json, kind: json }\n    - { value: text/plain, kind: json }\n",
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "maps to both") {
		t.Fatalf("duplicate kind mapping not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyAllowsFiveDigitPlusCodes(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"response": `status_mapping_rules:
  409: { when: "conflict", openapi_components: Conflict }
code_mapping_rules:
  base:
    ranges: { min: 1000000, max: 1009999 }
    codes: [ { code: 1000001, description: "x" } ]
  account:
    ranges: { min: 1010000, max: 1019999 }
    codes: [ ]
codes:
  platform.errors.base.errors.COMMON_CONFLICT: { code: 1000001, status: 409 }
wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`,
	})
	policy, err := LoadHTTPPolicy(root)
	if err != nil {
		t.Fatalf("five-digit-plus ranges rejected: %v", err)
	}
	if policy.CodeMin != 1000000 || policy.CodeMax != 1019999 {
		t.Fatalf("code bounds = [%d,%d]", policy.CodeMin, policy.CodeMax)
	}
}
