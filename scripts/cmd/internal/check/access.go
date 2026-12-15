// access.go 校验 platform.access：分端审计绑定、协议入口限流与记录字段来源。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

const (
	accessRel                  = "contracts/platform/access.yaml"
	accessAuditIDPattern       = `^[a-z][a-z0-9_]*$`
	accessServicePattern       = `^cap\.services\.[a-z][a-z0-9_]*\.services\.[a-z][a-z0-9_]*$`
	accessProtocolIDPattern    = `^cap\.protocols\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`
	accessProtocolOpPattern    = `^cap\.protocols\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.paths\.[A-Za-z0-9_./{}:-]+$`
	accessQueueIDPattern       = `^cap\.queues\.[a-z][a-z0-9_]*$`
	accessCronIDPattern        = `^cap\.crons\.[a-z][a-z0-9_]*$`
	accessTopicIDPattern       = `^feature\.topics\.broadcasts\.[a-z][a-z0-9_]*$`
	accessMiddlewareRel        = "contracts/platform/protocol/http/middleware.yaml"
	accessLimitsReferenceToken = "platform.access.limits"
	accessAuditReportService   = "cap.services.audit.services.report"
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

// accessContextSourceKeys 是 fields 映射中 ctx.<key> 的硬编码白名单。
var accessContextSourceKeys = map[string]bool{
	"actor_id": true, "request_id": true, "result": true, "occurred_at": true,
	"target_id": true, "before": true, "after": true, "ip": true, "device_id": true, "count": true,
}

// accessContextSourceTypes 是 ctx.<key> 的硬编码类型（与 audit_log 列/记录字段对齐）。
var accessContextSourceTypes = map[string]string{
	"actor_id":    "_types.basics.string",
	"request_id":  "_types.basics.string",
	"result":      "_types.basics.string",
	"occurred_at": "_types.basics.timestamp.long",
	"target_id":   "_types.basics.string",
	"before":      "_types.basics.json",
	"after":       "_types.basics.json",
	"ip":          "_types.basics.string",
	"device_id":   "_types.basics.string",
	"count":       "_types.basics.integer.32",
}

type accessColumn struct {
	typ      string
	nullable bool
}

// accessStep 是 service 内参与审计载体校验的步骤。
type accessStep struct {
	id          string
	kind        string
	queue       string
	cron        string
	serviceCall string
	errors      []string
	gotoTarget  string
	whenEnds    bool
}

type accessAudit struct {
	id       string
	backend  bool
	event    string
	service  string
	protocol string
	table    string
	fields   map[string]string
	interval int
	batch    int
}

type accessPayloadField struct {
	typ      string
	required bool
}

type accessSchemaProp struct {
	typ      string
	required bool
	nullable bool
}

type accessProtocolOp struct {
	id      string
	method  string
	service string
}

type accessRecords struct {
	required  map[string]bool
	optional  map[string]bool
	forbidden map[string]bool
}

// checkAccess 校验 platform.access 的审计绑定、字段来源、覆盖基线、协议入口限流与存储约束。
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

	_, serviceSteps := c.loadAccessSteps()
	queueIDs, queuePayloads := c.loadAccessQueues()
	cronIDs := c.loadAccessEventIDs("contracts/capabilities/crons.yaml", "crons", contractid.CronID)
	topics := c.loadTopics()
	protocolIDs, protocolOps := c.loadAccessProtocols()
	schemas := c.loadAccessSchemas()
	tableColumns := c.loadAccessTableColumns()

	storage, _ := asMap(doc["storage"])
	tables := c.checkAccessStorageTables(rel, storage)
	records := c.parseAccessRecords(rel, storage)
	audits := c.checkAccessAudits(rel, doc, serviceSteps, queueIDs, queuePayloads, cronIDs, topics, protocolOps, tables, records, schemas, tableColumns)
	c.checkAccessAuditStorage(rel, storage, audits, tables)
	c.checkAccessStorageColumns(rel, storage, records, tableColumns)
	c.checkAccessRecords(rel, records)
	c.checkAccessCoverage(rel, audits, protocolOps)
	c.checkAccessTerminalPaths(rel, audits, serviceSteps)
	c.checkAccessFailureIsolation(rel, audits, serviceSteps)
	c.checkAccessLimits(rel, doc, protocolIDs)
}

// loadAccessSteps 收集 service 步骤并按 service 项分组，供 backend 审计校验载体 kind 与字段。
func (c *Checker) loadAccessSteps() (map[string]accessStep, map[string][]accessStep) {
	byID := map[string]accessStep{}
	byService := map[string][]accessStep{}
	for _, file := range glob(c.root, "contracts/capabilities/services/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID := stringValue(doc["id"])
		for _, rawService := range asList(doc["services"]) {
			service, _ := asMap(rawService)
			serviceID := contractid.ServiceID(fileID, stringValue(service["id"]))
			for _, rawStep := range asList(service["steps"]) {
				step, _ := asMap(rawStep)
				stepName := stringValue(step["id"])
				if stepName == "" {
					continue
				}
				id := contractid.PathID(serviceID, "steps", stepName)
				whenEnds := false
				for _, rawWhen := range asList(step["when"]) {
					when, _ := asMap(rawWhen)
					if stringValue(when["goto"]) == "$end" {
						whenEnds = true
					}
				}
				errs := make([]string, 0)
				for _, ref := range stepErrors(step["errors"]) {
					errs = append(errs, ref.Code)
				}
				s := accessStep{
					id:          stepName,
					kind:        stringValue(step["kind"]),
					queue:       stringValue(step["queue"]),
					cron:        stringValue(step["cron"]),
					serviceCall: stringValue(step["service"]),
					errors:      errs,
					gotoTarget:  stringValue(step["goto"]),
					whenEnds:    whenEnds,
				}
				byID[id] = s
				byService[serviceID] = append(byService[serviceID], s)
			}
		}
	}
	return byID, byService
}

