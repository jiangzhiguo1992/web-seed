// normalize.go 把源契约的扁平 operation 与直接类型引用投影为 OpenAPI 形状。
// 源契约只写 name/id/service/request/response/errors；x-*、parameters、
// requestBody、responses 由这里生成，保证 checker 与生成器只面对一种中间形状。
package spec

import (
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"strconv"
	"strings"
)

// TypeResolver 把 _types.basics.<name> 解析成 OpenAPI 标量 schema。
type TypeResolver func(name string) (map[string]any, error)

var statusRe = func(s string) bool {
	if len(s) != 3 {
		return false
	}
	if s[0] < '1' || s[0] > '5' {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// HTTPOperationMeta 是源契约里不属于 OpenAPI 的 operation 元数据。
// used_by 在 NormalizeHTTPDocument 之前读取，normalizer 会删除源字段。
type HTTPOperationMeta struct {
	UsedBy []string
}

// CollectHTTPOperationMeta 读取每个 operation 的 used_by，键是契约 ID。
func CollectHTTPOperationMeta(doc map[string]any) map[string]HTTPOperationMeta {
	out := map[string]HTTPOperationMeta{}
	fileID, _ := doc["id"].(string)
	contractid.ForEachHTTPOperation(asMap(doc["paths"]), func(client, version, business, method string, op map[string]any) {
		id := contractid.HTTPOperationID(fileID, client, version, business, method)
		meta := HTTPOperationMeta{}
		for _, raw := range asList(op["used_by"]) {
			if value, ok := raw.(string); ok {
				meta.UsedBy = append(meta.UsedBy, value)
			}
		}
		out[id] = meta
	})
	return out
}

// HTTPMount 是文件级挂载：本文件暴露的 service 与业务子模块；client/version 在 paths 逐条声明。
type HTTPMount struct {
	SubModules []string
	Services   []string
}

// CollectHTTPMount 在 NormalizeHTTPDocument 之前读取 mount。
func CollectHTTPMount(doc map[string]any) HTTPMount {
	mount := asMap(doc["mount"])
	if mount == nil {
		return HTTPMount{}
	}
	out := HTTPMount{}
	for _, raw := range asList(mount["sub_modules"]) {
		if value, ok := raw.(string); ok {
			out.SubModules = append(out.SubModules, value)
		}
	}
	for _, raw := range asList(mount["services"]) {
		if value, ok := raw.(string); ok {
			out.Services = append(out.Services, value)
		}
	}
	return out
}

// applyHTTPPaths 把 paths.<client>.<version>.<业务路径>.<method> 扁平化为 OpenAPI 的 /<业务路径> → method；
// 只展开 version（非空时）对应的版本，并删除 mount 源块。
func applyHTTPPaths(doc map[string]any, version string) error {
	paths := asMap(doc["paths"])
	if len(paths) == 0 {
		return nil
	}
	joined := map[string]any{}
	for _, rawVersions := range paths {
		for clientVersion, rawBusinesses := range asMap(rawVersions) {
			if version != "" && clientVersion != version {
				continue
			}
			for business, rawMethods := range asMap(rawBusinesses) {
				if business == "" || strings.HasPrefix(business, "/") {
					return fmt.Errorf("business path %q must not start with /", business)
				}
				full := "/" + business
				if _, exists := joined[full]; exists {
					return fmt.Errorf("duplicate path %s after flattening", full)
				}
				joined[full] = rawMethods
			}
		}
	}
	doc["paths"] = joined
	delete(doc, "mount")
	return nil
}

// HTTPNormalizeOptions 是契约源文档投影为 OpenAPI 所需的平台映射。
type HTTPNormalizeOptions struct {
	TransportHeaders []string
	BodyTypes        map[string]string
	ResponseNames    map[int]string
	// Version 非空时只展开该版本的 paths；OpenAPI 的版本由 servers 承载。
	Version string
	// AuthRequired 按「完整 path + \x00 + method」给出 cap.http_route 的认证策略；
	// 非 nil 时 security 只由该映射派生，不再读取源契约 header。
	AuthRequired map[string]bool
}

// NormalizeHTTPDocument 原地把 components.schemas.*.source 与 paths.*.* 的
// name/id/service/request/response 转成 OpenAPI 形状。
func NormalizeHTTPDocument(doc map[string]any, resolve TypeResolver, strict bool, options ...HTTPNormalizeOptions) error {
	contractid.NormalizeHTTPDoc(doc)
	var transport []string
	bodyTypes := map[string]string{}
	responseNames := map[int]string{}
	var authRequired map[string]bool
	version := ""
	if len(options) > 0 {
		transport = options[0].TransportHeaders
		bodyTypes = options[0].BodyTypes
		responseNames = options[0].ResponseNames
		version = options[0].Version
		authRequired = options[0].AuthRequired
	}
	if len(bodyTypes) == 0 {
		return fmt.Errorf("platform body media types are required to normalize http bodies")
	}
	blocked := headerSet(transport)
	if err := applyHTTPPaths(doc, version); err != nil {
		return err
	}
	if doc["components"] != nil {
		return fmt.Errorf("components is not a source field; platform components are generated from platform.protocol.http.response")
	}
	if shared := asMap(doc["shared"]); shared != nil {
		// 兼容旧夹具；_meta 已移除 shared，真实契约会在 schema 校验阶段拒绝。
		doc["components"] = shared
		delete(doc, "shared")
	}
	if err := normalizeSharedResponses(doc); err != nil {
		return err
	}
	if err := ensureDirectComponents(doc); err != nil {
		return err
	}
	componentByID, err := normalizeHTTPComponents(doc, strict)
	if err != nil {
		return err
	}
	paths := asMap(doc["paths"])
	for path, rawItem := range paths {
		item := asMap(rawItem)
		for method, rawOp := range item {
			if !isHTTPMethod(method) {
				continue
			}
			op := asMap(rawOp)
			if op == nil {
				continue
			}
			where := method + " " + path
			if op["parameters"] != nil || op["requestBody"] != nil || op["responses"] != nil {
				return fmt.Errorf("%s: legacy parameters/requestBody/responses removed; use request/response", where)
			}
			if err := normalizeOperationMetadata(op, where, strict); err != nil {
				return err
			}
			request := asMap(op["request"])
			if request == nil {
				return fmt.Errorf("%s: request block required", where)
			}
			response := asMap(op["response"])
			if response == nil {
				return fmt.Errorf("%s: response block required", where)
			}
			parameters, requestBody, serviceParams, auth, err := normalizeRequest(request, where, resolve, componentByID, strict, blocked, bodyTypes)
			if err != nil {
				return err
			}
			if authRequired != nil {
				auth = authRequired[path+"\x00"+method]
			}
			op["x-service-params"] = serviceParams
			delete(op, "security")
			if auth {
				op["security"] = []any{map[string]any{"Bearer": []any{}}}
			} else {
				op["security"] = []any{}
			}
			if len(parameters) > 0 {
				op["parameters"] = parameters
			}
			if requestBody != nil {
				op["requestBody"] = requestBody
			}
			responses, err := normalizeResponse(response, where, resolve, componentByID, strict, blocked, bodyTypes, responseNames)
			if err != nil {
				return err
			}
			op["responses"] = responses
			delete(op, "request")
			delete(op, "response")
		}
	}
	return nil
}

// normalizeOperationMetadata 把 name/id/service/errors
// 转成生成物需要的 operationId 与 x-* 扩展，并删掉源字段。
// ensureDirectComponents 为 operation 里的直接类型引用补出 components.schemas
// 溯源声明，使账号/鉴权文件不需要再写 components 别名。
func ensureDirectComponents(doc map[string]any) error {
	components := asMap(doc["components"])
	if components == nil {
		components = map[string]any{}
		doc["components"] = components
	}
	schemas := asMap(components["schemas"])
	if schemas == nil {
		schemas = map[string]any{}
		components["schemas"] = schemas
	}
	var add func(string) error
	add = func(id string) error {
		if id == "" || strings.HasPrefix(id, "_types.") {
			return nil
		}
		name, kind := "", ""
		switch {
		case strings.HasPrefix(id, "data.entities."):
			name, kind = pascal(lastSegment(id)), "entity"
		case strings.HasPrefix(id, "data.enums."):
			name, kind = pascal(lastSegment(id)), "enum"
		case strings.HasPrefix(id, "cap.services.") && strings.Contains(id, ".schemas."):
			name, kind = lastSegment(id), "service_type"
		default:
			return nil
		}
		if raw, ok := schemas[name]; ok {
			component := asMap(raw)
			source := asMap(component["source"])
			if got, _ := source[kind].(string); got != "" && got != id {
				return fmt.Errorf("components.schemas.%s already sources %s, cannot also source %s", name, got, id)
			}
			return nil
		}
		schemas[name] = map[string]any{"source": map[string]any{kind: id}}
		return nil
	}
	var walk func(any) error
	walk = func(value any) error {
		switch v := value.(type) {
		case map[string]any:
			for key, child := range v {
				if key == "type" {
					if id, ok := child.(string); ok {
						if err := add(id); err != nil {
							return err
						}
					}
				}
				if id, ok := child.(string); ok {
					if err := add(id); err != nil {
						return err
					}
				}
				if err := walk(child); err != nil {
					return err
				}
			}
		case []any:
			for _, child := range v {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(doc["paths"])
}

func lastSegment(id string) string {
	if i := strings.LastIndex(id, "."); i >= 0 {
		return id[i+1:]
	}
	return id
}

func pascal(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' })
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, "")
}

func normalizeOperationMetadata(op map[string]any, where string, strict bool) error {
	for _, legacy := range []string{"x-contract-id", "x-service", "x-timeout-ms", "x-idempotency", "x-service-params", "x-errors", "x-default-errors"} {
		if op[legacy] != nil {
			return fmt.Errorf("%s: legacy %s removed; use name/id/service/request/response", where, legacy)
		}
	}
	if op["errors"] != nil {
		return fmt.Errorf("%s: errors removed; group platform.errors.* under response.<status>.errors", where)
	}
	contractID, _ := op["id"].(string)
	if contract := asMap(op["contract"]); contract != nil && contractID == "" {
		contractID, _ = contract["id"].(string)
	}
	if contractID == "" {
		return fmt.Errorf("%s: id required", where)
	}
	service, _ := op["service"].(string)
	if contract := asMap(op["contract"]); contract != nil {
		if strict {
			return fmt.Errorf("%s: contract block removed; use flat id/service", where)
		}
		if contractID == "" {
			contractID, _ = contract["id"].(string)
		}
		if service == "" {
			service, _ = contract["service"].(string)
		}
		if timeout, ok := contract["timeout_ms"]; ok {
			if n, ok := toInt(timeout); ok && n > 0 {
				op["x-timeout-ms"] = n
			}
		}
		delete(op, "contract")
	}
	if contractID == "" || service == "" {
		return fmt.Errorf("%s: name-derived id and service required", where)
	}
	op["operationId"] = contractID
	op["x-contract-id"] = contractID
	delete(op, "id")
	op["x-service"] = service
	delete(op, "id")
	delete(op, "service")

	delete(op, "used_by")
	return nil
}

// normalizeSharedResponses 把 shared.responses 的直接 header/schema 名转成 $ref。
func normalizeSharedResponses(doc map[string]any) error {
	components := asMap(doc["components"])
	responses := asMap(components["responses"])
	for name, raw := range responses {
		response := asMap(raw)
		if response == nil {
			continue
		}
		headers := asMap(response["headers"])
		for header, value := range headers {
			if ref, ok := value.(string); ok && ref != "" {
				headers[header] = map[string]any{"$ref": "#/components/headers/" + ref}
			}
		}
		content := asMap(response["content"])
		for _, rawMedia := range content {
			media := asMap(rawMedia)
			if media == nil {
				continue
			}
			if ref, ok := media["schema"].(string); ok && ref != "" {
				media["schema"] = map[string]any{"$ref": "#/components/schemas/" + ref}
			}
		}
		_ = name
	}
	return nil
}

// normalizeHTTPComponents 把 components.schemas.*.source 转成 x-* 溯源字段，
// 并返回 type ID → component 名映射，供直接引用解析。
func normalizeHTTPComponents(doc map[string]any, strict bool) (map[string]string, error) {
	byID := map[string]string{}
	components := asMap(doc["components"])
	schemas := asMap(components["schemas"])
	for name, raw := range schemas {
		component := asMap(raw)
		if component == nil {
			continue
		}
		source := asMap(component["source"])
		if source == nil {
			if strict && (component["x-service-type"] != nil || component["x-enum"] != nil || component["x-entity"] != nil || component["x-platform"] != nil) {
				return nil, fmt.Errorf("components.schemas.%s: x-* markers removed; use source block", name)
			}
			continue
		}
		if component["x-service-type"] != nil || component["x-enum"] != nil || component["x-entity"] != nil || component["x-platform"] != nil {
			return nil, fmt.Errorf("components.schemas.%s: source block cannot be combined with x-* markers", name)
		}
		count := 0
		if value, _ := source["service_type"].(string); value != "" {
			count++
			component["x-service-type"] = value
			byID[value] = name
		}
		if value, _ := source["enum"].(string); value != "" {
			count++
			component["x-enum"] = value
			byID[value] = name
		}
		if value, _ := source["entity"].(string); value != "" {
			count++
			component["x-entity"] = value
			byID[value] = name
		}
		if value, _ := source["platform"].(bool); value {
			count++
			component["x-platform"] = true
		}
		if count != 1 {
			return nil, fmt.Errorf("components.schemas.%s: source must declare exactly one of service_type/enum/entity/platform:true", name)
		}
		for key := range source {
			switch key {
			case "service_type", "enum", "entity", "platform":
			default:
				return nil, fmt.Errorf("components.schemas.%s: unknown source key %s", name, key)
			}
		}
		delete(component, "source")
	}
	return byID, nil
}

func normalizeRequest(request map[string]any, where string, resolve TypeResolver, componentByID map[string]string, strict bool, blocked map[string]bool, bodyTypes map[string]string) ([]any, map[string]any, map[string]any, bool, error) {
	for key := range request {
		switch key {
		case "headers", "path", "query", "body":
		default:
			return nil, nil, nil, false, fmt.Errorf("%s: unknown request key %s", where, key)
		}
	}
	parameters := []any{}
	serviceParams := map[string]any{}
	headers, contentType, auth, err := normalizeRequestHeaders(asList(request["headers"]), where, resolve, componentByID, strict, blocked)
	if err != nil {
		return nil, nil, nil, false, err
	}
	headerMappings := []any{}
	for _, rawHeader := range asList(request["headers"]) {
		header := asMap(rawHeader)
		to, _ := header["to"].(string)
		if to == "" {
			continue
		}
		name, _ := header["name"].(string)
		mapping := map[string]any{"from": name, "to": to}
		if typ := header["type"]; typ != nil {
			mapping["type"] = typ
		}
		headerMappings = append(headerMappings, mapping)
	}

	parameters = append(parameters, headers...)
	if len(headerMappings) > 0 {
		serviceParams["header"] = headerMappings
	}
	for _, section := range []struct {
		name string
		in   string
	}{
		{"path", "path"},
		{"query", "query"},
	} {
		raw := asList(request[section.name])
		if len(raw) == 0 {
			continue
		}
		mappings := []any{}
		for i, item := range raw {
			param, err := normalizeListedParameter(item, section.in, where, i, resolve, componentByID, strict)
			if err != nil {
				return nil, nil, nil, false, err
			}
			source := asMap(item)
			to, _ := source["to"].(string)
			name, _ := source["name"].(string)
			if to == "" {
				return nil, nil, nil, false, fmt.Errorf("%s: %s[%d].to required", where, section.name, i)
			}
			// 保留 type 供 HTTP 绑定校验 integer 位宽；x-service-params 不进入生成物。
			mapping := map[string]any{"from": name, "to": to}
			if typ := source["type"]; typ != nil {
				mapping["type"] = typ
			}
			mappings = append(mappings, mapping)
			parameters = append(parameters, param)
		}
		serviceParams[section.name] = mappings
	}
	bodyRaw := asMap(request["body"])
	body, form, err := normalizeRequestBody(bodyRaw, contentType, where, resolve, componentByID, strict, bodyTypes)
	if err != nil {
		return nil, nil, nil, false, err
	}
	if bodyRaw != nil {
		if form != nil {
			serviceParams["form"] = form
		} else if to, _ := bodyRaw["to"].(string); to != "" {
			serviceParams["body"] = to
		}
	}
	return parameters, body, serviceParams, auth, nil
}

func headerSet(lists ...[]string) map[string]bool {
	set := map[string]bool{}
	for _, list := range lists {
		for _, name := range list {
			if name = strings.TrimSpace(name); name != "" {
				set[strings.ToLower(name)] = true
			}
		}
	}
	return set
}

func normalizeRequestHeaders(raw []any, where string, resolve TypeResolver, componentByID map[string]string, strict bool, blocked map[string]bool) ([]any, string, bool, error) {
	parameters := []any{}
	contentType := ""
	auth := false
	for i, item := range raw {
		header := asMap(item)
		if header == nil {
			return nil, "", false, fmt.Errorf("%s: headers[%d] must be an object", where, i)
		}
		name, _ := header["name"].(string)
		if name == "" {
			return nil, "", false, fmt.Errorf("%s: headers[%d].name required", where, i)
		}
		if blocked[strings.ToLower(name)] {
			return nil, "", false, fmt.Errorf("%s: header %s is transport-managed and must not be declared", where, name)
		}
		if to, _ := header["to"].(string); to != "" {
			if strings.EqualFold(name, "Content-Type") || strings.EqualFold(name, "Authorization") {
				return nil, "", false, fmt.Errorf("%s: header %s must not declare to (platform/auth header)", where, name)
			}
			if header["type"] == nil {
				return nil, "", false, fmt.Errorf("%s: header %s declares to without type", where, name)
			}
		}
		if strings.EqualFold(name, "Content-Type") {
			value, _ := header["value"].(string)
			if value == "" {
				return nil, "", false, fmt.Errorf("%s: Content-Type header requires value", where)
			}
			contentType = value
			continue
		}
		if strings.EqualFold(name, "Authorization") {
			auth = true
			continue
		}
		if header["type"] != nil && header["value"] != nil {
			return nil, "", false, fmt.Errorf("%s: header %s must declare type or value, not both", where, name)
		}
		if header["type"] == nil && header["value"] == nil {
			return nil, "", false, fmt.Errorf("%s: header %s requires type or value", where, name)
		}
		schema, err := normalizeHeaderSchema(header, resolve, componentByID, strict)
		if err != nil {
			return nil, "", false, fmt.Errorf("%s: header %s: %w", where, name, err)
		}
		required := true
		if value, ok := header["required"].(bool); ok {
			required = value
		}
		param := map[string]any{"name": name, "in": "header", "required": required, "schema": schema}
		if description, _ := header["description"].(string); description != "" {
			param["description"] = description
		}
		parameters = append(parameters, param)
	}
	return parameters, contentType, auth, nil
}

func normalizeHeaderSchema(header map[string]any, resolve TypeResolver, componentByID map[string]string, strict bool) (map[string]any, error) {
	var schema map[string]any
	if raw := header["type"]; raw != nil {
		value, err := normalizeHTTPSchema(raw, resolve, componentByID, strict)
		if err != nil {
			return nil, err
		}
		schema = value
	} else if value, _ := header["value"].(string); value != "" {
		schema = map[string]any{"type": "string", "enum": []any{value}}
	} else {
		schema = map[string]any{"type": "string"}
	}
	if multiple, _ := header["multiple"].(bool); multiple {
		schema = map[string]any{"type": "array", "items": schema}
	}
	return schema, nil
}

func bodyRequired(body map[string]any) bool {
	if value, ok := body["required"].(bool); ok {
		return value
	}
	return true
}

func normalizeRequestBody(body map[string]any, contentType, where string, resolve TypeResolver, componentByID map[string]string, strict bool, bodyTypes map[string]string) (map[string]any, []any, error) {
	if body == nil {
		if contentType != "" {
			return nil, nil, fmt.Errorf("%s: Content-Type header declared without request body", where)
		}
		return nil, nil, nil
	}
	kind, _ := body["kind"].(string)
	if kind == "" {
		return nil, nil, fmt.Errorf("%s: request.body.kind required", where)
	}
	want, ok := bodyTypes[kind]
	if !ok {
		return nil, nil, fmt.Errorf("%s: unknown request.body.kind %s", where, kind)
	}
	if contentType == "" {
		return nil, nil, fmt.Errorf("%s: request body requires Content-Type header", where)
	}
	if contentType != want {
		return nil, nil, fmt.Errorf("%s: Content-Type %s does not match body.kind %s (%s)", where, contentType, kind, want)
	}
	if kind == "form" || kind == "multipart" {
		fields := asList(body["fields"])
		if len(fields) == 0 {
			return nil, nil, fmt.Errorf("%s: %s body requires fields", where, kind)
		}
		properties := map[string]any{}
		required := []any{}
		mappings := []any{}
		for i, raw := range fields {
			field := asMap(raw)
			if field == nil {
				return nil, nil, fmt.Errorf("%s: body.fields[%d] must be an object", where, i)
			}
			name, _ := field["name"].(string)
			if name == "" {
				return nil, nil, fmt.Errorf("%s: body.fields[%d].name required", where, i)
			}
			to, _ := field["to"].(string)
			if to == "" {
				return nil, nil, fmt.Errorf("%s: body.fields[%d].to required", where, i)
			}
			fieldKind, _ := field["kind"].(string)
			if fieldKind == "" {
				fieldKind = "text"
			}
			if fieldKind == "file" && kind != "multipart" {
				return nil, nil, fmt.Errorf("%s: body field %s: file kind requires multipart", where, name)
			}
			var schema map[string]any
			if fieldKind == "file" {
				if field["type"] != nil {
					return nil, nil, fmt.Errorf("%s: body field %s: file field must not declare type", where, name)
				}
				schema = map[string]any{"type": "string", "format": "binary"}
			} else {
				if field["type"] == nil {
					return nil, nil, fmt.Errorf("%s: body field %s: text field requires type", where, name)
				}
				var err error
				schema, err = normalizeHTTPSchema(field["type"], resolve, componentByID, strict)
				if err != nil {
					return nil, nil, fmt.Errorf("%s: body field %s: %w", where, name, err)
				}
			}
			properties[name] = schema
			requiredFlag := true
			if value, ok := field["required"].(bool); ok {
				requiredFlag = value
			}
			if requiredFlag {
				required = append(required, name)
			}
			// 保留 type 供 HTTP 绑定校验 integer 位宽；x-service-params 不进入生成物。
			mapping := map[string]any{"from": name, "to": to}
			if typ := field["type"]; typ != nil {
				mapping["type"] = typ
			}
			mappings = append(mappings, mapping)
		}
		schema := map[string]any{"type": "object", "additionalProperties": false, "properties": properties}
		if len(required) > 0 {
			schema["required"] = required
		}
		return map[string]any{"required": bodyRequired(body), "content": map[string]any{contentType: map[string]any{"schema": schema}}}, mappings, nil
	}
	schema, err := normalizeHTTPSchema(body["type"], resolve, componentByID, strict)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: request.body.type: %w", where, err)
	}
	if kind == "binary" {
		schema["format"] = "binary"
	}
	return map[string]any{"required": bodyRequired(body), "content": map[string]any{contentType: map[string]any{"schema": schema}}}, nil, nil
}

func normalizeListedParameter(raw any, in, where string, index int, resolve TypeResolver, componentByID map[string]string, strict bool) (map[string]any, error) {
	param := asMap(raw)
	if param == nil {
		return nil, fmt.Errorf("%s: %s[%d] must be an object", where, in, index)
	}
	name, _ := param["name"].(string)
	if name == "" {
		return nil, fmt.Errorf("%s: %s[%d].name required", where, in, index)
	}
	schema, err := normalizeHTTPSchema(param["type"], resolve, componentByID, strict)
	if err != nil {
		return nil, fmt.Errorf("%s: %s parameter %s: %w", where, in, name, err)
	}
	out := map[string]any{"name": name, "in": in, "schema": schema}
	if in == "path" {
		out["required"] = true
	} else if required, ok := param["required"].(bool); ok {
		out["required"] = required
	} else {
		out["required"] = true
	}
	if description, _ := param["description"].(string); description != "" {
		out["description"] = description
	}
	return out, nil
}

func normalizeResponseHeaders(raw []any, where, status string, resolve TypeResolver, componentByID map[string]string, strict bool, blocked map[string]bool) (map[string]any, string, error) {
	headers := map[string]any{}
	contentType := ""
	for i, item := range raw {
		header := asMap(item)
		if header == nil {
			return nil, "", fmt.Errorf("%s: response %s headers[%d] must be an object", where, status, i)
		}
		name, _ := header["name"].(string)
		if name == "" {
			return nil, "", fmt.Errorf("%s: response %s headers[%d].name required", where, status, i)
		}
		if blocked[strings.ToLower(name)] {
			return nil, "", fmt.Errorf("%s: response %s header %s is transport-managed and must not be declared", where, status, name)
		}
		if strings.EqualFold(name, "Content-Type") {
			value, _ := header["value"].(string)
			if value == "" {
				return nil, "", fmt.Errorf("%s: response %s Content-Type header requires value", where, status)
			}
			if header["type"] != nil || header["from"] != nil {
				return nil, "", fmt.Errorf("%s: response %s Content-Type header allows value only", where, status)
			}
			contentType = value
			continue
		}
		fromRef, hasFrom := header["from"].(string)
		_, hasValue := header["value"].(string)
		hasType := header["type"] != nil
		if hasValue && hasType {
			return nil, "", fmt.Errorf("%s: response %s header %s must declare type or value, not both", where, status, name)
		}
		if hasFrom && hasValue {
			return nil, "", fmt.Errorf("%s: response %s header %s must declare from or value, not both", where, status, name)
		}
		if hasFrom && !hasType {
			return nil, "", fmt.Errorf("%s: response %s header %s from requires type", where, status, name)
		}
		if !hasType && !hasValue {
			return nil, "", fmt.Errorf("%s: response %s header %s requires type or value", where, status, name)
		}
		schema, err := normalizeHeaderSchema(header, resolve, componentByID, strict)
		if err != nil {
			return nil, "", fmt.Errorf("%s: response %s header %s: %w", where, status, name, err)
		}
		definition := map[string]any{"schema": schema}
		required := true
		if value, ok := header["required"].(bool); ok {
			required = value
		}
		if required {
			definition["required"] = true
		}
		if description, _ := header["description"].(string); description != "" {
			definition["description"] = description
		}
		if hasFrom {
			definition["x-contract-header-return"] = fromRef
		}
		headers[name] = definition
	}
	return headers, contentType, nil
}

func normalizeResponse(response map[string]any, where string, resolve TypeResolver, componentByID map[string]string, strict bool, blocked map[string]bool, bodyTypes map[string]string, responseNames map[int]string) (map[string]any, error) {
	out := map[string]any{}
	for status, raw := range response {
		if !statusRe(status) {
			return nil, fmt.Errorf("%s: response status %q must be a 3-digit HTTP status", where, status)
		}
		items := asList(raw)
		if len(items) == 0 {
			return nil, fmt.Errorf("%s: response %s must declare at least one variant", where, status)
		}
		statusCode, _ := strconv.Atoi(status)
		if statusCode >= 200 && statusCode < 300 {
			if len(items) != 1 {
				return nil, fmt.Errorf("%s: 2xx response %s must declare exactly one variant", where, status)
			}
			resp := asMap(items[0])
			if resp == nil {
				return nil, fmt.Errorf("%s: response %s variant must be an object", where, status)
			}
			msg, _ := resp["msg"].(string)
			if !strings.HasPrefix(msg, "platform.i18n.") {
				return nil, fmt.Errorf("%s: response %s msg must be a platform.i18n reference", where, status)
			}
			bizCode, ok := toInt(resp["code"])
			if !ok || bizCode != 0 {
				return nil, fmt.Errorf("%s: 2xx response %s code must be 0", where, status)
			}
			normalized := map[string]any{"description": msg, "x-biz-code": bizCode}
			body := asMap(resp["body"])
			headers, contentType, err := normalizeResponseHeaders(asList(resp["headers"]), where, status, resolve, componentByID, strict, blocked)
			if err != nil {
				return nil, err
			}
			if len(headers) > 0 {
				normalized["headers"] = headers
			}
			if statusCode == 204 && (body != nil || contentType != "") {
				return nil, fmt.Errorf("%s: response %s must not declare body or Content-Type", where, status)
			}
			if body != nil {
				if ret, _ := body["from"].(string); ret != "" {
					normalized["x-contract-return"] = ret
				}
				kind, _ := body["kind"].(string)
				if kind == "" {
					return nil, fmt.Errorf("%s: response %s body.kind required", where, status)
				}
				want, ok := bodyTypes[kind]
				if !ok || kind == "form" || kind == "multipart" {
					return nil, fmt.Errorf("%s: response %s unsupported body.kind %s", where, status, kind)
				}
				if contentType == "" {
					return nil, fmt.Errorf("%s: response %s body requires Content-Type header", where, status)
				}
				if contentType != want {
					return nil, fmt.Errorf("%s: response %s Content-Type %s does not match body.kind %s (%s)", where, status, contentType, kind, want)
				}
				schema, err := normalizeHTTPSchema(body["type"], resolve, componentByID, strict)
				if err != nil {
					return nil, fmt.Errorf("%s: response %s body.type: %w", where, status, err)
				}
				if kind == "binary" {
					schema["format"] = "binary"
				}
				normalized["content"] = map[string]any{contentType: map[string]any{"schema": schema}}
			} else if contentType != "" {
				return nil, fmt.Errorf("%s: response %s Content-Type declared without body", where, status)
			}
			out[status] = normalized
			continue
		}
		name, ok := responseNames[statusCode]
		if !ok {
			return nil, fmt.Errorf("%s: response %s has no shared response mapping", where, status)
		}
		variants := make([]any, 0, len(items))
		for i, rawItem := range items {
			resp := asMap(rawItem)
			if resp == nil {
				return nil, fmt.Errorf("%s: response %s variants[%d] must be an object", where, status, i)
			}
			if resp["description"] != nil || resp["body"] != nil || len(asList(resp["headers"])) > 0 || resp["errors"] != nil {
				return nil, fmt.Errorf("%s: response %s variants[%d] only allows code and msg", where, status, i)
			}
			bizCode, ok := toInt(resp["code"])
			if !ok || bizCode <= 0 {
				return nil, fmt.Errorf("%s: non-2xx response %s variants[%d] code must be greater than 0", where, status, i)
			}
			msg, _ := resp["msg"].(string)
			if !strings.HasPrefix(msg, "platform.i18n.") {
				return nil, fmt.Errorf("%s: response %s variants[%d] msg must be a platform.i18n reference", where, status, i)
			}
			variants = append(variants, map[string]any{"code": bizCode, "msg": msg})
		}
		out[status] = map[string]any{
			"$ref":        "#/components/responses/" + name,
			"x-biz-codes": variants,
		}
	}
	return out, nil
}

// normalizeHTTPSchema 把直接类型引用或 _types 节点转成 OpenAPI schema。
// 旧 $ref/裸 JSON 类型仍接受，供迁移期测试使用；新契约统一用直接引用。
func normalizeHTTPSchema(raw any, resolve TypeResolver, componentByID map[string]string, strict bool) (map[string]any, error) {
	switch value := raw.(type) {
	case string:
		if strings.HasPrefix(value, "_types.") {
			return resolve(value)
		}
		if name, ok := componentByID[value]; ok {
			return map[string]any{"$ref": "#/components/schemas/" + name}, nil
		}
		return nil, fmt.Errorf("unknown schema ref %s", value)
	case map[string]any:
		if ref, _ := value["$ref"].(string); ref != "" {
			if strict {
				return nil, fmt.Errorf("type $ref removed; use direct type id")
			}
			return value, nil
		}
		typ, _ := value["type"].(string)
		if strings.HasPrefix(typ, "_types.") {
			switch typ {
			case "_types.schemas.object":
				properties := map[string]any{}
				rawProperties := asMap(value["properties"])
				for name, rawProperty := range rawProperties {
					child, err := normalizeHTTPSchema(rawProperty, resolve, componentByID, strict)
					if err != nil {
						return nil, fmt.Errorf("properties.%s: %w", name, err)
					}
					properties[name] = child
				}
				out := map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"properties":           properties,
				}
				if required := asList(value["required"]); len(required) > 0 {
					out["required"] = required
				}
				if description, _ := value["description"].(string); description != "" {
					out["description"] = description
				}
				return out, nil
			case "_types.structures.list":
				item, err := normalizeHTTPSchema(value["items"], resolve, componentByID, strict)
				if err != nil {
					return nil, fmt.Errorf("items: %w", err)
				}
				return map[string]any{"type": "array", "items": item}, nil
			default:
				out, err := resolve(typ)
				if err != nil {
					return nil, err
				}
				applyHTTPScalarParams(out, value)
				if description, _ := value["description"].(string); description != "" {
					out["description"] = description
				}
				return out, nil
			}
		}
		// 迁移期：裸 JSON 类型与标准 object 仍接受。
		if typ == "object" && value["properties"] != nil {
			if strict {
				return nil, fmt.Errorf("inline object type removed; use a named type id")
			}
			properties := map[string]any{}
			for name, rawProperty := range asMap(value["properties"]) {
				child, err := normalizeHTTPSchema(rawProperty, resolve, componentByID, strict)
				if err != nil {
					return nil, fmt.Errorf("properties.%s: %w", name, err)
				}
				properties[name] = child
			}
			out := map[string]any{"type": "object", "additionalProperties": false, "properties": properties}
			if required := asList(value["required"]); len(required) > 0 {
				out["required"] = required
			}
			return out, nil
		}
		if strict {
			return nil, fmt.Errorf("type must be a direct type id or _types node")
		}
		return value, nil
	}
	return nil, fmt.Errorf("type must be a direct type id or _types node")
}

func applyHTTPScalarParams(out map[string]any, node map[string]any) {
	for key, value := range node {
		switch key {
		case "min_len":
			out["minLength"] = value
		case "max_len":
			out["maxLength"] = value
		case "min":
			out["minimum"] = value
		case "max":
			out["maximum"] = value
		case "pattern":
			out["pattern"] = value
		case "default":
			out["default"] = value
		}
	}
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case string:
		parsed, err := strconv.Atoi(n)
		return parsed, err == nil
	}
	return 0, false
}
