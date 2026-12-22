// i18n.go 校验 platform.i18n 的 locale 策略、命名格式注册表、跨模块通用文案与按业务域拆分的文案目录。
package check

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
)

var i18nPlaceholderRe = regexp.MustCompile(`\{([a-z][a-z0-9_]*)\}`)

// i18nPatternTokens 是 date/time/datetime pattern 的唯一合法 token 集；按最长优先排列。
var i18nPatternTokens = []string{
	"YYYY", "MMMM", "MMM", "MM", "M", "YY",
	"dddd", "ddd", "DD", "D",
	"HH", "hh", "H", "h",
	"mm", "m", "ss", "s", "SSS",
	"A", "a", "ZZ", "Z",
}

func (c *Checker) checkI18n() {
	schema, err := c.loadSchemaByType("platform.i18n")
	if err != nil {
		c.rulef("schema.load", "load platform.i18n schema: %v", err)
		return
	}
	c.checkRules(schema)
	modules, err := loadModuleNames(c.root)
	if err != nil {
		c.rulef("i18n-file-registry", "contracts/platform/registry.yaml: %v", err)
		modules = moduleSet{}
	}
	fileSet := map[string]bool{}

	basePath := filepath.Join(c.root, "contracts/platform/i18n/_base.yaml")
	baseDoc, err := c.loadYAML(basePath)
	if err != nil {
		c.rulef("schema.load", "contracts/platform/i18n/_base.yaml: %v", err)
		return
	}
	baseRel := relPath(c.root, basePath)
	c.validateDoc(baseDoc, schema.Fields, baseRel)
	c.checkFieldOrder(baseRel, schema.Fields, orderRules{})
	c.checkStability(baseDoc, baseRel)
	c.checkI18nFilePlacement(baseRel, "_base", baseDoc)
	if id, _ := baseDoc["id"].(string); id != "platform.i18n.base" {
		c.rulef("schema.id-from-file", "%s: id must be platform.i18n.base, got %q", baseRel, id)
	}

	locales := map[string]bool{}
	for _, raw := range asList(baseDoc["locales"]) {
		if name, _ := raw.(string); name != "" {
			locales[name] = true
		}
	}
	defaultLocale, _ := baseDoc["default_locale"].(string)
	fallback, _ := baseDoc["fallback"].(string)
	if defaultLocale != "" && !locales[defaultLocale] {
		c.rulef("i18n-refs", "%s: default_locale %s is not in locales", baseRel, defaultLocale)
	}
	if fallback != "" && !locales[fallback] {
		c.rulef("i18n-refs", "%s: fallback %s is not in locales", baseRel, fallback)
	}
	if fallback != "" && defaultLocale != "" && fallback != defaultLocale {
		c.rulef("i18n-refs", "%s: fallback %s must equal default_locale %s", baseRel, fallback, defaultLocale)
	}

	if project, err := c.loadYAML(filepath.Join(c.root, "contracts/project.yaml")); err == nil {
		defaults, _ := asMap(project["defaults"])
		if projectLocale, _ := defaults["locale"].(string); projectLocale != "" && defaultLocale != "" && projectLocale != defaultLocale {
			c.rulef("i18n-refs", "%s: project.defaults.locale %s must equal default_locale %s", baseRel, projectLocale, defaultLocale)
		}
		projectLocales := map[string]bool{}
		for _, raw := range asList(defaults["locales"]) {
			if name, _ := raw.(string); name != "" {
				projectLocales[name] = true
			}
		}
		for name := range locales {
			if !projectLocales[name] {
				c.rulef("i18n-refs", "%s: locale %s is not in project.defaults.locales", baseRel, name)
			}
		}
		for name := range projectLocales {
			if !locales[name] {
				c.rulef("i18n-refs", "%s: project.defaults.locales %s is not in platform.i18n.locales", baseRel, name)
			}
		}
	}

	if c.appTreeExists() {
		for name := range locales {
			file := filepath.Join(c.root, "apps/web/admin/src/shared/locales", name+".json")
			if _, err := os.Stat(file); err != nil {
				c.rulef("i18n-refs", "%s: locale file %s is missing", baseRel, relPath(c.root, file))
			}
		}
	}

	formatKinds := c.checkI18nFormats(baseRel, baseDoc, locales)
	formatRefs := map[string]map[string]bool{}
	seen := map[string]bool{}
	total := c.checkI18nStrings(baseRel, "_base", baseDoc, locales, formatKinds, formatRefs, seen)
	files := glob(c.root, "contracts/platform/i18n/*.yaml")
	for _, file := range files {
		if filepath.Base(file) == "_base.yaml" {
			continue
		}
		rel := relPath(c.root, file)
		stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		doc, err := c.loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkStability(doc, rel)
		c.checkI18nFilePlacement(rel, stem, doc)
		wantID := "platform.i18n." + stem
		if id, _ := doc["id"].(string); id != wantID {
			c.rulef("schema.id-from-file", "%s: id must be %s, got %q", rel, wantID, id)
		}
		owner, _ := doc["owner_module"].(string)
		c.checkI18nOwnerModule(rel, stem, owner, modules)
		fileSet[stem] = true
		total += c.checkI18nStrings(rel, stem, doc, locales, formatKinds, formatRefs, seen)
	}
	c.checkI18nFormatUsedBy(baseRel, baseDoc, formatKinds, formatRefs, seen)
	c.checkI18nFileRegistry(modules, fileSet)
	if total == 0 {
		c.rulef("schema.non-empty", "contracts/platform/i18n: no strings")
	}
	c.checkI18nUsedBy("contracts/platform/i18n")
}

