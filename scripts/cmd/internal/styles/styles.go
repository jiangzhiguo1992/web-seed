// Package styles 解析并校验 contracts/_meta/_styles.yaml。
//
// 该文件是前端样式的唯一真相源：primitive -> semantic -> recipe。
// 本包只负责与具体校验器无关的解析、引用解析、主题覆盖与颜色计算；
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
	SectionTexts    = "texts"
	SectionControls = "controls"
	SectionRenders  = "renders"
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

// Doc 是 _styles.yaml 的严格解析结果。
type Doc struct {
	ID         string         `yaml:"id"`
	Summary    string         `yaml:"summary"`
	Sources    []string       `yaml:"sources"`
	Primitives map[string]any `yaml:"primitives"`
	Semantic   map[string]any `yaml:"semantic"`
	Themes     map[string]any `yaml:"themes"`
	Widgets    map[string]any `yaml:"widgets"`
	Texts      map[string]any `yaml:"texts"`
	Controls   map[string]any `yaml:"controls"`
	Renders    map[string]any `yaml:"renders"`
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

// Token 是一个扁平化后的令牌。
type Token struct {
	Path        string
	Type        string
	Value       any
	Description string
	Semantic    bool
}

// Issue 是解析期问题；Rule 只会是 style-token / style-ref / style-theme。
type Issue struct {
	Rule    string
	Path    string
	Message string
}

// Model 是校验与生成共用的已解析样式模型。
type Model struct {
	Doc          *Doc
	Tokens       map[string]Token
	DefaultTheme string
	Themes       []string
	Overrides    map[string]map[string]string
}

// Load 严格解析样式契约；未知顶层字段直接失败。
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
	var root yaml.Node
	if err := yaml.Unmarshal(b, &root); err == nil {
		doc.WidgetGroupOrder = sectionOrderFromNode(&root, "widgets")
		doc.WidgetOrder = widgetOrderFromNode(&root)
		doc.TextOrder = sectionOrderFromNode(&root, "texts")
		doc.ControlOrder = sectionOrderFromNode(&root, "controls")
		doc.RenderOrder = sectionOrderFromNode(&root, "renders")
	}
	return &doc, nil
}

