package main

import (
	"strings"
	"testing"
)

func TestRenderGo(t *testing.T) {
	out := renderGo(
		[]wireEntry{
			{Module: "base", Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "platform.i18n.base.strings.bad_request", Message: "x"},
			{Module: "base", Code: "COMMON_UNAVAILABLE", BizCode: 1010, Status: 503, I18n: "platform.i18n.base.strings.unavailable", Message: "x"},
			{Module: "auth", Code: "AUTH_TOKEN_INVALID", BizCode: 3001, Status: 401, I18n: "platform.i18n.auth.strings.token_invalid", Message: "x"},
		},
		[]frontendEntry{{Module: "account", Code: "FORM_INVALID", I18n: "platform.i18n.account.strings.form_invalid", Message: "x"}},
		[]backendEntry{
			{Module: "system", Code: "INFRA_DB_UNAVAILABLE", LogLevel: "error", Message: "x", Wire: "platform.errors.base.errors.COMMON_UNAVAILABLE"},
		},
	)
	for _, want := range []string{
		`CommonBadRequest`,
		`"platform.errors.base.errors.COMMON_BAD_REQUEST"`,
		`AuthTokenInvalid`,
		`"platform.errors.auth.errors.AUTH_TOKEN_INVALID"`,
		`InfraDbUnavailable`,
		`"platform.errors.system.errors.INFRA_DB_UNAVAILABLE"`,
		`Class: ClassWire`,
		`Class: ClassBackend`,
		`Class: ClassFrontend`,
		`FormInvalid`,
		`WireMappings`,
		`InfraDbUnavailable: CommonUnavailable,`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderGo missing %q:\n%s", want, out)
		}
	}
}

func TestRenderMarkdown(t *testing.T) {
	out := renderMarkdown(
		[]wireEntry{
			{Module: "base", Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "platform.i18n.base.strings.bad_request", Message: "请求参数不合法"},
			{Module: "account", Code: "ACCOUNT_NOT_FOUND", BizCode: 2001, Status: 404, I18n: "platform.i18n.account.strings.not_found", Message: "a|b"},
		},
		[]frontendEntry{{Module: "account", Code: "FORM_INVALID", I18n: "platform.i18n.account.strings.form_invalid", Message: "x"}},
		[]backendEntry{
			{Module: "system", Code: "INFRA_DB_UNAVAILABLE", LogLevel: "error", Message: "x", Wire: "platform.errors.base.errors.COMMON_UNAVAILABLE"},
		},
	)
	for _, want := range []string{
		"`platform.errors.base.errors.COMMON_BAD_REQUEST`",
		"`platform.errors.account.errors.ACCOUNT_NOT_FOUND`",
		"`platform.i18n.account.strings.not_found`",
		"a\\|b",
		"仅后端错误",
		"`platform.errors.system.errors.INFRA_DB_UNAVAILABLE`",
		"`platform.errors.base.errors.COMMON_UNAVAILABLE`",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderMarkdown missing %q:\n%s", want, out)
		}
	}
}

func TestRenderTS(t *testing.T) {
	out := renderTS([]wireEntry{{Module: "base", Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "platform.i18n.base.strings.bad_request", Message: "x"}}, nil)
	for _, want := range []string{
		`1001: { code: "platform.errors.base.errors.COMMON_BAD_REQUEST"`,
		`"platform.errors.base.errors.COMMON_BAD_REQUEST": { code: "platform.errors.base.errors.COMMON_BAD_REQUEST"`,
		`export function apiError(`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderTS missing %q:\n%s", want, out)
		}
	}
}

func TestRenderFrontend(t *testing.T) {
	frontend := []frontendEntry{{Module: "account", Code: "FRONTEND_INVALID", I18n: "platform.i18n.account.strings.frontend_invalid", Message: "x"}}
	goOut := renderGo(nil, frontend, nil)
	if !strings.Contains(goOut, "FrontendInvalid") || !strings.Contains(goOut, "Class: ClassFrontend") {
		t.Fatalf("frontend error missing from Go catalog:\n%s", goOut)
	}
	mdOut := renderMarkdown(nil, frontend, nil)
	if !strings.Contains(mdOut, "前端错误（frontend）") || !strings.Contains(mdOut, "platform.errors.account.errors.FRONTEND_INVALID") {
		t.Fatalf("frontend error missing from markdown:\n%s", mdOut)
	}
	tsOut := renderTS(nil, frontend)
	if !strings.Contains(tsOut, "bizCode?: number") || !strings.Contains(tsOut, `"platform.errors.account.errors.FRONTEND_INVALID": { code: "platform.errors.account.errors.FRONTEND_INVALID", i18n:`) {
		t.Fatalf("frontend error missing from TS:\n%s", tsOut)
	}
}
