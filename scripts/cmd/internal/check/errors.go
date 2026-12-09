// errors.go 校验 contracts/platform/errors 下的错误码文件与两个列表（errors / internal_errors）。
package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// checkErrorFilePlacement 约束字段只出现在固定文件：
// _base 写全局约定；common 只写协议可见的错误；infrastructure 只写仅后端错误；其余域文件至少写一个列表。
func (c *Checker) checkErrorFilePlacement(rel, stem string, doc map[string]any) {
	has := func(key string) bool { _, ok := doc[key]; return ok }
	baseKeys := []string{"naming", "biz_code", "mapping_rules", "internal_fallback"}
	if stem == "_base" {
		for _, key := range []string{"errors", "internal_errors", "common_errors"} {
			if has(key) {
				c.rulef("error-file-placement", "%s: _base.yaml must not declare %s", rel, key)
			}
		}
		for _, key := range baseKeys {
			if !has(key) {
				c.rulef("schema.required", "%s: _base.yaml must declare %s", rel, key)
			}
		}
		return
	}
	for _, key := range append(append([]string{}, baseKeys...), "common_errors") {
		if has(key) {
			c.rulef("error-file-placement", "%s: %s is only allowed in _base.yaml", rel, key)
		}
	}
	if stem != "_base" && !has("module") {
		c.rulef("schema.required", "%s: module is required", rel)
	}
	switch stem {
	case "common":
		if !has("errors") {
			c.rulef("schema.required", "%s: common.yaml must declare errors", rel)
		}
		if has("internal_errors") {
			c.rulef("error-file-placement", "%s: common.yaml must not declare internal_errors", rel)
		}
	case "infra":
		if !has("internal_errors") {
			c.rulef("schema.required", "%s: infra.yaml must declare internal_errors", rel)
		}
		if has("errors") {
			c.rulef("error-file-placement", "%s: infra.yaml must not declare errors", rel)
		}
	default:
		if !has("errors") && !has("internal_errors") {
			c.rulef("error-file-placement", "%s: domain file must declare errors and/or internal_errors", rel)
		}
	}
}

// checkErrorModule 校验错误文件的 module 已登记在 platform.registry.modules。
func (c *Checker) checkErrorModule(rel, module string, modules moduleSet) {
	if module != "" && !modules[module] {
		c.rulef("error-module", "%s: module %s is not in platform.registry.modules", rel, module)
	}
}

// checkErrorDomain 校验 code 的域前缀与文件 stem 一致，且形状为 <DOMAIN>_<REASON>。
func (c *Checker) checkErrorDomain(rel, stem, code string) {
	i := strings.IndexByte(code, '_')
	if i <= 0 {
		c.rulef("error-naming", "%s: error %s must be <DOMAIN>_<REASON>", rel, code)
		return
	}
	domain := strings.ToLower(code[:i])
	if domain != stem {
		c.rulef("error-domain-file", "%s: error %s must be defined in %s.yaml (domain %s)", rel, code, domain, domain)
	}
}

// checkErrorEntryText 禁止错误条目的字段值出现 CJK 文本；文案只能走 i18n 引用。
func (c *Checker) checkErrorEntryText(rel, label string, i int, m map[string]any) {
	for field, raw := range m {
		value, ok := raw.(string)
		if !ok || !containsCJK(value) {
			continue
		}
		c.rulef("error-entry-no-cjk", "%s: %s[%d] (%s): field %s must not contain CJK text; use an i18n reference", rel, label, i, m["id"], field)
	}
}

func containsCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

// checkErrorI18n 校验 i18n 由错误码派生：wire 用 errors.*，internal 用 logs.*。
func (c *Checker) checkErrorI18n(rel string, i int, m map[string]any, logs bool, module string) {
	code, _ := m["id"].(string)
	i18n, _ := m["i18n"].(string)
	if code == "" || i18n == "" {
		return
	}
	prefix := "errors"
	label := "errors"
	if logs {
		prefix = "logs"
		label = "internal_errors"
	}
	rest := strings.Replace(strings.ToLower(code), "_", ".", 1)
	if module != "" && strings.HasPrefix(rest, module+".") {
		rest = strings.TrimPrefix(rest, module+".")
	}
	want := "platform.i18n.strings." + prefix + "." + module + "." + rest
	if i18n != want {
		c.rulef("error-i18n-derivation", "%s: %s[%d] (%s): i18n must be %s, got %s", rel, label, i, code, want, i18n)
	}
}

