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
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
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
		`.ui-table [data-part="row"]:hover`,
		`.ui-table [data-part="row"][aria-selected="true"]`,
		`.ui-pagination a[aria-selected="true"]`,
		`.ui-dialog [data-part="footer"]`,
		`.ui-render-text`,
		`.ui-render-boolean`,
		`.ui-render-date`,
		`border-bottom-width: var(--primitive-border-width-1)`,
		`border-bottom-color: var(--color-border-default)`,
		`.ui-table--list`,
		`.ui-detail--stat`,
		`.ui-chart`,
		`.ui-chart--sm`,
		`.ui-chart--md`,
		`.ui-chart--lg`,
		`.ui-chart--fill`,
		`.ui-chart--screen`,
		`.ui-menu`,
		`.ui-menu--horizontal`,
		`.ui-menu [role=menuitem]`,
		`.ui-menu [role=group] [role=menuitem]`,
		`.ui-combobox`,
		`.ui-combobox [role=listbox]`,
		`.ui-color`,
		`.ui-color [data-color-panel]`,
		`.ui-otp`,
		`.ui-otp input`,
		`height: var(--primitive-size-chart-sm)`,
		`height: var(--primitive-size-chart-md)`,
		`height: var(--primitive-size-chart-lg)`,
		`.ui-table--sm [data-part="row"]`,
		`.ui-table--md [data-part="row"]`,
		`.ui-table--lg [data-part="row"]`,
		`height: var(--primitive-size-row-sm)`,
		`height: var(--primitive-size-row-md)`,
		`height: var(--primitive-size-row-lg)`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestAnimationVocabularyHasKeyframes(t *testing.T) {
	model := loadRealModel(t)
	css := themeCSS(model, buildSelection(model))
	prop, ok := model.Doc.Vocabulary.Properties["animation"]
	if !ok || len(prop.Values) == 0 {
		t.Fatal("vocabularies.properties.animation must declare keyframe values")
	}
	for name, value := range prop.Values {
		fields := strings.Fields(value)
		if len(fields) == 0 {
			t.Errorf("animation %q has an empty value", name)
			continue
		}
		keyframe := fields[0]
		if !strings.Contains(css, "@keyframes "+keyframe) {
			t.Errorf("animation %q references keyframe %q missing from generated CSS", name, keyframe)
		}
	}
}

