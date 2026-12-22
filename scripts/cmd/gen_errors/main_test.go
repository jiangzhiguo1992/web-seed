package main

import (
	"strings"
	"testing"
)

func TestRenderGo(t *testing.T) {
	out := renderGo(
		[]wireEntry{
			{Module: "base", Code: "CommonBadRequest", BizCode: 1001, Status: 400, I18n: "platform.i18n.base.strings.bad_request", Message: "x"},
			{Module: "base", Code: "CommonUnavailable", BizCode: 1010, Status: 503, I18n: "platform.i18n.base.strings.unavailable", Message: "x"},
			{Module: "auth", Code: "AuthTokenInvalid", BizCode: 3001, Status: 401, I18n: "platform.i18n.auth.strings.token_invalid", Message: "x"},
		},
		[]frontendEntry{{Module: "account", Code: "FormInvalid", I18n: "platform.i18n.account.strings.form_invalid", Message: "x"}},
		[]backendEntry{
			{Module: "system", Code: "InfraDbUnavailable", LogLevel: "error", Message: "x", Wire: "platform.errors.base.errors.CommonUnavailable"},
		},
	)
	for _, want := range []string{
		`CommonBadRequest`,
		`"platform.errors.base.errors.CommonBadRequest"`,
		`AuthTokenInvalid`,
		`"platform.errors.auth.errors.AuthTokenInvalid"`,
		`InfraDbUnavailable`,
		`"platform.errors.system.errors.InfraDbUnavailable"`,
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
			{Module: "base", Code: "CommonBadRequest", BizCode: 1001, Status: 400, I18n: "platform.i18n.base.strings.bad_request", Message: "请求参数不合法"},
			{Module: "account", Code: "AccountNotFound", BizCode: 2001, Status: 404, I18n: "platform.i18n.account.strings.not_found", Message: "a|b"},
		},
		[]frontendEntry{{Module: "account", Code: "FormInvalid", I18n: "platform.i18n.account.strings.form_invalid", Message: "x"}},
		[]backendEntry{
			{Module: "system", Code: "InfraDbUnavailable", LogLevel: "error", Message: "x", Wire: "platform.errors.base.errors.CommonUnavailable"},
		},
	)
	for _, want := range []string{
		"`platform.errors.base.errors.CommonBadRequest`",
		"`platform.errors.account.errors.AccountNotFound`",
		"`platform.i18n.account.strings.not_found`",
		"a\\|b",
		"仅后端错误",
		"`platform.errors.system.errors.InfraDbUnavailable`",
		"`platform.errors.base.errors.CommonUnavailable`",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderMarkdown missing %q:\n%s", want, out)
		}
	}
}

func TestRenderTS(t *testing.T) {
	out := renderTS([]wireEntry{{Module: "base", Code: "CommonBadRequest", BizCode: 1001, Status: 400, I18n: "platform.i18n.base.strings.bad_request", Message: "x"}}, nil)
	for _, want := range []string{
		`1001: { code: "platform.errors.base.errors.CommonBadRequest"`,
		`"platform.errors.base.errors.CommonBadRequest": { code: "platform.errors.base.errors.CommonBadRequest"`,
		`export function apiError(`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderTS missing %q:\n%s", want, out)
		}
	}
}

func TestRenderFrontend(t *testing.T) {
	frontend := []frontendEntry{{Module: "account", Code: "FrontendInvalid", I18n: "platform.i18n.account.strings.frontend_invalid", Message: "x"}}
	goOut := renderGo(nil, frontend, nil)
	if !strings.Contains(goOut, "FrontendInvalid") || !strings.Contains(goOut, "Class: ClassFrontend") {
		t.Fatalf("frontend error missing from Go catalog:\n%s", goOut)
	}
	mdOut := renderMarkdown(nil, frontend, nil)
	if !strings.Contains(mdOut, "前端错误（frontend）") || !strings.Contains(mdOut, "platform.errors.account.errors.FrontendInvalid") {
		t.Fatalf("frontend error missing from markdown:\n%s", mdOut)
	}
	tsOut := renderTS(nil, frontend)
	if !strings.Contains(tsOut, "bizCode?: number") || !strings.Contains(tsOut, `"platform.errors.account.errors.FrontendInvalid": { code: "platform.errors.account.errors.FrontendInvalid", i18n:`) {
		t.Fatalf("frontend error missing from TS:\n%s", tsOut)
	}
}
