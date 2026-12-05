package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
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
	root := filepath.Join("..", "..", "..", "..")
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	controls := doc.FieldControls()
	for _, name := range []string{"input", "textarea", "select", "combobox", "color", "otp", "checkbox", "radio", "slider", "rate", "transfer", "upload", "switch"} {
		if _, ok := controls[name]; !ok {
			t.Errorf("_widgets.input.%s is missing", name)
		}
	}
	applies := map[string]string{}
	for name, raw := range controls {
		node, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("_widgets.input.%s is not a mapping", name)
		}
		for _, item := range node["applies_to"].([]any) {
			applies[item.(string)] = "widgets.input." + name
		}
	}
	want := map[string]string{
		"cascader":       "widgets.input.select",
		"tree-select":    "widgets.input.select",
		"combobox":       "widgets.input.combobox",
		"autocomplete":   "widgets.input.combobox",
		"color":          "widgets.input.color",
		"otp":            "widgets.input.otp",
		"checkbox-group": "widgets.input.checkbox",
		"radio-group":    "widgets.input.radio",
		"slider":         "widgets.input.slider",
		"rate":           "widgets.input.rate",
		"transfer":       "widgets.input.transfer",
		"switch":         "widgets.input.switch",
		"upload":         "widgets.input.upload",
	}
	for widget, control := range want {
		if applies[widget] != control {
			t.Errorf("control applies_to[%s] = %q, want %q", widget, applies[widget], control)
		}
	}
	renders := doc.FieldRenders()
	for _, name := range []string{"text", "badge", "code", "heading", "relative_time", "link", "date", "boolean", "image"} {
		if _, ok := renders[name]; !ok {
			t.Errorf("_widgets.display.%s render is missing", name)
		}
	}
	for _, name := range []string{"display", "heading-1", "body", "body-sm", "label", "caption", "code", "button"} {
		if _, ok := doc.Typography[name]; !ok {
			t.Errorf("semantics.typography.%s is missing", name)
		}
	}
}

