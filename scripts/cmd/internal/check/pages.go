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
	Effect string
	Route  string
	Widget string
	Data   []string
}

// pageActionInfo 是页面动作的调用、规则与效果摘要。
type pageActionInfo struct {
	Calls   []pageCallInfo
	Params  map[string]any
	OnError []string
	Flow    string
	Rules   []string
	Guards  []string
	Effects []pageEffectInfo
}

// pageDataInfo 是页面查询数据源。
type pageDataInfo struct {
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

// pageWidgetInfo 是 ui.widgets 的一个实例；props 解包成常用字段，原 map 供通用校验。
type pageWidgetInfo struct {
	ID          string
	Widget      string
	Variant     string
	Variants    map[string]string
	VariantsRaw map[string]any
	Props       map[string]any
	Fields      []string
	Field       string
	Data        string
	X           string
	Series      []string
	Source      string
	RowActions  []string
	AuxActions  []string
	Tabs        []pageTabInfo
	Steps       []pageTabInfo
	Items       []pageTabInfo
	Current     string
	Commands    []pageCommandInfo
	Min         string
	Max         string
	Events      map[string]string
	States      []string
}

// pageInfo 是 feature.pages 的解析索引。
type pageInfo struct {
	ID          string
	Route       string
	Data        map[string]pageDataInfo
	Actions     map[string]pageActionInfo
	Widgets     map[string]pageWidgetInfo
	WidgetOrder []string
	RootID      string
	TopLevel    []string
	Fields      map[string]bool
	FieldWidget map[string]string
	Filters     map[string]bool
	ViewStates  map[string]bool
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

// checkRequiredPageTypes 强制 _pages.yaml 的固定页面类型集合。
func (c *Checker) checkRequiredPageTypes() {
	for _, name := range pagedef.RequiredPageTypes {
		if _, ok := c.pageTypes[name]; !ok {
			c.rulef("page-variant", "contracts/_meta/_pages.yaml: missing required page type %s", name)
		}
	}
	names := make([]string, 0, len(c.pageTypes))
	for name := range c.pageTypes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !pagedef.IsRequiredPageType(name) {
			c.rulef("page-variant", "contracts/_meta/_pages.yaml: unexpected page type %s; fixed set is %v", name, pagedef.RequiredPageTypes)
		}
	}
}

// checkPageTypeWidgets 在 widget 注册表加载后校验页面类型里的 widget 引用：
// accepts / required_widgets / forbidden_widgets 必须是已注册且可页面放置的 widget。
func (c *Checker) checkPageTypeWidgets() {
	names := make([]string, 0, len(c.pageTypes))
	for name := range c.pageTypes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		pageType := c.pageTypes[name]
		for _, slot := range pageType.Slots {
			for _, widget := range slot.Accepts {
				if !c.pageWidgetRegistered(widget) {
					c.rulef("page-variant", "contracts/_meta/_pages.yaml: page type %s slot %s accepts unknown or non-page widget %s", name, slot.Name, widget)
				}
			}
		}
		for _, widget := range pageType.RequiredWidgets {
			if !c.pageWidgetRegistered(widget) {
				c.rulef("page-variant", "contracts/_meta/_pages.yaml: page type %s required widget %s is unknown or not page-placeable", name, widget)
			}
		}
		for _, widget := range pageType.ForbiddenWidgets {
			if !c.pageWidgetRegistered(widget) {
				c.rulef("page-variant", "contracts/_meta/_pages.yaml: page type %s forbidden widget %s is unknown or not page-placeable", name, widget)
			}
		}
	}
}

func (c *Checker) pageWidgetRegistered(name string) bool {
	if name == "page" {
		return false
	}
	spec, ok := c.widgetRegistry[name]
	return ok && spec.Page
}

