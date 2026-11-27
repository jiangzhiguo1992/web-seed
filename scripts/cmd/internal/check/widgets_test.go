package check

import (
	"strings"
	"testing"
)

const widgetRegistryFixture = `id: meta.widgets
schema_version: 1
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
	if len(c.widgetRegistry) != 2 {
		t.Fatalf("widget registry has %d widgets, want 2", len(c.widgetRegistry))
	}
	for _, name := range []string{"page", "section"} {
		if _, ok := c.widgetRegistry[name]; !ok {
			t.Fatalf("widget %q is not registered", name)
		}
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
