// styles.go 校验 _meta/_styles.yaml：基础值、换色方案、引用、主题、配方、覆盖率与无障碍。
package check

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

var styleNameRe = `^[a-z0-9]([a-z0-9_-]*[a-z0-9])?$`
var styleCSSPropertyRe = regexp.MustCompile(`^-?[a-zA-Z][a-zA-Z0-9-]*$`)

// stylePartSelectorRe 限制 part 选择器为简单后代选择器，禁止逃逸到嵌套规则或样式注入。
var stylePartSelectorRe = regexp.MustCompile(`^[a-z0-9*\[](?:[a-z0-9* >+~.,:="#'\[\]\-_])*$`)
var styleCSSVarRe = regexp.MustCompile(`var\((--[a-z0-9-]+)\)`)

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
	if strings.TrimSpace(doc.Summary) == "" {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: summary must not be empty")
	}
	if len(doc.Sources) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: sources must not be empty")
	}
	roles, _ := asMap(doc.Semantics["color"])
	if len(doc.Primitives) == 0 || len(roles) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: primitives/semantics.color must not be empty")
	}
	if len(doc.Brands) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: brands must not be empty")
	}
	if len(doc.Vocabulary.Properties) == 0 || len(doc.Vocabulary.States) == 0 || len(doc.Vocabulary.DefaultRequiredStates) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: vocabularies.properties/states/default_required_states must not be empty")
	}
	if len(doc.Widgets) == 0 || len(doc.Typography) == 0 || len(doc.Commons.Controls) == 0 || len(doc.Commons.Renders) == 0 {
		c.rulef("style-registry", "contracts/_meta/_styles.yaml: widgets and semantics.typography/commons.controls/commons.renders must not be empty")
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
	c.checkStyleVocabulary(model)
	c.checkStyleText(model)
	c.checkStyleControls(model)
	c.checkStyleFieldRenders(model)
	c.checkStyleWidgets(model)
	c.checkStyleWidgetSizes(model)
	c.checkStyleThemes(model)
	c.checkStyleSemantic(model)
	c.checkStyleBrand(model)
	c.checkStyleA11y(model)
	c.checkStyleCoverage(model)
	c.checkStyleRoleUsage(model)
}

// reportStyleIssue 把解析期问题映射到字面量规则 ID，保证 gen_rule_ids 可扫描。
func (c *Checker) reportStyleIssue(issue styles.Issue) {
	switch issue.Rule {
	case "style-primitives":
		c.rulef("style-primitives", "%s: %s", issue.Path, issue.Message)
	case "style-brand":
		c.rulef("style-brand", "%s: %s", issue.Path, issue.Message)
	case "style-ref":
		c.rulef("style-ref", "%s: %s", issue.Path, issue.Message)
	case "style-theme":
		c.rulef("style-theme", "%s: %s", issue.Path, issue.Message)
	default:
		c.rulef("style-registry", "%s: %s", issue.Path, issue.Message)
	}
}

func (c *Checker) checkStyleVocabulary(model *styles.Model) {
	vocab := model.Doc.Vocabulary
	if len(vocab.Properties) == 0 {
		c.rulef("style-vocabularies", "vocabularies.properties must not be empty")
	}
	if len(vocab.States) == 0 {
		c.rulef("style-vocabularies", "vocabularies.states must not be empty")
	}
	for name, prop := range vocab.Properties {
		if !match(styleNameRe, name) {
			c.rulef("style-vocabularies", "properties.%s: invalid name", name)
		}
		if strings.TrimSpace(prop.CSS) == "" {
			c.rulef("style-vocabularies", "properties.%s: missing css", name)
		} else if !styleCSSPropertyRe.MatchString(prop.CSS) {
			c.rulef("style-vocabularies", "properties.%s: css must be a single CSS property name, got %q", name, prop.CSS)
		}
		switch prop.Kind {
		case "", "color", "dimension", "number", "duration", "cubicBezier", "fontFamily", "fontWeight", "shadow", "strokeStyle", "ratio", "keyword":
		default:
			c.rulef("style-vocabularies", "properties.%s: unknown kind %q", name, prop.Kind)
		}
		if len(prop.Keywords) > 0 && len(prop.Values) > 0 {
			c.rulef("style-vocabularies", "properties.%s: keywords and values are mutually exclusive", name)
		}
		seen := map[string]bool{}
		for _, keyword := range prop.Keywords {
			if seen[keyword] {
				c.rulef("style-vocabularies", "properties.%s: duplicate keyword %q", name, keyword)
			}
			seen[keyword] = true
			if styleCSSValueUnsafe(keyword) {
				c.rulef("style-vocabularies", "properties.%s: keyword %q must not contain ; { } @ or newlines", name, keyword)
			}
		}
		for key, value := range prop.Values {
			if styleCSSValueUnsafe(value) {
				c.rulef("style-vocabularies", "properties.%s.values.%s: value must not contain ; { } @ or newlines", name, key)
			}
		}
	}
	allowedVars := map[string]bool{}
	for path := range model.Values {
		if !styleInternalRef(path) {
			continue
		}
		allowedVars[styles.CSSVar(path)] = true
	}
	for name, prop := range vocab.Properties {
		for key, value := range prop.Values {
			for _, match := range styleCSSVarRe.FindAllStringSubmatch(value, -1) {
				if !allowedVars[match[1]] {
					c.rulef("style-vocabularies", "properties.%s.values.%s: unknown CSS variable %q", name, key, match[1])
				}
			}
		}
	}
	for name, state := range vocab.States {
		if !match(styleNameRe, name) {
			c.rulef("style-vocabularies", "states.%s: invalid name", name)
		}
		if !styleStateSelectorValid(state.Selector) {
			c.rulef("style-vocabularies", "states.%s: selector must be a simple selector list containing {base} and no other {} ; @", name)
		}
	}
	if len(vocab.DefaultRequiredStates) == 0 {
		c.rulef("style-vocabularies", "default_required_states must not be empty")
	}
	for _, name := range vocab.DefaultRequiredStates {
		if _, ok := vocab.States[name]; !ok {
			c.rulef("style-vocabularies", "default_required_states references unknown state %q", name)
		}
	}
}

