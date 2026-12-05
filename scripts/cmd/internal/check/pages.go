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

// pageMaxWidgetDepth 是页面 widget 树的最大深度；契约不再声明该数值。
const pageMaxWidgetDepth = 100

// widgetIdentifierRe 与 feature.pages 的 widget/variant/state 标识符约束保持一致。
var widgetIdentifierRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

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
	Kind   string
	Target string
	State  string
}

// pageActionParam 是动作入参签名的一项。
type pageActionParam struct {
	ID          string
	Type        string
	Required    bool
	Description string
}

// pageActionReturn 是动作出参签名的一项。
type pageActionReturn struct {
	ID          string
	Type        string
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
	ID       string
	Value    string
	Type     string
	Enum     any
	Required bool
	Optional bool
	Default  any
	Secret   bool
}

// pageStepOutput 是 operations/close_page 步骤暴露的一条产出。
type pageStepOutput struct {
	ID   string
	Type string
}

// pageStepWhen 是 step 的条件分支。
type pageStepWhen struct {
	Input string
	Expr  string
	Goto  string
}

// pageStepInfo 是页面动作的一步；kind 决定哪些字段有效。
type pageStepInfo struct {
	ID        string
	Kind      string
	Summary   string
	Operation string
	Broadcast string
	Views     pageStepView
	Input     []pageStepInput
	Output    []pageStepOutput
	Errors    []pageErrorInfo
	When      []pageStepWhen
	Goto      string
}

// pageSourceAction 是 sources.<key>.actions 的一项。
type pageSourceAction struct {
	Action string
	From   string
	Field  string
}

// pagePropValue 是 props.values 的静态选项。
type pagePropValue struct {
	Value    string
	Label    string
	Keywords string
}

// pagePropField 是 props.fields 的一项。
type pagePropField struct {
	Name         string
	Type         string
	Nullable     bool
	Default      any
	Expr         string
	Edit         bool
	Label        string
	Widget       string
	Enum         string
	Render       string
	Autocomplete string
	Secret       bool
	MinLength    int
	MaxLength    int
}

// pageProp 是 props 的一项；bind 与 values 二选一。
type pageProp struct {
	Bind   string
	Type   string
	Fields []pagePropField
	Values []pagePropValue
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
	Code  string
	Show  string
	Field string
}

// pageTopicEmit 是一次 topic 发布。
type pageTopicEmit struct {
	Page   string
	Action string
	Step   string
	Inputs []pageStepInput
}

// pageReceiverInfo 是一个广播接收者。
type pageReceiverInfo struct {
	EmittedBy []string
	Actions   []string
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

// pageStateCopy 是状态下的文案覆盖。
type pageStateCopy struct {
	Title       string
	Description string
}

// pageWidgetStateEffect 是一个状态值对应的静态界面效果。
type pageWidgetStateEffect struct {
	Visible  *bool
	Disabled *bool
	Copy     pageStateCopy
}

// pageWidgetState 是 widget 自己的一个状态组。
type pageWidgetState struct {
	Initial   string
	OnChanged map[string][]string
	Effects   map[string]pageWidgetStateEffect
}

// pageTrigger 是 widget 实例上的一条触发绑定。
type pageTrigger struct {
	On      string
	Action  string
	Enable  string
	Summary string
}

// pageWidgetInfo 是 ui 槽位里的一个实例。
type pageWidgetInfo struct {
	ID          string
	Ref         string
	Widget      string
	Group       string
	Variants    map[string]string
	Props       []pageProp
	Triggers    []pageTrigger
	States      map[string]pageWidgetState
	Visible     string
	Animation   string
	OnCreated   string
	OnDestroyed string
	Container   string
	// Fields 是 props fields 的字段名，按声明顺序。
	Fields []string
	// Source 是第一条 bind 的 source key。
	Source string
	Nested bool
	Depth  int
}

// triggerAction 返回指定通道的第一个动作名。
func (w pageWidgetInfo) triggerAction(on string) string {
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			if _, name, ok := splitPageAction(trigger.Action); ok {
				return name
			}
			return trigger.Action
		}
	}
	return ""
}

// triggerActions 返回指定通道的全部动作名。
func (w pageWidgetInfo) triggerActions(on string) []string {
	var out []string
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			if _, name, ok := splitPageAction(trigger.Action); ok {
				out = append(out, name)
			} else {
				out = append(out, trigger.Action)
			}
		}
	}
	return out
}

// pageInfo 是 feature.pages 的解析索引。
type pageInfo struct {
	ID                  string
	Name                string
	Summary             string
	Presentation        string // page / dialog / drawer；由 info.presentation 或 route 推导
	IsRoute             bool
	InfoDoc             map[string]any
	WidgetDepthExceeded bool
	Sources             map[string]pageSourceInfo
	Actions             map[string]pageActionInfo
	InitRefs            []string
	Widgets             map[string]pageWidgetInfo
	WidgetOrder         []string
	Fields              map[string]pageFieldInfo
	// Params/Returns 是 info.params / info.returns 的签名；key 是业务场景名。
	Params        map[string]map[string]string
	ParamRequired map[string]map[string]bool
	Returns       map[string]map[string]pageReturnInfo
	// ParamsUsed/ReturnsUsed 记录被导航/打开/关闭步骤实际选择的签名 key。
	ParamsUsed             map[string]bool
	ReturnsUsed            map[string]bool
	FieldUsed              map[string]bool
	FormFields             map[string]bool
	Topics                 map[string]bool
	Receivers              map[string]pageReceiverInfo
	TopicPublishes         map[string][]pageTopicEmit
	TopicSubscribedActions map[string]bool
	// Elements 是 Widgets 的别名，供场景校验按 widget ID 定位。
	Elements map[string]pageWidgetInfo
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
			c.widgetRegistry[name] = spec
		}
	}
	for key := range raw {
		if key == "id" || key == "styles" || key == "summary" || strings.HasPrefix(key, "$") || groupNames[key] {
			continue
		}
		c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: unknown group %s", key)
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
	ID              string
	Params          map[string]string
	ParamRequired   map[string]bool
	Returns         map[string]string
	BusinessReturns []string
	Fields          map[string]string // 返回类型的扁平字段 → sensitivity
	Errors          map[string]bool
	Protocols       []string
	ImplementedBy   []string
}

// checkFeaturePages 校验 feature.pages 的结构、动作编排、来源绑定与广播闭包。
func (c *Checker) checkFeaturePages() {
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		c.rulef("schema.load", "load feature.pages schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	c.loadWidgetRegistry()
	if c.widgetRegistryErr {
		return
	}
	c.pageFlowOps = c.loadPageFlowOps()
	c.pageParamTypes = c.buildPageParamTypes()
	c.pageTypeFamilies = c.loadPageTypeFamilies()
	c.loadPageIndex()
	c.checkPageRouteMounts()
	c.resolvePageContext()
	routeIDs := c.pageRouteIndex()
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
		c.checkPagePageParams(rel, doc, pi)
		c.checkPageRefs(rel, pi)
		c.checkPageEnumRefs(rel, doc)
		c.checkPageWidgets(rel, doc, pi)
		c.checkPageBinds(rel, doc, pi)
		c.checkPageRendererCoverage(rel, pi)
		c.checkPageActionSteps(rel, pi)
		c.checkPageActionFlow(rel, pi)
		c.checkPageTopics(rel, pi)
		c.checkPageActionEffects(rel, pi, routeIDs)
	}
	c.checkTopicGlobal()
	c.checkOpenPageClosure()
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
				ID:            opID,
				Params:        map[string]string{},
				ParamRequired: map[string]bool{},
				Returns:       map[string]string{},
				Fields:        map[string]string{},
				Errors:        map[string]bool{},
				ImplementedBy: stringList(item["implemented_by"]),
			}
			for _, rawParam := range asList(item["params"]) {
				param, _ := asMap(rawParam)
				name := stringValue(param["id"])
				if name == "" {
					continue
				}
				op.Params[name] = stringValue(param["type"])
				op.ParamRequired[name], _ = param["required"].(bool)
			}
			for _, rawReturn := range asList(item["returns"]) {
				ret, _ := asMap(rawReturn)
				name := stringValue(ret["id"])
				if name == "" || name == "err" {
					continue
				}
				typ := stringValue(ret["type"])
				op.Returns[name] = typ
				op.BusinessReturns = append(op.BusinessReturns, name)
				fields := map[string]string{}
				c.collectTypeFields(typ, fields, map[string]bool{})
				for field, sensitivity := range fields {
					if existing, ok := op.Fields[field]; !ok || existing == "" {
						op.Fields[field] = sensitivity
					}
				}
			}
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				if protocol := stringValue(step["protocols"]); protocol != "" {
					op.Protocols = append(op.Protocols, protocol)
				}
				for _, rawErr := range asList(step["errors"]) {
					e, _ := asMap(rawErr)
					if code := stringValue(e["error"]); code != "" {
						op.Errors[code] = true
					}
				}
			}
			out[opID] = op
		}
	}
	return out
}

