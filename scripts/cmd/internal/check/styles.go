// styles.go 校验 _meta/_styles.yaml：令牌、引用、主题、配方、覆盖率与无障碍。
package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

var styleProperties = map[string]bool{
	"display": true, "align-items": true, "justify-content": true, "flex-direction": true,
	"text-align": true, "border-collapse": true, "cursor": true,
	"background": true, "foreground": true, "accent-color": true,
	"border-color": true, "border-width": true, "border-style": true,
	"border-top-width": true, "border-top-color": true,
	"border-right-width": true, "border-right-color": true,
	"border-bottom-width": true, "border-bottom-color": true,
	"border-left-width": true, "border-left-color": true,
	"radius": true, "padding-x": true, "padding-y": true, "gap": true,
	"margin-x": true, "margin-y": true, "margin-top": true, "margin-bottom": true,
	"font-family": true, "font-size": true, "font-weight": true,
	"line-height": true, "letter-spacing": true, "text-decoration": true,
	"shadow": true, "opacity": true, "min-height": true, "min-width": true,
	"max-width": true, "width": true, "height": true,
	"outline-color": true, "outline-width": true, "outline-offset": true,
	"transition-duration": true, "transition-timing-function": true,
	"z-index":  true,
	"position": true, "inset": true, "overflow": true, "flex-wrap": true,
	"max-height": true, "transform": true, "animation": true,
}

var styleKeywords = map[string]map[string]bool{
	"display":         {"block": true, "inline-block": true, "flex": true, "inline-flex": true, "grid": true, "table": true, "none": true},
	"align-items":     {"stretch": true, "flex-start": true, "center": true, "flex-end": true, "baseline": true},
	"justify-content": {"flex-start": true, "center": true, "flex-end": true, "space-between": true, "space-around": true},
	"flex-direction":  {"row": true, "column": true},
	"text-align":      {"left": true, "center": true, "right": true},
	"border-collapse": {"collapse": true, "separate": true},
	"cursor":          {"auto": true, "default": true, "pointer": true, "not-allowed": true, "text": true},
	"text-decoration": {"none": true, "underline": true, "line-through": true},
	"position":        {"static": true, "relative": true, "absolute": true, "fixed": true, "sticky": true},
	"overflow":        {"visible": true, "hidden": true, "auto": true, "scroll": true},
	"flex-wrap":       {"nowrap": true, "wrap": true, "wrap-reverse": true},
	"transform":       {"none": true, "translate-x-full": true, "-translate-x-full": true, "translate-x-0": true, "translate-y-full": true, "translate-y-0": true, "scale-95": true, "scale-100": true},
	"animation":       {"none": true, "spin": true, "fade-in": true, "slide-in-left": true, "slide-in-right": true, "slide-in-bottom": true},
}

var styleColorProps = map[string]bool{
	"background": true, "foreground": true, "accent-color": true, "border-color": true,
	"border-top-color": true, "border-right-color": true,
	"border-bottom-color": true, "border-left-color": true,
	"outline-color": true,
}

var styleStates = map[string]bool{
	"hover": true, "active": true, "focus-visible": true, "disabled": true,
	"selected": true, "invalid": true, "loading": true, "checked": true, "open": true,
}

var styleDefaultRequiredStates = []string{"hover", "active", "focus-visible", "disabled"}

var styleTextProps = map[string]bool{
	"font-family": true, "font-size": true, "font-weight": true,
	"line-height": true, "letter-spacing": true, "text-decoration": true,
}

var styleNameRe = `^[a-z0-9]([a-z0-9_-]*[a-z0-9])?$`

// stylePartSelectorRe 限制 part 选择器为简单后代选择器，禁止逃逸到嵌套规则或样式注入。
var stylePartSelectorRe = regexp.MustCompile(`^[a-z0-9*\[](?:[a-z0-9* >+~.,:="#'\[\]\-_])*$`)

func (c *Checker) checkStyles() {
	path := filepath.Join(c.root, "contracts/_meta/_styles.yaml")
	doc, err := styles.Load(path)
	if err != nil {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: %v", err)
		return
	}
	if doc.ID != "meta.styles" {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: id must be meta.styles, got %q", doc.ID)
	}
	if doc.SchemaVersion != 1 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: schema_version must be 1")
	}
	if strings.TrimSpace(doc.Summary) == "" {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: summary must not be empty")
	}
	if len(doc.Sources) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: sources must not be empty")
	}
	if len(doc.Primitives) == 0 || len(doc.Semantic) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: primitives and semantic must not be empty")
	}
	if len(doc.TextStyles) == 0 || len(doc.Controls) == 0 || len(doc.FieldRenders) == 0 || len(doc.Recipes) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: text_styles, controls, field_renders and recipes must not be empty")
	}
	if len(doc.Rules) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: rules must not be empty")
	}
	c.checkRuleList(doc.Rules, "meta.styles")

	model, issues := styles.Build(doc)
	for _, issue := range issues {
		c.reportStyleIssue(issue)
	}
	if model == nil {
		return
	}
	c.checkStyleText(model)
	c.checkStyleControls(model)
	c.checkStyleFieldRenders(model)
	c.checkStyleRecipes(model)
	c.checkStyleThemes(model)
	c.checkStyleA11y(model)
	c.checkStyleCoverage(model)
}

// reportStyleIssue 把解析期问题映射到字面量规则 ID，保证 gen_rule_ids 可扫描。
func (c *Checker) reportStyleIssue(issue styles.Issue) {
	switch issue.Rule {
	case "style-token":
		c.rulef("style-token", "%s: %s", issue.Path, issue.Message)
	case "style-ref":
		c.rulef("style-ref", "%s: %s", issue.Path, issue.Message)
	case "style-theme":
		c.rulef("style-theme", "%s: %s", issue.Path, issue.Message)
	default:
		c.rulef("style-registry", "%s: %s", issue.Path, issue.Message)
	}
}

