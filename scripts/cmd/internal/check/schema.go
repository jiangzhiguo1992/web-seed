// schema.go 校验受限 schema DSL：两层语法。
//
// schema 节点（object / array / map / scalar / ref）只描述值域；
// property 条目（name + schema + 槽位注解）只允许出现在 object.properties[]。
// 槽位键出现在节点位置直接报 schema.slot-position，避免 read_only 等被误读为类型属性。
// 标量约束只在 _meta/_types.yaml，这里不重复定义 minLength/minimum 等线格式键。
package check

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// validateSchemaNode 校验一个值域节点。
func (c *Checker) validateSchemaNode(v any, path string) {
	c.validateSchemaNodeWith(v, path, nil)
}

// validateSchemaNodeWith 校验值域节点；allowed 非空时限制节点种类。
func (c *Checker) validateSchemaNodeWith(v any, path string, allowed []string) {
	m, ok := asMap(v)
	if !ok {
		c.rulef("schema.type", "%s: must be a schema object", path)
		return
	}
	kind, ok := contractspec.SchemaNodeKind(m, c.nodeKinds)
	if !ok {
		c.rulef("schema.type", "%s: schema node must have exactly one of kind or type", path)
		return
	}
	if !allowsSchemaKind(allowed, kind) {
		c.rulef("schema.kind", "%s: schema kind %s is not allowed here (allowed: %v)", path, kind, allowed)
		return
	}
	kindSpec, ok := c.nodeKinds[kind]
	if !ok {
		c.rulef("schema.type", "%s: schema kind %s is not defined", path, kind)
		return
	}
	allowedKeys := map[string]bool{}
	for _, key := range kindSpec.Keys {
		allowedKeys[key.Name] = true
	}
	slots := c.propertyKeySet()
	for key := range m {
		if allowedKeys[key] {
			continue
		}
		if slots[key] {
			c.rulef("schema.slot-position", "%s: %q is a property key and must not appear on a schema node", path, key)
			continue
		}
		c.rulef("schema.unknown-field", "%s: unknown schema key %q", path, key)
	}
	switch kind {
	case "object":
		c.validateObjectNode(m, path)
	case "array":
		c.validateArrayNode(m, path)
	case "map":
		c.validateMapNode(m, path)
	case "scalar":
		c.validateScalarNode(m, path)
	case "ref":
		c.validateRefNode(m, path)
	default:
		c.rulef("schema.type", "%s: unsupported schema kind %s", path, kind)
	}
	c.validateSchemaKeyValues(m, path, kindSpec.Keys)
}

// validateObjectNode 校验对象节点的额外不变量：属性名唯一、方向互斥、槽位默认值。
// 字段是否齐全、类型是否正确由 properties.item_fields 的通用校验负责。
func (c *Checker) validateObjectNode(m map[string]any, path string) {
	raw, present := m["properties"]
	if !present {
		c.rulef("schema.required", "%s: object node requires properties", path)
		return
	}
	props, ok := asList2(raw)
	if !ok {
		return // validateValue 的 list<object> 会报 must be list
	}
	names := map[string]bool{}
	propSchemas := map[string]map[string]any{}
	for i, item := range props {
		pm, ok := asMap(item)
		if !ok {
			continue // validateValue 的 list<object> 会报 must be object
		}
		if name, _ := pm["id"].(string); name != "" {
			names[name] = true
			if schema, ok := asMap(pm["schema"]); ok {
				propSchemas[name] = schema
			}
		}
		c.validatePropertyExtras(pm, fmt.Sprintf("%s.properties[%d]", path, i))
	}
	c.validateNodeRules(m, "object", path, names)
	c.validateObjectRuleLiterals(m, path, propSchemas)
}

