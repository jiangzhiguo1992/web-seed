package graph

import (
	"os"
	"path/filepath"
	"strings"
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

func TestComputePageRefsUsesTypedContainers(t *testing.T) {
	root := t.TempDir()
	writeGraphFile(t, root, "contracts/_meta/feature.pages.yaml", `id: meta.feature.pages
targets:
  dir: contracts/features/pages
  glob: "*.yaml"
  id: feature.pages.<file>
`)
	writeGraphFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
redirects:
  - { from: /, to: /host }
admin:
  index:
    - { id: host, path: /host, page: feature.pages.host }
  pages: []
  iframes: []
  popups: []
`)
	writeGraphFile(t, root, "contracts/features/pages/host.yaml", `id: feature.pages.host
info:
  name: host
  params: {}
  returns:
    default:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
  routes:
    entry: []
    exit: []
    pages: []
    iframes: []
    popups: []
actions:
  open:
    summary: "open"
    steps:
      - { id: open, kind: views, views: { kind: page_in, target: feature.pages.dialog }, input: [ { id: id, value: params.id } ], goto: $end }
  back:
    summary: "back"
    steps:
      - { id: back, kind: views, views: { kind: page_out, target: feature.pages.host }, output: [ { id: id, type: _types.customs.id } ], goto: $end }
`)
	writeGraphFile(t, root, "contracts/features/pages/dialog.yaml", `id: feature.pages.dialog
info:
  name: dialog
  params:
    default:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
  returns:
    default:
      - { id: id, type: _types.customs.id, required: true, description: "x" }
  routes:
    entry: []
    exit: []
    pages: []
    iframes: []
    popups: []
actions: {}
`)

	refs, files, err := computePageRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if files["feature.pages.host"] != "contracts/features/pages/host.yaml" {
		t.Fatalf("missing page file: %v", files)
	}
	host := refs["feature.pages.host"]
	if !samePageRefs(host.Entry, []PageRef{{Target: "index", Value: ""}}) {
		t.Fatalf("host entry = %v", formatPageRefs(host.Entry))
	}
	if !samePageRefs(host.Pages, []PageRef{{Target: "feature.pages.dialog", Value: "feature.pages.host.actions.open.steps.open"}}) {
		t.Fatalf("host pages = %v", formatPageRefs(host.Pages))
	}
	if !samePageRefs(host.Exit, []PageRef{{Target: "feature.pages.host.actions.back.steps.back", Value: "default"}, {Target: "index"}}) {
		t.Fatalf("host exit = %v", formatPageRefs(host.Exit))
	}
	dialog := refs["feature.pages.dialog"]
	if !samePageRefs(dialog.Entry, []PageRef{{Target: "feature.pages.host.actions.open.steps.open", Value: "default"}}) {
		t.Fatalf("dialog entry = %v", formatPageRefs(dialog.Entry))
	}
}

func TestRenderPageRefsUsesActionTargetOrder(t *testing.T) {
	lines := renderPageRefsBlock(PageRefs{
		Pages:  []PageRef{{Target: "feature.pages.dialog", Value: "feature.pages.host.actions.open.steps.open"}},
		Popups: []PageRef{{Target: "feature.popups.confirm", Value: "feature.pages.host.actions.open.steps.open_confirm"}},
	})
	got := strings.Join(lines, "\n")
	for _, want := range []string{
		"- { action: feature.pages.host.actions.open.steps.open, target: feature.pages.dialog }",
		"- { action: feature.pages.host.actions.open.steps.open_confirm, target: feature.popups.confirm }",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"nav:", "overlay:"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("unexpected legacy route key %q in:\n%s", unwanted, got)
		}
	}
}

func TestApplyPageRefsFollowsInitsWithTypedLists(t *testing.T) {
	src := []byte(`info:
  name: host
  params: {}
  returns: {}
  inits: []

ui:
  body: []
`)
	out, err := applyPageRefs(src, PageRefs{
		Entry: []PageRef{{Target: "feature.pages.host.actions.open.steps.open", Value: "default"}},
		Pages: []PageRef{{Target: "feature.pages.dialog", Value: "feature.pages.host.actions.open.steps.open"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `info:
  name: host
  params: { }
  returns: { }
  inits: [ ]
  routes:
    entry:
      - { action: feature.pages.host.actions.open.steps.open, value: default }
    exit: [ ]
    pages:
      - { action: feature.pages.host.actions.open.steps.open, target: feature.pages.dialog }
    iframes: [ ]
    popups: [ ]

ui:
  body: [ ]
`
	if string(out) != want {
		t.Fatalf("unexpected refs block:\n%s", out)
	}
}