func (c *Checker) checkStyleText(model *styles.Model) {
	entries := model.Doc.TextStyles
	if len(entries) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: text_styles must not be empty")
		return
	}
	for name, raw := range entries {
		where := "text_styles." + name
		if strings.HasPrefix(name, "$") {
			continue
		}
		if !match(styleNameRe, name) {
			c.rulef("style-recipe", "%s: invalid text style name", where)
		}
		node, ok := asMap(raw)
		if !ok {
			c.rulef("style-recipe", "%s: must be a mapping", where)
			continue
		}
		if desc, _ := node["$description"].(string); strings.TrimSpace(desc) == "" {
			c.rulef("style-recipe", "%s: missing $description", where)
		}
		for _, required := range []string{"font-size", "line-height", "font-weight", "letter-spacing"} {
			if _, ok := node[required]; !ok {
				c.rulef("style-recipe", "%s: missing %s", where, required)
			}
		}
		for key, value := range node {
			if key == "$description" {
				continue
			}
			if !styleTextProps[key] {
				c.rulef("style-recipe", "%s: unknown property %q", where, key)
				continue
			}
			c.checkStyleRefValue(model, where+"."+key, value, false)
		}
	}
}

func (c *Checker) checkStyleControls(model *styles.Model) {
	controls := model.Doc.Controls
	if len(controls) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: controls must not be empty")
		return
	}
	for name, raw := range controls {
		if strings.HasPrefix(name, "$") {
			continue
		}
		where := "controls." + name
		if !match(styleNameRe, name) {
			c.rulef("style-recipe", "%s: invalid control name", where)
		}
		node, ok := asMap(raw)
		if !ok {
			c.rulef("style-recipe", "%s: must be a mapping", where)
			continue
		}
		if desc, _ := node["$description"].(string); strings.TrimSpace(desc) == "" {
			c.rulef("style-recipe", "%s: missing $description", where)
		}
		base, ok := asMap(node["base"])
		if !ok {
			c.rulef("style-recipe", "%s: missing base", where)
		} else {
			c.checkStyleProps(model, where+".base", base)
		}
		for key := range node {
			switch key {
			case "$description", "base", "focus", "disabled", "states", "required_states":
			default:
				c.rulef("style-recipe", "%s: unknown key %q", where, key)
			}
		}
		required, ok := styleStringList(node["required_states"])
		if !ok || len(required) == 0 {
			c.rulef("style-recipe", "%s: missing required_states", where)
		}
		seenStates := map[string]bool{}
		for _, state := range required {
			if !styleStates[state] {
				c.rulef("style-recipe", "%s: unknown required state %q", where, state)
			}
			if seenStates[state] {
				c.rulef("style-recipe", "%s: duplicate required state %q", where, state)
			}
			seenStates[state] = true
		}
		states, _ := asMap(node["states"])
		if len(states) == 0 {
			c.rulef("style-recipe", "%s: missing states", where)
		}
		c.checkStyleStates(model, where+".states", states)
		for _, shared := range []string{"focus", "disabled"} {
			if raw, ok := node[shared]; ok {
				m, ok := asMap(raw)
				if !ok {
					c.rulef("style-recipe", "%s: %s must be a mapping", where, shared)
					continue
				}
				c.checkStyleProps(model, where+"."+shared, m)
			}
		}
		c.checkStyleControlRequiredStates(where, required, states, node)
	}
}

// checkStyleFieldRenders 校验字段展示渲染模式，并与 feature.pages 的 render 枚举对账。
func (c *Checker) checkStyleFieldRenders(model *styles.Model) {
	renders := model.Doc.FieldRenders
	if len(renders) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: field_renders must not be empty")
		return
	}
	for name, raw := range renders {
		if strings.HasPrefix(name, "$") {
			continue
		}
		where := "field_renders." + name
		if !match(styleNameRe, name) {
			c.rulef("style-recipe", "%s: invalid render name", where)
		}
		node, ok := asMap(raw)
		if !ok {
			c.rulef("style-recipe", "%s: must be a mapping", where)
			continue
		}
		if desc, _ := node["$description"].(string); strings.TrimSpace(desc) == "" {
			c.rulef("style-recipe", "%s: missing $description", where)
		}
		for key := range node {
			switch key {
			case "$description", "base":
			default:
				c.rulef("style-recipe", "%s: unknown key %q", where, key)
			}
		}
		base, ok := asMap(node["base"])
		if !ok {
			c.rulef("style-recipe", "%s: missing base", where)
			continue
		}
		c.checkStyleProps(model, where+".base", base)
	}
	enums, ok := c.pageFieldRenderEnum()
	if !ok {
		return
	}
	for _, value := range enums {
		if _, ok := renders[value]; !ok {
			c.rulef("style-coverage", "field_renders is missing ui.fields[].render %q", value)
		}
	}
	for key := range renders {
		if strings.HasPrefix(key, "$") {
			continue
		}
		found := false
		for _, value := range enums {
			if value == key {
				found = true
				break
			}
		}
		if !found {
			c.rulef("style-coverage", "field_renders.%s is not a ui.fields[].render enum value", key)
		}
	}
}

