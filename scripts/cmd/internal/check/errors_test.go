package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

func wireError(id, i18n string) map[string]any {
	return map[string]any{
		"id": id, "kind": "wire", "i18n": i18n, "used_by": []any{},
	}
}

func internalError(id string) map[string]any {
	return map[string]any{
		"id": id, "kind": "backend",
		"log_level": "error", "message": "x", "used_by": []any{},
	}
}

func TestErrorFilePlacement(t *testing.T) {
	cases := []struct {
		name, stem string
		doc        map[string]any
		want       string
	}{
		{"domain owner", "token", map[string]any{"errors": []any{wireError("TOKEN_X", "platform.i18n.auth.strings.x")}}, "owner_module is required"},
		{"common internal", "common", map[string]any{"owner_module": "common", "errors": []any{internalError("COMMON_X")}}, "common.yaml only allows wire entries"},
		{"base business", "_base", map[string]any{"errors": []any{wireError("DICTIONARY_NOT_FOUND", "platform.i18n.base.strings.dictionary_not_found")}}, "_base.yaml only allows COMMON_* generic errors"},
		{"module generic", "common", map[string]any{"owner_module": "common", "errors": []any{wireError("COMMON_X", "platform.i18n.base.strings.x")}}, "COMMON_* generic errors must live in _base.yaml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{}
			c.checkErrorFilePlacement(tc.stem+".yaml", tc.stem, tc.doc)
			if got := strings.Join(c.errs, "\n"); !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got %v", tc.want, c.errs)
			}
			if tc.name == "common internal" {
				mustContainRule(t, c.errs, "error-file-placement")
			}
		})
	}
	c := &Checker{}
	c.checkErrorFilePlacement("token.yaml", "token", map[string]any{"owner_module": "auth", "errors": []any{wireError("TOKEN_X", "platform.i18n.auth.strings.x")}})
	if len(c.errs) != 0 {
		t.Fatalf("valid domain file reported: %v", c.errs)
	}
	c = &Checker{}
	c.checkErrorFilePlacement("audit.yaml", "audit", map[string]any{"owner_module": "audit", "errors": []any{}})
	if len(c.errs) != 0 {
		t.Fatalf("valid empty module file reported: %v", c.errs)
	}
}

func writeErrorModules(t *testing.T, root string, modules ...string) {
	t.Helper()
	for _, module := range modules {
		writeCapFile(t, root, "contracts/platform/errors/"+module+".yaml", `id: platform.errors.`+module+`
summary: "x"
owner_module: `+module+`
schema_version: 1
stability: stable
do_not: []
errors: []
`)
	}
}

func writeI18nModules(t *testing.T, root string, modules ...string) {
	t.Helper()
	writeCapFile(t, root, "contracts/platform/i18n/_base.yaml", `id: platform.i18n.base
summary: "x"
schema_version: 1
stability: stable
do_not: []
default_locale: zh-CN
locales: [ zh-CN ]
fallback: zh-CN
formats: []
`)
	for _, module := range modules {
		writeCapFile(t, root, "contracts/platform/i18n/"+module+".yaml", `id: platform.i18n.`+module+`
summary: "x"
owner_module: `+module+`
schema_version: 1
stability: stable
do_not: []
strings: []
`)
	}
}

