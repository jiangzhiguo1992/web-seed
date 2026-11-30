package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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

// mutateWidgets 修改夹具中的 _widgets.yaml；用于验证 effect 与样式承载的联动。
func mutateWidgets(t *testing.T, root, old, new string) {
	t.Helper()
	path := filepath.Join(root, "contracts/_meta/_widgets.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(b), old); count != 1 {
		t.Fatalf("fixture fragment appears %d times, want 1: %q", count, old)
	}
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", strings.Replace(string(b), old, new, 1))
}

func TestStyleRegistryCoversCommonControls(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Semantics struct {
			Typography map[string]any `yaml:"typography"`
		} `yaml:"semantics"`
		Commons struct {
			Controls map[string]any `yaml:"controls"`
			Renders  map[string]any `yaml:"renders"`
		} `yaml:"commons"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"input", "textarea", "select", "combobox", "color", "otp", "checkbox", "radio", "slider", "rate", "transfer", "upload"} {
		if _, ok := doc.Commons.Controls[name]; !ok {
			t.Errorf("commons.controls.%s is missing", name)
		}
	}
	applies := map[string]string{}
	for _, name := range []string{"input", "textarea", "select", "combobox", "color", "otp", "checkbox", "radio", "slider", "rate", "transfer", "upload"} {
		node, ok := doc.Commons.Controls[name].(map[string]any)
		if !ok {
			t.Fatalf("commons.controls.%s is not a mapping", name)
		}
		for _, item := range node["applies_to"].([]any) {
			applies[item.(string)] = "commons.controls." + name
		}
	}
	want := map[string]string{
		"cascader":       "commons.controls.select",
		"tree-select":    "commons.controls.select",
		"combobox":       "commons.controls.combobox",
		"autocomplete":   "commons.controls.combobox",
		"color":          "commons.controls.color",
		"otp":            "commons.controls.otp",
		"checkbox-group": "commons.controls.checkbox",
		"radio-group":    "commons.controls.radio",
		"slider":         "commons.controls.slider",
		"rate":           "commons.controls.rate",
		"transfer":       "commons.controls.transfer",
		"upload":         "commons.controls.upload",
	}
	for widget, control := range want {
		if applies[widget] != control {
			t.Errorf("control applies_to[%s] = %q, want %q", widget, applies[widget], control)
		}
	}
	for _, name := range []string{"text", "badge", "code", "heading", "relative_time", "link", "date", "boolean", "image"} {
		if _, ok := doc.Commons.Renders[name]; !ok {
			t.Errorf("commons.renders.%s is missing", name)
		}
	}
	for _, name := range []string{"display", "heading-1", "body", "body-sm", "label", "caption", "code", "button"} {
		if _, ok := doc.Semantics.Typography[name]; !ok {
			t.Errorf("semantics.typography.%s is missing", name)
		}
	}
}

func TestStyleRecipesOnlyReferenceInternalLayers(t *testing.T) {
	if styleInternalRef("themes.light") {
		t.Fatal("themes must not be a recipe reference layer")
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Widgets map[string]any `yaml:"widgets"`
		Commons struct {
			Controls map[string]any `yaml:"controls"`
			Renders  map[string]any `yaml:"renders"`
		} `yaml:"commons"`
		A11y map[string]any `yaml:"a11y"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	refRe := regexp.MustCompile(`^\{([a-z0-9_.-]+)\}$`)
	var walk func(path string, node any)
	walk = func(path string, node any) {
		switch value := node.(type) {
		case string:
			match := refRe.FindStringSubmatch(value)
			if match == nil {
				return
			}
			if !styleInternalRef(match[1]) {
				t.Errorf("%s: recipe reference %q must be a contract-internal layer", path, match[1])
			}
		case map[string]any:
			for key, child := range value {
				walk(path+"."+key, child)
			}
		case []any:
			for i, child := range value {
				walk(fmt.Sprintf("%s[%d]", path, i), child)
			}
		}
	}
	for section, node := range map[string]any{
		"widgets": doc.Widgets,
		"commons": doc.Commons,
		"a11y":    doc.A11y,
	} {
		walk(section, node)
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
	mutateStyles(t, root, body, `canvas: { $value: "{primitives.color.neutral.50}" }`, `canvas: { $value: "{primitives.color.neutral.9999}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-ref]") || !strings.Contains(errs, "primitives.color.neutral.9999") {
		t.Fatalf("unknown alias not reported:\n%s", errs)
	}
}

func TestCheckStylesRecipeRejectsThemeReference(t *testing.T) {
	root, body := styleTestRoot(t)
	old := `        min-width: "{primitives.size.container.toast}"`
	newBody := `        min-width: "{themes.light}"`
	mutateStyles(t, root, body, old, newBody)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-ref]") || !strings.Contains(errs, "themes") {
		t.Fatalf("theme recipe reference not reported:\n%s", errs)
	}
}

func TestCheckStylesRecipeAllowsInternalPrimitiveReference(t *testing.T) {
	root, body := styleTestRoot(t)
	old := "        min-height: \"{primitives.size.full}\"\n        background: \"{semantics.color.surface.canvas}\""
	newBody := "        min-height: \"{primitives.size.full}\"\n        background: \"{primitives.color.neutral.50}\""
	mutateStyles(t, root, body, old, newBody)
	errs := runStyleCheck(t, root)
	if strings.Contains(errs, "[style-ref]") {
		t.Fatalf("internal primitive recipe reference must be allowed:\n%s", errs)
	}
}

func TestCheckStylesPrimitivesRejectAlias(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `      sm: { $value: "0.875rem" }`, `      sm: { $value: "{primitives.font.size.base}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-ref]") || !strings.Contains(errs, "value must contain a literal") {
		t.Fatalf("scale alias not reported:\n%s", errs)
	}
}

func TestStyleTypographyRejectsNonFontScale(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `      font-size: "{semantics.text.size.display}"`, `      font-size: "{primitives.space.4}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-semantics]") || !strings.Contains(errs, "typography values must reference semantics.text.* or primitives.font.*") {
		t.Fatalf("typography foreign scale not reported:\n%s", errs)
	}
}

func TestStyleStatesCoverRekaAttributes(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts/_meta/_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vocabulary struct {
			States map[string]struct {
				Selector string `yaml:"selector"`
			} `yaml:"states"`
		} `yaml:"vocabularies"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for state, want := range map[string]string{
		"highlighted":   "[data-highlighted]",
		"disabled":      "[data-disabled]",
		"checked":       `[data-state="checked"]`,
		"indeterminate": `[data-state="indeterminate"]`,
		"placeholder":   "[data-placeholder]",
	} {
		if !strings.Contains(doc.Vocabulary.States[state].Selector, want) {
			t.Errorf("state %s selector %q is missing %s", state, doc.Vocabulary.States[state].Selector, want)
		}
	}
}

func TestCheckStylesSemanticsRejectsForeignReference(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `inline: { $value: "{primitives.space.2}" }`, `inline: { $value: "{semantics.space.card}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-semantics]") || !strings.Contains(errs, "primitives.space") {
		t.Fatalf("semantics non-primitive reference not reported:\n%s", errs)
	}
}

func TestCheckStylesBrandReferenceMustUseVirtualStop(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `        fg: { $value: "{brand.primary.on}" }`, `        fg: { $value: "{brand.primary.600}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-semantics]") || !strings.Contains(errs, "brand.<slot>.<virtual-stop>") {
		t.Fatalf("concrete brand ramp reference not reported:\n%s", errs)
	}
}

func TestCheckStylesThemeRejectsBrandOverride(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		`      semantics.color.surface.raised: "{primitives.color.neutral.800}"`,
		`      semantics.color.action.primary.bg: "{primitives.color.neutral.800}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-semantics]") || !strings.Contains(errs, "brand-derived role must use brand_stops") {
		t.Fatalf("brand theme override not reported:\n%s", errs)
	}
}

func TestCheckStylesReferenceCycle(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `canvas: { $value: "{primitives.color.neutral.50}" }`, `canvas: { $value: "{semantics.color.surface.canvas}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-ref]") || !strings.Contains(errs, "reference cycle") {
		t.Fatalf("cycle not reported:\n%s", errs)
	}
}

func TestCheckStylesDimensionRequiresUnit(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `xs: { $value: "0.75rem" }`, `xs: { $value: "12" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-primitives]") || !strings.Contains(errs, "dimension") {
		t.Fatalf("unitless dimension not reported:\n%s", errs)
	}
}

func TestCheckStylesThemeRejectsUnknownValue(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		`      semantics.color.surface.raised: "{primitives.color.neutral.800}"`,
		`      semantics.color.surface.raisedx: "{primitives.color.neutral.800}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-theme]") || !strings.Contains(errs, "unknown value") {
		t.Fatalf("unknown theme override not reported:\n%s", errs)
	}
}

func TestCheckStylesContrastGate(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		`      semantics.color.text.default: "{primitives.color.neutral.100}"`,
		`      semantics.color.text.default: "{primitives.color.neutral.900}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-contrast]") || !strings.Contains(errs, "below") {
		t.Fatalf("contrast failure not reported:\n%s", errs)
	}
}

func TestCheckStylesTargetSizeGate(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `target_size: "{primitives.size.target.min}"`, `target_size: "{semantics.space.card}"`)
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

func TestCheckStylesVariantRequiresProperties(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "        list:\n          $description: \"列表页。\"\n          properties: { }\n", "        list:\n          $description: \"列表页。\"\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-variant]") || !strings.Contains(errs, "missing properties") {
		t.Fatalf("missing variant properties not reported:\n%s", errs)
	}
}

func TestCheckStylesStyleVariantRequiresStyles(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "        row:\n          $description: \"水平排列（row 别名）。\"\n          properties:\n            $description: \"row 变体的默认属性。\"\n            flex-direction: row\n            align-items: center\n", "        row:\n          $description: \"水平排列（row 别名）。\"\n          properties: { }\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-variant]") || !strings.Contains(errs, "no properties or states") {
		t.Fatalf("empty style variant not reported:\n%s", errs)
	}
}

func TestCheckStylesBehaviorVariantMustBeMarked(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "- { name: line, effect: behavior, description: \"折线图\" }", "- { name: line, description: \"折线图\" }")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-variant]") || !strings.Contains(errs, "chart") {
		t.Fatalf("unmarked behavior variant not reported:\n%s", errs)
	}
}

func TestWidgetVariantEffectMustBeKnown(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "- { name: not_found, effect: behavior, description: \"未找到状态\" }", "- { name: not_found, effect: visual, description: \"未找到状态\" }")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[page-widget-registry]") || !strings.Contains(errs, "must be style or behavior") {
		t.Fatalf("unknown effect not reported:\n%s", errs)
	}
}

func TestCheckStylesFieldControlCoverage(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "      applies_to: [ text, string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n", "      applies_to: [ string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `"text" has no control mapping`) {
		t.Fatalf("missing field control not reported:\n%s", errs)
	}
}

func TestCheckStylesFieldRenderCoverage(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "\n    badge:\n      $description: \"状态徽标。\"", "\n    badgex:\n      $description: \"状态徽标。\"")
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

func TestCheckStylesWidgetSizeRequiresRecipeSizes(t *testing.T) {
	root, _ := styleTestRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	old := `          - { name: density, type: _types.basics.string, required: false, enum: [ sm, md, lg ], default: md, description: "行密度；sm/md/lg 对应 size.row.*" }`
	if strings.Count(string(b), old) != 1 {
		t.Fatalf("table density fixture appears %d times, want 1", strings.Count(string(b), old))
	}
	body := strings.Replace(string(b), old, old+"\n          - { name: size, type: _types.basics.string, required: false, enum: [sm], description: \"测试尺寸\" }", 1)
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", body)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "props.size.enum requires recipe.sizes") {
		t.Fatalf("size prop without recipe sizes not reported:\n%s", errs)
	}
}

func TestCheckStylesDensityEnumCoversPartSizes(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, `- { name: density, type: _types.basics.string, required: false, enum: [ sm, md, lg ], default: md, description: "行密度；sm/md/lg 对应 size.row.*" }`, `- { name: density, type: _types.basics.string, required: false, enum: [ sm, md ], default: md, description: "行密度；sm/md/lg 对应 size.row.*" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, `recipe size "lg" is missing from props.density.enum`) {
		t.Fatalf("density enum gap not reported:\n%s", errs)
	}
}

func TestCheckStylesPartSizesCoverDensityEnum(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "            lg:\n              $description: \"宽松行高。\"\n              height: \"{primitives.size.row.lg}\"\n", "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, `props.density.enum "lg" is missing from recipe sizes`) {
		t.Fatalf("part size gap not reported:\n%s", errs)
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

func TestStyleRoleUsageIgnoresThemeOverrides(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		"        background: \"{semantics.color.surface.raised}\"",
		"        background: \"{semantics.color.surface.overlay}\"")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-role-usage]") || !strings.Contains(errs, "semantics.color.surface.raised") {
		t.Fatalf("theme-only role not reported:\n%s", errs)
	}
}

