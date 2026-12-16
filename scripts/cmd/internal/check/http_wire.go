// http_wire.go 校验 platform.protocol.http.response 与分页约定。
package check

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

func (c *Checker) checkHTTPResponsePolicy(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	// status_mapping_rules：key 覆盖 1xx-5xx，4xx/5xx 必须绑定 OpenAPI 响应组件。
	used := map[string]int{}
	for status, rule := range policy.ErrorCodes.StatusMappingRules {
		if status < 100 || status > 599 {
			c.rulef("http-response-statuses", "%s: status_mapping_rules.%d must be 100-599", rel, status)
			continue
		}
		if strings.TrimSpace(rule.When) == "" {
			c.rulef("http-response-statuses", "%s: status_mapping_rules.%d.when must not be empty", rel, status)
		}
		name := strings.TrimSpace(rule.OpenAPIComponents)
		if name == "" {
			if status >= 400 {
				c.rulef("http-response-statuses", "%s: status_mapping_rules.%d.openapi_components must not be empty", rel, status)
			}
			continue
		}
		used[name]++
		if used[name] > 1 {
			c.rulef("http-response-statuses", "%s: components.responses.%s is used by multiple status_mapping_rules entries", rel, name)
		}
	}
	requireHeader := func(name string) {
		for _, header := range policy.Headers.Response {
			if strings.EqualFold(header.Name, name) {
				if header.Source != "server" {
					c.rulef("http-headers", "%s: response header %s must have source server", rel, name)
				}
				return
			}
		}
		c.rulef("http-headers", "%s: response headers must register %s", rel, name)
	}
	if _, ok := policy.ErrorCodes.StatusMappingRules[201]; ok {
		requireHeader("Location")
	}
	for _, status := range []int{423, 429, 503} {
		if _, ok := policy.ErrorCodes.StatusMappingRules[status]; ok {
			requireHeader("Retry-After")
		}
	}
	requireHeader("Deprecation")
	requireHeader("Sunset")
	if policy.HasErrorCodes {
		c.checkHTTPCodeMappingPolicy(rel, policy)
	}
}

// checkHTTPPagination 校验 operation 的分页参数与 Page 响应。
func (c *Checker) checkHTTPPagination(rel, method, path string, op map[string]any, target serviceMeta, schemas map[string]any) {
	params := map[string]map[string]any{}
	for _, raw := range asList(op["parameters"]) {
		param, _ := asMap(raw)
		if in, _ := param["in"].(string); in == "query" {
			name, _ := param["name"].(string)
			params[name] = param
		}
	}
	_, hasOffset := params["offset"]
	_, hasLimit := params["limit"]
	if hasOffset != hasLimit {
		c.rulef("http-pagination", "%s %s %s: offset and limit must appear together", rel, method, path)
		return
	}
	for _, alias := range []string{"page", "page_size", "per_page", "skip", "take", "cursor"} {
		if params[alias] != nil {
			c.rulef("http-pagination", "%s %s %s: query parameter %s is not allowed; use offset/limit", rel, method, path, alias)
		}
	}
	if !hasOffset {
		return
	}
	checkInt := func(name, key string, want int) {
		schema, _ := asMap(params[name]["schema"])
		got, ok := toInt(schema[key])
		if !ok || got != want {
			c.rulef("http-pagination", "%s %s %s: %s %s must be %d", rel, method, path, name, key, want)
		}
	}
	checkParam := func(name string, wantMin, wantMax, wantDefault int) {
		param := params[name]
		schema, _ := asMap(param["schema"])
		if typ, _ := schema["type"].(string); typ != "integer" {
			c.rulef("http-pagination", "%s %s %s: %s must be integer", rel, method, path, name)
		}
		checkInt(name, "minimum", wantMin)
		if wantMax > 0 {
			checkInt(name, "maximum", wantMax)
		}
		checkInt(name, "default", wantDefault)
	}
	checkParam("offset", 0, 0, 0)
	checkParam("limit", 1, 100, 20)

	foundPage := false
	responses, _ := asMap(op["responses"])
	for status, raw := range responses {
		code := 0
		fmt.Sscanf(status, "%d", &code)
		if code < 200 || code >= 300 {
			continue
		}
		resp, _ := asMap(raw)
		content, _ := asMap(resp["content"])
		for _, rawMedia := range content {
			media, _ := asMap(rawMedia)
			schema, _ := asMap(media["schema"])
			ref, _ := schema["$ref"].(string)
			if !strings.HasPrefix(ref, "#/components/schemas/") {
				continue
			}
			name := strings.TrimPrefix(ref, "#/components/schemas/")
			comp, _ := asMap(schemas[name])
			kind, typeID := httpComponentSource(comp)
			if kind != "service" {
				continue
			}
			if typ, ok := contractid.ServiceSchemaID(typeID); ok && strings.HasSuffix(typ, "Page") {
				foundPage = true
				c.checkPageSchema(rel, method, path, typeID, target)
			}
		}
	}
	if !foundPage {
		c.rulef("http-pagination", "%s %s %s: paginated operation must return a Page schema", rel, method, path)
	}
}

