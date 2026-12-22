// external_protocol.go 校验 cap.protocols.external：出站外部协议（RPC / 三方 API）的定义、wire 字段与 operation 注册。
package check

import (
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// externalProtocolField 是 operation 请求/响应字段的校验元数据：wire name、类型与必填性。
type externalProtocolField struct {
	WireName string
	Type     string
	To       string
	Required bool
}

// externalProtocolParamMapping 是 request.headers/path/query 到调用方 service params 的映射。
type externalProtocolParamMapping struct {
	Section  string
	Name     string
	To       string
	Type     string
	Required bool
}

// externalProtocolOperation 是 service step kind=protocol 可引用的外部 operation 元数据。
type externalProtocolOperation struct {
	RequestFields  map[string]externalProtocolField // snake_case(wire name) -> field
	ResponseFields map[string]externalProtocolField // snake_case(wire name) -> field
	ParamMappings  []externalProtocolParamMapping   // request.headers/path/query → service params
	PlatformErrors map[string]bool                  // errors[].platform_error
}

var externalEndpointPlaceholderRe = regexp.MustCompile(`\{([a-z][a-z0-9_]*)\}`)

// checkExternalProtocols 校验外部协议契约文件：字段结构、目标文件命名、鉴权/凭据约束、operation wire 字段
// 与唯一性并建立索引，供 service step 的 kind=protocol 引用与输入输出映射校验使用。
func (c *Checker) checkExternalProtocols(schema *Schema) {
	c.externalProtocolOps = map[string]externalProtocolOperation{}
	if schema == nil {
		return
	}
	files := glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob))
	for _, file := range files {
		rel := relPath(c.root, file)
		doc, err := c.loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkTargetFileName(schema, filepath.Base(rel), rel)
		c.checkStability(doc, rel)
		want := schema.Targets.FileID(filepath.Base(rel))
		fileID, _ := doc["id"].(string)
		if fileID != want {
			c.rulef("external-protocol", "%s: id %q must be %q", rel, fileID, want)
			continue
		}
		c.checkExternalProtocolAuth(rel, doc)
		seenOps := map[string]bool{}
		ops := asList(doc["operations"])
		if len(ops) == 0 {
			c.rulef("external-protocol", "%s: operations must not be empty", rel)
		}
		for i, raw := range ops {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			if seenOps[id] {
				c.rulef("external-protocol", "%s: operations[%d] duplicate id %q", rel, i, id)
				continue
			}
			seenOps[id] = true
			fullID := fileID + ".operations." + id
			if _, ok := c.externalProtocolOps[fullID]; ok {
				c.rulef("external-protocol", "%s: duplicate external protocol operation %s", rel, fullID)
				continue
			}
			op := externalProtocolOperation{
				RequestFields:  c.checkExternalRequestFields(rel, fullID, item),
				ResponseFields: c.checkExternalResponseFields(rel, fullID, item),
				ParamMappings:  c.checkExternalProtocolParamMappings(rel, fullID, item),
				PlatformErrors: c.externalProtocolPlatformErrors(rel, fullID, item),
			}
			c.externalProtocolOps[fullID] = op
		}
	}
}

// externalProtocolPlatformErrors 收集 operation 声明的协议错误到平台错误的映射。
func (c *Checker) externalProtocolPlatformErrors(rel, opID string, op map[string]any) map[string]bool {
	out := map[string]bool{}
	seenCode := map[string]bool{}
	for _, raw := range asList(op["errors"]) {
		item, _ := asMap(raw)
		code := stringValue(item["code"])
		if code == "" {
			continue
		}
		if seenCode[code] {
			c.rulef("external-protocol", "%s: %s duplicate error code %s", rel, opID, code)
		}
		seenCode[code] = true
		platformError := stringValue(item["platform_error"])
		if platformError == "" {
			c.rulef("external-protocol", "%s: %s error %s requires platform_error", rel, opID, code)
			continue
		}
		if !c.errorDeclaredAny(platformError) {
			c.rulef("external-protocol", "%s: %s error %s platform_error %s does not exist", rel, opID, code, platformError)
			continue
		}
		out[platformError] = true
	}
	return out
}

