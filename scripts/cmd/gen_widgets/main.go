// gen_widgets 把结构性轴生成固定组件与契约测试，页面不再手选结构 variant。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

type widgetsDoc struct {
	Groups      map[string]map[string]widget
	GroupOrder  []string
	WidgetOrder map[string][]string
}

type widgetRenders struct {
	Component string
	Tag       string
	Attrs     bool
	Props     map[string]string
	Slots     []string
	Variants  map[string]string
}

type widget struct {
	Name         string
	Renders      widgetRenders
	Sizes        map[string]any
	Variants     map[string]variant
	VariantOrder []string
}

type variant struct {
	Axis string
}

type generated struct {
	Path string
	Body []byte
}

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "verify generated files are current")
	flag.Parse()

	files, err := render(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen_widgets:", err)
		os.Exit(1)
	}
	for _, file := range files {
		path := filepath.Join(*root, file.Path)
		if *check {
			current, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(current, file.Body) {
				fmt.Fprintf(os.Stderr, "gen_widgets: %s is stale; run make gen-widgets\n", file.Path)
				os.Exit(1)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "gen_widgets:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(path, file.Body, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "gen_widgets:", err)
			os.Exit(1)
		}
		fmt.Printf("generated %s\n", path)
	}
	if *check {
		fmt.Println("widgets: OK")
	}
}

func render(root string) ([]generated, error) {
	doc, err := loadWidgets(filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		return nil, err
	}
	flex, ok := findWidget(doc, "flex")
	if !ok {
		return nil, fmt.Errorf("widget flex is not registered")
	}
	button, ok := findWidget(doc, "button")
	if !ok {
		return nil, fmt.Errorf("widget button is not registered")
	}
	table, ok := findWidget(doc, "table")
	if !ok {
		return nil, fmt.Errorf("widget table is not registered")
	}
	drawer, ok := findWidget(doc, "drawer")
	if !ok {
		return nil, fmt.Errorf("widget drawer is not registered")
	}
	flexDirections := axisValues(flex, "direction")
	if !sameSet(flexDirections, []string{"col", "column", "default", "row"}) {
		return nil, fmt.Errorf("flex direction axis must be default/row/column/col, got %v", sorted(flexDirections))
	}
	flexAligns := axisValues(flex, "align")
	if len(flexAligns) == 0 {
		return nil, fmt.Errorf("flex align axis must not be empty")
	}
	flexWraps := axisValues(flex, "wrap")
	if !sameSet(flexWraps, []string{"wrap"}) {
		return nil, fmt.Errorf("flex wrap axis must be exactly wrap, got %v", sorted(flexWraps))
	}

	buttonIntents := axisValues(button, "intent")
	buttonShapes := axisValues(button, "shape")
	buttonWidths := axisValues(button, "width")
	if !sameSet(buttonShapes, []string{"icon"}) {
		return nil, fmt.Errorf("button shape axis must be icon, got %v", sorted(buttonShapes))
	}
	if !sameSet(buttonWidths, []string{"block"}) {
		return nil, fmt.Errorf("button width axis must be block, got %v", sorted(buttonWidths))
	}
	buttonSizes := recipeSizes(doc, "action", "button")
	if len(buttonSizes) == 0 {
		return nil, fmt.Errorf("button size enum must not be empty")
	}

	tableViews := axisValues(table, "view")
	tableSizes := axisValues(table, "size")
	if !sameSet(tableViews, []string{"default", "list", "tree"}) {
		return nil, fmt.Errorf("table view axis must be default/list/tree, got %v", sorted(tableViews))
	}
	if !sameSet(tableSizes, []string{"compact"}) {
		return nil, fmt.Errorf("table size axis must be exactly compact, got %v", sorted(tableSizes))
	}
	panelSides := []string{"default", "left", "right", "bottom"}
	if !sameSet(axisValues(drawer, "side"), panelSides) {
		return nil, fmt.Errorf("drawer side axis must be %v, got %v", panelSides, sorted(axisValues(drawer, "side")))
	}
	for name, keys := range map[string][]string{
		"flex":   {"default", "row", "column", "col"},
		"button": {"default:default", "icon:default", "default:block", "icon:block"},
		"table":  {"default", "list", "tree"},
		"drawer": {"default", "left", "right", "bottom"},
	} {
		item, ok := findWidget(doc, name)
		if !ok {
			return nil, fmt.Errorf("widget %s is not registered", name)
		}
		for _, key := range keys {
			if item.Renders.Variants[key] == "" {
				return nil, fmt.Errorf("widget %s renders.variants.%s must declare a component", name, key)
			}
		}
	}
	return []generated{
		{Path: "apps/web/packages/ui-kit/src/generated/flex.ts", Body: flexComponent(flexDirections, flexAligns, flex.Renders.Variants)},
		{Path: "apps/web/packages/ui-kit/src/generated/button.ts", Body: buttonComponent(buttonIntents, buttonSizes, buttonShapes, buttonWidths, button.Renders.Variants)},
		{Path: "apps/web/packages/ui-kit/src/generated/table.ts", Body: tableComponent(tableViews, tableSizes, table.Renders.Variants)},
		{Path: "apps/web/packages/ui-kit/src/generated/panels.ts", Body: panelComponent(panelSides, drawer.Renders.Variants)},
		{Path: "apps/web/packages/ui-kit/src/generated/renderers.ts", Body: rendererComponents(doc, root)},
		{Path: "apps/web/admin/src/generated/WidgetHarness.vue", Body: widgetHarness()},
		{Path: "apps/web/admin/e2e/widgets.generated.spec.ts", Body: widgetSpec()},
	}, nil
}

