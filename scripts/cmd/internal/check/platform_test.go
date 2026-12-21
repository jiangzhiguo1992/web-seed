package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func environmentDoc() map[string]any {
	return map[string]any{
		"backend": []any{
			map[string]any{"id": "dev", "debug": true},
			map[string]any{"id": "prod", "debug": false},
		},
		"frontend": []any{
			map[string]any{"id": "dev", "debug": true},
			map[string]any{"id": "prod", "debug": false},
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
		"backend": []any{
			map[string]any{
				"id": "prod", "api_base_url": "http://api.example.com",
				"web_base_url": "https://admin.example.com",
				"security":     map[string]any{"require_https": true},
			},
		},
		"frontend": []any{
			map[string]any{
				"id": "prod", "api_base_url": "http://api.example.com",
				"web_base_url": "https://admin.example.com",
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
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.env")
	if err != nil {
		t.Fatal(err)
	}
	backend, ok := contractspec.FindField(schema.Fields, "backend")
	if !ok {
		t.Fatal("platform.env backend field missing")
	}
	doc := map[string]any{
		"backend": []any{
			map[string]any{"id": "dev", "description": "x", "api_base_url": "http://localhost:8080", "web_base_url": "http://localhost:5173"},
			map[string]any{"id": "dev", "description": "x", "api_base_url": "http://localhost:8080", "web_base_url": "http://localhost:5173"},
		},
	}
	c := &Checker{valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	c.validateValue(doc["backend"], backend, "platform.env.backend")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "dev"`) {
		t.Fatalf("schema must own duplicate environment id, got %v", c.errs)
	}
	c = &Checker{}
	c.checkEnvironmentShape("x.yaml", doc)
	if strings.Contains(strings.Join(c.errs, "\n"), "duplicate environment") {
		t.Fatalf("environment-shape must not duplicate schema.unique for duplicate env id: %v", c.errs)
	}
}

func TestEnvironmentRequiresMatchingFrontend(t *testing.T) {
	doc := map[string]any{
		"backend": []any{
			map[string]any{"id": "dev", "api_base_url": "http://localhost:8080", "web_base_url": "http://localhost:5173"},
			map[string]any{"id": "prod", "api_base_url": "https://api.example.com", "web_base_url": "https://admin.example.com"},
		},
		"frontend": []any{
			map[string]any{"id": "dev", "api_base_url": "http://localhost:8080", "web_base_url": "http://localhost:5173"},
		},
	}
	c := &Checker{}
	c.checkEnvironmentShape("x.yaml", doc)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "environment prod is declared in backend but missing from frontend") {
		t.Fatalf("missing frontend environment not reported: %v", c.errs)
	}
	c = &Checker{}
	doc["frontend"] = append([]any{}, map[string]any{"id": "dev", "api_base_url": "http://localhost:9999", "web_base_url": "http://localhost:5173"}, map[string]any{"id": "prod", "api_base_url": "https://api.example.com", "web_base_url": "https://admin.example.com"})
	c.checkEnvironmentShape("x.yaml", doc)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "frontend dev.api_base_url") || !strings.Contains(got, "must equal backend") {
		t.Fatalf("frontend/backend URL drift not reported: %v", c.errs)
	}
}

func TestPlatformEnvRepoHasBackendAndFrontend(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/env.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["configs"]; ok {
		t.Fatal("platform.env still declares configs")
	}
	ids := func(domain string) map[string]bool {
		out := map[string]bool{}
		for _, raw := range asList(doc[domain]) {
			item, _ := asMap(raw)
			out[stringValue(item["id"])] = true
		}
		return out
	}
	be, fe := ids("backend"), ids("frontend")
	if len(be) == 0 || len(be) != len(fe) {
		t.Fatalf("backend ids=%v frontend ids=%v must be non-empty and equal", be, fe)
	}
	for id := range be {
		if !fe[id] {
			t.Fatalf("frontend missing environment %s", id)
		}
	}
	for _, raw := range asList(doc["frontend"]) {
		item, _ := asMap(raw)
		for _, key := range []string{"id", "description", "api_base_url", "web_base_url", "debug"} {
			if _, ok := item[key]; !ok {
				t.Fatalf("frontend item missing %s: %v", key, item)
			}
		}
	}
}
