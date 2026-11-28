package styles

import (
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
		"semantic.color.text.default": "--color-text-default",
		"color.brand.600":             "--palette-brand-600",
		"space.2":                     "--spacing-2",
		"radius.card":                 "--radius-card",
		"motion.easing.standard":      "--ease-standard",
		"breakpoint.2xl":              "--breakpoint-2xl",
		"custom.group":                "--custom-group",
	}
	for path, want := range cases {
		if got := CSSVar(path); got != want {
			t.Errorf("CSSVar(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestBuildResolvesThemesAndRejectsPrimitiveAlias(t *testing.T) {
	doc := &Doc{
		ID: "meta.styles",
		Primitives: map[string]any{
			"color": map[string]any{
				"$type": "color",
				"neutral": map[string]any{
					"0":   map[string]any{"$value": "#ffffff"},
					"900": map[string]any{"$value": "#0f172a"},
				},
				"brand": map[string]any{"$value": "{color.neutral.0}"},
			},
		},
		Semantic: map[string]any{
			"color": map[string]any{
				"$type": "color",
				"text": map[string]any{
					"default": map[string]any{"$value": "{color.neutral.900}"},
				},
			},
		},
		Themes: map[string]any{
			"default": "light",
			"light":   map[string]any{"overrides": map[string]any{}},
			"dark": map[string]any{"overrides": map[string]any{
				"semantic.color.text.default": "{color.neutral.0}",
			}},
		},
	}
	model, issues := Build(doc)
	if len(issues) != 1 || issues[0].Rule != "style-ref" || !strings.Contains(issues[0].Message, "primitive") {
		t.Fatalf("primitive alias issue = %+v", issues)
	}
	light, err := model.Color("semantic.color.text.default", "light")
	if err != nil || light != "#0f172a" {
		t.Fatalf("light text = %q, %v", light, err)
	}
	dark, err := model.Color("semantic.color.text.default", "dark")
	if err != nil || dark != "#ffffff" {
		t.Fatalf("dark text = %q, %v", dark, err)
	}
}

func TestLoadPreservesWidgetGroupOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "_styles.yaml")
	body := `id: meta.styles
summary: test
sources: [test]
primitives: {}
semantic: {}
themes: {}
widgets:
  $description: test
  layout: {}
  page: {}
texts: {}
controls: {}
renders: {}
a11y: {}
rules: []
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(doc.WidgetGroupOrder, ","), "layout,page"; got != want {
		t.Fatalf("WidgetGroupOrder = %q, want %q", got, want)
	}
}

func TestLoadPreservesWidgetMemberOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "_styles.yaml")
	body := `id: meta.styles
summary: test
sources: [test]
primitives: {}
semantic: {}
themes: {}
widgets:
  layout:
    flex: {}
    grid: {}
  page:
    page: {}
texts:
  body: {}
  display: {}
controls:
  input: {}
  textarea: {}
renders:
  text: {}
  badge: {}
a11y: {}
rules: []
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(doc.WidgetOrder["layout"], ","), "flex,grid"; got != want {
		t.Fatalf("WidgetOrder[layout] = %q, want %q", got, want)
	}
	for section, want := range map[string]string{
		"texts":    "body,display",
		"controls": "input,textarea",
		"renders":  "text,badge",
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

func TestRealContractSectionOrder(t *testing.T) {
	doc, err := Load(filepath.Join("..", "..", "..", "..", "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for section, want := range map[string]string{
		"texts":    "display,heading-1,heading-2,heading-3,body,body-sm,label,caption,code,button",
		"controls": "input,textarea,select,checkbox,radio,slider,rate,transfer,upload",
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
