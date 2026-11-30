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
groups:
  - name: page
    description: "页面模板"
    widgets:
      - name: page
        description: "页面根"
        slots:
          - { name: body, description: "主体区域" }
        accepts:
          - { name: "*", description: "接受任意已注册 widget" }
        props: [ ]
        styles:
          recipe: page
        events: [ ]
        variants:
          - name: detail
            effect: behavior
            description: "详情页"
            requires:
              - { name: section, description: "必须有区块" }
            forbids: [ ]
          - name: empty
            effect: behavior
            description: "空态页"
            requires: [ ]
            forbids:
              - { name: section, description: "禁止区块" }
          - name: auth
            effect: behavior
            description: "认证页"
            requires:
              - { name: form, description: "必须有表单" }
            forbids:
              - { name: section, description: "禁止区块" }
  - name: layout
    description: "布局容器"
    widgets:
      - name: section
        description: "区块"
        slots:
          - { name: content, description: "子 widget 的放置区" }
        accepts:
          - { name: "*", description: "接受任意已注册 widget" }
        props: [ ]
        styles:
          recipe: section
        events: [ ]
        variants:
          - { name: default, description: "默认样式；无额外语义修饰" }
  - name: navigation
    description: "导航元素"
    widgets:
      - name: breadcrumb
        description: "面包屑"
        slots: [ ]
        accepts: [ ]
        props: [ ]
        styles:
          recipe: breadcrumb
        events: [ ]
        variants:
          - { name: default, description: "默认样式；无额外语义修饰" }
  - name: input
    description: "输入元素"
    widgets:
      - name: form
        description: "表单"
        slots: [ ]
        accepts: [ ]
        props: [ ]
        styles:
          recipe: form
        events:
          - { name: submit, description: "表单提交时触发；绑定页面动作" }
        variants:
          - { name: default, description: "默认样式；无额外语义修饰" }
  - name: display
    description: "数据展示元素"
    widgets:
      - name: table
        description: "表格"
        slots: [ ]
        accepts: [ ]
        props: [ ]
        styles:
          recipe: table
        events: [ ]
        variants:
          - { name: default, description: "默认样式；无额外语义修饰" }
  - name: feedback
    description: "反馈与浮层"
    widgets:
      - name: alert
        description: "内联提示"
        slots: [ ]
        accepts: [ ]
        props: [ ]
        styles:
          recipe: alert
        events:
          - { name: retry, description: "重试时触发；绑定页面动作" }
          - { name: close, description: "关闭时触发；绑定页面动作" }
        variants:
          - { name: default, description: "默认样式；无额外语义修饰" }
  - name: action
    description: "操作元素"
    widgets:
      - name: button
        description: "按钮"
        slots: [ ]
        accepts: [ ]
        props: [ ]
        styles:
          recipe: button
        events:
          - { name: click, description: "点击时触发；绑定页面动作" }
        variants:
          - { name: default, description: "默认样式；无额外语义修饰" }
`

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
	if len(c.widgetRegistry) != 7 {
		t.Fatalf("widget registry has %d widgets, want 7", len(c.widgetRegistry))
	}
	for _, name := range []string{"page", "section", "breadcrumb", "form", "table", "alert", "button"} {
		if _, ok := c.widgetRegistry[name]; !ok {
			t.Fatalf("widget %q is not registered", name)
		}
	}

}

func TestWidgetRegistryCoversCommonElements(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "contracts/_meta/_widgets.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc widgetRegistryDoc
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	groups := map[string][]string{}
	variants := map[string][]widgetVariantSpec{}
	props := map[string][]widgetPropSpec{}
	for _, group := range doc.Groups {
		for _, widget := range group.Widgets {
			groups[group.Name] = append(groups[group.Name], widget.Name)
			variants[widget.Name] = widget.Variants
			props[widget.Name] = widget.Props
		}
	}
	hasProp := func(widget, name string) bool {
		for _, prop := range props[widget] {
			if prop.Name == name {
				return true
			}
		}
		return false
	}
	for widget, names := range map[string][]string{
		"form":            {"fields", "source", "data", "aux_actions"},
		"table":           {"fields", "data", "row_actions"},
		"detail":          {"fields", "data"},
		"chart":           {"data", "x", "series"},
		"pagination":      {"data"},
		"field":           {"field"},
		"copy":            {"field"},
		"tabs":            {"tabs"},
		"menu":            {"items", "selected"},
		"dropdown_menu":   {"items"},
		"command_palette": {"commands"},
		"date_picker":     {"min", "max"},
	} {
		for _, name := range names {
			if !hasProp(widget, name) {
				t.Errorf("widget %s is missing prop %s", widget, name)
			}
		}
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
	for _, variant := range []string{"default", "compact", "list"} {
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
	var doc struct {
		Groups []struct {
			Name string `yaml:"name"`
		} `yaml:"groups"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(doc.Groups))
	for _, group := range doc.Groups {
		got = append(got, group.Name)
	}
	if strings.Join(got, ",") != strings.Join(widgetGroupOrder, ",") {
		t.Fatalf("registry groups %v do not match checker order %v", got, widgetGroupOrder)
	}
}

