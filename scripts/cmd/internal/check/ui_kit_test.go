package check

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// uiKitCase 把一个 ui-kit 组件的 prop 联合类型绑定到 _widgets.yaml 的变体/size 枚举。
// 组件没有 default 而契约有 default 时，allowMissingDefault=true（default 由组件运行时定义）。
type uiKitCase struct {
	file                string
	prop                string
	widget              string
	kind                string // variants | prop
	allowMissingDefault bool
}

var uiKitCases = []uiKitCase{
	{file: "Button.vue", prop: "intent", widget: "button", kind: "variants"},
	{file: "Button.vue", prop: "size", widget: "button", kind: "prop"},
	{file: "Badge.vue", prop: "variant", widget: "badge", kind: "variants"},
	{file: "Table.vue", prop: "variant", widget: "table", kind: "variants"},
	{file: "Table.vue", prop: "density", widget: "table", kind: "prop"},
	{file: "Tabs.vue", prop: "variant", widget: "tabs", kind: "variants"},
	{file: "Drawer.vue", prop: "side", widget: "drawer", kind: "variants", allowMissingDefault: true},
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
	for _, tc := range uiKitCases {
		spec, ok := c.widgetRegistry[tc.widget]
		if !ok {
			t.Fatalf("widget %q is not registered", tc.widget)
		}
		want, ok := expectedUIKitUnion(spec, tc)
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
		if !sameSet(got, want) {
			t.Errorf("%s.%s union %v does not match contract %v", tc.file, tc.prop, sortedSet(got), sortedSet(want))
		}
	}
}

func expectedUIKitUnion(spec widgetSpec, tc uiKitCase) (map[string]bool, bool) {
	if tc.kind == "variants" {
		out := map[string]bool{}
		for _, variant := range spec.Variants {
			out[variant.Name] = true
		}
		return out, len(out) > 0
	}
	for _, prop := range spec.Props {
		if prop.Name != tc.prop || len(prop.Enum) == 0 {
			continue
		}
		out := map[string]bool{}
		for _, value := range prop.Enum {
			out[value] = true
		}
		return out, true
	}
	return nil, false
}

func readUIKitUnion(path, prop string) (map[string]bool, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	src := string(b)
	if strings.HasSuffix(path, "toast.ts") {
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
