// async.go 是 topics/crons/dispatches 三个异步契约的共享校验工具。
package check

import (
	"fmt"
	"path/filepath"
	"strings"
)

// loadAsyncDoc 读取并校验三个异步单文件契约之一。
func (c *Checker) loadAsyncDoc(schema *Schema) (map[string]any, string, bool) {
	rel := filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	doc, err := loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return nil, rel, false
	}
	c.nodeKinds = schema.NodeKinds
	c.propertyKeys = schema.PropertyKeys
	c.valueTypes = schema.ValueTypes
	c.validateDoc(doc, schema.Fields, rel)
	c.checkFieldOrder(rel, schema.Fields, orderRules{})
	c.checkStability(doc, rel)
	return doc, rel, true
}

// bindAsyncService 登记异步 handler 的入边；service 不存在或同一槽位重复绑定时报错。
func (c *Checker) bindAsyncService(rel, slot, name, itemID, svc, serviceRule, structureRule string, serviceMeta map[string]serviceMeta, bound map[string]bool, async map[string]bool) {
	if svc == "" {
		return
	}
	c.addServiceUsedBy(svc, itemID)
	if _, ok := serviceMeta[svc]; !ok {
		c.emitAsyncRule(serviceRule, "%s.%s: unknown service %s", rel, name, svc)
		return
	}
	key := slot + "\x00" + svc
	if bound[key] {
		c.emitAsyncRule(structureRule, "%s.%s: duplicate %s binding for service %s", rel, name, slot, svc)
		return
	}
	bound[key] = true
	async[svc] = true
}

// emitAsyncRule 让异步规则 ID 保持字面量，供 gen_rule_ids 静态扫描。
func (c *Checker) emitAsyncRule(rule, format string, args ...any) {
	switch rule {
	case "topic-service":
		c.rulef("topic-service", format, args...)
	case "cron-service":
		c.rulef("cron-service", format, args...)
	case "dispatch-service":
		c.rulef("dispatch-service", format, args...)
	case "event-topic-structure":
		c.rulef("event-topic-structure", format, args...)
	case "cron-structure":
		c.rulef("cron-structure", format, args...)
	case "dispatch-structure":
		c.rulef("dispatch-structure", format, args...)
	}
}

// topicPayloadFields 把 topic/dispatch 的 payload 字段列表解析为字段表。
// payload 与 feature.topics.payload 同形，没有 nullable；required 必须显式声明。
func topicPayloadFields(raw any) map[string]eventField {
	out := map[string]eventField{}
	for _, rawField := range asList(raw) {
		field, _ := asMap(rawField)
		name := stringValue(field["id"])
		if name == "" {
			continue
		}
		required, _ := field["required"].(bool)
		out[name] = eventField{typ: stringValue(field["type"]), required: required}
	}
	return out
}

// checkPayloadTypes 校验 payload 字段的类型引用真实存在。
func (c *Checker) checkPayloadTypes(rel, item string, raw any) {
	for _, rawField := range asList(raw) {
		field, _ := asMap(rawField)
		typ := stringValue(field["type"])
		if typ == "" {
			continue
		}
		where := fmt.Sprintf("%s: %s payload field %s", rel, item, stringValue(field["id"]))
		switch {
		case typ == "error":
		case strings.HasPrefix(typ, "data.enums."):
			if !c.enumDeclared(typ) {
				c.rulef("service-ref", "%s: unknown enum %s", where, typ)
			}
		case strings.HasPrefix(typ, "data.entities."):
			if c.entities[typ] == nil {
				c.rulef("service-ref", "%s: unknown entity %s", where, typ)
			}
		case strings.HasPrefix(typ, "cap.services.") && strings.Contains(typ, ".schemas."):
			if c.methodTypeDefs[typ] == nil {
				c.rulef("service-ref", "%s: unknown schema %s", where, typ)
			}
		default:
			if _, err := parseTypeExpr(typ, c.valueTypes); err != nil {
				c.rulef("service-ref", "%s: unknown value type %s", where, typ)
			}
		}
	}
}

// checkPayloadConsumer 校验 payload 与消费者 service 参数；
// exact=true（dispatch）要求字段完全一致，false（topic subscribe）允许 payload 多出字段。
func (c *Checker) checkPayloadConsumer(rule, rel, name string, fields map[string]eventField, svc string, services map[string]serviceMeta, exact bool) {
	meta, ok := services[svc]
	if !ok || meta.params == nil {
		return
	}
	emit := func(format string, args ...any) {
		switch rule {
		case "dispatch-structure":
			c.rulef("dispatch-structure", format, args...)
		default:
			c.rulef("event-topic-structure", format, args...)
		}
	}
	if !exact && len(fields) == 0 {
		return
	}
	for field, f := range fields {
		if !meta.params[field] {
			if exact {
				emit("%s.%s: payload field %s has no consumer param", rel, name, field)
			}
			continue
		}
		if f.required != meta.requiredParams[field] {
			emit("%s.%s: payload field %s required=%t but consumer param required=%t", rel, name, field, f.required, meta.requiredParams[field])
		}
		got := c.canonicalTypeRef(f.typ)
		want := c.canonicalTypeRef(meta.paramDecls[field])
		if got != "" && want != "" && got != want {
			emit("%s.%s: payload field %s type %s does not match consumer param type %s", rel, name, field, f.typ, meta.paramDecls[field])
		}
	}
	for param := range meta.params {
		if param == "ctx" {
			continue
		}
		if _, ok := fields[param]; !ok {
			emit("%s.%s: consumer param %s has no payload field", rel, name, param)
		}
	}
}
