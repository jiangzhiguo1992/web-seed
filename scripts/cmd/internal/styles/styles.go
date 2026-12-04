// Package styles 解析并校验 contracts/_meta/_styles.yaml。
//
// 该文件是前端样式的唯一真相源：primitives/brands -> semantics -> recipe；themes 只做解析上下文。
// 引用边界：primitives 可被 semantics 与契约内部配方引用；外部只能引用 semantics；
// commons/widgets/a11y 是契约内部层，可引用 semantics/primitives/brands；外部只能引用 semantics；themes 不参与路径引用。
// 本包只负责与具体校验器无关的解析、引用解析、主题/换色覆盖与颜色计算；
// checker 负责把问题映射成契约规则 ID 并补齐跨契约覆盖率检查。
package styles

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"gopkg.in/yaml.v3"
)

// 样式区域；引用格式统一为 <section>.<name>。
const (
	SectionWidgets  = "widgets"
	SectionTexts    = "semantics.typography"
	SectionControls = "widgets.input"
	SectionRenders  = "widgets.display"
)

// Sections 返回所有可引用的样式区域。
func Sections() []string {
	return []string{SectionWidgets, SectionTexts, SectionControls, SectionRenders}
}

// RecipeID 拼接样式引用。
func RecipeID(section, name string) string { return section + "." + name }

// SplitRecipeID 把样式引用拆成区域与局部名；未知区域返回 ok=false。
func SplitRecipeID(id string) (section, name string, ok bool) {
	for _, candidate := range Sections() {
		prefix := candidate + "."
		if strings.HasPrefix(id, prefix) && len(id) > len(prefix) {
			return candidate, strings.TrimPrefix(id, prefix), true
		}
	}
	return "", "", false
}

// Doc 是 _styles.yaml 与 _widgets.yaml 一级分组的解析结果。
type Doc struct {
	ID         string         `yaml:"id"`
	Summary    string         `yaml:"summary"`
	Sources    []string       `yaml:"sources"`
	Primitives map[string]any `yaml:"primitives"`
	Semantics  map[string]any `yaml:"semantics"`
	Brands     map[string]any `yaml:"brands"`
	Themes     map[string]any `yaml:"themes"`
	Vocabulary Vocabulary     `yaml:"vocabularies"`
	Widgets    map[string]any `yaml:"-"`
	Typography map[string]any `yaml:"-"`
	A11y       map[string]any `yaml:"a11y"`
	// 以下顺序字段保留 YAML 书写顺序；map 本身不保留顺序。
	WidgetGroupOrder []string            `yaml:"-"`
	WidgetOrder      map[string][]string `yaml:"-"`
	TextOrder        []string            `yaml:"-"`
	ControlOrder     []string            `yaml:"-"`
	RenderOrder      []string            `yaml:"-"`
	Rules            []contractspec.Rule `yaml:"rules"`
}

// WidgetGroups 返回按 group 分组的 widget 配方；$description 等元键被过滤。
func (d *Doc) WidgetGroups() map[string]map[string]any {
	out := map[string]map[string]any{}
	for group, raw := range d.Widgets {
		if strings.HasPrefix(group, "$") {
			continue
		}
		node, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		items := map[string]any{}
		for name, recipe := range node {
			if strings.HasPrefix(name, "$") {
				continue
			}
			items[name] = recipe
		}
		out[group] = items
	}
	return out
}

// WidgetRecipes 返回所有 widget 配方，键为 widget 名。
func (d *Doc) WidgetRecipes() map[string]any {
	out := map[string]any{}
	for _, items := range d.WidgetGroups() {
		for name, recipe := range items {
			out[name] = recipe
		}
	}
	return out
}

// WidgetGroup 返回 widget 所在的一级分组。
func (d *Doc) WidgetGroup(name string) string {
	for group, items := range d.WidgetGroups() {
		if _, ok := items[name]; ok {
			return group
		}
	}
	return ""
}

// RecipePath 返回 widget 在 _widgets.yaml 中的可读路径。
func (d *Doc) RecipePath(name string) string {
	group := d.WidgetGroup(name)
	if group == "" {
		return "_widgets." + name
	}
	return "_widgets." + group + "." + name
}

// Placements 返回 widget 声明的使用面；未知值由 checker 拒绝。
func Placements(node map[string]any) []string {
	raw, ok := node["placements"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if value, ok := item.(string); ok {
			out = append(out, value)
		}
	}
	return out
}

// HasPlacement 判断 widget 是否声明了指定使用面。
func HasPlacement(node map[string]any, placement string) bool {
	for _, value := range Placements(node) {
		if value == placement {
			return true
		}
	}
	return false
}

// PageWidgets 返回可参与页面放置的 widget。
func (d *Doc) PageWidgets() map[string]any {
	out := map[string]any{}
	for name, raw := range d.WidgetRecipes() {
		node, _ := asMap(raw)
		if HasPlacement(node, "page") {
			out[name] = raw
		}
	}
	return out
}

