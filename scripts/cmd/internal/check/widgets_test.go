package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

const widgetRegistryFixture = `id: meta.widgets
styles: contracts/_meta/_styles.yaml
summary: "fixture"
page:
  $description: "页面类型"
  page:
    $description: "页面根"
    renders:
      component: PageWidget
    placements: [page]
    interactive: false
    base:
      display: block
    variants:
      default:
        $description: "默认页面样式。"
        properties: { }
layout:
  $description: "布局容器"
  section:
    $description: "区块"
    renders:
      component: SectionWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
  flex:
    $description: "一维排列"
    renders:
      component: FlexWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
navigation:
  $description: "导航元素"
  breadcrumb:
    $description: "面包屑"
    renders:
      component: Breadcrumb
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
input:
  $description: "输入元素"
  form:
    $description: "表单"
    renders:
      component: FormWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
display:
  $description: "数据展示元素"
  table:
    $description: "表格"
    renders:
      component: TableWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
feedback:
  $description: "反馈与浮层"
  alert:
    $description: "内联提示"
    renders:
      component: AlertWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
action:
  $description: "操作元素"
  button:
    $description: "按钮"
    renders:
      component: ButtonWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }`

func widgetTestRoot(t *testing.T, body string) *Checker {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", body)
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", "id: meta.styles\n")
	return &Checker{root: root}
}

func TestWidgetRegistryGroups(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("valid grouped registry reported errors:\n%s", errs)
	}
	if len(c.widgetRegistry) != 8 {
		t.Fatalf("widget registry has %d widgets, want 8", len(c.widgetRegistry))
	}
	for _, name := range []string{"page", "section", "breadcrumb", "form", "table", "alert", "button"} {
		if _, ok := c.widgetRegistry[name]; !ok {
			t.Fatalf("widget %q is not registered", name)
		}
	}

}

func TestWidgetRegistryStylesPath(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "styles: contracts/_meta/_styles.yaml", "styles: contracts/project.yaml", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	if !strings.Contains(strings.Join(c.errs, "\n"), "styles must be contracts/_meta/_styles.yaml") {
		t.Fatalf("wrong styles path not reported: %v", c.errs)
	}
}

func TestWidgetRegistryCoversCommonElements(t *testing.T) {
	c := &Checker{root: filepath.Join("..", "..", "..", "..")}
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("widget registry failed:\n%s", errs)
	}
	groups := map[string][]string{}
	variants := map[string][]widgetVariantSpec{}
	for name, group := range c.widgetGroup {
		groups[group] = append(groups[group], name)
		variants[name] = c.widgetRegistry[name].Variants
	}
	hasName := func(values []string, want string) bool {
		for _, value := range values {
			if value == want {
				return true
			}
		}
		return false
	}
	hasVariant := func(widget, want string) bool {
		return containsWidgetVariant(variants[widget], want)
	}
	for _, name := range []string{"navbar", "sidebar", "page_header", "anchor", "back_top"} {
		if !hasName(groups["navigation"], name) {
			t.Errorf("navigation group is missing %s", name)
		}
		if !hasVariant(name, "default") {
			t.Errorf("widget %s is missing default variant", name)
		}
	}
	for _, variant := range []string{"default", "card", "header", "toolbar", "aside", "footer"} {
		if !hasVariant("section", variant) {
			t.Errorf("section is missing original variant %s", variant)
		}
	}
	for _, variant := range []string{"default", "row", "column", "col", "wrap", "between"} {
		if !hasVariant("flex", variant) {
			t.Errorf("flex is missing variant %s", variant)
		}
	}
	for _, variant := range []string{"default", "compact", "list", "tree"} {
		if !hasVariant("table", variant) {
			t.Errorf("table is missing variant %s", variant)
		}
	}
	for _, variant := range []string{"default", "calendar", "range"} {
		if !hasVariant("date_picker", variant) {
			t.Errorf("date_picker is missing variant %s", variant)
		}
	}
	if !hasName(groups["navigation"], "command_palette") {
		t.Error("navigation group is missing command_palette")
	}
}

func TestWidgetGroupOrderMatchesRegistry(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "contracts/_meta/_widgets.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(b, &root); err != nil {
		t.Fatal(err)
	}
	node := root.Content[0]
	got := []string{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if key == "id" || key == "styles" || key == "summary" || strings.HasPrefix(key, "$") {
			continue
		}
		got = append(got, key)
	}
	if strings.Join(got, ",") != strings.Join(widgetGroupOrder, ",") {
		t.Fatalf("registry groups %v do not match checker order %v", got, widgetGroupOrder)
	}
}