// checkPageSchema 校验 Page 响应包含 items/offset/limit/has_more。
func (c *Checker) checkPageSchema(rel, method, path, typeID string, target serviceMeta) {
	typ, ok := contractid.ServiceSchemaID(typeID)
	if !ok {
		return
	}
	def := target.typeSchemas[typ]
	if def == nil {
		c.rulef("http-pagination", "%s %s %s: Page schema %s is not defined by the bound service", rel, method, path, typeID)
		return
	}
	props := schemaPropertyMap(def["properties"])
	for _, field := range []string{"items", "offset", "limit", "has_more"} {
		if props[field] == nil {
			c.rulef("http-pagination", "%s %s %s: Page schema %s missing %s", rel, method, path, typeID, field)
		}
	}
}

// checkHTTPCodeMappingPolicy 校验 response.yaml 的码表与 platform.errors 的双向覆盖。
// 在 checkErrorFiles 之后调用，c.wireErrSet / c.backendErrFull 已就绪。
func (c *Checker) checkHTTPCodeMappingPolicy(rel string, policy openapispec.HTTPPolicy) {
	if c.wireErrSet == nil || c.backendErrFull == nil {
		return // 局部夹具未加载 platform.errors
	}
	modules, err := loadModuleNames(c.root)
	if err != nil {
		c.rulef("http-error-codes", "%s: load registry modules: %v", rel, err)
		return
	}
	wantModules := map[string]bool{"base": true}
	for name := range modules {
		wantModules[name] = true
	}
	ranges := policy.ErrorCodes.CodeMappingRules.Ranges
	codes := policy.ErrorCodes.CodeMappingRules.Codes
	usedCodes := map[int]string{}
	usedPairs := map[string]string{}
	for _, full := range sortedErrorKeys(policy.ErrorCodes.Codes) {
		mapping := policy.ErrorCodes.Codes[full]
		if mapping.Status < 400 {
			c.rulef("http-error-codes", "%s: codes.%s status %d must be a client/server error", rel, full, mapping.Status)
		}
		if _, ok := policy.ErrorCodes.StatusMappingRules[mapping.Status]; !ok {
			c.rulef("http-error-codes", "%s: codes.%s status %d is not declared in status_mapping_rules", rel, full, mapping.Status)
		}
		if prev, ok := usedCodes[mapping.Code]; ok {
			c.rulef("http-error-codes", "%s: code %d of %s duplicates %s", rel, mapping.Code, full, prev)
		} else {
			usedCodes[mapping.Code] = full
		}
		pair := fmt.Sprintf("%d/%d", mapping.Status, mapping.Code)
		if prev, ok := usedPairs[pair]; ok {
			c.rulef("http-error-codes", "%s: status %d + code %d of %s duplicates %s", rel, mapping.Status, mapping.Code, full, prev)
		} else {
			usedPairs[pair] = full
		}
	}
	for module := range wantModules {
		if _, ok := ranges[module]; !ok {
			c.rulef("http-error-codes", "%s: code_mapping_rules.%s.ranges is required", rel, module)
		}
		if _, ok := codes[module]; !ok {
			c.rulef("http-error-codes", "%s: code_mapping_rules.%s.codes is required", rel, module)
		}
	}
	for module := range ranges {
		if !wantModules[module] {
			c.rulef("http-error-codes", "%s: code_mapping_rules.%s is not a registry module", rel, module)
		}
	}
	for module := range codes {
		if !wantModules[module] {
			c.rulef("http-error-codes", "%s: code_mapping_rules.%s.codes is not a registry module", rel, module)
		}
	}
	var list []openapispec.BizRange
	for module, bounds := range ranges {
		if bounds.Max-bounds.Min+1 != 10000 {
			c.rulef("http-error-codes", "%s: code_mapping_rules.%s.ranges must span exactly 10000 codes", rel, module)
		}
		if bounds.Min <= policy.ErrorSuccessCode {
			c.rulef("http-error-codes", "%s: code_mapping_rules.%s.ranges.min must be greater than success code", rel, module)
		}
		if bounds.Min > bounds.Max {
			c.rulef("http-error-codes", "%s: code_mapping_rules.%s.ranges max must be >= min", rel, module)
		}
		list = append(list, bounds)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Min < list[j].Min })
	for i := 1; i < len(list); i++ {
		if list[i].Min <= list[i-1].Max {
			c.rulef("http-error-codes", "%s: code_mapping_rules.ranges overlap at %d", rel, list[i].Min)
		}
	}
	moduleCodes := map[string]map[int]bool{}
	for full := range c.wireErrSet {
		mapping, ok := policy.ErrorCodes.Codes[full]
		if !ok {
			continue
		}
		module := errorModuleOf(full)
		if moduleCodes[module] == nil {
			moduleCodes[module] = map[int]bool{}
		}
		moduleCodes[module][mapping.Code] = true
	}
	for _, module := range sortedCodeModules(codes) {
		listed := map[int]bool{}
		for _, item := range codes[module] {
			bounds, ok := ranges[module]
			if !ok {
				continue
			}
			if item.Code < bounds.Min || item.Code > bounds.Max {
				c.rulef("http-error-codes", "%s: code_mapping_rules.%s.codes code %d is outside [%d,%d]", rel, module, item.Code, bounds.Min, bounds.Max)
			}
			if _, ok := usedCodes[item.Code]; !ok {
				c.rulef("http-error-codes", "%s: code_mapping_rules.%s.codes code %d is not used by any wire error", rel, module, item.Code)
			}
			if !moduleCodes[module][item.Code] {
				c.rulef("http-error-codes", "%s: code_mapping_rules.%s.codes code %d is not a wire error of module %s", rel, module, item.Code, module)
			}
			listed[item.Code] = true
		}
		for code := range moduleCodes[module] {
			if !listed[code] {
				c.rulef("http-error-codes", "%s: code_mapping_rules.%s.codes is missing wire code %d", rel, module, code)
			}
		}
	}
	if fallback := policy.ErrorCodes.WireMappingFallback; fallback != "" {
		if _, ok := policy.ErrorCodes.Codes[fallback]; !ok {
			c.rulef("http-error-codes", "%s: wire_mapping_fallback %s must be declared in codes", rel, fallback)
		}
		if !c.wireErrSet[fallback] {
			c.rulef("http-error-codes", "%s: wire_mapping_fallback %s must be a wire error", rel, fallback)
		}
	}
	// 每个 wire 错误都必须有 code 映射；backend/frontend 不得出现。
	for full := range c.wireErrSet {
		if _, ok := policy.ErrorCodes.Codes[full]; !ok {
			c.rulef("http-error-codes", "%s: wire error %s has no codes entry", rel, full)
		}
	}
	for full := range policy.ErrorCodes.Codes {
		if !c.wireErrSet[full] {
			c.rulef("http-error-codes", "%s: codes.%s must be a wire error", rel, full)
		}
	}
	// wire_mappings 必须覆盖全部 backend 错误；键必须已登记 wire，目标列表非空且唯一映射。
	mapped := map[string]bool{}
	for wire, targets := range policy.ErrorCodes.WireMappings {
		if _, ok := policy.ErrorCodes.Codes[wire]; !ok {
			c.rulef("http-error-codes", "%s: wire_mappings.%s must be a mapped wire error", rel, wire)
		}
		if !c.wireErrSet[wire] {
			c.rulef("http-error-codes", "%s: wire_mappings.%s must be a wire error", rel, wire)
		}
		if len(targets) == 0 {
			c.rulef("http-error-codes", "%s: wire_mappings.%s must have at least one target", rel, wire)
		}
		status := 0
		if mapping, ok := policy.ErrorCodes.Codes[wire]; ok {
			status = mapping.Status
		}
		if status != 0 {
			if _, ok := policy.ErrorCodes.StatusMappingRules[status]; !ok {
				c.rulef("http-error-codes", "%s: wire_mappings.%s status %d is not in status_mapping_rules", rel, wire, status)
			}
		}
		for _, target := range targets {
			if !c.backendErrFull[target] {
				c.rulef("http-error-codes", "%s: wire_mappings.%s target %s must be a backend error", rel, wire, target)
				continue
			}
			if mapped[target] {
				c.rulef("http-error-codes", "%s: backend error %s is mapped more than once", rel, target)
			}
			mapped[target] = true
		}
	}
	for full := range c.backendErrFull {
		if !mapped[full] {
			c.rulef("http-error-codes", "%s: backend error %s has no wire_mappings entry", rel, full)
		}
	}
}

func sortedErrorKeys(codes map[string]openapispec.WireErrorCode) []string {
	out := make([]string, 0, len(codes))
	for full := range codes {
		out = append(out, full)
	}
	sort.Strings(out)
	return out
}

func sortedCodeModules(codes map[string][]openapispec.ModuleCode) []string {
	out := make([]string, 0, len(codes))
	for module := range codes {
		out = append(out, module)
	}
	sort.Strings(out)
	return out
}

// errorModuleOf 从 platform.errors.<module>.errors.<CODE> 取模块段。
func errorModuleOf(full string) string {
	parts := strings.Split(full, ".")
	if len(parts) != 5 || parts[0] != "platform" || parts[1] != "errors" || parts[3] != "errors" {
		return ""
	}
	return parts[2]
}
