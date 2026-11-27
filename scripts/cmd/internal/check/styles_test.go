package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		`      semantic.color.surface.canvas: "{color.neutral.950}"`,
		`      semantic.color.surface.nope: "{color.neutral.950}"`)
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-theme]") || !strings.Contains(errs, "unknown token") {
		t.Fatalf("unknown theme override not reported:\n%s", errs)
	}
}

func TestCheckStylesContrastGate(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body,
		"    text:\n      default: { $value: \"{color.neutral.900}\" }",
		"    text:\n      default: { $value: \"{color.neutral.300}\" }")
	errs := runStyleCheck(t, root)
	if !strings.Contains(errs, "[style-contrast]") || !strings.Contains(errs, "below") {
		t.Fatalf("contrast failure not reported:\n%s", errs)
	}
}

func TestCheckStylesTargetSizeGate(t *testing.T) {
	root, body := styleTestRoot(t)
	mutateStyles(t, root, body, `target_size: "{size.target.min}"`, `target_size: "{size.icon.sm}"`)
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
	mutateStyles(t, root, body, "\n  badge:\n", "\n  badgex:\n")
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
