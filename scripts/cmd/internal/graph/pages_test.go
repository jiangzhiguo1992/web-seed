package graph

import (
	"os"
	"path/filepath"
	"testing"
)

func writeGraphFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestComputePageRefs(t *testing.T) {
	root := t.TempDir()
	writeGraphFile(t, root, "contracts/_meta/feature.pages.yaml", `id: meta.feature.pages
targets:
  dir: contracts/features/pages
  glob: "*.yaml"
  id: feature.pages.<file>
`)
	writeGraphFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
web-admin:
  - { id: host, page: feature.pages.host }
`)
	writeGraphFile(t, root, "contracts/features/pages/host.yaml", `id: feature.pages.host
info:
  name: host
  summary: "x"
  params: { default: [] }
  returns: {}
  routes: { inbound: [], outbound: [] }
  inits: []
actions:
  open:
    summary: "open"
    steps:
      - { id: open, kind: views, summary: "open", views: { kind: open_page, target: feature.pages.dialog }, output: [ { id: id, type: _types.customs.id, nullable: false } ], goto: $end }
  back:
    summary: "back"
    steps:
      - { id: back, kind: views, summary: "back", views: { kind: close_page }, goto: $end }
`)
	writeGraphFile(t, root, "contracts/features/pages/dialog.yaml", `id: feature.pages.dialog
info:
  name: dialog
  summary: "x"
  params: { default: [] }
  returns:
    default:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
  routes: { inbound: [], outbound: [] }
  inits: []
actions:
  save:
    summary: "save"
    steps:
      - { id: close, kind: views, summary: "save", views: { kind: close_page }, input: [ { id: id, value: route.params.id, type: _types.customs.id, required: true } ], output: [ { id: id, type: _types.customs.id } ], goto: $end }
`)

	refs, files, err := computePageRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if files["feature.pages.host"] != "contracts/features/pages/host.yaml" {
		t.Fatalf("missing page file: %v", files)
	}
	host := refs["feature.pages.host"]
	if len(host.Inbound) != 0 {
		t.Fatalf("host inbound = %v", formatPageRefs(host.Inbound))
	}
	if !samePageRefs(host.Outbound, []PageRef{{Target: "feature.pages.host.actions.back.steps.back"}}) {
		t.Fatalf("host outbound = %v", formatPageRefs(host.Outbound))
	}
	dialog := refs["feature.pages.dialog"]
	if !samePageRefs(dialog.Inbound, []PageRef{{Target: "feature.pages.host.actions.open.steps.open", Value: "default"}}) {
		t.Fatalf("dialog inbound = %v", formatPageRefs(dialog.Inbound))
	}
	if !samePageRefs(dialog.Outbound, []PageRef{{Target: "feature.pages.dialog.actions.save.steps.close", Value: "default"}}) {
		t.Fatalf("dialog outbound = %v", formatPageRefs(dialog.Outbound))
	}
}

func TestApplyPageRefsPreservesInfoOrder(t *testing.T) {
	src := []byte(`info:
  name: host
  summary: "x"
  params: {}
  returns: {}

ui:
  body: []
`)
	out, err := applyPageRefs(src, PageRefs{
		Inbound:  []PageRef{{Target: "feature.pages.host.actions.open.steps.open", Value: "default"}},
		Outbound: []PageRef{{Target: "feature.pages.dialog.actions.save.steps.close", Value: "default"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `info:
  name: host
  summary: "x"
  params: {}
  returns: {}
  routes:
    inbound:
      - { action: feature.pages.host.actions.open.steps.open, value: default }
    outbound:
      - { action: feature.pages.dialog.actions.save.steps.close, value: default }

ui:
  body: []
`
	if string(out) != want {
		t.Fatalf("unexpected refs block:\n%s", out)
	}
}
