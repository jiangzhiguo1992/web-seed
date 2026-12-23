// widget_registry.go 维护 _widgets 注册表、widget 变体解析，以及 feature 契约共享的类型兼容与路由文档读取。
//
// 旧版 feature.pages 校验器已移除；这里只保留仍被 feature 校验器与样式检查复用的工具。
package check

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

// widgetIdentifierRe 与 feature.pages 的 widget/variant/state 标识符约束保持一致。
var widgetIdentifierRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// rendererNameRe 约束 _widgets.renders.component 为 PascalCase Vue 组件名。
var rendererNameRe = regexp.MustCompile(`^[A-Z][A-Za-z0-9_]*$`)

// variantComponentKeyRe 约束 renders.variants 的 key 为单轴值或 `shape:width` 组合。
var variantComponentKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(:[a-z][a-z0-9_]*)*$`)

// renderPropKeyRe 约束 renders.props 的 key（允许生成器使用的 camelCase）。
var renderPropKeyRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// renderPropTargetRe 约束 renders.props 的目标为组件 prop 或 slot:name。
var renderPropTargetRe = regexp.MustCompile(`^(?:slot:)?[A-Za-z_][A-Za-z0-9_]*$`)

// widgetGroupOrder 是注册表的固定分组顺序；文档与测试以此为唯一组清单。
var widgetGroupOrder = []string{"page", "layout", "navigation", "input", "display", "feedback", "action"}

// behaviorVariantAllowlist 是 effect=behavior 的唯一白名单：
// behavior 表示由组件行为承载，不是样式；新增行为变体必须同步实现并登记到这里。
var behaviorVariantAllowlist = map[string]map[string]bool{
	"chart": {
		"default": true, "line": true, "bar": true, "area": true, "pie": true,
	},
	"empty_state": {
		"not_found": true,
	},
}

func behaviorVariantAllowed(widget, variant string) bool {
	return behaviorVariantAllowlist[widget][variant]
}

// widgetVariantKeyConsumers 记录 variant 条目每个键的消费者。
var widgetVariantKeyConsumers = map[string]string{
	"effect":     "page-check",
	"axis":       "page-check",
	"properties": "gen-styles",
	"states":     "gen-styles",
}

// triggerActions 返回指定通道的全部动作名。

// widgetVariantSpec 是 widget 变体注册项；effect 区分样式变体与组件行为变体。
type widgetVariantSpec struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Effect      string `yaml:"effect"`
	Axis        string `yaml:"axis"`
}

const (
	widgetVariantEffectStyle    = "style"
	widgetVariantEffectBehavior = "behavior"
)

// widgetVariantEffect 返回归一化后的变体效果；省略时按 style。
func widgetVariantEffect(item widgetVariantSpec) string {
	if item.Effect == "" {
		return widgetVariantEffectStyle
	}
	return item.Effect
}

// widgetVariantAxis 返回变体所属轴；省略按 style。
func widgetVariantAxis(item widgetVariantSpec) string {
	if item.Axis == "" {
		return "style"
	}
	return item.Axis
}

// widgetPrimaryAxis 返回 widget 的主轴：default 变体所在轴；无 default 的 page 归入 style。
func widgetPrimaryAxis(spec widgetSpec) string {
	for _, variant := range spec.Variants {
		if variant.Name == "default" {
			return widgetVariantAxis(variant)
		}
	}
	return "style"
}

// widgetVariantByName 按名字查找变体。
func widgetVariantByName(spec widgetSpec, name string) (widgetVariantSpec, bool) {
	for _, variant := range spec.Variants {
		if variant.Name == name {
			return variant, true
		}
	}
	return widgetVariantSpec{}, false
}

// widgetVariantByAxis 按轴与值查找变体。
func widgetVariantByAxis(spec widgetSpec, axis, name string) (widgetVariantSpec, bool) {
	for _, variant := range spec.Variants {
		if widgetVariantAxis(variant) == axis && variant.Name == name {
			return variant, true
		}
	}
	return widgetVariantSpec{}, false
}

// containsWidgetVariant 判断变体名是否存在。
func containsWidgetVariant(items []widgetVariantSpec, name string) bool {
	for _, item := range items {
		if item.Name == name {
			return true
		}
	}
	return false
}

// splitWidgetRef 拆分 <group>.<widget>.variants.<variant>[.<variant>...]。
func splitWidgetRef(ref string) (group, widget string, variants []string, ok bool) {
	ref = strings.TrimPrefix(ref, "_widgets.")
	parts := strings.Split(ref, ".")
	if len(parts) < 4 || parts[2] != "variants" {
		return "", "", nil, false
	}
	group, widget = parts[0], parts[1]
	for _, name := range parts[3:] {
		if !widgetIdentifierRe.MatchString(name) {
			return "", "", nil, false
		}
		variants = append(variants, name)
	}
	return group, widget, variants, len(variants) > 0
}

// resolveWidgetSelection 把完整引用解析为 widget 规格与轴→变体名映射。
func (c *Checker) resolveWidgetSelection(ref string) (widgetSpec, string, map[string]string, bool) {
	group, name, names, ok := splitWidgetRef(ref)
	if !ok {
		return widgetSpec{}, "", nil, false
	}
	spec, registered := c.widgetRegistry[name]
	if !registered {
		return widgetSpec{}, name, nil, false
	}
	if c.widgetGroup[name] != group {
		return widgetSpec{}, name, nil, false
	}
	variants := map[string]string{}
	for _, variantName := range names {
		variant, exists := widgetVariantByName(spec, variantName)
		if !exists {
			return widgetSpec{}, name, nil, false
		}
		axis := widgetVariantAxis(variant)
		if existing, duplicate := variants[axis]; duplicate && existing != variantName {
			return widgetSpec{}, name, nil, false
		}
		variants[axis] = variantName
	}
	if primary := widgetPrimaryAxis(spec); variants[primary] == "" {
		if _, ok := widgetVariantByAxis(spec, primary, "default"); ok {
			variants[primary] = "default"
		}
	}
	return spec, name, variants, true
}

// widgetPropSpec 是 widget 属性或 trigger 的白名单条目。
type widgetPropSpec struct {
	Kind     string
	Required bool
}

// widgetPropKinds 是 props.kind 的封闭词汇；新增 kind 必须同步 checker 消费点。
var widgetPropKinds = map[string]bool{
	"string":       true,
	"bool":         true,
	"int":          true,
	"field":        true,
	"field_list":   true,
	"source":       true,
	"action":       true,
	"action_list":  true,
	"item_list":    true,
	"link_list":    true,
	"command_list": true,
}

// widgetRenders 描述 widget 的渲染契约；所有 render 相关字段只在这里。
type widgetRenders struct {
	Component string
	Tag       string
	Attrs     bool
	Props     map[string]string
	Slots     []string
	Variants  map[string]string
}

// parseWidgetRenders 解析 renders 块。
func parseWidgetRenders(c *Checker, widget string, raw any) widgetRenders {
	out := widgetRenders{Props: map[string]string{}, Variants: map[string]string{}}
	node, ok := asMap(raw)
	if !ok {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders must be a mapping", widget)
		return out
	}
	for key := range node {
		switch key {
		case "component", "tag", "attrs", "props", "slots", "variants":
		default:
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders.%s has no consumer", widget, key)
		}
	}
	out.Component = stringValue(node["component"])
	if out.Component == "" {
		c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.component is required", widget)
	} else if !rendererNameRe.MatchString(out.Component) {
		c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.component %q must match ^[A-Z][A-Za-z0-9_]*$", widget, out.Component)
	}
	out.Tag = stringValue(node["tag"])
	out.Attrs, _ = node["attrs"].(bool)
	if out.Component == "GenericWidget" {
		if out.Tag == "" {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.component GenericWidget requires renders.tag", widget)
		}
		if !out.Attrs {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.component GenericWidget requires renders.attrs: true", widget)
		}
	} else {
		if out.Tag != "" {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.tag is only valid for GenericWidget", widget)
		}
		if out.Attrs {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.attrs is only valid for GenericWidget", widget)
		}
	}
	props, _ := asMap(node["props"])
	for key, rawTarget := range props {
		if strings.HasPrefix(key, "$") {
			continue
		}
		if !renderPropKeyRe.MatchString(key) {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders.props key %q must be a prop name", widget, key)
		}
		target := stringValue(rawTarget)
		if !renderPropTargetRe.MatchString(target) {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders.props.%s target %q must be a prop name or slot:name", widget, key, target)
			continue
		}
		out.Props[key] = target
	}
	for _, rawSlot := range stringList(node["slots"]) {
		if rawSlot == "*" {
			out.Slots = append(out.Slots, rawSlot)
			continue
		}
		if !widgetIdentifierRe.MatchString(rawSlot) {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders.slots %q must match ^[a-z][a-z0-9_]*$ or *", widget, rawSlot)
			continue
		}
		out.Slots = append(out.Slots, rawSlot)
	}
	out.Variants = parseVariantComponents(c, widget, node["variants"])
	return out
}

// parseVariantComponents 解析结构性 variant → Vue 组件映射。
func parseVariantComponents(c *Checker, widget string, raw any) map[string]string {
	out := map[string]string{}
	if raw == nil {
		return out
	}
	node, ok := asMap(raw)
	if !ok {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders.variants must be a mapping", widget)
		return out
	}
	for key, value := range node {
		if strings.HasPrefix(key, "$") {
			continue
		}
		if !variantComponentKeyRe.MatchString(key) {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders.variants key %q is invalid", widget, key)
		}
		component := stringValue(value)
		if !rendererNameRe.MatchString(component) {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s renders.variants %s must be a PascalCase component, got %q", widget, key, component)
			continue
		}
		out[key] = component
	}
	return out
}

// parseWidgetProps 解析 _widgets 条目里的 props 白名单；注册表继续保留 props 词汇。
func parseWidgetProps(c *Checker, widget string, raw any) map[string]widgetPropSpec {
	out := map[string]widgetPropSpec{}
	if raw == nil {
		return out
	}
	node, ok := asMap(raw)
	if !ok {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s props must be a mapping", widget)
		return out
	}
	for key, rawProp := range node {
		if strings.HasPrefix(key, "$") {
			continue
		}
		if !widgetIdentifierRe.MatchString(key) {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s prop %q must match ^[a-z][a-z0-9_]*$", widget, key)
			continue
		}
		propNode, ok := asMap(rawProp)
		if !ok {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s prop %s must be a mapping", widget, key)
			continue
		}
		for field := range propNode {
			switch field {
			case "kind", "required", "description":
			default:
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s prop %s has unknown key %q", widget, key, field)
			}
		}
		kind, _ := propNode["kind"].(string)
		if !widgetPropKinds[kind] {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s prop %s kind %q must be one of string/bool/int/field/field_list/source/action/action_list/item_list/link_list/command_list", widget, key, kind)
			continue
		}
		required := false
		if rawRequired, exists := propNode["required"]; exists {
			value, ok := rawRequired.(bool)
			if !ok {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s prop %s required must be a boolean", widget, key)
			} else {
				required = value
			}
		}
		out[key] = widgetPropSpec{Kind: kind, Required: required}
	}
	return out
}

// parseWidgetTriggers 解析 _widgets 条目里的 trigger 通道白名单。
func parseWidgetTriggers(c *Checker, widget string, raw any) map[string]bool {
	out := map[string]bool{}
	if raw == nil {
		return out
	}
	items, ok := asList2(raw)
	if !ok {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s triggers must be a string list", widget)
		return out
	}
	for _, rawTrigger := range items {
		trigger, _ := rawTrigger.(string)
		if !widgetIdentifierRe.MatchString(trigger) {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s trigger %q must match ^[a-z][a-z0-9_]*$", widget, trigger)
			continue
		}
		if out[trigger] {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s duplicate trigger %s", widget, trigger)
		}
		out[trigger] = true
	}
	return out
}

// widgetSpec 是 _widgets.yaml 的一个 widget 条目；结构、属性、触发与视觉同条目。
type widgetSpec struct {
	Description  string
	Renders      widgetRenders
	Page         bool
	FieldControl bool
	FieldRender  bool
	Variants     []widgetVariantSpec
	Props        map[string]widgetPropSpec
	Triggers     map[string]bool
}

func (c *Checker) loadWidgetRegistry() {
	if c.widgetRegistryLoaded {
		return
	}
	c.widgetRegistryLoaded = true
	c.widgetRegistry = map[string]widgetSpec{}
	c.widgetGroup = map[string]string{}
	path := filepath.Join(c.root, "contracts/_meta/_widgets.yaml")
	raw, err := c.loadYAML(path)
	if err != nil {
		c.widgetRegistryErr = true
		c.rulef("schema.load", "contracts/_meta/_widgets.yaml: %v", err)
		return
	}
	if id, _ := raw["id"].(string); id != "meta.widgets" {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: id must be meta.widgets, got %q", id)
	}
	if summary, _ := raw["summary"].(string); strings.TrimSpace(summary) == "" {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: summary must not be empty")
	}
	if stylesPath, _ := raw["styles"].(string); strings.TrimSpace(stylesPath) == "" {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: styles must not be empty")
	} else if stylesPath != "contracts/_meta/_styles.yaml" {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: styles must be contracts/_meta/_styles.yaml, got %s", stylesPath)
	} else if _, err := os.Stat(filepath.Join(c.root, stylesPath)); err != nil {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: styles %s does not exist", stylesPath)
	}
	groupNames := map[string]bool{}
	for _, name := range widgetGroupOrder {
		groupNames[name] = true
	}
	seenGroups := map[string]bool{}
	seenWidgets := map[string]bool{}
	for _, groupName := range widgetGroupOrder {
		rawGroup, ok := asMap(raw[groupName])
		if !ok {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: missing group %s", groupName)
			continue
		}
		seenGroups[groupName] = true
		if len(rawGroup) == 0 {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: group %s must not be empty", groupName)
		}
		if desc, _ := rawGroup["$description"].(string); strings.TrimSpace(desc) == "" {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: group %s missing $description", groupName)
		}
		for name, rawWidget := range rawGroup {
			if strings.HasPrefix(name, "$") {
				continue
			}
			if !widgetIdentifierRe.MatchString(name) {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget name %q must match ^[a-z][a-z0-9_]*$", name)
			}
			if seenWidgets[name] {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: duplicate widget %s", name)
				continue
			}
			seenWidgets[name] = true
			c.widgetGroup[name] = groupName
			node, ok := asMap(rawWidget)
			if !ok {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s must be a mapping", name)
				continue
			}
			desc, _ := node["$description"].(string)
			if strings.TrimSpace(desc) == "" {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s missing $description", name)
			}
			placements, ok := node["placements"].([]any)
			if !ok || len(placements) == 0 {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s missing placements", name)
			}
			spec := widgetSpec{
				Description: desc,
				Renders:     parseWidgetRenders(c, name, node["renders"]),
				Props:       parseWidgetProps(c, name, node["props"]),
				Triggers:    parseWidgetTriggers(c, name, node["triggers"]),
			}
			seenPlacement := map[string]bool{}
			for _, rawPlacement := range placements {
				placement, _ := rawPlacement.(string)
				switch placement {
				case "page":
					spec.Page = true
				case "field_control":
					spec.FieldControl = true
				case "field_render":
					spec.FieldRender = true
				default:
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s placement %q must be page, field_control or field_render", name, placement)
					continue
				}
				if seenPlacement[placement] {
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s duplicate placement %q", name, placement)
				}
				seenPlacement[placement] = true
			}
			allowedFields := styles.AllowedWidgetFields(node)
			for key := range node {
				if strings.HasPrefix(key, "$") {
					continue
				}
				if key == "slots" {
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s declares slots; widget composition is not part of _widgets", name)
					continue
				}
				if !allowedFields[key] {
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s key %q is not supported for placements %v", name, key, styles.Placements(node))
				}
			}
			variantNames := make([]string, 0, len(asMapValue(node["variants"])))
			for variantName := range asMapValue(node["variants"]) {
				if !strings.HasPrefix(variantName, "$") {
					variantNames = append(variantNames, variantName)
				}
			}
			sort.Strings(variantNames)
			for _, variantName := range variantNames {
				variantNode, _ := asMap(asMapValue(node["variants"])[variantName])
				for key := range variantNode {
					if strings.HasPrefix(key, "$") {
						continue
					}
					if _, ok := widgetVariantKeyConsumers[key]; !ok {
						c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s variant %s key %q has no consumer", name, variantName, key)
					}
				}
				variantDesc, _ := variantNode["$description"].(string)
				if strings.TrimSpace(variantDesc) == "" {
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s variants %s missing $description", name, variantName)
				}
				effect, _ := variantNode["effect"].(string)
				if effect == "" {
					effect = widgetVariantEffectStyle
				}
				if effect != widgetVariantEffectStyle && effect != widgetVariantEffectBehavior {
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s variant %s effect %q must be style or behavior", name, variantName, effect)
				}
				if effect == widgetVariantEffectBehavior && !behaviorVariantAllowed(name, variantName) {
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s variant %s: effect=behavior is not backed by a registered component behavior", name, variantName)
				}
				axis, _ := variantNode["axis"].(string)
				if axis != "" && !widgetIdentifierRe.MatchString(axis) {
					c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s variant %s axis %q must match ^[a-z][a-z0-9_]*$", name, variantName, axis)
				}
				spec.Variants = append(spec.Variants, widgetVariantSpec{Name: variantName, Description: variantDesc, Effect: effect, Axis: axis})
			}
			if spec.Page && !containsWidgetVariant(spec.Variants, "default") {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s variants must contain default", name)
			}
			if spec.Renders.Component == "" {
				c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s missing renders.component", name)
			}
			c.widgetRegistry[name] = spec
		}
	}
	for key := range raw {
		if key == "id" || key == "styles" || key == "summary" || strings.HasPrefix(key, "$") || groupNames[key] {
			continue
		}
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: unknown group %s", key)
	}
	rendererOwners := map[string]string{}
	rendererWidgets := make([]string, 0, len(c.widgetRegistry))
	for name := range c.widgetRegistry {
		rendererWidgets = append(rendererWidgets, name)
	}
	sort.Strings(rendererWidgets)
	for _, name := range rendererWidgets {
		renderer := c.widgetRegistry[name].Renders.Component
		if renderer == "" || renderer == "GenericWidget" {
			continue
		}
		if prev, ok := rendererOwners[renderer]; ok {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: renders.component %q is already used by widget %s", renderer, prev)
			continue
		}
		rendererOwners[renderer] = name
	}
	for _, name := range widgetGroupOrder {
		if !seenGroups[name] {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: missing group %s", name)
		}
	}
	if _, ok := c.widgetRegistry["page"]; !ok {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: page widget is required")
	} else if c.widgetGroup["page"] != "page" {
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: page widget must belong to group page, got %q", c.widgetGroup["page"])
	}
	c.checkWidgetKeyOrder(filepath.Join(c.root, "contracts/_meta/_widgets.yaml"))
}

var pageMechanicalCopy = regexp.MustCompile(`^(字段|字段展示|显示|展示)[：:]`)

// featureRoutesDoc 读取 feature.routes 实例；路径来自 _meta targets，夹具缺 meta 时回退到规范路径。
func (c *Checker) featureRoutesDoc() (map[string]any, string, error) {
	rel := filepath.Join("contracts/features", "routes.yaml")
	if schema, err := c.loadSchemaByType("feature.routes"); err == nil {
		rel = filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	}
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	return doc, rel, err
}

// boolValue 读取布尔值；非布尔按 false。
func boolValue(raw any) bool {
	value, _ := raw.(bool)
	return value
}

func (c *Checker) pageTypeCompatible(pageType, serviceType string) bool {
	pbase, pbits, pok := c.pageTypeShape(pageType)
	sbase, sbits, sok := c.pageTypeShape(serviceType)
	if pbase == sbase {
		if pbase == "_types.basics.integer" && pok && sok {
			return pbits == sbits
		}
		return true
	}
	if pbase == "_types.basics.string" && strings.HasPrefix(sbase, "data.enums.") {
		return true
	}
	if strings.HasPrefix(pbase, "data.enums.") && sbase == "_types.basics.string" {
		return true
	}
	return false
}

// pageTypeShape 返回页面/服务类型的族名与 integer 位宽；非 integer 时 hasBits=false。
func (c *Checker) pageTypeShape(t string) (base string, bits int, hasBits bool) {
	base = c.pageBaseType(t)
	if base == "_types.basics.integer" {
		if b, ok := c.typeIntegerBits(t); ok {
			return base, b, true
		}
	}
	return base, 0, false
}

func (c *Checker) pageBaseType(t string) string {
	if class, name, ok := contractspec.SplitTypeRef(t); ok && class == contractspec.TypeClassCustom {
		if custom, ok := c.valueTypes.CustomTypes[name]; ok {
			family, _, _ := custom.Basics()
			return "_types.basics." + family
		}
	}
	family, variant, ok := contractspec.SplitBasicsRef(t)
	if !ok {
		return t
	}
	if mapped := c.pageTypeFamilies[family]; mapped != "" {
		return "_types.basics." + mapped
	}
	if variant != "" {
		return "_types.basics." + family
	}
	return t
}

// loadPageTypeFamilies 读取 _types.customs 的 type 所属族。
func (c *Checker) loadPageTypeFamilies() map[string]string {
	out := map[string]string{}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/data/types.yaml"))
	if err != nil {
		return out
	}
	custom, _ := asMap(doc["customs"])
	for name, raw := range custom {
		item, _ := asMap(raw)
		typ, _ := item["type"].(string)
		if family, _, ok := contractspec.SplitBasicsRef(typ); ok {
			out[name] = family
		}
	}
	return out
}