// FieldControls 返回可被 sources.fields[].widget 选择的字段控件。
func (d *Doc) FieldControls() map[string]any {
	out := map[string]any{}
	for group, items := range d.WidgetGroups() {
		if group != "input" {
			continue
		}
		for name, raw := range items {
			node, ok := asMap(raw)
			if ok && HasPlacement(node, "field_control") {
				out[name] = raw
			}
		}
	}
	return out
}

// FieldRenders 返回可被 sources.fields[].render 选择的字段展示配方。
func (d *Doc) FieldRenders() map[string]any {
	out := map[string]any{}
	for group, items := range d.WidgetGroups() {
		if group != "display" {
			continue
		}
		for name, raw := range items {
			node, ok := asMap(raw)
			if ok && HasPlacement(node, "field_render") {
				out[name] = raw
			}
		}
	}
	return out
}

// computeFieldOrder 按 widget 的书写顺序派生控件/展示顺序。
func (d *Doc) computeFieldOrder() {
	d.ControlOrder = nil
	d.RenderOrder = nil
	controls := d.FieldControls()
	renders := d.FieldRenders()
	for _, group := range d.WidgetGroupOrder {
		for _, name := range d.WidgetOrder[group] {
			if _, ok := controls[name]; ok {
				d.ControlOrder = append(d.ControlOrder, name)
			}
			if _, ok := renders[name]; ok {
				d.RenderOrder = append(d.RenderOrder, name)
			}
		}
	}
}

// Value 是 primitives、semantics 或品牌角色中的一个扁平化值。
type Value struct {
	Path        string
	Type        string
	Value       any
	Description string
	Role        bool
}

// Vocabulary 是配方属性与状态的封闭词汇。
type Vocabulary struct {
	Description           string              `yaml:"$description"`
	Properties            map[string]Property `yaml:"properties"`
	States                map[string]State    `yaml:"states"`
	DefaultRequiredStates []string            `yaml:"default_required_states"`
}

// Property 声明一个配方属性的 CSS 落点、类型与封闭取值。
type Property struct {
	Description string            `yaml:"$description"`
	CSS         string            `yaml:"css"`
	Kind        string            `yaml:"kind"`
	Text        bool              `yaml:"text_style"`
	Keywords    []string          `yaml:"keywords"`
	Values      map[string]string `yaml:"values"`
}

// State 声明一个可交互状态的 CSS 选择器模板。
type State struct {
	Description string `yaml:"$description"`
	Selector    string `yaml:"selector"`
}

// BrandRampStops 是每个品牌槽位必须提供的档位。
var BrandRampStops = []string{"50", "100", "200", "300", "400", "500", "600", "700", "800", "900", "950"}

// BrandThemeStops 是主题必须声明的品牌虚拟档位。
var BrandThemeStops = []string{"soft", "soft_fg", "solid", "hover", "active", "border", "focus"}

// Brand 是一套可切换的品牌配色。
type Brand struct {
	Primary   BrandSlot
	Secondary BrandSlot
	Accent    BrandSlot
}

// BrandSlot 是品牌中的一个颜色槽位。
type BrandSlot struct {
	Stops map[string]string
}

// Issue 是解析期问题；Rule 只会是 style-primitives / style-brand / style-ref / style-theme。
type Issue struct {
	Rule    string
	Path    string
	Message string
}

// Model 是校验与生成共用的已解析样式模型。
type Model struct {
	Doc          *Doc
	Values       map[string]Value
	Brands       map[string]Brand
	BrandNames   []string
	DefaultBrand string
	DefaultTheme string
	Themes       []string
	Overrides    map[string]map[string]string
	ColorSchemes map[string]string
	BrandStops   map[string]map[string]string
}

// Load 严格解析 _styles.yaml；未知顶层字段直接失败。组件配方需用 LoadWithWidgets。
func Load(path string) (*Doc, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var doc Doc
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if raw, ok := doc.Semantics["typography"]; ok {
		if m, ok := raw.(map[string]any); ok {
			doc.Typography = m
		}
	}
	var root yaml.Node
	if err := yaml.Unmarshal(b, &root); err == nil {
		doc.TextOrder = mappingKeys(sectionNodeAt(&root, "semantics", "typography"))
	}
	return &doc, nil
}

// LoadWithWidgets 解析 _styles.yaml 与 _widgets.yaml 的组件条目；组件配方与全局样式词汇分文件。
func LoadWithWidgets(stylePath, widgetsPath string) (*Doc, error) {
	doc, err := Load(stylePath)
	if err != nil {
		return nil, err
	}
	recipes, groupOrder, widgetOrder, err := loadWidgetRecipes(widgetsPath)
	if err != nil {
		return nil, err
	}
	doc.Widgets = recipes
	doc.WidgetGroupOrder = groupOrder
	doc.WidgetOrder = widgetOrder
	doc.computeFieldOrder()
	return doc, nil
}