// validateObjectRuleLiterals 校验 object 级 validation 中 input.<属性> 与字面量的比较：
// 枚举字面量必须属于枚举；实体/对象/容器只能与 null 比较；可判定的标量类型必须匹配。
// 这样 AI 在 schema.validation 里写错枚举值或类型时会在 contract-check 阶段失败。
func (c *Checker) validateObjectRuleLiterals(m map[string]any, path string, props map[string]map[string]any) {
	raw, ok := m["validation"]
	if !ok {
		return
	}
	list, ok := asList2(raw)
	if !ok {
		return
	}
	for i, item := range list {
		vm, ok := asMap(item)
		if !ok {
			continue
		}
		rule, _ := vm["rule"].(string)
		if strings.TrimSpace(rule) == "" {
			continue
		}
		node, err := parseWhen(rule)
		if err != nil {
			continue // 语法错误已由 validateNodeRules 报出
		}
		where := fmt.Sprintf("%s.validation[%d]", path, i)
		walkWhenCompares(node, func(cmp *whenNode) {
			field, lit := cmp.left, cmp.right
			if field.kind != "field" && lit.kind == "field" {
				field, lit = lit, field
			}
			if field.kind != "field" || lit.kind != "literal" {
				return
			}
			raw, _ := field.value.(string)
			if !strings.HasPrefix(raw, "input.") {
				return
			}
			name := strings.TrimPrefix(raw, "input.")
			schema := props[name]
			if schema == nil {
				return // 未知属性已由 validateNodeRules 报出
			}
			c.checkObjectLiteral(schema, lit.value, where+"."+name)
		})
	}
}

// checkObjectLiteral 校验单个 schema 属性与字面量的兼容性。
func (c *Checker) checkObjectLiteral(schema map[string]any, lit any, where string) {
	if lit == nil {
		return // null 比较不检查；可空性由业务规则决定
	}
	if kind, _ := schema["kind"].(string); kind != "" {
		c.rulef("schema.validation", "%s: %s must be compared with null only", where, kind)
		return
	}
	typ, _ := schema["type"].(string)
	if typ == "" {
		return
	}
	if strings.HasPrefix(typ, "data.entities.") || (strings.HasPrefix(typ, "cap.services.") && strings.Contains(typ, ".schemas.")) {
		c.rulef("schema.validation", "%s: %s must be compared with null only", where, typ)
		return
	}
	c.checkLiteral(typ, lit, where)
}

// checkLiteral 校验字面量与具体类型（含枚举、自定义类型）的兼容性。
func (c *Checker) checkLiteral(typ string, lit any, where string) {
	if lit == nil {
		return
	}
	if strings.HasPrefix(typ, "data.enums.") {
		value, ok := lit.(string)
		if !ok {
			c.rulef("schema.validation", "%s: enum %s requires a string literal, got %v", where, typ, lit)
			return
		}
		if values := c.enumValues[typ]; values != nil && !values[value] {
			c.rulef("schema.validation", "%s: %q is not a value of %s", where, value, typ)
		}
		return
	}
	if strings.HasPrefix(typ, "data.entities.") || (strings.HasPrefix(typ, "cap.services.") && strings.Contains(typ, ".schemas.")) {
		c.rulef("schema.validation", "%s: %s must be compared with null only", where, typ)
		return
	}
	expr, err := parseTypeExpr(typ, c.valueTypes)
	if err != nil {
		return // 类型语法错误由 schema.type 报出
	}
	if custom, ok := c.valueTypes.CustomTypes[expr.Base]; ok {
		if family, _, ok := custom.Basics(); ok {
			expr.Base = family
		}
	}
	switch expr.Base {
	case "list", "set", "array", "map", "object":
		c.rulef("schema.validation", "%s: %s must be compared with null only", where, typ)
		return
	case "string":
		if _, ok := lit.(string); !ok {
			c.rulef("schema.validation", "%s: literal %v is not a string for %s", where, lit, typ)
		}
	case "integer":
		if _, ok := toInt(lit); !ok {
			c.rulef("schema.validation", "%s: literal %v is not an integer for %s", where, lit, typ)
		}
	case "float", "number", "decimal":
		if _, ok := toFloat(lit); !ok {
			c.rulef("schema.validation", "%s: literal %v is not a number for %s", where, lit, typ)
		}
	case "boolean":
		if _, ok := lit.(bool); !ok {
			c.rulef("schema.validation", "%s: literal %v is not a boolean for %s", where, lit, typ)
		}
	case "timestamp", "datetime", "bytes":
		if _, ok := lit.(string); !ok {
			c.rulef("schema.validation", "%s: literal %v is not a string for %s", where, lit, typ)
		}
	}
}

