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
	if len(files) != 6 {
		t.Fatalf("generated %d files, want 6", len(files))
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
	for _, want := range []string{"export type PanelSide =", "export const DrawerRight =", "export const SheetBottom =", "export const DrawerWidget ="} {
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
