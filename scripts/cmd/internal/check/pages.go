// pages.go 校验 feature.pages 的 info 签名、顶层 widget 放置、动作绑定、数据绑定与协议绑定。
//
// 顶层与 map/list 槽位结构由 _meta/feature.pages.yaml 的 validateDoc 校验；
// 这里负责：widget 注册表与完整引用、页面容器推导、字段/动作/数据/状态绑定、排版与 HTTP 绑定。
package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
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

// pageStepView 是 kind=views 的界面效果；kind 决定 target/state 的语义。
type pageStepView struct {
	Kind        string
	Target      string
	Description string
}

// pageActionParam 是动作入参签名的一项。
type pageActionParam struct {
	ID          string
	Type        string
	Nullable    bool
	Default     any
	Required    bool
	Description string
}

// pageActionReturn 是动作出参签名的一项。
type pageActionReturn struct {
	ID          string
	Type        string
	Value       string
	Nullable    bool
	Description string
}

// pageActionInfo 是页面动作的步骤摘要；Steps 是权威形状。
type pageActionInfo struct {
	Params  []pageActionParam
	Returns []pageActionReturn
	Steps   []pageStepInfo
}

// pageStepInput 是 action step 的一条输入映射。
type pageStepInput struct {
	ID          string
	Value       string
	Description string
	Default     any
}

// pageStepOutput 是 operations/close_self 步骤暴露的一条产出。
type pageStepOutput struct {
	ID       string
	Type     string
	Nullable bool
}

// pageStepWhen 是 step 的条件分支。
type pageStepWhen struct {
	Input string
	Expr  string
	Goto  string
}

// pageStepInfo 是页面动作的一步；kind 决定哪些字段有效。
type pageStepInfo struct {
	ID          string
	Kind        string
	Summary     string
	Action      string
	Operation   string
	Broadcast   string
	Views       pageStepView
	Input       []pageStepInput
	Output      []pageStepOutput
	Errors      []pageErrorInfo
	When        []pageStepWhen
	Permissions []string
	Goto        string
}

// pageSourceAction 是 sources.<key>.actions 的一项。
type pageSourceAction struct {
	Action string
	From   string
	Field  string
}

// pagePropField 是 props.fields 的一项。
type pagePropField struct {
	Description  string
	Name         string
	Type         string
	Nullable     bool
	Default      any
	HasDefault   bool
	Expr         string
	Edit         bool
	Autocomplete string
	Secret       bool
}

// pageProp 是 props 的一项；必须绑定 sources 来源。
type pageProp struct {
	Bind   string
	Type   string
	Fields []pagePropField
}

// pageFieldInfo 是所有 widget props.fields 的扁平索引，供错误字段定位。
type pageFieldInfo struct {
	Type     string
	Edit     bool
	Secret   bool
	Nullable bool
}

// pageErrorInfo 是 step.errors[] 的错误呈现映射。
type pageErrorInfo struct {
	Code        string
	Show        string
	Description string
	Sources     []string
}

// pageReturnInfo 是弹窗/抽屉的一条出参。
type pageReturnInfo struct {
	Type     string
	Required bool
}

// pageSourceInfo 是页面数据来源。
type pageSourceInfo struct {
	Actions []pageSourceAction
	Widgets []string
}

// pageTrigger 是 widget 实例上的一条触发绑定。
type pageTrigger struct {
	Event   string
	Action  string
	Enable  string
	Summary string
}

// pageWidgetInfo 是 ui 槽位里的一个实例。
type pageWidgetInfo struct {
	ID          string
	Summary     string
	Ref         string
	Widget      string
	Group       string
	Variants    map[string]string
	Props       []pageProp
	Triggers    []pageTrigger
	Visible     string
	OnCreated   string
	OnDestroyed string
	OnRefreshed string
	Container   *pageContainer
	ChildIDs    []string
	// Fields 是 props fields 的字段名，按声明顺序。
	Fields []string
	// Source 是第一条 bind 的 source key。
	Source string
	Nested bool
}

type pageContainer struct {
	Scroll   string
	Overflow string
	Stretch  bool
	Items    []pageContainerItem
}

type pageContainerItem struct {
	ID     string
	Layout string
}

// triggerAction 返回指定通道的第一个动作名。
func (w pageWidgetInfo) triggerAction(event string) string {
	for _, trigger := range w.Triggers {
		if trigger.Event == event {
			if _, name, ok := splitPageAction(trigger.Action); ok {
				return name
			}
			return trigger.Action
		}
	}
	return ""
}

// triggerActions 返回指定通道的全部动作名。

type pageTopicRef struct {
	ID       string
	Consumer string
}

// pageInfo 是 feature.pages 的解析索引。
type pageInfo struct {
	ID                  string
	Name                string
	OwnerClient         string
	IsRoute             bool
	InfoDoc             map[string]any
	WidgetDepthExceeded bool
	Sources             map[string]pageSourceInfo
	Actions             map[string]pageActionInfo
	InitRefs            []string
	Topics              []pageTopicRef
	Widgets             map[string]pageWidgetInfo
	WidgetOrder         []string
	Fields              map[string]pageFieldInfo
	// Params/Returns 是 info.params / info.returns 的签名；key 是业务场景名。
	Params        map[string]map[string]string
	ParamRequired map[string]map[string]bool
	Returns       map[string]map[string]pageReturnInfo
	// ParamsUsed/ReturnsUsed 记录被导航/打开/关闭步骤实际选择的签名 key。
	ParamsUsed  map[string]bool
	ReturnsUsed map[string]bool
	FormFields  map[string]bool
	WidgetPaths map[string]string
}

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

// pageWidgetUsable 判断 widget 是否能作为页面实例：已注册、placements 含 page、非容器、可渲染。
func (c *Checker) pageWidgetUsable(name string) bool {
	if c.pageContainer(name) {
		return false
	}
	spec, ok := c.widgetRegistry[name]
	if !ok || !spec.Page {
		return false
	}
	return pages.IsRenderable(name) && !pages.IsLayoutManaged(name)
}

// pageContainerWidgets 是页面容器 widget；容器只能由 route/open_page 使用，不能作为页面实例。
var pageContainerWidgets = map[string]bool{"page": true, "dialog": true, "drawer": true}

// pageSlotOrder 是页面槽位的固定渲染顺序。
var pageSlotOrder = []string{"header", "footer", "nav", "aside", "body"}

// pageContainer 判断 widget 是否被用作页面容器。
func (c *Checker) pageContainer(name string) bool {
	return pageContainerWidgets[name]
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
	raw, err := loadYAML(path)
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
			if name != "page" && spec.Page && !containsWidgetVariant(spec.Variants, "default") {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: widget %s variants must contain default", name)
			}
			if name == "page" && len(spec.Variants) > 0 {
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: page widget must not declare variants")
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

// pageFlowOp 是 feature.flows operation 的页面视图。
type pageFlowOp struct {
	ID             string
	Params         map[string]string
	ParamRequired  map[string]bool
	ParamNullable  map[string]bool
	Returns        map[string]string
	ReturnNullable map[string]bool
	Errors         map[string]bool
	ErrorSteps     map[string]map[string]bool
	Protocols      []string
	ImplementedBy  []string
}

// checkFeaturePages 校验 feature.pages 的结构、动作编排、来源绑定与广播闭包。
// pageStepKindFields 是页面 step 的 kind→专属字段；公共字段由 checkStepKindFields 统一放行。
var pageStepKindFields = map[string][]string{
	"operations": {"operation"},
	"actions":    {"action"},
	"broadcasts": {"broadcast"},
	"views":      {"views"},
	"when":       {"when"},
	"providers":  {},
	"perm":       {"permissions", "when"},
}

var pageStepCommonFields = map[string]bool{
	"id": true, "kind": true, "summary": true, "input": true,
	"output": true, "errors": true, "goto": true,
}

func (c *Checker) checkFeaturePages() {
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		c.rulef("schema.load", "load feature.pages schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	if actions, ok := contractspec.FindField(schema.Fields, "actions"); ok {
		if steps, ok := contractspec.FindField(actions.ItemFields, "steps"); ok {
			c.checkStepKindFields("feature.pages", steps, pageStepCommonFields, pageStepKindFields)
		} else {
			c.rulef("schema.types", "feature.pages: actions.item_fields.steps is missing")
		}
	} else {
		c.rulef("schema.types", "feature.pages: fields.actions is missing")
	}
	c.loadWidgetRegistry()
	if c.widgetRegistryErr {
		return
	}
	c.checkWidgetRenderers()
	c.checkWidgetRenders()
	c.pageFlowOps = c.loadPageFlowOps()
	c.pageParamTypes = c.buildPageParamTypes()
	c.pageTypeFamilies = c.loadPageTypeFamilies()
	c.loadPageIndex()
	c.checkPageRouteMounts()
	c.resolvePageContext()
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, file), err)
			continue
		}
		rel := relPath(c.root, file)
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkTargetFileName(schema, filepath.Base(file), rel)
		c.checkStability(doc, rel)
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		id, _ := doc["id"].(string)
		if want := schema.Targets.FileID(filepath.Base(file)); id != want {
			c.rulef("page-structure", "%s: id %q must be %q", rel, id, want)
		}
		infoDoc, _ := asMap(doc["info"])
		if pageName := stringValue(infoDoc["name"]); pageName != stem {
			c.rulef("page-structure", "%s: info.name %q must be %q", rel, pageName, stem)
		}
		pi := c.pages[id]
		if pi == nil {
			continue
		}
		c.checkPageClients(rel, pi)
		c.checkPagePageParams(rel, doc, pi)
		c.checkPageRefs(rel, pi)
		c.checkPageWidgets(rel, doc, pi)
		c.checkPageRendererCoverage(rel, pi)
		c.checkPageActionSteps(rel, pi)
		c.checkPageActionFlow(rel, pi)
	}
	c.checkIndexPageRefs()
	c.checkOpenPageClosure()
}

// checkIndexPageRefs 校验唯一 index 页面：entry/exit 必须成对，且 index 页不能再声明 close_self。
func (c *Checker) checkIndexPageRefs() {
	var indexIn, indexOut []string
	for id, pi := range c.pages {
		routes, _ := asMap(pi.InfoDoc["routes"])
		for _, raw := range asList(routes["entry"]) {
			ref, _ := asMap(raw)
			if stringValue(ref["action"]) == "index" {
				indexIn = append(indexIn, id)
			}
		}
		for _, raw := range asList(routes["exit"]) {
			ref, _ := asMap(raw)
			if stringValue(ref["action"]) == "index" {
				indexOut = append(indexOut, id)
			}
		}
	}
	if len(indexIn) != 1 || len(indexOut) != 1 || indexIn[0] != indexOut[0] {
		c.rulef("page-refs", "index must be declared exactly once in both entry and exit on the same page, got entry=%v exit=%v", indexIn, indexOut)
		return
	}
	indexPage := indexIn[0]
	if indexPage == c.notFoundPageID() {
		c.rulef("page-refs", "%s: not_found page must not be the index page", indexPage)
	}
	path := c.pageRoutePath(indexPage)
	doc, _, err := c.featureRoutesDoc()
	if err == nil {
		target := ""
		for _, raw := range asList(doc["redirects"]) {
			item, _ := asMap(raw)
			if stringValue(item["from"]) == "/" {
				target = stringValue(item["to"])
				break
			}
		}
		if path == "" || target != path {
			c.rulef("page-refs", "%s: index page must be the target of the \"/\" redirect (route path %q, redirect %q)", indexPage, path, target)
		}
	}
	for _, action := range c.pages[indexPage].Actions {
		for _, step := range action.Steps {
			if step.Kind == "views" && step.Views.Kind == "close_self" {
				c.rulef("page-refs", "%s: index page must not declare close_self", indexPage)
			}
		}
	}
}

// loadPageFlowOps 读取 feature.flows，建立页面可引用的 operation 索引。
func (c *Checker) loadPageFlowOps() map[string]pageFlowOp {
	out := map[string]pageFlowOp{}
	schema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		return out
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		flowID, _ := doc["id"].(string)
		for _, raw := range asList(doc["operations"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if flowID == "" || id == "" {
				continue
			}
			opID := flowID + ".operations." + id
			op := pageFlowOp{
				ID:             opID,
				Params:         map[string]string{},
				ParamRequired:  map[string]bool{},
				ParamNullable:  map[string]bool{},
				Returns:        map[string]string{},
				ReturnNullable: map[string]bool{},
				Errors:         map[string]bool{},
				ErrorSteps:     map[string]map[string]bool{},
				ImplementedBy:  stringList(item["implemented_by"]),
			}
			for _, rawParam := range asList(item["params"]) {
				param, _ := asMap(rawParam)
				name := stringValue(param["id"])
				if name == "" {
					continue
				}
				op.Params[name] = stringValue(param["type"])
				// feature.flows 没有 required 字段；default 省略才表示必填，nullable 只看显式声明。
				_, hasDefault := param["default"]
				op.ParamRequired[name] = !hasDefault
				op.ParamNullable[name] = boolValue(param["nullable"])
			}
			for _, rawReturn := range asList(item["returns"]) {
				ret, _ := asMap(rawReturn)
				name := stringValue(ret["id"])
				if name == "" || name == "err" {
					continue
				}
				typ := stringValue(ret["type"])
				op.Returns[name] = typ
				op.ReturnNullable[name] = boolValue(ret["nullable"])
			}
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				stepID := stringValue(step["id"])
				if protocol := stringValue(step["protocol"]); protocol != "" && !containsString(op.Protocols, protocol) {
					op.Protocols = append(op.Protocols, protocol)
				}
				for _, rawErr := range asList(step["errors"]) {
					e, _ := asMap(rawErr)
					code := stringValue(e["error"])
					if code == "" {
						continue
					}
					op.Errors[code] = true
					if op.ErrorSteps[code] == nil {
						op.ErrorSteps[code] = map[string]bool{}
					}
					if stepID != "" {
						op.ErrorSteps[code][opID+".steps."+stepID] = true
					}
				}
			}
			out[opID] = op
		}
	}
	return out
}

// parsePagePropFields 解析 props.fields。
func parsePagePropFields(raw any) []pagePropField {
	var out []pagePropField
	for _, rawField := range asList(raw) {
		field, _ := asMap(rawField)
		if field == nil {
			continue
		}
		_, hasDefault := field["default"]
		out = append(out, pagePropField{
			Description:  stringValue(field["description"]),
			Name:         stringValue(field["name"]),
			Type:         stringValue(field["type"]),
			Nullable:     boolValue(field["nullable"]),
			Default:      field["default"],
			HasDefault:   hasDefault,
			Expr:         stringValue(field["expr"]),
			Edit:         boolValue(field["edit"]),
			Autocomplete: stringValue(field["autocomplete"]),
			Secret:       boolValue(field["secret"]),
		})
	}
	return out
}

