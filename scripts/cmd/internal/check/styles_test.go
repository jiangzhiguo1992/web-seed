package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// styleTestRoot 复制真实 _widgets.yaml / _styles.yaml / feature.pages meta 到临时根。
// 真实契约保证测试夹具与线上契约同步；变异由每个用例自己改一行。
func styleTestRoot(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	for _, name := range []string{"_widgets.yaml", "_styles.yaml"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", name))
		if err != nil {
			t.Fatal(err)
		}
		writeCapFile(t, root, "contracts/_meta/"+name, string(b))
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return root, string(b)
}

func runStyleCheck(t *testing.T, root string) string {
	t.Helper()
	c := &Checker{root: root}
	c.checkStyles()
	return strings.Join(c.errs, "\n")
}

func mutateStyles(t *testing.T, root, body, old, new string) {
	t.Helper()
	if count := strings.Count(body, old); count != 1 {
		t.Fatalf("fixture fragment appears %d times, want 1: %q", count, old)
	}
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", strings.Replace(body, old, new, 1))
}

func TestStyleRegistryCoversCommonControls(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Controls      map[string]any `yaml:"controls"`
		FieldControls []struct {
			Widget  string `yaml:"widget"`
			Control string `yaml:"control"`
		} `yaml:"field_controls"`
		FieldRenders map[string]any `yaml:"field_renders"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"input", "textarea", "select", "checkbox", "radio", "slider", "rate", "transfer", "upload"} {
		if _, ok := doc.Controls[name]; !ok {
			t.Errorf("controls.%s is missing", name)
		}
	}
	mapping := map[string]string{}
	for _, item := range doc.FieldControls {
		mapping[item.Widget] = item.Control
	}
	want := map[string]string{
		"cascader":       "select",
		"tree-select":    "select",
		"checkbox-group": "checkbox",
		"radio-group":    "radio",
		"slider":         "slider",
		"rate":           "rate",
		"transfer":       "transfer",
		"upload":         "upload",
	}
	for widget, control := range want {
		if mapping[widget] != control {
			t.Errorf("field_controls[%s] = %q, want %q", widget, mapping[widget], control)
		}
	}
	for _, name := range []string{"text", "badge", "code", "heading", "relative_time", "link", "date", "boolean", "image"} {
		if _, ok := doc.FieldRenders[name]; !ok {
			t.Errorf("field_renders.%s is missing", name)
		}
	}
}

func TestCheckStylesRealContract(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if errs := runStyleCheck(t, root); errs != "" {
		t.Fatalf("real style contract failed:\n%s", errs)
	}
}

func TestCheckStylesRegistry(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "id: meta.styles\n", "id: meta.stylesx\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-registry]") || !strings.Contains(errs, "meta.styles") {
		t.Fatalf("registry id not reported:\n%s", errs)
	}
}

func TestCheckStylesUnknownTokenAlias(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `canvas: { $value: "{color.neutral.50}" }`, `canvas: { $value: "{color.neutral.9999}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-ref]") || !strings.Contains(errs, "color.neutral.9999") {
		t.Fatalf("unknown alias not reported:\n%s", errs)
	}
}

func TestCheckStylesReferenceCycle(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `canvas: { $value: "{color.neutral.50}" }`, `canvas: { $value: "{semantic.color.surface.canvas}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-ref]") || !strings.Contains(errs, "reference cycle") {
		t.Fatalf("cycle not reported:\n%s", errs)
	}
}

func TestCheckStylesDimensionRequiresUnit(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `xs: { $value: "0.75rem" }`, `xs: { $value: "12" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-token]") || !strings.Contains(errs, "dimension") {
		t.Fatalf("unitless dimension not reported:\n%s", errs)
	}
}

func TestCheckStylesThemeRejectsUnknownToken(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		`      semantic.color.surface.raised: "{color.neutral.800}"`,
		`      semantic.color.surface.raisedx: "{color.neutral.800}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-theme]") || !strings.Contains(errs, "unknown token") {
		t.Fatalf("unknown theme override not reported:\n%s", errs)
	}
}

func TestCheckStylesContrastGate(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		`      semantic.color.text.default: "{color.neutral.900}"`,
		`      semantic.color.text.default: "{color.neutral.300}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-contrast]") || !strings.Contains(errs, "below") {
		t.Fatalf("contrast failure not reported:\n%s", errs)
	}
}