// rendererComponents 从 _widgets.renders 生成组件注册表：
// 具体组件直接导入，GenericWidget 统一承载所有 attrs 型 widget。
func rendererComponents(doc widgetsDoc, root string) []byte {
	known := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(root, "apps/web/packages/ui-kit/src/*.vue"))
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".vue")
		known[name] = fmt.Sprintf("import %s from '../%s.vue'", name, name)
	}
	for name, module := range map[string]string{
		"FlexRow": "./flex", "FlexColumn": "./flex", "FlexCol": "./flex", "FlexWidget": "./flex",
		"TextButton": "./button", "IconButton": "./button", "BlockButton": "./button", "IconBlockButton": "./button", "ButtonWidget": "./button",
		"TableDefault": "./table", "TableList": "./table", "TableTree": "./table", "TableWidget": "./table",
		"DrawerDefault": "./panels", "DrawerLeft": "./panels", "DrawerRight": "./panels", "DrawerBottom": "./panels", "DrawerWidget": "./panels",
	} {
		known[name] = fmt.Sprintf("import { %s } from '%s'", name, module)
	}

	var imports []string
	var order []struct{ widget, component, tag string }
	for _, group := range doc.GroupOrder {
		for _, name := range doc.WidgetOrder[group] {
			item := doc.Groups[group][name]
			component := item.Renders.Component
			if component == "" {
				component = "MissingComponent"
			}
			if line, ok := known[component]; ok {
				imports = append(imports, line)
			}
			order = append(order, struct{ widget, component, tag string }{widget: name, component: component, tag: item.Renders.Tag})
		}
	}
	imports = uniqueSorted(imports)

	var b bytes.Buffer
	b.WriteString("// Code generated by gen_widgets; DO NOT EDIT.\n\n")
	b.WriteString("import { defineComponent, h, type PropType } from 'vue'\n")
	for _, line := range imports {
		b.WriteString(line + "\n")
	}
	b.WriteString("\nfunction createRenderer(name: string, tag: string) {\n")
	b.WriteString("  return defineComponent({\n")
	b.WriteString("    name,\n")
	b.WriteString("    inheritAttrs: false,\n")
	b.WriteString("    props: { as: { type: String as PropType<string>, default: tag } },\n")
	b.WriteString("    setup(props, { attrs, slots }) {\n")
	b.WriteString("      return () => h(props.as, attrs, slots.default?.())\n")
	b.WriteString("    },\n")
	b.WriteString("  })\n")
	b.WriteString("}\n\n")
	b.WriteString("export const GenericWidget = createRenderer('GenericWidget', 'div')\n\n")
	b.WriteString("export const widgetRenderers = {\n")
	for _, item := range order {
		fmt.Fprintf(&b, "  %s: %s,\n", item.widget, item.component)
	}
	b.WriteString("} as const\n\n")
	b.WriteString("export const widgetTags: Record<string, string> = {\n")
	for _, item := range order {
		if item.tag != "" {
			fmt.Fprintf(&b, "  %s: '%s',\n", item.widget, item.tag)
		}
	}
	b.WriteString("}\n")
	return b.Bytes()
}