// loadWidgetRecipes 读取 _widgets.yaml 的一级分组（page/layout/...）；组内键是 widget 名。
func loadWidgetRecipes(path string) (map[string]any, []string, map[string][]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, err
	}
	var raw map[string]any
	if err := yaml.Unmarshal(b, &raw); err != nil {
		return nil, nil, nil, err
	}
	recipes := map[string]any{}
	for key, value := range raw {
		if isWidgetMetaKey(key) {
			continue
		}
		recipes[key] = value
	}
	var root yaml.Node
	if err := yaml.Unmarshal(b, &root); err != nil {
		return nil, nil, nil, err
	}
	groupOrder := widgetTopLevelKeys(&root)
	widgetOrder := map[string][]string{}
	for _, group := range groupOrder {
		widgetOrder[group] = widgetOrderFromNode(&root, group)
	}
	return recipes, groupOrder, widgetOrder, nil
}

func isWidgetMetaKey(key string) bool {
	switch key {
	case "id", "styles", "summary":
		return true
	}
	return strings.HasPrefix(key, "$")
}

func widgetOrderFromNode(root *yaml.Node, group string) []string {
	node := root
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil
		}
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != group || node.Content[i+1].Kind != yaml.MappingNode {
			continue
		}
		body := node.Content[i+1]
		out := make([]string, 0, len(body.Content)/2)
		for j := 0; j+1 < len(body.Content); j += 2 {
			name := body.Content[j].Value
			if strings.HasPrefix(name, "$") {
				continue
			}
			out = append(out, name)
		}
		return out
	}
	return nil
}

func widgetTopLevelKeys(root *yaml.Node) []string {
	node := root
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil
		}
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	out := make([]string, 0, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if isWidgetMetaKey(key) {
			continue
		}
		out = append(out, key)
	}
	return out
}

func sectionNode(root *yaml.Node, key string) *yaml.Node {
	node := root
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil
		}
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func sectionNodeAt(root *yaml.Node, path ...string) *yaml.Node {
	node := root
	for _, key := range path {
		node = sectionNode(node, key)
		if node == nil {
			return nil
		}
	}
	return node
}

func mappingKeys(node *yaml.Node) []string {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	keys := make([]string, 0, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		name := node.Content[i].Value
		if strings.HasPrefix(name, "$") {
			continue
		}
		keys = append(keys, name)
	}
	return keys
}

func sectionOrderFromNode(root *yaml.Node, section string) []string {
	return mappingKeys(sectionNode(root, section))
}

var pathSegmentRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
var refRe = regexp.MustCompile(`^\{([a-z0-9][a-z0-9_.-]*)\}$`)
var hexColorRe = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
var dimensionRe = regexp.MustCompile(`^-?(?:\d+(?:\.\d+)?|\.\d+)(?:px|rem|em|%|vw|vh|ch|ex)$`)
var durationRe = regexp.MustCompile(`^\d+(?:\.\d+)?(?:ms|s)$`)
var ratioRe = regexp.MustCompile(`^\d+(?:\.\d+)?\s*/\s*\d+(?:\.\d+)?$`)

var strokeStyles = map[string]bool{"solid": true, "dashed": true, "dotted": true, "double": true, "none": true}
var fontWeights = map[string]bool{"thin": true, "light": true, "normal": true, "medium": true, "semibold": true, "bold": true, "black": true}

