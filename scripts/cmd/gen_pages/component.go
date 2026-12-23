package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

// loadPageDisplay 读取项目默认 locale/timezone；缺省与 project.yaml 的当前值一致。
func loadPageDisplay(root string) pageDisplay {
	out := pageDisplay{Locale: "zh-CN", TimeZone: "UTC"}
	b, err := os.ReadFile(filepath.Join(root, "contracts/project.yaml"))
	if err != nil {
		return out
	}
	var doc struct {
		Defaults struct {
			Locale   string `yaml:"locale"`
			TimeZone string `yaml:"timezone"`
		} `yaml:"defaults"`
	}
	if yaml.Unmarshal(b, &doc) != nil {
		return out
	}
	if doc.Defaults.Locale != "" {
		out.Locale = doc.Defaults.Locale
	}
	if doc.Defaults.TimeZone != "" {
		out.TimeZone = doc.Defaults.TimeZone
	}
	return out
}

// pageFieldRender 把字段类型映射到字段展示方式；只有确定的类型才升级。
func pageFieldRender(typ string) string {
	switch {
	case strings.HasPrefix(typ, "data.enums."):
		return "badge"
	case typ == "_types.basics.boolean":
		return "boolean"
	case strings.HasPrefix(typ, "_types.basics.timestamp."), typ == "_types.basics.date":
		return "date"
	}
	return "text"
}

// renderPriority 让同名筛选字段与展示字段合并时保留更强的展示方式。
func renderPriority(render string) int {
	switch render {
	case "badge":
		return 3
	case "date":
		return 2
	case "boolean":
		return 1
	default:
		return 0
	}
}

// pageFieldEnum 返回 enum 字段的契约 ID；非 enum 返回空。
func pageFieldEnum(typ string) string {
	if strings.HasPrefix(typ, "data.enums.") {
		return typ
	}
	return ""
}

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
	display := loadPageDisplay(root)
	maxDepth, err := loadPageMaxDepth(root)
	if err != nil {
		return nil, err
	}
	axes, err := loadWidgetVariantAxes(root)
	if err != nil {
		return nil, err
	}
	fieldControls, err := loadFieldControlWidgets(root)
	if err != nil {
		return nil, err
	}
	routes, notFound, err := loadPageRoutes(root)
	if err != nil {
		return nil, err
	}
	operations, err := loadFlowOperationBindings(root)
	if err != nil {
		return nil, err
	}
	topicMeta, err := loadPageTopicMeta(root)
	if err != nil {
		return nil, err
	}
	routeCodes, err := loadPageRouteCodes(root)
	if err != nil {
		return nil, err
	}
	type containerSource struct{ family, dir string }
	var containers []containerSource
	for _, family := range []string{"pages", "iframes", "popups"} {
		dir := filepath.Join(root, "contracts/features", family)
		if schema, _, err := contractspec.LoadSchemaByType(root, "feature."+family); err == nil {
			dir = filepath.Join(root, schema.Targets.Dir)
		}
		containers = append(containers, containerSource{family, dir})
	}
	var pages []pageFile
	for _, container := range containers {
		entries, err := os.ReadDir(container.dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(container.dir, entry.Name()))
			if err != nil {
				return nil, err
			}
			var file pageFile
			if err := yaml.Unmarshal(raw, &file); err != nil {
				return nil, fmt.Errorf("%s: %w", entry.Name(), err)
			}
			file.ContainerFamily = container.family
			file.Display = display
			file.hydrateBindings()
			pages = append(pages, file)
		}
	}
	for i := range pages {
		pages[i].TopicMeta = topicMeta[pages[i].ID]
		pages[i].RouteCodes = routeCodes
	}
	var out []pageComponentFile
	for _, file := range pages {
		route := routes[file.ID]
		isRoute := (file.ContainerFamily == "pages" && route.ID != "") || file.ID == notFound
		body, err := pageComponentSource(file, enums, axes, fieldControls, isRoute, operations, maxDepth)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Info.Name, err)
		}
		out = append(out, pageComponentFile{
			Path:      filepath.Join("apps/web/admin/src/generated", file.Info.Name+".generated.ts"),
			PageID:    file.ID,
			RouteID:   route.ID,
			RoutePath: route.Path,
			Body:      body,
		})
	}
	return out, nil
}