// checkI18nFilePlacement 约束 _base 与业务文件的字段。
func (c *Checker) checkI18nFilePlacement(rel, stem string, doc map[string]any) {
	has := func(key string) bool { _, ok := doc[key]; return ok }
	if stem == "_base" {
		if has("owner_module") {
			c.rulef("i18n-file-placement", "%s: _base.yaml must not declare owner_module", rel)
		}
		for _, key := range []string{"default_locale", "locales", "fallback", "formats"} {
			if !has(key) {
				c.rulef("schema.required", "%s: _base.yaml must declare %s", rel, key)
			}
		}
		return
	}
	for _, key := range []string{"default_locale", "locales", "fallback", "formats"} {
		if has(key) {
			c.rulef("i18n-file-placement", "%s: %s is only allowed in _base.yaml", rel, key)
		}
	}
	if !has("owner_module") {
		c.rulef("schema.required", "%s: owner_module is required", rel)
	}
	if !has("strings") {
		c.rulef("schema.required", "%s: strings is required", rel)
		return
	}

}

// checkI18nOwnerModule 校验文案文件的 owner_module 已登记且等于文件名 stem 对应的模块。
func (c *Checker) checkI18nOwnerModule(rel, stem, owner string, modules moduleSet) {
	if owner == "" {
		return
	}
	name, ok := moduleName(owner)
	if !ok || !modules[name] {
		c.rulef("i18n-owner-module", "%s: owner_module %s is not in platform.registry.modules", rel, owner)
		return
	}
	if name != stem {
		c.rulef("i18n-owner-module", "%s: owner_module %s must equal platform.registry.modules.%s (file stem)", rel, owner, stem)
	}
}

// checkI18nFileRegistry 校验文案文件与 registry.modules 一一对应。
func (c *Checker) checkI18nFileRegistry(modules moduleSet, fileSet map[string]bool) {
	for module := range modules {
		if !fileSet[module] {
			c.rulef("i18n-file-registry", "contracts/platform/i18n: missing %s.yaml for module %s", module, module)
		}
	}
	for module := range fileSet {
		if !modules[module] {
			c.rulef("i18n-file-registry", "contracts/platform/i18n: file for module %s has no matching module in platform.registry.modules", module)
		}
	}
}