func TestErrorFiles(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "platform.errors")
	writeCapFile(t, root, "contracts/platform/errors/_base.yaml", `id: platform.errors.base
summary: "x"
schema_version: 1
stability: stable
do_not: []
errors:
  - { id: COMMON_INTERNAL, kind: wire, i18n: platform.i18n.base.strings.internal }
  - { id: COMMON_INTERNAL, kind: wire, i18n: platform.i18n.base.strings.internal }
  - { id: COMMON_WRONG_INTERNAL, kind: wire, i18n: platform.i18n.common.strings.wrong_internal, used_by: [] }
`)
	writeCapFile(t, root, "contracts/platform/errors/common.yaml", `id: platform.errors.common
summary: "x"
schema_version: 1
stability: stable
do_not: []
owner_module: platform.registry.modules.common
errors: []
`)
	writeCapFile(t, root, "contracts/platform/errors/account.yaml", `id: platform.errors.account
summary: "x"
schema_version: 1
stability: stable
do_not: []
owner_module: platform.registry.modules.account
errors:
  - { id: ACCOUNT_X, kind: wire, i18n: platform.i18n.account.strings.x, used_by: [] }
  - { id: ACCOUNT_Y, kind: backend, log_level: error, message: "x", used_by: [] }
`)
	writeErrorModules(t, root, "system", "audit", "notification")
	writeCapFile(t, root, "contracts/platform/registry.yaml", `id: platform.registry
modules:
  common: { summary: "common" }
  account: { summary: "account" }
  system: { summary: "system" }
  audit: { summary: "audit" }
  notification: { summary: "notification" }
`)
	writeHTTPPolicyLegacy(t, root, `envelope: { success_code: 0 }
error_codes:
  code_mapping_rules:
    "500": { when: "internal", openapi_components: Internal }
  code_biz_ranges:
    base: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    system: { min: 7000, max: 9999 }
  codes:
    platform.errors.base.errors.COMMON_INTERNAL: { biz_code: 1001, status: 500 }
    platform.errors.account.errors.ACCOUNT_X: { biz_code: 2001, status: 500 }
  wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`)
	writeI18nModules(t, root, "common", "account", "system", "audit", "notification")
	c := &Checker{root: root}
	c.checkErrorFiles()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "duplicate \"COMMON_INTERNAL\"") {
		t.Fatalf("missing duplicate error in:\n%s", got)
	}
}

func TestErrorOwnerModule(t *testing.T) {
	c := &Checker{}
	c.checkErrorOwnerModule("token.yaml", "token", "ghost", moduleSet{"account": true})
	mustContainRule(t, c.errs, "error-owner-module")
	c.errs = nil
	c.checkErrorOwnerModule("token.yaml", "token", "platform.registry.modules.auth", moduleSet{"auth": true, "token": true})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must equal platform.registry.modules.token") {
		t.Fatalf("owner stem mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorOwnerModule("token.yaml", "token", "platform.registry.modules.token", moduleSet{"token": true})
	if len(c.errs) != 0 {
		t.Fatalf("valid owner rejected: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorFileRegistry(moduleSet{"account": true, "auth": true}, map[string]bool{"account": true})
	mustContainRule(t, c.errs, "error-file-registry")
}

func TestHTTPCodeMappingPolicy(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		Always:        []int{500},
		ErrorCodes: openapispec.ErrorCodePolicy{
			CodeMappingRules: openapispec.CodeMappingRules{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}, "account": {Min: 20000, Max: 29999}, "system": {Min: 30000, Max: 39999}},
				Codes: map[string][]openapispec.ModuleCode{
					"base":    {{Code: 10001, Description: "x"}},
					"account": {{Code: 20001, Description: "x"}},
					"system":  {},
				},
			},
			StatusMappingRules: map[int]openapispec.StatusMappingRule{500: {When: "internal", OpenAPIComponents: "Internal"}},
			Codes: map[string]openapispec.WireErrorCode{
				"platform.errors.base.errors.COMMON_INTERNAL": {Code: 10001, Status: 500},
				"platform.errors.account.errors.ACCOUNT_X":    {Code: 20001, Status: 500},
			},
			WireMappings: map[string][]string{
				"platform.errors.base.errors.COMMON_INTERNAL": {"platform.errors.system.errors.INFRA_X"},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"platform.errors.base.errors.COMMON_INTERNAL": true, "platform.errors.account.errors.ACCOUNT_X": true},
		backendErrFull: map[string]bool{"platform.errors.system.errors.INFRA_X": true},
	}
	writeCapFile(t, c.root, "contracts/platform/registry.yaml", "modules:\n  account: { summary: \"account\" }\n  system: { summary: \"system\" }\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if len(c.errs) != 0 {
		t.Fatalf("valid code mapping reported: %v", c.errs)
	}
	c.errs = nil
	policy.ErrorCodes.Codes["platform.errors.account.errors.ACCOUNT_Y"] = openapispec.WireErrorCode{Code: 20002, Status: 500}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	mustContainRule(t, c.errs, "http-error-codes")
	c.errs = nil
	delete(policy.ErrorCodes.Codes, "platform.errors.account.errors.ACCOUNT_Y")
	c.wireErrSet["platform.errors.account.errors.ACCOUNT_MISSING"] = true
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "wire error platform.errors.account.errors.ACCOUNT_MISSING has no codes entry") {
		t.Fatalf("wire error without codes entry not reported: %v", c.errs)
	}
	delete(c.wireErrSet, "platform.errors.account.errors.ACCOUNT_MISSING")
	c.errs = nil
	policy.ErrorCodes.CodeMappingRules.Codes["base"] = append(policy.ErrorCodes.CodeMappingRules.Codes["base"], openapispec.ModuleCode{Code: 10002, Description: "phantom"})
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code_mapping_rules.base.codes code 10002 is not used by any wire error") {
		t.Fatalf("phantom code table entry not reported: %v", c.errs)
	}
	policy.ErrorCodes.CodeMappingRules.Codes["base"] = policy.ErrorCodes.CodeMappingRules.Codes["base"][:1]
	c.errs = nil
	policy.ErrorCodes.WireMappings = map[string][]string{}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "backend error platform.errors.system.errors.INFRA_X has no wire_mappings entry") {
		t.Fatalf("unmapped internal not reported: %v", c.errs)
	}
}

