package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderConfigGen(t *testing.T) {
	doc := configsDoc{Backend: map[string][]configParam{
		"runtime": {
			{Name: "app_env", Default: "dev"},
			{Name: "no_default"},
			{Name: "database_max_conns", Default: 20, Min: 1, Max: 200},
			{Name: "account_notify_timeout", Default: "10s"},
		},
		"protocols.http.cors": {
			{Name: "allowed_methods", Default: []any{"GET", "POST"}},
		},
	}}
	defaults, err := collectDefaults(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := defaults["backend.runtime.no_default"]; ok {
		t.Fatal("param without default must be excluded")
	}
	out, err := renderConfigGen(defaults)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	flat := strings.Join(strings.Fields(got), " ")
	for _, want := range []string{
		`"backend.runtime.app_env": {Value: "dev"}`,
		`"backend.runtime.database_max_conns": {Value: "20", Min: "1", Max: "200"}`,
		`"backend.protocols.http.cors.allowed_methods": {Value: "[\"GET\",\"POST\"]"}`,
	} {
		if !strings.Contains(flat, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Index(got, "account_notify_timeout") > strings.Index(got, "app_env") {
		t.Fatalf("keys must be sorted:\n%s", got)
	}
}

func TestGenerateReadsContract(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/platform/configs.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "backend:\n  runtime:\n    - { name: app_env, default: dev }\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := generate(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"backend.runtime.app_env": {Value: "dev"}`) {
		t.Fatalf("generated output missing param:\n%s", out)
	}
}
