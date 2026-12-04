// gen_styles 从 contracts/_meta/_styles.yaml 与 _widgets.yaml 的组件条目生成前端样式产物与人读视图。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./gen_styles -root ../..
//	go run ./gen_styles -root ../.. -check
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

// selection 是全量样式集合；_styles.yaml 是唯一源，生成物不再按采用清单裁剪。
type selection struct {
	values     map[string]bool
	widgets    map[string]bool
	controls   map[string]bool
	renders    map[string]bool
	textStyles map[string]bool
	themes     map[string]bool
}

func buildSelection(model *styles.Model) *selection {
	sel := &selection{
		values:     map[string]bool{},
		widgets:    map[string]bool{},
		controls:   map[string]bool{},
		renders:    map[string]bool{},
		textStyles: map[string]bool{},
		themes:     map[string]bool{},
	}
	for path := range model.Values {
		sel.values[path] = true
	}
	for name := range localRecipes(model, styles.SectionWidgets) {
		sel.widgets[name] = true
	}
	for name := range localRecipes(model, styles.SectionControls) {
		sel.controls[name] = true
	}
	for name := range localRecipes(model, styles.SectionRenders) {
		sel.renders[name] = true
	}
	for name := range localRecipes(model, styles.SectionTexts) {
		sel.textStyles[name] = true
	}
	for name := range model.Doc.Themes {
		if name != "default" {
			sel.themes[name] = true
		}
	}
	return sel
}

