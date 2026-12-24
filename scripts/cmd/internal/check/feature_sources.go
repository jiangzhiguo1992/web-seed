// feature_sources.go 校验 sources 字段树、字段显示安全与 sources.actions 的数据链参数方向。

package check

import (
	"fmt"
	"sort"
	"strings"
)

// featureSourceSchemaFields 递归展开 sources.<key>.schemas[].fields（含嵌套 fields）。
func featureSourceSchemaFields(source map[string]any) []map[string]any {
	var out []map[string]any
	var walk func([]any)
	walk = func(items []any) {
		for _, rawField := range items {
			field, _ := asMap(rawField)
			if field == nil {
				continue
			}
			out = append(out, field)
			if nested := asList(field["fields"]); len(nested) > 0 {
				walk(nested)
			}
		}
	}
	for _, rawSchema := range asList(source["schemas"]) {
		schema, _ := asMap(rawSchema)
		walk(asList(schema["fields"]))
	}
	return out
}

func (c *Checker) featureSourceFields(fd *featureContainerDoc, key string) []map[string]any {
	if fd.SourceFields != nil {
		if fields, ok := fd.SourceFields[key]; ok {
			return fields
		}
	}
	source, _ := asMap(fd.Sources[key])
	fields := featureSourceSchemaFields(source)
	if fd.SourceFields == nil {
		fd.SourceFields = map[string][]map[string]any{}
	}
	fd.SourceFields[key] = fields
	return fields
}

// featureBindSource 从完整 bind 路径中取出 sources.<key> 的 key。
func featureBindSource(bind string) (string, bool) {
	const prefix = "sources."
	if !strings.HasPrefix(bind, prefix) {
		return "", false
	}
	key := strings.TrimPrefix(bind, prefix)
	if key == "" || strings.Contains(key, ".") {
		return "", false
	}
	return key, true
}

// featureBindInfoSignature 校验 bind 是否指向本容器 info.params/returns 的现存签名。
func featureBindInfoSignature(fd *featureContainerDoc, bind string) bool {
	parts := strings.Split(bind, ".")
	if len(parts) != 3 || parts[0] != "info" || (parts[1] != "params" && parts[1] != "returns") {
		return false
	}
	sigs, _ := asMap(fd.Info[parts[1]])
	if sigs == nil {
		return false
	}
	_, ok := sigs[parts[2]]
	return ok
}

// checkFeatureFieldSensitivity 校验解析到实体 secret 字段的来源字段必须显式 secret/edit，不能作为展示字段。
func (c *Checker) checkFeatureFieldSensitivity(fd *featureContainerDoc) {
	for key, raw := range fd.Sources {
		source, _ := asMap(raw)
		allowed := map[string]string{}
		for _, rawBinding := range asList(source["actions"]) {
			binding, _ := asMap(rawBinding)
			if stringValue(binding["kind"]) != "by_returns" {
				continue
			}
			action := c.featureSourceAction(fd, stringValue(binding["action"]))
			if action == nil {
				continue
			}
			for _, ret := range featureParamList(action, "returns") {
				c.collectTypeFields(stringValue(ret["type"]), allowed, map[string]bool{})
			}
		}
		for _, field := range c.featureSourceFields(fd, key) {
			name := stringValue(field["id"])
			value := stringValue(field["value"])
			sourceName := name
			if idx := strings.LastIndex(value, "."); idx >= 0 {
				sourceName = value[idx+1:]
			}
			if idx := strings.LastIndex(sourceName, "[]"); idx >= 0 {
				sourceName = sourceName[:idx]
			}
			if name == "" || allowed[sourceName] != sensitivitySecret {
				continue
			}
			if !boolValue(field["secret"]) {
				c.rulef("page-field-sensitivity", "%s: source %s secret field %s must declare secret: true", fd.Rel, key, name)
			}
			if !boolValue(field["edit"]) {
				c.rulef("page-field-sensitivity", "%s: source %s display widget must not bind secret field %s", fd.Rel, key, name)
			}
		}
	}
}