// parsePageWidgetInfo 解析一个 widget 实例；嵌套 children 由 collectNestedPageWidgets 展平。
func parsePageWidgetInfo(item map[string]any) pageWidgetInfo {
	w := pageWidgetInfo{
		ID:       stringValue(item["id"]),
		Summary:  stringValue(item["summary"]),
		Ref:      stringValue(item["widget"]),
		Widget:   stringValue(item["widget"]),
		Variants: map[string]string{},
	}
	if group, name, variants, ok := splitWidgetRef(w.Widget); ok {
		w.Group = group
		w.Widget = name
		for _, variant := range variants {
			w.Variants[variant] = variant
		}
	}
	for _, rawProp := range asList(item["props"]) {
		prop, _ := asMap(rawProp)
		if prop == nil {
			continue
		}
		parsed := pageProp{
			Bind:   stringValue(prop["bind"]),
			Type:   stringValue(prop["type"]),
			Fields: parsePagePropFields(prop["fields"]),
		}
		w.Props = append(w.Props, parsed)
		for _, field := range parsed.Fields {
			if field.Name != "" {
				w.Fields = append(w.Fields, field.Name)
			}
		}
		if w.Source == "" && parsed.Bind != "" {
			w.Source = parsed.Bind
		}
	}
	w.Visible = stringValue(item["visible"])
	w.OnCreated = stringValue(item["on_created"])
	w.OnDestroyed = stringValue(item["on_destroyed"])
	w.OnRefreshed = stringValue(item["on_refreshed"])
	if container, ok := asMap(item["container"]); ok {
		parsed := &pageContainer{
			Scroll:   stringValue(container["scroll"]),
			Overflow: stringValue(container["overflow"]),
			Stretch:  boolValue(container["stretch"]),
		}
		for _, rawItem := range asList(container["items"]) {
			entry, _ := asMap(rawItem)
			if entry == nil {
				continue
			}
			parsed.Items = append(parsed.Items, pageContainerItem{ID: stringValue(entry["id"]), Layout: stringValue(entry["layout"])})
		}
		w.Container = parsed
	}
	for _, rawTrigger := range asList(item["triggers"]) {
		trigger, _ := asMap(rawTrigger)
		if trigger == nil {
			continue
		}
		event := stringValue(trigger["event"])
		action := stringValue(trigger["action"])
		if event != "" && action != "" {
			w.Triggers = append(w.Triggers, pageTrigger{
				Event:   event,
				Action:  action,
				Enable:  stringValue(trigger["enable"]),
				Summary: stringValue(trigger["summary"]),
			})
		}
	}
	for _, rawChild := range asList(item["children"]) {
		child, _ := asMap(rawChild)
		if child != nil {
			w.ChildIDs = append(w.ChildIDs, stringValue(child["id"]))
		}
	}
	w.Nested = len(w.ChildIDs) > 0
	return w
}

// collectNestedPageWidgets 递归展平嵌套 widget；超过深度上限时停止并标记，避免恶意树耗尽栈。
func collectNestedPageWidgets(pi *pageInfo, parent map[string]any, depth int) {
	if depth >= pages.MaxWidgetDepth {
		if len(asList(parent["children"])) > 0 {
			pi.WidgetDepthExceeded = true
		}
		return
	}
	for _, raw := range asList(parent["children"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		w := parsePageWidgetInfo(item)
		pi.Widgets[w.ID] = w
		pi.WidgetOrder = append(pi.WidgetOrder, w.ID)
		collectNestedPageWidgets(pi, item, depth+1)
	}
}

// buildWidgetPaths 为每个 widget 生成从 ui 槽位开始的完整路径。
func buildWidgetPaths(pi *pageInfo, ui map[string]any) {
	var walk func(items []any, prefix string)
	walk = func(items []any, prefix string) {
		for _, raw := range items {
			item, _ := asMap(raw)
			if item == nil {
				continue
			}
			id := stringValue(item["id"])
			path := prefix + "." + id
			pi.WidgetPaths[id] = path
			walk(asList(item["children"]), path+".children")
		}
	}
	for _, slot := range pageSlotOrder {
		walk(asList(ui[slot]), "ui."+slot)
	}
}

func buildPageInfo(id string, doc map[string]any) *pageInfo {
	infoDoc, _ := asMap(doc["info"])
	pi := &pageInfo{
		ID:            id,
		InfoDoc:       infoDoc,
		Sources:       map[string]pageSourceInfo{},
		Actions:       map[string]pageActionInfo{},
		Widgets:       map[string]pageWidgetInfo{},
		Fields:        map[string]pageFieldInfo{},
		Params:        map[string]map[string]string{},
		ParamRequired: map[string]map[string]bool{},
		Returns:       map[string]map[string]pageReturnInfo{},
		ParamsUsed:    map[string]bool{},
		ReturnsUsed:   map[string]bool{},
		FormFields:    map[string]bool{},
		WidgetPaths:   map[string]string{},
	}
	pi.Name = stringValue(infoDoc["name"])
	pi.OwnerClient = stringValue(doc["owner_client"])
	for signature, raw := range asMapValue(infoDoc["params"]) {
		params := map[string]string{}
		required := map[string]bool{}
		for _, rawParam := range asList(raw) {
			item, _ := asMap(rawParam)
			name := stringValue(item["id"])
			if name == "" {
				continue
			}
			params[name] = stringValue(item["type"])
			required[name], _ = item["required"].(bool)
		}
		pi.Params[signature] = params
		pi.ParamRequired[signature] = required
	}
	for signature, raw := range asMapValue(infoDoc["returns"]) {
		returns := map[string]pageReturnInfo{}
		for _, rawReturn := range asList(raw) {
			item, _ := asMap(rawReturn)
			name := stringValue(item["id"])
			if name == "" {
				continue
			}
			required, _ := item["required"].(bool)
			returns[name] = pageReturnInfo{Type: stringValue(item["type"]), Required: required}
		}
		pi.Returns[signature] = returns
	}
	for _, rawTopic := range asList(infoDoc["topics"]) {
		topic, _ := asMap(rawTopic)
		if topic != nil {
			pi.Topics = append(pi.Topics, pageTopicRef{ID: stringValue(topic["id"]), Consumer: stringValue(topic["consumer"])})
		}
	}
	for _, raw := range asList(infoDoc["inits"]) {
		if ref := stringValue(raw); ref != "" {
			pi.InitRefs = append(pi.InitRefs, ref)
		}
	}
	for key, raw := range asMapValue(doc["sources"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		source := pageSourceInfo{Widgets: stringList(item["widgets"])}
		for _, rawAction := range asList(item["actions"]) {
			action, _ := asMap(rawAction)
			if action == nil {
				continue
			}
			source.Actions = append(source.Actions, pageSourceAction{
				Action: stringValue(action["action"]),
				From:   stringValue(action["from"]),
				Field:  stringValue(action["field"]),
			})
		}
		pi.Sources[key] = source
	}
	ui, _ := asMap(doc["ui"])
	for _, slot := range pageSlotOrder {
		for _, raw := range asList(ui[slot]) {
			item, _ := asMap(raw)
			if item == nil {
				continue
			}
			w := parsePageWidgetInfo(item)
			pi.Widgets[w.ID] = w
			pi.WidgetOrder = append(pi.WidgetOrder, w.ID)
			collectNestedPageWidgets(pi, item, 1)
		}
	}
	buildWidgetPaths(pi, ui)
	for _, id := range pi.WidgetOrder {
		for _, prop := range pi.Widgets[id].Props {
			for _, field := range prop.Fields {
				if field.Name == "" {
					continue
				}
				if _, exists := pi.Fields[field.Name]; !exists {
					pi.Fields[field.Name] = pageFieldInfo{
						Type: field.Type, Edit: field.Edit, Secret: field.Secret, Nullable: field.Nullable,
					}
				}
			}
		}
	}
	for name, raw := range asMapValue(doc["actions"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		info := pageActionInfo{}
		for _, rawParam := range asList(item["params"]) {
			param, _ := asMap(rawParam)
			if param == nil {
				continue
			}
			_, hasDefault := param["default"]
			info.Params = append(info.Params, pageActionParam{
				ID: stringValue(param["id"]), Type: stringValue(param["type"]),
				Nullable: boolValue(param["nullable"]), Default: param["default"],
				Required: !hasDefault, Description: stringValue(param["description"]),
			})
		}
		for _, rawReturn := range asList(item["returns"]) {
			ret, _ := asMap(rawReturn)
			if ret == nil {
				continue
			}
			info.Returns = append(info.Returns, pageActionReturn{
				ID: stringValue(ret["id"]), Type: stringValue(ret["type"]), Value: stringValue(ret["value"]), Nullable: boolValue(ret["nullable"]), Description: stringValue(ret["description"]),
			})
		}
		for _, rawStep := range asList(item["steps"]) {
			step := parsePageStep(rawStep)
			info.Steps = append(info.Steps, step)
		}
		pi.Actions[name] = info
	}
	return pi
}

// parsePageStep 解析一个 action step；不做校验。
func parsePageStep(raw any) pageStepInfo {
	item, _ := asMap(raw)
	step := pageStepInfo{
		ID:          stringValue(item["id"]),
		Kind:        stringValue(item["kind"]),
		Summary:     stringValue(item["summary"]),
		Action:      stringValue(item["action"]),
		Operation:   stringValue(item["operation"]),
		Broadcast:   stringValue(item["broadcast"]),
		Permissions: stringList(item["permissions"]),
		Goto:        stringValue(item["goto"]),
	}
	if views, ok := asMap(item["views"]); ok {
		step.Views = pageStepView{
			Kind:        stringValue(views["kind"]),
			Target:      stringValue(views["target"]),
			Description: stringValue(views["description"]),
		}
	}
	for _, rawInput := range asList(item["input"]) {
		in, _ := asMap(rawInput)
		if in == nil {
			continue
		}
		step.Input = append(step.Input, pageStepInput{
			ID:          stringValue(in["id"]),
			Value:       stringValue(in["value"]),
			Description: stringValue(in["description"]),
			Default:     in["default"],
		})
	}
	for _, rawOutput := range asList(item["output"]) {
		out, _ := asMap(rawOutput)
		if out == nil {
			continue
		}
		step.Output = append(step.Output, pageStepOutput{ID: stringValue(out["id"]), Type: stringValue(out["type"]), Nullable: boolValue(out["nullable"])})
	}
	for _, rawError := range asList(item["errors"]) {
		err, _ := asMap(rawError)
		if err == nil {
			continue
		}
		step.Errors = append(step.Errors, pageErrorInfo{Code: stringValue(err["error"]), Show: stringValue(err["show"]), Description: stringValue(err["description"]), Sources: stringList(err["sources"])})
	}
	for _, rawWhen := range asList(item["when"]) {
		branch, _ := asMap(rawWhen)
		if branch == nil {
			continue
		}
		step.When = append(step.When, pageStepWhen{Input: stringValue(branch["input"]), Expr: stringValue(branch["expr"]), Goto: stringValue(branch["goto"])})
	}
	return step
}

// checkPageWidgets 校验 widget 注册、完整引用、字段/数据/状态/动作绑定。
func (c *Checker) checkPageWidgets(rel string, doc map[string]any, pi *pageInfo) {
	c.checkPageCopy(rel, pi)
	if len(pi.WidgetOrder) == 0 {
		c.rulef("page-structure", "%s: ui.body must not be empty", rel)
		return
	}
	if pi.WidgetDepthExceeded {
		c.rulef("page-structure", "%s: widget nesting exceeds %d levels", rel, pages.MaxWidgetDepth)
	}
	seenWidget := map[string]bool{}
	for _, id := range pi.WidgetOrder {
		if seenWidget[id] {
			c.rulef("page-structure", "%s: duplicate widget id %s", rel, id)
		}
		seenWidget[id] = true
	}
	actionBind := map[string]int{}
	lifecycleBind := map[string]int{}
	guarded := map[string]bool{}
	refreshed := map[string]bool{}
	paginationCount := 0

	initActions := c.checkPageInits(rel, pi)
	topicActions := map[string]string{}
	seenTopicConsumers := map[string]string{}
	for _, topic := range pi.Topics {
		if prev, ok := seenTopicConsumers[topic.Consumer]; ok && topic.Consumer != "" {
			c.rulef("page-topics", "%s: duplicate topic consumer %s for %s and %s", rel, topic.Consumer, prev, topic.ID)
		} else if topic.Consumer != "" {
			seenTopicConsumers[topic.Consumer] = topic.ID
		}
		pageID, action, ok := splitPageAction(topic.Consumer)
		if !ok || pageID != pi.ID {
			c.rulef("page-topics", "%s: topic %s consumer %s must be a full action ID of this page", rel, topic.ID, topic.Consumer)
			continue
		}
		if _, ok := pi.Actions[action]; !ok {
			c.rulef("page-topics", "%s: topic %s consumer action %s is not declared", rel, topic.ID, action)
			continue
		}
		registered := c.loadTopics()[topic.ID]
		if registered == nil {
			c.rulef("page-topics", "%s: topic %s is not declared in feature.topics", rel, topic.ID)
			continue
		}
		expected := pi.ID + ".actions." + action
		if !containsString(registered.Subscribers, expected) {
			c.rulef("page-topics", "%s: topic %s subscriber must be %s", rel, topic.ID, expected)
		}
		topicActions[action] = topic.ID
	}

	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		where := fmt.Sprintf("%s.ui.%s", rel, id)
		ref := piWidgetRef(id, w)
		_, name, variants, ok := c.resolveWidgetSelection(ref)
		if !ok {
			c.rulef("page-widget-ref", "%s: widget %s is not a valid full reference", where, id)
		} else if !strings.HasPrefix(ref, "_widgets.") {
			c.rulef("page-widget-ref", "%s: widget %s must start with _widgets.", where, id)
		} else {
			w.Group = c.widgetGroup[name]
			w.Widget = name
			w.Variants = variants
			pi.Widgets[id] = w
			if !c.pageWidgetUsable(name) {
				c.rulef("page-renderer", "%s: widget %s is not a renderable page widget", where, name)
			}
		}
		if w.Nested != (w.Container != nil) {
			c.rulef("page-structure", "%s: widget %s must declare container and children together", where, id)
		}
		if w.Container != nil {
			seen := map[string]bool{}
			for _, entry := range w.Container.Items {
				if entry.ID == "" {
					c.rulef("page-structure", "%s: widget %s container items require id", where, id)
				}
				if entry.Layout == "" {
					c.rulef("page-structure", "%s: widget %s container item %s requires layout", where, id, entry.ID)
				}
				if seen[entry.ID] {
					c.rulef("page-structure", "%s: widget %s container repeats %s", where, id, entry.ID)
				}
				seen[entry.ID] = true
			}
			for _, childID := range w.ChildIDs {
				if !seen[childID] {
					c.rulef("page-structure", "%s: widget %s container is missing child %s", where, id, childID)
				}
			}
			for childID := range seen {
				found := false
				for _, id := range w.ChildIDs {
					if id == childID {
						found = true
						break
					}
				}
				if !found {
					c.rulef("page-structure", "%s: widget %s container lists unknown child %s", where, id, childID)
				}
			}
		}
		if w.Visible != "" {
			c.checkPageGuard(rel, where+".visible", w.Visible, "visible", pi)
			if pageID, action, ok := splitPageAction(w.Visible); ok && pageID == pi.ID {
				guarded[action] = true
			}
		}
		for _, entry := range []struct {
			where   string
			ref     string
			binding bool
		}{
			{where + ".on_created", w.OnCreated, true},
			{where + ".on_destroyed", w.OnDestroyed, true},
			{where + ".on_refreshed", w.OnRefreshed, false},
		} {
			if entry.ref == "" {
				continue
			}
			action, ok := c.checkPageActionRef(rel, entry.where, entry.ref, pi)
			if !ok {
				continue
			}
			if entry.binding {
				lifecycleBind[action]++
			} else {
				refreshed[action] = true
			}
		}
		for _, trigger := range w.Triggers {
			if strings.TrimSpace(trigger.Summary) == "" {
				c.rulef("page-widget-binding", "%s: trigger %s requires summary", where, trigger.Event)
			}
			pageID, action, ok := splitPageAction(trigger.Action)
			if !ok || pageID != pi.ID {
				c.rulef("page-widget-binding", "%s: trigger %s action %s must be a full action ID of this page", where, trigger.Event, trigger.Action)
				continue
			}
			if _, exists := pi.Actions[action]; !exists {
				c.rulef("page-widget-binding", "%s: trigger %s binds unknown action %s", where, trigger.Event, action)
				continue
			}
			if spec, registered := c.widgetRegistry[w.Widget]; registered && !spec.Triggers[trigger.Event] {
				c.rulef("page-widget-binding", "%s: trigger %s is not declared by widget %s", where, trigger.Event, w.Widget)
			}
			actionBind[action]++
			if trigger.Enable != "" {
				c.checkPageGuard(rel, where+".trigger."+trigger.Event+".enable", trigger.Enable, "enabled", pi)
				if pageID, enabledAction, ok := splitPageAction(trigger.Enable); ok && pageID == pi.ID {
					guarded[enabledAction] = true
				}
			}
		}

		c.checkWidgetProps(rel, where, w, pi)

		switch w.Widget {
		case "form":
			if w.triggerAction("click") == "" {
				c.rulef("page-widget-shape", "%s: form requires click trigger", where)
			}
			if len(w.Props) == 0 || len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: form requires props fields", where)
			}
		case "table":
			if len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: table requires props fields", where)
			}
		case "detail", "timeline":
			if len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: %s requires props fields", where, w.Widget)
			}
		case "chart":
			if len(w.Fields) < 2 {
				c.rulef("page-widget-shape", "%s: chart requires at least two props fields (x then series)", where)
			}
		case "pagination":
			paginationCount++
			if len(w.Props) != 1 || w.Props[0].Bind == "" {
				c.rulef("page-widget-shape", "%s: pagination requires exactly one bound props entry", where)
			}
		case "field":
			if len(w.Props) != 1 {
				c.rulef("page-widget-shape", "%s: field widget requires exactly one props entry", where)
			}
		case "text":
			if len(w.Props) != 1 {
				c.rulef("page-widget-shape", "%s: text widget requires exactly one props entry", where)
			}
		case "button", "toggle":
			if len(w.Triggers) == 0 {
				c.rulef("page-widget-shape", "%s: %s requires a trigger binding", where, w.Widget)
			}
		}
	}

	for name := range pi.Actions {
		triggerBound := actionBind[name]
		initBound := initActions[name]
		topicBound := topicActions[name] != ""
		lifecycle := lifecycleBind[name]
		bindings := 0
		if triggerBound > 1 {
			c.rulef("page-widget-binding", "%s: action %s must be bound by at most one trigger, got %d", rel, name, triggerBound)
		}
		if triggerBound > 0 {
			bindings++
		}
		if initBound {
			bindings++
		}
		if topicBound {
			bindings++
		}
		if lifecycle > 1 {
			c.rulef("page-widget-binding", "%s: action %s must be bound by at most one lifecycle hook, got %d", rel, name, lifecycle)
		}
		if lifecycle > 0 {
			bindings++
		}
		if bindings == 0 && !guarded[name] && !refreshed[name] {
			c.rulef("page-widget-binding", "%s: action %s must be bound by exactly one trigger, info.inits, topic consumer or on_created/on_destroyed hook, or referenced by visible/enable/on_refreshed", rel, name)
		} else if bindings > 1 {
			c.rulef("page-widget-binding", "%s: action %s is bound by more than one trigger/inits/topic/lifecycle", rel, name)
		}
		c.checkActionParamsConsumed(rel, name, pi.Actions[name], pi)
	}
	if paginationCount > 1 {
		c.rulef("page-widget-shape", "%s: at most one pagination widget is supported, got %d", rel, paginationCount)
	}
	for field := range pi.FormFields {
		if !actionConsumesFormField(pi, field) {
			c.rulef("page-field-refs", "%s: form field %s is not consumed by any operations step", rel, field)
		}
	}
	c.checkPageSources(rel, pi)
}