func TestStyleRecipesOnlyReferenceInternalLayers(t *testing.T) {
	if styleInternalRef("themes.light") {
		t.Fatal("themes must not be a recipe reference layer")
	}
	root := filepath.Join("..", "..", "..", "..", "contracts/_meta")
	wb, err := os.ReadFile(filepath.Join(root, "_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var widgetsDoc map[string]any
	if err := yaml.Unmarshal(wb, &widgetsDoc); err != nil {
		t.Fatal(err)
	}
	delete(widgetsDoc, "id")
	delete(widgetsDoc, "styles")
	delete(widgetsDoc, "summary")
	sb, err := os.ReadFile(filepath.Join(root, "_styles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var styleDoc struct {
		A11y map[string]any `yaml:"a11y"`
	}
	if err := yaml.Unmarshal(sb, &styleDoc); err != nil {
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
		"widgets": widgetsDoc,
		"a11y":    styleDoc.A11y,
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
	_ = body
	mutateWidgets(t, root, `      min-width: "{primitives.size.container.toast}"`, `      min-width: "{themes.light}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-ref]") || !strings.Contains(errs, "themes") {
		t.Fatalf("theme recipe reference not reported:\n%s", errs)
	}
}

func TestCheckStylesRecipeAllowsInternalPrimitiveReference(t *testing.T) {
	root, body := styleTestRoot(t)
	_ = body
	mutateWidgets(t, root, "      min-height: \"{primitives.size.full}\"\n      background: \"{semantics.color.surface.canvas}\"", "      min-height: \"{primitives.size.full}\"\n      background: \"{primitives.color.neutral.50}\"")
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

func TestCheckStylesVariantRequiresProperties(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "      success:\n        $description: \"成功结果。\"\n        properties:\n          $description: \"success 变体的默认属性。\"\n          foreground: \"{semantics.color.text.success}\"\n", "      success:\n        $description: \"成功结果。\"\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-variant]") || !strings.Contains(errs, "missing properties") {
		t.Fatalf("missing variant properties not reported:\n%s", errs)
	}
}

func TestCheckStylesStyleVariantRequiresStyles(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "        properties:\n          $description: \"row 变体的默认属性。\"\n          flex-direction: row\n          align-items: center\n", "        properties: { }\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-variant]") || !strings.Contains(errs, "no properties or states") {
		t.Fatalf("empty style variant not reported:\n%s", errs)
	}
}

func TestCheckStylesBehaviorVariantMustBeMarked(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "      line:\n        $description: \"折线图\"\n        effect: behavior\n", "      line:\n        $description: \"折线图\"\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-variant]") || !strings.Contains(errs, "missing properties mapping") {
		t.Fatalf("unmarked behavior variant not reported:\n%s", errs)
	}
}

func TestWidgetVariantEffectMustBeKnown(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "      line:\n        $description: \"折线图\"\n        effect: behavior\n", "      line:\n        $description: \"折线图\"\n        effect: visual\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[page-widget-registry]") || !strings.Contains(errs, "must be style or behavior") {
		t.Fatalf("unknown effect not reported:\n%s", errs)
	}
}

func TestCheckStylesFieldControlCoverage(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "    applies_to: [ text, string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n", "    applies_to: [ string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `"text" has no control mapping`) {
		t.Fatalf("missing field control not reported:\n%s", errs)
	}
}

func TestCheckStylesFieldRenderCoverage(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "  badge:\n    $description: \"状态徽标；独立展示组件。\"", "  badgex:\n    $description: \"状态徽标；独立展示组件。\"")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, `"badge"`) {
		t.Fatalf("missing field render not reported:\n%s", errs)
	}
}

func TestCheckStylesPartSelector(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, `selector: '[data-part="row"]'`, `selector: '[data-part="row"] { color: red }'`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-part]") || !strings.Contains(errs, "selector") {
		t.Fatalf("unsafe part selector not reported:\n%s", errs)
	}
}

func TestCheckStylesRequiredStateCoverage(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "    triggers: [ row_click ]\n    required_states:\n      - hover\n      - focus-visible\n", "    triggers: [ row_click ]\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "required state") {
		t.Fatalf("required state not reported:\n%s", errs)
	}
}

func TestStyleRoleUsageIgnoresThemeOverrides(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root,
		"      background: \"{semantics.color.surface.raised}\"",
		"      background: \"{semantics.color.surface.overlay}\"")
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

func TestControlRequiresAppliesTo(t *testing.T) {
	root, _ := styleTestRoot(t)
	path := filepath.Join(root, "contracts/_meta/_widgets.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := "    applies_to: [ text, string, integer, email, password, number, tel, url, date, datetime-local, time, search ]\n"
	if strings.Count(string(b), old) != 1 {
		t.Fatalf("control applies_to fixture appears %d times, want 1", strings.Count(string(b), old))
	}
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", strings.Replace(string(b), old, "", 1))
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "missing applies_to") {
		t.Fatalf("missing applies_to not reported:\n%s", errs)
	}
}

func TestStyleWidgetsRejectExtraGroup(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "layout:\n  $description:", "layoutx:\n  $description:")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-coverage]") || !strings.Contains(errs, "unknown group") {
		t.Fatalf("extra widget group not reported:\n%s", errs)
	}
}

func TestCheckStylesNonDefaultThemeMustCoverAllRoles(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		"      semantics.color.text.muted: \"{primitives.color.neutral.400}\"\n", "")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-theme]") || !strings.Contains(errs, "missing semantics.color.text.muted") {
		t.Fatalf("theme coverage gap not reported:\n%s", errs)
	}
}

func TestCheckStylesResponsiveUnknownBreakpoint(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, "    responsive:\n      md:\n", "    responsive:\n      xxl:\n")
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

func TestFieldRecipeCannotBePlacedAsPageWidget(t *testing.T) {
	c := &Checker{root: filepath.Join("..", "..", "..", "..")}
	c.loadWidgetRegistry()
	doc := map[string]any{"ui": map[string]any{"body": []any{map[string]any{"id": "x", "widget": "input"}}}}
	c.checkPageWidgets("p.ui", doc, buildPageInfo("feature.pages.x", doc))
	if len(c.errs) == 0 || !strings.Contains(strings.Join(c.errs, "\n"), "not a valid full reference") {
		t.Fatalf("field recipe placement not rejected: %v", c.errs)
	}
}

func TestRecipeFocusCannotRepeatGlobalRing(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root,
		"    focus:\n      $description: \"input 控件的焦点态。\"\n      border-color: \"{semantics.color.border.focus}\"\n",
		"    focus:\n      $description: \"input 控件的焦点态。\"\n      border-color: \"{semantics.color.border.focus}\"\n      outline-color: \"{semantics.color.focus.ring}\"\n")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-recipe]") || !strings.Contains(errs, "focus ring is generated from a11y.focus") {
		t.Fatalf("duplicated focus ring not reported:\n%s", errs)
	}
}

func TestFocusBlocksOnlyDeclareOverrides(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for group, items := range doc.WidgetGroups() {
		for name, raw := range items {
			node, _ := raw.(map[string]any)
			focus, ok := node["focus"].(map[string]any)
			if !ok {
				continue
			}
			count++
			for key := range focus {
				if key != "$description" && key != "border-color" {
					t.Errorf("%s.%s.focus.%s must be a global override, not a duplicated ring", group, name, key)
				}
			}
		}
	}
	if count != 4 {
		t.Fatalf("focus blocks = %d, want 4 border-only overrides", count)
	}
}

func TestPageOnlyControlsAreNotFieldControls(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	recipes := doc.WidgetRecipes()
	for _, name := range []string{"toggle", "date_picker"} {
		node, ok := recipes[name].(map[string]any)
		if !ok {
			t.Fatalf("_widgets.%s is not a mapping", name)
		}
		if styles.HasPlacement(node, "field_control") {
			t.Errorf("_widgets.%s must stay page-only", name)
		}
	}
	node, ok := recipes["switch"].(map[string]any)
	if !ok || !styles.HasPlacement(node, "field_control") {
		t.Error("_widgets.switch must be a field control")
	}
}

func TestPageWidgetSharedBlockRequiresVariant(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, `  page:
    $description: "页面容器：默认背景、正文颜色与字体。"
    placements: [ page ]
    interactive: false
    base:`, `  page:
    $description: "页面容器：默认背景、正文颜色与字体。"
    placements: [page]
    interactive: false
    focus:
      foreground: "{semantics.color.text.default}"
    base:`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "shared focus block requires at least one variant") {
		t.Fatalf("dead shared focus block not reported:\n%s", errs)
	}
}

func TestRenderOnlyWidgetRejectsPageField(t *testing.T) {
	root, _ := styleTestRoot(t)
	mutateWidgets(t, root, `  code:
    $description: "行内代码。"
    placements: [ field_render ]
    base:`, `  code:
    $description: "行内代码。"
    placements: [field_render]
    variants:
      default: { $description: "默认", properties: { } }
    base:`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, `widget code key "variants" is not supported for placements [field_render]`) {
		t.Fatalf("render-only variants not reported:\n%s", errs)
	}
}
