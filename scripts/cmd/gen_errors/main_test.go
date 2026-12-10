package main

import (
	"strings"
	"testing"
)

func TestRenderGo(t *testing.T) {
	out := renderGo(
		[]wireEntry{
			{Module: "common", Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "platform.i18n.common.bad_request", Message: "x"},
			{Module: "common", Code: "COMMON_UNAVAILABLE", BizCode: 1010, Status: 503, I18n: "platform.i18n.common.unavailable", Message: "x"},
			{Module: "auth", Code: "AUTH_TOKEN_INVALID", BizCode: 3001, Status: 401, I18n: "platform.i18n.auth.token_invalid", Message: "x"},
		},
		[]internalEntry{
			{Module: "system", Code: "INFRA_DB_UNAVAILABLE", LogLevel: "error", Message: "x", Wire: "platform.errors.common.COMMON_UNAVAILABLE"},
		},
	)
	for _, want := range []string{
		`CommonBadRequest`,
		`"platform.errors.common.COMMON_BAD_REQUEST"`,
		`AuthTokenInvalid`,
		`"platform.errors.auth.AUTH_TOKEN_INVALID"`,
		`InfraDbUnavailable`,
		`"platform.errors.system.INFRA_DB_UNAVAILABLE"`,
		`Class: ClassWire`,
		`Class: ClassInternal`,
		`InternalMappings`,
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
			{Module: "common", Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "platform.i18n.common.bad_request", Message: "请求参数不合法"},
			{Module: "account", Code: "ACCOUNT_NOT_FOUND", BizCode: 2001, Status: 404, I18n: "platform.i18n.account.not_found", Message: "a|b"},
		},
		[]internalEntry{
			{Module: "system", Code: "INFRA_DB_UNAVAILABLE", LogLevel: "error", Message: "x", Wire: "platform.errors.common.COMMON_UNAVAILABLE"},
		},
	)
	for _, want := range []string{
		"`platform.errors.common.COMMON_BAD_REQUEST`",
		"`platform.errors.account.ACCOUNT_NOT_FOUND`",
		"`platform.i18n.account.not_found`",
		"a\\|b",
		"仅后端错误",
		"`platform.errors.system.INFRA_DB_UNAVAILABLE`",
		"`platform.errors.common.COMMON_UNAVAILABLE`",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderMarkdown missing %q:\n%s", want, out)
		}
	}
}

func TestRenderTS(t *testing.T) {
	out := renderTS([]wireEntry{{Module: "common", Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "platform.i18n.common.bad_request", Message: "x"}})
	for _, want := range []string{
		`1001: { code: "platform.errors.common.COMMON_BAD_REQUEST"`,
		`"platform.errors.common.COMMON_BAD_REQUEST": { code: "platform.errors.common.COMMON_BAD_REQUEST"`,
		`export function apiError(`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderTS missing %q:\n%s", want, out)
		}
	}
}

func TestRenderFrontendWire(t *testing.T) {
	frontend := wireEntry{Module: "account", Code: "FRONTEND_INVALID", I18n: "platform.i18n.account.frontend_invalid", Message: "x"}
	goOut := renderGo([]wireEntry{frontend}, nil)
	if strings.Contains(goOut, "FrontendInvalid") {
		t.Fatalf("frontend wire must not enter Go catalog:\n%s", goOut)
	}
	mdOut := renderMarkdown([]wireEntry{frontend}, nil)
	if !strings.Contains(mdOut, "前端 wire 错误") || !strings.Contains(mdOut, "platform.errors.account.FRONTEND_INVALID") {
		t.Fatalf("frontend wire missing from markdown:\n%s", mdOut)
	}
	tsOut := renderTS([]wireEntry{frontend})
	if !strings.Contains(tsOut, "bizCode?: number") || !strings.Contains(tsOut, `"platform.errors.account.FRONTEND_INVALID": { code: "platform.errors.account.FRONTEND_INVALID", i18n:`) {
		t.Fatalf("frontend wire missing from TS:\n%s", tsOut)
	}
}
