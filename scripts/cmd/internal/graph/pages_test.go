package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestComputePageRefsUsesTypedContainers(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/feature.pages.yaml", `id: meta.feature.pages
targets:
  dir: contracts/features/pages
  glob: "*.yaml"
  id: feature.pages.<file>
`)
	writeFixture(t, root, "contracts/features/routes.yaml", `id: feature.routes
redirects:
  - { from: /, to: /host }
admin:
  index:
    - { id: host, path: /host, page: feature.pages.host }
  pages: []
  iframes: []
  popups: []
`)
	writeFixture(t, root, "contracts/features/pages/host.yaml", `id: feature.pages.host
info:
  name: host
  component: HostPage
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
	writeFixture(t, root, "contracts/features/pages/dialog.yaml", `id: feature.pages.dialog
info:
  name: dialog
  component: DialogPage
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
  component: HostPage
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
  component: HostPage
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

func TestApplyPageRefsOrderedInsertsBeforeFollowingField(t *testing.T) {
	src := []byte(`info:
  name: host
  component: HostPage
  params: {}
  returns: {}
  inits: []

ui:
  body: []
`)
	infoOrder := []string{"name", "deprecated", "params", "returns", "routes", "exports", "topics", "inits"}
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageRef{{Target: "index"}}}, infoOrder)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	idxReturns := strings.Index(text, "  returns:")
	idxRoutes := strings.Index(text, "  routes:")
	idxInits := strings.Index(text, "  inits:")
	if idxReturns < 0 || idxRoutes < 0 || idxInits < 0 || !(idxReturns < idxRoutes && idxRoutes < idxInits) {
		t.Fatalf("routes inserted at wrong field position:\n%s", text)
	}
	if !strings.Contains(text, "    entry:\n      - { action: index }") {
		t.Fatalf("routes block missing:\n%s", text)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("rewritten page invalid: %v\n%s", err, text)
	}
	info, _ := asMap(parsed["info"])
	if _, ok := info["routes"]; !ok {
		t.Fatalf("info.routes missing after insert:\n%s", text)
	}
}

func TestApplyPageRefsReplacesMultilineFlowRoutes(t *testing.T) {
	src := []byte(`info:
  name: host
  component: HostPage
  params: {}
  returns: {}
  routes: {
    entry: [],
    exit: [],
    pages: [],
    iframes: [],
    popups: []
  }
  inits: []

ui:
  body: []
`)
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageRef{{Target: "index"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Contains(text, "\n  }\n") {
		t.Fatalf("multiline flow closing brace left behind:\n%s", text)
	}
	if !strings.Contains(text, "  routes:\n    entry:\n      - { action: index }\n") {
		t.Fatalf("routes not canonicalized:\n%s", text)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("rewritten page invalid: %v\n%s", err, text)
	}
	info, _ := asMap(parsed["info"])
	routes, _ := asMap(info["routes"])
	if _, ok := routes["entry"]; !ok {
		t.Fatalf("routes payload missing after replace:\n%s", text)
	}
	if strings.Contains(text, "entry: [],") {
		t.Fatalf("old flow routes remained:\n%s", text)
	}
}

func TestSyncPageRefsFileRejectsInvalidInputWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.yaml")
	for name, src := range map[string]string{
		"malformed": "info: [\n",
		"no-info":   "id: feature.pages.x\n",
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := syncPageRefsFile(path, PageRefs{}); err == nil {
				t.Fatal("expected page refs sync error")
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != src {
				t.Fatalf("file modified on error:\n%s", got)
			}
		})
	}
}

func TestApplyPageRefsOrderedPreservesCommentsAndUsesFollowingField(t *testing.T) {
	infoOrder := []string{"name", "deprecated", "params", "returns", "routes", "exports", "topics", "inits"}
	src := []byte(`info:
  name: host
  component: HostPage
  params: {}
  returns: {}
  exports: [ ]
  # keep this comment
  inits: []

ui:
  body: []
`)
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageRef{{Target: "index"}}}, infoOrder)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "  # keep this comment\n  inits:") {
		t.Fatalf("comment before following field lost:\n%s", text)
	}
	idxReturns := strings.Index(text, "  returns:")
	idxRoutes := strings.Index(text, "  routes:")
	idxExports := strings.Index(text, "  exports:")
	if !(idxReturns >= 0 && idxReturns < idxRoutes && idxRoutes < idxExports) {
		t.Fatalf("routes must insert before the first existing following field:\n%s", text)
	}

	// 字段顺序中 routes 位于最后且后面没有已存在字段时，回退到前一个字段之后插入。
	src = []byte(`info:
  name: host
  component: HostPage
  params: {}
  returns: {}
  inits: []

ui:
  body: []
`)
	reordered := []string{"name", "deprecated", "params", "returns", "inits", "routes"}
	out, err = applyPageRefsOrdered(src, PageRefs{Entry: []PageRef{{Target: "index"}}}, reordered)
	if err != nil {
		t.Fatal(err)
	}
	text = string(out)
	if !(strings.Index(text, "  inits:") < strings.Index(text, "  routes:")) {
		t.Fatalf("routes fallback insertion must follow the last preceding field:\n%s", text)
	}
}

func TestApplyPageRefsReplacementPreservesTrailingComment(t *testing.T) {
	src := []byte(`info:
  name: host
  component: HostPage
  params: {}
  returns: {}
  routes:
    entry: [ ]
    exit: [ ]
    pages: [ ]
    iframes: [ ]
    popups: [ ]
  # keep this comment
  inits: []

ui:
  body: []
`)
	infoOrder := []string{"name", "deprecated", "params", "returns", "routes", "exports", "topics", "inits"}
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageRef{{Target: "index"}}}, infoOrder)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "  # keep this comment\n  inits:") {
		t.Fatalf("trailing comment after routes lost:\n%s", text)
	}
	if strings.Contains(text, "entry: [ ]") {
		t.Fatalf("old routes not replaced:\n%s", text)
	}
	if !strings.Contains(text, "    entry:\n      - { action: index }\n") {
		t.Fatalf("new routes entry missing:\n%s", text)
	}
}