func (c *Checker) checkStyleRecipes(model *styles.Model) {
	recipes := model.Doc.Recipes
	if len(recipes) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: recipes must not be empty")
		return
	}
	for name, raw := range recipes {
		if strings.HasPrefix(name, "$") {
			continue
		}
		where := "recipes." + name
		if !match(styleNameRe, name) {
			c.rulef("style-recipe", "%s: invalid recipe name", where)
		}
		node, ok := asMap(raw)
		if !ok {
			c.rulef("style-recipe", "%s: must be a mapping", where)
			continue
		}
		if desc, _ := node["$description"].(string); strings.TrimSpace(desc) == "" {
			c.rulef("style-recipe", "%s: missing $description", where)
		}
		widget, _ := node["widget"].(string)
		if strings.TrimSpace(widget) == "" {
			c.rulef("style-recipe", "%s: missing widget", where)
		}
		if _, ok := node["base"]; !ok {
			c.rulef("style-recipe", "%s: missing base", where)
		}
		if raw, ok := node["interactive"]; ok {
			if _, ok := raw.(bool); !ok {
				c.rulef("style-recipe", "%s: interactive must be a boolean", where)
			}
		}
		interactive, _ := node["interactive"].(bool)
		required, hasRequired := styleStringList(node["required_states"])
		if hasRequired && len(required) == 0 {
			c.rulef("style-recipe", "%s: required_states must not be empty", where)
		}
		if !hasRequired && interactive {
			required = append([]string{}, styleDefaultRequiredStates...)
		}
		seenStates := map[string]bool{}
		for _, state := range required {
			if !styleStates[state] {
				c.rulef("style-recipe", "%s: unknown required state %q", where, state)
			}
			if seenStates[state] {
				c.rulef("style-recipe", "%s: duplicate required state %q", where, state)
			}
			seenStates[state] = true
		}
		for key := range node {
			switch key {
			case "$description", "widget", "interactive", "required_states", "base", "focus", "disabled", "sizes", "variants", "parts":
			default:
				c.rulef("style-recipe", "%s: unknown key %q", where, key)
			}
		}
		if base, ok := node["base"]; ok {
			m, ok := asMap(base)
			if !ok {
				c.rulef("style-recipe", "%s: base must be a mapping", where)
			} else {
				c.checkStyleProps(model, where+".base", m)
			}
		}
		for _, shared := range []string{"focus", "disabled"} {
			if raw, ok := node[shared]; ok {
				m, ok := asMap(raw)
				if !ok {
					c.rulef("style-recipe", "%s: %s must be a mapping", where, shared)
					continue
				}
				c.checkStyleProps(model, where+"."+shared, m)
			}
		}
		if raw, ok := node["sizes"]; ok {
			sizes, ok := asMap(raw)
			if !ok {
				c.rulef("style-recipe", "%s: sizes must be a mapping", where)
			} else {
				for size, rawSize := range sizes {
					if strings.HasPrefix(size, "$") {
						continue
					}
					if !match(styleNameRe, size) {
						c.rulef("style-recipe", "%s.sizes.%s: invalid size name", where, size)
					}
					m, ok := asMap(rawSize)
					if !ok {
						c.rulef("style-recipe", "%s.sizes.%s: must be a mapping", where, size)
						continue
					}
					c.checkStyleProps(model, where+".sizes."+size, m)
				}
			}
		}
		variants, ok := asMap(node["variants"])
		if !ok || len(variants) == 0 {
			c.rulef("style-recipe", "%s: missing variants", where)
			continue
		}
		for variant, rawVariant := range variants {
			if strings.HasPrefix(variant, "$") {
				continue
			}
			vwhere := where + ".variants." + variant
			if !match(styleNameRe, variant) {
				c.rulef("style-recipe", "%s: invalid variant name", vwhere)
			}
			vnode, ok := asMap(rawVariant)
			if !ok {
				c.rulef("style-recipe", "%s: must be a mapping", vwhere)
				continue
			}
			for key := range vnode {
				switch key {
				case "$description", "properties", "states":
				default:
					c.rulef("style-recipe", "%s: unknown key %q", vwhere, key)
				}
			}
			properties, _ := asMap(vnode["properties"])
			c.checkStyleProps(model, vwhere+".properties", properties)
			states, _ := asMap(vnode["states"])
			c.checkStyleStates(model, vwhere+".states", states)
		}
		c.checkStyleParts(model, where, node)
		c.checkStyleRecipeRequiredStates(where, required, variants, node)
	}
}

// checkStyleControlRequiredStates 校验控件的必需状态是否被 states 或共享块覆盖。
func (c *Checker) checkStyleControlRequiredStates(where string, required []string, states map[string]any, node map[string]any) {
	for _, state := range required {
		switch state {
		case "focus-visible":
			if _, ok := node["focus"]; ok {
				continue
			}
		case "disabled":
			if _, ok := node["disabled"]; ok {
				continue
			}
		}
		if _, ok := states[state]; !ok {
			c.rulef("style-recipe", "%s: required state %q is not covered", where, state)
		}
	}
}

// checkStyleRecipeRequiredStates 校验每个 variant 的必需状态是否被 states 或共享块覆盖。
func (c *Checker) checkStyleRecipeRequiredStates(where string, required []string, variants map[string]any, node map[string]any) {
	for variant, raw := range variants {
		if strings.HasPrefix(variant, "$") {
			continue
		}
		vnode, ok := asMap(raw)
		if !ok {
			continue
		}
		states, _ := asMap(vnode["states"])
		parts, _ := asMap(node["parts"])
		for _, state := range required {
			switch state {
			case "focus-visible":
				if _, ok := node["focus"]; ok {
					continue
				}
			case "disabled":
				if _, ok := node["disabled"]; ok {
					continue
				}
			}
			if _, ok := states[state]; ok {
				continue
			}
			if styleStateInParts(parts, state) {
				continue
			}
			c.rulef("style-recipe", "%s.variants.%s: required state %q is not covered", where, variant, state)
		}
	}
}

// styleStateInParts 判断状态是否由某个 part 承载（例如表格行 hover、分页项 selected）。
func styleStateInParts(parts map[string]any, state string) bool {
	for name, raw := range parts {
		if strings.HasPrefix(name, "$") {
			continue
		}
		pnode, ok := asMap(raw)
		if !ok {
			continue
		}
		states, _ := asMap(pnode["states"])
		if _, ok := states[state]; ok {
			return true
		}
	}
	return false
}

