package check

import (
	"strings"
	"testing"
)

func environmentDoc() map[string]any {
	return map[string]any{
		"configs": []any{
			map[string]any{"name": "dev", "debug": true},
			map[string]any{"name": "prod", "debug": false},
		},
	}
}

func TestEnvironmentConfigsMayDiffer(t *testing.T) {
	c := &Checker{}
	c.checkEnvironmentShape("x.yaml", environmentDoc())
	if len(c.errs) != 0 {
		t.Fatalf("valid configs reported: %v", c.errs)
	}
}

func TestEnvironmentHTTPS(t *testing.T) {
	doc := map[string]any{
		"configs": []any{
			map[string]any{
				"name": "prod", "api_base_url": "http://api.example.com",
				"web_base_url": "https://admin.example.com",
				"security":     map[string]any{"require_https": true},
			},
		},
	}
	c := &Checker{}
	c.checkEnvironmentShape("x.yaml", doc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "api_base_url must use https") {
		t.Fatalf("http base url not reported: %v", c.errs)
	}
	if strings.Contains(strings.Join(c.errs, "\n"), "web_base_url must use https") {
		t.Fatalf("https web base url reported: %v", c.errs)
	}
}

func TestEnvironmentDuplicateName(t *testing.T) {
	doc := map[string]any{
		"configs": []any{
			map[string]any{"name": "dev", "debug": true},
			map[string]any{"name": "dev", "debug": false},
		},
	}
	c := &Checker{}
	c.checkEnvironmentShape("x.yaml", doc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate environment dev") {
		t.Fatalf("duplicate environment not reported: %v", c.errs)
	}
}