// loadAccessQueues 返回 queue 全限定 ID 集合与每个 queue 的 payload 字段表（字段→类型/是否必填）。
func (c *Checker) loadAccessQueues() (map[string]bool, map[string]map[string]accessPayloadField) {
	ids := map[string]bool{}
	payloads := map[string]map[string]accessPayloadField{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/capabilities/queues.yaml"))
	if err != nil {
		return ids, payloads
	}
	for _, raw := range asList(doc["queues"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		full := contractid.QueueID(name)
		ids[full] = true
		fields := map[string]accessPayloadField{}
		for _, rawField := range asList(item["payload"]) {
			field, _ := asMap(rawField)
			fieldID := stringValue(field["id"])
			if fieldID == "" {
				continue
			}
			required, _ := field["required"].(bool)
			fields[fieldID] = accessPayloadField{typ: stringValue(field["type"]), required: required}
		}
		payloads[full] = fields
	}
	return ids, payloads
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

// loadAccessProtocols 返回已声明协议契约 ID 与全部 protocol operation（id → 方法/服务）。
func (c *Checker) loadAccessProtocols() (map[string]bool, map[string]accessProtocolOp) {
	ids := map[string]bool{}
	ops := map[string]accessProtocolOp{}
	for _, file := range glob(c.root, "contracts/capabilities/protocols/*/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID := stringValue(doc["id"])
		if !strings.HasPrefix(fileID, "cap.protocols.") {
			continue
		}
		ids[fileID] = true
		paths, _ := asMap(doc["paths"])
		for client, rawVersions := range paths {
			versions, _ := asMap(rawVersions)
			for version, rawBusinesses := range versions {
				businesses, _ := asMap(rawBusinesses)
				for business, rawMethods := range businesses {
					methods, _ := asMap(rawMethods)
					for method, rawOp := range methods {
						op, _ := asMap(rawOp)
						id := contractid.HTTPOperationID(fileID, client, version, business, method)
						ops[id] = accessProtocolOp{
							id:      id,
							method:  strings.ToLower(method),
							service: stringValue(op["service"]),
						}
					}
				}
			}
		}
	}
	return ids, ops
}

// loadAccessSchemas 收集 service schemas 的对象属性（类型/必填/可空），供 event.<path> 来源解析。
func (c *Checker) loadAccessSchemas() map[string]map[string]accessSchemaProp {
	out := map[string]map[string]accessSchemaProp{}
	for _, file := range glob(c.root, "contracts/capabilities/services/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID := stringValue(doc["id"])
		schemas, _ := asMap(doc["schemas"])
		for name, rawSchema := range schemas {
			schema, _ := asMap(rawSchema)
			props := map[string]accessSchemaProp{}
			for _, rawProp := range asList(schema["properties"]) {
				prop, _ := asMap(rawProp)
				propID := stringValue(prop["id"])
				if propID == "" {
					continue
				}
				valueSchema, _ := asMap(prop["schema"])
				required, _ := prop["required"].(bool)
				nullable, _ := prop["nullable"].(bool)
				props[propID] = accessSchemaProp{
					typ:      stringValue(valueSchema["type"]),
					required: required,
					nullable: nullable,
				}
			}
			out[fileID+".schemas."+name] = props
		}
	}
	return out
}

// loadAccessTableColumns 收集 data.tables 物理表的列（类型/可空），供 storage.records 与 fields 对账。
func (c *Checker) loadAccessTableColumns() map[string]map[string]accessColumn {
	out := map[string]map[string]accessColumn{}
	for _, file := range glob(c.root, "contracts/data/tables/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		table, _ := asMap(doc["table"])
		name := stringValue(table["name"])
		if name == "" {
			continue
		}
		cols := map[string]accessColumn{}
		for _, raw := range asList(doc["columns"]) {
			col, _ := asMap(raw)
			colName := stringValue(col["id"])
			if colName == "" {
				continue
			}
			nullable, _ := col["nullable"].(bool)
			cols[colName] = accessColumn{typ: stringValue(col["type"]), nullable: nullable}
		}
		out[name] = cols
	}
	return out
}

// checkAccessAudits 解析并校验 audits.backend / audits.frontend 的 id、引用、载体与字段映射。
func (c *Checker) checkAccessAudits(rel string, doc map[string]any, serviceSteps map[string][]accessStep, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, cronIDs map[string]bool, topics map[string]*topicInfo, protocolOps map[string]accessProtocolOp, tables map[string]int, records accessRecords, schemas map[string]map[string]accessSchemaProp, tableColumns map[string]map[string]accessColumn) []accessAudit {
	audits := []accessAudit{}
	seenIDs := map[string]int{}
	auditsMap, ok := asMap(doc["audits"])
	if !ok {
		return audits
	}
	for key := range auditsMap {
		switch key {
		case "backend", "frontend":
		default:
			c.rulef("schema.unknown-field", "%s: audits has unknown field %s", rel, key)
		}
	}
	lists := []struct {
		end        string
		raw        any
		backend    bool
		itemFields map[string]bool
	}{
		{"backend", auditsMap["backend"], true, map[string]bool{"id": true, "event": true, "service": true, "table": true, "fields": true}},
		{"frontend", auditsMap["frontend"], false, map[string]bool{"id": true, "event": true, "protocol": true, "interval_seconds": true, "batch_size": true, "table": true, "fields": true}},
	}
	for _, list := range lists {
		for i, raw := range asList(list.raw) {
			where := fmt.Sprintf("audits.%s[%d]", list.end, i)
			item, _ := asMap(raw)
			for key := range item {
				if !list.itemFields[key] {
					c.rulef("schema.unknown-field", "%s: %s has unknown field %s", rel, where, key)
				}
			}
			audit := accessAudit{
				backend: list.backend,
				id:      c.accessAuditString(rel, where, "id", item["id"]),
				event:   c.accessAuditString(rel, where, "event", item["event"]),
				table:   c.accessAuditString(rel, where, "table", item["table"]),
				fields:  c.accessAuditFieldMap(rel, where, item["fields"]),
			}
			if list.backend {
				audit.service = c.accessAuditString(rel, where, "service", item["service"])
			} else {
				audit.protocol = c.accessAuditString(rel, where, "protocol", item["protocol"])
				interval, intervalOK := toInt(item["interval_seconds"])
				batch, batchOK := toInt(item["batch_size"])
				audit.interval, audit.batch = interval, batch
				if !intervalOK || interval <= 0 {
					c.rulef("access-audit", "%s: %s.interval_seconds must be a positive integer, got %v", rel, where, item["interval_seconds"])
				}
				if !batchOK || batch <= 0 {
					c.rulef("access-audit", "%s: %s.batch_size must be a positive integer, got %v", rel, where, item["batch_size"])
				}
			}
			if audit.id == "" || !match(accessAuditIDPattern, audit.id) {
				c.rulef("access-audit", "%s: %s.id %q must match %s", rel, where, audit.id, accessAuditIDPattern)
			}
			if prev, ok := seenIDs[audit.id]; ok && audit.id != "" {
				c.rulef("access-audit", "%s: duplicate audit id %q (%s and audits index %d)", rel, audit.id, where, prev)
			} else if audit.id != "" {
				seenIDs[audit.id] = i
			}
			if audit.table != "" {
				if _, ok := tables[audit.table]; !ok {
					c.rulef("access-audit-storage", "%s: %s.table %q is not declared in storage.tables", rel, where, audit.table)
				}
			}
			if list.backend {
				c.checkAccessBackendAudit(rel, where, audit, serviceSteps, queueIDs, queuePayloads, cronIDs)
			} else {
				c.checkAccessFrontendAudit(rel, where, audit, topics, protocolOps)
			}
			c.checkAccessAuditFields(rel, where, audit, records, queueIDs, queuePayloads, cronIDs, topics, schemas, tableColumns)
			audits = append(audits, audit)
		}
	}
	return audits
}

// accessAuditString 读取审计项字符串字段；类型不符按 access-audit 报错。
func (c *Checker) accessAuditString(rel, where, field string, raw any) string {
	if raw == nil {
		return ""
	}
	s, ok := raw.(string)
	if !ok {
		c.rulef("access-audit", "%s: %s.%s must be a string", rel, where, field)
		return ""
	}
	return s
}

// accessAuditFieldMap 读取 fields 映射；非 map 或非 string 值按 access-audit-fields 报错。
func (c *Checker) accessAuditFieldMap(rel, where string, raw any) map[string]string {
	out := map[string]string{}
	fields, ok := asMap(raw)
	if !ok {
		if raw != nil {
			c.rulef("access-audit-fields", "%s: %s.fields must be a map of record field to source", rel, where)
		}
		return out
	}
	for field, rawSource := range fields {
		source, ok := rawSource.(string)
		if !ok {
			c.rulef("access-audit-fields", "%s: %s.fields.%s must be a string source", rel, where, field)
			continue
		}
		out[field] = source
	}
	return out
}

// checkAccessBackendAudit 校验 backend：event 为审计 sink 的 queue/cron，service 内存在 kind 与载体字段匹配的步骤。
func (c *Checker) checkAccessBackendAudit(rel, where string, audit accessAudit, serviceSteps map[string][]accessStep, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, cronIDs map[string]bool) {
	steps, serviceOK := serviceSteps[audit.service]
	if audit.service == "" || !match(accessServicePattern, audit.service) {
		c.rulef("access-audit", "%s: %s.service %q must reference a service item (cap.services.<file>.services.<id>)", rel, where, audit.service)
		return
	}
	if !serviceOK {
		c.rulef("access-audit", "%s: %s.service %q is not a declared service item", rel, where, audit.service)
		return
	}
	switch {
	case match(accessQueueIDPattern, audit.event):
		if !queueIDs[audit.event] {
			c.rulef("access-audit", "%s: %s.event %q is not a declared cap.queues queue", rel, where, audit.event)
			return
		}
		record, hasRecord := queuePayloads[audit.event]["record"]
		if !hasRecord || record.typ != "cap.services.audit.schemas.AuditEvent" {
			c.rulef("access-audit", "%s: %s.event %q is not an audit sink: payload must carry record: cap.services.audit.schemas.AuditEvent", rel, where, audit.event)
			return
		}
		for _, step := range steps {
			if step.kind == "queue" && step.queue == audit.event {
				return
			}
		}
		c.rulef("access-audit", "%s: %s: service %q does not trigger queue event %s: need a kind=queue step with queue=%s", rel, where, audit.service, audit.event, audit.event)
	case match(accessCronIDPattern, audit.event):
		if !cronIDs[audit.event] {
			c.rulef("access-audit", "%s: %s.event %q is not a declared cap.crons cron", rel, where, audit.event)
			return
		}
		for _, step := range steps {
			if (step.kind == "cron_start" || step.kind == "cron_stop") && step.cron == audit.event {
				return
			}
		}
		c.rulef("access-audit", "%s: %s: service %q does not trigger cron event %s: need a kind=cron_start or cron_stop step with cron=%s", rel, where, audit.service, audit.event, audit.event)
	case match(accessTopicIDPattern, audit.event):
		c.rulef("access-audit", "%s: %s: backend event %q must be a queue or cron; topic events belong to audits.frontend", rel, where, audit.event)
	default:
		c.rulef("access-audit", "%s: %s: backend event %q must reference a cap.queues.* or cap.crons.* id", rel, where, audit.event)
	}
}

// checkAccessFrontendAudit 校验 frontend：event 为 topic，protocol 为已声明的 POST protocol operation。
func (c *Checker) checkAccessFrontendAudit(rel, where string, audit accessAudit, topics map[string]*topicInfo, protocolOps map[string]accessProtocolOp) {
	if !match(accessTopicIDPattern, audit.event) {
		c.rulef("access-audit", "%s: %s: frontend event %q must reference a feature.topics.broadcasts.* topic", rel, where, audit.event)
	} else if _, ok := topics[strings.TrimPrefix(audit.event, "feature.topics.broadcasts.")]; !ok {
		c.rulef("access-audit", "%s: %s: frontend event %q is not a declared feature.topics.broadcasts topic", rel, where, audit.event)
	}
	if !match(accessProtocolOpPattern, audit.protocol) {
		c.rulef("access-audit", "%s: %s: frontend protocol %q must reference a declared protocol operation ID", rel, where, audit.protocol)
		return
	}
	op, ok := protocolOps[audit.protocol]
	if !ok {
		c.rulef("access-audit", "%s: %s: frontend protocol %q is not a declared protocol operation", rel, where, audit.protocol)
		return
	}
	if op.method != "post" {
		c.rulef("access-audit", "%s: %s: frontend protocol %q must be a POST operation to report audit counts", rel, where, audit.protocol)
	}
}

// checkAccessAuditFields 校验 fields 映射：required 全覆盖、只映射 required/optional、来源可解析且类型对齐。
func (c *Checker) checkAccessAuditFields(rel, where string, audit accessAudit, records accessRecords, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, cronIDs map[string]bool, topics map[string]*topicInfo, schemas map[string]map[string]accessSchemaProp, tableColumns map[string]map[string]accessColumn) {
	columns := tableColumns[audit.table]
	for field := range records.required {
		if _, ok := audit.fields[field]; !ok {
			c.rulef("access-audit-fields", "%s: %s.fields is missing source for required record field %s", rel, where, field)
		}
	}
	for field, source := range audit.fields {
		if records.forbidden[field] {
			c.rulef("access-audit-fields", "%s: %s.fields must not map forbidden field %s", rel, where, field)
			continue
		}
		if !records.required[field] && !records.optional[field] {
			c.rulef("access-audit-fields", "%s: %s.fields maps field %s that is not in storage.records.required/optional", rel, where, field)
		}
		if audit.backend && match(accessQueueIDPattern, audit.event) {
			want := "event.record." + field
			if source != want {
				c.rulef("access-audit-fields", "%s: %s.fields.%s source %q must be %q for a backend queue audit", rel, where, field, source, want)
			}
		}
		if !audit.backend && field == "actor_id" && source != "ctx.actor_id" {
			c.rulef("access-audit-fields", "%s: %s.fields.actor_id source %q must be ctx.actor_id (Bearer-injected account)", rel, where, source)
		}
		col, hasCol := columns[field]
		switch {
		case strings.HasPrefix(source, "literal."):
			if strings.TrimPrefix(source, "literal.") == "" {
				c.rulef("access-audit-fields", "%s: %s.fields.%s literal source must not be empty", rel, where, field)
			}
		case strings.HasPrefix(source, "ctx."):
			key := strings.TrimPrefix(source, "ctx.")
			if !accessContextSourceKeys[key] {
				c.rulef("access-audit-fields", "%s: %s.fields.%s ctx source key %q is not in the hardcoded context whitelist (actor_id/request_id/result/occurred_at/target_id/before/after/ip/device_id/count)", rel, where, field, key)
				continue
			}
			if hasCol && accessContextSourceTypes[key] != "" && accessContextSourceTypes[key] != col.typ {
				c.rulef("access-audit-fields", "%s: %s.fields.%s ctx source %s type %s does not match %s column %s type %s", rel, where, field, source, accessContextSourceTypes[key], audit.table, field, col.typ)
			}
		case strings.HasPrefix(source, "input."):
			if audit.backend {
				c.rulef("access-audit-fields", "%s: %s.fields.%s input source is only allowed for frontend audits", rel, where, field)
				continue
			}
			path := strings.TrimPrefix(source, "input.")
			prop, ok := schemas["cap.services.audit.schemas.AuditReportInput"][path]
			if !ok {
				c.rulef("access-audit-fields", "%s: %s.fields.%s input source %q does not resolve in cap.services.audit.schemas.AuditReportInput", rel, where, field, source)
				continue
			}
			if records.required[field] && (!prop.required || prop.nullable) {
				c.rulef("access-audit-fields", "%s: %s.fields.%s source %q must be required and non-null for a required record field", rel, where, field, source)
			}
			if hasCol && prop.typ != "" && prop.typ != col.typ {
				c.rulef("access-audit-fields", "%s: %s.fields.%s input source %s type %s does not match %s column %s type %s", rel, where, field, source, prop.typ, audit.table, field, col.typ)
			}
		case strings.HasPrefix(source, "event."):
			path := strings.TrimPrefix(source, "event.")
			prop, ok := c.resolveAccessEventSource(audit, path, queueIDs, queuePayloads, cronIDs, topics, schemas)
			if !ok {
				c.rulef("access-audit-fields", "%s: %s.fields.%s source %q does not resolve in the event payload/schema", rel, where, field, source)
				continue
			}
			if records.required[field] && (!prop.required || prop.nullable) {
				c.rulef("access-audit-fields", "%s: %s.fields.%s source %q must be required and non-null for a required record field", rel, where, field, source)
			}
			if hasCol && strings.HasPrefix(source, "event.record.") && prop.typ != "" && prop.typ != col.typ {
				c.rulef("access-audit-fields", "%s: %s.fields.%s source %s type %s does not match %s column %s type %s", rel, where, field, source, prop.typ, audit.table, field, col.typ)
			}
		default:
			c.rulef("access-audit-fields", "%s: %s.fields.%s source %q must start with event., ctx., input., or literal.", rel, where, field, source)
		}
	}
}

// resolveAccessEventSource 解析 event.<path>：queue payload / topic payload / 嵌套 service schema。
func (c *Checker) resolveAccessEventSource(audit accessAudit, path string, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, cronIDs map[string]bool, topics map[string]*topicInfo, schemas map[string]map[string]accessSchemaProp) (accessSchemaProp, bool) {
	segs := strings.Split(path, ".")
	if len(segs) == 0 || segs[0] == "" {
		return accessSchemaProp{}, false
	}
	var typ string
	prop := accessSchemaProp{}
	switch {
	case match(accessQueueIDPattern, audit.event):
		if !queueIDs[audit.event] {
			return accessSchemaProp{}, false
		}
		field, ok := queuePayloads[audit.event][segs[0]]
		if !ok {
			return accessSchemaProp{}, false
		}
		typ, prop.required = field.typ, field.required
	case match(accessTopicIDPattern, audit.event):
		topic := topics[strings.TrimPrefix(audit.event, "feature.topics.broadcasts.")]
		if topic == nil {
			return accessSchemaProp{}, false
		}
		valueType, ok := topic.Payload[segs[0]]
		if !ok {
			return accessSchemaProp{}, false
		}
		typ, prop.required = valueType, topic.PayloadRequired[segs[0]]
	case match(accessCronIDPattern, audit.event):
		if !cronIDs[audit.event] {
			return accessSchemaProp{}, false
		}
		return accessSchemaProp{}, false
	default:
		return accessSchemaProp{}, false
	}
	for _, seg := range segs[1:] {
		props, ok := schemas[typ]
		if !ok {
			return accessSchemaProp{}, false
		}
		next, ok := props[seg]
		if !ok {
			return accessSchemaProp{}, false
		}
		typ, prop.typ, prop.required, prop.nullable = next.typ, next.typ, next.required, next.nullable
	}
	return prop, true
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

// checkAccessStorageColumns 校验 storage.tables 的物理表存在，且 records 字段与 data.tables 列自洽。
func (c *Checker) checkAccessStorageColumns(rel string, storage map[string]any, records accessRecords, tableColumns map[string]map[string]accessColumn) {
	for _, raw := range asList(storage["tables"]) {
		item, _ := asMap(raw)
		table := stringValue(item["table"])
		if table == "" {
			continue
		}
		cols, ok := tableColumns[table]
		if !ok {
			c.rulef("access-audit-storage", "%s: storage.tables table %q is not declared in data.tables", rel, table)
			continue
		}
		for field := range records.required {
			col, ok := cols[field]
			if !ok {
				c.rulef("access-audit-storage", "%s: storage.records.required field %s is not a column of %s", rel, field, table)
				continue
			}
			if col.nullable {
				c.rulef("access-audit-storage", "%s: storage.records.required field %s must map to a non-null column of %s", rel, field, table)
			}
		}
		for field := range records.optional {
			col, ok := cols[field]
			if !ok {
				c.rulef("access-audit-storage", "%s: storage.records.optional field %s is not a column of %s", rel, field, table)
				continue
			}
			if !col.nullable {
				c.rulef("access-audit-storage", "%s: storage.records.optional field %s must map to a nullable column of %s", rel, field, table)
			}
		}
		for field := range records.forbidden {
			if _, ok := cols[field]; ok {
				c.rulef("access-audit-storage", "%s: storage.records.forbidden field %s must not be a column of %s", rel, field, table)
			}
		}
	}
}

// checkAccessAuditStorage 校验 audits.backend/frontend[].table 与 storage.tables[].used_by 双向精确一致。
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
		c.rulef("access-audit-storage", "%s: storage.tables[%d].used_by is missing audit %q (audits index %d, table=%s)", rel, idx, audit.id, i, audit.table)
	}
}

// parseAccessRecords 解析 storage.records 的 required/optional/forbidden 集合。
func (c *Checker) parseAccessRecords(rel string, storage map[string]any) accessRecords {
	rec := accessRecords{required: map[string]bool{}, optional: map[string]bool{}, forbidden: map[string]bool{}}
	records, _ := asMap(storage["records"])
	for key := range records {
		switch key {
		case "required", "optional", "forbidden":
		default:
			c.rulef("schema.unknown-field", "%s: storage.records has unknown field %s", rel, key)
		}
	}
	for _, raw := range asList(records["required"]) {
		if name, _ := raw.(string); name != "" {
			rec.required[name] = true
		}
	}
	for _, raw := range asList(records["optional"]) {
		if name, _ := raw.(string); name != "" {
			rec.optional[name] = true
		}
	}
	for _, raw := range asList(records["forbidden"]) {
		if name, _ := raw.(string); name != "" {
			rec.forbidden[name] = true
		}
	}
	return rec
}

// checkAccessRecords 校验 storage.records 的 required/optional/forbidden 约束。
func (c *Checker) checkAccessRecords(rel string, rec accessRecords) {
	for name := range rec.optional {
		if rec.required[name] {
			c.rulef("audit-policy", "%s: storage.records.optional field %s must not duplicate required", rel, name)
		}
		if rec.forbidden[name] {
			c.rulef("audit-policy", "%s: storage.records.optional field %s must not be forbidden", rel, name)
		}
	}
	for name := range rec.forbidden {
		if rec.required[name] {
			c.rulef("audit-policy", "%s: storage.records.required field %s must not be forbidden", rel, name)
		}
	}
	for _, name := range accessRequiredRecordFields {
		if !rec.required[name] {
			c.rulef("audit-policy", "%s: storage.records.required is missing %s", rel, name)
		}
	}
	for _, name := range accessForbiddenRecordFields {
		if !rec.forbidden[name] {
			c.rulef("audit-policy", "%s: storage.records.forbidden must include %s", rel, name)
		}
	}
}

// checkAccessCoverage 校验所有非 GET 且非前端审计上报的 HTTP operation 的 service 都被 audits.backend 覆盖。
func (c *Checker) checkAccessCoverage(rel string, audits []accessAudit, protocolOps map[string]accessProtocolOp) {
	covered := map[string]bool{}
	frontendProtocols := map[string]bool{}
	for _, audit := range audits {
		if audit.backend && audit.service != "" {
			covered[audit.service] = true
		}
		if !audit.backend && audit.protocol != "" {
			frontendProtocols[audit.protocol] = true
		}
	}
	ids := make([]string, 0, len(protocolOps))
	for id := range protocolOps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		op := protocolOps[id]
		if op.method == "get" || op.method == "" || op.service == "" {
			continue
		}
		// 只有 audits.frontend[].protocol 指向审计上报 service 时才豁免覆盖；普通写 operation 不能靠伪造成前端 protocol 绕过审计。
		if frontendProtocols[id] && op.service == accessAuditReportService {
			continue
		}
		if !covered[op.service] {
			c.rulef("access-coverage", "%s: %s HTTP operation %s service %s has no audits.backend coverage", rel, strings.ToUpper(op.method), id, op.service)
		}
	}
}

// stepMatchesAuditEvent 判断步骤是否是指定 queue/cron 事件的载体步骤。
func stepMatchesAuditEvent(step accessStep, event string) bool {
	switch {
	case match(accessQueueIDPattern, event):
		return step.kind == "queue" && step.queue == event
	case match(accessCronIDPattern, event):
		return (step.kind == "cron_start" || step.kind == "cron_stop") && step.cron == event
	}
	return false
}

// checkAccessTerminalPaths 保证被 audits.backend 覆盖的 service 的所有 $end 终态都由匹配的载体步骤结束，不能绕过审计。
func (c *Checker) checkAccessTerminalPaths(rel string, audits []accessAudit, serviceSteps map[string][]accessStep) {
	eventsByService := map[string]map[string]bool{}
	for _, audit := range audits {
		if !audit.backend || audit.service == "" || audit.event == "" {
			continue
		}
		if eventsByService[audit.service] == nil {
			eventsByService[audit.service] = map[string]bool{}
		}
		eventsByService[audit.service][audit.event] = true
	}
	services := make([]string, 0, len(eventsByService))
	for service := range eventsByService {
		services = append(services, service)
	}
	sort.Strings(services)
	for _, service := range services {
		steps := serviceSteps[service]
		if len(steps) == 0 {
			continue
		}
		terminals := 0
		for _, step := range steps {
			if step.gotoTarget != "$end" && !step.whenEnds {
				continue
			}
			terminals++
			matched := false
			for event := range eventsByService[service] {
				if stepMatchesAuditEvent(step, event) {
					matched = true
					break
				}
			}
			if !matched {
				c.rulef("audit-terminal-paths", "%s: service %q terminal step %q bypasses its backend audit events: terminal steps must be carrier steps matching audits.backend[].event", rel, service, step.id)
			}
		}
		if terminals == 0 {
			c.rulef("audit-terminal-paths", "%s: service %q has backend audits but no terminal carrier step (no $end route)", rel, service)
		}
	}
}

// checkAccessFailureIsolation 校验审计失败不被业务感知：不进入同步调用/错误闭包，日志与负向验收契约存在。
func (c *Checker) checkAccessFailureIsolation(rel string, audits []accessAudit, serviceSteps map[string][]accessStep) {
	services := make([]string, 0, len(serviceSteps))
	for service := range serviceSteps {
		services = append(services, service)
	}
	sort.Strings(services)
	for _, service := range services {
		directAudit := false
		for _, step := range serviceSteps[service] {
			if step.kind == "service" && strings.HasPrefix(step.serviceCall, "cap.services.audit.") {
				c.rulef("audit-failure-isolation", "%s: service %q step %q synchronously calls audit service %q; audit writes must stay async/isolated", rel, service, step.id, step.serviceCall)
				directAudit = true
			}
			for _, code := range step.errors {
				if strings.Contains(strings.ToUpper(code), "AUDIT") {
					c.rulef("audit-failure-isolation", "%s: service %q step %q declares audit failure error %q; audit failure must not enter business error closure", rel, service, step.id, code)
				}
			}
			if strings.HasPrefix(service, "cap.services.audit.") && len(step.errors) > 0 {
				c.rulef("audit-failure-isolation", "%s: audit service %q step %q must not declare errors; writer failures are log-only", rel, service, step.id)
			}
			if (strings.HasPrefix(step.id, "prepare_audit") || strings.HasPrefix(step.id, "emit_audit")) && len(step.errors) > 0 {
				c.rulef("audit-failure-isolation", "%s: audit chain step %q of service %q must declare errors: []; audit failure must not fail the business operation", rel, step.id, service)
			}
		}
		if !directAudit && !strings.HasPrefix(service, "cap.services.audit.") {
			if target := c.accessServiceReachesAudit(service, serviceSteps); target != "" {
				c.rulef("audit-failure-isolation", "%s: service %q synchronously reaches audit service %q via service calls; audit writes must stay async/isolated", rel, service, target)
			}
		}
	}
	for _, audit := range audits {
		if !audit.backend || audit.service == "" {
			continue
		}
		for _, step := range serviceSteps[audit.service] {
			if !stepMatchesAuditEvent(step, audit.event) {
				continue
			}
			if len(step.errors) > 0 {
				c.rulef("audit-failure-isolation", "%s: audit trigger step %q of service %q must declare errors: []; audit event delivery must not fail the business operation", rel, step.id, audit.service)
			}
		}
	}
	c.checkAuditFailureLogFields(rel)
	c.checkAuditFailureQuality(rel)
}

// accessServiceReachesAudit 沿 kind=service 调用图查找 service 是否同步可达某个 audit service。
func (c *Checker) accessServiceReachesAudit(start string, serviceSteps map[string][]accessStep) string {
	visited := map[string]bool{}
	stack := []string{}
	for _, step := range serviceSteps[start] {
		if step.kind == "service" && step.serviceCall != "" {
			stack = append(stack, step.serviceCall)
		}
	}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		if strings.HasPrefix(cur, "cap.services.audit.") {
			return cur
		}
		for _, step := range serviceSteps[cur] {
			if step.kind == "service" && step.serviceCall != "" {
				stack = append(stack, step.serviceCall)
			}
		}
	}
	return ""
}