func uniqueSorted(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func loadWidgets(path string) (widgetsDoc, error) {
	doc := widgetsDoc{Groups: map[string]map[string]widget{}, WidgetOrder: map[string][]string{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		return doc, err
	}
	var root map[string]any
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return doc, err
	}
	var rootNode yaml.Node
	if err := yaml.Unmarshal(raw, &rootNode); err != nil {
		return doc, err
	}
	if len(rootNode.Content) == 0 || rootNode.Content[0].Kind != yaml.MappingNode {
		return doc, fmt.Errorf("%s: top-level map required", path)
	}
	top := rootNode.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		groupName := top.Content[i].Value
		if groupName == "id" || groupName == "styles" || groupName == "summary" || strings.HasPrefix(groupName, "$") {
			continue
		}
		rawGroup, ok := root[groupName].(map[string]any)
		if !ok {
			continue
		}
		groupNode := top.Content[i+1]
		if groupNode.Kind != yaml.MappingNode {
			continue
		}
		doc.GroupOrder = append(doc.GroupOrder, groupName)
		items := map[string]widget{}
		for j := 0; j+1 < len(groupNode.Content); j += 2 {
			name := groupNode.Content[j].Value
			if strings.HasPrefix(name, "$") {
				continue
			}
			doc.WidgetOrder[groupName] = append(doc.WidgetOrder[groupName], name)
			node, ok := rawGroup[name].(map[string]any)
			if !ok {
				continue
			}
			rendersNode := asMap(node["renders"])
			item := widget{
				Name: name,
				Renders: widgetRenders{
					Component: stringValue(rendersNode["component"]),
					Tag:       stringValue(rendersNode["tag"]),
					Attrs:     boolValue(rendersNode["attrs"]),
					Props:     map[string]string{},
					Variants:  map[string]string{},
				},
				Sizes:        map[string]any{},
				Variants:     map[string]variant{},
				VariantOrder: variantOrder(&rootNode, groupName, name),
			}
			for key, rawTarget := range asMap(rendersNode["props"]) {
				if !strings.HasPrefix(key, "$") {
					item.Renders.Props[key] = stringValue(rawTarget)
				}
			}
			for _, slot := range stringList(rendersNode["slots"]) {
				item.Renders.Slots = append(item.Renders.Slots, slot)
			}
			for key, rawComponent := range asMap(rendersNode["variants"]) {
				if !strings.HasPrefix(key, "$") {
					if component, ok := rawComponent.(string); ok {
						item.Renders.Variants[key] = component
					}
				}
			}
			for size, rawSize := range asMap(node["sizes"]) {
				if !strings.HasPrefix(size, "$") {
					item.Sizes[size] = rawSize
				}
			}
			for variantName, rawVariant := range asMap(node["variants"]) {
				if strings.HasPrefix(variantName, "$") {
					continue
				}
				vnode, _ := rawVariant.(map[string]any)
				axis, _ := vnode["axis"].(string)
				item.Variants[variantName] = variant{Axis: axis}
			}
			items[name] = item
		}
		doc.Groups[groupName] = items
	}
	return doc, nil
}

func stringValue(value any) string {
	out, _ := value.(string)
	return out
}

func boolValue(value any) bool {
	out, _ := value.(bool)
	return out
}

func stringList(value any) []string {
	items, _ := value.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

func asMap(value any) map[string]any {
	node, _ := value.(map[string]any)
	if node == nil {
		return map[string]any{}
	}
	return node
}

func findWidget(doc widgetsDoc, name string) (widget, bool) {
	for _, group := range doc.Groups {
		if item, ok := group[name]; ok {
			return item, ok
		}
	}
	return widget{}, false
}

func axisValues(item widget, axis string) []string {
	var out []string
	for _, name := range item.VariantOrder {
		variant := item.Variants[name]
		value := variant.Axis
		if value == "" {
			value = "style"
		}
		if value == axis {
			out = append(out, name)
		}
	}
	return out
}

func variantOrder(root *yaml.Node, group, widgetName string) []string {
	node := root
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil
		}
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != group || node.Content[i+1].Kind != yaml.MappingNode {
			continue
		}
		groupNode := node.Content[i+1]
		for j := 0; j+1 < len(groupNode.Content); j += 2 {
			if groupNode.Content[j].Value != widgetName || groupNode.Content[j+1].Kind != yaml.MappingNode {
				continue
			}
			widgetNode := groupNode.Content[j+1]
			for k := 0; k+1 < len(widgetNode.Content); k += 2 {
				if widgetNode.Content[k].Value != "variants" || widgetNode.Content[k+1].Kind != yaml.MappingNode {
					continue
				}
				variants := widgetNode.Content[k+1]
				out := make([]string, 0, len(variants.Content)/2)
				for m := 0; m+1 < len(variants.Content); m += 2 {
					name := variants.Content[m].Value
					if strings.HasPrefix(name, "$") {
						continue
					}
					out = append(out, name)
				}
				return out
			}
		}
	}
	return nil
}

