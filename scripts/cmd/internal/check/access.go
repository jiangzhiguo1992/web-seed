// access.go 校验 platform.access：协议入口限流、审计事件/步骤/落表绑定与记录字段约束。
package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

const (
	accessRel                  = "contracts/platform/access.yaml"
	accessAuditIDPattern       = `^[a-z][a-z0-9_]*$`
	accessProtocolIDPattern    = `^cap\.protocols\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`
	accessQueueIDPattern       = `^cap\.queues\.[a-z][a-z0-9_]*$`
	accessCronIDPattern        = `^cap\.crons\.[a-z][a-z0-9_]*$`
	accessTopicIDPattern       = `^feature\.topics\.broadcasts\.[a-z][a-z0-9_]*$`
	accessMiddlewareRel        = "contracts/platform/protocol/http/middleware.yaml"
	accessLimitsReferenceToken = "platform.access.limits"
)

var accessLimitKinds = map[string]bool{
	"global":  true,
	"ip":      true,
	"account": true,
	"token":   true,
	"session": true,
	"device":  true,
}

var accessRequiredRecordFields = []string{
	"event_id", "actor_id", "action", "target_type", "target_id", "result", "request_id", "occurred_at",
}

var accessForbiddenRecordFields = []string{
	"password", "token", "authorization", "secret", "email", "phone",
}

// accessStep 是参与审计的触发步骤：service step 或 page action step。
type accessStep struct {
	kind      string
	queue     string
	cron      string
	broadcast string
}

type accessAudit struct {
	id    string
	event string
	step  string
	table string
}

// checkAccess 校验 platform.access 的审计绑定、协议入口限流与存储约束。
func (c *Checker) checkAccess() {
	if schema, err := c.loadSchemaByType("platform.access"); err == nil {
		c.checkRules(schema)
	}
	path := filepath.Join(c.root, accessRel)
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("schema.load", "%s: %v", accessRel, err)
		return
	}
	rel := accessRel
	if s, _ := doc["id"].(string); s != "platform.access" {
		c.rulef("schema.required", "%s: id must be platform.access", rel)
	}
	if s, _ := doc["summary"].(string); s == "" {
		c.rulef("schema.required", "%s: summary must not be empty", rel)
	}
	for _, key := range []string{"schema_version", "stability", "do_not", "audits", "limits", "storage"} {
		if _, ok := doc[key]; !ok {
			c.rulef("schema.required", "%s: missing required field %s", rel, key)
		}
	}

	steps := c.loadAccessSteps()
	queueIDs := c.loadAccessEventIDs("contracts/capabilities/queues.yaml", "queues", contractid.QueueID)
	cronIDs := c.loadAccessEventIDs("contracts/capabilities/crons.yaml", "crons", contractid.CronID)
	topicIDs := c.loadAccessTopicIDs()
	protocolIDs := c.loadAccessProtocolIDs()

	storage, _ := asMap(doc["storage"])
	tables := c.checkAccessStorageTables(rel, storage)
	audits := c.checkAccessAudits(rel, doc, steps, queueIDs, cronIDs, topicIDs, tables)
	c.checkAccessAuditStorage(rel, storage, audits, tables)
	c.checkAccessRecords(rel, storage)
	c.checkAccessLimits(rel, doc, protocolIDs)
}

// loadAccessSteps 收集 service step 与 page action step 的 kind 和载体字段。
func (c *Checker) loadAccessSteps() map[string]accessStep {
	out := map[string]accessStep{}
	for _, file := range glob(c.root, "contracts/capabilities/services/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID := stringValue(doc["id"])
		for _, rawService := range asList(doc["services"]) {
			service, _ := asMap(rawService)
			serviceName := stringValue(service["id"])
			serviceID := contractid.ServiceID(fileID, serviceName)
			for _, rawStep := range asList(service["steps"]) {
				step, _ := asMap(rawStep)
				stepName := stringValue(step["id"])
				if stepName == "" {
					continue
				}
				id := contractid.PathID(serviceID, "steps", stepName)
				out[id] = accessStep{
					kind:  stringValue(step["kind"]),
					queue: stringValue(step["queue"]),
					cron:  stringValue(step["cron"]),
				}
			}
		}
	}
	for _, file := range glob(c.root, "contracts/features/pages/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		pageID := stringValue(doc["id"])
		actions, _ := asMap(doc["actions"])
		for actionName, rawAction := range actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				stepName := stringValue(step["id"])
				if stepName == "" {
					continue
				}
				id := pageID + ".actions." + actionName + ".steps." + stepName
				out[id] = accessStep{
					kind:      stringValue(step["kind"]),
					broadcast: stringValue(step["broadcast"]),
				}
			}
		}
	}
	return out
}