// checkAuditFailureLogFields 校验 platform.logs 已登记审计失败日志字段（audit_event/audit_action/audit_error）。
func (c *Checker) checkAuditFailureLogFields(rel string) {
	path := filepath.Join(c.root, "contracts/platform/logs.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("audit-failure-isolation", "%s: audit failure logging requires contracts/platform/logs.yaml: %v", rel, err)
		return
	}
	required := []string{"audit_event", "audit_action", "audit_error"}
	found := map[string]bool{}
	for _, raw := range asList(doc["fields"]) {
		item, _ := asMap(raw)
		name := stringValue(item["name"])
		if name == "" {
			continue
		}
		for _, want := range required {
			if name != want {
				continue
			}
			pii, _ := item["pii"].(bool)
			if pii {
				c.rulef("audit-failure-isolation", "%s: platform.logs field %s must be pii: false", rel, want)
			}
			hasScope := false
			for _, rawScope := range asList(item["required_for"]) {
				if stringValue(rawScope) == "audit" {
					hasScope = true
				}
			}
			if !hasScope {
				c.rulef("audit-failure-isolation", "%s: platform.logs field %s must declare required_for: [ audit ]", rel, want)
			}
			found[want] = true
		}
	}
	for _, want := range required {
		if !found[want] {
			c.rulef("audit-failure-isolation", "%s: platform.logs.fields is missing audit failure field %s", rel, want)
		}
	}
}

