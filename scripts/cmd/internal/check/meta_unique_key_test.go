package check

import (
	"strings"
	"testing"
)

func TestValidateFieldTypesRequiresUniqueKeyForIDItems(t *testing.T) {
	idField := Field{Name: "id", Type: "_types.basics.string", Required: true}
	cases := []struct {
		name  string
		field Field
		want  string
	}{
		{
			name:  "list object with id requires unique_key id",
			field: Field{Name: "items", Type: "_types.structures.list<_types.structures.object>", ItemFields: []Field{idField}},
			want:  "item_fields.id requires unique_key: id",
		},
		{
			name:  "map of object list with id requires unique_key id",
			field: Field{Name: "groups", Type: "_types.structures.map<_types.basics.string, _types.structures.list<_types.structures.object>>", ItemFields: []Field{idField}},
			want:  "item_fields.id requires unique_key: id",
		},
		{
			name:  "node_ref list with id requires unique_key id",
			field: Field{Name: "nodes", Type: "_types.structures.list<_types.structures.object>", NodeRef: "item", NodeFields: []Field{idField}},
			want:  "item_fields.id requires unique_key: id",
		},
		{
			name:  "list object with id and unique_key id is valid",
			field: Field{Name: "items", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "id", ItemFields: []Field{idField}},
		},
		{
			name:  "map of object list with unique_key id is valid",
			field: Field{Name: "groups", Type: "_types.structures.map<_types.basics.string, _types.structures.list<_types.structures.object>>", UniqueKey: "id", ItemFields: []Field{idField}},
		},
		{
			name:  "node_ref list with unique_key id is valid",
			field: Field{Name: "nodes", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "id", NodeRef: "item", NodeFields: []Field{idField}},
		},
	}
	vt := testValueTypes()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateFieldTypes([]Field{tc.field}, vt, false)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestUniqueKeyEnforcedForNestedMapLists(t *testing.T) {
	idField := Field{Name: "id", Type: "_types.basics.string", Required: true}
	field := Field{
		Name:       "groups",
		Type:       "_types.structures.map<_types.basics.string, _types.structures.list<_types.structures.object>>",
		UniqueKey:  "id",
		ItemFields: []Field{idField},
	}
	c := &Checker{valueTypes: testValueTypes()}
	c.validateValue(map[string]any{
		"g": []any{
			map[string]any{"id": "same"},
			map[string]any{"id": "same"},
		},
	}, field, "groups")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "same"`) {
		t.Fatalf("map<list<object>> duplicate id not reported: %v", c.errs)
	}
}

func TestUniqueKeyEnforcedForNodeRefLists(t *testing.T) {
	idField := Field{Name: "id", Type: "_types.basics.string", Required: true}
	field := Field{
		Name:       "nodes",
		Type:       "_types.structures.list<_types.structures.object>",
		UniqueKey:  "id",
		NodeFields: []Field{idField},
	}
	c := &Checker{valueTypes: testValueTypes()}
	c.validateValue([]any{
		map[string]any{"id": "same"},
		map[string]any{"id": "same"},
	}, field, "nodes")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "same"`) {
		t.Fatalf("node_ref duplicate id not reported: %v", c.errs)
	}
}