// loadAccessEventIDs 读取 queue 或 cron 列表的本地 id，转为全限定 ID 集合。
func (c *Checker) loadAccessEventIDs(rel, listKey string, fullID func(string) string) map[string]bool {
	out := map[string]bool{}
	doc, err := loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		return out
	}
	for _, raw := range asList(doc[listKey]) {
		item, _ := asMap(raw)
		if name := stringValue(item["id"]); name != "" {
			out[fullID(name)] = true
		}
	}
	return out
}

// loadAccessTopicIDs 返回 feature.topics.broadcasts 的全限定 ID 集合。
func (c *Checker) loadAccessTopicIDs() map[string]bool {
	out := map[string]bool{}
	for id := range c.loadTopics() {
		out["feature.topics.broadcasts."+id] = true
	}
	return out
}

// loadAccessProtocolIDs 返回已声明协议契约的文件头 ID（如 cap.protocols.http.account）。
func (c *Checker) loadAccessProtocolIDs() map[string]bool {
	out := map[string]bool{}
	for _, file := range glob(c.root, "contracts/capabilities/protocols/*/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		if id := stringValue(doc["id"]); strings.HasPrefix(id, "cap.protocols.") {
			out[id] = true
		}
	}
	return out
}

// checkAccessAudits 校验 audits[] 的字段、事件引用、触发步骤 kind/载体字段与落表引用。
func (c *Checker) checkAccessAudits(rel string, doc map[string]any, steps map[string]accessStep, queueIDs, cronIDs, topicIDs map[string]bool, tables map[string]int) []accessAudit {
	audits := []accessAudit{}
	seenIDs := map[string]int{}
	for i, raw := range asList(doc["audits"]) {
		item, _ := asMap(raw)
		for key := range item {
			switch key {
			case "id", "event", "step", "table":
			default:
				c.rulef("schema.unknown-field", "%s: audits[%d] has unknown field %s", rel, i, key)
			}
		}
		audit := accessAudit{
			id:    accessStringField(c, rel, i, "id", item["id"]),
			event: accessStringField(c, rel, i, "event", item["event"]),
			step:  accessStringField(c, rel, i, "step", item["step"]),
			table: accessStringField(c, rel, i, "table", item["table"]),
		}
		if audit.id != "" && !match(accessAuditIDPattern, audit.id) {
			c.rulef("access-audit", "%s: audits[%d].id %q must match %s", rel, i, audit.id, accessAuditIDPattern)
		}
		if prev, ok := seenIDs[audit.id]; ok && audit.id != "" {
			c.rulef("access-audit", "%s: duplicate audit id %q (audits[%d] and audits[%d])", rel, audit.id, prev, i)
		} else if audit.id != "" {
			seenIDs[audit.id] = i
		}
		if audit.table != "" {
			if _, ok := tables[audit.table]; !ok {
				c.rulef("access-audit-storage", "%s: audits[%d].table %q is not declared in storage.tables", rel, i, audit.table)
			}
		}
		c.checkAccessAuditEventStep(rel, i, audit, steps, queueIDs, cronIDs, topicIDs)
		audits = append(audits, audit)
	}
	return audits
}

// accessStringField 读取字符串字段；类型不符时按给定规则报错。
func accessStringField(c *Checker, rel string, index int, field string, raw any) string {
	if raw == nil {
		return ""
	}
	s, ok := raw.(string)
	if !ok {
		c.rulef("access-audit", "%s: audits[%d].%s must be a string", rel, index, field)
		return ""
	}
	return s
}

