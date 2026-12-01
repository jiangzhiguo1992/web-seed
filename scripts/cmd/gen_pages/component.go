package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pagedef"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
)

// pageComponentFile 是页面渲染函数的生成结果；只为已有本地入口的页面生成。
type pageComponentFile struct {
	Path string
	Body []byte
}

func renderPageComponents(root string) ([]pageComponentFile, error) {
	def, issues, err := pagedef.Load(root)
	if err != nil {
		return nil, err
	}
	if len(issues) > 0 {
		return nil, fmt.Errorf("contracts/_meta/_pages.yaml: %s", issues[0].Message)
	}
	if missing := def.MissingPageTypes(); len(missing) > 0 {
		return nil, fmt.Errorf("contracts/_meta/_pages.yaml: missing required page types %v", missing)
	}
	if extra := def.ExtraPageTypes(); len(extra) > 0 {
		return nil, fmt.Errorf("contracts/_meta/_pages.yaml: unexpected page types %v", extra)
	}
	dir := filepath.Join(root, "contracts/features/pages")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []pageComponentFile
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var file pageFile
		if err := yaml.Unmarshal(raw, &file); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		local := filepath.Join(root, "apps/web/admin/src/pages", pascal(file.Page)+".vue")
		if _, err := os.Stat(local); err != nil {
			continue
		}
		body, err := pageComponentSource(file, def)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		out = append(out, pageComponentFile{
			Path: filepath.Join("apps/web/admin/src/generated", pascal(file.Page)+"Page.generated.ts"),
			Body: body,
		})
	}
	return out, nil
}

