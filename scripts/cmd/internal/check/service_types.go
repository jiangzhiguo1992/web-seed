// service_types.go 解析并校验 service 的本地 schema 类型。
package check

import (
	"fmt"
	"strings"
)

// checkInputPath 校验 params.<path>：根字段必须是 service param，嵌套字段按 param 类型解析。
func (c *Checker) checkInputPath(doc map[string]any, field string) error {
	_, err := c.inputPathType(doc, field)
	return err
}

func (c *Checker) inputPathType(doc map[string]any, field string) (string, error) {
	path, ok := splitInputField(field)
	if !ok {
		return "", fmt.Errorf("field %q must be params.<path>", field)
	}
	segs, err := parseWhenPath(path)
	if err != nil {
		return "", err
	}
	root := segs[0]
	var typ string
	found := false
	for _, raw := range asList(doc["params"]) {
		pm, _ := asMap(raw)
		if name, _ := pm["id"].(string); name == root.name {
			typ, _ = pm["type"].(string)
			found = true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("unknown input %s", root.name)
	}
	if typ == "" {
		return "", fmt.Errorf("input %s has no type", root.name)
	}
	prefix := whenSegmentPath(root)
	if root.hasIndex {
		typ, err = indexWhenType(typ)
		if err != nil {
			return "", fmt.Errorf("input %s: %v", root.name, err)
		}
	}
	for _, seg := range segs[1:] {
		typ = strings.TrimPrefix(typ, "*")
		if strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
			return "", fmt.Errorf("list input requires index before %s", seg.name)
		}
		next, ok := c.resolveTypeField(typ, seg.name)
		if !ok {
			return "", fmt.Errorf("unknown field %s of %s", seg.name, typ)
		}
		typ = next
		prefix += "." + whenSegmentPath(seg)
		if seg.hasIndex {
			typ, err = indexWhenType(typ)
			if err != nil {
				return "", fmt.Errorf("field %s: %v", seg.name, err)
			}
		}
	}
	return typ, nil
}

func (c *Checker) checkStepOutputPath(step map[string]any, output map[string]returnType, path string) error {
	_, err := c.stepOutputPathType(step, output, path)
	return err
}

func (c *Checker) stepOutputPathType(step map[string]any, output map[string]returnType, path string) (string, error) {
	segs, err := parseWhenPath(path)
	if err != nil {
		return "", err
	}
	root := segs[0]
	typ := output[root.name].typ
	if typ == "" {
		return "", fmt.Errorf("unknown step output %s", root.name)
	}
	if root.hasIndex {
		typ, err = indexWhenType(typ)
		if err != nil {
			return "", fmt.Errorf("output %s: %v", root.name, err)
		}
	}
	prefix := whenSegmentPath(root)
	for _, seg := range segs[1:] {
		typ = strings.TrimPrefix(typ, "*")
		if strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
			return "", fmt.Errorf("list output requires index before %s", seg.name)
		}
		next, ok := c.resolveTypeField(typ, seg.name)
		if !ok {
			return "", fmt.Errorf("unknown field %s of %s", seg.name, typ)
		}
		typ = next
		prefix += "." + whenSegmentPath(seg)
		if seg.hasIndex {
			typ, err = indexWhenType(typ)
			if err != nil {
				return "", fmt.Errorf("field %s: %v", seg.name, err)
			}
		}
	}
	return typ, nil
}

func indexWhenType(typ string) (string, error) {
	typ = normalizeContractType(typ)
	typ = strings.TrimPrefix(typ, "*")
	if !strings.HasPrefix(typ, "List<") || !strings.HasSuffix(typ, ">") {
		return "", fmt.Errorf("%s is not a list", typ)
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(typ, "List<"), ">")
	return strings.TrimPrefix(inner, "*"), nil
}

func (c *Checker) resolveTypeField(typ, name string) (string, bool) {
	return c.resolveTypeFieldDepth(typ, name, map[string]bool{})
}