// widgetSpec 是 _widgets.yaml 的一个 widget 条目；结构与视觉同条目。
type widgetSpec struct {
	Description  string
	Page         bool
	FieldControl bool
	FieldRender  bool
	Variants     []widgetVariantSpec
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
	c.loadPageTypes()
	if c.pageTypesErr {
		return
	}
	c.checkRequiredPageTypes()
	c.checkPageTypeWidgets()
	c.loadPageIndex()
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
		c.checkPageWidgets(rel, doc, pi)
		c.checkPageRendererCoverage(rel, doc, pi)
		c.checkPageVariant(rel, pi)
		c.checkPageCommands(rel, pi)
		c.checkPageTabs(rel, pi)
		c.checkPageSteps(rel, pi)
		c.checkPageMenu(rel, pi)
		c.checkPageActionEffects(rel, doc, pi, routeIDs)
		c.checkPageLayout(rel, doc, pi)
		c.checkPageProtocol(rel, pi)
		c.checkPageNode(rel, doc, lifecycleID, lifecycleIDs, lifecycleActions, lifecycleStates, serviceIDs, routeIDs)
	}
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
			spec := widgetSpec{Description: desc}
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
func (c *Checker) loadPageTypes() {
	if c.pageTypesLoaded {
		return
	}
	c.pageTypesLoaded = true
	c.pageTypes = map[string]pagedef.PageType{}
	doc, issues, err := pagedef.Load(c.root)
	if err != nil {
		c.pageTypesErr = true
		c.rulef("page-variant", "contracts/_meta/_pages.yaml: %v", err)
		return
	}
	for _, issue := range issues {
		c.rulef("page-variant", "%s", issue.Message)
	}
	if len(issues) > 0 {
		c.pageTypesErr = true
	}
	if doc == nil {
		c.pageTypesErr = true
		return
	}
	c.pageTypes = doc.Types
	if len(c.pageTypes) == 0 {
		c.pageTypesErr = true
	}
}

// checkPageRendererCoverage 只约束有本地 Vue 入口的生成页：页面 widget 必须有 gen_pages renderer。
func (c *Checker) checkPageRendererCoverage(rel string, doc map[string]any, pi *pageInfo) {
	pageName, _ := doc["page"].(string)
	if pageName == "" {
		return
	}
	local := filepath.Join(c.root, "apps/web/admin/src/pages", pagePascal(pageName)+".vue")
	if _, err := os.Stat(local); err != nil {
		return
	}
	for _, id := range pi.WidgetOrder {
		widget := pi.Widgets[id]
		if !pages.IsRenderable(widget.Widget) && !pages.IsLayoutManaged(widget.Widget) {
			c.rulef("page-renderer", "%s: widget %s (%s) has no gen_pages renderer", rel, id, widget.Widget)
		}
	}
}