func TestWidgetRegistryRejectsSlots(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  section:
    $description: "区块"
`, `  section:
    $description: "区块"
    slots:
      - name: content
        description: "子 widget 的放置区"
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "widget section declares slots; widget composition is not part of _widgets") {
		t.Fatalf("widget slots not rejected:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsUnknownWidgetKey(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  section:
    $description: "区块"
`, `  section:
    $description: "区块"
    unused: true
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `widget section key "unused" is not supported for placements`) {
		t.Fatalf("widget key without consumer not reported:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsUnknownVariantKey(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
  flex:
`, `    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
        unused: true
  flex:
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `variant default key "unused" has no consumer`) {
		t.Fatalf("variant key without consumer not reported:\n%s", errs)
	}
}

func TestWidgetRegistryLoadIsIdempotent(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("reloading a valid registry reported errors:\n%s", errs)
	}
	if len(c.widgetRegistry) != 8 {
		t.Fatalf("widget registry has %d widgets after reload, want 8", len(c.widgetRegistry))
	}
}

func TestWidgetRegistryMissingGroup(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "navigation:\n", "navigationx:\n", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "unknown group navigationx") || !strings.Contains(errs, "missing group navigation") {
		t.Fatalf("missing group not reported:\n%s", errs)
	}
}

func TestWidgetRegistryUnknownGroup(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "layout:\n", "layoutx:\n", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "unknown group layoutx") || !strings.Contains(errs, "missing group layout") {
		t.Fatalf("unknown group not reported:\n%s", errs)
	}
}

func TestWidgetRegistryDuplicateWidgetAcrossGroups(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  section:
    $description: "区块"`, `  page:
    $description: "重复页面根"
    variants:
      default:
        $description: "默认"
        properties: { }
  section:
    $description: "区块"`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "duplicate widget page") {
		t.Fatalf("duplicate widget not reported:\n%s", errs)
	}
}

func TestWidgetBehaviorVariantMustBeBackedByComponent(t *testing.T) {
	old := `  button:
    $description: "按钮"
    renders:
      component: ButtonWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }`
	body := strings.Replace(widgetRegistryFixture, old, old+`
      ghost:
        $description: "伪装成行为的样式变体"
        effect: behavior`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "effect=behavior is not backed by a registered component behavior") {
		t.Fatalf("arbitrary behavior variant not reported:\n%s", errs)
	}
}

func TestWidgetVariantMultiAxisSelection(t *testing.T) {
	c := &Checker{root: filepath.Join("..", "..", "..", "..")}
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("registry failed:\n%s", errs)
	}
	spec, name, variants, ok := c.resolveWidgetSelection("_widgets.layout.flex.variants.row.between.wrap")
	if !ok || name != "flex" {
		t.Fatalf("valid secondary axes rejected: %q %v", name, ok)
	}
	_ = spec
	if variants["direction"] != "row" || variants["align"] != "between" || variants["wrap"] != "wrap" {
		t.Fatalf("variants = %#v", variants)
	}
}

func TestWidgetVariantsRejectEmptyValue(t *testing.T) {
	c := &Checker{root: filepath.Join("..", "..", "..", "..")}
	c.loadWidgetRegistry()
	if _, _, _, ok := c.resolveWidgetSelection("_widgets.layout.flex.variants.row.align."); ok {
		t.Fatal("empty variant value must not resolve")
	}
}

func TestWidgetRendererMustBeExported(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "component: ButtonWidget", "component: MissingWidget", 1)
	root := t.TempDir()
	writeCapFile(t, root, "contracts/_meta/_widgets.yaml", body)
	writeCapFile(t, root, "contracts/_meta/_styles.yaml", "id: meta.styles\n")
	writeCapFile(t, root, "apps/web/packages/ui-kit/src/ExistingWidget.vue", "<template><div /></template>\n")
	writeCapFile(t, root, "apps/web/packages/ui-kit/src/index.ts", "export { default as ExistingWidget } from './ExistingWidget.vue'\n")
	c := &Checker{root: root}
	c.loadWidgetRegistry()
	c.checkWidgetRenderers()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-widget-renderer]") || !strings.Contains(errs, `renders.component "MissingWidget" is not exported`) {
		t.Fatalf("unknown renderer not reported:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsKeyNotSupportedByPlacements(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  table:
    $description: "表格"
    renders:
      component: TableWidget
    placements: [page]
`, `  table:
    $description: "表格"
    renders:
      component: TableWidget
    placements: [page]
    applies_to: [text]
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `widget table key "applies_to" is not supported for placements [page]`) {
		t.Fatalf("page-only applies_to not rejected:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsControlOnlyVariants(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  form:
    $description: "表单"
    renders:
      component: FormWidget
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
`, `  form:
    $description: "表单"
    renders:
      component: FormWidget
    placements: [field_control]
    applies_to: [text]
    required_states: [hover]
    states: { hover: { } }
    variants:
      default:
        $description: "默认"
        properties: { }
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `widget form key "variants" is not supported for placements [field_control]`) {
		t.Fatalf("control-only variants not rejected:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsRenderOnlySizes(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  table:
    $description: "表格"
    renders:
      component: TableWidget
    placements: [page]
`, `  table:
    $description: "表格"
    renders:
      component: TableWidget
    placements: [field_render]
    sizes:
      sm: { $description: "小", width: "{primitives.size.full}" }
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `widget table key "sizes" is not supported for placements [field_render]`) {
		t.Fatalf("render-only sizes not rejected:\n%s", errs)
	}
}

func TestWidgetRegistryKeyOrder(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  section:
    $description: "区块"
    renders:
      component: SectionWidget
    placements: [page]
`, `  section:
    renders:
      component: SectionWidget
    placements: [page]
    $description: "区块"
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `section: key "$description"`) || !strings.Contains(errs, "must come before") {
		t.Fatalf("widget key order not enforced:\n%s", errs)
	}
}

func TestWidgetVariantKeyOrder(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }`, `      default:
        properties: { }
        $description: "默认样式；无额外语义修饰"`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `section.variants.default: key "$description"`) || !strings.Contains(errs, "must come before") {
		t.Fatalf("variant key order not enforced:\n%s", errs)
	}
}

