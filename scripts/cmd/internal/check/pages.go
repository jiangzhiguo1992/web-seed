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
// Steps 是权威形状；Calls/Effects/OnError/Rules 是从 steps 派生的兼容索引，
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
	Source         string
	Route          string
	Page           string
	Params         string
	Returns        string
	Container      string
	Topic          string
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

// pageDataBinding 是 widget.datas 的一条数据绑定。
type pageDataBinding struct {
	Field string
	Value string
	Role  string
}

// pageFieldInfo 是 sources.fields 的字段元数据。
type pageFieldInfo struct {
	Widget       string
	Render       string
	Enum         string
	Label        string
	Autocomplete string
	Required     bool
	Optional     bool
	Secret       bool
	MinLength    int
	MaxLength    int
}

// pageErrorInfo 是 actions.errors[] 的错误呈现映射。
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

// pageReturnInfo 是弹窗/抽屉的一条出参。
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

// pageWidgetState 是 widget 自己的一个状态组。
type pageWidgetState struct {
	Initial string
	Values  map[string]bool
}

// pageTrigger 是 widget 实例上的一条触发绑定。
type pageTrigger struct {
	On      string
	Action  string
	Summary string
}

// pageWidgetInfo 是 ui 槽位里的一个实例。
type pageWidgetInfo struct {
	ID        string
	Ref       string
	Widget    string
	Group     string
	Variants  map[string]string
	Datas     []pageDataBinding
	Triggers  []pageTrigger
	States    map[string]pageWidgetState
	Visible   bool
	Animation string
	// Fields 是 datas 中 role=field/x/series 的字段名，按声明顺序。
	Fields []string
	// Source 是 table/detail/timeline/pagination/chart 的运行时数据 key（return output id）。
	Source string
	Nested bool
	Depth  int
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
type pageInfo struct {
	ID                  string
	Name                string
	Summary             string
	Container           string // page / dialog / drawer；由 route 挂载或 open_page.container 推导
	ContainerRef        string
	IsRoute             bool
	InfoDoc             map[string]any
	WidgetDepthExceeded bool
	Sources             map[string]pageSourceInfo
	Actions             map[string]pageActionInfo
	Init                []pageStepInfo
	InitEffects         []pageEffectInfo
	Widgets             map[string]pageWidgetInfo
	WidgetOrder         []string
	Fields              map[string]pageFieldInfo
	Filters             map[string]bool
	// Params/Returns 是 info.params / info.returns 的签名；key 是业务场景名。
	Params        map[string]map[string]string
	ParamRequired map[string]map[string]bool
	Returns       map[string]map[string]pageReturnInfo
	// ParamsUsed/ReturnsUsed 记录被导航/打开/关闭步骤实际选择的签名 key。
	ParamsUsed             map[string]bool
	ReturnsUsed            map[string]bool
	FieldUsed              map[string]bool
	FormFields             map[string]bool
	SourceUsed             map[string]bool
	Topics                 map[string]pageTopicInfo
	HostActions            []string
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
	c.loadPageIndex()
	c.checkPageRouteMounts()
	c.resolvePageContext()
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
		infoDoc, _ := asMap(doc["info"])
		if pageName := stringValue(infoDoc["name"]); pageName != stem {
			c.rulef("page-structure", "%s: info.name %q must be %q", rel, pageName, stem)
		}
		pi := c.pages[id]
		if pi == nil {
			continue
		}
		lifecycleID := pageLifecycleID(doc)
		c.checkPagePageParams(rel, doc, pi)
		c.checkPageRefs(rel, pi)
		c.checkPageLimits(rel, doc)
		c.checkPageActionLifecycle(rel, doc)
		c.checkPageDatas(rel, doc, pi)
		c.checkPageSlots(rel, doc)
		c.checkPageWidgets(rel, doc, pi)
		c.checkPageRendererCoverage(rel, pi)
		c.checkPageActionSteps(rel, pi)
		c.checkPageTopics(rel, pi)
		c.checkPageActionEffects(rel, doc, pi, routeIDs)
		c.checkPageProtocol(rel, pi)
		c.checkPageNode(rel, doc, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
	}
	c.checkTopicClosure()
	c.checkTopicRefreshOverlap()
	c.checkOpenPageClosure()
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

// notFoundPageID 返回 feature.routes 的 not_found.page；该页面是唯一允许 route 为空的路由页。
func (c *Checker) notFoundPageID() string {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/features/routes.yaml"))
	if err != nil {
		return ""
	}
	notFound, _ := asMap(doc["not_found"])
	return stringValue(notFound["page"])
}

// checkOpenPageClosure 要求每个非路由页面至少被一个 open_page 打开，且容器一致。
func (c *Checker) checkOpenPageClosure() {
	for id, pi := range c.pages {
		if pi.IsRoute {
			continue
		}
		if pi.ContainerRef == "" {
			c.rulef("page-container", "%s: non-route page must be opened by an open_page step with a container", id)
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
		c.pages[id] = buildPageInfo(id, doc)
	}
	return c.pages
}

// collectNestedPageWidgets 递归展平嵌套 widget；超过深度上限时停止并标记，避免恶意树耗尽栈。
func collectNestedPageWidgets(pi *pageInfo, parent map[string]any, depth int) {
	if depth >= pageMaxWidgetDepth {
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
		collectNestedPageWidgets(pi, item, depth+1)
	}
}

// parsePageWidgetInfo 解析一个 widget 实例；嵌套 widgets 由 collectNestedPageWidgets 展平。
func parsePageWidgetInfo(item map[string]any) pageWidgetInfo {
	w := pageWidgetInfo{
		ID:        stringValue(item["id"]),
		Ref:       stringValue(item["widget"]),
		Widget:    stringValue(item["widget"]),
		Variants:  map[string]string{},
		Datas:     nil,
		States:    map[string]pageWidgetState{},
		Visible:   true,
		Animation: "none",
	}
	if group, name, variants, ok := splitWidgetRef(w.Widget); ok {
		w.Group = group
		w.Widget = name
		for _, variant := range variants {
			w.Variants[variant] = variant
		}
	}
	for _, rawData := range asList(item["datas"]) {
		data, _ := asMap(rawData)
		if data == nil {
			continue
		}
		binding := pageDataBinding{
			Field: stringValue(data["field"]),
			Value: stringValue(data["value"]),
			Role:  stringValue(data["role"]),
		}
		if binding.Role == "" {
			binding.Role = "field"
		}
		w.Datas = append(w.Datas, binding)
		if binding.Role == "field" || binding.Role == "x" || binding.Role == "series" {
			w.Fields = append(w.Fields, binding.Field)
		}
	}
	for key, rawState := range asMapValue(item["states"]) {
		state, _ := asMap(rawState)
		if state == nil {
			continue
		}
		entry := pageWidgetState{Initial: stringValue(state["initial"]), Values: map[string]bool{}}
		for _, rawValue := range asList(state["values"]) {
			if value := stringValue(rawValue); value != "" {
				entry.Values[value] = true
			}
		}
		w.States[key] = entry
	}
	if visible, ok := item["visible"].(bool); ok {
		w.Visible = visible
	}
	if animation := stringValue(item["animation"]); animation != "" {
		w.Animation = animation
	}
	for _, rawTrigger := range asList(item["triggers"]) {
		trigger, _ := asMap(rawTrigger)
		if trigger == nil {
			continue
		}
		on := stringValue(trigger["on"])
		action := stringValue(trigger["action"])
		if on != "" && action != "" {
			w.Triggers = append(w.Triggers, pageTrigger{On: on, Action: action, Summary: stringValue(trigger["summary"])})
		}
	}
	w.Nested = len(asList(item["widgets"])) > 0
	return w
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
		Filters:                map[string]bool{},
		Params:                 map[string]map[string]string{},
		ParamRequired:          map[string]map[string]bool{},
		Returns:                map[string]map[string]pageReturnInfo{},
		ParamsUsed:             map[string]bool{},
		ReturnsUsed:            map[string]bool{},
		FieldUsed:              map[string]bool{},
		FormFields:             map[string]bool{},
		SourceUsed:             map[string]bool{},
		Topics:                 map[string]pageTopicInfo{},
		TopicPublishes:         map[string][]pageTopicEmit{},
		TopicSubscribedActions: map[string]bool{},
	}
	pi.Name = stringValue(infoDoc["name"])
	pi.Summary = stringValue(infoDoc["summary"])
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
	for _, rawRef := range asList(asMapValue(infoDoc["refs"])["inbound"]) {
		ref, _ := asMap(rawRef)
		if from := stringValue(ref["from"]); from != "" {
			pi.HostActions = append(pi.HostActions, from)
		}
	}
	for _, raw := range asList(infoDoc["init"]) {
		pi.Init = append(pi.Init, parsePageStep(raw))
	}
	sourcesDoc, _ := asMap(doc["sources"])
	for key, raw := range asMapValue(sourcesDoc["data"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		pi.Sources[key] = pageSourceInfo{
			Capability: stringValue(item["capability"]),
			Operation:  stringValue(item["operation"]),
			Params:     asMapValue(item["params"]),
		}
	}
	for _, raw := range asList(sourcesDoc["fields"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		minLength, _ := toInt(item["minLength"])
		maxLength, _ := toInt(item["maxLength"])
		pi.Fields[name] = pageFieldInfo{
			Widget:       stringValue(item["widget"]),
			Render:       stringValue(item["render"]),
			Enum:         stringValue(item["enum"]),
			Label:        stringValue(item["label"]),
			Autocomplete: stringValue(item["autocomplete"]),
			Required:     boolValue(item["required"]),
			Optional:     boolValue(item["optional"]),
			Secret:       boolValue(item["secret"]),
			MinLength:    minLength,
			MaxLength:    maxLength,
		}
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
			c := pageCallForStep(pi, step)
			switch step.Kind {
			case "backend":
				if c != nil {
					info.Calls = append(info.Calls, *c)
				}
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

// pageCallForStep 把 backend step 归一化为一次调用；source step 从 sources.data 取 capability/operation。
func pageCallForStep(pi *pageInfo, step pageStepInfo) *pageCallInfo {
	if step.Kind != "backend" {
		return nil
	}
	capability, operation := step.Capability, step.Operation
	if step.Source != "" {
		if source, ok := pi.Sources[step.Source]; ok {
			capability, operation = source.Capability, source.Operation
		}
	}
	if capability == "" && operation == "" {
		return nil
	}
	return &pageCallInfo{Capability: capability, Operation: operation, Params: stepInputParams(step)}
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
		Source:         stringValue(item["source"]),
		Route:          stringValue(item["route"]),
		Page:           stringValue(item["page"]),
		Params:         stringValue(item["params"]),
		Returns:        stringValue(item["returns"]),
		Container:      stringValue(item["container"]),
		Topic:          stringValue(item["topic"]),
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
	formFieldsByAction := map[string]map[string]bool{}
	rowContextActions := map[string]bool{}
	fieldPlaced := map[string]bool{}
	filterCount := 0
	paginationCount := 0

	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		where := fmt.Sprintf("%s.ui.%s", rel, id)
		ref := piWidgetRef(id, w)
		spec, name, variants, ok := c.resolveWidgetSelection(ref)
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
			_ = spec
		}
		if w.Nested && w.Widget != "flex" {
			c.rulef("page-structure", "%s: widget %s declares widgets but %s is not a container", where, id, w.Widget)
		}
		for stateName, state := range w.States {
			if !state.Values[state.Initial] {
				c.rulef("page-structure", "%s: widget %s.states.%s.initial %s is not in values", where, id, stateName, state.Initial)
			}
		}
		for _, trigger := range w.Triggers {
			if strings.TrimSpace(trigger.Summary) == "" {
				c.rulef("page-widget-binding", "%s: trigger %s requires summary", where, trigger.On)
			}
			if _, exists := pi.Actions[trigger.Action]; !exists {
				c.rulef("page-widget-binding", "%s: trigger %s binds unknown action %s", where, trigger.On, trigger.Action)
				continue
			}
			if spec, registered := c.widgetRegistry[w.Widget]; registered && !spec.Triggers[trigger.On] {
				c.rulef("page-widget-binding", "%s: trigger %s is not declared by widget %s", where, trigger.On, w.Widget)
			}
			actionBind[trigger.Action]++
			switch {
			case w.Widget == "form" && (trigger.On == "submit" || trigger.On == "aux"):
				formFieldsByAction[trigger.Action] = setOf(w.Fields)
			case trigger.On == "row":
				rowContextActions[trigger.Action] = true
			}
		}

		switch w.Widget {
		case "form":
			if w.triggerAction("submit") == "" {
				c.rulef("page-widget-shape", "%s: form requires submit trigger", where)
			}
			if len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: form requires datas fields", where)
			}
			for _, field := range w.Fields {
				if _, ok := pi.Fields[field]; !ok {
					c.rulef("page-widget-shape", "%s: unknown field %s", where, field)
					continue
				}
				fieldPlaced[field] = true
				pi.FormFields[field] = true
			}
		case "table":
			if len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: table requires datas fields", where)
			}
			for _, field := range w.Fields {
				if _, ok := pi.Fields[field]; !ok {
					c.rulef("page-widget-shape", "%s: unknown field %s", where, field)
					continue
				}
				fieldPlaced[field] = true
			}
			pi.Widgets[id] = w
			for _, action := range w.triggerActions("row") {
				if !actionHasSource(pi.Actions[action], "row") {
					c.rulef("page-widget-shape", "%s: table action %s must read at least one row.* parameter", where, action)
				}
			}
		case "detail", "timeline":
			if len(w.Fields) == 0 {
				c.rulef("page-widget-shape", "%s: %s requires datas fields", where, w.Widget)
			}
			for _, field := range w.Fields {
				if _, ok := pi.Fields[field]; !ok {
					c.rulef("page-widget-shape", "%s: unknown field %s", where, field)
					continue
				}
				fieldPlaced[field] = true
			}
		case "chart":
			if len(w.Datas) == 0 {
				c.rulef("page-widget-shape", "%s: chart requires datas x and series", where)
			}
			xCount, seriesCount := 0, 0
			for _, data := range w.Datas {
				switch data.Role {
				case "x":
					xCount++
				case "series":
					seriesCount++
				}
			}
			if xCount != 1 {
				c.rulef("page-widget-shape", "%s: chart requires exactly one x datas entry", where)
			}
			if seriesCount == 0 {
				c.rulef("page-widget-shape", "%s: chart requires at least one series datas entry", where)
			}
			for _, field := range w.Fields {
				fieldPlaced[field] = true
			}
		case "pagination":
			paginationCount++
			items := 0
			for _, data := range w.Datas {
				if data.Role == "items" {
					items++
				}
			}
			if items != 1 {
				c.rulef("page-widget-shape", "%s: pagination requires exactly one items datas entry", where)
			}
		case "field":
			if len(w.Datas) != 1 || w.Datas[0].Role != "field" {
				c.rulef("page-widget-shape", "%s: field widget requires exactly one field datas entry", where)
				continue
			}
			field := w.Datas[0].Field
			if _, ok := pi.Fields[field]; !ok {
				c.rulef("page-widget-shape", "%s: unknown field %s", where, field)
				continue
			}
			fieldPlaced[field] = true
		case "text":
			if len(w.Datas) != 1 || w.Datas[0].Role != "field" {
				c.rulef("page-widget-shape", "%s: text widget requires exactly one field datas entry", where)
			}
		case "filters":
			filterCount++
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
	for field := range pi.FormFields {
		if !actionConsumesFormField(pi, field) {
			c.rulef("page-field-binding", "%s: form field %s is not consumed by any backend step", rel, field)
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

// checkPageDatas 校验 widget.datas 的来源、字段、敏感级别与 form 消费。
func (c *Checker) checkPageDatas(rel string, doc map[string]any, pi *pageInfo) {
	returns := c.pageReturnFields(pi)
	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		where := fmt.Sprintf("%s.ui.%s", rel, id)
		seenField := map[string]bool{}
		for _, data := range w.Datas {
			if data.Field == "" || data.Value == "" {
				c.rulef("page-widget-datas", "%s: datas requires field and value", where)
				continue
			}
			if data.Role == "field" && seenField[data.Field] {
				c.rulef("page-widget-datas", "%s: duplicate datas field %s", where, data.Field)
			}
			seenField[data.Field] = true
			switch {
			case strings.HasPrefix(data.Value, "form."):
				field := strings.TrimPrefix(data.Value, "form.")
				if data.Role != "field" {
					c.rulef("page-widget-datas", "%s: form.%s is only allowed on role=field", where, field)
					continue
				}
				if w.Widget != "form" {
					c.rulef("page-widget-datas", "%s: form.%s is only allowed on a form widget", where, field)
					continue
				}
				if _, ok := pi.Fields[field]; !ok {
					c.rulef("page-widget-datas", "%s: form.%s is not declared in sources.fields", where, field)
					continue
				}
				pi.FieldUsed[field] = true
				pi.FormFields[field] = true
			case strings.HasPrefix(data.Value, "info."):
				if w.Widget != "text" {
					c.rulef("page-widget-datas", "%s: %s is only allowed on a text widget", where, data.Value)
				}
			default:
				ref, ok := c.resolvePageReturn(pi, returns, data.Value)
				if !ok {
					c.rulef("page-widget-datas", "%s: datas value %s is not a declared return", where, data.Value)
					continue
				}
				if data.Role == "items" {
					if w.Source == "" {
						w.Source = ref
					}
					continue
				}
				field := data.Field
				if _, ok := pi.Fields[field]; !ok {
					c.rulef("page-widget-datas", "%s: field %s is not declared in sources.fields", where, field)
					continue
				}
				if w.Widget == "form" {
					pi.FormFields[field] = true
				}
				if pi.Fields[field].Secret && w.Widget != "form" {
					c.rulef("page-field-sensitivity", "%s: display widget must not bind secret field %s", where, field)
				}
				fields := returns[ref]
				if len(fields) > 0 {
					if _, ok := fields[field]; !ok {
						c.rulef("page-widget-datas", "%s: field %s is not returned by %s", where, field, data.Value)
					} else if fields[field] == "secret" {
						if !pi.Fields[field].Secret {
							c.rulef("page-field-sensitivity", "%s: secret field %s must declare secret: true", where, field)
						}
						if w.Widget != "form" {
							c.rulef("page-field-sensitivity", "%s: display widget must not bind secret field %s", where, field)
						}
					}
				}
				pi.FieldUsed[field] = true
				if w.Source == "" && (w.Widget == "table" || w.Widget == "detail" || w.Widget == "timeline" || w.Widget == "chart") {
					w.Source = ref
				}
			}
		}
		pi.Widgets[id] = w
	}
	for field, meta := range pi.Fields {
		if !pi.FieldUsed[field] {
			c.rulef("page-field-binding", "%s: field %s is not consumed by any widget datas", rel, field)
		}
		if meta.Required && meta.Optional {
			c.rulef("page-field-refs", "%s: field %s cannot be both required and optional", rel, field)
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
	sourcesDoc, _ := asMap(doc["sources"])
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
			} else if _, ok := pi.Fields[entry.Field]; !ok {
				c.rulef("page-field-refs", "%s: actions.%s.errors[%d] field %s is not declared in sources.fields", rel, actionName, i, entry.Field)
			}
		}
	}
}

// pageReturnFields 返回 actions/init 中 backend step 的 return output → 字段集合。
// source step 的 return id 是 source key，字段来自 source capability 的 service 返回。
func (c *Checker) pageReturnFields(pi *pageInfo) map[string]map[string]string {
	out := map[string]map[string]string{}
	addStep := func(step pageStepInfo) {
		if step.Kind != "backend" {
			return
		}
		fields := map[string]string{}
		capability := step.Capability
		if step.Source != "" {
			if source, ok := pi.Sources[step.Source]; ok {
				capability = source.Capability
				fields = c.serviceResponseFields(capability)
				out[step.Source] = fields
			}
			return
		}
		for _, output := range step.Output {
			fieldSet := map[string]string{}
			if output.Type != "" {
				c.collectTypeFields(output.Type, fieldSet, map[string]bool{})
			}
			if len(fieldSet) == 0 && capability != "" {
				fieldSet = c.serviceResponseFields(capability)
			}
			out[output.ID] = fieldSet
		}
	}
	for _, step := range pi.Init {
		addStep(step)
	}
	for _, action := range pi.Actions {
		for _, step := range action.Steps {
			addStep(step)
		}
	}
	return out
}

// resolvePageReturn 解析 actions.<action>.returns.<output> 或 init.returns.<output>。
func (c *Checker) resolvePageReturn(pi *pageInfo, _ map[string]map[string]string, value string) (string, bool) {
	head, tail, ok := strings.Cut(value, ".returns.")
	if !ok {
		return "", false
	}
	output := strings.SplitN(tail, ".", 2)[0]
	output = strings.SplitN(output, "[", 2)[0]
	switch head {
	case "init":
		for _, step := range pi.Init {
			if step.Kind != "backend" {
				continue
			}
			if step.Source != "" && step.Source == output {
				return output, true
			}
			for _, item := range step.Output {
				if item.ID == output {
					return output, true
				}
			}
		}
	default:
		actionName, ok := strings.CutPrefix(head, "actions.")
		if !ok {
			return "", false
		}
		action, ok := pi.Actions[actionName]
		if !ok {
			return "", false
		}
		for _, step := range action.Steps {
			if step.Kind != "backend" {
				continue
			}
			if step.Source != "" && step.Source == output {
				return output, true
			}
			for _, item := range step.Output {
				if item.ID == output {
					return output, true
				}
			}
		}
	}
	return "", false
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
				if step.Kind != "close_page" {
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
			match := (step.Kind == "open_page" && step.Page == pi.ID) || (step.Kind == "navigate" && c.pageForRoute(step.Route) == pi)
			if !match {
				continue
			}
			found = true
			selected = step.Params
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
			if step.Kind == "open_page" && step.Page == pi.ID {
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
				if step.Kind == "close_page" && step.Returns == value {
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

// checkPageLimits 校验字段长度边界的顺序关系。
func (c *Checker) checkPageLimits(rel string, doc map[string]any) {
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
		if _, ok := pi.Fields[column]; !ok {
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
		if !pi.SourceUsed[key] {
			c.rulef("page-field-binding", "%s: source %s is not consumed by any init.source step", rel, key)
		}
	}
	for i, step := range pi.Init {
		if step.Kind != "backend" {
			continue
		}
		where := fmt.Sprintf("init[%d]", i)
		operation, capability := step.Operation, step.Capability
		if step.Source != "" {
			source, ok := pi.Sources[step.Source]
			if !ok {
				c.rulef("page-protocol", "%s: %s source %s is not declared", rel, where, step.Source)
				continue
			}
			operation, capability = source.Operation, source.Capability
		}
		if operation == "" {
			c.rulef("page-protocol", "%s: %s requires operation or source", rel, where)
			continue
		}
		c.checkPageOperation(rel, where, operation, capability, pi.ID)
		if operation != "" && step.Source == "" {
			actionOps[operation] = "init"
		}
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
				c.rulef("page-protocol", "%s: GET operation %s must be bound by a sources.data entry", rel, opID)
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

// resolvePageContext 推导页面容器、选择 params/returns 签名并记录 usage。
func (c *Checker) resolvePageContext() {
	if c.pages == nil {
		c.loadPageIndex()
	}
	notFound := c.notFoundPageID()
	for id, pi := range c.pages {
		if _, ok := c.pageRouteByPage[id]; ok || id == notFound {
			pi.IsRoute = true
			pi.Container = "page"
			pi.ContainerRef = ""
		}
	}
	for _, pi := range c.pages {
		for name, action := range pi.Actions {
			for i := range action.Steps {
				c.resolvePageStep(pi, &action.Steps[i])
			}
			pi.Actions[name] = action
		}
		for i := range pi.Init {
			c.resolvePageStep(pi, &pi.Init[i])
		}
	}
}

// resolvePageStep 为 navigate/open_page/close_page 选择签名，并推导 open_page 容器。
func (c *Checker) resolvePageStep(pi *pageInfo, step *pageStepInfo) {
	switch step.Kind {
	case "navigate":
		target := c.pageForRoute(step.Route)
		if target == nil {
			return
		}
		if key, ok := selectPageSignature(target.Params, step.Params); ok {
			step.Params = key
			if key != "" {
				target.ParamsUsed[key] = true
			}
		}
	case "open_page":
		target := c.pages[step.Page]
		if target == nil {
			return
		}
		if key, ok := selectPageSignature(target.Params, step.Params); ok {
			step.Params = key
			if key != "" {
				target.ParamsUsed[key] = true
			}
		}
		if key, ok := selectPageSignature(target.Returns, step.Returns); ok {
			step.Returns = key
			if key != "" {
				target.ReturnsUsed[key] = true
			}
		}
		if step.Container != "" {
			if _, _, _, ok := c.resolveWidgetSelection(step.Container); !ok {
				return
			}
			if target.ContainerRef == "" {
				target.ContainerRef = step.Container
				if _, name, _, ok := splitWidgetRef(step.Container); ok {
					target.Container = name
				}
			} else if target.ContainerRef != step.Container {
				c.rulef("page-container", "%s: open_page target %s uses container %s, want %s", pi.ID, target.ID, step.Container, target.ContainerRef)
			}
		}
	case "close_page":
		if key, ok := selectPageSignature(pi.Returns, step.Returns); ok {
			step.Returns = key
			if key != "" {
				pi.ReturnsUsed[key] = true
			}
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
	c.checkPageStepList(rel, "info.init", pi.Init, pi)
}

// checkPageStepList 校验一个有序 step 列表；actions.steps 与 info.init 共用。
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
			if step.Source != "" {
				if step.Capability != "" || step.Operation != "" {
					c.rulef("page-action-steps", "%s: backend source step must not declare capability/operation", where)
				}
				source, ok := pi.Sources[step.Source]
				if !ok {
					c.rulef("page-action-steps", "%s: backend source %s is not declared", where, step.Source)
					break
				}
				pi.SourceUsed[step.Source] = true
				c.checkPageParams(where, source.Capability, map[string]any{"input": stepsInputAny(step.Input)})
			} else if step.Capability == "" || step.Operation == "" {
				c.rulef("page-action-steps", "%s: backend requires source or capability+operation", where)
			}
			capability := step.Capability
			if step.Source != "" {
				if source, ok := pi.Sources[step.Source]; ok {
					capability = source.Capability
				}
			}
			for _, out := range step.Output {
				allowed := c.serviceResponseFields(capability)
				if _, ok := allowed[out.ID]; !ok && capability != "" {
					c.rulef("page-action-steps", "%s: output %s is not returned by %s", where, out.ID, capability)
				}
			}
		case "navigate":
			if step.Route == "" {
				c.rulef("page-action-steps", "%s: navigate requires route", where)
				break
			}
			target := c.pageForRoute(step.Route)
			c.checkStepTargetParams(where, step, target, pi)
		case "open_page":
			if step.Page == "" {
				c.rulef("page-action-steps", "%s: open_page requires page", where)
				break
			}
			if step.Container == "" {
				c.rulef("page-container", "%s: open_page requires container", where)
			} else if _, name, _, ok := c.resolveWidgetSelection(step.Container); !ok || (!strings.HasPrefix(step.Container, "_widgets.feedback.dialog.") && !strings.HasPrefix(step.Container, "_widgets.feedback.drawer.")) {
				c.rulef("page-container", "%s: open_page container %s must be a _widgets.feedback.dialog or _widgets.feedback.drawer full reference", where, step.Container)
				_ = name
			}
			target := c.pages[step.Page]
			if target != nil && target.IsRoute {
				c.rulef("page-container", "%s: open_page target %s must not be route-mounted", where, step.Page)
			}
			c.checkStepTargetParams(where, step, target, pi)
			c.checkStepReturns(where, target, step.Returns, step.Input, step.Output, false)
		case "close_page":
			if pi.IsRoute {
				c.rulef("page-container", "%s: close_page is only allowed in non-route pages", where)
			}
			c.checkStepReturns(where, pi, step.Returns, step.Input, step.Output, true)
		case "set_state":
			w, ok := pi.Widgets[step.Widget]
			if !ok {
				c.rulef("page-action-steps", "%s: set_state widget %s is not a page widget", where, step.Widget)
			} else if state, ok := w.States[step.State]; !ok {
				c.rulef("page-action-steps", "%s: set_state.state %s is not a states group of widget %s", where, step.State, step.Widget)
			} else if !state.Values[step.Value] {
				c.rulef("page-action-steps", "%s: set_state.value %s is not in %s.values", where, step.Value, step.State)
			}
		case "frontend", "refresh", "emit":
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
		if len(step.Rules) > 0 && step.Kind != "frontend" {
			c.rulef("page-action-lifecycle", "%s: rules are only allowed on frontend steps", where)
		}
		if len(step.Errors) > 0 && step.Kind != "backend" && step.Kind != "frontend" {
			c.rulef("page-action-steps", "%s: errors are only allowed on backend or frontend steps", where)
		}
	}
	c.checkStepReachability(rel, prefix, steps, index)
}

// stepsInputAny 把 step.input 转成 checkPageParams 需要的 any 列表。
func stepsInputAny(inputs []pageStepInput) []any {
	out := make([]any, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, map[string]any{"id": in.ID, "type": in.Type})
	}
	return out
}

// checkStepReturns 校验 open_page/close_page 的 output 声明与 input 覆盖目标页对应 returns 签名。
func (c *Checker) checkStepReturns(where string, target *pageInfo, signature string, inputs []pageStepInput, outputs []pageStepOutput, requireInputs bool) {
	if target == nil || signature == "" {
		return
	}
	returns, ok := target.Returns[signature]
	if !ok {
		return
	}
	declared := map[string]bool{}
	for _, output := range outputs {
		declared[output.ID] = true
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

// checkStepTargetParams 校验导航/打开页面的 step.input 覆盖目标页对应 params 签名的必填参数。
func (c *Checker) checkStepTargetParams(where string, step pageStepInfo, target, source *pageInfo) {
	if target == nil {
		return
	}
	key := step.Params
	if key == "" {
		return
	}
	required := target.ParamRequired[key]
	provided := map[string]bool{}
	for _, input := range step.Input {
		provided[input.ID] = true
	}
	for name, isRequired := range required {
		if isRequired && !provided[name] {
			c.rulef("page-action-effects", "%s: %s target %s requires input %s for %s", where, step.Kind, target.ID, name, key)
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
func (c *Checker) checkPageActionEffects(rel string, doc map[string]any, pi *pageInfo, routeIDs map[string]bool) {
	for i, effect := range pi.InitEffects {
		c.checkPageEffect(rel, fmt.Sprintf("%s.info.init.effects[%d]", rel, i), effect, pi, routeIDs)
	}
	for name, action := range pi.Actions {
		if len(action.Calls) > 0 && action.Operation == "" {
			c.rulef("page-action-flow", "%s: actions.%s has a backend step but does not declare operation", rel, name)
		}
		if len(action.Calls) == 0 && action.Operation != "" {
			c.rulef("page-action-flow", "%s: actions.%s declares operation but has no backend step", rel, name)
		}
		for i, effect := range action.Effects {
			c.checkPageEffect(rel, fmt.Sprintf("%s.actions.%s.effects[%d]", rel, name, i), effect, pi, routeIDs)
		}
	}
}

func (c *Checker) checkPageEffect(rel, where string, effect pageEffectInfo, pi *pageInfo, routeIDs map[string]bool) {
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
		} else if target.IsRoute {
			c.rulef("page-action-effects", "%s: open_page target %s must not be route-mounted", where, effect.Page)
		}
		for _, key := range effect.RefreshOnClose {
			if !sourceKeys[key] {
				c.rulef("page-action-effects", "%s: refresh_on_close source %s is not a source of %s", where, key, pi.ID)
			}
		}
	case "close_page":
		if pi.IsRoute {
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

// checkPageActionLifecycle 校验动作的错误码与规则引用存在性。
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
	info, _ := asMap(doc["info"])
	for _, rawStep := range asList(info["init"]) {
		step, _ := asMap(rawStep)
		stepID := stringValue(step["id"])
		for _, rawCode := range asList(step["errors"]) {
			code, _ := rawCode.(string)
			if code != "" && !c.errorCodeDeclared(code) {
				c.rulef("page-action-lifecycle", "%s: info.init.%s errors references unknown error %s", rel, stepID, code)
			}
		}
		for _, rawRule := range asList(step["rules"]) {
			ruleID, _ := rawRule.(string)
			if ruleID != "" && !c.ruleIDSet[ruleID] {
				c.rulef("page-action-lifecycle", "%s: info.init.%s rules %s does not exist", rel, stepID, ruleID)
			}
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
	for _, step := range pi.Init {
		for _, input := range step.Input {
			if input.Value == "form."+field {
				return true
			}
		}
	}
	return false
}
