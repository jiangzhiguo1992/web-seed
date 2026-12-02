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
		`"cap.protocols.http.account.paths./admin/{id}.delete"`,
		`path: "/v1/account/admin/{id}"`,
		`bodyKey: "input"`,
		`2007: "platform.errors.account.errors.ACCOUNT_ALREADY_DELETED"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("manifest is missing %q", want)
		}
	}
}
