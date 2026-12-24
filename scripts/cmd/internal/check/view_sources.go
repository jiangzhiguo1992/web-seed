// view_sources.go 校验 sources 字段树、字段显示安全与 sources.actions 的数据链参数方向。

package check

import (
	"fmt"
	"strings"
)

// viewSourceSchemaFields 递归展开 sources.<key>.schemas[].fields（含嵌套 fields）。
func viewSourceSchemaFields(source map[string]any) []map[string]any {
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

func (c *Checker) viewSourceFields(fd *viewContainerDoc, key string) []map[string]any {
	if fd.SourceFields != nil {
		if fields, ok := fd.SourceFields[key]; ok {
			return fields
		}
	}
	source, _ := asMap(fd.Sources[key])
	fields := viewSourceSchemaFields(source)
	if fd.SourceFields == nil {
		fd.SourceFields = map[string][]map[string]any{}
	}
	fd.SourceFields[key] = fields
	return fields
}

// viewBindSource 从完整 bind 路径中取出 sources.<key> 的 key。
func viewBindSource(bind string) (string, bool) {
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

// viewBindInfoSignature 校验 bind 是否指向本容器 info.params/returns 的现存签名。
func viewBindInfoSignature(fd *viewContainerDoc, bind string) bool {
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

// checkViewFieldSensitivity 校验解析到实体 secret 字段的来源字段必须显式 secret/edit，不能作为展示字段。
func (c *Checker) checkViewFieldSensitivity(fd *viewContainerDoc) {
	for key, raw := range fd.Sources {
		source, _ := asMap(raw)
		allowed := map[string]string{}
		for _, rawBinding := range asList(source["actions"]) {
			binding, _ := asMap(rawBinding)
			if stringValue(binding["kind"]) != "by_returns" {
				continue
			}
			action := c.viewAction(fd, stringValue(binding["action"]))
			if action == nil {
				continue
			}
			for _, ret := range viewParamList(action, "returns") {
				c.collectTypeFields(stringValue(ret["type"]), allowed, map[string]bool{})
			}
		}
		for _, field := range c.viewSourceFields(fd, key) {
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

// checkViewFieldBindings 校验动作参数被 step.input 或 topic 订阅消费，且 edit=true 字段被 params 输入消费。
func (c *Checker) checkViewFieldBindings(fd *viewContainerDoc) {
	consumedFields := map[string]bool{}
	for name, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		params := viewParamList(action, "params")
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
		for _, field := range c.viewSourceFields(fd, key) {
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

func viewTypesCompatible(c *Checker, declared, actual string) bool {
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

func viewSourcePathSegment(segment string) (string, int, bool) {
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

// viewSourceFieldType 解析 schemas[].type 下的字段或嵌套字段路径，例如 items[].id。
func viewSourceFieldType(c *Checker, fd *viewContainerDoc, key, schemaID string, source map[string]any, typ, path string) (string, bool, bool) {
	if typ == "_types.structures.object" {
		if strings.ContainsAny(path, ".[]") {
			return "", false, false
		}
		valuePath := viewSourceSchemaValue(key, schemaID)
		for _, raw := range asList(source["actions"]) {
			binding, _ := asMap(raw)
			if stringValue(binding["kind"]) != "to_params" || !containsString(stringList(binding["values"]), valuePath) {
				continue
			}
			action := c.viewAction(fd, stringValue(binding["action"]))
			if action == nil {
				continue
			}
			if param := viewFieldByName(viewParamList(action, "params"), path); param != nil {
				return stringValue(param["type"]), boolValue(param["nullable"]), true
			}
		}
		return "", false, false
	}
	current := stringValue(typ)
	current = normalizeContractType(current)
	nullable := false
	for _, part := range strings.Split(path, ".") {
		name, arrays, ok := viewSourcePathSegment(part)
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

func viewSourceStructuredType(typ string) bool {
	t := strings.TrimPrefix(normalizeContractType(typ), "*")
	if strings.HasPrefix(t, "_types.basics.") || strings.HasPrefix(t, "_types.customs.") || strings.HasPrefix(t, "data.enums.") || t == "error" {
		return false
	}
	return strings.HasPrefix(t, "List<") || strings.HasPrefix(t, "Map<") || strings.HasPrefix(t, "_types.structures.") || strings.HasPrefix(t, "data.entities.") || strings.HasPrefix(t, "biz.services.")
}

type viewSourceSchemaInfo struct {
	ID        string
	Type      string
	TopFields map[string]map[string]any
}

func viewSourceSchemaValue(sourceKey, schemaID string) string {
	return "sources." + sourceKey + ".schemas." + schemaID
}

func parseViewSourceSchemaValue(value string) (string, string, bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 4 || parts[0] != "sources" || parts[2] != "schemas" || parts[1] == "" || parts[3] == "" {
		return "", "", false
	}
	return parts[1], parts[3], true
}

// checkViewSource 校验 sources.<key>：字段树对账 schema 类型与嵌套字段，
// actions.values 显式引用本来源 schema，并与动作 params/returns 双向对账。
func (c *Checker) checkViewSource(fd *viewContainerDoc, key string, source map[string]any) {
	schemas := asList(source["schemas"])
	if len(schemas) == 0 {
		c.rulef("page-widget-binds", "%s: source %s schemas must not be empty", fd.Rel, key)
		return
	}
	seenField := map[string]bool{}
	schemaByID := map[string]viewSourceSchemaInfo{}
	var walkFields func(schemaID, schemaType string, fields []any)
	walkFields = func(schemaID, schemaType string, fields []any) {
		for _, rawField := range fields {
			item, _ := asMap(rawField)
			if item == nil {
				continue
			}
			id := stringValue(item["id"])
			value := stringValue(item["value"])
			declaredType := stringValue(item["type"])
			if id == "" || value == "" {
				c.rulef("page-widget-binds", "%s: source %s schemas.%s fields require id and value", fd.Rel, key, schemaID)
				continue
			}
			if seenField[id] {
				c.rulef("page-widget-binds", "%s: source %s repeats field id %s across schemas", fd.Rel, key, id)
				continue
			}
			seenField[id] = true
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
			actualType, nullable, ok := viewSourceFieldType(c, fd, key, schemaID, source, schemaType, sourceName)
			if !ok {
				c.rulef("page-widget-binds", "%s: source %s field %s value %s must reference a field that exists in %s", fd.Rel, key, id, value, schemaType)
				continue
			}
			if declaredType != "" && !viewTypesCompatible(c, declaredType, actualType) {
				c.rulef("page-widget-binds", "%s: source %s field %s type %s does not match %s.%s type %s", fd.Rel, key, id, declaredType, schemaType, sourceName, actualType)
			}
			if nullable && !boolValue(item["nullable"]) {
				c.rulef("page-widget-binds", "%s: source %s field %s is nullable at %s but non-nullable in source", fd.Rel, key, id, value)
			}
			if def, has := item["default"]; has {
				where := fmt.Sprintf("%s.sources.%s.schemas.%s.fields.%s", fd.Rel, key, schemaID, id)
				c.checkDefaultNullable(where, def, boolValue(item["nullable"]))
				c.checkDefaultType(where, def, declaredType)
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
				if !viewSourceStructuredType(actualType) {
					c.rulef("page-widget-binds", "%s: source %s field %s type %s is not structured and cannot declare nested fields", fd.Rel, key, id, actualType)
				}
				walkFields(schemaID, schemaType, nested)
			}
		}
	}
	for _, rawSchema := range schemas {
		schema, _ := asMap(rawSchema)
		schemaID := stringValue(schema["id"])
		typ := stringValue(schema["type"])
		fields := asList(schema["fields"])
		if schemaID == "" || typ == "" || len(fields) == 0 {
			c.rulef("page-widget-binds", "%s: source %s schema requires id, type and fields", fd.Rel, key)
			continue
		}
		if _, duplicate := schemaByID[schemaID]; duplicate {
			continue
		}
		top := map[string]map[string]any{}
		for _, rawField := range fields {
			field, _ := asMap(rawField)
			if id := stringValue(field["id"]); id != "" {
				if _, exists := top[id]; !exists {
					top[id] = field
				}
			}
		}
		schemaByID[schemaID] = viewSourceSchemaInfo{ID: schemaID, Type: typ, TopFields: top}
		walkFields(schemaID, typ, fields)
	}
	c.checkViewSourceBindings(fd, key, source, schemaByID)
}

func (c *Checker) checkViewSourceBindings(fd *viewContainerDoc, key string, source map[string]any, schemaByID map[string]viewSourceSchemaInfo) {
	referenced := map[string]bool{}
	for _, raw := range asList(source["actions"]) {
		binding, _ := asMap(raw)
		if binding == nil {
			continue
		}
		actionRef := stringValue(binding["action"])
		kind := stringValue(binding["kind"])
		if kind != "to_params" && kind != "by_returns" {
			c.rulef("page-widget-binds", "%s: source %s action binding kind %q must be to_params or by_returns", fd.Rel, key, kind)
		}
		action := c.viewAction(fd, actionRef)
		if action == nil {
			c.rulef("page-widget-binds", "%s: source %s action binding references unknown local action %s", fd.Rel, key, actionRef)
		}
		selected := []viewSourceSchemaInfo{}
		seenValue := map[string]bool{}
		for _, value := range stringList(binding["values"]) {
			valueKey, schemaID, ok := parseViewSourceSchemaValue(value)
			if !ok {
				c.rulef("page-widget-binds", "%s: source %s action %s values entry %s must be a full sources.<sourceKey>.schemas.<id> path", fd.Rel, key, actionRef, value)
				continue
			}
			if valueKey != key {
				c.rulef("page-widget-binds", "%s: source %s action %s values entry %s must stay within source %s", fd.Rel, key, actionRef, value, key)
				continue
			}
			schema, exists := schemaByID[schemaID]
			if !exists {
				c.rulef("page-widget-binds", "%s: source %s action %s values entry %s references unknown schema %s", fd.Rel, key, actionRef, value, schemaID)
				continue
			}
			referenced[schemaID] = true
			if !seenValue[value] {
				seenValue[value] = true
				selected = append(selected, schema)
			}
		}
		if action == nil || (kind != "to_params" && kind != "by_returns") {
			continue
		}
		switch kind {
		case "to_params":
			matchedParam := map[string]bool{}
			for _, schema := range selected {
				matchedSchema := false
				for _, param := range viewParamList(action, "params") {
					paramID := stringValue(param["id"])
					if paramID == "" {
						continue
					}
					field, exists := schema.TopFields[paramID]
					if !exists {
						continue
					}
					matchedParam[paramID] = true
					matchedSchema = true
					fieldType := stringValue(field["type"])
					paramType := stringValue(param["type"])
					if fieldType != "" && paramType != "" && !viewTypesCompatible(c, fieldType, paramType) {
						c.rulef("page-widget-binds", "%s: source %s field %s type %s does not match action %s param %s type %s", fd.Rel, key, paramID, fieldType, actionRef, paramID, paramType)
					}
				}
				if !matchedSchema {
					c.rulef("page-widget-binds", "%s: source %s schema %s in values does not provide any param of action %s", fd.Rel, key, schema.ID, actionRef)
				}
			}
			for _, param := range viewParamList(action, "params") {
				paramID := stringValue(param["id"])
				if paramID != "" && viewParamRequired(param) && !matchedParam[paramID] {
					c.rulef("page-widget-binds", "%s: source %s schemas are missing required action param %s for %s", fd.Rel, key, paramID, actionRef)
				}
			}
		case "by_returns":
			matchedReturn := map[string]bool{}
			returns := viewParamList(action, "returns")
			for _, schema := range selected {
				matchedSchema := false
				for _, ret := range returns {
					retID := stringValue(ret["id"])
					retType := strings.TrimSpace(stringValue(ret["type"]))
					if retType == "" || retID == "" {
						continue
					}
					if viewTypesCompatible(c, retType, schema.Type) {
						matchedReturn[retID] = true
						matchedSchema = true
					}
				}
				if !matchedSchema {
					c.rulef("page-widget-binds", "%s: source %s schema %s type %s in values has no corresponding return in action %s", fd.Rel, key, schema.ID, schema.Type, actionRef)
				}
			}
			for _, ret := range returns {
				retID := stringValue(ret["id"])
				retType := strings.TrimSpace(stringValue(ret["type"]))
				if retID == "" || retType == "" {
					continue
				}
				if !matchedReturn[retID] {
					c.rulef("page-widget-binds", "%s: source %s action %s return %s type %s has no corresponding schemas item in values", fd.Rel, key, actionRef, retID, retType)
				}
			}
		}
	}
	for schemaID := range schemaByID {
		if !referenced[schemaID] {
			c.rulef("page-widget-binds", "%s: source %s schema %s is not referenced by any sources.actions.values", fd.Rel, key, schemaID)
		}
	}
}