// styleCSSValueUnsafe 拦截会提前结束声明或跳出规则块的 CSS 值片段。
func styleCSSValueUnsafe(value string) bool {
	return strings.ContainsAny(value, ";{}@\n\r")
}

// styleStateSelectorValid 允许 {base} 占位符，但禁止在占位符之外注入规则块。
func styleStateSelectorValid(selector string) bool {
	if !strings.Contains(selector, "{base}") {
		return false
	}
	replaced := strings.ReplaceAll(selector, "{base}", "a")
	if strings.ContainsAny(replaced, "{};@\n\r") {
		return false
	}
	return stylePartSelectorRe.MatchString(replaced)
}

func stylePropertyAcceptsKeyword(prop styles.Property, value string) bool {
	if _, ok := prop.Values[value]; ok {
		return true
	}
	for _, keyword := range prop.Keywords {
		if keyword == value {
			return true
		}
	}
	return false
}

func (c *Checker) checkStyleText(model *styles.Model) {
	entries := model.Doc.Typography
	if len(entries) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: semantics.typography must not be empty")
		return
	}
	for name, raw := range entries {
		if strings.HasPrefix(name, "$") {
			continue
		}
		where := "semantics.typography." + name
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
			prop, ok := model.Doc.Vocabulary.Properties[key]
			if !ok || !prop.Text {
				c.rulef("style-recipe", "%s: unknown text property %q", where, key)
				continue
			}
			c.checkStyleProps(model, where, map[string]any{key: value})
			if path, ok := styles.Ref(value); ok && !strings.HasPrefix(path, "semantics.text.") && !strings.HasPrefix(path, "primitives.font.") {
				c.rulef("style-semantics", "%s.%s: typography values must reference semantics.text.* or primitives.font.*, got %q", where, key, path)
			}
		}
	}
}

func (c *Checker) checkStyleControls(model *styles.Model) {
	controls := model.Doc.Commons.Controls
	if len(controls) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: commons.controls must not be empty")
		return
	}
	for name, raw := range controls {
		if strings.HasPrefix(name, "$") {
			continue
		}
		if !match(styleNameRe, name) {
			c.rulef("style-recipe", "commons.controls.%s: invalid control name", name)
		}
		where := "commons.controls." + name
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
			case "$description", "applies_to", "base", "focus", "disabled", "states", "required_states", "parts":
			default:
				c.rulef("style-recipe", "%s: unknown key %q", where, key)
			}
		}
		appliesTo, ok := styleStringList(node["applies_to"])
		if !ok || len(appliesTo) == 0 {
			c.rulef("style-recipe", "%s: missing applies_to", where)
		}
		required, ok := styleStringList(node["required_states"])
		if !ok || len(required) == 0 {
			c.rulef("style-recipe", "%s: missing required_states", where)
		}
		seenStates := map[string]bool{}
		for _, state := range required {
			if _, ok := model.Doc.Vocabulary.States[state]; !ok {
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
		if _, ok := node["parts"]; ok {
			c.checkStyleParts(model, where, node)
		}
		for _, shared := range []string{"focus", "disabled", "loading"} {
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
	renders := model.Doc.Commons.Renders
	if len(renders) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: commons.renders must not be empty")
		return
	}
	for name, raw := range renders {
		if strings.HasPrefix(name, "$") {
			continue
		}
		where := "commons.renders." + name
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
			c.rulef("style-coverage", "renders is missing ui.fields[].render %q", value)
		}
	}
	for name := range renders {
		if strings.HasPrefix(name, "$") {
			continue
		}
		found := false
		for _, value := range enums {
			if value == name {
				found = true
				break
			}
		}
		if !found {
			c.rulef("style-coverage", "commons.renders.%s is not a ui.fields[].render enum value", name)
		}
	}
}

// checkWidgetRecipeGroups 要求 _styles.widgets 的分组与成员和 _widgets.groups 一一对应。
func (c *Checker) checkWidgetRecipeGroups(model *styles.Model) {
	groups := model.Doc.WidgetGroups()
	if got, want := strings.Join(model.Doc.WidgetGroupOrder, ","), strings.Join(widgetGroupOrder, ","); got != want {
		c.rulef("style-coverage", "widgets group order [%s] must match _widgets.groups [%s]", got, want)
	}
	for _, group := range widgetGroupOrder {
		if got, want := strings.Join(model.Doc.WidgetOrder[group], ","), strings.Join(c.widgetMembers[group], ","); got != want {
			c.rulef("style-coverage", "widgets.%s order [%s] must match _widgets.groups [%s]", group, got, want)
		}
	}
	expected := map[string]bool{}
	for _, group := range widgetGroupOrder {
		expected[group] = true
		items, ok := groups[group]
		if !ok {
			c.rulef("style-coverage", "widgets.%s: group is missing", group)
			continue
		}
		if len(items) == 0 {
			c.rulef("style-coverage", "widgets.%s: group must not be empty", group)
		}
	}
	for group := range groups {
		if !expected[group] {
			c.rulef("style-coverage", "widgets.%s: unknown group", group)
		}
	}
	for name, group := range c.widgetGroup {
		items, ok := groups[group]
		if !ok {
			continue
		}
		if _, ok := items[name]; !ok {
			c.rulef("style-coverage", "widgets.%s.%s: recipe is missing", group, name)
		}
	}
	for group, items := range groups {
		for name := range items {
			expectedGroup, ok := c.widgetGroup[name]
			if !ok {
				c.rulef("style-coverage", "widgets.%s.%s: widget is not registered in _widgets.yaml", group, name)
				continue
			}
			if expectedGroup != group {
				c.rulef("style-coverage", "widgets.%s.%s: widget belongs to group %q", group, name, expectedGroup)
			}
		}
	}
}