func sectionNode(root *yaml.Node, key string) *yaml.Node {
	if len(root.Content) == 0 {
		return nil
	}
	doc := root.Content[0]
	for i := 0; i+1 < len(doc.Content); i += 2 {
		if doc.Content[i].Value == key {
			return doc.Content[i+1]
		}
	}
	return nil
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

func widgetOrderFromNode(root *yaml.Node) map[string][]string {
	widgets := sectionNode(root, "widgets")
	if widgets == nil || widgets.Kind != yaml.MappingNode {
		return nil
	}
	order := map[string][]string{}
	for i := 0; i+1 < len(widgets.Content); i += 2 {
		group := widgets.Content[i].Value
		if strings.HasPrefix(group, "$") {
			continue
		}
		order[group] = mappingKeys(widgets.Content[i+1])
	}
	return order
}

var pathSegmentRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
var refRe = regexp.MustCompile(`^\{([a-z0-9][a-z0-9.-]*)\}$`)
var hexColorRe = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
var dimensionRe = regexp.MustCompile(`^-?(?:\d+(?:\.\d+)?|\.\d+)(?:px|rem|em|%|vw|vh|ch|ex)$`)
var durationRe = regexp.MustCompile(`^\d+(?:\.\d+)?(?:ms|s)$`)

var strokeStyles = map[string]bool{"solid": true, "dashed": true, "dotted": true, "double": true, "none": true}
var fontWeights = map[string]bool{"thin": true, "light": true, "normal": true, "medium": true, "semibold": true, "bold": true, "black": true}

// Build 扁平化令牌、解析引用与主题覆盖；返回的 Model 在有问题时仍尽量可用。
func Build(doc *Doc) (*Model, []Issue) {
	var issues []Issue
	add := func(rule, path, format string, args ...any) {
		issues = append(issues, Issue{Rule: rule, Path: path, Message: fmt.Sprintf(format, args...)})
	}
	model := &Model{
		Doc:       doc,
		Tokens:    map[string]Token{},
		Overrides: map[string]map[string]string{},
	}
	var flatten func(root map[string]any, prefix string, semantic bool, inherited string)
	flatten = func(root map[string]any, prefix string, semantic bool, inherited string) {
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
					add("style-token", path, "unknown metadata key %q", key)
					continue
				}
			}
			if !pathSegmentRe.MatchString(key) {
				add("style-token", path, "token path segment %q must match %s", key, pathSegmentRe)
			}
			node, ok := asMap(raw)
			if !ok {
				add("style-token", path, "token node must be a mapping")
				continue
			}
			typ := inherited
			if v, ok := node["$type"]; ok {
				s, ok := v.(string)
				if !ok || strings.TrimSpace(s) == "" {
					add("style-token", path, "$type must be a non-empty string")
				} else {
					typ = s
				}
			}
			if value, ok := node["$value"]; ok {
				if typ == "" {
					add("style-token", path, "token is missing $type")
				} else if _, isRef := Ref(value); isRef {
					if !semantic {
						add("style-ref", path, "primitive token must contain a literal value, not an alias")
					}
				} else if semantic {
					add("style-ref", path, "semantic token value must be an alias like {color.neutral.900}")
				} else if err := validateValue(typ, value); err != nil {
					add("style-token", path, "%v", err)
				}
				desc, _ := node["$description"].(string)
				if _, exists := model.Tokens[path]; exists {
					add("style-token", path, "duplicate token path")
				}
				model.Tokens[path] = Token{Path: path, Type: typ, Value: value, Description: desc, Semantic: semantic}
				for k := range node {
					if k == "$value" || k == "$type" || k == "$description" {
						continue
					}
					add("style-token", path, "leaf token has unsupported key %q", k)
				}
				continue
			}
			if len(node) == 0 {
				add("style-token", path, "empty token group")
				continue
			}
			flatten(node, path, semantic, typ)
		}
	}
	flatten(doc.Primitives, "", false, "")
	flatten(doc.Semantic, "semantic", true, "")

	// 引用解析：别名与环在 flatten 之后统一解析。
	paths := make([]string, 0, len(model.Tokens))
	for path := range model.Tokens {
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
		if name == "default" || strings.HasPrefix(name, "$") {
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
		for key := range node {
			if key != "$description" && key != "overrides" {
				add("style-theme", "themes."+name, "unknown key %q", key)
			}
		}
		ovRaw, ok := node["overrides"]
		if !ok {
			add("style-theme", "themes."+name, "missing overrides")
			continue
		}
		ov, ok := asMap(ovRaw)
		if !ok {
			add("style-theme", "themes."+name+".overrides", "must be a mapping")
			continue
		}
		model.Overrides[name] = map[string]string{}
		for path, rawValue := range ov {
			if strings.HasPrefix(path, "$") {
				continue
			}
			s, ok := rawValue.(string)
			if !ok {
				add("style-theme", "themes."+name+".overrides."+path, "override must be an alias string")
				continue
			}
			tok, exists := model.Tokens[path]
			if !exists {
				add("style-theme", "themes."+name+".overrides."+path, "unknown token")
				continue
			}
			if !tok.Semantic || !strings.HasPrefix(path, "semantic.color.") || tok.Type != "color" {
				add("style-theme", "themes."+name+".overrides."+path, "only semantic.color.* tokens may be themed")
			}
			if _, ok := Ref(s); !ok {
				add("style-theme", "themes."+name+".overrides."+path, "override value must be an alias")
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

// Resolve 解析令牌值；theme 为空时使用语义默认值。
func (m *Model) Resolve(path, theme string) (any, error) {
	return m.resolve(path, theme, nil)
}

func (m *Model) resolve(path, theme string, stack []string) (any, error) {
	for _, seen := range stack {
		if seen == path {
			return nil, fmt.Errorf("reference cycle: %s -> %s", strings.Join(stack, " -> "), path)
		}
	}
	if theme != "" {
		if ov := m.Overrides[theme]; ov != nil {
			if alias, ok := ov[path]; ok {
				target, ok := Ref(alias)
				if !ok {
					return nil, fmt.Errorf("invalid alias %q", alias)
				}
				return m.resolve(target, theme, append(stack, path))
			}
		}
	}
	tok, ok := m.Tokens[path]
	if !ok {
		return nil, fmt.Errorf("unknown token %q", path)
	}
	if target, ok := Ref(tok.Value); ok {
		return m.resolve(target, theme, append(stack, path))
	}
	return tok.Value, nil
}

// Color 解析颜色令牌并返回十六进制字符串。
func (m *Model) Color(path, theme string) (string, error) {
	tok, ok := m.Tokens[path]
	if !ok {
		return "", fmt.Errorf("unknown token %q", path)
	}
	if tok.Type != "color" {
		return "", fmt.Errorf("token %q is %s, not color", path, tok.Type)
	}
	v, err := m.Resolve(path, theme)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok || !hexColorRe.MatchString(s) {
		return "", fmt.Errorf("token %q does not resolve to a hex color", path)
	}
	return s, nil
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
		return fmt.Errorf("unsupported token type %q", typ)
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

// CSSVar 把令牌路径映射为 Tailwind v4 主题变量名；未识别的组使用完整路径兜底。
func CSSVar(path string) string {
	prefixes := []struct {
		prefix string
		name   string
	}{
		{"semantic.color.", "--color-"},
		{"color.", "--palette-"},
		{"font.family.", "--font-"},
		{"font.size.", "--text-"},
		{"font.weight.", "--font-weight-"},
		{"font.leading.", "--leading-"},
		{"font.tracking.", "--tracking-"},
		{"space.", "--spacing-"},
		{"radius.", "--radius-"},
		{"shadow.", "--shadow-"},
		{"breakpoint.", "--breakpoint-"},
		{"size.", "--size-"},
		{"motion.duration.", "--duration-"},
		{"motion.easing.", "--ease-"},
		{"z.", "--z-"},
		{"opacity.", "--opacity-"},
		{"focus.", "--focus-"},
		{"border.width.", "--border-width-"},
		{"border.style.", "--border-style-"},
	}
	for _, item := range prefixes {
		if strings.HasPrefix(path, item.prefix) {
			return item.name + strings.ReplaceAll(strings.TrimPrefix(path, item.prefix), ".", "-")
		}
	}
	return "--" + strings.ReplaceAll(path, ".", "-")
}

// CSSValue 把令牌值渲染为 CSS 值；容器按逗号连接，复合类型用 CSSValueForType。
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

// CSSValueForType 按令牌类型渲染复合 CSS 值。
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