func TestThemeCSSRendersGridColumns(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`grid-template-columns: repeat(auto-fit, minmax(var(--primitive-size-grid-min), 1fr))`,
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
		`--color-surface-canvas: var(--primitive-color-neutral-950)`,
		`[data-brand="purple"]`,
		`--brand-primary-600: #2563eb`,
		`color-scheme: dark;`,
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
		t.Fatal("design-system.json is missing widgets")
	}
	display, ok := widgets["display"].(map[string]any)
	if !ok || display["table"] == nil {
		t.Errorf("widgets.display.table is missing")
	}
	if _, ok := widgets["$description"]; ok {
		t.Error("widgets.$description leaked into design-system.json")
	}
	if _, ok := display["$description"]; ok {
		t.Error("widgets.display.$description leaked into design-system.json")
	}
	table, _ := display["table"].(map[string]any)
	if _, ok := table["slots"]; ok {
		t.Error("widgets.display.table.slots is structural and must not leak into design-system.json")
	}
	tableVariants, _ := table["variants"].(map[string]any)
	defaultVariant, _ := tableVariants["default"].(map[string]any)
	if _, ok := defaultVariant["axis"]; ok {
		t.Error("variant axis is structural and must not leak into design-system.json")
	}
	if _, ok := defaultVariant["effect"]; ok {
		t.Error("variant effect is structural and must not leak into design-system.json")
	}
	chart, _ := display["chart"].(map[string]any)
	chartVariants, _ := chart["variants"].(map[string]any)
	if len(chartVariants) != 0 {
		t.Errorf("behavior variants must not leak into design-system.json: %v", chartVariants)
	}
	typography, ok := payload["typography"].(map[string]any)
	if !ok || typography["body"] == nil {
		t.Fatal("design-system.json is missing typography.body")
	}
	if _, ok := typography["$description"]; ok {
		t.Error("typography.$description leaked into design-system.json")
	}
	inputGroup, ok := widgets["input"].(map[string]any)
	if !ok || inputGroup["input"] == nil {
		t.Errorf("widgets.input.input is missing")
	}
	displayGroup, ok := widgets["display"].(map[string]any)
	if !ok || displayGroup["badge"] == nil {
		t.Errorf("widgets.display.badge is missing")
	}
	if _, ok := payload["commons"]; ok {
		t.Error("commons namespace must not exist; field recipes live in widgets groups")
	}
	internal, ok := payload["$internal"].(map[string]any)
	if !ok {
		t.Fatal("design-system.json is missing $internal")
	}
	primitive, ok := internal["primitives"].(map[string]any)
	if !ok || primitive["primitives.color.neutral.0"] == nil || primitive["primitives.space.4"] == nil {
		t.Fatal("design-system.json is missing $internal.primitives.color.neutral.0 or primitives.space.4")
	}
	if _, ok := payload["scales"]; ok {
		t.Error("scales layer must not exist")
	}
	if _, ok := payload["primitives"]; ok {
		t.Error("primitives must live under $internal")
	}
	if _, ok := payload["brands"]; ok {
		t.Error("brands must live under $internal")
	}
	if _, ok := payload["tokens"]; ok {
		t.Error("legacy tokens key leaked into design-system.json")
	}
	brands, ok := internal["brands"].(map[string]any)
	if !ok || brands["purple"] == nil || brands["default"] != "blue" {
		t.Errorf("$internal.brands = %v", brands)
	}
	themes, ok := payload["themes"].(map[string]any)
	if !ok {
		t.Fatal("design-system.json is missing themes")
	}
	dark, ok := themes["dark"].(map[string]any)
	if !ok || dark["color_scheme"] != "dark" {
		t.Errorf("themes.dark = %v", dark)
	}
	if _, ok := dark["brands"]; ok {
		t.Error("themes.dark.brands must not pre-resolve every theme×brand combination")
	}
	if _, ok := dark["brand_stops"].(map[string]any); !ok {
		t.Error("themes.dark.brand_stops is missing")
	}
	if _, ok := dark["semantics_overrides"].(map[string]any); !ok {
		t.Error("themes.dark.semantics_overrides is missing")
	}
	if _, ok := payload["brand_roles"]; ok {
		t.Errorf("brand_roles must be merged into semantics")
	}
	meta, ok := payload["$meta"].(map[string]any)
	if !ok {
		t.Fatal("design-system.json is missing $meta")
	}
	layers, ok := meta["reference_layers"].(map[string]any)
	if !ok {
		t.Fatal("design-system.json is missing $meta.reference_layers")
	}
	public, _ := layers["public"].([]any)
	if len(public) != 4 || public[0] != "semantics" || public[1] != "typography" || public[2] != "widgets" || public[3] != "fields" {
		t.Errorf("public reference layers = %v", layers["public"])
	}
	if context, _ := layers["context"].([]any); len(context) != 1 || context[0] != "themes" {
		t.Errorf("context reference layers = %v", layers["context"])
	}
	if deps, _ := layers["theme_depends_on"].([]any); len(deps) != 2 || deps[0] != "primitives.color.*" || deps[1] != "brands.<slot>.<ramp>" {
		t.Errorf("theme dependencies = %v", layers["theme_depends_on"])
	}
	if resolution, _ := meta["resolution"].(string); resolution == "" {
		t.Error("$meta.resolution is missing")
	}
	semantics, ok := payload["semantics"].(map[string]any)
	if !ok || semantics["semantics.radius.card"] == nil || semantics["semantics.space.card"] == nil {
		t.Errorf("semantics radius/space is missing")
	}
	if semantics["semantics.color.action.primary.bg"] == nil || semantics["semantics.color.chart.1"] == nil {
		t.Errorf("semantics color brand roles are missing")
	}
	fields, ok := payload["fields"].(map[string]any)
	if !ok {
		t.Fatal("design-system.json is missing fields")
	}
	controlsMapping, _ := fields["controls"].(map[string]any)
	if controlsMapping["text"] != "widgets.input.input" {
		t.Errorf("fields.controls[text] = %v", controlsMapping["text"])
	}
	rendersMapping, _ := fields["renders"].(map[string]any)
	for _, name := range []string{"text", "badge", "boolean", "date"} {
		if rendersMapping[name] != "widgets.display."+name {
			t.Errorf("fields.renders[%s] = %v", name, rendersMapping[name])
		}
	}
	if len(rendersMapping) != 4 {
		t.Errorf("fields.renders must contain text/badge/boolean/date, got %v", rendersMapping)
	}
	if _, ok := payload["field_mapping"]; ok {
		t.Error("field_mapping must be merged into fields")
	}
	for _, old := range []string{"tokens", "recipes", "text_styles", "field_renders", "field_controls", "field_styles"} {
		if _, ok := payload[old]; ok {
			t.Errorf("legacy top-level key %q leaked into design-system.json", old)
		}
	}
}