// checkExternalProtocolAuth 校验鉴权声明：secret 凭据必须声明 env、env 不得重复、endpoint 占位符必须来自 credentials。
func (c *Checker) checkExternalProtocolAuth(rel string, doc map[string]any) {
	auth, ok := asMap(doc["auth"])
	if !ok {
		return
	}
	credentialNames := map[string]bool{}
	envOwner := map[string]string{}
	for _, rawCred := range asList(auth["credentials"]) {
		cred, _ := asMap(rawCred)
		name, _ := cred["name"].(string)
		env, _ := cred["env"].(string)
		secret := true
		if rawSecret, present := cred["secret"]; present {
			if value, ok := rawSecret.(bool); ok {
				secret = value
			}
		}
		if name != "" {
			if credentialNames[name] {
				c.rulef("external-protocol", "%s: auth.credentials duplicate name %q", rel, name)
			}
			credentialNames[name] = true
		}
		if secret && env == "" {
			c.rulef("external-protocol", "%s: auth.credentials[%s] secret credential must declare env", rel, name)
		}
		if env != "" {
			if prev, dup := envOwner[env]; dup {
				c.rulef("external-protocol", "%s: auth.credentials[%s] env %s is already used by %s", rel, name, env, prev)
			} else {
				envOwner[env] = name
			}
		}
	}
	transport, _ := asMap(doc["transport"])
	endpoint := stringValue(transport["endpoint"])
	for _, m := range externalEndpointPlaceholderRe.FindAllStringSubmatch(endpoint, -1) {
		placeholder := m[1]
		if !credentialNames[placeholder] {
			c.rulef("external-protocol", "%s: transport.endpoint placeholder {%s} is not declared in auth.credentials", rel, placeholder)
		}
	}
}

// checkExternalProtocolParamMappings 收集 request.headers/path/query 到 service params 的映射。
func (c *Checker) checkExternalProtocolParamMappings(rel, opID string, op map[string]any) []externalProtocolParamMapping {
	request, _ := asMap(op["request"])
	var out []externalProtocolParamMapping
	for _, section := range []string{"headers", "path", "query"} {
		for i, raw := range asList(request[section]) {
			item, _ := asMap(raw)
			if item == nil {
				continue
			}
			name := stringValue(item["name"])
			to := stringValue(item["to"])
			if section == "headers" && to == "" {
				continue // 协议级 header 不要求映射到 service param
			}
			if section != "headers" && to == "" {
				c.rulef("external-protocol-ref", "%s: %s request.%s[%d] %s requires to mapping to a service param", rel, opID, section, i, name)
				continue
			}
			required := true
			if rawRequired, present := item["required"]; present {
				if value, ok := rawRequired.(bool); ok {
					required = value
				}
			}
			out = append(out, externalProtocolParamMapping{
				Section: section, Name: name, To: to,
				Type: stringValue(item["type"]), Required: required,
			})
		}
	}
	return out
}

// checkExternalRequestFields 校验 request.body.fields 的 wire 字段并返回 step input 映射索引。
func (c *Checker) checkExternalRequestFields(rel, opID string, op map[string]any) map[string]externalProtocolField {
	section, _ := asMap(op["request"])
	body, _ := asMap(section["body"])
	fields := asList(body["fields"])
	return c.checkExternalWireFields(rel, opID, "request.body.fields", fields)
}

// checkExternalResponseFields 校验 2xx response.<status>[].data.fields 的 wire 字段并返回 step output 映射索引。
func (c *Checker) checkExternalResponseFields(rel, opID string, op map[string]any) map[string]externalProtocolField {
	response, _ := asMap(op["response"])
	out := map[string]externalProtocolField{}
	seen := map[string]string{}
	hasSuccess := false
	statuses := make([]string, 0, len(response))
	for status := range response {
		statuses = append(statuses, status)
	}
	sort.Strings(statuses)
	for _, status := range statuses {
		if status == "" || status[0] != '2' {
			continue
		}
		hasSuccess = true
		for _, rawVariant := range asList(response[status]) {
			variant, _ := asMap(rawVariant)
			data, _ := asMap(variant["data"])
			fields := c.checkExternalWireFields(rel, opID, "response."+status+".data.fields", asList(data["fields"]))
			for name, field := range fields {
				if prev, dup := seen[name]; dup {
					c.rulef("external-protocol", "%s: %s response wire field %q conflicts with %q after lowerCamelCase normalization", rel, opID, field.WireName, prev)
					continue
				}
				seen[name] = field.WireName
				out[name] = field
			}
		}
	}
	if !hasSuccess {
		c.rulef("external-protocol", "%s: %s response requires at least one 2xx variant", rel, opID)
	}
	return out
}

