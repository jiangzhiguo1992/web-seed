package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

func loadRealModel(t *testing.T) *styles.Model {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := styles.Load(filepath.Join(root, "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, issues := styles.Build(doc)
	if len(issues) > 0 {
		t.Fatalf("style issues: %+v", issues)
	}
	return model
}

func loadRealSelection(t *testing.T) *selection {
	t.Helper()
	return buildSelection(loadRealModel(t))
}

func TestThemeCSSRendersCompositeParts(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`.ui-table tbody tr:hover`,
		`.ui-table tbody tr[aria-selected="true"]`,
		`.ui-pagination a[aria-selected="true"]`,
		`.ui-dialog footer`,
		`.ui-render-badge`,
		`border-bottom-width: var(--border-width-1)`,
		`border-bottom-color: var(--color-border-default)`,
		`.ui-table--list`,
		`.ui-detail--stat`,
		`.ui-chart`,
		`height: var(--size-chart-height)`,
		`.ui-table--sm tbody tr`,
		`.ui-table--md tbody tr`,
		`.ui-table--lg tbody tr`,
		`height: var(--size-row-sm)`,
		`height: var(--size-row-md)`,
		`height: var(--size-row-lg)`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestThemeCSSRendersGridColumns(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`grid-template-columns: repeat(auto-fit, minmax(var(--size-grid-min), 1fr))`,
		`grid-template-columns: repeat(2, minmax(0, 1fr))`,
		`grid-template-columns: repeat(3, minmax(0, 1fr))`,
		`grid-template-columns: repeat(4, minmax(0, 1fr))`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestPreviewShowsAllSelectedVariants(t *testing.T) {
	html := previewHTML(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`ui-button ui-button--link`,
		`ui-alert--success`,
		`ui-alert--warning`,
		`ui-toast--info`,
		`ui-toast--warning`,
		`ui-grid ui-grid--two`,
		`ui-flex ui-flex--between`,
		`ui-table ui-table--list`,
		`ui-detail ui-detail--stat`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview is missing %q", want)
		}
	}
}

func TestPreviewShowsSelectedPaginationAndDialogParts(t *testing.T) {
	html := previewHTML(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`class="ui-pagination ui-pagination--default"`,
		`aria-selected="true"`,
		`<footer><button`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview is missing %q", want)
		}
	}
}

func TestThemeCSSRendersAllThemes(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`[data-theme="dark"]`,
		`[data-theme="high-contrast"]`,
		`--color-surface-canvas: #020617`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestPreviewCyclesThemesAndShowsPrototypes(t *testing.T) {
	html := previewHTML(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`var themes = ["dark", "high-contrast", "high-contrast-dark", "light"]`,
		`登录 / 详情 / 设置`,
		`账号详情`,
		`通知设置`,
		`状态原型`,
		`数据概览`,
		`表单校验`,
		`权限不足`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview is missing %q", want)
		}
	}
}

func TestThemeJSONSections(t *testing.T) {
	raw := themeJSON(loadRealModel(t), loadRealSelection(t))
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	widgets, ok := payload["widgets"].(map[string]any)
	if !ok {
		t.Fatal("design-tokens.json is missing widgets")
	}
	display, ok := widgets["display"].(map[string]any)
	if !ok || display["table"] == nil {
		t.Errorf("widgets.display.table is missing")
	}
	if _, ok := widgets["$description"]; ok {
		t.Error("widgets.$description leaked into design-tokens.json")
	}
	if _, ok := display["$description"]; ok {
		t.Error("widgets.display.$description leaked into design-tokens.json")
	}
	for section, name := range map[string]string{
		"texts": "body", "controls": "input", "renders": "badge",
	} {
		items, ok := payload[section].(map[string]any)
		if !ok || items[name] == nil {
			t.Errorf("%s.%s is missing", section, name)
			continue
		}
		if _, ok := items["$description"]; ok {
			t.Errorf("%s.$description leaked into design-tokens.json", section)
		}
	}
	mapping, ok := payload["field_mapping"].(map[string]any)
	if !ok || mapping["text"] != "controls.input" {
		t.Errorf("field_mapping[text] = %v", mapping["text"])
	}
	for _, old := range []string{"recipes", "text_styles", "field_renders", "field_controls", "field_styles"} {
		if _, ok := payload[old]; ok {
			t.Errorf("legacy top-level key %q leaked into design-tokens.json", old)
		}
	}
}

func TestGeneratedFilesExist(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"apps/web/packages/design-tokens/theme.css",
		"apps/web/packages/design-tokens/design-tokens.json",
		"docs/contracts/generated/styles.md",
		"docs/contracts/generated/style-preview.html",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("generated artifact %s: %v", rel, err)
		}
	}
}