// recipeSizes 读取 widget 配方里的 sizes 键；页面的 size 可选值来自配方，不再重复声明 props。
func recipeSizes(doc widgetsDoc, groupName, widgetName string) []string {
	item, ok := doc.Groups[groupName][widgetName]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(item.Sizes))
	for name := range item.Sizes {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func sameSet(got, want []string) bool {
	a := sorted(got)
	b := sorted(want)
	return strings.Join(a, ",") == strings.Join(b, ",")
}

func sorted(items []string) []string {
	out := append([]string(nil), items...)
	sort.Strings(out)
	return out
}

func quotedStrings(items []string) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, fmt.Sprintf("'%s'", item))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func quoted(items []string) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, fmt.Sprintf("'%s'", item))
	}
	return strings.Join(parts, " | ")
}

func flexComponent(directions, aligns []string, components map[string]string) []byte {
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_widgets; DO NOT EDIT.\n\n")
	b.WriteString("import { defineComponent, h, type PropType } from 'vue'\n\n")
	b.WriteString("export type FlexDirection = " + quoted(directions) + "\n")
	b.WriteString("export type FlexAlign = " + quoted(aligns) + "\n\n")
	b.WriteString("function alignClass(align?: FlexAlign) {\n")
	b.WriteString("  return align ? `ui-flex--${align}` : ''\n")
	b.WriteString("}\n\n")
	b.WriteString("function createFlex(name: string, direction: string) {\n")
	b.WriteString("  return defineComponent({\n")
	b.WriteString("    name,\n")
	b.WriteString("    props: {\n")
	b.WriteString("      align: { type: String as PropType<FlexAlign>, default: undefined },\n")
	b.WriteString("      wrap: { type: Boolean, default: false },\n")
	b.WriteString("    },\n")
	b.WriteString("    setup(props, { slots, attrs }) {\n")
	b.WriteString("      return () =>\n")
	b.WriteString("        h(\n")
	b.WriteString("          'div',\n")
	b.WriteString("          {\n")
	b.WriteString("            ...attrs,\n")
	b.WriteString("            class: ['ui-flex', `ui-flex--${direction}`, alignClass(props.align), props.wrap ? 'ui-flex--wrap' : ''],\n")
	b.WriteString("          },\n")
	b.WriteString("          slots.default?.(),\n")
	b.WriteString("        )\n")
	b.WriteString("    },\n")
	b.WriteString("  })\n")
	b.WriteString("}\n\n")
	flexDirections := []string{"default", "row", "column", "col"}
	seenFlex := map[string]bool{}
	for _, key := range flexDirections {
		name := components[key]
		if seenFlex[name] {
			continue
		}
		seenFlex[name] = true
		direction := key
		if direction == "default" {
			direction = "row"
		}
		fmt.Fprintf(&b, "export const %s = createFlex('%s', '%s')\n", name, name, direction)
	}
	b.WriteString("\nconst directionComponents = {\n")
	for _, key := range flexDirections {
		fmt.Fprintf(&b, "  %s: %s,\n", key, components[key])
	}
	b.WriteString("} satisfies Record<FlexDirection, ReturnType<typeof createFlex>>\n\n")
	b.WriteString("export const FlexWidget = defineComponent({\n")
	b.WriteString("  name: 'FlexWidget',\n")
	b.WriteString("  props: {\n")
	b.WriteString("    variant: { type: String as PropType<FlexDirection>, default: 'default' },\n")
	b.WriteString("    align: { type: String as PropType<FlexAlign>, default: undefined },\n")
	b.WriteString("    wrap: { type: Boolean, default: false },\n")
	b.WriteString("  },\n")
	b.WriteString("  setup(props, { slots, attrs }) {\n")
	b.WriteString("    return () => h(directionComponents[props.variant], { ...attrs, align: props.align, wrap: props.wrap }, slots.default?.())\n")
	b.WriteString("  },\n")
	b.WriteString("})\n")
	return b.Bytes()
}