func (c *Checker) resolveTypeFieldDepth(typ, name string, seen map[string]bool) (string, bool) {
	if resolved, ok := resolveTypeRef(typ); ok {
		typ = resolved
	}
	if strings.HasPrefix(typ, "data.entities.") {
		return c.entityFieldType(typ, name)
	}
	if seen[typ] {
		return "", false
	}
	seen[typ] = true
	defer delete(seen, typ)
	def := c.methodTypeDefs[typ]
	if def == nil {
		return "", false
	}
	return c.resolveSchemaField(def, name, seen)
}

func (c *Checker) resolveSchemaField(schema map[string]any, name string, seen map[string]bool) (string, bool) {
	if props, ok := asMap(schema["properties"]); ok {
		if raw, exists := props[name]; exists {
			if prop, ok := schemaFromAny(raw); ok {
				return c.schemaTypeName(prop)
			}
		}
	}
	// cap.services 的受限 schema DSL 用 properties 列表（每项 name + schema）。
	if props, ok := asList2(schema["properties"]); ok {
		for _, raw := range props {
			prop, _ := asMap(raw)
			if pn, _ := prop["id"].(string); pn == name {
				if ps, ok := schemaFromAny(prop["schema"]); ok {
					return c.schemaTypeName(ps)
				}
				return "", false
			}
		}
	}
	if branches, ok := asList2(schema["allOf"]); ok {
		var got string
		for _, raw := range branches {
			branch, _ := asMap(raw)
			typ, ok := c.resolveSchemaField(branch, name, seen)
			if !ok {
				continue
			}
			if got == "" {
				got = typ
			} else if got != typ {
				return "", false
			}
		}
		if got != "" {
			return got, true
		}
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if branches, ok := asList2(schema[key]); ok {
			if discSchema, ok := asMap(schema["discriminator"]); ok {
				if !c.validDiscriminator(branches, discSchema, seen) {
					return "", false
				}
				return c.resolveVariantField(branches, name, seen)
			}
			var got string
			for _, raw := range branches {
				branch, _ := asMap(raw)
				typ, ok := c.resolveSchemaField(branch, name, seen)
				if !ok {
					return "", false
				}
				if got == "" {
					got = typ
				} else if got != typ {
					return "", false
				}
			}
			if got != "" {
				return got, true
			}
		}
	}
	if ref, _ := schema["$ref"].(string); ref != "" {
		if typ, ok := resolveTypeRef(ref); ok {
			return c.resolveTypeFieldDepth(typ, name, seen)
		}
	}
	return "", false
}

// validDiscriminator 校验判别字段存在于所有分支且类型一致；mapping 的 ref 必须可解析。
func (c *Checker) validDiscriminator(branches []any, disc map[string]any, seen map[string]bool) bool {
	prop, _ := disc["propertyName"].(string)
	if prop == "" {
		return false
	}
	var got string
	for _, raw := range branches {
		branch, _ := asMap(raw)
		typ, ok := c.resolveSchemaField(branch, prop, seen)
		if !ok {
			return false
		}
		if got == "" {
			got = typ
		} else if got != typ {
			return false
		}
	}
	if mapping, ok := asMap(disc["mapping"]); ok {
		branchNames := map[string]bool{}
		for _, raw := range branches {
			branch, _ := asMap(raw)
			if name, ok := branchTypeName(branch); ok {
				branchNames[name] = true
			}
		}
		for _, raw := range mapping {
			ref, _ := raw.(string)
			name, ok := resolveTypeRef(ref)
			if !ok {
				return false
			}
			if strings.HasPrefix(name, "data.") {
				continue
			}
			if c.methodTypeDefs[name] == nil || !branchNames[name] {
				return false
			}
		}
	}
	return true
}

