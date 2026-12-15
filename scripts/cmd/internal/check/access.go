// access.go 校验 platform.access：API 级审计绑定、协议入口限流与记录字段来源。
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
	accessProtocolOpPattern    = `^cap\.protocols\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.paths\.[A-Za-z0-9_./{}:-]+$`
	accessQueueIDPattern       = `^cap\.queues\.[a-z][a-z0-9_]*$`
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
	"event_id", "actor_id", "action", "module", "sub_module", "target_type", "target_id", "result", "request_id", "occurred_at",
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

type accessAudit struct {
	id       string
	backend  bool
	event    string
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
	id          string
	method      string
	service     string
	module      string
	subModule   string
	pathParams  map[string]accessSchemaProp
	queryParams map[string]accessSchemaProp
	bodyType    string
}

type accessRecords struct {
	required  map[string]bool
	optional  map[string]bool
	forbidden map[string]bool
}

// checkAccess 校验 platform.access 的 API 级审计绑定、字段来源、覆盖基线、协议入口限流与存储约束。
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

	queueIDs, queuePayloads := c.loadAccessQueues()
	topics := c.loadTopics()
	protocolOps := c.loadAccessProtocols()
	schemas := c.loadAccessSchemas()
	tableColumns := c.loadAccessTableColumns()

	storage, _ := asMap(doc["storage"])
	tables := c.checkAccessStorageTables(rel, storage)
	records := c.parseAccessRecords(rel, storage)
	audits := c.checkAccessAudits(rel, doc, queueIDs, queuePayloads, topics, protocolOps, tables, records, schemas, tableColumns)
	c.checkAccessAuditStorage(rel, storage, audits, tables)
	c.checkAccessStorageColumns(rel, storage, records, tableColumns)
	c.checkAccessRecords(rel, records)
	c.checkAccessCoverage(rel, audits, protocolOps)
	c.checkAccessAuditPolicy(rel)
	c.checkAccessLimits(rel, doc, protocolOps)
}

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

// lastAccessSegment 返回以 . 分隔的 ID 最后一段。
func lastAccessSegment(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		return s[i+1:]
	}
	return s
}

// loadAccessProtocols 解析全部 HTTP protocol operation（operation ID → 方法/服务/模块/请求 schema 元数据）。
func (c *Checker) loadAccessProtocols() map[string]accessProtocolOp {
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
		module := lastAccessSegment(stringValue(doc["owner_module"]))
		paths, _ := asMap(doc["paths"])
		for client, rawVersions := range paths {
			versions, _ := asMap(rawVersions)
			for version, rawBusinesses := range versions {
				businesses, _ := asMap(rawBusinesses)
				for business, rawMethods := range businesses {
					methods, _ := asMap(rawMethods)
					for method, rawOp := range methods {
						op, _ := asMap(rawOp)
						req, _ := asMap(op["request"])
						pathParams := map[string]accessSchemaProp{}
						for _, rawParam := range asList(req["path"]) {
							param, _ := asMap(rawParam)
							if name := stringValue(param["name"]); name != "" {
								pathParams[name] = accessSchemaProp{typ: stringValue(param["type"]), required: true}
							}
						}
						queryParams := map[string]accessSchemaProp{}
						for _, rawParam := range asList(req["query"]) {
							param, _ := asMap(rawParam)
							name := stringValue(param["name"])
							if name == "" {
								continue
							}
							required := true
							if v, ok := param["required"].(bool); ok {
								required = v
							}
							queryParams[name] = accessSchemaProp{typ: stringValue(param["type"]), required: required}
						}
						bodyType := ""
						if body, ok := asMap(req["body"]); ok {
							bodyType = stringValue(body["type"])
						}
						id := contractid.HTTPOperationID(fileID, client, version, business, method)
						ops[id] = accessProtocolOp{
							id:          id,
							method:      strings.ToLower(method),
							service:     stringValue(op["service"]),
							module:      module,
							subModule:   strings.SplitN(business, "/", 2)[0],
							pathParams:  pathParams,
							queryParams: queryParams,
							bodyType:    bodyType,
						}
					}
				}
			}
		}
	}
	return ops
}

