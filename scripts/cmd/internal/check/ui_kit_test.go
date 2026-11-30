package check

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// uiKitCase 把一个 ui-kit 组件的 prop 联合类型绑定到 _widgets.yaml 的变体/size 枚举。
// 组件没有 default 而契约有 default 时，allowMissingDefault=true（default 由组件运行时定义）。
type uiKitCase struct {
	file                string
	prop                string
	widget              string
	kind                string // variants | prop
	axis                string // 仅 kind=variants；空表示不限轴
	allowMissingDefault bool
	allowExtraDefault   bool
}

var uiKitCases = []uiKitCase{
	{file: "Button.vue", prop: "intent", widget: "button", kind: "variants", axis: "intent"},
	{file: "Button.vue", prop: "size", widget: "button", kind: "prop"},
	{file: "Badge.vue", prop: "variant", widget: "badge", kind: "variants"},
	{file: "Tabs.vue", prop: "variant", widget: "tabs", kind: "variants"},
	{file: "Drawer.vue", prop: "side", widget: "drawer", kind: "variants", allowMissingDefault: true},
	{file: "generated/flex.ts", prop: "FlexDirection", widget: "flex", kind: "variants", axis: "direction"},
	{file: "generated/flex.ts", prop: "FlexAlign", widget: "flex", kind: "variants", axis: "align"},
	{file: "generated/button.ts", prop: "ButtonShape", widget: "button", kind: "variants", axis: "shape", allowExtraDefault: true},
	{file: "generated/button.ts", prop: "ButtonWidth", widget: "button", kind: "variants", axis: "width", allowExtraDefault: true},
	{file: "generated/table.ts", prop: "TableView", widget: "table", kind: "variants", axis: "view"},
	{file: "generated/table.ts", prop: "TableSize", widget: "table", kind: "variants", axis: "size", allowExtraDefault: true},
	{file: "generated/panels.ts", prop: "PanelSide", widget: "drawer", kind: "variants", axis: "side"},
	{file: "generated/panels.ts", prop: "PanelSide", widget: "sheet", kind: "variants", axis: "side"},
	{file: "Progress.vue", prop: "variant", widget: "progress", kind: "variants"},
	{file: "Chart.vue", prop: "type", widget: "chart", kind: "variants", allowMissingDefault: true},
	{file: "Chart.vue", prop: "size", widget: "chart", kind: "prop"},
	{file: "Avatar.vue", prop: "size", widget: "avatar", kind: "prop"},
	{file: "Spinner.vue", prop: "size", widget: "spinner", kind: "prop"},
	{file: "toast.ts", prop: "ToastTone", widget: "toast", kind: "variants"},
}

var quotedUnionRe = regexp.MustCompile(`'([^']+)'`)

func TestUIKitVariantUnionsMatchContract(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	c.loadWidgetRegistry()
	if errs := strings.Join(c.errs, "\n"); errs != "" {
		t.Fatalf("widget registry failed:\n%s", errs)
	}
	recipeSizes := loadRecipeSizes(t, filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	for _, tc := range uiKitCases {
		spec, ok := c.widgetRegistry[tc.widget]
		if !ok {
			t.Fatalf("widget %q is not registered", tc.widget)
		}
		want, ok := expectedUIKitUnion(spec, tc, recipeSizes)
		if !ok {
			t.Fatalf("%s.%s: no contract union for widget %s", tc.file, tc.prop, tc.widget)
		}
		got, ok := readUIKitUnion(filepath.Join(root, "apps/web/packages/ui-kit/src", tc.file), tc.prop)
		if !ok {
			t.Fatalf("%s: prop/type %s not found", tc.file, tc.prop)
		}
		if tc.allowMissingDefault {
			delete(want, "default")
		}
		if tc.allowExtraDefault {
			delete(got, "default")
		}
		if !sameSet(got, want) {
			t.Errorf("%s.%s union %v does not match contract %v", tc.file, tc.prop, sortedSet(got), sortedSet(want))
		}
	}
}

// TestUIKitCvaClassesMatchKey 阻止 cva 把 row 映射到 col 这类“键与类不一致”的实现漂移。
func TestUIKitCvaClassesMatchKey(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "apps/web/packages/ui-kit/src")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	blockRe := regexp.MustCompile(`(?s)cva\([^,]+,\s*\{(.*?)\n\}\)`)
	entryRe := regexp.MustCompile(`(?m)^\s{6}([a-z][a-z0-9_]*): '([^']*)',$`)
	checked := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".vue") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		match := blockRe.FindStringSubmatch(string(b))
		if match == nil {
			continue
		}
		prefix := "ui-" + strings.ToLower(strings.TrimSuffix(entry.Name(), ".vue"))
		for _, item := range entryRe.FindAllStringSubmatch(match[1], -1) {
			key, class := item[1], item[2]
			if class == "" || strings.Contains(class, " ") {
				continue
			}
			if want := prefix + "--" + key; class != want {
				t.Errorf("%s: variant %s maps to %q, want %q", entry.Name(), key, class, want)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no cva variant mappings checked")
	}
}

