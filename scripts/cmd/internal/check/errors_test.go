package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

func wireError(id, i18n string) map[string]any {
	return map[string]any{
		"id": id, "kind": "wire", "i18n": i18n, "used_by": []any{},
	}
}

func internalError(id, mapsTo string) map[string]any {
	return map[string]any{
		"id": id, "kind": "internal",
		"log_level": "error", "message": "x", "maps_to": mapsTo,
	}
}

func TestErrorFilePlacement(t *testing.T) {
	cases := []struct {
		name, stem string
		doc        map[string]any
		want       string
	}{
		{"domain owner", "token", map[string]any{"errors": []any{wireError("TOKEN_X", "platform.i18n.auth.x")}}, "owner_module is required"},
		{"common internal", "common", map[string]any{"owner_module": "common", "errors": []any{internalError("COMMON_X", "platform.errors.common.COMMON_INTERNAL")}}, "common.yaml only allows wire entries"},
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
	c.checkErrorFilePlacement("token.yaml", "token", map[string]any{"owner_module": "auth", "errors": []any{wireError("TOKEN_X", "platform.i18n.auth.x")}})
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
	writeCapFile(t, root, "contracts/platform/errors/common.yaml", `id: platform.errors.common
summary: "x"
schema_version: 1
stability: stable
do_not: []
owner_module: platform.registry.modules.common
errors:
  - { id: COMMON_INTERNAL, kind: wire, i18n: platform.i18n.common.internal }
  - { id: COMMON_INTERNAL, kind: wire, i18n: platform.i18n.common.internal }
  - { id: WRONG_INTERNAL, kind: wire, i18n: platform.i18n.common.wrong_internal, used_by: [] }
`)
	writeCapFile(t, root, "contracts/platform/errors/account.yaml", `id: platform.errors.account
summary: "x"
schema_version: 1
stability: stable
do_not: []
owner_module: platform.registry.modules.account
errors:
  - { id: ACCOUNT_X, kind: wire, i18n: platform.i18n.account.x, used_by: [] }
  - { id: ACCOUNT_Y, kind: internal, log_level: error, message: "x", maps_to: platform.errors.common.COMMON_MISSING }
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
	writeCapFile(t, root, "contracts/platform/protocol/http_conventions.yaml", `envelope: { success_code: 0 }
error_codes:
  ranges: { common: [ { min: 1000, max: 1999 } ], account: [ { min: 2000, max: 2999 } ], system: [ { min: 7000, max: 9999 } ] }
  mapping_rules:
    - { status: 500, when: "internal" }
  codes:
    platform.errors.common.COMMON_INTERNAL: { biz_code: 1001, status: 500 }
    platform.errors.account.ACCOUNT_X: { biz_code: 2001, status: 500 }
  internal_fallback: platform.errors.common.COMMON_INTERNAL
`)
	writeI18nModules(t, root, "common", "account", "system", "audit", "notification")
	c := &Checker{root: root}
	c.checkErrorFiles()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"duplicate \"COMMON_INTERNAL\"",
		"[error-maps-to]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestErrorOwnerModule(t *testing.T) {
	c := &Checker{}
	c.checkErrorOwnerModule("token.yaml", "ghost", moduleSet{"account": true})
	mustContainRule(t, c.errs, "error-owner-module")
	c.errs = nil
	c.checkErrorFileRegistry(moduleSet{"account": true, "auth": true}, map[string]bool{"account": true})
	mustContainRule(t, c.errs, "error-file-registry")
}

func TestErrorMapsTo(t *testing.T) {
	c := &Checker{errCodeSet: map[string]bool{"COMMON_UNAVAILABLE": true, "ACCOUNT_NOT_FOUND": true}, wireErrSet: map[string]bool{"platform.errors.account.ACCOUNT_NOT_FOUND": true, "platform.errors.common.COMMON_UNAVAILABLE": true}, errorStatus: map[string]int{"COMMON_UNAVAILABLE": 503, "ACCOUNT_NOT_FOUND": 404}}
	c.checkMapsTo("INFRA_X", "platform.errors.account.ACCOUNT_NOT_FOUND")
	if len(c.errs) != 0 {
		t.Fatalf("non-common wire maps_to reported: %v", c.errs)
	}
	c.checkMapsTo("INFRA_X", "platform.errors.common.COMMON_UNAVAILABLE")
	if len(c.errs) != 0 {
		t.Fatalf("valid maps_to reported: %v", c.errs)
	}
	c.checkMapsTo("INFRA_X", "platform.errors.account.MISSING")
	mustContainRule(t, c.errs, "error-maps-to")
	c.errs = nil
	c.wireErrSet["platform.errors.account.FRONTEND"] = true
	c.errCodeSet["FRONTEND"] = true
	c.checkMapsTo("INFRA_X", "platform.errors.account.FRONTEND")
	mustContainRule(t, c.errs, "error-maps-to")
	c.errs = nil
	c.checkInternalFallback("platform.errors.account.ACCOUNT_NOT_FOUND")
	mustContainRule(t, c.errs, "error-maps-to")
	c.errs = nil
	c.checkInternalFallback("platform.errors.common.COMMON_UNAVAILABLE")
	if len(c.errs) != 0 {
		t.Fatalf("valid internal_fallback reported: %v", c.errs)
	}
}

func TestErrorExposure(t *testing.T) {
	c := &Checker{internalErrSet: map[string]bool{"INFRA_X": true}, errCodeSet: map[string]bool{}}
	c.checkQueryErrors(&queryInfo{File: "x.yaml", ID: "data.queries.x.queries.q", Errors: []string{"platform.errors.system.INFRA_X"}})
	mustContainRule(t, c.errs, "error-kind")
}

func TestErrorReachable(t *testing.T) {
	c := &Checker{
		errCodeSet:     map[string]bool{"ACCOUNT_X": true, "COMMON_INTERNAL": true},
		internalErrSet: map[string]bool{},
		httpOps:        map[string]httpOpInfo{},
		errorStatus:    map[string]int{"ACCOUNT_X": 500},
		errorUsedBy: map[string][]i18nusage.Ref{
			"platform.errors.account.ACCOUNT_X":      {},
			"platform.errors.common.COMMON_INTERNAL": {},
		},
	}
	c.checkErrorUsedBy()
	mustContainRule(t, c.errs, "error-reachable")
	for _, err := range c.errs {
		if strings.Contains(err, "COMMON_INTERNAL") {
			t.Fatalf("COMMON_* must not be reported as unreachable: %v", c.errs)
		}
	}
}

func TestErrorUsedByOperations(t *testing.T) {
	file := "cap.protocols.http.account"
	c := &Checker{
		errCodeSet:  map[string]bool{"ACCOUNT_X": true},
		errorStatus: map[string]int{"ACCOUNT_X": 500},
		httpOps:     map[string]httpOpInfo{"op": {FileID: file, StatusErrors: map[int]map[string]bool{500: {"platform.errors.account.ACCOUNT_X": true}}}},
		errorUsedBy: map[string][]i18nusage.Ref{},
	}
	c.checkErrorUsedBy()
	mustContainRule(t, c.errs, "error-used-by")
	c.errs = nil
	c.errorUsedBy = map[string][]i18nusage.Ref{"platform.errors.account.ACCOUNT_X": {{ID: file, Count: 1}}}
	c.checkErrorUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("valid used_by reported: %v", c.errs)
	}
}

func TestErrorUsedByCount(t *testing.T) {
	errID := "platform.errors.account.ACCOUNT_X"
	file := "cap.protocols.http.account"
	c := &Checker{
		errCodeSet:  map[string]bool{"ACCOUNT_X": true},
		errorStatus: map[string]int{"ACCOUNT_X": 409},
		httpOps: map[string]httpOpInfo{"op": {FileID: file, StatusErrors: map[int]map[string]bool{
			409: {errID: true},
			422: {errID: true},
		}}},
		errorUsedBy: map[string][]i18nusage.Ref{errID: {{ID: file, Count: 2}}},
	}
	c.checkErrorUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("count 2 rejected: %v", c.errs)
	}
	c.errs = nil
	c.errorUsedBy[errID] = []i18nusage.Ref{{ID: file, Count: 1}}
	c.checkErrorUsedBy()
	mustContainRule(t, c.errs, "error-used-by")
}

func TestErrorUsedByCommonFiles(t *testing.T) {
	files := map[string]bool{"cap.protocols.http.account": true, "cap.protocols.http.auth": true}
	common := "platform.errors.common.COMMON_INTERNAL"
	c := &Checker{
		httpFiles: files,
		errorUsedBy: map[string][]i18nusage.Ref{common: {
			{ID: "cap.protocols.http.account", Count: 1},
			{ID: "cap.protocols.http.auth", Count: 1},
		}},
	}
	c.checkErrorUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("valid common used_by reported: %v", c.errs)
	}
}

func TestErrorUsedByInternalFiles(t *testing.T) {
	files := map[string]bool{"cap.protocols.http.account": true}
	internal := "platform.errors.system.INFRA_DB_UNAVAILABLE"
	c := &Checker{
		httpFiles: files,
		errorUsedBy: map[string][]i18nusage.Ref{"platform.errors.common.COMMON_UNAVAILABLE": {
			{ID: "cap.protocols.http.account", Count: 1},
		}},
		internalErrUsedBy: map[string][]i18nusage.Ref{internal: {
			{ID: "cap.protocols.http.account", Count: 1},
		}},
		errorMapsTo: map[string]string{"INFRA_DB_UNAVAILABLE": "platform.errors.common.COMMON_UNAVAILABLE"},
	}
	c.checkErrorUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("valid internal used_by reported: %v", c.errs)
	}
}

func TestErrorUsedByInternalFollowsTarget(t *testing.T) {
	file := "cap.protocols.http.account"
	target := "platform.errors.account.ACCOUNT_X"
	internal := "platform.errors.system.INFRA_DB_UNAVAILABLE"
	c := &Checker{
		httpOps:           map[string]httpOpInfo{"op": {FileID: file, StatusErrors: map[int]map[string]bool{500: {target: true}}}},
		errorStatus:       map[string]int{"ACCOUNT_X": 500},
		errorUsedBy:       map[string][]i18nusage.Ref{target: {{ID: file, Count: 1}}},
		internalErrUsedBy: map[string][]i18nusage.Ref{internal: {{ID: file, Count: 1}}},
		errorMapsTo:       map[string]string{"INFRA_DB_UNAVAILABLE": target},
	}
	c.checkErrorUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("internal target files reported: %v", c.errs)
	}
	c.errs = nil
	c.internalErrUsedBy[internal] = []i18nusage.Ref{{ID: "cap.protocols.http.auth", Count: 1}}
	c.checkErrorUsedBy()
	mustContainRule(t, c.errs, "error-used-by")
}

func TestErrorUsedByFrontendPage(t *testing.T) {
	pageID := "feature.pages.frontend"
	frontend := "platform.errors.common.FRONTEND_INVALID"
	c := &Checker{
		pages: map[string]*pageInfo{pageID: {
			ID: pageID,
			Actions: map[string]pageActionInfo{"submit": {Steps: []pageStepInfo{{
				Errors: []pageErrorInfo{{Code: frontend}},
			}}}},
		}},
		errorUsedBy: map[string][]i18nusage.Ref{frontend: {{ID: pageID, Count: 1}}},
	}
	c.checkErrorUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("frontend page used_by reported: %v", c.errs)
	}
	c.errs = nil
	c.errorUsedBy[frontend] = []i18nusage.Ref{{ID: "feature.pages.other", Count: 1}}
	c.checkErrorUsedBy()
	mustContainRule(t, c.errs, "error-used-by")
}

func TestErrorEntryVariant(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "wire", "i18n": "platform.i18n.account.x", "message": "x",
	})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[error-entry-variant]") || !strings.Contains(got, "wire entry must not declare message") {
		t.Fatalf("wire variant not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Y", "kind": "internal", "log_level": "error", "message": "x",
		"maps_to": "platform.errors.common.COMMON_INTERNAL", "i18n": "platform.i18n.account.y",
	})
	mustContainRule(t, c.errs, "error-entry-variant")
	c.errs = nil
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "Z", "kind": "wire", "i18n": "platform.i18n.account.z", "used_by": []any{},
	})
	if len(c.errs) != 0 {
		t.Fatalf("valid wire variant reported: %v", c.errs)
	}
}

func TestErrorCodeMapping(t *testing.T) {
	policy := openapispec.HTTPPolicy{
		HasErrorCodes: true,
		ErrorCodes: openapispec.ErrorCodePolicy{
			Ranges:       map[string][][2]int{"account": {{2000, 2999}}},
			MappingRules: map[int]string{500: "internal"},
			Codes:        map[string]openapispec.WireErrorCode{"platform.errors.account.ACCOUNT_X": {BizCode: 2001, Status: 500}},
		},
	}
	c := &Checker{errCodeSet: map[string]bool{"ACCOUNT_X": true}, internalErrSet: map[string]bool{"ACCOUNT_Y": true}}
	wire := map[string]string{"platform.errors.account.ACCOUNT_X": "account"}
	c.checkErrorCodeMapping(policy, wire, nil)
	if len(c.errs) != 0 {
		t.Fatalf("valid mapping reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorCodeMapping(policy, map[string]string{"platform.errors.account.ACCOUNT_X": "account", "platform.errors.account.ACCOUNT_FRONTEND": "account"}, nil)
	if len(c.errs) != 0 {
		t.Fatalf("unmapped frontend wire error rejected: %v", c.errs)
	}
	c.errs = nil
	policy.ErrorCodes.Codes["platform.errors.account.ACCOUNT_UNKNOWN"] = openapispec.WireErrorCode{BizCode: 2002, Status: 500}
	c.checkErrorCodeMapping(policy, wire, nil)
	mustContainRule(t, c.errs, "error-code-mapping")
	delete(policy.ErrorCodes.Codes, "platform.errors.account.ACCOUNT_UNKNOWN")

	c.errs = nil
	policy.ErrorCodes.Codes["platform.errors.account.ACCOUNT_X"] = openapispec.WireErrorCode{BizCode: 1999, Status: 500}
	c.checkErrorCodeMapping(policy, wire, nil)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "biz_code 1999 is not in any range") {
		t.Fatalf("range mismatch not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-code-mapping")

	c.errs = nil
	policy.ErrorCodes.Codes["platform.errors.account.ACCOUNT_Y"] = openapispec.WireErrorCode{BizCode: 2002, Status: 500}
	c.checkErrorCodeMapping(policy, wire, map[string]string{"platform.errors.account.ACCOUNT_Y": "account"})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "internal error must not have an error_codes.codes entry") {
		t.Fatalf("internal mapping not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-code-mapping")
}

func TestErrorI18nDerivation(t *testing.T) {
	c := &Checker{}
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.auth.wrong",
	}, "auth")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[error-i18n-derivation]") || !strings.Contains(got, "platform.i18n.auth.token_invalid") {
		t.Fatalf("i18n mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.auth.token_invalid",
	}, "auth")
	if len(c.errs) != 0 {
		t.Fatalf("valid i18n reported: %v", c.errs)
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

func TestErrorI18nCatalog(t *testing.T) {
	c := &Checker{}
	ref := "platform.i18n.auth.token_invalid"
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
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"platform.i18n.auth.token_invalid":"wrong","platform.i18n.auth.extra":"y"}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{
		"platform.i18n.auth.token_invalid": {"zh-CN": "x"},
		"platform.i18n.auth.missing":       {"zh-CN": "m"},
	})
	got := strings.Join(c.errs, "\n")
	mustContainRule(t, c.errs, "error-i18n-locale")
	for _, want := range []string{
		"missing i18n key platform.i18n.auth.missing",
		"i18n message mismatch for platform.i18n.auth.token_invalid",
		"unknown i18n key platform.i18n.auth.extra",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	c.errs = nil
	os.Remove(filepath.Join(root, "apps/web/admin/src/shared/locales/zh-CN.json"))
	c.checkErrorLocales(map[string]map[string]string{"platform.i18n.auth.token_invalid": {"zh-CN": "x"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "locale catalog missing") {
		t.Fatalf("missing catalog not reported: %v", c.errs)
	}
}

func TestErrorLocalesMulti(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "Makefile", "x:\n\t@true\n")
	writeCapFile(t, root, "contracts/project.yaml", "defaults: { locale: zh-CN, locales: [zh-CN, en] }\n")
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"platform.i18n.auth.token_invalid":"x"}`)
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"platform.i18n.auth.token_invalid":"Invalid token"}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{"platform.i18n.auth.token_invalid": {"zh-CN": "x", "en": "Invalid token"}})
	if len(c.errs) != 0 {
		t.Fatalf("multi locale valid reported: %v", c.errs)
	}

	writeCapFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"platform.i18n.auth":{}}`)
	c.errs = nil
	c.checkErrorLocales(map[string]map[string]string{"platform.i18n.auth.token_invalid": {"zh-CN": "x", "en": "Invalid token"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "en.json: missing i18n key platform.i18n.auth.token_invalid") {
		t.Fatalf("en missing key not reported: %v", c.errs)
	}
}

func TestPlatformErrorUsedByRequired(t *testing.T) {
	c := &Checker{}
	c.checkErrorEntryVariant("x.yaml", 0, map[string]any{
		"id": "X", "kind": "wire",
		"i18n": "platform.i18n.account.x",
	})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "wire entry requires used_by") {
		t.Fatalf("missing wire used_by not rejected: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-entry-variant")
}

func TestHTTPErrorCodes(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "platform.errors")
	writeCapFile(t, root, "contracts/platform/errors/common.yaml", `id: platform.errors.common
summary: "x"
schema_version: 1
stability: stable
do_not: []
owner_module: platform.registry.modules.common
errors:
  - { id: COMMON_INTERNAL, kind: wire, i18n: platform.i18n.common.internal }
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", `id: platform.registry
modules:
  common: { summary: "common" }
`)
	writeI18nModules(t, root, "common")
	writeCapFile(t, root, "contracts/platform/protocol/http_conventions.yaml", `envelope: { success_code: 0 }
error_codes:
  ranges: { common: [ { min: 1000, max: 1999 } ] }
  mapping_rules:
    - { status: 500, when: "internal" }
  codes:
    platform.errors.common.COMMON_INTERNAL: { biz_code: 1001, status: 409 }
  internal_fallback: platform.errors.common.COMMON_INTERNAL
`)
	c := &Checker{root: root}
	c.checkErrorFiles()
	mustContainRule(t, c.errs, "http-error-codes")
}