// checkAccessAudits 解析并校验 audits.backend / audits.frontend（API/protocol 级绑定）。
func (c *Checker) checkAccessAudits(rel string, doc map[string]any, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, topics map[string]*topicInfo, protocolOps map[string]accessProtocolOp, tables map[string]int, records accessRecords, schemas map[string]map[string]accessSchemaProp, tableColumns map[string]map[string]accessColumn) []accessAudit {
	audits := []accessAudit{}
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
	frontendProtocols := map[string]bool{}
	for _, raw := range asList(auditsMap["frontend"]) {
		item, _ := asMap(raw)
		if p := stringValue(item["protocol"]); p != "" {
			frontendProtocols[p] = true
		}
	}
	seenIDs := map[string]string{}
	decode := func(list string, i int, raw any, backend bool) (accessAudit, string, bool) {
		where := fmt.Sprintf("audits.%s[%d]", list, i)
		item, _ := asMap(raw)
		allowed := map[string]bool{"id": true, "event": true, "protocol": true, "table": true, "fields": true}
		if backend {
			allowed["interval_seconds"] = false
			allowed["batch_size"] = false
		} else {
			allowed["interval_seconds"] = true
			allowed["batch_size"] = true
		}
		for key := range item {
			if backend && (key == "interval_seconds" || key == "batch_size") {
				c.rulef("schema.unknown-field", "%s: %s has unknown field %s", rel, where, key)
				continue
			}
			if !allowed[key] {
				c.rulef("schema.unknown-field", "%s: %s has unknown field %s", rel, where, key)
			}
		}
		audit := accessAudit{backend: backend}
		audit.id = c.accessAuditString(rel, where, "id", item["id"])
		if audit.id == "" || !match(accessAuditIDPattern, audit.id) {
			c.rulef("access-audit", "%s: %s.id %q must match %s", rel, where, audit.id, accessAuditIDPattern)
		}
		if prev, exists := seenIDs[audit.id]; exists && audit.id != "" {
			c.rulef("access-audit", "%s: duplicate audit id %q (already declared at %s)", rel, audit.id, prev)
		} else if audit.id != "" {
			seenIDs[audit.id] = where
		}
		audit.event = c.accessAuditString(rel, where, "event", item["event"])
		audit.protocol = c.accessAuditString(rel, where, "protocol", item["protocol"])
		audit.table = c.accessAuditString(rel, where, "table", item["table"])
		audit.fields = c.accessAuditFieldMap(rel, where, item["fields"])
		if !backend {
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
		if audit.table != "" {
			if _, exists := tables[audit.table]; !exists {
				c.rulef("access-audit-storage", "%s: %s.table %q is not declared in storage.tables", rel, where, audit.table)
			}
		}
		return audit, where, true
	}
	for i, raw := range asList(auditsMap["backend"]) {
		audit, where, _ := decode("backend", i, raw, true)
		c.checkAccessBackendAudit(rel, where, audit, queueIDs, queuePayloads, protocolOps, frontendProtocols)
		c.checkAccessAuditFields(rel, where, audit, records, protocolOps, schemas, tableColumns)
		audits = append(audits, audit)
	}
	for i, raw := range asList(auditsMap["frontend"]) {
		audit, where, _ := decode("frontend", i, raw, false)
		c.checkAccessFrontendAudit(rel, where, audit, topics, protocolOps)
		c.checkAccessAuditFields(rel, where, audit, records, protocolOps, schemas, tableColumns)
		audits = append(audits, audit)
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

// checkAccessBackendAudit 校验 backend：绑定已声明的非 GET HTTP operation，event 是审计 sink 队列。
func (c *Checker) checkAccessBackendAudit(rel, where string, audit accessAudit, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, protocolOps map[string]accessProtocolOp, frontendProtocols map[string]bool) {
	if !match(accessProtocolOpPattern, audit.protocol) {
		c.rulef("access-audit", "%s: %s.protocol %q must reference a declared HTTP operation ID", rel, where, audit.protocol)
		return
	}
	op, ok := protocolOps[audit.protocol]
	if !ok {
		c.rulef("access-audit", "%s: %s.protocol %q is not a declared HTTP operation", rel, where, audit.protocol)
		return
	}
	if op.method == "get" || op.method == "" {
		c.rulef("access-audit", "%s: %s.protocol %q must be a non-GET HTTP operation", rel, where, audit.protocol)
	}
	if frontendProtocols[audit.protocol] {
		c.rulef("access-audit", "%s: %s.protocol %q must not also be used by audits.frontend", rel, where, audit.protocol)
	}
	if !match(accessQueueIDPattern, audit.event) {
		c.rulef("access-audit", "%s: %s.event %q must reference a cap.queues.* audit sink queue", rel, where, audit.event)
		return
	}
	if !queueIDs[audit.event] {
		c.rulef("access-audit", "%s: %s.event %q is not a declared cap.queues queue", rel, where, audit.event)
		return
	}
	record, hasRecord := queuePayloads[audit.event]["record"]
	if !hasRecord || record.typ != "cap.services.audit.schemas.AuditEvent" {
		c.rulef("access-audit", "%s: %s.event %q is not an audit sink: payload must carry record: cap.services.audit.schemas.AuditEvent", rel, where, audit.event)
	}
}

// checkAccessFrontendAudit 校验 frontend：event 为 topic，protocol 为已经声明的 POST report operation。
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
	if op.service != accessAuditReportService {
		c.rulef("access-audit", "%s: %s: frontend protocol %q must be served by %s", rel, where, audit.protocol, accessAuditReportService)
	}
}

// accessSourceTypeMatches 校验来源静态类型与 audit_log 列类型；target_id 允许标量类型（由中间件字符串化）。
func accessSourceTypeMatches(field, srcType, colType string) bool {
	if srcType == colType {
		return true
	}
	if field == "target_id" && (strings.HasPrefix(srcType, "_types.basics.") || strings.HasPrefix(srcType, "_types.customs.")) {
		return true
	}
	return false
}

// resolveAccessSchemaPath 沿 schema 属性路径解析类型/required/nullable。
func (c *Checker) resolveAccessSchemaPath(start string, segs []string, schemas map[string]map[string]accessSchemaProp) (accessSchemaProp, bool) {
	typ := start
	prop := accessSchemaProp{}
	for _, seg := range segs {
		props, ok := schemas[typ]
		if !ok {
			return accessSchemaProp{}, false
		}
		next, ok := props[seg]
		if !ok {
			return accessSchemaProp{}, false
		}
		prop = next
		typ = next.typ
	}
	return prop, true
}

// resolveAccessRequestSource 解析 request.path|query|body.<...> 来源，返回源码静态类型/required/nullable。
func (c *Checker) resolveAccessRequestSource(op accessProtocolOp, path string, schemas map[string]map[string]accessSchemaProp) (accessSchemaProp, bool) {
	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return accessSchemaProp{}, false
	}
	switch parts[0] {
	case "path":
		if len(parts) != 2 {
			return accessSchemaProp{}, false
		}
		p, ok := op.pathParams[parts[1]]
		return p, ok
	case "query":
		if len(parts) != 2 {
			return accessSchemaProp{}, false
		}
		p, ok := op.queryParams[parts[1]]
		return p, ok
	case "body":
		if op.bodyType == "" {
			return accessSchemaProp{}, false
		}
		return c.resolveAccessSchemaPath(op.bodyType, parts[1:], schemas)
	}
	return accessSchemaProp{}, false
}

// checkAccessAuditFields 校验 fields 映射：required 全覆盖、只映射 required/optional、来源可解析且与列类型对账。
func (c *Checker) checkAccessAuditFields(rel, where string, audit accessAudit, records accessRecords, protocolOps map[string]accessProtocolOp, schemas map[string]map[string]accessSchemaProp, tableColumns map[string]map[string]accessColumn) {
	columns := tableColumns[audit.table]
	for field := range records.required {
		if _, ok := audit.fields[field]; !ok {
			c.rulef("access-audit-fields", "%s: %s.fields is missing source for required record field %s", rel, where, field)
		}
	}
	op := protocolOps[audit.protocol]
	for field, source := range audit.fields {
		if records.forbidden[field] {
			c.rulef("access-audit-fields", "%s: %s.fields must not map forbidden field %s", rel, where, field)
			continue
		}
		if !records.required[field] && !records.optional[field] {
			c.rulef("access-audit-fields", "%s: %s.fields maps field %s that is not in storage.records.required/optional", rel, where, field)
		}
		if audit.backend {
			switch field {
			case "event_id", "action", "target_type":
				if !strings.HasPrefix(source, "literal.") {
					c.rulef("access-audit-fields", "%s: %s.fields.%s must use literal.* for a backend audit", rel, where, field)
				}
			case "actor_id":
				if source != "ctx.actor_id" {
					c.rulef("access-audit-fields", "%s: %s.fields.actor_id source %q must be ctx.actor_id", rel, where, source)
				}
			case "result":
				if source != "ctx.result" {
					c.rulef("access-audit-fields", "%s: %s.fields.result source %q must be ctx.result", rel, where, source)
				}
			case "request_id":
				if source != "ctx.request_id" {
					c.rulef("access-audit-fields", "%s: %s.fields.request_id source %q must be ctx.request_id", rel, where, source)
				}
			case "occurred_at":
				if source != "ctx.occurred_at" {
					c.rulef("access-audit-fields", "%s: %s.fields.occurred_at source %q must be ctx.occurred_at", rel, where, source)
				}
			case "module":
				if source != "protocol.module" {
					c.rulef("access-audit-fields", "%s: %s.fields.module source %q must be protocol.module", rel, where, source)
				}
			case "sub_module":
				if source != "protocol.sub_module" {
					c.rulef("access-audit-fields", "%s: %s.fields.sub_module source %q must be protocol.sub_module", rel, where, source)
				}
			}
		} else {
			if field == "actor_id" {
				if source != "ctx.actor_id" {
					c.rulef("access-audit-fields", "%s: %s.fields.actor_id source %q must be ctx.actor_id (Bearer-injected account)", rel, where, source)
				}
			} else if source != "input."+field {
				c.rulef("access-audit-fields", "%s: %s.fields.%s source %q must be input.%s for a frontend audit", rel, where, field, source, field)
			}
		}
		srcType := ""
		required, nullable := true, false
		resolved := true
		switch {
		case strings.HasPrefix(source, "literal."):
			if strings.TrimPrefix(source, "literal.") == "" {
				c.rulef("access-audit-fields", "%s: %s.fields.%s literal source must not be empty", rel, where, field)
				resolved = false
			}
		case strings.HasPrefix(source, "ctx."):
			key := strings.TrimPrefix(source, "ctx.")
			if !accessContextSourceKeys[key] {
				c.rulef("access-audit-fields", "%s: %s.fields.%s ctx source key %q is not in the hardcoded context whitelist (actor_id/request_id/result/occurred_at/target_id/before/after/ip/device_id/count)", rel, where, field, key)
				resolved = false
				break
			}
			srcType = accessContextSourceTypes[key]
		case strings.HasPrefix(source, "protocol."):
			key := strings.TrimPrefix(source, "protocol.")
			if !audit.backend {
				c.rulef("access-audit-fields", "%s: %s.fields.%s protocol source is only allowed for backend audits", rel, where, field)
				resolved = false
				break
			}
			if key != "module" && key != "sub_module" {
				c.rulef("access-audit-fields", "%s: %s.fields.%s protocol source %q must be protocol.module or protocol.sub_module", rel, where, field, source)
				resolved = false
				break
			}
			srcType = "_types.basics.string"
		case strings.HasPrefix(source, "request."):
			if !audit.backend {
				c.rulef("access-audit-fields", "%s: %s.fields.%s request source is only allowed for backend audits", rel, where, field)
				resolved = false
				break
			}
			prop, ok := c.resolveAccessRequestSource(op, strings.TrimPrefix(source, "request."), schemas)
			if !ok {
				c.rulef("access-audit-fields", "%s: %s.fields.%s source %q does not resolve in the protocol request path/query/body schema", rel, where, field, source)
				resolved = false
				break
			}
			srcType, required, nullable = prop.typ, prop.required, prop.nullable
		case strings.HasPrefix(source, "input."):
			if audit.backend {
				c.rulef("access-audit-fields", "%s: %s.fields.%s input source is only allowed for frontend audits", rel, where, field)
				resolved = false
				break
			}
			path := strings.TrimPrefix(source, "input.")
			prop, ok := schemas["cap.services.audit.schemas.AuditReportInput"][path]
			if !ok {
				c.rulef("access-audit-fields", "%s: %s.fields.%s input source %q does not resolve in cap.services.audit.schemas.AuditReportInput", rel, where, field, source)
				resolved = false
				break
			}
			srcType, required, nullable = prop.typ, prop.required, prop.nullable
		default:
			c.rulef("access-audit-fields", "%s: %s.fields.%s source %q must start with ctx., protocol., request., input., or literal.", rel, where, field, source)
			resolved = false
		}
		if !resolved {
			continue
		}
		if records.required[field] && (!required || nullable) {
			c.rulef("access-audit-fields", "%s: %s.fields.%s source %q must be required and non-null for a required record field", rel, where, field, source)
		}
		if col, ok := columns[field]; ok && srcType != "" && col.typ != "" && !accessSourceTypeMatches(field, srcType, col.typ) {
			c.rulef("access-audit-fields", "%s: %s.fields.%s source %s type %s does not match %s column %s type %s", rel, where, field, source, srcType, audit.table, field, col.typ)
		}
	}
}

// checkAccessCoverage 校验所有非 GET HTTP operation 被 backend protocol 覆盖（frontend report 除外）。
func (c *Checker) checkAccessCoverage(rel string, audits []accessAudit, protocolOps map[string]accessProtocolOp) {
	covered := map[string]bool{}
	frontendProtocols := map[string]bool{}
	for _, audit := range audits {
		if audit.backend {
			covered[audit.protocol] = true
		} else {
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
		if op.method == "get" || op.method == "" {
			continue
		}
		if frontendProtocols[id] && op.service == accessAuditReportService {
			continue
		}
		if !covered[id] {
			c.rulef("access-coverage", "%s: %s HTTP operation %s service %s has no audits.backend coverage", rel, strings.ToUpper(op.method), id, op.service)
		}
	}
}

// checkAccessAuditPolicy 校验 audits 中间件、日志字段与负向验收。
func (c *Checker) checkAccessAuditPolicy(rel string) {
	path := filepath.Join(c.root, accessMiddlewareRel)
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("access-audit-policy", "%s: audits require %s: %v", rel, accessMiddlewareRel, err)
		return
	}
	order := map[string]int{}
	description := ""
	for i, raw := range asList(doc["chain"]) {
		item, _ := asMap(raw)
		name := stringValue(item["name"])
		if name == "" {
			continue
		}
		order[name] = i
		if name == "audits" {
			description = stringValue(item["description"])
		}
	}
	if _, ok := order["audits"]; !ok {
		c.rulef("access-audit-policy", "%s: audits middleware is missing from %s.chain", rel, accessMiddlewareRel)
	} else {
		if idxAuthn, ok := order["authentication"]; ok && order["audits"] <= idxAuthn {
			c.rulef("access-audit-policy", "%s: audits middleware must run after authentication", rel)
		}
		if idxAuthz, ok := order["authorization"]; ok && order["audits"] >= idxAuthz {
			c.rulef("access-audit-policy", "%s: audits middleware must run before authorization", rel)
		}
		for _, token := range []string{"platform.access.audits", "cap.queues.audit_event", "成功", "失败", "anonymous", "access_log", "不影响"} {
			if !strings.Contains(description, token) {
				c.rulef("access-audit-policy", "%s: audits middleware description must contain %q", rel, token)
			}
		}
	}
	c.checkAuditFailureLogFields(rel)
	c.checkAuditFailureQuality(rel)
}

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

func (c *Checker) checkAuditFailureLogFields(rel string) {
	path := filepath.Join(c.root, "contracts/platform/logs.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("access-audit-policy", "%s: audit failure logging requires contracts/platform/logs.yaml: %v", rel, err)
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
				c.rulef("access-audit-policy", "%s: platform.logs field %s must be pii: false", rel, want)
			}
			hasScope := false
			for _, rawScope := range asList(item["required_for"]) {
				if stringValue(rawScope) == "audit" {
					hasScope = true
				}
			}
			if !hasScope {
				c.rulef("access-audit-policy", "%s: platform.logs field %s must declare required_for: [ audit ]", rel, want)
			}
			found[want] = true
		}
	}
	for _, want := range required {
		if !found[want] {
			c.rulef("access-audit-policy", "%s: platform.logs.fields is missing audit failure field %s", rel, want)
		}
	}
}