// checkPageInits 校验 info.inits 是完整动作引用，且 init 动作声明了全部页面参数。
// 返回被 inits 绑定的动作名集合。
func (c *Checker) checkPageInits(rel string, pi *pageInfo) map[string]bool {
	initActions := map[string]bool{}
	pageParams := map[string]string{}
	pageParamRequired := map[string]bool{}
	for signature, params := range pi.Params {
		for name, typ := range params {
			if _, exists := pageParams[name]; !exists {
				pageParams[name] = typ
				pageParamRequired[name] = pi.ParamRequired[signature][name]
			}
		}
	}
	for _, ref := range pi.InitRefs {
		pageID, name, ok := splitPageAction(ref)
		if !ok || pageID != pi.ID {
			c.rulef("page-structure", "%s: info.inits %s must be a full action ID of this page", rel, ref)
			continue
		}
		action, ok := pi.Actions[name]
		if !ok {
			c.rulef("page-structure", "%s: info.inits action %s is not declared", rel, name)
			continue
		}
		initActions[name] = true
		where := fmt.Sprintf("%s.info.inits.%s", rel, name)
		for param, typ := range pageParams {
			declared := actionParamByID(action, param)
			if declared == nil {
				c.rulef("page-structure", "%s: init action must declare page param %s", where, param)
				continue
			}
			if typ != "" && declared.Type != "" && !c.pageTypeCompatible(declared.Type, typ) {
				c.rulef("page-structure", "%s: param %s type %s does not match page param type %s", where, param, declared.Type, typ)
			}
			if pageParamRequired[param] && !declared.Required {
				c.rulef("page-structure", "%s: param %s must be required because the page param is required", where, param)
			}
		}
	}
	return initActions
}

// checkPageActionRef 校验动作引用属于本页且动作存在。
func (c *Checker) checkPageActionRef(rel, where, ref string, pi *pageInfo) (string, bool) {
	pageID, action, ok := splitPageAction(ref)
	if !ok || pageID != pi.ID {
		c.rulef("page-widget-binding", "%s: %s must be a full action ID of this page", rel, where)
		return "", false
	}
	if _, exists := pi.Actions[action]; !exists {
		c.rulef("page-widget-binding", "%s: %s references unknown action %s", rel, where, action)
		return "", false
	}
	return action, true
}

// checkPageGuard 校验 visible/enable 守卫动作声明了对应的 boolean return。
func (c *Checker) checkPageGuard(rel, where, ref, returnID string, pi *pageInfo) {
	action, ok := c.checkPageActionRef(rel, where, ref, pi)
	if !ok {
		return
	}
	for _, ret := range pi.Actions[action].Returns {
		if ret.ID == returnID {
			if !c.pageTypeCompatible(ret.Type, "_types.basics.boolean") {
				c.rulef("page-widget-binding", "%s: guard action %s return %s must be boolean", rel, action, returnID)
			}
			return
		}
	}
	c.rulef("page-widget-binding", "%s: guard action %s must declare a boolean return named %s", rel, action, returnID)
}

// checkWidgetProps 校验 widget props 的结构、来源、字段与敏感级别。
func (c *Checker) checkWidgetProps(rel, where string, w pageWidgetInfo, pi *pageInfo) {
	seenBinds := map[string]bool{}
	seenFields := map[string]bool{}
	for i, prop := range w.Props {
		if prop.Bind == "" {
			c.rulef("page-widget-shape", "%s: props[%d] must declare bind", where, i)
			continue
		}
		if prop.Bind == "info" {
			if prop.Type == "" {
				c.rulef("page-widget-binds", "%s: props[%d] bind info requires type", where, i)
			} else if !c.pageTypeCompatible(prop.Type, "_types.structures.object") {
				c.rulef("page-widget-binds", "%s: props[%d] info type %s must be object", where, i, prop.Type)
			}
			for _, field := range prop.Fields {
				if field.Name != "name" && field.Name != "summary" {
					c.rulef("page-widget-binds", "%s: props[%d] info binding field %s must be name or summary", where, i, field.Name)
				}
				if field.Type != "" && !c.pageTypeCompatible(field.Type, "_types.basics.string") {
					c.rulef("page-widget-binds", "%s: props[%d] info field %s type must be string", where, i, field.Name)
				}
				if field.Expr != "" {
					if err := validateFieldExpr(field.Expr, setOf(w.Fields)); err != nil {
						c.rulef("page-params", "%s: props field %s expr %q %s", where, field.Name, field.Expr, err)
					}
				}
			}
			continue
		}
		if seenBinds[prop.Bind] {
			c.rulef("page-widget-shape", "%s: duplicate props bind %s", where, prop.Bind)
		}
		seenBinds[prop.Bind] = true
		if _, ok := pi.Sources[prop.Bind]; !ok {
			c.rulef("page-widget-binds", "%s: props[%d] source %s is not declared", where, i, prop.Bind)
			continue
		}
		if prop.Type == "" {
			c.rulef("page-widget-shape", "%s: props[%d] bind %s requires type", where, i, prop.Bind)
		}
		if len(prop.Fields) == 0 {
			c.rulef("page-widget-shape", "%s: props[%d] bind %s requires fields", where, i, prop.Bind)
		}
		root := c.pageSourceRootType(prop.Bind, pi)
		if root != "" && prop.Type != "" && !c.pageTypeCompatible(prop.Type, root) {
			c.rulef("page-widget-binds", "%s: props[%d] type %s does not match source %s type %s", where, i, prop.Type, prop.Bind, root)
		}
		allowed := c.pageSourceFieldSensitivity(prop.Bind, pi)
		types := c.pageSourceFieldTypes(prop.Bind, pi)
		nullables := c.pageSourceFieldNullable(prop.Bind, pi)
		for j, field := range prop.Fields {
			if field.Name == "" || field.Type == "" {
				c.rulef("page-widget-binds", "%s: props[%d].fields[%d] requires name and type", where, i, j)
				continue
			}
			if seenFields[field.Name] {
				c.rulef("page-widget-shape", "%s: props field %s is declared more than once in this widget", where, field.Name)
			}
			seenFields[field.Name] = true
			if field.Edit {
				pi.FormFields[field.Name] = true
			}
			sensitivity, known := allowed[field.Name]
			if !known {
				c.rulef("page-widget-binds", "%s: props field %s is not in source %s", where, field.Name, prop.Bind)
			} else if expected := strings.TrimPrefix(types[field.Name], "*"); expected != "" && field.Type != "" && !c.pageTypeCompatible(field.Type, expected) {
				c.rulef("page-widget-binds", "%s: props field %s type %s does not match source field type %s", where, field.Name, field.Type, expected)
			}
			if nullable, known := nullables[field.Name]; known && nullable && !field.Nullable {
				c.rulef("page-widget-binds", "%s: props field %s is not nullable but source field is nullable", where, field.Name)
			}
			c.checkDefaultType(where+"."+field.Name, field.Default, field.Type)
			if field.HasDefault {
				c.checkDefaultNullable(where+"."+field.Name, field.Default, field.Nullable)
			}
			if sensitivity == sensitivitySecret {
				if !field.Secret {
					c.rulef("page-field-sensitivity", "%s: secret field %s must declare secret: true", where, field.Name)
				}
				if !field.Edit {
					c.rulef("page-field-sensitivity", "%s: display widget must not bind secret field %s", where, field.Name)
				}
			}
			if field.Expr != "" {
				if err := validateFieldExpr(field.Expr, setOf(w.Fields)); err != nil {
					c.rulef("page-params", "%s: props field %s expr %q %s", where, field.Name, field.Expr, err)
				}
			}
		}
	}
}

// pageSourceRootType 返回 source 的根类型；多个 action 类型必须一致。
func (c *Checker) pageSourceRootType(key string, pi *pageInfo) string {
	source, ok := pi.Sources[key]
	if !ok {
		return ""
	}
	root := ""
	for _, binding := range source.Actions {
		_, actionName, ok := splitPageAction(binding.Action)
		if !ok {
			continue
		}
		action, ok := pi.Actions[actionName]
		if !ok {
			continue
		}
		typ := "_types.structures.object"
		switch binding.From {
		case "returns":
			if ret := actionReturnByID(action, binding.Field); ret != nil {
				typ = ret.Type
			}
		case "params":
			if binding.Field != "" {
				if param := actionParamByID(action, binding.Field); param != nil {
					typ = param.Type
				}
			} else {
				typ = "_types.structures.object"
			}
		}
		if typ == "" {
			continue
		}
		if root == "" {
			root = typ
		} else if !c.pageTypeCompatible(root, typ) && !c.pageTypeCompatible(typ, root) {
			c.rulef("page-widget-binds", "%s: source %s action bindings have incompatible types %s and %s", pi.ID, key, root, typ)
			return ""
		}
	}
	return root
}

// checkPageStepInputDefault 校验 step.input.default 与可解析的来源类型兼容。
func (c *Checker) checkPageStepInputDefault(where string, in pageStepInput, pi *pageInfo, actionName string, steps []pageStepInfo, from int) {
	if in.Default == nil || in.Value == "" {
		return
	}
	if typ := c.pageStepInputType(in, pi, actionName, steps, from); typ != "" {
		c.checkDefaultType(where+"."+in.ID, in.Default, typ)
	}
}

