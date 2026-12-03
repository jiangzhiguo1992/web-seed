package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const widgetRegistryFixture = `id: meta.widgets
styles: contracts/_meta/_styles.yaml
summary: "fixture"
page:
  $description: "页面类型"
  page:
    $description: "页面根"
    placements: [page]
    interactive: false
    base:
      display: block
layout:
  $description: "布局容器"
  section:
    $description: "区块"
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
  flex:
    $description: "一维排列"
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
navigation:
  $description: "导航元素"
  breadcrumb:
    $description: "面包屑"
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
input:
  $description: "输入元素"
  form:
    $description: "表单"
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
display:
  $description: "数据展示元素"
  table:
    $description: "表格"
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
feedback:
  $description: "反馈与浮层"
  alert:
    $description: "内联提示"
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
action:
  $description: "操作元素"
  button:
    $description: "按钮"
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
	c.checkWidgetVariantSelection("x", pageWidgetInfo{
		Widget:  "flex",
		Variant: "row",
		Variants: map[string]string{
			"align": "between",
			"wrap":  "wrap",
		},
	}, c.widgetRegistry["flex"])
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("valid secondary axes rejected:\n%s", errs)
	}
}

func TestWidgetVariantsRejectEmptyValue(t *testing.T) {
	c := &Checker{root: filepath.Join("..", "..", "..", "..")}
	c.loadWidgetRegistry()
	c.checkWidgetVariantSelection("x", pageWidgetInfo{
		Widget:  "flex",
		Variant: "row",
		Variants: map[string]string{
			"align": "",
		},
		VariantsRaw: map[string]any{"align": ""},
	}, c.widgetRegistry["flex"])
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "variants.align value must be a non-empty string") {
		t.Fatalf("empty variant value not reported:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsKeyNotSupportedByPlacements(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  table:
    $description: "表格"
    placements: [page]
`, `  table:
    $description: "表格"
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
    placements: [page]
    variants:
      default:
        $description: "默认样式；无额外语义修饰"
        properties: { }
`, `  form:
    $description: "表单"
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
    placements: [page]
`, `  table:
    $description: "表格"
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
    placements: [page]
`, `  section:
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

func TestPagePresentationRoutePolicy(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("fixture failed:\n%s", errs)
	}
	pi := &pageInfo{ID: "feature.pages.x"}
	c.checkPagePresentation("x.yaml", map[string]any{"presentation": "route"}, pi)
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("valid route presentation rejected:\n%s", errs)
	}
	c.errs = nil
	c.checkPagePresentation("x.yaml", map[string]any{"presentation": "missing"}, pi)
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be route, dialog or drawer") {
		t.Fatalf("unknown presentation not reported:\n%s", strings.Join(c.errs, "\n"))
	}
}

func TestCheckPageSlotsRequiresBody(t *testing.T) {
	c := &Checker{}
	doc := map[string]any{"ui": map[string]any{"slots": map[string]any{
		"footer": []any{map[string]any{"id": "back", "widget": "button"}},
	}}}
	c.checkPageSlots("x.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "ui.slots.body must be non-empty") {
		t.Fatalf("missing body not reported:\n%s", errs)
	}
}

func TestCheckPageSlotsRejectsEmptyBody(t *testing.T) {
	c := &Checker{}
	doc := map[string]any{"ui": map[string]any{"slots": map[string]any{
		"body": []any{},
	}}}
	c.checkPageSlots("x.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "ui.slots.body must be non-empty") {
		t.Fatalf("empty body not reported:\n%s", errs)
	}
}

func TestBuildPageInfoReadsSlotsAndSources(t *testing.T) {
	doc := map[string]any{
		"presentation": "route",
		"route":        "feature.routes.routes.x",
		"ui": map[string]any{
			"sources": map[string]any{
				"detail": map[string]any{
					"capability": "cap.services.x.services.get",
					"operation":  "cap.protocols.http.x.paths./x.get",
				},
			},
			"slots": map[string]any{
				"body": []any{
					map[string]any{"id": "detail", "widget": "detail", "props": map[string]any{"source": "detail", "fields": []any{"id"}}},
				},
				"footer": []any{
					map[string]any{"id": "back", "widget": "button", "triggers": []any{map[string]any{"on": "click", "action": "go"}}},
				},
			},
		},
	}
	pi := buildPageInfo("feature.pages.x", doc)
	if _, ok := pi.Sources["detail"]; !ok {
		t.Fatalf("ui.sources.detail not indexed: %#v", pi.Sources)
	}
	if len(pi.WidgetOrder) != 2 || pi.WidgetOrder[0] != "detail" || pi.WidgetOrder[1] != "back" {
		t.Fatalf("slot order not indexed: %#v", pi.WidgetOrder)
	}
	if pi.Widgets["detail"].Source != "detail" {
		t.Fatalf("widget source not indexed: %#v", pi.Widgets["detail"])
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
