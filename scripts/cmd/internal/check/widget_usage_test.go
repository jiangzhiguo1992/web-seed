package check

import (
	"strings"
	"testing"
)

func loadWidgetUsageDoc(t *testing.T, root string) map[string]any {
	t.Helper()
	doc, err := loadYAML(root + "/contracts/features/widgets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func usageGroup(t *testing.T, doc map[string]any, group string) map[string]any {
	t.Helper()
	groups, _ := asMap(doc["widgets"])
	node, _ := asMap(groups[group])
	if node == nil {
		t.Fatalf("widget group %s is missing", group)
	}
	return node
}

func usageWidget(t *testing.T, doc map[string]any, group, widget string) map[string]any {
	t.Helper()
	node, _ := asMap(usageGroup(t, doc, group)[widget])
	if node == nil {
		t.Fatalf("widget %s.%s is missing", group, widget)
	}
	return node
}

func TestFeatureWidgetsContract(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkFeatureWidgets()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("feature.widgets contract reported errors:\n%s", errs)
	}
}

func TestWidgetUsageRegistryPageMismatch(t *testing.T) {
	root := repoRoot(t)
	doc := loadWidgetUsageDoc(t, root)
	usageWidget(t, doc, "action", "button")["pages"] = []any{"feature.pages.missing"}
	c := &Checker{root: root}
	c.checkWidgetUsageRegistry("widgets.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-usage-coverage]") || !strings.Contains(errs, "pages registered") {
		t.Fatalf("page mismatch not reported:\n%s", errs)
	}
}

func TestWidgetUsageRegistryVariantMismatch(t *testing.T) {
	root := repoRoot(t)
	doc := loadWidgetUsageDoc(t, root)
	usageWidget(t, doc, "layout", "flex")["used_variants"] = []any{}
	c := &Checker{root: root}
	c.checkWidgetUsageRegistry("widgets.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-usage-coverage]") || !strings.Contains(errs, "used_variants registered") {
		t.Fatalf("used variant mismatch not reported:\n%s", errs)
	}
}

func TestWidgetUsageRegistryRendererMismatch(t *testing.T) {
	root := repoRoot(t)
	doc := loadWidgetUsageDoc(t, root)
	renders, _ := asMap(usageWidget(t, doc, "action", "button")["renders"])
	renders["component"] = "Badge"
	c := &Checker{root: root}
	c.checkWidgetUsageRegistry("widgets.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-registry-mirror]") || !strings.Contains(errs, "renders must equal") {
		t.Fatalf("renders mismatch not reported:\n%s", errs)
	}
}

func TestWidgetUsageRegistryMissingWidget(t *testing.T) {
	root := repoRoot(t)
	doc := loadWidgetUsageDoc(t, root)
	delete(usageGroup(t, doc, "layout"), "grid")
	c := &Checker{root: root}
	c.checkWidgetUsageRegistry("widgets.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-registry-mirror]") || !strings.Contains(errs, "group layout widgets are") {
		t.Fatalf("missing widget not reported:\n%s", errs)
	}
}

func TestWidgetUsageRegistryGroupDescriptionMismatch(t *testing.T) {
	root := repoRoot(t)
	doc := loadWidgetUsageDoc(t, root)
	usageGroup(t, doc, "layout")["$description"] = "wrong"
	c := &Checker{root: root}
	c.checkWidgetUsageRegistry("widgets.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-registry-mirror]") || !strings.Contains(errs, "group layout $description") {
		t.Fatalf("group description mismatch not reported:\n%s", errs)
	}
}

func TestWidgetVariantComponentsMismatch(t *testing.T) {
	root := repoRoot(t)
	doc := loadWidgetUsageDoc(t, root)
	renders, _ := asMap(usageWidget(t, doc, "layout", "flex")["renders"])
	renders["variants"] = map[string]any{"default": "Wrong"}
	c := &Checker{root: root}
	c.checkWidgetUsageRegistry("widgets.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-registry-mirror]") || !strings.Contains(errs, "renders must equal") {
		t.Fatalf("renders variants mismatch not reported:\n%s", errs)
	}
}

func TestWidgetComponentRegistryMissingRenderer(t *testing.T) {
	root := repoRoot(t)
	doc := loadWidgetUsageDoc(t, root)
	components, _ := asMap(doc["components"])
	delete(components, "ButtonWidget")
	c := &Checker{root: root}
	c.loadWidgetRegistry()
	c.checkWidgetComponents("widgets.yaml", doc)
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-component-registry]") || !strings.Contains(errs, "ButtonWidget") {
		t.Fatalf("missing renderer not reported:\n%s", errs)
	}
}

func TestWidgetRenderInterfaceRejectsMissingTarget(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.loadWidgetRegistry()
	spec := c.widgetRegistry["dropdown_menu"]
	spec.Renders.Props["label"] = "missing_prop"
	c.widgetRegistry["dropdown_menu"] = spec
	c.checkWidgetRenders()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-render-interface]") || !strings.Contains(errs, "missing prop missing_prop") {
		t.Fatalf("missing prop target not reported:\n%s", errs)
	}
}

func TestWidgetRenderInterfaceRequiresPagePropMapping(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.loadWidgetRegistry()
	spec := c.widgetRegistry["breadcrumb"]
	spec.Props["extra"] = widgetPropSpec{}
	c.widgetRegistry["breadcrumb"] = spec
	c.checkWidgetRenders()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-render-interface]") || !strings.Contains(errs, "props.extra has no renders.props mapping") {
		t.Fatalf("missing page prop mapping not reported:\n%s", errs)
	}
}

func TestWidgetRenderInterfaceRejectsMissingSlot(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.loadWidgetRegistry()
	spec := c.widgetRegistry["badge"]
	spec.Renders.Slots = []string{"missing_slot"}
	c.widgetRegistry["badge"] = spec
	c.checkWidgetRenders()
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "[widget-render-interface]") || !strings.Contains(errs, "missing_slot") {
		t.Fatalf("missing slot not reported:\n%s", errs)
	}
}

func TestComponentInterfaceReadsPropsAndSlots(t *testing.T) {
	c := &Checker{root: repoRoot(t)}
	iface := c.componentInterface("Breadcrumb")
	if !iface.Props["items"] || !iface.Props["label"] {
		t.Fatalf("Breadcrumb props parsed incorrectly: %+v", iface.Props)
	}
	generic := c.componentInterface("GenericWidget")
	if !generic.Props["as"] || !generic.Slots["default"] {
		t.Fatalf("GenericWidget interface parsed incorrectly: %+v", generic)
	}
}

func TestGenericWidgetsCarryTags(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.loadWidgetRegistry()
	generic := 0
	for name, spec := range c.widgetRegistry {
		if spec.Renders.Component != "GenericWidget" {
			if spec.Renders.Tag != "" {
				t.Errorf("widget %s declares tag for non-GenericWidget", name)
			}
			continue
		}
		generic++
		if spec.Renders.Tag == "" || !spec.Renders.Attrs {
			t.Errorf("widget %s GenericWidget must declare tag and attrs: true", name)
		}
	}
	if generic != 40 {
		t.Fatalf("GenericWidget widgets = %d, want 40", generic)
	}
}