func TestHTTPResponseCodePolicy(t *testing.T) {
	wire := "platform.errors.account.errors.ACCOUNT_X"
	policy := openapispec.HTTPPolicy{
		ErrorSuccessCode: 0,
		ErrorCodes: openapispec.ErrorCodePolicy{Codes: map[string]openapispec.WireErrorCode{
			wire: {Code: 2001, Status: 400},
			"platform.errors.account.errors.ACCOUNT_Y":       {Code: 2002, Status: 400},
			"platform.errors.base.errors.COMMON_BAD_REQUEST": {Code: 1001, Status: 400},
		}},
	}
	c := &Checker{}
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"200": map[string]any{"x-biz-code": 0},
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "platform.i18n.account.strings.x"}}},
	}, policy)
	if len(c.errs) != 0 {
		t.Fatalf("valid response code reported: %v", c.errs)
	}
	c.errs = nil
	c.errorI18n = map[string]string{wire: "platform.i18n.account.strings.x"}
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "platform.i18n.account.strings.wrong"}}},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must equal platform.i18n.account.strings.x") {
		t.Fatalf("code/msg mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.errorI18n = nil
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"200": map[string]any{"x-biz-code": 1},
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 9999, "msg": "platform.i18n.account.strings.x"}}},
	}, policy)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"2xx response 200 code must be 0", "status 400 + code 9999 is not a platform.protocol.http.response.codes entry"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	c.errs = nil
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "common", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "platform.i18n.account.strings.x"}}},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "belongs to module account, not common") {
		t.Fatalf("owner module mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "platform.i18n.account.strings.x"}}, "errors": []any{}},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must not declare errors") {
		t.Fatalf("errors not rejected: %v", c.errs)
	}
}

func TestHTTPResponseCodeVariant(t *testing.T) {
	wire := "platform.errors.account.errors.ACCOUNT_X"
	policy := openapispec.HTTPPolicy{ErrorSuccessCode: 0, ErrorCodes: openapispec.ErrorCodePolicy{Codes: map[string]openapispec.WireErrorCode{wire: {Code: 2001, Status: 400}}}}
	c := &Checker{}
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 0, "msg": "platform.i18n.account.strings.x"}}},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "variants[0] code must be greater than 0") {
		t.Fatalf("zero non-2xx code not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"400": map[string]any{},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "response 400 requires at least one code") {
		t.Fatalf("missing code not reported: %v", c.errs)
	}
}

func TestHTTPCodeMappingRanges(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		Always:        []int{500},
		ErrorCodes: openapispec.ErrorCodePolicy{
			CodeMappingRules: openapispec.CodeMappingRules{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}, "account": {Min: 20000, Max: 29999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 10001, Description: "x"}}, "account": {{Code: 20001, Description: "x"}}},
			},
			StatusMappingRules: map[int]openapispec.StatusMappingRule{500: {When: "internal", OpenAPIComponents: "Internal"}},
			Codes: map[string]openapispec.WireErrorCode{
				"platform.errors.base.errors.COMMON_INTERNAL": {Code: 10001, Status: 500},
				"platform.errors.account.errors.ACCOUNT_X":    {Code: 20001, Status: 500},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"platform.errors.account.errors.ACCOUNT_X": true, "platform.errors.base.errors.COMMON_INTERNAL": true},
		backendErrFull: map[string]bool{},
	}
	writeCapFile(t, c.root, "contracts/platform/registry.yaml", "modules:\n  account: { summary: \"account\" }\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if len(c.errs) != 0 {
		t.Fatalf("valid mapping reported: %v", c.errs)
	}
	c.errs = nil
	policy.ErrorCodes.CodeMappingRules.Ranges["account"] = openapispec.BizRange{Min: 30000, Max: 39999}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code 20001 is outside [30000,39999]") {
		t.Fatalf("range mismatch not reported: %v", c.errs)
	}
}

