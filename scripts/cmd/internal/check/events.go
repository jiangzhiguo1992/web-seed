// events.go 校验 cap.events 的 topics（publish/subscribe）与 crons/dispatches。
package check

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

func (c *Checker) checkEventsDoc(schema *Schema, serviceMeta map[string]serviceMeta, serviceIDs map[string]bool) map[string]bool {
	files := glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob))

	// pass 1：全局 ID 与 topic name 索引，topic/subscribe/cron/dispatch 共享 cap.events.* 空间。
	kinds := map[string]string{}
	topicOwner := map[string]string{}
	index := func(rel, id, kind string) {
		if id == "" {
			return
		}
		if prev, ok := kinds[id]; ok {
			c.rulef("event-file-shape", "%s: duplicate cap.events id %s (already declared as %s)", rel, id, prev)
			return
		}
		kinds[id] = kind
	}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		subject := strings.TrimSuffix(filepath.Base(file), ".yaml")
		contractid.NormalizeEventDoc(doc)
		// 本地 id 在 topic/subscribe/cron/dispatch 间共享同一命名空间。
		locals := map[string]string{}
		indexLocal := func(local, kind string) {
			if local == "" {
				return
			}
			if prev, ok := locals[local]; ok {
				c.rulef("event-file-shape", "%s: duplicate cap.events local id %s (already declared as %s)", rel, local, prev)
				return
			}
			locals[local] = kind
		}
		for _, raw := range asList(doc["topics"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			index(rel, id, "topic")
			if name, _ := item["name"].(string); name != "" {
				indexLocal(name, "topic")
				fullName := subject + "." + name
				if prev, ok := topicOwner[fullName]; ok {
					c.rulef("event-structure", "%s: duplicate topic name %s (already declared in %s)", rel, fullName, prev)
				} else {
					topicOwner[fullName] = rel
				}
			}
			for _, rawSub := range asList(item["subscribe"]) {
				sub, _ := asMap(rawSub)
				sid, _ := sub["id"].(string)
				index(rel, sid, "subscribe")
				if name, _ := sub["name"].(string); name != "" {
					indexLocal(name, "subscribe")
				}
			}
		}
		for _, raw := range asList(doc["crons"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			index(rel, id, "cron")
			if name, _ := item["name"].(string); name != "" {
				indexLocal(name, "cron")
			}
		}
		for _, raw := range asList(doc["dispatches"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			index(rel, id, "dispatch")
			if name, _ := item["name"].(string); name != "" {
				indexLocal(name, "dispatch")
			}
		}
	}

	asyncServices := map[string]bool{}
	bound := map[string]bool{}
	bind := func(rel, slot, name, itemID, svc, module string) {
		if svc == "" {
			return
		}
		c.addServiceUsedBy(svc, itemID)
		meta, ok := serviceMeta[svc]
		if !ok {
			c.rulef("async-service", "%s.%s: unknown service %s", rel, name, svc)
			return
		}
		if meta.module != module {
			c.rulef("async-service", "%s.%s: service %s belongs to module %s, not %s", rel, name, svc, meta.module, module)
			return
		}
		key := slot + "\x00" + svc
		if bound[key] {
			c.rulef("async-structure", "%s.%s: duplicate %s binding for service %s", rel, name, slot, svc)
		}
		bound[key] = true
		asyncServices[svc] = true
	}

	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, file), err)
			continue
		}
		rel := relPath(c.root, file)
		c.nodeKinds = schema.NodeKinds
		c.propertyKeys = schema.PropertyKeys
		c.valueTypes = schema.ValueTypes
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		contractid.NormalizeEventDoc(doc)
		c.checkTargetFileName(schema, filepath.Base(rel), rel)
		c.checkStability(doc, rel)
		fileID, _ := doc["id"].(string)
		if want := schema.Targets.FileID(filepath.Base(rel)); fileID != want {
			c.rulef("event-file-shape", "%s: id %q must be %q", rel, fileID, want)
		}
		module, _ := doc["owner_module"].(string)
		topics := asList(doc["topics"])
		crons := asList(doc["crons"])
		dispatches := asList(doc["dispatches"])
		if len(topics) == 0 && len(crons) == 0 && len(dispatches) == 0 {
			c.rulef("event-file-shape", "%s: topics/crons/dispatches must not be empty", rel)
		}

		subNames := map[string]bool{}
		for _, raw := range topics {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			name, _ := item["name"].(string)
			if id != "" && name != "" && id != contractid.EventTopicID(fileID, name) {
				c.rulef("event-structure", "%s: topic id %s must be %s", rel, id, contractid.EventTopicID(fileID, name))
			}
			publish, _ := asMap(item["publish"])
			emitters := []any(nil)
			if publish != nil {
				emitters = asList(publish["emitted_by"])
				c.checkEventPayloadTypes(rel, id, publish["payload"])
			}
			for _, rawSvc := range emitters {
				svc, _ := rawSvc.(string)
				if !serviceIDs[svc] {
					c.rulef("event-structure", "%s: topic %s unknown emitter %s", rel, id, svc)
				}
			}
			subs := asList(item["subscribe"])
			for _, rawSub := range subs {
				sub, _ := asMap(rawSub)
				subID, _ := sub["id"].(string)
				subName, _ := sub["name"].(string)
				if subName == "" {
					continue
				}
				if subNames[subName] {
					c.rulef("async-structure", "%s: duplicate subscribe name %s", rel, subName)
				}
				subNames[subName] = true
				if subID != "" && fileID != "" && subID != contractid.EventSubscribeID(fileID, name, subName) {
					c.rulef("async-structure", "%s.%s: subscribe id %q must be %s", rel, subName, subID, contractid.EventSubscribeID(fileID, name, subName))
				}
				svc, _ := sub["service"].(string)
				if publish != nil {
					c.checkPayloadConsumer(rel, subName, topicPayloadFields(publish["payload"]), svc, serviceMeta, false)
				}
				itemID := subID
				if itemID == "" {
					itemID = contractid.EventSubscribeID(fileID, name, subName)
				}
				bind(rel, "subscribe", subName, itemID, svc, module)
			}
		}

		cronNames := map[string]bool{}
		for _, raw := range crons {
			item, _ := asMap(raw)
			name, _ := item["name"].(string)
			if name == "" {
				continue
			}
			if cronNames[name] {
				c.rulef("async-structure", "%s: duplicate cron name %s", rel, name)
			}
			cronNames[name] = true
			id, _ := item["id"].(string)
			if id != "" && fileID != "" && id != contractid.EventCronID(fileID, name) {
				c.rulef("async-structure", "%s.%s: cron id %q must be %s", rel, name, id, contractid.EventCronID(fileID, name))
			}
			if schedule, _ := item["schedule"].(string); !validCron(schedule) {
				c.rulef("event-cron-schedule", "%s.%s: invalid cron schedule %q", rel, name, schedule)
			}
			svc, _ := item["service"].(string)
			itemID := id
			if itemID == "" {
				itemID = contractid.EventCronID(fileID, name)
			}
			bind(rel, "cron", name, itemID, svc, module)
		}

		dispatchNames := map[string]bool{}
		for _, raw := range dispatches {
			item, _ := asMap(raw)
			name, _ := item["name"].(string)
			if name == "" {
				continue
			}
			if dispatchNames[name] {
				c.rulef("async-structure", "%s: duplicate dispatch name %s", rel, name)
			}
			dispatchNames[name] = true
			id, _ := item["id"].(string)
			if id != "" && fileID != "" && id != contractid.EventDispatchID(fileID, name) {
				c.rulef("async-structure", "%s.%s: dispatch id %q must be %s", rel, name, id, contractid.EventDispatchID(fileID, name))
			}
			emitters := stringList(item["emitted_by"])
			for _, emitter := range emitters {
				if !serviceIDs[emitter] {
					c.rulef("event-structure", "%s.%s: unknown dispatch emitter %s", rel, name, emitter)
				}
			}
			svc, _ := item["service"].(string)
			c.checkPayloadConsumer(rel, name, eventPayloadFields(item["payload"]), svc, serviceMeta, true)
			itemID := id
			if itemID == "" {
				itemID = contractid.EventDispatchID(fileID, name)
			}
			bind(rel, "dispatch", name, itemID, svc, module)
		}
	}
	return asyncServices
}

