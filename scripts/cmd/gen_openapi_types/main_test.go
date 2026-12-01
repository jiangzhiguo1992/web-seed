package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildTypesIncludeOperations(t *testing.T) {
	body, err := build(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"export interface OpenApiAccount {",
		"export type OpenApiAccountStatus",
		"\"cap.protocols.http.account.delete\": {",
		"response: void",
		"\"cap.protocols.http.account.create\": {",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("openapi types are missing %q", want)
		}
	}
}
