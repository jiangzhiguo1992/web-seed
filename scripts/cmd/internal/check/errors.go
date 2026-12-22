// errors.go 校验 contracts/platform/errors 下的错误码文件与 protocol 的 code 映射。
package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

// checkErrorFilePlacement 约束字段只出现在固定文件：
// _base 承载跨模块通用错误且不写 owner_module；其余文件必须写 owner_module 与 errors；common 只能写 wire 条目。
func (c *Checker) checkErrorFilePlacement(rel, stem string, doc map[string]any) {
	has := func(key string) bool { _, ok := doc[key]; return ok }
	for _, key := range []string{"naming", "common_errors"} {
		if has(key) {
			c.rulef("error-file-placement", "%s: %s is not allowed", rel, key)
		}
	}
	if stem == "_base" {
		if has("owner_module") {
			c.rulef("error-file-placement", "%s: _base.yaml must not declare owner_module", rel)
		}
	} else if !has("owner_module") {
		c.rulef("schema.required", "%s: owner_module is required", rel)
	}
	if !has("errors") {
		c.rulef("schema.required", "%s: errors is required", rel)
		return
	}
	entries := asList(doc["errors"])
	for i, raw := range entries {
		m, _ := asMap(raw)
		code, _ := m["id"].(string)
		if code == "" {
			continue
		}
		if stem == "_base" && !strings.HasPrefix(code, "Common") {
			c.rulef("error-file-placement", "%s: errors[%d] (%s): _base.yaml only allows Common* generic errors; move it to its module file", rel, i, code)
		}
		if stem != "_base" && strings.HasPrefix(code, "Common") {
			c.rulef("error-file-placement", "%s: errors[%d] (%s): Common* generic errors must live in _base.yaml", rel, i, code)
		}
		if stem == "common" {
			if kind, _ := m["kind"].(string); kind != "wire" {
				c.rulef("error-file-placement", "%s: errors[%d] (%s): common.yaml only allows wire entries", rel, i, code)
			}
		}
	}
}

// checkErrorOwnerModule 校验错误文件的 owner_module 已登记且等于文件名 stem 对应的模块。
func (c *Checker) checkErrorOwnerModule(rel, stem, owner string, modules moduleSet) {
	if owner == "" {
		return
	}
	name, ok := moduleName(owner)
	if !ok || !modules[name] {
		c.rulef("error-owner-module", "%s: owner_module %s is not in platform.registry.modules", rel, owner)
		return
	}
	if name != stem {
		c.rulef("error-owner-module", "%s: owner_module %s must equal platform.registry.modules.%s (file stem)", rel, owner, stem)
	}
}

// checkErrorFileRegistry 校验 _base 存在，且非 _base 错误文件与 registry.modules 一一对应。
func (c *Checker) checkErrorFileRegistry(modules moduleSet, fileSet map[string]bool) {
	if !fileSet["_base"] {
		c.rulef("error-file-registry", "contracts/platform/errors: missing _base.yaml for cross-module errors")
	}
	for module := range modules {
		if !fileSet[module] {
			c.rulef("error-file-registry", "contracts/platform/errors: missing %s.yaml for module %s", module, module)
		}
	}
	for module := range fileSet {
		if module == "_base" {
			continue
		}
		if !modules[module] {
			c.rulef("error-file-registry", "contracts/platform/errors: file for module %s has no matching module in platform.registry.modules", module)
		}
	}
}

// checkErrorEntryVariant 校验单条目的字段组合。
func (c *Checker) checkErrorEntryVariant(rel string, i int, m map[string]any) {
	has := func(key string) bool { _, ok := m[key]; return ok }
	kind, _ := m["kind"].(string)
	if !has("used_by") {
		c.rulef("error-entry-variant", "%s: errors[%d] (%s): %s entry requires used_by", rel, i, m["id"], kind)
	}
	switch kind {
	case "wire", "frontend":
		if !has("i18n") {
			c.rulef("error-entry-variant", "%s: errors[%d] (%s): %s entry requires i18n", rel, i, m["id"], kind)
		}
		for _, key := range []string{"log_level", "message"} {
			if has(key) {
				c.rulef("error-entry-variant", "%s: errors[%d] (%s): %s entry must not declare %s", rel, i, m["id"], kind, key)
			}
		}
	case "backend":
		for _, key := range []string{"log_level", "message"} {
			if !has(key) {
				c.rulef("error-entry-variant", "%s: errors[%d] (%s): backend entry requires %s", rel, i, m["id"], key)
			}
		}
		if has("i18n") {
			c.rulef("error-entry-variant", "%s: errors[%d] (%s): backend entry must not declare i18n", rel, i, m["id"])
		}
	default:
		c.rulef("error-entry-variant", "%s: errors[%d] (%s): unknown kind %q", rel, i, m["id"], kind)
	}
}