func TestGeneratedFilesExist(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"apps/web/packages/design-system/theme.css",
		"apps/web/packages/design-system/design-system.json",
		"docs/contracts/generated/styles.md",
		"docs/contracts/generated/style-preview.html",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("generated artifact %s: %v", rel, err)
		}
	}
}

func TestThemeCSSRendersBrandSwitching(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`--color-action-primary-bg: var(--brand-primary-solid)`,
		`--brand-primary-600: #2563eb`,
		`[data-brand="teal"]`,
		`[data-brand="green"]`,
		`--brand-primary-600: #0f766e`,
		`[data-theme="dark"]`,
		`color-scheme: dark;`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestThemeCSSKeepsInternalVariablesOutOfThemeBlock(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	start := strings.Index(css, "@theme {")
	if start < 0 {
		t.Fatal("generated CSS is missing @theme")
	}
	end := strings.Index(css[start:], "\n}")
	if end < 0 {
		t.Fatal("generated @theme block is not closed")
	}
	block := css[start : start+end]
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "--primitive-") || strings.HasPrefix(line, "--brand-") {
			t.Errorf("@theme must not declare internal variable %q", line)
		}
	}
	if !strings.Contains(css[:start], "--primitive-color-neutral-0: #ffffff;") {
		t.Error("internal variables must be declared in :root before @theme")
	}
}

func TestThemeCSSRendersBrandOnForThemeAndBrand(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`[data-theme="dark"][data-brand="teal"]`,
		`--brand-primary-on: #020617`,
		`[data-theme="dark"] {`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestThemeCSSEmitsNonStringScales(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`--primitive-font-leading-normal: 1.5;`,
		`--primitive-font-weight-bold: 700;`,
		`--primitive-motion-easing-standard: cubic-bezier(0.2, 0, 0, 1);`,
		`--primitive-opacity-disabled: 0.5;`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing non-string scale %q", want)
		}
	}
	if strings.Contains(css, ": ;") {
		t.Error("generated CSS contains an empty custom property value")
	}
}

func TestThemeCSSRendersResponsiveGrid(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`@media (min-width: 768px)`,
		`grid-template-columns: repeat(2, minmax(0, 1fr))`,
		`@media (min-width: 1024px)`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing %q", want)
		}
	}
}

func TestPreviewHasBrandSwitcher(t *testing.T) {
	html := previewHTML(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`data-brand="blue"`,
		`id="brand-select"`,
		`<option value="teal">teal</option>`,
		`<option value="green">green</option>`,
		`document.documentElement.dataset.brand = brandSelect.value`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview is missing %q", want)
		}
	}
}

func TestThemeCSSHasGlobalFocusRuleButNoA11yGateBlocks(t *testing.T) {
	css := themeCSS(loadRealModel(t), loadRealSelection(t))
	for _, want := range []string{
		`:where(.ui-back_top, .ui-button`,
		`outline: var(--primitive-focus-width) solid var(--color-focus-ring);`,
		`outline-offset: var(--primitive-focus-offset);`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("generated CSS is missing global focus rule fragment %q", want)
		}
	}
	for _, unwanted := range []string{
		`@media (prefers-reduced-motion: reduce)`,
	} {
		if strings.Contains(css, unwanted) {
			t.Errorf("generated CSS still contains style a11y fragment %q", unwanted)
		}
	}
}