// checkStyleParts 校验 recipe 的子部件；部件是组件内部结构，不进入页面契约。
func (c *Checker) checkStyleParts(model *styles.Model, where string, node map[string]any) {
	raw, ok := node["parts"]
	if !ok {
		return
	}
	parts, ok := asMap(raw)
	if !ok {
		c.rulef("style-part", "%s.parts: must be a mapping", where)
		return
	}
	for name, rawPart := range parts {
		if strings.HasPrefix(name, "$") {
			continue
		}
		pwhere := where + ".parts." + name
		if !match(styleNameRe, name) {
			c.rulef("style-part", "%s: invalid part name", pwhere)
		}
		pnode, ok := asMap(rawPart)
		if !ok {
			c.rulef("style-part", "%s: must be a mapping", pwhere)
			continue
		}
		if desc, _ := pnode["$description"].(string); strings.TrimSpace(desc) == "" {
			c.rulef("style-part", "%s: missing $description", pwhere)
		}
		for key := range pnode {
			switch key {
			case "$description", "selector", "base", "states":
			default:
				c.rulef("style-part", "%s: unknown key %q", pwhere, key)
			}
		}
		selector, _ := pnode["selector"].(string)
		if strings.TrimSpace(selector) == "" || !stylePartSelectorRe.MatchString(selector) {
			c.rulef("style-part", "%s: selector must be a simple descendant selector, got %q", pwhere, selector)
		}
		base, hasBase := asMap(pnode["base"])
		if hasBase {
			c.checkStyleProps(model, pwhere+".base", base)
		}
		states, hasStates := asMap(pnode["states"])
		if !hasBase && !hasStates {
			c.rulef("style-part", "%s: must declare base or states", pwhere)
		}
		for state, rawState := range states {
			if strings.HasPrefix(state, "$") {
				continue
			}
			if !styleStates[state] {
				c.rulef("style-part", "%s.states.%s: unknown state", pwhere, state)
				continue
			}
			snode, ok := asMap(rawState)
			if !ok {
				c.rulef("style-part", "%s.states.%s: must be a mapping", pwhere, state)
				continue
			}
			c.checkStyleProps(model, pwhere+".states."+state, snode)
		}
	}
}

func (c *Checker) checkStyleStates(model *styles.Model, where string, states map[string]any) {
	for state, raw := range states {
		if strings.HasPrefix(state, "$") {
			continue
		}
		if !styleStates[state] {
			c.rulef("style-recipe", "%s.%s: unknown state", where, state)
			continue
		}
		node, ok := asMap(raw)
		if !ok {
			c.rulef("style-recipe", "%s.%s: must be a mapping", where, state)
			continue
		}
		c.checkStyleProps(model, where+"."+state, node)
	}
}

func (c *Checker) checkStyleProps(model *styles.Model, where string, props map[string]any) {
	for key, raw := range props {
		if key == "$description" {
			continue
		}
		if !styleProperties[key] {
			c.rulef("style-recipe", "%s: unknown property %q", where, key)
			continue
		}
		value, ok := raw.(string)
		if !ok || strings.TrimSpace(value) == "" {
			c.rulef("style-recipe", "%s.%s: value must be a non-empty string", where, key)
			continue
		}
		if allowed := styleKeywords[key]; allowed != nil {
			if allowed[value] {
				continue
			}
			if _, ok := styles.Ref(value); !ok {
				c.rulef("style-recipe", "%s.%s: %q is not allowed for %s", where, key, value, key)
				continue
			}
		}
		path, ok := styles.Ref(value)
		if !ok {
			c.rulef("style-recipe", "%s.%s: value must be a token alias like {space.2}", where, key)
			continue
		}
		tok, exists := model.Tokens[path]
		if !exists {
			c.rulef("style-ref", "%s.%s: unknown token %q", where, key, path)
			continue
		}
		if styleColorProps[key] {
			if !strings.HasPrefix(path, "semantic.color.") || tok.Type != "color" {
				c.rulef("style-ref", "%s.%s: color property must reference semantic.color.*, got %q", where, key, path)
			}
		}
		if _, err := model.Resolve(path, ""); err != nil {
			c.rulef("style-ref", "%s.%s: %v", where, key, err)
		}
	}
}

func (c *Checker) checkStyleRefValue(model *styles.Model, where string, raw any, colorOnly bool) {
	value, ok := raw.(string)
	if !ok || strings.TrimSpace(value) == "" {
		c.rulef("style-recipe", "%s: value must be a non-empty string", where)
		return
	}
	path, ok := styles.Ref(value)
	if !ok {
		c.rulef("style-ref", "%s: must be a token alias", where)
		return
	}
	tok, exists := model.Tokens[path]
	if !exists {
		c.rulef("style-ref", "%s: unknown token %q", where, path)
		return
	}
	if colorOnly && tok.Type != "color" {
		c.rulef("style-ref", "%s: expected color token, got %s", where, tok.Type)
	}
	if _, err := model.Resolve(path, ""); err != nil {
		c.rulef("style-ref", "%s: %v", where, err)
	}
}

func (c *Checker) checkStyleThemes(model *styles.Model) {
	if model.DefaultTheme == "" {
		c.rulef("style-theme", "contracts/_meta/_styles.yaml: default theme is not set")
		return
	}
	if _, ok := model.Doc.Themes[model.DefaultTheme]; !ok {
		c.rulef("style-theme", "contracts/_meta/_styles.yaml: default theme %q does not exist", model.DefaultTheme)
	}
	for _, theme := range model.ThemesSorted() {
		if theme == "default" {
			continue
		}
		if _, ok := model.Doc.Themes[theme]; !ok {
			continue
		}
		for path, alias := range model.Overrides[theme] {
			target, ok := styles.Ref(alias)
			if !ok {
				c.rulef("style-theme", "themes.%s.overrides.%s: invalid alias", theme, path)
				continue
			}
			if _, err := model.Resolve(target, ""); err != nil {
				c.rulef("style-ref", "themes.%s.overrides.%s: %v", theme, path, err)
			}
		}
	}
	// 主题必须完整覆盖 semantic.color.*，避免暗色主题漏项时静默回退到亮色值。
	semanticColors := make([]string, 0)
	for path, tok := range model.Tokens {
		if tok.Semantic && strings.HasPrefix(path, "semantic.color.") {
			semanticColors = append(semanticColors, path)
		}
	}
	sort.Strings(semanticColors)
	for _, theme := range model.ThemesSorted() {
		if theme == "default" {
			continue
		}
		if _, ok := model.Doc.Themes[theme]; !ok {
			continue
		}
		for _, path := range semanticColors {
			if _, ok := model.Overrides[theme][path]; !ok {
				c.rulef("style-theme", "themes.%s.overrides: missing %s", theme, path)
			}
		}
	}
}