// resolveVariantField 在 discriminator 下允许分支特有字段：
// 只在一个分支存在即返回；多个分支都有时必须类型一致。
func (c *Checker) resolveVariantField(branches []any, name string, seen map[string]bool) (string, bool) {
	var got string
	found := false
	for _, raw := range branches {
		branch, _ := asMap(raw)
		typ, ok := c.resolveSchemaField(branch, name, seen)
		if !ok {
			continue
		}
		if found && typ != got {
			return "", false
		}
		got = typ
		found = true
	}
	if found {
		return got, true
	}
	return "", false
}

func schemaFromAny(v any) (map[string]any, bool) {
	if m, ok := asMap(v); ok {
		return m, true
	}
	if l, ok := asList2(v); ok {
		return map[string]any{"type": "array", "items": l}, true
	}
	return nil, false
}

func isArraySchema(schema map[string]any) bool {
	if kind, _ := schema["kind"].(string); kind == "array" || kind == "_types.schemas.array" {
		return true
	}
	if typ, _ := schema["type"].(string); normalizeTypeExpr(typ) == "array" {
		return true
	}
	if _, ok := asList2(schema["prefixItems"]); ok {
		return true
	}
	if _, ok := asList2(schema["items"]); ok {
		return true
	}
	return false
}

// arrayElementSchemas 返回数组所有元素 schema；
// hasIndex=true 时只返回该下标的元素，tuple/prefixItems 越界回退到 items/additionalItems。
func (c *Checker) arrayElementSchemas(schema map[string]any, index int, hasIndex bool) []map[string]any {
	schema = c.branchSchema(schema)
	var prefix []map[string]any
	if raw, ok := asList2(schema["prefixItems"]); ok {
		for _, r := range raw {
			if m, ok := asMap(r); ok {
				prefix = append(prefix, m)
			}
		}
	}
	itemsSchema, hasItemsMap := asMap(schema["items"])
	itemsList, hasItemsList := asList2(schema["items"])
	additional, _ := asMap(schema["additionalItems"])
	if hasIndex {
		if index < len(prefix) {
			return []map[string]any{prefix[index]}
		}
		if hasItemsMap {
			return []map[string]any{itemsSchema}
		}
		if hasItemsList {
			if index < len(itemsList) {
				if m, ok := asMap(itemsList[index]); ok {
					return []map[string]any{m}
				}
			}
			if additional != nil {
				return []map[string]any{additional}
			}
		}
		if additional != nil {
			return []map[string]any{additional}
		}
		return nil
	}
	var out []map[string]any
	out = append(out, prefix...)
	if hasItemsMap {
		out = append(out, itemsSchema)
	}
	if hasItemsList {
		for _, raw := range itemsList {
			if m, ok := asMap(raw); ok {
				out = append(out, m)
			}
		}
	}
	if additional != nil {
		out = append(out, additional)
	}
	return out
}

func (c *Checker) branchSchema(branch map[string]any) map[string]any {
	if ref, _ := branch["$ref"].(string); ref != "" {
		if name, ok := resolveTypeRef(ref); ok {
			if def := c.methodTypeDefs[name]; def != nil {
				return def
			}
		}
	}
	return branch
}

func branchTypeName(branch map[string]any) (string, bool) {
	if ref, _ := branch["$ref"].(string); ref != "" {
		return resolveTypeRef(ref)
	}
	if typ, _ := branch["type"].(string); typ != "" {
		return typ, true
	}
	return "", false
}

