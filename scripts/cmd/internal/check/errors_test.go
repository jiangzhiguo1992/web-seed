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
		{"domain owner", "token", map[string]any{"errors": []any{wireError("TokenX", "plug.i18n.auth.strings.X")}}, "owner_module is required"},
		{"common internal", "common", map[string]any{"owner_module": "common", "errors": []any{internalError("CommonX")}}, "common.yaml only allows wire entries"},
		{"base business", "_base", map[string]any{"errors": []any{wireError("DictionaryNotFound", "plug.i18n.base.strings.DictionaryNotFound")}}, "_base.yaml only allows Common* generic errors"},
		{"module generic", "common", map[string]any{"owner_module": "common", "errors": []any{wireError("CommonX", "plug.i18n.base.strings.X")}}, "Common* generic errors must live in _base.yaml"},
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
	c.checkErrorFilePlacement("token.yaml", "token", map[string]any{"owner_module": "auth", "errors": []any{wireError("TokenX", "plug.i18n.auth.strings.X")}})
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
		writeFixtureFile(t, root, "contracts/plug/errors/"+module+".yaml", `id: plug.errors.`+module+`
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
	writeFixtureFile(t, root, "contracts/plug/i18n/_base.yaml", `id: plug.i18n.base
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
		writeFixtureFile(t, root, "contracts/plug/i18n/"+module+".yaml", `id: plug.i18n.`+module+`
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
	copyMeta(t, root, "plug.errors")
	writeFixtureFile(t, root, "contracts/plug/errors/_base.yaml", `id: plug.errors.base
summary: "x"
schema_version: 1
stability: stable
do_not: []
errors:
  - { id: CommonInternal, kind: wire, i18n: plug.i18n.base.strings.Internal }
  - { id: CommonInternal, kind: wire, i18n: plug.i18n.base.strings.Internal }
  - { id: CommonWrongInternal, kind: wire, i18n: plug.i18n.common.strings.WrongInternal, used_by: [] }
`)
	writeFixtureFile(t, root, "contracts/plug/errors/common.yaml", `id: plug.errors.common
summary: "x"
schema_version: 1
stability: stable
do_not: []
owner_module: plug.registry.modules.common
errors: []
`)
	writeFixtureFile(t, root, "contracts/plug/errors/account.yaml", `id: plug.errors.account
summary: "x"
schema_version: 1
stability: stable
do_not: []
owner_module: plug.registry.modules.account
errors:
  - { id: AccountX, kind: wire, i18n: plug.i18n.account.strings.X, used_by: [] }
  - { id: AccountY, kind: backend, log_level: error, message: "x", used_by: [] }
`)
	writeErrorModules(t, root, "system", "audit", "notification")
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", `id: plug.registry
modules:
  common: { summary: "common" }
  account: { summary: "account" }
  system: { summary: "system" }
  audit: { summary: "audit" }
  notification: { summary: "notification" }
`)
	writeHTTPPolicyLegacy(t, root, `envelope: { success_code: 0 }
error_codes:
  status:
    "500": { when: "internal", openapi_components: Internal }
  code_biz_ranges:
    base: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    system: { min: 7000, max: 9999 }
  errors:
    plug.errors.base.errors.CommonInternal: { biz_code: 1001, status: 500 }
    plug.errors.account.errors.AccountX: { biz_code: 2001, status: 500 }
  wire_mapping_fallback: plug.errors.base.errors.CommonInternal
`)
	writeI18nModules(t, root, "common", "account", "system", "audit", "notification")
	c := &Checker{root: root}
	c.checkErrorFiles()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "duplicate \"CommonInternal\"") {
		t.Fatalf("missing duplicate error in:\n%s", got)
	}
}

func TestErrorOwnerModule(t *testing.T) {
	c := &Checker{}
	c.checkErrorOwnerModule("token.yaml", "token", "ghost", moduleSet{"account": true})
	mustContainRule(t, c.errs, "error-owner-module")
	c.errs = nil
	c.checkErrorOwnerModule("token.yaml", "token", "plug.registry.modules.auth", moduleSet{"auth": true, "token": true})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must equal plug.registry.modules.token") {
		t.Fatalf("owner stem mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorOwnerModule("token.yaml", "token", "plug.registry.modules.token", moduleSet{"token": true})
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
			Codes: openapispec.CodeTables{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}, "account": {Min: 20000, Max: 29999}, "system": {Min: 30000, Max: 39999}},
				Codes: map[string][]openapispec.ModuleCode{
					"base":    {{Code: 10001, Description: "x"}},
					"account": {{Code: 20001, Description: "x"}},
					"system":  {},
				},
			},
			Status: map[int]openapispec.StatusMappingRule{500: {When: "internal", OpenAPIComponents: "Internal"}},
			Errors: map[string]openapispec.WireErrorCode{
				"plug.errors.base.errors.CommonInternal": {Code: 10001, Status: 500},
				"plug.errors.account.errors.AccountX":    {Code: 20001, Status: 500},
			},
			WireMappings: map[string][]string{
				"plug.errors.base.errors.CommonInternal": {"plug.errors.system.errors.InfraX"},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"plug.errors.base.errors.CommonInternal": true, "plug.errors.account.errors.AccountX": true},
		backendErrFull: map[string]bool{"plug.errors.system.errors.InfraX": true},
	}
	writeFixtureFile(t, c.root, "contracts/plug/registry.yaml", "modules:\n  account: { summary: \"account\" }\n  system: { summary: \"system\" }\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if len(c.errs) != 0 {
		t.Fatalf("valid code mapping reported: %v", c.errs)
	}
	c.errs = nil
	policy.ErrorCodes.Errors["plug.errors.account.errors.AccountY"] = openapispec.WireErrorCode{Code: 20002, Status: 500}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	mustContainRule(t, c.errs, "http-error-codes")
	c.errs = nil
	delete(policy.ErrorCodes.Errors, "plug.errors.account.errors.AccountY")
	c.wireErrSet["plug.errors.account.errors.AccountMissing"] = true
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "wire error plug.errors.account.errors.AccountMissing has no errors entry") {
		t.Fatalf("wire error without errors entry not reported: %v", c.errs)
	}
	delete(c.wireErrSet, "plug.errors.account.errors.AccountMissing")
	c.errs = nil
	policy.ErrorCodes.Codes.Codes["base"] = append(policy.ErrorCodes.Codes.Codes["base"], openapispec.ModuleCode{Code: 10002, Description: "phantom"})
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "codes.base.codes code 10002 is not used by any wire error") {
		t.Fatalf("phantom code table entry not reported: %v", c.errs)
	}
	policy.ErrorCodes.Codes.Codes["base"] = policy.ErrorCodes.Codes.Codes["base"][:1]
	c.errs = nil
	policy.ErrorCodes.WireMappings = map[string][]string{}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "backend error plug.errors.system.errors.InfraX has no wire_mappings entry") {
		t.Fatalf("unmapped internal not reported: %v", c.errs)
	}
}

func TestHTTPResponseCodePolicy(t *testing.T) {
	wire := "plug.errors.account.errors.AccountX"
	policy := openapispec.HTTPPolicy{
		ErrorSuccessCode: 0,
		ErrorCodes: openapispec.ErrorCodePolicy{Errors: map[string]openapispec.WireErrorCode{
			wire:                                  {Code: 2001, Status: 400},
			"plug.errors.account.errors.AccountY": {Code: 2002, Status: 400},
			"plug.errors.base.errors.CommonBadRequest": {Code: 1001, Status: 400},
		}},
	}
	c := &Checker{}
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"200": map[string]any{"x-biz-code": 0},
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "plug.i18n.account.strings.X"}}},
	}, policy)
	if len(c.errs) != 0 {
		t.Fatalf("valid response code reported: %v", c.errs)
	}
	c.errs = nil
	c.errorI18n = map[string]string{wire: "plug.i18n.account.strings.X"}
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "plug.i18n.account.strings.Wrong"}}},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must equal plug.i18n.account.strings.X") {
		t.Fatalf("code/msg mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.errorI18n = nil
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"200": map[string]any{"x-biz-code": 1},
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 9999, "msg": "plug.i18n.account.strings.X"}}},
	}, policy)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"2xx response 200 code must be 0", "status 400 + code 9999 is not a plug.protocol.http.response.errors entry"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	c.errs = nil
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "common", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "plug.i18n.account.strings.X"}}},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "belongs to module account, not common") {
		t.Fatalf("owner module mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 2001, "msg": "plug.i18n.account.strings.X"}}, "errors": []any{}},
	}, policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must not declare errors") {
		t.Fatalf("errors not rejected: %v", c.errs)
	}
}

func TestHTTPResponseCodeVariant(t *testing.T) {
	wire := "plug.errors.account.errors.AccountX"
	policy := openapispec.HTTPPolicy{ErrorSuccessCode: 0, ErrorCodes: openapispec.ErrorCodePolicy{Errors: map[string]openapispec.WireErrorCode{wire: {Code: 2001, Status: 400}}}}
	c := &Checker{}
	c.checkHTTPResponseCodes("x.yaml", "post", "/x", "account", map[string]any{
		"400": map[string]any{"x-biz-codes": []any{map[string]any{"code": 0, "msg": "plug.i18n.account.strings.X"}}},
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
			Codes: openapispec.CodeTables{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}, "account": {Min: 20000, Max: 29999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 10001, Description: "x"}}, "account": {{Code: 20001, Description: "x"}}},
			},
			Status: map[int]openapispec.StatusMappingRule{500: {When: "internal", OpenAPIComponents: "Internal"}},
			Errors: map[string]openapispec.WireErrorCode{
				"plug.errors.base.errors.CommonInternal": {Code: 10001, Status: 500},
				"plug.errors.account.errors.AccountX":    {Code: 20001, Status: 500},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"plug.errors.account.errors.AccountX": true, "plug.errors.base.errors.CommonInternal": true},
		backendErrFull: map[string]bool{},
	}
	writeFixtureFile(t, c.root, "contracts/plug/registry.yaml", "modules:\n  account: { summary: \"account\" }\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if len(c.errs) != 0 {
		t.Fatalf("valid mapping reported: %v", c.errs)
	}
	c.errs = nil
	policy.ErrorCodes.Codes.Ranges["account"] = openapispec.BizRange{Min: 30000, Max: 39999}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code 20001 is outside [30000,39999]") {
		t.Fatalf("range mismatch not reported: %v", c.errs)
	}
}

func TestErrorEntryFrontendVariant(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "frontend", "i18n": "plug.i18n.account.strings.X", "used_by": []any{},
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid frontend variant reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Y", "kind": "frontend", "i18n": "plug.i18n.account.strings.Y", "log_level": "error", "used_by": []any{},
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
	copyMeta(t, root, "plug.errors")
	writeFixtureFile(t, root, "contracts/plug/errors/_base.yaml", `id: plug.errors.base
summary: "x"
schema_version: 1
stability: stable
do_not: []
errors: []
`)
	writeFixtureFile(t, root, "contracts/plug/errors/common.yaml", `id: plug.errors.common
summary: "x"
owner_module: plug.registry.modules.common
schema_version: 1
stability: stable
do_not: []
errors: []
`)
	writeFixtureFile(t, root, "contracts/plug/errors/account.yaml", `id: plug.errors.account
summary: "x"
owner_module: plug.registry.modules.account
schema_version: 1
stability: stable
do_not: []
errors:
  - { id: AccountX, kind: wire, i18n: plug.i18n.account.strings.X, used_by: [] }
  - { id: FrontendY, kind: frontend, i18n: plug.i18n.account.strings.FrontendY, used_by: [] }
  - { id: BackendZ, kind: backend, log_level: error, message: "boom", used_by: [] }
`)
	writeErrorModules(t, root, "system")
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", `id: plug.registry
modules:
  common: { summary: "common" }
  account: { summary: "account" }
  system: { summary: "system" }
`)
	writeHTTPPolicyLegacy(t, root, `envelope: { success_code: 0 }
error_codes:
  status:
    "500": { when: "internal", openapi_components: Internal }
  code_biz_ranges:
    base: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    system: { min: 7000, max: 9999 }
  errors:
    plug.errors.account.errors.AccountX: { biz_code: 2001, status: 400 }
  wire_mapping_fallback: plug.errors.base.errors.CommonInternal
`)
	writeI18nModules(t, root, "common", "account", "system")
	writeFixtureFile(t, root, "contracts/plug/i18n/account.yaml", `id: plug.i18n.account
summary: "x"
owner_module: plug.registry.modules.account
schema_version: 1
stability: draft
do_not: []
strings:
  - id: x
    texts: [ { locale: zh-CN, text: "x" } ]
    used_by: [ { id: plug.errors.account, count: 1 } ]
  - id: frontend_y
    texts: [ { locale: zh-CN, text: "y" } ]
    used_by: [ { id: plug.errors.account, count: 1 } ]
`)
	c := &Checker{root: root}
	c.checkErrorFiles()
	if got := c.errorI18n["plug.errors.account.errors.AccountX"]; got != "plug.i18n.account.strings.X" {
		t.Fatalf("wire i18n not populated: %q (%v)", got, c.errs)
	}
	if got := c.errorI18n["plug.errors.account.errors.FrontendY"]; got != "plug.i18n.account.strings.FrontendY" {
		t.Fatalf("frontend i18n not populated: %q", got)
	}
	if !c.wireErrSet["plug.errors.account.errors.AccountX"] || !c.frontendErrFull["plug.errors.account.errors.FrontendY"] || !c.backendErrFull["plug.errors.account.errors.BackendZ"] {
		t.Fatalf("kind sets wrong: wire=%v frontend=%v backend=%v", c.wireErrSet, c.frontendErrFull, c.backendErrFull)
	}
	if _, ok := c.errorI18n["plug.errors.account.errors.BackendZ"]; ok {
		t.Fatalf("backend error must not have i18n")
	}
}

func TestErrorEntryVariant(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "wire", "i18n": "plug.i18n.account.strings.X", "message": "x",
	})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[error-entry-variant]") || !strings.Contains(got, "wire entry must not declare message") {
		t.Fatalf("wire variant not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Y", "kind": "backend", "log_level": "error", "message": "x",
		"i18n": "plug.i18n.account.strings.Y", "used_by": []any{},
	})
	mustContainRule(t, c.errs, "error-entry-variant")
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Z", "kind": "wire", "i18n": "plug.i18n.account.strings.Z", "used_by": []any{},
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid wire variant reported: %v", c.errs)
	}
}

func TestErrorI18nDerivation(t *testing.T) {
	c := &Checker{}
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AuthTokenInvalid", "i18n": "plug.i18n.auth.strings.Wrong",
	}, "auth")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[error-i18n-derivation]") || !strings.Contains(got, "plug.i18n.auth.strings.TokenInvalid") {
		t.Fatalf("i18n mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AuthTokenInvalid", "i18n": "plug.i18n.auth.strings.TokenInvalid",
	}, "auth")
	if len(c.errs) != 0 {
		t.Fatalf("valid i18n reported: %v", c.errs)
	}
}

func TestErrorBasePlacementAndI18n(t *testing.T) {
	c := &Checker{}
	c.checkErrorFilePlacement("_base.yaml", "_base", map[string]any{
		"errors": []any{wireError("CommonBadRequest", "plug.i18n.base.strings.BadRequest")},
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid _base rejected: %v", c.errs)
	}
	c = &Checker{}
	c.checkErrorFilePlacement("_base.yaml", "_base", map[string]any{
		"owner_module": "plug.registry.modules.common",
		"errors":       []any{},
	})
	mustContainRule(t, c.errs, "error-file-placement")

	c = &Checker{}
	c.checkErrorI18n("_base.yaml", 0, map[string]any{
		"id": "CommonBadRequest", "i18n": "plug.i18n.base.strings.BadRequest",
	}, "base")
	if len(c.errs) != 0 {
		t.Fatalf("valid base i18n rejected: %v", c.errs)
	}
	c = &Checker{}
	c.checkErrorI18n("_base.yaml", 0, map[string]any{
		"id": "CommonBadRequest", "i18n": "plug.i18n.common.strings.BadRequest",
	}, "base")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "plug.i18n.base.strings.BadRequest") {
		t.Fatalf("base i18n mismatch not reported: %v", c.errs)
	}
}

func TestErrorEntryNoCJK(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryText("auth.yaml", "errors", 0, map[string]any{"id": "AuthX", "message": "中文"})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[error-entry-no-cjk]") {
		t.Fatalf("CJK entry text not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-entry-no-cjk")
}

func TestErrorBackendMessageASCII(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryText("system.yaml", "errors", 0, map[string]any{"id": "InfraX", "kind": "backend", "message": "Database d\u00e9grad\u00e9"})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "message must be ASCII English developer wording") {
		t.Fatalf("non-ASCII backend message not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-entry-no-cjk")
}

func TestErrorI18nCatalog(t *testing.T) {
	c := &Checker{}
	ref := "plug.i18n.auth.strings.TokenInvalid"
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{"id": "AuthTokenInvalid", "i18n": ref}, map[string]map[string]string{}, []string{"zh-CN"})
	mustContainRule(t, c.errs, "error-i18n-catalog")

	c.errs = nil
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{"id": "AuthTokenInvalid", "i18n": ref}, map[string]map[string]string{ref: {"zh-CN": "x"}}, []string{"zh-CN", "en"})
	if !strings.Contains(strings.Join(c.errs, "\n"), "missing locale en") {
		t.Fatalf("missing locale not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-i18n-catalog")

	c.errs = nil
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{"id": "AuthTokenInvalid", "i18n": ref}, map[string]map[string]string{ref: {"zh-CN": "x", "en": "Invalid token"}}, []string{"zh-CN", "en"})
	if len(c.errs) != 0 {
		t.Fatalf("valid catalog rejected: %v", c.errs)
	}
}

func TestErrorLocale(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "Makefile", "x:\n\t@true\n")
	writeFixtureFile(t, root, "contracts/plug/i18n/_base.yaml", "default_locale: zh-CN\nlocales: [ zh-CN ]\n")
	writeFixtureFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"plug.i18n.auth.strings.TokenInvalid":"wrong","plug.i18n.auth.strings.Extra":"y"}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{
		"plug.i18n.auth.strings.TokenInvalid": {"zh-CN": "x"},
		"plug.i18n.auth.strings.Missing":      {"zh-CN": "m"},
	})
	got := strings.Join(c.errs, "\n")
	mustContainRule(t, c.errs, "error-i18n-locale")
	for _, want := range []string{
		"missing i18n key plug.i18n.auth.strings.Missing",
		"i18n message mismatch for plug.i18n.auth.strings.TokenInvalid",
		"unknown i18n key plug.i18n.auth.strings.Extra",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	c.errs = nil
	os.Remove(filepath.Join(root, "apps/web/admin/src/shared/locales/zh-CN.json"))
	c.checkErrorLocales(map[string]map[string]string{"plug.i18n.auth.strings.TokenInvalid": {"zh-CN": "x"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "locale catalog missing") {
		t.Fatalf("missing catalog not reported: %v", c.errs)
	}
}

func TestErrorLocalesMulti(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "Makefile", "x:\n\t@true\n")
	writeFixtureFile(t, root, "contracts/plug/i18n/_base.yaml", "default_locale: zh-CN\nlocales: [ zh-CN, en ]\n")
	writeFixtureFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"plug.i18n.auth.strings.TokenInvalid":"x"}`)
	writeFixtureFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"plug.i18n.auth.strings.TokenInvalid":"Invalid token"}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{"plug.i18n.auth.strings.TokenInvalid": {"zh-CN": "x", "en": "Invalid token"}})
	if len(c.errs) != 0 {
		t.Fatalf("multi locale valid reported: %v", c.errs)
	}

	writeFixtureFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"plug.i18n.auth":{}}`)
	c.errs = nil
	c.checkErrorLocales(map[string]map[string]string{"plug.i18n.auth.strings.TokenInvalid": {"zh-CN": "x", "en": "Invalid token"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "en.json: missing i18n key plug.i18n.auth.strings.TokenInvalid") {
		t.Fatalf("en missing key not reported: %v", c.errs)
	}
}

func TestPlugErrorUsedByRequired(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "wire",
		"i18n": "plug.i18n.account.strings.X",
	})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "wire entry requires used_by") {
		t.Fatalf("missing wire used_by not rejected: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-entry-variant")
}

func TestFlowRejectsInternalError(t *testing.T) {
	c := &Checker{
		backendErrSet:  map[string]bool{"InfraX": true},
		backendErrFull: map[string]bool{"plug.errors.system.errors.InfraX": true},
	}
	c.checkFlowOperationErrors("view.flows.x.operations.op", "view.flows.x", "op", []flowStep{{
		ID:   "step",
		Kind: "backend",
		Errors: []flowStepError{{
			Code:    "plug.errors.system.errors.InfraX",
			Sources: []string{"self"},
		}},
	}}, nil, "")
	mustContainRule(t, c.errs, "error-kind")
}

func TestHTTPCodeMappingRejectsDuplicateCode(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			Codes: openapispec.CodeTables{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 1001, Description: "x"}}},
			},
			Errors: map[string]openapispec.WireErrorCode{
				"plug.errors.base.errors.A": {Code: 10001, Status: 500},
				"plug.errors.base.errors.B": {Code: 10001, Status: 500},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"plug.errors.base.errors.A": true, "plug.errors.base.errors.B": true},
		backendErrFull: map[string]bool{},
	}
	writeFixtureFile(t, c.root, "contracts/plug/registry.yaml", "modules: {}\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code 10001 of plug.errors.base.errors.B duplicates plug.errors.base.errors.A") {
		t.Fatalf("duplicate code not reported: %v", c.errs)
	}
}

func TestHTTPCodeMappingRequiresModuleCodes(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			Codes: openapispec.CodeTables{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {}},
			},
			Errors: map[string]openapispec.WireErrorCode{
				"plug.errors.base.errors.A": {Code: 10001, Status: 500},
			},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"plug.errors.base.errors.A": true},
		backendErrFull: map[string]bool{},
	}
	writeFixtureFile(t, c.root, "contracts/plug/registry.yaml", "modules: {}\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "codes.base.codes is missing wire code 10001") {
		t.Fatalf("missing module code not reported: %v", c.errs)
	}
}

func TestHTTPCodeMappingRequiresWideRange(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			Codes: openapispec.CodeTables{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 1000, Max: 1999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 1001, Description: "x"}}},
			},
			Status: map[int]openapispec.StatusMappingRule{500: {When: "internal", OpenAPIComponents: "Internal"}},
			Errors: map[string]openapispec.WireErrorCode{"plug.errors.base.errors.A": {Code: 1001, Status: 500}},
		},
	}
	c := &Checker{
		root:           t.TempDir(),
		wireErrSet:     map[string]bool{"plug.errors.base.errors.A": true},
		backendErrFull: map[string]bool{},
	}
	writeFixtureFile(t, c.root, "contracts/plug/registry.yaml", "modules: {}\n")
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "codes.base.ranges must span exactly 10000 codes") {
		t.Fatalf("narrow range not reported: %v", c.errs)
	}
}

func TestHTTPCodeUsageRequiresOperation(t *testing.T) {
	policy := openapispec.HTTPPolicy{ErrorCodes: openapispec.ErrorCodePolicy{Errors: map[string]openapispec.WireErrorCode{
		"plug.errors.account.errors.Unused": {Code: 60001, Status: 409},
	}}}
	c := &Checker{httpUsedCodes: map[string]bool{}}
	c.checkHTTPCodeUsage(policy)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "code 60001 of plug.errors.account.errors.Unused is not used") {
		t.Fatalf("unused code not reported: %v", c.errs)
	}
}

func TestHTTPCodeMappingRejectsNonWireKinds(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			Codes: openapispec.CodeTables{
				Ranges: map[string]openapispec.BizRange{"base": {Min: 10000, Max: 19999}, "account": {Min: 20000, Max: 29999}, "system": {Min: 30000, Max: 39999}},
				Codes:  map[string][]openapispec.ModuleCode{"base": {{Code: 10001, Description: "x"}}, "account": {}, "system": {}},
			},
			Status:              map[int]openapispec.StatusMappingRule{500: {When: "x", OpenAPIComponents: "Internal"}},
			Errors:              map[string]openapispec.WireErrorCode{"plug.errors.base.errors.CommonInternal": {Code: 10001, Status: 500}, "plug.errors.account.errors.FrontendX": {Code: 20001, Status: 500}},
			WireMappingFallback: "plug.errors.base.errors.Missing",
			WireMappings:        map[string][]string{"plug.errors.base.errors.CommonInternal": {}},
		},
	}
	c := &Checker{
		root:            t.TempDir(),
		wireErrSet:      map[string]bool{"plug.errors.base.errors.CommonInternal": true},
		frontendErrFull: map[string]bool{"plug.errors.account.errors.FrontendX": true},
		backendErrFull:  map[string]bool{"plug.errors.system.errors.BackendY": true},
	}
	writeFixtureFile(t, c.root, "contracts/plug/registry.yaml", "modules:\n  account: { summary: \"account\" }\n  system: { summary: \"system\" }\n")
	policy.ErrorCodes.Status[500] = openapispec.StatusMappingRule{When: "x", OpenAPIComponents: "Internal"}
	policy.ErrorCodes.Codes.Codes["account"] = []openapispec.ModuleCode{{Code: 20001, Description: "x"}}
	c.checkHTTPCodeMappingPolicy("response.yaml", policy)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"errors.plug.errors.account.errors.FrontendX must be a wire error",
		"wire_mapping_fallback plug.errors.base.errors.Missing must be declared in errors",
		"wire_mappings.plug.errors.base.errors.CommonInternal must have at least one target",
		"backend error plug.errors.system.errors.BackendY has no wire_mappings entry",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestFlowFrontendErrorKind(t *testing.T) {
	c := &Checker{
		frontendErrSet:  map[string]bool{"FrontendX": true},
		frontendErrFull: map[string]bool{"plug.errors.account.errors.FrontendX": true},
	}
	c.checkFlowOperationErrors("view.flows.x.operations.op", "view.flows.x", "op", []flowStep{{
		ID:     "step",
		Kind:   "backend",
		Errors: []flowStepError{{Code: "plug.errors.account.errors.FrontendX", Sources: []string{"self"}}},
	}}, nil, "")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[error-kind]") || !strings.Contains(got, "frontend error") {
		t.Fatalf("frontend error in backend step not reported: %v", c.errs)
	}
}