func TestStyleRoleUsageReportsUnusedValue(t *testing.T) {
	root, body := styleTestRoot(t)
	old := "  color:\n    $type: color\n    $description: \"语义颜色角色；固定角色引用 primitives.color.*，品牌角色引用 brand.<槽位>.*。配方与生成器只消费这一层。\"\n"
	if strings.Count(body, old) != 1 {
		t.Fatalf("role fixture appears %d times, want 1", strings.Count(body, old))
	}
	replacement := old + "    unused: { $value: \"{primitives.color.neutral.0}\" }\n"
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", strings.Replace(body, old, replacement, 1))
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-role-usage]") || !strings.Contains(errs, "semantics.color.unused") {
		t.Fatalf("unused role not reported:\n%s", errs)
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
		"        styles:\n          recipe: widgets.page\n          texts: [ semantics.typography.display, semantics.typography.body ]\n",
		"        styles:\n          recipe: widgets.page\n          texts: [ \"$description\" ]\n",
	)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "references invalid semantics.typography \"$description\"") {
		t.Fatalf("meta style name not reported:\n%s", errs)
	}
}

func TestStyleCoverageRejectsDuplicateStyleRef(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgetStyles(t, root,
		"        styles:\n          recipe: widgets.page\n          texts: [ semantics.typography.display, semantics.typography.body ]\n",
		"        styles:\n          recipe: widgets.page\n          texts: [ semantics.typography.body, semantics.typography.body ]\n",
	)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "duplicates semantics.typography \"semantics.typography.body\"") {
		t.Fatalf("duplicate style ref not reported:\n%s", errs)
	}
}

