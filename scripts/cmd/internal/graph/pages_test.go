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
  popups: []
`)
	writeFixture(t, root, "contracts/features/pages/host.yaml", `id: feature.pages.host
info:
  name: HostPage
  returns:
    default:
      - { id: id, type: _types.customs.Id, required: true, description: "x" }
  routes:
    entry: []
    exit: []
    pages: []
    popups: []
actions:
  open:
    summary: "open"
    steps:
      - { id: open, kind: views, views: { kind: page_in, target: feature.pages.dialog }, input: [ { id: id, value: params.id } ], goto: $end }
  back:
    summary: "back"
    steps:
      - { id: back, kind: views, views: { kind: page_out, target: feature.pages.host }, output: [ { id: id, type: _types.customs.Id } ], goto: $end }
`)
	writeFixture(t, root, "contracts/features/pages/dialog.yaml", `id: feature.pages.dialog
info:
  name: DialogPage
  params:
    default:
      - { id: id, type: _types.customs.Id, required: true, description: "x" }
  returns:
    default:
      - { id: id, type: _types.customs.Id, required: true, description: "x" }
  routes:
    entry: []
    exit: []
    pages: []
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
	if host.Family != "pages" {
		t.Fatalf("host family = %q", host.Family)
	}
	if !samePageEntries(host.Entry, []PageEntry{{Action: "index"}}) {
		t.Fatalf("host entry = %v", formatPageEntries(host.Entry))
	}
	if !samePageLinks(host.Pages, []PageLink{{Target: "feature.pages.dialog", Action: "feature.pages.host.actions.open.steps.open"}}) {
		t.Fatalf("host pages = %v", formatPageLinks(host.Pages))
	}
	if !samePageExits(host.Exit, []PageExit{{Action: "feature.pages.host.actions.back.steps.back", Value: "default"}, {Action: "index"}}) {
		t.Fatalf("host exit = %v", formatPageExits(host.Exit))
	}
	dialog := refs["feature.pages.dialog"]
	if !samePageEntries(dialog.Entry, []PageEntry{{Action: "feature.pages.host.actions.open.steps.open", Value: "default"}}) {
		t.Fatalf("dialog entry = %v", formatPageEntries(dialog.Entry))
	}
}

func TestRenderPageRefsUsesFamilyEntryFieldsAndTargetActionOrder(t *testing.T) {
	pages := strings.Join(renderPageRefsBlock(PageRefs{
		Family:  "pages",
		Entry:   []PageEntry{{Action: "index"}, {Action: "feature.pages.host.actions.open.steps.open", Value: "default"}},
		Pages:   []PageLink{{Target: "feature.pages.dialog", Action: "feature.pages.host.actions.open.steps.open"}},
		Iframes: []PageLink{{Target: "feature.iframes.guide", Action: "feature.pages.host.actions.openGuide.steps.open"}},
		Popups:  []PageLink{{Target: "feature.popups.confirm", Action: "feature.pages.host.actions.open.steps.open_confirm"}},
	}), "\n")
	for _, want := range []string{
		"- { action: index }",
		"- { action: feature.pages.host.actions.open.steps.open, value: default }",
		"- { target: feature.pages.dialog, action: feature.pages.host.actions.open.steps.open }",
		"- { target: feature.iframes.guide, action: feature.pages.host.actions.openGuide.steps.open }",
		"- { target: feature.popups.confirm, action: feature.pages.host.actions.open.steps.open_confirm }",
		"    exit: [ ]",
		"    iframes:",
	} {
		if !strings.Contains(pages, want) {
			t.Fatalf("pages route missing %q in:\n%s", want, pages)
		}
	}
	iframe := strings.Join(renderPageRefsBlock(PageRefs{
		Family: "iframes",
		Entry:  []PageEntry{{View: "feature.pages.host", Value: "card"}},
	}), "\n")
	if !strings.Contains(iframe, "- { view: feature.pages.host, value: card }") {
		t.Fatalf("iframe route entry missing view/value:\n%s", iframe)
	}
	if strings.Contains(iframe, " exit:") || strings.Contains(iframe, "action:") {
		t.Fatalf("iframe route must not emit exit or action:\n%s", iframe)
	}

	popup := strings.Join(renderPageRefsBlock(PageRefs{
		Family: "popups",
		Entry:  []PageEntry{{View: "feature.pages.host", Action: "feature.pages.host.actions.open.steps.open", Value: "default"}},
	}), "\n")
	if !strings.Contains(popup, "- { view: feature.pages.host, action: feature.pages.host.actions.open.steps.open, value: default }") {
		t.Fatalf("popup route entry missing view/action/value:\n%s", popup)
	}
	if strings.Contains(popup, " exit:") {
		t.Fatalf("popup route must not emit exit:\n%s", popup)
	}
}