// pageWidgetStateEffects 解析 states.effects 的静态视觉覆盖。
func pageWidgetStateEffects(raw any) map[string]pageWidgetStateEffect {
	out := map[string]pageWidgetStateEffect{}
	for name, rawEffect := range asMapValue(raw) {
		effect := pageWidgetStateEffect{}
		node, _ := asMap(rawEffect)
		if node != nil {
			if visible, ok := node["visible"].(bool); ok {
				effect.Visible = &visible
			}
			if disabled, ok := node["disabled"].(bool); ok {
				effect.Disabled = &disabled
			}
			if copyNode, ok := asMap(node["copy"]); ok {
				effect.Copy = pageStateCopy{Title: stringValue(copyNode["title"]), Description: stringValue(copyNode["description"])}
			}
		}
		out[name] = effect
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
		minLength, _ := toInt(field["minLength"])
		maxLength, _ := toInt(field["maxLength"])
		out = append(out, pagePropField{
			Name:         stringValue(field["name"]),
			Type:         stringValue(field["type"]),
			Nullable:     boolValue(field["nullable"]),
			Default:      field["default"],
			Expr:         stringValue(field["expr"]),
			Edit:         boolValue(field["edit"]),
			Label:        stringValue(field["label"]),
			Widget:       stringValue(field["widget"]),
			Enum:         stringValue(field["enum"]),
			Render:       stringValue(field["render"]),
			Autocomplete: stringValue(field["autocomplete"]),
			Secret:       boolValue(field["secret"]),
			MinLength:    minLength,
			MaxLength:    maxLength,
		})
	}
	return out
}

// parsePagePropValues 解析 props.values。
func parsePagePropValues(raw any) []pagePropValue {
	var out []pagePropValue
	for _, rawValue := range asList(raw) {
		value, _ := asMap(rawValue)
		if value == nil {
			continue
		}
		out = append(out, pagePropValue{
			Value:    stringValue(value["value"]),
			Label:    stringValue(value["label"]),
			Keywords: stringValue(value["keywords"]),
		})
	}
	return out
}

