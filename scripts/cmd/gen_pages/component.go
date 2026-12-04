package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
)

// pageComponentFile 是页面渲染函数的生成结果；每个 feature.pages 都会生成。
type pageComponentFile struct {
	Path      string
	PageID    string
	RouteID   string
	RoutePath string
	Body      []byte
}

func renderPageComponents(root string) ([]pageComponentFile, error) {
	enums, err := loadPageEnums(root)
	if err != nil {
		return nil, err
	}
	maxDepth, err := loadPageMaxDepth(root)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "contracts/features/pages")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	routes, err := loadPageRoutes(root)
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
		body, err := pageComponentSource(file, enums, maxDepth)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		route := routes[file.ID]
		out = append(out, pageComponentFile{
			Path:      filepath.Join("apps/web/admin/src/generated", pascal(file.Page.Name)+"Page.generated.ts"),
			PageID:    file.ID,
			RouteID:   route.ID,
			RoutePath: route.Path,
			Body:      body,
		})
	}
	return out, nil
}

func loadPageMaxDepth(root string) (int, error) {
	schema, _, err := contractspec.LoadSchemaByType(root, "feature.pages")
	if err != nil {
		return 0, err
	}
	if schema.Limits.MaxWidgetDepth <= 0 {
		return 0, fmt.Errorf("feature.pages.limits.max_widget_depth must be >= 1")
	}
	return schema.Limits.MaxWidgetDepth, nil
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

func (w pageWidget) triggerAction(on string) string {
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			return trigger.Action
		}
	}
	return ""
}

func (w pageWidget) triggerActions(on string) []string {
	var out []string
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			out = append(out, trigger.Action)
		}
	}
	return out
}

// triggerLabel 返回某个触发通道的界面文案；没有显式 label 时回退到动作名。
func (w pageWidget) triggerLabel(on string) string {
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			if trigger.Label != "" {
				return trigger.Label
			}
			return trigger.Action
		}
	}
	return ""
}

// labelForAction 返回绑定到某个动作的触发文案；没有显式 label 时回退到动作名。
func (w pageWidget) labelForAction(action string) string {
	for _, trigger := range w.Triggers {
		if trigger.Action == action && trigger.Label != "" {
			return trigger.Label
		}
	}
	return action
}

// confirmForAction 返回绑定到某个动作的二次确认配置。
func (w pageWidget) confirmForAction(action string) *pageConfirm {
	for _, trigger := range w.Triggers {
		if trigger.Action == action {
			return trigger.Confirm
		}
	}
	return nil
}

// actionEmit 生成 emit('action', name[, confirm]) 表达式；确认属于触发点，不属于 action 契约。
func actionEmit(w pageWidget, action string) string {
	if confirm := w.confirmForAction(action); confirm != nil {
		message := confirm.Title
		if confirm.Body != "" {
			message += "\n" + confirm.Body
		}
		return fmt.Sprintf("emit('action', %s, %s)", jsString(action), jsString(message))
	}
	return fmt.Sprintf("emit('action', %s)", jsString(action))
}

// actionEmitRow 生成 table 行级 emit，第三参固定传当前行，供 row.* 参数解析。
func actionEmitRow(w pageWidget, action string) string {
	if confirm := w.confirmForAction(action); confirm != nil {
		message := confirm.Title
		if confirm.Body != "" {
			message += "\n" + confirm.Body
		}
		return fmt.Sprintf("emit('action', %s, %s, row)", jsString(action), jsString(message))
	}
	return fmt.Sprintf("emit('action', %s, undefined, row)", jsString(action))
}

