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
        slots: [ body ]
        accepts: [ "*" ]
        fields: none
        data: false
        source: false
        row_actions: false
        copy: false
        events: [ ]
        variants: [ default ]
  - name: layout
    description: "布局容器"
    widgets:
      - name: section
        description: "区块"
        slots: [ content ]
        accepts: [ "*" ]
        fields: none
        data: false
        source: false
        row_actions: false
        copy: false
        events: [ ]
        variants: [ default ]
  - name: navigation
    description: "导航元素"
    widgets:
      - name: breadcrumb
        description: "面包屑"
        slots: [ ]
        accepts: [ ]
        fields: none
        data: false
        source: false
        row_actions: false
        copy: false
        events: [ ]
        variants: [ default ]
  - name: input
    description: "输入元素"
    widgets:
      - name: form
        description: "表单"
        slots: [ ]
        accepts: [ ]
        fields: many
        data: true
        source: true
        row_actions: false
        copy: false
        events: [ submit ]
        variants: [ default ]
  - name: display
    description: "数据展示元素"
    widgets:
      - name: table
        description: "表格"
        slots: [ ]
        accepts: [ ]
        fields: many
        data: true
        source: false
        row_actions: true
        copy: false
        events: [ ]
        variants: [ default ]
  - name: feedback
    description: "反馈与浮层"
    widgets:
      - name: alert
        description: "内联提示"
        slots: [ ]
        accepts: [ ]
        fields: none
        data: false
        source: false
        row_actions: false
        copy: false
        events: [ retry, close ]
        variants: [ default ]
  - name: action
    description: "操作元素"
    widgets:
      - name: button
        description: "按钮"
        slots: [ ]
        accepts: [ ]
        fields: none
        data: false
        source: false
        row_actions: false
        copy: false
        events: [ click ]
        variants: [ default ]
templates:
  - name: detail
    description: "详情页"
    requires: [ section ]
    forbids: [ ]
  - name: empty
    description: "空态页"
    requires: [ ]
    forbids: [ section ]
  - name: auth
    description: "认证页"
    requires: [ form ]
    forbids: [ section ]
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
	if len(c.widgetTemplates) != 3 {
		t.Fatalf("template registry has %d templates, want 3", len(c.widgetTemplates))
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

func TestPageTemplateRules(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("valid templates reported errors:\n%s", errs)
	}
	pi := &pageInfo{Widgets: map[string]pageWidgetInfo{
		"root":    {Widget: "page"},
		"content": {Widget: "section"},
	}}
	c.checkPageTemplate("x.yaml", map[string]any{"template": "detail"}, pi)
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("detail template rejected:\n%s", errs)
	}
	c.errs = nil
	c.checkPageTemplate("x.yaml", map[string]any{"template": "empty"}, pi)
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "[page-template]") || !strings.Contains(errs, "template empty forbids widget section") {
		t.Fatalf("forbidden widget not reported:\n%s", errs)
	}
	c.errs = nil
	c.checkPageTemplate("x.yaml", map[string]any{"template": "unknown"}, pi)
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "[page-template]") || !strings.Contains(errs, `template "unknown" is not registered`) {
		t.Fatalf("unknown template not reported:\n%s", errs)
	}
}

func TestPageTemplateRequires(t *testing.T) {
	c := widgetTestRoot(t, widgetRegistryFixture)
	c.loadWidgetRegistry()
	pi := &pageInfo{Widgets: map[string]pageWidgetInfo{
		"root":    {Widget: "page"},
		"content": {Widget: "section"},
	}}
	c.checkPageTemplate("x.yaml", map[string]any{"template": "auth"}, pi)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[page-template]") || !strings.Contains(errs, "template auth requires widget form") {
		t.Fatalf("required widget not reported:\n%s", errs)
	}
}

func TestWidgetTemplateUnknownWidget(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "requires: [ section ]", "requires: [ missing ]", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "template detail requires unknown widget missing") {
		t.Fatalf("unknown template widget not reported:\n%s", errs)
	}
}

func TestWidgetTemplateNamePattern(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "  - name: detail", "  - name: Detail", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `template name "Detail" must match`) {
		t.Fatalf("invalid template name not reported:\n%s", errs)
	}
}

func TestWidgetTemplateDuplicate(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "  - name: empty", "  - name: detail", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "duplicate template detail") {
		t.Fatalf("duplicate template not reported:\n%s", errs)
	}
}

func TestWidgetTemplateRequiresAndForbids(t *testing.T) {
	body := strings.Replace(widgetRegistryFixture, "    requires: [ section ]\n    forbids: [ ]", "    requires: [ section ]\n    forbids: [ section ]", 1)
	c := widgetTestRoot(t, body)
	c.loadWidgetRegistry()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "template detail both requires and forbids widget section") {
		t.Fatalf("requires/forbids intersection not reported:\n%s", errs)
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
        fields: none
        data: false
        source: false
        row_actions: false
        copy: false
        events: [ click ]
        variants: [ default ]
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