func TestCheckStylesTargetSizeGate(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `target_size: "{size.target.min}"`, `target_size: "{space.2}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-a11y]") || !strings.Contains(errs, "24px") {
		t.Fatalf("target size failure not reported:\n%s", errs)
	}
}

func TestCheckStylesVariantCoverage(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "\n      ghost:\n        $description: \"无背景按钮。\"\n", "\n      ghostx:\n        $description: \"无背景按钮。\"\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "variants") {
		t.Fatalf("variant mismatch not reported:\n%s", errs)
	}
}

func TestCheckStylesFieldControlCoverage(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "  - { widget: hidden, control: none }\n", "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `"hidden"`) {
		t.Fatalf("missing field control not reported:\n%s", errs)
	}
}

func TestCheckStylesFieldRenderCoverage(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "\n  badge:\n    $description: \"状态徽标。\"", "\n  badgex:\n    $description: \"状态徽标。\"")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `"badge"`) {
		t.Fatalf("missing field render not reported:\n%s", errs)
	}
}

func TestCheckStylesPartSelector(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `selector: "tbody tr"`, `selector: "tbody tr { color: red }"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-part]") || !strings.Contains(errs, "selector") {
		t.Fatalf("unsafe part selector not reported:\n%s", errs)
	}
}

func TestCheckStylesRequiredStateCoverage(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "    required_states: [hover, focus-visible]\n", "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "required state") {
		t.Fatalf("required state not reported:\n%s", errs)
	}
}

func TestCheckStyleSelectionSource(t *testing.T) {
	root, _ := styleTestRoot(t)
	copyMeta(t, root, "feature.styles")
	writeCapFile(t, root, "contracts/features/styles.yaml", `id: feature.styles
summary: "fixture"
schema_version: 1
stability: draft
do_not: ["fixture"]
source: contracts/_meta/other.yaml
themes: [light]
widgets: [page]
controls: [input]
field_renders: [text]
text_styles: [body]
tokens:
  primitives: [font.family.sans]
  semantic: [semantic.color.surface.canvas]
`)
	c := &Checker{root: root}
	c.checkStyleSelection()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[style-select-source]") {
		t.Fatalf("source violation not reported:\n%s", errs)
	}
}

func TestCheckStyleSelectionExists(t *testing.T) {
	root, _ := styleTestRoot(t)
	copyMeta(t, root, "feature.styles")
	writeCapFile(t, root, "contracts/features/styles.yaml", `id: feature.styles
summary: "fixture"
schema_version: 1
stability: draft
do_not: ["fixture"]
source: contracts/_meta/_styles.yaml
themes: [light]
widgets: [page]
controls: [input]
field_renders: [text]
text_styles: [body]
tokens:
  primitives: [color.not_exist]
  semantic: [semantic.color.surface.canvas]
`)
	c := &Checker{root: root}
	c.checkStyleSelection()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[style-select-exists]") {
		t.Fatalf("exists violation not reported:\n%s", errs)
	}
}

func TestCheckStyleSelectionBaseline(t *testing.T) {
	root, _ := styleTestRoot(t)
	copyMeta(t, root, "feature.styles")
	writeCapFile(t, root, "contracts/features/styles.yaml", `id: feature.styles
summary: "fixture"
schema_version: 1
stability: draft
do_not: ["fixture"]
source: contracts/_meta/_styles.yaml
themes: [light]
widgets: [page]
controls: [input]
field_renders: [text]
text_styles: [body]
tokens:
  primitives: [color.neutral.0]
  semantic: [semantic.color.surface.canvas]
`)
	c := &Checker{root: root}
	c.checkStyleSelection()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[style-select-baseline]") {
		t.Fatalf("baseline violation not reported:\n%s", errs)
	}
}

func TestCheckStyleSelectionUnused(t *testing.T) {
	root, _ := styleTestRoot(t)
	copyMeta(t, root, "feature.styles")
	writeCapFile(t, root, "contracts/features/styles.yaml", `id: feature.styles
summary: "fixture"
schema_version: 1
stability: draft
do_not: ["fixture"]
source: contracts/_meta/_styles.yaml
themes: [light]
widgets: [page]
controls: [input]
field_renders: [text]
text_styles: [body]
tokens:
  primitives: [color.amber.100]
  semantic: [semantic.color.surface.canvas]
`)
	c := &Checker{root: root}
	c.checkStyleSelection()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[style-select-unused]") {
		t.Fatalf("unused violation not reported:\n%s", errs)
	}
}

func TestCheckStyleSelectionClosure(t *testing.T) {
	root, _ := styleTestRoot(t)
	copyMeta(t, root, "feature.styles")
	writeCapFile(t, root, "contracts/features/pages/x.yaml", `id: feature.pages.x
summary: "fixture"
schema_version: 1
stability: draft
do_not: ["fixture"]
page: x
route: null
ui:
  widgets:
    - { id: root, widget: page }
    - { id: btn, widget: button, variant: primary }
`)
	writeCapFile(t, root, "contracts/features/styles.yaml", `id: feature.styles
summary: "fixture"
schema_version: 1
stability: draft
do_not: ["fixture"]
source: contracts/_meta/_styles.yaml
themes: [light]
widgets: [page]
controls: [input]
field_renders: [text]
text_styles: [body]
tokens:
  primitives: [font.family.sans]
  semantic: [semantic.color.surface.canvas]
`)
	c := &Checker{root: root}
	c.checkStyleSelection()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[style-select-closure]") {
		t.Fatalf("closure violation not reported:\n%s", errs)
	}
}