func (c *Checker) checkStyleA11y(model *styles.Model) {
	a11y, ok := asMap(model.Doc.A11y)
	if !ok || len(a11y) == 0 {
		c.rulef("style-a11y", "contracts/_meta/_styles.yaml: a11y must be a non-empty mapping")
		return
	}
	for key := range a11y {
		switch key {
		case "$description", "target_size", "focus", "motion", "contrast":
		default:
			c.rulef("style-a11y", "a11y: unknown key %q", key)
		}
	}
	c.checkStyleTargetSize(model, a11y["target_size"])
	c.checkStyleFocus(model, a11y["focus"])
	c.checkStyleMotion(model, a11y["motion"])
	c.checkStyleContrast(model, a11y["contrast"])
}

func (c *Checker) checkStyleTargetSize(model *styles.Model, raw any) {
	value, ok := raw.(string)
	if !ok {
		c.rulef("style-a11y", "a11y.target_size: must be a token alias")
		return
	}
	path, ok := styles.Ref(value)
	if !ok {
		c.rulef("style-a11y", "a11y.target_size: must be a token alias")
		return
	}
	tok, exists := model.Tokens[path]
	if !exists || tok.Type != "dimension" {
		c.rulef("style-a11y", "a11y.target_size: %q must be a dimension token", path)
		return
	}
	resolved, err := model.Resolve(path, "")
	if err != nil {
		c.rulef("style-a11y", "a11y.target_size: %v", err)
		return
	}
	px, err := styles.ParsePx(fmt.Sprint(resolved))
	if err != nil {
		c.rulef("style-a11y", "a11y.target_size: %v", err)
		return
	}
	if px < 24 {
		c.rulef("style-a11y", "a11y.target_size: %s is below the 24px WCAG 2.2 minimum", fmt.Sprint(resolved))
	}
}

func (c *Checker) checkStyleFocus(model *styles.Model, raw any) {
	node, ok := asMap(raw)
	if !ok {
		c.rulef("style-a11y", "a11y.focus: must be a mapping")
		return
	}
	if visible, ok := node["visible"].(bool); !ok || !visible {
		c.rulef("style-a11y", "a11y.focus.visible: must be true")
	}
	for key := range node {
		switch key {
		case "$description", "visible", "ring", "width", "offset":
		default:
			c.rulef("style-a11y", "a11y.focus: unknown key %q", key)
		}
	}
	ring := c.styleDimensionOrColor(model, "a11y.focus.ring", node["ring"], true)
	if ring == "" {
		return
	}
	width := c.styleDimensionOrColor(model, "a11y.focus.width", node["width"], false)
	if width != "" {
		if px, err := styles.ParsePx(width); err == nil && px < 2 {
			c.rulef("style-a11y", "a11y.focus.width: %s is below the 2px minimum", width)
		}
	}
	offset := c.styleDimensionOrColor(model, "a11y.focus.offset", node["offset"], false)
	if offset != "" {
		if px, err := styles.ParsePx(offset); err == nil && px < 0 {
			c.rulef("style-a11y", "a11y.focus.offset: must not be negative")
		}
	}
}

func (c *Checker) checkStyleMotion(model *styles.Model, raw any) {
	node, ok := asMap(raw)
	if !ok {
		c.rulef("style-a11y", "a11y.motion: must be a mapping")
		return
	}
	if respect, ok := node["respect_reduced_motion"].(bool); !ok || !respect {
		c.rulef("style-a11y", "a11y.motion.respect_reduced_motion: must be true")
	}
	for key := range node {
		switch key {
		case "$description", "respect_reduced_motion", "reduced_duration":
		default:
			c.rulef("style-a11y", "a11y.motion: unknown key %q", key)
		}
	}
	value, ok := node["reduced_duration"].(string)
	if !ok {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: must be a token alias")
		return
	}
	path, ok := styles.Ref(value)
	if !ok {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: must be a token alias")
		return
	}
	tok, exists := model.Tokens[path]
	if !exists || tok.Type != "duration" {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: %q must be a duration token", path)
		return
	}
	resolved, err := model.Resolve(path, "")
	if err != nil {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: %v", err)
		return
	}
	ms, err := styles.ParseDurationMS(fmt.Sprint(resolved))
	if err != nil {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: %v", err)
		return
	}
	if ms != 0 {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: must resolve to 0ms, got %s", fmt.Sprint(resolved))
	}
}