func (c *Checker) schemaTypeName(schema map[string]any) (string, bool) {
	if ref, _ := schema["$ref"].(string); ref != "" {
		return resolveTypeRef(ref)
	}
	if isArraySchema(schema) {
		elements := c.arrayElementSchemas(schema, -1, false)
		if len(elements) == 1 {
			if inner, ok := c.schemaTypeName(elements[0]); ok {
				return "List<" + inner + ">", true
			}
		}
		if len(elements) > 1 {
			union := make([]any, 0, len(elements))
			for _, elem := range elements {
				union = append(union, elem)
			}
			if inner, ok := c.inlineType(map[string]any{"oneOf": union}); ok {
				return "List<" + inner + ">", true
			}
		}
	}
	if _, ok := asList2(schema["oneOf"]); ok {
		return c.inlineType(schema)
	}
	if _, ok := asList2(schema["anyOf"]); ok {
		return c.inlineType(schema)
	}
	if _, ok := asList2(schema["allOf"]); ok {
		return c.inlineType(schema)
	}
	if props, ok := asMap(schema["properties"]); ok && len(props) > 0 {
		return c.inlineType(schema)
	}
	if typ, _ := schema["type"].(string); typ != "" {
		return typ, true
	}
	return "", false
}

func (c *Checker) inlineType(schema map[string]any) (string, bool) {
	if c.methodTypeDefs == nil {
		c.methodTypeDefs = map[string]map[string]any{}
	}
	c.inlineSeq++
	name := fmt.Sprintf("@inline/%d", c.inlineSeq)
	c.methodTypeDefs[name] = schema
	return name, true
}

func resolveTypeRef(ref string) (string, bool) {
	for _, prefix := range []string{"#/types/", "#/components/schemas/"} {
		if strings.HasPrefix(ref, prefix) {
			name := strings.TrimPrefix(ref, prefix)
			if name != "" && !strings.ContainsAny(name, "/#") {
				return name, true
			}
		}
	}
	if strings.HasPrefix(ref, "data.") {
		return ref, true
	}
	if ref != "" && !strings.ContainsAny(ref, "/#") {
		return ref, true
	}
	return "", false
}

func (c *Checker) entityFieldType(entityID, name string) (string, bool) {
	e := c.entities[entityID]
	if e == nil {
		return "", false
	}
	for _, f := range e.Fields {
		if f.JSONName == name || f.Name == name {
			return f.Type, true
		}
	}
	return "", false
}

func (c *Checker) checkTypeName(v any, typeNames map[string]bool, where string) {
	typ, _ := v.(string)
	if typ == "" {
		return
	}
	if err := validateContextErrorShape(typ); err != nil {
		c.rulef("service-param-type", "%s: %v", where, err)
		return
	}
	base, ok := parseServiceType(typ)
	if !ok {
		c.rulef("service-param-type", "%s: malformed type %s (only T, *T and one-level List<T> are allowed)", where, typ)
		return
	}
	switch {
	case strings.HasPrefix(base, "data.enums."):
		if !c.enumDeclared(base) {
			c.rulef("service-ref", "%s: unknown enum %s", where, base)
		}
		return
	case strings.HasPrefix(base, "data.entities."):
		if _, ok := c.entities[base]; !ok {
			c.rulef("service-ref", "%s: unknown entity %s", where, base)
		}
		return
	case strings.HasPrefix(base, "data.tables."):
		c.rulef("service-param-type", "%s: data.tables.* is not a method type; use data.entities.*", where)
		return
	case strings.HasPrefix(base, "data."):
		c.rulef("service-param-type", "%s: unknown type %s (only data.enums.* and data.entities.* are allowed)", where, base)
		return
	}
	switch base {
	case "object", "array", "map", "scalar", "ref":
		return
	}
	if isBuiltinType(base) {
		return
	}
	if c.valueType(base) != "" {
		return
	}
	if !typeNames[base] {
		c.rulef("service-ref", "%s: unknown type %s", where, base)
	}
}

// validateContextErrorShape 拒绝 context.Context / error 的指针或列表包装：
// 两者只能作为裸值出现在 params/returns 中。
func validateContextErrorShape(typ string) error {
	t := normalizeContractType(typ)
	ptr := strings.HasPrefix(t, "*")
	if ptr {
		t = strings.TrimSpace(strings.TrimPrefix(t, "*"))
	}
	list := strings.HasPrefix(t, "List<") && strings.HasSuffix(t, ">")
	if list {
		t = strings.TrimSpace(t[len("List<") : len(t)-1])
	}
	if (t == "context.Context" || t == "error") && (ptr || list) {
		return fmt.Errorf("%s must be a bare value, not pointer/list", t)
	}
	return nil
}

