package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestErrorFilePlacement(t *testing.T) {
	cases := []struct {
		name, stem string
		doc        map[string]any
		want       string
	}{
		{"base errors", "_base", map[string]any{"errors": []any{}}, "_base.yaml must not declare errors"},
		{"base lists", "_base", map[string]any{"internal_errors": []any{}}, "_base.yaml must not declare internal_errors"},
		{"domain naming", "token", map[string]any{"naming": map[string]any{}, "errors": []any{}}, "naming is only allowed in _base.yaml"},
		{"domain common", "token", map[string]any{"common_errors": []any{}}, "common_errors is only allowed in _base.yaml"},
		{"common internal", "common", map[string]any{"internal_errors": []any{}}, "common.yaml must not declare internal_errors"},
		{"infra wire", "infra", map[string]any{"errors": []any{}}, "infra.yaml must not declare errors"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{}
			c.checkErrorFilePlacement(tc.stem+".yaml", tc.stem, tc.doc)
			if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[error-file-placement]") || !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got %v", tc.want, c.errs)
			}
		})
	}
	c := &Checker{}
	c.checkErrorFilePlacement("token.yaml", "token", map[string]any{"module": "auth", "errors": []any{}})
	if len(c.errs) != 0 {
		t.Fatalf("valid domain file reported: %v", c.errs)
	}
	c = &Checker{}
	c.checkErrorFilePlacement("infra.yaml", "infra", map[string]any{"module": "system", "internal_errors": []any{}})
	if len(c.errs) != 0 {
		t.Fatalf("valid infra file reported: %v", c.errs)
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
naming: {pattern: "<DOMAIN>_<REASON>", common_prefix: COMMON_}
biz_code:
  success_code: 0
  ranges: {common: [1000, 1999], account: [2000, 2999]}
mapping_rules:
  - {status: 500, when: "x"}
internal_fallback: platform.errors.COMMON_INTERNAL
`)
	writeCapFile(t, root, "contracts/platform/errors/common.yaml", `id: platform.errors.common
summary: "x"
schema_version: 1
stability: stable
do_not: []
errors:
  - { id: COMMON_INTERNAL, biz_code: 1001, status: 500, retryable: true, i18n: errors.common.internal, message: "x", used_by: [] }
  - { id: COMMON_INTERNAL, biz_code: 1001, status: 500, retryable: true, i18n: errors.common.internal, message: "x", used_by: [] }
  - { id: WRONG_INTERNAL, biz_code: 1002, status: 400, retryable: true, i18n: errors.wrong_internal, message: "x", used_by: [] }
`)
	writeCapFile(t, root, "contracts/platform/errors/account.yaml", `id: platform.errors.account
summary: "x"
schema_version: 1
stability: stable
do_not: []
errors:
  - { id: ACCOUNT_X, biz_code: 2001, status: 500, retryable: true, i18n: errors.account.x, message: "x", used_by: [] }
internal_errors:
  - { id: ACCOUNT_Y, retryable: true, log_level: error, message: "x", maps_to: platform.errors.COMMON_MISSING }
`)
	c := &Checker{root: root}
	c.checkErrorFiles()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"duplicate \"COMMON_INTERNAL\"",
		"[error-naming]",
		"common error code must start with COMMON_",
		"status 400 is not in mapping_rules",
		"[error-domain-file]",
		"[error-maps-to]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestErrorDomainFile(t *testing.T) {
	c := &Checker{}
	c.checkErrorDomain("account.yaml", "account", "AUTH_TOKEN_INVALID")
	mustContainRule(t, c.errs, "error-domain-file")
	c.errs = nil
	c.checkErrorDomain("account.yaml", "account", "NOUNDERSCORE")
	mustContainRule(t, c.errs, "error-naming")
}

func TestErrorMapsTo(t *testing.T) {
	c := &Checker{errCodeSet: map[string]bool{"COMMON_UNAVAILABLE": true, "ACCOUNT_NOT_FOUND": true}}
	c.checkMapsTo("INFRA_X", "platform.errors.ACCOUNT_NOT_FOUND")
	mustContainRule(t, c.errs, "error-maps-to")
	c.errs = nil
	c.checkMapsTo("INFRA_X", "platform.errors.COMMON_UNAVAILABLE")
	if len(c.errs) != 0 {
		t.Fatalf("valid maps_to reported: %v", c.errs)
	}
}

func TestErrorExposure(t *testing.T) {
	c := &Checker{internalErrSet: map[string]bool{"INFRA_X": true}, errCodeSet: map[string]bool{}}
	c.checkQueryErrors(&queryInfo{File: "x.yaml", ID: "data.queries.x.queries.q", Errors: []string{"platform.errors.INFRA_X"}})
	mustContainRule(t, c.errs, "error-exposure")
}

func TestErrorReachable(t *testing.T) {
	c := &Checker{
		errCodeSet:     map[string]bool{"ACCOUNT_X": true, "COMMON_INTERNAL": true},
		internalErrSet: map[string]bool{},
		httpOps:        map[string]httpOpInfo{},
		errorUsedBy:    map[string][]string{},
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
	c := &Checker{
		errCodeSet:  map[string]bool{"ACCOUNT_X": true},
		httpOps:     map[string]httpOpInfo{"cap.protocols.http.account.paths./x.get": {StatusErrors: map[int]map[string]bool{500: {"platform.errors.ACCOUNT_X": true}}}},
		errorUsedBy: map[string][]string{},
	}
	c.checkErrorUsedBy()
	mustContainRule(t, c.errs, "error-used-by")
	c.errs = nil
	c.errorUsedBy = map[string][]string{"platform.errors.ACCOUNT_X": {"cap.protocols.http.account.paths./x.get"}}
	c.checkErrorUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("valid used_by reported: %v", c.errs)
	}
}

func TestErrorI18nDerivation(t *testing.T) {
	c := &Checker{}
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.strings.errors.auth.wrong",
	}, false, "auth")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[error-i18n-derivation]") || !strings.Contains(got, "platform.i18n.strings.errors.auth.token_invalid") {
		t.Fatalf("i18n mismatch not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkErrorI18n("token.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.strings.errors.auth.token_invalid",
	}, false, "auth")
	if len(c.errs) != 0 {
		t.Fatalf("valid i18n reported: %v", c.errs)
	}
}

func TestErrorModule(t *testing.T) {
	c := &Checker{}
	c.checkErrorModule("token.yaml", "ghost", moduleSet{"account": true})
	mustContainRule(t, c.errs, "error-module")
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
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.strings.errors.auth.token_invalid",
	}, map[string]map[string]string{}, []string{"zh-CN"}, false)
	mustContainRule(t, c.errs, "error-i18n-catalog")

	c.errs = nil
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.strings.errors.auth.token_invalid",
	}, map[string]map[string]string{"errors.auth.token_invalid": {"zh-CN": "x"}}, []string{"zh-CN", "en"}, false)
	if !strings.Contains(strings.Join(c.errs, "\n"), "missing locale en") {
		t.Fatalf("missing locale not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "error-i18n-catalog")

	c.errs = nil
	c.checkErrorI18nCatalog("auth.yaml", 0, map[string]any{
		"id": "AUTH_TOKEN_INVALID", "i18n": "platform.i18n.strings.errors.auth.token_invalid",
	}, map[string]map[string]string{"errors.auth.token_invalid": {"zh-CN": "x", "en": "Invalid token"}}, []string{"zh-CN", "en"}, false)
	if len(c.errs) != 0 {
		t.Fatalf("valid catalog rejected: %v", c.errs)
	}
}

func TestErrorLocale(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "Makefile", "x:\n\t@true\n")
	writeCapFile(t, root, "contracts/project.yaml", "defaults: { locale: zh-CN }\n")
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"errors":{"auth":{"token_invalid":"wrong","extra":"y"}}}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{
		"errors.auth.token_invalid": {"zh-CN": "x"},
		"errors.auth.missing":       {"zh-CN": "m"},
	})
	got := strings.Join(c.errs, "\n")
	mustContainRule(t, c.errs, "error-i18n-locale")
	for _, want := range []string{
		"missing i18n key errors.auth.missing",
		"i18n message mismatch for errors.auth.token_invalid",
		"unknown i18n key errors.auth.extra",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	c.errs = nil
	os.Remove(filepath.Join(root, "apps/web/admin/src/shared/locales/zh-CN.json"))
	c.checkErrorLocales(map[string]map[string]string{"errors.auth.token_invalid": {"zh-CN": "x"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "locale catalog missing") {
		t.Fatalf("missing catalog not reported: %v", c.errs)
	}
}

func TestErrorLocalesMulti(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "Makefile", "x:\n\t@true\n")
	writeCapFile(t, root, "contracts/project.yaml", "defaults: { locale: zh-CN, locales: [zh-CN, en] }\n")
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/zh-CN.json", `{"errors":{"auth":{"token_invalid":"x"}}}`)
	writeCapFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"errors":{"auth":{"token_invalid":"Invalid token"}}}`)
	c := &Checker{root: root}
	c.checkErrorLocales(map[string]map[string]string{"errors.auth.token_invalid": {"zh-CN": "x", "en": "Invalid token"}})
	if len(c.errs) != 0 {
		t.Fatalf("multi locale valid reported: %v", c.errs)
	}

	writeCapFile(t, root, "apps/web/admin/src/shared/locales/en.json", `{"errors":{"auth":{}}}`)
	c.errs = nil
	c.checkErrorLocales(map[string]map[string]string{"errors.auth.token_invalid": {"zh-CN": "x", "en": "Invalid token"}})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "en.json: missing i18n key errors.auth.token_invalid") {
		t.Fatalf("en missing key not reported: %v", c.errs)
	}
}

func TestPlatformErrorUsedByRequired(t *testing.T) {
	repoRoot, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, err := loadSchema(filepath.Join(repoRoot, "contracts/_meta/platform.errors.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{
		"id": "platform.errors.x", "summary": "x", "schema_version": 1,
		"stability": "draft", "do_not": []any{},
		"errors": []any{map[string]any{
			"id": "X", "biz_code": 1001, "status": 500, "retryable": true,
			"i18n": "x", "message": "x",
		}},
	}
	c := &Checker{}
	c.validateDoc(doc, schema.Fields, "x.yaml")
	if !strings.Contains(strings.Join(c.errs, "\n"), `missing required field "used_by"`) {
		t.Fatalf("missing platform error used_by not rejected: %v", c.errs)
	}
}
