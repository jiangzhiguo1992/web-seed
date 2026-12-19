package main

import (
	"strings"
	"testing"
)

func TestRenderWritesAllWidgetsAndFullPaths(t *testing.T) {
	groups := []groupDef{{
		Name:    "action",
		Widgets: []widgetDef{{Name: "button", Variants: []string{"default"}}, {Name: "toggle"}},
	}}
	used := map[string]*usage{
		"action.button.default": {paths: map[string]bool{"feature.pages.account_list.ui.body.actions": true}},
	}
	body := string(render(groups, used))
	for _, want := range []string{
		"widgets:\n  action:\n    button:\n      default:\n        - feature.pages.account_list.ui.body.actions",
		"toggle: { }",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("render output missing %q:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"pages:", "renders:", "components:", "used_variants:"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("render output must not contain %q:\n%s", unwanted, body)
		}
	}
}