// Build 扁平化基础值、解析换色方案/主题覆盖与引用；返回的 Model 在有问题时仍尽量可用。
func Build(doc *Doc) (*Model, []Issue) {
	var issues []Issue
	add := func(rule, path, format string, args ...any) {
		issues = append(issues, Issue{Rule: rule, Path: path, Message: fmt.Sprintf(format, args...)})
	}
	model := &Model{
		Doc:          doc,
		Values:       map[string]Value{},
		Brands:       map[string]Brand{},
		Overrides:    map[string]map[string]string{},
		ColorSchemes: map[string]string{},
		BrandStops:   map[string]map[string]string{},
	}
	rampStops := map[string]bool{}
	for _, stop := range BrandRampStops {
		rampStops[stop] = true
	}
	parseSlot := func(path string, raw any) (BrandSlot, bool) {
		node, ok := asMap(raw)
		if !ok {
			add("style-brand", path, "must be a mapping")
			return BrandSlot{}, false
		}
		stops := map[string]string{}
		for key := range node {
			if key == "$description" {
				continue
			}
			if !rampStops[key] {
				add("style-brand", path, "unknown stop %q", key)
			}
		}
		for _, stop := range BrandRampStops {
			leafRaw, ok := node[stop]
			if !ok {
				add("style-brand", path, "missing stop %q", stop)
				continue
			}
			leaf, ok := asMap(leafRaw)
			if !ok {
				add("style-brand", path+"."+stop, "stop must be a mapping with $value")
				continue
			}
			value, ok := leaf["$value"].(string)
			if !ok || !hexColorRe.MatchString(value) {
				add("style-brand", path+"."+stop, "value must be a hex color")
				continue
			}
			for key := range leaf {
				if key != "$value" && key != "$description" {
					add("style-brand", path+"."+stop, "unsupported key %q", key)
				}
			}
			stops[stop] = value
		}
		return BrandSlot{Stops: stops}, true
	}
	if raw, ok := doc.Brands["default"]; ok {
		name, ok := raw.(string)
		if !ok || strings.TrimSpace(name) == "" {
			add("style-brand", "brands.default", "must be a brand name string")
		} else {
			model.DefaultBrand = strings.TrimSpace(name)
		}
	} else {
		add("style-brand", "brands.default", "missing default brand")
	}
	for name, raw := range doc.Brands {
		if name == "default" || name == "roles" || strings.HasPrefix(name, "$") {
			continue
		}
		if !pathSegmentRe.MatchString(name) {
			add("style-brand", "brands."+name, "brand name must match %s", pathSegmentRe)
		}
		node, ok := asMap(raw)
		if !ok {
			add("style-brand", "brands."+name, "brand must be a mapping")
			continue
		}
		for key := range node {
			switch key {
			case "$description", "primary", "secondary", "accent":
			default:
				add("style-brand", "brands."+name, "unknown key %q", key)
			}
		}
		primary, pok := parseSlot("brands."+name+".primary", node["primary"])
		secondary, sok := parseSlot("brands."+name+".secondary", node["secondary"])
		accent, aok := parseSlot("brands."+name+".accent", node["accent"])
		if !pok || !sok || !aok {
			continue
		}
		model.Brands[name] = Brand{Primary: primary, Secondary: secondary, Accent: accent}
		model.BrandNames = append(model.BrandNames, name)
	}
	sort.Strings(model.BrandNames)
	if model.DefaultBrand != "" {
		if _, ok := model.Brands[model.DefaultBrand]; !ok {
			add("style-brand", "brands.default", "points to unknown brand %q", model.DefaultBrand)
		}
	}

	var flatten func(root map[string]any, prefix string, role bool, inherited string)
	flatten = func(root map[string]any, prefix string, role bool, inherited string) {
		keys := make([]string, 0, len(root))
		for k := range root {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			raw := root[key]
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			if strings.HasPrefix(key, "$") {
				switch key {
				case "$type", "$description":
					continue
				default:
					add("style-primitives", path, "unknown metadata key %q", key)
					continue
				}
			}
			if !pathSegmentRe.MatchString(key) {
				add("style-primitives", path, "value path segment %q must match %s", key, pathSegmentRe)
			}
			node, ok := asMap(raw)
			if !ok {
				add("style-primitives", path, "value node must be a mapping")
				continue
			}
			typ := inherited
			if v, ok := node["$type"]; ok {
				s, ok := v.(string)
				if !ok || strings.TrimSpace(s) == "" {
					add("style-primitives", path, "$type must be a non-empty string")
				} else {
					typ = s
				}
			}
			if value, ok := node["$value"]; ok {
				if typ == "" {
					add("style-primitives", path, "value is missing $type")
				} else if _, isRef := Ref(value); isRef {
					if !role {
						add("style-ref", path, "value must contain a literal, not an alias")
					}
				} else if role {
					add("style-ref", path, "role value must be an alias like {primitives.color.neutral.900} or {brand.primary.solid}")
				} else if err := validateValue(typ, value); err != nil {
					add("style-primitives", path, "%v", err)
				}
				desc, _ := node["$description"].(string)
				if _, exists := model.Values[path]; exists {
					add("style-primitives", path, "duplicate value path")
				}
				model.Values[path] = Value{Path: path, Type: typ, Value: value, Description: desc, Role: role}
				for k := range node {
					if k == "$value" || k == "$type" || k == "$description" {
						continue
					}
					add("style-primitives", path, "leaf value has unsupported key %q", k)
				}
				continue
			}
			if len(node) == 0 {
				add("style-primitives", path, "empty value group")
				continue
			}
			flatten(node, path, role, typ)
		}
	}
	flatten(doc.Primitives, "primitives", false, "")

	// typography 是复合排版角色，不是扁平值；从语义层单独取出，供 checker/generator 使用。
	if raw, ok := doc.Semantics["typography"]; ok {
		if m, ok := raw.(map[string]any); ok {
			doc.Typography = m
		}
	}
	semanticTokens := make(map[string]any, len(doc.Semantics))
	for key, value := range doc.Semantics {
		if key == "typography" {
			continue
		}
		semanticTokens[key] = value
	}
	flatten(semanticTokens, "semantics", true, "")

	// 引用解析：别名与环在 flatten 之后统一解析。
	paths := make([]string, 0, len(model.Values))
	for path := range model.Values {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	// 主题。
	if raw, ok := doc.Themes["default"]; ok {
		s, ok := raw.(string)
		if !ok || strings.TrimSpace(s) == "" {
			add("style-theme", "themes.default", "must be a theme name string")
		} else {
			model.DefaultTheme = s
		}
	} else {
		add("style-theme", "themes.default", "missing default theme")
	}
	for name, raw := range doc.Themes {
		if name == "default" || name == "roles" || strings.HasPrefix(name, "$") {
			continue
		}
		if !pathSegmentRe.MatchString(name) {
			add("style-theme", "themes."+name, "theme name must match %s", pathSegmentRe)
		}
		model.Themes = append(model.Themes, name)
		node, ok := asMap(raw)
		if !ok {
			add("style-theme", "themes."+name, "theme must be a mapping")
			continue
		}
		isDefault := name == model.DefaultTheme
		scheme, ok := node["color_scheme"].(string)
		if !ok || (scheme != "light" && scheme != "dark") {
			add("style-theme", "themes."+name+".color_scheme", "must be light or dark")
		} else {
			model.ColorSchemes[name] = scheme
		}
		rawStops, ok := asMap(node["brand_stops"])
		if !ok {
			add("style-theme", "themes."+name+".brand_stops", "must declare soft/soft_fg/solid/hover/active/border")
		} else {
			stops := map[string]string{}
			for key := range rawStops {
				if strings.HasPrefix(key, "$") {
					add("style-theme", "themes."+name+".brand_stops", "unsupported key %q", key)
					continue
				}
				valid := false
				for _, stop := range BrandThemeStops {
					if key == stop {
						valid = true
						break
					}
				}
				if !valid {
					add("style-theme", "themes."+name+".brand_stops", "unknown stop %q", key)
				}
			}
			for _, stop := range BrandThemeStops {
				value, ok := rawStops[stop].(string)
				if !ok || !rampStops[value] {
					add("style-theme", "themes."+name+".brand_stops."+stop, "must be a brand ramp stop")
					continue
				}
				stops[stop] = value
			}
			model.BrandStops[name] = stops
		}
		for key := range node {
			switch key {
			case "$description", "color_scheme", "brand_stops":
				continue
			case "semantics_overrides":
				if isDefault {
					add("style-theme", "themes."+name, "the default theme must not declare semantics overrides")
				}
			default:
				add("style-theme", "themes."+name, "unknown key %q", key)
			}
		}
		if isDefault {
			continue
		}
		ovRaw, ok := node["semantics_overrides"]
		if !ok {
			add("style-theme", "themes."+name, "missing semantics_overrides")
			continue
		}
		ov, ok := asMap(ovRaw)
		if !ok {
			add("style-theme", "themes."+name+".semantics_overrides", "must be a mapping")
			continue
		}
		model.Overrides[name] = map[string]string{}
		for path, rawValue := range ov {
			if strings.HasPrefix(path, "$") {
				continue
			}
			s, ok := rawValue.(string)
			if !ok {
				add("style-theme", "themes."+name+".semantics_overrides."+path, "override must be an alias string")
				continue
			}
			tok, exists := model.Values[path]
			if !exists {
				add("style-theme", "themes."+name+".semantics_overrides."+path, "unknown value")
				continue
			}
			if !tok.Role || !strings.HasPrefix(path, "semantics.color.") || tok.Type != "color" {
				add("style-theme", "themes."+name+".semantics_overrides."+path, "only semantics.color.* roles may be themed")
			}
			if _, ok := Ref(s); !ok {
				add("style-theme", "themes."+name+".semantics_overrides."+path, "override value must be an alias")
			}
			model.Overrides[name][path] = s
		}
	}
	sort.Strings(model.Themes)
	if model.DefaultTheme != "" {
		if _, ok := doc.Themes[model.DefaultTheme]; !ok {
			add("style-theme", "themes.default", "points to unknown theme %q", model.DefaultTheme)
		}
	}

	// 引用可解析性与环检测。
	for _, path := range paths {
		if _, err := model.Resolve(path, ""); err != nil {
			add("style-ref", path, "%v", err)
		}
	}
	return model, issues
}

// Ref 解析 "{path}" 形式的完整引用。
func Ref(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	m := refRe.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// Resolve 解析值；theme 为空时使用语义默认值。
func (m *Model) Resolve(path, theme string) (any, error) {
	return m.resolve(path, theme, "", nil)
}

// ResolveFor 解析值；theme/brand 为空时分别使用默认主题/默认品牌。
func (m *Model) ResolveFor(path, theme, brand string) (any, error) {
	return m.resolve(path, theme, brand, nil)
}

func (m *Model) resolve(path, theme, brand string, stack []string) (any, error) {
	for _, seen := range stack {
		if seen == path {
			return nil, fmt.Errorf("reference cycle: %s", strings.Join(append(stack, path), " -> "))
		}
	}
	if target, ok := Ref(path); ok {
		return m.resolve(target, theme, brand, append(stack, path))
	}
	for i := 0; i < len(path); i++ {
		if path[i] == '{' {
			end := strings.IndexByte(path[i:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unterminated alias in %q", path)
			}
			inner := path[i+1 : i+end]
			part, err := m.resolve(inner, theme, brand, append(stack, path))
			if err != nil {
				return nil, err
			}
			s, ok := part.(string)
			if !ok {
				return nil, fmt.Errorf("alias %q must resolve to a string", inner)
			}
			path = path[:i] + s + path[i+end+1:]
		}
	}
	if theme != "" {
		if ov := m.Overrides[theme]; ov != nil {
			if alias, ok := ov[path]; ok {
				target, ok := Ref(alias)
				if !ok {
					return nil, fmt.Errorf("invalid alias %q", alias)
				}
				return m.resolve(target, theme, brand, append(stack, path))
			}
		}
	}
	if strings.HasPrefix(path, "brand.") {
		return m.resolveBrand(path, theme, brand)
	}
	v, ok := m.Values[path]
	if !ok {
		return nil, fmt.Errorf("unknown value %q", path)
	}
	if s, ok := v.Value.(string); ok && strings.Contains(s, "{") {
		return m.resolve(s, theme, brand, append(stack, path))
	}
	return v.Value, nil
}

func (m *Model) resolveBrand(path, theme, brand string) (any, error) {
	parts := strings.Split(path, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("brand value must be brand.<slot>.<stop>")
	}
	if brand == "" {
		brand = m.DefaultBrand
	}
	b, ok := m.Brands[brand]
	if !ok {
		return nil, fmt.Errorf("unknown brand %q", brand)
	}
	var slot BrandSlot
	switch parts[1] {
	case "primary":
		slot = b.Primary
	case "secondary":
		slot = b.Secondary
	case "accent":
		slot = b.Accent
	default:
		return nil, fmt.Errorf("unknown brand slot %q", parts[1])
	}
	themeName := theme
	if themeName == "" {
		themeName = m.DefaultTheme
	}
	stops := m.BrandStops[themeName]
	if stops == nil {
		return nil, fmt.Errorf("theme %q has no brand stops", themeName)
	}
	switch parts[2] {
	case "on":
		return m.brandOn(slot, stops["solid"])
	case "on-hover":
		return m.brandOn(slot, stops["hover"])
	case "on-active":
		return m.brandOn(slot, stops["active"])
	}
	stop := parts[2]
	if v, ok := stops[stop]; ok {
		stop = v
	}
	value, ok := slot.Stops[stop]
	if !ok {
		return nil, fmt.Errorf("unknown brand stop %q", stop)
	}
	return value, nil
}

func (m *Model) brandOn(slot BrandSlot, solid string) (string, error) {
	bg, ok := slot.Stops[solid]
	if !ok {
		return "", fmt.Errorf("unknown brand solid stop %q", solid)
	}
	white, err := m.paletteColor("neutral.0")
	if err != nil {
		return "", err
	}
	black, err := m.paletteColor("neutral.950")
	if err != nil {
		return "", err
	}
	whiteRatio, err := ContrastRatio(white, bg)
	if err != nil {
		return "", err
	}
	blackRatio, err := ContrastRatio(black, bg)
	if err != nil {
		return "", err
	}
	if whiteRatio >= blackRatio {
		return white, nil
	}
	return black, nil
}

func (m *Model) paletteColor(path string) (string, error) {
	v, ok := m.Values["primitives.color."+path]
	if !ok {
		return "", fmt.Errorf("unknown primitives color value %q", "primitives.color."+path)
	}
	s, ok := v.Value.(string)
	if !ok {
		return "", fmt.Errorf("primitive color value %q must be a string", "primitives.color."+path)
	}
	return s, nil
}

// ValueType 返回引用目标的类型；品牌与语义角色统一视为 color。
func (m *Model) ValueType(path string) (string, bool) {
	if strings.HasPrefix(path, "brand.") || strings.HasPrefix(path, "semantics.color.") {
		return "color", true
	}
	v, ok := m.Values[path]
	if !ok {
		return "", false
	}
	return v.Type, true
}

// Color 解析颜色值并返回十六进制字符串。
func (m *Model) Color(path, theme string) (string, error) {
	return m.ColorFor(path, theme, "")
}

// ColorFor 解析颜色值；brand 为空时使用默认品牌。
func (m *Model) ColorFor(path, theme, brand string) (string, error) {
	typ, ok := m.ValueType(path)
	if !ok {
		return "", fmt.Errorf("unknown value %q", path)
	}
	if typ != "color" {
		return "", fmt.Errorf("value %q is %s, not color", path, typ)
	}
	v, err := m.resolve(path, theme, brand, nil)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok || !hexColorRe.MatchString(s) {
		return "", fmt.Errorf("value %q does not resolve to a hex color", path)
	}
	return s, nil
}

// DirectTarget 返回语义角色的直接引用目标；非角色或无引用返回空。
func (m *Model) DirectTarget(path string) string {
	value, ok := m.Values[path]
	if !ok || !value.Role {
		return ""
	}
	target, _ := Ref(value.Value)
	return target
}

// BrandDerived 判断语义角色是否直接引用 brand.*。
func (m *Model) BrandDerived(path string) bool {
	return strings.HasPrefix(m.DirectTarget(path), "brand.")
}

// BreakpointOrder 返回按最小宽度排序的断点名称。
func (m *Model) BreakpointOrder() []string {
	out := make([]string, 0)
	for path := range m.Values {
		if !strings.HasPrefix(path, "semantics.breakpoint.") {
			continue
		}
		name := strings.TrimPrefix(path, "semantics.breakpoint.")
		if strings.Contains(name, ".") {
			continue
		}
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool {
		return m.breakpointPx(out[i]) < m.breakpointPx(out[j])
	})
	return out
}

func (m *Model) breakpointPx(name string) float64 {
	resolved, err := m.Resolve("semantics.breakpoint."+name, "")
	if err != nil {
		return 0
	}
	px, err := ParsePx(fmt.Sprint(resolved))
	if err != nil {
		return 0
	}
	return px
}

// ThemesSorted 返回按名称排序的全部主题（含 default）。
func (m *Model) ThemesSorted() []string {
	out := append([]string{}, m.Themes...)
	if m.DefaultTheme != "" && !contains(out, m.DefaultTheme) {
		out = append(out, m.DefaultTheme)
	}
	sort.Strings(out)
	return out
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func validateValue(typ string, value any) error {
	switch typ {
	case "color":
		s, ok := value.(string)
		if !ok || !hexColorRe.MatchString(s) {
			return fmt.Errorf("color must be #rgb/#rgba/#rrggbb/#rrggbbaa")
		}
	case "dimension":
		s, ok := value.(string)
		if !ok {
			return fmt.Errorf("dimension must be a string like 16px or 1rem")
		}
		if s == "0" || dimensionRe.MatchString(s) {
			return nil
		}
		return fmt.Errorf("dimension %q must be 0 or a number with px/rem/em/%%/vw/vh/ch/ex", s)
	case "duration":
		s, ok := value.(string)
		if !ok || !durationRe.MatchString(s) {
			return fmt.Errorf("duration must be a non-negative number with ms or s")
		}
	case "number":
		if _, ok := toFloat(value); !ok {
			return fmt.Errorf("number must be numeric")
		}
	case "fontFamily":
		switch v := value.(type) {
		case string:
			if strings.TrimSpace(v) == "" {
				return fmt.Errorf("fontFamily must not be empty")
			}
		case []any:
			if len(v) == 0 {
				return fmt.Errorf("fontFamily list must not be empty")
			}
			for _, item := range v {
				if s, ok := item.(string); !ok || strings.TrimSpace(s) == "" {
					return fmt.Errorf("fontFamily list items must be non-empty strings")
				}
			}
		default:
			return fmt.Errorf("fontFamily must be a string or list of strings")
		}
	case "fontWeight":
		if n, ok := toFloat(value); ok {
			if n < 1 || n > 1000 {
				return fmt.Errorf("fontWeight number must be between 1 and 1000")
			}
			return nil
		}
		s, ok := value.(string)
		if !ok || !fontWeights[strings.ToLower(s)] {
			return fmt.Errorf("fontWeight must be 1..1000 or a standard keyword")
		}
	case "cubicBezier":
		list, ok := value.([]any)
		if !ok || len(list) != 4 {
			return fmt.Errorf("cubicBezier must be a list of four numbers")
		}
		nums := make([]float64, 0, 4)
		for _, item := range list {
			n, ok := toFloat(item)
			if !ok {
				return fmt.Errorf("cubicBezier entries must be numeric")
			}
			nums = append(nums, n)
		}
		if nums[0] < 0 || nums[0] > 1 || nums[2] < 0 || nums[2] > 1 {
			return fmt.Errorf("cubicBezier x1/x2 must be within [0,1]")
		}
	case "ratio":
		s, ok := value.(string)
		if !ok || !ratioRe.MatchString(s) {
			return fmt.Errorf("ratio must be like 16 / 9")
		}
	case "shadow":
		s, ok := value.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return fmt.Errorf("shadow must be a non-empty CSS shadow string")
		}
	case "strokeStyle":
		s, ok := value.(string)
		if !ok || !strokeStyles[s] {
			return fmt.Errorf("strokeStyle must be one of solid/dashed/dotted/double/none")
		}
	default:
		return fmt.Errorf("unsupported value type %q", typ)
	}
	return nil
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	}
	return 0, false
}

func asMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[fmt.Sprint(k)] = val
		}
		return out, true
	}
	return nil, false
}

