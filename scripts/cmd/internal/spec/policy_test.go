package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePolicyFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	names := []string{"wire", "errors", "headers", "middleware", "security", "routing", "versioning", "openapi"}
	for _, name := range names {
		body := "{}\n"
		if files[name] != "" {
			body = files[name]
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
		"wire": `envelope: { success_code: 0 }
error_responses:
  always: [400, 500]
  secured: [401]
  body: [413]
  deprecated: [410]
body_types:
  json: application/json
  text: text/plain
`,
		"headers":  "transport: [Connection, Content-Length, Expect]\n",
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
	if len(policy.BodyTypes) != 2 || policy.BodyTypes["json"] != "application/json" || policy.BodyTypes["text"] != "text/plain" {
		t.Fatalf("body_types = %v", policy.BodyTypes)
	}
	got := policy.EffectiveStatuses([]int{201}, true, true, false)
	want := []int{201, 400, 401, 413, 500}
	if len(got) != len(want) {
		t.Fatalf("statuses = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("statuses = %v", got)
		}
	}
}

func TestLoadHTTPPolicyWireMappings(t *testing.T) {
	root := t.TempDir()
	wire := `envelope: { success_code: 0, code_min: 1000, code_max: 9999, code_source: platform.http.errors }
`
	errors := func(extra string) string {
		return `code_biz_ranges: { common: { min: 1000, max: 1999 } }
code_mapping_rules: { "503": { when: "unavailable", response: ServiceUnavailable } }
codes:
  platform.errors.base.COMMON_UNAVAILABLE: { biz_code: 1010, status: 503 }
wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
wire_mappings:
` + extra
	}
	writePolicyFixture(t, root, map[string]string{
		"wire": wire,
		"errors": errors(`  platform.errors.base.COMMON_UNAVAILABLE:
    - platform.errors.system.INFRA_DB_UNAVAILABLE
`),
	})
	policy, err := LoadHTTPPolicy(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.ErrorCodes.WireMappings["platform.errors.base.COMMON_UNAVAILABLE"]; len(got) != 1 || got[0] != "platform.errors.system.INFRA_DB_UNAVAILABLE" {
		t.Fatalf("wire mappings = %v", policy.ErrorCodes.WireMappings)
	}
	if name, ok := policy.ResponseName(503); !ok || name != "ServiceUnavailable" {
		t.Fatalf("response name = %q, %v", name, ok)
	}
	writePolicyFixture(t, root, map[string]string{
		"wire": wire,
		"errors": errors(`  platform.errors.base.COMMON_UNAVAILABLE:
    - platform.errors.system.INFRA_DB_UNAVAILABLE
  platform.errors.base.COMMON_INTERNAL:
    - platform.errors.system.INFRA_DB_UNAVAILABLE
`),
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "mapped to both") {
		t.Fatalf("duplicate wire mapping not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyAcceptsBizRanges(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"wire": "envelope: { success_code: 0, code_min: 1000, code_max: 9999, code_source: platform.http.errors }\n",
		"errors": `code_biz_ranges:
  base: { min: 1000, max: 1999 }
  account: { min: 2000, max: 2999 }
wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err != nil {
		t.Fatalf("valid biz ranges rejected: %v", err)
	}
}

func TestLoadHTTPPolicyRejectsInvalidBizRange(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"wire": "envelope: { success_code: 0, code_min: 1000, code_max: 9999, code_source: platform.http.errors }\n",
		"errors": `code_biz_ranges:
  common: { min: 2000, max: 1999 }
wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "max must be >= min") {
		t.Fatalf("invalid biz range not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyRejectsOverlappingRanges(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"wire": "envelope: { success_code: 0, code_min: 1000, code_max: 9999, code_source: platform.http.errors }\n",
		"errors": `code_biz_ranges:
  base: { min: 1000, max: 1999 }
  account: { min: 1500, max: 2500 }
wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Fatalf("overlapping ranges not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyRejectsCodeMappingRuleWithoutResponse(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"wire": "envelope: { success_code: 0, code_min: 1000, code_max: 9999, code_source: platform.http.errors }\n",
		"errors": `code_mapping_rules: { "500": { when: "internal" } }
wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
`,
	})
	if _, err := LoadHTTPPolicy(root); err == nil || !strings.Contains(err.Error(), "requires response") {
		t.Fatalf("missing response not rejected: %v", err)
	}
}

func TestLoadHTTPPolicyRejectsDuplicateBodyMediaTypes(t *testing.T) {
	root := t.TempDir()
	writePolicyFixture(t, root, map[string]string{
		"wire": `body_types:
  json: application/json
  text: application/json
`,
	})
	_, err := LoadHTTPPolicy(root)
	if err == nil || !strings.Contains(err.Error(), "share media type") {
		t.Fatalf("duplicate body media type not rejected: %v", err)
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
				"headers": "transport: " + tc.headers + "\n",
			})
			_, err := LoadHTTPPolicy(root)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("want %q, got %v", tc.wantError, err)
			}
		})
	}
}
