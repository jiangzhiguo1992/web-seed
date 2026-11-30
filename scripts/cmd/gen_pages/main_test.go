package main

import (
	"bytes"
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
	}, map[string][]pageWidget{
		"toolbar": {{ID: "save_btn", Widget: "button", Slot: "content", Events: map[string]string{"click": "save"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`h(FlexWidget, { variant: "row", align: "between", wrap: true }`, `render_save_btn()`} {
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
	}, map[string][]pageWidget{
		"filters": {
			{ID: "filter_detail", Widget: "detail", Slot: "body", Props: map[string]any{"fields": []any{"status"}}},
			{ID: "apply_btn", Widget: "button", Slot: "footer", Events: map[string]string{"click": "apply"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`h(DrawerWidget`, `side: "left"`, `open: open_filters.value`, `render_filter_detail()`, `footer: () => [render_apply_btn()]`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated drawer is missing %q: %s", want, source)
		}
	}
}

func TestRenderWidgetFunctionConsumesSheetSide(t *testing.T) {
	source, err := renderWidgetFunction(pageWidget{
		ID:      "quick_view",
		Widget:  "sheet",
		Variant: "bottom",
		Props:   map[string]any{"title": "快速查看", "trigger_label": "查看"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`h(SheetWidget`, `side: "bottom"`, `triggerLabel: "查看"`} {
		if !strings.Contains(source, want) {
			t.Errorf("generated sheet is missing %q: %s", want, source)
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