// checkAccessAuditEventStep 校验 event 类型与 step.kind/载体字段一致。
func (c *Checker) checkAccessAuditEventStep(rel string, index int, audit accessAudit, steps map[string]accessStep, queueIDs, cronIDs, topicIDs map[string]bool) {
	if audit.event == "" {
		return
	}
	step, stepOK := steps[audit.step]
	if audit.step != "" && !stepOK {
		c.rulef("access-audit", "%s: audits[%d].step %q is not a declared service step or page action step", rel, index, audit.step)
	}
	switch {
	case match(accessQueueIDPattern, audit.event):
		if !queueIDs[audit.event] {
			c.rulef("access-audit", "%s: audits[%d].event %q is not a declared cap.queues queue", rel, index, audit.event)
			return
		}
		if !stepOK {
			return
		}
		if step.kind != "queue" {
			c.rulef("access-audit", "%s: audits[%d].step %q has kind %q, want kind=queue for queue event %s", rel, index, audit.step, step.kind, audit.event)
			return
		}
		if step.queue != audit.event {
			c.rulef("access-audit", "%s: audits[%d].step %q carries queue %q, want %s", rel, index, audit.step, step.queue, audit.event)
		}
	case match(accessCronIDPattern, audit.event):
		if !cronIDs[audit.event] {
			c.rulef("access-audit", "%s: audits[%d].event %q is not a declared cap.crons cron", rel, index, audit.event)
			return
		}
		if !stepOK {
			return
		}
		if step.kind != "cron_start" && step.kind != "cron_stop" {
			c.rulef("access-audit", "%s: audits[%d].step %q has kind %q, want kind=cron_start or cron_stop for cron event %s", rel, index, audit.step, step.kind, audit.event)
			return
		}
		if step.cron != audit.event {
			c.rulef("access-audit", "%s: audits[%d].step %q carries cron %q, want %s", rel, index, audit.step, step.cron, audit.event)
		}
	case match(accessTopicIDPattern, audit.event):
		if !topicIDs[audit.event] {
			c.rulef("access-audit", "%s: audits[%d].event %q is not a declared feature.topics.broadcasts topic", rel, index, audit.event)
			return
		}
		if !stepOK {
			return
		}
		if step.kind != "broadcasts" {
			c.rulef("access-audit", "%s: audits[%d].step %q has kind %q, want kind=broadcasts for topic event %s", rel, index, audit.step, step.kind, audit.event)
			return
		}
		if step.broadcast != audit.event {
			c.rulef("access-audit", "%s: audits[%d].step %q carries broadcast %q, want %s", rel, index, audit.step, step.broadcast, audit.event)
			return
		}
		topicID := strings.TrimPrefix(audit.event, "feature.topics.broadcasts.")
		topic := c.loadTopics()[topicID]
		if topic == nil || !containsString(topic.Publishers, audit.step) {
			c.rulef("access-audit", "%s: audits[%d].step %q is not a publisher of topic %s", rel, index, audit.step, audit.event)
		}
	default:
		c.rulef("access-audit", "%s: audits[%d].event %q must reference a queue (cap.queues.*), topic (feature.topics.broadcasts.*) or cron (cap.crons.*)", rel, index, audit.event)
	}
}

// checkAccessStorageTables 解析 storage.tables，返回 table → 列表下标；校验重复表名与字段。
func (c *Checker) checkAccessStorageTables(rel string, storage map[string]any) map[string]int {
	out := map[string]int{}
	for key := range storage {
		switch key {
		case "records", "tables":
		default:
			c.rulef("schema.unknown-field", "%s: storage has unknown field %s", rel, key)
		}
	}
	for i, raw := range asList(storage["tables"]) {
		item, _ := asMap(raw)
		for key := range item {
			switch key {
			case "table", "used_by":
			default:
				c.rulef("schema.unknown-field", "%s: storage.tables[%d] has unknown field %s", rel, i, key)
			}
		}
		name, _ := item["table"].(string)
		if name == "" {
			continue
		}
		if _, ok := out[name]; ok {
			c.rulef("access-audit-storage", "%s: duplicate storage table %q", rel, name)
			continue
		}
		out[name] = i
	}
	return out
}

// checkAccessAuditStorage 校验 audits[].table 与 storage.tables[].used_by 双向精确一致。
func (c *Checker) checkAccessAuditStorage(rel string, storage map[string]any, audits []accessAudit, tables map[string]int) {
	rawTables := asList(storage["tables"])
	usedBy := map[string]map[string]bool{}
	for table, idx := range tables {
		item, _ := asMap(rawTables[idx])
		entries := stringList(item["used_by"])
		usedBy[table] = map[string]bool{}
		for _, id := range entries {
			if usedBy[table][id] {
				c.rulef("access-audit-storage", "%s: storage.tables[%d].used_by has duplicate audit %q", rel, idx, id)
				continue
			}
			usedBy[table][id] = true
			found := false
			for _, audit := range audits {
				if audit.id != id || audit.id == "" {
					continue
				}
				found = true
				if audit.table != table {
					c.rulef("access-audit-storage", "%s: storage.tables[%d].used_by %q belongs to table %q", rel, idx, id, audit.table)
				}
				break
			}
			if !found {
				c.rulef("access-audit-storage", "%s: storage.tables[%d].used_by %q is not an audit id", rel, idx, id)
			}
		}
	}
	for i, audit := range audits {
		if audit.id == "" || audit.table == "" {
			continue
		}
		idx, ok := tables[audit.table]
		if !ok {
			continue
		}
		if usedBy[audit.table][audit.id] {
			continue
		}
		c.rulef("access-audit-storage", "%s: storage.tables[%d].used_by is missing audit %q (audits[%d].table=%s)", rel, idx, audit.id, i, audit.table)
	}
}