func pascal(value string) string {
	parts := strings.Split(value, "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, "")
}

func pageComponentSource(file pageFile, def *pagedef.Doc) ([]byte, error) {
	widgets := map[string]pageWidget{}
	for _, widget := range file.UI.Widgets {
		widgets[widget.ID] = widget
	}
	if len(file.Layout) == 0 {
		return nil, fmt.Errorf("page %s has no layout", file.Page)
	}
	rootWidget, ok := widgets[file.UI.Widgets[0].ID]
	if !ok {
		return nil, fmt.Errorf("page %s has no root widget", file.Page)
	}
	for _, widget := range file.UI.Widgets {
		if widget.Widget == "page" {
			rootWidget = widget
			break
		}
	}
	pageType, ok := def.Types[rootWidget.Variant]
	if !ok {
		return nil, fmt.Errorf("page %s: page type %s is not registered in _meta/_pages.yaml", file.Page, rootWidget.Variant)
	}
	slotRules := map[string]pagedef.SlotRule{}
	for _, slot := range pageType.Slots {
		slotRules[slot.Name] = slot
	}
	widgetTypes := map[string]string{}
	for _, widget := range file.UI.Widgets {
		widgetTypes[widget.ID] = widget.Widget
	}
	validateLayout := func(layout pageLayer, defaultLayout bool) error {
		placed := map[string]int{}
		for region, items := range layout.Regions {
			rule, ok := slotRules[region]
			if !ok {
				return fmt.Errorf("layout %s: region %s is not a slot of page type %s", layout.ID, region, rootWidget.Variant)
			}
			if rule.Max > 0 && len(items) > rule.Max {
				return fmt.Errorf("layout %s: region %s allows at most %d widgets, got %d", layout.ID, region, rule.Max, len(items))
			}
			for _, item := range items {
				widget := widgetTypes[item.Widget]
				if !slices.Contains(rule.Accepts, widget) {
					return fmt.Errorf("layout %s: widget %s (%s) is not accepted by slot %s of page type %s", layout.ID, item.Widget, widget, region, rootWidget.Variant)
				}
				placed[item.Widget]++
			}
		}
		for id, widget := range widgetTypes {
			if widget == "page" {
				continue
			}
			if placed[id] != 1 {
				return fmt.Errorf("layout %s: top-level widget %s must be placed exactly once, got %d", layout.ID, id, placed[id])
			}
		}
		if defaultLayout {
			for _, required := range pageType.RequiredWidgets {
				found := false
				for _, items := range layout.Regions {
					for _, item := range items {
						if widgetTypes[item.Widget] == required {
							found = true
							break
						}
					}
					if found {
						break
					}
				}
				if !found {
					return fmt.Errorf("layout %s: page type %s requires widget %s", layout.ID, rootWidget.Variant, required)
				}
			}
		}
		return nil
	}
	for _, layout := range file.Layout {
		if err := validateLayout(layout, layout.ID == "default"); err != nil {
			return nil, fmt.Errorf("page %s: %w", file.Page, err)
		}
	}
	layout, err := defaultLayout(file.Layout)
	if err != nil {
		return nil, fmt.Errorf("page %s: %w", file.Page, err)
	}
	for _, forbidden := range pageType.ForbiddenWidgets {
		for _, l := range file.Layout {
			for _, item := range allRegionItems(l) {
				if widgetTypes[item.Widget] == forbidden {
					return nil, fmt.Errorf("page %s: layout %s places forbidden widget %s (%s) on page type %s", file.Page, l.ID, item.Widget, forbidden, rootWidget.Variant)
				}
			}
		}
	}
	if pageType.MaxWidgets > 0 {
		top := 0
		for _, widget := range file.UI.Widgets {
			if widget.Widget != "page" {
				top++
			}
		}
		if top > pageType.MaxWidgets {
			return nil, fmt.Errorf("page %s: page type %s allows at most %d top-level widgets, got %d", file.Page, rootWidget.Variant, pageType.MaxWidgets, top)
		}
	}

	var b bytes.Buffer
	b.WriteString("// Code generated by gen_pages; DO NOT EDIT.\n\n")
	b.WriteString("import { Avatar, Badge, Breadcrumb, Button, ButtonWidget, Chart, CommandPalette, DatePicker, DropdownMenu, DrawerWidget, FlexWidget, Progress, Spinner, Switch, TableWidget, Tabs, Toast } from '@webseed/ui-kit'\n")
	b.WriteString("import type { CommandItem, TableColumn, TableRow, TabItem } from '@webseed/ui-kit'\n")
	b.WriteString("import { defineComponent, h, onMounted, onUnmounted, ref, type PropType } from 'vue'\n\n")

	// 字段与动作元数据。
	b.WriteString("const fieldSpecs: Record<string, { label: string; render: string; widget: string }> = {\n")
	for _, field := range file.UI.Fields {
		fmt.Fprintf(&b, "  %s: { label: %s, render: %s, widget: %s },\n", jsString(field.Name), jsString(field.Label), jsString(field.Render), jsString(field.Widget))
	}
	b.WriteString("}\n\n")
	b.WriteString("const filterSpecs: { name: string; label: string }[] = [\n")
	for _, filter := range file.UI.Filters {
		fmt.Fprintf(&b, "  { name: %s, label: %s },\n", jsString(filter.Name), jsString(filter.Label))
	}
	b.WriteString("]\n\n")
	b.WriteString("const copyTexts: Record<string, string> = {\n")
	copyNames := make([]string, 0, len(file.UI.Copy))
	for name := range file.UI.Copy {
		copyNames = append(copyNames, name)
	}
	sort.Strings(copyNames)
	for _, name := range copyNames {
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(name), jsString(file.UI.Copy[name]))
	}
	b.WriteString("}\n\n")
	b.WriteString("const actionLabels: Record<string, string> = {\n")
	actionNames := make([]string, 0, len(file.Action))
	for name := range file.Action {
		actionNames = append(actionNames, name)
	}
	sort.Strings(actionNames)
	for _, name := range actionNames {
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(name), jsString(file.Action[name].Label))
	}
	b.WriteString("}\n\n")
	b.WriteString("const viewStates: Record<string, { note?: string }> = {\n")
	stateNames := make([]string, 0, len(file.UI.ViewStates))
	for name := range file.UI.ViewStates {
		stateNames = append(stateNames, name)
	}
	sort.Strings(stateNames)
	for _, name := range stateNames {
		fmt.Fprintf(&b, "  %s: { note: %s },\n", jsString(name), jsString(file.UI.ViewStates[name].Note))
	}
	b.WriteString("}\n\n")
	b.WriteString("const widgetStates: Record<string, string[]> = {\n")
	ids := make([]string, 0, len(widgets))
	for id := range widgets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		widget := widgets[id]
		if widget.Widget == "page" || len(widget.States) == 0 {
			continue
		}
		values, _ := json.Marshal(widget.States)
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(id), values)
	}
	b.WriteString("}\n\n")

	// 常量留在模块级；状态必须在 setup 内创建，避免引用未定义的 props。
	var refs bytes.Buffer
	for _, id := range ids {
		widget := widgets[id]
		switch widget.Widget {
		case "tabs":
			values := tabsValue(widget)
			encoded, _ := json.Marshal(values)
			fmt.Fprintf(&b, "const tabs_%s: TabItem[] = %s\n", id, encoded)
			fmt.Fprintf(&refs, "    const tab_%s = ref('')\n", id)
		case "command_palette":
			values := commandsValue(widget)
			encoded, _ := json.Marshal(values)
			fmt.Fprintf(&b, "const commands_%s: CommandItem[] = %s\n", id, encoded)
			fmt.Fprintf(&refs, "    const open_%s = ref(false)\n", id)
		case "date_picker":
			fmt.Fprintf(&refs, "    const date_%s = ref(String(props.data[%s] ?? ''))\n", id, jsString(id+"_value"))
		case "switch":
			fmt.Fprintf(&refs, "    const enabled_%s = ref(false)\n", id)
		case "drawer":
			fmt.Fprintf(&refs, "    const open_%s = ref(false)\n", id)
		case "table":
			fields := stringList(widget.Props["fields"])
			actions := stringList(widget.Props["row_actions"])
			fmt.Fprintf(&b, "const columns_%s: TableColumn[] = [\n", id)
			for _, name := range fields {
				fmt.Fprintf(&b, "  { key: %s, label: fieldSpecs[%s]?.label || %s },\n", jsString(name), jsString(name), jsString(name))
			}
			if len(actions) > 0 {
				b.WriteString("  { key: \"__actions\", label: \"操作\" },\n")
			}
			b.WriteString("]\n")
		}
	}
	b.WriteString("\nexport default defineComponent({\n")
	fmt.Fprintf(&b, "  name: %s,\n", jsString(pascal(file.Page)+"Page"))
	b.WriteString("  props: {\n")
	b.WriteString("    data: { type: Object as PropType<Record<string, unknown>>, default: () => ({}) },\n")
	b.WriteString("    state: { type: String, default: '' },\n")
	b.WriteString("  },\n")
	b.WriteString("  emits: ['action'],\n")
	b.WriteString("  setup(props, { emit }) {\n")
	b.WriteString("    const fieldValue = (name: string) => props.data[name] ?? '—'\n")
	b.WriteString("    const fieldLabel = (name: string) => fieldSpecs[name]?.label || name\n")
	b.WriteString("    const fieldRender = (name: string) => fieldSpecs[name]?.render || 'text'\n")
	b.WriteString("    const fieldControl = (name: string) => {\n")
	b.WriteString("      const spec = fieldSpecs[name]\n")
	b.WriteString("      const value = String(props.data[name] ?? '')\n")
	b.WriteString("      if (spec?.widget === 'textarea') return h('textarea', { class: 'ui-textarea', value })\n")
	b.WriteString("      if (spec?.widget === 'select') return h('select', { class: 'ui-select' }, [])\n")
	b.WriteString("      if (spec?.widget === 'hidden') return h('input', { type: 'hidden', value })\n")
	b.WriteString("      const type = spec?.widget === 'password' ? 'password' : spec?.widget === 'email' ? 'email' : spec?.widget === 'tel' ? 'tel' : spec?.widget === 'integer' ? 'number' : 'text'\n")
	b.WriteString("      return h('input', { class: 'ui-input', type, value })\n")
	b.WriteString("    }\n")
	b.WriteString("    const fieldBlock = (name: string) => h('label', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(name)), fieldControl(name)])\n")
	b.WriteString("    const actionLabel = (name: string) => actionLabels[name] || name\n")
	b.WriteString("    const isVisible = (id: string) => {\n")
	b.WriteString("      const states = widgetStates[id] ?? []\n")
	b.WriteString("      return states.length === 0 || Boolean(props.state && states.includes(props.state))\n")
	b.WriteString("    }\n")
	b.WriteString("    const stateMessage = (variant: string) => {\n")
	b.WriteString("      const state = props.state ? viewStates[props.state] : undefined\n")
	b.WriteString("      if (state?.note) return state.note\n")
	b.WriteString("      if (variant === 'forbidden') return '无权限执行该操作'\n")
	b.WriteString("      if (variant === 'error') return '操作失败，请重试'\n")
	b.WriteString("      return '提示'\n")
	b.WriteString("    }\n")
	b.WriteString("    const alertClass = (variant: string) => variant === 'default' ? 'ui-alert' : `ui-alert ui-alert--${variant}`\n")
	b.WriteString(refs.String())
	b.WriteString("    function onKeydown(event: KeyboardEvent) {\n")
	b.WriteString("      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {\n")
	b.WriteString("        event.preventDefault()\n")
	// 只有一个 command palette 时打开它；多实例时打开第一个。
	for _, id := range ids {
		if widgets[id].Widget == "command_palette" {
			fmt.Fprintf(&b, "        open_%s.value = true\n", id)
			break
		}
	}
	b.WriteString("      }\n")
	b.WriteString("    }\n")
	b.WriteString("    onMounted(() => window.addEventListener('keydown', onKeydown))\n")
	b.WriteString("    onUnmounted(() => window.removeEventListener('keydown', onKeydown))\n\n")

	conditional := len(file.Layout) > 1
	stateLayouts := map[string]string{}
	actionLayouts := map[string]string{}
	for _, layout := range file.Layout {
		if layout.On == nil {
			continue
		}
		conditional = true
		if layout.On.State != "" {
			stateLayouts[layout.On.State] = layout.ID
		}
		if layout.On.Action != "" {
			actionLayouts[layout.On.Action] = layout.ID
		}
	}

	for _, id := range ids {
		widget := widgets[id]
		if widget.Widget == "page" || pages.IsLayoutManaged(widget.Widget) {
			continue
		}
		source, err := renderWidgetFunction(widget)
		if err != nil {
			return nil, err
		}
		if len(actionLayouts) > 0 {
			source = strings.ReplaceAll(source, "emit('action', ", "emitAction(")
		}
		b.WriteString(source)
	}

	if conditional {
		if len(actionLayouts) > 0 {
			b.WriteString("    const layoutAction = ref('')\n")
		}
		b.WriteString("    const activeLayout = () => {\n")
		if len(stateLayouts) > 0 {
			b.WriteString("      switch (props.state) {\n")
			keys := sortedMapKeys(stateLayouts)
			for _, state := range keys {
				fmt.Fprintf(&b, "        case %s: return %s\n", jsString(state), jsString(stateLayouts[state]))
			}
			b.WriteString("      }\n")
		}
		if len(actionLayouts) > 0 {
			b.WriteString("      if (layoutAction.value) return layoutAction.value\n")
		}
		b.WriteString("      return \"default\"\n    }\n")
		if len(actionLayouts) > 0 {
			b.WriteString("    const emitAction = (name: string) => {\n      switch (name) {\n")
			keys := sortedMapKeys(actionLayouts)
			for _, action := range keys {
				fmt.Fprintf(&b, "        case %s: layoutAction.value = %s; break\n", jsString(action), jsString(actionLayouts[action]))
			}
			b.WriteString("        default: layoutAction.value = \"\"\n      }\n      emit('action', name)\n    }\n")
		}
		b.WriteString("    const renderLayout = (id: string) => {\n      switch (id) {\n")
		for _, l := range file.Layout {
			fmt.Fprintf(&b, "        case %s:\n          return [\n", jsString(l.ID))
			sections, err := layoutSections(l, pageType, "            ", "              ")
			if err != nil {
				return nil, fmt.Errorf("page %s: %w", file.Page, err)
			}
			b.WriteString(sections)
			b.WriteString("          ]\n")
		}
		b.WriteString("        default:\n          return []\n      }\n    }\n")
		b.WriteString("    return () => h('main', { class: 'ui-page', 'data-page-variant': " + jsString(rootWidget.Variant) + " }, [\n")
		b.WriteString("      ...renderLayout(activeLayout()),\n")
		b.WriteString("      h(Toast),\n")
		b.WriteString("    ])\n")
	} else {
		sections, err := layoutSections(layout, pageType, "      ", "        ")
		if err != nil {
			return nil, fmt.Errorf("page %s: %w", file.Page, err)
		}
		b.WriteString("    return () => h('main', { class: 'ui-page', 'data-page-variant': " + jsString(rootWidget.Variant) + " }, [\n")
		b.WriteString(sections)
		b.WriteString("      h(Toast),\n")
		b.WriteString("    ])\n")
	}
	b.WriteString("  },\n")
	b.WriteString("})\n")
	return b.Bytes(), nil
}