func buttonComponent(intents, sizes, shapes, widths []string, components map[string]string) []byte {
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_widgets; DO NOT EDIT.\n\n")
	b.WriteString("import { defineComponent, h, type Component, type PropType } from 'vue'\n")
	b.WriteString("import Button from '../Button.vue'\n\n")
	b.WriteString("export type ButtonIntent = " + quoted(intents) + "\n")
	b.WriteString("export type ButtonSize = " + quoted(sizes) + "\n")
	b.WriteString("export type ButtonShape = " + quoted(append([]string{"default"}, shapes...)) + "\n")
	b.WriteString("export type ButtonWidth = " + quoted(append([]string{"default"}, widths...)) + "\n\n")
	b.WriteString("function createButton(name: string, classes: string[]) {\n")
	b.WriteString("  return defineComponent({\n")
	b.WriteString("    name,\n")
	b.WriteString("    props: {\n")
	b.WriteString("      intent: { type: String as PropType<ButtonIntent>, default: 'default' },\n")
	b.WriteString("      size: { type: String as PropType<ButtonSize>, default: 'md' },\n")
	b.WriteString("    },\n")
	b.WriteString("    setup(props, { slots, attrs }) {\n")
	b.WriteString("      return () => h(Button as Component, { ...attrs, class: [attrs.class, ...classes], intent: props.intent, size: props.size }, slots.default?.())\n")
	b.WriteString("    },\n")
	b.WriteString("  })\n")
	b.WriteString("}\n\n")
	buttonKeys := []string{"default:default", "icon:default", "default:block", "icon:block"}
	seenButton := map[string]bool{}
	for _, key := range buttonKeys {
		name := components[key]
		if seenButton[name] {
			continue
		}
		seenButton[name] = true
		var classes []string
		shape, width, _ := strings.Cut(key, ":")
		if shape == "icon" {
			classes = append(classes, "ui-button--icon")
		}
		if width == "block" {
			classes = append(classes, "ui-button--block")
		}
		fmt.Fprintf(&b, "export const %s = createButton('%s', %s)\n", name, name, quotedStrings(classes))
	}
	b.WriteString("\nconst components = {\n")
	for _, key := range buttonKeys {
		fmt.Fprintf(&b, "  '%s': %s,\n", key, components[key])
	}
	b.WriteString("} satisfies Record<`${ButtonShape}:${ButtonWidth}`, ReturnType<typeof createButton>>\n\n")
	b.WriteString("export const ButtonWidget = defineComponent({\n")
	b.WriteString("  name: 'ButtonWidget',\n")
	b.WriteString("  props: {\n")
	b.WriteString("    intent: { type: String as PropType<ButtonIntent>, default: 'default' },\n")
	b.WriteString("    size: { type: String as PropType<ButtonSize>, default: 'md' },\n")
	b.WriteString("    shape: { type: String as PropType<ButtonShape>, default: 'default' },\n")
	b.WriteString("    width: { type: String as PropType<ButtonWidth>, default: 'default' },\n")
	b.WriteString("  },\n")
	b.WriteString("  setup(props, { slots, attrs }) {\n")
	b.WriteString("    return () => h(components[`${props.shape}:${props.width}`], { ...attrs, intent: props.intent, size: props.size }, slots.default?.())\n")
	b.WriteString("  },\n")
	b.WriteString("})\n")
	return b.Bytes()
}

func tableComponent(views, sizes []string, components map[string]string) []byte {
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_widgets; DO NOT EDIT.\n\n")
	b.WriteString("import { defineComponent, h, type Component, type PropType } from 'vue'\n")
	b.WriteString("import TableCore from '../TableCore.vue'\n")
	b.WriteString("import type { TableColumn, TableRow } from '../types'\n\n")
	b.WriteString("export type TableView = " + quoted(views) + "\n")
	b.WriteString("export type TableSize = 'default' | " + quoted(sizes) + "\n")
	b.WriteString("export type TableTreeNode = TableRow & { children?: TableTreeNode[] }\n\n")
	b.WriteString("const commonProps = {\n")
	b.WriteString("  columns: { type: Array as PropType<TableColumn[]>, required: true },\n")
	b.WriteString("  rowKey: { type: String, default: '' },\n")
	b.WriteString("  size: { type: String as PropType<TableSize>, default: 'default' },\n")
	b.WriteString("  density: { type: String as PropType<'sm' | 'md' | 'lg'>, default: 'md' },\n")
	b.WriteString("  caption: { type: String, default: '' },\n")
	b.WriteString("  emptyText: { type: String, default: '暂无数据' },\n")
	b.WriteString("  rowTestId: { type: String, default: '' },\n")
	b.WriteString("}\n\n")
	b.WriteString("function createTable(name: string, view: TableView, rows: any) {\n")
	b.WriteString("  return defineComponent({\n")
	b.WriteString("    name,\n")
	b.WriteString("    props: { ...commonProps, rows },\n")
	b.WriteString("    setup(props, { slots, attrs }) {\n")
	b.WriteString("      return () => h(TableCore as Component, { ...attrs, ...props, variant: view }, slots)\n")
	b.WriteString("    },\n")
	b.WriteString("  })\n")
	b.WriteString("}\n\n")
	b.WriteString("export const TableDefault = createTable('TableDefault', 'default', { type: Array as PropType<TableRow[]>, required: true })\n")
	b.WriteString("export const TableList = createTable('TableList', 'list', { type: Array as PropType<TableRow[]>, required: true })\n")
	b.WriteString("export const TableTree = createTable('TableTree', 'tree', { type: Array as PropType<TableTreeNode[]>, required: true })\n\n")
	b.WriteString("const components = {\n")
	b.WriteString("  default: TableDefault,\n")
	b.WriteString("  list: TableList,\n")
	b.WriteString("  tree: TableTree,\n")
	b.WriteString("} satisfies Record<TableView, ReturnType<typeof createTable>>\n\n")
	b.WriteString("export const TableWidget = defineComponent({\n")
	b.WriteString("  name: 'TableWidget',\n")
	b.WriteString("  props: {\n")
	b.WriteString("    ...commonProps,\n")
	b.WriteString("    rows: { type: Array as PropType<TableTreeNode[]>, required: true },\n")
	b.WriteString("    view: { type: String as PropType<TableView>, default: 'default' },\n")
	b.WriteString("  },\n")
	b.WriteString("  setup(props, { slots, attrs }) {\n")
	b.WriteString("    return () => h(components[props.view] as Component, { ...attrs, columns: props.columns, rows: props.rows, rowKey: props.rowKey, size: props.size, density: props.density, caption: props.caption, emptyText: props.emptyText, rowTestId: props.rowTestId }, slots)\n")
	b.WriteString("  },\n")
	b.WriteString("})\n")
	return b.Bytes()
}

