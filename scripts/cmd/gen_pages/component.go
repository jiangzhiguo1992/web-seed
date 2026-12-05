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

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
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
	axes, err := loadWidgetVariantAxes(root)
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
	operations, err := loadFlowOperationBindings(root)
	if err != nil {
		return nil, err
	}
	var pages []pageFile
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
		pages = append(pages, file)
	}
	var out []pageComponentFile
	for _, file := range pages {
		route := routes[file.ID]
		presentation := "dialog"
		if route.ID != "" || file.Info.Name == "not_found" {
			presentation = "route"
		} else if file.Info.Presentation != "" {
			presentation = file.Info.Presentation
		}
		body, err := pageComponentSource(file, enums, axes, presentation, operations, maxDepth)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Info.Name, err)
		}
		out = append(out, pageComponentFile{
			Path:      filepath.Join("apps/web/admin/src/generated", pascal(file.Info.Name)+"Page.generated.ts"),
			PageID:    file.ID,
			RouteID:   route.ID,
			RoutePath: route.Path,
			Body:      body,
		})
	}
	return out, nil
}

// pageMaxWidgetDepth 是页面 widget 树的最大深度；契约不再声明该数值。
const pageMaxWidgetDepth = 100

func loadPageMaxDepth(_ string) (int, error) {
	return pageMaxWidgetDepth, nil
}

// loadWidgetVariantAxes 读取 _widgets.yaml 的 widget → variant → axis 索引。
func loadWidgetVariantAxes(root string) (map[string]map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]map[string]string{}
	for _, rawGroup := range doc {
		group, ok := rawGroup.(map[string]any)
		if !ok {
			continue
		}
		for name, rawWidget := range group {
			if strings.HasPrefix(name, "$") {
				continue
			}
			widget, ok := rawWidget.(map[string]any)
			if !ok {
				continue
			}
			axes := map[string]string{}
			variants, _ := widget["variants"].(map[string]any)
			for variantName, rawVariant := range variants {
				if strings.HasPrefix(variantName, "$") {
					continue
				}
				axis := "style"
				if variant, ok := rawVariant.(map[string]any); ok {
					if value, _ := variant["axis"].(string); value != "" {
						axis = value
					}
				}
				axes[variantName] = axis
			}
			out[name] = axes
		}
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

// triggerLabel 返回某个触发通道的界面文案；summary 是契约要求的界面文案。
func (w pageWidget) triggerLabel(on string) string {
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			if trigger.Summary != "" {
				return trigger.Summary
			}
			return trigger.Action
		}
	}
	return ""
}

// labelForAction 返回绑定到某个动作的触发文案。
func (w pageWidget) labelForAction(action string) string {
	for _, trigger := range w.Triggers {
		if trigger.Action == action && trigger.Summary != "" {
			return trigger.Summary
		}
	}
	return action
}

// triggerEnable 返回某个动作的启用守卫。
func (w pageWidget) triggerEnable(action string) string {
	for _, trigger := range w.Triggers {
		if trigger.Action == action {
			return trigger.Enable
		}
	}
	return ""
}

// actionEmit 生成 emit('action', name) 表达式；enable 守卫作为第五参传给 PageShell。
func actionEmit(w pageWidget, action string) string {
	if enable := w.triggerEnable(action); enable != "" {
		return fmt.Sprintf("emit('action', %s, undefined, undefined, %s)", jsString(action), jsString(enable))
	}
	return fmt.Sprintf("emit('action', %s)", jsString(action))
}

// actionEmitRow 生成 table 行级 emit，第三参固定传当前行，供 row.* 参数解析。
func actionEmitRow(w pageWidget, action string) string {
	if enable := w.triggerEnable(action); enable != "" {
		return fmt.Sprintf("emit('action', %s, undefined, row, %s)", jsString(action), jsString(enable))
	}
	return fmt.Sprintf("emit('action', %s, undefined, row)", jsString(action))
}

// bindFields 返回 props fields 的字段名，按声明顺序。
func (w pageWidget) bindFields() []string {
	var out []string
	for _, prop := range w.Props {
		for _, field := range prop.Fields {
			if field.Name != "" {
				out = append(out, field.Name)
			}
		}
	}
	return out
}

// source 返回 widget 运行时读取的 source key。
func (w pageWidget) source() string {
	for _, prop := range w.Props {
		if prop.Bind != "" && prop.Bind != "info" {
			return prop.Bind
		}
	}
	return ""
}