func TestStyleCoverageRejectsDuplicateControlRef(t *testing.T) {
	root, _ := styleTestRoot(t)
	old := "        styles:\n          recipe: widgets.form\n          texts: [ semantics.typography.label, semantics.typography.body-sm ]\n          field:\n            controls: [ commons.controls.input, commons.controls.textarea, commons.controls.select, commons.controls.combobox, commons.controls.color, commons.controls.otp, commons.controls.checkbox, commons.controls.radio, commons.controls.slider, commons.controls.rate, commons.controls.transfer, commons.controls.upload ]\n"
	newBody := "        styles:\n          recipe: widgets.form\n          texts: [ semantics.typography.label, semantics.typography.body-sm ]\n          field:\n            controls: [ commons.controls.input, commons.controls.input, commons.controls.select, commons.controls.combobox, commons.controls.color, commons.controls.otp, commons.controls.checkbox, commons.controls.radio, commons.controls.slider, commons.controls.rate, commons.controls.transfer, commons.controls.upload ]\n"
	mutateWidgetStyles(t, root, old, newBody)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "duplicates commons.controls \"commons.controls.input\"") {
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
	old := "      applies_to: [ text, string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n"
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

func TestCheckStylesNonDefaultThemeMustCoverAllRoles(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		"      semantics.color.text.info: \"{primitives.color.sky.400}\"\n", "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-theme]") || !strings.Contains(errs, "missing semantics.color.text.info") {
		t.Fatalf("theme coverage gap not reported:\n%s", errs)
	}
}