func panelComponent(sides []string, components map[string]string) []byte {
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_widgets; DO NOT EDIT.\n\n")
	b.WriteString("import { defineComponent, h, ref, watch, type Component, type PropType } from 'vue'\n")
	b.WriteString("import Drawer from '../Drawer.vue'\n")
	b.WriteString("export type PanelSide = " + quoted(sides) + "\n\n")
	b.WriteString("function createPanel(name: string, component: Component, side: 'left' | 'right' | 'bottom') {\n")
	b.WriteString("  return defineComponent({\n")
	b.WriteString("    name,\n")
	b.WriteString("    props: {\n")
	b.WriteString("      title: { type: String, required: true },\n")
	b.WriteString("      description: { type: String, default: '' },\n")
	b.WriteString("      open: { type: Boolean, default: false },\n")
	b.WriteString("      triggerLabel: { type: String, default: '打开' },\n")
	b.WriteString("    },\n")
	b.WriteString("    emits: ['update:open'],\n")
	b.WriteString("    setup(props, { slots, attrs, emit }) {\n")
	b.WriteString("      const open = ref(props.open)\n")
	b.WriteString("      watch(() => props.open, (value) => (open.value = value))\n")
	b.WriteString("      return () => h(component, { ...attrs, ...props, open: open.value, side, 'onUpdate:open': (value: boolean) => { open.value = value; emit('update:open', value) } }, slots)\n")
	b.WriteString("    },\n")
	b.WriteString("  })\n")
	b.WriteString("}\n\n")
	b.WriteString("export const DrawerDefault = createPanel('DrawerDefault', Drawer, 'right')\n")
	b.WriteString("export const DrawerLeft = createPanel('DrawerLeft', Drawer, 'left')\n")
	b.WriteString("export const DrawerRight = createPanel('DrawerRight', Drawer, 'right')\n")
	b.WriteString("export const DrawerBottom = createPanel('DrawerBottom', Drawer, 'bottom')\n")
	b.WriteString("const drawerComponents = {\n")
	b.WriteString("  default: DrawerDefault,\n  left: DrawerLeft,\n  right: DrawerRight,\n  bottom: DrawerBottom,\n")
	b.WriteString("} satisfies Record<PanelSide, ReturnType<typeof createPanel>>\n\n")
	b.WriteString("export const DrawerWidget = defineComponent({\n")
	b.WriteString("  name: 'DrawerWidget',\n")
	b.WriteString("  props: {\n")
	b.WriteString("    title: { type: String, required: true },\n")
	b.WriteString("    description: { type: String, default: '' },\n")
	b.WriteString("    open: { type: Boolean, default: false },\n")
	b.WriteString("    triggerLabel: { type: String, default: '打开' },\n")
	b.WriteString("    side: { type: String as PropType<PanelSide>, default: 'default' },\n")
	b.WriteString("  },\n")
	b.WriteString("  setup(props, { slots, attrs, emit }) {\n")
	b.WriteString("    const open = ref(props.open)\n")
	b.WriteString("    watch(() => props.open, (value) => (open.value = value))\n")
	b.WriteString("    return () => h(drawerComponents[props.side], { ...attrs, ...props, open: open.value, 'onUpdate:open': (value: boolean) => { open.value = value; emit('update:open', value) } }, slots)\n")
	b.WriteString("  },\n")
	b.WriteString("})\n")
	return b.Bytes()
}