// parsePageWidgetInfo 解析一个 widget 实例；嵌套 childrens 由 collectNestedPageWidgets 展平。
func parsePageWidgetInfo(item map[string]any) pageWidgetInfo {
	w := pageWidgetInfo{
		ID:        stringValue(item["id"]),
		Ref:       stringValue(item["widget"]),
		Widget:    stringValue(item["widget"]),
		Variants:  map[string]string{},
		States:    map[string]pageWidgetState{},
		Animation: "none",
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
			Values: parsePagePropValues(prop["values"]),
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
	for key, rawState := range asMapValue(item["states"]) {
		state, _ := asMap(rawState)
		if state == nil {
			continue
		}
		onChanged := map[string][]string{}
		for name, rawActions := range asMapValue(state["on_changed"]) {
			onChanged[name] = stringList(rawActions)
		}
		w.States[key] = pageWidgetState{
			Initial:   stringValue(state["initial"]),
			OnChanged: onChanged,
			Effects:   pageWidgetStateEffects(state["effects"]),
		}
	}
	w.Visible = stringValue(item["visible"])
	if animation := stringValue(item["animation"]); animation != "" {
		w.Animation = animation
	}
	w.OnCreated = stringValue(item["on_created"])
	w.OnDestroyed = stringValue(item["on_destroyed"])
	w.Container = stringValue(item["container"])
	for _, rawTrigger := range asList(item["triggers"]) {
		trigger, _ := asMap(rawTrigger)
		if trigger == nil {
			continue
		}
		on := stringValue(trigger["on"])
		action := stringValue(trigger["action"])
		if on != "" && action != "" {
			w.Triggers = append(w.Triggers, pageTrigger{
				On:      on,
				Action:  action,
				Enable:  stringValue(trigger["enable"]),
				Summary: stringValue(trigger["summary"]),
			})
		}
	}
	w.Nested = len(asList(item["childrens"])) > 0
	return w
}

// collectNestedPageWidgets 递归展平嵌套 widget；超过深度上限时停止并标记，避免恶意树耗尽栈。
func collectNestedPageWidgets(pi *pageInfo, parent map[string]any, depth int) {
	if depth >= pageMaxWidgetDepth {
		if len(asList(parent["childrens"])) > 0 {
			pi.WidgetDepthExceeded = true
		}
		return
	}
	for _, raw := range asList(parent["childrens"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		w := parsePageWidgetInfo(item)
		w.Depth = depth + 1
		pi.Widgets[w.ID] = w
		pi.WidgetOrder = append(pi.WidgetOrder, w.ID)
		collectNestedPageWidgets(pi, item, depth+1)
	}
}

func buildPageInfo(id string, doc map[string]any) *pageInfo {
	infoDoc, _ := asMap(doc["info"])
	pi := &pageInfo{
		ID:                     id,
		InfoDoc:                infoDoc,
		Sources:                map[string]pageSourceInfo{},
		Actions:                map[string]pageActionInfo{},
		Widgets:                map[string]pageWidgetInfo{},
		Fields:                 map[string]pageFieldInfo{},
		Params:                 map[string]map[string]string{},
		ParamRequired:          map[string]map[string]bool{},
		Returns:                map[string]map[string]pageReturnInfo{},
		ParamsUsed:             map[string]bool{},
		ReturnsUsed:            map[string]bool{},
		FieldUsed:              map[string]bool{},
		FormFields:             map[string]bool{},
		Topics:                 map[string]bool{},
		Receivers:              map[string]pageReceiverInfo{},
		TopicPublishes:         map[string][]pageTopicEmit{},
		TopicSubscribedActions: map[string]bool{},
	}
	pi.Name = stringValue(infoDoc["name"])
	pi.Summary = stringValue(infoDoc["summary"])
	pi.Presentation = stringValue(infoDoc["presentation"])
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
	for _, raw := range asList(infoDoc["init"]) {
		if ref := stringValue(raw); ref != "" {
			pi.InitRefs = append(pi.InitRefs, ref)
		}
	}
	for _, raw := range asList(infoDoc["topics"]) {
		if name := stringValue(raw); name != "" {
			pi.Topics[name] = true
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
	for key, raw := range asMapValue(doc["receivers"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		receiver := pageReceiverInfo{EmittedBy: stringList(item["emitted_by"]), Actions: stringList(item["actions"])}
		pi.Receivers[key] = receiver
		for _, action := range receiver.Actions {
			pi.TopicSubscribedActions[action] = true
		}
	}
	ui, _ := asMap(doc["ui"])
	for _, slot := range pageSlotOrder {
		for _, raw := range asList(ui[slot]) {
			item, _ := asMap(raw)
			if item == nil {
				continue
			}
			w := parsePageWidgetInfo(item)
			w.Depth = 1
			pi.Widgets[w.ID] = w
			pi.WidgetOrder = append(pi.WidgetOrder, w.ID)
			collectNestedPageWidgets(pi, item, 1)
		}
	}
	pi.Elements = pi.Widgets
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
			info.Params = append(info.Params, pageActionParam{
				ID: stringValue(param["id"]), Type: stringValue(param["type"]),
				Required: boolValue(param["required"]), Description: stringValue(param["description"]),
			})
		}
		for _, rawReturn := range asList(item["returns"]) {
			ret, _ := asMap(rawReturn)
			if ret == nil {
				continue
			}
			info.Returns = append(info.Returns, pageActionReturn{
				ID: stringValue(ret["id"]), Type: stringValue(ret["type"]), Description: stringValue(ret["description"]),
			})
		}
		for _, rawStep := range asList(item["steps"]) {
			step := parsePageStep(rawStep)
			info.Steps = append(info.Steps, step)
			if step.Kind == "broadcasts" && step.Broadcast != "" {
				pi.TopicPublishes[step.Broadcast] = append(pi.TopicPublishes[step.Broadcast], pageTopicEmit{
					Page: id, Action: name, Step: step.ID, Inputs: step.Input,
				})
			}
		}
		pi.Actions[name] = info
	}
	return pi
}

// parsePageStep 解析一个 action step；不做校验。
func parsePageStep(raw any) pageStepInfo {
	item, _ := asMap(raw)
	step := pageStepInfo{
		ID:        stringValue(item["id"]),
		Kind:      stringValue(item["kind"]),
		Summary:   stringValue(item["summary"]),
		Operation: stringValue(item["operation"]),
		Broadcast: stringValue(item["broadcast"]),
		Goto:      stringValue(item["goto"]),
	}
	if views, ok := asMap(item["views"]); ok {
		step.Views = pageStepView{
			Kind:   stringValue(views["kind"]),
			Target: stringValue(views["target"]),
			State:  stringValue(views["state"]),
		}
	}
	for _, rawInput := range asList(item["input"]) {
		in, _ := asMap(rawInput)
		if in == nil {
			continue
		}
		step.Input = append(step.Input, pageStepInput{
			ID:       stringValue(in["id"]),
			Value:    stringValue(in["value"]),
			Type:     stringValue(in["type"]),
			Enum:     in["enum"],
			Required: boolValue(in["required"]),
			Optional: boolValue(in["optional"]),
			Default:  in["default"],
			Secret:   boolValue(in["secret"]),
		})
	}
	for _, rawOutput := range asList(item["output"]) {
		out, _ := asMap(rawOutput)
		if out == nil {
			continue
		}
		step.Output = append(step.Output, pageStepOutput{ID: stringValue(out["id"]), Type: stringValue(out["type"])})
	}
	for _, rawError := range asList(item["errors"]) {
		err, _ := asMap(rawError)
		if err == nil {
			continue
		}
		step.Errors = append(step.Errors, pageErrorInfo{Code: stringValue(err["error"]), Show: stringValue(err["show"]), Field: stringValue(err["field"])})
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
	if len(pi.WidgetOrder) == 0 {
		c.rulef("page-structure", "%s: ui.body must not be empty", rel)
		return
	}
	if pi.WidgetDepthExceeded {
		c.rulef("page-structure", "%s: widget nesting exceeds %d levels", rel, pageMaxWidgetDepth)
	}
	seenWidget := map[string]bool{}
	for _, id := range pi.WidgetOrder {
		if seenWidget[id] {
			c.rulef("page-structure", "%s: duplicate widget id %s", rel, id)
		}
		seenWidget[id] = true
	}
	actionBind := map[string]int{}
	stateBind := map[string]int{}
	lifecycleBind := map[string]int{}
	guarded := map[string]bool{}
	formFieldsByAction := map[string]map[string]bool{}
	rowContextActions := map[string]bool{}
	paginationCount := 0

	initActions := map[string]bool{}
	for _, ref := range pi.InitRefs {
		pageID, name, ok := splitPageAction(ref)
		if !ok || pageID != pi.ID {
			c.rulef("page-structure", "%s: info.init %s must be a full action ID of this page", rel, ref)
			continue
		}
		if _, ok := pi.Actions[name]; !ok {
			c.rulef("page-structure", "%s: info.init action %s is not declared", rel, name)
			continue
		}
		if initActions[name] {
			c.rulef("page-structure", "%s: info.init repeats action %s", rel, name)
		}
		initActions[name] = true
	}
	receiverActions := map[string]string{}
	for topic, receiver := range pi.Receivers {
		for _, name := range receiver.Actions {
			if _, ok := pi.Actions[name]; !ok {
				c.rulef("page-topics", "%s: receivers.%s action %s is not a page action", rel, topic, name)
				continue
			}
			if prev := receiverActions[name]; prev != "" && prev != topic {
				c.rulef("page-topics", "%s: action %s is bound to receivers %s and %s", rel, name, prev, topic)
			}
			receiverActions[name] = topic
		}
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
		if w.Nested != (w.Container != "") {
			c.rulef("page-structure", "%s: widget %s must declare container and childrens together", where, id)
		}
		for stateName, state := range w.States {
			if _, ok := state.OnChanged[state.Initial]; !ok {
				c.rulef("page-structure", "%s: widget %s.states.%s.initial %s is not in on_changed", where, id, stateName, state.Initial)
			}
			for value := range state.Effects {
				if _, ok := state.OnChanged[value]; !ok {
					c.rulef("page-structure", "%s: widget %s.states.%s.effects.%s is not in on_changed", where, id, stateName, value)
				}
			}
			for value, actions := range state.OnChanged {
				for _, actionRef := range actions {
					c.checkPageActionRef(rel, fmt.Sprintf("%s.states.%s.%s", where, stateName, value), actionRef, pi)
					if pageID, action, ok := splitPageAction(actionRef); ok && pageID == pi.ID {
						stateBind[action]++
					}
				}
			}
		}
		if w.Visible != "" {
			c.checkPageGuard(rel, where+".visible", w.Visible, "visible", pi)
			if _, action, ok := splitPageAction(w.Visible); ok {
				guarded[action] = true
			}
		}
		for _, entry := range []struct {
			where string
			ref   string
		}{
			{where + ".on_created", w.OnCreated},
			{where + ".on_destroyed", w.OnDestroyed},
		} {
			if entry.ref == "" {
				continue
			}
			c.checkPageActionRef(rel, entry.where, entry.ref, pi)
			if pageID, action, ok := splitPageAction(entry.ref); ok && pageID == pi.ID {
				lifecycleBind[action]++
			}
		}
		for _, trigger := range w.Triggers {
			if strings.TrimSpace(trigger.Summary) == "" {
				c.rulef("page-widget-binding", "%s: trigger %s requires summary", where, trigger.On)
			}
			pageID, action, ok := splitPageAction(trigger.Action)
			if !ok || pageID != pi.ID {
				c.rulef("page-widget-binding", "%s: trigger %s action %s must be a full action ID of this page", where, trigger.On, trigger.Action)
				continue
			}
			if _, exists := pi.Actions[action]; !exists {
				c.rulef("page-widget-binding", "%s: trigger %s binds unknown action %s", where, trigger.On, action)
				continue
			}
			if spec, registered := c.widgetRegistry[w.Widget]; registered && !spec.Triggers[trigger.On] {
				c.rulef("page-widget-binding", "%s: trigger %s is not declared by widget %s", where, trigger.On, w.Widget)
			}
			actionBind[action]++
			switch {
			case w.Widget == "form" && trigger.On == "submit":
				formFieldsByAction[action] = setOf(w.Fields)
			case trigger.On == "row_click":
				rowContextActions[action] = true
			}
			if trigger.Enable != "" {
				c.checkPageGuard(rel, where+".trigger."+trigger.On+".enable", trigger.Enable, "enabled", pi)
				if _, enabledAction, ok := splitPageAction(trigger.Enable); ok {
					guarded[enabledAction] = true
				}
			}
		}

		c.checkWidgetProps(rel, where, w, pi)

		switch w.Widget {
		case "form":
			if w.triggerAction("submit") == "" {
				c.rulef("page-widget-shape", "%s: form requires submit trigger", where)
			}
			if len(w.Props) == 0 || len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: form requires props fields", where)
			}
			for _, field := range w.Fields {
				pi.FormFields[field] = true
			}
		case "table":
			if len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: table requires props fields", where)
			}
			for _, action := range w.triggerActions("row_click") {
				if !actionHasSource(pi.Actions[action], "row") {
					c.rulef("page-widget-shape", "%s: table action %s must read at least one row.* parameter", where, action)
				}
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
		receiverBound := receiverActions[name] != ""
		stateTransition := stateBind[name]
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
		if receiverBound {
			bindings++
		}
		if stateTransition > 0 {
			bindings++
		}
		if lifecycle > 0 {
			bindings++
		}
		if bindings == 0 && !guarded[name] {
			c.rulef("page-widget-binding", "%s: action %s must be bound by exactly one trigger, info.init, receivers, lifecycle hook or state transition, or referenced by visible/enable", rel, name)
		} else if bindings > 1 {
			c.rulef("page-widget-binding", "%s: action %s is bound by more than one trigger/init/receiver/lifecycle/state transition", rel, name)
		}
		c.checkActionParamsConsumed(rel, name, pi.Actions[name], pi)
	}
	if paginationCount > 1 {
		c.rulef("page-widget-shape", "%s: at most one pagination widget is supported, got %d", rel, paginationCount)
	}
	for name, action := range pi.Actions {
		for param := range sourceLeafSet(action, "form") {
			if !pi.FormFields[param] {
				c.rulef("page-widget-binding", "%s: action %s reads form.%s but no editable props field declares it", rel, name, param)
			}
		}
		rowParams := sourceLeafSet(action, "row")
		if len(rowParams) > 0 && !rowContextActions[name] {
			c.rulef("page-widget-binding", "%s: action %s reads row.* but has no table row_click trigger", rel, name)
		}
		if len(rowParams) == 0 && rowContextActions[name] {
			c.rulef("page-widget-binding", "%s: action %s has no row.* parameter but is bound to a table row_click trigger", rel, name)
		}
	}
	for field := range pi.FormFields {
		if !actionConsumesFormField(pi, field) {
			c.rulef("page-field-binding", "%s: form field %s is not consumed by any operations step", rel, field)
		}
	}
	c.checkPageSources(rel, pi)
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
	seenFields := map[string]bool{}
	seenBinds := map[string]bool{}
	for i, prop := range w.Props {
		if prop.Bind != "" && len(prop.Values) > 0 {
			c.rulef("page-widget-shape", "%s: props[%d] must declare exactly one of bind or values", where, i)
		}
		switch {
		case prop.Bind != "":
			if prop.Bind == "info" {
				if prop.Type == "" {
					c.rulef("page-widget-binds", "%s: props[%d] bind info requires type", where, i)
				}
				for _, field := range prop.Fields {
					if field.Name != "name" && field.Name != "summary" {
						c.rulef("page-widget-binds", "%s: props[%d] info binding field %s must be name or summary", where, i, field.Name)
					}
					if field.Type != "" && !c.pageTypeCompatible(field.Type, "_types.basics.string") {
						c.rulef("page-widget-binds", "%s: props[%d] info field %s type must be string", where, i, field.Name)
					}
					if field.MinLength > 0 && field.MaxLength > 0 && field.MinLength > field.MaxLength {
						c.rulef("page-limits", "%s: props field %s minLength %d must be <= maxLength %d", where, field.Name, field.MinLength, field.MaxLength)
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
				c.rulef("page-widget-binds", "%s: duplicate props bind %s", where, prop.Bind)
			}
			seenBinds[prop.Bind] = true
			if _, ok := pi.Sources[prop.Bind]; !ok {
				c.rulef("page-widget-binds", "%s: props[%d] source %s is not declared", where, i, prop.Bind)
				continue
			}
			if prop.Type == "" {
				c.rulef("page-widget-binds", "%s: props[%d] bind %s requires type", where, i, prop.Bind)
			}
			if len(prop.Fields) == 0 {
				c.rulef("page-widget-binds", "%s: props[%d] bind %s requires fields", where, i, prop.Bind)
			}
			root := c.pageSourceRootType(prop.Bind, pi)
			if root != "" && prop.Type != "" && !c.pageTypeCompatible(prop.Type, root) {
				c.rulef("page-widget-binds", "%s: props[%d] type %s does not match source %s type %s", where, i, prop.Type, prop.Bind, root)
			}
			allowed := c.pageSourceFieldSensitivity(prop.Bind, pi)
			for j, field := range prop.Fields {
				if field.Name == "" || field.Type == "" {
					c.rulef("page-widget-binds", "%s: props[%d].fields[%d] requires name and type", where, i, j)
					continue
				}
				if seenFields[field.Name] {
					c.rulef("page-widget-binds", "%s: duplicate props field %s", where, field.Name)
				}
				seenFields[field.Name] = true
				pi.FieldUsed[field.Name] = true
				if field.Edit {
					pi.FormFields[field.Name] = true
				}
				if sensitivity, ok := allowed[field.Name]; !ok {
					c.rulef("page-widget-binds", "%s: props field %s is not in source %s", where, field.Name, prop.Bind)
				} else if sensitivity == sensitivitySecret {
					if !field.Secret {
						c.rulef("page-field-sensitivity", "%s: secret field %s must declare secret: true", where, field.Name)
					}
					if !field.Edit {
						c.rulef("page-field-sensitivity", "%s: display widget must not bind secret field %s", where, field.Name)
					}
				}
				if field.MinLength > 0 && field.MaxLength > 0 && field.MinLength > field.MaxLength {
					c.rulef("page-limits", "%s: props field %s minLength %d must be <= maxLength %d", where, field.Name, field.MinLength, field.MaxLength)
				}
				if field.Expr != "" {
					if err := validateFieldExpr(field.Expr, setOf(w.Fields)); err != nil {
						c.rulef("page-params", "%s: props field %s expr %q %s", where, field.Name, field.Expr, err)
					}
				}
			}
		case len(prop.Values) > 0:
			if prop.Type != "" || len(prop.Fields) > 0 {
				c.rulef("page-widget-shape", "%s: props[%d] values must not declare type/fields", where, i)
			}
			if w.Widget != "tabs" && w.Widget != "command_palette" {
				c.rulef("page-widget-shape", "%s: props[%d] values is only allowed on tabs or command_palette", where, i)
				continue
			}
			for j, value := range prop.Values {
				if value.Value == "" || value.Label == "" {
					c.rulef("page-widget-shape", "%s: props[%d].values[%d] requires value and label", where, i, j)
					continue
				}
				if w.Widget != "command_palette" {
					continue
				}
				if pageID, action, ok := splitPageAction(value.Value); ok {
					if pageID != pi.ID {
						c.rulef("page-widget-shape", "%s: props[%d].values[%d] action %s must belong to this page", where, i, j, value.Value)
					} else if _, exists := pi.Actions[action]; !exists {
						c.rulef("page-widget-shape", "%s: props[%d].values[%d] action %s is not declared", where, i, j, action)
					}
				} else if _, exists := pi.Actions[value.Value]; !exists {
					c.rulef("page-widget-shape", "%s: props[%d].values[%d] %s must be a page action ID", where, i, j, value.Value)
				}
			}
		default:
			c.rulef("page-widget-shape", "%s: props[%d] must declare bind or values", where, i)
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
			typ = "_types.structures.object"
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
					if input.Value == "form."+param.ID || input.Value == "params."+param.ID {
						consumed = true
					}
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
	for _, step := range action.Steps {
		for _, output := range step.Output {
			if output.ID == id {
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
			bound[prop.Bind][id] = true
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
		for _, widget := range source.Widgets {
			if want[widget] {
				c.rulef("page-widget-binds", "%s: source %s repeats widget %s", rel, key, widget)
			}
			want[widget] = true
			if _, ok := pi.Widgets[widget]; !ok {
				c.rulef("page-widget-binds", "%s: source %s.widgets entry %s is not a page widget", rel, key, widget)
			}
		}
		for widget := range bound[key] {
			if !want[widget] {
				c.rulef("page-widget-binds", "%s: widget %s binds source %s but source.widgets does not list it", rel, widget, key)
			}
		}
		for widget := range want {
			if !bound[key][widget] {
				c.rulef("page-widget-binds", "%s: source %s.widgets lists %s but the widget does not bind the source", rel, key, widget)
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
					c.rulef("page-field-binding", "%s: source %s returns binding requires field", rel, key)
				} else if !actionReturnDeclared(pi.Actions[name], action.Field) {
					c.rulef("page-field-binding", "%s: source %s action %s has no return %s", rel, key, name, action.Field)
				} else if !actionReturnProduced(pi.Actions[name], action.Field) {
					c.rulef("page-field-binding", "%s: source %s return %s of action %s is not produced by any step.output", rel, key, action.Field, name)
				}
			case "params":
				if action.Field != "" && !actionParamDeclared(pi.Actions[name], action.Field) {
					c.rulef("page-field-binding", "%s: source %s action %s has no param %s", rel, key, name, action.Field)
				}
				if action.Field == "" {
					for _, param := range pi.Actions[name].Params {
						if !boundFields[key][param.ID] {
							c.rulef("page-field-binding", "%s: source %s from=params must cover action param %s", rel, key, param.ID)
						}
					}
				}
			default:
				c.rulef("page-field-binding", "%s: source %s action %s from must be params or returns", rel, key, action.Action)
			}
		}
	}
	for key := range bound {
		if _, ok := pi.Sources[key]; !ok && key != "info" {
			c.rulef("page-widget-binds", "%s: widget props.bind %s is not declared in sources", rel, key)
		}
	}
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

// checkPageBinds 校验错误字段引用与字段级约束；props 结构由 checkWidgetProps 校验。
func (c *Checker) checkPageBinds(rel string, _ map[string]any, pi *pageInfo) {
	for actionName, action := range pi.Actions {
		for i, step := range action.Steps {
			for j, entry := range step.Errors {
				if entry.Show != "field" {
					continue
				}
				if entry.Field == "" {
					c.rulef("page-field-refs", "%s: actions.%s.steps[%d].errors[%d] show=field requires field", rel, actionName, i, j)
				} else if _, ok := pi.Fields[entry.Field]; !ok {
					c.rulef("page-field-refs", "%s: actions.%s.steps[%d].errors[%d] field %s is not declared in any widget props.fields", rel, actionName, i, j, entry.Field)
				}
			}
		}
	}
}

// checkPagePageParams 校验 route 页 params 与路由参数一致，非 route 页签名必须被实际使用。
func (c *Checker) checkPagePageParams(rel string, doc map[string]any, pi *pageInfo) {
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
		for _, params := range pi.Params {
			for name := range expected {
				if _, ok := params[name]; !ok {
					c.rulef("page-structure", "%s: info.params missing parameter %s", rel, name)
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
			c.rulef("page-returns", "%s: info.returns.%s is not produced by any close_page", rel, key)
		}
	}
	if len(pi.Returns) > 0 {
		produced := map[string]bool{}
		for _, action := range pi.Actions {
			for _, step := range action.Steps {
				if step.Kind != "views" || step.Views.Kind != "close_page" {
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
					c.rulef("page-returns", "%s: return %s is not produced by any close_page output", rel, name)
				}
			}
		}
	}
}

// checkPageRefs 校验 info.refs 的 from/to 指向实际动作，value 命中 params/returns 签名。
func (c *Checker) checkPageRefs(rel string, pi *pageInfo) {
	refsDoc, _ := asMap(pi.InfoDoc["refs"])
	for _, raw := range asList(refsDoc["inbound"]) {
		ref, _ := asMap(raw)
		from := stringValue(ref["from"])
		value := stringValue(ref["value"])
		pageID, actionName, ok := splitPageAction(from)
		if !ok {
			c.rulef("page-refs", "%s: inbound from %s is not <page>.actions.<action>", rel, from)
			continue
		}
		source := c.pages[pageID]
		if source == nil {
			c.rulef("page-refs", "%s: inbound from page %s does not exist", rel, pageID)
			continue
		}
		action, ok := source.Actions[actionName]
		if !ok {
			c.rulef("page-refs", "%s: inbound from action %s does not exist", rel, from)
			continue
		}
		found := false
		selected := ""
		for _, step := range action.Steps {
			match := (step.Kind == "views" && step.Views.Kind == "open_page" && step.Views.Target == pi.ID) ||
				(step.Kind == "views" && step.Views.Kind == "navigate" && c.pageForRoute(step.Views.Target) == pi)
			if !match {
				continue
			}
			found = true
			selected = pageStepParamSignature(pi, step.Input)
			break
		}
		if !found {
			c.rulef("page-refs", "%s: inbound from %s does not jump to this page", rel, from)
			continue
		}
		if value != "" {
			if _, ok := pi.Params[value]; !ok {
				c.rulef("page-refs", "%s: inbound value %s is not a params key", rel, value)
			}
			if selected != "" && selected != value {
				c.rulef("page-refs", "%s: inbound value %s does not match step params %s", rel, value, selected)
			}
		}
	}
	for _, raw := range asList(refsDoc["outbound"]) {
		ref, _ := asMap(raw)
		to := stringValue(ref["to"])
		value := stringValue(ref["value"])
		toPage, toAction, ok := splitPageAction(to)
		if !ok {
			c.rulef("page-refs", "%s: outbound to %s is not <page>.actions.<action>", rel, to)
			continue
		}
		target := c.pages[toPage]
		if target == nil {
			c.rulef("page-refs", "%s: outbound to page %s does not exist", rel, toPage)
			continue
		}
		action, ok := target.Actions[toAction]
		if !ok {
			c.rulef("page-refs", "%s: outbound to action %s does not exist", rel, to)
			continue
		}
		hosted := false
		for _, step := range action.Steps {
			if step.Kind == "views" && step.Views.Kind == "open_page" && step.Views.Target == pi.ID {
				hosted = true
				break
			}
		}
		if !hosted {
			c.rulef("page-refs", "%s: outbound to %s does not open this page", rel, to)
		}
		if value != "" {
			if _, ok := pi.Returns[value]; !ok {
				c.rulef("page-refs", "%s: outbound value %s is not a returns key", rel, value)
			}
		}
		found := false
		for _, action := range pi.Actions {
			for _, step := range action.Steps {
				if step.Kind == "views" && step.Views.Kind == "close_page" && pageStepReturnSignature(pi, step.Output) == value {
					found = true
				}
			}
		}
		if value != "" && !found {
			c.rulef("page-refs", "%s: outbound value %s is not produced by a close_page", rel, value)
		}
	}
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

// pageRoutePath 返回页面挂载的 route path；找不到返回空串。
func (c *Checker) pageRoutePath(pageID string) string {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/features/routes.yaml"))
	if err != nil {
		return ""
	}
	for _, raw := range asList(doc["routes"]) {
		item, _ := asMap(raw)
		if stringValue(item["page"]) == pageID {
			return stringValue(item["path"])
		}
	}
	return ""
}

// checkPageEnumRefs 校验页面中 enum 引用的存在性。
func (c *Checker) checkPageEnumRefs(rel string, doc map[string]any) {
	var walk func(any)
	walk = func(node any) {
		switch v := node.(type) {
		case map[string]any:
			for key, child := range v {
				if key == "enum" {
					s, _ := child.(string)
					if s != "" {
						switch {
						case strings.HasPrefix(s, "cap.lifecycles."):
							if !c.lifecycleStatesRefExists(s) {
								c.rulef("page-refs", "%s: unknown lifecycle states reference %s", rel, s)
							}
						case strings.HasPrefix(s, "data.enums."):
							if !c.enumDeclared(s) {
								c.rulef("page-refs", "%s: unknown enum %s", rel, s)
							}
						default:
							c.rulef("page-refs", "%s: enum %q must be a data.enums.* or cap.lifecycles.* reference", rel, s)
						}
					}
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(doc)
}

// lifecycleStatesRefExists 校验 cap.lifecycles.<name>[.states[.values]] 引用。
func (c *Checker) lifecycleStatesRefExists(ref string) bool {
	id, action, ok := contractid.SplitLifecycle(ref)
	if !ok {
		return false
	}
	lifecycleIDs, _, _ := c.pageLifecycleIndex()
	if !lifecycleIDs[id] {
		return false
	}
	parts := strings.Split(action, ".")
	switch {
	case action == "":
		return true
	case len(parts) == 1 && parts[0] == "states":
		return true
	case len(parts) == 2 && parts[0] == "states" && parts[1] == "values":
		return true
	}
	return false
}

// checkPageActionSteps 校验 actions.steps 的结构、控制流与输入引用。
func (c *Checker) checkPageActionSteps(rel string, pi *pageInfo) {
	for name, action := range pi.Actions {
		if len(action.Steps) == 0 {
			c.rulef("page-action-steps", "%s: actions.%s.steps must not be empty", rel, name)
			continue
		}
		c.checkPageStepList(rel, "actions."+name+".steps", action.Steps, pi, name)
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
			c.checkPageOperationsStep(where, step, pi)
		case "broadcasts":
			c.checkPageBroadcastStep(where, step, pi)
		case "views":
			c.checkPageViewStep(where, step, pi)
		case "when":
			c.checkPageWhenStep(where, step, index, i)
		default:
			c.rulef("page-action-steps", "%s: kind must be operations/broadcasts/views/when", where)
			continue
		}
		for _, in := range step.Input {
			if in.ID == "" || in.Value == "" {
				c.rulef("page-action-steps", "%s: input requires id and value", where)
				continue
			}
			if in.Required && in.Optional {
				c.rulef("page-params", "%s: input %s cannot be both required and optional", where, in.ID)
			}
			if in.Enum != nil && !validPageEnumSource(in.Enum) {
				c.rulef("page-params", "%s: input %s enum must be a non-empty string or list", where, in.ID)
			}
			if strings.HasPrefix(in.Value, "step.") {
				parts := strings.Split(strings.TrimPrefix(in.Value, "step."), ".")
				if len(parts) < 3 || parts[1] != "output" {
					c.rulef("page-action-steps", "%s: input %s value %s must be step.<id>.output.<name>[.<path>]", where, in.ID, in.Value)
					continue
				}
				producer, ok := index[parts[0]]
				if !ok || producer >= i {
					c.rulef("page-action-steps", "%s: input %s references step %s which is not an earlier step", where, in.ID, parts[0])
					continue
				}
				found := false
				for _, out := range steps[producer].Output {
					if out.ID == parts[2] {
						found = true
						break
					}
				}
				if !found {
					c.rulef("page-action-steps", "%s: input %s references unknown output %s of step %s", where, in.ID, parts[2], parts[0])
				}
			}
			if strings.HasPrefix(in.Value, "topic.") {
				channel := receiverChannelForAction(pi, actionName)
				if channel == "" {
					c.rulef("page-action-steps", "%s: input %s reads topic.* outside a receiver action", where, in.ID)
					continue
				}
				_ = strings.TrimPrefix(in.Value, "topic.")
			}
		}
	}
	c.checkStepReachability(rel, prefix, steps, index)
}

// checkPageOperationsStep 校验 kind=operations 的 operation/source、input/output/errors。
func (c *Checker) checkPageOperationsStep(where string, step pageStepInfo, pi *pageInfo) {
	if step.Views.Kind != "" || step.Broadcast != "" || len(step.When) > 0 {
		c.rulef("page-action-steps", "%s: operations step must not declare views/broadcast/when", where)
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
	if len(op.Protocols) != 1 {
		c.rulef("page-protocol", "%s: operation %s must expose exactly one HTTP protocol", where, operation)
	}
	for _, input := range step.Input {
		typ, ok := op.Params[input.ID]
		if !ok {
			c.rulef("page-params", "%s: input %s is not a parameter of %s", where, input.ID, operation)
			continue
		}
		if input.Type != "" && typ != "" && !c.pageTypeCompatible(input.Type, typ) {
			c.rulef("page-params", "%s: input %s type %s does not match operation type %s", where, input.ID, input.Type, typ)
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
				if input.Optional {
					c.rulef("page-params", "%s: required input %s must not be optional", where, name)
				}
				break
			}
		}
		if !found {
			c.rulef("page-action-steps", "%s: operations step is missing required input %s", where, name)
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
	}
	for _, entry := range step.Errors {
		if !op.Errors[entry.Code] {
			c.rulef("page-lifecycle", "%s: error %s is not in operation %s error closure", where, entry.Code, operation)
		}
		if !c.errorCodeDeclared(entry.Code) {
			c.rulef("page-lifecycle", "%s: error %s is not declared in platform.errors", where, entry.Code)
		}
	}
}

// checkPageBroadcastStep 校验 kind=broadcasts 的频道与载荷。
func (c *Checker) checkPageBroadcastStep(where string, step pageStepInfo, pi *pageInfo) {
	if step.Operation != "" || step.Views.Kind != "" || len(step.When) > 0 {
		c.rulef("page-action-steps", "%s: broadcasts step must not declare operation/views/when", where)
	}
	if len(step.Output) > 0 || len(step.Errors) > 0 {
		c.rulef("page-action-steps", "%s: broadcasts step must not declare output/errors", where)
	}
	if step.Broadcast == "" || !pi.Topics[step.Broadcast] {
		c.rulef("page-topics", "%s: broadcast %q is not declared in info.topics", where, step.Broadcast)
		return
	}
}

// checkPageViewStep 校验 kind=views 的 type 与配套字段。
func (c *Checker) checkPageViewStep(where string, step pageStepInfo, pi *pageInfo) {
	if step.Operation != "" || step.Broadcast != "" || len(step.When) > 0 {
		c.rulef("page-action-steps", "%s: views step must not declare operation/broadcast/when", where)
	}
	if step.Views.Kind == "" {
		c.rulef("page-action-steps", "%s: views.kind is required", where)
		return
	}
	if len(step.Errors) > 0 {
		c.rulef("page-lifecycle", "%s: views step must not declare errors", where)
	}
	allowedInput := step.Views.Kind == "navigate" || step.Views.Kind == "open_page" || step.Views.Kind == "close_page"
	if len(step.Input) > 0 && !allowedInput {
		c.rulef("page-action-steps", "%s: views kind %s must not declare input", where, step.Views.Kind)
	}
	allowedOutput := step.Views.Kind == "open_page" || step.Views.Kind == "close_page"
	if len(step.Output) > 0 && !allowedOutput {
		c.rulef("page-action-steps", "%s: views kind %s must not declare output", where, step.Views.Kind)
	}
	view := step.Views
	switch view.Kind {
	case "navigate":
		if view.Target == "" {
			c.rulef("page-action-effects", "%s: views.navigate requires target route", where)
		}
		if view.State != "" {
			c.rulef("page-action-effects", "%s: views.navigate must not declare state", where)
		}
		c.checkStepTargetParams(where, step, c.pageForRoute(view.Target))
	case "open_page":
		if view.Target == "" {
			c.rulef("page-action-effects", "%s: views.open_page requires target page", where)
		}
		if view.State != "" {
			c.rulef("page-action-effects", "%s: views.open_page must not declare state", where)
		}
		target := c.pages[view.Target]
		if target != nil && target.IsRoute {
			c.rulef("page-container", "%s: open_page target %s must not be route-mounted", where, view.Target)
		}
		c.checkStepTargetParams(where, step, target)
		c.checkStepReturnsByOutputs(where, target, step.Output, step.Input, false)
	case "close_page":
		if pi.IsRoute {
			c.rulef("page-container", "%s: close_page is only allowed in non-route pages", where)
		}
		if view.Target != "" || view.State != "" {
			c.rulef("page-action-effects", "%s: views.close_page must not declare target or state", where)
		}
		c.checkStepReturnsByOutputs(where, pi, step.Output, step.Input, true)
	case "refresh":
		if view.Target == "" {
			c.rulef("page-action-effects", "%s: views.refresh requires target source", where)
		}
		if view.State != "" {
			c.rulef("page-action-effects", "%s: views.refresh must not declare state", where)
		}
		if _, ok := pi.Sources[view.Target]; !ok {
			c.rulef("page-action-effects", "%s: unknown source %s", where, view.Target)
		}
	case "set_state":
		if view.State == "" {
			c.rulef("page-action-steps", "%s: views.set_state requires state", where)
		}
		w, ok := pi.Widgets[view.Target]
		if !ok {
			c.rulef("page-action-steps", "%s: set_state widget %s is not a page widget", where, view.Target)
			return
		}
		parts := strings.Split(view.State, ".")
		if len(parts) != 2 {
			c.rulef("page-action-steps", "%s: set_state.state %s must be <group>.<value>", where, view.State)
			return
		}
		if state, ok := w.States[parts[0]]; !ok {
			c.rulef("page-action-steps", "%s: set_state.state group %s is not a states group of widget %s", where, parts[0], view.Target)
		} else if _, ok := state.OnChanged[parts[1]]; !ok {
			c.rulef("page-action-steps", "%s: set_state value %s is not in %s.on_changed", where, parts[1], parts[0])
		}
	default:
		c.rulef("page-action-effects", "%s: unknown views.kind %s", where, view.Kind)
	}
}

// checkPageWhenStep 校验 kind=when 的分支与输入引用。
func (c *Checker) checkPageWhenStep(where string, step pageStepInfo, index map[string]int, from int) {
	if step.Operation != "" || step.Broadcast != "" || step.Views.Kind != "" {
		c.rulef("page-action-steps", "%s: when step must not declare operation/source/broadcast/views", where)
	}
	if len(step.Output) > 0 || len(step.Errors) > 0 {
		c.rulef("page-action-steps", "%s: when step must not declare output/errors", where)
	}
	if len(step.When) == 0 {
		c.rulef("page-action-steps", "%s: when step requires when branches", where)
	}
	checked := map[string]bool{}
	for _, branch := range step.When {
		if branch.Input == "" || branch.Expr == "" || branch.Goto == "" {
			c.rulef("page-action-steps", "%s: when requires input, expr and goto", where)
			continue
		}
		checked[branch.Input] = true
		found := false
		for _, in := range step.Input {
			if in.ID == branch.Input {
				found = true
				break
			}
		}
		if !found {
			c.rulef("page-action-steps", "%s: when.input %s is not declared in step.input", where, branch.Input)
		}
		if err := validateWhenExpr(branch.Expr); err != nil {
			c.rulef("page-action-steps", "%s: when.expr %q %s", where, branch.Expr, err)
		}
		c.checkStepGoto(where, index, from, step.ID, branch.Goto)
	}
	for _, in := range step.Input {
		if !checked[in.ID] {
			c.rulef("page-action-steps", "%s: when.input %s is not referenced by any branch", where, in.ID)
		}
	}
}

// receiverChannelForAction 返回动作所属的 receiver 频道；没有返回空串。
func receiverChannelForAction(pi *pageInfo, action string) string {
	for topic, receiver := range pi.Receivers {
		for _, name := range receiver.Actions {
			if name == action {
				return topic
			}
		}
	}
	return ""
}

// checkPageActionFlow 校验页面与 flow operation 的双向引用。
func (c *Checker) checkPageActionFlow(rel string, pi *pageInfo) {
	referenced := map[string]bool{}
	for name, action := range pi.Actions {
		for _, step := range action.Steps {
			if step.Kind != "operations" || step.Operation == "" {
				continue
			}
			op, ok := c.pageFlowOps[step.Operation]
			if !ok {
				c.rulef("page-protocol", "%s: action %s references unknown operation %s", rel, name, step.Operation)
				continue
			}
			referenced[step.Operation] = true
			if !containsString(op.ImplementedBy, pi.ID) {
				c.rulef("page-action-flow", "%s: action %s operation %s does not declare implemented_by %s", rel, name, step.Operation, pi.ID)
			}
		}
	}
	for operation, op := range c.pageFlowOps {
		if containsString(op.ImplementedBy, pi.ID) && !referenced[operation] {
			c.rulef("page-action-flow", "%s: operation %s declares implemented_by %s but is not referenced by the page", rel, operation, pi.ID)
		}
	}
}

// checkPageParams 校验 sources.data.params 的 key 与类型来自 flow operation 参数。

// checkPageTopics 校验本页 topic 声明、broadcasts 载荷与 receivers 动作。
func (c *Checker) checkPageTopics(rel string, pi *pageInfo) {
	for name := range pi.Topics {
		if len(pi.TopicPublishes[name]) == 0 {
			c.rulef("page-topics", "%s: topic %s has no broadcasts step", rel, name)
		}
	}
	for topic, receiver := range pi.Receivers {
		if _, ok := pi.Topics[topic]; ok {
			if len(receiver.Actions) == 0 {
				c.rulef("page-topics", "%s: receivers.%s requires actions", rel, topic)
			}
			continue
		}
		declared := false
		for _, other := range c.pages {
			if _, ok := other.Topics[topic]; ok {
				declared = true
				break
			}
		}
		if !declared {
			c.rulef("page-topics", "%s: receivers.%s channel is not declared in any info.topics", rel, topic)
		}
	}
}

// checkTopicGlobal 校验频道全局唯一、receiver/emitter 精确对应与动作绑定。
func (c *Checker) checkTopicGlobal() {
	type owner struct {
		page string
	}
	owners := map[string]owner{}
	channelSenders := map[string]map[string]bool{}
	for id, pi := range c.pages {
		for name := range pi.Topics {
			if prev, ok := owners[name]; ok {
				c.rulef("page-topics", "%s: topic %s is already declared by %s", id, name, prev.page)
				continue
			}
			owners[name] = owner{page: id}
		}
		for name := range pi.TopicPublishes {
			if channelSenders[name] == nil {
				channelSenders[name] = map[string]bool{}
			}
			for _, publish := range pi.TopicPublishes[name] {
				channelSenders[name][id+".actions."+publish.Action] = true
			}
		}
	}
	receiverSenders := map[string]map[string]bool{}
	for id, pi := range c.pages {
		for channel, receiver := range pi.Receivers {
			if receiverSenders[channel] == nil {
				receiverSenders[channel] = map[string]bool{}
			}
			for _, sender := range receiver.EmittedBy {
				receiverSenders[channel][sender] = true
			}
			for _, action := range receiver.Actions {
				if pi.TopicSubscribedActions[action] {
					continue
				}
				c.rulef("page-topics", "%s: receivers.%s action %s is not declared as a receiver action", id, channel, action)
			}
		}
	}
	for name, entry := range owners {
		if len(channelSenders[name]) == 0 {
			c.rulef("page-topics", "%s: topic %s is not broadcast by its owner", entry.page, name)
		}
		if len(receiverSenders[name]) == 0 {
			c.rulef("page-topics", "%s: topic %s has no receivers entry", entry.page, name)
		}
		if !sameStringSet(sortedSetKeys(channelSenders[name]), sortedSetKeys(receiverSenders[name])) {
			c.rulef("page-topics", "%s: topic %s receivers.emitted_by %v must equal broadcast senders %v", entry.page, name, sortedSetKeys(receiverSenders[name]), sortedSetKeys(channelSenders[name]))
		}
	}
	for channel := range receiverSenders {
		if _, ok := owners[channel]; !ok {
			c.rulef("page-topics", "receivers reference undeclared topic %s", channel)
		}
	}
}

// checkPageActionEffects 校验 views 的引用、必需字段与页面联动。
func (c *Checker) checkPageActionEffects(rel string, pi *pageInfo, routeIDs map[string]bool) {
	for name, action := range pi.Actions {
		for i, step := range action.Steps {
			if step.Kind != "views" {
				continue
			}
			where := fmt.Sprintf("%s.actions.%s.steps[%d]", rel, name, i)
			if step.Views.Kind == "navigate" && step.Views.Target != "" && routeIDs != nil && !routeIDs[step.Views.Target] {
				c.rulef("page-action-effects", "%s: unknown route %s", where, step.Views.Target)
			}
			if step.Views.Kind == "open_page" {
				target, ok := c.pages[step.Views.Target]
				if !ok {
					c.rulef("page-action-effects", "%s: unknown page %s", where, step.Views.Target)
				} else if target.IsRoute {
					c.rulef("page-action-effects", "%s: open_page target %s must not be route-mounted", where, step.Views.Target)
				}
			}
			if step.Views.Kind == "refresh" {
				if _, ok := pi.Sources[step.Views.Target]; !ok {
					c.rulef("page-action-effects", "%s: unknown source %s", where, step.Views.Target)
				}
			}
			if step.Views.Kind == "set_state" {
				w, ok := pi.Widgets[step.Views.Target]
				if !ok {
					c.rulef("page-action-effects", "%s: unknown widget %s", where, step.Views.Target)
					continue
				}
				parts := strings.Split(step.Views.State, ".")
				if len(parts) == 2 {
					if state, ok := w.States[parts[0]]; ok {
						if _, ok := state.OnChanged[parts[1]]; !ok {
							c.rulef("page-action-effects", "%s: state %s is not declared by widget %s", where, step.Views.State, step.Views.Target)
						}
					}
				}
			}
		}
	}
}

// checkStepReturnsByOutputs 校验 output 命中目标页 returns 签名，并覆盖 required returns。
func (c *Checker) checkStepReturnsByOutputs(where string, target *pageInfo, outputs []pageStepOutput, inputs []pageStepInput, requireInputs bool) {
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
	for name, ret := range returns {
		if !ret.Required {
			continue
		}
		if !declared[name] {
			c.rulef("page-returns", "%s: %s requires output %s for %s", where, target.ID, name, key)
		}
		if !requireInputs {
			continue
		}
		found := false
		for _, input := range inputs {
			if input.ID == name {
				found = true
				if input.Type != "" && ret.Type != "" && !c.pageTypeCompatible(input.Type, ret.Type) {
					c.rulef("page-returns", "%s: input %s type %s does not match return type %s", where, name, input.Type, ret.Type)
				}
				break
			}
		}
		if !found {
			c.rulef("page-returns", "%s: %s requires input %s for %s", where, target.ID, name, key)
		}
	}
}

// checkStepTargetParams 校验导航/打开页面的 step.input 命中目标页 params 签名并覆盖必填参数。
func (c *Checker) checkStepTargetParams(where string, step pageStepInfo, target *pageInfo) {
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
		if _, ok := target.Params[key][input.ID]; !ok {
			c.rulef("page-action-effects", "%s: input %s is not a parameter of %s for %s", where, input.ID, target.ID, key)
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

// pageStepParamSignature 返回 step.input 命中的 params 签名；无匹配返回空串。
func pageStepParamSignature(target *pageInfo, inputs []pageStepInput) string {
	key, ok := selectPageParamSignature(target, inputs)
	if !ok {
		return ""
	}
	return key
}

// pageStepReturnSignature 返回 step.output 命中的 returns 签名；无匹配返回空串。
func pageStepReturnSignature(target *pageInfo, outputs []pageStepOutput) string {
	key, ok := selectPageReturnSignature(target, outputs)
	if !ok {
		return ""
	}
	return key
}

// pageForRoute 返回 route 挂载的页面；路由不存在或未被页面索引时返回 nil。
func (c *Checker) pageForRoute(routeID string) *pageInfo {
	for pageID, mounted := range c.pageRouteByPage {
		if mounted == routeID {
			return c.pages[pageID]
		}
	}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/features/routes.yaml"))
	if err != nil {
		return nil
	}
	for _, raw := range asList(doc["routes"]) {
		item, _ := asMap(raw)
		if contractid.RouteID(stringValue(item["id"])) != routeID {
			continue
		}
		return c.pages[stringValue(item["page"])]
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

// whenInputRe 与 whenLiteralRe 限定 when.expr 的合法操作数与字面量。
var (
	whenInputRe   = regexp.MustCompile(`^input\.[a-zA-Z0-9_]+(\.[a-zA-Z0-9_]+)*$`)
	whenLiteralRe = regexp.MustCompile(`^(-?[0-9]+(\.[0-9]+)?|true|false|null|"[^"]*"|'[^']*')$`)
)

// validateWhenExpr 校验 when 表达式的语法：input.<name> 与字面量，用 &&/|| 连接。
func validateWhenExpr(expr string) error {
	for _, group := range strings.Split(expr, "||") {
		for _, term := range strings.Split(group, "&&") {
			if err := validateWhenTerm(term); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateWhenTerm(term string) error {
	term = strings.TrimSpace(term)
	for strings.HasPrefix(term, "!") {
		term = strings.TrimSpace(term[1:])
	}
	if term == "" {
		return fmt.Errorf("must not be empty")
	}
	for _, operator := range []string{"==", "!=", ">=", "<=", ">", "<"} {
		if idx := strings.Index(term, operator); idx >= 0 {
			left := strings.TrimSpace(term[:idx])
			right := strings.TrimSpace(term[idx+len(operator):])
			if !whenInputRe.MatchString(left) {
				return fmt.Errorf("left operand %q must be input.<name>", left)
			}
			if !whenLiteralRe.MatchString(right) {
				return fmt.Errorf("right operand %q must be a literal", right)
			}
			return nil
		}
	}
	if !whenInputRe.MatchString(term) {
		return fmt.Errorf("term %q must be input.<name> or input.<name> <op> <literal>", term)
	}
	return nil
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
			next = index[step.Goto]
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

// actionConsumesFormField 判断是否有 step 读取 form.<field>。
func actionConsumesFormField(pi *pageInfo, field string) bool {
	for _, action := range pi.Actions {
		for _, step := range action.Steps {
			for _, input := range step.Input {
				if input.Value == "form."+field {
					return true
				}
			}
		}
	}
	return false
}

// validPageEnumSource 判断 enum 是引用字符串或非空字符串列表。
func validPageEnumSource(raw any) bool {
	switch value := raw.(type) {
	case string:
		return strings.TrimSpace(value) != ""
	case []any:
		return len(value) > 0
	default:
		return false
	}
}

// boolValue 读取布尔值；非布尔按 false。
func boolValue(raw any) bool {
	value, _ := raw.(bool)
	return value
}

// loadPageIndex 解析全部页面为索引；幂等，供 flows/scenario 复用。
func (c *Checker) loadPageIndex() map[string]*pageInfo {
	if c.pages != nil {
		return c.pages
	}
	c.pages = map[string]*pageInfo{}
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		return c.pages
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		c.pages[id] = buildPageInfo(id, doc)
	}
	return c.pages
}

// checkPageSlots 校验页面骨架：只允许五个固定槽位，body 必须非空。
func (c *Checker) checkPageSlots(rel string, doc map[string]any) {
	ui, _ := asMap(doc["ui"])
	if len(asList(ui["body"])) == 0 {
		c.rulef("page-structure", "%s: ui.body must be non-empty", rel)
	}
	for _, slot := range pageSlotOrder {
		raw, ok := ui[slot]
		if !ok {
			continue
		}
		if _, ok := raw.([]any); !ok {
			c.rulef("page-structure", "%s: ui.%s must be a list", rel, slot)
		}
	}
}

// notFoundPageID 返回 feature.routes 的 not_found.page；该页面是唯一允许 route 为空的路由页。
func (c *Checker) notFoundPageID() string {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/features/routes.yaml"))
	if err != nil {
		return ""
	}
	notFound, _ := asMap(doc["not_found"])
	return stringValue(notFound["page"])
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
	routesDoc, err := loadYAML(filepath.Join(c.root, "contracts/features/routes.yaml"))
	if err != nil {
		return
	}
	c.pageRouteByPage = map[string]string{}
	notFound := c.notFoundPageID()
	mounts := map[string][]string{}
	for _, raw := range asList(routesDoc["routes"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		page, _ := item["page"].(string)
		if id == "" || page == "" {
			continue
		}
		route := contractid.RouteID(id)
		if page == notFound {
			c.rulef("route-structure", "contracts/features/routes.yaml: route %s must not mount not_found page %s", route, page)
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
		if _, ok := c.pageRouteByPage[id]; ok || id == notFound {
			pi.IsRoute = true
			if pi.Presentation == "" {
				pi.Presentation = "page"
			}
			if pi.Presentation != "page" {
				c.rulef("page-structure", "%s: route page presentation must be page", id)
			}
			continue
		}
		pi.IsRoute = false
		if pi.Presentation == "" {
			c.rulef("page-structure", "%s: non-route page must declare info.presentation dialog or drawer", id)
		} else if pi.Presentation != "dialog" && pi.Presentation != "drawer" {
			c.rulef("page-structure", "%s: non-route page presentation %s must be dialog or drawer", id, pi.Presentation)
		}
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

// resolvePageStep 为 views.navigate/open_page/close_page 选择签名并记录 usage。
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
	case "close_page":
		if key, ok := selectPageReturnSignature(pi, step.Output); ok && key != "" {
			pi.ReturnsUsed[key] = true
		}
	}
}

// selectPageSignature 选择签名 key：显式 key 必须存在；省略时只允许 0 或 1 个签名。
func selectPageSignature[T any](signatures map[string]T, want string) (string, bool) {
	if want != "" {
		if _, ok := signatures[want]; !ok {
			return want, false
		}
		return want, true
	}
	if len(signatures) == 0 {
		return "", true
	}
	if len(signatures) == 1 {
		for key := range signatures {
			return key, true
		}
	}
	return "", false
}

// pageLifecycleIndex 建立 lifecycle 的 states 与动作索引。
func (c *Checker) pageLifecycleIndex() (map[string]bool, map[string]bool, map[string]map[string]bool) {
	ids := map[string]bool{}
	actions := map[string]bool{}
	states := map[string]map[string]bool{}
	schema, err := c.loadSchemaByType("cap.lifecycles")
	if err != nil {
		return ids, actions, states
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		ids[id] = true
		statesObj, _ := asMap(doc["states"])
		set := map[string]bool{}
		for _, name := range pageLifecycleStateValues(statesObj["values"]) {
			set[name] = true
		}
		states[id] = set
		if _, ok := asMap(doc["create"]); ok {
			actions[id+".create"] = true
		}
		if _, ok := asMap(doc["destroy"]); ok {
			actions[id+".destroy"] = true
		}
		for _, raw := range asList(doc["transitions"]) {
			item, _ := asMap(raw)
			if name, _ := item["id"].(string); name != "" {
				actions[id+".transitions."+name] = true
			}
		}
	}
	return ids, actions, states
}

func pageLifecycleStateValues(raw any) []string {
	var out []string
	for _, item := range asList(raw) {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
			continue
		}
		if m, ok := asMap(item); ok {
			if v, _ := m["value"].(string); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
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

func actionHasSource(action pageActionInfo, prefix string) bool {
	return len(sourceLeafSet(action, prefix)) > 0
}

// pageRouteIndex 建立 feature.routes.* 索引；路由文件路径从 contracts/index.yaml 的 feature.routes 条目读取。
func (c *Checker) pageRouteIndex() map[string]bool {
	ids := map[string]bool{}
	index, err := loadYAML(filepath.Join(c.root, "contracts/index.yaml"))
	if err != nil {
		return nil
	}
	routePath := ""
	for _, raw := range asList(index["entries"]) {
		item, _ := asMap(raw)
		if id, _ := item["id"].(string); id == "feature.routes" {
			routePath, _ = item["path"].(string)
			break
		}
	}
	if routePath == "" {
		return nil
	}
	doc, err := loadYAML(filepath.Join(c.root, "contracts", routePath))
	if err != nil {
		return nil
	}
	for _, raw := range asList(doc["routes"]) {
		item, _ := asMap(raw)
		if id, _ := item["id"].(string); id != "" {
			ids[contractid.RouteID(id)] = true
		}
	}
	return ids
}