func TestApplyPageRefsFollowsInitsWithTypedLists(t *testing.T) {
	src := []byte(`info:
  name: HostPage
  inits: []

ui:
  body: []
`)
	out, err := applyPageRefs(src, PageRefs{
		Entry: []PageEntry{{Action: "feature.pages.host.actions.open.steps.open", Value: "default"}},
		Pages: []PageLink{{Target: "feature.pages.dialog", Action: "feature.pages.host.actions.open.steps.open"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `info:
  name: HostPage
  inits: [ ]
  routes:
    entry:
      - { action: feature.pages.host.actions.open.steps.open, value: default }
    exit: [ ]
    pages:
      - { target: feature.pages.dialog, action: feature.pages.host.actions.open.steps.open }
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
  name: HostPage
  params: {}
  returns: {}
  inits: []

ui:
  body: []
`)
	infoOrder := []string{"name", "deprecated", "params", "returns", "routes", "exports", "topics", "inits"}
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageEntry{{Action: "index"}}}, infoOrder)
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
  name: HostPage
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
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageEntry{{Action: "index"}}}, nil)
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
  name: HostPage
  params: {}
  returns: {}
  exports: [ ]
  # keep this comment
  inits: []

ui:
  body: []
`)
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageEntry{{Action: "index"}}}, infoOrder)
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
  name: HostPage
  params: {}
  returns: {}
  inits: []

ui:
  body: []
`)
	reordered := []string{"name", "deprecated", "params", "returns", "inits", "routes"}
	out, err = applyPageRefsOrdered(src, PageRefs{Entry: []PageEntry{{Action: "index"}}}, reordered)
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
  name: HostPage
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
	out, err := applyPageRefsOrdered(src, PageRefs{Entry: []PageEntry{{Action: "index"}}}, infoOrder)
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

func TestPageRefsUseEmbeddingHostsAndOmitEmptyValues(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	refs, _, err := computePageRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	host := refs["feature.pages.attachment_detail"]
	if host.Family != "pages" || len(host.Entry) == 0 || len(host.Exit) == 0 {
		t.Fatalf("host routes missing: family=%q entry=%v exit=%v", host.Family, formatPageEntries(host.Entry), formatPageExits(host.Exit))
	}
	guide := refs["feature.iframes.attachment_guide"]
	if guide.Family != "iframes" {
		t.Fatalf("guide family = %q", guide.Family)
	}
	if !samePageEntries(guide.Entry, []PageEntry{{View: "feature.pages.attachment_detail", Value: "attachment"}}) {
		t.Fatalf("embedded iframe entry = %v, want only embedding host view", formatPageEntries(guide.Entry))
	}
	if len(guide.Exit) != 0 {
		t.Fatalf("iframe routes must not contain exit: %v", formatPageExits(guide.Exit))
	}
	if !samePageLinks(host.Iframes, []PageLink{{
		Target: "feature.iframes.attachment_guide",
		Action: "feature.pages.attachment_detail.actions.openGuide.steps.open",
	}}) {
		t.Fatalf("attachment_detail iframe_in routes = %v", formatPageLinks(host.Iframes))
	}
	created := refs["feature.pages.account_create"]
	if len(created.Entry) == 0 {
		t.Fatal("account_create entry missing")
	}
	for _, ref := range created.Entry {
		if ref.Value != "" {
			t.Fatalf("entry without a params signature must omit value, got %q", ref.Value)
		}
	}
	rendered := strings.Join(renderPageRefsBlock(created), "\n")
	if strings.Contains(rendered, "value: default") {
		t.Fatalf("routes without signature must not render value: default:\n%s", rendered)
	}
}

