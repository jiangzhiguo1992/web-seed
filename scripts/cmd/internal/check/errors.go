// errors.go 校验 contracts/platform/errors 下的错误码文件与 protocol 的 code 映射。
package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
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
		if stem == "_base" && !strings.HasPrefix(code, "COMMON_") {
			c.rulef("error-file-placement", "%s: errors[%d] (%s): _base.yaml only allows COMMON_* generic errors; move it to its module file", rel, i, code)
		}
		if stem != "_base" && strings.HasPrefix(code, "COMMON_") {
			c.rulef("error-file-placement", "%s: errors[%d] (%s): COMMON_* generic errors must live in _base.yaml", rel, i, code)
		}
		if stem == "common" {
			if kind, _ := m["kind"].(string); kind != "wire" {
				c.rulef("error-file-placement", "%s: errors[%d] (%s): common.yaml only allows wire entries", rel, i, code)
			}
		}
	}
}

// checkErrorOwnerModule 校验错误文件的 owner_module 已登记。
func (c *Checker) checkErrorOwnerModule(rel, owner string, modules moduleSet) {
	if owner == "" {
		return
	}
	name, ok := moduleName(owner)
	if !ok || !modules[name] {
		c.rulef("error-owner-module", "%s: owner_module %s is not in platform.registry.modules", rel, owner)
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
	for stem := range fileSet {
		if stem == "_base" {
			continue
		}
		if !modules[stem] {
			c.rulef("error-file-registry", "contracts/platform/errors/%s.yaml: file has no matching module in platform.registry.modules", stem)
		}
	}
}

// checkErrorEntryVariant 校验单列表的暴露面字段组合。
func (c *Checker) checkErrorEntryVariant(rel string, i int, m map[string]any) {
	has := func(key string) bool { _, ok := m[key]; return ok }
	kind, _ := m["kind"].(string)
	switch kind {
	case "wire":
		for _, key := range []string{"i18n", "used_by"} {
			if !has(key) {
				c.rulef("error-entry-variant", "%s: errors[%d] (%s): wire entry requires %s", rel, i, m["id"], key)
			}
		}
		for _, key := range []string{"log_level", "message"} {
			if has(key) {
				c.rulef("error-entry-variant", "%s: errors[%d] (%s): wire entry must not declare %s", rel, i, m["id"], key)
			}
		}
	case "internal":
		for _, key := range []string{"log_level", "message"} {
			if !has(key) {
				c.rulef("error-entry-variant", "%s: errors[%d] (%s): internal entry requires %s", rel, i, m["id"], key)
			}
		}
		if has("i18n") {
			c.rulef("error-entry-variant", "%s: errors[%d] (%s): internal entry must not declare i18n", rel, i, m["id"])
		}
	}
}

// checkErrorEntryText 禁止错误条目的字段值出现 CJK 文本；wire 文案只能走 i18n 引用。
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

// checkErrorI18n 校验 wire 错误的 i18n 由 module 与 code 派生。
func (c *Checker) checkErrorI18n(rel string, i int, m map[string]any, module string) {
	code, _ := m["id"].(string)
	i18n, _ := m["i18n"].(string)
	if code == "" || i18n == "" {
		return
	}
	var want string
	if module == "base" {
		// base 承载跨模块通用错误；COMMON_* 文案直接落在 platform.i18n.base.<code 去掉 COMMON_>。
		want = "platform.i18n.base." + strings.ToLower(strings.TrimPrefix(code, "COMMON_"))
	} else {
		rest := strings.Replace(strings.ToLower(code), "_", ".", 1)
		if module != "" && strings.HasPrefix(rest, module+".") {
			rest = strings.TrimPrefix(rest, module+".")
		}
		want = "platform.i18n." + module + "." + rest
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

// checkErrorFiles 读取全部错误文件，建立 wire/internal 集合与传输映射索引。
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
	policy, policyErr := openapispec.LoadHTTPPolicy(c.root)
	if policyErr != nil {
		c.rulef("http-error-codes", "contracts/platform/protocol/http/errors.yaml: %v", policyErr)
	}
	catalog, err := i18nusage.Load(c.root)
	if err != nil {
		c.rulef("error-i18n-catalog", "contracts/platform/i18n: %v", err)
	}

	c.errCodeSet = map[string]bool{}
	c.wireErrSet = map[string]bool{}
	c.internalErrSet = map[string]bool{}
	c.internalErrFull = map[string]bool{}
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
	wireErrors := map[string]string{}
	internalErrors := map[string]string{}
	for _, file := range files {
		rel := relPath(c.root, file)
		stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		module := stem
		if stem == "_base" {
			module = "base"
		}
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
		wantID := contractid.PrefixID("platform.errors.", module)
		if id, _ := doc["id"].(string); id != wantID {
			c.rulef("schema.id-from-file", "%s: id must be %s, got %q", rel, wantID, id)
		}
		if stem != "_base" {
			owner, _ := doc["owner_module"].(string)
			c.checkErrorOwnerModule(rel, owner, modules)
		}
		fileSet[stem] = true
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
				wireErrors[fullID] = module
				c.errorUsedBy[fullID] = usedByRefs(m["used_by"])
				c.checkErrorI18n(rel, i, m, module)
				c.checkErrorI18nCatalog(rel, i, m, catalog.Texts, catalog.Locales)
				if mapping, ok := policy.ErrorCodes.Codes[fullID]; ok {
					c.errorStatus[code] = mapping.Status
					c.errorBizCode[code] = mapping.BizCode
				}
			case "internal":
				c.internalErrSet[code] = true
				c.internalErrFull[fullID] = true
				internalErrors[fullID] = module
				c.errorUsedBy[fullID] = usedByRefs(m["used_by"])
			}
		}
	}
	c.checkErrorFileRegistry(modules, fileSet)
	c.checkErrorCodeMapping(policy, wireErrors, internalErrors)
	c.checkErrorLocales(catalog.Texts)
	if policy.HasErrorCodes && policy.ErrorSuccessCode != 0 {
		c.rulef("schema.limit", "platform.http.wire: envelope.success_code must be 0")
	}
	if fallback := policy.ErrorCodes.WireMappingFallback; fallback != "" {
		c.checkWireMappingFallback(policy, fallback)
	}
	c.checkWireMappings(policy)
}