// field 返回第一个 props field。
func (w pageWidget) field() string {
	fields := w.bindFields()
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// chartX 返回 chart 的第一个 props field（x 轴）。
func (w pageWidget) chartX() string {
	fields := w.bindFields()
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// chartSeries 返回 chart 的其余 props field（series）。
func (w pageWidget) chartSeries() []string {
	fields := w.bindFields()
	if len(fields) <= 1 {
		return nil
	}
	return fields[1:]
}

// visible 返回 widget 是否静态渲染；动态可见性由 visible 守卫动作表达。
func (w pageWidget) visible() bool {
	return true
}

// splitWidgetRef 拆分 <group>.<widget>.variants.<variant>[.<variant>...]。
func splitWidgetRef(ref string) (group, widget string, variants []string, ok bool) {
	ref = strings.TrimPrefix(ref, "_widgets.")
	parts := strings.Split(ref, ".")
	if len(parts) < 4 || parts[2] != "variants" {
		return "", "", nil, false
	}
	for _, variant := range parts[3:] {
		if variant == "" {
			return "", "", nil, false
		}
		variants = append(variants, variant)
	}
	return parts[0], parts[1], variants, true
}

func pageComponentSource(file pageFile, enums map[string][]pageEnumOption, axes map[string]map[string]string, presentation string, operations map[string]pageOperationBinding, maxDepth ...int) ([]byte, error) {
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
			return fmt.Errorf("page %s: widget nesting exceeds %d levels", file.Info.Name, limit)
		}
		if widget.ID == "" {
			return fmt.Errorf("page %s: %s has a widget without id", file.Info.Name, where)
		}
		if _, exists := widgets[widget.ID]; exists {
			return fmt.Errorf("page %s: duplicate widget id %s", file.Info.Name, widget.ID)
		}
		group, name, names, ok := splitWidgetRef(widget.Widget)
		if !ok {
			return fmt.Errorf("page %s: widget %s has invalid full reference %q", file.Info.Name, widget.ID, widget.Widget)
		}
		widget.Group = group
		widget.Widget = name
		widget.Variants = map[string]string{}
		for _, variant := range names {
			axis := axes[name][variant]
			if axis == "" {
				axis = "style"
			}
			widget.Variants[axis] = variant
		}
		primary := "style"
		for variant, axis := range axes[name] {
			if variant == "default" {
				primary = axis
			}
		}
		widget.Variant = widget.Variants[primary]
		if widget.Variant == "" {
			widget.Variant = "default"
		}
		if _, ok := widget.Variants[primary]; !ok {
			widget.Variants[primary] = "default"
		}
		delete(widget.Variants, primary)
		widget.Page = file.Info.Name
		widgets[widget.ID] = widget
		ordered = append(ordered, widget)
		for _, child := range widget.Childrens {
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
		return nil, fmt.Errorf("page %s has no widgets", file.Info.Name)
	}
	if len(file.UI.Body) == 0 {
		return nil, fmt.Errorf("page %s: ui.body must be non-empty", file.Info.Name)
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_pages; DO NOT EDIT.\n\n")
	b.WriteString("import { Avatar, Badge, Breadcrumb, Button, ButtonWidget, Chart, CommandPalette, DatePicker, DropdownMenu, DrawerWidget, FlexWidget, Progress, Spinner, Switch, TableWidget, Tabs, Toast } from '@webseed/ui-kit'\n")
	b.WriteString("import type { CommandItem, SelectOption, TableColumn, TableRow, TabItem } from '@webseed/ui-kit'\n")
	b.WriteString("import { defineComponent, h, onMounted, onUnmounted, ref, type PropType } from 'vue'\n\n")

	// 字段与动作元数据。
	b.WriteString("const fieldSpecs: Record<string, { label: string; render: string; widget: string; required: boolean; minLength: number; maxLength: number; autocomplete: string; options: SelectOption[] }> = {\n")
	fieldSpecs := map[string]pagePropField{}
	for _, widget := range ordered {
		for _, prop := range widget.Props {
			for _, field := range prop.Fields {
				if field.Name == "" {
					continue
				}
				if _, exists := fieldSpecs[field.Name]; !exists {
					fieldSpecs[field.Name] = field
				}
			}
		}
	}
	fieldNames := make([]string, 0, len(fieldSpecs))
	for name := range fieldSpecs {
		fieldNames = append(fieldNames, name)
	}
	sort.Strings(fieldNames)
	for _, name := range fieldNames {
		field := fieldSpecs[name]
		options, err := resolveEnumOptions(enums, field.Enum)
		if err != nil {
			return nil, fmt.Errorf("page %s field %s: %w", file.Info.Name, name, err)
		}
		encodedOptions, _ := json.Marshal(options)
		label := field.Label
		if label == "" {
			label = name
		}
		render := field.Render
		if render == "" {
			render = "text"
		}
		widget := field.Widget
		if widget == "" {
			widget = "string"
		}
		fmt.Fprintf(&b, "  %s: { label: %s, render: %s, widget: %s, required: %t, minLength: %d, maxLength: %d, autocomplete: %s, options: %s },\n", jsString(name), jsString(label), jsString(render), jsString(widget), !field.Nullable, field.MinLength, field.MaxLength, jsString(field.Autocomplete), encodedOptions)
	}
	b.WriteString("}\n\n")
	b.WriteString("const filterSpecs: { name: string; label: string; options: SelectOption[] }[] = [\n")
	seenFilters := map[string]bool{}
	for _, widget := range ordered {
		if widget.Widget != "filters" {
			continue
		}
		for _, prop := range widget.Props {
			for _, field := range prop.Fields {
				if field.Name == "" || seenFilters[field.Name] {
					continue
				}
				seenFilters[field.Name] = true
				options, err := resolveEnumOptions(enums, field.Enum)
				if err != nil {
					return nil, fmt.Errorf("page %s filter %s: %w", file.Info.Name, field.Name, err)
				}
				encodedOptions, _ := json.Marshal(options)
				fmt.Fprintf(&b, "  { name: %s, label: %s, options: %s },\n", jsString(field.Name), jsString(field.Label), encodedOptions)
			}
		}
	}
	b.WriteString("]\n\n")
	b.WriteString("const copyTexts: Record<string, string> = {\n")
	fmt.Fprintf(&b, "  %s: %s,\n", jsString("name"), jsString(file.Info.Name))
	fmt.Fprintf(&b, "  %s: %s,\n", jsString("summary"), jsString(file.Info.Summary))
	b.WriteString("}\n\n")
	ids := make([]string, 0, len(widgets))
	for id := range widgets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	b.WriteString("const widgetStateEffects: Record<string, Record<string, { initial: string; onChanged: Record<string, string[]>; effects: Record<string, { visible?: boolean; disabled?: boolean; copy?: { title?: string; description?: string } }> }>> = {\n")
	for _, id := range ids {
		if len(widgets[id].States) == 0 {
			continue
		}
		encoded, _ := json.Marshal(widgets[id].States)
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(id), encoded)
	}
	b.WriteString("}\n\n")
	b.WriteString("const widgetVisible: Record<string, boolean> = {\n")
	for _, id := range ids {
		if !widgets[id].visible() {
			fmt.Fprintf(&b, "  %s: false,\n", jsString(id))
		}
	}
	b.WriteString("}\n\n")
	visibility := map[string]string{}
	enable := map[string]string{}
	lifecycle := map[string]pageWidgetLifecycle{}
	for _, id := range ids {
		widget := widgets[id]
		if widget.Visible != "" {
			visibility[id] = widget.Visible
		}
		for _, trigger := range widget.Triggers {
			if trigger.Enable != "" {
				enable[id+"."+trigger.On] = trigger.Enable
			}
		}
		if widget.OnCreated != "" || widget.OnDestroyed != "" {
			lifecycle[id] = pageWidgetLifecycle{Created: widget.OnCreated, Destroyed: widget.OnDestroyed}
		}
	}
	encodedVisibility, _ := json.Marshal(visibility)
	encodedEnable, _ := json.Marshal(enable)
	encodedLifecycle, _ := json.Marshal(lifecycle)
	fmt.Fprintf(&b, "const widgetVisibility: Record<string, string> = %s\n", encodedVisibility)
	fmt.Fprintf(&b, "const widgetEnable: Record<string, string> = %s\n", encodedEnable)
	fmt.Fprintf(&b, "const widgetLifecycle: Record<string, { created?: string; destroyed?: string }> = %s\n\n", encodedLifecycle)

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
			fields := widget.bindFields()
			actions := widget.triggerActions("row_click")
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
	meta, err := pageMetaSource(file, presentation, operations)
	if err != nil {
		return nil, err
	}
	b.Write(meta)
	b.WriteString(fmt.Sprintf("\nconst PAGE_NAME = %s\n", jsString(file.Info.Name)))
	b.WriteString("\nexport default defineComponent({\n")
	fmt.Fprintf(&b, "  name: %s,\n", jsString(pascal(file.Info.Name)+"Page"))
	b.WriteString("  props: {\n")
	b.WriteString("    data: { type: Object as PropType<Record<string, unknown>>, default: () => ({}) },\n")
	b.WriteString("    state: { type: String, default: '' },\n")
	b.WriteString("    localState: { type: Object as PropType<Record<string, string>>, default: () => ({}) },\n")
	b.WriteString("    guards: { type: Object as PropType<Record<string, boolean>>, default: () => ({}) },\n")
	b.WriteString("  },\n")
	b.WriteString("  emits: ['action', 'field'],\n")
	b.WriteString("  setup(props, { emit }) {\n")
	b.WriteString("    const fieldValue = (name: string, source = '') => {\n")
	b.WriteString("      const scope = source && props.data[source] && typeof props.data[source] === 'object' ? props.data[source] as Record<string, unknown> : props.data\n")
	b.WriteString("      return scope[name] ?? '—'\n")
	b.WriteString("    }\n")
	b.WriteString("    const chartRows = (source: string) => Array.isArray(props.data[source]) ? (props.data[source] as Record<string, unknown>[]) : []\n")
	b.WriteString("    const fieldLabel = (name: string) => fieldSpecs[name]?.label || name\n")
	b.WriteString("    const copyText = (field: string) => copyTexts[field] ?? ''\n")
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

	b.WriteString("    const stateEffect = (id: string) => {\n")
	b.WriteString("      if (widgetVisible[id] === false) return null\n")
	b.WriteString("      for (const [group, state] of Object.entries(widgetStateEffects[id] ?? {})) {\n")
	b.WriteString("        const current = group === 'page' ? (props.state || 'idle') : (props.localState[`${id}.${group}`] ?? state.initial)\n")
	b.WriteString("        const effect = state.effects[current]\n")
	b.WriteString("        if (effect) return effect\n")
	b.WriteString("      }\n")
	b.WriteString("      return null\n")
	b.WriteString("    }\n")
	b.WriteString("    const stateCopy = (id: string, field: string, fallback: string) => {\n")
	b.WriteString("      const copy = stateEffect(id)?.copy as Record<string, string> | undefined\n")
	b.WriteString("      return copy?.[field] ?? copyTexts[fallback] ?? ''\n")
	b.WriteString("    }\n")
	b.WriteString("    const isVisible = (id: string) => {\n")
	b.WriteString("      const guard = widgetVisibility[id]\n")
	b.WriteString("      if (guard && props.guards[guard] === false) return false\n")
	b.WriteString("      return stateEffect(id)?.visible !== false\n")
	b.WriteString("    }\n")
	b.WriteString("    const isEnabled = (id: string, on: string) => {\n")
	b.WriteString("      const guard = widgetEnable[`${id}.${on}`]\n")
	b.WriteString("      return !guard || props.guards[guard] !== false\n")
	b.WriteString("    }\n")
	b.WriteString("    const stateMessage = (variant: string) => {\n")
	b.WriteString("      if (variant === 'forbidden') return '无权限执行该操作'\n")
	b.WriteString("      if (variant === 'error') return '操作失败，请重试'\n")
	b.WriteString("      return '提示'\n")
	b.WriteString("    }\n")
	b.WriteString("    const alertClass = (variant: string) => variant === 'default' ? 'ui-alert' : `ui-alert ui-alert--${variant}`\n")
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

	for _, id := range ids {
		widget := widgets[id]
		source, err := renderWidgetFunction(widget)
		if err != nil {
			return nil, err
		}
		b.WriteString(source)
	}

	sections, err := slotSections(file.UI.slots(), "      ", "        ", file.Info.Name)
	if err != nil {
		return nil, fmt.Errorf("page %s: %w", file.Info.Name, err)
	}
	tag := "main"
	class := "ui-page"
	if presentation != "route" {
		tag = "div"
		class = "ui-" + presentation
	}
	rootProps := fmt.Sprintf("class: %s, 'data-page': %s, 'data-presentation': %s, 'data-testid': %s", jsString(class), jsString(file.Info.Name), jsString(presentation), jsString("page."+file.Info.Name))
	fmt.Fprintf(&b, "    return () => h(%s, { %s }, [\n", jsString(tag), rootProps)
	b.WriteString(sections)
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
		fields := widget.bindFields()
		b.WriteString("h('div', { class: 'ui-detail ui-detail--default' }, [")
		source := widget.source()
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
		label := widget.labelForAction(action)
		content := fmt.Sprintf("() => %s", jsString(label))
		ariaArg := ""
		if shape == "icon" {
			content = fmt.Sprintf("() => %s", jsString(label))
			ariaArg = fmt.Sprintf(", 'aria-label': %s", jsString(label))
		}
		testArg := ""
		if widget.Page != "" {
			testArg = fmt.Sprintf(", 'data-testid': %s", jsString("page."+widget.Page+".action."+action))
		}
		fmt.Fprintf(&b, "h(ButtonWidget, { intent: %s, shape: %s, width: %s%s%s%s, disabled: !isEnabled(%s, 'click'), onClick: () => %s }, %s)", jsString(defaultString(widget.Variant, "default")), jsString(shape), jsString(width), sizeArg, ariaArg, testArg, jsString(id), actionEmit(widget, action), content)
	case "skeleton":
		fmt.Fprintf(&b, "h('div', { class: %s })", jsString(skeletonClass(widget.Variant)))
	case "alert":
		fmt.Fprintf(&b, "h('div', { class: alertClass(%s) }, stateMessage(%s))", jsString(widget.Variant), jsString(widget.Variant))
	case "text":
		field := widget.field()
		if field == "" {
			field = "summary"
		}
		fmt.Fprintf(&b, "h('p', { class: %s }, stateCopy(%s, 'title', %s))", jsString(textClass(widget.Variant)), jsString(widget.ID), jsString(field))
	case "tabs":
		fmt.Fprintf(&b, "h('div', null, [h(Tabs, { modelValue: tab_%s.value, 'onUpdate:modelValue': (value: string) => { tab_%s.value = value }, tabs: tabs_%s, variant: %s }), h('p', { class: 'ui-text-body-sm' }, `当前视图：${tab_%s.value}`)])", id, id, id, jsString(defaultString(widget.Variant, "default")), id)
	case "command_palette":
		fmt.Fprintf(&b, "h('div', null, [h(Button, { intent: 'secondary', onClick: () => { open_%s.value = true } }, () => '命令面板'), h(CommandPalette, { open: open_%s.value, 'onUpdate:open': (value: boolean) => { open_%s.value = value }, items: commands_%s, onSelect: (value: string) => emit('action', value) })])", id, id, id, id)
	case "date_picker":
		fmt.Fprintf(&b, "h(DatePicker, { modelValue: date_%s.value, 'onUpdate:modelValue': (value: string) => { date_%s.value = value }, label: '日期', min: %s, max: %s })", id, id, jsString(""), jsString(""))
	case "switch":
		fmt.Fprintf(&b, "h(Switch, { modelValue: enabled_%s.value, 'onUpdate:modelValue': (value: boolean) => { enabled_%s.value = value }, label: %s })", id, id, jsString("通知"))
	case "progress":
		fmt.Fprintf(&b, "h(Progress, { value: 0, variant: %s })", jsString(defaultString(widget.Variant, "default")))
	case "spinner":
		b.WriteString("h(Spinner)")
	case "flex":
		args, err := flexArgs(widget)
		if err != nil {
			return "", err
		}
		children := ""
		if len(widget.Childrens) > 0 {
			var calls []string
			for _, child := range widget.Childrens {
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
		fields := widget.bindFields()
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
		children = append(children, fmt.Sprintf("h('button', { class: 'ui-button ui-button--primary ui-button--md', type: 'submit', disabled: !isEnabled(%s, 'submit')%s }, () => '提交')", jsString(id), testArg))
		fmt.Fprintf(&b, "h('form', { class: %s, onSubmit: (event: Event) => { event.preventDefault(); %s } }, [%s])", jsString(formClass(widget.Variant)), actionEmit(widget, action), strings.Join(children, ", "))
	case "field":
		field := widget.field()
		source := widget.source()
		if source == "" {
			fmt.Fprintf(&b, "h('div', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), h('div', { class: `ui-render-${fieldRender(%s)}` }, String(fieldValue(%s)))])", jsString(field), jsString(field), jsString(field))
		} else {
			fmt.Fprintf(&b, "h('div', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), h('div', { class: `ui-render-${fieldRender(%s)}` }, String(fieldValue(%s, %s)))])", jsString(field), jsString(field), jsString(field), jsString(source))
		}
	case "filters":
		b.WriteString("h('div', { class: 'ui-filters' }, filterSpecs.map((filter) => h('label', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, filter.label || filter.name), h('select', { class: 'ui-select' }, filter.options.map((option) => h('option', { value: option.value }, option.label)))])))")
	case "avatar":
		fmt.Fprintf(&b, "h(Avatar, { src: %s, alt: %s, fallback: %s, size: %s })", jsString(""), jsString(widget.ID), jsString(""), jsString(avatarSize(widget.Variant)))
	case "badge":
		fmt.Fprintf(&b, "h(Badge, { variant: %s }, () => %s)", jsString(defaultString(widget.Variant, "default")), jsString(widget.field()))
	case "breadcrumb":
		fmt.Fprintf(&b, "h(Breadcrumb, { items: %s })", jsonLiteral(nil))
	case "chart":
		source := widget.source()
		x := widget.chartX()
		series := widget.chartSeries()
		labels := fmt.Sprintf("chartRows(%s).map((row) => String(row[%s] ?? ''))", jsString(source), jsString(x))
		var values []string
		for _, name := range series {
			values = append(values, fmt.Sprintf("{ label: %s, values: chartRows(%s).map((row) => Number(row[%s] ?? 0)) }", jsString(name), jsString(source), jsString(name)))
		}
		fmt.Fprintf(&b, "h(Chart, { type: %s, labels: %s, series: [%s] })", jsString(chartKind(widget.Variant)), labels, strings.Join(values, ", "))
	case "dropdown_menu":
		fmt.Fprintf(&b, "h(DropdownMenu, { items: %s, label: %s, onSelect: (value: string) => emit('action', value) })", jsonLiteral(nil), jsString(widget.ID))
	case "empty_state":
		fmt.Fprintf(&b, "h('div', { class: %s }, [h('p', { class: 'ui-text-heading-3' }, %s), h('p', { class: 'ui-text-body-sm' }, %s)])", jsString(emptyStateClass(widget.Variant)), jsString(widget.ID), jsString(""))
	case "menu":
		selected := ""
		fmt.Fprintf(&b, "h('nav', { class: %s }, %s.map((item: { label: string; value: string }) => h('a', { class: item.value === %s ? 'ui-menu-item ui-menu-item--selected' : 'ui-menu-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(menuClass(widget.Variant)), jsonLiteral(nil), jsString(selected))
	case "anchor":
		fmt.Fprintf(&b, "h('nav', { class: %s }, %s.map((item: { label: string }) => h('a', { class: 'ui-anchor-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(anchorClass(widget.Variant)), jsonLiteral(nil))
	case "pagination":
		source := widget.source()
		count := "0"
		if source != "" {
			count = fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as unknown[]).length : 0)", jsString(source), jsString(source))
		}
		fmt.Fprintf(&b, "h('nav', { class: 'ui-pagination ui-pagination--default' }, [h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '上一页'), h('span', { class: 'ui-pagination-item', 'data-part': 'item' }, String(%s)), h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '下一页')])", count)
	case "steps":
		current := ""
		fmt.Fprintf(&b, "h('ol', { class: %s }, %s.map((item: { label: string; value: string }) => h('li', { class: item.value === %s ? 'ui-steps-item ui-steps-item--current' : 'ui-steps-item', 'data-part': 'item' }, item.label)))", jsString(stepsClass(widget.Variant)), jsonLiteral(nil), jsString(current))
	case "timeline":
		source := widget.source()
		fields := widget.bindFields()
		labelField := ""
		if len(fields) > 0 {
			labelField = fields[0]
		}
		fmt.Fprintf(&b, "h('ol', { class: %s }, chartRows(%s).map((row) => h('li', { class: 'ui-timeline-item' }, String(row[%s] ?? ''))))", jsString(timelineClass(widget.Variant)), jsString(source), jsString(labelField))
	case "accordion":
		fmt.Fprintf(&b, "h('div', { class: %s }, %s.map((item: { label: string; value: string }) => h('details', { class: 'ui-accordion-item' }, [h('summary', null, item.label), h('p', null, item.value)])))", jsString(accordionClass(widget.Variant)), jsonLiteral(nil))
	case "carousel":
		fmt.Fprintf(&b, "h('div', { class: %s }, %s.map((item: { label: string }) => h('div', { class: 'ui-carousel-item' }, item.label)))", jsString(carouselClass(widget.Variant)), jsonLiteral(nil))
	case "back_top":
		fmt.Fprintf(&b, "h('button', { class: %s, type: 'button', onClick: () => window.scrollTo({ top: 0, behavior: 'smooth' }) }, '↑')", jsString(backTopClass(widget.Variant)))
	case "toggle":
		action := widget.triggerAction("click")
		fmt.Fprintf(&b, "h('button', { class: %s, type: 'button', 'aria-pressed': 'false', onClick: () => %s }, %s)", jsString(toggleClass(widget.Variant)), actionEmit(widget, action), jsString(widget.labelForAction(action)))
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
	return strings.Join(args, ", ")
}

func tableRowsExpr(widget pageWidget) string {
	source := widget.source()
	if source == "" {
		return "[]"
	}
	return fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as TableRow[]) : ((props.data[%s] as { items?: TableRow[] } | undefined)?.items ?? []))", jsString(source), jsString(source), jsString(source))
}

func tableSlots(widget pageWidget) string {
	actions := widget.triggerActions("row_click")
	if len(actions) == 0 {
		return ""
	}
	var calls []string
	for _, action := range actions {
		testArg := ""
		if widget.Page != "" {
			testArg = fmt.Sprintf(", 'data-testid': %s", jsString("page."+widget.Page+".action."+action))
		}
		calls = append(calls, fmt.Sprintf("h(ButtonWidget, { intent: 'link', size: 'sm'%s, disabled: !isEnabled(%s, 'row_click'), onClick: () => %s }, () => %s)", testArg, jsString(widget.ID), actionEmitRow(widget, action), jsString(widget.labelForAction(action))))
	}
	return fmt.Sprintf("{ 'cell-__actions': ({ row }: { row: TableRow }) => h('div', null, [%s]) }", strings.Join(calls, ", "))
}

func panelArgs(widget pageWidget) string {
	title := widget.ID
	if title == "" {
		title = widget.ID
	}
	description := ""
	trigger := ""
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
	for _, prop := range widget.Props {
		if len(prop.Values) > 0 {
			return prop.Values
		}
	}
	return nil
}

func commandsValue(widget pageWidget) []namedValue {
	return tabsValue(widget)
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
	Name    string       `json:"name"`
	Summary string       `json:"summary"`
	Returns []pageReturn `json:"returns,omitempty"`
	Steps   []pageStep   `json:"steps"`
}

type pageWidgetLifecycle struct {
	Created   string `json:"created,omitempty"`
	Destroyed string `json:"destroyed,omitempty"`
}

type pageOperationBinding struct {
	HTTP        string   `json:"http,omitempty"`
	Returns     []string `json:"returns,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

type pageMetaDoc struct {
	ID               string                                `json:"id"`
	Presentation     string                                `json:"presentation"`
	Init             []string                              `json:"init"`
	Returns          map[string][]pageReturn               `json:"returns,omitempty"`
	Sources          map[string]pageSource                 `json:"sources,omitempty"`
	Topics           []string                              `json:"topics,omitempty"`
	Receivers        map[string]pageReceiver               `json:"receivers,omitempty"`
	Operations       map[string]pageOperationBinding       `json:"operations,omitempty"`
	WidgetStates     map[string]map[string]pageWidgetState `json:"widgetStates,omitempty"`
	WidgetVisibility map[string]string                     `json:"widgetVisibility,omitempty"`
	WidgetEnable     map[string]string                     `json:"widgetEnable,omitempty"`
	WidgetLifecycle  map[string]pageWidgetLifecycle        `json:"widgetLifecycle,omitempty"`
	Actions          []pageMetaAction                      `json:"actions"`
}

func collectPageWidgets(slots map[string][]pageWidget) map[string]pageWidget {
	out := map[string]pageWidget{}
	var walk func([]pageWidget)
	walk = func(items []pageWidget) {
		for _, item := range items {
			out[item.ID] = item
			walk(item.Childrens)
		}
	}
	for _, items := range slots {
		walk(items)
	}
	return out
}

func emptyStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	return in
}

func emptyLifecycleMap(in map[string]pageWidgetLifecycle) map[string]pageWidgetLifecycle {
	if len(in) == 0 {
		return nil
	}
	return in
}

func pageMetaSource(file pageFile, presentation string, operations map[string]pageOperationBinding) ([]byte, error) {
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
		actions = append(actions, pageMetaAction{Name: name, Summary: action.Summary, Returns: action.Returns, Steps: steps})
	}
	sources := file.Sources
	if len(sources) == 0 {
		sources = nil
	}
	init := make([]string, 0, len(file.Info.Init))
	for _, ref := range file.Info.Init {
		init = append(init, actionNameFromRef(ref))
	}
	widgetStates := map[string]map[string]pageWidgetState{}
	widgetVisibility := map[string]string{}
	widgetEnable := map[string]string{}
	widgetLifecycle := map[string]pageWidgetLifecycle{}
	for id, widget := range collectPageWidgets(file.UI.slots()) {
		if len(widget.States) > 0 {
			widgetStates[id] = widget.States
		}
		if widget.Visible != "" {
			widgetVisibility[id] = widget.Visible
		}
		for _, trigger := range widget.Triggers {
			if trigger.Enable != "" {
				widgetEnable[id+"."+trigger.On] = trigger.Enable
			}
		}
		if widget.OnCreated != "" || widget.OnDestroyed != "" {
			widgetLifecycle[id] = pageWidgetLifecycle{Created: widget.OnCreated, Destroyed: widget.OnDestroyed}
		}
	}
	usedOperations := map[string]pageOperationBinding{}
	for operation := range pageOperationRefs(file) {
		if binding, ok := operations[operation]; ok {
			usedOperations[operation] = binding
		}
	}
	if len(usedOperations) == 0 {
		usedOperations = nil
	}
	encoded, err := json.MarshalIndent(pageMetaDoc{
		ID:               file.ID,
		Presentation:     presentation,
		Init:             init,
		Returns:          file.Info.Returns,
		Sources:          sources,
		Topics:           file.Info.Topics,
		Receivers:        file.Receivers,
		Operations:       usedOperations,
		WidgetStates:     widgetStates,
		WidgetVisibility: emptyStringMap(widgetVisibility),
		WidgetEnable:     emptyStringMap(widgetEnable),
		WidgetLifecycle:  emptyLifecycleMap(widgetLifecycle),
		Actions:          actions,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return []byte("export const pageMeta = " + string(encoded) + " as const\n\n"), nil
}

// actionNameFromRef 返回 feature.pages.<page>.actions.<name> 的动作名。
func actionNameFromRef(ref string) string {
	const marker = ".actions."
	if idx := strings.LastIndex(ref, marker); idx >= 0 {
		return ref[idx+len(marker):]
	}
	return ref
}

// pageOperationRefs 返回页面引用的 flow operation 集合。
func pageOperationRefs(file pageFile) map[string]bool {
	out := map[string]bool{}
	for _, action := range file.Action {
		for _, step := range action.Steps {
			if step.Kind == "operations" && step.Operation != "" {
				out[step.Operation] = true
			}
		}
	}
	return out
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

export type PageStepViews = {
  kind: 'navigate' | 'open_page' | 'close_page' | 'refresh' | 'set_state'
  target?: string
  state?: string
}

export type PageError = {
  error: string
  show: string
  field?: string
}

export type PageStep = {
  id: string
  kind: 'operations' | 'broadcasts' | 'views' | 'when'
  summary: string
  operation?: string
  broadcast?: string
  views?: PageStepViews
  input?: readonly PageStepInput[]
  output?: readonly PageStepOutput[]
  errors?: readonly PageError[]
  when?: readonly PageStepWhen[]
  goto: string
}

export type PageAction = {
  name: string
  summary: string
  returns?: readonly PageReturn[]
  steps: readonly PageStep[]
}

export type PageWidgetLifecycle = {
  created?: string
  destroyed?: string
}

export type PageSourceAction = {
  action: string
  from: 'params' | 'returns'
  field?: string
}

export type PageSource = {
  actions: readonly PageSourceAction[]
  widgets: readonly string[]
}

export type PageReceiver = {
  emittedBy: readonly string[]
  actions: readonly string[]
}

export type PageOperationBinding = {
  http?: string
  returns?: readonly string[]
  permissions?: readonly string[]
}

export type PageCopy = {
  title: string
  description: string
}

export type PageWidgetStateEffect = {
  visible?: boolean
  disabled?: boolean
  copy?: PageCopy
}

export type PageWidgetState = {
  initial: string
  onChanged: Readonly<Record<string, readonly string[]>>
  effects?: Readonly<Record<string, PageWidgetStateEffect>>
}

export type PageReturn = {
  id: string
  type: string
  required: boolean
}

export type PageMeta = {
  id: string
  presentation: string
  init: readonly string[]
  returns?: Readonly<Record<string, readonly PageReturn[]>>
  sources?: Readonly<Record<string, PageSource>>
  topics?: readonly string[]
  receivers?: Readonly<Record<string, PageReceiver>>
  operations?: Readonly<Record<string, PageOperationBinding>>
  widgetStates?: Readonly<Record<string, Readonly<Record<string, PageWidgetState>>>>
  widgetVisibility?: Readonly<Record<string, string>>
  widgetEnable?: Readonly<Record<string, string>>
  widgetLifecycle?: Readonly<Record<string, PageWidgetLifecycle>>
  actions: readonly PageAction[]
}
`),
	}
}