// checkI18nFormats 校验命名格式注册表：id 唯一、kind 与规则匹配、覆盖 locales。
// 返回的 map 以 formats.<id> 为 key，与 strings.params.format 的引用形态一致。
func (c *Checker) checkI18nFormats(rel string, doc map[string]any, locales map[string]bool) map[string]string {
	kinds := map[string]string{}
	seen := map[string]bool{}
	for i, raw := range asList(doc["formats"]) {
		item, _ := asMap(raw)
		name, _ := item["id"].(string)
		if name == "" {
			c.rulef("i18n-formats", "%s: formats[%d] requires id", rel, i)
			continue
		}
		// 完全重复的 id 由 formats 的 schema.unique_key 报错，这里只标记去重。
		seen[name] = true
		kind, _ := item["kind"].(string)
		kinds["formats."+name] = kind
		entries, ok := asMap(item["locales"])
		if !ok {
			c.rulef("i18n-formats", "%s: formats[%d] (%s) requires locales map", rel, i, name)
			continue
		}
		for locale := range entries {
			if !locales[locale] {
				c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s is not in locales", rel, i, name, locale)
			}
		}
		for locale := range locales {
			rawSpec, ok := entries[locale]
			if !ok {
				c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s is missing", rel, i, name, locale)
				continue
			}
			spec, ok := asMap(rawSpec)
			if !ok {
				c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s requires a rule object", rel, i, name, locale)
				continue
			}
			switch kind {
			case "date", "time", "datetime":
				pattern, _ := spec["pattern"].(string)
				if strings.TrimSpace(pattern) == "" {
					c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s requires pattern", rel, i, name, locale)
				} else if token := invalidI18nPatternToken(pattern); token != "" {
					c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s has unknown token %q in %q", rel, i, name, locale, token, pattern)
				}
				for _, field := range []string{"style", "min_fraction_digits", "max_fraction_digits", "rounding", "use_grouping", "sign"} {
					if _, ok := spec[field]; ok {
						c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s must not declare %s for kind %s", rel, i, name, locale, field, kind)
					}
				}
			case "integer", "decimal", "number", "percent":
				if _, ok := spec["pattern"]; ok {
					c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s must not declare pattern for kind %s", rel, i, name, locale, kind)
				}
				for _, field := range []string{"style", "min_fraction_digits", "max_fraction_digits", "rounding"} {
					if _, ok := spec[field]; !ok {
						c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s requires %s for kind %s", rel, i, name, locale, field, kind)
					}
				}
				min, okMin := toInt(spec["min_fraction_digits"])
				max, okMax := toInt(spec["max_fraction_digits"])
				if okMin && okMax && min > max {
					c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s min_fraction_digits %d must be <= max_fraction_digits %d", rel, i, name, locale, min, max)
				}
				style, _ := spec["style"].(string)
				if kind == "percent" {
					if style != "percent" {
						c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s must use style percent for kind percent", rel, i, name, locale)
					}
				} else if style != "decimal" {
					c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s must use style decimal for kind %s", rel, i, name, locale, kind)
				}
				if kind == "integer" && okMin && okMax && (min != 0 || max != 0) {
					c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s must use min=max_fraction_digits=0 for kind integer", rel, i, name, locale)
				}
			case "string", "boolean":
				for _, field := range []string{"pattern", "style", "min_fraction_digits", "max_fraction_digits", "rounding", "use_grouping", "sign"} {
					if _, ok := spec[field]; ok {
						c.rulef("i18n-formats", "%s: formats[%d] (%s) locale %s must not declare %s for kind %s", rel, i, name, locale, field, kind)
					}
				}
			}
		}
	}
	return kinds
}