func (s *selection) value(path string) bool     { return s.values[path] }
func (s *selection) widget(name string) bool    { return s.widgets[name] }
func (s *selection) control(name string) bool   { return s.controls[name] }
func (s *selection) render(name string) bool    { return s.renders[name] }
func (s *selection) textStyle(name string) bool { return s.textStyles[name] }
func (s *selection) theme(name string) bool     { return s.themes[name] }

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "only verify generated files are up to date")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	doc, err := styles.LoadWithWidgets(filepath.Join(abs, "contracts/_meta/_styles.yaml"), filepath.Join(abs, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		fail(err)
	}
	model, issues := styles.Build(doc)
	if len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintf(os.Stderr, "gen-styles: [%s] %s: %s\n", issue.Rule, issue.Path, issue.Message)
		}
		fail(fmt.Errorf("%d style issue(s)", len(issues)))
	}
	sel := buildSelection(model)

	outputs := []struct {
		path string
		data string
	}{
		{filepath.Join(abs, "apps/web/packages/design-system/theme.css"), themeCSS(model, sel)},
		{filepath.Join(abs, "apps/web/packages/design-system/design-system.json"), themeJSON(model, sel)},
		{filepath.Join(abs, "docs/contracts/generated/styles.md"), stylesMD(model, sel)},
		{filepath.Join(abs, "docs/contracts/generated/style-preview.html"), previewHTML(model, sel)},
	}
	for _, out := range outputs {
		if *check {
			old, err := os.ReadFile(out.path)
			if err != nil {
				fail(fmt.Errorf("%s: %w（先运行 make gen-styles）", out.path, err))
			}
			if string(old) != out.data {
				fail(fmt.Errorf("%s is stale; run make gen-styles", out.path))
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(out.path), 0o755); err != nil {
			fail(err)
		}
		if err := os.WriteFile(out.path, []byte(out.data), 0o644); err != nil {
			fail(err)
		}
		fmt.Println("generated", out.path)
	}
	if *check {
		fmt.Println("styles: OK")
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-styles:", err)
	os.Exit(1)
}

func sortedPaths(m *styles.Model) []string {
	paths := make([]string, 0, len(m.Values))
	for path := range m.Values {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedPropertyKeys(values map[string]styles.Property) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedStringKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// localRecipes 返回某个样式区域的局部名 -> 配方节点。
func localRecipes(m *styles.Model, section string) map[string]any {
	var source map[string]any
	switch section {
	case styles.SectionWidgets:
		return m.Doc.PageWidgets()
	case styles.SectionTexts:
		source = m.Doc.Typography
	case styles.SectionControls:
		source = m.Doc.FieldControls()
	case styles.SectionRenders:
		source = m.Doc.FieldRenders()
	default:
		return nil
	}
	out := map[string]any{}
	for name, raw := range source {
		if strings.HasPrefix(name, "$") {
			continue
		}
		out[name] = raw
	}
	return out
}

func sortedRecipeNames(m *styles.Model, kind string) []string {
	return sortedKeys(localRecipes(m, kind))
}

func cleanRecipeMap(values map[string]any) map[string]any {
	out := map[string]any{}
	for name, raw := range values {
		if strings.HasPrefix(name, "$") {
			continue
		}
		out[name] = raw
	}
	return out
}

func cleanWidgetMap(values map[string]any) map[string]any {
	out := map[string]any{}
	for group, raw := range values {
		if strings.HasPrefix(group, "$") {
			continue
		}
		node, ok := asMap(raw)
		if !ok {
			out[group] = raw
			continue
		}
		widgets := map[string]any{}
		for name, value := range node {
			if strings.HasPrefix(name, "$") {
				continue
			}
			if widgetNode, ok := asMap(value); ok {
				widgets[name] = cleanWidgetNode(widgetNode)
			} else {
				widgets[name] = value
			}
		}
		out[group] = widgets
	}
	return out
}

// cleanWidgetNode 只导出样式数据；slots 与 variant 的 axis/effect 属于结构，不进入设计系统导出。
func cleanWidgetNode(values map[string]any) map[string]any {
	out := map[string]any{}
	for name, raw := range values {
		switch name {
		case "slots", "props", "triggers":
			continue
		case "variants":
			out[name] = cleanWidgetVariants(raw)
		default:
			out[name] = raw
		}
	}
	return out
}

func cleanWidgetVariants(raw any) map[string]any {
	variants, ok := asMap(raw)
	if !ok {
		return map[string]any{}
	}
	out := map[string]any{}
	for name, value := range variants {
		node, ok := asMap(value)
		if !ok {
			out[name] = value
			continue
		}
		if effect, _ := node["effect"].(string); effect == "behavior" {
			continue
		}
		clean := map[string]any{}
		for key, item := range node {
			if key == "axis" || key == "effect" {
				continue
			}
			clean[key] = item
		}
		out[name] = clean
	}
	return out
}

// fieldMapping 从 control.*.applies_to 派生字段 widget -> control 配方映射。
func fieldMapping(m *styles.Model) map[string]string {
	out := map[string]string{"hidden": "none"}
	for name, raw := range localRecipes(m, styles.SectionControls) {
		node, _ := asMap(raw)
		for _, widget := range stringList(node["applies_to"]) {
			out[widget] = styles.RecipeID(styles.SectionControls, name)
		}
	}
	return out
}

func renderMapping(m *styles.Model) map[string]string {
	out := map[string]string{}
	for name := range localRecipes(m, styles.SectionRenders) {
		out[name] = styles.RecipeID(styles.SectionRenders, name)
	}
	return out
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if ok {
		return m, true
	}
	raw, ok := v.(map[any]any)
	if !ok {
		return nil, false
	}
	out := make(map[string]any, len(raw))
	for key, value := range raw {
		out[fmt.Sprint(key)] = value
	}
	return out, true
}

func themeCSS(m *styles.Model, sel *selection) string {
	var b strings.Builder
	b.WriteString("/* 生成物：由 make gen-styles 从 contracts/_meta/_styles.yaml 与 _widgets.yaml 组件条目生成，禁止手改。\n   引用边界：外部实现只允许使用 semantics 变量（--color-* / --spacing-* 等）与 ui-* 配方类；\n   --primitive-* 与 --brand-* 是内部变量，禁止在 apps/web 源码直接引用。\n   生成结构：:root 放 primitives/brands 内部值；@theme 只放 semantics 公共变量。 */\n\n")
	b.WriteString(themeVariablesCSS(m, sel, ":root", primitiveValues))
	b.WriteString(brandCSS(m))
	b.WriteString(themeVariablesCSS(m, sel, "@theme", roleValues))
	b.WriteString(themeOverridesCSS(m, sel))
	b.WriteString(baseCSS(m.ColorSchemes[m.DefaultTheme]))
	b.WriteString(componentCSS(m, sel))
	return b.String()
}

// roleCSSValue 把颜色角色渲染为 CSS 变量引用，保留品牌与主题的运行时切换能力。
func roleCSSValue(m *styles.Model, path, theme string) string {
	alias := ""
	if theme != "" && theme != m.DefaultTheme {
		alias = m.Overrides[theme][path]
	}
	if alias == "" {
		if value, ok := m.Values[path]; ok {
			alias, _ = value.Value.(string)
		}
	}
	if target, ok := styles.Ref(alias); ok {
		if strings.HasPrefix(target, "brand.") {
			return brandCSSVar(m, target, theme)
		}
		return "var(" + styles.CSSVar(target) + ")"
	}
	if color, err := m.Color(path, theme); err == nil {
		return color
	}
	return alias
}

// valueFilter 控制变量块只输出内部基础值、公共角色，或两者都输出（预览）。
type valueFilter int

const (
	allValues valueFilter = iota
	primitiveValues
	roleValues
)

// themeVariablesCSS 输出单个 CSS 变量块；@theme 只放 semantics，primitives 留在 :root。
func themeVariablesCSS(m *styles.Model, sel *selection, block string, filter valueFilter) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s {\n", block)
	for _, path := range sortedPaths(m) {
		if !sel.value(path) {
			continue
		}
		value := m.Values[path]
		if filter == primitiveValues && !strings.HasPrefix(path, "primitives.") {
			continue
		}
		if filter == roleValues && !value.Role {
			continue
		}
		if value.Role {
			fmt.Fprintf(&b, "  %s: %s;\n", styles.CSSVar(path), roleCSSValue(m, path, m.DefaultTheme))
			continue
		}
		fmt.Fprintf(&b, "  %s: %s;\n", styles.CSSVar(path), styles.CSSValueForType(value.Type, value.Value))
	}
	b.WriteString("}\n\n")
	return b.String()
}

// themeOverridesCSS 输出每个非默认主题的 semantics.color.* 覆盖。
func themeOverridesCSS(m *styles.Model, sel *selection) string {
	var b strings.Builder
	for _, theme := range m.ThemesSorted() {
		if theme == m.DefaultTheme || !sel.theme(theme) {
			continue
		}
		fmt.Fprintf(&b, "[data-theme=%q] {\n", theme)
		if scheme := m.ColorSchemes[theme]; scheme != "" {
			fmt.Fprintf(&b, "  color-scheme: %s;\n", scheme)
		}
		paths := make([]string, 0, len(m.Overrides[theme]))
		for path := range m.Overrides[theme] {
			if !sel.value(path) {
				continue
			}
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			fmt.Fprintf(&b, "  %s: %s;\n", styles.CSSVar(path), roleCSSValue(m, path, theme))
		}
		b.WriteString("}\n\n")
	}
	return b.String()
}

func brandCSSVar(m *styles.Model, path, theme string) string {
	parts := strings.Split(path, ".")
	if len(parts) != 3 {
		return ""
	}
	slot, stop := parts[1], strings.ReplaceAll(parts[2], "_", "-")
	return "var(--brand-" + slot + "-" + stop + ")"
}

func brandCSS(m *styles.Model) string {
	var b strings.Builder
	slots := []string{"primary", "secondary", "accent"}
	slotValue := func(brand, slot string) styles.BrandSlot {
		switch slot {
		case "primary":
			return m.Brands[brand].Primary
		case "secondary":
			return m.Brands[brand].Secondary
		default:
			return m.Brands[brand].Accent
		}
	}
	writeRamp := func(prefix string, brand string, theme string, includeStops bool) {
		fmt.Fprintf(&b, "%s {\n", prefix)
		for _, slot := range slots {
			value := slotValue(brand, slot)
			if includeStops {
				for _, stop := range styles.BrandRampStops {
					fmt.Fprintf(&b, "  --brand-%s-%s: %s;\n", slot, stop, value.Stops[stop])
				}
			}
			for _, virtual := range styles.BrandThemeStops {
				actual := m.BrandStops[theme][virtual]
				name := strings.ReplaceAll(virtual, "_", "-")
				fmt.Fprintf(&b, "  --brand-%s-%s: var(--brand-%s-%s);\n", slot, name, slot, actual)
			}
		}
		b.WriteString("}\n\n")
	}
	if m.DefaultBrand == "" {
		return ""
	}
	writeRamp(":root", m.DefaultBrand, m.DefaultTheme, true)
	for _, brand := range m.BrandNames {
		if brand == m.DefaultBrand {
			continue
		}
		writeRamp(fmt.Sprintf("[data-brand=%q]", brand), brand, m.DefaultTheme, true)
	}
	for _, theme := range m.ThemesSorted() {
		if theme == m.DefaultTheme {
			continue
		}
		writeRamp(fmt.Sprintf("[data-theme=%q]", theme), m.DefaultBrand, theme, false)
	}
	writeOn := func(prefix, brand, theme string) {
		fmt.Fprintf(&b, "%s {\n", prefix)
		for _, slot := range slots {
			for _, suffix := range []string{"on", "on-hover", "on-active"} {
				on, err := m.ColorFor("brand."+slot+"."+suffix, theme, brand)
				if err != nil {
					continue
				}
				fmt.Fprintf(&b, "  --brand-%s-%s: %s;\n", slot, suffix, on)
			}
		}
		b.WriteString("}\n\n")
	}
	writeOn(":root", m.DefaultBrand, m.DefaultTheme)
	for _, brand := range m.BrandNames {
		if brand == m.DefaultBrand {
			continue
		}
		writeOn(fmt.Sprintf("[data-brand=%q]", brand), brand, m.DefaultTheme)
	}
	for _, theme := range m.ThemesSorted() {
		if theme == m.DefaultTheme {
			continue
		}
		writeOn(fmt.Sprintf("[data-theme=%q]", theme), m.DefaultBrand, theme)
		for _, brand := range m.BrandNames {
			if brand == m.DefaultBrand {
				continue
			}
			writeOn(fmt.Sprintf("[data-theme=%q][data-brand=%q]", theme, brand), brand, theme)
		}
	}
	return b.String()
}

func baseCSS(defaultScheme string) string {
	if defaultScheme == "" {
		defaultScheme = "light"
	}
	return `@layer base {
  *, *::before, *::after { box-sizing: border-box; }
  :root { color-scheme: ` + defaultScheme + `; }
  body {
    margin: 0;
    background-color: var(--color-surface-canvas);
    color: var(--color-text-default);
    font-family: var(--font-sans);
    line-height: var(--leading-body);
  }
  ::selection {
    background-color: var(--color-selection-bg);
    color: var(--color-selection-fg);
  }
  a:focus-visible {
    outline: var(--focus-width) solid var(--color-focus-ring);
    outline-offset: var(--focus-offset);
  }
  @keyframes ui-spin {
    to { transform: rotate(360deg); }
  }
  @keyframes ui-fade-in {
    from { opacity: 0; }
    to { opacity: 1; }
  }
  @keyframes ui-slide-in-left {
    from { transform: translateX(-100%); }
    to { transform: translateX(0); }
  }
  @keyframes ui-slide-in-right {
    from { transform: translateX(100%); }
    to { transform: translateX(0); }
  }
  @keyframes ui-slide-in-bottom {
    from { transform: translateY(100%); }
    to { transform: translateY(0); }
  }
  @media (prefers-reduced-motion: reduce) {
    *, *::before, *::after {
      animation-duration: 0ms !important;
      animation-iteration-count: 1 !important;
      transition-duration: 0ms !important;
    }
  }
}

`
}

func componentCSS(m *styles.Model, sel *selection) string {
	var b strings.Builder
	b.WriteString("@layer components {\n")
	b.WriteString(focusCSS(m))
	if textStyles := localRecipes(m, styles.SectionTexts); len(textStyles) > 0 {
		for _, name := range sortedKeys(textStyles) {
			if strings.HasPrefix(name, "$") || !sel.textStyle(name) {
				continue
			}
			props, ok := asMap(textStyles[name])
			if !ok {
				continue
			}
			renderRule(&b, ".ui-text-"+name, m, props)
		}
	}
	renders := localRecipes(m, styles.SectionRenders)
	for _, name := range sortedKeys(renders) {
		if strings.HasPrefix(name, "$") || !sel.render(name) {
			continue
		}
		node, ok := asMap(renders[name])
		if !ok {
			continue
		}
		if props, ok := asMap(node["base"]); ok {
			renderRule(&b, ".ui-render-"+name, m, props)
		}
	}
	controls := localRecipes(m, styles.SectionControls)
	for _, name := range sortedKeys(controls) {
		if strings.HasPrefix(name, "$") || !sel.control(name) {
			continue
		}
		node, ok := asMap(controls[name])
		if !ok {
			continue
		}
		base := ".ui-" + name
		if props, ok := asMap(node["base"]); ok {
			renderRule(&b, base, m, props)
		}
		if props, ok := asMap(node["focus"]); ok {
			renderRule(&b, stateSelector(m, base, "focus-visible"), m, props)
		}
		if props, ok := asMap(node["disabled"]); ok {
			renderRule(&b, stateSelector(m, base, "disabled"), m, props)
		}
		states, _ := asMap(node["states"])
		for _, state := range sortedKeys(states) {
			if strings.HasPrefix(state, "$") {
				continue
			}
			props, ok := asMap(states[state])
			if !ok {
				continue
			}
			renderRule(&b, stateSelector(m, base, state), m, props)
		}
		if parts, ok := asMap(node["parts"]); ok {
			for _, part := range sortedKeys(parts) {
				if strings.HasPrefix(part, "$") {
					continue
				}
				pnode, ok := asMap(parts[part])
				if !ok {
					continue
				}
				selector, _ := pnode["selector"].(string)
				if strings.TrimSpace(selector) == "" {
					continue
				}
				partBase := scopeSelector(base, selector)
				if props, ok := asMap(pnode["base"]); ok {
					renderRule(&b, partBase, m, props)
				}
				sizes, _ := asMap(pnode["sizes"])
				for _, size := range sortedKeys(sizes) {
					if strings.HasPrefix(size, "$") {
						continue
					}
					props, ok := asMap(sizes[size])
					if !ok {
						continue
					}
					renderRule(&b, scopeSelector(base+"--"+size, selector), m, props)
				}
				partStates, _ := asMap(pnode["states"])
				for _, state := range sortedKeys(partStates) {
					if strings.HasPrefix(state, "$") {
						continue
					}
					props, ok := asMap(partStates[state])
					if !ok {
						continue
					}
					renderRule(&b, stateSelectorList(m, partBase, state), m, props)
				}
			}
		}
	}
	widgets := localRecipes(m, styles.SectionWidgets)
	for _, name := range sortedKeys(widgets) {
		if strings.HasPrefix(name, "$") || !sel.widget(name) {
			continue
		}
		node, ok := asMap(widgets[name])
		if !ok {
			continue
		}
		base := ".ui-" + name
		if props, ok := asMap(node["base"]); ok {
			renderRule(&b, base, m, props)
		}
		renderResponsive(&b, base, node["responsive"], m)
		if sizes, ok := asMap(node["sizes"]); ok {
			for _, size := range sortedKeys(sizes) {
				if strings.HasPrefix(size, "$") {
					continue
				}
				props, ok := asMap(sizes[size])
				if !ok {
					continue
				}
				renderRule(&b, base+"--"+size, m, props)
			}
		}
		variants, _ := asMap(node["variants"])
		for _, variant := range sortedKeys(variants) {
			if strings.HasPrefix(variant, "$") {
				continue
			}
			vnode, ok := asMap(variants[variant])
			if !ok {
				continue
			}
			vbase := base + "--" + variant
			if props, ok := asMap(vnode["properties"]); ok {
				renderRule(&b, vbase, m, props)
			}
			if props, ok := asMap(node["focus"]); ok {
				renderRule(&b, stateSelector(m, vbase, "focus-visible"), m, props)
			}
			if props, ok := asMap(node["disabled"]); ok {
				renderRule(&b, stateSelector(m, vbase, "disabled"), m, props)
			}
			if props, ok := asMap(node["loading"]); ok {
				renderRule(&b, stateSelector(m, vbase, "loading"), m, props)
			}
			states, _ := asMap(vnode["states"])
			for _, state := range sortedKeys(states) {
				if strings.HasPrefix(state, "$") {
					continue
				}
				props, ok := asMap(states[state])
				if !ok {
					continue
				}
				renderRule(&b, stateSelector(m, vbase, state), m, props)
			}
		}
		if parts, ok := asMap(node["parts"]); ok {
			for _, part := range sortedKeys(parts) {
				if strings.HasPrefix(part, "$") {
					continue
				}
				pnode, ok := asMap(parts[part])
				if !ok {
					continue
				}
				selector, _ := pnode["selector"].(string)
				if strings.TrimSpace(selector) == "" {
					continue
				}
				partBase := scopeSelector(base, selector)
				if props, ok := asMap(pnode["base"]); ok {
					renderRule(&b, partBase, m, props)
				}
				sizes, _ := asMap(pnode["sizes"])
				for _, size := range sortedKeys(sizes) {
					if strings.HasPrefix(size, "$") {
						continue
					}
					props, ok := asMap(sizes[size])
					if !ok {
						continue
					}
					renderRule(&b, scopeSelector(base+"--"+size, selector), m, props)
				}
				states, _ := asMap(pnode["states"])
				for _, state := range sortedKeys(states) {
					if strings.HasPrefix(state, "$") {
						continue
					}
					props, ok := asMap(states[state])
					if !ok {
						continue
					}
					renderRule(&b, stateSelectorList(m, partBase, state), m, props)
				}
			}
		}
	}
	b.WriteString("}\n\n")
	b.WriteString(`@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    animation-duration: 0ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0ms !important;
  }
}
`)
	return b.String()
}

// focusCSS 从 a11y.focus 生成一条公共 focus-visible 规则；recipe 只保留例外覆盖。
func focusCSS(m *styles.Model) string {
	seen := map[string]bool{}
	var selectors []string
	add := func(name string) {
		selector := ".ui-" + name
		if seen[selector] {
			return
		}
		seen[selector] = true
		selectors = append(selectors, selector)
	}
	for name, raw := range m.Doc.PageWidgets() {
		node, _ := asMap(raw)
		if interactive, _ := node["interactive"].(bool); interactive {
			add(name)
		}
	}
	for name := range m.Doc.FieldControls() {
		add(name)
	}
	if len(selectors) == 0 {
		return ""
	}
	sort.Strings(selectors)
	a11y, _ := asMap(m.Doc.A11y)
	focus, _ := asMap(a11y["focus"])
	ring, _ := focus["ring"].(string)
	width, _ := focus["width"].(string)
	offset, _ := focus["offset"].(string)
	if ring == "" || width == "" || offset == "" {
		return ""
	}
	return fmt.Sprintf("  :where(%s):focus-visible {\n    outline: %s solid %s;\n    outline-offset: %s;\n  }\n",
		strings.Join(selectors, ", "), cssToken(width), cssToken(ring), cssToken(offset))
}

func cssToken(raw string) string {
	if path, ok := styles.Ref(raw); ok {
		return "var(" + styles.CSSVar(path) + ")"
	}
	return raw
}

func renderRule(b *strings.Builder, selector string, m *styles.Model, props map[string]any) {
	if len(props) == 0 {
		return
	}
	fmt.Fprintf(b, "  %s {\n", selector)
	for _, key := range sortedKeys(props) {
		if key == "$description" {
			continue
		}
		raw, ok := props[key].(string)
		if !ok {
			continue
		}
		if key == "line-clamp" {
			fmt.Fprintf(b, "    display: -webkit-box;\n    -webkit-box-orient: vertical;\n    -webkit-line-clamp: %s;\n    overflow: hidden;\n", raw)
			continue
		}
		prop, declared := m.Doc.Vocabulary.Properties[key]
		if !declared || strings.TrimSpace(prop.CSS) == "" {
			continue
		}
		fmt.Fprintf(b, "    %s: %s;\n", prop.CSS, cssValue(m, prop, raw))
		switch key {
		case "border-top-width", "border-right-width", "border-bottom-width", "border-left-width":
			fmt.Fprintf(b, "    border-%s-style: solid;\n", strings.TrimSuffix(strings.TrimPrefix(key, "border-"), "-width"))
		case "outline-width":
			b.WriteString("    outline-style: solid;\n")
		}
	}
	b.WriteString("  }\n")
}

func renderResponsive(b *strings.Builder, selector string, raw any, m *styles.Model) {
	resp, ok := asMap(raw)
	if !ok {
		return
	}
	for _, breakpoint := range m.BreakpointOrder() {
		props, ok := asMap(resp[breakpoint])
		if !ok {
			continue
		}
		value, err := m.Resolve("semantics.breakpoint."+breakpoint, "")
		if err != nil {
			continue
		}
		fmt.Fprintf(b, "  @media (min-width: %s) {\n", styles.CSSValue(value))
		var rule strings.Builder
		renderRule(&rule, selector, m, props)
		for _, line := range strings.Split(strings.TrimSuffix(rule.String(), "\n"), "\n") {
			fmt.Fprintf(b, "  %s\n", line)
		}
		b.WriteString("  }\n")
	}
}

func cssValue(m *styles.Model, prop styles.Property, raw string) string {
	if path, ok := styles.Ref(raw); ok {
		return "var(" + styles.CSSVar(path) + ")"
	}
	if value, ok := prop.Values[raw]; ok {
		return value
	}
	return raw
}

func scopeSelector(root, selector string) string {
	parts := strings.Split(selector, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, root+" "+part)
	}
	return strings.Join(out, ", ")
}

func stateSelectorList(m *styles.Model, base, state string) string {
	parts := strings.Split(base, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, stateSelector(m, part, state))
	}
	return strings.Join(out, ", ")
}

func stateSelector(m *styles.Model, base, state string) string {
	if node, ok := m.Doc.Vocabulary.States[state]; ok && strings.TrimSpace(node.Selector) != "" {
		return strings.ReplaceAll(node.Selector, "{base}", base)
	}
	return base
}

func brandJSON(slot styles.BrandSlot) map[string]any {
	stops := map[string]string{}
	for _, stop := range styles.BrandRampStops {
		stops[stop] = slot.Stops[stop]
	}
	return map[string]any{"stops": stops}
}

func themeJSON(m *styles.Model, sel *selection) string {
	payload := map[string]any{
		"$meta": map[string]any{
			"id":            m.Doc.ID,
			"default_theme": m.DefaultTheme,
			"default_brand": m.DefaultBrand,
			"generated_by":  "make gen-styles",
			"source":        "contracts/_meta/_styles.yaml token 层 + contracts/_meta/_widgets.yaml 组件/字段配方",
			"reference_layers": map[string]any{
				"public":           []string{"semantics", "typography", "widgets", "fields"},
				"internal":         []string{"primitives", "brands"},
				"context":          []string{"themes"},
				"theme_depends_on": []string{"primitives.color.*", "brands.<slot>.<ramp>"},
			},
			"resolution": "semantics roles resolve against $internal.primitives, $internal.brands, themes.<name>.semantics_overrides and themes.<name>.brand_stops; brand on/on-hover/on-active are always auto-derived from the selected solid/hover/active stop; the default theme uses semantics.color as its baseline; themes are contexts, not value layers",
		},
	}
	primitives := map[string]any{}
	semantics := map[string]any{}
	for _, path := range sortedPaths(m) {
		if !sel.value(path) {
			continue
		}
		value := m.Values[path]
		entry := map[string]any{"type": value.Type, "value": value.Value}
		if strings.HasPrefix(path, "semantics.") {
			semantics[path] = entry
			continue
		}
		primitives[path] = entry
	}
	payload["semantics"] = semantics
	brands := map[string]any{"default": m.DefaultBrand}
	for _, name := range m.BrandNames {
		brands[name] = map[string]any{
			"primary":   brandJSON(m.Brands[name].Primary),
			"secondary": brandJSON(m.Brands[name].Secondary),
			"accent":    brandJSON(m.Brands[name].Accent),
		}
	}
	payload["$internal"] = map[string]any{
		"primitives": primitives,
		"brands":     brands,
	}
	themes := map[string]any{}
	for _, theme := range m.ThemesSorted() {
		if !sel.theme(theme) {
			continue
		}
		entry := map[string]any{
			"color_scheme": m.ColorSchemes[theme],
			"brand_stops":  m.BrandStops[theme],
		}
		if overrides := m.Overrides[theme]; len(overrides) > 0 {
			entry["semantics_overrides"] = overrides
		}
		themes[theme] = entry
	}
	payload["themes"] = themes
	payload["widgets"] = cleanWidgetMap(m.Doc.Widgets)
	payload["typography"] = cleanRecipeMap(m.Doc.Typography)
	payload["fields"] = map[string]any{
		"controls": fieldMapping(m),
		"renders":  renderMapping(m),
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fail(err)
	}
	return string(b) + "\n"
}

func selectedThemes(m *styles.Model, sel *selection) []string {
	out := make([]string, 0)
	for _, theme := range m.ThemesSorted() {
		if sel.theme(theme) {
			out = append(out, theme)
		}
	}
	return out
}

func stylesMD(m *styles.Model, sel *selection) string {
	themes := selectedThemes(m, sel)
	var b strings.Builder
	b.WriteString("# 样式契约\n\n")
	b.WriteString("> 本文件由 `contracts/_meta/_styles.yaml` 与 `_widgets.yaml` 的组件条目全量生成；禁止手改。生成命令：`make gen-styles`。\n\n")
	b.WriteString("**ID**: `meta.styles` · **默认主题**: `" + m.DefaultTheme + "` · **默认品牌**: `" + m.DefaultBrand + "`\n\n")
	b.WriteString(m.Doc.Summary + "\n\n")
	b.WriteString("## 1. 基础值（primitives）\n\n")
	b.WriteString("| 路径 | 类型 | 值 |\n|---|---|---|\n")
	for _, path := range sortedPaths(m) {
		if !sel.value(path) {
			continue
		}
		value := m.Values[path]
		if value.Role {
			continue
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | `%s` |\n", path, value.Type, mdEscape(styles.CSSValueForType(value.Type, value.Value)))
	}
	b.WriteString("\n## 2. 品牌配色方案（brands）\n\n")
	b.WriteString("每个品牌提供 primary/secondary/accent 三组 50-950 档位；只有 `semantics.color.*` 可以引用 `brand.<槽位>.<档位>`，运行时设置 `data-brand` 即可整体换色。`on` / `on-hover` / `on-active` 是派生值，由 solid/hover/active 档位自动选择黑/白。\n\n")
	b.WriteString("| 品牌 | 槽位 |")
	for _, stop := range styles.BrandRampStops {
		b.WriteString(" " + stop + " |")
	}
	b.WriteString("\n|---|---|---|")
	for range styles.BrandRampStops {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	slots := []struct {
		name string
		slot func(styles.Brand) styles.BrandSlot
	}{
		{"primary", func(brand styles.Brand) styles.BrandSlot { return brand.Primary }},
		{"secondary", func(brand styles.Brand) styles.BrandSlot { return brand.Secondary }},
		{"accent", func(brand styles.Brand) styles.BrandSlot { return brand.Accent }},
	}
	for _, name := range m.BrandNames {
		for _, slot := range slots {
			value := slot.slot(m.Brands[name])
			fmt.Fprintf(&b, "| `%s` | `%s` |", name, slot.name)
			for _, stop := range styles.BrandRampStops {
				fmt.Fprintf(&b, " `%s` |", value.Stops[stop])
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n## 3. 语义值（按主题，默认品牌 `" + m.DefaultBrand + "`）\n\n")
	b.WriteString("> `semantics.typography` 是复合排版角色，不是单值 token，见第 9 节。\n\n")
	b.WriteString("| 路径 | 类型 |")
	for _, theme := range themes {
		b.WriteString(" " + theme + " |")
	}
	b.WriteString("\n|---|---|")
	for range themes {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	for _, path := range sortedPaths(m) {
		if !sel.value(path) {
			continue
		}
		value := m.Values[path]
		if !value.Role {
			continue
		}
		fmt.Fprintf(&b, "| `%s` | `%s` |", path, value.Type)
		for _, theme := range themes {
			resolved, err := m.ResolveFor(path, theme, m.DefaultBrand)
			if err != nil {
				b.WriteString(" — |")
				continue
			}
			fmt.Fprintf(&b, " `%s` |", mdEscape(styles.CSSValueForType(value.Type, resolved)))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## 4. 对比度实测\n\n")
	b.WriteString("每个单元格是全部品牌中的最低值；checker 对每个主题×品牌组合分别校验。\n\n")
	b.WriteString("| 名称 | 类型 | 最低要求 |")
	for _, theme := range themes {
		b.WriteString(" " + theme + " |")
	}
	b.WriteString("\n|---|---|---|")
	for range themes {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	for _, row := range contrastRows(m, themes) {
		fmt.Fprintf(&b, "| `%s` | %s | %.1f |", row.Name, row.Kind, row.Min)
		for _, ratio := range row.Ratios {
			fmt.Fprintf(&b, " %.2f |", ratio)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## 5. 配方属性词汇（vocabularies）\n\n")
	b.WriteString("| 属性 | CSS | 约束 |\n|---|---|---|\n")
	for _, name := range sortedPropertyKeys(m.Doc.Vocabulary.Properties) {
		prop := m.Doc.Vocabulary.Properties[name]
		rule := "引用"
		if prop.Kind != "" && prop.Kind != "keyword" {
			rule = "引用 " + prop.Kind
		}
		if len(prop.Keywords) > 0 {
			rule = "关键字：" + strings.Join(prop.Keywords, " / ")
		}
		if len(prop.Values) > 0 {
			rule = "取值：" + strings.Join(sortedStringKeys(prop.Values), " / ")
		}
		if prop.Text {
			rule += "；可用于文本样式"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", name, prop.CSS, mdEscape(rule))
	}
	b.WriteString("\n## 6. 组件配方\n\n")
	b.WriteString("| group | widget | placements | 交互 | variants | sizes | required states | parts |\n|---|---|---|---|---|---|---|---|\n")
	widgets := m.Doc.WidgetRecipes()
	groupOf := map[string]string{}
	for group, items := range m.Doc.WidgetGroups() {
		for name := range items {
			groupOf[name] = group
		}
	}
	for _, name := range sortedKeys(widgets) {
		if strings.HasPrefix(name, "$") {
			continue
		}
		node, ok := asMap(widgets[name])
		if !ok {
			continue
		}
		interactive, _ := node["interactive"].(bool)
		variants := mapKeys(node["variants"])
		sizes := mapKeys(node["sizes"])
		parts := mapKeys(node["parts"])
		required := stringList(node["required_states"])
		fmt.Fprintf(&b, "| `%s` | `%s` | %s | %t | %s | %s | %s | %s |\n", groupOf[name], name, strings.Join(styles.Placements(node), ", "), interactive, strings.Join(variants, ", "), strings.Join(sizes, ", "), strings.Join(required, ", "), strings.Join(parts, ", "))
	}
	b.WriteString("\n### 6.1 组件内部部件\n\n")
	b.WriteString("| widget | part | selector |\n|---|---|---|\n")
	for _, name := range sortedKeys(widgets) {
		if strings.HasPrefix(name, "$") {
			continue
		}
		node, ok := asMap(widgets[name])
		if !ok {
			continue
		}
		parts, _ := asMap(node["parts"])
		for _, part := range sortedKeys(parts) {
			if strings.HasPrefix(part, "$") {
				continue
			}
			pnode, ok := asMap(parts[part])
			if !ok {
				continue
			}
			selector, _ := pnode["selector"].(string)
			fmt.Fprintf(&b, "| `%s` | `%s` | `%s` |\n", name, part, mdEscape(selector))
		}
	}
	b.WriteString("\n## 7. 输入控件映射\n\n")
	b.WriteString("| `sources.fields[].widget` | control |\n|---|---|\n")
	mapping := fieldMapping(m)
	for _, widget := range sortedStringKeys(mapping) {
		control := mapping[widget]
		if control != "none" && !sel.control(strings.TrimPrefix(control, "widgets.input.")) {
			continue
		}
		fmt.Fprintf(&b, "| `%s` | `%s` |\n", widget, control)
	}
	b.WriteString("\n## 8. 字段渲染\n\n")
	b.WriteString("| `sources.fields[].render` | 属性 |\n|---|---|\n")
	renders := localRecipes(m, styles.SectionRenders)
	for _, name := range sortedKeys(renders) {
		if strings.HasPrefix(name, "$") || !sel.render(name) {
			continue
		}
		node, ok := asMap(renders[name])
		if !ok {
			continue
		}
		base, _ := asMap(node["base"])
		fmt.Fprintf(&b, "| `%s` | %s |\n", name, mdEscape(renderProps(base)))
	}
	b.WriteString("\n## 9. 文本样式\n\n")
	b.WriteString("| 名称 | 属性 |\n|---|---|\n")
	textStyles := localRecipes(m, styles.SectionTexts)
	for _, name := range sortedKeys(textStyles) {
		if strings.HasPrefix(name, "$") || !sel.textStyle(name) {
			continue
		}
		node, ok := asMap(textStyles[name])
		if !ok {
			continue
		}
		parts := make([]string, 0, len(node))
		for _, key := range sortedKeys(node) {
			if key == "$description" {
				continue
			}
			parts = append(parts, fmt.Sprintf("%s=%s", key, node[key]))
		}
		fmt.Fprintf(&b, "| `%s` | %s |\n", name, mdEscape(strings.Join(parts, "; ")))
	}
	b.WriteString("\n## 10. 无障碍\n\n")
	if a11y, ok := asMap(m.Doc.A11y); ok {
		fmt.Fprintf(&b, "- 目标尺寸：`%s`\n", a11y["target_size"])
		if focus, ok := asMap(a11y["focus"]); ok {
			fmt.Fprintf(&b, "- 焦点：可见=%v，ring=`%s`，width=`%s`，offset=`%s`\n", focus["visible"], focus["ring"], focus["width"], focus["offset"])
		}
		if motion, ok := asMap(a11y["motion"]); ok {
			fmt.Fprintf(&b, "- 动效：respect_reduced_motion=%v，reduced_duration=`%s`\n", motion["respect_reduced_motion"], motion["reduced_duration"])
		}
	}
	b.WriteString("\n\n## 11. 参考来源\n\n")
	for _, source := range m.Doc.Sources {
		b.WriteString("- " + source + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

type contrastRow struct {
	Name   string
	Kind   string
	Min    float64
	Ratios []float64
}

func contrastRows(m *styles.Model, themes []string) []contrastRow {
	a11y, _ := asMap(m.Doc.A11y)
	list, _ := a11y["contrast"].([]any)
	rows := make([]contrastRow, 0, len(list))
	for _, raw := range list {
		node, ok := asMap(raw)
		if !ok {
			continue
		}
		name, _ := node["name"].(string)
		kind, _ := node["kind"].(string)
		min, _ := number(node["min"])
		fg, _ := styles.Ref(node["foreground"])
		bg, _ := styles.Ref(node["background"])
		row := contrastRow{Name: name, Kind: kind, Min: min}
		brands := m.BrandNames
		if len(brands) == 0 {
			brands = []string{""}
		}
		for _, theme := range themes {
			ratio := 0.0
			if fg != "" && bg != "" {
				for index, brand := range brands {
					current := 0.0
					fgColor, fgErr := m.ColorFor(fg, theme, brand)
					bgColor, bgErr := m.ColorFor(bg, theme, brand)
					if fgErr == nil && bgErr == nil {
						if r, err := styles.ContrastRatio(fgColor, bgColor); err == nil {
							current = r
						}
					}
					if index == 0 || current < ratio {
						ratio = current
					}
				}
			}
			row.Ratios = append(row.Ratios, ratio)
		}
		rows = append(rows, row)
	}
	return rows
}

// recipeVariants 返回 recipe 的 variant 名（跳过 $description），按字母序。
func recipeVariants(m *styles.Model, widget string) []string {
	node, _ := asMap(m.Doc.WidgetRecipes()[widget])
	return mapKeys(node["variants"])
}

// recipeSizes 返回 recipe 的 size 名（跳过 $description），按字母序。
func recipeSizes(m *styles.Model, widget string) []string {
	node, _ := asMap(m.Doc.WidgetRecipes()[widget])
	return mapKeys(node["sizes"])
}

func mapKeys(raw any) []string {
	node, ok := asMap(raw)
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(node))
	for key := range node {
		if !strings.HasPrefix(key, "$") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func stringList(raw any) []string {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func number(raw any) (float64, bool) {
	switch n := raw.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	}
	return 0, false
}

func mdEscape(s string) string {
	return strings.ReplaceAll(s, "|", `\|`)
}

func renderProps(node map[string]any) string {
	if len(node) == 0 {
		return ""
	}
	parts := make([]string, 0, len(node))
	for _, key := range sortedKeys(node) {
		if key == "$description" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%v", key, node[key]))
	}
	return strings.Join(parts, "; ")
}

func previewHTML(m *styles.Model, sel *selection) string {
	themes := make([]string, 0)
	for _, theme := range m.ThemesSorted() {
		if sel.theme(theme) {
			themes = append(themes, theme)
		}
	}
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"zh-CN\" data-theme=\"" + htmlEscape(m.DefaultTheme) + "\" data-brand=\"" + htmlEscape(m.DefaultBrand) + "\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>样式契约预览 · " + htmlEscape(m.Doc.Summary) + "</title>\n<style>\n")
	b.WriteString(previewCSS(m, sel))
	b.WriteString("</style>\n</head>\n<body>\n")
	b.WriteString("<header class=\"preview-bar\"><div><strong>样式契约预览</strong><span class=\"ui-text-caption\"> 由 _meta/_styles.yaml 与 _meta/_widgets.yaml 生成</span></div>")
	b.WriteString("<div class=\"row\"><button class=\"ui-button ui-button--secondary ui-button--sm\" id=\"theme-toggle\" type=\"button\">主题：" + htmlEscape(m.DefaultTheme) + "</button><label class=\"ui-field ui-field--inline\"><span class=\"ui-text-label\">品牌</span><select class=\"ui-select\" id=\"brand-select\">")
	for _, brand := range m.BrandNames {
		selected := ""
		if brand == m.DefaultBrand {
			selected = " selected"
		}
		fmt.Fprintf(&b, "<option value=\"%s\"%s>%s</option>", htmlEscape(brand), selected, htmlEscape(brand))
	}
	b.WriteString("</select></label></div></header>\n")
	b.WriteString("<main class=\"ui-page preview-main\">\n")
	b.WriteString("<section class=\"preview-section\"><h1 class=\"ui-text-display\">Design styles</h1>")
	b.WriteString("<p class=\"ui-text-body-sm\" style=\"color: var(--color-text-muted); max-width: 60ch;\">这一页由样式契约生成：颜色、排版、按钮、输入、表格、反馈、动效与无障碍要求都来自同一份基础值、品牌配色与配方。页面本身不写样式。</p></section>\n")

	// Colors.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">语义颜色</h2><div class=\"swatch-grid\">\n")
	for _, path := range sortedPaths(m) {
		value := m.Values[path]
		if !value.Role || strings.HasSuffix(path, "transparent") {
			continue
		}
		label := strings.TrimPrefix(path, "semantics.color.")
		fmt.Fprintf(&b, "<div class=\"swatch\"><span class=\"swatch-chip\" style=\"background: var(%s)\"></span><code>%s</code></div>\n", styles.CSSVar(path), htmlEscape(label))
	}
	b.WriteString("</div></section>\n")

	// Typography.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">排版</h2>\n")
	for _, name := range []string{"display", "heading-1", "heading-2", "heading-3", "body", "body-sm", "label", "caption", "code"} {
		fmt.Fprintf(&b, "<p class=\"ui-text-%s\">%s · 设计系统是产品的语法</p>\n", name, name)
	}
	b.WriteString("</section>\n")

	// Buttons.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">按钮</h2><div class=\"row\">\n")
	for _, variant := range recipeVariants(m, "button") {
		for _, size := range recipeSizes(m, "button") {
			class := "ui-button ui-button--" + variant + " ui-button--" + size
			fmt.Fprintf(&b, "<button class=\"%s\" type=\"button\">%s / %s</button>\n", class, variant, size)
		}
	}
	b.WriteString("</div><div class=\"row\" style=\"margin-top: var(--primitive-space-3);\">")
	b.WriteString("<button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\" disabled>disabled</button>\n")
	b.WriteString("<button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\" aria-disabled=\"true\">aria-disabled</button>\n")
	b.WriteString("</div></section>\n")

	// Form controls.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">输入</h2><div class=\"form-grid\">\n")
	b.WriteString("<label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">文本</span><input class=\"ui-input\" placeholder=\"请输入\"></label>\n")
	b.WriteString("<label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">无效</span><input class=\"ui-input\" aria-invalid=\"true\" value=\"必填\"></label>\n")
	b.WriteString("<label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">禁用</span><input class=\"ui-input\" disabled value=\"不可编辑\"></label>\n")
	b.WriteString("<label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">选择</span><select class=\"ui-select\"><option>选项 A</option><option>选项 B</option></select></label>\n")
	b.WriteString("<label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">多行</span><textarea class=\"ui-textarea\" rows=\"3\"></textarea></label>\n")
	b.WriteString("<label class=\"ui-field ui-field--inline\"><input class=\"ui-checkbox\" type=\"checkbox\" checked><span class=\"ui-text-label\">复选框</span></label>\n")
	b.WriteString("<label class=\"ui-field ui-field--inline\"><input class=\"ui-radio\" type=\"radio\" name=\"r\" checked><span class=\"ui-text-label\">单选框</span></label>\n")
	b.WriteString("</div></section>\n")

	// Field render modes.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">字段渲染</h2><div class=\"row\">\n")
	samples := map[string]string{
		"text":          "文本",
		"badge":         "启用",
		"code":          "npm run build",
		"heading":       "标题",
		"relative_time": "3 分钟前",
		"link":          "链接",
		"date":          "2026-11-27",
		"boolean":       "是",
	}
	renders := localRecipes(m, styles.SectionRenders)
	for _, name := range sortedKeys(renders) {
		if strings.HasPrefix(name, "$") {
			continue
		}
		label := samples[name]
		if label == "" {
			label = name
		}
		switch name {
		case "code":
			fmt.Fprintf(&b, "<code class=\"ui-render-%s\">%s</code>\n", name, htmlEscape(label))
		case "link":
			fmt.Fprintf(&b, "<a class=\"ui-render-%s\" href=\"#\">%s</a>\n", name, htmlEscape(label))
		default:
			fmt.Fprintf(&b, "<span class=\"ui-render-%s\">%s</span>\n", name, htmlEscape(label))
		}
	}
	b.WriteString("</div></section>\n")

	// Data display.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">数据展示</h2>\n")
	b.WriteString("<table class=\"ui-table ui-table--default\"><thead><tr><th>名称</th><th>状态</th><th>更新时间</th></tr></thead><tbody>")
	b.WriteString("<tr><td>示例条目</td><td>启用</td><td>2026-11-27</td></tr><tr><td>另一条</td><td>停用</td><td>2026-11-26</td></tr></tbody></table>\n")
	b.WriteString("<div class=\"ui-pagination ui-pagination--default\"><a href=\"#\" aria-selected=\"true\">1</a><a href=\"#\">2</a><a href=\"#\">3</a></div>\n")
	b.WriteString("<table class=\"ui-table ui-table--list\" style=\"margin-top: var(--primitive-space-4);\"><tbody><tr><td data-label=\"名称\">示例条目</td><td data-label=\"状态\">启用</td><td data-label=\"更新时间\">2026-11-27</td></tr></tbody></table>\n")
	b.WriteString("<div class=\"ui-detail ui-detail--stat\" style=\"margin-top: var(--primitive-space-4);\"><div><span class=\"ui-text-label\">本月新增</span><div class=\"ui-text-display\">1,284</div></div></div>\n")
	b.WriteString("<div class=\"ui-empty_state ui-empty_state--default\"><strong class=\"ui-text-heading-3\">暂无数据</strong><span class=\"ui-text-body-sm\">创建第一条记录后，这里会显示列表。</span></div>\n")
	b.WriteString("<div class=\"skeleton-stack\"><div class=\"ui-skeleton ui-skeleton--default\"></div><div class=\"ui-skeleton ui-skeleton--table\"></div><div class=\"ui-skeleton ui-skeleton--detail\"></div></div>\n")
	b.WriteString("</section>\n")

	// Containers and composition.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">容器与组合</h2>\n")
	b.WriteString("<div class=\"row\" style=\"align-items: stretch;\">")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 260px;\"><h3 class=\"ui-text-heading-3\">卡片</h3><div class=\"ui-detail ui-detail--default\" style=\"margin-top: var(--primitive-space-3);\"><div><span class=\"ui-text-label\">名称</span><div class=\"ui-text-body-sm\">示例条目</div></div><div><span class=\"ui-text-label\">状态</span><div class=\"ui-text-body-sm\">启用</div></div><div><span class=\"ui-text-label\">更新时间</span><div class=\"ui-text-body-sm\">2026-11-27</div></div></div></div>")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 260px;\"><h3 class=\"ui-text-heading-3\">表单</h3><form class=\"ui-form ui-form--inline\" style=\"margin-top: var(--primitive-space-3);\"><label class=\"ui-field ui-field--default\" style=\"flex: 1;\"><span class=\"ui-text-label\">关键词</span><input class=\"ui-input\" placeholder=\"搜索\"></label><button class=\"ui-button ui-button--secondary ui-button--md\" type=\"button\">筛选</button></form><p class=\"ui-copy ui-copy--muted\" style=\"margin-top: var(--primitive-space-3);\">Muted copy：辅助说明不抢主信息。</p></div>")
	b.WriteString("</div>\n")
	b.WriteString("<div class=\"ui-filters ui-filters--default\"><label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">角色</span><select class=\"ui-select\"><option>全部</option><option>管理员</option></select></label><label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">状态</span><select class=\"ui-select\"><option>全部</option><option>启用</option></select></label><button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\">应用</button></div>\n")
	b.WriteString("<div class=\"ui-dialog ui-dialog--modal\"><header><h3 class=\"ui-text-heading-3\">确认操作</h3></header><p class=\"ui-text-body-sm\" style=\"color: var(--color-text-muted); margin: var(--primitive-space-2) 0 var(--primitive-space-4);\">此操作会立即生效，请确认。</p><footer><button class=\"ui-button ui-button--secondary ui-button--md\" type=\"button\">取消</button><button class=\"ui-button ui-button--danger ui-button--md\" type=\"button\">确认</button></footer></div>\n")
	b.WriteString("</section>\n")

	// Layout containers.
	if sel.widget("grid") || sel.widget("flex") {
		b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">布局容器</h2>\n")
		if sel.widget("grid") {
			b.WriteString("<div class=\"ui-grid ui-grid--two\">")
			for _, label := range []string{"网格一", "网格二", "网格三", "网格四"} {
				fmt.Fprintf(&b, "<div class=\"ui-section ui-section--card\"><span class=\"ui-text-label\">%s</span><p class=\"ui-text-body-sm\">二维网格中的单元格。</p></div>", htmlEscape(label))
			}
			b.WriteString("</div>\n")
		}
		if sel.widget("flex") {
			b.WriteString("<div class=\"ui-flex ui-flex--between\" style=\"margin-top: var(--primitive-space-4);\"><strong class=\"ui-text-heading-3\">两端对齐</strong><button class=\"ui-button ui-button--secondary ui-button--md\" type=\"button\">操作</button></div>\n")
			b.WriteString("<div class=\"ui-flex ui-flex--column\" style=\"margin-top: var(--primitive-space-3);\"><span class=\"ui-text-body-sm\">垂直堆叠一</span><span class=\"ui-text-body-sm\">垂直堆叠二</span></div>\n")
		}
		b.WriteString("</section>\n")
	}

	// Feedback.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">反馈</h2><div class=\"stack\">\n")
	if sel.widget("alert") {
		alertSamples := map[string]string{
			"default":   "提示：这是一条普通提示。",
			"info":      "信息：这是一条信息提示。",
			"success":   "成功：操作已完成。",
			"warning":   "警告：请确认后再继续。",
			"error":     "错误：保存失败，请重试。",
			"forbidden": "权限不足：请联系管理员。",
		}
		for _, variant := range recipeVariants(m, "alert") {
			text := alertSamples[variant]
			if text == "" {
				text = variant
			}
			fmt.Fprintf(&b, "<div class=\"ui-alert ui-alert--%s\">%s</div>\n", variant, htmlEscape(text))
		}
	}
	if sel.widget("toast") {
		toastSamples := map[string]string{
			"default": "提示：这是一条普通提示。",
			"info":    "信息：这是一条信息提示。",
			"success": "成功：已保存。",
			"warning": "警告：请确认后再继续。",
			"error":   "错误：网络异常。",
		}
		for _, variant := range recipeVariants(m, "toast") {
			text := toastSamples[variant]
			if text == "" {
				text = variant
			}
			fmt.Fprintf(&b, "<div class=\"ui-toast ui-toast--%s\">%s</div>\n", variant, htmlEscape(text))
		}
	}
	b.WriteString("</div></section>\n")

	// Page prototype.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">页面原型</h2>")
	b.WriteString("<div class=\"ui-page\" style=\"border: var(--primitive-border-width-1) solid var(--color-border-default); border-radius: var(--radius-card); overflow: hidden;\">\n")
	b.WriteString("<div class=\"ui-section ui-section--header\" style=\"padding-inline: var(--primitive-space-6);\"><div class=\"ui-section ui-section--toolbar\"><strong class=\"ui-text-heading-2\">账号列表</strong><span class=\"ui-text-caption\" style=\"color: var(--color-text-muted);\">32 条记录</span></div></div>\n")
	b.WriteString("<div style=\"padding: var(--primitive-space-6) var(--primitive-space-6);\">\n")
	b.WriteString("<div class=\"ui-section ui-section--toolbar\"><input class=\"ui-input\" placeholder=\"搜索账号\" style=\"max-width: 240px;\"><button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\">新建</button></div>\n")
	b.WriteString("<table class=\"ui-table ui-table--compact\"><thead><tr><th>账号</th><th>角色</th><th>状态</th><th>操作</th></tr></thead><tbody><tr><td>admin</td><td>管理员</td><td>启用</td><td><button class=\"ui-button ui-button--ghost ui-button--sm\" type=\"button\">编辑</button></td></tr></tbody></table>\n")
	b.WriteString("<div class=\"ui-pagination ui-pagination--default\"><a href=\"#\" aria-selected=\"true\">1</a><a href=\"#\">2</a></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--footer\" style=\"padding-inline: var(--primitive-space-6);\"><span class=\"ui-text-caption\" style=\"color: var(--color-text-muted);\">共 32 条 · 第 1 页</span></div>\n")
	b.WriteString("</div></div></section>\n")

	// Additional page prototypes: login / detail / settings.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">登录 / 详情 / 设置</h2>")
	b.WriteString("<div class=\"row\" style=\"align-items: stretch;\">")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 280px;\"><h3 class=\"ui-text-heading-3\">登录</h3><form class=\"ui-form ui-form--default\" style=\"margin-top: var(--primitive-space-4);\"><label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">邮箱</span><input class=\"ui-input\" type=\"email\" placeholder=\"you@example.com\"></label><label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">密码</span><input class=\"ui-input\" type=\"password\" placeholder=\"••••••••\"></label><label class=\"ui-field ui-field--inline\"><input class=\"ui-checkbox\" type=\"checkbox\"><span class=\"ui-text-label\">记住我</span></label><button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\">登录</button></form><p class=\"ui-copy ui-copy--muted\" style=\"margin-top: var(--primitive-space-3);\">忘记密码？</p></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 280px;\"><h3 class=\"ui-text-heading-3\">账号详情</h3><div class=\"ui-detail ui-detail--default\" style=\"margin-top: var(--primitive-space-4);\"><div><span class=\"ui-text-label\">邮箱</span><div class=\"ui-text-body-sm\">admin@example.com</div></div><div><span class=\"ui-text-label\">角色</span><span class=\"ui-render-badge\">管理员</span></div><div><span class=\"ui-text-label\">最近登录</span><span class=\"ui-render-relative_time\">3 分钟前</span></div><div><span class=\"ui-text-label\">状态</span><span class=\"ui-render-badge\">启用</span></div></div><div class=\"row\" style=\"margin-top: var(--primitive-space-4);\"><button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\">保存</button><button class=\"ui-button ui-button--secondary ui-button--md\" type=\"button\">取消</button></div></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 280px;\"><h3 class=\"ui-text-heading-3\">通知设置</h3><form class=\"ui-form ui-form--default\" style=\"margin-top: var(--primitive-space-4);\"><label class=\"ui-field ui-field--inline\"><input class=\"ui-checkbox\" type=\"checkbox\" checked><span class=\"ui-text-label\">邮件通知</span></label><label class=\"ui-field ui-field--inline\"><input class=\"ui-checkbox\" type=\"checkbox\"><span class=\"ui-text-label\">桌面通知</span></label><label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">语言</span><select class=\"ui-select\"><option>简体中文</option><option>English</option></select></label><button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\">保存设置</button></form></div>\n")
	b.WriteString("</div></section>\n")

	// Dashboard prototype: metric cards using color roles and text styles.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">数据概览</h2><div class=\"row\" style=\"align-items: stretch;\">")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 220px;\"><span class=\"ui-text-caption\" style=\"color: var(--color-text-muted);\">本月新增</span><strong class=\"ui-text-display\" style=\"display: block; margin-top: var(--primitive-space-2);\">1,284</strong><span class=\"ui-render-badge\" style=\"margin-top: var(--primitive-space-2);\">+12%</span></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 220px;\"><span class=\"ui-text-caption\" style=\"color: var(--color-text-muted);\">活跃账号</span><strong class=\"ui-text-display\" style=\"display: block; margin-top: var(--primitive-space-2);\">8,921</strong><span class=\"ui-render-badge\" style=\"margin-top: var(--primitive-space-2);\">+4.6%</span></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 220px;\"><span class=\"ui-text-caption\" style=\"color: var(--color-text-muted);\">待处理</span><strong class=\"ui-text-display\" style=\"display: block; margin-top: var(--primitive-space-2);\">36</strong><span class=\"ui-render-badge\" style=\"margin-top: var(--primitive-space-2);\">需关注</span></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 220px;\"><span class=\"ui-text-caption\" style=\"color: var(--color-text-muted);\">本月停用</span><strong class=\"ui-text-display\" style=\"display: block; margin-top: var(--primitive-space-2);\">12</strong><span class=\"ui-render-badge\" style=\"margin-top: var(--primitive-space-2);\">-2.1%</span></div>\n")
	b.WriteString("</div></section>\n")

	// State prototypes: validation / permission / empty.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">状态原型</h2><div class=\"row\" style=\"align-items: stretch;\">")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 280px;\"><h3 class=\"ui-text-heading-3\">表单校验</h3><form class=\"ui-form ui-form--default\" style=\"margin-top: var(--primitive-space-4);\"><label class=\"ui-field ui-field--default\"><span class=\"ui-text-label\">邮箱</span><input class=\"ui-input\" aria-invalid=\"true\" value=\"not-an-email\"></label><div class=\"ui-alert ui-alert--error\">请输入有效的邮箱地址。</div><button class=\"ui-button ui-button--primary ui-button--md\" type=\"button\">保存</button></form></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 280px;\"><h3 class=\"ui-text-heading-3\">权限不足</h3><div class=\"ui-alert ui-alert--forbidden\" style=\"margin-top: var(--primitive-space-4);\">你没有查看该资源的权限，请联系管理员。</div><button class=\"ui-button ui-button--ghost ui-button--md\" type=\"button\" style=\"margin-top: var(--primitive-space-3);\">返回列表</button></div>\n")
	b.WriteString("<div class=\"ui-section ui-section--card\" style=\"flex: 1; min-width: 280px;\"><h3 class=\"ui-text-heading-3\">空态</h3><div class=\"ui-empty_state ui-empty_state--not_found\" style=\"margin-top: var(--primitive-space-4);\"><strong class=\"ui-text-heading-3\">未找到记录</strong><span class=\"ui-text-body-sm\">调整筛选条件后重试。</span><button class=\"ui-button ui-button--secondary ui-button--md\" type=\"button\">清除筛选</button></div></div>\n")
	b.WriteString("</div></section>\n")

	// Contrast.
	b.WriteString("<section class=\"preview-section\"><h2 class=\"ui-text-heading-2\">无障碍对比度</h2><p class=\"ui-text-caption\">每列取全部品牌中的最低值；checker 对每个主题×品牌组合分别校验。</p><table class=\"ui-table ui-table--compact\"><thead><tr><th>名称</th><th>类型</th><th>最低要求</th>")
	for _, theme := range themes {
		b.WriteString("<th>" + htmlEscape(theme) + "</th>")
	}
	b.WriteString("</tr></thead><tbody>")
	for _, row := range contrastRows(m, themes) {
		fmt.Fprintf(&b, "<tr><td><code>%s</code></td><td>%s</td><td>%.1f</td>", htmlEscape(row.Name), htmlEscape(row.Kind), row.Min)
		for _, ratio := range row.Ratios {
			fmt.Fprintf(&b, "<td>%.2f</td>", ratio)
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></section>\n")

	b.WriteString("</main>\n<script>\nvar themes = [")
	for i, theme := range themes {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", theme)
	}
	b.WriteString("];\nvar toggle = document.getElementById('theme-toggle');\nvar index = themes.indexOf(document.documentElement.dataset.theme);\nif (index < 0) index = 0;\ntoggle.addEventListener('click', function () {\n  index = (index + 1) % themes.length;\n  var theme = themes[index];\n  document.documentElement.dataset.theme = theme;\n  toggle.textContent = '主题：' + theme;\n});\nvar brandSelect = document.getElementById('brand-select');\nif (brandSelect) {\n  brandSelect.addEventListener('change', function () {\n    document.documentElement.dataset.brand = brandSelect.value;\n  });\n}\n</script>\n</body>\n</html>\n")
	return b.String()
}

func previewCSS(m *styles.Model, sel *selection) string {
	var b strings.Builder
	b.WriteString("/* 预览内联样式：由 make gen-styles 从 contracts/_meta/_styles.yaml 与 _widgets.yaml 组件条目生成。 */\n")
	b.WriteString(themeVariablesCSS(m, sel, ":root", allValues))
	b.WriteString(brandCSS(m))
	b.WriteString(themeOverridesCSS(m, sel))
	b.WriteString(baseCSS(m.ColorSchemes[m.DefaultTheme]))
	b.WriteString(componentCSS(m, sel))
	b.WriteString(`
.preview-bar { display: flex; align-items: center; justify-content: space-between; gap: var(--spacing-card); padding: var(--spacing-inset) var(--primitive-space-6); border-bottom: var(--border-width-default) solid var(--color-border-default); background: var(--color-surface-default); position: sticky; top: 0; z-index: var(--primitive-z-sticky); }
.preview-main { max-width: var(--primitive-size-container-page); margin: 0 auto; padding: var(--primitive-space-6) var(--primitive-space-6); }
.preview-section { display: grid; gap: var(--primitive-space-4); padding-block: var(--primitive-space-8); border-bottom: var(--border-width-default) solid var(--color-border-subtle); }
.preview-section:last-child { border-bottom: 0; }
.row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--spacing-inline); }
.stack, .form-grid { display: grid; gap: var(--primitive-space-4); }
.form-grid { grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); align-items: end; }
.swatch-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: var(--spacing-inline); }
.swatch { display: flex; align-items: center; gap: var(--spacing-inline); font-size: var(--text-caption); }
.swatch-chip { width: 28px; height: 28px; border-radius: var(--radius-item); border: var(--border-width-default) solid var(--color-border-default); }
.skeleton-stack { display: grid; gap: var(--spacing-inline); max-width: 420px; }
.ui-pagination a { padding: var(--spacing-tight) var(--spacing-inline); border-radius: var(--radius-item); text-decoration: none; }
`)
	return b.String()
}

func htmlEscape(s string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return replacer.Replace(s)
}