// CSSVar 把路径映射为 Tailwind v4 主题变量名。
// 对外契约是 semantics/widgets/commons：semantics 使用友好变量名；
// primitives 与 brand 是内部层，变量名带层前缀，外部实现与 lint 禁止引用。
func CSSVar(path string) string {
	if strings.HasPrefix(path, "primitives.") {
		return "--primitive-" + strings.ReplaceAll(strings.TrimPrefix(path, "primitives."), ".", "-")
	}
	if strings.HasPrefix(path, "brand.") {
		return "--brand-" + strings.ReplaceAll(strings.TrimPrefix(path, "brand."), ".", "-")
	}
	prefixes := []struct {
		prefix string
		name   string
	}{
		{"color.", "--color-"},
		{"radius.", "--radius-"},
		{"space.", "--spacing-"},
		{"text.family.", "--font-"},
		{"text.size.", "--text-"},
		{"text.weight.", "--font-weight-"},
		{"text.leading.", "--leading-"},
		{"text.tracking.", "--tracking-"},
		{"text.measure.", "--measure-"},
		{"control.height.", "--control-height-"},
		{"container.", "--container-"},
		{"select.", "--select-"},
		{"textarea.", "--textarea-"},
		{"icon.", "--icon-"},
		{"avatar.", "--avatar-"},
		{"row.", "--row-"},
		{"chart.", "--chart-"},
		{"skeleton.", "--skeleton-"},
		{"layout.", "--layout-"},
		{"target.", "--target-"},
		{"switch.", "--switch-"},
		{"layer.", "--z-"},
		{"elevation.", "--shadow-"},
		{"grid.", "--grid-"},
		{"size.", "--size-"},
		{"ratio.", "--ratio-"},
		{"border.width.", "--border-width-"},
		{"border.style.", "--border-style-"},
		{"opacity.", "--opacity-"},
		{"motion.transition.", "--motion-transition-"},
		{"motion.feedback.", "--motion-feedback-"},
		{"motion.reduced.", "--motion-reduced-"},
		{"motion.animation.", "--motion-animation-"},
		{"breakpoint.", "--breakpoint-"},
		{"focus.", "--focus-"},
	}
	if strings.HasPrefix(path, "semantics.") {
		rest := strings.TrimPrefix(path, "semantics.")
		for _, item := range prefixes {
			if strings.HasPrefix(rest, item.prefix) {
				return item.name + strings.ReplaceAll(strings.TrimPrefix(rest, item.prefix), ".", "-")
			}
		}
	}
	return "--" + strings.ReplaceAll(path, ".", "-")
}