func widgetHarness() []byte {
	var b bytes.Buffer
	b.WriteString("<!-- Code generated by gen_widgets; DO NOT EDIT. -->\n")
	b.WriteString("<script setup lang=\"ts\">\n")
	b.WriteString("import {\n")
	b.WriteString("  BlockButton,\n  ButtonWidget,\n  DrawerBottom,\n  DrawerDefault,\n  DrawerLeft,\n  DrawerRight,\n  DrawerWidget,\n  FlexCol,\n  FlexColumn,\n  FlexRow,\n  FlexWidget,\n  IconBlockButton,\n  IconButton,\n  TableDefault,\n  TableList,\n  TableTree,\n  TableWidget,\n  TextButton,\n} from '@webseed/ui-kit'\n")
	b.WriteString("import type { TableColumn, TableTreeNode } from '@webseed/ui-kit'\n\n")
	b.WriteString("const columns: TableColumn[] = [{ key: 'name', label: '名称' }]\n")
	b.WriteString("const rows: TableTreeNode[] = [{ id: '1', name: 'root', children: [{ id: '2', name: 'child' }] }]\n")
	b.WriteString("</script>\n\n")
	b.WriteString("<template>\n")
	b.WriteString("  <div>\n")
	b.WriteString("    <FlexRow data-testid=\"flex-row\">row</FlexRow>\n")
	b.WriteString("    <FlexColumn data-testid=\"flex-column\">column</FlexColumn>\n")
	b.WriteString("    <FlexCol data-testid=\"flex-col\">col</FlexCol>\n")
	b.WriteString("    <FlexWidget data-testid=\"flex-widget-default\">widget default</FlexWidget>\n")
	b.WriteString("    <FlexWidget variant=\"row\" data-testid=\"flex-widget-row\">widget row</FlexWidget>\n")
	b.WriteString("    <FlexWidget variant=\"column\" data-testid=\"flex-widget-column\">widget column</FlexWidget>\n")
	b.WriteString("    <TextButton data-testid=\"button-text\">text</TextButton>\n")
	b.WriteString("    <IconButton data-testid=\"button-icon\">icon</IconButton>\n")
	b.WriteString("    <BlockButton data-testid=\"button-block\">block</BlockButton>\n")
	b.WriteString("    <IconBlockButton data-testid=\"button-icon-block\">both</IconBlockButton>\n")
	b.WriteString("    <ButtonWidget data-testid=\"button-widget-default\">widget default</ButtonWidget>\n")
	b.WriteString("    <ButtonWidget shape=\"icon\" data-testid=\"button-widget-icon\">widget icon</ButtonWidget>\n")
	b.WriteString("    <ButtonWidget width=\"block\" data-testid=\"button-widget-block\">widget block</ButtonWidget>\n")
	b.WriteString("    <TableDefault data-testid=\"table-default\" :columns=\"columns\" :rows=\"rows\" row-key=\"id\" />\n")
	b.WriteString("    <TableList data-testid=\"table-list\" size=\"compact\" :columns=\"columns\" :rows=\"rows\" row-key=\"id\" />\n")
	b.WriteString("    <TableTree data-testid=\"table-tree\" :columns=\"columns\" :rows=\"rows\" row-key=\"id\" />\n")
	b.WriteString("    <TableWidget view=\"tree\" data-testid=\"table-widget-tree\" :columns=\"columns\" :rows=\"rows\" row-key=\"id\" />\n")
	b.WriteString("    <div data-testid=\"drawer-default\"><DrawerDefault title=\"抽屉\" trigger-label=\"生成抽屉\">抽屉</DrawerDefault></div>\n")
	b.WriteString("    <div data-testid=\"drawer-left\"><DrawerLeft title=\"抽屉\" trigger-label=\"生成抽屉\">抽屉</DrawerLeft></div>\n")
	b.WriteString("    <div data-testid=\"drawer-right\"><DrawerRight title=\"抽屉\" trigger-label=\"生成抽屉\">抽屉</DrawerRight></div>\n")
	b.WriteString("    <div data-testid=\"drawer-bottom\"><DrawerBottom title=\"抽屉\" trigger-label=\"生成抽屉\">抽屉</DrawerBottom></div>\n")
	b.WriteString("    <div data-testid=\"drawer-widget\"><DrawerWidget side=\"left\" title=\"抽屉\" trigger-label=\"生成抽屉\">抽屉</DrawerWidget></div>\n")
	b.WriteString("  </div>\n")
	b.WriteString("</template>\n")
	return b.Bytes()
}