// checkI18nStrings 校验文案目录：全路径 ID、locale 覆盖、占位符、类型与格式一致性；返回条目数。
func (c *Checker) checkI18nStrings(rel, stem string, doc map[string]any, locales map[string]bool, formatKinds map[string]string, formatRefs map[string]map[string]bool, seen map[string]bool) int {
	count := 0
	for i, raw := range asList(doc["strings"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			c.rulef("i18n-catalog", "%s: strings[%d] requires id", rel, i)
			continue
		}
		count++
		module := stem
		if stem == "_base" {
			module = "base"
		}
		full := "platform.i18n." + module + ".strings." + id
		// 同文件重复的 string id 由 strings 的 schema.unique_key 报错，这里只标记去重。
		seen[full] = true
		c.checkI18nString(rel, i, item, full, locales, formatKinds, formatRefs)
	}
	return count
}

func (c *Checker) checkI18nString(rel string, i int, item map[string]any, fullID string, locales map[string]bool, formatKinds map[string]string, formatRefs map[string]map[string]bool) {
	id, _ := item["id"].(string)
	params := map[string]bool{}
	for j, rawParam := range asList(item["params"]) {
		param, _ := asMap(rawParam)
		name, _ := param["name"].(string)
		if name == "" {
			c.rulef("i18n-catalog", "%s: strings[%d].params[%d] requires name", rel, i, j)
			continue
		}
		if params[name] {
			c.rulef("i18n-catalog", "%s: string %s duplicate param %s", rel, id, name)
		}
		params[name] = true
		kind, _ := param["kind"].(string)
		format, _ := param["format"].(string)
		if kind == "string" || kind == "boolean" {
			if format != "" {
				c.rulef("i18n-catalog", "%s: string %s %s param %s must not declare format %s", rel, id, kind, name, format)
			}
			continue
		}
		if format == "" {
			c.rulef("i18n-catalog", "%s: string %s %s param %s requires a format of kind %s", rel, id, kind, name, kind)
			continue
		}
		formatKind, ok := formatKinds[format]
		if !ok {
			c.rulef("i18n-catalog", "%s: string %s param %s format %s is not in formats", rel, id, name, format)
			continue
		}
		if formatRefs[format] == nil {
			formatRefs[format] = map[string]bool{}
		}
		formatRefs[format][fullID] = true
		if formatKind != kind {
			short := strings.TrimPrefix(format, "formats.")
			c.rulef("i18n-catalog", "%s: string %s %s param %s requires a format of kind %s, got %s (%s)", rel, id, kind, name, kind, short, formatKind)
		}
	}

	texts := asList(item["texts"])
	if len(texts) == 0 {
		c.rulef("i18n-catalog", "%s: string %s requires texts", rel, id)
		return
	}
	seenLocales := map[string]bool{}
	for j, rawText := range texts {
		textItem, _ := asMap(rawText)
		locale, _ := textItem["locale"].(string)
		text, _ := textItem["text"].(string)
		if locale == "" {
			c.rulef("i18n-catalog", "%s: string %s texts[%d] requires locale", rel, id, j)
			continue
		}
		if !locales[locale] {
			c.rulef("i18n-catalog", "%s: string %s locale %s is not in locales", rel, id, locale)
		}
		if seenLocales[locale] {
			c.rulef("i18n-catalog", "%s: string %s duplicate locale %s", rel, id, locale)
		}
		seenLocales[locale] = true
		if strings.TrimSpace(text) == "" {
			c.rulef("i18n-catalog", "%s: string %s locale %s text must not be empty", rel, id, locale)
			continue
		}
		placeholders := i18nPlaceholders(text)
		for name := range placeholders {
			if !params[name] {
				c.rulef("i18n-catalog", "%s: string %s locale %s placeholder {%s} is not declared in params", rel, id, locale, name)
			}
		}
		for name := range params {
			if !placeholders[name] {
				c.rulef("i18n-catalog", "%s: string %s locale %s must use placeholder {%s}", rel, id, locale, name)
			}
		}
		if strings.ContainsAny(i18nPlaceholderRe.ReplaceAllString(text, ""), "{}") {
			c.rulef("i18n-catalog", "%s: string %s locale %s has unbalanced placeholder braces", rel, id, locale)
		}
	}
	for locale := range locales {
		if !seenLocales[locale] {
			c.rulef("i18n-catalog", "%s: string %s is missing locale %s", rel, id, locale)
		}
	}
}