func pageComponentSource(file pageFile, enums map[string][]pageEnumOption, maxDepth ...int) ([]byte, error) {
	limit := 0
	if len(maxDepth) > 0 {
		limit = maxDepth[0]
	}
	widgets := map[string]pageWidget{}
	var ordered []pageWidget
	slots := file.UI.slots()
	var register func(widget pageWidget, where string, depth int) error
	register = func(widget pageWidget, where string, depth int) error {
		if limit > 0 && depth > limit {
			return fmt.Errorf("page %s: widget nesting exceeds %d levels", file.Page.Name, limit)
		}
		if widget.ID == "" {
			return fmt.Errorf("page %s: %s has a widget without id", file.Page.Name, where)
		}
		if _, exists := widgets[widget.ID]; exists {
			return fmt.Errorf("page %s: duplicate widget id %s", file.Page.Name, widget.ID)
		}
		widget.Page = file.Page.Name
		widgets[widget.ID] = widget
		ordered = append(ordered, widget)
		for _, child := range widget.Widgets {
			if err := register(child, "widget "+widget.ID, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	for _, slot := range pageSlotOrder {
		for _, widget := range slots[slot] {
			if err := register(widget, "slot "+slot, 1); err != nil {
				return nil, err
			}
		}
	}
	if len(ordered) == 0 {
		return nil, fmt.Errorf("page %s has no widgets", file.Page.Name)
	}
	if len(file.UI.Body) == 0 {
		return nil, fmt.Errorf("page %s: ui.body must be non-empty", file.Page.Name)
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_pages; DO NOT EDIT.\n\n")
	b.WriteString("import { Avatar, Badge, Breadcrumb, Button, ButtonWidget, Chart, CommandPalette, DatePicker, DropdownMenu, DrawerWidget, FlexWidget, Progress, Spinner, Switch, TableWidget, Tabs, Toast } from '@webseed/ui-kit'\n")
	b.WriteString("import type { CommandItem, SelectOption, TableColumn, TableRow, TabItem } from '@webseed/ui-kit'\n")
	b.WriteString("import { defineComponent, h, onMounted, onUnmounted, ref, type PropType } from 'vue'\n\n")

	// 字段与动作元数据。
	b.WriteString("const fieldSpecs: Record<string, { label: string; render: string; widget: string; required: boolean; minLength: number; maxLength: number; autocomplete: string; options: SelectOption[] }> = {\n")
	for _, field := range file.Sources.Fields {
		options, err := resolveEnumOptions(enums, field.Enum)
		if err != nil {
			return nil, fmt.Errorf("page %s field %s: %w", file.Page.Name, field.Name, err)
		}
		encodedOptions, _ := json.Marshal(options)
		fmt.Fprintf(&b, "  %s: { label: %s, render: %s, widget: %s, required: %t, minLength: %d, maxLength: %d, autocomplete: %s, options: %s },\n", jsString(field.Name), jsString(field.Label), jsString(field.Render), jsString(field.Widget), field.Required, field.MinLength, field.MaxLength, jsString(field.Autocomplete), encodedOptions)
	}
	b.WriteString("}\n\n")
	b.WriteString("const filterSpecs: { name: string; label: string; options: SelectOption[] }[] = [\n")
	for _, filter := range file.Sources.Filters {
		options, err := resolveEnumOptions(enums, filter.Enum)
		if err != nil {
			return nil, fmt.Errorf("page %s filter %s: %w", file.Page.Name, filter.Name, err)
		}
		encodedOptions, _ := json.Marshal(options)
		fmt.Fprintf(&b, "  { name: %s, label: %s, options: %s },\n", jsString(filter.Name), jsString(filter.Label), encodedOptions)
	}
	b.WriteString("]\n\n")
	b.WriteString("const copyTexts: Record<string, string> = {\n")
	if copy := file.Page.ViewStates.Copy; copy != nil {
		fmt.Fprintf(&b, "  %s: %s,\n", jsString("title"), jsString(copy.Title))
		fmt.Fprintf(&b, "  %s: %s,\n", jsString("description"), jsString(copy.Description))
	}
	b.WriteString("}\n\n")
	b.WriteString("const viewStates: Record<string, { actions?: string[]; note?: string; copy?: Record<string, string> }> = {\n")
	stateNames := make([]string, 0, len(file.Page.ViewStates.States))
	for name := range file.Page.ViewStates.States {
		stateNames = append(stateNames, name)
	}
	sort.Strings(stateNames)
	for _, name := range stateNames {
		state := file.Page.ViewStates.States[name]
		actions := "undefined"
		if len(state.Actions) > 0 {
			encoded, _ := json.Marshal(state.Actions)
			actions = string(encoded)
		}
		copy := ""
		if state.Copy != nil {
			encoded, _ := json.Marshal(map[string]string{"title": state.Copy.Title, "description": state.Copy.Description})
			copy = ", copy: " + string(encoded)
		}
		fmt.Fprintf(&b, "  %s: { actions: %s, note: %s%s },\n", jsString(name), actions, jsString(state.Note), copy)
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
		if len(widget.States) == 0 {
			continue
		}
		values, _ := json.Marshal(widget.States)
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(id), values)
	}
	b.WriteString("}\n\n")
	b.WriteString("const widgetWhen: Record<string, [string, string][]> = {\n")
	for _, id := range ids {
		widget := widgets[id]
		if len(widget.When) == 0 {
			continue
		}
		values := make([][2]string, 0, len(widget.When))
		for _, cond := range widget.When {
			values = append(values, [2]string{cond.State, cond.Value})
		}
		encoded, _ := json.Marshal(values)
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(id), encoded)
	}
	b.WriteString("}\n\n")
	b.WriteString("const widgetDefaults: Record<string, string> = {\n")
	defaultKeys := make([]string, 0)
	for id, widget := range widgets {
		for name := range widget.WidgetStates {
			defaultKeys = append(defaultKeys, id+"\x00"+name)
		}
	}
	sort.Strings(defaultKeys)
	for _, key := range defaultKeys {
		parts := strings.SplitN(key, "\x00", 2)
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(parts[0]+"."+parts[1]), jsString(widgets[parts[0]].WidgetStates[parts[1]].Initial))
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
			actions := widget.triggerActions("row")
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
	meta, err := pageMetaSource(file)
	if err != nil {
		return nil, err
	}
	b.Write(meta)
	b.WriteString(fmt.Sprintf("\nconst PAGE_NAME = %s\n", jsString(file.Page.Name)))
	b.WriteString("\nexport default defineComponent({\n")
	fmt.Fprintf(&b, "  name: %s,\n", jsString(pascal(file.Page.Name)+"Page"))
	b.WriteString("  props: {\n")
	b.WriteString("    data: { type: Object as PropType<Record<string, unknown>>, default: () => ({}) },\n")
	b.WriteString("    state: { type: String, default: '' },\n")
	b.WriteString("    localState: { type: Object as PropType<Record<string, string>>, default: () => ({}) },\n")
	b.WriteString("  },\n")
	b.WriteString("  emits: ['action', 'field'],\n")
	b.WriteString("  setup(props, { emit }) {\n")
	b.WriteString("    const fieldValue = (name: string, source = '') => {\n")
	b.WriteString("      const scope = source && props.data[source] && typeof props.data[source] === 'object' ? props.data[source] as Record<string, unknown> : props.data\n")
	b.WriteString("      return scope[name] ?? '—'\n")
	b.WriteString("    }\n")
	b.WriteString("    const chartRows = (source: string) => Array.isArray(props.data[source]) ? (props.data[source] as Record<string, unknown>[]) : []\n")
	b.WriteString("    const fieldLabel = (name: string) => fieldSpecs[name]?.label || name\n")
	b.WriteString("    const copyText = (field: string) => (props.state ? viewStates[props.state]?.copy?.[field] : undefined) ?? copyTexts[field] ?? ''\n")
	b.WriteString("    const fieldRender = (name: string) => fieldSpecs[name]?.render || 'text'\n")
	b.WriteString("    const fieldControl = (name: string) => {\n")
	b.WriteString("      const spec = fieldSpecs[name]\n")
	b.WriteString("      const value = String(props.data[name] ?? '')\n")
	b.WriteString("      const onField = (event: Event) => emit('field', name, (event.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement).value)\n")
	b.WriteString("      const testId = `page.${PAGE_NAME}.field.${name}`\n")
	b.WriteString("      if (spec?.widget === 'textarea') return h('textarea', { class: 'ui-textarea', value, onInput: onField, 'data-testid': testId })\n")
	b.WriteString("      if (spec?.widget === 'select') return h('select', { class: 'ui-select', value, onChange: onField, 'data-testid': testId }, (spec.options ?? []).map((option) => h('option', { value: option.value }, option.label)))\n")
	b.WriteString("      if (spec?.widget === 'hidden') return h('input', { type: 'hidden', value, 'data-testid': testId })\n")
	b.WriteString("      const type = spec?.widget === 'password' ? 'password' : spec?.widget === 'email' ? 'email' : spec?.widget === 'tel' ? 'tel' : spec?.widget === 'integer' ? 'number' : 'text'\n")
	b.WriteString("      const attrs: Record<string, unknown> = { class: 'ui-input', type, value, onInput: onField, 'data-testid': testId }\n")
	b.WriteString("      if (spec?.required) attrs.required = true\n")
	b.WriteString("      if (spec?.minLength) attrs.minlength = spec.minLength\n")
	b.WriteString("      if (spec?.maxLength) attrs.maxlength = spec.maxLength\n")
	b.WriteString("      if (spec?.autocomplete) attrs.autocomplete = spec.autocomplete\n")
	b.WriteString("      return h('input', attrs)\n")
	b.WriteString("    }\n")
	b.WriteString("    const fieldBlock = (name: string) => h('label', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(name)), fieldControl(name)])\n")

	b.WriteString("    const isVisible = (id: string) => {\n")
	b.WriteString("      const states = widgetStates[id] ?? []\n")
	b.WriteString("      const pageVisible = states.length === 0 || Boolean(props.state && states.includes(props.state))\n")
	b.WriteString("      const conditions = widgetWhen[id] ?? []\n")
	b.WriteString("      const local = props.localState ?? {}\n")
	b.WriteString("      const localVisible = conditions.every(([state, value]) => (local[id + \".\" + state] ?? widgetDefaults[id + \".\" + state]) === value)\n")
	b.WriteString("      return pageVisible && localVisible\n")
	b.WriteString("    }\n")
	b.WriteString("    const stateMessage = (variant: string) => {\n")
	b.WriteString("      const state = props.state ? viewStates[props.state] : undefined\n")
	b.WriteString("      if (state?.note) return state.note\n")
	b.WriteString("      if (variant === 'forbidden') return '无权限执行该操作'\n")
	b.WriteString("      if (variant === 'error') return '操作失败，请重试'\n")
	b.WriteString("      return '提示'\n")
	b.WriteString("    }\n")
	b.WriteString("    const alertClass = (variant: string) => variant === 'default' ? 'ui-alert' : `ui-alert ui-alert--${variant}`\n")
	b.WriteString("    const stateMarkers = () => Object.keys(viewStates).map((state) => h('div', { key: `state-${state}`, hidden: props.state !== state, 'data-testid': `page.${PAGE_NAME}.state.${state}` }))\n")
	b.WriteString(refs.String())
	b.WriteString("    function onKeydown(event: KeyboardEvent) {\n")
	b.WriteString("      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {\n")
	b.WriteString("        event.preventDefault()\n")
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

	emptyTitle, emptyDescription := "", ""
	if empty, ok := file.Page.ViewStates.States["empty"]; ok && empty.Copy != nil {
		emptyTitle = empty.Copy.Title
		emptyDescription = empty.Copy.Description
	}
	for _, id := range ids {
		widget := widgets[id]
		if widget.Widget == "empty_state" {
			props := map[string]any{}
			for key, value := range widget.Props {
				props[key] = value
			}
			if _, ok := props["title"]; !ok && emptyTitle != "" {
				props["title"] = emptyTitle
			}
			if _, ok := props["body"]; !ok && emptyDescription != "" {
				props["body"] = emptyDescription
			}
			widget.Props = props
		}
		source, err := renderWidgetFunction(widget)
		if err != nil {
			return nil, err
		}
		b.WriteString(source)
	}

	sections, err := slotSections(file.UI.slots(), "      ", "        ", file.Page.Name)
	if err != nil {
		return nil, fmt.Errorf("page %s: %w", file.Page.Name, err)
	}
	tag := "main"
	class := "ui-page"
	if file.Page.Presentation != "route" {
		tag = "div"
		class = "ui-" + file.Page.Presentation
	}
	rootProps := fmt.Sprintf("class: %s, 'data-page': %s, 'data-presentation': %s, 'data-testid': %s", jsString(class), jsString(file.Page.Name), jsString(file.Page.Presentation), jsString("page."+file.Page.Name))
	fmt.Fprintf(&b, "    return () => h(%s, { %s }, [\n", jsString(tag), rootProps)
	b.WriteString(sections)
	b.WriteString("      ...stateMarkers(),\n")
	b.WriteString("      h(Toast),\n")
	b.WriteString("    ])\n")
	b.WriteString("  },\n")
	b.WriteString("})\n")
	return b.Bytes(), nil
}

// slotSections 按固定槽位顺序生成区域节点。
func slotSections(slots map[string][]pageWidget, sectionIndent, childIndent, pageName string) (string, error) {
	var b strings.Builder
	for _, slotName := range pageSlotOrder {
		items := slots[slotName]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%sh('section', { 'data-region': %s }, [\n", sectionIndent, jsString(slotName))
		for _, item := range items {
			if item.ID == "" {
				continue
			}
			fmt.Fprintf(&b, "%sh('div', { 'data-testid': %s }, [render_%s()]),\n", childIndent, jsString("page."+pageName+".element."+item.ID), item.ID)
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
	fmt.Fprintf(&b, "    const render_%s = () => isVisible(%s) ? ", id, jsString(id))
	switch widget.Widget {
	case "detail":
		fields := stringList(widget.Props["fields"])
		b.WriteString("h('div', { class: 'ui-detail ui-detail--default' }, [")
		source := stringValue(widget.Props["source"])
		for _, name := range fields {
			fmt.Fprintf(&b, "h('div', { key: %s }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), fieldRender(%s) === 'badge' ? h(Badge, { variant: 'primary' }, () => String(fieldValue(%s, %s))) : h('div', { class: `ui-render-${fieldRender(%s)}` }, String(fieldValue(%s, %s)))]),", jsString(name), jsString(name), jsString(name), jsString(name), jsString(source), jsString(name), jsString(name), jsString(source))
		}
		b.WriteString("])")
	case "button":
		action := widget.triggerAction("click")
		if action == "" {
			return "", fmt.Errorf("button %s requires a click trigger", id)
		}
		shape := defaultString(widget.Variants["shape"], "default")
		width := defaultString(widget.Variants["width"], "default")
		sizeArg := ""
		if size := stringValue(widget.Props["size"]); size != "" {
			sizeArg = fmt.Sprintf(", size: %s", jsString(size))
		}
		label := stringValue(widget.Props["label"])
		if label == "" {
			label = widget.labelForAction(action)
		}
		content := fmt.Sprintf("() => %s", jsString(label))
		ariaArg := ""
		if shape == "icon" {
			icon := stringValue(widget.Props["icon"])
			if icon == "" {
				return "", fmt.Errorf("button %s: shape icon requires props.icon", id)
			}
			content = fmt.Sprintf("() => %s", jsString(icon))
			ariaArg = fmt.Sprintf(", 'aria-label': %s", jsString(label))
		}
		testArg := ""
		if widget.Page != "" {
			testArg = fmt.Sprintf(", 'data-testid': %s", jsString("page."+widget.Page+".action."+action))
		}
		fmt.Fprintf(&b, "h(ButtonWidget, { intent: %s, shape: %s, width: %s%s%s%s, onClick: () => %s }, %s)", jsString(defaultString(widget.Variant, "default")), jsString(shape), jsString(width), sizeArg, ariaArg, testArg, actionEmit(widget, action), content)
	case "skeleton":
		fmt.Fprintf(&b, "h('div', { class: %s })", jsString(skeletonClass(widget.Variant)))
	case "alert":
		fmt.Fprintf(&b, "h('div', { class: alertClass(%s) }, stateMessage(%s))", jsString(widget.Variant), jsString(widget.Variant))
	case "text":
		fmt.Fprintf(&b, "h('p', { class: %s }, copyText(%s))", jsString(textClass(widget.Variant)), jsString(stringValue(widget.Props["field"])))
	case "tabs":
		fmt.Fprintf(&b, "h('div', null, [h(Tabs, { modelValue: tab_%s.value, 'onUpdate:modelValue': (value: string) => { tab_%s.value = value }, tabs: tabs_%s, variant: %s }), h('p', { class: 'ui-text-body-sm' }, `当前视图：${tab_%s.value}`)])", id, id, id, jsString(defaultString(widget.Variant, "default")), id)
	case "command_palette":
		fmt.Fprintf(&b, "h('div', null, [h(Button, { intent: 'secondary', onClick: () => { open_%s.value = true } }, () => '命令面板'), h(CommandPalette, { open: open_%s.value, 'onUpdate:open': (value: boolean) => { open_%s.value = value }, items: commands_%s, onSelect: (value: string) => emit('action', value) })])", id, id, id, id)
	case "date_picker":
		fmt.Fprintf(&b, "h(DatePicker, { modelValue: date_%s.value, 'onUpdate:modelValue': (value: string) => { date_%s.value = value }, label: '日期', min: %s, max: %s })", id, id, jsString(stringValue(widget.Props["min"])), jsString(stringValue(widget.Props["max"])))
	case "switch":
		fmt.Fprintf(&b, "h(Switch, { modelValue: enabled_%s.value, 'onUpdate:modelValue': (value: boolean) => { enabled_%s.value = value }, label: %s })", id, id, jsString(defaultString(stringValue(widget.Props["label"]), "通知")))
	case "progress":
		value := "0"
		if raw := stringValue(widget.Props["value"]); raw != "" {
			value = fmt.Sprintf("Number(%s)", jsString(raw))
		}
		fmt.Fprintf(&b, "h(Progress, { value: %s, variant: %s })", value, jsString(defaultString(widget.Variant, "default")))
	case "spinner":
		b.WriteString("h(Spinner)")
	case "flex":
		args, err := flexArgs(widget)
		if err != nil {
			return "", err
		}
		children := ""
		if len(widget.Widgets) > 0 {
			var calls []string
			for _, child := range widget.Widgets {
				calls = append(calls, fmt.Sprintf("render_%s()", child.ID))
			}
			children = fmt.Sprintf(", [%s]", strings.Join(calls, ", "))
		}
		fmt.Fprintf(&b, "h(FlexWidget, { %s }%s)", args, children)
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
		action := widget.triggerAction("submit")
		if action == "" {
			return "", fmt.Errorf("form %s requires a submit trigger", id)
		}
		children := mapStrings(fields, "fieldBlock")
		for _, aux := range widget.triggerActions("aux") {
			children = append(children, fmt.Sprintf("h('button', { class: 'ui-button ui-button--secondary ui-button--md', type: 'button', onClick: () => %s }, () => %s)", actionEmit(widget, aux), jsString(widget.labelForAction(aux))))
		}
		testArg := ""
		if widget.Page != "" {
			testArg = fmt.Sprintf(", 'data-testid': %s", jsString("page."+widget.Page+".action."+action))
		}
		children = append(children, fmt.Sprintf("h('button', { class: 'ui-button ui-button--primary ui-button--md', type: 'submit'%s }, () => '提交')", testArg))
		fmt.Fprintf(&b, "h('form', { class: %s, onSubmit: (event: Event) => { event.preventDefault(); %s } }, [%s])", jsString(formClass(widget.Variant)), actionEmit(widget, action), strings.Join(children, ", "))
	case "field":
		field := stringValue(widget.Props["field"])
		fmt.Fprintf(&b, "h('div', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), h('div', { class: `ui-render-${fieldRender(%s)}` }, String(fieldValue(%s)))])", jsString(field), jsString(field), jsString(field))
	case "filters":
		b.WriteString("h('div', { class: 'ui-filters' }, filterSpecs.map((filter) => h('label', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, filter.label || filter.name), h('select', { class: 'ui-select' }, filter.options.map((option) => h('option', { value: option.value }, option.label)))])))")
	case "avatar":
		fmt.Fprintf(&b, "h(Avatar, { src: %s, alt: %s, fallback: %s, size: %s })", jsString(stringValue(widget.Props["src"])), jsString(defaultString(stringValue(widget.Props["alt"]), widget.ID)), jsString(stringValue(widget.Props["fallback"])), jsString(avatarSize(widget.Variant)))
	case "badge":
		fmt.Fprintf(&b, "h(Badge, { variant: %s }, () => %s)", jsString(defaultString(widget.Variant, "default")), jsString(defaultString(stringValue(widget.Props["text"]), stringValue(widget.Props["field"]))))
	case "breadcrumb":
		fmt.Fprintf(&b, "h(Breadcrumb, { items: %s })", jsonLiteral(linkItems(widget.Props["items"])))
	case "chart":
		source := stringValue(widget.Props["source"])
		x := stringValue(widget.Props["x"])
		series := stringList(widget.Props["series"])
		labels := fmt.Sprintf("chartRows(%s).map((row) => String(row[%s] ?? ''))", jsString(source), jsString(x))
		var values []string
		for _, name := range series {
			values = append(values, fmt.Sprintf("{ label: %s, values: chartRows(%s).map((row) => Number(row[%s] ?? 0)) }", jsString(name), jsString(source), jsString(name)))
		}
		fmt.Fprintf(&b, "h(Chart, { type: %s, labels: %s, series: [%s] })", jsString(chartKind(widget.Variant)), labels, strings.Join(values, ", "))
	case "dropdown_menu":
		fmt.Fprintf(&b, "h(DropdownMenu, { items: %s, label: %s, onSelect: (value: string) => emit('action', value) })", jsonLiteral(namedItems(widget.Props["items"])), jsString(defaultString(stringValue(widget.Props["label"]), widget.ID)))
	case "empty_state":
		fmt.Fprintf(&b, "h('div', { class: %s }, [h('p', { class: 'ui-text-heading-3' }, %s), h('p', { class: 'ui-text-body-sm' }, %s)])", jsString(emptyStateClass(widget.Variant)), jsString(defaultString(stringValue(widget.Props["title"]), widget.ID)), jsString(stringValue(widget.Props["body"])))
	case "menu":
		selected := stringValue(widget.Props["selected"])
		fmt.Fprintf(&b, "h('nav', { class: %s }, %s.map((item: { label: string; value: string }) => h('a', { class: item.value === %s ? 'ui-menu-item ui-menu-item--selected' : 'ui-menu-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(menuClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])), jsString(selected))
	case "anchor":
		fmt.Fprintf(&b, "h('nav', { class: %s }, %s.map((item: { label: string }) => h('a', { class: 'ui-anchor-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(anchorClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "pagination":
		source := stringValue(widget.Props["source"])
		count := "0"
		if source != "" {
			count = fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as unknown[]).length : 0)", jsString(source), jsString(source))
		}
		fmt.Fprintf(&b, "h('nav', { class: 'ui-pagination ui-pagination--default' }, [h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '上一页'), h('span', { class: 'ui-pagination-item', 'data-part': 'item' }, String(%s)), h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '下一页')])", count)
	case "steps":
		current := stringValue(widget.Props["current"])
		fmt.Fprintf(&b, "h('ol', { class: %s }, %s.map((item: { label: string; value: string }) => h('li', { class: item.value === %s ? 'ui-steps-item ui-steps-item--current' : 'ui-steps-item', 'data-part': 'item' }, item.label)))", jsString(stepsClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])), jsString(current))
	case "timeline":
		source := stringValue(widget.Props["source"])
		fields := stringList(widget.Props["fields"])
		labelField := ""
		if len(fields) > 0 {
			labelField = fields[0]
		}
		fmt.Fprintf(&b, "h('ol', { class: %s }, chartRows(%s).map((row) => h('li', { class: 'ui-timeline-item' }, String(row[%s] ?? ''))))", jsString(timelineClass(widget.Variant)), jsString(source), jsString(labelField))
	case "accordion":
		fmt.Fprintf(&b, "h('div', { class: %s }, %s.map((item: { label: string; value: string }) => h('details', { class: 'ui-accordion-item' }, [h('summary', null, item.label), h('p', null, item.value)])))", jsString(accordionClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "carousel":
		fmt.Fprintf(&b, "h('div', { class: %s }, %s.map((item: { label: string }) => h('div', { class: 'ui-carousel-item' }, item.label)))", jsString(carouselClass(widget.Variant)), jsonLiteral(namedItems(widget.Props["items"])))
	case "back_top":
		fmt.Fprintf(&b, "h('button', { class: %s, type: 'button', onClick: () => window.scrollTo({ top: 0, behavior: 'smooth' }) }, '↑')", jsString(backTopClass(widget.Variant)))
	case "toggle":
		action := widget.triggerAction("click")
		fmt.Fprintf(&b, "h('button', { class: %s, type: 'button', 'aria-pressed': 'false', onClick: () => %s }, %s)", jsString(toggleClass(widget.Variant)), actionEmit(widget, action), jsString(defaultString(stringValue(widget.Props["label"]), widget.ID)))
	default:
		if !pages.IsRenderable(widget.Widget) {
			return "", fmt.Errorf("widget %s (%s) has no generated renderer yet", id, widget.Widget)
		}
		return "", fmt.Errorf("widget %s (%s) is missing a renderer case", id, widget.Widget)
	}
	b.WriteString(" : null\n")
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
	if widget.Page != "" {
		args = append(args, fmt.Sprintf("rowTestId: %s", jsString("page."+widget.Page+".row."+widget.ID)))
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
	source := stringValue(widget.Props["source"])
	if source == "" {
		return "[]"
	}
	return fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as TableRow[]) : ((props.data[%s] as { items?: TableRow[] } | undefined)?.items ?? []))", jsString(source), jsString(source), jsString(source))
}

func tableSlots(widget pageWidget) string {
	actions := widget.triggerActions("row")
	if len(actions) == 0 {
		return ""
	}
	var calls []string
	for _, action := range actions {
		testArg := ""
		if widget.Page != "" {
			testArg = fmt.Sprintf(", 'data-testid': %s", jsString("page."+widget.Page+".action."+action))
		}
		calls = append(calls, fmt.Sprintf("h(ButtonWidget, { intent: 'link', size: 'sm'%s, onClick: () => %s }, () => %s)", testArg, actionEmitRow(widget, action), jsString(widget.labelForAction(action))))
	}
	return fmt.Sprintf("{ 'cell-__actions': ({ row }: { row: TableRow }) => h('div', null, [%s]) }", strings.Join(calls, ", "))
}

func panelArgs(widget pageWidget) string {
	title := stringValue(widget.Props["title"])
	if title == "" {
		title = widget.ID
	}
	description := stringValue(widget.Props["body"])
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

type pageMetaAction struct {
	Name          string         `json:"name"`
	Summary       string         `json:"summary"`
	Operation     string         `json:"operation,omitempty"`
	Permission    string         `json:"permission,omitempty"`
	AvailableWhen map[string]any `json:"availableWhen,omitempty"`
	Steps         []pageStep     `json:"steps"`
	Errors        []pageError    `json:"errors,omitempty"`
}

type pageMetaDoc struct {
	ID           string                     `json:"id"`
	Presentation string                     `json:"presentation"`
	Init         []pageStep                 `json:"init,omitempty"`
	Returns      map[string][]pageReturn    `json:"returns,omitempty"`
	Sources      map[string]pageSource      `json:"sources,omitempty"`
	Topics       map[string]pageTopic       `json:"topics,omitempty"`
	ViewStates   map[string]pageState       `json:"viewStates"`
	WidgetStates map[string]pageWidgetState `json:"widgetStates,omitempty"`
	Actions      []pageMetaAction           `json:"actions"`
}

func collectPageWidgets(slots map[string][]pageWidget) map[string]pageWidget {
	out := map[string]pageWidget{}
	var walk func([]pageWidget)
	walk = func(items []pageWidget) {
		for _, item := range items {
			out[item.ID] = item
			walk(item.Widgets)
		}
	}
	for _, items := range slots {
		walk(items)
	}
	return out
}

func pageMetaSource(file pageFile) ([]byte, error) {
	widgets := collectPageWidgets(file.UI.slots())
	names := make([]string, 0, len(file.Action))
	for name := range file.Action {
		names = append(names, name)
	}
	sort.Strings(names)
	actions := make([]pageMetaAction, 0, len(names))
	for _, name := range names {
		action := file.Action[name]
		steps := action.Steps
		if steps == nil {
			steps = []pageStep{}
		}
		actions = append(actions, pageMetaAction{
			Name:          name,
			Summary:       action.Summary,
			Operation:     action.Operation,
			Permission:    action.Permission,
			AvailableWhen: action.AvailableWhen,
			Steps:         steps,
			Errors:        action.Errors,
		})
	}
	sources := file.Sources.Data
	if len(sources) == 0 {
		sources = nil
	}
	viewStates := file.Page.ViewStates.States
	if viewStates == nil {
		viewStates = map[string]pageState{}
	}
	widgetStates := map[string]pageWidgetState{}
	for id, widget := range widgets {
		for name, state := range widget.WidgetStates {
			widgetStates[id+"."+name] = state
		}
	}
	encoded, err := json.MarshalIndent(pageMetaDoc{
		ID:           file.ID,
		Presentation: file.Page.Presentation,
		Init:         file.Page.Init,
		Returns:      file.Page.Returns,
		Sources:      sources,
		Topics:       file.Topics,
		ViewStates:   viewStates,
		WidgetStates: widgetStates,
		Actions:      actions,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return []byte("export const pageMeta = " + string(encoded) + " as const\n\n"), nil
}

func renderPageRegistry(files []pageComponentFile) pageComponentFile {
	sorted := append([]pageComponentFile(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].PageID < sorted[j].PageID })
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_pages; DO NOT EDIT.\n\n")
	b.WriteString("export const pageLoaders = {\n")
	for _, file := range sorted {
		name := strings.TrimSuffix(filepath.Base(file.Path), ".ts")
		fmt.Fprintf(&b, "  %s: () => import('./%s'),\n", jsString(file.PageID), name)
	}
	b.WriteString("} as const\n\n")
	b.WriteString("export const pageRoutes = {\n")
	for _, file := range sorted {
		if file.RouteID == "" {
			continue
		}
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(file.RouteID), jsString(file.PageID))
	}
	b.WriteString("} as const\n")
	b.WriteString("\nexport const pageRoutePaths = {\n")
	for _, file := range sorted {
		if file.RouteID == "" || file.RoutePath == "" {
			continue
		}
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(file.RouteID), jsString(file.RoutePath))
	}
	b.WriteString("} as const\n")
	return pageComponentFile{
		Path: "apps/web/admin/src/generated/page-registry.ts",
		Body: b.Bytes(),
	}
}

// renderPageTypes 输出 PageShell 与生成页面共享的 pageMeta 类型；
// 结构必须与 pageMetaDoc/pageAction/pageEffect 的 JSON 形状一致。
func renderPageTypes() pageComponentFile {
	return pageComponentFile{
		Path: "apps/web/admin/src/generated/page-types.ts",
		Body: []byte(`// Code generated by gen_pages; DO NOT EDIT.

export type PageStepInput = {
  id: string
  value: string
  type?: string
  enum?: unknown
  required?: boolean
  optional?: boolean
  default?: unknown
  secret?: boolean
}

export type PageStepOutput = {
  id: string
  type?: string
}

export type PageStepWhen = {
  input: string
  expr: string
  goto: string
}

export type PageStep = {
  id: string
  kind: string
  summary: string
  capability?: string
  operation?: string
  route?: string
  page?: string
  topic?: string
  target?: string
  widget?: string
  state?: string
  value?: string
  sources?: readonly string[]
  refreshOnClose?: readonly string[]
  input?: readonly PageStepInput[]
  output?: readonly PageStepOutput[]
  errors?: readonly string[]
  rules?: readonly string[]
  when?: readonly PageStepWhen[]
  goto?: string
}

export type PageAction = {
  name: string
  summary: string
  operation?: string
  permission?: string
  availableWhen?: Readonly<Record<string, unknown>>
  steps: readonly PageStep[]
  errors?: readonly PageError[]
}

export type PageSource = {
  capability: string
  operation: string
  params?: Record<string, unknown>
}

export type PageTopicPayload = {
  id: string
  type: string
  required: boolean
}

export type PageTopicSubscribe = {
  action: string
}

export type PageTopic = {
  summary: string
  payload?: readonly PageTopicPayload[]
  subscribe?: readonly PageTopicSubscribe[]
}

export type PageCopy = {
  title: string
  description: string
}

export type PageViewState = {
  actions?: readonly string[]
  note?: string
  copy?: PageCopy
}

export type PageError = {
  error: string
  show: string
  field?: string
}

export type PageReturn = {
  id: string
  type: string
  required: boolean
}

export type PageWidgetState = {
  initial: string
  values: readonly string[]
}

export type PageMeta = {
  id: string
  presentation: string
  init?: readonly PageStep[]
  returns?: Readonly<Record<string, readonly PageReturn[]>>
  widgetStates?: Readonly<Record<string, PageWidgetState>>
  sources?: Readonly<Record<string, PageSource>>
  topics?: Readonly<Record<string, PageTopic>>
  viewStates: Readonly<Record<string, PageViewState>>
  actions: readonly PageAction[]
}
`),
	}
}
