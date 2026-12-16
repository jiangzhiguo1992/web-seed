package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildIncludesOperationsAndErrorCodes(t *testing.T) {
	body, err := build(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		`"cap.protocols.http.account.paths.admin.v1.account/{id}.delete"`,
		`path: "/v1/account/{id}"`,
		`bodyKey: "input"`,
		`auth: "None"`,
		`auth: "Bearer"`,
		`60007: "platform.errors.account.errors.ACCOUNT_ALREADY_DELETED"`,
		`"cap.protocols.http.account.paths.admin.v1.account.get": { method: "get", path: "/v1/account", pathParams: [], queryParams: ["status", "offset", "limit"], bodyKey: null, auth: "Bearer" }`,
		`"cap.protocols.http.dictionary.paths.admin.v1.dictionary/{id}/children.get": { method: "get", path: "/v1/dictionary/{id}/children", pathParams: ["id"], queryParams: ["offset", "limit"], bodyKey: null, auth: "Bearer" }`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("manifest is missing %q", want)
		}
	}
}

func TestOperationPath(t *testing.T) {
	cases := []struct{ version, business, want string }{
		{"v1", "foo", "/v1/foo"},
		{"v1", "account", "/v1/account"},
		{"v2", "account/{id}", "/v2/account/{id}"},
	}
	for _, tc := range cases {
		if got := operationPath(tc.version, tc.business); got != tc.want {
			t.Fatalf("operationPath(%q, %q) = %q, want %q", tc.version, tc.business, got, tc.want)
		}
	}
}