// CSSValue 把基础值渲染为 CSS 值；容器按逗号连接，复合类型用 CSSValueForType。
func CSSValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case bool:
		if value {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(value)
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		return formatFloat(value)
	case float32:
		return formatFloat(float64(value))
	case []any:
		parts := make([]string, 0, len(value))
		for _, item := range value {
			parts = append(parts, CSSValue(item))
		}
		return strings.Join(parts, ", ")
	}
	return fmt.Sprint(v)
}

// CSSValueForType 按值类型渲染复合 CSS 值。
func CSSValueForType(typ string, v any) string {
	if typ == "cubicBezier" {
		if list, ok := v.([]any); ok {
			parts := make([]string, 0, len(list))
			for _, item := range list {
				parts = append(parts, CSSValue(item))
			}
			return "cubic-bezier(" + strings.Join(parts, ", ") + ")"
		}
	}
	if typ == "fontFamily" {
		if list, ok := v.([]any); ok {
			parts := make([]string, 0, len(list))
			for _, item := range list {
				parts = append(parts, CSSValue(item))
			}
			return strings.Join(parts, ", ")
		}
	}
	return CSSValue(v)
}

func formatFloat(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// ParsePx 把 px/rem 尺寸换算为 px（根字号按 16px）。
func ParsePx(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "0" {
		return 0, nil
	}
	if strings.HasSuffix(s, "px") {
		return strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	}
	if strings.HasSuffix(s, "rem") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "rem"), 64)
		return n * 16, err
	}
	return 0, fmt.Errorf("size %q must use px or rem", s)
}