// layoutSections 按页面类型槽位顺序生成一个布局变体的区域节点。
func layoutSections(layout pageLayer, pageType pagedef.PageType, sectionIndent, childIndent string) (string, error) {
	var b strings.Builder
	for _, slotName := range pageType.SlotOrder() {
		items := layout.Regions[slotName]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%sh('section', { 'data-region': %s }, [\n", sectionIndent, jsString(slotName))
		for _, item := range items {
			if item.Widget == "" {
				continue
			}
			if pages.IsLayoutManaged(item.Widget) {
				return "", fmt.Errorf("layout %s: layout widget %s cannot be placed in a region; use layout regions", layout.ID, item.Widget)
			}
			fmt.Fprintf(&b, "%srender_%s(),\n", childIndent, item.Widget)
		}
		fmt.Fprintf(&b, "%s]),\n", sectionIndent)
	}
	return b.String(), nil
}

func sortedMapKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func renderWidgetFunction(widget pageWidget) (string, error) {
	id := widget.ID
	allowedAxes := []string{}
	switch widget.Widget {
	case "button":
		allowedAxes = []string{"shape", "width"}
	case "flex":
		allowedAxes = []string{"align", "wrap"}
	case "table":
		allowedAxes = []string{"size"}
	}
	if err := checkWidgetVariants(widget, allowedAxes...); err != nil {
		return "", err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "    const render_%s = () => isVisible(%s) ? (", id, jsString(id))
	switch widget.Widget {
	case "detail":
		fields := stringList(widget.Props["fields"])
		b.WriteString("h('div', { class: 'ui-detail ui-detail--default' }, [")
		for _, name := range fields {
			fmt.Fprintf(&b, "h('div', { key: %s }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), fieldRender(%s) === 'badge' ? h(Badge, { variant: 'primary' }, () => String(fieldValue(%s))) : h('div', { class: `ui-render-${fieldRender(%s)}` }, String(fieldValue(%s)))]),", jsString(name), jsString(name), jsString(name), jsString(name), jsString(name), jsString(name))
		}
		b.WriteString("])")
	case "button":
		action := widget.Events["click"]
		shape := defaultString(widget.Variants["shape"], "default")
		width := defaultString(widget.Variants["width"], "default")
		sizeArg := ""
		if size := stringValue(widget.Props["size"]); size != "" {
			sizeArg = fmt.Sprintf(", size: %s", jsString(size))
		}
		content := fmt.Sprintf("() => actionLabel(%s)", jsString(action))
		ariaArg := ""
		if shape == "icon" {
			icon := stringValue(widget.Props["icon"])
			if icon == "" {
				return "", fmt.Errorf("button %s: shape icon requires props.icon", id)
			}
			content = fmt.Sprintf("() => %s", jsString(icon))
			ariaArg = fmt.Sprintf(", 'aria-label': actionLabel(%s)", jsString(action))
		}
		fmt.Fprintf(&b, "h(ButtonWidget, { intent: %s, shape: %s, width: %s%s%s, onClick: () => emit('action', %s) }, %s)", jsString(defaultString(widget.Variant, "default")), jsString(shape), jsString(width), sizeArg, ariaArg, jsString(action), content)
	case "skeleton":
		fmt.Fprintf(&b, "h('div', { class: %s })", jsString(skeletonClass(widget.Variant)))
	case "alert":
		fmt.Fprintf(&b, "h('div', { class: alertClass(%s) }, stateMessage(%s))", jsString(widget.Variant), jsString(widget.Variant))
	case "text":
		fmt.Fprintf(&b, "h('p', { class: %s }, copyTexts[%s] ?? '')", jsString(textClass(widget.Variant)), jsString(stringValue(widget.Props["field"])))
	case "tabs":
		fmt.Fprintf(&b, "h('div', null, [h(Tabs, { modelValue: tab_%s.value, 'onUpdate:modelValue': (value: string) => { tab_%s.value = value }, tabs: tabs_%s, variant: %s }), h('p', { class: 'ui-text-body-sm' }, `当前视图：${tab_%s.value}`)])", id, id, id, jsString(defaultString(widget.Variant, "default")), id)
	case "command_palette":
		fmt.Fprintf(&b, "h('div', null, [h(Button, { intent: 'secondary', onClick: () => { open_%s.value = true } }, () => '命令面板'), h(CommandPalette, { open: open_%s.value, 'onUpdate:open': (value: boolean) => { open_%s.value = value }, items: commands_%s, onSelect: (value: string) => emit('action', value) })])", id, id, id, id)
	case "date_picker":
		fmt.Fprintf(&b, "h(DatePicker, { modelValue: date_%s.value, 'onUpdate:modelValue': (value: string) => { date_%s.value = value }, label: '日期', min: %s, max: %s })", id, id, jsString(stringValue(widget.Props["min"])), jsString(stringValue(widget.Props["max"])))
	case "switch":
		fmt.Fprintf(&b, "h(Switch, { modelValue: enabled_%s.value, 'onUpdate:modelValue': (value: boolean) => { enabled_%s.value = value }, label: '通知' })", id, id)
	case "progress":
		fmt.Fprintf(&b, "h(Progress, { value: Number(props.data[%s] ?? 0), variant: %s })", jsString(id+"_value"), jsString(defaultString(widget.Variant, "default")))
	case "spinner":
		b.WriteString("h(Spinner)")
	case "flex":
		args, err := flexArgs(widget)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "h(FlexWidget, { %s })", args)
	case "table":
		args := tableArgs(widget)
		slots := tableSlots(widget)
		if slots == "" {
			fmt.Fprintf(&b, "h(TableWidget, { %s })", args)
		} else {
			fmt.Fprintf(&b, "h(TableWidget, { %s }, %s)", args, slots)
		}
	case "drawer":
		fmt.Fprintf(&b, "h(DrawerWidget, { %s })", panelArgs(widget))
	case "form":
		fields := stringList(widget.Props["fields"])
		action := widget.Events["submit"]
		fmt.Fprintf(&b, "h('form', { class: %s, onSubmit: (event: Event) => { event.preventDefault(); emit('action', %s) } }, [%s])", jsString(formClass(widget.Variant)), jsString(action), strings.Join(mapStrings(fields, "fieldBlock"), ", "))
	case "field":
		fmt.Fprintf(&b, "fieldBlock(%s)", jsString(stringValue(widget.Props["field"])))
	case "filters":
		b.WriteString("h('div', { class: 'ui-filters' }, filterSpecs.map((filter) => h('label', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, filter.label || filter.name), h('select', { class: 'ui-select' }, [])])))")
	case "avatar":
		fmt.Fprintf(&b, "h(Avatar, { src: %s, alt: %s, fallback: %s, size: %s })", jsString(stringValue(widget.Props["src"])), jsString(defaultString(stringValue(widget.Props["alt"]), widget.ID)), jsString(stringValue(widget.Props["fallback"])), jsString(avatarSize(widget.Variant)))
	case "badge":
		fmt.Fprintf(&b, "h(Badge, { variant: %s }, () => %s)", jsString(defaultString(widget.Variant, "default")), jsString(defaultString(stringValue(widget.Props["text"]), stringValue(widget.Props["field"]))))
	case "breadcrumb":
		fmt.Fprintf(&b, "h(Breadcrumb, { items: %s })", jsonLiteral(linkItems(widget.Props["items"])))
	case "chart":
		fmt.Fprintf(&b, "h(Chart, { type: %s, labels: %s, series: %s })", jsString(chartKind(widget.Variant)), jsonArray(stringList(widget.Props["labels"])), jsonArray(widget.Props["series"]))
	case "dropdown_menu":
		fmt.Fprintf(&b, "h(DropdownMenu, { items: %s, label: %s, onSelect: (value: string) => emit('action', value) })", jsonLiteral(namedItems(widget.Props["items"])), jsString(defaultString(stringValue(widget.Props["label"]), widget.ID)))
	case "empty_state":
		fmt.Fprintf(&b, "h('div', { class: %s }, [h('p', { class: 'ui-text-heading-4' }, %s), h('p', { class: 'ui-text-body-sm' }, %s)])", jsString(emptyStateClass(widget.Variant)), jsString(defaultString(stringValue(widget.Props["title"]), widget.ID)), jsString(stringValue(widget.Props["description"])))
	case "menu":
		fmt.Fprintf(&b, "h('nav', { class: %s }, %s.map((item: { label: string }) => h('a', { class: 'ui-menu-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(menuClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "anchor":
		fmt.Fprintf(&b, "h('nav', { class: %s }, %s.map((item: { label: string }) => h('a', { class: 'ui-anchor-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(anchorClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "pagination":
		data := stringValue(widget.Props["data"])
		count := "0"
		if data != "" {
			count = fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as unknown[]).length : 0)", jsString(data), jsString(data))
		}
		fmt.Fprintf(&b, "h('nav', { class: 'ui-pagination ui-pagination--default' }, [h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '上一页'), h('span', { class: 'ui-pagination-item', 'data-part': 'item' }, String(%s)), h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '下一页')])", count)
	case "steps":
		fmt.Fprintf(&b, "h('ol', { class: %s }, %s.map((item: { label: string }) => h('li', { class: 'ui-steps-item', 'data-part': 'item' }, item.label)))", jsString(stepsClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "timeline":
		fmt.Fprintf(&b, "h('ol', { class: %s }, %s.map((item: { label: string }) => h('li', { class: 'ui-timeline-item' }, item.label)))", jsString(timelineClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "accordion":
		fmt.Fprintf(&b, "h('div', { class: %s }, %s.map((item: { label: string; value: string }) => h('details', { class: 'ui-accordion-item' }, [h('summary', null, item.label), h('p', null, item.value)])))", jsString(accordionClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "carousel":
		fmt.Fprintf(&b, "h('div', { class: %s }, %s.map((item: { label: string }) => h('div', { class: 'ui-carousel-item' }, item.label)))", jsString(carouselClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "back_top":
		fmt.Fprintf(&b, "h('button', { class: %s, type: 'button', onClick: () => window.scrollTo({ top: 0, behavior: 'smooth' }) }, '↑')", jsString(backTopClass(widget.Variant)))
	case "toggle":
		fmt.Fprintf(&b, "h('button', { class: %s, type: 'button', 'aria-pressed': 'false', onClick: () => emit('action', %s) }, %s)", jsString(toggleClass(widget.Variant)), jsString(widget.Events["click"]), jsString(defaultString(stringValue(widget.Props["label"]), widget.ID)))
	default:
		if !pages.IsRenderable(widget.Widget) {
			return "", fmt.Errorf("widget %s (%s) has no generated renderer yet", id, widget.Widget)
		}
		return "", fmt.Errorf("widget %s (%s) is missing a renderer case", id, widget.Widget)
	}
	b.WriteString(") : null\n")
	return b.String(), nil
}

func flexArgs(widget pageWidget) (string, error) {
	args := []string{fmt.Sprintf("variant: %s", jsString(defaultString(widget.Variant, "default")))}
	if align := widget.Variants["align"]; align != "" {
		args = append(args, fmt.Sprintf("align: %s", jsString(align)))
	}
	if wrap := widget.Variants["wrap"]; wrap != "" {
		if wrap != "wrap" {
			return "", fmt.Errorf("widget %s (flex) variants.wrap %q has no generated renderer yet", widget.ID, wrap)
		}
		args = append(args, "wrap: true")
	}
	return strings.Join(args, ", "), nil
}

func tableArgs(widget pageWidget) string {
	args := []string{
		fmt.Sprintf("columns: columns_%s", widget.ID),
		fmt.Sprintf("rows: %s", tableRowsExpr(widget)),
		fmt.Sprintf("view: %s", jsString(defaultString(widget.Variant, "default"))),
		fmt.Sprintf("size: %s", jsString(defaultString(widget.Variants["size"], "default"))),
	}
	for _, pair := range []struct{ prop, arg string }{
		{"density", "density"},
		{"caption", "caption"},
		{"empty_text", "emptyText"},
		{"row_key", "rowKey"},
	} {
		if value := stringValue(widget.Props[pair.prop]); value != "" {
			args = append(args, fmt.Sprintf("%s: %s", pair.arg, jsString(value)))
		}
	}
	return strings.Join(args, ", ")
}

func tableRowsExpr(widget pageWidget) string {
	data := stringValue(widget.Props["data"])
	if data == "" {
		return "[]"
	}
	return fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as TableRow[]) : [])", jsString(data), jsString(data))
}

func tableSlots(widget pageWidget) string {
	actions := stringList(widget.Props["row_actions"])
	if len(actions) == 0 {
		return ""
	}
	var calls []string
	for _, action := range actions {
		calls = append(calls, fmt.Sprintf("h(ButtonWidget, { intent: 'link', size: 'sm', onClick: () => emit('action', %s) }, () => actionLabel(%s))", jsString(action), jsString(action)))
	}
	return fmt.Sprintf("{ 'cell-__actions': ({ row }: { row: TableRow }) => h('div', null, [%s]) }", strings.Join(calls, ", "))
}

func panelArgs(widget pageWidget) string {
	title := stringValue(widget.Props["title"])
	if title == "" {
		title = widget.ID
	}
	description := stringValue(widget.Props["description"])
	trigger := stringValue(widget.Props["trigger_label"])
	if trigger == "" {
		trigger = "打开"
	}
	args := []string{
		fmt.Sprintf("title: %s", jsString(title)),
		fmt.Sprintf("description: %s", jsString(description)),
		fmt.Sprintf("triggerLabel: %s", jsString(trigger)),
		fmt.Sprintf("open: open_%s.value", widget.ID),
		fmt.Sprintf("'onUpdate:open': (value: boolean) => { open_%s.value = value }", widget.ID),
	}
	if side := widget.Variant; side != "" && side != "default" {
		args = append(args, fmt.Sprintf("side: %s", jsString(side)))
	}
	return strings.Join(args, ", ")
}

// checkWidgetVariants 拒绝生成器没有消费的副轴，避免契约通过但运行时静默丢样式。
func checkWidgetVariants(widget pageWidget, allowed ...string) error {
	allowedSet := map[string]bool{}
	for _, axis := range allowed {
		allowedSet[axis] = true
	}
	for axis := range widget.Variants {
		if !allowedSet[axis] {
			return fmt.Errorf("widget %s (%s) variants.%s has no generated renderer yet", widget.ID, widget.Widget, axis)
		}
	}
	return nil
}

func textClass(variant string) string {
	variant = defaultString(variant, "default")
	if variant == "default" {
		return "ui-text"
	}
	return "ui-text--" + variant
}

func skeletonClass(variant string) string {
	variant = defaultString(variant, "default")
	if variant == "default" {
		return "ui-skeleton"
	}
	return "ui-skeleton ui-skeleton--" + variant
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func jsString(value string) string {
	out, _ := json.Marshal(value)
	return string(out)
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func stringList(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

type namedValue struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Keywords string `json:"keywords,omitempty"`
}

func tabsValue(widget pageWidget) []namedValue {
	out := make([]namedValue, 0)
	items, _ := widget.Props["tabs"].([]any)
	for _, item := range items {
		entry, _ := item.(map[string]any)
		out = append(out, namedValue{Value: stringValue(entry["value"]), Label: stringValue(entry["label"]), Keywords: stringValue(entry["keywords"])})
	}
	return out
}

func commandsValue(widget pageWidget) []namedValue {
	out := make([]namedValue, 0)
	items, _ := widget.Props["commands"].([]any)
	for _, item := range items {
		entry, _ := item.(map[string]any)
		out = append(out, namedValue{Value: stringValue(entry["value"]), Label: stringValue(entry["label"]), Keywords: stringValue(entry["keywords"])})
	}
	return out
}

type linkItem struct {
	Label string `json:"label"`
	Href  string `json:"href,omitempty"`
}

func namedItems(value any) []namedValue {
	items, _ := value.([]any)
	out := make([]namedValue, 0, len(items))
	for _, item := range items {
		entry, _ := item.(map[string]any)
		out = append(out, namedValue{
			Value:    stringValue(entry["value"]),
			Label:    stringValue(entry["label"]),
			Keywords: stringValue(entry["keywords"]),
		})
	}
	return out
}

func linkItems(value any) []linkItem {
	items, _ := value.([]any)
	out := make([]linkItem, 0, len(items))
	for _, item := range items {
		entry, _ := item.(map[string]any)
		out = append(out, linkItem{Label: stringValue(entry["label"]), Href: stringValue(entry["href"])})
	}
	return out
}

func jsonLiteral(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func jsonArray(value any) string {
	encoded := jsonLiteral(value)
	if encoded == "null" {
		return "[]"
	}
	return encoded
}

func mapStrings(values []string, fn string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, fn+"("+jsString(value)+")")
	}
	return out
}

func formClass(variant string) string {
	return "ui-form ui-form--" + defaultString(variant, "default")
}

func emptyStateClass(variant string) string {
	return "ui-empty_state ui-empty_state--" + defaultString(variant, "default")
}

func menuClass(variant string) string {
	return "ui-menu ui-menu--" + defaultString(variant, "default")
}

func anchorClass(variant string) string {
	return "ui-anchor ui-anchor--" + defaultString(variant, "default")
}

func stepsClass(variant string) string {
	return "ui-steps ui-steps--" + defaultString(variant, "default")
}

func timelineClass(variant string) string {
	return "ui-timeline ui-timeline--" + defaultString(variant, "default")
}

func accordionClass(variant string) string {
	return "ui-accordion ui-accordion--" + defaultString(variant, "default")
}

func carouselClass(variant string) string {
	return "ui-carousel ui-carousel--" + defaultString(variant, "default")
}

func backTopClass(variant string) string {
	return "ui-back_top ui-back_top--" + defaultString(variant, "default")
}

func toggleClass(variant string) string {
	return "ui-toggle ui-toggle--" + defaultString(variant, "default")
}

func avatarSize(variant string) string {
	switch variant {
	case "sm", "md", "lg":
		return variant
	default:
		return "md"
	}
}

func chartKind(variant string) string {
	switch variant {
	case "line", "bar", "area", "pie":
		return variant
	default:
		return "line"
	}
}

// defaultLayout 只选 id=default 的排版变体；条件布局属于手写页面，不参与生成。
func defaultLayout(layouts []pageLayer) (pageLayer, error) {
	for _, layout := range layouts {
		if layout.ID == "default" {
			return layout, nil
		}
	}
	return pageLayer{}, fmt.Errorf("page has no default layout")
}

func allRegionItems(layout pageLayer) []pageRegionItem {
	var out []pageRegionItem
	for _, items := range layout.Regions {
		out = append(out, items...)
	}
	return out
}