// checkFeatureFieldBindings 校验动作参数被 step.input 或 topic 订阅消费，且 edit=true 字段被 params 输入消费。
func (c *Checker) checkFeatureFieldBindings(fd *featureContainerDoc) {
	consumedFields := map[string]bool{}
	for name, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		params := featureParamList(action, "params")
		for _, param := range params {
			paramID := stringValue(param["id"])
			if paramID == "" {
				continue
			}
			consumed := false
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				for _, rawIn := range asList(step["input"]) {
					in, _ := asMap(rawIn)
					value := stringValue(in["value"])
					if value == "params."+paramID || strings.HasPrefix(value, "params."+paramID+".") {
						consumed = true
						consumedFields[paramID] = true
					}
				}
			}
			for _, raw := range asList(fd.Info["topics"]) {
				entry, _ := asMap(raw)
				if stringValue(entry["consumer"]) == fd.ID+".actions."+name {
					consumed = true
				}
			}
			if !consumed {
				c.rulef("page-field-binding", "%s: action %s param %s is not consumed by step.input", fd.Rel, name, paramID)
			}
		}
	}
	for key := range fd.Sources {
		for _, field := range c.featureSourceFields(fd, key) {
			name := stringValue(field["id"])
			if name == "" || !boolValue(field["edit"]) {
				continue
			}
			if !consumedFields[name] {
				c.rulef("page-field-refs", "%s: form field %s is not consumed by any operations step", fd.Rel, name)
			}
		}
	}
}

func featureTypesCompatible(c *Checker, declared, actual string) bool {
	rawDeclared := strings.TrimPrefix(strings.TrimSpace(declared), "*")
	rawActual := strings.TrimPrefix(strings.TrimSpace(actual), "*")
	if rawDeclared == rawActual || c.pageTypeCompatible(rawDeclared, rawActual) || c.pageTypeCompatible(rawActual, rawDeclared) {
		return true
	}
	declared = strings.TrimPrefix(normalizeContractType(declared), "*")
	actual = strings.TrimPrefix(normalizeContractType(actual), "*")
	if declared == actual {
		return true
	}
	return c.pageTypeCompatible(declared, actual) || c.pageTypeCompatible(actual, declared)
}

func featureSourcePathSegment(segment string) (string, int, bool) {
	arrays := 0
	for strings.HasSuffix(segment, "[]") {
		arrays++
		segment = strings.TrimSuffix(segment, "[]")
	}
	if segment == "" {
		return "", 0, false
	}
	for i, r := range segment {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return "", 0, false
	}
	return segment, arrays, true
}

// featureSourceFieldType 解析 schemas[].type 下的字段或嵌套字段路径，例如 items[].id。
func featureSourceFieldType(c *Checker, fd *featureContainerDoc, source map[string]any, typ, path string) (string, bool, bool) {
	if typ == "_types.structures.object" {
		if strings.ContainsAny(path, ".[]") {
			return "", false, false
		}
		for _, raw := range asList(source["actions"]) {
			binding, _ := asMap(raw)
			if stringValue(binding["kind"]) != "to_params" {
				continue
			}
			action := c.featureSourceAction(fd, stringValue(binding["action"]))
			if action == nil {
				continue
			}
			if param := featureFieldByName(featureParamList(action, "params"), path); param != nil {
				return stringValue(param["type"]), boolValue(param["nullable"]), true
			}
		}
		return "", false, false
	}
	current := stringValue(typ)
	current = normalizeContractType(current)
	nullable := false
	for _, part := range strings.Split(path, ".") {
		name, arrays, ok := featureSourcePathSegment(part)
		if !ok {
			return "", false, false
		}
		current = strings.TrimPrefix(current, "*")
		next, ok := c.resolveTypeField(current, name)
		if !ok {
			return "", false, false
		}
		if fieldNullable, known := c.resolveTypeFieldNullable(current, name); known && fieldNullable {
			nullable = true
		}
		if strings.HasPrefix(strings.TrimSpace(next), "*") {
			nullable = true
		}
		current = strings.TrimPrefix(normalizeContractType(next), "*")
		for i := 0; i < arrays; i++ {
			if !strings.HasPrefix(current, "List<") || !strings.HasSuffix(current, ">") {
				return "", false, false
			}
			inner := strings.TrimSpace(current[len("List<") : len(current)-1])
			current = strings.TrimPrefix(normalizeContractType(inner), "*")
		}
	}
	return current, nullable, true
}

