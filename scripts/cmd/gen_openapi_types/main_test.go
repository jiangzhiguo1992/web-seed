package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/openapibuild"
)

func TestBuildTypesIncludeOperations(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	specs, err := openapibuild.Build(root)
	if err != nil {
		t.Fatal(err)
	}
	body, err := buildFromSpec(root, specs["openapi/admin.yaml"])
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"export interface OpenApiAccount {",
		"export type OpenApiAccountStatus",
		"\"biz.protocols.http.account.paths.admin.v1.account/{id}.delete\": {",
		"response: void",
		"\"biz.protocols.http.account.paths.admin.v1.account.post\": {",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("openapi types are missing %q", want)
		}
	}
}

func TestBuildMissingProjection(t *testing.T) {
	_, err := build(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "make gen-openapi") {
		t.Fatalf("missing projection error = %v", err)
	}
}