// loadFlowOperationBindings 读取 flow operation → 页面运行时调用信息。
func loadHTTPPermissions(root string) (map[string][]string, error) {
	accessRaw, err := os.ReadFile(filepath.Join(root, "contracts/platform/security/access.yaml"))
	if err != nil {
		return nil, err
	}
	var access struct {
		Bindings []struct {
			Target      string   `yaml:"target"`
			Permissions []string `yaml:"permissions"`
		} `yaml:"bindings"`
	}
	if err := yaml.Unmarshal(accessRaw, &access); err != nil {
		return nil, err
	}
	servicePermissions := map[string][]string{}
	for _, binding := range access.Bindings {
		servicePermissions[binding.Target] = binding.Permissions
	}
	entries, err := os.ReadDir(filepath.Join(root, "contracts/capabilities/protocols/http"))
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, "contracts/capabilities/protocols/http", entry.Name()))
		if err != nil {
			return nil, err
		}
		var doc struct {
			ID    string `yaml:"id"`
			Paths map[string]map[string]struct {
				Service string `yaml:"service"`
			} `yaml:"paths"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
		for path, methods := range doc.Paths {
			for method, op := range methods {
				if op.Service == "" {
					continue
				}
				out[contractid.HTTPOperationID(doc.ID, path, method)] = servicePermissions[op.Service]
			}
		}
	}
	return out, nil
}

func loadFlowOperationBindings(root string) (map[string]pageOperationBinding, error) {
	entries, err := os.ReadDir(filepath.Join(root, "contracts/features/flows"))
	if err != nil {
		return nil, err
	}
	permissions, err := loadHTTPPermissions(root)
	if err != nil {
		return nil, err
	}
	out := map[string]pageOperationBinding{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, "contracts/features/flows", entry.Name()))
		if err != nil {
			return nil, err
		}
		var doc struct {
			ID         string `yaml:"id"`
			Operations []struct {
				ID      string `yaml:"id"`
				Returns []struct {
					ID string `yaml:"id"`
				} `yaml:"returns"`
				Steps []struct {
					Protocols string `yaml:"protocols"`
				} `yaml:"steps"`
			} `yaml:"operations"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		for _, operation := range doc.Operations {
			if doc.ID == "" || operation.ID == "" {
				continue
			}
			binding := pageOperationBinding{}
			protocols := map[string]bool{}
			for _, step := range operation.Steps {
				if step.Protocols != "" {
					protocols[step.Protocols] = true
				}
			}
			if len(protocols) == 1 {
				for protocol := range protocols {
					binding.HTTP = protocol
					binding.Permissions = permissions[protocol]
				}
			}
			for _, ret := range operation.Returns {
				if ret.ID != "" && ret.ID != "err" {
					binding.Returns = append(binding.Returns, ret.ID)
				}
			}
			out[doc.ID+".operations."+operation.ID] = binding
		}
	}
	return out, nil
}
