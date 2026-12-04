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
routes:
  - { id: host, page: feature.pages.host }
`)
	writeGraphFile(t, root, "contracts/features/pages/host.yaml", `id: feature.pages.host
page:
  name: host
  presentation: route
topics:
  changed:
    subscribe:
      - { action: refresh }
actions:
  open:
    steps:
      - { id: open, kind: open_page, page: feature.pages.dialog }
  refresh:
    steps:
      - { id: done, kind: close_page }
`)
	writeGraphFile(t, root, "contracts/features/pages/dialog.yaml", `id: feature.pages.dialog
page:
  name: dialog
  presentation: dialog
topics:
  changed:
    payload:
      - { id: id, type: _types.customs.id, required: true }
actions:
  save:
    steps:
      - { id: emit, kind: emit, topic: changed }
`)

	refs, files, err := computePageRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if files["feature.pages.host"] != "contracts/features/pages/host.yaml" {
		t.Fatalf("missing page file: %v", files)
	}
	host := refs["feature.pages.host"]
	if !samePageRefs(host.Inbound, []PageRef{
		{Target: "feature.routes.routes.host", Kind: "route", Value: "route"},
		{Target: "feature.pages.dialog", Kind: "topic", Value: "changed"},
	}) {
		t.Fatalf("host inbound = %v", formatPageRefs(host.Inbound))
	}
	if !samePageRefs(host.Outbound, []PageRef{
		{Target: "feature.pages.dialog", Kind: "dialog"},
	}) {
		t.Fatalf("host outbound = %v", formatPageRefs(host.Outbound))
	}
	dialog := refs["feature.pages.dialog"]
	if !samePageRefs(dialog.Inbound, []PageRef{
		{Target: "feature.pages.host", Kind: "dialog"},
	}) {
		t.Fatalf("dialog inbound = %v", formatPageRefs(dialog.Inbound))
	}
	if !samePageRefs(dialog.Outbound, []PageRef{{Target: "feature.pages.host", Kind: "topic", Value: "changed"}}) {
		t.Fatalf("dialog outbound = %v", formatPageRefs(dialog.Outbound))
	}
}

func TestApplyPageRefsPreservesPageOrder(t *testing.T) {
	src := []byte(`page:
  name: host
  presentation: route

ui:
  body: []
`)
	out, err := applyPageRefs(src, PageRefs{
		Inbound:  []PageRef{{Target: "feature.routes.routes.host", Kind: "route", Value: "route"}},
		Outbound: []PageRef{{Target: "feature.pages.dialog", Kind: "dialog", Value: "feature.pages.host"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `page:
  name: host
  presentation: route
  refs:
    inbound:
      - { from: feature.routes.routes.host, kind: route, value: route }
    outbound:
      - { to: feature.pages.dialog, kind: dialog, value: feature.pages.host }

ui:
  body: []
`
	if string(out) != want {
		t.Fatalf("unexpected refs block:\n%s", out)
	}
}
