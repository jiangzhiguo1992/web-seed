package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pagedef"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
	"gopkg.in/yaml.v3"
)

func TestRenderCurrentAccountComponent(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("generated %d components, want 1", len(files))
	}
	if !strings.HasSuffix(files[0].Path, "CurrentAccountPage.generated.ts") {
		t.Fatalf("unexpected path %s", files[0].Path)
	}
	body := string(files[0].Body)
	for _, want := range []string{
		"name: \"CurrentAccountPage\"",
		"data-page-variant': \"detail\"",
		"render_refresh_btn",
		"render_logout_btn",
		"fieldRender(\"status\") === 'badge'",
		"open_account_commands",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("generated component is missing %q", want)
		}
	}
	for _, forbidden := range []string{
		"PageRenderer",
		"WidgetRenderer",
		"widget.Variant",
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("generated component must not contain %q", forbidden)
		}
	}
}

func TestRenderPageComponentsDeterministic(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	first, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := renderPageComponents(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(second) {
		t.Fatal("component count changed")
	}
	for i := range first {
		if !bytes.Equal(first[i].Body, second[i].Body) {
			t.Fatalf("component %d is not deterministic", i)
		}
	}
}

func TestRenderWidgetFunctionConsumesButtonSecondaryVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variant:  "primary",
		Variants: map[string]string{"shape": "icon", "width": "block"},
		Props:    map[string]any{"size": "lg", "icon": "✓"},
		Events:   map[string]string{"click": "save"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`intent: "primary"`, `shape: "icon"`, `width: "block"`, `size: "lg"`, `() => "✓"`, `'aria-label': actionLabel("save")`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated button is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionRequiresIconForIconShape(t *testing.T) {
	_, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variant:  "primary",
		Variants: map[string]string{"shape": "icon"},
		Events:   map[string]string{"click": "save"},
	})
	if err == nil || !strings.Contains(err.Error(), "requires props.icon") {
		t.Fatalf("icon-shaped button without icon must fail generation, got %v", err)
	}
}

