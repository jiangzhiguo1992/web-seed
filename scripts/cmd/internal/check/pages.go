// pages.go 校验 feature.pages 的结构、顶层 widget 放置、动作绑定、排版变体与协议绑定。
//
// 顶层与 map/list 槽位结构由 _meta/feature.pages.yaml 的 validateDoc 校验；
// 这里负责：widget 注册表、顶层 widget 放置、字段/动作/数据/状态绑定、排版与 HTTP 绑定。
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

// widgetIdentifierRe 与 feature.pages 的 page/variant 标识符约束保持一致。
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

// pageCallInfo 是页面动作的一次 service/HTTP 调用。
type pageCallInfo struct {
	Capability string
	Operation  string
	Params     map[string]any
}

// pageEffectInfo 是动作成功后的页面效果。
type pageEffectInfo struct {
	Effect         string
	Route          string
	Page           string
	Topic          string
	State          string
	Value          string
	Sources        []string
	RefreshOnClose []string
}

// pageActionInfo 是页面动作的调用、规则与效果摘要。
// Steps 是 v5 的权威形状；Calls/Effects/OnError/Rules 是从 steps 派生的兼容索引，
// 供 flow/scenario 校验继续复用，避免每个消费方重复解析步骤。
type pageActionInfo struct {
	Calls     []pageCallInfo
	OnError   []string
	Operation string
	Rules     []string
	Guards    []string
	Effects   []pageEffectInfo
	Steps     []pageStepInfo
	Errors    []pageErrorInfo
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

// pageStepOutput 是 call step 暴露的一条产出。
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
	ID             string
	Kind           string
	Summary        string
	Capability     string
	Operation      string
	Route          string
	Page           string
	Topic          string
	Target         string
	Widget         string
	State          string
	Value          string
	Sources        []string
	RefreshOnClose []string
	Input          []pageStepInput
	Output         []pageStepOutput
	Errors         []string
	Rules          []string
	When           []pageStepWhen
	Goto           string
}

// pageFieldBind 是 ui.fields[].bind 的解析结果。
type pageFieldBind struct {
	Read  []pageReadSource
	Write string
	Mode  string
	To    []pageBindTarget
}

// pageReadSource 是字段的一条读取来源。
type pageReadSource struct {
	Source string
	Field  string
}

// pageBindTarget 是字段绑定的 widget/prop 消费点。
type pageBindTarget struct {
	Widget string
	Prop   string
}

// pageErrorInfo 是 ui.errors[] 的错误呈现映射。
type pageErrorInfo struct {
	Code  string
	Show  string
	Field string
}

// pageTopicPayload 是 topic payload 字段。
type pageTopicPayload struct {
	Type     string
	Required bool
}

// pageTopicInfo 是页面 topic 的声明；publish 从 emit step 派生。
type pageTopicInfo struct {
	Summary   string
	Payload   map[string]pageTopicPayload
	Subscribe []string
}

// pageTopicEmit 是一次 topic 发布。
type pageTopicEmit struct {
	Page   string
	Action string
	Step   string
	Inputs []pageStepInput
}

// pageReturnInfo 是 dialog/drawer 的一条出参。
type pageReturnInfo struct {
	Type     string
	Required bool
}

// pageSourceInfo 是页面读侧来源。
type pageSourceInfo struct {
	Capability string
	Operation  string
	Params     map[string]any
}

// pageTabInfo 是 tabs/steps/items 的通用 {value,label} 项；menu 额外使用 Children。
type pageTabInfo struct {
	Value    string
	Label    string
	Children []pageTabInfo
}

// pageCommandInfo 是 command_palette widget 的命令项。
type pageCommandInfo struct {
	Value    string
	Label    string
	Keywords string
}

// pageTrigger 是 widget 实例上的一条触发绑定。
type pageWidgetCondition struct {
	State string
	Value string
}

type pageWidgetState struct {
	Initial string
	Values  map[string]bool
}

type pageTrigger struct {
	On     string
	Action string
}

// pageWidgetInfo 是 ui.slots 的一个实例；props 解包成常用字段，原 map 供通用校验。
type pageWidgetInfo struct {
	ID           string
	Widget       string
	Variant      string
	Variants     map[string]string
	VariantsRaw  map[string]any
	Props        map[string]any
	Triggers     []pageTrigger
	Fields       []string
	Field        string
	X            string
	Series       []string
	Source       string
	Tabs         []pageTabInfo
	Steps        []pageTabInfo
	Items        []pageTabInfo
	Current      string
	Commands     []pageCommandInfo
	States       []string
	WidgetStates map[string]pageWidgetState
	When         []pageWidgetCondition
	Nested       bool
	Depth        int
}

// triggerAction 返回指定通道的第一个动作。
func (w pageWidgetInfo) triggerAction(on string) string {
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			return trigger.Action
		}
	}
	return ""
}

// triggerActions 返回指定通道的全部动作。
func (w pageWidgetInfo) triggerActions(on string) []string {
	var out []string
	for _, trigger := range w.Triggers {
		if trigger.On == on {
			out = append(out, trigger.Action)
		}
	}
	return out
}

// pageInfo 是 feature.pages 的解析索引。
type pageCopyInfo struct {
	Title       string
	Description string
}