// validCron 校验 5 字段 cron：分 时 日 月 周。支持 *、*/n、a-b、a-b/n、a,b,c 与数字。
func validCron(expr string) bool {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return false
	}
	ranges := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	for i, field := range fields {
		if !validCronField(field, ranges[i][0], ranges[i][1]) {
			return false
		}
	}
	return true
}

func validCronField(field string, min, max int) bool {
	if field == "" {
		return false
	}
	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return false
		}
		if part == "*" {
			continue
		}
		if strings.HasPrefix(part, "*/") {
			n, err := strconv.Atoi(strings.TrimPrefix(part, "*/"))
			if err != nil || n <= 0 || n > max-min+1 {
				return false
			}
			continue
		}
		base, step := part, ""
		if idx := strings.Index(part, "/"); idx >= 0 {
			base, step = part[:idx], part[idx+1:]
		}
		if step != "" {
			n, err := strconv.Atoi(step)
			if err != nil || n <= 0 {
				return false
			}
		}
		if strings.Contains(base, "-") {
			se := strings.SplitN(base, "-", 2)
			a, err1 := strconv.Atoi(se[0])
			b, err2 := strconv.Atoi(se[1])
			if err1 != nil || err2 != nil || a < min || b > max || a > b {
				return false
			}
			continue
		}
		n, err := strconv.Atoi(base)
		if err != nil || n < min || n > max {
			return false
		}
	}
	return true
}