// validateNodeRules 校验节点级 validation：rule 可解析，字段引用符合 kind。
// object 引用 input.<属性名>；scalar/array/map 引用 value；ref 引用 value 或 value.<path>。
func (c *Checker) validateNodeRules(m map[string]any, kind, path string, names map[string]bool) {
	raw, ok := m["validation"]
	if !ok {
		return
	}
	list, ok := asList2(raw)
	if !ok {
		return // validateValue 的 list<object> 会报 must be list
	}
	for i, item := range list {
		where := fmt.Sprintf("%s.validation[%d]", path, i)
		vm, ok := asMap(item)
		if !ok {
			continue
		}
		rule, _ := vm["rule"].(string)
		if strings.TrimSpace(rule) == "" {
			continue // validateDoc 会报 required
		}
		node, err := parseWhen(rule)
		if err != nil {
			c.rulef("schema.validation", "%s.rule: %v", where, err)
			continue
		}
		var refPaths map[string]*entityFieldInfo
		if kind == "ref" {
			refPaths = map[string]*entityFieldInfo{}
		}
		for _, field := range whenFields(node, "") {
			if strings.HasPrefix(field, "input.") {
				if kind != "object" {
					c.rulef("schema.validation", "%s.rule: only object rules may reference %s", where, field)
					continue
				}
				prop := strings.TrimPrefix(field, "input.")
				if !names[prop] {
					c.rulef("schema.validation", "%s.rule: unknown property %s", where, prop)
				}
				continue
			}
			if field == "value" || strings.HasPrefix(field, "value.") {
				if kind == "object" {
					c.rulef("schema.validation", "%s.rule: object rules must reference input.<property>, not %s", where, field)
					continue
				}
				if kind != "ref" && field != "value" {
					c.rulef("schema.validation", "%s.rule: %s nodes may only reference value", where, kind)
					continue
				}
				if kind == "ref" && strings.HasPrefix(field, "value.") {
					rest := strings.TrimPrefix(field, "value.")
					if _, ok := refPaths[rest]; !ok {
						refPaths[rest] = c.resolveRefValuePath(m, rest, where)
					}
				}
				continue
			}
			c.rulef("schema.validation", "%s.rule: unknown field %s", where, field)
		}
		if kind == "ref" {
			c.checkRefEnumRules(node, refPaths, where)
		}
		if kind != "object" {
			c.checkValueRuleLiterals(m, kind, node, where)
		}
	}
}

// checkValueRuleLiterals 校验非 object 节点 validation 中 value 与字面量的比较：
// scalar 按 type 校验；array/map/ref 的 value 只能与 null 比较。
func (c *Checker) checkValueRuleLiterals(m map[string]any, kind string, node *whenNode, where string) {
	walkWhenCompares(node, func(cmp *whenNode) {
		field, lit := cmp.left, cmp.right
		if field.kind != "field" && lit.kind == "field" {
			field, lit = lit, field
		}
		if field.kind != "field" || lit.kind != "literal" {
			return
		}
		if field.value != "value" {
			return
		}
		switch kind {
		case "scalar":
			typ, _ := m["type"].(string)
			c.checkLiteral(typ, lit.value, where)
		case "array", "map", "ref":
			if lit.value != nil {
				c.rulef("schema.validation", "%s: %s must be compared with null only", where, kind)
			}
		}
	})
}