func TestComputePageRefsIframeParamsAcrossMultipleHosts(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/feature.pages.yaml", `id: meta.feature.pages
targets:
  dir: contracts/features/pages
  glob: "*.yaml"
  id: feature.pages.<file>
`)
	writeFixture(t, root, "contracts/_meta/feature.iframes.yaml", `id: meta.feature.iframes
targets:
  dir: contracts/features/iframes
  glob: "*.yaml"
  id: feature.iframes.<file>
`)
	writeFixture(t, root, "contracts/_meta/feature.popups.yaml", `id: meta.feature.popups
targets:
  dir: contracts/features/popups
  glob: "*.yaml"
  id: feature.popups.<file>
`)
	writeFixture(t, root, "contracts/features/routes.yaml", `id: feature.routes
admin:
  index: []
  pages: []
  popups: []
`)
	writeFixture(t, root, "contracts/features/pages/host_a.yaml", `id: feature.pages.host_a
info:
  name: HostAPage
  routes: { entry: [], exit: [], pages: [], popups: [] }
ui:
  body:
    - { id: attachmentCard, summary: "附件卡片", kind: feedback, widget: feature.iframes.card, bind: [ sources.attachmentData ] }
    - { id: dictionaryCard, summary: "字典卡片", kind: feedback, widget: feature.iframes.card, bind: [ sources.dictionaryData ] }
sources:
  attachmentData:
    schemas:
      - { id: attachment, type: data.entities.attachment }
  dictionaryData:
    schemas:
      - { id: dictionary, type: data.entities.dictionary }
`)
	writeFixture(t, root, "contracts/features/pages/host_b.yaml", `id: feature.pages.host_b
info:
  name: HostBPage
  routes: { entry: [], exit: [], pages: [], popups: [] }
ui:
  body:
    - { id: attachmentCard, summary: "附件卡片", kind: feedback, widget: feature.iframes.card, bind: [ sources.attachmentData ] }
sources:
  attachmentData:
    schemas:
      - { id: attachment, type: data.entities.attachment }
actions:
  openDictionaryCard:
    steps:
      - id: open
        kind: views
        input:
          - { id: dictionary, value: params.dictionary }
        views: { kind: iframe_in, target: feature.iframes.card }
`)
	writeFixture(t, root, "contracts/features/popups/host_popup.yaml", `id: feature.popups.host_popup
info:
  name: HostPopupPage
  routes: { entry: [], pages: [], popups: [] }
ui:
  - { id: attachmentCard, summary: "附件卡片", kind: feedback, widget: feature.iframes.card, bind: [ sources.attachmentData ] }
sources:
  attachmentData:
    schemas:
      - { id: attachment, type: data.entities.attachment }
`)
	writeFixture(t, root, "contracts/features/iframes/card.yaml", `id: feature.iframes.card
info:
  name: CardPage
  params:
    attachmentView:
      - { id: attachment, type: data.entities.attachment, required: true, description: "附件数据" }
    dictionaryView:
      - { id: dictionary, type: data.entities.dictionary, required: true, description: "字典数据" }
  routes: { entry: [], pages: [], popups: [] }
ui: []
actions:
  close:
    steps:
      - id: close
        kind: views
        views: { kind: iframe_out, target: feature.iframes.card }
`)
	writeFixture(t, root, "contracts/features/iframes/wrapper.yaml", `id: feature.iframes.wrapper
info:
  name: WrapperPage
  routes: { entry: [], pages: [], popups: [] }
ui:
  - { id: attachmentCard, summary: "附件卡片", kind: feedback, widget: feature.iframes.card, bind: [ sources.attachmentData ] }
sources:
  attachmentData:
    schemas:
      - { id: attachment, type: data.entities.attachment }
`)
	refs, _, err := computePageRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	card := refs["feature.iframes.card"]
	want := []PageEntry{
		{View: "feature.iframes.wrapper", Value: "attachmentView"},
		{View: "feature.pages.host_a", Value: "attachmentView"},
		{View: "feature.pages.host_a", Value: "dictionaryView"},
		{View: "feature.pages.host_b", Value: "attachmentView"},
		{View: "feature.pages.host_b", Value: "dictionaryView"},
		{View: "feature.popups.host_popup", Value: "attachmentView"},
	}
	if !samePageEntries(card.Entry, want) {
		t.Fatalf("multi-host iframe entry = %v, want %v", formatPageEntries(card.Entry), want)
	}
	if len(card.Exit) != 0 {
		t.Fatalf("iframe routes must not contain exit: %v", formatPageExits(card.Exit))
	}
	rendered := strings.Join(renderPageRefsBlock(card), "\n")
	if !strings.Contains(rendered, "- { view: feature.pages.host_a, value: dictionaryView }") {
		t.Fatalf("second params signature not rendered:\n%s", rendered)
	}
	if strings.Contains(rendered, " exit:") {
		t.Fatalf("iframe routes must not render exit:\n%s", rendered)
	}
	if !samePageLinks(refs["feature.pages.host_b"].Iframes, []PageLink{{
		Target: "feature.iframes.card",
		Action: "feature.pages.host_b.actions.openDictionaryCard.steps.open",
	}}) {
		t.Fatalf("iframe_in host outbound iframes = %v", formatPageLinks(refs["feature.pages.host_b"].Iframes))
	}
}

func TestRouteItemsWithClientIncludesIframeCategory(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/features/routes.yaml", `id: feature.routes
redirects:
  - { from: /, to: /attachment/guide }
not_found: feature.pages.missing
admin:
  index: []
  pages: []
  iframes:
    - { id: attachment_guide, path: /attachment/guide, iframe: feature.iframes.attachment_guide }
  popups: []
`)
	doc, err := loadYAML(filepath.Join(root, "contracts/features/routes.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	items := routeItemsWithClient(root, doc)
	found := false
	for _, item := range items {
		if item.Category == "iframes" && stringValue(item.Item["id"]) == "attachment_guide" {
			found = true
		}
	}
	if !found {
		t.Fatalf("iframe route category missing from routeItemsWithClient: %+v", items)
	}
	if id := indexPageID(root, doc); id != "" {
		t.Fatalf("indexPageID must not treat an iframe route as a page: %q", id)
	}
}

func TestTopLevelIframeRouteDoesNotPopulateInfoRoutes(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/feature.pages.yaml", `id: meta.feature.pages
targets:
  dir: contracts/features/pages
  glob: "*.yaml"
  id: feature.pages.<file>
`)
	writeFixture(t, root, "contracts/_meta/feature.iframes.yaml", `id: meta.feature.iframes
targets:
  dir: contracts/features/iframes
  glob: "*.yaml"
  id: feature.iframes.<file>
`)
	writeFixture(t, root, "contracts/features/iframes/guide.yaml", `id: feature.iframes.guide
info:
  name: GuidePage
  routes: { entry: [], pages: [], popups: [] }
ui: []
`)
	writeFixture(t, root, "contracts/features/routes.yaml", `id: feature.routes
admin:
  index: []
  pages: []
  iframes:
    - { title: "规范", id: guide, path: /guide, iframe: feature.iframes.guide }
  popups: []
`)
	refs, _, err := computePageRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 {
		t.Fatalf("expected only iframe doc in refs, got %d", len(refs))
	}
	var guide PageRefs
	for _, ref := range refs {
		guide = ref
	}
	if len(guide.Entry) != 0 || len(guide.Exit) != 0 || len(guide.Pages) != 0 || len(guide.Iframes) != 0 || len(guide.Popups) != 0 {
		t.Fatalf("top-level iframe route leaked into container info.routes: %s", formatPageRefs(guide))
	}
}

func TestComputePageRefsPopupEntriesCarryViewActionAndValue(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	refs, _, err := computePageRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	popup := refs["feature.popups.account_delete_confirm"]
	if popup.Family != "popups" {
		t.Fatalf("popup family = %q", popup.Family)
	}
	if !samePageEntries(popup.Entry, []PageEntry{{
		View:   "feature.pages.account_detail",
		Action: "feature.pages.account_detail.actions.openDeleteConfirm.steps.open",
		Value:  "default",
	}}) {
		t.Fatalf("account_delete_confirm entry = %v", formatPageEntries(popup.Entry))
	}
	if len(popup.Exit) != 0 {
		t.Fatalf("popup routes must not contain exit: %v", formatPageExits(popup.Exit))
	}
	for id, ref := range refs {
		if ref.Family != "popups" {
			continue
		}
		if len(ref.Exit) != 0 {
			t.Fatalf("%s popup exit must be empty", id)
		}
		for _, entry := range ref.Entry {
			if entry.View == "" || entry.Action == "" {
				t.Fatalf("%s popup entry missing view/action: %+v", id, entry)
			}
			if !strings.HasPrefix(entry.Action, entry.View+".actions.") {
				t.Fatalf("%s popup entry action %s must belong to view %s", id, entry.Action, entry.View)
			}
		}
	}
}