// checkAccessRecords 校验 storage.records 的 required/optional/forbidden 约束。
func (c *Checker) checkAccessRecords(rel string, storage map[string]any) {
	records, _ := asMap(storage["records"])
	for key := range records {
		switch key {
		case "required", "optional", "forbidden":
		default:
			c.rulef("schema.unknown-field", "%s: storage.records has unknown field %s", rel, key)
		}
	}
	required := map[string]bool{}
	for _, raw := range asList(records["required"]) {
		if name, _ := raw.(string); name != "" {
			required[name] = true
		}
	}
	optional := map[string]bool{}
	for _, raw := range asList(records["optional"]) {
		if name, _ := raw.(string); name != "" {
			optional[name] = true
		}
	}
	forbidden := map[string]bool{}
	for _, raw := range asList(records["forbidden"]) {
		if name, _ := raw.(string); name != "" {
			forbidden[name] = true
		}
	}
	for name := range optional {
		if required[name] {
			c.rulef("audit-policy", "%s: storage.records.optional field %s must not duplicate required", rel, name)
		}
		if forbidden[name] {
			c.rulef("audit-policy", "%s: storage.records.optional field %s must not be forbidden", rel, name)
		}
	}
	for name := range forbidden {
		if required[name] {
			c.rulef("audit-policy", "%s: storage.records.required field %s must not be forbidden", rel, name)
		}
	}
	for _, name := range accessRequiredRecordFields {
		if !required[name] {
			c.rulef("audit-policy", "%s: storage.records.required is missing %s", rel, name)
		}
	}
	for _, name := range accessForbiddenRecordFields {
		if !forbidden[name] {
			c.rulef("audit-policy", "%s: storage.records.forbidden must include %s", rel, name)
		}
	}
}

// checkAccessLimits 校验 limits[]：具体协议契约引用、限流级别、正整数计数与 (protocol, kind) 唯一性。
func (c *Checker) checkAccessLimits(rel string, doc map[string]any, protocolIDs map[string]bool) {
	seen := map[string]bool{}
	for i, raw := range asList(doc["limits"]) {
		item, _ := asMap(raw)
		for key := range item {
			switch key {
			case "protocol", "kind", "count":
			default:
				c.rulef("schema.unknown-field", "%s: limits[%d] has unknown field %s", rel, i, key)
			}
		}
		protocol, _ := item["protocol"].(string)
		kind, _ := item["kind"].(string)
		count, countOK := toInt(item["count"])
		if protocol == "" || !match(accessProtocolIDPattern, protocol) {
			c.rulef("access-limit", "%s: limits[%d].protocol %q must reference a concrete protocol contract id (cap.protocols.<proto>.<file>), not a protocol type", rel, i, protocol)
		} else if !protocolIDs[protocol] {
			c.rulef("access-limit", "%s: limits[%d].protocol %q is not a declared protocol contract", rel, i, protocol)
		}
		if !accessLimitKinds[kind] {
			c.rulef("access-limit", "%s: limits[%d].kind %q must be one of global/ip/account/token/session/device", rel, i, kind)
		}
		if !countOK || count <= 0 {
			c.rulef("access-limit", "%s: limits[%d].count must be a positive integer, got %v", rel, i, item["count"])
		}
		key := protocol + "\x00" + kind
		if protocol != "" && kind != "" {
			if seen[key] {
				c.rulef("access-limit", "%s: duplicate limit for protocol %s kind %s", rel, protocol, kind)
			}
			seen[key] = true
		}
	}
	if len(asList(doc["limits"])) > 0 {
		c.checkAccessRateLimitMiddleware(rel)
	}
}

// checkAccessRateLimitMiddleware 校验 limits 与 middleware 的 rate_limit 项双向引用。
func (c *Checker) checkAccessRateLimitMiddleware(rel string) {
	doc, err := loadYAML(filepath.Join(c.root, accessMiddlewareRel))
	if err != nil {
		c.rulef("access-rate-limit-policy", "%s: limits require %s: %v", rel, accessMiddlewareRel, err)
		return
	}
	found := false
	description := ""
	for _, raw := range asList(doc["chain"]) {
		item, _ := asMap(raw)
		if stringValue(item["name"]) == "rate_limit" {
			found = true
			description, _ = item["description"].(string)
			break
		}
	}
	if !found {
		c.rulef("access-rate-limit-policy", "%s: limits require a rate_limit item in %s.chain", rel, accessMiddlewareRel)
		return
	}
	if !strings.Contains(description, accessLimitsReferenceToken) {
		c.rulef("access-rate-limit-policy", "%s: %s rate_limit.description must reference %s", rel, accessMiddlewareRel, accessLimitsReferenceToken)
	}
}
