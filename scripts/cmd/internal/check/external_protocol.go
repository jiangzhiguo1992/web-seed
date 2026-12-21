// external_protocol.go 校验 cap.protocols.external：出站外部协议（RPC / 三方 API）的定义、wire 字段与 operation 注册。
package check

import (
	"path/filepath"
	"regexp"
	"strings"
)

// externalProtocolField 是 operation 请求/响应字段的校验元数据：wire name、类型与必填性。
type externalProtocolField struct {
	WireName string
	Type     string
	Required bool
}

// externalProtocolOperation 是 service step kind=protocol 可引用的外部 operation 元数据。
type externalProtocolOperation struct {
	RequestFields  map[string]externalProtocolField // snake_case(wire name) -> field
	ResponseFields map[string]externalProtocolField // snake_case(wire name) -> field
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
				RequestFields:  c.checkExternalProtocolFields(rel, fullID, "request", item),
				ResponseFields: c.checkExternalProtocolFields(rel, fullID, "response", item),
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

// checkExternalProtocolFields 校验 request/response 的 wire 字段：归一后的 snake_case 名在同一列表内唯一、
// required 默认 true，并返回 step 引用校验所需的元数据。
func (c *Checker) checkExternalProtocolFields(rel, opID, direction string, op map[string]any) map[string]externalProtocolField {
	out := map[string]externalProtocolField{}
	section, _ := asMap(op[direction])
	fields := asList(section["fields"])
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
		normalized := snakeCase(wireName)
		if normalized == "" || strings.HasPrefix(normalized, "_") || strings.HasPrefix(normalized, "1") {
			c.rulef("external-protocol", "%s: %s.fields[%d] wire name %q cannot be converted to a snake_case step field", rel, opID, i, wireName)
			continue
		}
		if prev, dup := seen[normalized]; dup {
			c.rulef("external-protocol", "%s: %s.fields wire names %q and %q both normalize to %q", rel, opID, prev, wireName, normalized)
			continue
		}
		seen[normalized] = wireName
		out[normalized] = externalProtocolField{WireName: wireName, Type: typ, Required: required}
	}
	return out
}

// checkExternalProtocolStep 校验 service step kind=protocol 与外部 operation 的 wire 映射：
// input 名必须是 request 字段的 snake_case 名且覆盖全部 required 字段；output 名必须来自 response 字段且类型一致。
func (c *Checker) checkExternalProtocolStep(op externalProtocolOperation, input map[string]any, step map[string]any, rel, stepID string) {
	for name := range input {
		if _, ok := op.RequestFields[name]; !ok {
			c.rulef("external-protocol-ref", "%s: step %s protocol input %q is not declared in operation request.fields", rel, stepID, name)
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
			c.rulef("external-protocol-ref", "%s: step %s protocol output %q is not declared in operation response.fields", rel, stepID, id)
			continue
		}
		if typ != "" && typ != field.Type {
			c.rulef("external-protocol-ref", "%s: step %s protocol output %s type %s does not match response field type %s", rel, stepID, id, typ, field.Type)
		}
		_ = i
	}
}