func TestErrorEntryFrontendVariant(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "frontend", "i18n": "platform.i18n.account.strings.x", "used_by": []any{},
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid frontend variant reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Y", "kind": "frontend", "i18n": "platform.i18n.account.strings.y", "log_level": "error", "used_by": []any{},
	})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "frontend entry must not declare log_level") {
		t.Fatalf("frontend log_level not rejected: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Z", "kind": "frontend", "used_by": []any{},
	})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "frontend entry requires i18n") {
		t.Fatalf("frontend missing i18n not rejected: %v", c.errs)
	}
}

func TestErrorFilesPopulatesWireI18n(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "platform.errors")
	writeCapFile(t, root, "contracts/platform/errors/_base.yaml", `id: platform.errors.base
summary: "x"
schema_version: 1
stability: stable
do_not: []
errors: []
`)
	writeCapFile(t, root, "contracts/platform/errors/common.yaml", `id: platform.errors.common
summary: "x"
owner_module: platform.registry.modules.common
schema_version: 1
stability: stable
do_not: []
errors: []
`)
	writeCapFile(t, root, "contracts/platform/errors/account.yaml", `id: platform.errors.account
summary: "x"
owner_module: platform.registry.modules.account
schema_version: 1
stability: stable
do_not: []
errors:
  - { id: ACCOUNT_X, kind: wire, i18n: platform.i18n.account.strings.x, used_by: [] }
  - { id: FRONTEND_Y, kind: frontend, i18n: platform.i18n.account.strings.frontend_y, used_by: [] }
  - { id: BACKEND_Z, kind: backend, log_level: error, message: "boom", used_by: [] }
`)
	writeErrorModules(t, root, "system")
	writeCapFile(t, root, "contracts/platform/registry.yaml", `id: platform.registry
modules:
  common: { summary: "common" }
  account: { summary: "account" }
  system: { summary: "system" }
`)
	writeHTTPPolicyLegacy(t, root, `envelope: { success_code: 0 }
error_codes:
  code_mapping_rules:
    "500": { when: "internal", openapi_components: Internal }
  code_biz_ranges:
    base: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    system: { min: 7000, max: 9999 }
  codes:
    platform.errors.account.errors.ACCOUNT_X: { biz_code: 2001, status: 400 }
  wire_mapping_fallback: platform.errors.base.errors.COMMON_INTERNAL
`)
	writeI18nModules(t, root, "common", "account", "system")
	writeCapFile(t, root, "contracts/platform/i18n/account.yaml", `id: platform.i18n.account
summary: "x"
owner_module: platform.registry.modules.account
schema_version: 1
stability: draft
do_not: []
strings:
  - id: x
    texts: [ { locale: zh-CN, text: "x" } ]
    used_by: [ { id: platform.errors.account, count: 1 } ]
  - id: frontend_y
    texts: [ { locale: zh-CN, text: "y" } ]
    used_by: [ { id: platform.errors.account, count: 1 } ]
`)
	c := &Checker{root: root}
	c.checkErrorFiles()
	if got := c.errorI18n["platform.errors.account.errors.ACCOUNT_X"]; got != "platform.i18n.account.strings.x" {
		t.Fatalf("wire i18n not populated: %q (%v)", got, c.errs)
	}
	if got := c.errorI18n["platform.errors.account.errors.FRONTEND_Y"]; got != "platform.i18n.account.strings.frontend_y" {
		t.Fatalf("frontend i18n not populated: %q", got)
	}
	if !c.wireErrSet["platform.errors.account.errors.ACCOUNT_X"] || !c.frontendErrFull["platform.errors.account.errors.FRONTEND_Y"] || !c.backendErrFull["platform.errors.account.errors.BACKEND_Z"] {
		t.Fatalf("kind sets wrong: wire=%v frontend=%v backend=%v", c.wireErrSet, c.frontendErrFull, c.backendErrFull)
	}
	if _, ok := c.errorI18n["platform.errors.account.errors.BACKEND_Z"]; ok {
		t.Fatalf("backend error must not have i18n")
	}
}