func featureSourceStructuredType(typ string) bool {
	t := strings.TrimPrefix(normalizeContractType(typ), "*")
	if strings.HasPrefix(t, "_types.basics.") || strings.HasPrefix(t, "_types.customs.") || strings.HasPrefix(t, "data.enums.") || t == "error" {
		return false
	}
	return strings.HasPrefix(t, "List<") || strings.HasPrefix(t, "Map<") || strings.HasPrefix(t, "_types.structures.") || strings.HasPrefix(t, "data.entities.") || strings.HasPrefix(t, "cap.services.")
}

// checkFeatureSource 校验 sources.<key>：字段树对账 schema 类型、嵌套字段、动作 params/returns 与 sources.actions.kind。
func (c *Checker) checkFeatureSource(fd *featureContainerDoc, key string, source map[string]any) {
	schemas := asList(source["schemas"])
	if len(schemas) == 0 {
		c.rulef("page-widget-binds", "%s: source %s schemas must not be empty", fd.Rel, key)
		return
	}
	seenField := map[string]bool{}
	schemaTypes := []string{}
	schemaTopFields := map[string]map[string]map[string]any{}
	var walkFields func(schemaType string, fields []any)
	walkFields = func(schemaType string, fields []any) {
		for _, rawField := range fields {
			item, _ := asMap(rawField)
			if item == nil {
				continue
			}
			id := stringValue(item["id"])
			value := stringValue(item["value"])
			declaredType := stringValue(item["type"])
			if id == "" || value == "" {
				c.rulef("page-widget-binds", "%s: source %s schemas.%s fields require id and value", fd.Rel, key, schemaType)
				continue
			}
			if seenField[id] {
				c.rulef("page-widget-binds", "%s: source %s repeats field id %s across schemas", fd.Rel, key, id)
				continue
			}
			seenField[id] = true
			if top := schemaTopFields[schemaType]; top == nil {
				schemaTopFields[schemaType] = map[string]map[string]any{}
			}
			prefix := schemaType + "."
			if !strings.HasPrefix(value, prefix) {
				c.rulef("page-widget-binds", "%s: source %s field %s value %s must start with schema type %s plus '.'", fd.Rel, key, id, value, schemaType)
				continue
			}
			sourceName := strings.TrimPrefix(value, prefix)
			if sourceName == "" {
				c.rulef("page-widget-binds", "%s: source %s field %s value %s must be %s followed by a field path", fd.Rel, key, id, value, prefix)
				continue
			}
			actualType, nullable, ok := featureSourceFieldType(c, fd, source, schemaType, sourceName)
			if !ok {
				c.rulef("page-widget-binds", "%s: source %s field %s value %s must reference a field that exists in %s", fd.Rel, key, id, value, schemaType)
				continue
			}
			if declaredType != "" && !featureTypesCompatible(c, declaredType, actualType) {
				c.rulef("page-widget-binds", "%s: source %s field %s type %s does not match %s.%s type %s", fd.Rel, key, id, declaredType, schemaType, sourceName, actualType)
			}
			if nullable && !boolValue(item["nullable"]) {
				c.rulef("page-widget-binds", "%s: source %s field %s is nullable at %s but non-nullable in source", fd.Rel, key, id, value)
			}
			if def, hasDefault := item["default"]; hasDefault {
				wherePath := fmt.Sprintf("%s: source %s field %s", fd.Rel, key, id)
				c.checkDefaultNullable(wherePath, def, boolValue(item["nullable"]))
				typeRef := declaredType
				if typeRef == "" {
					typeRef = actualType
				}
				c.checkDefaultType(wherePath, def, typeRef)
			}
			if boolValue(item["edit"]) {
				validation := stringValue(item["validation"])
				if strings.TrimSpace(validation) == "" {
					c.rulef("page-widget-binds", "%s: source %s editable field %s requires validation text", fd.Rel, key, id)
				} else if invalidNaturalLanguageDescription(validation) {
					c.rulef("page-widget-binds", "%s: source %s field %s validation must be natural-language validation text, not an expression or pseudocode, got %q", fd.Rel, key, id, validation)
				}
			}
			nested := asList(item["fields"])
			if len(nested) > 0 {
				if !featureSourceStructuredType(actualType) {
					c.rulef("page-widget-binds", "%s: source %s field %s type %s is not structured and cannot declare nested fields", fd.Rel, key, id, actualType)
				}
				walkFields(schemaType, nested)
			}
		}
	}
	for _, rawSchema := range schemas {
		schema, _ := asMap(rawSchema)
		typ := stringValue(schema["type"])
		fields := asList(schema["fields"])
		if typ == "" || len(fields) == 0 {
			c.rulef("page-widget-binds", "%s: source %s schema requires type and fields", fd.Rel, key)
			continue
		}
		schemaTypes = append(schemaTypes, typ)
		if schemaTopFields[typ] == nil {
			schemaTopFields[typ] = map[string]map[string]any{}
		}
		for _, rawField := range fields {
			field, _ := asMap(rawField)
			if id := stringValue(field["id"]); id != "" {
				if _, exists := schemaTopFields[typ][id]; !exists {
					schemaTopFields[typ][id] = field
				}
			}
		}
		walkFields(typ, fields)
	}

	for _, raw := range asList(source["actions"]) {
		binding, _ := asMap(raw)
		if binding == nil {
			continue
		}
		actionRef := stringValue(binding["action"])
		action := c.featureSourceAction(fd, actionRef)
		if action == nil {
			// sources.actions 只做参数方向的数据链校验，不校验 action 引用本身。
			continue
		}
		actionReturns := featureParamList(action, "returns")
		switch stringValue(binding["kind"]) {
		case "by_returns":
			for _, ret := range actionReturns {
				retType := strings.TrimSpace(stringValue(ret["type"]))
				if retType == "" {
					continue
				}
				matched := false
				for _, schemaType := range schemaTypes {
					if featureTypesCompatible(c, retType, schemaType) {
						matched = true
						break
					}
				}
				if !matched {
					c.rulef("page-widget-binds", "%s: source %s action %s return %s type %s has no corresponding schemas item", fd.Rel, key, actionRef, stringValue(ret["id"]), retType)
					continue
				}
				if !boolValue(ret["nullable"]) {
					continue
				}
				for _, schemaType := range schemaTypes {
					if !featureTypesCompatible(c, retType, schemaType) {
						continue
					}
					fields := schemaTopFields[schemaType]
					ids := make([]string, 0, len(fields))
					for id := range fields {
						ids = append(ids, id)
					}
					sort.Strings(ids)
					for _, id := range ids {
						if !boolValue(fields[id]["nullable"]) {
							c.rulef("page-widget-binds", "%s: source %s field %s is non-nullable but action %s return %s is nullable", fd.Rel, key, id, actionRef, stringValue(ret["id"]))
						}
					}
				}
			}
		case "to_params":
			for _, schemaType := range schemaTypes {
				fields := schemaTopFields[schemaType]
				ids := make([]string, 0, len(fields))
				for id := range fields {
					ids = append(ids, id)
				}
				sort.Strings(ids)
				for _, id := range ids {
					field := fields[id]
					param := featureFieldByName(featureParamList(action, "params"), id)
					if param == nil {
						c.rulef("page-widget-binds", "%s: source %s schemas.%s field %s is not declared by action %s params", fd.Rel, key, schemaType, id, actionRef)
						continue
					}
					fieldType := stringValue(field["type"])
					paramType := stringValue(param["type"])
					if fieldType != "" && paramType != "" && !featureTypesCompatible(c, fieldType, paramType) {
						c.rulef("page-widget-binds", "%s: source %s field %s type %s does not match action %s param %s type %s", fd.Rel, key, id, fieldType, actionRef, id, paramType)
					}
					if boolValue(field["nullable"]) && !boolValue(param["nullable"]) {
						c.rulef("page-widget-binds", "%s: source %s field %s is nullable but action %s param %s is not", fd.Rel, key, id, actionRef, id)
					}
				}
			}
		default:
			c.rulef("page-widget-binds", "%s: source %s action binding kind %q must be to_params or by_returns", fd.Rel, key, stringValue(binding["kind"]))
		}
	}
}

func (c *Checker) featureSourceAction(fd *featureContainerDoc, ref string) map[string]any {
	if action := c.featureAction(fd, ref); action != nil {
		return action
	}
	return c.featureActionByFullID(ref)
}
