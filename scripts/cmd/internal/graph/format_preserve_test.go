package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestSyncItemFieldBlockPreservesBlankSeparator(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `rules:
  - id: r1
    summary: "first"
    used_by:
      - cap.services.x.steps.a

  - id: r2
    summary: "second"
    used_by:
      - cap.services.x.steps.b
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncItemFieldBlock(path, "rules", "id", "r1", "used_by", []string{"cap.services.x.steps.a"})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("unchanged used_by must not rewrite the file")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("blank separator changed:\n%s", got)
	}
}

func TestSyncItemFieldPreservesBlockListStyle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `queues:
  - id: d1
    service: cap.services.x.services.notify
    emitted_by:
      - cap.services.x.steps.a
    timeout: 1h
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncItemField(path, "queues", "id", "d1", "emitted_by", []string{"cap.services.x.steps.a"})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("unchanged emitted_by must not rewrite the file")
	}

	changed, err = syncItemField(path, "queues", "id", "d1", "emitted_by", []string{"cap.services.x.steps.a", "cap.services.x.steps.b"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("changed emitted_by must rewrite the file")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, "emitted_by:\n      - cap.services.x.steps.a\n      - cap.services.x.steps.b") {
		t.Fatalf("emitted_by must stay block style:\n%s", text)
	}
	if strings.Contains(text, "emitted_by: [") {
		t.Fatalf("emitted_by must not collapse to flow style:\n%s", text)
	}
}

func TestSyncItemFieldInsertsEmittedByAfterPayload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `queues:
  - id: q1
    summary: "x"
    payload:
      - { id: value, type: _types.basics.integer, required: true, description: "x" }
    consumers:
      - { id: consume, summary: "x", service: cap.services.x.services.consume }
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncItemField(path, "queues", "id", "q1", "emitted_by", []string{"cap.services.x.steps.emit"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("missing emitted_by must be inserted")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	payloadAt := strings.Index(text, "    payload:")
	emittedAt := strings.Index(text, "    emitted_by:")
	consumersAt := strings.Index(text, "    consumers:")
	if payloadAt < 0 || emittedAt < 0 || consumersAt < 0 {
		t.Fatalf("fields missing after insert:\n%s", text)
	}
	if !(payloadAt < emittedAt && emittedAt < consumersAt) {
		t.Fatalf("emitted_by must be inserted between payload and consumers:\n%s", text)
	}
	if !strings.Contains(text, "    emitted_by:\n      - cap.services.x.steps.emit") {
		t.Fatalf("emitted_by must stay block style:\n%s", text)
	}
}

func TestSyncItemFieldBlockPreservesSiblingField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `rules:
  - id: r1
    used_by:
      - cap.services.x.steps.a
    summary: "first"
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncItemFieldBlock(path, "rules", "id", "r1", "used_by", []string{"cap.services.x.steps.a"})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("sibling field must not trigger a rewrite")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("sibling field changed:\n%s", got)
	}
}

func TestYamlBlockScalarKeepsFlowPathsPlain(t *testing.T) {
	path := "cap.protocols.http.account.paths.admin.v1.account/{id}.get"
	if got := yamlBlockScalar(path); got != path {
		t.Fatalf("yamlBlockScalar(%q) = %q", path, got)
	}
	if got := yamlBlockScalar("{x}"); got != `"{x}"` {
		t.Fatalf("yamlBlockScalar flow-start = %q", got)
	}
}

func TestSyncItemFieldBlockReplacesInternalBlankLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `rules:
  - id: r1
    used_by:
      - cap.services.x.steps.a

      - cap.services.x.steps.b
  - id: r2
    used_by:
      - cap.services.x.steps.c
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncItemFieldBlock(path, "rules", "id", "r1", "used_by", []string{"cap.services.x.steps.a", "cap.services.x.steps.b"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("internal blank line must be normalized")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(got), "- cap.services.x.steps.b") != 1 {
		t.Fatalf("duplicate list item after internal blank line:\n%s", got)
	}
}

func TestSyncNestedFieldInsertsBeforeTrailingBlank(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `mount:
  path: /

paths:
  /x: {}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncNestedField(path, "mount", "services", []string{"cap.services.x.services.a"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("missing mount.services must be inserted")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `mount:
  path: /
  services:
    - cap.services.x.services.a

paths:
  /x: {}
`
	if string(got) != want {
		t.Fatalf("unexpected insertion:\n%s", got)
	}
}

func TestSyncNestedFieldFlowRendersInlineList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `mount:
  resources:
    - account
  services:
    - cap.services.account.services.get
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncNestedFieldFlow(path, "mount", "resources", []string{"account"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("block style resources must be rewritten to flow style")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `mount:
  resources: [ account ]
  services:
    - cap.services.account.services.get
`
	if string(got) != want {
		t.Fatalf("unexpected flow list output:\n%s", got)
	}
	changed, err = syncNestedFieldFlow(path, "mount", "resources", []string{"account"})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("already inline resources must not change")
	}
}

func TestSyncNestedFieldReplacesInternalBlankLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `create:
  implemented_by:
    - cap.services.x.steps.a

    - cap.services.x.steps.b
other: x
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncNestedField(path, "create", "implemented_by", []string{"cap.services.x.steps.a", "cap.services.x.steps.b"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("internal blank line must be normalized")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(got), "- cap.services.x.steps.b") != 1 {
		t.Fatalf("duplicate list item after internal blank line:\n%s", got)
	}
}

func TestSyncNestedFieldReplacesMultilineFlowList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `mount:
  resources: [
    account,
    old
  ]
  path: /
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncNestedField(path, "mount", "resources", []string{"account", "beta"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("multiline flow resources must be rewritten")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `mount:
  resources:
    - account
    - beta
  path: /
`
	if string(got) != want {
		t.Fatalf("unexpected nested field rewrite:\n%s", got)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("rewritten nested field invalid: %v\n%s", err, got)
	}
}

func TestSyncItemFieldBlockReplacesMultilineFlowList(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := `rules:
  - id: r1
    used_by: [
      cap.services.x.steps.old,
      cap.services.x.steps.old2
    ]
    summary: "first"
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncItemFieldBlock(path, "rules", "id", "r1", "used_by", []string{"cap.services.x.steps.a"})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("multiline flow used_by must be rewritten")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `rules:
  - id: r1
    used_by:
      - cap.services.x.steps.a
    summary: "first"
`
	if string(got) != want {
		t.Fatalf("unexpected item field rewrite:\n%s", got)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("rewritten item field invalid: %v\n%s", err, got)
	}
}