func TestErrorEntryVariant(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "wire", "i18n": "platform.i18n.account.strings.x", "message": "x",
	})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[error-entry-variant]") || !strings.Contains(got, "wire entry must not declare message") {
		t.Fatalf("wire variant not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Y", "kind": "backend", "log_level": "error", "message": "x",
		"i18n": "platform.i18n.account.strings.y", "used_by": []any{},
	})
	mustContainRule(t, c.errs, "error-entry-variant")
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Z", "kind": "wire", "i18n": "platform.i18n.account.strings.z", "used_by": []any{},
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid wire variant reported: %v", c.errs)
	}
}

func TestErrorI18nDerivation(t *testing.T) {
	c := &Checker{}
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.auth.strings.wrong",
	}, "auth")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[error-i18n-derivation]") || !strings.Contains(got, "platform.i18n.auth.strings.token_invalid") {
		t.Fatalf("i18n mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.auth.strings.token_invalid",
	}, "auth")
	if len(c.errs) != 0 {
		t.Fatalf("valid i18n reported: %v", c.errs)
	}
}

func TestErrorBasePlacementAndI18n(t *testing.T) {
	c := &Checker{}
	c.checkErrorFilePlacement("_base.yaml", "_base", map[string]any{
		"errors": []any{wireError("COMMON_BAD_REQUEST", "platform.i18n.base.strings.bad_request")},
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid _base rejected: %v", c.errs)
	}
	c = &Checker{}
	c.checkErrorFilePlacement("_base.yaml", "_base", map[string]any{
		"owner_module": "platform.registry.modules.common",
		"errors":       []any{},
	})
	mustContainRule(t, c.errs, "error-file-placement")

	c = &Checker{}
	c.checkErrorI18n("_base.yaml", 0, map[string]any{
		"id": "COMMON_BAD_REQUEST", "i18n": "platform.i18n.base.strings.bad_request",
	}, "base")
	if len(c.errs) != 0 {
		t.Fatalf("valid base i18n rejected: %v", c.errs)
	}
	c = &Checker{}
	c.checkErrorI18n("_base.yaml", 0, map[string]any{
		"id": "COMMON_BAD_REQUEST", "i18n": "platform.i18n.common.strings.bad_request",
	}, "base")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "platform.i18n.base.strings.bad_request") {
		t.Fatalf("base i18n mismatch not reported: %v", c.errs)
	}
}

func TestErrorEntryNoCJK(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryText("auth.yaml", "errors", 0, map[string]any{"id": "AUTH_X", "message": "中文"})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[error-entry-no-cjk]") {
		t.Fatalf("CJK entry text not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-entry-no-cjk")
}

func TestErrorBackendMessageASCII(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryText("system.yaml", "errors", 0, map[string]any{"id": "INFRA_X", "kind": "backend", "message": "Database d\u00e9grad\u00e9"})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "message must be ASCII English developer wording") {
		t.Fatalf("non-ASCII backend message not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-entry-no-cjk")
}

func TestErrorI18nCatalog(t *testing.T) {
	c := &Checker{}
	ref := "platform.i18n.auth.strings.token_invalid"
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{"id": "AUTH_TOKEN_INVALID", "i18n": ref}, map[string]map[string]string{}, []string{"zh-CN"})
	mustContainRule(t, c.errs, "error-i18n-catalog")

	c.errs = nil
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{"id": "AUTH_TOKEN_INVALID", "i18n": ref}, map[string]map[string]string{ref: {"zh-CN": "x"}}, []string{"zh-CN", "en"})
	if !strings.Contains(strings.Join(c.errs, "\n"), "missing locale en") {
		t.Fatalf("missing locale not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-i18n-catalog")

	c.errs = nil
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{"id": "AUTH_TOKEN_INVALID", "i18n": ref}, map[string]map[string]string{ref: {"zh-CN": "x", "en": "Invalid token"}}, []string{"zh-CN", "en"})
	if len(c.errs) != 0 {
		t.Fatalf("valid catalog rejected: %v", c.errs)
	}
}