func (c *Checker) checkStyleContrast(model *styles.Model, raw any) {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		c.rulef("style-contrast", "a11y.contrast: must be a non-empty list")
		return
	}
	seen := map[string]bool{}
	for i, item := range list {
		where := fmt.Sprintf("a11y.contrast[%d]", i)
		node, ok := asMap(item)
		if !ok {
			c.rulef("style-contrast", "%s: must be a mapping", where)
			continue
		}
		for key := range node {
			switch key {
			case "name", "foreground", "background", "min", "kind":
			default:
				c.rulef("style-contrast", "%s: unknown key %q", where, key)
			}
		}
		name, _ := node["name"].(string)
		if !match(styleNameRe, name) {
			c.rulef("style-contrast", "%s: invalid name %q", where, name)
		}
		if seen[name] {
			c.rulef("style-contrast", "%s: duplicate name %q", where, name)
		}
		seen[name] = true
		fgPath, fgOK := styles.Ref(node["foreground"])
		bgPath, bgOK := styles.Ref(node["background"])
		if !fgOK || !bgOK {
			c.rulef("style-contrast", "%s: foreground/background must be token aliases", where)
			continue
		}
		fgTok, fgExists := model.Tokens[fgPath]
		bgTok, bgExists := model.Tokens[bgPath]
		if !fgExists || fgTok.Type != "color" || !bgExists || bgTok.Type != "color" {
			c.rulef("style-contrast", "%s: foreground/background must reference color tokens", where)
			continue
		}
		min, ok := numberValue(node["min"])
		if !ok {
			c.rulef("style-contrast", "%s: min must be numeric", where)
			continue
		}
		kind, _ := node["kind"].(string)
		switch kind {
		case "text":
			if min < 4.5 {
				c.rulef("style-contrast", "%s: text contrast min must be >= 4.5", where)
			}
		case "ui":
			if min < 3.0 {
				c.rulef("style-contrast", "%s: ui contrast min must be >= 3.0", where)
			}
		default:
			c.rulef("style-contrast", "%s: kind must be text or ui", where)
		}
		if min <= 0 || min > 21 {
			c.rulef("style-contrast", "%s: min must be within (0, 21]", where)
		}
		for _, theme := range model.ThemesSorted() {
			fg, err := model.Color(fgPath, theme)
			if err != nil {
				c.rulef("style-contrast", "%s: theme %s foreground: %v", where, theme, err)
				continue
			}
			bg, err := model.Color(bgPath, theme)
			if err != nil {
				c.rulef("style-contrast", "%s: theme %s background: %v", where, theme, err)
				continue
			}
			ratio, err := styles.ContrastRatio(fg, bg)
			if err != nil {
				c.rulef("style-contrast", "%s: theme %s: %v", where, theme, err)
				continue
			}
			if ratio+1e-9 < min {
				c.rulef("style-contrast", "%s: theme %s ratio %.2f is below %.1f", where, theme, ratio, min)
			}
		}
	}
}

func (c *Checker) styleDimensionOrColor(model *styles.Model, where string, raw any, color bool) string {
	value, ok := raw.(string)
	if !ok {
		c.rulef("style-a11y", "%s: must be a token alias", where)
		return ""
	}
	path, ok := styles.Ref(value)
	if !ok {
		c.rulef("style-a11y", "%s: must be a token alias", where)
		return ""
	}
	tok, exists := model.Tokens[path]
	if !exists {
		c.rulef("style-a11y", "%s: unknown token %q", where, path)
		return ""
	}
	if color {
		if tok.Type != "color" {
			c.rulef("style-a11y", "%s: expected color token", where)
			return ""
		}
	} else if tok.Type != "dimension" {
		c.rulef("style-a11y", "%s: expected dimension token", where)
		return ""
	}
	resolved, err := model.Resolve(path, "")
	if err != nil {
		c.rulef("style-a11y", "%s: %v", where, err)
		return ""
	}
	return fmt.Sprint(resolved)
}

func (c *Checker) checkStyleCoverage(model *styles.Model) {
	if c.widgetRegistry == nil {
		c.loadWidgetRegistry()
	}
	recipes := model.Doc.Recipes
	names := make([]string, 0, len(c.widgetRegistry))
	for name := range c.widgetRegistry {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		widget := c.widgetRegistry[name]
		raw, ok := recipes[name]
		if !ok {
			c.rulef("style-coverage", "recipe for widget %q is missing", name)
			continue
		}
		node, ok := asMap(raw)
		if !ok {
			continue
		}
		if got, _ := node["widget"].(string); got != name {
			c.rulef("style-coverage", "recipes.%s.widget must be %q, got %q", name, name, got)
		}
		variants, _ := asMap(node["variants"])
		recipeVariants := make([]string, 0, len(variants))
		for variant := range variants {
			if !strings.HasPrefix(variant, "$") {
				recipeVariants = append(recipeVariants, variant)
			}
		}
		sort.Strings(recipeVariants)
		widgetVariants := append([]string{}, widget.Variants...)
		sort.Strings(widgetVariants)
		if strings.Join(recipeVariants, ",") != strings.Join(widgetVariants, ",") {
			c.rulef("style-coverage", "recipes.%s variants %v do not match _widgets.yaml %v", name, recipeVariants, widgetVariants)
		}
	}
	for name, raw := range recipes {
		if strings.HasPrefix(name, "$") {
			continue
		}
		node, _ := asMap(raw)
		widget, _ := node["widget"].(string)
		if widget != "" {
			if _, ok := c.widgetRegistry[widget]; !ok {
				c.rulef("style-coverage", "recipes.%s references unregistered widget %q", name, widget)
			}
		}
	}

	enums, ok := c.pageFieldWidgetEnum()
	if !ok {
		return
	}
	if len(model.Doc.FieldControls) == 0 {
		c.rulef("style-coverage", "field_controls must not be empty")
		return
	}
	mapping := map[string]string{}
	for i, item := range model.Doc.FieldControls {
		where := fmt.Sprintf("field_controls[%d]", i)
		if strings.TrimSpace(item.Widget) == "" {
			c.rulef("style-coverage", "%s: widget must not be empty", where)
			continue
		}
		if strings.TrimSpace(item.Control) == "" {
			c.rulef("style-coverage", "%s: control must not be empty", where)
			continue
		}
		if _, exists := mapping[item.Widget]; exists {
			c.rulef("style-coverage", "%s: duplicate widget %q", where, item.Widget)
		}
		mapping[item.Widget] = item.Control
	}
	for _, value := range enums {
		control, ok := mapping[value]
		if !ok {
			c.rulef("style-coverage", "field_controls is missing ui.fields[].widget %q", value)
			continue
		}
		if control == "none" {
			continue
		}
		if _, ok := model.Doc.Controls[control]; !ok {
			c.rulef("style-coverage", "field_controls.%s references unknown control %q", value, control)
		}
	}
	for key := range mapping {
		found := false
		for _, value := range enums {
			if value == key {
				found = true
				break
			}
		}
		if !found {
			c.rulef("style-coverage", "field_controls.%s is not a ui.fields[].widget enum value", key)
		}
	}
	used := map[string]bool{}
	for _, control := range mapping {
		used[control] = true
	}
	for control := range model.Doc.Controls {
		if strings.HasPrefix(control, "$") {
			continue
		}
		if !used[control] {
			c.rulef("style-coverage", "controls.%s is not referenced by field_controls", control)
		}
	}
	if _, ok := model.Doc.Controls["none"]; ok {
		c.rulef("style-coverage", "controls.none is reserved and must not be defined")
	}
}