func TestWidgetPropSpecValidation(t *testing.T) {
	c := &Checker{}
	c.checkWidgetPropSpecs("x", []widgetPropSpec{
		{Name: "source", Type: "_types.basics.string", Enum: []string{"page", "row"}, Default: "bogus", Description: "source"},
		{Name: "fields", Type: "_types.basics.string", MinItems: 1, Description: "fields"},
	})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "must be one of page/row") {
		t.Fatalf("invalid default not reported:\n%s", errs)
	}
	if !strings.Contains(errs, "min_items/max_items are only supported for lists") {
		t.Fatalf("string min_items not reported:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsUnknownAccept(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `- { name: "*", description: "接受任意已注册 widget" }`, `- { name: missing, description: "不存在的 widget" }`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-widget-registry]") || !strings.Contains(errs, "accepts unknown widget missing") {
		t.Fatalf("unknown accepts target not reported:\n%s", errs)
	}
}

func TestWidgetRegistryOptionDescriptionRequired(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `- { name: body, description: "主体区域" }`, `- { name: body, description: "" }`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-widget-registry]") || !strings.Contains(errs, "missing description") {
		t.Fatalf("missing slot description not reported:\n%s", errs)
	}
}

func TestWidgetRegistryLoadIsIdempotent(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("reloading a valid registry reported errors:\n%s", errs)
	}
	if len(c.widgetRegistry) != 7 {
		t.Fatalf("widget registry has %d widgets after reload, want 7", len(c.widgetRegistry))
	}
}

func TestPageVariantRules(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("valid page variants reported errors:\n%s", errs)
	}
	pi := &pageInfo{
		RootID: "root",
		Widgets: map[string]pageWidgetInfo{
			"root":    {Widget: "page", Variant: "detail"},
			"content": {Widget: "section"},
		},
	}
	c.checkPageVariant("x.yaml", pi)
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("detail page variant rejected:\n%s", errs)
	}
	c.errs = nil
	pi.Widgets["root"] = pageWidgetInfo{Widget: "page", Variant: "empty"}
	c.checkPageVariant("x.yaml", pi)
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "[page-variant]") || !strings.Contains(errs, "page variant empty forbids widget section") {
		t.Fatalf("forbidden widget not reported:\n%s", errs)
	}
	c.errs = nil
	pi.Widgets["root"] = pageWidgetInfo{Widget: "page", Variant: "unknown"}
	c.checkPageVariant("x.yaml", pi)
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "[page-variant]") || !strings.Contains(errs, `page variant "unknown" is not registered`) {
		t.Fatalf("unknown page variant not reported:\n%s", errs)
	}
	c.errs = nil
	pi.Widgets["root"] = pageWidgetInfo{Widget: "page"}
	c.checkPageVariant("x.yaml", pi)
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "[page-variant]") || !strings.Contains(errs, "page root variant is required") {
		t.Fatalf("missing page variant not reported:\n%s", errs)
	}
}

func TestPageVariantRequires(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	pi := &pageInfo{
		RootID: "root",
		Widgets: map[string]pageWidgetInfo{
			"root":    {Widget: "page", Variant: "auth"},
			"content": {Widget: "section"},
		},
	}
	c.checkPageVariant("x.yaml", pi)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-variant]") || !strings.Contains(errs, "page variant auth requires widget form") {
		t.Fatalf("required widget not reported:\n%s", errs)
	}
}

func TestPageVariantUnknownWidget(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `      - { name: section, description: "必须有区块" }`, `      - { name: missing, description: "未知" }`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "page variant detail requires unknown widget missing") {
		t.Fatalf("unknown page variant widget not reported:\n%s", errs)
	}
}

func TestPageVariantNamePattern(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "          - name: detail", "          - name: Detail", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `variants name "Detail" must match`) {
		t.Fatalf("invalid page variant name not reported:\n%s", errs)
	}
}

