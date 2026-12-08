// gen_widget_usage 把 _widgets + 页面 ui 投影为 contracts/features/widgets.yaml。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./gen_widget_usage -root ../..
//	go run ./gen_widget_usage -root ../.. -check
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type rendersDef struct {
	Component string
	Tag       string
	Attrs     bool
	Props     map[string]string
	Slots     []string
	Variants  map[string]string
}

type widgetDef struct {
	Name        string
	Description string
	Renders     rendersDef
	Placements  []string
	Variants    []string
}

type groupDef struct {
	Name        string
	Description string
	Widgets     []widgetDef
}

type usage struct {
	pages    map[string]bool
	variants map[string]bool
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "verify widgets.yaml is up to date")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	groups, err := loadWidgets(filepath.Join(abs, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		fail(err)
	}
	used, err := loadUsage(abs)
	if err != nil {
		fail(err)
	}
	components, err := loadComponents(abs, groups)
	if err != nil {
		fail(err)
	}
	body := render(groups, used, components)
	path := filepath.Join(abs, "contracts/features/widgets.yaml")
	if *check {
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, body) {
			fmt.Fprintln(os.Stderr, "gen_widget_usage: contracts/features/widgets.yaml is stale; run make gen-widget-usage")
			os.Exit(1)
		}
		fmt.Println("widget-usage: OK")
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("generated", path)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen_widget_usage:", err)
	os.Exit(1)
}

func loadWidgets(path string) ([]groupDef, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: top-level map required", path)
	}
	top := root.Content[0]
	byGroup := map[string]*groupDef{}
	for i := 0; i+1 < len(top.Content); i += 2 {
		groupName := top.Content[i].Value
		if groupName == "id" || groupName == "styles" || groupName == "summary" || strings.HasPrefix(groupName, "$") {
			continue
		}
		groupNode := top.Content[i+1]
		if groupNode.Kind != yaml.MappingNode {
			continue
		}
		group := &groupDef{Name: groupName, Description: mappingString(groupNode, "$description")}
		for j := 0; j+1 < len(groupNode.Content); j += 2 {
			name := groupNode.Content[j].Value
			if strings.HasPrefix(name, "$") {
				continue
			}
			widgetNode := groupNode.Content[j+1]
			if widgetNode.Kind != yaml.MappingNode {
				continue
			}
			rendersNode := mappingValue(widgetNode, "renders")
			attrs := false
			if rendersNode != nil {
				if value := mappingValue(rendersNode, "attrs"); value != nil {
					attrs = value.Tag == "!!bool" && value.Value == "true"
				}
			}
			group.Widgets = append(group.Widgets, widgetDef{
				Name:        name,
				Description: mappingString(widgetNode, "$description"),
				Renders: rendersDef{
					Component: mappingString(rendersNode, "component"),
					Tag:       mappingString(rendersNode, "tag"),
					Attrs:     attrs,
					Props:     mappingStringMap(rendersNode, "props"),
					Slots:     mappingStrings(rendersNode, "slots"),
					Variants:  mappingStringMap(rendersNode, "variants"),
				},
				Placements: mappingStrings(widgetNode, "placements"),
				Variants:   mappingKeys(widgetNode, "variants"),
			})
		}
		byGroup[groupName] = group
	}
	out := make([]groupDef, 0, len(byGroup))
	for i := 0; i+1 < len(top.Content); i += 2 {
		if group := byGroup[top.Content[i].Value]; group != nil {
			out = append(out, *group)
		}
	}
	return out, nil
}

func mappingString(node *yaml.Node, key string) string {
	if value := mappingValue(node, key); value != nil && value.Kind == yaml.ScalarNode {
		return value.Value
	}
	return ""
}

func mappingStrings(node *yaml.Node, key string) []string {
	value := mappingValue(node, key)
	if value == nil || value.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]string, 0, len(value.Content))
	for _, item := range value.Content {
		if item.Kind == yaml.ScalarNode && !strings.HasPrefix(item.Value, "$") {
			out = append(out, item.Value)
		}
	}
	return out
}

