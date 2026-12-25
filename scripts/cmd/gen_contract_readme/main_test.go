package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContractReadmeTableIsCurrent(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	got, err := build(root)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(root, readmeRel))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is stale; run make gen-contract-readme", readmeRel)
	}
}

func TestContractTableDerivedColumns(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	src, err := loadSources(root)
	if err != nil {
		t.Fatal(err)
	}
	agg := src.aggregates["meta.data.tables"]
	if agg == nil {
		t.Fatal("missing aggregate for meta.data.tables")
	}
	for _, want := range []string{"make gen-db", "make gen-model"} {
		if !agg.gens[want] {
			t.Fatalf("data.tables generators = %v, missing %q", agg.gens, want)
		}
	}
	if !agg.tests["check_test.go"] {
		t.Fatalf("data.tables tests = %v, missing check_test.go", agg.tests)
	}
	doc := src.meta["meta.data.tables"]
	if got, want := requiredFields("data.tables", doc.doc), "`table`, `columns`, `constraints`, `indexes`"; got != want {
		t.Fatalf("data.tables required fields = %q, want %q", got, want)
	}
	checks := []struct {
		typ  string
		doc  metaFile
		want string
	}{
		{"data.types", src.meta["meta.types"], "contracts/data/types.yaml"},
		{"meta.index", src.meta["meta.index"], "contracts/_meta/index.yaml"},
	}
	for _, check := range checks {
		got, err := contractPath(check.typ, check.doc)
		if err != nil {
			t.Fatal(err)
		}
		if got != check.want {
			t.Fatalf("%s path = %q, want %q", check.typ, got, check.want)
		}
	}
}

func TestBuildRejectsMissingTableMarkers(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, readmeRel), []byte("# contracts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := build(root); err == nil || !strings.Contains(err.Error(), "markers") {
		t.Fatalf("missing markers error = %v", err)
	}
}