// pageFieldWidgetEnum 从 feature.pages 的字段树提取 ui.fields[].widget 枚举。
func (c *Checker) pageFieldWidgetEnum() ([]string, bool) {
	return c.pageFieldEnum("widget")
}

// pageFieldRenderEnum 从 feature.pages 的字段树提取 ui.fields[].render 枚举。
func (c *Checker) pageFieldRenderEnum() ([]string, bool) {
	return c.pageFieldEnum("render")
}

// pageFieldEnum 从 feature.pages 的字段树提取指定字段名的枚举。
func (c *Checker) pageFieldEnum(name string) ([]string, bool) {
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		c.rulef("style-coverage", "load feature.pages schema: %v", err)
		return nil, false
	}
	var found [][]string
	var walk func([]Field)
	walk = func(fields []Field) {
		for _, field := range fields {
			if field.Name == name && len(field.Enum) > 0 {
				values := make([]string, 0, len(field.Enum))
				for _, item := range field.Enum {
					values = append(values, fmt.Sprint(item))
				}
				found = append(found, values)
			}
			walk(field.Fields)
			walk(field.ItemFields)
		}
	}
	walk(schema.Fields)
	if len(found) != 1 {
		c.rulef("style-coverage", "feature.pages: expected exactly one %s enum, found %d", name, len(found))
		return nil, false
	}
	return found[0], true
}