// checkWireMappings 校验平台级 internal → wire 转换表。
// kind 约束在这里硬校验：key 必须是 wire，值必须是 internal，且每个 internal 全局只能映射一次。
func (c *Checker) checkWireMappings(policy openapispec.HTTPPolicy) {
	if c.internalWireTarget == nil {
		c.internalWireTarget = map[string]string{}
	}
	if c.platformInternalTarget == nil {
		c.platformInternalTarget = map[string]string{}
	}
	for wire, internal := range policy.ErrorCodes.WireMappings {
		if wire == "" || !c.wireErrSet[wire] {
			c.rulef("error-code-mapping", "wire_mappings.%s must be a wire error", wire)
			continue
		}
		module, short, ok := contractid.SplitError(wire)
		if !ok || module != "base" || !strings.HasPrefix(short, "COMMON_") {
			c.rulef("error-code-mapping", "wire_mappings.%s must be a base-module COMMON_* baseline error", wire)
			continue
		}
		status := c.errorStatus[short]
		if status == 0 {
			c.rulef("error-code-mapping", "wire_mappings.%s must have an error_codes entry", wire)
		} else if !containsInt(policy.Always, status) {
			c.rulef("error-code-mapping", "wire_mappings.%s status %d must be an error_responses.always baseline", wire, status)
		}
		for _, target := range internal {
			if !c.internalErrFull[target] {
				c.rulef("error-code-mapping", "wire_mappings.%s: %s must be an internal error", wire, target)
				continue
			}
			if prev, ok := c.internalWireTarget[target]; ok {
				c.rulef("error-code-mapping", "%s is mapped to both %s and %s", target, prev, wire)
				continue
			}
			c.internalWireTarget[target] = wire
			c.platformInternalTarget[target] = wire
		}
	}
}

// checkErrorCodeMapping 校验 wire errors 与 protocol 的 code 映射一一对应。
func (c *Checker) checkErrorCodeMapping(policy openapispec.HTTPPolicy, wireErrors, internalErrors map[string]string) {
	if !policy.HasErrorCodes {
		return
	}
	wireModules := map[string]bool{}
	for full, module := range wireErrors {
		mapping, ok := policy.ErrorCodes.Codes[full]
		if !ok {
			if c.hasProtocolUse(full) {
				c.rulef("error-code-mapping", "%s: backend wire error has no error_codes.codes entry", full)
			}
			continue
		}
		bounds, ok := policy.ErrorCodes.CodeBizRanges[module]
		if !ok {
			c.rulef("error-code-mapping", "%s: code_biz_ranges.%s is missing", full, module)
			continue
		}
		if mapping.BizCode < bounds.Min || mapping.BizCode > bounds.Max {
			c.rulef("error-code-mapping", "%s: biz_code %d is not in code_biz_ranges.%s [%d,%d]", full, mapping.BizCode, module, bounds.Min, bounds.Max)
		}
		wireModules[module] = true
	}
	for full := range policy.ErrorCodes.Codes {
		if _, ok := wireErrors[full]; !ok {
			c.rulef("error-code-mapping", "%s: error_codes.codes must reference a wire error", full)
		}
	}
	for full := range internalErrors {
		if _, ok := policy.ErrorCodes.Codes[full]; ok {
			c.rulef("error-code-mapping", "%s: internal error must not have an error_codes.codes entry", full)
		}
	}
	for module := range policy.ErrorCodes.CodeBizRanges {
		if !wireModules[module] {
			c.rulef("schema.ref", "platform.http.errors: code_biz_ranges.%s has no wire errors", module)
		}
	}
}