type pageInfo struct {
	ID           string
	Presentation string
	Sources      map[string]pageSourceInfo
	Actions      map[string]pageActionInfo
	Init         []pageStepInfo
	InitEffects  []pageEffectInfo
	Widgets      map[string]pageWidgetInfo
	WidgetOrder  []string
	Fields       map[string]bool
	FieldWidget  map[string]string
	Filters      map[string]bool
	ViewStates   map[string]bool
	// Elements 是 Widgets 的别名，供场景校验按 widget ID 定位。
	Elements map[string]pageWidgetInfo
	// Page 对象的入参/出参签名；key 是 route 或来源/接收方页面 ID。
	PageParams        map[string]map[string]string
	PageParamRequired map[string]map[string]bool
	PageReturns       map[string]map[string]pageReturnInfo
	// Copy 是页面全局静态文案；StateCopy 是状态覆盖文案。
	Copy       pageCopyInfo
	StateCopy  map[string]pageCopyInfo
	FieldBinds map[string]pageFieldBind
	Topics     map[string]pageTopicInfo
	// HostPages 是打开本页的宿主页面；close_page 用它选择 returns 签名。
	HostPages              []string
	MaxWidgetDepth         int
	WidgetDepthExceeded    bool
	TopicPublishes         map[string][]pageTopicEmit
	TopicSubscribedActions map[string]bool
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

// checkWidgetVariantSelection 校验主 variant 与多轴 variants 的选择：
// variant 选主轴，variants 的 key 是其余轴；同一轴只能选一个值。
func (c *Checker) checkWidgetVariantSelection(where string, w pageWidgetInfo, spec widgetSpec) {
	if !spec.Page {
		c.rulef("page-widget-shape", "%s: widget %s is not page-placeable (placements must include page)", where, w.Widget)
		return
	}
	primary := widgetPrimaryAxis(spec)
	for axis, raw := range w.VariantsRaw {
		value, ok := raw.(string)
		if !ok || strings.TrimSpace(value) == "" {
			c.rulef("page-widget-shape", "%s: widget %s variants.%s value must be a non-empty string", where, w.Widget, axis)
		}
	}
	if w.Variant != "" {
		variant, ok := widgetVariantByName(spec, w.Variant)
		if !ok {
			c.rulef("page-widget-shape", "%s: widget %s variant %s is not declared", where, w.Widget, w.Variant)
		} else if axis := widgetVariantAxis(variant); axis != primary {
			c.rulef("page-widget-shape", "%s: widget %s variant %s is on axis %s; use variants.%s", where, w.Widget, w.Variant, axis, axis)
		}
	}
	for axis, value := range w.Variants {
		if axis == primary {
			c.rulef("page-widget-shape", "%s: widget %s axis %s is primary; use variant", where, w.Widget, axis)
			continue
		}
		if _, ok := widgetVariantByAxis(spec, axis, value); !ok {
			c.rulef("page-widget-shape", "%s: widget %s axis %s variant %s is not declared", where, w.Widget, axis, value)
		}
	}
	if w.Widget != "page" && w.Variant == "" && len(w.Variants) == 0 && widgetRequiresVariant(spec) {
		c.rulef("page-widget-shape", "%s: widget %s must declare a variant", where, w.Widget)
	}
}

// stringMap 把 YAML map 归一化为 string->string；非字符串值由 schema 校验负责。
func stringMap(v any) map[string]string {
	out := map[string]string{}
	for key, raw := range asMapValue(v) {
		if value, ok := raw.(string); ok && value != "" {
			out[key] = value
		}
	}
	return out
}

// widgetRequiresVariant 只要求“默认行为变体”的 widget 显式选择：
// 默认变体就是 behavior 时，省略 variant 会让实现无从判断具体行为。
func widgetRequiresVariant(spec widgetSpec) bool {
	for _, variant := range spec.Variants {
		if variant.Name == "default" {
			return widgetVariantEffect(variant) == widgetVariantEffectBehavior
		}
	}
	return false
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

// pagePresentationContainers 是挂载形态到页面容器的固定映射。
var pagePresentationContainers = map[string]string{
	"route":  "page",
	"dialog": "dialog",
	"drawer": "drawer",
}

// pageContainerWidgets 是页面容器 widget；容器只能由 presentation 使用，不能作为页面实例。
var pageContainerWidgets = map[string]bool{"page": true, "dialog": true, "drawer": true}

// pageSlotOrder 是页面槽位的固定渲染顺序。
var pageSlotOrder = []string{"header", "footer", "nav", "aside", "body"}

// pageContainerForPresentation 返回挂载形态的容器；未注册形态返回 false。
func pageContainerForPresentation(presentation string) (string, bool) {
	container, ok := pagePresentationContainers[presentation]
	return container, ok
}

// pageForbidsRoute 判断挂载形态是否禁止 route。
func pageForbidsRoute(presentation string) bool {
	return presentation == "dialog" || presentation == "drawer"
}

// pageContainer 判断 widget 是否被某个 presentation 用作页面容器。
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

// parseWidgetProps 解析 _widgets 条目里的 props 白名单。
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

func (c *Checker) checkFeaturePages() {
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		c.rulef("schema.load", "load feature.pages schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	if schema.Limits.MaxWidgetDepth <= 0 {
		c.rulef("schema.required", "feature.pages.limits.max_widget_depth must be >= 1")
		return
	}
	c.pageMaxWidgetDepth = schema.Limits.MaxWidgetDepth
	c.loadWidgetRegistry()
	if c.widgetRegistryErr {
		return
	}
	c.loadPageIndex()
	openedPages := map[string]bool{}
	lifecycleIDs, lifecycleActions, lifecycleStates := c.pageLifecycleIndex()
	serviceIDs := c.pageServiceIndex()
	routeIDs := c.pageRouteIndex()
	c.pageParamTypes = c.buildPageParamTypes()
	c.pageTypeFamilies = c.loadPageTypeFamilies()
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
		pageDoc, _ := asMap(doc["page"])
		if pageName := stringValue(pageDoc["name"]); pageName != stem {
			c.rulef("page-structure", "%s: page.name %q must be %q", rel, pageName, stem)
		}
		pi := c.pages[id]
		if pi == nil {
			continue
		}
		lifecycleID := pageLifecycleID(doc)
		c.checkPagePageParams(rel, doc, pi)
		c.checkPageRefs(rel, doc, pi)
		c.checkPageViewStates(rel, doc, pi)
		c.checkPageLimits(rel, doc)
		c.checkPageActionLifecycle(rel, doc)
		c.checkPageFieldBind(rel, doc, pi)
		c.checkPageSlots(rel, doc)
		c.checkPagePresentation(rel, doc, pi)
		c.checkPageWidgets(rel, doc, pi)
		c.checkPageRendererCoverage(rel, pi)
		c.checkPageCommands(rel, pi)
		c.checkPageTabs(rel, pi)
		c.checkPageSteps(rel, pi)
		c.checkPageMenu(rel, pi)
		c.checkPageActionSteps(rel, pi)
		c.checkPageTopics(rel, pi)
		c.checkPageActionEffects(rel, doc, pi, routeIDs, openedPages)
		c.checkPageProtocol(rel, pi)
		c.checkPageNode(rel, doc, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
	}
	c.checkTopicClosure()
	c.checkTopicRefreshOverlap()
	c.checkOpenPageClosure(openedPages)
}

// loadWidgetRegistry 解析 _meta/_widgets.yaml；注册表不进入 contract 实例扫描。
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
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: page widget must not declare variants; use presentation")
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

// checkPagePresentation 校验展示形态与容器；挂载关系由 checkPageRouteBindings 统一校验。
func (c *Checker) checkPagePresentation(rel string, doc map[string]any, pi *pageInfo) {
	pageDoc, _ := asMap(doc["page"])
	name := stringValue(pageDoc["presentation"])
	container, ok := pageContainerForPresentation(name)
	if !ok {
		c.rulef("page-presentation", "%s: page.presentation %q must be route, dialog or drawer", rel, name)
		return
	}
	if _, ok := c.widgetRegistry[container]; !ok {
		c.rulef("page-presentation", "%s: presentation %s container %s is not registered", rel, name, container)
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
func (c *Checker) checkOpenPageClosure(opened map[string]bool) {
	for id, pi := range c.pages {
		if !pageForbidsRoute(pi.Presentation) {
			continue
		}
		if !opened[id] {
			c.rulef("page-presentation", "%s: non-route page must be opened by an open_page effect", id)
		}
	}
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
		c.pages[id] = buildPageInfo(id, doc, c.pageMaxWidgetDepth)
	}
	return c.pages
}

// buildPageInfo 从页面文档构建解析索引；不做校验。
// v5 的权威形状是 page/ui/sources/actions.steps；Calls/Effects/OnError/Rules 是为
// flow/scenario 校验保留的派生索引，避免所有消费方重复解析 steps。
// collectNestedPageWidgets 递归展平嵌套 widget；超过深度上限时停止并标记，避免恶意树耗尽栈。
func collectNestedPageWidgets(pi *pageInfo, parent map[string]any, depth, maxDepth int) {
	if maxDepth > 0 && depth >= maxDepth {
		if len(asList(parent["widgets"])) > 0 {
			pi.WidgetDepthExceeded = true
		}
		return
	}
	for _, raw := range asList(parent["widgets"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		w := parsePageWidgetInfo(item)
		w.Depth = depth + 1
		pi.Widgets[w.ID] = w
		pi.WidgetOrder = append(pi.WidgetOrder, w.ID)
		collectNestedPageWidgets(pi, item, depth+1, maxDepth)
	}
}

// parsePageWidgetInfo 解析一个 widget 实例；嵌套 widgets 由 collectNestedPageWidgets 展平。
func parsePageWidgetInfo(item map[string]any) pageWidgetInfo {
	props := asMapValue(item["props"])
	w := pageWidgetInfo{
		ID:           stringValue(item["id"]),
		Widget:       stringValue(item["widget"]),
		Variant:      stringValue(item["variant"]),
		Variants:     stringMap(item["variants"]),
		VariantsRaw:  asMapValue(item["variants"]),
		Props:        props,
		Field:        stringValue(props["field"]),
		X:            stringValue(props["x"]),
		Series:       stringList(props["series"]),
		Source:       stringValue(props["source"]),
		Fields:       stringList(props["fields"]),
		States:       stringList(item["states"]),
		WidgetStates: map[string]pageWidgetState{},
	}
	for key, raw := range asMapValue(item["widget_states"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		state := pageWidgetState{Initial: stringValue(item["initial"]), Values: map[string]bool{}}
		for _, rawValue := range asList(item["values"]) {
			if value := stringValue(rawValue); value != "" {
				state.Values[value] = true
			}
		}
		w.WidgetStates[key] = state
	}
	for _, rawTab := range asList(props["tabs"]) {
		tab, _ := asMap(rawTab)
		if tab == nil {
			continue
		}
		w.Tabs = append(w.Tabs, pageTabInfo{Value: stringValue(tab["value"]), Label: stringValue(tab["label"])})
	}
	for _, rawStep := range asList(props["steps"]) {
		step, _ := asMap(rawStep)
		if step == nil {
			continue
		}
		w.Steps = append(w.Steps, pageTabInfo{Value: stringValue(step["value"]), Label: stringValue(step["label"])})
	}
	var parseItems func([]any) []pageTabInfo
	parseItems = func(raws []any) []pageTabInfo {
		var items []pageTabInfo
		for _, rawItem := range raws {
			item, _ := asMap(rawItem)
			if item == nil {
				continue
			}
			items = append(items, pageTabInfo{
				Value:    stringValue(item["value"]),
				Label:    stringValue(item["label"]),
				Children: parseItems(asList(item["children"])),
			})
		}
		return items
	}
	w.Items = parseItems(asList(props["items"]))
	w.Current = stringValue(props["current"])
	for _, rawCommand := range asList(props["commands"]) {
		command, _ := asMap(rawCommand)
		if command == nil {
			continue
		}
		w.Commands = append(w.Commands, pageCommandInfo{
			Value:    stringValue(command["value"]),
			Label:    stringValue(command["label"]),
			Keywords: stringValue(command["keywords"]),
		})
	}
	for _, rawTrigger := range asList(item["triggers"]) {
		trigger, _ := asMap(rawTrigger)
		if trigger == nil {
			continue
		}
		on := stringValue(trigger["on"])
		action := stringValue(trigger["action"])
		if on != "" && action != "" {
			w.Triggers = append(w.Triggers, pageTrigger{On: on, Action: action})
		}
	}
	for _, rawWhen := range asList(item["when"]) {
		when, _ := asMap(rawWhen)
		if when == nil {
			continue
		}
		w.When = append(w.When, pageWidgetCondition{State: stringValue(when["state"]), Value: stringValue(when["value"])})
	}
	w.Nested = len(asList(item["widgets"])) > 0
	return w
}

func buildPageInfo(id string, doc map[string]any, maxDepth ...int) *pageInfo {
	limit := 0
	if len(maxDepth) > 0 {
		limit = maxDepth[0]
	}
	pi := &pageInfo{
		ID:                     id,
		MaxWidgetDepth:         limit,
		Sources:                map[string]pageSourceInfo{},
		Actions:                map[string]pageActionInfo{},
		Widgets:                map[string]pageWidgetInfo{},
		Fields:                 map[string]bool{},
		FieldWidget:            map[string]string{},
		Filters:                map[string]bool{},
		ViewStates:             map[string]bool{},
		PageParams:             map[string]map[string]string{},
		PageParamRequired:      map[string]map[string]bool{},
		PageReturns:            map[string]map[string]pageReturnInfo{},
		FieldBinds:             map[string]pageFieldBind{},
		Topics:                 map[string]pageTopicInfo{},
		StateCopy:              map[string]pageCopyInfo{},
		TopicPublishes:         map[string][]pageTopicEmit{},
		TopicSubscribedActions: map[string]bool{},
	}
	pageDoc, _ := asMap(doc["page"])
	pi.Presentation = stringValue(pageDoc["presentation"])
	for signature, raw := range asMapValue(pageDoc["params"]) {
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
		pi.PageParams[signature] = params
		pi.PageParamRequired[signature] = required
	}
	for signature, raw := range asMapValue(pageDoc["returns"]) {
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
		pi.PageReturns[signature] = returns
	}
	for _, raw := range asList(pageDoc["init"]) {
		pi.Init = append(pi.Init, parsePageStep(raw))
	}
	viewStatesDoc, _ := asMap(pageDoc["view_states"])
	pi.Copy = parsePageCopy(viewStatesDoc["copy"])
	for key, raw := range asMapValue(viewStatesDoc["states"]) {
		pi.ViewStates[key] = true
		item, _ := asMap(raw)
		if copy := parsePageCopy(item["copy"]); copy.Title != "" || copy.Description != "" {
			pi.StateCopy[key] = copy
		}
	}
	sourcesDoc, _ := asMap(doc["sources"])
	for key, raw := range asMapValue(sourcesDoc["data"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		capability, _ := item["capability"].(string)
		operation, _ := item["operation"].(string)
		pi.Sources[key] = pageSourceInfo{Capability: capability, Operation: operation, Params: asMapValue(item["params"])}
	}
	for _, raw := range asList(sourcesDoc["fields"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		pi.Fields[name] = true
		pi.FieldWidget[name] = stringValue(item["widget"])
		bind, _ := asMap(item["bind"])
		if bind == nil {
			continue
		}
		entry := pageFieldBind{
			Write: stringValue(bind["write"]),
			Mode:  stringValue(bind["mode"]),
		}
		for _, rawRead := range asList(bind["read"]) {
			read, _ := asMap(rawRead)
			if read == nil {
				continue
			}
			entry.Read = append(entry.Read, pageReadSource{Source: stringValue(read["source"]), Field: stringValue(read["field"])})
		}
		for _, rawTo := range asList(bind["to"]) {
			to, _ := asMap(rawTo)
			if to == nil {
				continue
			}
			entry.To = append(entry.To, pageBindTarget{Widget: stringValue(to["widget"]), Prop: stringValue(to["prop"])})
		}
		pi.FieldBinds[name] = entry
	}
	for _, raw := range asList(sourcesDoc["filters"]) {
		item, _ := asMap(raw)
		if name := stringValue(item["id"]); name != "" {
			pi.Filters[name] = true
		}
	}
	for key, raw := range asMapValue(doc["topics"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		topic := pageTopicInfo{Summary: stringValue(item["summary"]), Payload: map[string]pageTopicPayload{}}
		for _, rawPayload := range asList(item["payload"]) {
			payload, _ := asMap(rawPayload)
			name := stringValue(payload["id"])
			if name == "" {
				continue
			}
			required, _ := payload["required"].(bool)
			topic.Payload[name] = pageTopicPayload{Type: stringValue(payload["type"]), Required: required}
		}
		for _, rawSub := range asList(item["subscribe"]) {
			sub, _ := asMap(rawSub)
			action := stringValue(sub["action"])
			if action == "" {
				continue
			}
			topic.Subscribe = append(topic.Subscribe, action)
			pi.TopicSubscribedActions[action] = true
		}
		pi.Topics[key] = topic
	}
	for _, rawRef := range asList(asMapValue(pageDoc["refs"])["inbound"]) {
		ref, _ := asMap(rawRef)
		kind := stringValue(ref["kind"])
		if kind == "dialog" || kind == "drawer" {
			if from := stringValue(ref["from"]); from != "" {
				pi.HostPages = append(pi.HostPages, from)
			}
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
			collectNestedPageWidgets(pi, item, 1, limit)
		}
	}
	pi.Elements = pi.Widgets
	for name, raw := range asMapValue(doc["actions"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		info := pageActionInfo{
			Operation: stringValue(item["operation"]),
		}
		if guard, _ := asMap(item["available_when"]); guard != nil {
			info.Guards = stringList(guard["rules"])
		}
		for _, rawError := range asList(item["errors"]) {
			err, _ := asMap(rawError)
			if code := stringValue(err["error"]); code != "" {
				info.Errors = append(info.Errors, pageErrorInfo{Code: code, Show: stringValue(err["show"]), Field: stringValue(err["field"])})
			}
		}
		for _, rawStep := range asList(item["steps"]) {
			step := parsePageStep(rawStep)
			info.Steps = append(info.Steps, step)
			info.OnError = append(info.OnError, step.Errors...)
			info.Rules = append(info.Rules, step.Rules...)
			switch step.Kind {
			case "backend":
				info.Calls = append(info.Calls, pageCallInfo{
					Capability: step.Capability,
					Operation:  step.Operation,
					Params:     stepInputParams(step),
				})
			case "navigate":
				info.Effects = append(info.Effects, pageEffectInfo{Effect: "navigate", Route: step.Route})
			case "open_page":
				info.Effects = append(info.Effects, pageEffectInfo{Effect: "open_page", Page: step.Page, RefreshOnClose: step.RefreshOnClose})
			case "close_page":
				info.Effects = append(info.Effects, pageEffectInfo{Effect: "close_page"})
			case "refresh":
				info.Effects = append(info.Effects, pageEffectInfo{Effect: "refresh", Sources: step.Sources})
			}
		}
		for _, step := range info.Steps {
			if step.Kind == "emit" {
				pi.TopicPublishes[step.Topic] = append(pi.TopicPublishes[step.Topic], pageTopicEmit{
					Page: id, Action: name, Step: step.ID, Inputs: step.Input,
				})
			}
		}
		pi.Actions[name] = info
	}
	for _, step := range pi.Init {
		switch step.Kind {
		case "navigate":
			pi.InitEffects = append(pi.InitEffects, pageEffectInfo{Effect: "navigate", Route: step.Route})
		case "open_page":
			pi.InitEffects = append(pi.InitEffects, pageEffectInfo{Effect: "open_page", Page: step.Page, RefreshOnClose: step.RefreshOnClose})
		case "close_page":
			pi.InitEffects = append(pi.InitEffects, pageEffectInfo{Effect: "close_page"})
		case "refresh":
			pi.InitEffects = append(pi.InitEffects, pageEffectInfo{Effect: "refresh", Sources: step.Sources})
		case "emit":
			pi.TopicPublishes[step.Topic] = append(pi.TopicPublishes[step.Topic], pageTopicEmit{
				Page: id, Action: "init", Step: step.ID, Inputs: step.Input,
			})
		}
	}
	return pi
}

func parsePageCopy(raw any) pageCopyInfo {
	item, _ := asMap(raw)
	return pageCopyInfo{Title: stringValue(item["title"]), Description: stringValue(item["description"])}
}

// parsePageStep 解析一个 action step；不做校验。
func parsePageStep(raw any) pageStepInfo {
	item, _ := asMap(raw)
	step := pageStepInfo{
		ID:             stringValue(item["id"]),
		Kind:           stringValue(item["kind"]),
		Summary:        stringValue(item["summary"]),
		Capability:     stringValue(item["capability"]),
		Operation:      stringValue(item["operation"]),
		Route:          stringValue(item["route"]),
		Page:           stringValue(item["page"]),
		Topic:          stringValue(item["topic"]),
		Target:         stringValue(item["target"]),
		Widget:         stringValue(item["widget"]),
		State:          stringValue(item["state"]),
		Value:          stringValue(item["value"]),
		Sources:        stringList(item["sources"]),
		RefreshOnClose: stringList(item["refresh_on_close"]),
		Errors:         stringList(item["errors"]),
		Rules:          stringList(item["rules"]),
		Goto:           stringValue(item["goto"]),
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
	for _, rawWhen := range asList(item["when"]) {
		branch, _ := asMap(rawWhen)
		if branch == nil {
			continue
		}
		step.When = append(step.When, pageStepWhen{Input: stringValue(branch["input"]), Expr: stringValue(branch["expr"]), Goto: stringValue(branch["goto"])})
	}
	return step
}

// stepInputParams 把 step.input 转成旧 params 形状，供 flow/scenario 复用。
func stepInputParams(step pageStepInfo) map[string]any {
	out := map[string]any{}
	for _, in := range step.Input {
		param := map[string]any{"from": in.Value}
		if in.Type != "" {
			param["type"] = in.Type
		}
		if in.Enum != nil {
			param["enum"] = in.Enum
		}
		if in.Required {
			param["required"] = true
		}
		if in.Optional {
			param["optional"] = true
		}
		if in.Default != nil {
			param["default"] = in.Default
		}
		if in.Secret {
			param["secret"] = true
		}
		out[in.ID] = param
	}
	return out
}

func boolValue(raw any) bool {
	value, _ := raw.(bool)
	return value
}

// checkPageWidgets 校验 widget 注册、顶层放置、字段/数据/状态/动作绑定。
func (c *Checker) checkPageWidgets(rel string, doc map[string]any, pi *pageInfo) {
	if len(pi.WidgetOrder) == 0 {
		c.rulef("page-structure", "%s: ui.body must not be empty", rel)
		return
	}
	if pi.WidgetDepthExceeded {
		c.rulef("page-structure", "%s: widget nesting exceeds %d levels", rel, pi.MaxWidgetDepth)
	}
	seenWidget := map[string]bool{}
	for _, id := range pi.WidgetOrder {
		if seenWidget[id] {
			c.rulef("page-structure", "%s: duplicate widget id %s", rel, id)
		}
		seenWidget[id] = true
	}
	usedWidgetState := map[string]bool{}
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		if w.Nested && w.Widget != "flex" {
			c.rulef("page-structure", "%s: widget %s declares widgets but %s is not a container", rel, id, w.Widget)
		}
		for _, cond := range w.When {
			state, ok := w.WidgetStates[cond.State]
			if !ok {
				c.rulef("page-widget-binding", "%s: widget %s when.state %s is not a local_state", rel, id, cond.State)
				continue
			}
			if !state.Values[cond.Value] {
				c.rulef("page-widget-binding", "%s: widget %s when.value %s is not in %s.values", rel, id, cond.Value, cond.State)
			}
			usedWidgetState[id+"\x00"+cond.State] = true
		}
		for name, state := range w.WidgetStates {
			if !state.Values[state.Initial] {
				c.rulef("page-structure", "%s: widget %s.widget_states.%s.initial %s is not in values", rel, id, name, state.Initial)
			}
			if !usedWidgetState[id+"\x00"+name] {
				c.rulef("page-widget-binding", "%s: widget %s.widget_states.%s is not referenced by its when", rel, id, name)
			}
		}
	}
	sourcesDoc, _ := asMap(doc["sources"])
	seenField := map[string]bool{}
	for i, raw := range asList(sourcesDoc["fields"]) {
		field, _ := asMap(raw)
		name := stringValue(field["id"])
		if name == "" {
			continue
		}
		if seenField[name] {
			c.rulef("page-structure", "%s: duplicate field %s at sources.fields[%d]", rel, name, i)
		}
		seenField[name] = true
	}
	seenFilter := map[string]bool{}
	for i, raw := range asList(sourcesDoc["filters"]) {
		filter, _ := asMap(raw)
		name := stringValue(filter["id"])
		if name == "" {
			continue
		}
		if seenFilter[name] {
			c.rulef("page-structure", "%s: duplicate filter %s at sources.filters[%d]", rel, name, i)
		}
		seenFilter[name] = true
	}
	actionBind := map[string]int{}
	formFieldsByAction := map[string]map[string]bool{}
	rowContextActions := map[string]bool{}
	fieldPlaced := map[string]bool{}
	filterCount := 0
	paginationCount := 0
	stateBound := map[string]bool{}

	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		where := fmt.Sprintf("%s.ui.%s", rel, id)
		spec, registered := c.widgetRegistry[w.Widget]
		if !registered {
			c.rulef("page-widget-registry", "%s: widget %s is not registered in _meta/_widgets.yaml", where, w.Widget)
		} else {
			if !c.pageWidgetUsable(w.Widget) {
				c.rulef("page-renderer", "%s: widget %s is not a renderable page widget", where, w.Widget)
			}
			c.checkWidgetVariantSelection(where, w, spec)
			c.checkWidgetProps(where, w, spec, pi)
		}
		for _, trigger := range w.Triggers {
			if registered && !spec.Triggers[trigger.On] {
				c.rulef("page-widget-binding", "%s: trigger %s is not declared by widget %s", where, trigger.On, w.Widget)
			}
			if _, ok := pi.Actions[trigger.Action]; !ok {
				c.rulef("page-widget-binding", "%s: trigger %s binds unknown action %s", where, trigger.On, trigger.Action)
				continue
			}
			actionBind[trigger.Action]++
			switch {
			case w.Widget == "form" && (trigger.On == "submit" || trigger.On == "aux"):
				formFieldsByAction[trigger.Action] = setOf(w.Fields)
			case trigger.On == "row":
				rowContextActions[trigger.Action] = true
			}
		}
		for _, state := range w.States {
			if !pi.ViewStates[state] {
				c.rulef("page-widget-binding", "%s: state %s is not declared in page.view_states.states", where, state)
				continue
			}
			stateBound[state] = true
		}

		switch w.Widget {
		case "form":
			if w.triggerAction("submit") == "" {
				c.rulef("page-widget-shape", "%s: form requires submit trigger", where)
			}
			for _, field := range w.Fields {
				if !pi.Fields[field] {
					c.rulef("page-widget-shape", "%s: unknown field %s", where, field)
					continue
				}
				if pi.FieldWidget[field] == "" {
					c.rulef("page-widget-shape", "%s: form field %s must declare widget", where, field)
				}
				fieldPlaced[field] = true
			}
		case "table":
			if w.Source == "" {
				c.rulef("page-widget-shape", "%s: table requires source", where)
			} else {
				c.checkSourceColumns(where, pi, w.Source, w.Fields, fieldPlaced)
			}
			for _, action := range w.triggerActions("row") {
				if !actionHasSource(pi.Actions[action], "row") {
					c.rulef("page-widget-shape", "%s: table action %s must read at least one row.* parameter", where, action)
				}
			}
		case "detail":
			if w.Source == "" {
				c.rulef("page-widget-shape", "%s: detail requires source", where)
			} else {
				c.checkSourceColumns(where, pi, w.Source, w.Fields, fieldPlaced)
			}
		case "timeline":
			if w.Source == "" {
				c.rulef("page-widget-shape", "%s: timeline requires source", where)
			} else {
				c.checkSourceColumns(where, pi, w.Source, w.Fields, fieldPlaced)
			}
		case "chart":
			if w.Source == "" || w.X == "" {
				c.rulef("page-widget-shape", "%s: chart requires source and x", where)
			}
			if len(w.Series) == 0 {
				c.rulef("page-widget-shape", "%s: chart requires at least one series", where)
			}
			for _, series := range w.Series {
				if series == w.X {
					c.rulef("page-widget-shape", "%s: chart x %s must not also be a series", where, w.X)
				}
			}
			if w.Source != "" {
				columns := append([]string{}, w.Series...)
				if w.X != "" {
					columns = append([]string{w.X}, columns...)
				}
				c.checkSourceColumns(where, pi, w.Source, columns, fieldPlaced)
			}
		case "pagination":
			paginationCount++
			if w.Source == "" {
				c.rulef("page-widget-shape", "%s: pagination requires source", where)
			} else if _, ok := pi.Sources[w.Source]; !ok {
				c.rulef("page-widget-shape", "%s: unknown source %s", where, w.Source)
			} else {
			}
		case "field":
			if w.Field == "" || !pi.Fields[w.Field] {
				c.rulef("page-widget-shape", "%s: field widget requires a declared field", where)
				continue
			}
			fieldPlaced[w.Field] = true
		case "filters":
			filterCount++
		case "text":
			if w.Field != "title" && w.Field != "description" {
				c.rulef("page-widget-shape", "%s: text field must be title or description", where)
			}
			copy := pi.Copy
			for _, state := range w.States {
				if scoped, ok := pi.StateCopy[state]; ok {
					copy = scoped
					break
				}
			}
			if (w.Field == "title" && copy.Title == "") || (w.Field == "description" && copy.Description == "") {
				c.rulef("page-widget-shape", "%s: copy.%s is not declared", where, w.Field)
			}
		case "button", "toggle":
			if len(w.Triggers) == 0 {
				c.rulef("page-widget-shape", "%s: %s requires a trigger binding", where, w.Widget)
			}
		}
	}

	for name := range pi.Actions {
		if pi.TopicSubscribedActions[name] {
			if actionBind[name] != 0 {
				c.rulef("page-widget-binding", "%s: action %s is subscribed by a topic; it must not also have a trigger", rel, name)
			}
			continue
		}
		if actionBind[name] != 1 {
			c.rulef("page-widget-binding", "%s: action %s must be bound by exactly one trigger, got %d", rel, name, actionBind[name])
		}
	}
	for name := range pi.Fields {
		if !fieldPlaced[name] {
			c.rulef("page-widget-shape", "%s: field %s is not placed in any widget", rel, name)
		}
	}
	if len(pi.Filters) > 0 && filterCount != 1 {
		c.rulef("page-widget-shape", "%s: filters require exactly one filters widget, got %d", rel, filterCount)
	}
	if len(pi.Filters) == 0 && filterCount > 0 {
		c.rulef("page-widget-shape", "%s: filters widget requires sources.filters", rel)
	}
	if paginationCount > 1 {
		c.rulef("page-widget-shape", "%s: at most one pagination widget is supported, got %d", rel, paginationCount)
	}
	for key, raw := range asMapValue(asMapValue(asMapValue(doc["page"])["view_states"])["states"]) {
		state, _ := asMap(raw)
		enabled := true
		if rawEnabled, ok := state["enabled"]; ok {
			if value, ok := rawEnabled.(bool); ok {
				enabled = value
			}
		}
		if !enabled {
			continue
		}
		if !stateBound[key] {
			c.rulef("page-widget-binding", "%s: enabled view_state %s is not bound by any widget states", rel, key)
		}
	}
	for name, action := range pi.Actions {
		for param := range sourceLeafSet(action, "form") {
			if !formFieldsByAction[name][param] {
				c.rulef("page-widget-binding", "%s: action %s reads form.%s but no bound form field declares it", rel, name, param)
			}
		}
		rowParams := sourceLeafSet(action, "row")
		if len(rowParams) > 0 && !rowContextActions[name] {
			c.rulef("page-widget-binding", "%s: action %s reads row.* but has no table row trigger", rel, name)
		}
		if len(rowParams) == 0 && rowContextActions[name] {
			c.rulef("page-widget-binding", "%s: action %s has no row.* parameter but is bound to a table row trigger", rel, name)
		}
	}
}

// checkWidgetProps 校验实例 props 是否在 _widgets 声明的白名单内，并匹配 kind。
func (c *Checker) checkWidgetProps(where string, w pageWidgetInfo, spec widgetSpec, pi *pageInfo) {
	for key := range w.Props {
		prop, ok := spec.Props[key]
		if !ok {
			c.rulef("page-widget-props", "%s: prop %s is not declared by widget %s", where, key, w.Widget)
			continue
		}
		if !widgetPropValueOK(prop.Kind, w.Props[key], pi) {
			c.rulef("page-widget-props", "%s: prop %s must be a valid %s", where, key, prop.Kind)
		}
	}
	for key, prop := range spec.Props {
		if !prop.Required {
			continue
		}
		if _, ok := w.Props[key]; !ok {
			c.rulef("page-widget-props", "%s: widget %s requires prop %s", where, w.Widget, key)
		}
	}
}

// widgetPropValueOK 按 props.kind 校验实例值。
func widgetPropValueOK(kind string, raw any, pi *pageInfo) bool {
	switch kind {
	case "string":
		value, ok := raw.(string)
		return ok && strings.TrimSpace(value) != ""
	case "bool":
		_, ok := raw.(bool)
		return ok
	case "int":
		_, ok := toInt(raw)
		return ok
	case "field":
		value, ok := raw.(string)
		return ok && pi.Fields[value]
	case "field_list":
		return stringListOK(raw, func(value string) bool { return pi.Fields[value] })
	case "source":
		value, ok := raw.(string)
		return ok && pi.Sources[value].Capability != ""
	case "action":
		value, ok := raw.(string)
		_, exists := pi.Actions[value]
		return ok && exists
	case "action_list":
		return stringListOK(raw, func(value string) bool {
			_, exists := pi.Actions[value]
			return exists
		})
	case "item_list":
		return itemListOK(raw, nil)
	case "link_list":
		return linkListOK(raw)
	case "command_list":
		return itemListOK(raw, func(value string) bool {
			_, exists := pi.Actions[value]
			return exists
		})
	}
	return false
}

func stringListOK(raw any, validate func(string) bool) bool {
	items, ok := asList2(raw)
	if !ok || len(items) == 0 {
		return false
	}
	for _, item := range items {
		value, ok := item.(string)
		if !ok || strings.TrimSpace(value) == "" || (validate != nil && !validate(value)) {
			return false
		}
	}
	return true
}

func linkListOK(raw any) bool {
	items, ok := asList2(raw)
	if !ok || len(items) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, item := range items {
		node, _ := asMap(item)
		label := stringValue(node["label"])
		href := stringValue(node["href"])
		if label == "" || href == "" || seen[href] {
			return false
		}
		seen[href] = true
	}
	return true
}

func itemListOK(raw any, validate func(string) bool) bool {
	items, ok := asList2(raw)
	if !ok || len(items) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, item := range items {
		node, _ := asMap(item)
		value := stringValue(node["value"])
		label := stringValue(node["label"])
		if value == "" || label == "" || seen[value] {
			return false
		}
		if validate != nil && !validate(value) {
			return false
		}
		seen[value] = true
	}
	return true
}

func (c *Checker) checkPagePageParams(rel string, doc map[string]any, pi *pageInfo) {
	if pi.Presentation == "route" {
		if len(pi.PageReturns) > 0 {
			c.rulef("page-returns", "%s: route page must not declare page.returns", rel)
		}
		if len(pi.PageParams) > 1 {
			c.rulef("page-structure", "%s: route page may only declare page.params.route", rel)
		}
		routePath := c.pageRoutePath(pi.ID)
		expected := pathTemplateParams(routePath)
		routeParams := pi.PageParams["route"]
		for name := range expected {
			if _, ok := routeParams[name]; !ok {
				c.rulef("page-structure", "%s: page.params.route missing parameter %s", rel, name)
			}
		}
		for name := range routeParams {
			if !expected[name] {
				c.rulef("page-structure", "%s: page.params.route.%s is not a route parameter of %s", rel, name, routePath)
			}
		}
		return
	}
	if pi.Presentation != "dialog" && pi.Presentation != "drawer" {
		return
	}
	hosts := map[string]bool{}
	for _, host := range pi.HostPages {
		hosts[host] = true
	}
	for key := range pi.PageParams {
		if !hosts[key] {
			c.rulef("page-structure", "%s: page.params.%s has no matching inbound dialog/drawer ref", rel, key)
		}
	}
	for key := range pi.PageReturns {
		if !hosts[key] {
			c.rulef("page-returns", "%s: page.returns.%s has no matching inbound dialog/drawer ref", rel, key)
		}
	}
	produced := map[string]bool{}
	for _, action := range pi.Actions {
		for _, step := range action.Steps {
			if step.Kind != "close_page" {
				continue
			}
			for _, output := range step.Output {
				produced[output.ID] = true
			}
		}
	}
	for _, signature := range pi.PageReturns {
		for name := range signature {
			if !produced[name] {
				c.rulef("page-returns", "%s: return %s is not produced by any close_page output", rel, name)
			}
		}
	}
}

// checkPageRefs 校验 page.refs 的 kind/value 与 params/returns/topics 一致。
func (c *Checker) checkPageRefs(rel string, doc map[string]any, pi *pageInfo) {
	pageDoc, _ := asMap(doc["page"])
	refs, _ := asMap(pageDoc["refs"])
	for _, direction := range []string{"inbound", "outbound"} {
		for _, raw := range asList(refs[direction]) {
			ref, _ := asMap(raw)
			kind := stringValue(ref["kind"])
			value := stringValue(ref["value"])
			otherID := stringValue(ref["from"])
			if direction == "outbound" {
				otherID = stringValue(ref["to"])
			}
			switch kind {
			case "route", "navigate":
				if value != "route" {
					c.rulef("page-refs", "%s: %s %s %s requires value=route", rel, direction, kind, otherID)
				}
			case "dialog", "drawer":
				if value == "" {
					continue
				}
				if direction == "inbound" {
					if _, ok := pi.PageParams[value]; !ok {
						if _, ok := pi.PageReturns[value]; !ok {
							c.rulef("page-refs", "%s: inbound %s %s value %s has no params/returns signature", rel, kind, otherID, value)
						}
					}
				} else if target := c.pages[otherID]; target != nil {
					if _, ok := target.PageParams[pi.ID]; !ok {
						if _, ok := target.PageReturns[pi.ID]; !ok {
							c.rulef("page-refs", "%s: outbound %s %s value %s has no params/returns signature", rel, kind, otherID, value)
						}
					}
				}
			case "topic":
				if value == "" {
					c.rulef("page-refs", "%s: %s topic requires value", rel, direction)
					continue
				}
				if _, ok := pi.Topics[value]; !ok && direction == "inbound" {
					c.rulef("page-refs", "%s: inbound topic %s is not declared in topics", rel, value)
				}
				if target := c.pages[otherID]; direction == "outbound" && target != nil {
					if _, ok := target.Topics[value]; !ok {
						c.rulef("page-refs", "%s: outbound topic %s is not declared by %s", rel, value, otherID)
					}
				}
			default:
				c.rulef("page-refs", "%s: %s ref kind %s is invalid", rel, direction, kind)
			}
		}
	}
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

// checkPageFieldBind 校验 sources.fields[].bind 的读写来源、方向与消费方。
func (c *Checker) checkPageFieldBind(rel string, doc map[string]any, pi *pageInfo) {
	sourcesDoc, _ := asMap(doc["sources"])
	for i, raw := range asList(sourcesDoc["fields"]) {
		field, _ := asMap(raw)
		name := stringValue(field["id"])
		if name == "" {
			continue
		}
		required, _ := field["required"].(bool)
		optional, _ := field["optional"].(bool)
		if required && optional {
			c.rulef("page-field-refs", "%s: sources.fields[%d] %s cannot be both required and optional", rel, i, name)
		}
		bind, ok := pi.FieldBinds[name]
		if !ok {
			c.rulef("page-field-bind", "%s: sources.fields[%d] %s requires bind", rel, i, name)
			continue
		}
		hasRead, hasWrite := len(bind.Read) > 0, bind.Write != ""
		switch bind.Mode {
		case "read":
			if !hasRead || hasWrite {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s mode=read requires read and forbids write", rel, i, name)
			}
		case "write":
			if !hasWrite || hasRead {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s mode=write requires write and forbids read", rel, i, name)
			}
		case "two_way":
			if !hasRead || !hasWrite {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s mode=two_way requires both read and write", rel, i, name)
			}
		default:
			c.rulef("page-field-bind", "%s: sources.fields[%d] %s mode must be read, write or two_way", rel, i, name)
		}
		for _, read := range bind.Read {
			source, exists := pi.Sources[read.Source]
			if !exists {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.read source %s is not declared", rel, i, name, read.Source)
				continue
			}
			allowed := c.serviceResponseFields(source.Capability)
			sensitivity, exists := allowed[read.Field]
			if !exists {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.read %s is not returned by %s", rel, i, name, read.Field, source.Capability)
			} else if sensitivity == "secret" {
				c.rulef("page-field-sensitivity", "%s: sources.fields[%d] %s bind.read must not expose secret field %s", rel, i, name, read.Field)
			}
		}
		if bind.Write != "" {
			writeField, ok := strings.CutPrefix(bind.Write, "form.")
			if !ok || writeField == "" {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.write must be form.<field>", rel, i, name)
			} else if !pi.Fields[writeField] {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.write field %s is not declared in sources.fields", rel, i, name, writeField)
			} else if !actionConsumesFormField(pi, writeField) {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.write field %s is not consumed by any backend step", rel, i, name, writeField)
			}
		}
		if len(bind.To) == 0 {
			c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.to must not be empty", rel, i, name)
		}
		for _, target := range bind.To {
			w, exists := pi.Widgets[target.Widget]
			if !exists {
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.to widget %s is not a page widget", rel, i, name, target.Widget)
				continue
			}
			switch target.Prop {
			case "fields":
				if !containsStringValue(w.Fields, name) {
					c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.to %s.fields is not listed in props.fields", rel, i, name, target.Widget)
				}
				if w.Source != "" && !bindHasRead(bind, w.Source) {
					c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.read does not include source %s used by %s", rel, i, name, w.Source, target.Widget)
				}
			case "field":
				if w.Widget != "field" || w.Field != name {
					c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.to %s.field is not the widget field", rel, i, name, target.Widget)
				}
			case "x":
				if w.Widget != "chart" || w.X != name {
					c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.to %s.x is not the chart x field", rel, i, name, target.Widget)
				}
				if w.Source != "" && !bindHasRead(bind, w.Source) {
					c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.read does not include source %s used by %s", rel, i, name, w.Source, target.Widget)
				}
			case "series":
				if w.Widget != "chart" || !containsStringValue(w.Series, name) {
					c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.to %s.series is not a chart series field", rel, i, name, target.Widget)
				}
				if w.Source != "" && !bindHasRead(bind, w.Source) {
					c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.read does not include source %s used by %s", rel, i, name, w.Source, target.Widget)
				}
			default:
				c.rulef("page-field-bind", "%s: sources.fields[%d] %s bind.to %s.%s must be fields, field, x or series", rel, i, name, target.Widget, target.Prop)
			}
		}
	}
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		switch w.Widget {
		case "form", "table", "detail", "timeline":
			for _, field := range w.Fields {
				bind, ok := pi.FieldBinds[field]
				if !ok {
					c.rulef("page-field-bind", "%s: widget %s props.fields.%s has no sources.fields bind", rel, id, field)
					continue
				}
				found := false
				for _, target := range bind.To {
					if target.Widget == id && target.Prop == "fields" {
						found = true
						break
					}
				}
				if !found {
					c.rulef("page-field-bind", "%s: widget %s props.fields.%s is not in bind.to", rel, id, field)
				}
			}
		}
	}
	for key := range pi.Sources {
		used := false
		for _, w := range pi.Widgets {
			if w.Source == key {
				used = true
				break
			}
		}
		if !used {
			for _, bind := range pi.FieldBinds {
				if bindHasRead(bind, key) {
					used = true
					break
				}
			}
		}
		if !used {
			c.rulef("page-field-bind", "%s: source %s is not consumed by any widget props.source or sources.fields[].bind.read", rel, key)
		}
	}
	queries := map[string]bool{}
	for _, source := range pi.Sources {
		for _, raw := range source.Params {
			param, _ := asMap(raw)
			if from := stringValue(param["from"]); strings.HasPrefix(from, "query.") {
				queries[strings.TrimPrefix(from, "query.")] = true
			}
		}
	}
	for i, raw := range asList(sourcesDoc["filters"]) {
		filter, _ := asMap(raw)
		name := stringValue(filter["id"])
		if name != "" && !queries[name] {
			c.rulef("page-field-refs", "%s: sources.filters[%d] %s is not a query parameter in sources", rel, i, name)
		}
	}
	for actionName, action := range pi.Actions {
		for i, entry := range action.Errors {
			if entry.Show != "field" {
				continue
			}
			if entry.Field == "" {
				c.rulef("page-field-refs", "%s: actions.%s.errors[%d] show=field requires field", rel, actionName, i)
			} else if !pi.Fields[entry.Field] {
				c.rulef("page-field-refs", "%s: actions.%s.errors[%d] field %s is not declared in sources.fields", rel, actionName, i, entry.Field)
			}
		}
	}
}

// bindHasRead 判断字段是否声明了指定 source 的读取绑定。
func bindHasRead(bind pageFieldBind, source string) bool {
	for _, read := range bind.Read {
		if read.Source == source {
			return true
		}
	}
	return false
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

// checkPageActionLifecycle 校验动作的错误码与规则引用存在性；
// 规则是否属于动作绑定的 kind 由 flows checker 在 kind 索引建立后校验。
func (c *Checker) checkPageActionLifecycle(rel string, doc map[string]any) {
	actions, _ := asMap(doc["actions"])
	for name, raw := range actions {
		action, _ := asMap(raw)
		guard, _ := asMap(action["available_when"])
		for _, rawRule := range asList(guard["rules"]) {
			ruleID, _ := rawRule.(string)
			if ruleID != "" && !c.ruleIDSet[ruleID] {
				c.rulef("page-action-lifecycle", "%s: actions.%s available_when.rules %s does not exist", rel, name, ruleID)
			}
		}
		for _, rawStep := range asList(action["steps"]) {
			step, _ := asMap(rawStep)
			stepID := stringValue(step["id"])
			for _, rawCode := range asList(step["errors"]) {
				code, _ := rawCode.(string)
				if code != "" && !c.errorCodeDeclared(code) {
					c.rulef("page-action-lifecycle", "%s: actions.%s.steps.%s errors references unknown error %s", rel, name, stepID, code)
				}
			}
			for _, rawRule := range asList(step["rules"]) {
				ruleID, _ := rawRule.(string)
				if ruleID != "" && !c.ruleIDSet[ruleID] {
					c.rulef("page-action-lifecycle", "%s: actions.%s.steps.%s rules %s does not exist", rel, name, stepID, ruleID)
				}
			}
		}
		for _, rawError := range asList(action["errors"]) {
			err, _ := asMap(rawError)
			code := stringValue(err["error"])
			if code != "" && !c.errorCodeDeclared(code) {
				c.rulef("page-action-lifecycle", "%s: actions.%s.errors references unknown error %s", rel, name, code)
			}
		}
	}
	page, _ := asMap(doc["page"])
	for _, rawStep := range asList(page["init"]) {
		step, _ := asMap(rawStep)
		stepID := stringValue(step["id"])
		for _, rawCode := range asList(step["errors"]) {
			code, _ := rawCode.(string)
			if code != "" && !c.errorCodeDeclared(code) {
				c.rulef("page-action-lifecycle", "%s: page.init.%s errors references unknown error %s", rel, stepID, code)
			}
		}
		for _, rawRule := range asList(step["rules"]) {
			ruleID, _ := rawRule.(string)
			if ruleID != "" && !c.ruleIDSet[ruleID] {
				c.rulef("page-action-lifecycle", "%s: page.init.%s rules %s does not exist", rel, stepID, ruleID)
			}
		}
	}
}

// checkPageActionSteps 校验 actions.steps 的结构、控制流与输入引用。
func (c *Checker) checkPageActionSteps(rel string, pi *pageInfo) {
	for name, action := range pi.Actions {
		if len(action.Steps) == 0 {
			c.rulef("page-action-steps", "%s: actions.%s.steps must not be empty", rel, name)
			continue
		}
		c.checkPageStepList(rel, "actions."+name+".steps", action.Steps, pi)
		stepCodes := map[string]bool{}
		for _, step := range action.Steps {
			for _, code := range step.Errors {
				stepCodes[code] = true
			}
		}
		for _, entry := range action.Errors {
			if !stepCodes[entry.Code] {
				c.rulef("page-action-steps", "%s: actions.%s.errors %s is not a business error of any step", rel, name, entry.Code)
			}
		}
	}
	if len(pi.Init) > 0 {
		c.checkPageStepList(rel, "page.init", pi.Init, pi)
	}
}

// checkPageStepList 校验一个有序 step 列表；actions.steps 与 page.init 共用。
func (c *Checker) checkPageStepList(rel, prefix string, steps []pageStepInfo, pi *pageInfo) {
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
		switch step.Kind {
		case "backend":
			if step.Capability == "" || step.Operation == "" {
				c.rulef("page-action-steps", "%s: backend requires capability and operation", where)
			}
			for _, out := range step.Output {
				allowed := c.serviceResponseFields(step.Capability)
				if _, ok := allowed[out.ID]; !ok {
					c.rulef("page-action-steps", "%s: output %s is not returned by %s", where, out.ID, step.Capability)
				}
			}
		case "navigate":
			c.checkStepTargetParams(where, step, c.pageForRoute(step.Route), pi)
		case "open_page":
			target := c.pages[step.Page]
			c.checkStepTargetParams(where, step, target, pi)
			c.checkStepReturns(where, target, pi, step.Input, step.Output, false)
		case "close_page":
			c.checkStepReturns(where, pi, nil, step.Input, step.Output, true)
		case "frontend", "emit", "set_state":
		default:
			continue
		}
		for _, in := range step.Input {
			if in.ID == "" || in.Value == "" {
				c.rulef("page-action-steps", "%s: input requires id and value", where)
				continue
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
		}
		if step.Goto != "" {
			c.checkStepGoto(where, index, i, step.ID, step.Goto)
		}
		for _, branch := range step.When {
			if branch.Input == "" || branch.Expr == "" || branch.Goto == "" {
				c.rulef("page-action-steps", "%s: when requires input, expr and goto", where)
				continue
			}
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
			c.checkStepGoto(where, index, i, step.ID, branch.Goto)
		}
		if step.Kind == "set_state" {
			target := step.Target
			if target == "" {
				target = "widget"
			}
			if target == "page" {
				if step.Value == "" || !pi.ViewStates[step.Value] {
					c.rulef("page-action-steps", "%s: set_state target=page requires value to be a page view_state", where)
				}
				if step.Widget != "" || step.State != "" {
					c.rulef("page-action-steps", "%s: set_state target=page forbids widget/state", where)
				}
			} else if target == "widget" {
				w, ok := pi.Widgets[step.Widget]
				if !ok {
					c.rulef("page-action-steps", "%s: set_state widget %s is not a page widget", where, step.Widget)
				} else if state, ok := w.WidgetStates[step.State]; !ok {
					c.rulef("page-action-steps", "%s: set_state.state %s is not a local_state of widget %s", where, step.State, step.Widget)
				} else if !state.Values[step.Value] {
					c.rulef("page-action-steps", "%s: set_state.value %s is not in %s.values", where, step.Value, step.State)
				}
			} else {
				c.rulef("page-action-steps", "%s: set_state.target must be page or widget", where)
			}
		} else if step.State != "" || step.Value != "" || step.Widget != "" || step.Target != "" {
			c.rulef("page-action-steps", "%s: state/value/widget/target are only allowed on set_state", where)
		}
		if len(step.Rules) > 0 && step.Kind != "frontend" {
			c.rulef("page-action-lifecycle", "%s: rules are only allowed on frontend steps", where)
		}
		if len(step.Errors) > 0 && step.Kind != "backend" && step.Kind != "frontend" {
			c.rulef("page-action-steps", "%s: errors are only allowed on backend or frontend steps", where)
		}
	}
	c.checkStepReachability(rel, prefix, steps, index)
}

// checkStepReturns 校验 open_page/close_page 的 output 声明与 input 覆盖目标页对应接收方 returns 签名。
func (c *Checker) checkStepReturns(where string, target *pageInfo, caller *pageInfo, inputs []pageStepInput, outputs []pageStepOutput, requireInputs bool) {
	if target == nil {
		return
	}
	signatures := target.PageReturns
	callerID := ""
	if caller != nil {
		callerID = caller.ID
		signatures = map[string]map[string]pageReturnInfo{callerID: target.PageReturns[callerID]}
	}
	declared := map[string]bool{}
	for _, output := range outputs {
		declared[output.ID] = true
	}
	for signature, returns := range signatures {
		for _, output := range outputs {
			ret, ok := returns[output.ID]
			if !ok {
				c.rulef("page-returns", "%s: output %s is not a return of %s for %s", where, output.ID, target.ID, signature)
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
				c.rulef("page-returns", "%s: %s requires output %s for %s", where, target.ID, name, signature)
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
				c.rulef("page-returns", "%s: %s requires input %s for %s", where, target.ID, name, signature)
			}
		}
	}
}

// checkStepTargetParams 校验导航/打开页面的 step.input 覆盖目标页对应 params 签名的必填参数。
func (c *Checker) checkStepTargetParams(where string, step pageStepInfo, target, source *pageInfo) {
	if target == nil {
		return
	}
	signature := "route"
	if target.Presentation != "" && target.Presentation != "route" && source != nil {
		signature = source.ID
	}
	required := target.PageParamRequired[signature]
	provided := map[string]bool{}
	for _, input := range step.Input {
		provided[input.ID] = true
	}
	for name, isRequired := range required {
		if isRequired && !provided[name] {
			c.rulef("page-action-effects", "%s: %s target %s requires input %s for %s", where, step.Kind, target.ID, name, signature)
		}
	}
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
			c.rulef("page-action-steps", "%s: actions.%s.steps.%s is unreachable", rel, action, step.ID)
		}
	}
}

// checkPageTopics 校验本页 topic 声明、emit 载荷与订阅动作。
func (c *Checker) checkPageTopics(rel string, pi *pageInfo) {
	for name, topic := range pi.Topics {
		for _, action := range topic.Subscribe {
			if _, ok := pi.Actions[action]; !ok {
				c.rulef("page-topics", "%s: topics.%s.subscribe action %s is not a page action", rel, name, action)
			}
		}
	}
	for name, action := range pi.Actions {
		for _, step := range action.Steps {
			if step.Kind != "emit" {
				continue
			}
			where := fmt.Sprintf("%s.actions.%s.steps.%s", rel, name, step.ID)
			topic, ok := pi.Topics[step.Topic]
			if step.Topic == "" || !ok {
				c.rulef("page-topics", "%s: emit topic %q is not declared in topics", where, step.Topic)
				continue
			}
			inputs := map[string]pageStepInput{}
			for _, input := range step.Input {
				inputs[input.ID] = input
			}
			for payload, spec := range topic.Payload {
				input, ok := inputs[payload]
				if !ok {
					if spec.Required {
						c.rulef("page-topics", "%s: emit %s requires payload %s", where, step.Topic, payload)
					}
					continue
				}
				if input.Type == "" {
					c.rulef("page-topics", "%s: payload %s must declare type", where, payload)
				} else if spec.Type != "" && !c.pageTypeCompatible(input.Type, spec.Type) {
					c.rulef("page-topics", "%s: payload %s type %s does not match topic type %s", where, payload, input.Type, spec.Type)
				}
				if spec.Required && !input.Required {
					c.rulef("page-topics", "%s: payload %s is required and emit input must set required: true", where, payload)
				}
			}
			for input := range inputs {
				if _, ok := topic.Payload[input]; !ok {
					c.rulef("page-topics", "%s: emit payload %s is not declared by topic %s", where, input, step.Topic)
				}
			}
		}
	}
}

// checkTopicClosure 校验 topic 跨页面至少有一个发布者与订阅者，且载荷一致。
func (c *Checker) checkTopicClosure() {
	type closure struct {
		publishers  map[string]bool
		subscribers map[string]bool
		payload     map[string]pageTopicPayload
		where       string
	}
	topics := map[string]*closure{}
	for _, pi := range c.pages {
		for name, topic := range pi.Topics {
			entry := topics[name]
			if entry == nil {
				entry = &closure{publishers: map[string]bool{}, subscribers: map[string]bool{}, payload: map[string]pageTopicPayload{}, where: pi.ID}
				topics[name] = entry
			}
			if len(topic.Subscribe) > 0 {
				entry.subscribers[pi.ID] = true
			}
			for payload, spec := range topic.Payload {
				if existing, ok := entry.payload[payload]; ok && (existing.Type != spec.Type || existing.Required != spec.Required) {
					c.rulef("page-topics", "%s: topic %s payload %s drifts from %s", pi.ID, name, payload, entry.where)
				} else if !ok {
					entry.payload[payload] = spec
				}
			}
		}
		for name, publishes := range pi.TopicPublishes {
			if name == "" || len(publishes) == 0 {
				continue
			}
			entry := topics[name]
			if entry == nil {
				entry = &closure{publishers: map[string]bool{}, subscribers: map[string]bool{}, payload: map[string]pageTopicPayload{}, where: pi.ID}
				topics[name] = entry
			}
			entry.publishers[pi.ID] = true
		}
	}
	for name, entry := range topics {
		if len(entry.publishers) == 0 {
			c.rulef("page-topics", "%s: topic %s has no emit publisher", entry.where, name)
		}
		if len(entry.subscribers) == 0 {
			c.rulef("page-topics", "%s: topic %s has no subscribe action", entry.where, name)
		}
		for publisher := range entry.publishers {
			for subscriber := range entry.subscribers {
				if publisher == subscriber {
					continue
				}
				if !c.pageOpensPage(publisher, subscriber) && !c.pageOpensPage(subscriber, publisher) {
					c.rulef("page-topics", "%s: topic %s publisher %s and subscriber %s are not in a host/dialog relationship", entry.where, name, publisher, subscriber)
				}
			}
		}
	}
}

// pageOpensPage 判断 from 的动作是否直接 open_page 到 to。
func (c *Checker) pageOpensPage(from, to string) bool {
	pi := c.pages[from]
	if pi == nil {
		return false
	}
	for _, action := range pi.Actions {
		for _, step := range action.Steps {
			if step.Kind == "open_page" && step.Page == to {
				return true
			}
		}
	}
	return false
}

// checkTopicRefreshOverlap 禁止同一宿主对同一弹窗同时使用 refresh_on_close 与订阅其 topic。
func (c *Checker) checkTopicRefreshOverlap() {
	for hostID, host := range c.pages {
		for _, action := range host.Actions {
			for _, step := range action.Steps {
				if step.Kind != "open_page" || len(step.RefreshOnClose) == 0 {
					continue
				}
				target := c.pages[step.Page]
				if target == nil {
					continue
				}
				for topic := range target.TopicPublishes {
					if topic == "" {
						continue
					}
					if subscription, ok := host.Topics[topic]; ok && len(subscription.Subscribe) > 0 {
						c.rulef("page-topics", "%s: open_page %s has refresh_on_close and host subscribes to topic %s", hostID, step.Page, topic)
					}
				}
			}
		}
	}
}

// checkPageActionEffects 校验动作 effect 的引用、必需字段与页面联动。
func (c *Checker) checkPageActionEffects(rel string, doc map[string]any, pi *pageInfo, routeIDs map[string]bool, opened map[string]bool) {
	for i, effect := range pi.InitEffects {
		c.checkPageEffect(rel, fmt.Sprintf("%s.page.init.effects[%d]", rel, i), effect, pi, routeIDs, opened)
	}
	for name, action := range pi.Actions {
		if len(action.Calls) > 0 && action.Operation == "" {
			c.rulef("page-action-flow", "%s: actions.%s has a backend step but does not declare operation", rel, name)
		}
		if len(action.Calls) == 0 && action.Operation != "" {
			c.rulef("page-action-flow", "%s: actions.%s declares operation but has no backend step", rel, name)
		}
		for i, effect := range action.Effects {
			c.checkPageEffect(rel, fmt.Sprintf("%s.actions.%s.effects[%d]", rel, name, i), effect, pi, routeIDs, opened)
		}
	}
}

func (c *Checker) checkPageEffect(rel, where string, effect pageEffectInfo, pi *pageInfo, routeIDs map[string]bool, opened map[string]bool) {
	sourceKeys := map[string]bool{}
	for key := range pi.Sources {
		sourceKeys[key] = true
	}
	switch effect.Effect {
	case "navigate":
		if effect.Route == "" {
			c.rulef("page-action-effects", "%s: effect navigate requires route", where)
		} else if routeIDs != nil && !routeIDs[effect.Route] {
			c.rulef("page-action-effects", "%s: unknown route %s", where, effect.Route)
		}
	case "open_page":
		if effect.Page == "" {
			c.rulef("page-action-effects", "%s: effect open_page requires page", where)
		} else if target, ok := c.pages[effect.Page]; !ok {
			c.rulef("page-action-effects", "%s: unknown page %s", where, effect.Page)
		} else if !pageForbidsRoute(target.Presentation) {
			c.rulef("page-action-effects", "%s: open_page target %s must have presentation != route", where, effect.Page)
		} else {
			opened[effect.Page] = true
		}
		for _, key := range effect.RefreshOnClose {
			if !sourceKeys[key] {
				c.rulef("page-action-effects", "%s: refresh_on_close source %s is not a source of %s", where, key, pi.ID)
			}
		}
	case "close_page":
		if !pageForbidsRoute(pi.Presentation) {
			c.rulef("page-action-effects", "%s: close_page is only allowed in non-route pages", where)
		}
		if effect.Page != "" {
			c.rulef("page-action-effects", "%s: close_page must not declare page", where)
		}
	case "refresh":
		if len(effect.Sources) == 0 {
			c.rulef("page-action-effects", "%s: effect refresh requires sources", where)
		}
		for _, key := range effect.Sources {
			if !sourceKeys[key] {
				c.rulef("page-action-effects", "%s: unknown source %s", where, key)
			}
		}
	}
}

func (c *Checker) checkPageViewStates(rel string, doc map[string]any, pi *pageInfo) {
	states := asMapValue(asMapValue(asMapValue(doc["page"])["view_states"])["states"])
	for _, key := range []string{"loading", "error", "forbidden"} {
		if _, ok := states[key]; !ok {
			c.rulef("page-structure", "%s: page.view_states.states missing %s", rel, key)
		}
	}
	if _, ok := states["empty"]; !ok {
		if _, ok := states["idle"]; !ok {
			c.rulef("page-structure", "%s: page.view_states.states requires empty or idle", rel)
		}
	}
	for key, raw := range states {
		state, _ := asMap(raw)
		for _, boundAction := range stringList(state["actions"]) {
			if _, ok := pi.Actions[boundAction]; !ok {
				c.rulef("page-refs", "%s: page.view_states.states.%s.actions %s is not a page action", rel, key, boundAction)
			}
		}
	}
}

// checkPageLimits 校验页面数值边界的顺序关系。
func (c *Checker) checkPageLimits(rel string, doc map[string]any) {
	for _, raw := range asList(asMapValue(doc["ui"])["body"]) {
		item, _ := asMap(raw)
		if stringValue(item["widget"]) != "pagination" {
			continue
		}
		props := asMapValue(item["props"])
		if def, ok := toInt(props["limit_default"]); ok {
			if max, ok := toInt(props["limit_max"]); ok && def > max {
				c.rulef("page-limits", "%s: pagination.limit_default %d must be <= limit_max %d", rel, def, max)
			}
		}
	}
	sourcesDoc, _ := asMap(doc["sources"])
	for i, raw := range asList(sourcesDoc["fields"]) {
		f, _ := asMap(raw)
		if min, ok := toInt(f["minLength"]); ok {
			if max, ok := toInt(f["maxLength"]); ok && min > max {
				c.rulef("page-limits", "%s: sources.fields[%d].minLength %d must be <= maxLength %d", rel, i, min, max)
			}
		}
	}
}

func (c *Checker) checkSourceColumns(where string, pi *pageInfo, sourceKey string, columns []string, placed map[string]bool) {
	source, ok := pi.Sources[sourceKey]
	if !ok {
		c.rulef("page-widget-shape", "%s: unknown source %s", where, sourceKey)
		return
	}
	allowed := c.serviceResponseFields(source.Capability)
	for _, column := range columns {
		if !pi.Fields[column] {
			c.rulef("page-widget-shape", "%s: unknown field %s", where, column)
		}
		if len(allowed) > 0 {
			if _, ok := allowed[column]; !ok {
				c.rulef("page-widget-shape", "%s: column %s is not returned by %s", where, column, source.Capability)
			}
		}
		placed[column] = true
	}
}

func actionHasSource(action pageActionInfo, prefix string) bool {
	return len(sourceLeafSet(action, prefix)) > 0
}

// checkPageProtocol 校验页面与 HTTP operation 的双向绑定。
func (c *Checker) checkPageProtocol(rel string, pi *pageInfo) {
	sourceOps := map[string]string{}
	actionOps := map[string]string{}
	actionCodes := map[string]map[string]bool{}
	for key, source := range pi.Sources {
		if source.Operation == "" {
			c.rulef("page-protocol", "%s: sources.%s requires operation", rel, key)
			continue
		}
		c.checkPageOperation(rel, "sources."+key, source.Operation, source.Capability, pi.ID)
		sourceOps[source.Operation] = key
	}
	for i, step := range pi.Init {
		if step.Kind != "backend" {
			continue
		}
		where := fmt.Sprintf("page.init[%d]", i)
		if step.Operation == "" {
			c.rulef("page-protocol", "%s: %s requires operation", rel, where)
			continue
		}
		c.checkPageOperation(rel, where, step.Operation, step.Capability, pi.ID)
		actionOps[step.Operation] = "page.init"
	}
	for name, action := range pi.Actions {
		codes := map[string]bool{}
		for i, call := range action.Calls {
			where := fmt.Sprintf("actions.%s.calls[%d]", name, i)
			if call.Operation == "" {
				c.rulef("page-protocol", "%s: %s requires operation", rel, where)
				continue
			}
			c.checkPageOperation(rel, where, call.Operation, call.Capability, pi.ID)
			actionOps[call.Operation] = name
			if op, ok := c.httpOps[call.Operation]; ok {
				for code := range op.Codes {
					codes[code] = true
				}
			}
		}
		actionCodes[name] = codes
	}
	for opID, op := range c.httpOps {
		if !containsString(op.UsedBy, pi.ID) {
			continue
		}
		if strings.EqualFold(op.Method, "GET") {
			if sourceOps[opID] == "" {
				c.rulef("page-protocol", "%s: GET operation %s must be bound by a sources.operation", rel, opID)
			}
			continue
		}
		if actionOps[opID] == "" {
			c.rulef("page-protocol", "%s: operation %s must be bound by an action call", rel, opID)
		}
	}
	for name, action := range pi.Actions {
		codes := actionCodes[name]
		for _, code := range action.OnError {
			if !codes[code] {
				c.rulef("page-protocol", "%s: actions.%s.on_error %s is not a business error of its operations", rel, name, code)
			}
		}
	}
}

func (c *Checker) checkPageOperation(rel, where, operation, capability, pageID string) {
	op, ok := c.httpOps[operation]
	if !ok {
		c.rulef("page-protocol", "%s: %s references unknown operation %s", rel, where, operation)
		return
	}
	if capability != "" && op.Service != capability {
		c.rulef("page-protocol", "%s: %s operation %s serves %s, not %s", rel, where, operation, op.Service, capability)
	}
	if !containsString(op.UsedBy, pageID) {
		c.rulef("page-protocol", "%s: %s operation %s does not declare used_by %s", rel, where, operation, pageID)
	}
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

// pageServiceIndex 建立 cap.services.<file>.<service> 索引。
func (c *Checker) pageServiceIndex() map[string]bool {
	ids := map[string]bool{}
	schema, err := c.loadSchemaByType("cap.services")
	if err != nil {
		return nil
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			if name, _ := item["id"].(string); fileID != "" && name != "" {
				ids[contractid.ServiceID(fileID, name)] = true
			}
		}
	}
	return ids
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

// checkPageParams 校验 data/actions.calls.params 的 key 与类型来自 service 参数或对象字段。
func (c *Checker) checkPageParams(rel, service string, node map[string]any) {
	params, _ := asMap(node["params"])
	if params == nil {
		params = map[string]any{}
		for _, raw := range asList(node["input"]) {
			item, _ := asMap(raw)
			if name := stringValue(item["id"]); name != "" {
				params[name] = item
			}
		}
	}
	if len(params) == 0 {
		return
	}
	fields := c.pageParamTypes[service]
	for key, raw := range params {
		p, _ := asMap(raw)
		fieldType, ok := fields[key]
		if !ok {
			c.rulef("page-params", "%s: %s.%s is not a parameter or field of %s", rel, service, key, service)
			continue
		}
		pageType, _ := p["type"].(string)
		if pageType != "" && fieldType != "" && !c.pageTypeCompatible(pageType, fieldType) {
			c.rulef("page-params", "%s: %s.%s type %s does not match service type %s", rel, service, key, pageType, fieldType)
		}
		if rawEnum, ok := p["enum"]; ok {
			switch v := rawEnum.(type) {
			case string:
				if v == "" {
					c.rulef("page-params", "%s: %s.%s enum must not be empty", rel, service, key)
				}
			case []any:
				if len(v) == 0 {
					c.rulef("page-params", "%s: %s.%s enum list must not be empty", rel, service, key)
				}
				for _, item := range v {
					if s, _ := item.(string); s == "" {
						c.rulef("page-params", "%s: %s.%s enum list items must be non-empty strings", rel, service, key)
						break
					}
				}
			default:
				c.rulef("page-params", "%s: %s.%s enum must be a reference string or string list", rel, service, key)
			}
		}
		if _, hasRequired := p["required"]; hasRequired {
			if _, hasOptional := p["optional"]; hasOptional {
				c.rulef("page-params", "%s: %s.%s must not declare both required and optional", rel, service, key)
			}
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
	if strings.HasPrefix(sbase, "data.enums.") && pbase == "_types.basics.string" {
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

// pageLifecycleID 取页面唯一的状态机上下文，供 state_not 校验。
func pageLifecycleID(doc map[string]any) string {
	found := ""
	var walk func(any)
	walk = func(node any) {
		if found != "" {
			return
		}
		switch v := node.(type) {
		case map[string]any:
			for key, child := range v {
				if key == "enum" || key == "transition" {
					if s, ok := child.(string); ok {
						if id := lifecycleRefID(s); id != "" {
							found = id
							return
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
	return found
}

// lifecycleRefID 从 cap.lifecycles.<name>[.*] 取 cap.lifecycles.<name>。
func lifecycleRefID(ref string) string {
	id, _, ok := contractid.SplitLifecycle(ref)
	if !ok {
		return ""
	}
	return id
}

func (c *Checker) checkPageNode(rel string, node any, lifecycleID string, lifecycleIDs, lifecycleActions map[string]bool, lifecycleStates map[string]map[string]bool, serviceIDs map[string]bool, routeIDs map[string]bool) {
	switch v := node.(type) {
	case map[string]any:
		for key, child := range v {
			switch key {
			case "capability":
				if s, ok := child.(string); ok && s != "" {
					if serviceIDs != nil && !serviceIDs[s] {
						c.rulef("page-refs", "%s: unknown capability %s", rel, s)
					}
					c.checkPageParams(rel, s, v)
				}
			case "operation":
				if s, ok := child.(string); ok && strings.HasPrefix(s, "cap.protocols.http.") {
					if _, exists := c.httpOps[s]; !exists {
						c.rulef("page-refs", "%s: unknown operation %s", rel, s)
					}
				}
			case "permission":
				if s, ok := child.(string); ok && s != "" && !c.permissionExists(s) {
					c.rulef("page-refs", "%s: unknown permission %s", rel, s)
				}
			case "enum":
				if s, ok := child.(string); ok {
					switch {
					case strings.HasPrefix(s, "cap.lifecycles."):
						c.checkLifecycleStatesRef(rel, s, lifecycleIDs)
					case strings.HasPrefix(s, "data.enums."):
						if !c.enumDeclared(s) {
							c.rulef("page-refs", "%s: unknown enum %s", rel, s)
						}
					default:
						c.rulef("page-refs", "%s: enum %q must be a data.enums.* or cap.lifecycles.* reference", rel, s)
					}
				}
			case "transition":
				if s, ok := child.(string); ok && strings.HasPrefix(s, "cap.lifecycles.") {
					c.checkLifecycleActionRef(rel, s, lifecycleActions)
				}
			case "transitions":
				for _, raw := range asList(child) {
					if s, ok := raw.(string); ok && strings.HasPrefix(s, "cap.lifecycles.") {
						c.checkLifecycleActionRef(rel, s, lifecycleActions)
					}
				}
			case "state_not":
				for _, raw := range asList(child) {
					s, _ := raw.(string)
					if s == "" {
						continue
					}
					if lifecycleID == "" {
						c.rulef("page-refs", "%s: state_not %s has no lifecycle context", rel, s)
						continue
					}
					if !lifecycleStates[lifecycleID][s] {
						c.rulef("page-refs", "%s: unknown state %s of %s", rel, s, lifecycleID)
					}
				}
			}
			c.checkPageNode(rel, child, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
		}
	case []any:
		for _, child := range v {
			c.checkPageNode(rel, child, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
		}
	}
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

func (c *Checker) checkLifecycleStatesRef(rel, ref string, lifecycleIDs map[string]bool) {
	lifecycleID, action, ok := contractid.SplitLifecycle(ref)
	if !ok || !lifecycleIDs[lifecycleID] {
		c.rulef("page-refs", "%s: unknown lifecycle %s", rel, lifecycleID)
		return
	}
	parts := strings.Split(action, ".")
	switch {
	case action == "":
	case len(parts) == 1 && parts[0] == "states":
	case len(parts) == 2 && parts[0] == "states" && parts[1] == "values":
	default:
		c.rulef("page-refs", "%s: invalid lifecycle states reference %s", rel, ref)
	}
}

func (c *Checker) checkLifecycleActionRef(rel, ref string, lifecycleActions map[string]bool) {
	if !lifecycleActions[ref] {
		c.rulef("page-refs", "%s: unknown lifecycle action %s", rel, ref)
	}
}

// checkPageRouteBindings 校验 feature.routes 是唯一挂载源：
// route 页必须被恰好一个 route 挂载；dialog/drawer 不得被挂载；route 只能指向 route 页。
func (c *Checker) checkPageRouteBindings() {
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
		mounts[page] = append(mounts[page], route)
		if page == notFound {
			c.rulef("route-structure", "contracts/features/routes.yaml: route %s must not mount not_found page %s", route, page)
			continue
		}
		target, ok := c.pages[page]
		if !ok {
			continue
		}
		if target.Presentation != "route" {
			c.rulef("route-structure", "contracts/features/routes.yaml: route %s points to page %s with presentation %s", route, page, target.Presentation)
			continue
		}
		c.pageRouteByPage[page] = route
	}
	for id, pi := range c.pages {
		bound := mounts[id]
		switch {
		case id == notFound:
			if pi.Presentation != "route" {
				c.rulef("page-presentation", "%s: not_found page must have presentation route", id)
			}
		case pi.Presentation == "route":
			if len(bound) != 1 {
				c.rulef("page-presentation", "%s: route page must be mounted by exactly one feature.routes route, got %d", id, len(bound))
			}
		case pageForbidsRoute(pi.Presentation):
			if len(bound) > 0 {
				c.rulef("page-presentation", "%s: presentation %s must not be mounted as a route", id, pi.Presentation)
			}
		}
	}
}

// checkPageCommands 校验 command_palette 的 commands[].value 必须属于本页 actions。
func (c *Checker) checkPageCommands(rel string, pi *pageInfo) {
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		if w.Widget != "command_palette" {
			continue
		}
		seen := map[string]bool{}
		for _, command := range w.Commands {
			if command.Value == "" {
				continue
			}
			if seen[command.Value] {
				c.rulef("page-commands", "%s: duplicate command value %q", rel, command.Value)
			}
			seen[command.Value] = true
			if strings.TrimSpace(command.Label) == "" {
				c.rulef("page-commands", "%s: command %q must have a non-empty label", rel, command.Value)
			}
			if _, exists := pi.Actions[command.Value]; !exists {
				c.rulef("page-commands", "%s: command %q is not declared in page actions", rel, command.Value)
			}
		}
	}
}

// checkPageSteps 校验 steps widget 的 value 唯一、label 非空、current 命中某个 value。
func (c *Checker) checkPageSteps(rel string, pi *pageInfo) {
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		if w.Widget != "steps" {
			continue
		}
		seen := map[string]bool{}
		for _, step := range w.Steps {
			if step.Value == "" {
				continue
			}
			if seen[step.Value] {
				c.rulef("page-steps", "%s: duplicate step value %q", rel, step.Value)
			}
			seen[step.Value] = true
			if strings.TrimSpace(step.Label) == "" {
				c.rulef("page-steps", "%s: step %q must have a non-empty label", rel, step.Value)
			}
		}
		if w.Current != "" && !seen[w.Current] {
			c.rulef("page-steps", "%s: current step %q is not declared in steps", rel, w.Current)
		}
	}
}

// checkPageMenu 校验 menu 的标签/选中项/子项唯一，以及 dropdown_menu 的动作绑定。
// 顶层 value 唯一由 _widgets 的 unique_key 统一校验；这里补 children 与选中项关系。
func (c *Checker) checkPageMenu(rel string, pi *pageInfo) {
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		switch w.Widget {
		case "menu":
			seen := map[string]bool{}
			var walk func([]pageTabInfo, bool)
			walk = func(items []pageTabInfo, top bool) {
				for _, item := range items {
					if item.Value != "" {
						// 顶层 value 唯一已由 unique_key 校验；children 逐层补查。
						if !top && seen[item.Value] {
							c.rulef("page-menu", "%s: duplicate menu value %q", rel, item.Value)
						}
						seen[item.Value] = true
						if strings.TrimSpace(item.Label) == "" {
							c.rulef("page-menu", "%s: menu %q must have a non-empty label", rel, item.Value)
						}
					}
					walk(item.Children, false)
				}
			}
			walk(w.Items, true)
			if selected := stringValue(w.Props["selected"]); selected != "" && !seen[selected] {
				c.rulef("page-menu", "%s: selected %q is not declared in menu items", rel, selected)
			}
		case "dropdown_menu":
			for _, item := range w.Items {
				if item.Value == "" {
					continue
				}
				if strings.TrimSpace(item.Label) == "" {
					c.rulef("page-menu", "%s: dropdown item %q must have a non-empty label", rel, item.Value)
				}
				if _, exists := pi.Actions[item.Value]; !exists {
					c.rulef("page-menu", "%s: dropdown item %q is not declared in page actions", rel, item.Value)
				}
			}
		}
	}
}

// checkPageTabs 校验 tabs widget 的 tabs[].value 在本页内唯一。
func (c *Checker) checkPageTabs(rel string, pi *pageInfo) {
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		if w.Widget != "tabs" {
			continue
		}
		seen := map[string]bool{}
		labels := map[string]bool{}
		for _, tab := range w.Tabs {
			if tab.Value == "" {
				continue
			}
			label := strings.TrimSpace(tab.Label)
			if label == "" {
				c.rulef("page-tabs", "%s: tab %q must have a non-empty label", rel, tab.Value)
			} else {
				if labels[label] {
					c.rulef("page-tabs", "%s: duplicate tab label %q", rel, label)
				}
				labels[label] = true
			}
			if seen[tab.Value] {
				c.rulef("page-tabs", "%s: duplicate tab value %q", rel, tab.Value)
			}
			seen[tab.Value] = true
		}
	}
}