// checkExternalWireFields 校验一组 wire 字段：归一后的 lowerCamelCase 名在同一列表内唯一、
// required 默认 true，并返回 step 引用校验所需的元数据。
func (c *Checker) checkExternalWireFields(rel, opID, where string, fields []any) map[string]externalProtocolField {
	out := map[string]externalProtocolField{}
	seen := map[string]string{}
	for i, raw := range fields {
		field, _ := asMap(raw)
		wireName, _ := field["name"].(string)
		typ, _ := field["type"].(string)
		required := true
		if rawRequired, present := field["required"]; present {
			if value, ok := rawRequired.(bool); ok {
				required = value
			}
		}
		if wireName == "" {
			continue
		}
		normalized := contractspec.LowerCamel(wireName)
		if normalized == "" || strings.HasPrefix(normalized, "_") || strings.HasPrefix(normalized, "1") {
			c.rulef("external-protocol", "%s: %s.%s[%d] wire name %q cannot be converted to a lowerCamelCase step field", rel, opID, where, i, wireName)
			continue
		}
		if prev, dup := seen[normalized]; dup {
			c.rulef("external-protocol", "%s: %s.%s wire names %q and %q both normalize to %q", rel, opID, where, prev, wireName, normalized)
			continue
		}
		seen[normalized] = wireName
		to, _ := field["to"].(string)
		out[normalized] = externalProtocolField{WireName: wireName, Type: typ, To: to, Required: required}
	}
	return out
}

// checkExternalProtocolStep 校验 service step kind=protocol 与外部 operation 的 wire 映射：
// input 名必须是 request 字段的 lowerCamelCase 名且覆盖全部 required 字段；output 名必须来自 response 字段且类型一致。
func (c *Checker) checkExternalProtocolStep(op externalProtocolOperation, input map[string]any, step map[string]any, rel, stepID, serviceID string, target serviceMeta) {
	for name := range input {
		if _, ok := op.RequestFields[name]; !ok {
			c.rulef("external-protocol-ref", "%s: step %s protocol input %q is not declared in operation request.body.fields", rel, stepID, name)
		}
	}
	for name, field := range op.RequestFields {
		if !field.Required {
			continue
		}
		if _, ok := input[name]; !ok {
			c.rulef("external-protocol-ref", "%s: step %s protocol input missing required request field %s (wire name %s)", rel, stepID, name, field.WireName)
		}
	}
	for i, raw := range asList(step["output"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		typ, _ := item["type"].(string)
		if id == "" {
			continue
		}
		field, ok := op.ResponseFields[id]
		if !ok {
			c.rulef("external-protocol-ref", "%s: step %s protocol output %q is not declared in operation response 2xx data.fields", rel, stepID, id)
			continue
		}
		if typ != "" && typ != field.Type {
			c.rulef("external-protocol-ref", "%s: step %s protocol output %s type %s does not match response field type %s", rel, stepID, id, typ, field.Type)
		}
		_ = i
	}
	for _, mapping := range op.ParamMappings {
		where := fmt.Sprintf("request.%s[%s]", mapping.Section, mapping.Name)
		c.checkExternalParamTarget(rel, stepID, serviceID, target, where, mapping.To, mapping.Type)
	}
	for _, field := range op.RequestFields {
		if field.To == "" {
			continue
		}
		where := fmt.Sprintf("request.body.fields[%s]", field.WireName)
		c.checkExternalParamTarget(rel, stepID, serviceID, target, where, field.To, field.Type)
	}
}

// checkExternalParamTarget 校验外部协议映射 to 必须指向当前 service 已声明且类型兼容的 params。
func (c *Checker) checkExternalParamTarget(rel, stepID, serviceID string, target serviceMeta, where, to, typ string) {
	paramPath, ok := serviceParamPath(to, serviceID)
	if !ok {
		c.rulef("external-protocol-ref", "%s: step %s %s.to must map to service param %s.params.<path>, got %s", rel, stepID, where, serviceID, to)
		return
	}
	decl, ok := c.serviceParamType(target, paramPath)
	if !ok {
		c.rulef("external-protocol-ref", "%s: step %s %s.to references unknown service param %s.params.%s", rel, stepID, where, serviceID, paramPath)
		return
	}
	if typ != "" && !c.externalWireParamTypeCompatible(typ, decl) {
		c.rulef("external-protocol-ref", "%s: step %s %s type %s differs from service param %s.params.%s (%s)", rel, stepID, where, typ, serviceID, paramPath, decl)
	}
}

// externalWireParamTypeCompatible 判断外部 wire 字段类型能否映射为 service 参数类型。
func (c *Checker) externalWireParamTypeCompatible(wireType, serviceType string) bool {
	if wireType == "" || serviceType == "" {
		return true
	}
	if c.serviceTypesCompatible(wireType, serviceType) {
		return true
	}
	// enum 在 JSON wire 上以整数码传输
	if strings.HasPrefix(serviceType, "data.enums.") && c.httpServiceFamily(wireType) == "integer" {
		return true
	}
	return false
}
