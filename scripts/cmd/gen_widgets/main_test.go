package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderWidgets(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := render(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 7 {
		t.Fatalf("generated %d files, want 7", len(files))
	}
	flex := string(files[0].Body)
	for _, want := range []string{"export type FlexDirection =", "export const FlexRow =", "export const FlexWidget ="} {
		if !strings.Contains(flex, want) {
			t.Errorf("generated flex.ts is missing %q", want)
		}
	}
	button := string(files[1].Body)
	for _, want := range []string{"export type ButtonShape =", "export const IconButton =", "export const IconBlockButton =", "export const ButtonWidget ="} {
		if !strings.Contains(button, want) {
			t.Errorf("generated button.ts is missing %q", want)
		}
	}
	panels := string(files[3].Body)
	for _, want := range []string{"export type PanelSide =", "export const DrawerRight =", "export const DrawerWidget ="} {
		if !strings.Contains(panels, want) {
			t.Errorf("generated panels.ts is missing %q", want)
		}
	}
	table := string(files[2].Body)
	for _, want := range []string{"export type TableView =", "export const TableTree =", "export const TableWidget =", "TableTreeNode"} {
		if !strings.Contains(table, want) {
			t.Errorf("generated table.ts is missing %q", want)
		}
	}
	if strings.Contains(flex, "direction?:") {
		t.Error("generated flex components must not expose a direction prop")
	}
	renderers := string(files[4].Body)
	for _, want := range []string{"export const widgetRenderers =", "button: ButtonWidget", "detail: GenericWidget", "page: GenericWidget", "export const GenericWidget"} {
		if !strings.Contains(renderers, want) {
			t.Errorf("generated renderers.ts is missing %q", want)
		}
	}
	second, err := render(root)
	if err != nil {
		t.Fatal(err)
	}
	for i := range files {
		if !bytes.Equal(files[i].Body, second[i].Body) {
			t.Fatalf("gen_widgets output %d is not deterministic", i)
		}
	}
}

func TestVariantComponentsComeFromContract(t *testing.T) {
	doc, err := loadWidgets(filepath.Join("..", "..", "..", "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"flex", "button", "table", "drawer"} {
		widget, ok := findWidget(doc, name)
		if !ok {
			t.Fatalf("widget %s is missing", name)
		}
		if len(widget.Renders.Variants) == 0 {
			t.Fatalf("widget %s has no renders.variants", name)
		}
	}
}

func TestRendererComponentsRejectsUnexportedComponent(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	doc := widgetsDoc{
		Groups: map[string]map[string]widget{
			"page": {"bad": {Renders: widgetRenders{Component: "MissingWidget"}}},
		},
		GroupOrder:  []string{"page"},
		WidgetOrder: map[string][]string{"page": {"bad"}},
	}
	if _, err := rendererComponents(doc, root); err == nil || !strings.Contains(err.Error(), "MissingWidget") {
		t.Fatalf("unexported component not rejected, err=%v", err)
	}
}

func TestFlexComponentUsesVariantComponents(t *testing.T) {
	body := string(flexComponent(
		[]string{"default", "row", "column", "col"},
		[]string{"start", "center"},
		map[string]string{"default": "RowX", "row": "RowX", "column": "ColumnX", "col": "ColX"},
	))
	for _, want := range []string{"export const RowX", "export const ColumnX", "export const ColX", "default: RowX", "column: ColumnX"} {
		if !strings.Contains(body, want) {
			t.Fatalf("flex output missing %q:\n%s", want, body)
		}
	}
}