func TestRenderWidgetFunctionConsumesFlexSecondaryVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "toolbar",
		Widget:   "flex",
		Variant:  "row",
		Variants: map[string]string{"align": "between", "wrap": "wrap"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`h(FlexWidget, { variant: "row", align: "between", wrap: true })`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated flex is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionConsumesTableSecondaryVariants(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:       "accounts",
		Widget:   "table",
		Variant:  "list",
		Variants: map[string]string{"size": "compact"},
		Props:    map[string]any{"fields": []any{"number", "status"}, "data": "list", "row_actions": []any{"activate"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`h(TableWidget, { columns: columns_accounts, rows: (Array.isArray(props.data["list"]) ? (props.data["list"] as TableRow[]) : []), view: "list", size: "compact" }`,
		`'cell-__actions': ({ row }: { row: TableRow })`,
		`emit('action', "activate")`,
	} {
		if !strings.Contains(source, want) {
			t.Errorf("generated table is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionConsumesDrawerSide(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:      "filters",
		Widget:  "drawer",
		Variant: "left",
		Props:   map[string]any{"title": "筛选"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`h(DrawerWidget`, `side: "left"`, `open: open_filters.value`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated drawer is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionRejectsUnknownVariantAxis(t *testing.T) {
	_, err := renderWidgetFunction(pageWidget{
		ID:       "save_btn",
		Widget:   "button",
		Variants: map[string]string{"tone": "quiet"},
	})
	if err == nil || !strings.Contains(err.Error(), "variants.tone") {
		t.Fatalf("unknown variant axis must fail generation, got %v", err)
	}
}

func TestPageComponentTextUsesPageCopy(t *testing.T) {
	def := &pagedef.Doc{Types: map[string]pagedef.PageType{
		"empty": {Slots: []pagedef.SlotRule{{Name: "body", Max: 5, Accepts: []string{"text"}}}},
	}}
	source, err := pageComponentSource(pageFile{
		Page: "not_found",
		UI: pageUI{
			Widgets: []pageWidget{
				{ID: "root", Widget: "page", Variant: "empty"},
				{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
			},
			Copy: map[string]string{"title": "页面不存在"},
		},
		Layout: []pageLayer{{ID: "default", Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}}}},
	}, def)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`copyTexts: Record<string, string>`, `"title": "页面不存在"`, `copyTexts["title"]`} {
		if !strings.Contains(string(source), want) {
			t.Errorf("generated text page is missing %q", want)
		}
	}
}

func TestEveryRenderablePageWidgetHasRenderer(t *testing.T) {
	for name := range pages.Renderable {
		if name == "page" {
			continue
		}
		source, err := renderWidgetFunction(pageWidget{ID: "sample", Widget: name, Props: map[string]any{}})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if strings.TrimSpace(source) == "" {
			t.Errorf("%s: empty renderer", name)
		}
	}
}

func TestEveryLayoutManagedPageWidgetIsExcluded(t *testing.T) {
	for name := range pages.LayoutManaged {
		if pages.IsRenderable(name) {
			t.Errorf("%s is both renderable and layout-managed", name)
		}
	}
}

func TestEveryPageWidgetIsRenderableOrLayoutManaged(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for name := range doc.PageWidgets() {
		if !pages.IsRenderable(name) && !pages.IsLayoutManaged(name) {
			t.Errorf("page widget %s is neither renderable nor layout-managed", name)
		}
	}
}

func TestPageComponentUsesDefaultLayout(t *testing.T) {
	def := &pagedef.Doc{Types: map[string]pagedef.PageType{
		"empty": {Slots: []pagedef.SlotRule{{Name: "body", Max: 5, Accepts: []string{"text"}}}},
	}}
	source, err := pageComponentSource(pageFile{
		Page: "x",
		UI: pageUI{Widgets: []pageWidget{
			{ID: "root", Widget: "page", Variant: "empty"},
			{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
			{ID: "loading_title", Widget: "text", Variant: "body", Props: map[string]any{"field": "loading"}},
		}},
		Layout: []pageLayer{
			{ID: "loading", On: &pageLayerOn{State: "loading"}, Regions: map[string][]pageRegionItem{"body": {{Widget: "loading_title"}, {Widget: "title"}}}},
			{ID: "default", Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}, {Widget: "loading_title"}}}},
		},
	}, def)
	if err != nil {
		t.Fatal(err)
	}
	body := string(source)
	for _, want := range []string{
		`case "default":`,
		`case "loading":`,
		`case "loading": return "loading"`,
		"render_title()",
		"render_loading_title()",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("generated conditional layouts missing %q:\n%s", want, body)
		}
	}
}

func TestPageComponentUsesPageTypeSlotOrder(t *testing.T) {
	def := &pagedef.Doc{Types: map[string]pagedef.PageType{
		"empty": {Slots: []pagedef.SlotRule{
			{Name: "footer", Max: 2, Accepts: []string{"button"}},
			{Name: "body", Max: 5, Accepts: []string{"text"}},
		}},
	}}
	source, err := pageComponentSource(pageFile{
		Page: "x",
		UI: pageUI{Widgets: []pageWidget{
			{ID: "root", Widget: "page", Variant: "empty"},
			{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
			{ID: "back", Widget: "button", Variant: "secondary", Events: map[string]string{"click": "go"}},
		}},
		Layout: []pageLayer{{ID: "default", Regions: map[string][]pageRegionItem{
			"body":   {{Widget: "title"}},
			"footer": {{Widget: "back"}},
		}}},
	}, def)
	if err != nil {
		t.Fatal(err)
	}
	footer := strings.Index(string(source), `'data-region': "footer"`)
	body := strings.Index(string(source), `'data-region': "body"`)
	if footer < 0 || body < 0 || footer > body {
		t.Fatalf("slot order not taken from _pages: footer=%d body=%d\n%s", footer, body, source)
	}
}

func TestRenderPageComponentsRequiresAllPageTypes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `id: meta.pages
summary: "fixture"
slots:
  body: { description: "主体区域" }
list:
  description: "列表页"
  slots:
    - { name: body, required: true, max: 8, accepts: [table] }
  max_widgets: 8
`
	if err := os.WriteFile(filepath.Join(dir, "_pages.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := renderPageComponents(root)
	if err == nil || !strings.Contains(err.Error(), "missing required page types") {
		t.Fatalf("missing page types must fail generation, got %v", err)
	}
}

func TestPageComponentGeneratesConditionalLayouts(t *testing.T) {
	def := &pagedef.Doc{Types: map[string]pagedef.PageType{
		"empty": {
			Slots:           []pagedef.SlotRule{{Name: "body", Required: true, Max: 5, Accepts: []string{"text", "button"}}},
			RequiredWidgets: []string{"text"},
			MaxWidgets:      5,
		},
	}}
	source, err := pageComponentSource(pageFile{
		Page: "x",
		UI: pageUI{Widgets: []pageWidget{
			{ID: "root", Widget: "page", Variant: "empty"},
			{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
			{ID: "go", Widget: "button", Variant: "secondary", Events: map[string]string{"click": "expand"}},
		}},
		Layout: []pageLayer{
			{ID: "default", Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}, {Widget: "go"}}}},
			{ID: "expanded", On: &pageLayerOn{Action: "expand"}, Regions: map[string][]pageRegionItem{"body": {{Widget: "go"}, {Widget: "title"}}}},
			{ID: "loading", On: &pageLayerOn{State: "loading"}, Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}, {Widget: "go"}}}},
		},
	}, def)
	if err != nil {
		t.Fatal(err)
	}
	body := string(source)
	for _, want := range []string{
		"const activeLayout = () =>",
		`case "loading": return "loading"`,
		"if (layoutAction.value) return layoutAction.value",
		`case "expand": layoutAction.value = "expanded"; break`,
		`case "default":`,
		`case "expanded":`,
		"...renderLayout(activeLayout())",
		"emitAction(",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("conditional component is missing %q:\n%s", want, body)
		}
	}
}