func pagePascal(value string) string {
	parts := strings.Split(value, "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, "")
}

// checkPageVariant 校验 page 根节点的 variant 是 _pages.yaml 中注册的页面类型；页面类型只作标签，不限制组合。
func (c *Checker) checkPageVariant(rel string, pi *pageInfo) {
	root, ok := pi.Widgets[pi.RootID]
	if !ok {
		return
	}
	name := root.Variant
	if name == "" {
		c.rulef("page-variant", "%s: page root variant is required", rel)
		return
	}
	if _, ok := c.pageTypes[name]; !ok {
		c.rulef("page-variant", "%s: page variant %q is not registered in _meta/_pages.yaml", rel, name)
		return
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
		ID:          id,
		Data:        map[string]pageDataInfo{},
		Actions:     map[string]pageActionInfo{},
		Widgets:     map[string]pageWidgetInfo{},
		Fields:      map[string]bool{},
		FieldWidget: map[string]string{},
		Filters:     map[string]bool{},
		ViewStates:  map[string]bool{},
	}
	pi.Route, _ = doc["route"].(string)
	for key, raw := range asMapValue(doc["data"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		capability, _ := item["capability"].(string)
		operation, _ := item["operation"].(string)
		pi.Data[key] = pageDataInfo{Capability: capability, Operation: operation, Params: asMapValue(item["params"])}
	}
	for name, raw := range asMapValue(doc["actions"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		info := pageActionInfo{Params: asMapValue(item["params"])}
		info.Flow, _ = item["flow"].(string)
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
				Effect: stringValue(effect["effect"]),
				Route:  stringValue(effect["route"]),
				Widget: stringValue(effect["widget"]),
				Data:   stringList(effect["data"]),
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
			Field:       stringValue(props["field"]),
			Data:        stringValue(props["data"]),
			X:           stringValue(props["x"]),
			Series:      stringList(props["series"]),
			Source:      stringValue(props["source"]),
			Fields:      stringList(props["fields"]),
			RowActions:  stringList(props["row_actions"]),
			AuxActions:  stringList(props["aux_actions"]),
			Min:         stringValue(props["min"]),
			Max:         stringValue(props["max"]),
			Events:      map[string]string{},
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
		for event, rawAction := range asMapValue(item["events"]) {
			if action, _ := rawAction.(string); action != "" {
				w.Events[event] = action
			}
		}
		pi.Widgets[w.ID] = w
		pi.WidgetOrder = append(pi.WidgetOrder, w.ID)
	}
	pi.Elements = pi.Widgets
	for _, raw := range asList(ui["fields"]) {
		item, _ := asMap(raw)
		if name := stringValue(item["name"]); name != "" {
			pi.Fields[name] = true
			pi.FieldWidget[name] = stringValue(item["widget"])
		}
	}
	for _, raw := range asList(ui["filters"]) {
		item, _ := asMap(raw)
		if name := stringValue(item["name"]); name != "" {
			pi.Filters[name] = true
		}
	}
	for key := range asMapValue(ui["view_states"]) {
		pi.ViewStates[key] = true
	}
	for _, id := range pi.WidgetOrder {
		if pi.Widgets[id].Widget == "page" {
			pi.RootID = id
			break
		}
	}
	for _, id := range pi.WidgetOrder {
		if id != pi.RootID {
			pi.TopLevel = append(pi.TopLevel, id)
		}
	}
	return pi
}

// checkPageWidgets 校验 widget 注册、顶层放置、字段/数据/状态/动作绑定。
func (c *Checker) checkPageWidgets(rel string, doc map[string]any, pi *pageInfo) {
	if len(pi.WidgetOrder) == 0 {
		c.rulef("page-structure", "%s: ui.widgets must not be empty", rel)
		return
	}
	pages := []string{}
	for _, id := range pi.WidgetOrder {
		if pi.Widgets[id].Widget == "page" {
			pages = append(pages, id)
		}
	}
	if len(pages) != 1 {
		c.rulef("page-structure", "%s: ui.widgets must have exactly one page root, got %d", rel, len(pages))
		return
	}
	// widget 只有 page 根与顶层实例；不存在 parent/slot 嵌套。
	if len(pi.TopLevel) == 0 {
		c.rulef("page-structure", "%s: page root must have at least one content child", rel)
	}

	actionBind := map[string]int{}
	formFieldsByAction := map[string]map[string]bool{}
	rowContextActions := map[string]bool{}
	fieldPlaced := map[string]bool{}
	dataUsed := map[string]bool{}
	filterCount := 0
	paginationCount := 0
	tableData := map[string]bool{}
	stateBound := map[string]bool{}

	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		where := fmt.Sprintf("%s.ui.widgets.%s", rel, id)
		if w.Widget == "page" {
			if len(w.Variants) > 0 {
				c.rulef("page-widget-shape", "%s: page root must not declare variants; use variant for the page type", where)
			}
		} else if spec, ok := c.widgetRegistry[w.Widget]; ok {
			c.checkWidgetVariantSelection(where, w, spec)
		}
		for event, action := range w.Events {
			if _, ok := pi.Actions[action]; !ok {
				c.rulef("page-widget-binding", "%s: event %s binds unknown action %s", where, event, action)
				continue
			}
			actionBind[action]++
			if event == "submit" && w.Widget == "form" {
				formFieldsByAction[action] = setOf(w.Fields)
			}
		}
		for _, state := range w.States {
			if !pi.ViewStates[state] {
				c.rulef("page-widget-binding", "%s: state %s is not declared in ui.view_states", where, state)
				continue
			}
			stateBound[state] = true
		}
		for _, action := range w.RowActions {
			if _, ok := pi.Actions[action]; !ok {
				c.rulef("page-widget-binding", "%s: row_actions references unknown action %s", where, action)
				continue
			}
			actionBind[action]++
			rowContextActions[action] = true
		}
		for _, action := range w.AuxActions {
			if _, ok := pi.Actions[action]; !ok {
				c.rulef("page-widget-binding", "%s: aux_actions references unknown action %s", where, action)
				continue
			}
			actionBind[action]++
			if w.Widget == "form" {
				formFieldsByAction[action] = setOf(w.Fields)
			}
		}

		switch w.Widget {
		case "form":
			if w.Source != "" && w.Source != "page" && w.Source != "row" {
				c.rulef("page-widget-shape", "%s: form source must be page or row", where)
			}
			if w.Source == "row" {
				if w.Data == "" {
					c.rulef("page-widget-shape", "%s: row form requires data", where)
				}
				rowContextActionsForForm(pi, w, rowContextActions)
			} else if w.Data != "" {
				c.rulef("page-widget-shape", "%s: only a row form may declare data", where)
			}
			if _, ok := w.Events["submit"]; !ok {
				c.rulef("page-widget-shape", "%s: form requires submit event", where)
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
			if w.Data == "" {
				c.rulef("page-widget-shape", "%s: table requires data", where)
			}
			c.checkDataColumns(where, pi, w.Data, w.Fields, fieldPlaced)
			dataUsed[w.Data] = true
			tableData[w.Data] = true
			for _, action := range w.RowActions {
				if !actionHasSource(pi.Actions[action], "row") {
					c.rulef("page-widget-shape", "%s: table action %s must read at least one row.* parameter", where, action)
				}
			}
		case "detail":
			if w.Data == "" {
				c.rulef("page-widget-shape", "%s: detail requires data", where)
			}
			c.checkDataColumns(where, pi, w.Data, w.Fields, fieldPlaced)
			dataUsed[w.Data] = true
		case "timeline":
			if w.Data == "" {
				c.rulef("page-widget-shape", "%s: timeline requires data", where)
			}
			c.checkDataColumns(where, pi, w.Data, w.Fields, fieldPlaced)
			dataUsed[w.Data] = true
		case "chart":
			if w.Data == "" || w.X == "" {
				c.rulef("page-widget-shape", "%s: chart requires data and x", where)
			}
			if len(w.Series) == 0 {
				c.rulef("page-widget-shape", "%s: chart requires at least one series", where)
			}
			for _, series := range w.Series {
				if series == w.X {
					c.rulef("page-widget-shape", "%s: chart x %s must not also be a series", where, w.X)
				}
			}
			columns := append([]string{}, w.Series...)
			if w.X != "" {
				columns = append([]string{w.X}, columns...)
			}
			c.checkDataColumns(where, pi, w.Data, columns, fieldPlaced)
			dataUsed[w.Data] = true
		case "pagination":
			paginationCount++
			if w.Data == "" {
				c.rulef("page-widget-shape", "%s: pagination requires data", where)
			}
			if _, ok := pi.Data[w.Data]; !ok {
				c.rulef("page-widget-shape", "%s: unknown data key %s", where, w.Data)
			}
			dataUsed[w.Data] = true
		case "field":
			if w.Field == "" || !pi.Fields[w.Field] {
				c.rulef("page-widget-shape", "%s: field widget requires a declared field", where)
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
		case "button":
			if len(w.Events) == 0 {
				c.rulef("page-widget-shape", "%s: button requires an event binding", where)
			}
		}
	}

	for _, id := range pi.WidgetOrder {
		w := pi.Widgets[id]
		if w.Widget == "form" && w.Source == "row" && w.Data != "" && !tableData[w.Data] {
			c.rulef("page-layout", "%s.ui.widgets.%s: row form data %s has no table widget", rel, id, w.Data)
		}
	}
	for name := range pi.Actions {
		if actionBind[name] != 1 {
			c.rulef("page-widget-binding", "%s: action %s must be bound by exactly one widget event/row_action, got %d", rel, name, actionBind[name])
		}
	}
	for name := range pi.Fields {
		if !fieldPlaced[name] {
			c.rulef("page-widget-shape", "%s: field %s is not placed in any widget", rel, name)
		}
	}
	for key := range pi.Data {
		if !dataUsed[key] {
			c.rulef("page-widget-shape", "%s: data key %s is not consumed by any table/detail/pagination/chart widget", rel, key)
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
		if stringValue(state["when"]) == "false" {
			continue
		}
		if !stateBound[key] {
			c.rulef("page-widget-binding", "%s: view_state %s is not bound by any widget states", rel, key)
		}
	}
	// 动作参数决定触发上下文：form.* 必须由绑定 form 声明，row.* 只能来自 table 或 row form。
	for name, action := range pi.Actions {
		for param := range sourceLeafSet(action, "form") {
			if !formFieldsByAction[name][param] {
				c.rulef("page-widget-binding", "%s: action %s reads form.%s but no bound form field declares it", rel, name, param)
			}
		}
		rowParams := sourceLeafSet(action, "row")
		if len(rowParams) > 0 && !rowContextActions[name] {
			c.rulef("page-widget-binding", "%s: action %s reads row.* but is not a table row_action or row form", rel, name)
		}
		if len(rowParams) == 0 && rowContextActions[name] {
			c.rulef("page-widget-binding", "%s: action %s has no row.* parameter but is bound to row context", rel, name)
		}
	}
}

func rowContextActionsForForm(pi *pageInfo, w pageWidgetInfo, out map[string]bool) {
	for _, action := range w.Events {
		out[action] = true
	}
}

// pageFieldSources 汇总页面字段允许来源：service 返回字段、params 的 from 取值。
// queries 单独返回，供 filters 只接受 query 参数。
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
	data, _ := asMap(doc["data"])
	for _, raw := range data {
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
		name, _ := field["name"].(string)
		if name == "" {
			continue
		}
		sensitivity, ok := allowed[name]
		if !ok {
			c.rulef("page-field-refs", "%s: ui.fields[%d] %s is not provided by any data/action source", rel, i, name)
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
		name, _ := filter["name"].(string)
		if name == "" {
			continue
		}
		if !queries[name] {
			c.rulef("page-field-refs", "%s: ui.filters[%d] %s is not a query parameter in data/actions", rel, i, name)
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
	layouts := asList(doc["layout"])
	if len(layouts) == 0 {
		c.rulef("page-structure", "%s: layout must not be empty", rel)
		return
	}
	root, ok := pi.Widgets[pi.RootID]
	if !ok {
		return
	}
	pageType, ok := c.pageTypes[root.Variant]
	if !ok {
		return
	}
	slots := map[string]pagedef.SlotRule{}
	for _, slot := range pageType.Slots {
		slots[slot.Name] = slot
	}
	forbidden := setOf(pageType.ForbiddenWidgets)
	if pageType.MaxWidgets > 0 && len(pi.TopLevel) > pageType.MaxWidgets {
		c.rulef("page-layout", "%s: page type %s allows at most %d top-level widgets, got %d", rel, root.Variant, pageType.MaxWidgets, len(pi.TopLevel))
	}
	for _, widgetID := range pi.TopLevel {
		widget := pi.Widgets[widgetID]
		if forbidden[widget.Widget] {
			c.rulef("page-layout", "%s: widget %s (%s) is forbidden on page type %s", rel, widgetID, widget.Widget, root.Variant)
		}
	}
	top := setOf(pi.TopLevel)
	seenVariant := map[string]bool{}
	seenTrigger := map[string]bool{}
	defaultCount := 0
	var defaultRegions map[string]any
	var defaultPlaced map[string]int
	for _, raw := range layouts {
		variant, _ := asMap(raw)
		id := stringValue(variant["id"])
		where := fmt.Sprintf("%s.layout.%s", rel, id)
		if id == "" {
			c.rulef("page-layout", "%s: layout id must not be empty", rel)
			continue
		}
		if seenVariant[id] {
			c.rulef("page-layout", "%s: duplicate layout variant %s", rel, id)
		}
		seenVariant[id] = true
		on, hasOn := asMap(variant["on"])
		if id == "default" {
			defaultCount++
			if hasOn {
				c.rulef("page-layout", "%s: default layout must not declare on", where)
			}
		} else if !hasOn {
			c.rulef("page-layout", "%s: non-default layout requires on", where)
		}
		if hasOn {
			state := stringValue(on["state"])
			action := stringValue(on["action"])
			if (state == "") == (action == "") {
				c.rulef("page-layout", "%s: on requires exactly one of state/action", where)
			}
			key := "state:" + state + "action:" + action
			if seenTrigger[key] {
				c.rulef("page-layout", "%s: duplicate layout trigger %s", where, strings.TrimSpace(state+" "+action))
			}
			seenTrigger[key] = true
			if state != "" && !pi.ViewStates[state] {
				c.rulef("page-layout", "%s: on.state %s is not a view_state", where, state)
			}
			if action != "" {
				if _, ok := pi.Actions[action]; !ok {
					c.rulef("page-layout", "%s: on.action %s is not a page action", where, action)
				}
			}
		}
		placed := map[string]int{}
		regions := asMapValue(variant["regions"])
		for region, rawList := range regions {
			rule, slotOK := slots[region]
			if !slotOK {
				c.rulef("page-layout", "%s: region %s is not a slot of page type %s", where, region, root.Variant)
			}
			items := asList(rawList)
			if slotOK && rule.Max > 0 && len(items) > rule.Max {
				c.rulef("page-layout", "%s.regions.%s: at most %d widgets allowed, got %d", where, region, rule.Max, len(items))
			}
			for _, rawItem := range items {
				item, _ := asMap(rawItem)
				widgetID := stringValue(item["widget"])
				if widgetID == "" {
					c.rulef("page-layout", "%s.regions.%s: widget is required", where, region)
					continue
				}
				if !top[widgetID] {
					c.rulef("page-layout", "%s.regions.%s: widget %s is not a top-level widget", where, region, widgetID)
					continue
				}
				if slotOK {
					widget := pi.Widgets[widgetID]
					if !containsString(rule.Accepts, widget.Widget) {
						c.rulef("page-layout", "%s.regions.%s: widget %s (%s) is not accepted by slot %s of page type %s", where, region, widgetID, widget.Widget, region, root.Variant)
					}
				}
				placed[widgetID]++
			}
		}
		for widgetID := range top {
			if placed[widgetID] != 1 {
				c.rulef("page-layout", "%s: top-level widget %s must be placed exactly once, got %d", where, widgetID, placed[widgetID])
			}
		}
		if id == "default" {
			defaultRegions = regions
			defaultPlaced = placed
		}
	}
	if defaultCount != 1 {
		c.rulef("page-layout", "%s: layout requires exactly one default variant, got %d", rel, defaultCount)
	}
	if defaultRegions == nil || defaultPlaced == nil {
		return
	}
	for _, slot := range pageType.Slots {
		if slot.Required && len(asList(defaultRegions[slot.Name])) == 0 {
			c.rulef("page-layout", "%s: page type %s requires a non-empty %s slot in the default layout", rel, root.Variant, slot.Name)
		}
	}
	defaultTypePlaced := map[string]int{}
	for widgetID, count := range defaultPlaced {
		defaultTypePlaced[pi.Widgets[widgetID].Widget] += count
	}
	for _, widget := range pageType.RequiredWidgets {
		if defaultTypePlaced[widget] == 0 {
			c.rulef("page-layout", "%s: page type %s requires widget %s in the default layout", rel, root.Variant, widget)
		}
	}
}

// checkPageActionEffects 校验动作 effect 的引用与必需字段。
func (c *Checker) checkPageActionEffects(rel string, doc map[string]any, pi *pageInfo, routeIDs map[string]bool) {
	dataKeys := map[string]bool{}
	for key := range pi.Data {
		dataKeys[key] = true
	}
	for name, action := range pi.Actions {
		if len(action.Calls) > 0 && action.Flow == "" {
			c.rulef("page-action-flow", "%s: actions.%s calls an API but does not declare flow", rel, name)
		}
		if len(action.Calls) == 0 && action.Flow != "" {
			c.rulef("page-action-flow", "%s: actions.%s declares flow but has no calls", rel, name)
		}
		for i, effect := range action.Effects {
			where := fmt.Sprintf("%s.actions.%s.effects[%d]", rel, name, i)
			switch effect.Effect {
			case "navigate", "close_and_redirect":
				if effect.Route == "" {
					c.rulef("page-action-effects", "%s: effect %s requires route", where, effect.Effect)
				} else if routeIDs != nil && !routeIDs[effect.Route] {
					c.rulef("page-action-effects", "%s: unknown route %s", where, effect.Route)
				}
			case "open_dialog", "close_dialog", "show", "hide":
				if effect.Widget == "" {
					c.rulef("page-action-effects", "%s: effect %s requires widget", where, effect.Effect)
				} else if _, ok := pi.Widgets[effect.Widget]; !ok {
					c.rulef("page-action-effects", "%s: unknown widget %s", where, effect.Widget)
				}
			case "refresh":
				if len(effect.Data) == 0 {
					c.rulef("page-action-effects", "%s: effect refresh requires data", where)
				}
				for _, key := range effect.Data {
					if !dataKeys[key] {
						c.rulef("page-action-effects", "%s: unknown data key %s", where, key)
					}
				}
			case "toast":
			}
		}
	}
}

// checkPageViewStates 强制页面四态：loading/error/forbidden，以及 empty 或 idle。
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

func (c *Checker) checkDataColumns(where string, pi *pageInfo, dataKey string, columns []string, placed map[string]bool) {
	data, ok := pi.Data[dataKey]
	if !ok {
		c.rulef("page-widget-shape", "%s: unknown data key %s", where, dataKey)
		return
	}
	allowed := c.serviceResponseFields(data.Capability)
	for _, column := range columns {
		if !pi.Fields[column] {
			c.rulef("page-widget-shape", "%s: unknown field %s", where, column)
		}
		if len(allowed) > 0 {
			if _, ok := allowed[column]; !ok {
				c.rulef("page-widget-shape", "%s: column %s is not returned by %s", where, column, data.Capability)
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
	dataOps := map[string]string{}
	actionOps := map[string]string{}
	actionCodes := map[string]map[string]bool{}
	for key, data := range pi.Data {
		if data.Operation == "" {
			c.rulef("page-protocol", "%s: data.%s requires operation", rel, key)
			continue
		}
		c.checkPageOperation(rel, "data."+key, data.Operation, data.Capability, pi.ID)
		dataOps[data.Operation] = key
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
			if dataOps[opID] == "" {
				c.rulef("page-protocol", "%s: GET operation %s must be bound by a data.operation", rel, opID)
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
			if name, _ := item["name"].(string); name != "" {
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
			if name, _ := item["name"].(string); fileID != "" && name != "" {
				ids[fileID+"."+name] = true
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
			ids[id] = true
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

// loadPageTypeFamilies 读取 data.types.custom_types 的 type 所属族。
func (c *Checker) loadPageTypeFamilies() map[string]string {
	out := map[string]string{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/data/types.yaml"))
	if err != nil {
		return out
	}
	custom, _ := asMap(doc["custom_types"])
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
			name, _ := item["name"].(string)
			if name == "" {
				continue
			}
			fields := map[string]string{}
			for _, rawParam := range asList(item["params"]) {
				pm, _ := asMap(rawParam)
				pname, _ := pm["name"].(string)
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
			out[fileID+"."+name] = fields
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
		name, _ := p["name"].(string)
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
		if name, _ := item["name"].(string); name != "" {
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
				routePages[id] = page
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