// hasProtocolUse 判断错误是否被协议契约引用。
func (c *Checker) hasProtocolUse(full string) bool {
	for _, ref := range c.errorUsedBy[full] {
		if strings.HasPrefix(ref.ID, "cap.protocols.") {
			return true
		}
	}
	return false
}

// checkWireMappingFallback 校验平台兜底仍指向 common 模块的 COMMON_* wire 错误，且状态是 always 基线。
func (c *Checker) checkWireMappingFallback(policy openapispec.HTTPPolicy, target string) {
	module, short, ok := contractid.SplitError(target)
	if !ok || module != "base" || !strings.HasPrefix(short, "COMMON_") || !c.wireErrSet[target] || c.errorStatus[short] == 0 {
		c.rulef("error-code-mapping", "wire_mapping_fallback %s must be a base-module COMMON_* wire error with a code mapping", target)
		return
	}
	if status := c.errorStatus[short]; !containsInt(policy.Always, status) {
		c.rulef("error-code-mapping", "wire_mapping_fallback %s status %d must be an error_responses.always baseline", target, status)
	}
}

// checkErrorUsedBy 校验 errors[].used_by 等于 contracts 下引用该错误的契约文件集合与次数，并检查可达性。
// 在 HTTP bindings 加载后调用。
func (c *Checker) pageErrorUsedBy() map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, page := range c.pages {
		if page == nil || page.ID == "" {
			continue
		}
		for _, action := range page.Actions {
			for _, step := range action.Steps {
				for _, entry := range step.Errors {
					if entry.Code == "" {
						continue
					}
					if out[entry.Code] == nil {
						out[entry.Code] = map[string]int{}
					}
					out[entry.Code][page.ID]++
				}
			}
		}
	}
	return out
}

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
	expected := map[string]map[string]int{}
	pageExpected := c.pageErrorUsedBy()
	files := map[string]bool{}
	for file := range c.httpFiles {
		files[file] = true
	}
	for _, info := range c.httpOps {
		if info.FileID != "" {
			files[info.FileID] = true
		}
		for _, codes := range info.StatusErrors {
			for full := range codes {
				if expected[full] == nil {
					expected[full] = map[string]int{}
				}
				expected[full][info.FileID]++
			}
		}
	}
	for full, got := range c.errorUsedBy {
		_, code, ok := contractid.SplitError(full)
		var want []i18nusage.Ref
		switch {
		case usage != nil:
			want = usage[full]
		case c.internalErrFull[full]:
			want = got // 局部夹具没有 contracts 源文件，无法重新统计
		case ok && strings.HasPrefix(code, "COMMON_"):
			want = refsFromSet(files)
		case ok && c.errorStatus[code] != 0:
			want = refsFromCounts(expected[full])
		default:
			want = refsFromCounts(pageExpected[full])
		}
		if !sameUseRefs(got, want) {
			c.rulef("error-used-by", "%s: used_by %v must equal contract files %v", full, got, want)
		}
	}
	for full := range expected {
		if _, ok := c.errorUsedBy[full]; !ok {
			c.rulef("error-used-by", "%s: used_by is missing but a protocol file references it", full)
		}
	}
	for full := range c.errorUsedBy {
		_, code, ok := contractid.SplitError(full)
		if !ok || strings.HasPrefix(code, "COMMON_") || c.errorStatus[code] == 0 {
			continue
		}
		if len(expected[full]) == 0 {
			c.rulef("error-reachable", "%s: no HTTP operation returns this non-COMMON error", full)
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

// errorIsInternal 判断引用是否指向 internal 条目。
func (c *Checker) errorIsInternal(ref string) bool {
	_, code, ok := contractid.SplitError(ref)
	return ok && c.internalErrSet[code]
}

// errorIsInternalFull 判断全路径引用是否指向 internal 条目。
func (c *Checker) errorIsInternalFull(ref string) bool {
	return c.internalErrFull[ref]
}