// checkPageStepInputSource 校验 step.input.value 的根引用在可解析范围内真实存在。
func (c *Checker) checkPageStepInputSource(where string, in pageStepInput, pi *pageInfo, actionName string) {
	switch {
	case strings.HasPrefix(in.Value, "params."):
		name := strings.TrimPrefix(in.Value, "params.")
		if i := strings.IndexByte(name, '.'); i >= 0 {
			name = name[:i]
		}
		if name == "access_token" {
			return
		}
		if !actionParamDeclared(pi.Actions[actionName], name) {
			c.rulef("page-action-steps", "%s: input %s references unknown action param %s", where, in.ID, name)
		}
	case strings.HasPrefix(in.Value, "feature.pages."):
		if pageID, sig, name, ok := splitPageInfoParam(in.Value); ok {
			if pageID != pi.ID {
				c.rulef("page-action-steps", "%s: input %s value %s must reference this page", where, in.ID, in.Value)
				return
			}
			if _, ok := pi.Params[sig][name]; !ok {
				c.rulef("page-action-steps", "%s: input %s references unknown page param %s.%s", where, in.ID, sig, name)
			}
			return
		}
		pageID, action, stepID, outID, _, ok := splitPageStepOutput(in.Value)
		if !ok || pageID != pi.ID {
			c.rulef("page-action-steps", "%s: input %s value %s must be a full path in this page", where, in.ID, in.Value)
			return
		}
		targetAction, ok := pi.Actions[action]
		if !ok {
			c.rulef("page-action-steps", "%s: input %s references unknown action %s", where, in.ID, action)
			return
		}
		found := false
		for _, step := range targetAction.Steps {
			if step.ID != stepID {
				continue
			}
			for _, out := range step.Output {
				if out.ID == outID {
					found = true
				}
			}
		}
		if !found {
			c.rulef("page-action-steps", "%s: input %s references unknown output %s of step %s", where, in.ID, outID, stepID)
		}
	}
}

// pageStepInputType 解析 step.input.value 的来源类型；无法静态解析时返回空串。
func (c *Checker) pageStepInputType(in pageStepInput, pi *pageInfo, actionName string, steps []pageStepInfo, from int) string {
	switch {
	case strings.HasPrefix(in.Value, "params."):
		name := strings.TrimPrefix(in.Value, "params.")
		if i := strings.IndexByte(name, '.'); i >= 0 {
			name = name[:i]
		}
		for _, param := range pi.Actions[actionName].Params {
			if param.ID == name {
				return param.Type
			}
		}
	case strings.HasPrefix(in.Value, "feature.pages."):
		if pageID, sig, name, ok := splitPageInfoParam(in.Value); ok && pageID == pi.ID {
			return pi.Params[sig][name]
		}
		out, path, ok := pageStepOutputByRef(pi, actionName, in.Value, steps, from)
		if !ok {
			return ""
		}
		if path == "" {
			return out.Type
		}
		if resolved, err := c.flowPathType(out.Type, path); err == nil {
			return resolved
		}
	}
	return ""
}

// pageStepInputNullable 解析 step.input 来源的 nullable；未知来源返回 known=false。
func (c *Checker) pageStepInputNullable(in pageStepInput, pi *pageInfo, actionName string, steps []pageStepInfo, from int) (bool, bool) {
	switch {
	case strings.HasPrefix(in.Value, "params."):
		root := strings.TrimPrefix(in.Value, "params.")
		if i := strings.IndexAny(root, ".["); i >= 0 {
			root = root[:i]
		}
		if param := actionParamByID(pi.Actions[actionName], root); param != nil {
			return param.Nullable, true
		}
	case strings.HasPrefix(in.Value, "feature.pages."):
		if pageID, sig, name, ok := splitPageInfoParam(in.Value); ok && pageID == pi.ID {
			return !pi.ParamRequired[sig][name], true
		}
		out, _, ok := pageStepOutputByRef(pi, actionName, in.Value, steps, from)
		if ok {
			return out.Nullable, true
		}
	}
	return false, false
}

// checkActionParamsConsumed 校验动作参数被 source[from=params] 或 step.input 消费。
func (c *Checker) checkActionParamsConsumed(rel, name string, action pageActionInfo, pi *pageInfo) {
	for _, param := range action.Params {
		consumed := false
		for _, source := range pi.Sources {
			for _, binding := range source.Actions {
				_, actionName, ok := splitPageAction(binding.Action)
				if !ok || actionName != name || binding.From != "params" {
					continue
				}
				if binding.Field == "" || binding.Field == param.ID {
					consumed = true
				}
			}
		}
		if !consumed {
			for _, step := range action.Steps {
				for _, input := range step.Input {
					if input.Value == "params."+param.ID || strings.HasPrefix(input.Value, "params."+param.ID+".") {
						consumed = true
					}
				}
			}
		}
		if !consumed {
			for _, topic := range pi.Topics {
				if topic.Consumer == pi.ID+".actions."+name {
					consumed = true
				}
			}
		}
		if !consumed {
			c.rulef("page-field-binding", "%s: action %s param %s is not consumed by a source or step.input", rel, name, param.ID)
		}
	}
}

// actionReturnByID 返回动作签名中的一项。
func actionReturnByID(action pageActionInfo, id string) *pageActionReturn {
	for i := range action.Returns {
		if action.Returns[i].ID == id {
			return &action.Returns[i]
		}
	}
	return nil
}

// actionParamByID 返回动作入参签名中的一项。
func actionParamByID(action pageActionInfo, id string) *pageActionParam {
	for i := range action.Params {
		if action.Params[i].ID == id {
			return &action.Params[i]
		}
	}
	return nil
}

// actionReturnDeclared 判断动作是否声明了某个 return。
func actionReturnDeclared(action pageActionInfo, id string) bool {
	return actionReturnByID(action, id) != nil
}

// actionReturnProduced 判断动作的某个 return 是否由 step.output 产生。
func actionReturnProduced(action pageActionInfo, id string) bool {
	ret := actionReturnByID(action, id)
	if ret == nil || ret.Value == "" {
		return false
	}
	_, _, stepID, outID, _, ok := splitPageStepOutput(ret.Value)
	if !ok {
		return false
	}
	for _, step := range action.Steps {
		if step.ID != stepID {
			continue
		}
		for _, output := range step.Output {
			if output.ID == outID {
				return true
			}
		}
	}
	return false
}

// actionParamDeclared 判断动作是否声明了某个 param。
func actionParamDeclared(action pageActionInfo, id string) bool {
	return actionParamByID(action, id) != nil
}