func styleStringList(raw any) ([]string, bool) {
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func numberValue(raw any) (float64, bool) {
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

// checkStyleSelection 校验 feature.styles 采用清单：只引用 _meta/_styles.yaml 的已定义项。
func (c *Checker) checkStyleSelection() {
	path := filepath.Join(c.root, "contracts/features/styles.yaml")
	if _, err := os.Stat(path); err != nil {
		return
	}
	schema, err := c.loadSchemaByType("feature.styles")
	if err != nil {
		c.rulef("schema.load", "feature.styles: %v", err)
		return
	}
	c.checkRules(schema)
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("style-select-source", "contracts/features/styles.yaml: %v", err)
		return
	}
	if id, _ := doc["id"].(string); id != "feature.styles" {
		c.rulef("style-select-source", "contracts/features/styles.yaml: id must be feature.styles, got %q", id)
	}
	if src, _ := doc["source"].(string); src != "contracts/_meta/_styles.yaml" {
		c.rulef("style-select-source", "contracts/features/styles.yaml: source must be contracts/_meta/_styles.yaml, got %q", src)
	}
	stylesDoc, err := styles.Load(filepath.Join(c.root, "contracts/_meta/_styles.yaml"))
	if err != nil {
		c.rulef("style-select-source", "contracts/features/styles.yaml: load _meta/_styles.yaml: %v", err)
		return
	}
	model, _ := styles.Build(stylesDoc)

	themes := stringSet(asList(doc["themes"]))
	defaultTheme, _ := stylesDoc.Themes["default"].(string)
	if defaultTheme != "" && !themes[defaultTheme] {
		c.rulef("style-select-source", "contracts/features/styles.yaml: themes must include default theme %q", defaultTheme)
	}
	for theme := range themes {
		if _, ok := stylesDoc.Themes[theme]; !ok {
			c.rulef("style-select-source", "contracts/features/styles.yaml: theme %q is not defined in _meta/_styles.yaml", theme)
		}
	}

	tokenDoc := asMapValue(doc["tokens"])
	primitives := stringSet(asList(tokenDoc["primitives"]))
	semantic := stringSet(asList(tokenDoc["semantic"]))
	for tokenPath := range primitives {
		tok, ok := model.Tokens[tokenPath]
		if !ok {
			c.rulef("style-select-exists", "contracts/features/styles.yaml: primitive token %q is not defined in _meta/_styles.yaml", tokenPath)
			continue
		}
		if tok.Semantic {
			c.rulef("style-select-exists", "contracts/features/styles.yaml: %q is a semantic token, not a primitive", tokenPath)
		}
	}
	for tokenPath := range semantic {
		tok, ok := model.Tokens[tokenPath]
		if !ok {
			c.rulef("style-select-exists", "contracts/features/styles.yaml: semantic token %q is not defined in _meta/_styles.yaml", tokenPath)
			continue
		}
		if !tok.Semantic {
			c.rulef("style-select-exists", "contracts/features/styles.yaml: %q is a primitive token, not semantic", tokenPath)
		}
	}

	widgetDoc, err := loadYAML(filepath.Join(c.root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		c.rulef("style-select-exists", "contracts/features/styles.yaml: load _meta/_widgets.yaml: %v", err)
	} else {
		widgets := map[string]bool{}
		for _, rawGroup := range asList(widgetDoc["groups"]) {
			group, _ := asMap(rawGroup)
			for _, raw := range asList(group["widgets"]) {
				m, _ := asMap(raw)
				if name, _ := m["name"].(string); name != "" {
					widgets[name] = true
				}
			}
		}
		for widget := range stringSet(asList(doc["widgets"])) {
			if !widgets[widget] {
				c.rulef("style-select-exists", "contracts/features/styles.yaml: widget %q is not defined in _meta/_widgets.yaml", widget)
			}
		}
	}

	checkKeys := func(field string, defined map[string]any) {
		for name := range stringSet(asList(doc[field])) {
			if _, ok := defined[name]; !ok {
				c.rulef("style-select-exists", "contracts/features/styles.yaml: %s %q is not defined in _meta/_styles.yaml", field, name)
			}
		}
	}
	checkKeys("controls", stylesDoc.Controls)
	checkKeys("field_renders", stylesDoc.FieldRenders)
	checkKeys("text_styles", stylesDoc.TextStyles)

	baseline := []string{
		"semantic.color.surface.canvas",
		"semantic.color.text.default",
		"font.family.sans",
		"font.leading.normal",
		"semantic.color.selection.bg",
		"semantic.color.selection.fg",
		"semantic.color.focus.ring",
		"focus.width",
		"focus.offset",
		"semantic.color.border.default",
		"semantic.color.overlay.scrim",
	}
	for _, tokenPath := range baseline {
		if !primitives[tokenPath] && !semantic[tokenPath] {
			c.rulef("style-select-baseline", "contracts/features/styles.yaml: %q is required by generated base CSS and must be declared", tokenPath)
		}
	}

	// 采用闭包：已选 recipe/control/render/text_style/a11y/baseline 实际引用到的 token。
	closure := map[string]bool{}
	var collect func(any)
	collect = func(v any) {
		switch x := v.(type) {
		case string:
			target, ok := styles.Ref(x)
			if !ok || closure[target] {
				return
			}
			closure[target] = true
			if tok, ok := model.Tokens[target]; ok {
				collect(tok.Value)
			}
		case map[string]any:
			for _, child := range x {
				collect(child)
			}
		case []any:
			for _, child := range x {
				collect(child)
			}
		}
	}
	for widget := range stringSet(asList(doc["widgets"])) {
		collect(stylesDoc.Recipes[widget])
	}
	for control := range stringSet(asList(doc["controls"])) {
		collect(stylesDoc.Controls[control])
	}
	for render := range stringSet(asList(doc["field_renders"])) {
		collect(stylesDoc.FieldRenders[render])
	}
	for style := range stringSet(asList(doc["text_styles"])) {
		collect(stylesDoc.TextStyles[style])
	}
	collect(stylesDoc.A11y)
	// 主题覆盖只对已采用的 semantic 键生效；其值引用也是 primitive 的消费方。
	for theme := range themes {
		node, ok := asMap(stylesDoc.Themes[theme])
		if !ok {
			continue
		}
		overrides, ok := asMap(node["overrides"])
		if !ok {
			continue
		}
		for key, value := range overrides {
			if semantic[key] {
				collect(value)
			}
		}
	}
	for _, tokenPath := range baseline {
		closure[tokenPath] = true
		if tok, ok := model.Tokens[tokenPath]; ok {
			collect(tok.Value)
		}
	}
	for tokenPath := range semantic {
		if !closure[tokenPath] {
			c.rulef("style-select-unused", "contracts/features/styles.yaml: semantic token %q is not consumed by any selected recipe/control/render/text_style/a11y/baseline", tokenPath)
		}
	}
	for tokenPath := range primitives {
		if strings.HasPrefix(tokenPath, "color.") && !closure[tokenPath] {
			c.rulef("style-select-unused", "contracts/features/styles.yaml: primitive color token %q is not consumed by any selected semantic token", tokenPath)
		}
	}
	c.checkStyleClosure(doc, stylesDoc)
}

// checkStyleClosure 校验页面实际使用的 widget/control/render 已被采用清单覆盖。
func (c *Checker) checkStyleClosure(doc map[string]any, stylesDoc *styles.Doc) {
	pages, _ := filepath.Glob(filepath.Join(c.root, "contracts/features/pages/*.yaml"))
	if len(pages) == 0 {
		return
	}
	selectedWidgets := stringSet(asList(doc["widgets"]))
	selectedControls := stringSet(asList(doc["controls"]))
	selectedRenders := stringSet(asList(doc["field_renders"]))
	controlFor := map[string]string{}
	for _, mapping := range stylesDoc.FieldControls {
		controlFor[mapping.Widget] = mapping.Control
	}
	for _, pagePath := range pages {
		page, err := loadYAML(pagePath)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(c.root, pagePath)
		if err != nil {
			rel = pagePath
		}
		ui, _ := asMap(page["ui"])
		if ui == nil {
			continue
		}
		for _, raw := range asList(ui["widgets"]) {
			widget, _ := asMap(raw)
			name, _ := widget["widget"].(string)
			if name != "" && !selectedWidgets[name] {
				c.rulef("style-select-closure", "%s: widget %q is used by page but not declared in feature.styles.widgets", rel, name)
			}
		}
		for _, raw := range asList(ui["fields"]) {
			field, _ := asMap(raw)
			if widgetName, _ := field["widget"].(string); widgetName != "" {
				control, ok := controlFor[widgetName]
				if !ok {
					c.rulef("style-select-closure", "%s: field widget %q has no field_controls mapping", rel, widgetName)
				} else if control != "none" && !selectedControls[control] {
					c.rulef("style-select-closure", "%s: control %q is used by field %q but not declared in feature.styles.controls", rel, control, widgetName)
				}
			}
			if render, _ := field["render"].(string); render != "" && !selectedRenders[render] {
				c.rulef("style-select-closure", "%s: render %q is used by page but not declared in feature.styles.field_renders", rel, render)
			}
		}
	}
}