// validatePropertyExtras 校验 properties 条目的额外不变量；通用字段规则由
// properties.item_fields 负责，这里不重复。
func (c *Checker) validatePropertyExtras(m map[string]any, path string) {
	if raw, ok := m["description"]; ok {
		if s, _ := raw.(string); strings.TrimSpace(s) == "" {
			c.rulef("schema.non-empty", "%s.description: must not be empty", path)
		}
	}
	if ro, _ := m["read_only"].(bool); ro {
		if wo, _ := m["write_only"].(bool); wo {
			c.rulef("schema.conflict", "%s: read_only and write_only cannot both be true", path)
		}
		if _, ok := m["default"]; ok {
			c.rulef("schema.conflict", "%s: read_only must not declare default", path)
		}
	}
	if def, ok := m["default"]; ok {
		if sm, ok := asMap(m["schema"]); ok {
			if ref, _ := sm["type"].(string); strings.HasPrefix(ref, "data.enums.") {
				if values := c.enumValues[ref]; values != nil {
					if s, ok := def.(string); !ok || !values[s] {
						c.rulef("schema.default", "%s.default: %v is not a value of %s", path, def, ref)
					}
				}
			} else if typ, _ := sm["type"].(string); typ != "" {
				typ = normalizeTypeExpr(typ)
				if typ != "object" && typ != "array" && typ != "map" {
					if family := c.valueType(typ); family != "" {
						if ok, want := defaultMatchesType(def, family); !ok {
							c.rulef("schema.default", "%s.default: must be %s for type %s", path, want, family)
						}
					}
				}
			}
		}
	}
}

// resolveRefValuePath 解析 ref 节点的 value.<path> 到目标 entity 字段。
// 只展开 data.entities.*；多级路径按 relation 的 type 递归进入目标 entity。
func (c *Checker) resolveRefValuePath(m map[string]any, rest, where string) *entityFieldInfo {
	ref, _ := m["type"].(string)
	cur := c.entities[ref]
	if cur == nil {
		return nil
	}
	segs := strings.Split(rest, ".")
	for i, seg := range segs {
		f := findEntityField(cur, seg)
		if f == nil {
			// 规则通常写 JSON 名（snake_case），findEntityField 只匹配 Go 名。
			for j := range cur.Fields {
				if cur.Fields[j].JSONName == seg {
					f = &cur.Fields[j]
					break
				}
			}
		}
		if f == nil {
			c.rulef("schema.validation", "%s.rule: unknown entity field %s", where, seg)
			return nil
		}
		if i == len(segs)-1 {
			return f
		}
		typ := normalizeContractType(f.Type)
		typ = strings.TrimPrefix(typ, "*")
		if strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
			typ = strings.TrimSuffix(strings.TrimPrefix(typ, "List<"), ">")
		}
		next := c.entities[typ]
		if next == nil {
			c.rulef("schema.validation", "%s.rule: %s is not an entity; cannot traverse", where, seg)
			return nil
		}
		cur = next
	}
	return nil
}

// checkRefEnumRules 校验 ref 规则的比较字面量：
// 枚举字段的值必须来自枚举，relation/entity 字段只能与 null 比较。
func (c *Checker) checkRefEnumRules(node *whenNode, paths map[string]*entityFieldInfo, where string) {
	walkWhenCompares(node, func(cmp *whenNode) {
		field, lit := cmp.left, cmp.right
		if field.kind != "field" && lit.kind == "field" {
			field, lit = lit, field
		}
		if field.kind != "field" || lit.kind != "literal" {
			return
		}
		path, _ := field.value.(string)
		if !strings.HasPrefix(path, "value.") {
			return
		}
		f := paths[strings.TrimPrefix(path, "value.")]
		if f == nil {
			return
		}
		if f.IsRelation || strings.HasPrefix(f.Type, "data.entities.") {
			if lit.value != nil {
				c.rulef("schema.validation", "%s.rule: %s is an entity; compare with null only", where, path)
			}
			return
		}
		s, ok := lit.value.(string)
		if !ok || !strings.HasPrefix(f.Type, "data.enums.") {
			return
		}
		if values := c.enumValues[f.Type]; values != nil && !values[s] {
			c.rulef("schema.validation", "%s.rule: %q is not a value of %s", where, s, f.Type)
		}
	})
}

// walkWhenCompares 深度优先遍历比较节点。
func walkWhenCompares(n *whenNode, fn func(*whenNode)) {
	if n == nil {
		return
	}
	if n.kind == "compare" {
		fn(n)
	}
	walkWhenCompares(n.left, fn)
	walkWhenCompares(n.right, fn)
}

// propertyKeySet 返回槽位键集合，用于区分「节点上放错位置的槽位键」与真正未知的键。
func (c *Checker) propertyKeySet() map[string]bool {
	set := make(map[string]bool, len(c.propertyKeys))
	for _, key := range c.propertyKeys {
		set[key.Name] = true
	}
	return set
}

