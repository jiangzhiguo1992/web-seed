// async.go 是 queues/crons 两个异步契约的共享校验工具。
package check

import (
	"fmt"
	"path/filepath"
	"strings"
)

// loadAsyncDoc 读取并校验两个异步单文件契约之一。
func (c *Checker) loadAsyncDoc(schema *Schema) (map[string]any, string, bool) {
	rel := filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return nil, rel, false
	}
	c.nodeKinds = schema.NodeKinds
	c.propertyKeys = schema.PropertyKeys
	c.valueTypes = schema.ValueTypes
	c.invalidateTypeExprCache()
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
	if meta := serviceMeta[svc]; meta.kind != "" && meta.kind != "public" {
		c.rulef("service-kind", "%s.%s: %s target service %s must be kind=public, got %s", rel, name, slot, svc, meta.kind)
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
	case "queue-service":
		c.rulef("queue-service", format, args...)
	case "cron-service":
		c.rulef("cron-service", format, args...)
	case "cron-structure":
		c.rulef("cron-structure", format, args...)
	case "service-async":
		c.rulef("service-async", format, args...)
	case "flow-step-io":
		c.rulef("flow-step-io", format, args...)
	case "page-action-steps":
		c.rulef("page-action-steps", format, args...)
	}
}

// messagePayloadFields 把 queues/crons 的 payload 字段列表解析为字段表。
// payload 与 view.topics 中 topic 的 payload 同形，没有 nullable；required 必须显式声明。
func messagePayloadFields(raw any) map[string]payloadField {
	out := map[string]payloadField{}
	for _, rawField := range asList(raw) {
		field, _ := asMap(rawField)
		name := stringValue(field["id"])
		if name == "" {
			continue
		}
		required, _ := field["required"].(bool)
		out[name] = payloadField{typ: stringValue(field["type"]), required: required}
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
		case strings.HasPrefix(typ, "biz.services.") && strings.Contains(typ, ".schemas."):
			if c.methodTypeDefs[typ] == nil {
				c.rulef("service-ref", "%s: unknown schema %s", where, typ)
			}
		default:
			if _, err := c.parseTypeExpr(typ); err != nil {
				c.rulef("service-ref", "%s: unknown value type %s", where, typ)
			}
		}
	}
}

// checkPayloadConsumer 校验 payload 与消费者 service 参数；
// exact=true（command）要求字段完全一致，false（event）允许 payload 多出字段。
func (c *Checker) checkPayloadConsumer(rel, name string, fields map[string]payloadField, svc string, services map[string]serviceMeta, exact bool) {
	meta, ok := services[svc]
	if !ok || meta.params == nil {
		return
	}
	for field, f := range fields {
		if !meta.params[field] {
			if exact {
				c.rulef("queue-structure", "%s.%s: payload field %s has no consumer param", rel, name, field)
			}
			continue
		}
		if f.required != meta.requiredParams[field] {
			c.rulef("queue-structure", "%s.%s: payload field %s required=%t but consumer param required=%t", rel, name, field, f.required, meta.requiredParams[field])
		}
		got := c.canonicalTypeRef(f.typ)
		want := c.canonicalTypeRef(meta.paramDecls[field])
		if got != "" && want != "" && got != want {
			c.rulef("queue-structure", "%s.%s: payload field %s type %s does not match consumer param type %s", rel, name, field, f.typ, meta.paramDecls[field])
		}
	}
	for param := range meta.params {
		if param == "ctx" {
			continue
		}
		if _, ok := fields[param]; !ok {
			c.rulef("queue-structure", "%s.%s: consumer param %s has no payload field", rel, name, param)
		}
	}
}