func loadRecipeSizes(t *testing.T, path string) map[string][]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := yaml.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for groupName, rawGroup := range raw {
		if groupName == "id" || groupName == "styles" || groupName == "summary" || strings.HasPrefix(groupName, "$") {
			continue
		}
		group, _ := rawGroup.(map[string]any)
		for widget, rawRecipe := range group {
			if strings.HasPrefix(widget, "$") {
				continue
			}
			recipe, _ := rawRecipe.(map[string]any)
			sizes, _ := recipe["sizes"].(map[string]any)
			for name := range sizes {
				if !strings.HasPrefix(name, "$") {
					out[widget] = append(out[widget], name)
				}
			}
			sort.Strings(out[widget])
		}
	}
	return out
}

func expectedUIKitUnion(spec widgetSpec, tc uiKitCase, recipeSizes map[string][]string) (map[string]bool, bool) {
	if tc.kind == "variants" {
		out := map[string]bool{}
		for _, variant := range spec.Variants {
			if tc.axis != "" && widgetVariantAxis(variant) != tc.axis {
				continue
			}
			out[variant.Name] = true
		}
		return out, len(out) > 0
	}
	values := recipeSizes[tc.widget]
	if len(values) == 0 {
		return nil, false
	}
	out := map[string]bool{}
	for _, value := range values {
		out[value] = true
	}
	return out, true
}

func readUIKitUnion(path, prop string) (map[string]bool, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	src := string(b)
	if strings.HasSuffix(path, "toast.ts") || (strings.Contains(path, "/generated/") && strings.HasSuffix(path, ".ts")) {
		return readTypeAliasUnion(src, prop)
	}
	props := regexp.MustCompile(`(?s)defineProps<\{(.*?)\}>\s*\(`).FindStringSubmatch(src)
	if props == nil {
		return nil, false
	}
	re := regexp.MustCompile(`(?m)\b` + regexp.QuoteMeta(prop) + `\??\s*:\s*([^\n]+)`)
	match := re.FindStringSubmatch(props[1])
	if match == nil {
		return nil, false
	}
	union := match[1]
	if !strings.Contains(union, "'") {
		alias := strings.TrimSpace(union)
		return readTypeAliasUnion(src, alias)
	}
	return quotedSet(union), true
}

func readTypeAliasUnion(src, name string) (map[string]bool, bool) {
	re := regexp.MustCompile(`(?m)\btype\s+` + regexp.QuoteMeta(name) + `\s*=\s*([^\n]+)`)
	match := re.FindStringSubmatch(src)
	if match == nil {
		return nil, false
	}
	return quotedSet(match[1]), true
}

func quotedSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, match := range quotedUnionRe.FindAllStringSubmatch(s, -1) {
		out[match[1]] = true
	}
	return out
}

func sortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func TestUIKitPublicExportsDoNotExposeSource(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "apps/web/packages/ui-kit/package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"./src/*"`) {
		t.Fatal("ui-kit must not expose ./src/*; components must be imported from the package index")
	}
}