// checkI18nFormatUsedBy 校验 formats[].used_by 与 strings.params.format=formats.<id> 的引用双向精确一致。
func (c *Checker) checkI18nFormatUsedBy(rel string, doc map[string]any, formatKinds map[string]string, formatRefs map[string]map[string]bool, seen map[string]bool) {
	for i, raw := range asList(doc["formats"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		format := "formats." + id
		if _, ok := formatKinds[format]; !ok {
			continue
		}
		rawUsedBy, hasUsedBy := item["used_by"]
		if !hasUsedBy {
			// 缺失字段由 schema.required 报错。
			continue
		}
		usedByList := asList(rawUsedBy)
		if len(usedByList) == 0 {
			// 显式空列表（或格式非列表）由 schema.range/schema.type 报错。
			continue
		}
		expected := formatRefs[format]
		actual := map[string]bool{}
		for _, rawID := range usedByList {
			stringID, _ := rawID.(string)
			if stringID == "" {
				c.rulef("i18n-formats", "%s: formats[%d] (%s) used_by item must be a string id", rel, i, id)
				continue
			}
			// 完全相同的重复项由 used_by 的 schema.unique 报错，这里只做集合对账。
			actual[stringID] = true
			if !seen[stringID] {
				c.rulef("i18n-formats", "%s: formats[%d] (%s) used_by references unknown string %s", rel, i, id, stringID)
				continue
			}
			if !expected[stringID] {
				c.rulef("i18n-formats", "%s: formats[%d] (%s) used_by string %s does not reference %s", rel, i, id, stringID, format)
			}
		}
		if len(expected) == 0 {
			c.rulef("i18n-formats", "%s: formats[%d] (%s) is not referenced by any strings.params.format; unused formats must be removed", rel, i, id)
		}
		missing := make([]string, 0)
		for stringID := range expected {
			if !actual[stringID] {
				missing = append(missing, stringID)
			}
		}
		sort.Strings(missing)
		for _, stringID := range missing {
			c.rulef("i18n-formats", "%s: formats[%d] (%s) used_by is missing string %s", rel, i, id, stringID)
		}
	}
}

// checkI18nUsedBy 校验 strings[].used_by 与 contracts 中的实际引用一致。
func (c *Checker) checkI18nUsedBy(rel string) {
	drift, err := i18nusage.Check(c.root)
	if err != nil {
		c.rulef("i18n-used-by", "%s: %v", rel, err)
		return
	}
	for _, line := range drift {
		c.rulef("i18n-used-by", "%s: %s", rel, line)
	}
}

// invalidI18nPatternToken 返回 pattern 中第一个非法 ASCII 字母 token；T 作为 ISO 分隔符放行。
func invalidI18nPatternToken(pattern string) string {
	for i := 0; i < len(pattern); {
		matched := ""
		for _, token := range i18nPatternTokens {
			if strings.HasPrefix(pattern[i:], token) {
				matched = token
				break
			}
		}
		if matched != "" {
			i += len(matched)
			continue
		}
		ch := pattern[i]
		if ch == 'T' {
			i++
			continue
		}
		if ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' {
			return string(ch)
		}
		i++
	}
	return ""
}

func i18nPlaceholders(text string) map[string]bool {
	out := map[string]bool{}
	for _, match := range i18nPlaceholderRe.FindAllStringSubmatch(text, -1) {
		out[match[1]] = true
	}
	return out
}
