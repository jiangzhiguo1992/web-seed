package main

import (
	"strings"
	"testing"
)

func TestRenderIncludesRendersAndComponentRegistry(t *testing.T) {
	groups := []groupDef{{
		Name:        "layout",
		Description: "布局容器",
		Widgets: []widgetDef{{
			Name:        "section",
			Description: "区块",
			Renders: rendersDef{
				Component: "GenericWidget",
				Tag:       "section",
				Attrs:     true,
				Slots:     []string{"default"},
			},
			Placements: []string{"page"},
			Variants:   []string{"default"},
		}},
	}}
	used := map[string]*usage{"layout.section": {pages: map[string]bool{"feature.pages.home": true}, variants: map[string]bool{"default": true}}}
	components := []componentDef{{Name: "GenericWidget", Kind: "generated", Path: "apps/web/packages/ui-kit/src/generated/renderers.ts", UsedBy: []string{"layout.section"}}}
	body := string(render(groups, used, components))
	for _, want := range []string{
		"renders:\n        component: GenericWidget\n        tag: section\n        attrs: true\n        slots: [ default ]",
		"components:\n  GenericWidget:\n    kind: generated",
		"used_variants: [ default ]",
		"pages:\n        - feature.pages.home",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("render output missing %q:\n%s", want, body)
		}
	}
}
