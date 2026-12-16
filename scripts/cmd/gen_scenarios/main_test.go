package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/spectest"
)

func TestCoverageGaps(t *testing.T) {
	coverage := []coverageEntry{
		{Operation: "cap.protocols.http.x.none", Scenarios: 0},
		{
			Operation:       "cap.protocols.http.x.partial",
			Scenarios:       1,
			MissingStatuses: []int{200},
			Codes:           []codeCoverage{{Code: "X", Status: 409, Covered: false}},
		},
	}
	gaps := coverageGaps(coverage)
	if len(gaps) != 3 {
		t.Fatalf("gaps = %v", gaps)
	}
	if gaps[0] != "cap.protocols.http.x.none: no scenario" {
		t.Fatalf("gaps[0] = %q", gaps[0])
	}
}

func TestErrorItemID(t *testing.T) {
	cases := []struct {
		item any
		want string
	}{
		{"platform.errors.x.errors.X", "platform.errors.x.errors.X"},
		{map[string]any{"error": "platform.errors.x.errors.Y", "maps_from": []any{}}, "platform.errors.x.errors.Y"},
		{map[string]any{"code": "platform.errors.x.errors.Z"}, "platform.errors.x.errors.Z"},
		{nil, ""},
	}
	for _, tc := range cases {
		if got := errorItemID(tc.item); got != tc.want {
			t.Fatalf("errorItemID(%v) = %q, want %q", tc.item, got, tc.want)
		}
	}
}

func TestLoadHTTPOpsRejectsTransportHeaders(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sourceRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	spectest.WriteHTTPPolicy(sourceRoot, `transport_headers: [Connection]
clients: [admin]
body_types: { json: application/json, form: application/x-www-form-urlencoded, multipart: multipart/form-data, text: text/plain, binary: application/octet-stream }
`, write)
	write("contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
mount: {}
paths:
  admin:
    v1:
      x:
        get:
          id: cap.protocols.http.x.get
          name: getX
          service: cap.services.x.services.get
          summary: "x"
          used_by: [feature.pages.x]
          request:
            headers:
              - { name: Connection, required: false, value: keep-alive, description: "transport" }
          response:
            "204":
              msg: "OK"
`)
	policy, err := loadPolicy(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadHTTPOps(root, policy); err == nil || !strings.Contains(err.Error(), "transport-managed") {
		t.Fatalf("transport header not rejected: %v", err)
	}
}

func TestTableCoverageGaps(t *testing.T) {
	coverage := []tableCoverageEntry{
		{Query: "data.queries.x.queries.none"},
		{Query: "data.queries.x.queries.no_positive", Cases: 1, Negative: 1},
		{Query: "data.queries.x.queries.missing_error", Cases: 1, Positive: 1, MissingErrors: []string{"platform.errors.X"}},
	}
	gaps := tableCoverageGaps(coverage)
	if len(gaps) != 3 {
		t.Fatalf("gaps = %v", gaps)
	}
	if gaps[0] != "data.queries.x.queries.none: no table scenario" {
		t.Fatalf("gaps[0] = %q", gaps[0])
	}
	if !strings.Contains(gaps[2], "no scenario for platform.errors.X") {
		t.Fatalf("gaps[2] = %q", gaps[2])
	}
}

func TestPageCoverageGaps(t *testing.T) {
	gaps := pageCoverageGaps([]pageCoverageEntry{{Page: "feature.pages.x", Action: "submit"}})
	if len(gaps) != 1 || !strings.Contains(gaps[0], "feature.pages.x.submit") {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestBuildTables(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - id: create_thing
    tables:
      - { table: data.tables.x, kind: create, columns: [ id ] }
    params:
      - { id: ctx, type: context.Context }
      - { id: id, type: _types.customs.id }
    returns:
      - { id: row, kind: entity, type: data.entities.x }
    errors: [ platform.errors.X_TAKEN ]
`)
	write("contracts/scenarios/tables/x.yaml", `id: scenario.tables.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
scenarios:
  - id: create_thing
    summary: "x"
    dimension: positive
    query: data.queries.x.queries.create_thing
    given:
      clock: "2026-01-01T00:00:00Z"
      id_seq: [ 1 ]
      db:
        data.tables.x: [ ]
    input:
      id: 1
    expect:
      db:
        added:
          data.tables.x:
            - { id: 1 }
        changed: { }
        removed: { }
        unchanged: strict
`)
	b, coverage, err := buildTables(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "data.queries.x.queries.create_thing") {
		t.Fatalf("manifest missing query:\n%s", b)
	}
	if len(coverage) != 1 || coverage[0].Cases != 1 || coverage[0].Positive != 1 {
		t.Fatalf("coverage = %+v", coverage)
	}
	if len(coverage[0].MissingErrors) != 1 {
		t.Fatalf("missing errors = %+v", coverage[0].MissingErrors)
	}
}

func TestSnakeCase(t *testing.T) {
	cases := map[string]string{
		"CreateThing":   "create_thing",
		"SetHTTPStatus": "set_http_status",
		"Already_Snake": "already_snake",
		"X":             "x",
	}
	for in, want := range cases {
		if got := snakeCase(in); got != want {
			t.Fatalf("snakeCase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCollectGapsByLayer(t *testing.T) {
	p := []string{"protocol"}
	tb := []string{"table"}
	pg := []string{"page"}
	cases := []struct {
		name          string
		all, p, t, pg bool
		want          []string
	}{
		{"all", true, false, false, false, []string{"protocol", "table", "page"}},
		{"protocol-only", false, true, false, false, []string{"protocol"}},
		{"table-only", false, false, true, false, []string{"table"}},
		{"page-only", false, false, false, true, []string{"page"}},
		{"none", false, false, false, false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := collectGaps(tc.all, tc.p, tc.t, tc.pg, p, tb, pg)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestCleanStaleScenarios(t *testing.T) {
	out := t.TempDir()
	keepPath := filepath.Join(out, "pages.yaml")
	stalePath := filepath.Join(out, "old.yaml")
	subStalePath := filepath.Join(out, "protocols", "http", "old.yaml")
	for _, p := range []string{keepPath, stalePath, subStalePath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := cleanStaleScenarios(out, map[string]bool{keepPath: true}); err != nil {
		t.Fatal(err)
	}
	for _, stale := range []string{stalePath, subStalePath} {
		if _, err := os.Stat(stale); !os.IsNotExist(err) {
			t.Fatalf("stale scenario not removed: %v", err)
		}
	}
	if _, err := os.Stat(keepPath); err != nil {
		t.Fatalf("kept scenario missing: %v", err)
	}
}
