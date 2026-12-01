package main

import (
	"bytes"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
	"path/filepath"
	"strings"
	"testing"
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
	})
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