func TestErrorLocale(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "Makefile", "x:\n\t@true\n")
	writeCapFile(t, root, "contracts/project.yaml", "defaults: { locale: zh-CN }\n")
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"platform.i18n.auth.strings.token_invalid":"wrong","platform.i18n.auth.strings.extra":"y"}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{
		"platform.i18n.auth.strings.token_invalid": {"zh-CN": "x"},
		"platform.i18n.auth.strings.missing":       {"zh-CN": "m"},
	})
	got := strings.Join(c.errs, "\n")
	mustContainRule(t, c.errs, "error-i18n-locale")
	for _, want := range []string{
		"missing i18n key platform.i18n.auth.strings.missing",
		"i18n message mismatch for platform.i18n.auth.strings.token_invalid",
		"unknown i18n key platform.i18n.auth.strings.extra",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	c.errs = nil
	os.Remove(filepath.Join(root, "apps/web/admin/src/shared/locales/zh-CN.json"))
	c.checkErrorLocales(map[string]map[string]string{"platform.i18n.auth.strings.token_invalid": {"zh-CN": "x"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "locale catalog missing") {
		t.Fatalf("missing catalog not reported: %v", c.errs)
	}
}

func TestErrorLocalesMulti(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "Makefile", "x:\n\t@true\n")
	writeCapFile(t, root, "contracts/project.yaml", "defaults: { locale: zh-CN, locales: [zh-CN, en] }\n")
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"platform.i18n.auth.strings.token_invalid":"x"}`)
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"platform.i18n.auth.strings.token_invalid":"Invalid token"}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{"platform.i18n.auth.strings.token_invalid": {"zh-CN": "x", "en": "Invalid token"}})
	if len(c.errs) != 0 {
		t.Fatalf("multi locale valid reported: %v", c.errs)
	}

	writeCapFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"platform.i18n.auth":{}}`)
	c.errs = nil
	c.checkErrorLocales(map[string]map[string]string{"platform.i18n.auth.strings.token_invalid": {"zh-CN": "x", "en": "Invalid token"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "en.json: missing i18n key platform.i18n.auth.strings.token_invalid") {
		t.Fatalf("en missing key not reported: %v", c.errs)
	}
}

func TestPlatformErrorUsedByRequired(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "wire",
		"i18n": "platform.i18n.account.strings.x",
	})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "wire entry requires used_by") {
		t.Fatalf("missing wire used_by not rejected: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-entry-variant")
}

func TestFlowRejectsInternalError(t *testing.T) {
	c := &Checker{backendErrSet: map[string]bool{"INFRA_X": true}}
	c.checkFlowOperationErrors("feature.flows.x.operations.op", "feature.flows.x", "op", []flowStep{{
		ID:   "step",
		Kind: "backend",
		Errors: []flowStepError{{
			Code:    "platform.errors.system.errors.INFRA_X",
			Sources: []string{"self"},
		}},
	}}, nil, "")
	mustContainRule(t, c.errs, "error-kind")
}

func TestHTTPCodeMappingRejectsDuplicateCode(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			CodeMappingRules: openapispec.CodeMappingRules{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 1001, Description: "x"}}},
			},
			Codes: map[string]openapispec.WireErrorCode{
				"platform.errors.base.errors.A": {Code: 10001, Status: 500},
				"platform.errors.base.errors.B": {Code: 10001, Status: 500},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"platform.errors.base.errors.A": true, "platform.errors.base.errors.B": true},
		backendErrFull: map[string]bool{},
	}
	writeCapFile(t, c.root, "contracts/platform/registry.yaml", "modules: {}\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code 10001 of platform.errors.base.errors.B duplicates platform.errors.base.errors.A") {
		t.Fatalf("duplicate code not reported: %v", c.errs)
	}
}

func TestHTTPCodeMappingRequiresModuleCodes(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			CodeMappingRules: openapispec.CodeMappingRules{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {}},
			},
			Codes: map[string]openapispec.WireErrorCode{
				"platform.errors.base.errors.A": {Code: 10001, Status: 500},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"platform.errors.base.errors.A": true},
		backendErrFull: map[string]bool{},
	}
	writeCapFile(t, c.root, "contracts/platform/registry.yaml", "modules: {}\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code_mapping_rules.base.codes is missing wire code 10001") {
		t.Fatalf("missing module code not reported: %v", c.errs)
	}
}