// loadI18nCatalog 读取 platform.i18n.strings，返回 id -> locale -> text 与 locale 列表。
func loadI18nCatalog(root string) (map[string]map[string]string, []string, error) {
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/i18n/i18n.yaml"))
	if err != nil {
		return nil, nil, err
	}
	catalog := map[string]map[string]string{}
	for _, raw := range asList(doc["strings"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		texts := map[string]string{}
		for _, rawText := range asList(item["texts"]) {
			text, _ := asMap(rawText)
			locale, _ := text["locale"].(string)
			value, _ := text["text"].(string)
			if locale != "" {
				texts[locale] = value
			}
		}
		catalog[id] = texts
	}
	return catalog, stringList(doc["locales"]), nil
}

// checkErrorI18nCatalog 校验错误引用的 i18n 条目存在，且 wire 文案覆盖全部 locale。
func (c *Checker) checkErrorI18nCatalog(rel string, i int, m map[string]any, catalog map[string]map[string]string, locales []string, logs bool) {
	ref, _ := m["i18n"].(string)
	if ref == "" {
		return
	}
	label := "errors"
	if logs {
		label = "internal_errors"
	}
	short := strings.TrimPrefix(ref, "platform.i18n.strings.")
	texts, ok := catalog[short]
	if !ok {
		c.rulef("error-i18n-catalog", "%s: %s[%d] (%s): i18n %s is missing from platform.i18n.strings", rel, label, i, m["id"], ref)
		return
	}
	if logs {
		return
	}
	for _, locale := range locales {
		if strings.TrimSpace(texts[locale]) == "" {
			c.rulef("error-i18n-catalog", "%s: errors[%d] (%s): i18n %s is missing locale %s", rel, i, m["id"], ref, locale)
		}
	}
}

// checkErrorLocales 校验 errors.* 在 locale JSON 中的值等于 platform.i18n.strings。
func (c *Checker) checkErrorLocales(catalog map[string]map[string]string) {
	expected := map[string]map[string]string{}
	for key, texts := range catalog {
		if strings.HasPrefix(key, "errors.") {
			expected[key] = texts
		}
	}
	if len(expected) == 0 {
		return
	}
	if _, err := os.Stat(filepath.Join(c.root, "Makefile")); err != nil {
		return // 只拷贝 contracts/ 的局部夹具没有前端资源
	}
	project, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		c.rulef("error-i18n-locale", "contracts/project.yaml: %v", err)
		return
	}
	defaults, _ := asMap(project["defaults"])
	locales := stringList(defaults["locales"])
	if len(locales) == 0 {
		if defaultLocale, _ := defaults["locale"].(string); defaultLocale != "" {
			locales = []string{defaultLocale}
		}
	}
	for _, locale := range locales {
		if locale != "" {
			c.checkErrorLocaleFile(locale, expected)
		}
	}
}

// checkErrorLocaleFile 校验单个 locale 文件的 errors.* 值等于 platform.i18n.strings。
func (c *Checker) checkErrorLocaleFile(locale string, expected map[string]map[string]string) {
	path := filepath.Join(c.root, "apps/web/admin/src/shared/locales", locale+".json")
	b, err := os.ReadFile(path)
	if err != nil {
		c.rulef("error-i18n-locale", "%s: locale catalog missing", relPath(c.root, path))
		return
	}
	var doc any
	if err := json.Unmarshal(b, &doc); err != nil {
		c.rulef("error-i18n-locale", "%s: %v", relPath(c.root, path), err)
		return
	}
	present := map[string]string{}
	flattenLocale(doc, "", present)
	for key, texts := range expected {
		want := texts[locale]
		got, ok := present[key]
		if !ok {
			c.rulef("error-i18n-locale", "%s: missing i18n key %s", relPath(c.root, path), key)
			continue
		}
		if got != want {
			c.rulef("error-i18n-locale", "%s: i18n message mismatch for %s: want %q, got %q", relPath(c.root, path), key, want, got)
		}
	}
	for key := range present {
		if !strings.HasPrefix(key, "errors.") {
			continue
		}
		if _, ok := expected[key]; !ok {
			c.rulef("error-i18n-locale", "%s: unknown i18n key %s", relPath(c.root, path), key)
		}
	}
}

func flattenLocale(v any, prefix string, out map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for key, child := range x {
			next := key
			if prefix != "" {
				next = prefix + "." + key
			}
			flattenLocale(child, next, out)
		}
	default:
		if prefix != "" {
			if s, ok := x.(string); ok {
				out[prefix] = s
			} else {
				out[prefix] = ""
			}
		}
	}
}