func loadPageTopicMeta(root string) (map[string][]pageTopic, error) {
	path := filepath.Join(root, "contracts/features/topics.yaml")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string][]pageTopic{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Broadcasts []struct {
			ID          string   `yaml:"id"`
			Subscribers []string `yaml:"subscribers"`
		} `yaml:"broadcasts"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := map[string][]pageTopic{}
	for _, topic := range doc.Broadcasts {
		fullID := "feature.topics.broadcasts." + topic.ID
		for _, sub := range topic.Subscribers {
			idx := strings.Index(sub, ".actions.")
			if idx <= 0 {
				continue
			}
			containerID := sub[:idx]
			out[containerID] = append(out[containerID], pageTopic{ID: fullID, Consumer: sub})
		}
	}
	for id := range out {
		sort.Slice(out[id], func(i, j int) bool {
			if out[id][i].ID != out[id][j].ID {
				return out[id][i].ID < out[id][j].ID
			}
			return out[id][i].Consumer < out[id][j].Consumer
		})
	}
	return out, nil
}

func loadPageMaxDepth(_ string) (int, error) {
	return pages.MaxWidgetDepth, nil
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

// loadFieldControlWidgets 读取 _widgets.input.*.applies_to → widget 名映射。
func loadFieldControlWidgets(root string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]string{}
	input, _ := doc["input"].(map[string]any)
	for name, rawWidget := range input {
		if strings.HasPrefix(name, "$") {
			continue
		}
		widget, ok := rawWidget.(map[string]any)
		if !ok {
			continue
		}
		applies, _ := widget["applies_to"].([]any)
		for _, rawKind := range applies {
			if kind, ok := rawKind.(string); ok && kind != "" {
				out[kind] = name
			}
		}
	}
	return out, nil
}

// fieldControlWidget 根据字段类型/语义选 _widgets.input.* 的 applies_to 控件。
func fieldControlWidget(field pagePropField, controls map[string]string) string {
	kind := "text"
	switch {
	case field.Secret:
		kind = "password"
	case field.Enum != "":
		kind = "select"
	case field.Autocomplete == "email":
		kind = "email"
	case field.Autocomplete == "tel":
		kind = "tel"
	case field.Autocomplete == "url":
		kind = "url"
	case field.Autocomplete == "one-time-code":
		kind = "otp"
	case field.Type == "_types.basics.boolean":
		kind = "switch"
	case strings.Contains(field.ID, "email"):
		kind = "email"
	case strings.Contains(field.ID, "phone"), strings.Contains(field.ID, "mobile"):
		kind = "tel"
	case strings.Contains(field.ID, "url"), strings.Contains(field.ID, "link"):
		kind = "url"
	case strings.Contains(field.ID, "password"):
		kind = "password"
	case strings.HasPrefix(field.Type, "data.enums."):
		kind = "select"
	case strings.HasPrefix(field.Type, "_types.basics.timestamp."), field.Type == "_types.basics.date":
		kind = "date"
	case strings.HasPrefix(field.Type, "_types.basics.integer."), strings.HasPrefix(field.Type, "_types.basics.float."), strings.HasPrefix(field.Type, "_types.basics.decimal."):
		kind = "number"
	}
	if _, ok := controls[kind]; ok {
		return kind
	}
	return "text"
}

func (w pageWidget) triggerAction(event string) string {
	for _, trigger := range w.Triggers {
		if trigger.Event == event {
			return trigger.Action
		}
	}
	return ""
}

func (w pageWidget) triggerActions(event string) []string {
	var out []string
	for _, trigger := range w.Triggers {
		if trigger.Event == event {
			out = append(out, trigger.Action)
		}
	}
	return out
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

// actionEmit 生成 emit('action', name) 表达式；widget.enable 守卫作为第五参传给 PageShell。
func actionEmit(w pageWidget, action string) string {
	if w.Enable != "" {
		return fmt.Sprintf("emit('action', %s, undefined, undefined, %s)", jsString(action), jsString(w.Enable))
	}
	return fmt.Sprintf("emit('action', %s)", jsString(action))
}

// actionEmitRow 生成 table 行级 emit，第三参固定传当前行，供 row.* 参数解析。
func actionEmitRow(w pageWidget, action string) string {
	if w.Enable != "" {
		return fmt.Sprintf("emit('action', %s, undefined, row, %s)", jsString(action), jsString(w.Enable))
	}
	return fmt.Sprintf("emit('action', %s, undefined, row)", jsString(action))
}

// bindFields 返回 props fields 的字段名，按声明顺序。
func (w pageWidget) bindFields() []string {
	var out []string
	for _, prop := range w.Props {
		for _, field := range prop.Fields {
			if field.ID != "" {
				out = append(out, field.ID)
			}
		}
	}
	return out
}

// editFields 返回 form 可编辑字段；edit=false 的字段只用于展示。
func (w pageWidget) editFields() []string {
	var out []string
	for _, prop := range w.Props {
		for _, field := range prop.Fields {
			if field.ID != "" && field.Edit {
				out = append(out, field.ID)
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

func pageComponentSource(file pageFile, enums map[string][]pageEnumOption, axes map[string]map[string]string, fieldControls map[string]string, isRoute bool, operations map[string]pageOperationBinding, maxDepth ...int) ([]byte, error) {
	slug := pageSlug(file)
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
		widget.Page = slug
		widgets[widget.ID] = widget
		ordered = append(ordered, widget)
		for _, child := range widget.Children {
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
	display := file.Display
	if display.Locale == "" {
		display.Locale = "zh-CN"
	}
	if display.TimeZone == "" {
		display.TimeZone = "UTC"
	}
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_pages; DO NOT EDIT.\n\n")
	b.WriteString("import { widgetRenderers, widgetTags } from '@webseed/ui-kit'\n")
	b.WriteString("import type { CommandItem, SelectOption, TableColumn, TableRow, TabItem } from '@webseed/ui-kit'\n")
	b.WriteString("import { defineComponent, h, onMounted, onUnmounted, ref, type PropType } from 'vue'\n\n")
	fmt.Fprintf(&b, "const pageLocale = %s\n", jsString(display.Locale))
	fmt.Fprintf(&b, "const pageTimeZone = %s\n\n", jsString(display.TimeZone))
	b.WriteString("const renderWidget = (widget: string, attrs?: Record<string, unknown> | null, children?: any) => {\n")
	b.WriteString("  const tag = widgetTags[widget]\n")
	b.WriteString("  const merged = tag && !(attrs && 'as' in attrs) ? { ...(attrs || {}), as: tag } : attrs\n")
	b.WriteString("  return h((widgetRenderers as Record<string, any>)[widget], merged, children)\n")
	b.WriteString("}\n\n")

	// 字段与动作元数据。
	b.WriteString("const fieldSpecs: Record<string, { label: string; render: string; enum: string; widget: string; control: string; required: boolean; autocomplete: string; edit: boolean; default: unknown }> = {\n")
	fieldSpecs := map[string]pagePropField{}
	for _, widget := range ordered {
		for _, prop := range widget.Props {
			for _, field := range prop.Fields {
				if field.ID == "" {
					continue
				}
				field.Render = pageFieldRender(field.Type)
				field.Enum = pageFieldEnum(field.Type)
				field.Control = fieldControlWidget(field, fieldControls)
				if existing, exists := fieldSpecs[field.ID]; exists {
					if renderPriority(field.Render) > renderPriority(existing.Render) {
						existing.Render = field.Render
						existing.Enum = field.Enum
						existing.Control = fieldControlWidget(existing, fieldControls)
						fieldSpecs[field.ID] = existing
					}
					continue
				}
				fieldSpecs[field.ID] = field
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
		label := field.Description
		if label == "" {
			label = name
		}
		widget := "string"
		if field.Secret {
			widget = "password"
		}
		defaultLiteral := "null"
		if field.Default != nil {
			if raw, err := json.Marshal(field.Default); err == nil {
				defaultLiteral = string(raw)
			}
		}
		fmt.Fprintf(&b, "  %s: { label: %s, render: %s, enum: %s, widget: %s, control: %s, required: %t, autocomplete: %s, edit: %t, default: %s },\n", jsString(name), jsString(label), jsString(field.Render), jsString(field.Enum), jsString(widget), jsString(field.Control), !field.Nullable, jsString(field.Autocomplete), field.Edit, defaultLiteral)
	}
	b.WriteString("}\n\n")
	fieldSourceKeys := map[string]string{}
	rowFieldSourceKeys := map[string]string{}
	for _, id := range fieldNames {
		field := fieldSpecs[id]
		raw := field.SourcePath
		if raw == "" || raw == field.ID {
			continue
		}
		fieldSourceKeys[field.ID] = raw
		if row := rowSourcePath(raw); row != "" && row != field.ID {
			rowFieldSourceKeys[field.ID] = row
		}
	}
	b.WriteString("const fieldSourceKeys: Record<string, string> = {\n")
	for _, id := range fieldNames {
		if raw, ok := fieldSourceKeys[id]; ok {
			fmt.Fprintf(&b, "  %s: %s,\n", jsString(id), jsString(raw))
		}
	}
	b.WriteString("}\n")
	b.WriteString("const rowFieldSourceKeys: Record<string, string> = {\n")
	for _, id := range fieldNames {
		if raw, ok := rowFieldSourceKeys[id]; ok {
			fmt.Fprintf(&b, "  %s: %s,\n", jsString(id), jsString(raw))
		}
	}
	b.WriteString("}\n")
	b.WriteString("const readSourcePath = (value: unknown, path: string): unknown => {\n")
	b.WriteString("  const segments = path.split('.')\n")
	b.WriteString("  const read = (current: unknown, index: number): unknown => {\n")
	b.WriteString("    if (index >= segments.length) return current\n")
	b.WriteString("    if (current === null || current === undefined || typeof current !== 'object' || Array.isArray(current)) return undefined\n")
	b.WriteString("    const match = /^([A-Za-z_][A-Za-z0-9_]*)((?:\\[\\])*)$/.exec(segments[index]!)\n")
	b.WriteString("    if (!match) return undefined\n")
	b.WriteString("    const next = (current as Record<string, unknown>)[match[1]!]\n")
	b.WriteString("    const step = (item: unknown, depth: number): unknown => {\n")
	b.WriteString("      if (depth === 0) return read(item, index + 1)\n")
	b.WriteString("      return Array.isArray(item) ? item.map((entry) => step(entry, depth - 1)) : undefined\n")
	b.WriteString("    }\n")
	b.WriteString("    return step(next, match[2]!.length / 2)\n")
	b.WriteString("  }\n")
	b.WriteString("  return read(value, 0)\n")
	b.WriteString("}\n")
	b.WriteString("const normalizeRow = (row: Record<string, unknown>) => {\n")
	b.WriteString("  const out: Record<string, unknown> = { ...row }\n")
	b.WriteString("  for (const [id, raw] of Object.entries(rowFieldSourceKeys)) {\n")
	b.WriteString("    if (id in out) continue\n")
	b.WriteString("    const value = readSourcePath(row, raw)\n")
	b.WriteString("    if (value !== undefined) out[id] = value\n")
	b.WriteString("  }\n")
	b.WriteString("  return out as TableRow\n")
	b.WriteString("}\n\n")
	usedEnums := map[string]bool{}
	for _, field := range fieldSpecs {
		if field.Enum != "" {
			usedEnums[field.Enum] = true
		}
	}
	enumIDs := make([]string, 0, len(usedEnums))
	for id := range usedEnums {
		enumIDs = append(enumIDs, id)
	}
	sort.Strings(enumIDs)
	b.WriteString("const enumLabels: Record<string, Record<string, string>> = {\n")
	for _, id := range enumIDs {
		fmt.Fprintf(&b, "  %s: {", jsString(id))
		for _, option := range enums[id] {
			fmt.Fprintf(&b, " %s: %s,", jsString(option.Value), jsString(option.Label))
		}
		b.WriteString(" },\n")
	}
	b.WriteString("}\n\n")
	b.WriteString("const fieldControlWidgets: Record<string, string> = {\n")
	controlKinds := make([]string, 0, len(fieldControls))
	for kind := range fieldControls {
		controlKinds = append(controlKinds, kind)
	}
	sort.Strings(controlKinds)
	for _, kind := range controlKinds {
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(kind), jsString(fieldControls[kind]))
	}
	b.WriteString("}\n\n")
	b.WriteString("const enumOptions = (name: string) => Object.entries(enumLabels[fieldSpecs[name]?.enum || ''] || {}).map(([value, label]) => ({ value, label }))\n\n")
	b.WriteString("const filterSpecs: { name: string; label: string; options: SelectOption[] }[] = [\n")
	seenFilters := map[string]bool{}
	for _, widget := range ordered {
		if widget.Widget != "filters" {
			continue
		}
		for _, prop := range widget.Props {
			for _, field := range prop.Fields {
				if field.ID == "" || seenFilters[field.ID] {
					continue
				}
				seenFilters[field.ID] = true
				fmt.Fprintf(&b, "  { name: %s, label: %s, options: [] },\n", jsString(field.ID), jsString(field.Description))
			}
		}
	}
	b.WriteString("]\n\n")
	b.WriteString("const copyTexts: Record<string, string> = {\n")
	fmt.Fprintf(&b, "  %s: %s,\n", jsString("name"), jsString(slug))
	fmt.Fprintf(&b, "  %s: %s,\n", jsString("summary"), jsString(file.Summary))
	b.WriteString("}\n\n")
	ids := make([]string, 0, len(widgets))
	for id := range widgets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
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
		if widget.Enable != "" {
			enable[id] = widget.Enable
		}
		if widget.OnShowed != "" || widget.OnHided != "" || widget.OnRefreshed != "" {
			lifecycle[id] = pageWidgetLifecycle{Showed: widget.OnShowed, Hided: widget.OnHided, Refreshed: widget.OnRefreshed}
		}
	}
	encodedVisibility, _ := json.Marshal(visibility)
	encodedEnable, _ := json.Marshal(enable)
	encodedLifecycle, _ := json.Marshal(lifecycle)
	fmt.Fprintf(&b, "const widgetVisibility: Record<string, string> = %s\n", encodedVisibility)
	fmt.Fprintf(&b, "const widgetEnable: Record<string, string> = %s\n", encodedEnable)
	fmt.Fprintf(&b, "const widgetLifecycle: Record<string, { showed?: string; hided?: string; refreshed?: string }> = %s\n\n", encodedLifecycle)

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
	meta, err := pageMetaSource(file, operations)
	if err != nil {
		return nil, err
	}
	b.Write(meta)
	b.WriteString(fmt.Sprintf("\nconst PAGE_NAME = %s\n", jsString(slug)))
	b.WriteString("\nexport default defineComponent({\n")
	fmt.Fprintf(&b, "  name: %s,\n", jsString(file.Info.Name))
	b.WriteString("  props: {\n")
	b.WriteString("    data: { type: Object as PropType<Record<string, unknown>>, default: () => ({}) },\n")
	b.WriteString("    guards: { type: Object as PropType<Record<string, boolean>>, default: () => ({}) },\n")
	b.WriteString("  },\n")
	b.WriteString("  emits: ['action', 'field'],\n")
	b.WriteString("  setup(props, { emit }) {\n")
	b.WriteString("    const fieldValue = (name: string, source = '') => {\n")
	b.WriteString("      const scope = source && props.data[source] && typeof props.data[source] === 'object' ? props.data[source] as Record<string, unknown> : props.data\n")
	b.WriteString("      const raw = fieldSourceKeys[name]\n")
	b.WriteString("      return scope[name] ?? (raw ? readSourcePath(scope, raw) : undefined) ?? '—'\n")
	b.WriteString("    }\n")
	b.WriteString("    const chartRows = (source: string) => Array.isArray(props.data[source]) ? (props.data[source] as Record<string, unknown>[]).map(normalizeRow) : []\n")
	b.WriteString("    const fieldLabel = (name: string) => fieldSpecs[name]?.label || name\n")
	b.WriteString("    const copyText = (field: string) => copyTexts[field] ?? ''\n")
	b.WriteString("    const fieldRender = (name: string) => fieldSpecs[name]?.render || 'text'\n")
	b.WriteString("    const enumLabel = (name: string, value: unknown) => {\n")
	b.WriteString("      const labels = enumLabels[fieldSpecs[name]?.enum || ''] || {}\n")
	b.WriteString("      return labels[String(value)] ?? String(value)\n")
	b.WriteString("    }\n")
	b.WriteString("    const formatDate = (value: unknown) => {\n")
	b.WriteString("      if (value === null || value === undefined || String(value).trim() === '') return '—'\n")
	b.WriteString("      const numeric = typeof value === 'number' ? value : Number(value)\n")
	b.WriteString("      const date = Number.isFinite(numeric) ? new Date(Math.abs(numeric) < 1e12 ? numeric * 1000 : numeric) : new Date(String(value))\n")
	b.WriteString("      if (Number.isNaN(date.getTime())) return String(value)\n")
	fmt.Fprintf(&b, "      return date.toLocaleString(%s, { hour12: false, timeZone: %s })\n", jsString(display.Locale), jsString(display.TimeZone))
	b.WriteString("    }\n")
	b.WriteString("    const fieldDisplay = (name: string, value: unknown) => {\n")
	b.WriteString("      if (value === null || value === undefined || value === '—') return '—'\n")
	b.WriteString("      switch (fieldRender(name)) {\n")
	b.WriteString("        case 'badge': return renderWidget('badge', { variant: 'primary' }, () => enumLabel(name, value))\n")
	b.WriteString("        case 'boolean': return renderWidget('boolean', { class: 'ui-render-boolean' }, String(value) === 'true' || value === true ? '是' : '否')\n")
	b.WriteString("        case 'date': return renderWidget('date', { class: 'ui-render-date' }, formatDate(value))\n")
	b.WriteString("        default: return renderWidget('text', { as: 'div', class: 'ui-render-text' }, String(value))\n")
	b.WriteString("      }\n")
	b.WriteString("    }\n")

	b.WriteString("    const fieldControl = (name: string) => {\n")
	b.WriteString("      const spec = fieldSpecs[name]\n")
	b.WriteString("      const control = spec?.control || 'text'\n")
	b.WriteString("      const widget = fieldControlWidgets[control] || 'input'\n")
	b.WriteString("      const value = String(props.data[name] ?? spec?.default ?? '')\n")
	b.WriteString("      const onField = (event: Event) => emit('field', name, (event.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement).value)\n")
	b.WriteString("      const testId = `page.${PAGE_NAME}.field.${name}`\n")
	b.WriteString("      if (control === 'select') return renderWidget(widget, { modelValue: value, options: enumOptions(name), 'onUpdate:modelValue': (next: string) => emit('field', name, next), 'data-testid': testId })\n")
	b.WriteString("      if (control === 'switch') return renderWidget(widget, { modelValue: value === 'true', 'onUpdate:modelValue': (next: boolean) => emit('field', name, next), label: fieldLabel(name), 'data-testid': testId })\n")
	b.WriteString("      if (control === 'checkbox' || control === 'radio') return renderWidget(widget, { type: control, checked: value === 'true', onChange: (event: Event) => emit('field', name, (event.target as HTMLInputElement).checked), 'data-testid': testId })\n")
	b.WriteString("      if (control === 'color') return renderWidget(widget, { type: 'color', value, onInput: onField, 'data-testid': testId })\n")
	b.WriteString("      if (control === 'slider') return renderWidget(widget, { type: 'range', value, onInput: onField, 'data-testid': testId })\n")
	b.WriteString("      if (control === 'otp') return renderWidget(widget, { inputmode: 'numeric', autocomplete: 'one-time-code', value, onInput: onField, 'data-testid': testId })\n")
	b.WriteString("      const type = control === 'password' ? 'password' : control === 'email' ? 'email' : control === 'tel' ? 'tel' : control === 'url' ? 'url' : control === 'number' ? 'number' : control === 'date' ? 'date' : 'text'\n")
	b.WriteString("      const attrs: Record<string, unknown> = { class: control === 'textarea' ? 'ui-textarea' : 'ui-input', type, value, onInput: onField, 'data-testid': testId }\n")
	b.WriteString("      if (spec?.required) attrs.required = true\n")
	b.WriteString("      if (spec?.autocomplete) attrs.autocomplete = spec.autocomplete\n")
	b.WriteString("      return renderWidget(widget, attrs)\n")
	b.WriteString("    }\n")
	b.WriteString("    const fieldBlock = (name: string) => h('label', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(name)), fieldControl(name)])\n")

	b.WriteString("    const isVisible = (id: string) => {\n")
	b.WriteString("      const guard = widgetVisibility[id]\n")
	b.WriteString("      return !guard || props.guards[guard] !== false\n")
	b.WriteString("    }\n")
	b.WriteString("    const isEnabled = (id: string) => {\n")
	b.WriteString("      const guard = widgetEnable[id]\n")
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
		source, err := renderWidgetFunction(widget, axes)
		if err != nil {
			return nil, err
		}
		b.WriteString(source)
	}

	sections, err := slotSections(file.UI.slots(), "      ", "        ", slug)
	if err != nil {
		return nil, fmt.Errorf("page %s: %w", file.Info.Name, err)
	}
	tag := "div"
	class := "ui-dialog"
	dataPresentation := jsString("dialog")
	if file.ContainerFamily == "iframes" {
		dataPresentation = jsString("iframe")
	}
	if isRoute {
		tag = "main"
		class = "ui-page"
		dataPresentation = jsString("route")
	}
	rootWidget := "page"
	explicitTag := true
	if file.UI.Page != "" {
		group, shell, names, ok := splitWidgetRef(file.UI.Page)
		if !ok || group != "page" {
			return nil, fmt.Errorf("page %s: ui.page has invalid page widget reference %q", file.Info.Name, file.UI.Page)
		}
		variant := primaryPageVariant(shell, names, axes)
		rootWidget = shell
		shellClass := "ui-" + shell
		if variant != "" && variant != "default" {
			shellClass += " ui-" + shell + "--" + variant
		}
		if isRoute {
			class = shellClass
		} else {
			class = "ui-dialog " + shellClass
		}
		explicitTag = false
	}
	tagArg := ""
	if explicitTag {
		tagArg = fmt.Sprintf("as: %s, ", jsString(tag))
	}
	rootProps := fmt.Sprintf("%sclass: %s, 'data-page': %s, 'data-presentation': %s, 'data-testid': %s", tagArg, jsString(class), jsString(slug), dataPresentation, jsString("page."+slug))
	fmt.Fprintf(&b, "    return () => renderWidget(%s, { %s }, [\n", jsString(rootWidget), rootProps)
	b.WriteString(sections)
	b.WriteString("")
	b.WriteString("    ])\n")
	b.WriteString("  },\n")
	b.WriteString("})\n")
	return b.Bytes(), nil
}

func pageSlug(file pageFile) string {
	if idx := strings.LastIndex(file.ID, "."); idx >= 0 && idx+1 < len(file.ID) {
		return file.ID[idx+1:]
	}
	return file.Info.Name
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

func renderWidgetFunction(widget pageWidget, axisMaps ...map[string]map[string]string) (string, error) {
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
	head := fmt.Sprintf("    const render_%s = () => isVisible(%s) ? ", id, jsString(id))
	var b bytes.Buffer
	switch widget.Widget {
	case "detail":
		fields := widget.bindFields()
		b.WriteString("renderWidget('detail', { class: 'ui-detail ui-detail--default' }, [")
		source := widget.source()
		for _, name := range fields {
			fmt.Fprintf(&b, "h('div', { key: %s }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), fieldDisplay(%s, fieldValue(%s, %s))]),", jsString(name), jsString(name), jsString(name), jsString(name), jsString(source))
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
		fmt.Fprintf(&b, "renderWidget('button', { intent: %s, shape: %s, width: %s%s%s%s, disabled: !isEnabled(%s), onClick: () => %s }, %s)", jsString(defaultString(widget.Variant, "default")), jsString(shape), jsString(width), sizeArg, ariaArg, testArg, jsString(id), actionEmit(widget, action), content)
	case "skeleton":
		fmt.Fprintf(&b, "renderWidget('skeleton', { class: %s })", jsString(skeletonClass(widget.Variant)))
	case "alert":
		fmt.Fprintf(&b, "renderWidget('alert', { class: alertClass(%s) }, stateMessage(%s))", jsString(widget.Variant), jsString(widget.Variant))
	case "text":
		field := widget.field()
		if field == "" {
			field = "summary"
		}
		fmt.Fprintf(&b, "renderWidget('text', { class: %s }, copyTexts[%s] || '')", jsString(textClass(widget.Variant)), jsString(field))
	case "tabs":
		fmt.Fprintf(&b, "h('div', null, [renderWidget('tabs', { modelValue: tab_%s.value, 'onUpdate:modelValue': (value: string) => { tab_%s.value = value }, tabs: tabs_%s, variant: %s }), h('p', { class: 'ui-text-body-sm' }, `当前视图：${tab_%s.value}`)])", id, id, id, jsString(defaultString(widget.Variant, "default")), id)
	case "command_palette":
		fmt.Fprintf(&b, "h('div', null, [renderWidget('button', { intent: 'secondary', onClick: () => { open_%s.value = true } }, () => '命令面板'), renderWidget('command_palette', { open: open_%s.value, 'onUpdate:open': (value: boolean) => { open_%s.value = value }, items: commands_%s, onSelect: (value: string) => emit('action', value) })])", id, id, id, id)
	case "date_picker":
		fmt.Fprintf(&b, "renderWidget('date_picker', { modelValue: date_%s.value, 'onUpdate:modelValue': (value: string) => { date_%s.value = value }, label: '日期', min: %s, max: %s })", id, id, jsString(""), jsString(""))
	case "switch":
		fmt.Fprintf(&b, "renderWidget('switch', { modelValue: enabled_%s.value, 'onUpdate:modelValue': (value: boolean) => { enabled_%s.value = value }, label: %s })", id, id, jsString("通知"))
	case "progress":
		fmt.Fprintf(&b, "renderWidget('progress', { value: 0, variant: %s })", jsString(defaultString(widget.Variant, "default")))
	case "spinner":
		b.WriteString("renderWidget('spinner')")
	case "flex":
		args, err := flexArgs(widget)
		if err != nil {
			return "", err
		}
		children := ""
		if len(widget.Children) > 0 {
			var calls []string
			for _, child := range widget.Children {
				calls = append(calls, fmt.Sprintf("h('div', { class: 'ui-container-item' }, [render_%s()])", child.ID))
			}
			children = fmt.Sprintf(", [%s]", strings.Join(calls, ", "))
		}
		fmt.Fprintf(&b, "renderWidget('flex', { %s }%s)", args, children)
	case "table":
		args := tableArgs(widget)
		slots := tableSlots(widget)
		if slots == "" {
			fmt.Fprintf(&b, "renderWidget('table', { %s })", args)
		} else {
			fmt.Fprintf(&b, "renderWidget('table', { %s }, %s)", args, slots)
		}
	case "drawer":
		fmt.Fprintf(&b, "renderWidget('drawer', { %s })", panelArgs(widget))
	case "form":
		fields := widget.editFields()
		action := widget.triggerAction("click")
		if action == "" {
			return "", fmt.Errorf("form %s requires a click trigger", id)
		}
		children := mapStrings(fields, "fieldBlock")
		testArg := ""
		if widget.Page != "" {
			testArg = fmt.Sprintf(", 'data-testid': %s", jsString("page."+widget.Page+".action."+action))
		}
		children = append(children, fmt.Sprintf("renderWidget('button', { intent: 'primary', size: 'md', type: 'submit', disabled: !isEnabled(%s)%s }, () => '提交')", jsString(id), testArg))
		fmt.Fprintf(&b, "renderWidget('form', { class: %s, onSubmit: (event: Event) => { event.preventDefault(); %s } }, [%s])", jsString(formClass(widget.Variant)), actionEmit(widget, action), strings.Join(children, ", "))
	case "field":
		field := widget.field()
		source := widget.source()
		if source == "" {
			fmt.Fprintf(&b, "renderWidget('field', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), fieldDisplay(%s, fieldValue(%s))])", jsString(field), jsString(field), jsString(field))
		} else {
			fmt.Fprintf(&b, "renderWidget('field', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, fieldLabel(%s)), fieldDisplay(%s, fieldValue(%s, %s))])", jsString(field), jsString(field), jsString(field), jsString(source))
		}
	case "filters":
		b.WriteString("renderWidget('filters', { class: 'ui-filters' }, filterSpecs.map((filter) => h('label', { class: 'ui-field' }, [h('span', { class: 'ui-text-label' }, filter.label || filter.name), h('select', { class: 'ui-select' }, filter.options.map((option) => h('option', { value: option.value }, option.label)))])))")
	case "avatar":
		fmt.Fprintf(&b, "renderWidget('avatar', { src: %s, alt: %s, fallback: %s, size: %s })", jsString(""), jsString(widget.ID), jsString(""), jsString(avatarSize(widget.Variant)))
	case "badge":
		fmt.Fprintf(&b, "renderWidget('badge', { variant: %s }, () => %s)", jsString(defaultString(widget.Variant, "default")), jsString(widget.field()))
	case "breadcrumb":
		fmt.Fprintf(&b, "renderWidget('breadcrumb', { items: %s })", jsonLiteral(nil))
	case "chart":
		source := widget.source()
		x := widget.chartX()
		series := widget.chartSeries()
		labels := fmt.Sprintf("chartRows(%s).map((row) => String(row[%s] ?? ''))", jsString(source), jsString(x))
		var values []string
		for _, name := range series {
			values = append(values, fmt.Sprintf("{ label: %s, values: chartRows(%s).map((row) => Number(row[%s] ?? 0)) }", jsString(name), jsString(source), jsString(name)))
		}
		fmt.Fprintf(&b, "renderWidget('chart', { type: %s, labels: %s, series: [%s] })", jsString(chartKind(widget.Variant)), labels, strings.Join(values, ", "))
	case "dropdown_menu":
		fmt.Fprintf(&b, "renderWidget('dropdown_menu', { items: %s, label: %s, onSelect: (value: string) => emit('action', value) })", jsonLiteral(nil), jsString(widget.ID))
	case "empty_state":
		fmt.Fprintf(&b, "renderWidget('empty_state', { class: %s }, [h('p', { class: 'ui-text-heading-3' }, %s), h('p', { class: 'ui-text-body-sm' }, %s)])", jsString(emptyStateClass(widget.Variant)), jsString(widget.ID), jsString(""))
	case "menu":
		selected := ""
		fmt.Fprintf(&b, "renderWidget('menu', { class: %s }, %s.map((item: { label: string; value: string }) => h('a', { class: item.value === %s ? 'ui-menu-item ui-menu-item--selected' : 'ui-menu-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(menuClass(widget.Variant)), jsonLiteral(nil), jsString(selected))
	case "anchor":
		fmt.Fprintf(&b, "renderWidget('anchor', { class: %s }, %s.map((item: { label: string }) => h('a', { class: 'ui-anchor-item', 'data-part': 'item', href: '#' }, item.label)))", jsString(anchorClass(widget.Variant)), jsonLiteral(nil))
	case "pagination":
		source := widget.source()
		count := "0"
		if source != "" {
			count = fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as unknown[]).length : 0)", jsString(source), jsString(source))
		}
		fmt.Fprintf(&b, "renderWidget('pagination', { class: 'ui-pagination ui-pagination--default' }, [h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '上一页'), h('span', { class: 'ui-pagination-item', 'data-part': 'item' }, String(%s)), h('button', { class: 'ui-pagination-item', 'data-part': 'item', type: 'button' }, '下一页')])", count)
	case "steps":
		current := ""
		fmt.Fprintf(&b, "renderWidget('steps', { class: %s }, %s.map((item: { label: string; value: string }) => h('li', { class: item.value === %s ? 'ui-steps-item ui-steps-item--current' : 'ui-steps-item', 'data-part': 'item' }, item.label)))", jsString(stepsClass(widget.Variant)), jsonLiteral(nil), jsString(current))
	case "timeline":
		source := widget.source()
		fields := widget.bindFields()
		labelField := ""
		if len(fields) > 0 {
			labelField = fields[0]
		}
		fmt.Fprintf(&b, "renderWidget('timeline', { class: %s }, chartRows(%s).map((row) => h('li', { class: 'ui-timeline-item' }, String(row[%s] ?? ''))))", jsString(timelineClass(widget.Variant)), jsString(source), jsString(labelField))
	case "accordion":
		fmt.Fprintf(&b, "renderWidget('accordion', { class: %s }, %s.map((item: { label: string; value: string }) => h('details', { class: 'ui-accordion-item' }, [h('summary', null, item.label), h('p', null, item.value)])))", jsString(accordionClass(widget.Variant)), jsonLiteral(nil))
	case "carousel":
		fmt.Fprintf(&b, "renderWidget('carousel', { class: %s }, %s.map((item: { label: string }) => h('div', { class: 'ui-carousel-item' }, item.label)))", jsString(carouselClass(widget.Variant)), jsonLiteral(nil))
	case "back_top":
		fmt.Fprintf(&b, "renderWidget('back_top', { class: %s, type: 'button', onClick: () => window.scrollTo({ top: 0, behavior: 'smooth' }) }, '↑')", jsString(backTopClass(widget.Variant)))
	case "toggle":
		action := widget.triggerAction("click")
		fmt.Fprintf(&b, "renderWidget('toggle', { class: %s, type: 'button', 'aria-pressed': 'false', onClick: () => %s }, %s)", jsString(toggleClass(widget.Variant)), actionEmit(widget, action), jsString(widget.labelForAction(action)))
	default:
		if !pages.IsRenderable(widget.Widget) {
			return "", fmt.Errorf("widget %s (%s) has no generated renderer yet", id, widget.Widget)
		}
		return "", fmt.Errorf("widget %s (%s) is missing a renderer case", id, widget.Widget)
	}
	core := b.String()
	if widget.Container != nil && widget.Widget != "flex" {
		var axes map[string]map[string]string
		if len(axisMaps) > 0 {
			axes = axisMaps[0]
		}
		wrapped, err := renderContainerLayout(widget, core, axes)
		if err != nil {
			return "", err
		}
		core = wrapped
	}
	return head + core + " : null\n", nil
}

func primaryPageVariant(widget string, names []string, axes map[string]map[string]string) string {
	primary := "style"
	for variant, axis := range axes[widget] {
		if variant == "default" {
			primary = axis
		}
	}
	for _, name := range names {
		if axes[widget][name] == primary {
			return name
		}
	}
	if len(names) > 0 {
		return names[0]
	}
	return "default"
}

// renderContainerLayout 把 page_widget 的 container.layout 解析成真实布局组件，并包裹当前 widget 与子 widget。
func renderContainerLayout(widget pageWidget, core string, axes map[string]map[string]string) (string, error) {
	group, name, names, ok := splitWidgetRef(widget.Container.Layout)
	if !ok || group != "layout" {
		return "", fmt.Errorf("widget %s has invalid container.layout %q", widget.ID, widget.Container.Layout)
	}
	variant := primaryPageVariant(name, names, axes)
	items := []string{core}
	for _, child := range widget.Children {
		items = append(items, fmt.Sprintf("h('div', { class: 'ui-container-item' }, [render_%s()])", child.ID))
	}
	style := containerStyle(widget)
	if name == "flex" {
		args := "variant: " + jsString(variant)
		if style != "" {
			args += ", style: { " + style + " }"
		}
		return fmt.Sprintf("renderWidget('flex', { %s }, [%s])", args, strings.Join(items, ", ")), nil
	}
	class := "ui-" + name
	if variant != "" && variant != "default" {
		class += " ui-" + name + "--" + variant
	}
	args := "class: " + jsString(class)
	if style != "" {
		args += ", style: { " + style + " }"
	}
	return fmt.Sprintf("renderWidget(%s, { %s }, [%s])", jsString(name), args, strings.Join(items, ", ")), nil
}

// rowSourcePath 把表格行来源路径转换成行内相对路径；行数据已由顶层数组字段解包。
func rowSourcePath(path string) string {
	parts := strings.Split(path, ".")
	if len(parts) > 1 && strings.HasSuffix(parts[0], "[]") {
		return strings.Join(parts[1:], ".")
	}
	return path
}

// containerStyle 把 container 的滚动/溢出/拉伸语义转成内联样式。
func containerStyle(widget pageWidget) string {
	c := widget.Container
	if c == nil {
		return ""
	}
	var parts []string
	switch c.Scroll {
	case "none":
		if c.Overflow == "visible" {
			parts = append(parts, "overflow: 'visible'")
		} else {
			parts = append(parts, "overflow: 'hidden'")
		}
	case "vertical":
		parts = append(parts, "overflowX: "+jsString(c.Overflow), "overflowY: 'auto'")
	case "horizontal":
		parts = append(parts, "overflowX: 'auto'", "overflowY: "+jsString(c.Overflow))
	case "both":
		parts = append(parts, "overflow: 'auto'")
	}
	if c.Stretch {
		parts = append(parts, "flexGrow: 1", "alignSelf: 'stretch'", "minHeight: 0")
	}
	return strings.Join(parts, ", ")
}

func flexArgs(widget pageWidget) (string, error) {
	args := []string{fmt.Sprintf("variant: %s", jsString(defaultString(widget.Variant, "default")))}
	if style := containerStyle(widget); style != "" {
		args = append(args, "style: { "+style+" }")
	}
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
	return fmt.Sprintf("(Array.isArray(props.data[%s]) ? (props.data[%s] as TableRow[]).map(normalizeRow) : ((props.data[%s] as { items?: TableRow[] } | undefined)?.items ?? []).map(normalizeRow))", jsString(source), jsString(source), jsString(source))
}

func tableSlots(widget pageWidget) string {
	var slots []string
	seen := map[string]bool{}
	for _, prop := range widget.Props {
		for _, field := range prop.Fields {
			if field.ID == "" || seen[field.ID] || pageFieldRender(field.Type) == "text" {
				continue
			}
			seen[field.ID] = true
			slots = append(slots, fmt.Sprintf("'cell-%s': ({ value }: { value: unknown }) => fieldDisplay(%s, value)", field.ID, jsString(field.ID)))
		}
	}
	actions := widget.triggerActions("row_click")
	if len(actions) > 0 {
		var calls []string
		for _, action := range actions {
			testArg := ""
			if widget.Page != "" {
				testArg = fmt.Sprintf(", 'data-testid': %s", jsString("page."+widget.Page+".action."+action))
			}
			calls = append(calls, fmt.Sprintf("renderWidget('button', { intent: 'link', size: 'sm'%s, disabled: !isEnabled(%s), onClick: () => %s }, () => %s)", testArg, jsString(widget.ID), actionEmitRow(widget, action), jsString(widget.labelForAction(action))))
		}
		slots = append(slots, fmt.Sprintf("'cell-__actions': ({ row }: { row: TableRow }) => h('div', null, [%s])", strings.Join(calls, ", ")))
	}
	if len(slots) == 0 {
		return ""
	}
	return "{ " + strings.Join(slots, ", ") + " }"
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

type namedValue struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Keywords string `json:"keywords,omitempty"`
}

func tabsValue(widget pageWidget) []namedValue {
	return []namedValue{}
}

func commandsValue(widget pageWidget) []namedValue {
	return []namedValue{}
}

func jsonLiteral(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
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
	Name    string             `json:"name"`
	Summary string             `json:"summary"`
	Params  []pageParam        `json:"params,omitempty"`
	Returns []pageActionReturn `json:"returns,omitempty"`
	Steps   []pageStep         `json:"steps"`
}

type pageWidgetLifecycle struct {
	Showed    string `json:"showed,omitempty"`
	Hided     string `json:"hided,omitempty"`
	Refreshed string `json:"refreshed,omitempty"`
}

type pageOperationBinding struct {
	HTTP        string   `json:"http,omitempty"`
	Returns     []string `json:"returns,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

type pageMetaDoc struct {
	ID               string                          `json:"id"`
	Inits            []string                        `json:"inits"`
	Params           map[string][]pageInfoParam      `json:"params,omitempty"`
	Returns          map[string][]pageReturn         `json:"returns,omitempty"`
	Sources          map[string]pageSource           `json:"sources,omitempty"`
	Topics           []pageTopic                     `json:"topics,omitempty"`
	Operations       map[string]pageOperationBinding `json:"operations,omitempty"`
	WidgetVisibility map[string]string               `json:"widgetVisibility,omitempty"`
	WidgetEnable     map[string]string               `json:"widgetEnable,omitempty"`
	WidgetLifecycle  map[string]pageWidgetLifecycle  `json:"widgetLifecycle,omitempty"`
	RouteCodes       map[string]pageErrorShow        `json:"routeCodes,omitempty"`
	Actions          []pageMetaAction                `json:"actions"`
}

func collectPageWidgets(slots map[string][]pageWidget) map[string]pageWidget {
	out := map[string]pageWidget{}
	var walk func([]pageWidget)
	walk = func(items []pageWidget) {
		for _, item := range items {
			out[item.ID] = item
			walk(item.Children)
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

func pageMetaSource(file pageFile, operations map[string]pageOperationBinding) ([]byte, error) {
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
		actions = append(actions, pageMetaAction{Name: name, Summary: action.Summary, Params: action.Params, Returns: action.Returns, Steps: steps})
	}
	sources := file.Sources
	if len(sources) == 0 {
		sources = nil
	}
	inits := make([]string, 0, len(file.Info.Inits))
	for _, ref := range file.Info.Inits {
		inits = append(inits, actionNameFromRef(ref))
	}
	widgetVisibility := map[string]string{}
	widgetEnable := map[string]string{}
	widgetLifecycle := map[string]pageWidgetLifecycle{}
	for id, widget := range collectPageWidgets(file.UI.slots()) {
		if widget.Visible != "" {
			widgetVisibility[id] = widget.Visible
		}
		if widget.Enable != "" {
			widgetEnable[id] = widget.Enable
		}
		if widget.OnShowed != "" || widget.OnHided != "" || widget.OnRefreshed != "" {
			widgetLifecycle[id] = pageWidgetLifecycle{Showed: widget.OnShowed, Hided: widget.OnHided, Refreshed: widget.OnRefreshed}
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
		Inits:            inits,
		Params:           file.Info.Params,
		Returns:          file.Info.Returns,
		Sources:          sources,
		Topics:           file.TopicMeta,
		Operations:       usedOperations,
		WidgetVisibility: emptyStringMap(widgetVisibility),
		WidgetEnable:     emptyStringMap(widgetEnable),
		WidgetLifecycle:  emptyLifecycleMap(widgetLifecycle),
		RouteCodes:       file.RouteCodes,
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
	routes := append([]pageComponentFile(nil), files...)
	sort.SliceStable(routes, func(i, j int) bool {
		si, ti := routeSpecificity(routes[i].RoutePath)
		sj, tj := routeSpecificity(routes[j].RoutePath)
		if si != sj {
			return si > sj
		}
		if ti != tj {
			return ti > tj
		}
		return routes[i].RouteID < routes[j].RouteID
	})
	b.WriteString("\nexport const pageRoutePaths = {\n")
	for _, file := range routes {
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

// routeSpecificity 返回路由的静态段数与总段数；静态段多的路由先匹配，避免被 :param 遮蔽。
func routeSpecificity(path string) (static, total int) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) == 1 && segments[0] == "" {
		return 0, 0
	}
	for _, segment := range segments {
		if segment != "" && !strings.HasPrefix(segment, ":") {
			static++
		}
	}
	return static, len(segments)
}

type pageRedirect struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

// loadPageRedirects 读取 feature.routes 的重定向列表；顺序即契约声明顺序。
func loadPageRedirects(root string) ([]pageRedirect, error) {
	routesPath := filepath.Join(root, "contracts/features/routes.yaml")
	if schema, _, err := contractspec.LoadSchemaByType(root, "feature.routes"); err == nil {
		routesPath = filepath.Join(root, schema.Targets.Dir, schema.Targets.Glob)
	}
	raw, err := os.ReadFile(routesPath)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Redirects []pageRedirect `yaml:"redirects"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return doc.Redirects, nil
}

// renderPageRedirects 输出 from -> to 的静态重定向表。
func renderPageRedirects(redirects []pageRedirect) pageComponentFile {
	var b bytes.Buffer
	b.WriteString("// Code generated by gen_pages; DO NOT EDIT.\n\n")
	b.WriteString("export const pageRedirects = {\n")
	for _, redirect := range redirects {
		if redirect.From == "" || redirect.To == "" {
			continue
		}
		fmt.Fprintf(&b, "  %s: %s,\n", jsString(redirect.From), jsString(redirect.To))
	}
	b.WriteString("} as const\n")
	return pageComponentFile{
		Path: "apps/web/admin/src/generated/page-redirects.ts",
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
  description: string
  default?: unknown
}

export type PageStepOutput = {
  id: string
  type?: string
  nullable: boolean
}

export type PageStepWhen = {
  inputs: readonly string[]
  description: string
  goto: string
}

export type PageStepViews = {
  kind: 'page_in' | 'page_out' | 'iframe_in' | 'iframe_out' | 'popup_in' | 'popup_out' | 'visible' | 'refresh' | 'animation'
  target?: string
  description?: string
}

export type PageStepAsync = {
  open: boolean
  goto?: string
}

export type PageErrorShow = {
  kind: 'page' | 'iframes' | 'alert' | 'field' | 'toast'
  target: string
}

export type PageError = {
  error: string
  code?: number
  description: string
  show: PageErrorShow
  sources: readonly string[]
}

export type PageStep = {
  id: string
  kind: 'operations' | 'actions' | 'broadcasts' | 'views' | 'when' | 'providers'
  summary: string
  operation?: string
  action?: string
  broadcast?: string
  provider?: string
  views?: PageStepViews
  input?: readonly PageStepInput[]
  output?: readonly PageStepOutput[]
  errors?: readonly PageError[]
  when?: readonly PageStepWhen[]
  async?: PageStepAsync
  goto: string
}

export type PageParam = {
  id: string
  type: string
  nullable: boolean
  required: boolean
  default?: unknown
}

export type PageAction = {
  name: string
  summary: string
  params?: readonly PageParam[]
  returns?: readonly PageActionReturn[]
  steps: readonly PageStep[]
}

export type PageWidgetLifecycle = {
  showed?: string
  hided?: string
  refreshed?: string
}

export type PageTopic = {
  id: string
  consumer: string
}

export type PageSourceField = {
  description: string
  id: string
  value: string
  type: string
  nullable: boolean
  default?: unknown
  edit?: boolean
  validation?: string
  autocomplete?: string
  secret?: boolean
  fields?: readonly PageSourceField[]
}

export type PageSourceSchema = {
  type: string
  fields: readonly PageSourceField[]
}

export type PageSourceAction = {
  kind: 'to_params' | 'by_returns'
  action: string
}

export type PageSource = {
  actions: readonly PageSourceAction[]
  widgets: readonly string[]
  schemas: readonly PageSourceSchema[]
}

export type PageOperationBinding = {
  http?: string
  returns?: readonly string[]
  permissions?: readonly string[]
}

export type PageReturn = {
  id: string
  type: string
  required: boolean
}

export type PageInfoParam = {
  id: string
  type: string
  required: boolean
}

export type PageActionReturn = {
  id: string
  type: string
  value: string
  nullable: boolean
}

export type PageMeta = {
  id: string
  inits: readonly string[]
  params?: Readonly<Record<string, readonly PageInfoParam[]>>
  returns?: Readonly<Record<string, readonly PageReturn[]>>
  sources?: Readonly<Record<string, PageSource>>
  topics?: readonly PageTopic[]
  operations?: Readonly<Record<string, PageOperationBinding>>
  widgetVisibility?: Readonly<Record<string, string>>
  widgetEnable?: Readonly<Record<string, string>>
  widgetLifecycle?: Readonly<Record<string, PageWidgetLifecycle>>
  routeCodes?: Readonly<Record<string, PageErrorShow>>
  actions: readonly PageAction[]
}
`),
	}
}

// loadHTTPPermissions 读取 platform.rbac.requirements.protocols：HTTP operation → 权限要求。
func loadHTTPPermissions(root string) (map[string][]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "contracts/platform/rbac.yaml"))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Requirements struct {
			Protocols []struct {
				Protocol    string   `yaml:"protocol"`
				Permissions []string `yaml:"permissions"`
			} `yaml:"protocols"`
		} `yaml:"requirements"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, entry := range doc.Requirements.Protocols {
		if entry.Protocol != "" {
			out[entry.Protocol] = entry.Permissions
		}
	}
	return out, nil
}

func loadPageAPIVersion(root string) string {
	if current := openapispec.HTTPRouteCurrentVersion(root); current != "" {
		return current
	}
	return "v1"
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
					Protocol string `yaml:"protocol"`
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
				if step.Protocol != "" {
					protocols[step.Protocol] = true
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