func TestCheckStylesResponsiveUnknownBreakpoint(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "      responsive:\n        md:\n", "      responsive:\n        xxl:\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "unknown breakpoint") {
		t.Fatalf("unknown responsive breakpoint not reported:\n%s", errs)
	}
}

func TestCheckStylesBrandRequiresAllStops(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `      "950": { $value: "#0c0a09" }
`, "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-brand]") || !strings.Contains(errs, `missing stop "950"`) {
		t.Fatalf("missing brand stop not reported:\n%s", errs)
	}
}

func TestCheckStylesBrandContrast(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `    link: { $value: "{brand.primary.soft_fg}" }`, `    link: { $value: "{primitives.color.neutral.0}" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-contrast]") || !strings.Contains(errs, "theme light brand") {
		t.Fatalf("brand contrast failure not reported:\n%s", errs)
	}
}

func TestCheckStylesThemeRequiresColorScheme(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "  dark:\n    color_scheme: dark\n", "  dark:\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-theme]") || !strings.Contains(errs, "color_scheme") {
		t.Fatalf("missing color_scheme not reported:\n%s", errs)
	}
}

func TestCheckStylesVocabularyDeclaresProperties(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "    display: { css: display, keywords: [ block, inline-block, flex, inline-flex, grid, table, none ], kind: keyword }\n", "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "not declared in vocabularies.properties") {
		t.Fatalf("missing vocabulary property not reported:\n%s", errs)
	}
}

func TestCheckStylesVocabularySelectorTemplate(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `    hover: { selector: "{base}:hover" }`, `    hover: { selector: ":hover" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-vocabularies]") || !strings.Contains(errs, "{base}") {
		t.Fatalf("invalid state selector not reported:\n%s", errs)
	}
}