// checkErrorFiles 读取全部错误文件，建立 wire/internal 两个集合与传输映射索引。
func (c *Checker) checkErrorFiles() {
	files := glob(c.root, "contracts/platform/errors/*.yaml")
	if len(files) == 0 {
		c.rulef("schema.load", "contracts/platform/errors: no files")
		return
	}
	schema, err := c.loadSchemaByType("platform.errors")
	if err != nil {
		c.rulef("schema.load", "load platform.errors schema: %v", err)
		return
	}
	c.valueTypes = schema.ValueTypes
	c.checkRules(schema)
	baseDoc, err := loadYAML(filepath.Join(c.root, "contracts/platform/errors/_base.yaml"))
	if err != nil {
		c.rulef("schema.load", "contracts/platform/errors/_base.yaml: %v", err)
		return
	}
	naming, _ := asMap(baseDoc["naming"])
	commonPrefix, _ := naming["common_prefix"].(string)
	mappingStatuses := map[int]bool{}
	for _, raw := range asList(baseDoc["mapping_rules"]) {
		item, _ := asMap(raw)
		if status, ok := toInt(item["status"]); ok {
			mappingStatuses[status] = true
		}
	}
	bizDoc, _ := asMap(baseDoc["biz_code"])
	bizSuccess, _ := toInt(bizDoc["success_code"])
	bizRanges := map[string][2]int{}
	ranges, _ := asMap(bizDoc["ranges"])
	for stem, raw := range ranges {
		bounds := asList(raw)
		if len(bounds) != 2 {
			c.rulef("schema.limit", "contracts/platform/errors/_base.yaml: biz_code.ranges.%s must be [min, max]", stem)
			continue
		}
		min, okMin := toInt(bounds[0])
		max, okMax := toInt(bounds[1])
		if !okMin || !okMax || min <= bizSuccess || max < min {
			c.rulef("schema.limit", "contracts/platform/errors/_base.yaml: biz_code.ranges.%s must be increasing integers above success code %d", stem, bizSuccess)
			continue
		}
		bizRanges[stem] = [2]int{min, max}
	}

	c.errCodeSet = map[string]bool{}
	c.internalErrSet = map[string]bool{}
	c.errorStatus = map[string]int{}
	c.errorBizCode = map[string]int{}
	c.errorUsedBy = map[string][]string{}
	c.errorMapsTo = map[string]string{}
	modules, err := loadModuleNames(c.root)
	if err != nil {
		c.rulef("error-module", "contracts/platform/registry.yaml: %v", err)
		modules = moduleSet{}
	}
	catalog, i18nLocales, err := loadI18nCatalog(c.root)
	if err != nil {
		c.rulef("error-i18n-catalog", "contracts/platform/i18n/i18n.yaml: %v", err)
		catalog = map[string]map[string]string{}
	}
	seenCode := map[string]string{}
	seenBiz := map[int]string{}
	wireDomains := map[string]bool{}
	fileSet := map[string]bool{}
	for _, file := range files {
		rel := relPath(c.root, file)
		stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkStability(doc, rel)
		c.checkErrorFilePlacement(rel, stem, doc)
		if raw, ok := doc["summary"]; ok {
			if s, _ := raw.(string); strings.TrimSpace(s) == "" {
				c.rulef("schema.non-empty", "%s: summary must not be empty", rel)
			}
		}
		wantID := contractid.PrefixID("platform.errors.", strings.TrimPrefix(stem, "_"))
		if id, _ := doc["id"].(string); id != wantID {
			c.rulef("schema.id-from-file", "%s: id must be %s, got %q", rel, wantID, id)
		}
		if stem == "_base" {
			continue
		}
		module, _ := doc["module"].(string)
		c.checkErrorModule(rel, module, modules)
		fileSet[stem] = true
		wireErrors := asList(doc["errors"])
		internalErrors := asList(doc["internal_errors"])
		if _, ok := doc["errors"]; ok && len(wireErrors) == 0 {
			c.rulef("schema.non-empty", "%s: errors must not be empty", rel)
		}
		if _, ok := doc["internal_errors"]; ok && len(internalErrors) == 0 {
			c.rulef("schema.non-empty", "%s: internal_errors must not be empty", rel)
		}
		if len(wireErrors) > 0 {
			domainRange, hasRange := bizRanges[stem]
			wireDomains[stem] = true
			for i, raw := range wireErrors {
				m, _ := asMap(raw)
				code, _ := m["id"].(string)
				if code == "" {
					continue
				}
				c.checkErrorDomain(rel, stem, code)
				if prev, ok := seenCode[code]; ok {
					if prev != rel {
						c.rulef("schema.unique", "%s: duplicate error code %s (also in %s)", rel, code, prev)
					}
				} else {
					seenCode[code] = rel
				}
				fullID := contractid.ErrorID(code)
				c.errCodeSet[code] = true
				c.errorUsedBy[fullID] = stringList(m["used_by"])
				if status, ok := toInt(m["status"]); ok {
					c.errorStatus[code] = status
					if len(mappingStatuses) > 0 && !mappingStatuses[status] {
						c.rulef("error-naming", "%s: errors[%d] (%s): status %d is not in mapping_rules", rel, i, code, status)
					}
				}
				if stem == "common" && commonPrefix != "" && !strings.HasPrefix(code, commonPrefix) {
					c.rulef("error-naming", "%s: errors[%d] (%s): common error code must start with %s", rel, i, code, commonPrefix)
				}
				c.checkErrorEntryText(rel, "errors", i, m)
				c.checkErrorI18n(rel, i, m, false, module)
				c.checkErrorI18nCatalog(rel, i, m, catalog, i18nLocales, false)
				bizCode, hasBiz := toInt(m["biz_code"])
				if !hasBiz {
					continue
				}
				c.errorBizCode[code] = bizCode
				switch {
				case bizCode <= bizSuccess:
					c.rulef("schema.limit", "%s: errors[%d] (%s): biz_code %d must be greater than success code %d", rel, i, code, bizCode, bizSuccess)
				case !hasRange:
					c.rulef("schema.ref", "%s: biz_code.ranges.%s is missing in _base.yaml", rel, stem)
				case bizCode < domainRange[0] || bizCode > domainRange[1]:
					c.rulef("error-naming", "%s: errors[%d] (%s): biz_code %d must be in [%d, %d] for domain %s", rel, i, code, bizCode, domainRange[0], domainRange[1], stem)
				default:
					if prev, ok := seenBiz[bizCode]; ok {
						c.rulef("schema.unique", "%s: duplicate biz_code %d (also in %s)", rel, bizCode, prev)
					} else {
						seenBiz[bizCode] = rel
					}
				}
			}
		}
		for i, raw := range internalErrors {
			m, _ := asMap(raw)
			code, _ := m["id"].(string)
			if code == "" {
				continue
			}
			c.checkErrorDomain(rel, stem, code)
			if prev, ok := seenCode[code]; ok {
				if prev != rel {
					c.rulef("schema.unique", "%s: duplicate error code %s (also in %s)", rel, code, prev)
				}
			} else {
				seenCode[code] = rel
			}
			c.internalErrSet[code] = true
			mapsTo, _ := m["maps_to"].(string)
			c.errorMapsTo[code] = mapsTo
			c.checkErrorEntryText(rel, "internal_errors", i, m)
			c.checkErrorI18n(rel, i, m, true, module)
			c.checkErrorI18nCatalog(rel, i, m, catalog, i18nLocales, true)
		}
	}
	c.checkErrorLocales(catalog)
	if bizSuccess != 0 {
		c.rulef("schema.limit", "contracts/platform/errors/_base.yaml: biz_code.success_code must be 0")
	}
	for stem := range bizRanges {
		if !wireDomains[stem] {
			c.rulef("schema.ref", "contracts/platform/errors/_base.yaml: biz_code.ranges.%s has no wire errors", stem)
		}
	}
	if fallback, _ := baseDoc["internal_fallback"].(string); fallback != "" {
		c.checkMapsTo("internal_fallback", fallback)
	}
	for code, target := range c.errorMapsTo {
		c.checkMapsTo(code, target)
	}
}