func widgetSpec() []byte {
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_widgets; DO NOT EDIT.\n")
	b.WriteString("import { expect, test } from '@playwright/test'\n\n")
	b.WriteString("// 契约生成的 computed-style/class 断言：生成组件与最终 DOM 必须一致。\n")
	b.WriteString("test('generated structural widgets render the contract shape', async ({ page }) => {\n")
	b.WriteString("  await page.goto('/e2e/ui.html')\n")
	b.WriteString("  const flexCases = [\n")
	b.WriteString("    { id: 'flex-row', direction: 'row' },\n")
	b.WriteString("    { id: 'flex-column', direction: 'column' },\n")
	b.WriteString("    { id: 'flex-col', direction: 'column' },\n")
	b.WriteString("    { id: 'flex-widget-default', direction: 'row' },\n")
	b.WriteString("    { id: 'flex-widget-row', direction: 'row' },\n")
	b.WriteString("    { id: 'flex-widget-column', direction: 'column' },\n")
	b.WriteString("  ] as const\n")
	b.WriteString("  for (const item of flexCases) {\n")
	b.WriteString("    const element = page.getByTestId(item.id)\n")
	b.WriteString("    await expect(element).toBeVisible()\n")
	b.WriteString("    const direction = await element.evaluate((node) => getComputedStyle(node).flexDirection)\n")
	b.WriteString("    expect(direction).toBe(item.direction)\n")
	b.WriteString("  }\n")
	b.WriteString("  const buttonCases = [\n")
	b.WriteString("    ['button-text', 'ui-button--default'],\n")
	b.WriteString("    ['button-icon', 'ui-button--icon'],\n")
	b.WriteString("    ['button-block', 'ui-button--block'],\n")
	b.WriteString("    ['button-icon-block', 'ui-button--icon'],\n")
	b.WriteString("    ['button-icon-block', 'ui-button--block'],\n")
	b.WriteString("    ['button-widget-default', 'ui-button--default'],\n")
	b.WriteString("    ['button-widget-icon', 'ui-button--icon'],\n")
	b.WriteString("    ['button-widget-block', 'ui-button--block'],\n")
	b.WriteString("  ] as const\n")
	b.WriteString("  for (const [id, className] of buttonCases) {\n")
	b.WriteString("    await expect(page.getByTestId(id)).toHaveClass(new RegExp(className))\n")
	b.WriteString("  }\n")
	b.WriteString("  const tableCases = [\n")
	b.WriteString("    ['table-default', 'ui-table--default'],\n")
	b.WriteString("    ['table-list', 'ui-table--list'],\n")
	b.WriteString("    ['table-list', 'ui-table--compact'],\n")
	b.WriteString("    ['table-tree', 'ui-table--tree'],\n")
	b.WriteString("    ['table-widget-tree', 'ui-table--tree'],\n")
	b.WriteString("  ] as const\n")
	b.WriteString("  for (const [id, className] of tableCases) {\n")
	b.WriteString("    await expect(page.getByTestId(id).locator('table')).toHaveClass(new RegExp(className))\n")
	b.WriteString("  }\n")
	b.WriteString("  await expect(page.getByTestId('table-tree').getByText('child')).toBeVisible()\n")
	b.WriteString("  await expect(page.getByTestId('table-widget-tree').getByText('child')).toBeVisible()\n")
	b.WriteString("  const panelCases = [\n")
	b.WriteString("    ['drawer-default', '.ui-drawer--right'],\n")
	b.WriteString("    ['drawer-left', '.ui-drawer--left'],\n")
	b.WriteString("    ['drawer-right', '.ui-drawer--right'],\n")
	b.WriteString("    ['drawer-bottom', '.ui-drawer--bottom'],\n")
	b.WriteString("    ['drawer-widget', '.ui-drawer--left'],\n")
	b.WriteString("  ] as const\n")
	b.WriteString("  for (const [id, panelClass] of panelCases) {\n")
	b.WriteString("    await page.getByTestId(id).getByRole('button').click()\n")
	b.WriteString("    await expect(page.locator(panelClass)).toBeVisible()\n")
	b.WriteString("    await page.keyboard.press('Escape')\n")
	b.WriteString("    await expect(page.locator(panelClass)).toBeHidden()\n")
	b.WriteString("  }\n")
	b.WriteString("})\n")
	return b.Bytes()
}
