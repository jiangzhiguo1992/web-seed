package main

import (
	"strings"
	"testing"
)

func TestRenderGo(t *testing.T) {
	out := renderGo(
		[]wireEntry{
			{Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "errors.common.bad_request", Message: "x"},
			{Code: "AUTH_TOKEN_INVALID", BizCode: 3001, Status: 401, Retryable: true, I18n: "errors.auth.token_invalid", Message: "x"},
		},
		[]internalEntry{
			{Code: "INFRA_DB_UNAVAILABLE", Retryable: true, LogLevel: "error", Message: "x", MapsTo: "platform.errors.COMMON_UNAVAILABLE"},
		},
	)
	for _, want := range []string{
		`CommonBadRequest`,
		`"platform.errors.COMMON_BAD_REQUEST"`,
		`AuthTokenInvalid`,
		`"platform.errors.AUTH_TOKEN_INVALID"`,
		`InfraDbUnavailable`,
		`"platform.errors.INFRA_DB_UNAVAILABLE"`,
		`Class: ClassWire`,
		`Class: ClassInternal`,
		`MapsTo: "platform.errors.COMMON_UNAVAILABLE"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderGo missing %q:\n%s", want, out)
		}
	}
}

func TestRenderMarkdown(t *testing.T) {
	out := renderMarkdown(
		[]wireEntry{
			{Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "errors.common.bad_request", Message: "请求参数不合法"},
			{Code: "ACCOUNT_NOT_FOUND", BizCode: 2001, Status: 404, I18n: "errors.account.not_found", Message: "a|b"},
		},
		[]internalEntry{
			{Code: "INFRA_DB_UNAVAILABLE", Retryable: true, LogLevel: "error", Message: "x", MapsTo: "platform.errors.COMMON_UNAVAILABLE"},
		},
	)
	for _, want := range []string{
		"`platform.errors.COMMON_BAD_REQUEST`",
		"`platform.errors.ACCOUNT_NOT_FOUND`",
		"`errors.account.not_found`",
		"a\\|b",
		"仅后端错误",
		"`platform.errors.INFRA_DB_UNAVAILABLE`",
		"`platform.errors.COMMON_UNAVAILABLE`",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderMarkdown missing %q:\n%s", want, out)
		}
	}
}

func TestRenderTS(t *testing.T) {
	out := renderTS([]wireEntry{{Code: "COMMON_BAD_REQUEST", BizCode: 1001, Status: 400, I18n: "errors.common.bad_request", Message: "x"}})
	for _, want := range []string{
		`1001: { code: "platform.errors.COMMON_BAD_REQUEST"`,
		`"platform.errors.COMMON_BAD_REQUEST": { code: "platform.errors.COMMON_BAD_REQUEST"`,
		`export function apiError(`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("renderTS missing %q:\n%s", want, out)
		}
	}
}
