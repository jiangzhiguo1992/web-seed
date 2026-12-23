package check

import (
	"strings"
	"testing"
)

func TestFeatureWidgetsContract(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkFeatureWidgets()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("feature.widgets contract reported errors:\n%s", errs)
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
	if generic != 42 {
		t.Fatalf("GenericWidget widgets = %d, want 42", generic)
	}
}

func TestWidgetUsageRuleID(t *testing.T) {
	mustContainRule(t, []string{"[widget-usage-coverage] fixture"}, "widget-usage-coverage")
}
