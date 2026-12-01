package styles

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContrastRatio(t *testing.T) {
	cases := []struct {
		fg, bg string
		want   float64
		tol    float64
	}{
		{"#000000", "#ffffff", 21, 0.01},
		{"#ffffff", "#000000", 21, 0.01},
		{"#2563eb", "#ffffff", 5.17, 0.02},
		{"#777777", "#ffffff", 4.48, 0.02},
	}
	for _, tc := range cases {
		got, err := ContrastRatio(tc.fg, tc.bg)
		if err != nil {
			t.Fatalf("ContrastRatio(%s, %s): %v", tc.fg, tc.bg, err)
		}
		if math.Abs(got-tc.want) > tc.tol {
			t.Errorf("ContrastRatio(%s, %s) = %.4f, want %.2f", tc.fg, tc.bg, got, tc.want)
		}
	}
	if _, err := ContrastRatio("#00000080", "#ffffff"); err == nil {
		t.Fatal("translucent foreground must be rejected")
	}
}

func TestParsePx(t *testing.T) {
	cases := map[string]float64{"16px": 16, "1rem": 16, "24px": 24, "1.5rem": 24, "0": 0}
	for in, want := range cases {
		got, err := ParsePx(in)
		if err != nil {
			t.Fatalf("ParsePx(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ParsePx(%q) = %v, want %v", in, got, want)
		}
	}
	if _, err := ParsePx("12"); err == nil {
		t.Fatal("unitless dimension must be rejected")
	}
}

func TestParseDurationMS(t *testing.T) {
	cases := map[string]float64{"0ms": 0, "150ms": 150, "0s": 0, "1.5s": 1500}
	for in, want := range cases {
		got, err := ParseDurationMS(in)
		if err != nil {
			t.Fatalf("ParseDurationMS(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ParseDurationMS(%q) = %v, want %v", in, got, want)
		}
	}
	if _, err := ParseDurationMS("150"); err == nil {
		t.Fatal("unitless duration must be rejected")
	}
}