func TestHTTPCodeMappingRequiresWideRange(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			CodeMappingRules: openapispec.CodeMappingRules{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 1000, Max: 1999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 1001, Description: "x"}}},
			},
			StatusMappingRules: map[int]openapispec.StatusMappingRule{500: {When: "internal", OpenAPIComponents: "Internal"}},
			Codes:              map[string]openapispec.WireErrorCode{"platform.errors.base.errors.A": {Code: 1001, Status: 500}},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"platform.errors.base.errors.A": true},
		backendErrFull: map[string]bool{},
	}
	writeCapFile(t, c.root, "contracts/platform/registry.yaml", "modules: {}\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code_mapping_rules.base.ranges must span exactly 10000 codes") {
		t.Fatalf("narrow range not reported: %v", c.errs)
	}
}

func TestHTTPCodeUsageRequiresOperation(t *testing.T) {
	policy := openapispec.HTTPPolicy{ErrorCodes: openapispec.ErrorCodePolicy{Codes: map[string]openapispec.WireErrorCode{
		"platform.errors.account.errors.UNUSED": {Code: 60001, Status: 409},
	}}}
	c := &Checker{httpUsedCodes: map[string]bool{}}
	c.checkHTTPCodeUsage(policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code 60001 of platform.errors.account.errors.UNUSED is not used") {
		t.Fatalf("unused code not reported: %v", c.errs)
	}
}

func TestHTTPCodeMappingRejectsNonWireKinds(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			CodeMappingRules: openapispec.CodeMappingRules{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}, "account": {Min: 20000, Max: 29999}, "system": {Min: 30000, Max: 39999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 10001, Description: "x"}}, "account": {}, "system": {}},
			},
			StatusMappingRules:  map[int]openapispec.StatusMappingRule{500: {When: "x", OpenAPIComponents: "Internal"}},
			Codes:               map[string]openapispec.WireErrorCode{"platform.errors.base.errors.COMMON_INTERNAL": {Code: 10001, Status: 500}, "platform.errors.account.errors.FRONTEND_X": {Code: 20001, Status: 500}},
			WireMappingFallback: "platform.errors.base.errors.MISSING",
			WireMappings:        map[string][]string{"platform.errors.base.errors.COMMON_INTERNAL": {}},
		},
	}
	c := &Checker{
		root:            t.TempDir(),
		wireErrSet:      map[string]bool{"platform.errors.base.errors.COMMON_INTERNAL": true},
		frontendErrFull: map[string]bool{"platform.errors.account.errors.FRONTEND_X": true},
		backendErrFull:  map[string]bool{"platform.errors.system.errors.BACKEND_Y": true},
	}
	writeCapFile(t, c.root, "contracts/platform/registry.yaml", "modules:\n  account: { summary: \"account\" }\n  system: { summary: \"system\" }\n")
	policy.ErrorCodes.StatusMappingRules[500] = openapispec.StatusMappingRule{When: "x", OpenAPIComponents: "Internal"}
	policy.ErrorCodes.CodeMappingRules.Codes["account"] = []openapispec.ModuleCode{{Code: 20001, Description: "x"}}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"codes.platform.errors.account.errors.FRONTEND_X must be a wire error",
		"wire_mapping_fallback platform.errors.base.errors.MISSING must be declared in codes",
		"wire_mappings.platform.errors.base.errors.COMMON_INTERNAL must have at least one target",
		"backend error platform.errors.system.errors.BACKEND_Y has no wire_mappings entry",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestFlowFrontendErrorKind(t *testing.T) {
	c := &Checker{frontendErrSet: map[string]bool{"FRONTEND_X": true}}
	c.checkFlowOperationErrors("feature.flows.x.operations.op", "feature.flows.x", "op", []flowStep{{
		ID:     "step",
		Kind:   "backend",
		Errors: []flowStepError{{Code: "platform.errors.account.errors.FRONTEND_X", Sources: []string{"self"}}},
	}}, nil, "")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[error-kind]") || !strings.Contains(got, "frontend error") {
		t.Fatalf("frontend error in backend step not reported: %v", c.errs)
	}
}