// parseServiceType 拆掉至多一层指针与一层 List<>，返回底层类型名。
func parseServiceType(typ string) (string, bool) {
	base := strings.TrimSpace(typ)
	if base == "" {
		return "", false
	}
	base = normalizeContractType(base)
	if strings.HasPrefix(base, "*") {
		base = strings.TrimSpace(strings.TrimPrefix(base, "*"))
		if base == "" || strings.HasPrefix(base, "*") {
			return "", false
		}
	}
	if strings.HasPrefix(base, "List<") {
		if !strings.HasSuffix(base, ">") {
			return "", false
		}
		inner := strings.TrimSpace(base[len("List<") : len(base)-1])
		if inner == "" || strings.HasPrefix(inner, "*") || strings.ContainsAny(inner, "<>") {
			return "", false
		}
		base = inner
	} else if strings.ContainsAny(base, "<>") {
		return "", false
	}
	if base == "" {
		return "", false
	}
	return base, true
}

func (c *Checker) checkTypeRefs(v any, typeNames map[string]bool, where string) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if k == "type" {
				c.checkTypeName(val, typeNames, where)
			}
			c.checkTypeRefs(val, typeNames, where)
		}
	case []any:
		for _, item := range x {
			c.checkTypeRefs(item, typeNames, where)
		}
	}
}

func isBuiltinType(t string) bool {
	switch t {
	case "context.Context", "error", "string", "integer", "number", "boolean", "object", "array", "any":
		return true
	}
	return strings.HasPrefix(t, "time.")
}

// collectRefs 递归收集 map/list 中的 $ref 字符串。

// inputPathSchema 解析 input 值（params.<path> 或前序 step 输出）的静态类型节点；
// 用于批量参数的字段交叉校验。索引/数组元素路径返回 false。
func (c *Checker) inputPathSchema(tc stepTypeContext, field string) (map[string]any, bool) {
	if strings.HasPrefix(field, "params.") {
		return c.paramPathSchema(tc.doc, field)
	}
	typ, err := c.inputValueType(field, tc)
	if err != nil {
		return nil, false
	}
	return c.typeNode(typ)
}

// paramPathSchema 解析 params.<path> 指向的 schema 节点；保留 inline object/array 结构。
func (c *Checker) paramPathSchema(doc map[string]any, field string) (map[string]any, bool) {
	path, ok := splitInputField(field)
	if !ok {
		return nil, false
	}
	segs, err := parseWhenPath(path)
	if err != nil || len(segs) == 0 || segs[0].hasIndex {
		return nil, false
	}
	root := segs[0]
	var typ string
	found := false
	for _, raw := range asList(doc["params"]) {
		pm, _ := asMap(raw)
		if name, _ := pm["id"].(string); name == root.name {
			typ, _ = pm["type"].(string)
			found = true
			break
		}
	}
	if !found {
		return nil, false
	}
	node, ok := c.typeNode(typ)
	if !ok {
		return nil, false
	}
	for _, seg := range segs[1:] {
		if seg.hasIndex {
			return nil, false
		}
		node, ok = c.schemaFieldNode(node, seg.name)
		if !ok {
			return nil, false
		}
	}
	return node, true
}

// typeNode 把类型名解析为 schema 节点；只处理 cap.services 本地 schema。
func (c *Checker) typeNode(typ string) (map[string]any, bool) {
	typ = strings.TrimPrefix(strings.TrimSpace(typ), "*")
	if resolved, ok := resolveTypeRef(typ); ok {
		typ = resolved
	}
	def := c.methodTypeDefs[typ]
	if def == nil {
		return nil, false
	}
	return def, true
}

