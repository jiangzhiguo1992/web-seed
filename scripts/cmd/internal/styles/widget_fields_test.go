package styles

import "testing"

func TestAllowedWidgetFieldsByPlacement(t *testing.T) {
	cases := []struct {
		name    string
		node    map[string]any
		allowed []string
		denied  []string
	}{
		{
			name:    "page",
			node:    map[string]any{"placements": []any{"page"}},
			allowed: []string{"base", "variants", "sizes", "responsive", "parts"},
			denied:  []string{"applies_to", "states"},
		},
		{
			name:    "control",
			node:    map[string]any{"placements": []any{"field_control"}},
			allowed: []string{"base", "applies_to", "states", "parts"},
			denied:  []string{"variants", "sizes", "responsive", "loading"},
		},
		{
			name:    "render",
			node:    map[string]any{"placements": []any{"field_render"}},
			allowed: []string{"base"},
			denied:  []string{"variants", "sizes", "parts", "applies_to", "states"},
		},
		{
			name:    "page and control",
			node:    map[string]any{"placements": []any{"page", "field_control"}},
			allowed: []string{"variants", "states", "applies_to", "sizes", "loading"},
			denied:  []string{"unknown"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allowed := AllowedWidgetFields(tc.node)
			for _, key := range tc.allowed {
				if !allowed[key] {
					t.Errorf("%s: %q should be allowed", tc.name, key)
				}
			}
			for _, key := range tc.denied {
				if allowed[key] {
					t.Errorf("%s: %q should be denied", tc.name, key)
				}
			}
		})
	}
}