// checkAuditFailureQuality 校验 platform.quality.must_test 声明审计失败隔离负向验收。
func (c *Checker) checkAuditFailureQuality(rel string) {
	path := filepath.Join(c.root, "contracts/platform/quality.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("audit-failure-isolation", "%s: audit failure acceptance requires contracts/platform/quality.yaml: %v", rel, err)
		return
	}
	for _, raw := range asList(doc["must_test"]) {
		item, _ := asMap(raw)
		if stringValue(item["id"]) == "audit_failure_isolated" {
			return
		}
	}
	c.rulef("audit-failure-isolation", "%s: platform.quality.must_test is missing audit_failure_isolated negative acceptance", rel)
}

// checkAccessLimits 校验 limits[]：id 唯一、protocols 数组引用、kind/count 与 (protocol, kind) 唯一性。
func (c *Checker) checkAccessLimits(rel string, doc map[string]any, protocolIDs map[string]bool) {
	seenIDs := map[string]int{}
	seenProtocolKind := map[string]string{}
	coveredProtocols := map[string]bool{}
	for i, raw := range asList(doc["limits"]) {
		item, _ := asMap(raw)
		for key := range item {
			switch key {
			case "id", "protocols", "kind", "count":
			default:
				c.rulef("schema.unknown-field", "%s: limits[%d] has unknown field %s", rel, i, key)
			}
		}
		id, _ := item["id"].(string)
		kind, _ := item["kind"].(string)
		count, countOK := toInt(item["count"])
		if id == "" || !match(accessAuditIDPattern, id) {
			c.rulef("access-limit", "%s: limits[%d].id %q must match %s", rel, i, id, accessAuditIDPattern)
		}
		if prev, ok := seenIDs[id]; ok && id != "" {
			c.rulef("access-limit", "%s: duplicate limit id %q (limits[%d] and limits[%d])", rel, id, prev, i)
		} else if id != "" {
			seenIDs[id] = i
		}
		if !accessLimitKinds[kind] {
			c.rulef("access-limit", "%s: limits[%d].kind %q must be one of global/ip/account/token/session/device", rel, i, kind)
		}
		if !countOK || count <= 0 {
			c.rulef("access-limit", "%s: limits[%d].count must be a positive integer, got %v", rel, i, item["count"])
		}
		protocols, _ := asList2(item["protocols"])
		if len(protocols) == 0 {
			c.rulef("access-limit", "%s: limits[%d].protocols must be a non-empty array of protocol contract ids", rel, i)
		}
		seenInItem := map[string]bool{}
		for _, rawProtocol := range protocols {
			protocol, _ := rawProtocol.(string)
			if protocol == "" || !match(accessProtocolIDPattern, protocol) {
				c.rulef("access-limit", "%s: limits[%d].protocols item %q must reference a concrete protocol contract id (cap.protocols.<proto>.<file>), not a protocol type", rel, i, protocol)
				continue
			}
			if !protocolIDs[protocol] {
				c.rulef("access-limit", "%s: limits[%d].protocols item %q is not a declared protocol contract", rel, i, protocol)
				continue
			}
			if seenInItem[protocol] {
				c.rulef("access-limit", "%s: limits[%d].protocols has duplicate protocol %s", rel, i, protocol)
			}
			seenInItem[protocol] = true
			coveredProtocols[protocol] = true
			key := protocol + "\x00" + kind
			if kind != "" {
				if prev, ok := seenProtocolKind[key]; ok {
					c.rulef("access-limit", "%s: duplicate limit for protocol %s kind %s (limits[%s] and limits[%d])", rel, protocol, kind, prev, i)
				} else {
					seenProtocolKind[key] = fmt.Sprint(i)
				}
			}
		}
	}
	ids := make([]string, 0, len(protocolIDs))
	for id := range protocolIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !coveredProtocols[id] {
			c.rulef("access-limit", "%s: protocol %s has no limits entry; every declared protocol must declare at least one limit", rel, id)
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
