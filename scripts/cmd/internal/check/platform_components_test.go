package check

import (
	"strings"
	"testing"
)

func TestPlatformComponentsContract(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkPlatformContracts()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("platform.architecture.components contract reported errors:\n%s", errs)
	}
}

func TestPlatformComponentsDetectsMissing(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(root + "/contracts/platform/architecture/components.yaml")
	if err != nil {
		t.Fatal(err)
	}
	items, _ := doc["items"].([]any)
	if len(items) == 0 {
		t.Fatal("components fixture is empty")
	}
	doc["items"] = items[1:]
	c := &Checker{root: root}
	c.checkPlatformComponents("components.yaml", doc)
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "[component-registry]") || !strings.Contains(errs, "missing from platform.architecture.components") {
		t.Fatalf("missing component not reported:\n%s", errs)
	}
}

func TestPlatformComponentsDetectsExtra(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(root + "/contracts/platform/architecture/components.yaml")
	if err != nil {
		t.Fatal(err)
	}
	items, _ := doc["items"].([]any)
	doc["items"] = append(items, map[string]any{"name": "NotAComponent", "kind": "sfc", "path": "apps/web/packages/ui-kit/src/NotAComponent.vue"})
	c := &Checker{root: root}
	c.checkPlatformComponents("components.yaml", doc)
	if errs := strings.Join(c.errs, "\n"); !strings.Contains(errs, "[component-registry]") || !strings.Contains(errs, "NotAComponent") {
		t.Fatalf("extra component not reported:\n%s", errs)
	}
}