// ParseDurationMS 把 ms/s 时长换算为毫秒。
func ParseDurationMS(s string) (float64, error) {
	if strings.HasSuffix(s, "ms") {
		return strconv.ParseFloat(strings.TrimSuffix(s, "ms"), 64)
	}
	if strings.HasSuffix(s, "s") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "s"), 64)
		return n * 1000, err
	}
	return 0, fmt.Errorf("duration %q must use ms or s", s)
}

// ParseHexColor 解析十六进制颜色；alpha 以 0..1 返回。
func ParseHexColor(s string) (r, g, b, alpha float64, err error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3, 4:
		expanded := make([]byte, 0, len(s)*2)
		for i := 0; i < len(s); i++ {
			expanded = append(expanded, s[i], s[i])
		}
		s = string(expanded)
	case 6, 8:
	default:
		return 0, 0, 0, 0, fmt.Errorf("invalid hex color")
	}
	parse := func(part string) (float64, error) {
		n, err := strconv.ParseUint(part, 16, 8)
		return float64(n) / 255, err
	}
	r, err = parse(s[0:2])
	if err != nil {
		return 0, 0, 0, 0, err
	}
	g, err = parse(s[2:4])
	if err != nil {
		return 0, 0, 0, 0, err
	}
	b, err = parse(s[4:6])
	if err != nil {
		return 0, 0, 0, 0, err
	}
	alpha = 1
	if len(s) == 8 {
		alpha, err = parse(s[6:8])
		if err != nil {
			return 0, 0, 0, 0, err
		}
	}
	return r, g, b, alpha, nil
}

// ContrastRatio 计算 WCAG 对比度；alpha 不等于 1 时返回错误。
func ContrastRatio(fg, bg string) (float64, error) {
	fr, fgG, fb, fa, err := ParseHexColor(fg)
	if err != nil {
		return 0, fmt.Errorf("foreground: %w", err)
	}
	br, bgG, bb, ba, err := ParseHexColor(bg)
	if err != nil {
		return 0, fmt.Errorf("background: %w", err)
	}
	if fa < 0.999 || ba < 0.999 {
		return 0, fmt.Errorf("contrast requires opaque colors")
	}
	l1 := relativeLuminance(fr, fgG, fb)
	l2 := relativeLuminance(br, bgG, bb)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05), nil
}

func relativeLuminance(r, g, b float64) float64 {
	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}
