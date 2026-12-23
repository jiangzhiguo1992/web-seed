package check

import (
	"strings"
	"testing"
)

func TestFeatureFieldSensitivitySecretSourceField(t *testing.T) {
	c := &Checker{entities: map[string]*entityInfo{
		"data.entities.auth": {Fields: []entityFieldInfo{{
			Name: "PasswordHash", JSONName: "password_hash", Sensitivity: sensitivitySecret,
		}}},
	}}
	fd := &featureContainerDoc{
		ID:  "feature.pages.x",
		Rel: "x.yaml",
		Actions: map[string]any{
			"submit": map[string]any{
				"returns": []any{map[string]any{"id": "result", "type": "data.entities.auth"}},
			},
		},
		Sources: map[string]any{
			"form": map[string]any{
				"schemas": []any{map[string]any{"type": "data.entities.auth", "fields": []any{
					map[string]any{"id": "password_hash", "value": "data.entities.auth.password_hash", "type": "_types.basics.string", "edit": true},
				}}},
				"actions": []any{map[string]any{
					"action": "feature.pages.x.actions.submit", "kind": "by_returns",
				}},
			},
		},
	}
	c.checkFeatureFieldSensitivity(fd)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[page-field-sensitivity]") || !strings.Contains(got, "must declare secret: true") {
		t.Fatalf("secret source field must require secret: true: %v", c.errs)
	}

	c.errs = nil
	fd.SourceFields = nil
	fd.Sources["form"].(map[string]any)["schemas"].([]any)[0].(map[string]any)["fields"] = []any{
		map[string]any{"id": "password_hash", "value": "data.entities.auth.password_hash", "type": "_types.basics.string", "edit": false, "secret": true},
	}
	c.checkFeatureFieldSensitivity(fd)
	got = strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[page-field-sensitivity]") || !strings.Contains(got, "display widget must not bind secret field") {
		t.Fatalf("secret field without edit must be rejected: %v", c.errs)
	}
}