// checkMapsTo 校验内部错误的 maps_to 指向 common 域的协议错误。
func (c *Checker) checkMapsTo(code, target string) {
	short, ok := contractid.SplitError(target)
	if !ok || !c.errCodeSet[short] || !strings.HasPrefix(short, "COMMON_") {
		c.rulef("error-maps-to", "%s: maps_to %s must be a COMMON_* wire error", code, target)
	}
}

// checkErrorUsedBy 校验 errors[].used_by 等于返回该错误的 HTTP operation 集合，并检查可达性。
// 在 HTTP bindings 加载后调用。
func (c *Checker) checkErrorUsedBy() {
	expected := map[string]map[string]bool{}
	for opID, info := range c.httpOps {
		for _, codes := range info.StatusErrors {
			for full := range codes {
				code, ok := contractid.SplitError(full)
				if !ok || !c.errCodeSet[code] {
					continue
				}
				if expected[full] == nil {
					expected[full] = map[string]bool{}
				}
				expected[full][opID] = true
			}
		}
	}
	for full, got := range c.errorUsedBy {
		want := sortedSetKeys(expected[full])
		if !sameStringSet(got, want) {
			c.rulef("error-used-by", "%s: used_by %v must equal HTTP operations %v", full, got, want)
		}
	}
	for full := range expected {
		if _, ok := c.errorUsedBy[full]; !ok {
			c.rulef("error-used-by", "%s: used_by is missing but an HTTP operation returns it", full)
		}
	}
	for code := range c.errCodeSet {
		if strings.HasPrefix(code, "COMMON_") {
			continue
		}
		if len(expected[contractid.ErrorID(code)]) == 0 {
			c.rulef("error-reachable", "%s: no HTTP operation returns this non-COMMON error", contractid.ErrorID(code))
		}
	}
}

// errorIsInternal 判断引用是否指向 internal_errors。
func (c *Checker) errorIsInternal(ref string) bool {
	code, ok := contractid.SplitError(ref)
	return ok && c.internalErrSet[code]
}
