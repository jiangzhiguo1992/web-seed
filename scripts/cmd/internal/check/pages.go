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
	"github.com/yourorg/web-seed/scripts/cmd/internal/pagedef"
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
	Sources        []string
	RefreshOnClose []string
}

// pageActionInfo 是页面动作的调用、规则与效果摘要。
type pageActionInfo struct {
	Calls   []pageCallInfo
	Params  map[string]any
	OnError []string
	Kind    string
	Rules   []string
	Guards  []string
	Effects []pageEffectInfo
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
type pageTrigger struct {
	On     string
	Action string
}

// pageWidgetInfo 是 ui.widgets 的一个实例；props 解包成常用字段，原 map 供通用校验。
type pageWidgetInfo struct {
	ID          string
	Widget      string
	Variant     string
	Variants    map[string]string
	VariantsRaw map[string]any
	Props       map[string]any
	Style       map[string]string
	Triggers    []pageTrigger
	Fields      []string
	Field       string
	Data        string
	X           string
	Series      []string
	Source      string
	Tabs        []pageTabInfo
	Steps       []pageTabInfo
	Items       []pageTabInfo
	Current     string
	Commands    []pageCommandInfo
	Min         string
	Max         string
	States      []string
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
	ID           string
	Presentation string
	Layout       string
	Route        string
	Sources      map[string]pageSourceInfo
	Actions      map[string]pageActionInfo
	Widgets      map[string]pageWidgetInfo
	WidgetOrder  []string
	TopLevel     []string
	Fields       map[string]bool
	FieldWidget  map[string]string
	Filters      map[string]bool
	ViewStates   map[string]bool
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

// checkPagePresentations 校验展示形态的容器：必须是已注册的页面配方。
func (c *Checker) checkPagePresentations() {
	names := make([]string, 0, len(c.pageDoc.Presentations))
	for name := range c.pageDoc.Presentations {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		presentation := c.pageDoc.Presentations[name]
		spec, ok := c.widgetRegistry[presentation.Container]
		if !ok {
			c.rulef("page-presentation", "contracts/_meta/_pages.yaml: presentation %s container %s is not registered", name, presentation.Container)
			continue
		}
		if !spec.Page {
			c.rulef("page-presentation", "contracts/_meta/_pages.yaml: presentation %s container %s must be a page recipe", name, presentation.Container)
		}
	}
}

// checkLayoutWidgets 在 widget 注册表加载后校验版式里的 widget 引用：
// accepts / required_widgets / forbidden_widgets 必须是已注册、可页面放置且可渲染的 widget。
func (c *Checker) checkLayoutWidgets() {
	names := make([]string, 0, len(c.pageDoc.Layouts))
	for name := range c.pageDoc.Layouts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		layout := c.pageDoc.Layouts[name]
		for _, slot := range layout.Slots {
			for _, widget := range slot.Accepts {
				if !c.pageWidgetUsable(widget) {
					c.rulef("page-layout", "contracts/_meta/_pages.yaml: layout %s slot %s accepts unknown, non-page or non-renderable widget %s", name, slot.Name, widget)
				}
			}
		}
		for _, widget := range layout.RequiredWidgets {
			if !c.pageWidgetUsable(widget) {
				c.rulef("page-layout", "contracts/_meta/_pages.yaml: layout %s required widget %s is unknown, non-page or non-renderable", name, widget)
			}
		}
		for _, widget := range layout.ForbiddenWidgets {
			if !c.pageWidgetUsable(widget) {
				c.rulef("page-layout", "contracts/_meta/_pages.yaml: layout %s forbidden widget %s is unknown, non-page or non-renderable", name, widget)
			}
		}
	}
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

// pageContainer 判断 widget 是否被某个 presentation 用作页面容器。
func (c *Checker) pageContainer(name string) bool {
	for _, presentation := range c.pageDoc.Presentations {
		if presentation.Container == name {
			return true
		}
	}
	return false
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

// widgetStyleProperties 汇总 widget 配方可被页面实例覆盖的属性。
func widgetStyleProperties(node map[string]any) map[string]bool {
	out := map[string]bool{}
	collect := func(raw any) {
		for key := range asMapValue(raw) {
			if !strings.HasPrefix(key, "$") {
				out[key] = true
			}
		}
	}
	collect(node["base"])
	for _, rawVariant := range asMapValue(node["variants"]) {
		collect(asMapValue(asMapValue(rawVariant)["properties"]))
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
	StyleProps   map[string]bool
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
	c.loadPageDoc()
	if c.pageDocErr {
		return
	}
	c.checkPagePresentations()
	c.checkLayoutWidgets()
	c.loadPageIndex()
	openedPages := map[string]bool{}
	lifecycleIDs, lifecycleActions, lifecycleStates := c.pageLifecycleIndex()
	serviceIDs := c.pageServiceIndex()
	routeIDs := c.pageRouteIndex()
	eventNames := c.analyticsEventNames()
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
		if page, _ := doc["page"].(string); page != stem {
			c.rulef("page-structure", "%s: page %q must be %q", rel, page, stem)
		}
		pi := c.pages[id]
		if pi == nil {
			continue
		}
		if route, _ := doc["route"].(string); route != "" && routeIDs != nil && !routeIDs[route] {
			c.rulef("page-refs", "%s: unknown route %s", rel, route)
		}
		lifecycleID := pageLifecycleID(doc)
		c.checkPageViewStates(rel, doc, pi)
		c.checkPageLimits(rel, doc)
		c.checkPageAnalytics(rel, doc, eventNames)
		c.checkPageActionLifecycle(rel, doc)
		c.checkPageFieldRefs(rel, doc)
		c.checkPagePresentation(rel, doc, pi)
		c.checkPageStyle(rel, doc, pi)
		c.checkPageWidgets(rel, doc, pi)
		c.checkPageRendererCoverage(rel, pi)
		c.checkPageCommands(rel, pi)
		c.checkPageTabs(rel, pi)
		c.checkPageSteps(rel, pi)
		c.checkPageMenu(rel, pi)
		c.checkPageActionEffects(rel, doc, pi, routeIDs, openedPages)
		c.checkPageLayout(rel, doc, pi)
		c.checkPageProtocol(rel, pi)
		c.checkPageNode(rel, doc, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
	}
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
				StyleProps:  widgetStyleProperties(node),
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
				c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: page widget must not declare variants; use _pages.yaml")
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

// loadPageTypes 解析 _meta/_pages.yaml：页面类型、槽位顺序与槽位级 widget 白名单。
func (c *Checker) loadPageDoc() {
	if c.pageDocLoaded {
		return
	}
	c.pageDocLoaded = true
	doc, issues, err := pagedef.Load(c.root)
	if err != nil {
		c.pageDocErr = true
		c.rulef("page-presentation", "contracts/_meta/_pages.yaml: %v", err)
		return
	}
	for _, issue := range issues {
		switch issue.Rule {
		case "page-layout":
			c.rulef("page-layout", "%s", issue.Message)
		default:
			c.rulef("page-presentation", "%s", issue.Message)
		}
	}
	if len(issues) > 0 {
		c.pageDocErr = true
	}
	if doc == nil {
		c.pageDocErr = true
		return
	}
	c.pageDoc = doc
	if len(doc.Layouts) == 0 || len(doc.Presentations) == 0 {
		c.pageDocErr = true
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

// checkPagePresentation 校验展示形态与路由策略。
func (c *Checker) checkPagePresentation(rel string, doc map[string]any, pi *pageInfo) {
	name, _ := doc["presentation"].(string)
	presentation, ok := c.pageDoc.Presentations[name]
	if !ok {
		c.rulef("page-presentation", "%s: presentation %q is not registered in _meta/_pages.yaml", rel, name)
		return
	}
	route, _ := doc["route"].(string)
	if presentation.RequiresRoute() && route == "" && pi.ID != c.notFoundPageID() {
		c.rulef("page-presentation", "%s: presentation %s requires a route", rel, name)
	}
	if presentation.ForbidsRoute() && route != "" {
		c.rulef("page-presentation", "%s: presentation %s must not declare a route", rel, name)
	}
}

// checkPageStyle 校验页面容器样式覆盖：属性必须来自 presentation.container 配方。
func (c *Checker) checkPageStyle(rel string, doc map[string]any, pi *pageInfo) {
	style, _ := asMap(doc["style"])
	if len(style) == 0 {
		return
	}
	presentation, ok := c.pageDoc.Presentations[pi.Presentation]
	if !ok {
		return
	}
	spec, ok := c.widgetRegistry[presentation.Container]
	if !ok {
		return
	}
	for key := range style {
		if !spec.StyleProps[key] {
			c.rulef("page-widget-style", "%s.style.%s is not a property of container %s", rel, key, presentation.Container)
		}
	}
	if model := c.loadPageStyleModel(); model != nil {
		c.checkStyleProps(model, rel+".style", style)
	}
}

// loadPageStyleModel 按需加载样式模型；样式本身的问题由 checkStyles 统一上报。
func (c *Checker) loadPageStyleModel() *styles.Model {
	if c.pageStyleModelLoaded {
		return c.pageStyleModel
	}
	c.pageStyleModelLoaded = true
	doc, err := styles.LoadWithWidgets(
		filepath.Join(c.root, "contracts/_meta/_styles.yaml"),
		filepath.Join(c.root, "contracts/_meta/_widgets.yaml"),
	)
	if err != nil {
		return nil
	}
	model, issues := styles.Build(doc)
	if len(issues) > 0 {
		return nil
	}
	c.pageStyleModel = model
	return model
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
		presentation, ok := c.pageDoc.Presentations[pi.Presentation]
		if !ok || !presentation.ForbidsRoute() {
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
		c.pages[id] = buildPageInfo(id, doc)
	}
	return c.pages
}

// buildPageInfo 从页面文档构建解析索引；不做校验。
func buildPageInfo(id string, doc map[string]any) *pageInfo {
	pi := &pageInfo{
		ID:           id,
		Sources:      map[string]pageSourceInfo{},
		Actions:      map[string]pageActionInfo{},
		Widgets:      map[string]pageWidgetInfo{},
		Fields:       map[string]bool{},
		FieldWidget:  map[string]string{},
		Filters:      map[string]bool{},
		ViewStates:   map[string]bool{},
		Presentation: stringValue(doc["presentation"]),
		Layout:       stringValue(doc["layout"]),
	}
	pi.Route = stringValue(doc["route"])
	for key, raw := range asMapValue(doc["sources"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		capability, _ := item["capability"].(string)
		operation, _ := item["operation"].(string)
		pi.Sources[key] = pageSourceInfo{Capability: capability, Operation: operation, Params: asMapValue(item["params"])}
	}
	for name, raw := range asMapValue(doc["actions"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		info := pageActionInfo{Params: asMapValue(item["params"])}
		info.Kind = stringValue(item["kind"])
		info.Rules = stringList(item["rules"])
		if guard, _ := asMap(item["available_when"]); guard != nil {
			info.Guards = stringList(guard["rules"])
		}
		for _, rawCall := range asList(item["calls"]) {
			call, _ := asMap(rawCall)
			if call == nil {
				continue
			}
			capability, _ := call["capability"].(string)
			operation, _ := call["operation"].(string)
			info.Calls = append(info.Calls, pageCallInfo{Capability: capability, Operation: operation, Params: asMapValue(call["params"])})
		}
		for _, rawErr := range asList(item["on_error"]) {
			entry, _ := asMap(rawErr)
			if code := stringValue(entry["error"]); code != "" {
				info.OnError = append(info.OnError, code)
			}
		}
		for _, rawEffect := range asList(item["effects"]) {
			effect, _ := asMap(rawEffect)
			if effect == nil {
				continue
			}
			info.Effects = append(info.Effects, pageEffectInfo{
				Effect:         stringValue(effect["effect"]),
				Route:          stringValue(effect["route"]),
				Page:           stringValue(effect["page"]),
				Sources:        stringList(effect["sources"]),
				RefreshOnClose: stringList(effect["refresh_on_close"]),
			})
		}
		pi.Actions[name] = info
	}
	ui, _ := asMap(doc["ui"])
	for _, raw := range asList(ui["widgets"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		props := asMapValue(item["props"])
		w := pageWidgetInfo{
			ID:          stringValue(item["id"]),
			Widget:      stringValue(item["widget"]),
			Variant:     stringValue(item["variant"]),
			Variants:    stringMap(item["variants"]),
			VariantsRaw: asMapValue(item["variants"]),
			Props:       props,
			Style:       stringMap(item["style"]),
			Field:       stringValue(props["field"]),
			Data:        stringValue(props["data"]),
			X:           stringValue(props["x"]),
			Series:      stringList(props["series"]),
			Source:      stringValue(props["source"]),
			Fields:      stringList(props["fields"]),
			Min:         stringValue(props["min"]),
			Max:         stringValue(props["max"]),
			States:      stringList(item["states"]),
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
		pi.Widgets[w.ID] = w
		pi.WidgetOrder = append(pi.WidgetOrder, w.ID)
		pi.TopLevel = append(pi.TopLevel, w.ID)
	}
	pi.Elements = pi.Widgets
	for _, raw := range asList(ui["fields"]) {
		item, _ := asMap(raw)
		if name := stringValue(item["id"]); name != "" {
			pi.Fields[name] = true
			pi.FieldWidget[name] = stringValue(item["widget"])
		}
	}
	for _, raw := range asList(ui["filters"]) {
		item, _ := asMap(raw)
		if name := stringValue(item["id"]); name != "" {
			pi.Filters[name] = true
		}
	}
	for key := range asMapValue(ui["view_states"]) {
		pi.ViewStates[key] = true
	}
	return pi
}

// checkPageWidgets 校验 widget 注册、顶层放置、字段/数据/状态/动作绑定。
func (c *Checker) checkPageWidgets(rel string, doc map[string]any, pi *pageInfo) {
	if len(pi.WidgetOrder) == 0 {
		c.rulef("page-structure", "%s: ui.widgets must not be empty", rel)
		return
	}
	seenWidget := map[string]bool{}
	for _, id := range pi.WidgetOrder {
		if seenWidget[id] {
			c.rulef("page-structure", "%s: duplicate widget id %s", rel, id)
		}
		seenWidget[id] = true
	}
	uiDoc, _ := asMap(doc["ui"])
	seenField := map[string]bool{}
	for i, raw := range asList(uiDoc["fields"]) {
		field, _ := asMap(raw)
		name := stringValue(field["id"])
		if name == "" {
			continue
		}
		if seenField[name] {
			c.rulef("page-structure", "%s: duplicate field %s at ui.fields[%d]", rel, name, i)
		}
		seenField[name] = true
	}
	seenFilter := map[string]bool{}
	for i, raw := range asList(uiDoc["filters"]) {
		filter, _ := asMap(raw)
		name := stringValue(filter["id"])
		if name == "" {
			continue
		}
		if seenFilter[name] {
			c.rulef("page-structure", "%s: duplicate filter %s at ui.filters[%d]", rel, name, i)
		}
		seenFilter[name] = true
	}
	actionBind := map[string]int{}
	formFieldsByAction := map[string]map[string]bool{}
	rowContextActions := map[string]bool{}
	fieldPlaced := map[string]bool{}
	sourceUsed := map[string]bool{}
	filterCount := 0
	paginationCount := 0
	stateBound := map[string]bool{}

	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		where := fmt.Sprintf("%s.ui.widgets.%s", rel, id)
		spec, registered := c.widgetRegistry[w.Widget]
		if !registered {
			c.rulef("page-widget-registry", "%s: widget %s is not registered in _meta/_widgets.yaml", where, w.Widget)
		} else {
			if !c.pageWidgetUsable(w.Widget) {
				c.rulef("page-renderer", "%s: widget %s is not a renderable page widget", where, w.Widget)
			}
			c.checkWidgetVariantSelection(where, w, spec)
			c.checkWidgetProps(where, w, spec, pi)
			c.checkWidgetStyle(where, w, spec)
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
				c.rulef("page-widget-binding", "%s: state %s is not declared in ui.view_states", where, state)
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
				sourceUsed[w.Source] = true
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
				sourceUsed[w.Source] = true
			}
		case "timeline":
			if w.Source == "" {
				c.rulef("page-widget-shape", "%s: timeline requires source", where)
			} else {
				c.checkSourceColumns(where, pi, w.Source, w.Fields, fieldPlaced)
				sourceUsed[w.Source] = true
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
				sourceUsed[w.Source] = true
			}
		case "pagination":
			paginationCount++
			if w.Source == "" {
				c.rulef("page-widget-shape", "%s: pagination requires source", where)
			} else if _, ok := pi.Sources[w.Source]; !ok {
				c.rulef("page-widget-shape", "%s: unknown source %s", where, w.Source)
			} else {
				sourceUsed[w.Source] = true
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
			copyDoc, _ := asMap(asMapValue(doc["ui"])["copy"])
			if copyDoc == nil || copyDoc[w.Field] == nil {
				c.rulef("page-widget-shape", "%s: copy.%s is not declared", where, w.Field)
			}
		case "button", "toggle":
			if len(w.Triggers) == 0 {
				c.rulef("page-widget-shape", "%s: %s requires a trigger binding", where, w.Widget)
			}
		}
	}

	for name := range pi.Actions {
		if actionBind[name] != 1 {
			c.rulef("page-widget-binding", "%s: action %s must be bound by exactly one trigger, got %d", rel, name, actionBind[name])
		}
	}
	for name := range pi.Fields {
		if !fieldPlaced[name] {
			c.rulef("page-widget-shape", "%s: field %s is not placed in any widget", rel, name)
		}
	}
	for key := range pi.Sources {
		if !sourceUsed[key] {
			c.rulef("page-widget-shape", "%s: source %s is not consumed by any table/detail/timeline/chart/pagination widget", rel, key)
		}
	}
	if len(pi.Filters) > 0 && filterCount != 1 {
		c.rulef("page-widget-shape", "%s: filters require exactly one filters widget, got %d", rel, filterCount)
	}
	if len(pi.Filters) == 0 && filterCount > 0 {
		c.rulef("page-widget-shape", "%s: filters widget requires ui.filters", rel)
	}
	ui, _ := asMap(doc["ui"])
	if _, ok := asMap(ui["pagination"]); ok {
		if paginationCount != 1 {
			c.rulef("page-widget-shape", "%s: pagination requires exactly one pagination widget, got %d", rel, paginationCount)
		}
	} else if paginationCount > 0 {
		c.rulef("page-widget-shape", "%s: pagination widget requires ui.pagination", rel)
	}
	for key, raw := range asMapValue(ui["view_states"]) {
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

// checkWidgetStyle 校验实例样式覆盖：属性必须来自该 widget 配方，值必须来自 _styles。
func (c *Checker) checkWidgetStyle(where string, w pageWidgetInfo, spec widgetSpec) {
	for key := range w.Style {
		if !spec.StyleProps[key] {
			c.rulef("page-widget-style", "%s.style.%s is not a property of widget %s", where, key, w.Widget)
		}
	}
	if model := c.loadPageStyleModel(); model != nil {
		c.checkStyleProps(model, where+".style", stringAnyMap(w.Style))
	}
}

// stringAnyMap 把 string->string 转为样式校验需要的 map[string]any。
func stringAnyMap(values map[string]string) map[string]any {
	out := map[string]any{}
	for key, value := range values {
		out[key] = value
	}
	return out
}

func (c *Checker) pageFieldSources(doc map[string]any) (map[string]string, map[string]bool) {
	allowed := map[string]string{}
	queries := map[string]bool{}
	addParams := func(node map[string]any) {
		params, _ := asMap(node["params"])
		for _, raw := range params {
			param, _ := asMap(raw)
			from, _ := param["from"].(string)
			if from == "" {
				continue
			}
			prefix, rest, ok := strings.Cut(from, ".")
			if !ok || rest == "" {
				continue
			}
			leaf := rest
			if idx := strings.LastIndex(rest, "."); idx >= 0 {
				leaf = rest[idx+1:]
			}
			switch prefix {
			case "query":
				queries[leaf] = true
				allowed[leaf] = ""
			case "form", "row", "route", "device", "user", "page":
				allowed[leaf] = ""
			}
		}
	}
	sources, _ := asMap(doc["sources"])
	for _, raw := range sources {
		item, _ := asMap(raw)
		capability, _ := item["capability"].(string)
		for name, sensitivity := range c.serviceResponseFields(capability) {
			allowed[name] = sensitivity
		}
		addParams(item)
	}
	actions, _ := asMap(doc["actions"])
	for _, raw := range actions {
		item, _ := asMap(raw)
		for _, rawCall := range asList(item["calls"]) {
			call, _ := asMap(rawCall)
			capability, _ := call["capability"].(string)
			for name, sensitivity := range c.serviceResponseFields(capability) {
				allowed[name] = sensitivity
			}
			addParams(call)
		}
	}
	return allowed, queries
}

// checkPageFieldRefs 校验页面字段/筛选项来自 data/actions 的返回字段或取值来源。
func (c *Checker) checkPageFieldRefs(rel string, doc map[string]any) {
	allowed, queries := c.pageFieldSources(doc)
	if len(allowed) == 0 {
		return
	}
	ui, _ := asMap(doc["ui"])
	for i, raw := range asList(ui["fields"]) {
		field, _ := asMap(raw)
		name, _ := field["id"].(string)
		if name == "" {
			continue
		}
		required, _ := field["required"].(bool)
		optional, _ := field["optional"].(bool)
		if required && optional {
			c.rulef("page-field-refs", "%s: ui.fields[%d] %s cannot be both required and optional", rel, i, name)
		}
		sensitivity, ok := allowed[name]
		if !ok {
			c.rulef("page-field-refs", "%s: ui.fields[%d] %s is not provided by any source/action", rel, i, name)
			continue
		}
		if sensitivity == "secret" {
			secret, _ := field["secret"].(bool)
			if !secret {
				c.rulef("page-field-sensitivity", "%s: ui.fields[%d] %s is secret; only an input field with secret: true is allowed", rel, i, name)
			}
		}
	}
	for i, raw := range asList(ui["filters"]) {
		filter, _ := asMap(raw)
		name, _ := filter["id"].(string)
		if name == "" {
			continue
		}
		if !queries[name] {
			c.rulef("page-field-refs", "%s: ui.filters[%d] %s is not a query parameter in sources/actions", rel, i, name)
		}
	}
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
		for _, rawRule := range asList(action["rules"]) {
			ruleID, _ := rawRule.(string)
			if ruleID != "" && !c.ruleIDSet[ruleID] {
				c.rulef("page-action-lifecycle", "%s: actions.%s rules %s does not exist", rel, name, ruleID)
			}
		}
		for _, rawErr := range asList(action["on_error"]) {
			item, _ := asMap(rawErr)
			code, _ := item["error"].(string)
			if code != "" && !c.errorCodeDeclared(code) {
				c.rulef("page-action-lifecycle", "%s: actions.%s on_error references unknown error %s", rel, name, code)
			}
		}
	}
}

// checkPageLayout 校验排版变体：default、槽位白名单、必填槽位/组件与顶层 widget 穷尽放置。
func (c *Checker) checkPageLayout(rel string, doc map[string]any, pi *pageInfo) {
	layout, ok := c.pageDoc.Layouts[pi.Layout]
	if !ok {
		c.rulef("page-layout", "%s: layout %q is not registered in _meta/_pages.yaml", rel, pi.Layout)
		return
	}
	slots := map[string]pagedef.SlotRule{}
	for _, slot := range layout.Slots {
		slots[slot.Name] = slot
	}
	top := setOf(pi.TopLevel)
	forbidden := setOf(layout.ForbiddenWidgets)
	if layout.MaxWidgets > 0 && len(pi.TopLevel) > layout.MaxWidgets {
		c.rulef("page-layout", "%s: layout %s allows at most %d top-level widgets, got %d", rel, pi.Layout, layout.MaxWidgets, len(pi.TopLevel))
	}
	for _, widgetID := range pi.TopLevel {
		widget := pi.Widgets[widgetID]
		if forbidden[widget.Widget] {
			c.rulef("page-layout", "%s: widget %s (%s) is forbidden on layout %s", rel, widgetID, widget.Widget, pi.Layout)
		}
	}
	placed := map[string]int{}
	regions := asMapValue(doc["regions"])
	for region, rawList := range regions {
		rule, slotOK := slots[region]
		if !slotOK {
			c.rulef("page-layout", "%s: region %s is not a slot of layout %s", rel, region, pi.Layout)
		}
		items := asList(rawList)
		if slotOK && rule.Max > 0 && len(items) > rule.Max {
			c.rulef("page-layout", "%s.regions.%s: at most %d widgets allowed, got %d", rel, region, rule.Max, len(items))
		}
		for _, rawItem := range items {
			item, _ := asMap(rawItem)
			widgetID := stringValue(item["widget"])
			if widgetID == "" {
				c.rulef("page-layout", "%s.regions.%s: widget is required", rel, region)
				continue
			}
			if !top[widgetID] {
				c.rulef("page-layout", "%s.regions.%s: widget %s is not a top-level widget", rel, region, widgetID)
				continue
			}
			if slotOK {
				widget := pi.Widgets[widgetID]
				if !containsString(rule.Accepts, widget.Widget) {
					c.rulef("page-layout", "%s.regions.%s: widget %s (%s) is not accepted by slot %s of layout %s", rel, region, widgetID, widget.Widget, region, pi.Layout)
				}
			}
			placed[widgetID]++
		}
	}
	for widgetID := range top {
		if placed[widgetID] != 1 {
			c.rulef("page-layout", "%s: top-level widget %s must be placed exactly once, got %d", rel, widgetID, placed[widgetID])
		}
	}
	for _, slot := range layout.Slots {
		if slot.Required && len(asList(regions[slot.Name])) == 0 {
			c.rulef("page-layout", "%s: layout %s requires a non-empty %s slot", rel, pi.Layout, slot.Name)
		}
	}
	typePlaced := map[string]int{}
	for widgetID, count := range placed {
		typePlaced[pi.Widgets[widgetID].Widget] += count
	}
	for _, widget := range layout.RequiredWidgets {
		if typePlaced[widget] == 0 {
			c.rulef("page-layout", "%s: layout %s requires widget %s", rel, pi.Layout, widget)
		}
	}
}

// checkPageActionEffects 校验动作 effect 的引用、必需字段与页面联动。
func (c *Checker) checkPageActionEffects(rel string, doc map[string]any, pi *pageInfo, routeIDs map[string]bool, opened map[string]bool) {
	sourceKeys := map[string]bool{}
	for key := range pi.Sources {
		sourceKeys[key] = true
	}
	for name, action := range pi.Actions {
		if len(action.Calls) > 0 && action.Kind == "" {
			c.rulef("page-action-flow", "%s: actions.%s calls an API but does not declare kind", rel, name)
		}
		if len(action.Calls) == 0 && action.Kind != "" {
			c.rulef("page-action-flow", "%s: actions.%s declares kind but has no calls", rel, name)
		}
		for i, effect := range action.Effects {
			where := fmt.Sprintf("%s.actions.%s.effects[%d]", rel, name, i)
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
				} else if presentation, ok := c.pageDoc.Presentations[target.Presentation]; !ok || !presentation.ForbidsRoute() {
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
				presentation, ok := c.pageDoc.Presentations[pi.Presentation]
				if !ok || !presentation.ForbidsRoute() {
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
			case "toast":
			}
		}
	}
}

func (c *Checker) checkPageViewStates(rel string, doc map[string]any, pi *pageInfo) {
	states := asMapValue(asMapValue(doc["ui"])["view_states"])
	for _, key := range []string{"loading", "error", "forbidden"} {
		if _, ok := states[key]; !ok {
			c.rulef("page-structure", "%s: ui.view_states missing %s", rel, key)
		}
	}
	if _, ok := states["empty"]; !ok {
		if _, ok := states["idle"]; !ok {
			c.rulef("page-structure", "%s: ui.view_states requires empty or idle", rel)
		}
	}
	for key, raw := range states {
		state, _ := asMap(raw)
		action, _ := state["action"].(string)
		if action == "" {
			continue
		}
		if _, ok := pi.Actions[action]; !ok {
			c.rulef("page-refs", "%s: ui.view_states.%s.action %s is not a page action", rel, key, action)
		}
	}
}

// checkPageLimits 校验页面数值边界的顺序关系。
func (c *Checker) checkPageLimits(rel string, doc map[string]any) {
	ui, _ := asMap(doc["ui"])
	if p, ok := asMap(ui["pagination"]); ok {
		if def, ok := toInt(p["limit_default"]); ok {
			if max, ok := toInt(p["limit_max"]); ok && def > max {
				c.rulef("page-limits", "%s: ui.pagination.limit_default %d must be <= limit_max %d", rel, def, max)
			}
		}
	}
	for i, raw := range asList(ui["fields"]) {
		f, _ := asMap(raw)
		if min, ok := toInt(f["minLength"]); ok {
			if max, ok := toInt(f["maxLength"]); ok && min > max {
				c.rulef("page-limits", "%s: ui.fields[%d].minLength %d must be <= maxLength %d", rel, i, min, max)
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

// loadPageTypeFamilies 读取 _types.custom 的 type 所属族。
func (c *Checker) loadPageTypeFamilies() map[string]string {
	out := map[string]string{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/data/types/custom.yaml"))
	if err != nil {
		return out
	}
	custom, _ := asMap(doc["custom"])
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
	parts := strings.Split(typ, ".")
	if len(parts) < 5 || parts[0] != "cap" || parts[1] != "services" || parts[3] != "schemas" {
		return out
	}
	schema, _ := asMap(schemas[parts[4]])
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
	parts := strings.Split(ref, ".")
	if len(parts) < 3 || parts[0] != "cap" || parts[1] != "lifecycles" {
		return ""
	}
	return strings.Join(parts[:3], ".")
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
				if s, ok := child.(string); ok && s != "" {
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
	parts := strings.Split(ref, ".")
	lifecycleID := strings.Join(parts[:3], ".")
	if !lifecycleIDs[lifecycleID] {
		c.rulef("page-refs", "%s: unknown lifecycle %s", rel, lifecycleID)
		return
	}
	switch {
	case len(parts) == 3:
	case len(parts) == 4 && parts[3] == "states":
	case len(parts) == 5 && parts[3] == "states" && parts[4] == "values":
	default:
		c.rulef("page-refs", "%s: invalid lifecycle states reference %s", rel, ref)
	}
}

func (c *Checker) checkLifecycleActionRef(rel, ref string, lifecycleActions map[string]bool) {
	if !lifecycleActions[ref] {
		c.rulef("page-refs", "%s: unknown lifecycle action %s", rel, ref)
	}
}

// analyticsEventNames 返回 platform.analytics.events 声明的全部事件名。
func (c *Checker) analyticsEventNames() map[string]bool {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/analytics/events.yaml"))
	if err != nil {
		return nil
	}
	out := map[string]bool{}
	for _, raw := range asList(doc["events"]) {
		item, _ := asMap(raw)
		if name, _ := item["id"].(string); name != "" {
			out[name] = true
		}
	}
	return out
}

// checkPageAnalytics 校验页面埋点引用已声明的事件名。
func (c *Checker) checkPageAnalytics(rel string, doc map[string]any, eventNames map[string]bool) {
	analytics, _ := asMap(doc["analytics"])
	if analytics == nil || eventNames == nil {
		return
	}
	if name, _ := analytics["page_view"].(string); name != "" && !eventNames[name] {
		c.rulef("page-refs", "%s: unknown analytics event %s", rel, name)
	}
	actions, _ := asMap(analytics["actions"])
	pageActions, _ := asMap(doc["actions"])
	for key, raw := range actions {
		name, _ := raw.(string)
		if name != "" && !eventNames[name] {
			c.rulef("page-refs", "%s: analytics.actions.%s references unknown event %s", rel, key, name)
		}
		if _, ok := pageActions[key]; !ok {
			c.rulef("page-refs", "%s: analytics.actions.%s is not a page action", rel, key)
		}
	}
}

// checkPageRouteBindings 校验 page.route 与 route.page 互指。
func (c *Checker) checkPageRouteBindings() {
	routePages := map[string]string{}
	routesDoc, err := loadYAML(filepath.Join(c.root, "contracts/features/routes.yaml"))
	if err == nil {
		for _, raw := range asList(routesDoc["routes"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			page, _ := item["page"].(string)
			if id != "" && page != "" {
				routePages[contractid.RouteID(id)] = page
			}
		}
	}
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		return
	}
	pages := map[string]string{}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		id, _ := doc["id"].(string)
		route, _ := doc["route"].(string)
		if id == "" {
			continue
		}
		pages[id] = route
		if route == "" {
			continue
		}
		if target, ok := routePages[route]; ok && target != id {
			c.rulef("page-refs", "%s: route %s points to page %s, not %s", rel, route, target, id)
		}
	}
	for route, page := range routePages {
		if target, ok := pages[page]; ok && target != route {
			c.rulef("route-structure", "contracts/features/routes.yaml: route %s points to page %s whose route is %q", route, page, target)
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