func TestCheckStylesVocabularyRejectsStateSelectorInjection(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `hover: { selector: "{base}:hover" }`, `hover: { selector: "{base}:hover, body { color: red }" }`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-vocabularies]") || !strings.Contains(errs, "simple selector list") {
		t.Fatalf("state selector injection not reported:\n%s", errs)
	}
}

func TestCheckStylesVocabularyRejectsPropertyInjection(t *testing.T) {
	root, body := styleTestRoot(t)
	old := `display: { css: display, keywords: [ block, inline-block, flex, inline-flex, grid, table, none ], kind: keyword }`
	newBody := `display: { css: "display; } body { color: red", keywords: [ block, inline-block, flex, inline-flex, grid, table, none ], kind: keyword }`
	mutateStyles(t, root, body, old, newBody)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-vocabularies]") || !strings.Contains(errs, "single CSS property name") {
		t.Fatalf("property name injection not reported:\n%s", errs)
	}
}

func TestCheckStylesVocabularyRejectsValueInjection(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `        "-translate-x-full": "translateX(-100%)"`, `        "-translate-x-full": "translateX(-100%); } body { color: red"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-vocabularies]") || !strings.Contains(errs, "must not contain") {
		t.Fatalf("vocabulary value injection not reported:\n%s", errs)
	}
}

func TestCheckStylesVocabularyEnforcesKind(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, "    opacity: { css: opacity, kind: number }", "    opacity: { css: opacity, kind: duration }")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "expected duration value") {
		t.Fatalf("property kind mismatch not reported:\n%s", errs)
	}
}

func TestCheckStylesVocabularyValueVarsResolve(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `spin: "ui-spin var(--primitive-motion-duration-slower) linear infinite"`, `spin: "ui-spin var(--duration-missing) linear infinite"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "unknown CSS variable") {
		t.Fatalf("unknown vocabulary value variable not reported:\n%s", errs)
	}
}