// checkAuditFailureQuality 校验 platform.quality.must_test 声明审计失败隔离负向验收。
func (c *Checker) checkAuditFailureQuality(rel string) {
	path := filepath.Join(c.root, "contracts/platform/quality.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("access-audit-policy", "%s: audit failure acceptance requires contracts/platform/quality.yaml: %v", rel, err)
		return
	}
	for _, raw := range asList(doc["must_test"]) {
		item, _ := asMap(raw)
		if stringValue(item["id"]) == "audit_failure_isolated" {
			return
		}
	}
	c.rulef("access-audit-policy", "%s: platform.quality.must_test is missing audit_failure_isolated negative acceptance", rel)
}

// checkAccessLimits 校验 limits[]：id 唯一、protocols 数组引用具体 HTTP operation、kind/count/window_seconds 与 (operation, kind) 唯一性。
func (c *Checker) checkAccessLimits(rel string, doc map[string]any, protocolOps map[string]accessProtocolOp) {
	seenIDs := map[string]int{}
	seenProtocolKind := map[string]string{}
	coveredProtocols := map[string]bool{}
	for i, raw := range asList(doc["limits"]) {
		item, _ := asMap(raw)
		for key := range item {
			switch key {
			case "id", "protocols", "kind", "count", "window_seconds":
			default:
				c.rulef("schema.unknown-field", "%s: limits[%d] has unknown field %s", rel, i, key)
			}
		}
		id, _ := item["id"].(string)
		kind, _ := item["kind"].(string)
		count, countOK := toInt(item["count"])
		window, windowOK := toInt(item["window_seconds"])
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
		if !windowOK || window <= 0 {
			c.rulef("access-limit", "%s: limits[%d].window_seconds must be a positive integer, got %v", rel, i, item["window_seconds"])
		}
		protocols, _ := asList2(item["protocols"])
		if len(protocols) == 0 {
			c.rulef("access-limit", "%s: limits[%d].protocols must be a non-empty array of concrete HTTP operation ids", rel, i)
		}
		seenInItem := map[string]bool{}
		for _, rawProtocol := range protocols {
			protocol, _ := rawProtocol.(string)
			if protocol == "" || !match(accessProtocolOpPattern, protocol) {
				c.rulef("access-limit", "%s: limits[%d].protocols item %q must reference a concrete HTTP operation id (cap.protocols.<proto>.<file>.paths.<...>.<method>), not a protocol file contract or protocol type", rel, i, protocol)
				continue
			}
			if _, ok := protocolOps[protocol]; !ok {
				c.rulef("access-limit", "%s: limits[%d].protocols item %q is not a declared HTTP operation", rel, i, protocol)
				continue
			}
			if seenInItem[protocol] {
				c.rulef("access-limit", "%s: limits[%d].protocols has duplicate operation %s", rel, i, protocol)
			}
			seenInItem[protocol] = true
			coveredProtocols[protocol] = true
			key := protocol + "\x00" + kind
			if kind != "" {
				if prev, ok := seenProtocolKind[key]; ok {
					c.rulef("access-limit", "%s: duplicate limit for operation %s kind %s (limits[%s] and limits[%d])", rel, protocol, kind, prev, i)
				} else {
					seenProtocolKind[key] = fmt.Sprint(i)
				}
			}
		}
	}
	ids := make([]string, 0, len(protocolOps))
	for id := range protocolOps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !coveredProtocols[id] {
			c.rulef("access-limit", "%s: HTTP operation %s has no limits entry; every declared HTTP operation must declare at least one limit", rel, id)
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
