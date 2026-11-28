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
		Texts    map[string]any `yaml:"texts"`
		Controls map[string]any `yaml:"controls"`
		Renders  map[string]any `yaml:"renders"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"input", "textarea", "select", "checkbox", "radio", "slider", "rate", "transfer", "upload"} {
		if _, ok := doc.Controls[name]; !ok {
			t.Errorf("controls.%s is missing", name)
		}
	}
	applies := map[string]string{}
	for _, name := range []string{"input", "textarea", "select", "checkbox", "radio", "slider", "rate", "transfer", "upload"} {
		node, ok := doc.Controls[name].(map[string]any)
		if !ok {
			t.Fatalf("controls.%s is not a mapping", name)
		}
		for _, item := range node["applies_to"].([]any) {
			applies[item.(string)] = "controls." + name
		}
	}
	want := map[string]string{
		"cascader":       "controls.select",
		"tree-select":    "controls.select",
		"checkbox-group": "controls.checkbox",
		"radio-group":    "controls.radio",
		"slider":         "controls.slider",
		"rate":           "controls.rate",
		"transfer":       "controls.transfer",
		"upload":         "controls.upload",
	}
	for widget, control := range want {
		if applies[widget] != control {
			t.Errorf("control applies_to[%s] = %q, want %q", widget, applies[widget], control)
		}
	}
	for _, name := range []string{"text", "badge", "code", "heading", "relative_time", "link", "date", "boolean", "image"} {
		if _, ok := doc.Renders[name]; !ok {
			t.Errorf("renders.%s is missing", name)
		}
	}
	for _, name := range []string{"display", "heading-1", "body", "body-sm", "label", "caption", "code", "button"} {
		if _, ok := doc.Texts[name]; !ok {
			t.Errorf("texts.%s is missing", name)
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
	mutateStyles(t, root, body, "\n        ghost:\n          $description: \"无背景按钮。\"\n", "\n        ghostx:\n          $description: \"无背景按钮。\"\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "variants") {
		t.Fatalf("variant mismatch not reported:\n%s", errs)
	}
}

func TestCheckStylesFieldControlCoverage(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "    applies_to: [ text, string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n", "    applies_to: [ string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `"text" has no control mapping`) {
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
	mutateStyles(t, root, body, "      required_states: [hover, focus-visible]\n", "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "required state") {
		t.Fatalf("required state not reported:\n%s", errs)
	}
}

func TestStyleCoverageRequiresWidgetStyles(t *testing.T) {
	root, _ := styleTestRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(b), "        styles:\n          recipe: widgets.page\n", "        styles:\n          recipe: missing\n", 1)
	if body == string(b) {
		t.Fatal("page styles fixture not found")
	}
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", body)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `must be "widgets.page"`) {
		t.Fatalf("missing recipe not reported:\n%s", errs)
	}
}

func TestStyleTokenUsageIgnoresThemeOverrides(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		"        background: \"{semantic.color.surface.raised}\"",
		"        background: \"{semantic.color.surface.overlay}\"")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-token-usage]") || !strings.Contains(errs, "semantic.color.surface.raised") {
		t.Fatalf("theme-only token not reported:\n%s", errs)
	}
}

func TestStyleTokenUsageReportsUnusedToken(t *testing.T) {
	root, body := styleTestRoot(t)
	old := "    $description: \"主题角色；值只能是引用。页面与 recipe 只能消费这一层。\"\n"
	if strings.Count(body, old) != 1 {
		t.Fatalf("semantic fixture appears %d times, want 1", strings.Count(body, old))
	}
	replacement := old + "    unused: { $value: \"{color.neutral.0}\" }\n"
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", strings.Replace(body, old, replacement, 1))
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-token-usage]") || !strings.Contains(errs, "semantic.color.unused") {
		t.Fatalf("unused token not reported:\n%s", errs)
	}
}

func mutateWidgetStyles(t *testing.T, root, old, new string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(b)
	if count := strings.Count(body, old); count != 1 {
		t.Fatalf("widget styles fixture appears %d times, want 1: %q", count, old)
	}
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", strings.Replace(body, old, new, 1))
}

func TestStyleCoverageRejectsMetaStyleName(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgetStyles(t, root,
		"        styles:\n          recipe: widgets.page\n          texts: [ texts.display, texts.body ]\n",
		"        styles:\n          recipe: widgets.page\n          texts: [ \"$description\" ]\n",
	)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "references invalid texts \"$description\"") {
		t.Fatalf("meta style name not reported:\n%s", errs)
	}
}

func TestStyleCoverageRejectsDuplicateStyleRef(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgetStyles(t, root,
		"        styles:\n          recipe: widgets.page\n          texts: [ texts.display, texts.body ]\n",
		"        styles:\n          recipe: widgets.page\n          texts: [ texts.body, texts.body ]\n",
	)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "duplicates texts \"texts.body\"") {
		t.Fatalf("duplicate style ref not reported:\n%s", errs)
	}
}

func TestStyleCoverageRejectsDuplicateControlRef(t *testing.T) {
	root, _ := styleTestRoot(t)
	old := "        styles:\n          recipe: widgets.form\n          texts: [ texts.label, texts.body-sm ]\n          field:\n            controls: [ controls.input, controls.textarea, controls.select, controls.checkbox, controls.radio, controls.slider, controls.rate, controls.transfer, controls.upload ]\n"
	newBody := "        styles:\n          recipe: widgets.form\n          texts: [ texts.label, texts.body-sm ]\n          field:\n            controls: [ controls.input, controls.input, controls.select, controls.checkbox, controls.radio, controls.slider, controls.rate, controls.transfer, controls.upload ]\n"
	mutateWidgetStyles(t, root, old, newBody)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "duplicates controls \"controls.input\"") {
		t.Fatalf("duplicate control ref not reported:\n%s", errs)
	}
}

func TestStyleCoverageRejectsMetaRecipe(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgetStyles(t, root,
		"        styles:\n          recipe: widgets.page\n",
		"        styles:\n          recipe: \"$description\"\n",
	)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `must be "widgets.page"`) {
		t.Fatalf("meta recipe not reported:\n%s", errs)
	}
}

func TestControlRequiresAppliesTo(t *testing.T) {
	root, body := styleTestRoot(t)
	old := "    applies_to: [ text, string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n"
	if strings.Count(body, old) != 1 {
		t.Fatalf("control applies_to fixture appears %d times, want 1", strings.Count(body, old))
	}
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", strings.Replace(body, old, "", 1))
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "missing applies_to") {
		t.Fatalf("missing applies_to not reported:\n%s", errs)
	}
}

func TestStyleWidgetsRejectMissingRecipe(t *testing.T) {
	root, _ := styleTestRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(b), "      - name: splitter\n", "      - name: splitterx\n", 1)
	if body == string(b) {
		t.Fatal("splitter fixture not found")
	}
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", body)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "widgets.layout.splitterx: recipe is missing") {
		t.Fatalf("missing widget recipe not reported:\n%s", errs)
	}
}

func TestStyleWidgetsRejectExtraGroup(t *testing.T) {
	root, body := styleTestRoot(t)
	old := "widgets:\n  $description: \"widget 配方；分组与顺序必须与 _widgets.yaml 的 groups 完全一致。\"\n"
	if strings.Count(body, old) != 1 {
		t.Fatalf("widgets fixture appears %d times, want 1", strings.Count(body, old))
	}
	extra := old + "  unknown:\n    $description: \"fixture\"\n"
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", strings.Replace(body, old, extra, 1))
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "unknown group") {
		t.Fatalf("extra widget group not reported:\n%s", errs)
	}
}