// validateFieldExpr 校验 props field 计算表达式的词法与字段引用。
func validateFieldExpr(expr string, fields map[string]bool) error {
	tokens, err := tokenizeFieldExpr(expr)
	if err != nil {
		return err
	}
	depth := 0
	prevOperand := false
	for _, token := range tokens {
		switch token {
		case "(":
			depth++
			prevOperand = false
		case ")":
			depth--
			if depth < 0 {
				return fmt.Errorf("has unbalanced parentheses")
			}
			prevOperand = true
		case "!", "-":
			prevOperand = false
		case "+", "*", "/", "%", "==", "!=", ">", ">=", "<", "<=", "&&", "||":
			if !prevOperand {
				return fmt.Errorf("operator %s has no left operand", token)
			}
			prevOperand = false
		default:
			if prevOperand {
				return fmt.Errorf("operand %s is not separated by an operator", token)
			}
			if strings.HasPrefix(token, "field.") {
				name := strings.TrimPrefix(token, "field.")
				if !fields[name] {
					return fmt.Errorf("references unknown field %s", name)
				}
			} else if token != "value" && token != "true" && token != "false" && token != "null" &&
				!regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`).MatchString(token) &&
				!(strings.HasPrefix(token, "\"") && strings.HasSuffix(token, "\"")) &&
				!(strings.HasPrefix(token, "'") && strings.HasSuffix(token, "'")) {
				return fmt.Errorf("unknown identifier %s", token)
			}
			prevOperand = true
		}
	}
	if depth != 0 {
		return fmt.Errorf("has unbalanced parentheses")
	}
	if !prevOperand {
		return fmt.Errorf("must end with an operand")
	}
	return nil
}

// tokenizeFieldExpr 把 props field 表达式切成 token；空白忽略。
func tokenizeFieldExpr(expr string) ([]string, error) {
	pattern := regexp.MustCompile(`^\s*(field\.[a-zA-Z0-9_]+|[a-zA-Z_][a-zA-Z0-9_]*|-?[0-9]+(?:\.[0-9]+)?|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|==|!=|>=|<=|&&|\|\||[+\-*/%<>!()])`)
	var tokens []string
	rest := expr
	for strings.TrimSpace(rest) != "" {
		match := pattern.FindStringSubmatch(rest)
		if match == nil {
			return nil, fmt.Errorf("contains invalid token near %q", strings.TrimSpace(rest))
		}
		token := strings.TrimSpace(match[1])
		tokens = append(tokens, token)
		rest = rest[len(match[0]):]
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("must not be empty")
	}
	return tokens, nil
}

func (c *Checker) checkPageSources(rel string, pi *pageInfo) {
	bound := map[string]map[string]bool{}
	boundFields := map[string]map[string]bool{}
	for _, id := range pi.WidgetOrder {
		for _, prop := range pi.Widgets[id].Props {
			if prop.Bind == "" || prop.Bind == "info" {
				continue
			}
			if bound[prop.Bind] == nil {
				bound[prop.Bind] = map[string]bool{}
				boundFields[prop.Bind] = map[string]bool{}
			}
			bound[prop.Bind][pi.WidgetPaths[id]] = true
			for _, field := range prop.Fields {
				boundFields[prop.Bind][field.Name] = true
			}
		}
	}
	for key, source := range pi.Sources {
		if len(source.Actions) == 0 {
			c.rulef("page-field-binding", "%s: source %s requires at least one action binding", rel, key)
		}
		want := map[string]bool{}
		for _, widgetPath := range source.Widgets {
			want[widgetPath] = true
			widgetID := pathWidgetID(widgetPath)
			if widgetID == "" || pi.WidgetPaths[widgetID] != widgetPath {
				c.rulef("page-widget-binds", "%s: source %s.widgets entry %s is not a complete ui path", rel, key, widgetPath)
			}
		}
		for widgetPath := range bound[key] {
			if !want[widgetPath] {
				c.rulef("page-widget-binds", "%s: widget %s binds source %s but source.widgets does not list it", rel, widgetPath, key)
			}
		}
		for widgetPath := range want {
			if !bound[key][widgetPath] {
				c.rulef("page-widget-binds", "%s: source %s.widgets lists %s but the widget does not bind the source", rel, key, widgetPath)
			}
		}
		if len(want) == 0 {
			c.rulef("page-field-binding", "%s: source %s is not bound by any widget", rel, key)
		}
		for _, action := range source.Actions {
			pageID, name, ok := splitPageAction(action.Action)
			if !ok || pageID != pi.ID {
				c.rulef("page-field-binding", "%s: source %s action %s must be a full action ID of this page", rel, key, action.Action)
				continue
			}
			if _, exists := pi.Actions[name]; !exists {
				c.rulef("page-field-binding", "%s: source %s references unknown action %s", rel, key, name)
			}
			switch action.From {
			case "returns":
				if action.Field == "" {
					c.rulef("page-widget-binds", "%s: source %s returns binding requires field", rel, key)
				} else if !actionReturnDeclared(pi.Actions[name], action.Field) {
					c.rulef("page-widget-binds", "%s: source %s action %s has no return %s", rel, key, name, action.Field)
				} else if !actionReturnProduced(pi.Actions[name], action.Field) {
					c.rulef("page-widget-binds", "%s: source %s return %s of action %s is not produced by any step.output", rel, key, action.Field, name)
				}
			case "params":
				if action.Field != "" && !actionParamDeclared(pi.Actions[name], action.Field) {
					c.rulef("page-widget-binds", "%s: source %s action %s has no param %s", rel, key, name, action.Field)
				}
				if action.Field == "" {
					for _, param := range pi.Actions[name].Params {
						if !param.Required {
							continue
						}
						if !boundFields[key][param.ID] {
							c.rulef("page-widget-binds", "%s: source %s from=params must cover action param %s", rel, key, param.ID)
						}
					}
				}
			default:
				c.rulef("page-widget-binds", "%s: source %s action %s from must be params or returns", rel, key, action.Action)
			}
		}
	}
	for key := range bound {
		if _, ok := pi.Sources[key]; !ok && key != "info" {
			c.rulef("page-widget-binds", "%s: widget props.bind %s is not declared in sources", rel, key)
		}
	}
}

func pathWidgetID(path string) string {
	if idx := strings.Index(path, ".ui."); idx >= 0 {
		path = path[idx+1:]
	}
	parts := strings.Split(path, ".")
	if len(parts) < 3 || parts[0] != "ui" {
		return ""
	}
	for i := 3; i < len(parts); i += 2 {
		if parts[i] != "children" {
			return ""
		}
	}
	return parts[len(parts)-1]
}

// piWidgetRef 返回 widget 的原始完整引用；解析后 Widget 已被拆成 base 名，需从 Group/Variants 还原。
func piWidgetRef(id string, w pageWidgetInfo) string {
	if w.Ref != "" {
		return w.Ref
	}
	if w.Group == "" {
		return w.Widget
	}
	ref := w.Group + "." + w.Widget + ".variants"
	names := make([]string, 0, len(w.Variants))
	for name, value := range w.Variants {
		if value != "" {
			names = append(names, value)
		} else {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		ref += "." + name
	}
	return ref
}

// checkPageClients 校验页面文件头 owner_client 是已登记 client。
func (c *Checker) checkPageClients(rel string, pi *pageInfo) {
	registered := c.clientSet()
	if len(registered) == 0 || pi.OwnerClient == "" {
		return
	}
	client, ok := clientName(pi.OwnerClient)
	if !ok {
		c.rulef("page-structure", "%s: owner_client %s must be a full platform.registry.clients.<name> ID", rel, pi.OwnerClient)
		return
	}
	if !registered[client] {
		c.rulef("page-structure", "%s: owner_client %s must be a registered platform client", rel, pi.OwnerClient)
	}
}

var pageMechanicalCopy = regexp.MustCompile(`^(字段|字段展示|显示|展示)[：:]`)

// checkPageCopy 拒绝机械翻译：widget summary / 字段 description 不得等于 id/类型或使用"字段展示："前缀。
func (c *Checker) checkPageCopy(rel string, pi *pageInfo) {
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		summary := strings.TrimSpace(w.Summary)
		if summary == "" || summary == w.ID || pageMechanicalCopy.MatchString(summary) {
			c.rulef("page-copy", "%s: widget %s summary must be business copy, got %q", rel, id, w.Summary)
		}
		for _, prop := range w.Props {
			for _, field := range prop.Fields {
				desc := strings.TrimSpace(field.Description)
				if desc == "" || desc == field.Name || desc == field.Type || pageMechanicalCopy.MatchString(desc) {
					c.rulef("page-copy", "%s: widget %s field %s description must be business copy, got %q", rel, id, field.Name, field.Description)
				}
			}
		}
	}
}

// checkPagePageParams 校验 route 页 params 与路由参数一致，非 route 页签名必须被实际使用。
func (c *Checker) checkPagePageParams(rel string, doc map[string]any, pi *pageInfo) {
	info, _ := asMap(doc["info"])
	for _, section := range []struct{ name string }{
		{"params"},
		{"returns"},
	} {
		for key, raw := range asMapValue(info[section.name]) {
			seen := map[string]bool{}
			for _, item := range asList(raw) {
				m, _ := asMap(item)
				id := stringValue(m["id"])
				if id == "" {
					continue
				}
				if seen[id] {
					if section.name == "params" {
						c.rulef("page-structure", "%s: info.params.%s repeats %s", rel, key, id)
					} else {
						c.rulef("page-returns", "%s: info.returns.%s repeats %s", rel, key, id)
					}
				}
				seen[id] = true
			}
		}
	}
	if pi.IsRoute {
		if len(pi.Returns) > 0 {
			c.rulef("page-returns", "%s: route page must not declare info.returns", rel)
		}
		routePath := c.pageRoutePath(pi.ID)
		expected := pathTemplateParams(routePath)
		if len(pi.Params) > 1 {
			c.rulef("page-structure", "%s: route page must declare at most one info.params signature", rel)
			return
		}
		if len(expected) > 0 && len(pi.Params) != 1 {
			c.rulef("page-structure", "%s: route page with path parameters must declare exactly one info.params signature", rel)
			return
		}
		for key, params := range pi.Params {
			for name := range expected {
				if _, ok := params[name]; !ok {
					c.rulef("page-structure", "%s: info.params missing parameter %s", rel, name)
					continue
				}
				if !pi.ParamRequired[key][name] {
					c.rulef("page-structure", "%s: route parameter %s must be required", rel, name)
				}
			}
			for name := range params {
				if !expected[name] {
					c.rulef("page-structure", "%s: info.params.%s is not a route parameter of %s", rel, name, routePath)
				}
			}
		}
		return
	}
	for key := range pi.Params {
		if !pi.ParamsUsed[key] {
			c.rulef("page-structure", "%s: info.params.%s is not used by any navigation", rel, key)
		}
	}
	for key := range pi.Returns {
		if !pi.ReturnsUsed[key] {
			c.rulef("page-returns", "%s: info.returns.%s is not produced by any close_self", rel, key)
		}
	}
	if len(pi.Returns) > 0 {
		produced := map[string]bool{}
		for _, action := range pi.Actions {
			for _, step := range action.Steps {
				if step.Kind != "views" || step.Views.Kind != "close_self" {
					continue
				}
				for _, output := range step.Output {
					produced[output.ID] = true
				}
			}
		}
		for _, signature := range pi.Returns {
			for name := range signature {
				if !produced[name] {
					c.rulef("page-returns", "%s: return %s is not produced by any close_self output", rel, name)
				}
			}
		}
	}
}

// checkPageRefs 校验 info.routes：entry 是进入 step 或 * / index，exit 是 close_self step 或 index。
func (c *Checker) checkPageRefs(rel string, pi *pageInfo) {
	notFound := c.notFoundPageID()
	routes, _ := asMap(pi.InfoDoc["routes"])
	listedEntry := map[string]map[string]bool{}
	seenInbound := map[string]bool{}
	entryStar := 0
	for _, raw := range asList(routes["entry"]) {
		ref, _ := asMap(raw)
		actionRef := stringValue(ref["action"])
		value := stringValue(ref["value"])
		if actionRef == "" {
			c.rulef("page-refs", "%s: routes.entry requires non-empty action", rel)
			continue
		}
		entryKey := actionRef + "\x00" + value
		if seenInbound[entryKey] {
			c.rulef("page-refs", "%s: duplicate entry %s", rel, actionRef)
		}
		seenInbound[entryKey] = true
		switch actionRef {
		case "*":
			entryStar++
			if pi.ID != notFound {
				c.rulef("page-refs", "%s: entry * is only allowed for the declared not_found page", rel)
			}
			if value != "" {
				c.rulef("page-refs", "%s: entry * must not declare value", rel)
			}
			continue
		case "index":
			if value != "" {
				c.rulef("page-refs", "%s: entry index must not declare value", rel)
			}
			continue
		}
		pageID, actionName, stepID, ok := splitPageActionStep(actionRef)
		if !ok {
			c.rulef("page-refs", "%s: entry action %s is not <page>.actions.<action>.steps.<step>", rel, actionRef)
			continue
		}
		source := c.pages[pageID]
		if source == nil {
			c.rulef("page-refs", "%s: entry action page %s does not exist", rel, pageID)
			continue
		}
		action, ok := source.Actions[actionName]
		if !ok {
			c.rulef("page-refs", "%s: entry action %s does not exist", rel, actionRef)
			continue
		}
		var step *pageStepInfo
		stepIndex := 0
		for i := range action.Steps {
			if action.Steps[i].ID == stepID {
				step = &action.Steps[i]
				stepIndex = i
				break
			}
		}
		if step == nil {
			c.rulef("page-refs", "%s: entry step %s does not exist", rel, actionRef)
			continue
		}
		if step.Kind != "views" ||
			!(step.Views.Kind == "open_page" && step.Views.Target == pi.ID) &&
				!(step.Views.Kind == "navigate" && c.pageForRoute(step.Views.Target) == pi) {
			c.rulef("page-refs", "%s: entry step %s does not jump to this page", rel, actionRef)
			continue
		}
		params, inputIDs, sig := pi.Params[value], stepInputIDs(step.Input), true
		if len(pi.Params) == 0 {
			params, sig = map[string]string{}, value == "" && len(step.Input) == 0
			if !sig {
				c.rulef("page-refs", "%s: page declares no params but entry step %s has inputs or value", rel, actionRef)
			}
		} else if myParams, ok := pi.Params[value]; ok {
			params = myParams
		} else {
			c.rulef("page-refs", "%s: routes.inbound value %s is not a params key", rel, value)
			sig = false
		}
		if !sig {
			continue
		}
		for _, input := range step.Input {
			if _, ok := params[input.ID]; !ok {
				c.rulef("page-refs", "%s: entry step %s input %s is not in params.%s", rel, actionRef, input.ID, value)
			}
			targetType := params[input.ID]
			if typ := c.pageStepInputType(input, source, actionName, action.Steps, stepIndex); typ != "" && targetType != "" && !c.pageTypeCompatible(typ, targetType) {
				c.rulef("page-refs", "%s: entry step %s input %s type %s does not match params.%s type %s", rel, actionRef, input.ID, typ, value, targetType)
			}
		}
		for name, required := range pi.ParamRequired[value] {
			if required && !inputIDs[name] {
				c.rulef("page-refs", "%s: entry step %s is missing required param %s.%s", rel, actionRef, value, name)
			}
		}
		if listedEntry[actionRef] == nil {
			listedEntry[actionRef] = map[string]bool{}
		}
		listedEntry[actionRef][value] = true
	}
	if pi.ID == notFound && entryStar != 1 {
		c.rulef("page-refs", "%s: not_found page must declare exactly one inbound *", rel)
	}
	outboundRefs := map[string]bool{}
	seenOutbound := map[string]bool{}
	for _, raw := range asList(routes["exit"]) {
		ref, _ := asMap(raw)
		if action := stringValue(ref["action"]); action != "" && action != "index" {
			outboundRefs[action] = true
		}
		actionRef := stringValue(ref["action"])
		value := stringValue(ref["value"])
		if actionRef == "" {
			c.rulef("page-refs", "%s: routes.exit requires non-empty action", rel)
			continue
		}
		entryKey := actionRef + "\x00" + value
		if seenOutbound[entryKey] {
			c.rulef("page-refs", "%s: duplicate exit %s", rel, actionRef)
		}
		seenOutbound[entryKey] = true
		if actionRef == "index" {
			if value != "" {
				c.rulef("page-refs", "%s: exit index must not declare value", rel)
			}
			continue
		}
		pageID, actionName, stepID, ok := splitPageActionStep(actionRef)
		if !ok {
			c.rulef("page-refs", "%s: exit action %s is not <page>.actions.<action>.steps.<step>", rel, actionRef)
			continue
		}
		if pageID != pi.ID {
			c.rulef("page-refs", "%s: exit action %s must exit this page", rel, actionRef)
			continue
		}
		action, ok := pi.Actions[actionName]
		if !ok {
			c.rulef("page-refs", "%s: exit action %s does not exist", rel, actionRef)
			continue
		}
		var step *pageStepInfo
		for i := range action.Steps {
			if action.Steps[i].ID == stepID {
				step = &action.Steps[i]
				break
			}
		}
		if step == nil {
			c.rulef("page-refs", "%s: exit step %s does not exist", rel, actionRef)
			continue
		}
		if step.Kind != "views" || step.Views.Kind != "close_self" {
			c.rulef("page-refs", "%s: exit step %s must be kind=views close_self", rel, actionRef)
			continue
		}
		if value == "" {
			if len(pi.Returns) > 0 || len(step.Output) > 0 {
				c.rulef("page-refs", "%s: exit step %s requires value when returns/output exist", rel, actionRef)
			}
			continue
		}
		returns, ok := pi.Returns[value]
		if !ok {
			c.rulef("page-refs", "%s: outbound value %s is not a returns key", rel, value)
			continue
		}
		for _, output := range step.Output {
			ret, ok := returns[output.ID]
			if !ok {
				c.rulef("page-refs", "%s: exit step %s output %s is not in returns.%s", rel, actionRef, output.ID, value)
				continue
			}
			if output.Type != "" && ret.Type != "" && !c.pageTypeCompatible(output.Type, ret.Type) {
				c.rulef("page-refs", "%s: exit step %s output %s type %s does not match returns %s type %s", rel, actionRef, output.ID, output.Type, value, ret.Type)
			}
		}
	}
	for actionName, action := range pi.Actions {
		for _, step := range action.Steps {
			if step.Kind != "views" || step.Views.Kind != "close_self" {
				continue
			}
			ref := pi.ID + ".actions." + actionName + ".steps." + step.ID
			if !outboundRefs[ref] {
				c.rulef("page-refs", "%s: close_self step %s must be listed in info.routes.exit", rel, ref)
			}
		}
	}
	for sourceID, source := range c.pages {
		for actionName, action := range source.Actions {
			for _, step := range action.Steps {
				if step.Kind != "views" {
					continue
				}
				opens := step.Views.Kind == "open_page" && step.Views.Target == pi.ID
				navigates := step.Views.Kind == "navigate" && c.pageForRoute(step.Views.Target) == pi
				if !opens && !navigates {
					continue
				}
				ref := sourceID + ".actions." + actionName + ".steps." + step.ID
				key, ok := selectPageParamSignature(pi, step.Input)
				if !ok {
					continue
				}
				if !listedEntry[ref][key] {
					c.rulef("page-refs", "%s: entry is missing step %s for params key %q", rel, ref, key)
				}
			}
		}
	}
	// 入边：任何页面的 nav 指向本页时，本页 entry 必须列出同一 action。
	for _, other := range c.pages {
		if other.ID == pi.ID {
			continue
		}
		otherRoutes, _ := asMap(other.InfoDoc["routes"])
		for _, rawNav := range asList(otherRoutes["nav"]) {
			nav, _ := asMap(rawNav)
			action := stringValue(nav["action"])
			if action == "" {
				continue
			}
			if targetPage := c.pageForRoute(stringValue(nav["target"])); targetPage != nil && targetPage.ID == pi.ID {
				if !pageEntryHasAction(pi, action) {
					c.rulef("page-refs", "%s: nav action %s from %s must list the same action in info.routes.entry", rel, action, other.ID)
				}
			}
		}
	}
	// nav ↔ 目标页 entry 双向：A.nav 跳到 B，B.entry 必须列出同一 action；反向也成立。
	navTargets := map[string]string{}
	for _, raw := range asList(routes["nav"]) {
		item, _ := asMap(raw)
		action := stringValue(item["action"])
		target := stringValue(item["target"])
		if action == "" || target == "" {
			continue
		}
		navTargets[action] = target
		targetPage := c.pageForRoute(target)
		if targetPage == nil {
			c.rulef("page-refs", "%s: nav action %s target %s is not a registered route", rel, action, target)
			continue
		}
		if targetPage.ID == pi.ID {
			c.rulef("page-refs", "%s: nav action %s must not target the current page", rel, action)
		}
		if !pageEntryHasAction(targetPage, action) {
			c.rulef("page-refs", "%s: nav action %s target page %s must list the same action in info.routes.entry", rel, action, targetPage.ID)
		}
	}
	for _, raw := range asList(routes["entry"]) {
		item, _ := asMap(raw)
		action := stringValue(item["action"])
		if action == "" || action == "*" || action == "index" {
			continue
		}
		pageID, actionName, stepID, ok := splitPageActionStep(action)
		if !ok {
			continue
		}
		source := c.pages[pageID]
		if source == nil {
			continue
		}
		srcAction, ok := source.Actions[actionName]
		if !ok {
			continue
		}
		srcRoutes, _ := asMap(source.InfoDoc["routes"])
		srcNav := map[string]string{}
		for _, rawNav := range asList(srcRoutes["nav"]) {
			nav, _ := asMap(rawNav)
			if a := stringValue(nav["action"]); a != "" {
				srcNav[a] = stringValue(nav["target"])
			}
		}
		for _, step := range srcAction.Steps {
			if step.ID != stepID || step.Kind != "views" || step.Views.Kind != "navigate" {
				continue
			}
			if target := srcNav[action]; target == "" || target != step.Views.Target {
				c.rulef("page-refs", "%s: entry action %s must have a matching nav entry in %s", rel, action, source.ID)
			}
			if targetPage := c.pageForRoute(step.Views.Target); targetPage == nil || targetPage.ID != pi.ID {
				c.rulef("page-refs", "%s: entry action %s target route %s does not resolve to this page", rel, action, step.Views.Target)
			}
		}
	}
	c.checkPageNavOverlay(rel, pi, routes)
}

func pageEntryHasAction(pi *pageInfo, action string) bool {
	routes, _ := asMap(pi.InfoDoc["routes"])
	for _, raw := range asList(routes["entry"]) {
		item, _ := asMap(raw)
		if stringValue(item["action"]) == action {
			return true
		}
	}
	return false
}

// checkPageNavOverlay 校验 info.routes.nav / overlay 与本页 views 步骤双向一致。
func (c *Checker) checkPageNavOverlay(rel string, pi *pageInfo, routes map[string]any) {
	type expectedRef struct{ action, target string }
	expectedNav := map[expectedRef]bool{}
	expectedOverlay := map[expectedRef]bool{}
	for actionName, action := range pi.Actions {
		for _, step := range action.Steps {
			if step.Kind != "views" {
				continue
			}
			ref := expectedRef{action: pi.ID + ".actions." + actionName + ".steps." + step.ID, target: step.Views.Target}
			switch step.Views.Kind {
			case "navigate":
				expectedNav[ref] = true
			case "open_page":
				expectedOverlay[ref] = true
			}
		}
	}
	for _, section := range []struct {
		key   string
		want  map[expectedRef]bool
		label string
	}{
		{"nav", expectedNav, "navigate"},
		{"overlay", expectedOverlay, "open_page"},
	} {
		seen := map[expectedRef]bool{}
		for _, raw := range asList(routes[section.key]) {
			item, _ := asMap(raw)
			ref := expectedRef{action: stringValue(item["action"]), target: stringValue(item["target"])}
			if ref.action == "" || ref.target == "" {
				c.rulef("page-refs", "%s: routes.%s requires action and target", rel, section.key)
				continue
			}
			if seen[ref] {
				c.rulef("page-refs", "%s: duplicate routes.%s entry %s", rel, section.key, ref.action)
			}
			seen[ref] = true
			if !section.want[ref] {
				c.rulef("page-refs", "%s: routes.%s entry %s -> %s is not a %s step of this page", rel, section.key, ref.action, ref.target, section.label)
			}
		}
		for ref := range section.want {
			if !seen[ref] {
				c.rulef("page-refs", "%s: routes.%s is missing %s -> %s", rel, section.key, ref.action, ref.target)
			}
		}
	}
}

func stepInputIDs(inputs []pageStepInput) map[string]bool {
	out := map[string]bool{}
	for _, input := range inputs {
		out[input.ID] = true
	}
	return out
}

// splitPageAction 拆分 feature.pages.<page>.actions.<action>。
func splitPageAction(ref string) (pageID, action string, ok bool) {
	parts := strings.Split(ref, ".actions.")
	if len(parts) != 2 {
		return "", "", false
	}
	pageID, action = parts[0], parts[1]
	if !strings.HasPrefix(pageID, "feature.pages.") || action == "" {
		return "", "", false
	}
	return pageID, action, true
}

// splitPageActionStep 拆分 feature.pages.<page>.actions.<action>.steps.<step>。
func splitPageActionStep(ref string) (pageID, action, step string, ok bool) {
	pageID, tail, ok := splitPageAction(ref)
	if !ok {
		return "", "", "", false
	}
	parts := strings.Split(tail, ".steps.")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	return pageID, parts[0], parts[1], true
}

// featureRoutesDoc 读取 feature.routes 实例；路径来自 _meta targets，夹具缺 meta 时回退到规范路径。
func (c *Checker) featureRoutesDoc() (map[string]any, string, error) {
	rel := filepath.Join("contracts/features", "routes.yaml")
	if schema, err := c.loadSchemaByType("feature.routes"); err == nil {
		rel = filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	}
	doc, err := loadYAML(filepath.Join(c.root, rel))
	return doc, rel, err
}

// pageRoutePath 返回页面挂载的 route path；找不到返回空串。
func (c *Checker) pageRoutePath(pageID string) string {
	doc, _, err := c.featureRoutesDoc()
	if err != nil {
		return ""
	}
	for _, entry := range c.routeEntries(doc) {
		if stringValue(entry.Item["page"]) == pageID {
			return stringValue(entry.Item["path"])
		}
	}
	return ""
}

// routeEntries 展平 feature.routes 各 client 下的路由条目；client 顺序固定。
func (c *Checker) routeEntries(doc map[string]any) []routeEntry {
	schema, err := c.loadSchemaByType("feature.routes")
	if err != nil {
		return nil
	}
	entries := rootMapEntries(doc, schema.Fields)
	clients := make([]string, 0, len(entries))
	for client := range entries {
		clients = append(clients, client)
	}
	sort.Strings(clients)
	var out []routeEntry
	for _, client := range clients {
		for _, raw := range entries[client] {
			if item, _ := asMap(raw); item != nil {
				out = append(out, routeEntry{Client: client, Item: item})
			}
		}
	}
	return out
}

// checkPageActionSteps 校验 actions.steps 的结构、控制流与输入引用。
func (c *Checker) checkPageActionSteps(rel string, pi *pageInfo) {
	for name, action := range pi.Actions {
		seen := map[string]bool{}
		for _, param := range action.Params {
			if seen[param.ID] {
				c.rulef("page-params", "%s.actions.%s.params repeats %s", rel, name, param.ID)
			}
			seen[param.ID] = true
			c.checkDefaultType(fmt.Sprintf("%s.actions.%s.params.%s", rel, name, param.ID), param.Default, param.Type)
			if !param.Required {
				c.checkDefaultNullable(fmt.Sprintf("%s.actions.%s.params.%s", rel, name, param.ID), param.Default, param.Nullable)
			}
		}
		if len(action.Steps) == 0 {
			c.rulef("page-action-steps", "%s: actions.%s.steps must not be empty", rel, name)
			continue
		}
		c.checkPageStepList(rel, "actions."+name+".steps", action.Steps, pi, name)
		c.checkPageActionReturns(rel, name, action, pi)
	}
}

// checkPageActionReturns 校验动作出参的 value 指向本动作的前序 step 输出。
func (c *Checker) checkPageActionReturns(rel, name string, action pageActionInfo, pi *pageInfo) {
	index := map[string]int{}
	for i, step := range action.Steps {
		index[step.ID] = i
	}
	seen := map[string]bool{}
	for _, ret := range action.Returns {
		where := fmt.Sprintf("%s.actions.%s.returns.%s", rel, name, ret.ID)
		if ret.ID == "" {
			c.rulef("page-returns", "%s: return id is required", where)
			continue
		}
		if seen[ret.ID] {
			c.rulef("page-returns", "%s: duplicate return %s", where, ret.ID)
		}
		seen[ret.ID] = true
		if ret.Value == "" {
			c.rulef("page-returns", "%s: return %s requires value", where, ret.ID)
			continue
		}
		out, path, ok := pageStepOutputByRef(pi, name, ret.Value, action.Steps, len(action.Steps))
		if !ok {
			c.rulef("page-returns", "%s: return %s value %s must be a full path to an earlier step output", where, ret.ID, ret.Value)
			continue
		}
		outType := out.Type
		if path != "" {
			if resolved, err := c.flowPathType(out.Type, path); err == nil {
				outType = resolved
			}
		}
		if ret.Type != "" && outType != "" && !c.pageTypeCompatible(ret.Type, outType) {
			c.rulef("page-returns", "%s: return %s type %s does not match step output %s type %s", where, ret.ID, ret.Type, out.ID, outType)
		}
		if out.Nullable && !ret.Nullable {
			c.rulef("page-returns", "%s: return %s is not nullable but step output %s is nullable on the success path", where, ret.ID, out.ID)
		}
	}
}

// checkPageStepList 校验一个有序 step 列表。
func (c *Checker) checkPageStepList(rel, prefix string, steps []pageStepInfo, pi *pageInfo, actionName string) {
	index := map[string]int{}
	for i, step := range steps {
		if step.ID == "" {
			c.rulef("page-action-steps", "%s: %s[%d] requires id", rel, prefix, i)
			continue
		}
		if _, exists := index[step.ID]; exists {
			c.rulef("page-action-steps", "%s: %s duplicate step id %s", rel, prefix, step.ID)
		}
		index[step.ID] = i
	}
	for i, step := range steps {
		where := fmt.Sprintf("%s.%s.%s", rel, prefix, step.ID)
		if step.Goto == "" {
			c.rulef("page-action-steps", "%s: goto is required", where)
		} else {
			c.checkStepGoto(where, index, i, step.ID, step.Goto)
		}
		switch step.Kind {
		case "operations":
			c.checkPageOperationsStep(where, step, pi, actionName, steps, i)
		case "broadcasts":
			c.checkPageBroadcastStep(where, step, pi, actionName, steps, i)
		case "views":
			c.checkPageViewStep(where, step, pi, actionName, steps, i)
		case "when":
			c.checkPageWhenStep(where, step, index, i)
		case "actions":
			c.checkPageActionCallStep(where, step, pi, actionName, steps, i)
		case "providers":
			if step.Action != "" || step.Operation != "" || step.Broadcast != "" || step.Views.Kind != "" || len(step.When) > 0 {
				c.rulef("page-action-steps", "%s: providers step must not declare action/operation/broadcast/views/when", where)
			}
			if len(step.Errors) > 0 {
				c.rulef("page-lifecycle", "%s: providers step must not declare errors", where)
			}
		case "perm":
			c.checkPagePermStep(where, step, index, i)
		default:
			c.rulef("page-action-steps", "%s: kind must be operations/actions/broadcasts/views/when/providers/perm", where)
			continue
		}
		if step.Kind != "perm" && len(step.Permissions) > 0 {
			c.rulef("permission-step", "%s: permissions is only allowed on kind=perm", where)
		}
		for _, in := range step.Input {
			if in.ID == "" || in.Value == "" {
				c.rulef("page-action-steps", "%s: input requires id and value", where)
				continue
			}
			if strings.HasPrefix(in.Value, "feature.pages.") {
				if _, _, _, ok := splitPageInfoParam(in.Value); ok {
					continue
				}
				if _, _, ok := pageStepOutputByRef(pi, actionName, in.Value, steps, i); !ok {
					c.rulef("page-action-steps", "%s: input %s references unknown or later step output %s", where, in.ID, in.Value)
				}
			}
			c.checkPageStepInputSource(where, in, pi, actionName)
			c.checkPageStepInputDefault(where, in, pi, actionName, steps, i)
		}
	}
	c.checkStepReachability(rel, prefix, steps, index)
}

// checkPageOperationsStep 校验 kind=operations 的 operation/source、input/output/errors。
func (c *Checker) checkPageOperationsStep(where string, step pageStepInfo, pi *pageInfo, actionName string, steps []pageStepInfo, from int) {
	if step.Action != "" || step.Views.Kind != "" || step.Broadcast != "" || len(step.When) > 0 {
		c.rulef("page-action-steps", "%s: operations step must not declare action/views/broadcast/when", where)
	}
	if step.Operation == "" {
		c.rulef("page-action-steps", "%s: operations step requires operation", where)
		return
	}
	operation := step.Operation
	op, ok := c.pageFlowOps[operation]
	if !ok {
		c.rulef("page-protocol", "%s: unknown flow operation %s", where, operation)
		return
	}
	if len(op.Protocols) == 0 {
		c.rulef("page-protocol", "%s: operation %s must expose at least one protocol", where, operation)
	}
	for _, input := range step.Input {
		paramType, ok := op.Params[input.ID]
		if !ok {
			c.rulef("page-params", "%s: input %s is not a parameter of %s", where, input.ID, operation)
			continue
		}
		if sourceType := c.pageStepInputType(input, pi, actionName, steps, from); sourceType != "" && paramType != "" && !c.pageTypeCompatible(sourceType, paramType) {
			c.rulef("page-params", "%s: input %s type %s does not match operation param %s type %s", where, input.ID, sourceType, input.ID, paramType)
		}
		if nullable, known := c.pageStepInputNullable(input, pi, actionName, steps, from); known && nullable && !op.ParamNullable[input.ID] {
			c.rulef("page-params", "%s: input %s source is nullable but operation param is not", where, input.ID)
		}
	}
	for name, required := range op.ParamRequired {
		if !required {
			continue
		}
		// access_token 由 auth 注入 Authorization 头，页面不重复声明。
		if name == "access_token" {
			continue
		}
		found := false
		for _, input := range step.Input {
			if input.ID == name {
				found = true
				break
			}
		}
		if !found {
			c.rulef("page-params", "%s: operations step is missing required input %s", where, name)
		}
	}
	for _, output := range step.Output {
		typ, ok := op.Returns[output.ID]
		if !ok {
			c.rulef("page-protocol", "%s: output %s is not a return of %s", where, output.ID, operation)
			continue
		}
		if output.Type != "" && typ != "" && !c.pageTypeCompatible(output.Type, typ) {
			c.rulef("page-protocol", "%s: output %s type %s does not match return type %s", where, output.ID, output.Type, typ)
		}
		if output.Nullable && !op.ReturnNullable[output.ID] {
			c.rulef("page-protocol", "%s: output %s must not widen non-null operation return to nullable", where, output.ID)
		}
	}
	declaredErrors := map[string]bool{}
	for _, entry := range step.Errors {
		declaredErrors[entry.Code] = true
		if !op.Errors[entry.Code] {
			c.rulef("page-lifecycle", "%s: error %s is not in operation %s error closure", where, entry.Code, operation)
		}
		if c.errorIsBackend(entry.Code) {
			c.rulef("error-kind", "%s: backend error %s must not be shown by a page", where, entry.Code)
		} else if !c.errorCodeDeclared(entry.Code) && !c.errorIsFrontendFull(entry.Code) {
			c.rulef("page-lifecycle", "%s: error %s is not declared in platform.errors", where, entry.Code)
		}
		if len(entry.Sources) == 0 {
			c.rulef("page-lifecycle", "%s: error %s requires sources", where, entry.Code)
		}
		for _, source := range entry.Sources {
			if _, _, _, ok := contractid.SplitFlowStepID(source); !ok {
				c.rulef("page-lifecycle", "%s: error %s source %s must be a flow step", where, entry.Code, source)
				continue
			}
			if !op.ErrorSteps[entry.Code][source] {
				c.rulef("page-lifecycle", "%s: error %s source %s does not produce the error in %s", where, entry.Code, source, operation)
			}
		}
	}
	missing := make([]string, 0, len(op.Errors))
	for code := range op.Errors {
		if !declaredErrors[code] {
			missing = append(missing, code)
		}
	}
	sort.Strings(missing)
	for _, code := range missing {
		c.rulef("page-lifecycle", "%s: error %s from operation %s is not mapped by this step", where, code, operation)
	}
}

// checkPageBroadcastStep 校验 kind=broadcasts 的频道与载荷。
func (c *Checker) checkPageBroadcastStep(where string, step pageStepInfo, pi *pageInfo, actionName string, steps []pageStepInfo, from int) {
	if step.Action != "" || step.Operation != "" || step.Views.Kind != "" || len(step.When) > 0 {
		c.rulef("page-action-steps", "%s: broadcasts step must not declare action/operation/views/when", where)
	}
	if len(step.Output) > 0 || len(step.Errors) > 0 {
		c.rulef("page-action-steps", "%s: broadcasts step must not declare output/errors", where)
	}
	topicID, ok := strings.CutPrefix(step.Broadcast, "feature.topics.broadcasts.")
	if step.Broadcast == "" || !ok || strings.Contains(topicID, ".") {
		c.rulef("page-topics", "%s: broadcast %q must be feature.topics.broadcasts.<id>", where, step.Broadcast)
		return
	}
	topic := c.loadTopics()[topicID]
	if topic == nil {
		c.rulef("page-topics", "%s: broadcast %q is not declared in feature.topics", where, step.Broadcast)
		return
	}
	if ref := pi.ID + ".actions." + actionName + ".steps." + step.ID; !containsString(topic.Publishers, ref) {
		c.rulef("page-topics", "%s: broadcast step %s is not in topic publishers", where, ref)
	}
	provided := map[string]bool{}
	for _, input := range step.Input {
		provided[input.ID] = true
		payloadType, ok := topic.Payload[input.ID]
		if !ok {
			c.rulef("page-topics", "%s: broadcast %s input %s is not in payload", where, step.Broadcast, input.ID)
			continue
		}
		if typ := c.pageStepInputType(input, pi, actionName, steps, from); typ != "" && payloadType != "" && !c.pageTypeCompatible(typ, payloadType) {
			c.rulef("page-topics", "%s: broadcast %s input %s type %s does not match payload %s type %s", where, step.Broadcast, input.ID, typ, input.ID, payloadType)
		}
	}
	for name, required := range topic.PayloadRequired {
		if required && !provided[name] {
			c.rulef("page-topics", "%s: broadcast %s is missing required payload %s", where, step.Broadcast, name)
		}
	}
}

// checkPageViewStep 校验 kind=views 的 type 与配套字段。
func (c *Checker) checkPageViewStep(where string, step pageStepInfo, pi *pageInfo, actionName string, steps []pageStepInfo, from int) {
	if step.Action != "" || step.Operation != "" || step.Broadcast != "" || len(step.When) > 0 {
		c.rulef("page-action-steps", "%s: views step must not declare action/operation/broadcast/when", where)
	}
	if step.Views.Kind == "" {
		c.rulef("page-action-steps", "%s: views.kind is required", where)
		return
	}
	if len(step.Errors) > 0 {
		c.rulef("page-lifecycle", "%s: views step must not declare errors", where)
	}
	allowedInput := step.Views.Kind == "navigate" || step.Views.Kind == "open_page" || step.Views.Kind == "close_self"
	if len(step.Input) > 0 && !allowedInput {
		c.rulef("page-action-steps", "%s: views kind %s must not declare input", where, step.Views.Kind)
	}
	allowedOutput := step.Views.Kind == "open_page" || step.Views.Kind == "close_self"
	if len(step.Output) > 0 && !allowedOutput {
		c.rulef("page-action-steps", "%s: views kind %s must not declare output", where, step.Views.Kind)
	}
	view := step.Views
	switch view.Kind {
	case "navigate":
		if view.Target == "" {
			c.rulef("page-action-effects", "%s: views.navigate requires target route", where)
			break
		}
		target := c.pageForRoute(view.Target)
		if target == nil {
			c.rulef("page-action-effects", "%s: unknown route %s", where, view.Target)
		}
		c.checkStepTargetParams(where, step, target, pi, actionName, steps, from)
	case "open_page":
		if view.Target == "" {
			c.rulef("page-action-effects", "%s: views.open_page requires target page", where)
			break
		}
		target := c.pages[view.Target]
		if target == nil {
			c.rulef("page-action-effects", "%s: unknown page %s", where, view.Target)
			break
		}
		if target.IsRoute {
			c.rulef("page-container", "%s: open_page target %s must not be route-mounted", where, view.Target)
		}
		c.checkStepTargetParams(where, step, target, pi, actionName, steps, from)
		c.checkStepReturnsByOutputs(where, target, step.Output, step.Input, false, nil, "", steps, from)
	case "close_self":
		if view.Target != "" {
			c.rulef("page-action-effects", "%s: views.close_self must not declare target", where)
		}
		c.checkStepReturnsByOutputs(where, pi, step.Output, step.Input, true, pi, actionName, steps, from)
	case "close_page":
		if view.Target == "" {
			c.rulef("page-action-effects", "%s: views.close_page requires target page", where)
			break
		}
		if view.Target == pi.ID {
			c.rulef("page-action-effects", "%s: views.close_page must not target the current page; use close_self", where)
			break
		}
		target := c.pages[view.Target]
		if target == nil {
			c.rulef("page-action-effects", "%s: unknown page %s", where, view.Target)
		} else if target.IsRoute {
			c.rulef("page-action-effects", "%s: views.close_page target %s must not be route-mounted", where, view.Target)
		}
	case "refresh":
		if view.Target == "" {
			c.rulef("page-action-effects", "%s: views.refresh requires target widget path", where)
			break
		}
		if !strings.HasPrefix(view.Target, "feature.pages.") {
			c.rulef("page-action-effects", "%s: refresh target %s must be a widget path from feature.pages", where, view.Target)
			break
		}
		if !widgetPathInPage(pi, view.Target) {
			c.rulef("page-action-effects", "%s: refresh widget %s must be a full path in this page from feature.pages", where, view.Target)
			break
		}
		if pi.Widgets[pathWidgetID(view.Target)].OnRefreshed == "" {
			c.rulef("page-action-effects", "%s: refresh target widget %s must declare on_refreshed", where, view.Target)
		}
	case "other":
		if strings.TrimSpace(view.Description) == "" {
			c.rulef("page-action-steps", "%s: views.kind other requires description", where)
		}
		if view.Target != "" {
			c.rulef("page-action-steps", "%s: views.kind other must not declare target", where)
		}
	default:
		c.rulef("page-action-effects", "%s: unknown views.kind %s", where, view.Kind)
	}
}

// checkPageWhenStep 校验 kind=when 的分支与输入引用。
func (c *Checker) checkPageWhenStep(where string, step pageStepInfo, index map[string]int, from int) {
	if step.Action != "" || step.Operation != "" || step.Broadcast != "" || step.Views.Kind != "" {
		c.rulef("page-action-steps", "%s: when step must not declare action/operation/broadcast/views", where)
	}
	if len(step.Output) > 0 || len(step.Errors) > 0 {
		c.rulef("page-action-steps", "%s: when step must not declare output/errors", where)
	}
	if len(step.When) == 0 {
		c.rulef("page-action-steps", "%s: when step requires when branches", where)
	}
	c.checkPageWhenBranches(where, step, index, from)
}

// checkPagePermStep 校验 kind=perm 的权限要求与 when 分支（when 可为空）。
func (c *Checker) checkPagePermStep(where string, step pageStepInfo, index map[string]int, from int) {
	if step.Action != "" || step.Operation != "" || step.Broadcast != "" || step.Views.Kind != "" {
		c.rulef("permission-step", "%s: perm step must not declare action/operation/broadcast/views", where)
	}
	if len(step.Output) > 0 || len(step.Errors) > 0 {
		c.rulef("permission-step", "%s: perm step must not declare output/errors", where)
	}
	if len(step.Permissions) == 0 {
		c.rulef("permission-step", "%s: perm step requires non-empty permissions", where)
	}
	seenPermission := map[string]bool{}
	for _, permission := range step.Permissions {
		if seenPermission[permission] {
			c.rulef("permission-step", "%s: perm step duplicates permission %s", where, permission)
		}
		seenPermission[permission] = true
		if !c.permissionExists(permission) {
			c.rulef("permission-catalog", "%s: perm step references unknown permission %s", where, permission)
		}
	}
	if len(step.When) > 0 {
		c.checkPageWhenBranches(where, step, index, from)
	}
}

// checkPageWhenBranches 校验 when 分支的 input 声明、expr 引用与 goto 可达性。
func (c *Checker) checkPageWhenBranches(where string, step pageStepInfo, index map[string]int, from int) {
	checked := map[string]bool{}
	declared := map[string]bool{}
	for _, in := range step.Input {
		declared[in.ID] = true
	}
	for _, branch := range step.When {
		if branch.Input == "" || branch.Expr == "" || branch.Goto == "" {
			c.rulef("page-action-steps", "%s: when requires input, expr and goto", where)
			continue
		}
		if !declared[branch.Input] {
			c.rulef("page-action-steps", "%s: when.input %s is not declared in step.input", where, branch.Input)
		}
		refs, err := whenInputRefs(branch.Expr)
		if err != nil {
			c.rulef("page-action-steps", "%s: when.expr %q %s", where, branch.Expr, err)
			continue
		}
		if declared[branch.Input] && !refs[branch.Input] {
			c.rulef("page-action-steps", "%s: when.expr must reference input.%s", where, branch.Input)
		}
		for ref := range refs {
			checked[ref] = true
			if !declared[ref] && ref != branch.Input {
				c.rulef("page-action-steps", "%s: when.expr references undeclared input %s", where, ref)
			}
		}
		c.checkStepGoto(where, index, from, step.ID, branch.Goto)
	}
	for _, in := range step.Input {
		if !checked[in.ID] {
			c.rulef("page-action-steps", "%s: when.input %s is not referenced by any branch", where, in.ID)
		}
	}
}

// checkPageActionFlow 校验页面 action step 与 flow operation 的双向引用。
func (c *Checker) checkPageActionFlow(rel string, pi *pageInfo) {
	for name, action := range pi.Actions {
		for _, step := range action.Steps {
			if step.Kind != "operations" || step.Operation == "" {
				continue
			}
			op, ok := c.pageFlowOps[step.Operation]
			if !ok {
				continue
			}
			stepID := pi.ID + ".actions." + name + ".steps." + step.ID
			if !containsString(op.ImplementedBy, stepID) {
				c.rulef("page-action-flow", "%s: action %s step %s does not declare implemented_by %s", rel, name, step.ID, stepID)
			}
		}
	}
	for operation, op := range c.pageFlowOps {
		for _, ref := range op.ImplementedBy {
			pageID, actionName, stepID, ok := splitPageActionStep(ref)
			if !ok || pageID != pi.ID {
				continue
			}
			page := c.pages[pageID]
			if page == nil {
				continue
			}
			action, ok := page.Actions[actionName]
			if !ok {
				c.rulef("page-action-flow", "%s: operation %s implemented_by %s references unknown action", rel, operation, ref)
				continue
			}
			step := pageActionStep(action, stepID)
			if step == nil || step.Kind != "operations" || step.Operation != operation {
				c.rulef("page-action-flow", "%s: operation %s implemented_by %s is not an operations step for it", rel, operation, ref)
			}
		}
	}
}

// checkStepReturnsByOutputs 校验 output 命中目标页 returns 签名，并覆盖 required returns。
func (c *Checker) checkStepReturnsByOutputs(where string, target *pageInfo, outputs []pageStepOutput, inputs []pageStepInput, requireInputs bool, source *pageInfo, actionName string, steps []pageStepInfo, from int) {
	if target == nil {
		return
	}
	if !requireInputs && len(outputs) == 0 {
		return
	}
	key, ok := selectPageReturnSignature(target, outputs)
	if !ok {
		c.rulef("page-returns", "%s: output does not match a unique returns signature of %s", where, target.ID)
		return
	}
	if target.ReturnsUsed != nil {
		target.ReturnsUsed[key] = true
	}
	returns := target.Returns[key]
	declared := map[string]bool{}
	for _, output := range outputs {
		declared[output.ID] = true
		ret, ok := returns[output.ID]
		if !ok {
			c.rulef("page-returns", "%s: output %s is not a return of %s for %s", where, output.ID, target.ID, key)
			continue
		}
		if output.Type != "" && ret.Type != "" && !c.pageTypeCompatible(output.Type, ret.Type) {
			c.rulef("page-returns", "%s: output %s type %s does not match return type %s", where, output.ID, output.Type, ret.Type)
		}
	}
	if requireInputs {
		for _, input := range inputs {
			ret, ok := returns[input.ID]
			if !ok {
				c.rulef("page-returns", "%s: close_self input %s is not a return of %s for %s", where, input.ID, target.ID, key)
				continue
			}
			if source != nil && ret.Type != "" {
				if typ := c.pageStepInputType(input, source, actionName, steps, from); typ != "" && !c.pageTypeCompatible(typ, ret.Type) {
					c.rulef("page-returns", "%s: close_self input %s type %s does not match return type %s", where, input.ID, typ, ret.Type)
				}
			}
		}
	}
	if !requireInputs {
		return
	}
	for name, ret := range returns {
		if !ret.Required {
			continue
		}
		if !declared[name] {
			c.rulef("page-returns", "%s: %s requires output %s for %s", where, target.ID, name, key)
		}
		found := false
		for _, input := range inputs {
			if input.ID == name {
				found = true
				break
			}
		}
		if !found {
			c.rulef("page-returns", "%s: %s requires input %s for %s", where, target.ID, name, key)
		}
	}
}

// checkStepTargetParams 校验导航/打开页面的 step.input 命中目标页 params 签名并覆盖必填参数。
func (c *Checker) checkStepTargetParams(where string, step pageStepInfo, target *pageInfo, source *pageInfo, actionName string, steps []pageStepInfo, from int) {
	if target == nil {
		return
	}
	key, ok := selectPageParamSignature(target, step.Input)
	if !ok {
		c.rulef("page-action-effects", "%s: input does not match a unique params signature of %s", where, target.ID)
		return
	}
	if target.ParamsUsed != nil {
		target.ParamsUsed[key] = true
	}
	required := target.ParamRequired[key]
	provided := map[string]bool{}
	for _, input := range step.Input {
		provided[input.ID] = true
		targetType, ok := target.Params[key][input.ID]
		if !ok {
			c.rulef("page-action-effects", "%s: input %s is not a parameter of %s for %s", where, input.ID, target.ID, key)
			continue
		}
		if source != nil {
			if typ := c.pageStepInputType(input, source, actionName, steps, from); typ != "" && targetType != "" && !c.pageTypeCompatible(typ, targetType) {
				c.rulef("page-action-effects", "%s: input %s type %s does not match target param %s type %s", where, input.ID, typ, input.ID, targetType)
			}
		}
	}
	for name, isRequired := range required {
		if isRequired && !provided[name] {
			c.rulef("page-action-effects", "%s: %s target %s requires input %s for %s", where, step.Views.Kind, target.ID, name, key)
		}
	}
}

// selectPageParamSignature 按 input id 选择唯一 params 签名。
func selectPageParamSignature(target *pageInfo, inputs []pageStepInput) (string, bool) {
	if target == nil {
		return "", false
	}
	if len(target.Params) == 0 {
		return "", len(inputs) == 0
	}
	ids := map[string]bool{}
	for _, input := range inputs {
		ids[input.ID] = true
	}
	var matches []string
	for key, params := range target.Params {
		ok := true
		for id := range ids {
			if _, exists := params[id]; !exists {
				ok = false
				break
			}
		}
		if ok {
			matches = append(matches, key)
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return "", false
}

// selectPageReturnSignature 按 output id 选择唯一 returns 签名。
func selectPageReturnSignature(target *pageInfo, outputs []pageStepOutput) (string, bool) {
	if target == nil {
		return "", false
	}
	if len(target.Returns) == 0 {
		return "", len(outputs) == 0
	}
	ids := map[string]bool{}
	for _, output := range outputs {
		ids[output.ID] = true
	}
	var matches []string
	for key, returns := range target.Returns {
		ok := true
		for id := range ids {
			if _, exists := returns[id]; !exists {
				ok = false
				break
			}
		}
		if ok {
			matches = append(matches, key)
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return "", false
}

// pageForRoute 返回 route 挂载的页面；路由不存在或未被页面索引时返回 nil。
func (c *Checker) pageForRoute(routeID string) *pageInfo {
	for pageID, mounted := range c.pageRouteByPage {
		if mounted == routeID {
			return c.pages[pageID]
		}
	}
	doc, _, err := c.featureRoutesDoc()
	if err != nil {
		return nil
	}
	for _, entry := range c.routeEntries(doc) {
		if contractid.RouteID(entry.Client, stringValue(entry.Item["id"])) != routeID {
			continue
		}
		return c.pages[stringValue(entry.Item["page"])]
	}
	return nil
}

// checkStepGoto 校验 goto 目标存在且位于当前 step 之后。
func (c *Checker) checkStepGoto(where string, index map[string]int, from int, stepID, target string) {
	if target == "$end" {
		return
	}
	to, ok := index[target]
	if !ok {
		c.rulef("page-action-steps", "%s: goto target %s does not exist", where, target)
		return
	}
	if to <= from {
		c.rulef("page-action-steps", "%s: goto target %s must be later than %s", where, target, stepID)
	}
}

// checkStepReachability 校验所有 step 都能从第一步到达。
func (c *Checker) checkStepReachability(rel, action string, steps []pageStepInfo, index map[string]int) {
	if len(steps) == 0 {
		return
	}
	reached := make([]bool, len(steps))
	var walk func(int)
	walk = func(i int) {
		if i < 0 || i >= len(steps) || reached[i] {
			return
		}
		reached[i] = true
		step := steps[i]
		next := i + 1
		if step.Goto == "$end" {
			next = -1
		} else if step.Goto != "" {
			if target, ok := index[step.Goto]; ok {
				next = target
			} else {
				next = -1
			}
		}
		walk(next)
		for _, branch := range step.When {
			if branch.Goto == "$end" {
				continue
			}
			walk(index[branch.Goto])
		}
	}
	walk(0)
	for i, step := range steps {
		if !reached[i] {
			c.rulef("page-action-steps", "%s: %s.%s is unreachable", rel, action, step.ID)
		}
	}
}

// actionConsumesFormField 判断是否有 step 以 params.<field> 消费表单字段。
func actionConsumesFormField(pi *pageInfo, field string) bool {
	for _, action := range pi.Actions {
		for _, step := range action.Steps {
			for _, input := range step.Input {
				if input.Value == "params."+field || strings.HasPrefix(input.Value, "params."+field+".") {
					return true
				}
			}
		}
	}
	return false
}

// boolValue 读取布尔值；非布尔按 false。
func boolValue(raw any) bool {
	value, _ := raw.(bool)
	return value
}

// notFoundPageID 返回 feature.routes 的 not_found 页面 ID；该页面是唯一允许 route 为空的路由页。
func (c *Checker) notFoundPageID() string {
	doc, _, err := c.featureRoutesDoc()
	if err != nil {
		return ""
	}
	return stringValue(doc["not_found"])
}

// checkOpenPageClosure 要求每个非路由页面至少被一个 open_page 打开。
func (c *Checker) checkOpenPageClosure() {
	opened := map[string]bool{}
	for _, host := range c.pages {
		for _, action := range host.Actions {
			for _, step := range action.Steps {
				if step.Kind == "views" && step.Views.Kind == "open_page" {
					opened[step.Views.Target] = true
				}
			}
		}
	}
	for id, pi := range c.pages {
		if pi.IsRoute {
			continue
		}
		if !opened[id] {
			c.rulef("page-container", "%s: non-route page must be opened by an open_page step", id)
		}
	}
}

// checkPageRendererCoverage 约束所有页面：每个实例 widget 必须有 gen_pages renderer，容器不能当实例。
func (c *Checker) checkPageRendererCoverage(rel string, pi *pageInfo) {
	for _, id := range pi.WidgetOrder {
		widget := pi.Widgets[id]
		if c.pageContainer(widget.Widget) {
			c.rulef("page-renderer", "%s: widget %s (%s) is a presentation container, not a page widget", rel, id, widget.Widget)
			continue
		}
		if !pages.IsRenderable(widget.Widget) || pages.IsLayoutManaged(widget.Widget) {
			c.rulef("page-renderer", "%s: widget %s (%s) has no gen_pages renderer", rel, id, widget.Widget)
		}
	}
}

// checkPageRouteMounts 校验 feature.routes 是唯一挂载源；route 只能指向存在页面。
func (c *Checker) checkPageRouteMounts() {
	if c.pages == nil {
		c.loadPageIndex()
	}
	routesDoc, routesRel, err := c.featureRoutesDoc()
	if err != nil {
		return
	}
	c.pageRouteByPage = map[string]string{}
	notFound := c.notFoundPageID()
	mounts := map[string][]string{}
	for _, entry := range c.routeEntries(routesDoc) {
		id, _ := entry.Item["id"].(string)
		page, _ := entry.Item["page"].(string)
		if id == "" || page == "" {
			continue
		}
		route := contractid.RouteID(entry.Client, id)
		if page == notFound {
			c.rulef("route-structure", "%s: route %s must not mount not_found page %s", routesRel, route, page)
			continue
		}
		if _, ok := c.pages[page]; !ok {
			continue
		}
		mounts[page] = append(mounts[page], route)
	}
	for page, routes := range mounts {
		if len(routes) != 1 {
			c.rulef("page-container", "%s: route page must be mounted by exactly one feature.routes route, got %d", page, len(routes))
			continue
		}
		c.pageRouteByPage[page] = routes[0]
	}
}

// resolvePageContext 推导页面呈现形态、选择 params/returns 签名并记录 usage。
func (c *Checker) resolvePageContext() {
	if c.pages == nil {
		c.loadPageIndex()
	}
	notFound := c.notFoundPageID()
	for id, pi := range c.pages {
		_, mounted := c.pageRouteByPage[id]
		pi.IsRoute = mounted || id == notFound
	}
	for _, pi := range c.pages {
		for name, action := range pi.Actions {
			for i := range action.Steps {
				c.resolvePageStep(pi, &action.Steps[i])
			}
			pi.Actions[name] = action
		}
	}
}

// resolvePageStep 为 views.navigate/open_page/close_self 选择签名并记录 usage。
func (c *Checker) resolvePageStep(pi *pageInfo, step *pageStepInfo) {
	if step.Kind != "views" {
		return
	}
	switch step.Views.Kind {
	case "navigate":
		target := c.pageForRoute(step.Views.Target)
		if target == nil {
			return
		}
		if key, ok := selectPageParamSignature(target, step.Input); ok && key != "" {
			if target.ParamsUsed != nil {
				target.ParamsUsed[key] = true
			}
		}
	case "open_page":
		target := c.pages[step.Views.Target]
		if target == nil {
			return
		}
		if key, ok := selectPageParamSignature(target, step.Input); ok && key != "" {
			if target.ParamsUsed != nil {
				target.ParamsUsed[key] = true
			}
		}
		if key, ok := selectPageReturnSignature(target, step.Output); ok && key != "" {
			if target.ReturnsUsed != nil {
				target.ReturnsUsed[key] = true
			}
		}
	case "close_self":
		if key, ok := selectPageReturnSignature(pi, step.Output); ok && key != "" {
			pi.ReturnsUsed[key] = true
		}
	}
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
	doc, err := loadYAML(filepath.Join(c.root, "contracts/data/types.yaml"))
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

// buildPageParamTypes 建立 service → 参数/对象字段 → 类型索引。
func (c *Checker) buildPageParamTypes() map[string]map[string]string {
	out := map[string]map[string]string{}
	schema, err := c.loadSchemaByType("cap.services")
	if err != nil {
		return out
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		schemas, _ := asMap(doc["schemas"])
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			name, _ := item["id"].(string)
			if name == "" {
				continue
			}
			fields := map[string]string{}
			for _, rawParam := range asList(item["params"]) {
				pm, _ := asMap(rawParam)
				pname, _ := pm["id"].(string)
				if pname == "" || pname == "ctx" {
					continue
				}
				ptype, _ := pm["type"].(string)
				fields[pname] = ptype
				for field, typ := range objectFields(schemas, ptype) {
					if _, exists := fields[field]; !exists {
						fields[field] = typ
					}
				}
			}
			out[contractid.ServiceID(fileID, name)] = fields
		}
	}
	return out
}

// objectFields 解析 cap.services.<file>.schemas.<Type> 的 properties。
func objectFields(schemas map[string]any, typ string) map[string]string {
	out := map[string]string{}
	_, name, ok := contractid.SplitServiceSchema(typ)
	if !ok {
		return out
	}
	schema, _ := asMap(schemas[name])
	if schema == nil {
		return out
	}
	for _, raw := range asList(schema["properties"]) {
		p, _ := asMap(raw)
		name, _ := p["id"].(string)
		if name == "" {
			continue
		}
		if s, _ := asMap(p["schema"]); s != nil {
			if t, _ := s["type"].(string); t != "" {
				out[name] = t
			} else if r, _ := s["ref"].(string); r != "" {
				out[name] = r
			}
		}
	}
	return out
}

// widgetPathInPage 判断从 ui 开始的 widget 路径是否属于本页。
func widgetPathInPage(pi *pageInfo, path string) bool {
	if !strings.HasPrefix(path, pi.ID+".") {
		return false
	}
	id := pathWidgetID(path)
	if id == "" {
		return false
	}
	path = strings.TrimPrefix(path, pi.ID+".")
	return pi.WidgetPaths[id] == path
}

// pageActionErrors 汇总动作内每个错误码的声明来源 step。
func pageActionErrors(action pageActionInfo, actionID string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, step := range action.Steps {
		for _, entry := range step.Errors {
			if entry.Code == "" {
				continue
			}
			if out[entry.Code] == nil {
				out[entry.Code] = map[string]bool{}
			}
			out[entry.Code][actionID+".steps."+step.ID] = true
		}
	}
	return out
}

// checkPageActionCallStep 校验 kind=actions 调用其他页面动作。
func (c *Checker) checkPageActionCallStep(where string, step pageStepInfo, pi *pageInfo, actionName string, steps []pageStepInfo, from int) {
	if step.Operation != "" || step.Broadcast != "" || step.Views.Kind != "" || len(step.When) > 0 {
		c.rulef("page-action-steps", "%s: actions step must not declare operation/broadcast/views/when", where)
	}
	if step.Action == "" {
		c.rulef("page-action-call", "%s: actions step requires action", where)
		return
	}
	targetPageID, targetActionName, ok := splitPageAction(step.Action)
	if !ok {
		c.rulef("page-action-call", "%s: action %s must be feature.pages.<page>.actions.<action>", where, step.Action)
		return
	}
	targetPage := c.pages[targetPageID]
	if targetPage == nil {
		c.rulef("page-action-call", "%s: page %s does not exist", where, targetPageID)
		return
	}
	target, ok := targetPage.Actions[targetActionName]
	if !ok {
		c.rulef("page-action-call", "%s: action %s does not exist", where, step.Action)
		return
	}
	if c.pageActionReachable(step.Action, pi.ID+".actions."+actionName, map[string]bool{}) {
		c.rulef("page-action-call", "%s: action call cycle through %s", where, step.Action)
		return
	}
	for _, input := range step.Input {
		param := actionParamByID(target, input.ID)
		if param == nil {
			c.rulef("page-action-call", "%s: input %s is not a parameter of %s", where, input.ID, step.Action)
			continue
		}
		if typ := c.pageStepInputType(input, pi, actionName, steps, from); typ != "" && param.Type != "" && !c.pageTypeCompatible(typ, param.Type) {
			c.rulef("page-action-call", "%s: input %s type %s does not match %s param type %s", where, input.ID, typ, step.Action, param.Type)
		}
		if nullable, known := c.pageStepInputNullable(input, pi, actionName, steps, from); known && nullable && !param.Nullable {
			c.rulef("page-action-call", "%s: input %s source is nullable but action param is not", where, input.ID)
		}
	}
	for _, param := range target.Params {
		if !param.Required || param.ID == "access_token" {
			continue
		}
		found := false
		for _, input := range step.Input {
			if input.ID == param.ID {
				found = true
				break
			}
		}
		if !found {
			c.rulef("page-action-call", "%s: actions step is missing required input %s", where, param.ID)
		}
	}
	for _, output := range step.Output {
		ret := actionReturnByID(target, output.ID)
		if ret == nil {
			c.rulef("page-action-call", "%s: output %s is not a return of %s", where, output.ID, step.Action)
			continue
		}
		if output.Type != "" && ret.Type != "" && !c.pageTypeCompatible(output.Type, ret.Type) {
			c.rulef("page-action-call", "%s: output %s type %s does not match return type %s", where, output.ID, output.Type, ret.Type)
		}
		if ret.Nullable && !output.Nullable {
			c.rulef("page-action-call", "%s: output %s is not nullable but return %s is nullable", where, output.ID, output.ID)
		}
	}
	expected := pageActionErrors(target, step.Action)
	declared := map[string]bool{}
	for _, entry := range step.Errors {
		declared[entry.Code] = true
		if len(expected[entry.Code]) == 0 {
			c.rulef("page-action-call", "%s: error %s is not in %s error closure", where, entry.Code, step.Action)
		}
		if c.errorIsBackend(entry.Code) {
			c.rulef("error-kind", "%s: backend error %s must not be shown by a page", where, entry.Code)
		} else if !c.errorCodeDeclared(entry.Code) && !c.errorIsFrontendFull(entry.Code) {
			c.rulef("page-action-call", "%s: error %s is not declared in platform.errors", where, entry.Code)
		}
		if len(entry.Sources) == 0 {
			c.rulef("page-action-call", "%s: error %s requires sources", where, entry.Code)
		}
		for _, source := range entry.Sources {
			if !expected[entry.Code][source] {
				c.rulef("page-action-call", "%s: error %s source %s does not produce the error in %s", where, entry.Code, source, step.Action)
			}
		}
	}
	for code := range expected {
		if !declared[code] {
			c.rulef("page-action-call", "%s: error %s from %s is not mapped by this step", where, code, step.Action)
		}
	}
}

// pageActionReachable 判断 from 是否可沿 kind=actions 调用链到达 target。
func (c *Checker) pageActionReachable(from, target string, seen map[string]bool) bool {
	if from == target {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	pageID, actionName, ok := splitPageAction(from)
	if !ok {
		return false
	}
	page := c.pages[pageID]
	if page == nil {
		return false
	}
	action, ok := page.Actions[actionName]
	if !ok {
		return false
	}
	for _, step := range action.Steps {
		if step.Kind != "actions" || step.Action == "" {
			continue
		}
		if c.pageActionReachable(step.Action, target, seen) {
			return true
		}
	}
	return false
}
