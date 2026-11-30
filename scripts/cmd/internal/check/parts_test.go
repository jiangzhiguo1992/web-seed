package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

// partsComponents 是 styles.parts 与 ui-kit 组件的唯一映射；新增 data-part 绑定必须在这里登记。
var partsComponents = map[string]string{
	"avatar":          "Avatar.vue",
	"breadcrumb":      "Breadcrumb.vue",
	"command_palette": "CommandPalette.vue",
	"date_picker":     "DatePicker.vue",
	"dialog":          "Dialog.vue",
	"dropdown_menu":   "DropdownMenu.vue",
	"table":           "TableCore.vue",
	"tabs":            "Tabs.vue",
}

// TestStylePartsBindDOM 校验 _styles.parts 的 selector 使用 data-part，且组件真的输出了对应属性。
func TestStylePartsBindDOM(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		t.Fatalf("load styles: %v", err)
	}
	uiKit := filepath.Join(root, "apps/web/packages/ui-kit/src")
	checked := 0
	for widget, raw := range doc.WidgetRecipes() {
		recipe, ok := asMap(raw)
		if !ok {
			continue
		}
		parts, ok := asMap(recipe["parts"])
		if !ok {
			continue
		}
		file, mapped := partsComponents[widget]
		if !mapped {
			continue
		}
		source, err := os.ReadFile(filepath.Join(uiKit, file))
		if err != nil {
			t.Fatalf("%s: %v", widget, err)
		}
		for part, rawPart := range parts {
			if strings.HasPrefix(part, "$") {
				continue
			}
			partSpec, ok := asMap(rawPart)
			if !ok {
				continue
			}
			selector := stringValue(partSpec["selector"])
			if !strings.Contains(selector, "[data-part=") {
				t.Errorf("%s.%s selector %q must use [data-part=...]", widget, part, selector)
				continue
			}
			if !strings.Contains(string(source), `data-part="`+part+`"`) {
				t.Errorf("%s: %s does not render data-part=%q", widget, file, part)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no data-part bindings checked")
	}
}