func TestWidgetGroupDescriptionOrder(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `layout:
  $description: "布局容器"
`, `layout:
`, 1)
	body = strings.Replace(body, "navigation:\n", "  $description: \"布局容器\"\nnavigation:\n", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "group layout: key") || !strings.Contains(errs, "must come after $description") {
		t.Fatalf("group $description order not enforced:\n%s", errs)
	}
}

func TestWidgetMixedKeyOrderFollowsControlOrder(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("placements: [page, field_control]\n"), &node); err != nil {
		t.Fatal(err)
	}
	order := widgetOrderForNode(node.Content[0])
	if order["required_states"] < order["disabled"] {
		t.Fatalf("mixed widget order must keep disabled before required_states: %#v", order)
	}
	if order["loading"] < order["required_states"] || order["states"] < order["responsive"] {
		t.Fatalf("mixed widget order must accommodate page and control fields: %#v", order)
	}
}

func TestBuildPageInfoReadsSlotsAndSources(t *testing.T) {
	doc := map[string]any{
		"sources": map[string]any{
			"detail": map[string]any{
				"actions": []any{map[string]any{"action": "feature.pages.x.actions.load", "from": "returns", "field": "account"}},
				"widgets": []any{"detail"},
			},
		},
		"info": map[string]any{
			"name": "x", "summary": "x", "presentation": "dialog",
			"init": []string{"feature.pages.x.actions.load"},
		},
		"ui": map[string]any{
			"body": []any{
				map[string]any{"id": "detail", "widget": "_widgets.display.detail.variants.default", "props": []any{
					map[string]any{"bind": "detail", "type": "data.entities.account", "fields": []any{map[string]any{"name": "id", "type": "_types.basics.string"}}},
				}},
			},
			"footer": []any{
				map[string]any{"id": "back", "widget": "button", "triggers": []any{map[string]any{"on": "click", "action": "feature.pages.x.actions.go"}}},
			},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	if _, ok := pi.Sources["detail"]; !ok {
		t.Fatalf("source detail not indexed: %#v", pi.Sources)
	}
	if len(pi.WidgetOrder) != 2 || pi.WidgetOrder[0] != "back" || pi.WidgetOrder[1] != "detail" {
		t.Fatalf("slot order not indexed: %#v", pi.WidgetOrder)
	}
	props := pi.Widgets["detail"].Props
	if len(props) != 1 || props[0].Bind != "detail" || len(props[0].Fields) != 1 || props[0].Fields[0].Name != "id" {
		t.Fatalf("widget props not indexed: %#v", pi.Widgets["detail"])
	}
}

func TestWidgetPropsAndTriggersKeyOrder(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "    interactive: false\n    base:\n      display: block", "    props:\n      $description: \"properties\"\n    triggers: [click]\n    interactive: false\n    base:\n      display: block", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `before "triggers"`) {
		t.Fatalf("props/triggers key order not enforced:\n%s", errs)
	}
}