func mappingStringMap(node *yaml.Node, key string) map[string]string {
	value := mappingValue(node, key)
	if value == nil || value.Kind != yaml.MappingNode {
		return nil
	}
	out := map[string]string{}
	for i := 0; i+1 < len(value.Content); i += 2 {
		name := value.Content[i].Value
		if !strings.HasPrefix(name, "$") && value.Content[i+1].Kind == yaml.ScalarNode {
			out[name] = value.Content[i+1].Value
		}
	}
	return out
}

func mappingKeys(node *yaml.Node, key string) []string {
	value := mappingValue(node, key)
	if value == nil || value.Kind != yaml.MappingNode {
		return nil
	}
	out := make([]string, 0, len(value.Content)/2)
	for i := 0; i+1 < len(value.Content); i += 2 {
		name := value.Content[i].Value
		if !strings.HasPrefix(name, "$") {
			out = append(out, name)
		}
	}
	return out
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func loadUsage(root string) (map[string]*usage, error) {
	out := map[string]*usage{}
	files, err := filepath.Glob(filepath.Join(root, "contracts/features/pages/*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		pageID, _ := doc["id"].(string)
		ui, _ := doc["ui"].(map[string]any)
		for _, slot := range []string{"header", "footer", "nav", "aside", "body"} {
			walkUsage(ui[slot], pageID, out)
		}
	}
	return out, nil
}

func walkUsage(raw any, pageID string, out map[string]*usage) {
	for _, item := range asList(raw) {
		entry, _ := item.(map[string]any)
		if entry == nil {
			continue
		}
		ref, _ := entry["widget"].(string)
		parts := strings.Split(ref, ".")
		if len(parts) >= 5 && parts[0] == "_widgets" {
			key := parts[1] + "." + parts[2]
			if out[key] == nil {
				out[key] = &usage{pages: map[string]bool{}, variants: map[string]bool{}}
			}
			out[key].pages[pageID] = true
			for _, variant := range parts[4:] {
				out[key].variants[variant] = true
			}
		}
		walkUsage(entry["children"], pageID, out)
	}
}

type componentDef struct {
	Name   string
	Kind   string
	Path   string
	UsedBy []string
}

var componentExportRe = regexp.MustCompile(`export\s+const\s+([A-Z][A-Za-z0-9_]*)`)

// loadComponents 把 ui-kit 的全部 SFC 与 generated 导出组件登记为组件清单。
func loadComponents(root string, groups []groupDef) ([]componentDef, error) {
	usedBy := map[string]map[string]bool{}
	add := func(component, widget string) {
		if component == "" {
			return
		}
		if usedBy[component] == nil {
			usedBy[component] = map[string]bool{}
		}
		usedBy[component][widget] = true
	}
	for _, group := range groups {
		for _, widget := range group.Widgets {
			add(widget.Renders.Component, group.Name+"."+widget.Name)
			for _, component := range widget.Renders.Variants {
				add(component, group.Name+"."+widget.Name)
			}
		}
	}
	for component, widgets := range map[string][]string{
		"Button":    {"action.button"},
		"Table":     {"display.table"},
		"TableCore": {"display.table"},
		"Drawer":    {"feedback.drawer"},
		"DataGrid":  {},
	} {
		for _, widget := range widgets {
			add(component, widget)
		}
	}
	out := map[string]componentDef{}
	files, err := filepath.Glob(filepath.Join(root, "apps/web/packages/ui-kit/src/*.vue"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".vue")
		out[name] = componentDef{Name: name, Kind: "sfc", Path: rel(root, file)}
	}
	files, err = filepath.Glob(filepath.Join(root, "apps/web/packages/ui-kit/src/generated/*.ts"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		for _, match := range componentExportRe.FindAllStringSubmatch(string(raw), -1) {
			name := match[1]
			if _, exists := out[name]; !exists {
				out[name] = componentDef{Name: name, Kind: "generated", Path: rel(root, file)}
			}
		}
	}
	names := make([]string, 0, len(out))
	for name := range out {
		names = append(names, name)
	}
	sort.Strings(names)
	result := make([]componentDef, 0, len(names))
	for _, name := range names {
		component := out[name]
		for widget := range usedBy[name] {
			component.UsedBy = append(component.UsedBy, widget)
		}
		sort.Strings(component.UsedBy)
		result = append(result, component)
	}
	return result, nil
}

func rel(root, path string) string {
	value, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(value)
}

func render(groups []groupDef, used map[string]*usage, components []componentDef) []byte {
	var b strings.Builder
	b.WriteString("# 全局 widget 使用注册；由 make gen-widget-usage 从 _widgets + 页面 ui 生成。\n\n")
	b.WriteString("id: feature.widgets\nsummary: \"全局 widget 使用注册\"\nschema_version: 1\nstability: draft\n")
	b.WriteString("do_not:\n")
	b.WriteString("  - \"widget 定义、renders、placements 与 variants 只在 _meta/_widgets.yaml；本文件只做全量投影\"\n")
	b.WriteString("  - \"本文件由 make gen-widget-usage 生成；不要手改 pages/used_variants，改页面后重新生成\"\n\n")
	b.WriteString("widgets:\n")
	for _, group := range groups {
		fmt.Fprintf(&b, "  %s:\n", group.Name)
		fmt.Fprintf(&b, "    $description: %q\n", group.Description)
		for _, widget := range group.Widgets {
			key := group.Name + "." + widget.Name
			u := used[key]
			pages := sortedKeys(u)
			variants := sortedVariantKeys(u)
			fmt.Fprintf(&b, "    %s:\n", widget.Name)
			fmt.Fprintf(&b, "      $description: %q\n", widget.Description)
			b.WriteString("      renders:\n")
			fmt.Fprintf(&b, "        component: %s\n", widget.Renders.Component)
			if widget.Renders.Tag != "" {
				fmt.Fprintf(&b, "        tag: %s\n", widget.Renders.Tag)
			}
			if widget.Renders.Attrs {
				b.WriteString("        attrs: true\n")
			}
			if len(widget.Renders.Props) > 0 {
				b.WriteString("        props:\n")
				for _, key := range sortedMapKeys(widget.Renders.Props) {
					fmt.Fprintf(&b, "          %s: %q\n", key, widget.Renders.Props[key])
				}
			}
			if len(widget.Renders.Slots) > 0 {
				fmt.Fprintf(&b, "        slots: %s\n", listLiteral(widget.Renders.Slots))
			}
			if len(widget.Renders.Variants) > 0 {
				b.WriteString("        variants:\n")
				for _, key := range sortedMapKeys(widget.Renders.Variants) {
					fmt.Fprintf(&b, "          %s: %s\n", key, widget.Renders.Variants[key])
				}
			}
			fmt.Fprintf(&b, "      placements: %s\n", listLiteral(widget.Placements))
			fmt.Fprintf(&b, "      variants: %s\n", listLiteral(widget.Variants))
			fmt.Fprintf(&b, "      used_variants: %s\n", listLiteral(variants))
			if len(pages) == 0 {
				b.WriteString("      pages: [ ]\n\n")
				continue
			}
			b.WriteString("      pages:\n")
			for _, page := range pages {
				fmt.Fprintf(&b, "        - %s\n", page)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("components:\n")
	for _, component := range components {
		fmt.Fprintf(&b, "  %s:\n", component.Name)
		fmt.Fprintf(&b, "    kind: %s\n", component.Kind)
		fmt.Fprintf(&b, "    path: %s\n", component.Path)
		fmt.Fprintf(&b, "    used_by: %s\n", listLiteral(component.UsedBy))
	}
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

func listLiteral(items []string) string {
	if len(items) == 0 {
		return "[ ]"
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if item == "*" {
			parts = append(parts, `"*"`)
			continue
		}
		parts = append(parts, item)
	}
	return "[ " + strings.Join(parts, ", ") + " ]"
}

func sortedMapKeys(values map[string]string) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func sortedKeys(u *usage) []string {
	if u == nil {
		return nil
	}
	out := make([]string, 0, len(u.pages))
	for key := range u.pages {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func sortedVariantKeys(u *usage) []string {
	if u == nil {
		return nil
	}
	out := make([]string, 0, len(u.variants))
	for key := range u.variants {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func asList(value any) []any {
	if list, ok := value.([]any); ok {
		return list
	}
	return nil
}