// schemaFieldNode 取 object schema 的属性节点；ref 先解析。
func (c *Checker) schemaFieldNode(node map[string]any, name string) (map[string]any, bool) {
	if ref, _ := node["ref"].(string); ref != "" {
		resolved, ok := c.typeNode(ref)
		if !ok {
			return nil, false
		}
		node = resolved
	}
	if props, ok := asList2(node["properties"]); ok {
		for _, raw := range props {
			prop, _ := asMap(raw)
			if pn, _ := prop["id"].(string); pn == name {
				return schemaFromAny(prop["schema"])
			}
		}
	}
	return nil, false
}

// arrayItemNode 取 array 的 items 节点；ref 先解析。
func (c *Checker) arrayItemNode(node map[string]any) (map[string]any, bool) {
	if ref, _ := node["type"].(string); strings.HasPrefix(ref, "data.") || strings.HasPrefix(ref, "cap.services.") {
		resolved, ok := c.typeNode(ref)
		if !ok {
			return nil, false
		}
		node = resolved
	}
	if kind, _ := node["kind"].(string); kind != "array" && kind != "_types.schemas.array" {
		if typ, _ := node["type"].(string); typ != "_types.schemas.array" {
			return nil, false
		}
	}
	item, ok := schemaFromAny(node["items"])
	if !ok {
		return nil, false
	}
	if ref, _ := item["type"].(string); strings.HasPrefix(ref, "data.") || strings.HasPrefix(ref, "cap.services.") {
		return c.typeNode(ref)
	}
	return item, true
}

// isBatchObjectParam 判断目标参数是否为 list<object> 批量参数。
func isBatchObjectParam(typ string) bool {
	shape, ok := parseTypeShape(typ)
	return ok && shape.array && shape.base == "object"
}

// checkBatchParamFields 校验 list<object> 批量参数的 fields 与源 service schema 一致。
// 源不是可解析的 array<object> 时不做断言，避免与既有路径错误重复。
func (c *Checker) checkBatchParamFields(sourceNode map[string]any, p queryParam, where string) {
	if !isBatchObjectParam(p.Type) {
		return
	}
	item, ok := c.arrayItemNode(sourceNode)
	if !ok {
		c.rulef("service-input-type", "%s: source array item cannot be resolved to an object schema", where)
		return
	}
	props, ok := asList2(item["properties"])
	if !ok || len(props) == 0 {
		c.rulef("service-input-type", "%s: source array item is not an object schema", where)
		return
	}
	if len(p.Fields) == 0 {
		return
	}
	src := map[string]struct {
		typ      string
		required bool
	}{}
	for _, raw := range props {
		prop, _ := asMap(raw)
		name, _ := prop["id"].(string)
		schema, _ := schemaFromAny(prop["schema"])
		if name == "" || schema == nil {
			continue
		}
		typ, _ := c.schemaTypeName(schema)
		required, _ := prop["required"].(bool)
		src[name] = struct {
			typ      string
			required bool
		}{typ: typ, required: required}
	}
	if len(src) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, f := range p.Fields {
		seen[f.Name] = true
		got, ok := src[f.Name]
		if !ok {
			c.rulef("service-input-type", "%s: field %s does not exist in source schema", where, f.Name)
			continue
		}
		if c.canonicalTypeRef(f.Type) != c.canonicalTypeRef(got.typ) {
			c.rulef("service-input-type", "%s: field %s type %s does not match source %s", where, f.Name, f.Type, got.typ)
		}
		if f.Required != got.required {
			c.rulef("service-input-type", "%s: field %s required=%t does not match source required=%t", where, f.Name, f.Required, got.required)
		}
	}
	for name := range src {
		if !seen[name] {
			c.rulef("service-input-type", "%s: field %s from source schema is missing", where, name)
		}
	}
}