func TestPageVariantDuplicate(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "          - name: empty", "          - name: detail", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "duplicates variants detail") {
		t.Fatalf("duplicate page variant not reported:\n%s", errs)
	}
}

func TestPageVariantRequiresAndForbids(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `            forbids: [ ]
          - name: empty`, `            forbids:
              - { name: section, description: "禁止区块" }
          - name: empty`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "page variant detail both requires and forbids widget section") {
		t.Fatalf("requires/forbids intersection not reported:\n%s", errs)
	}
}

func TestWidgetSlotAcceptsUnknownWidget(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `          - { name: body, description: "主体区域" }`, `          - name: body
            description: "主体区域"
            accepts:
              - { name: missing, description: "未知" }`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "slot body accepts unknown widget missing") {
		t.Fatalf("unknown slot accept not reported:\n%s", errs)
	}
}

func TestWidgetRegistryMissingGroup(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "  - name: navigation", "  - name: navigationx", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "unknown group navigationx") || !strings.Contains(errs, "missing group navigation") {
		t.Fatalf("missing group not reported:\n%s", errs)
	}
}

func TestWidgetRegistryDuplicateGroup(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "  - name: feedback", "  - name: display", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "duplicate group display") || !strings.Contains(errs, "missing group feedback") {
		t.Fatalf("duplicate group not reported:\n%s", errs)
	}
}

func TestWidgetRegistryRejectsFlatFormat(t *testing.T) {
	c := widgetTestRoot(t, `id: meta.widgets
styles: contracts/_meta/_styles.yaml
widgets:
  - { name: page, category: layout }
`)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[schema.load]") {
		t.Fatalf("flat registry format not rejected:\n%s", errs)
	}
}

func TestWidgetRegistryUnknownGroup(t *testing.T) {
	c := widgetTestRoot(t, strings.Replace(widgetRegistryFixture, "name: layout", "name: layoutx", 1))
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-widget-registry]") || !strings.Contains(errs, "unknown group layoutx") {
		t.Fatalf("unknown group not reported:\n%s", errs)
	}
}

func TestWidgetRegistryPageGroup(t *testing.T) {
	c := widgetTestRoot(t, strings.Replace(widgetRegistryFixture, "  - name: page\n", "  - name: layout\n", 1))
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "page widget must belong to group page") {
		t.Fatalf("page group membership not reported:\n%s", errs)
	}
}

func TestWidgetRegistryEmptyGroup(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, `  - name: action
    description: "操作元素"
    widgets:
      - name: button
        description: "按钮"
        slots: [ ]
        accepts: [ ]
        props: [ ]
        styles:
          recipe: button
        events:
          - { name: click, description: "点击时触发；绑定页面动作" }
        variants:
          - { name: default, description: "默认样式；无额外语义修饰" }
`, `  - name: action
    description: "操作元素"
    widgets: [ ]
`, 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "group action must not be empty") {
		t.Fatalf("empty group not reported:\n%s", errs)
	}
}

func TestWidgetRegistryDuplicateWidget(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture,
		"      - name: section\n        description: \"区块\"",
		"      - name: page\n        description: \"重复页面根\"", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "duplicate widget page") {
		t.Fatalf("duplicate widget not reported:\n%s", errs)
	}
}

func TestPageVariantActivity(t *testing.T) {
	c := &Checker{root: filepath.Join("..", "..", "..", "..")}
	c.loadWidgetRegistry()
	pi := &pageInfo{
		RootID: "root",
		Widgets: map[string]pageWidgetInfo{
			"root":     {Widget: "page", Variant: "activity"},
			"timeline": {Widget: "timeline"},
			"sheet":    {Widget: "sheet"},
		},
		WidgetOrder: []string{"root", "timeline", "sheet"},
	}
	c.checkPageVariant("x.yaml", pi)
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("valid activity page variant reported errors:\n%s", errs)
	}
}

func TestPageVariantActivityRequiresSheet(t *testing.T) {
	c := &Checker{root: filepath.Join("..", "..", "..", "..")}
	c.loadWidgetRegistry()
	pi := &pageInfo{
		RootID: "root",
		Widgets: map[string]pageWidgetInfo{
			"root":     {Widget: "page", Variant: "activity"},
			"timeline": {Widget: "timeline"},
		},
		WidgetOrder: []string{"root", "timeline"},
	}
	c.checkPageVariant("x.yaml", pi)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-variant]") || !strings.Contains(errs, "page variant activity requires widget sheet") {
		t.Fatalf("missing sheet not reported:\n%s", errs)
	}
}