func (c *Checker) validateArrayNode(m map[string]any, path string) {
	if _, present := m["items"]; !present {
		c.rulef("schema.required", "%s: array node requires items", path)
	}
	c.checkNodeSeqBounds(m, path)
	c.validateNodeRules(m, "array", path, nil)
}

// checkNodeSeqBounds 校验 schema 节点 min_items/max_items 的取值与关系，array/map 共用。
func (c *Checker) checkNodeSeqBounds(m map[string]any, path string) {
	min, hasMin := toInt(m["min_items"])
	max, hasMax := toInt(m["max_items"])
	if hasMin && min < 0 {
		c.rulef("schema.range", "%s.min_items: must be >= 0", path)
	}
	if hasMax && max < 0 {
		c.rulef("schema.range", "%s.max_items: must be >= 0", path)
	}
	if hasMin && hasMax && min > max {
		c.rulef("schema.range", "%s: min_items must be <= max_items", path)
	}
}

// validateMapNode 校验映射节点：键固定 string，values 必填；min/max 约束键数，key_patterns 约束键名，validation 校验映射级规则。
func (c *Checker) validateMapNode(m map[string]any, path string) {
	if _, present := m["values"]; !present {
		c.rulef("schema.required", "%s: map node requires values", path)
	}
	c.checkNodeSeqBounds(m, path)
	for i, pattern := range stringList(m["key_patterns"]) {
		if pattern == "" {
			c.rulef("schema.pattern", "%s.key_patterns[%d]: must not be empty", path, i)
			continue
		}
		if _, err := regexp.Compile(pattern); err != nil {
			c.rulef("schema.pattern", "%s.key_patterns[%d]: %v", path, i, err)
			continue
		}
		if !strings.HasPrefix(pattern, "^") || !strings.HasSuffix(pattern, "$") {
			c.rulef("schema.pattern", "%s.key_patterns[%d]: must be anchored with ^...$: %q", path, i, pattern)
		}
	}
	c.validateNodeRules(m, "map", path, nil)
}

func (c *Checker) validateScalarNode(m map[string]any, path string) {
	typ, _ := m["type"].(string)
	if typ == "" {
		c.rulef("schema.non-empty", "%s.type: must not be empty", path)
		return
	}
	if typ == "_types.schemas.object" || typ == "_types.schemas.array" || typ == "_types.schemas.map" {
		c.rulef("schema.type", "%s.type: %s must use its kind structure", path, typ)
		return
	}
	if class, _, ok := contractspec.SplitTypeRef(typ); !ok || (class != contractspec.TypeClassBasics && class != contractspec.TypeClassCustom) {
		c.rulef("schema.type", "%s.type: must be a _types.basics.<name> or _types.customs.<name> reference, got %q", path, typ)
		return
	}
	if c.valueType(typ) == "" {
		c.rulef("schema.type", "%s.type: unknown value type %q", path, typ)
	}
	c.validateNodeRules(m, "scalar", path, nil)
}

func (c *Checker) validateRefNode(m map[string]any, path string) {
	ref, _ := m["type"].(string)
	if ref == "" {
		c.rulef("schema.non-empty", "%s.type: must not be empty", path)
		return
	}
	switch {
	case strings.HasPrefix(ref, "data.enums."):
		if !c.enumDeclared(ref) {
			c.rulef("service-ref", "%s.type: unknown enum %s", path, ref)
		}
	case strings.HasPrefix(ref, "data.entities."):
		if c.entities[ref] == nil {
			c.rulef("service-ref", "%s.type: unknown entity %s", path, ref)
		}
	case strings.HasPrefix(ref, "data.tables."):
		c.rulef("service-ref", "%s.type: %s is not a schema type; use data.entities.*", path, ref)
	default:
		if c.methodTypeDefs[ref] == nil {
			c.rulef("service-ref", "%s.type: unknown schema %s", path, ref)
		}
	}
	c.validateNodeRules(m, "ref", path, nil)
}