func (c *Checker) checkStyleWidgets(model *styles.Model) {
	if c.widgetRegistry == nil {
		c.loadWidgetRegistry()
	}
	if c.widgetRegistryErr {
		return
	}
	c.checkWidgetRecipeGroups(model)
	widgetRecipes := model.Doc.WidgetRecipes()
	if len(widgetRecipes) == 0 {
		c.rulef("style-recipe", "contracts/_meta/_styles.yaml: widgets must not be empty")
		return
	}
	for name, raw := range widgetRecipes {
		group := c.widgetGroup[name]
		where := "widgets." + group + "." + name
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
		} else if widget != name {
			c.rulef("style-recipe", "%s.widget must be %q, got %q", where, name, widget)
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
			required = append([]string{}, model.Doc.Vocabulary.DefaultRequiredStates...)
		}
		seenStates := map[string]bool{}
		for _, state := range required {
			if _, ok := model.Doc.Vocabulary.States[state]; !ok {
				c.rulef("style-recipe", "%s: unknown required state %q", where, state)
			}
			if seenStates[state] {
				c.rulef("style-recipe", "%s: duplicate required state %q", where, state)
			}
			seenStates[state] = true
		}
		for key := range node {
			switch key {
			case "$description", "widget", "interactive", "required_states", "base", "focus", "disabled", "loading", "sizes", "responsive", "variants", "parts":
			default:
				c.rulef("style-recipe", "%s: unknown key %q", where, key)
			}
		}
		if base, ok := node["base"]; ok {
			m, ok := asMap(base)
			if !ok {
				c.rulef("style-recipe", "%s: base must be a mapping", where)
			} else {
				if desc, _ := m["$description"].(string); strings.TrimSpace(desc) == "" {
					c.rulef("style-recipe", "%s.base: missing $description", where)
				}
				c.checkStyleProps(model, where+".base", m)
			}
		}
		for _, shared := range []string{"focus", "disabled", "loading"} {
			if raw, ok := node[shared]; ok {
				m, ok := asMap(raw)
				if !ok {
					c.rulef("style-recipe", "%s: %s must be a mapping", where, shared)
					continue
				}
				c.checkStyleProps(model, where+"."+shared, m)
			}
		}
		if raw, ok := node["responsive"]; ok {
			resp, ok := asMap(raw)
			if !ok {
				c.rulef("style-recipe", "%s: responsive must be a mapping", where)
			} else {
				for breakpoint, rawProps := range resp {
					if strings.HasPrefix(breakpoint, "$") {
						continue
					}
					if _, ok := model.Values["semantics.breakpoint."+breakpoint]; !ok {
						c.rulef("style-recipe", "%s.responsive.%s: unknown breakpoint", where, breakpoint)
						continue
					}
					if props, ok := asMap(rawProps); ok {
						c.checkStyleProps(model, where+".responsive."+breakpoint, props)
					} else {
						c.rulef("style-recipe", "%s.responsive.%s: must be a mapping", where, breakpoint)
					}
				}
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
			properties, hasProperties := asMap(vnode["properties"])
			if !hasProperties {
				c.rulef("style-variant", "%s: missing properties mapping", vwhere)
			} else {
				c.checkStyleProps(model, vwhere+".properties", properties)
			}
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
			if parts, ok := asMap(node["parts"]); ok && styleStateInParts(parts, state) {
				continue
			}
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
			case "loading":
				if _, ok := node["loading"]; ok {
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
			case "$description", "selector", "base", "states", "sizes":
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
		sizes, hasSizes := asMap(pnode["sizes"])
		if !hasBase && !hasStates && !hasSizes {
			c.rulef("style-part", "%s: must declare base, states or sizes", pwhere)
		}
		for size, rawSize := range sizes {
			if strings.HasPrefix(size, "$") {
				continue
			}
			if !match(styleNameRe, size) {
				c.rulef("style-part", "%s.sizes.%s: invalid size name", pwhere, size)
				continue
			}
			snode, ok := asMap(rawSize)
			if !ok {
				c.rulef("style-part", "%s.sizes.%s: must be a mapping", pwhere, size)
				continue
			}
			c.checkStyleProps(model, pwhere+".sizes."+size, snode)
		}
		for state, rawState := range states {
			if strings.HasPrefix(state, "$") {
				continue
			}
			if _, ok := model.Doc.Vocabulary.States[state]; !ok {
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
		if _, ok := model.Doc.Vocabulary.States[state]; !ok {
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
		prop, declared := model.Doc.Vocabulary.Properties[key]
		if !declared {
			c.rulef("style-recipe", "%s: property %q is not declared in vocabularies.properties", where, key)
			continue
		}
		value, ok := raw.(string)
		if !ok || strings.TrimSpace(value) == "" {
			c.rulef("style-recipe", "%s.%s: value must be a non-empty string", where, key)
			continue
		}
		if stylePropertyAcceptsKeyword(prop, value) {
			continue
		}
		if len(prop.Keywords) > 0 || len(prop.Values) > 0 {
			if _, ok := styles.Ref(value); !ok {
				c.rulef("style-recipe", "%s.%s: %q is not allowed for %s", where, key, value, key)
				continue
			}
		}
		path, ok := styles.Ref(value)
		if !ok {
			c.rulef("style-recipe", "%s.%s: value must be a value alias like {space.2}", where, key)
			continue
		}
		if prop.Kind == "keyword" {
			c.rulef("style-recipe", "%s.%s: keyword property must use a declared keyword, got %q", where, key, value)
			continue
		}
		typ, exists := model.ValueType(path)
		if !exists {
			c.rulef("style-ref", "%s.%s: unknown value %q", where, key, path)
			continue
		}
		if !styleInternalRef(path) {
			c.rulef("style-ref", "%s.%s: recipe values must reference semantics.*, primitives.* or brands.*, got %q", where, key, path)
			continue
		}
		if prop.Kind == "color" {
			if !styleColorRef(path) || typ != "color" {
				c.rulef("style-ref", "%s.%s: color property must reference a color role or color primitive, got %q", where, key, path)
			}
			continue
		}
		if prop.Kind != "" && typ != prop.Kind {
			c.rulef("style-ref", "%s.%s: expected %s value, got %s", where, key, prop.Kind, typ)
		}
		if _, err := model.Resolve(path, ""); err != nil {
			c.rulef("style-ref", "%s.%s: %v", where, key, err)
		}
	}
}

func (c *Checker) checkStyleWidgetSizes(model *styles.Model) {
	for name, raw := range model.Doc.WidgetRecipes() {
		node, ok := asMap(raw)
		if !ok {
			continue
		}
		widgetSizes := nonMetaKeySet(asMapValue(node["sizes"]))
		partSizes := map[string]bool{}
		for _, rawPart := range asMapValue(node["parts"]) {
			for size := range nonMetaKeySet(asMapValue(asMapValue(rawPart)["sizes"])) {
				partSizes[size] = true
			}
		}
		spec, ok := c.widgetRegistry[name]
		if !ok {
			continue
		}
		var sizeProp, densityProp *widgetPropSpec
		for i := range spec.Props {
			switch spec.Props[i].Name {
			case "size":
				sizeProp = &spec.Props[i]
			case "density":
				densityProp = &spec.Props[i]
			}
		}
		if sizeProp == nil && len(widgetSizes) > 0 {
			c.rulef("style-recipe", "widget %s: recipe.sizes requires a size prop", name)
		}
		if sizeProp != nil && len(widgetSizes) == 0 {
			c.rulef("style-recipe", "widget %s: props.size.enum requires recipe.sizes", name)
		}
		if densityProp == nil && len(partSizes) > 0 {
			c.rulef("style-recipe", "widget %s: part sizes require a density prop", name)
		}
		if densityProp != nil && len(partSizes) == 0 {
			c.rulef("style-recipe", "widget %s: props.density.enum requires a part with sizes", name)
		}
		if sizeProp != nil && len(widgetSizes) > 0 {
			c.checkStyleSizeEnum(name, "size", sizeProp.Enum, widgetSizes)
		}
		if densityProp != nil && len(partSizes) > 0 {
			c.checkStyleSizeEnum(name, "density", densityProp.Enum, partSizes)
		}
	}
}

// checkStyleSizeEnum 双向校验 props 枚举与 recipe/part 尺寸集合。
func (c *Checker) checkStyleSizeEnum(widget, propName string, enum []string, sizes map[string]bool) {
	propSizes := map[string]bool{}
	for _, value := range enum {
		propSizes[value] = true
	}
	for size := range sizes {
		if !propSizes[size] {
			c.rulef("style-recipe", "widget %s: recipe size %q is missing from props.%s.enum", widget, size, propName)
		}
	}
	for size := range propSizes {
		if !sizes[size] {
			c.rulef("style-recipe", "widget %s: props.%s.enum %q is missing from recipe sizes", widget, propName, size)
		}
	}
}

// nonMetaKeySet 提取映射中除 $description 之外的键。
func nonMetaKeySet(m map[string]any) map[string]bool {
	out := map[string]bool{}
	for key := range m {
		if !strings.HasPrefix(key, "$") {
			out[key] = true
		}
	}
	return out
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
		if _, ok := model.ColorSchemes[theme]; !ok {
			c.rulef("style-theme", "themes.%s.color_scheme: must be light or dark", theme)
		}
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
				c.rulef("style-theme", "themes.%s.semantics_overrides.%s: invalid alias", theme, path)
				continue
			}
			if _, err := model.Resolve(target, ""); err != nil {
				c.rulef("style-ref", "themes.%s.semantics_overrides.%s: %v", theme, path, err)
			}
		}
	}
	// 非默认主题必须完整覆盖 semantics.color.*，避免漏项时静默回退到基线值。
	// 默认主题的取值就是语义角色基线，写覆盖表只会制造第二份真相，因此不要求。
	roleColors := make([]string, 0)
	for path, value := range model.Values {
		if value.Role && strings.HasPrefix(path, "semantics.color.") && !model.BrandDerived(path) {
			roleColors = append(roleColors, path)
		}
	}
	sort.Strings(roleColors)
	for _, theme := range model.ThemesSorted() {
		if theme == "default" || theme == model.DefaultTheme {
			continue
		}
		if _, ok := model.Doc.Themes[theme]; !ok {
			continue
		}
		for _, path := range roleColors {
			if _, ok := model.Overrides[theme][path]; !ok {
				c.rulef("style-theme", "themes.%s.semantics_overrides: missing %s", theme, path)
			}
		}
	}
}

// styleInternalRef 判断路径是否属于契约内部层（semantics/primitives/brands/themes）。
func styleInternalRef(path string) bool {
	for _, prefix := range []string{"semantics.", "primitives.", "brand."} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// styleColorRef 判断路径是否是颜色角色、颜色原始值或品牌颜色。
func styleColorRef(path string) bool {
	return strings.HasPrefix(path, "semantics.color.") ||
		strings.HasPrefix(path, "primitives.color.") ||
		strings.HasPrefix(path, "brand.")
}

// styleSemanticTargetPrefix 把语义角色映射到它允许引用的原始值前缀。
// 语义角色只允许引用 primitives.*（根值）或 semantics.text.*（排版组合）。
func styleSemanticTargetPrefix(path string) string {
	switch {
	case strings.HasPrefix(path, "semantics.space."):
		return "primitives.space."
	case strings.HasPrefix(path, "semantics.breakpoint."):
		return "primitives.breakpoint."
	case strings.HasPrefix(path, "semantics.radius."):
		return "primitives.radius."
	case strings.HasPrefix(path, "semantics.border.width."):
		return "primitives.border.width."
	case strings.HasPrefix(path, "semantics.border.style."):
		return "primitives.border.style."
	case strings.HasPrefix(path, "semantics.focus."):
		return "primitives.focus."
	case strings.HasPrefix(path, "semantics.motion."):
		if strings.HasSuffix(path, ".easing") {
			return "primitives.motion.easing."
		}
		return "primitives.motion.duration."
	case strings.HasPrefix(path, "semantics.opacity."):
		return "primitives.opacity."
	case strings.HasPrefix(path, "semantics.ratio."):
		return "primitives.ratio."
	case strings.HasPrefix(path, "semantics.elevation."):
		return "primitives.shadow."
	case strings.HasPrefix(path, "semantics.control.height."):
		return "primitives.size.control."
	case strings.HasPrefix(path, "semantics.container."):
		return "primitives.size.container."
	case strings.HasPrefix(path, "semantics.select."):
		return "primitives.size.select."
	case strings.HasPrefix(path, "semantics.textarea."):
		return "primitives.size.textarea."
	case strings.HasPrefix(path, "semantics.icon."):
		return "primitives.size.icon."
	case strings.HasPrefix(path, "semantics.avatar."):
		return "primitives.size.avatar."
	case strings.HasPrefix(path, "semantics.row."):
		return "primitives.size.row."
	case strings.HasPrefix(path, "semantics.chart."):
		return "primitives.size.chart."
	case strings.HasPrefix(path, "semantics.skeleton."):
		return "primitives.size.skeleton."
	case strings.HasPrefix(path, "semantics.layout."):
		return "primitives.size."
	case strings.HasPrefix(path, "semantics.target.size."):
		return "primitives.size.target."
	case strings.HasPrefix(path, "semantics.switch."):
		return "primitives.size.switch."
	case strings.HasPrefix(path, "semantics.grid."):
		return "primitives.size.grid."
	case strings.HasPrefix(path, "semantics.size."):
		return "primitives.size."
	case strings.HasPrefix(path, "semantics.layer."):
		return "primitives.z."
	case strings.HasPrefix(path, "semantics.text.family."):
		return "primitives.font.family."
	case strings.HasPrefix(path, "semantics.text.size."):
		return "primitives.font.size."
	case strings.HasPrefix(path, "semantics.text.weight."):
		return "primitives.font.weight."
	case strings.HasPrefix(path, "semantics.text.leading."):
		return "primitives.font.leading."
	case strings.HasPrefix(path, "semantics.text.tracking."):
		return "primitives.font.tracking."
	case strings.HasPrefix(path, "semantics.text.measure"):
		return "primitives.size.measure"
	}
	return ""
}

func (c *Checker) checkStyleSemantic(model *styles.Model) {
	for path, value := range model.Values {
		if !strings.HasPrefix(path, "semantics.") || !value.Role {
			continue
		}
		target, ok := styles.Ref(value.Value)
		if !ok {
			c.rulef("style-semantics", "%s: semantics role must be an alias", path)
			continue
		}
		group := strings.Split(strings.TrimPrefix(path, "semantics."), ".")[0]
		if group == "color" {
			if strings.HasPrefix(target, "brand.") {
				if !styleBrandVirtualRef(target) {
					c.rulef("style-semantics", "%s: brand reference must be brand.<slot>.<virtual-stop>, got %q", path, target)
				}
				continue
			}
			if !strings.HasPrefix(target, "primitives.color.") {
				c.rulef("style-semantics", "%s: must reference primitives.color.* or brand.*, got %q", path, target)
			}
			continue
		}
		if strings.HasPrefix(path, "semantics.typography.") {
			if !strings.HasPrefix(target, "semantics.text.") && !strings.HasPrefix(target, "primitives.font.") {
				c.rulef("style-semantics", "%s: typography composite must reference semantics.text.* or primitives.font.*, got %q", path, target)
			}
			continue
		}
		expected := styleSemanticTargetPrefix(path)
		if expected == "" {
			c.rulef("style-semantics", "%s: semantics role group has no declared primitive mapping", path)
			continue
		}
		if !strings.HasPrefix(target, expected) {
			c.rulef("style-semantics", "%s: must reference %s*, got %q", path, expected, target)
		}
	}
	for theme, overrides := range model.Overrides {
		for path, alias := range overrides {
			if model.BrandDerived(path) {
				c.rulef("style-semantics", "themes.%s.semantics_overrides.%s: brand-derived role must use brand_stops, not a theme override", theme, path)
				continue
			}
			target, ok := styles.Ref(alias)
			if !ok || !strings.HasPrefix(target, "primitives.color.") {
				c.rulef("style-semantics", "themes.%s.semantics_overrides.%s: must reference primitives.color.*", theme, path)
			}
		}
	}
}

// styleBrandVirtualRef 限制品牌引用为 brand.<slot>.<虚拟档位>，避免绕过主题换档直接钉死 ramp 档位。
func styleBrandVirtualRef(target string) bool {
	parts := strings.Split(target, ".")
	if len(parts) != 3 {
		return false
	}
	switch parts[1] {
	case "primary", "secondary", "accent":
	default:
		return false
	}
	switch parts[2] {
	case "on", "on-hover", "on-active", "soft", "soft_fg", "solid", "hover", "active", "border", "focus":
		return true
	}
	return false
}

func (c *Checker) checkStyleBrand(model *styles.Model) {
	if model.DefaultBrand == "" {
		return
	}
	if _, ok := model.Brands[model.DefaultBrand]; !ok {
		c.rulef("style-brand", "brands.default: points to unknown brand %q", model.DefaultBrand)
		return
	}
	for _, theme := range model.ThemesSorted() {
		stops := model.BrandStops[theme]
		if stops == nil {
			c.rulef("style-brand", "themes.%s.brand_stops: missing", theme)
			continue
		}
		for _, brand := range model.BrandNames {
			slots := map[string]styles.BrandSlot{
				"primary":   model.Brands[brand].Primary,
				"secondary": model.Brands[brand].Secondary,
				"accent":    model.Brands[brand].Accent,
			}
			for _, slot := range []string{"primary", "secondary", "accent"} {
				on, err := model.ColorFor("brand."+slot+".on", theme, brand)
				if err != nil {
					c.rulef("style-brand", "brands.%s.%s.on: theme %s: %v", brand, slot, theme, err)
					continue
				}
				solid, ok := slots[slot].Stops[stops["solid"]]
				if !ok {
					c.rulef("style-brand", "brands.%s.%s: theme %s has no solid stop", brand, slot, theme)
					continue
				}
				ratio, err := styles.ContrastRatio(on, solid)
				if err != nil {
					c.rulef("style-brand", "brands.%s.%s.on: theme %s: %v", brand, slot, theme, err)
					continue
				}
				if ratio+1e-9 < 4.5 {
					c.rulef("style-brand", "brands.%s.%s.on: theme %s ratio %.2f is below 4.5", brand, slot, theme, ratio)
				}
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
		c.rulef("style-a11y", "a11y.target_size: must be a value alias")
		return
	}
	path, ok := styles.Ref(value)
	if !ok {
		c.rulef("style-a11y", "a11y.target_size: must be a value alias")
		return
	}
	if !styleInternalRef(path) {
		c.rulef("style-a11y", "a11y.target_size: must reference semantics.*, primitives.* or brands.*, got %q", path)
		return
	}
	typ, exists := model.ValueType(path)
	if !exists || typ != "dimension" {
		c.rulef("style-a11y", "a11y.target_size: %q must be a dimension value", path)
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
		c.rulef("style-a11y", "a11y.motion.reduced_duration: must be a value alias")
		return
	}
	path, ok := styles.Ref(value)
	if !ok {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: must be a value alias")
		return
	}
	if !styleInternalRef(path) {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: must reference semantics.*, primitives.* or brands.*, got %q", path)
		return
	}
	typ, exists := model.ValueType(path)
	if !exists || typ != "duration" {
		c.rulef("style-a11y", "a11y.motion.reduced_duration: %q must be a duration value", path)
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
			c.rulef("style-contrast", "%s: foreground/background must be value aliases", where)
			continue
		}
		if !strings.HasPrefix(fgPath, "semantics.color.") || !strings.HasPrefix(bgPath, "semantics.color.") {
			c.rulef("style-contrast", "%s: foreground/background must reference semantics.color.*", where)
			continue
		}
		fgType, fgExists := model.ValueType(fgPath)
		bgType, bgExists := model.ValueType(bgPath)
		if !fgExists || fgType != "color" || !bgExists || bgType != "color" {
			c.rulef("style-contrast", "%s: foreground/background must reference color values", where)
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
		brands := model.BrandNames
		if len(brands) == 0 {
			brands = []string{""}
		}
		for _, theme := range model.ThemesSorted() {
			for _, brand := range brands {
				fg, err := model.ColorFor(fgPath, theme, brand)
				if err != nil {
					c.rulef("style-contrast", "%s: theme %s brand %s foreground: %v", where, theme, brand, err)
					continue
				}
				bg, err := model.ColorFor(bgPath, theme, brand)
				if err != nil {
					c.rulef("style-contrast", "%s: theme %s brand %s background: %v", where, theme, brand, err)
					continue
				}
				ratio, err := styles.ContrastRatio(fg, bg)
				if err != nil {
					c.rulef("style-contrast", "%s: theme %s brand %s: %v", where, theme, brand, err)
					continue
				}
				if ratio+1e-9 < min {
					c.rulef("style-contrast", "%s: theme %s brand %s ratio %.2f is below %.1f", where, theme, brand, ratio, min)
				}
			}
		}
	}
}

func (c *Checker) styleDimensionOrColor(model *styles.Model, where string, raw any, color bool) string {
	value, ok := raw.(string)
	if !ok {
		c.rulef("style-a11y", "%s: must be a value alias", where)
		return ""
	}
	path, ok := styles.Ref(value)
	if !ok {
		c.rulef("style-a11y", "%s: must be a value alias", where)
		return ""
	}
	if !styleInternalRef(path) {
		c.rulef("style-a11y", "%s: must reference semantics.*, primitives.* or brands.*, got %q", where, path)
		return ""
	}
	typ, exists := model.ValueType(path)
	if !exists {
		c.rulef("style-a11y", "%s: unknown value %q", where, path)
		return ""
	}
	if color {
		if typ != "color" {
			c.rulef("style-a11y", "%s: expected color value", where)
			return ""
		}
	} else if typ != "dimension" {
		c.rulef("style-a11y", "%s: expected dimension value", where)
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
	c.loadWidgetRegistry()
	if c.widgetRegistryErr {
		return
	}
	widgetRecipes := model.Doc.WidgetRecipes()
	texts := model.Doc.Typography
	controls := model.Doc.Commons.Controls
	renders := model.Doc.Commons.Renders
	names := make([]string, 0, len(c.widgetRegistry))
	for name := range c.widgetRegistry {
		names = append(names, name)
	}
	sort.Strings(names)
	usedTexts := map[string]bool{}
	usedControls := map[string]bool{}
	usedRenders := map[string]bool{}
	usedWidgets := map[string]bool{}
	checkRefs := func(widgetName, section string, values []string, used map[string]bool, defs map[string]any) {
		seen := map[string]bool{}
		for _, value := range values {
			if seen[value] {
				c.rulef("style-coverage", "widget %s duplicates %s %q", widgetName, section, value)
			}
			seen[value] = true
			used[value] = true
			gotSection, name, ok := styles.SplitRecipeID(value)
			if !ok || gotSection != section {
				c.rulef("style-coverage", "widget %s references invalid %s %q", widgetName, section, value)
				continue
			}
			if _, ok := defs[name]; !ok {
				c.rulef("style-coverage", "widget %s references unknown %s %q", widgetName, section, value)
			}
		}
	}
	for _, name := range names {
		widget := c.widgetRegistry[name]
		recipeName := widget.Styles.Recipe
		expected := styles.RecipeID(styles.SectionWidgets, name)
		if recipeName == "" {
			c.rulef("style-coverage", "widget %q has no styles.recipe", name)
			continue
		}
		if recipeName != expected {
			c.rulef("style-coverage", "widget %q styles.recipe must be %q, got %q", name, expected, recipeName)
		}
		usedWidgets[name] = true
		raw, ok := widgetRecipes[name]
		if !ok {
			c.rulef("style-coverage", "widget %q references missing recipe %q", name, recipeName)
			continue
		}
		where := "widgets." + c.widgetGroup[name] + "." + name
		node, ok := asMap(raw)
		if !ok {
			continue
		}
		if got, _ := node["widget"].(string); got != name {
			c.rulef("style-coverage", "%s.widget must be %q, got %q", where, name, got)
		}
		variants, _ := asMap(node["variants"])
		recipeVariants := make([]string, 0, len(variants))
		for variant := range variants {
			if !strings.HasPrefix(variant, "$") {
				recipeVariants = append(recipeVariants, variant)
			}
		}
		sort.Strings(recipeVariants)
		widgetVariants := widgetVariantNames(widget.Variants)
		sort.Strings(widgetVariants)
		if strings.Join(recipeVariants, ",") != strings.Join(widgetVariants, ",") {
			c.rulef("style-coverage", "%s variants %v do not match _widgets.yaml %v", where, recipeVariants, widgetVariants)
		}
		c.checkStyleVariantEffects(where, widget.Variants, variants)
		checkRefs(name, styles.SectionTexts, widget.Styles.Texts, usedTexts, texts)
		checkRefs(name, styles.SectionControls, widget.Styles.Field.Controls, usedControls, controls)
		checkRefs(name, styles.SectionRenders, widget.Styles.Field.Renders, usedRenders, renders)
	}
	for name, raw := range widgetRecipes {
		node, _ := asMap(raw)
		widget, _ := node["widget"].(string)
		if widget != "" {
			if _, ok := c.widgetRegistry[widget]; !ok {
				c.rulef("style-coverage", "widgets.%s references unregistered widget %q", c.widgetGroup[name], widget)
			}
		}
		if !usedWidgets[name] {
			c.rulef("style-coverage", "widgets.%s.%s is not referenced by any widget styles.recipe", c.widgetGroup[name], name)
		}
	}
	for name := range texts {
		if strings.HasPrefix(name, "$") {
			continue
		}
		if !usedTexts[styles.RecipeID(styles.SectionTexts, name)] {
			c.rulef("style-coverage", "semantics.typography.%s is not referenced by any widget", name)
		}
	}
	for name := range controls {
		if strings.HasPrefix(name, "$") {
			continue
		}
		if !usedControls[styles.RecipeID(styles.SectionControls, name)] {
			c.rulef("style-coverage", "commons.controls.%s is not referenced by any widget", name)
		}
	}
	for name := range renders {
		if strings.HasPrefix(name, "$") {
			continue
		}
		if !usedRenders[styles.RecipeID(styles.SectionRenders, name)] {
			c.rulef("style-coverage", "commons.renders.%s is not referenced by any widget", name)
		}
	}

	enums, ok := c.pageFieldWidgetEnum()
	if !ok {
		return
	}
	isEnum := func(value string) bool {
		for _, candidate := range enums {
			if candidate == value {
				return true
			}
		}
		return false
	}
	seenWidgetControl := map[string]string{}
	for name, raw := range controls {
		if strings.HasPrefix(name, "$") {
			continue
		}
		node, _ := asMap(raw)
		appliesTo, ok := styleStringList(node["applies_to"])
		if !ok || len(appliesTo) == 0 {
			c.rulef("style-coverage", "commons.controls.%s: missing applies_to", name)
			continue
		}
		for _, widget := range appliesTo {
			if widget == "hidden" {
				c.rulef("style-coverage", "commons.controls.%s: hidden must not be mapped to a visual control", name)
				continue
			}
			if previous, ok := seenWidgetControl[widget]; ok {
				c.rulef("style-coverage", "ui.fields[].widget %q is mapped by both %q and %q", widget, previous, name)
				continue
			}
			seenWidgetControl[widget] = name
			if !isEnum(widget) {
				c.rulef("style-coverage", "commons.controls.%s applies_to %q is not a ui.fields[].widget enum value", name, widget)
			}
		}
	}
	for _, value := range enums {
		if value == "hidden" {
			continue
		}
		if _, ok := seenWidgetControl[value]; !ok {
			c.rulef("style-coverage", "ui.fields[].widget %q has no control mapping", value)
		}
	}
}

// checkStyleVariantEffects 校验变体的样式承载：properties 必须存在；非 default 的
// style 变体必须至少声明一个属性或状态；behavior 变体由组件行为承载，不要求样式。
func (c *Checker) checkStyleVariantEffects(where string, variants []widgetVariantSpec, recipes map[string]any) {
	for _, variant := range variants {
		vnode, ok := asMap(recipes[variant.Name])
		if !ok {
			continue
		}
		props, ok := asMap(vnode["properties"])
		if !ok {
			continue // 缺失 properties 已由 checkStyleWidgets 报 style-variant
		}
		if widgetVariantEffect(variant) != widgetVariantEffectStyle || variant.Name == "default" {
			continue
		}
		if hasNonMetaKeys(props) {
			continue
		}
		if states, ok := asMap(vnode["states"]); ok && hasNonMetaKeys(states) {
			continue
		}
		c.rulef("style-variant", "%s.variants.%s: non-default style variant has no properties or states; add CSS or set effect: behavior", where, variant.Name)
	}
}

// hasNonMetaKeys 判断映射是否含有 $description 之外的实际条目。
func hasNonMetaKeys(m map[string]any) bool {
	for key := range m {
		if !strings.HasPrefix(key, "$") {
			return true
		}
	}
	return false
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

// checkStyleRoleUsage 校验所有颜色角色都被配方/控件/渲染/文本样式/a11y/主题消费。
func (c *Checker) checkStyleRoleUsage(model *styles.Model) {
	// baseline 是供实现层直接消费的公共值；它们不一定出现在 recipe 里。
	baseline := []string{
		"semantics.color.surface.canvas",
		"semantics.color.text.default",
		"primitives.font.family.sans",
		"primitives.font.leading.normal",
		"semantics.color.selection.bg",
		"semantics.color.selection.fg",
		"semantics.color.focus.ring",
		"semantics.color.focus.ring-offset",
		"primitives.focus.width",
		"primitives.focus.offset",
		"semantics.color.border.default",
		"semantics.color.overlay.scrim",
		"semantics.color.chart.1",
		"semantics.color.chart.2",
		"semantics.color.chart.3",
	}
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
			if value, ok := model.Values[target]; ok {
				collect(value.Value)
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
	for _, section := range []map[string]any{model.Doc.Widgets, model.Doc.Typography, model.Doc.Commons.Controls, model.Doc.Commons.Renders} {
		for _, recipe := range section {
			collect(recipe)
		}
	}
	collect(model.Doc.A11y)
	for _, theme := range model.Doc.Themes {
		node, ok := asMap(theme)
		if !ok {
			continue
		}
		overrides, ok := asMap(node["semantics_overrides"])
		if !ok {
			continue
		}
		for _, value := range overrides {
			collect(value)
		}
	}
	for path, value := range model.Values {
		if strings.HasPrefix(path, "semantics.color.chart.") {
			closure[path] = true
			collect(value.Value)
		}
	}
	for _, path := range baseline {
		if _, ok := model.Values[path]; !ok {
			c.rulef("style-role-usage", "baseline value %q is missing", path)
			continue
		}
		closure[path] = true
		collect(model.Values[path].Value)
	}
	for path, value := range model.Values {
		isColorRole := strings.HasPrefix(path, "semantics.color.")
		if value.Role && isColorRole && !closure[path] {
			c.rulef("style-role-usage", "role value %q is not consumed by any recipe/control/render/text_style/a11y/theme", path)
		}
	}
}
