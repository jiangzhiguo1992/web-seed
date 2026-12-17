package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// TestRegistryHasNoStatusField 锁定 registry 去 status 的契约：
// 字段规范不得声明 status，实例不得包含 status，旧结构被严格 schema 校验拒绝。
func TestRegistryHasNoStatusField(t *testing.T) {
	root := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(root, "platform.registry")
	if err != nil {
		t.Fatal(err)
	}
	for _, fieldName := range []string{"clients", "modules"} {
		field, ok := contractspec.FindField(schema.Fields, fieldName)
		if !ok {
			t.Fatalf("platform.registry meta missing %s", fieldName)
		}
		if _, exists := contractspec.FindField(field.ItemFields, "status"); exists {
			t.Fatalf("platform.registry.%s must not declare status", fieldName)
		}
	}
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/registry.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range []string{"clients", "modules"} {
		items, _ := asMap(doc[group])
		for name, raw := range items {
			item, _ := asMap(raw)
			if _, exists := item["status"]; exists {
				t.Fatalf("registry %s.%s must not declare status", group, name)
			}
		}
	}
	// 旧字段不再兼容：给任一 client/module 加回 status 必须报 schema.unknown-field。
	for _, group := range []string{"clients", "modules"} {
		items, _ := asMap(doc[group])
		for name, raw := range items {
			item, _ := asMap(raw)
			item["status"] = "planning"
			c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
			c.validateDoc(doc, schema.Fields, "contracts/platform/registry.yaml")
			if !strings.Contains(strings.Join(c.errs, "\n"), "schema.unknown-field") {
				t.Fatalf("registry %s.%s.status was accepted as legacy field: %v", group, name, c.errs)
			}
			delete(item, "status")
			break
		}
	}
}