func TestRenderPageComponentsRejectsUnexpectedPageType(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `id: meta.pages
summary: "fixture"
slots:
  body: { description: "主体区域" }
`
	for _, name := range pagedef.RequiredPageTypes {
		body += name + `:
  description: "fixture"
  slots:
    - { name: body, required: true, max: 8, accepts: [text] }
  max_widgets: 8
`
	}
	body += `settings:
  description: "设置页"
  slots:
    - { name: body, required: true, max: 8, accepts: [text] }
  max_widgets: 8
`
	if err := os.WriteFile(filepath.Join(dir, "_pages.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := renderPageComponents(root)
	if err == nil || !strings.Contains(err.Error(), "unexpected page types") {
		t.Fatalf("unexpected page types must fail generation, got %v", err)
	}
}

func TestPageComponentRequiresEveryWidgetPlaced(t *testing.T) {
	def := &pagedef.Doc{Types: map[string]pagedef.PageType{
		"empty": {Slots: []pagedef.SlotRule{{Name: "body", Required: true, Max: 5, Accepts: []string{"text"}}}},
	}}
	_, err := pageComponentSource(pageFile{
		Page: "x",
		UI: pageUI{Widgets: []pageWidget{
			{ID: "root", Widget: "page", Variant: "empty"},
			{ID: "title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}},
			{ID: "description", Widget: "text", Variant: "body", Props: map[string]any{"field": "description"}},
		}},
		Layout: []pageLayer{{ID: "default", Regions: map[string][]pageRegionItem{"body": {{Widget: "title"}}}}},
	}, def)
	if err == nil || !strings.Contains(err.Error(), "top-level widget description must be placed exactly once") {
		t.Fatalf("missing widget placement must fail, got %v", err)
	}
}

func TestConditionalProbeFixtureMatchesGenerator(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "apps/web/admin/e2e/fixtures/conditional_probe.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var file pageFile
	if err := yaml.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	def, issues, err := pagedef.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) > 0 {
		t.Fatalf("_pages.yaml issues: %+v", issues)
	}
	body, err := pageComponentSource(file, def)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "apps/web/admin/src/e2e/conditional/ConditionalProbePage.generated.ts")
	if os.Getenv("UPDATE_CONDITIONAL_FIXTURE") == "1" {
		if err := os.WriteFile(target, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	current, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("missing fixture; run UPDATE_CONDITIONAL_FIXTURE=1 go test ./gen_pages -run TestConditionalProbeFixtureMatchesGenerator: %v", err)
	}
	if !bytes.Equal(current, body) {
		t.Fatal("conditional probe fixture is stale; run UPDATE_CONDITIONAL_FIXTURE=1 go test ./gen_pages -run TestConditionalProbeFixtureMatchesGenerator")
	}
}