// checkErrorEntryText 禁止错误条目的字段值出现 CJK 文本；wire 文案只能走 i18n 引用。
func (c *Checker) checkErrorEntryText(rel, label string, i int, m map[string]any) {
	kind, _ := m["kind"].(string)
	for field, raw := range m {
		value, ok := raw.(string)
		if !ok {
			continue
		}
		if containsCJK(value) {
			c.rulef("error-entry-no-cjk", "%s: %s[%d] (%s): field %s must not contain CJK text; use an i18n reference", rel, label, i, m["id"], field)
			continue
		}
		if kind == "backend" && field == "message" {
			for _, r := range value {
				if r < 0x20 || r > 0x7e {
					c.rulef("error-entry-no-cjk", "%s: %s[%d] (%s): field message must be ASCII English developer wording", rel, label, i, m["id"])
					break
				}
			}
		}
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

// checkErrorI18n 校验 wire 错误的 i18n 由 module 与 code 派生。
func (c *Checker) checkErrorI18n(rel string, i int, m map[string]any, module string) {
	code, _ := m["id"].(string)
	i18n, _ := m["i18n"].(string)
	if code == "" || i18n == "" {
		return
	}
	var want string
	if module == "base" {
		// base 承载跨模块通用错误；Common* 文案直接落在 platform.i18n.base.strings.<code 去掉 Common 后的 PascalCase>。
		want = "platform.i18n.base.strings." + contractspec.Pascal(strings.TrimPrefix(code, "Common"))
	} else {
		rest := strings.Replace(contractspec.SnakeCase(code), "_", ".", 1)
		if module != "" && strings.HasPrefix(rest, module+".") {
			rest = strings.TrimPrefix(rest, module+".")
		}
		segs := strings.Split(rest, ".")
		for i := range segs {
			segs[i] = contractspec.Pascal(segs[i])
		}
		want = "platform.i18n." + module + ".strings." + strings.Join(segs, ".")
	}
	if i18n != want {
		c.rulef("error-i18n-derivation", "%s: errors[%d] (%s): i18n must be %s, got %s", rel, i, code, want, i18n)
	}
}

// checkErrorI18nCatalog 校验 wire 错误引用的 i18n 条目存在，且文案覆盖全部 locale。
func (c *Checker) checkErrorI18nCatalog(rel string, i int, m map[string]any, catalog map[string]map[string]string, locales []string) {
	ref, _ := m["i18n"].(string)
	if ref == "" {
		return
	}
	texts, ok := catalog[ref]
	if !ok {
		c.rulef("error-i18n-catalog", "%s: errors[%d] (%s): i18n %s is missing from platform.i18n", rel, i, m["id"], ref)
		return
	}
	for _, locale := range locales {
		if strings.TrimSpace(texts[locale]) == "" {
			c.rulef("error-i18n-catalog", "%s: errors[%d] (%s): i18n %s is missing locale %s", rel, i, m["id"], ref, locale)
		}
	}
}

// checkErrorLocales 校验 platform.i18n 在 locale JSON 中的值。
func (c *Checker) checkErrorLocales(catalog map[string]map[string]string) {
	expected := map[string]map[string]string{}
	for key, texts := range catalog {
		expected[key] = texts
	}
	if len(expected) == 0 {
		return
	}
	if _, err := os.Stat(filepath.Join(c.root, "Makefile")); err != nil {
		return // 只拷贝 contracts/ 的局部夹具没有前端资源
	}
	project, err := c.loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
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

// checkErrorLocaleFile 校验单个 locale 文件的值等于 platform.i18n。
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

// checkErrorFiles 读取全部错误文件，建立 wire/frontend/backend 集合与传输映射索引。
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
	c.invalidateTypeExprCache()
	c.checkRules(schema)
	policy, policyErr := openapispec.LoadHTTPPolicy(c.root)
	if policyErr != nil {
		c.rulef("http-error-codes", "contracts/platform/protocol/http/response.yaml: %v", policyErr)
	}
	catalog, err := i18nusage.Load(c.root)
	if err != nil {
		c.rulef("error-i18n-catalog", "contracts/platform/i18n: %v", err)
	}
	c.i18nTexts = map[string]bool{}
	for key := range catalog.Texts {
		c.i18nTexts[key] = true
	}
	c.errorI18n = map[string]string{}

	c.errCodeSet = map[string]bool{}
	c.wireErrSet = map[string]bool{}
	c.frontendErrSet = map[string]bool{}
	c.frontendErrFull = map[string]bool{}
	c.backendErrSet = map[string]bool{}
	c.backendErrFull = map[string]bool{}
	c.internalWireTarget = map[string]string{}
	c.platformInternalTarget = map[string]string{}
	c.errorStatus = map[string]int{}
	c.errorBizCode = map[string]int{}
	c.errorUsedBy = map[string][]i18nusage.Ref{}
	modules, err := loadModuleNames(c.root)
	if err != nil {
		c.rulef("error-file-registry", "contracts/platform/registry.yaml: %v", err)
		modules = moduleSet{}
	}
	seenCode := map[string]string{}
	fileSet := map[string]bool{}
	for _, file := range files {
		rel := relPath(c.root, file)
		stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		module := stem
		if stem == "_base" {
			module = "base"
		}
		doc, err := c.loadYAML(file)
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
		wantID := contractid.PrefixID("platform.errors.", module)
		if id, _ := doc["id"].(string); id != wantID {
			c.rulef("schema.id-from-file", "%s: id must be %s, got %q", rel, wantID, id)
		}
		if stem != "_base" {
			owner, _ := doc["owner_module"].(string)
			c.checkErrorOwnerModule(rel, stem, owner, modules)
		}
		if stem == "_base" {
			fileSet[stem] = true
		} else {
			fileSet[stem] = true
		}
		entries := asList(doc["errors"])
		for i, raw := range entries {
			m, _ := asMap(raw)
			code, _ := m["id"].(string)
			if code == "" {
				continue
			}
			if prev, ok := seenCode[code]; ok {
				if prev != rel {
					c.rulef("schema.unique", "%s: duplicate error code %s (also in %s)", rel, code, prev)
				}
			} else {
				seenCode[code] = rel
			}
			c.checkErrorEntryText(rel, "errors", i, m)
			c.checkErrorEntryVariant(rel, i, m)
			kind, _ := m["kind"].(string)
			fullID := contractid.ErrorID(module, code)
			switch kind {
			case "wire":
				c.errCodeSet[code] = true
				c.wireErrSet[fullID] = true
				c.errorUsedBy[fullID] = usedByRefs(m["used_by"])
				c.checkErrorI18n(rel, i, m, module)
				c.checkErrorI18nCatalog(rel, i, m, catalog.Texts, catalog.Locales)
				if i18n, _ := m["i18n"].(string); i18n != "" {
					c.errorI18n[fullID] = i18n
				}
				if mapping, ok := policy.ErrorCodes.Errors[fullID]; ok {
					c.errorStatus[code] = mapping.Status
					c.errorBizCode[code] = mapping.Code
				}
			case "frontend":
				c.frontendErrSet[code] = true
				c.frontendErrFull[fullID] = true
				c.errorUsedBy[fullID] = usedByRefs(m["used_by"])
				c.checkErrorI18n(rel, i, m, module)
				c.checkErrorI18nCatalog(rel, i, m, catalog.Texts, catalog.Locales)
				if i18n, _ := m["i18n"].(string); i18n != "" {
					c.errorI18n[fullID] = i18n
				}
			case "backend":
				c.backendErrSet[code] = true
				c.backendErrFull[fullID] = true
				c.errorUsedBy[fullID] = usedByRefs(m["used_by"])
			}
		}
	}
	c.checkErrorFileRegistry(modules, fileSet)
	c.checkErrorLocales(catalog.Texts)
}

// checkErrorUsedBy 校验 errors[].used_by 等于 contracts 下引用该错误的契约文件集合与次数。
// platform.protocol.http.response 的 errors / wire_mappings 会直接引用全部错误，因此这里只做直接扫描。
func (c *Checker) checkErrorUsedBy() {
	var usage map[string][]i18nusage.Ref
	if c.root != "" {
		var err error
		usage, err = i18nusage.ScanReferences(c.root, i18nusage.ErrorRefRe, []string{
			filepath.Join(c.root, "contracts/platform/errors"),
			filepath.Join(c.root, "contracts/platform/i18n"),
		})
		if err != nil {
			c.rulef("error-used-by", "%s: %v", c.root, err)
			usage = nil
		}
	}
	for full, got := range c.errorUsedBy {
		if usage == nil {
			continue // 局部夹具没有 contracts 源文件，无法重新统计
		}
		want := usage[full]
		if !sameUseRefs(got, want) {
			c.rulef("error-used-by", "%s: used_by %v must equal contract files %v", full, got, want)
		}
	}
}

// usedByRefs 读取 errors[].used_by 的 { id, count } 列表。
func usedByRefs(raw any) []i18nusage.Ref {
	out := []i18nusage.Ref{}
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		id, _ := m["id"].(string)
		count, _ := toInt(m["count"])
		if id != "" {
			out = append(out, i18nusage.Ref{ID: id, Count: count})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// refsFromSet 把文件集合转成按 id 排序的 used_by 列表。
func refsFromSet(set map[string]bool) []i18nusage.Ref {
	out := make([]i18nusage.Ref, 0, len(set))
	for id := range set {
		out = append(out, i18nusage.Ref{ID: id, Count: 1})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// refsFromCounts 把文件 → 次数转成按 id 排序的 used_by 列表。
func refsFromCounts(counts map[string]int) []i18nusage.Ref {
	out := make([]i18nusage.Ref, 0, len(counts))
	for id, count := range counts {
		out = append(out, i18nusage.Ref{ID: id, Count: count})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func sameUseRefs(a, b []i18nusage.Ref) bool {
	if len(a) != len(b) {
		return false
	}
	as := append([]i18nusage.Ref{}, a...)
	bs := append([]i18nusage.Ref{}, b...)
	sort.Slice(as, func(i, j int) bool { return as[i].ID < as[j].ID })
	sort.Slice(bs, func(i, j int) bool { return bs[i].ID < bs[j].ID })
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

// errorOwnerMismatch 判断错误码归属是否越界：允许 _base（base）与 system，其余必须等于 owner_module 的模块名。
func (c *Checker) errorOwnerMismatch(ref, ownerModule string) bool {
	module, _, ok := contractid.SplitError(ref)
	if !ok || module == "base" || module == "system" {
		return false
	}
	owner, ok := moduleName(ownerModule)
	if !ok {
		return false
	}
	return module != owner
}

// collectErrorRefs 递归收集任意 YAML 值中的 platform.errors.* 全路径引用。
func collectErrorRefs(v any, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for _, child := range x {
			collectErrorRefs(child, out)
		}
	case []any:
		for _, child := range x {
			collectErrorRefs(child, out)
		}
	case string:
		for _, match := range i18nusage.ErrorRefRe.FindAllString(x, -1) {
			out[match] = true
		}
	}
}

// errorIsBackend 判断引用是否指向 backend 条目（仅后端，不随协议返回）。
func (c *Checker) errorIsBackend(ref string) bool {
	_, code, ok := contractid.SplitError(ref)
	return ok && c.backendErrSet[code]
}

// errorIsBackendFull 判断全路径引用是否指向 backend 条目。
func (c *Checker) errorIsBackendFull(ref string) bool {
	return c.backendErrFull[ref]
}

// errorIsFrontend 判断引用是否指向 frontend 条目。
func (c *Checker) errorIsFrontend(ref string) bool {
	_, code, ok := contractid.SplitError(ref)
	return ok && c.frontendErrSet[code]
}

// errorIsFrontendFull 判断全路径引用是否指向 frontend 条目。
func (c *Checker) errorIsFrontendFull(ref string) bool {
	return c.frontendErrFull[ref]
}
