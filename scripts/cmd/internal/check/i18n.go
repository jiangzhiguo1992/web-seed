// i18n.go 校验 platform.i18n 的 locale 策略、命名格式注册表与文案目录。
package check

import (
	"os"
	"path/filepath"
	"regexp"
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
	path := filepath.Join(c.root, "contracts/platform/i18n/i18n.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)

	locales := map[string]bool{}
	for _, raw := range asList(doc["locales"]) {
		if name, _ := raw.(string); name != "" {
			locales[name] = true
		}
	}

	defaultLocale, _ := doc["default_locale"].(string)
	fallback, _ := doc["fallback"].(string)
	if defaultLocale != "" && !locales[defaultLocale] {
		c.rulef("i18n-refs", "%s: default_locale %s is not in locales", rel, defaultLocale)
	}
	if fallback != "" && !locales[fallback] {
		c.rulef("i18n-refs", "%s: fallback %s is not in locales", rel, fallback)
	}

	if project, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml")); err == nil {
		defaults, _ := asMap(project["defaults"])
		if projectLocale, _ := defaults["locale"].(string); projectLocale != "" && defaultLocale != "" && projectLocale != defaultLocale {
			c.rulef("i18n-refs", "%s: project.defaults.locale %s must equal default_locale %s", rel, projectLocale, defaultLocale)
		}
		projectLocales := map[string]bool{}
		for _, raw := range asList(defaults["locales"]) {
			if name, _ := raw.(string); name != "" {
				projectLocales[name] = true
			}
		}
		for name := range locales {
			if !projectLocales[name] {
				c.rulef("i18n-refs", "%s: locale %s is not in project.defaults.locales", rel, name)
			}
		}
		for name := range projectLocales {
			if !locales[name] {
				c.rulef("i18n-refs", "%s: project.defaults.locales %s is not in platform.i18n.locales", rel, name)
			}
		}
	}

	if c.appTreeExists() {
		for name := range locales {
			file := filepath.Join(c.root, "apps/web/admin/src/shared/locales", name+".json")
			if _, err := os.Stat(file); err != nil {
				c.rulef("i18n-refs", "%s: locale file %s is missing", rel, relPath(c.root, file))
			}
		}
	}

	formatKinds := c.checkI18nFormats(rel, doc, locales)
	c.checkI18nStrings(rel, doc, locales, formatKinds)
	c.checkI18nUsedBy(rel)
}

// checkI18nFormats 校验命名格式注册表：name 唯一、kind 与规则匹配、覆盖 locales。
func (c *Checker) checkI18nFormats(rel string, doc map[string]any, locales map[string]bool) map[string]string {
	kinds := map[string]string{}
	seen := map[string]bool{}
	for i, raw := range asList(doc["formats"]) {
		item, _ := asMap(raw)
		name, _ := item["name"].(string)
		if name == "" {
			c.rulef("i18n-formats", "%s: formats[%d] requires name", rel, i)
			continue
		}
		if seen[name] {
			c.rulef("i18n-formats", "%s: duplicate format name %s", rel, name)
		}
		seen[name] = true
		kind, _ := item["kind"].(string)
		kinds[name] = kind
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

// checkI18nStrings 校验文案目录：id、locale 覆盖、占位符、类型与格式一致性。
func (c *Checker) checkI18nStrings(rel string, doc map[string]any, locales map[string]bool, formatKinds map[string]string) {
	modules, err := loadModuleNames(c.root)
	if err != nil {
		c.rulef("i18n-module", "%s: load platform.registry.modules: %v", rel, err)
		modules = moduleSet{}
	}
	seen := map[string]bool{}
	for i, raw := range asList(doc["strings"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			c.rulef("i18n-catalog", "%s: strings[%d] requires id", rel, i)
			continue
		}
		if seen[id] {
			c.rulef("i18n-catalog", "%s: duplicate string id %s", rel, id)
		}
		seen[id] = true
		parts := strings.Split(id, ".")
		if len(parts) < 2 {
			c.rulef("i18n-module", "%s: string %s must be <module>.<business>", rel, id)
		} else if !modules[parts[0]] {
			c.rulef("i18n-module", "%s: string %s module %s is not in platform.registry.modules", rel, id, parts[0])
		}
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
			if formatKind != kind {
				c.rulef("i18n-catalog", "%s: string %s %s param %s requires a format of kind %s, got %s (%s)", rel, id, kind, name, kind, format, formatKind)
			}
		}

		texts := asList(item["texts"])
		if len(texts) == 0 {
			c.rulef("i18n-catalog", "%s: string %s requires texts", rel, id)
			continue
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
}

// checkI18nUsedBy 校验 strings[].used_by 与实际引用一致，并限制引用方只能是错误契约。
func (c *Checker) checkI18nUsedBy(rel string) {
	usage, err := i18nusage.Scan(c.root)
	if err != nil {
		c.rulef("i18n-used-by", "%s: %v", rel, err)
		return
	}
	for id, refs := range usage {
		for _, ref := range refs {
			if !strings.HasPrefix(ref.ID, "platform.errors.") {
				c.rulef("i18n-owner", "%s: string %s is referenced by %s; only platform.errors contracts may reference i18n strings", rel, id, ref.ID)
			}
		}
	}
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