// validateSchemaKeyValues 按 Field 规范校验键值类型；types 与 type: schema
// 都由 validateValue 统一递归，结构分支不再重复。
func (c *Checker) validateSchemaKeyValues(m map[string]any, path string, keys []contractspec.Field) {
	for _, key := range keys {
		if key.Type == "" && len(key.Types) == 0 {
			continue
		}
		v, present := m[key.Name]
		if !present {
			continue
		}
		c.validateValue(v, key, path+"."+key.Name)
		if key.Name == "description" {
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				c.rulef("schema.non-empty", "%s.description: must not be empty", path)
			}
		}
	}
}

// allowsSchemaKind 报告 kind 是否在允许列表内；空列表表示不限，
// _types.schemas.* 表示任意已声明的节点种类。
func allowsSchemaKind(allowed []string, kind string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, k := range allowed {
		if k == kind || k == contractspec.SchemaAlias {
			return true
		}
		if class, name, ok := contractspec.SplitTypeRef(k); ok && class == contractspec.TypeClassSchemas && name == kind {
			return true
		}
	}
	return false
}

// schemaKindAllowed 报告名称是否是 SchemaNodeKind 支持的节点种类；
// _types.schemas.* 代表 schemas 下声明的全部种类。
func schemaKindAllowed(kind string, kinds map[string]contractspec.SchemaKind) bool {
	if kind == contractspec.SchemaAlias {
		return true
	}
	if class, name, ok := contractspec.SplitTypeRef(kind); ok && class == contractspec.TypeClassSchemas {
		if !knownSchemaKind(name) || name == "*" {
			return false
		}
		if len(kinds) == 0 {
			return true
		}
		_, declared := kinds[name]
		return declared
	}
	return false
}

// checkSchemaCycles 检测本地 schema 的循环引用；跨文件共享 methodTypeDefs。
func (c *Checker) checkSchemaCycles() {
	edges := map[string][]string{}
	for name, node := range c.methodTypeDefs {
		edges[name] = schemaLocalRefs(node)
	}
	const (
		unvisited = iota
		visiting
		visited
	)
	state := map[string]int{}
	var stack []string
	var visit func(string)
	visit = func(name string) {
		switch state[name] {
		case visiting:
			c.rulef("schema.cycle", "schemas: cycle %s -> %s", strings.Join(stack, " -> "), name)
			return
		case visited:
			return
		}
		state[name] = visiting
		stack = append(stack, name)
		for _, ref := range edges[name] {
			if _, ok := c.methodTypeDefs[ref]; ok {
				visit(ref)
			}
		}
		stack = stack[:len(stack)-1]
		state[name] = visited
	}
	names := make([]string, 0, len(c.methodTypeDefs))
	for name := range c.methodTypeDefs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		visit(name)
	}
}

// schemaLocalRefs 递归收集 node 内指向本地 schema 的 ref。
func schemaLocalRefs(v any) []string {
	var out []string
	switch x := v.(type) {
	case map[string]any:
		if ref, _ := x["type"].(string); strings.HasPrefix(ref, "cap.services.") {
			out = append(out, ref)
		}
		for k, child := range x {
			if k == "type" {
				continue
			}
			out = append(out, schemaLocalRefs(child)...)
		}
	case []any:
		for _, child := range x {
			out = append(out, schemaLocalRefs(child)...)
		}
	}
	return out
}

// valueType 返回标量类型对应的类型族；自定义类型解析到 family，
// family 不存在时返回空，避免 schema 层把断链的 custom type 当成有效类型。
func (c *Checker) valueType(typ string) string {
	name := typ
	if family, _, ok := contractspec.SplitBasicsRef(typ); ok {
		name = family
	} else if class, custom, ok := contractspec.SplitTypeRef(typ); ok && class == contractspec.TypeClassCustom {
		name = custom
	}
	if _, ok := c.valueTypes.TypeFamilies[name]; ok {
		return name
	}
	if customType, ok := c.valueTypes.CustomTypes[name]; ok {
		if family, _, ok := customType.Basics(); ok {
			if _, ok := c.valueTypes.TypeFamilies[family]; ok {
				return family
			}
		}
	}
	return ""
}
