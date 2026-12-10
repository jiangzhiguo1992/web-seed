// http_wire.go 校验 platform.http.wire 与分页约定。
package check

import (
	"fmt"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

func (c *Checker) checkHTTPWire(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	checkStatusClass := func(name string, values []int, min, max int) {
		seen := map[int]bool{}
		for i, value := range values {
			if value < min || value > max {
				c.rulef("http-wire", "%s: status_codes.%s[%d]=%d must be %d-%d", rel, name, i, value, min, max)
			}
			if seen[value] {
				c.rulef("http-wire", "%s: status_codes.%s duplicate %d", rel, name, value)
			}
			seen[value] = true
			if i > 0 && values[i-1] >= value {
				c.rulef("http-wire", "%s: status_codes.%s must be ascending", rel, name)
			}
		}
	}
	checkStatusClass("success", policy.SuccessCodes, 200, 299)
	checkStatusClass("client_error", policy.ClientErrorCodes, 400, 499)
	checkStatusClass("server_error", policy.ServerErrorCodes, 500, 599)
	all := map[int]string{}
	for name, values := range map[string][]int{"success": policy.SuccessCodes, "client_error": policy.ClientErrorCodes, "server_error": policy.ServerErrorCodes} {
		for _, value := range values {
			if prev, ok := all[value]; ok {
				c.rulef("http-wire", "%s: status %d appears in both %s and %s", rel, value, prev, name)
			}
			all[value] = name
		}
	}
	for group, values := range map[string][]int{"always": policy.Always, "secured": policy.Secured, "body": policy.Body, "deprecated": policy.Deprecated} {
		for _, value := range values {
			if class := all[value]; class != "client_error" && class != "server_error" {
				c.rulef("http-wire", "%s: error_responses.%s status %d must be a client/server error", rel, group, value)
			}
		}
	}
	wantBodyTypes := map[string]bool{"json": true, "form": true, "multipart": true, "text": true, "binary": true}
	if len(policy.BodyTypes) != len(wantBodyTypes) {
		c.rulef("http-wire", "%s: body_types must declare exactly json/form/multipart/text/binary", rel)
	}
	for kind := range wantBodyTypes {
		if _, ok := policy.BodyTypes[kind]; !ok {
			c.rulef("http-wire", "%s: body_types.%s is required", rel, kind)
		}
	}
	if policy.ErrorSuccessCode != 0 {
		c.rulef("http-wire", "%s: envelope.success_code must be 0", rel)
	}
	if policy.CodeMin != 1000 || policy.CodeMax != 9999 {
		c.rulef("http-wire", "%s: envelope.code_min/code_max must be 1000/9999", rel)
	}
	if policy.ErrorSuccessCode != 0 {
		c.rulef("http-wire", "%s: code_source must point to a registered contract", rel)
	}
	if !c.contractIDs()["platform.http.errors"] {
		c.rulef("http-wire", "%s: envelope.code_source platform.http.errors is not registered", rel)
	}
	if policy.Pagination.EmptyStatus != 204 {
		c.rulef("http-wire", "%s: response.empty_status must be 204", rel)
	} else if !containsInt(policy.SuccessCodes, policy.Pagination.EmptyStatus) {
		c.rulef("http-wire", "%s: response.empty_status 204 must be in status_codes.success", rel)
	}
	names := []string{}
	for _, param := range policy.Pagination.Request {
		names = append(names, param.Name)
	}
	if len(names) != 2 || names[0] != "offset" || names[1] != "limit" {
		c.rulef("http-wire", "%s: pagination.request must be exactly offset,limit", rel)
	}
	wantTypes := map[string]string{"offset": "_types.customs.page_offset", "limit": "_types.customs.page_limit"}
	for _, param := range policy.Pagination.Request {
		if want := wantTypes[param.Name]; want != "" && param.Type != want {
			c.rulef("http-wire", "%s: pagination.request.%s.type must be %s", rel, param.Name, want)
		}
		if param.Required {
			c.rulef("http-wire", "%s: pagination.request.%s must be optional", rel, param.Name)
		}
	}
	if policy.Pagination.Style != "offset" {
		c.rulef("http-wire", "%s: pagination.style must be offset", rel)
	}
	if policy.Pagination.PageSuffix != "Page" {
		c.rulef("http-wire", "%s: pagination.response.page_suffix must be Page", rel)
	}
	fields := map[string]bool{}
	for _, field := range policy.Pagination.Fields {
		fields[field] = true
	}
	for _, field := range []string{"items", "offset", "limit", "has_more"} {
		if !fields[field] {
			c.rulef("http-wire", "%s: pagination.response.fields missing %s", rel, field)
		}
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