func TestCSSVarNamespaces(t *testing.T) {
	cases := map[string]string{
		"semantics.color.text.default":        "--color-text-default",
		"semantics.color.action.primary.bg":   "--color-action-primary-bg",
		"semantics.radius.card":               "--radius-card",
		"primitives.color.neutral.0":          "--primitive-color-neutral-0",
		"primitives.font.size.sm":             "--primitive-font-size-sm",
		"primitives.space.2":                  "--primitive-space-2",
		"primitives.motion.easing.standard":   "--primitive-motion-easing-standard",
		"primitives.breakpoint.2xl":           "--primitive-breakpoint-2xl",
		"primitives.ratio.video":              "--primitive-ratio-video",
		"primitives.radius.lg":                "--primitive-radius-lg",
		"primitives.motion.breakpoint.unused": "--primitive-motion-breakpoint-unused",
		"brand.primary.600":                   "--brand-primary-600",
		"custom.group":                        "--custom-group",
	}
	for path, want := range cases {
		if got := CSSVar(path); got != want {
			t.Errorf("CSSVar(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestBuildResolvesThemesAndRejectsRawAlias(t *testing.T) {
	doc := &Doc{
		ID: "meta.styles",
		Primitives: map[string]any{
			"color": map[string]any{
				"$type": "color",
				"neutral": map[string]any{
					"0":   map[string]any{"$value": "#ffffff"},
					"900": map[string]any{"$value": "#0f172a"},
				},
				"bad": map[string]any{"$value": "{primitives.color.neutral.0}"},
			},
		},
		Semantics: map[string]any{
			"color": map[string]any{
				"$type": "color",
				"text": map[string]any{
					"default": map[string]any{"$value": "{primitives.color.neutral.900}"},
				},
			},
		},
		Themes: map[string]any{
			"default": "light",
			"light": map[string]any{
				"color_scheme": "light",
				"brand_stops":  map[string]any{"soft": "50", "soft_fg": "800", "solid": "600", "hover": "700", "active": "800", "border": "600", "focus": "700"},
			},
			"dark": map[string]any{
				"color_scheme": "dark",
				"brand_stops":  map[string]any{"soft": "950", "soft_fg": "400", "solid": "400", "hover": "300", "active": "200", "border": "400", "focus": "400"},
				"semantics_overrides": map[string]any{
					"semantics.color.text.default": "{primitives.color.neutral.0}",
				},
			},
		},
	}
	model, issues := Build(doc)
	found := false
	for _, issue := range issues {
		if issue.Rule == "style-ref" && strings.Contains(issue.Message, "value must contain a literal") {
			found = true
		}
	}
	if !found {
		t.Fatalf("raw alias issue = %+v", issues)
	}
	light, err := model.Color("semantics.color.text.default", "light")
	if err != nil || light != "#0f172a" {
		t.Fatalf("light text = %q, %v", light, err)
	}
	dark, err := model.Color("semantics.color.text.default", "dark")
	if err != nil || dark != "#ffffff" {
		t.Fatalf("dark text = %q, %v", dark, err)
	}
}

func TestLoadPreservesWidgetGroupOrder(t *testing.T) {
	dir := t.TempDir()
	stylesPath := filepath.Join(dir, "_styles.yaml")
	widgetsPath := filepath.Join(dir, "_widgets.yaml")
	body := `id: meta.styles
summary: test
sources: [test]
primitives: {}
themes: {}
semantics:
  typography: {}
a11y: {}
rules: []
`
	if err := os.WriteFile(stylesPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	widgetsBody := `id: meta.widgets
layout: {}
page: {}
`
	if err := os.WriteFile(widgetsPath, []byte(widgetsBody), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadWithWidgets(stylesPath, widgetsPath)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(doc.WidgetGroupOrder, ","), "layout,page"; got != want {
		t.Fatalf("WidgetGroupOrder = %q, want %q", got, want)
	}
}

func TestLoadPreservesWidgetMemberOrder(t *testing.T) {
	dir := t.TempDir()
	stylesPath := filepath.Join(dir, "_styles.yaml")
	widgetsPath := filepath.Join(dir, "_widgets.yaml")
	body := `id: meta.styles
summary: test
sources: [test]
primitives: {}
themes: {}
semantics:
  typography:
    body: {}
    display: {}
a11y: {}
rules: []
`
	if err := os.WriteFile(stylesPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	widgetsBody := `id: meta.widgets
layout:
  flex: {}
  grid: {}
page:
  page: {}
input:
  $description: "输入"
  input:
    $description: "单行"
    placements: [field_control]
    applies_to: [text]
    base: {}
  textarea:
    $description: "多行"
    placements: [field_control]
    applies_to: [textarea]
    base: {}
display:
  $description: "展示"
  text:
    $description: "文本"
    placements: [field_render]
    base: {}
  badge:
    $description: "徽标"
    placements: [field_render]
    base: {}
`
	if err := os.WriteFile(widgetsPath, []byte(widgetsBody), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadWithWidgets(stylesPath, widgetsPath)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(doc.WidgetOrder["layout"], ","), "flex,grid"; got != want {
		t.Fatalf("WidgetOrder[layout] = %q, want %q", got, want)
	}
	for section, want := range map[string]string{
		"semantics.typography": "body,display",
		"_widgets.input":       "input,textarea",
		"_widgets.display":     "text,badge",
	} {
		var got []string
		switch section {
		case "semantics.typography":
			got = doc.TextOrder
		case "_widgets.input":
			got = doc.ControlOrder
		case "_widgets.display":
			got = doc.RenderOrder
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s order = %v, want %s", section, got, want)
		}
	}
}

func TestRealContractSectionOrder(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "contracts/_meta")
	doc, err := LoadWithWidgets(filepath.Join(root, "_styles.yaml"), filepath.Join(root, "_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for section, want := range map[string]string{
		"texts":    "display,heading-1,heading-2,heading-3,body,body-sm,label,caption,code,button",
		"controls": "switch,input,textarea,select,combobox,color,otp,checkbox,radio,slider,rate,transfer,upload",
		"renders":  "text,badge,code,heading,relative_time,link,date,boolean,image",
	} {
		var got []string
		switch section {
		case "texts":
			got = doc.TextOrder
		case "controls":
			got = doc.ControlOrder
		case "renders":
			got = doc.RenderOrder
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s order = %v, want %s", section, got, want)
		}
	}
}

func TestRealContractScalesUseRem(t *testing.T) {
	doc, err := Load(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, issues := Build(doc)
	if len(issues) > 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	for path, tok := range model.Values {
		if tok.Role {
			continue
		}
		if !strings.HasPrefix(path, "primitives.space.") && !strings.HasPrefix(path, "primitives.size.") && !strings.HasPrefix(path, "primitives.radius.") {
			continue
		}
		value := fmt.Sprint(tok.Value)
		if path == "primitives.size.measure" && strings.HasSuffix(value, "ch") {
			continue
		}
		if path == "primitives.size.screen" && value == "100vh" {
			continue
		}
		if value == "0px" || value == "9999px" || value == "100%" || strings.HasSuffix(value, "rem") {
			continue
		}
		t.Errorf("%s = %q, want rem (0px/9999px/100%% only as sentinels, 100vh for screen)", path, value)
	}
}

func TestRealContractResolvesBrands(t *testing.T) {
	doc, err := Load(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, issues := Build(doc)
	if len(issues) > 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if len(model.Brands) != 20 {
		t.Fatalf("brands = %d, want 20", len(model.Brands))
	}
	cases := []struct {
		path, theme, brand, want string
	}{
		{"semantics.color.text.link", "light", "teal", "#134e4a"},
		{"semantics.color.action.primary.bg", "dark", "purple", "#c084fc"},
		{"semantics.color.surface.selected", "light", "orange", "#eff6ff"},
		{"semantics.color.badge.accent.fg", "light", "blue", "#7c2d12"},
		{"semantics.color.action.primary.bg", "light", "green", "#16a34a"},
		{"semantics.color.action.primary.fg-hover", "light", "blue", "#ffffff"},
		{"brand.primary.on", "light", "blue", "#ffffff"},
		{"brand.primary.on", "dark", "blue", "#020617"},
	}
	for _, tc := range cases {
		got, err := model.ColorFor(tc.path, tc.theme, tc.brand)
		if err != nil {
			t.Fatalf("ColorFor(%s, %s, %s): %v", tc.path, tc.theme, tc.brand, err)
		}
		if got != tc.want {
			t.Errorf("ColorFor(%s, %s, %s) = %s, want %s", tc.path, tc.theme, tc.brand, got, tc.want)
		}
	}
}

func TestRealContractChartPaletteIsGrouped(t *testing.T) {
	doc, err := Load(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, issues := Build(doc)
	if len(issues) > 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	if _, ok := model.Values["primitives.color.violet.400"]; ok {
		t.Error("primitives.color.violet must live under primitives.color.chart")
	}
	for _, name := range []string{"violet", "cyan", "pink", "gray", "green"} {
		if _, ok := model.Values["primitives.color.chart."+name+".600"]; !ok {
			t.Errorf("primitives.color.chart.%s.600 is missing", name)
		}
	}
	for _, path := range []string{"semantics.color.chart.4", "semantics.color.chart.5", "semantics.color.chart.6", "semantics.color.chart.7", "semantics.color.chart.8"} {
		value, ok := model.Values[path]
		if !ok {
			t.Errorf("%s is missing", path)
			continue
		}
		ref, ok := Ref(value.Value)
		if !ok || !strings.HasPrefix(ref, "primitives.color.chart.") {
			t.Errorf("%s = %v, want primitives.color.chart.*", path, value.Value)
		}
	}
}

func TestRealContractVocabularyDeclaresNewProperties(t *testing.T) {
	doc, err := Load(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	model, issues := Build(doc)
	if len(issues) > 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
	for _, name := range []string{"aspect-ratio", "object-fit", "font-variant-numeric", "line-clamp", "user-select", "overflow-wrap", "grid-column", "flex-grow", "outline-style", "caret-color", "resize", "text-wrap", "hyphens", "transition-property"} {
		prop, ok := model.Doc.Vocabulary.Properties[name]
		if !ok {
			t.Errorf("vocabulary.properties.%s is missing", name)
			continue
		}
		if prop.CSS == "" {
			t.Errorf("vocabulary.properties.%s.css is empty", name)
		}
	}
	for _, name := range []string{"placeholder", "focus-within", "read-only", "required", "indeterminate", "drag-over"} {
		if _, ok := model.Doc.Vocabulary.States[name]; !ok {
			t.Errorf("vocabulary.states.%s is missing", name)
		}
	}
}