// topicPayloadFields 把 cap.events topic 的 payload 字段列表解析为字段表。
// topic payload 与 feature.topics.payload 同形，没有 nullable；required 必须显式声明。
func topicPayloadFields(raw any) map[string]eventField {
	out := map[string]eventField{}
	for _, rawField := range asList(raw) {
		field, _ := asMap(rawField)
		name := stringValue(field["id"])
		if name == "" {
			continue
		}
		required, _ := field["required"].(bool)
		out[name] = eventField{typ: payloadPropertyType(map[string]any{"type": field["type"]}), required: required}
	}
	return out
}

// checkEventPayloadTypes 校验 topic payload 字段的类型引用真实存在。
func (c *Checker) checkEventPayloadTypes(rel, topic string, raw any) {
	for _, rawField := range asList(raw) {
		field, _ := asMap(rawField)
		typ := stringValue(field["type"])
		if typ == "" {
			continue
		}
		where := fmt.Sprintf("%s: topic %s payload field %s", rel, topic, stringValue(field["id"]))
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
func (c *Checker) checkPayloadConsumer(rel, name string, fields map[string]eventField, svc string, services map[string]serviceMeta, exact bool) {
	meta, ok := services[svc]
	if !ok || meta.params == nil {
		return
	}
	if !exact && len(fields) == 0 {
		return
	}
	for field, f := range fields {
		if !meta.params[field] {
			if exact {
				c.rulef("event-structure", "%s.%s: payload field %s has no consumer param", rel, name, field)
			}
			continue
		}
		if f.required != meta.requiredParams[field] {
			c.rulef("event-structure", "%s.%s: payload field %s required=%t but consumer param required=%t", rel, name, field, f.required, meta.requiredParams[field])
		}
		if exact && f.nullable != meta.paramNullable[field] {
			c.rulef("event-structure", "%s.%s: payload field %s nullable=%t but consumer param nullable=%t", rel, name, field, f.nullable, meta.paramNullable[field])
		}
		want := normalizeContractType(meta.paramDecls[field])
		if f.typ != "" && want != "" && f.typ != want {
			c.rulef("event-structure", "%s.%s: payload field %s type %s does not match consumer param type %s", rel, name, field, f.typ, want)
		}
	}
	for param := range meta.params {
		if param == "ctx" {
			continue
		}
		if _, ok := fields[param]; !ok {
			c.rulef("event-structure", "%s.%s: consumer param %s has no payload field", rel, name, param)
		}
	}
}
