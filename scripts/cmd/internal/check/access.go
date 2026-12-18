// access.go 校验 platform.access：认证范围、API 级审计绑定、协议入口限流与审计存储约束。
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
	accessQueueIDPattern       = `^cap\.queues\.queues\.[a-z][a-z0-9_]*$`
	accessTopicIDPattern       = `^feature\.topics\.broadcasts\.[a-z][a-z0-9_]*$`
	accessMiddlewareRel        = "contracts/platform/protocol/http/middleware.yaml"
	accessLimitsReferenceToken = "platform.access.limits"
	accessAuditReportService   = "cap.services.audit.services.report"
)

var accessLimitKinds = map[string]bool{
	"global":  true,
	"ip":      true,
	"account": true,
	"device":  true,
}

var accessRecordSideOrder = []string{"backend", "frontend"}

var accessRecordSideTable = map[string]string{
	"backend":  "audit_backend_log",
	"frontend": "audit_frontend_log",
}

var accessRequiredRecordFields = map[string][]string{
	"backend": {
		"event_id", "actor_id", "action", "module", "sub_module", "target_type", "target_id", "result", "request_id", "occurred_at",
		"trace_id", "operation", "method", "path", "http_status", "duration_ms", "client", "auth_mode",
	},
	"frontend": {
		"event_id", "actor_id", "action", "module", "sub_module", "target_type", "target_id", "result", "request_id", "occurred_at",
		"count", "client", "page", "page_action", "action_step",
	},
}

var accessForbiddenRecordFields = map[string][]string{
	"backend": {
		"password", "password_hash", "token", "access_token", "refresh_token", "authorization", "authorization_header",
		"cookie", "secret", "verification_code", "email", "phone", "request_body", "response_body", "raw_request",
		"raw_response", "api_key", "private_key", "id_card", "bank_card",
	},
	"frontend": {
		"password", "password_hash", "token", "access_token", "refresh_token", "authorization", "cookie", "secret",
		"verification_code", "email", "phone", "local_storage", "session_storage", "clipboard", "form_data",
		"input_value", "captcha", "geolocation", "password_confirmation", "otp",
	},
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
	action   string
	table    string
	record   string
}

type accessPayloadField struct {
	typ      string
	required bool
}

type accessProtocolOp struct {
	method  string
	service string
}

type accessRecords struct {
	required  map[string]bool
	optional  map[string]bool
	forbidden map[string]bool
}

type accessRecordsBySide map[string]accessRecords

// checkAccess 校验 platform.access 的认证范围、API 级审计绑定、覆盖基线、协议入口限流与存储约束。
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
	for _, key := range []string{"schema_version", "stability", "do_not", "limits", "auths", "audits", "storage"} {
		if _, ok := doc[key]; !ok {
			c.rulef("schema.required", "%s: missing required field %s", rel, key)
		}
	}

	queueIDs, queuePayloads := c.loadAccessQueues()
	topics := c.loadTopics()
	protocolOps := c.loadAccessProtocols()
	tableColumns := c.loadAccessTableColumns()

	storage, _ := asMap(doc["storage"])
	tables := c.checkAccessStorageTables(rel, storage)
	records := c.parseAccessRecords(rel, storage)
	rawRecords, _ := asMap(storage["records"])
	audits := c.checkAccessAudits(rel, doc, queueIDs, queuePayloads, topics, protocolOps, tables, rawRecords)
	c.checkAccessAuditStorage(rel, storage, audits, tables)
	c.checkAccessStorageColumns(rel, storage, records, tableColumns)
	c.checkAccessRecords(rel, records)
	c.checkAccessRecordWiring(rel, records)
	c.checkAccessRecordScenarios(rel, records)
	c.checkAccessCoverage(rel, audits, protocolOps)
	c.checkAccessAuditPolicy(rel)
	c.checkAccessLimits(rel, doc, protocolOps)
	c.checkAccessAuths(rel, doc, protocolOps)
}

type accessRecordWiringSpec struct {
	schema         string
	service        string
	queryID        string
	localQueryID   string
	valuePrefix    string
	serverInjected map[string]bool
}

var accessRecordWirings = map[string]accessRecordWiringSpec{
	"backend": {
		schema:       "AuditEvent",
		service:      "record",
		queryID:      "data.queries.audit.queries.insert_audit_backend_log",
		localQueryID: "insert_audit_backend_log",
		valuePrefix:  "params.record.",
	},
	"frontend": {
		schema:         "AuditReportInput",
		service:        "report",
		queryID:        "data.queries.audit.queries.insert_audit_frontend_log",
		localQueryID:   "insert_audit_frontend_log",
		valuePrefix:    "params.input.",
		serverInjected: map[string]bool{"actor_id": true},
	},
}

func accessRecordFieldSet(rec accessRecords) map[string]bool {
	out := map[string]bool{}
	for name := range rec.required {
		out[name] = true
	}
	for name := range rec.optional {
		out[name] = true
	}
	return out
}

func accessAuditQuery(doc map[string]any, localID string) map[string]any {
	for _, raw := range asList(doc["queries"]) {
		item, _ := asMap(raw)
		if stringValue(item["id"]) == localID {
			return item
		}
	}
	return nil
}

func accessAuditWriteStep(doc map[string]any, serviceID, queryID string) map[string]any {
	for _, raw := range asList(doc["services"]) {
		service, _ := asMap(raw)
		if stringValue(service["id"]) != serviceID {
			continue
		}
		for _, rawStep := range asList(service["steps"]) {
			step, _ := asMap(rawStep)
			if stringValue(step["query"]) == queryID {
				return step
			}
		}
	}
	return nil
}

func accessAddedRows(db map[string]any) []map[string]any {
	var rows []map[string]any
	added, _ := asMap(db["added"])
	for _, rawRows := range added {
		for _, raw := range asList(rawRows) {
			if row, ok := asMap(raw); ok {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

// checkAccessRecordWiring 校验 storage.records 字段到 schema、service step input 与 insert query 的赋值链。
func (c *Checker) checkAccessRecordWiring(rel string, records accessRecordsBySide) {
	svcDoc, err := loadYAML(filepath.Join(c.root, "contracts/capabilities/services/audit.yaml"))
	if err != nil {
		return
	}
	queryDoc, err := loadYAML(filepath.Join(c.root, "contracts/data/queries/audit.yaml"))
	if err != nil {
		return
	}
	schemas, _ := asMap(svcDoc["schemas"])
	for _, side := range accessRecordSideOrder {
		spec := accessRecordWirings[side]
		fields := accessRecordFieldSet(records[side])
		schemaFields := map[string]map[string]any{}
		schema, _ := asMap(schemas[spec.schema])
		for _, raw := range asList(schema["properties"]) {
			prop, _ := asMap(raw)
			schemaFields[stringValue(prop["id"])] = prop
		}
		for _, field := range sortedKeys(fields) {
			if spec.serverInjected[field] {
				continue
			}
			prop, ok := schemaFields[field]
			if !ok {
				c.rulef("access-record-wiring", "%s: storage.records.%s field %s is not declared in cap.services.audit.schemas.%s", rel, side, field, spec.schema)
				continue
			}
			required, _ := prop["required"].(bool)
			nullable, _ := prop["nullable"].(bool)
			if records[side].required[field] && !required {
				c.rulef("access-record-wiring", "%s: storage.records.%s.required field %s must be required in cap.services.audit.schemas.%s", rel, side, field, spec.schema)
			}
			if records[side].optional[field] && (required || !nullable) {
				c.rulef("access-record-wiring", "%s: storage.records.%s.optional field %s must be nullable and not required in cap.services.audit.schemas.%s", rel, side, field, spec.schema)
			}
		}
		for _, field := range sortedKeysOf(schemaFields) {
			if !fields[field] {
				c.rulef("access-record-wiring", "%s: cap.services.audit.schemas.%s declares field %s not present in storage.records.%s", rel, spec.schema, field, side)
			}
		}

		q := accessAuditQuery(queryDoc, spec.localQueryID)
		if q == nil {
			c.rulef("access-record-wiring", "%s: audit insert query %s is missing", rel, spec.queryID)
			continue
		}
		params := map[string]bool{}
		for _, raw := range asList(q["params"]) {
			param, _ := asMap(raw)
			params[stringValue(param["id"])] = true
		}
		for _, field := range sortedKeys(fields) {
			if !params[field] {
				c.rulef("access-record-wiring", "%s: audit insert query %s has no param %s for storage.records.%s field", rel, spec.queryID, field, side)
			}
		}
		for _, name := range sortedKeys(params) {
			if !fields[name] && name != "ctx" && name != "id" {
				c.rulef("access-record-wiring", "%s: audit insert query %s param %s is not a storage.records.%s field", rel, spec.queryID, name, side)
			}
		}
		columns := map[string]bool{}
		for _, raw := range asList(q["tables"]) {
			table, _ := asMap(raw)
			for _, rawCol := range asList(table["columns"]) {
				if name, _ := rawCol.(string); name != "" {
					columns[name] = true
				}
			}
		}
		for _, field := range sortedKeys(fields) {
			if !columns[field] {
				c.rulef("access-record-wiring", "%s: audit insert query %s tables[].columns has no %s for storage.records.%s field", rel, spec.queryID, field, side)
			}
		}
		for _, name := range sortedKeys(columns) {
			if !fields[name] && name != "id" {
				c.rulef("access-record-wiring", "%s: audit insert query %s tables[].columns has column %s not in storage.records.%s", rel, spec.queryID, name, side)
			}
		}

		step := accessAuditWriteStep(svcDoc, spec.service, spec.queryID)
		if step == nil {
			c.rulef("access-record-wiring", "%s: service step writing %s is missing", rel, spec.queryID)
			continue
		}
		inputs := map[string]string{}
		for _, raw := range asList(step["input"]) {
			item, _ := asMap(raw)
			inputs[stringValue(item["id"])] = stringValue(item["value"])
		}
		for _, field := range sortedKeys(fields) {
			value, ok := inputs[field]
			if !ok {
				c.rulef("access-record-wiring", "%s: audit write step input has no assignment for storage.records.%s field %s", rel, side, field)
				continue
			}
			if spec.serverInjected[field] {
				if value == "" {
					c.rulef("access-record-wiring", "%s: audit write step input assignment for storage.records.%s field %s is empty", rel, side, field)
				}
				continue
			}
			if !strings.Contains(value, spec.valuePrefix+field) {
				c.rulef("access-record-wiring", "%s: audit write step input for storage.records.%s field %s must reference %s%s, got %s", rel, side, field, spec.valuePrefix, field, value)
			}
		}
		for _, name := range sortedKeysOf(inputs) {
			if !fields[name] && name != "id" {
				c.rulef("access-record-wiring", "%s: audit write step input %s is not a storage.records.%s field", rel, name, side)
			}
		}
	}
}

// checkAccessRecordScenarios 校验 storage.records 字段到表场景与前端上报协议场景的字段覆盖一致性。
func (c *Checker) checkAccessRecordScenarios(rel string, records accessRecordsBySide) {
	tableFiles := glob(c.root, "contracts/scenarios/tables/*.yaml")
	if len(tableFiles) == 0 {
		return
	}
	found := map[string]int{}
	for _, file := range tableFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileRel := relPath(c.root, file)
		for i, raw := range asList(doc["scenarios"]) {
			sc, _ := asMap(raw)
			if stringValue(sc["dimension"]) != "positive" {
				continue
			}
			queryID := stringValue(sc["query"])
			for _, side := range accessRecordSideOrder {
				if queryID != accessRecordWirings[side].queryID {
					continue
				}
				found[side]++
				where := fmt.Sprintf("%s.scenarios[%d]", fileRel, i)
				fields := accessRecordFieldSet(records[side])
				input, _ := asMap(sc["input"])
				for _, field := range sortedKeys(fields) {
					if _, ok := input[field]; !ok {
						c.rulef("access-record-scenario", "%s: input is missing storage.records.%s field %s", where, side, field)
					}
				}
				expect, _ := asMap(sc["expect"])
				db, _ := asMap(expect["db"])
				rows := accessAddedRows(db)
				for _, field := range sortedKeys(fields) {
					covered := false
					for _, row := range rows {
						if _, ok := row[field]; ok {
							covered = true
							break
						}
					}
					if !covered {
						c.rulef("access-record-scenario", "%s: expect.db.added has no storage.records.%s field %s", where, side, field)
					}
				}
			}
		}
	}
	for _, side := range accessRecordSideOrder {
		if found[side] == 0 {
			c.rulef("access-record-scenario", "%s: no positive table scenario covers %s", rel, accessRecordWirings[side].queryID)
		}
	}

	protocolFiles := glob(c.root, "contracts/scenarios/protocols/http/*.yaml")
	if len(protocolFiles) == 0 {
		return
	}
	const reportOperation = "cap.protocols.http.audit.paths.admin.v1.audit/report.post"
	matched := 0
	frontend := records["frontend"]
	for _, file := range protocolFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileRel := relPath(c.root, file)
		for i, raw := range asList(doc["scenarios"]) {
			sc, _ := asMap(raw)
			for j, rawStep := range asList(sc["steps"]) {
				step, _ := asMap(rawStep)
				if stringValue(step["operation"]) != reportOperation || stringValue(step["dimension"]) != "positive" {
					continue
				}
				matched++
				where := fmt.Sprintf("%s.scenarios[%d].steps[%d]", fileRel, i, j)
				when, _ := asMap(step["when"])
				body, _ := asMap(when["body"])
				fields := accessRecordFieldSet(frontend)
				for _, field := range sortedKeys(fields) {
					if accessRecordWirings["frontend"].serverInjected[field] {
						continue
					}
					if _, ok := body[field]; !ok {
						c.rulef("access-record-scenario", "%s: when.body is missing storage.records.frontend field %s", where, field)
					}
				}
				then, _ := asMap(step["then"])
				db, _ := asMap(then["db"])
				rows := accessAddedRows(db)
				for _, field := range sortedKeys(fields) {
					covered := false
					for _, row := range rows {
						if _, ok := row[field]; ok {
							covered = true
							break
						}
					}
					if !covered {
						c.rulef("access-record-scenario", "%s: expect.db.added has no storage.records.frontend field %s", where, field)
					}
				}
			}
		}
	}
	if matched == 0 {
		c.rulef("access-record-scenario", "%s: no positive protocol scenario covers %s", rel, reportOperation)
	}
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

// loadAccessProtocols 解析全部 HTTP protocol operation（operation ID → 方法/服务）。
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
							method:  strings.ToLower(method),
							service: stringValue(op["service"]),
						}
					}
				}
			}
		}
	}
	return ops
}

// checkAccessAudits 解析并校验 audits.backend / audits.frontend（API/protocol 级绑定）。
func (c *Checker) checkAccessAudits(rel string, doc map[string]any, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, topics map[string]*topicInfo, protocolOps map[string]accessProtocolOp, tables map[string]int, recordDefs map[string]any) []accessAudit {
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
	seenIDs := map[string]string{}
	seenBackendProtocols := map[string]string{}
	seenFrontendActions := map[string]string{}
	decode := func(list string, i int, raw any, backend bool) (accessAudit, string) {
		where := fmt.Sprintf("audits.%s[%d]", list, i)
		item, _ := asMap(raw)
		allowed := map[string]bool{"id": true, "event": true, "table": true, "record": true}
		if backend {
			allowed["protocol"] = true
		} else {
			allowed["action"] = true
		}
		for key := range item {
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
		audit.table = c.accessAuditString(rel, where, "table", item["table"])
		audit.record = c.accessAuditString(rel, where, "record", item["record"])
		expectedRecord := "frontend"
		if backend {
			expectedRecord = "backend"
		}
		if audit.record != expectedRecord {
			c.rulef("access-audit", "%s: %s.record %q must reference storage.records.%s for a %s audit", rel, where, audit.record, expectedRecord, expectedRecord)
		} else if _, exists := recordDefs[audit.record]; !exists {
			c.rulef("access-audit", "%s: %s.record %q is not declared in storage.records", rel, where, audit.record)
		}
		if backend {
			audit.protocol = c.accessAuditString(rel, where, "protocol", item["protocol"])
			if audit.table != "" && audit.table != "audit_backend_log" {
				c.rulef("access-audit", "%s: %s.table %q must be audit_backend_log for a backend audit", rel, where, audit.table)
			}
		} else {
			audit.action = c.accessAuditString(rel, where, "action", item["action"])
			if audit.table != "" && audit.table != "audit_frontend_log" {
				c.rulef("access-audit", "%s: %s.table %q must be audit_frontend_log for a frontend audit", rel, where, audit.table)
			}
		}
		if audit.table != "" {
			if _, exists := tables[audit.table]; !exists {
				c.rulef("access-audit-storage", "%s: %s.table %q is not declared in storage.tables", rel, where, audit.table)
			}
		}
		return audit, where
	}
	for i, raw := range asList(auditsMap["backend"]) {
		audit, where := decode("backend", i, raw, true)
		if audit.protocol != "" {
			if prev, exists := seenBackendProtocols[audit.protocol]; exists {
				c.rulef("access-audit", "%s: %s.protocol %q is already used by %s", rel, where, audit.protocol, prev)
			} else {
				seenBackendProtocols[audit.protocol] = where
			}
		}
		c.checkAccessBackendAudit(rel, where, audit, queueIDs, queuePayloads, protocolOps)
		audits = append(audits, audit)
	}
	for i, raw := range asList(auditsMap["frontend"]) {
		audit, where := decode("frontend", i, raw, false)
		if audit.action != "" {
			if prev, exists := seenFrontendActions[audit.action]; exists {
				c.rulef("access-audit", "%s: %s.action %q is already used by %s", rel, where, audit.action, prev)
			} else {
				seenFrontendActions[audit.action] = where
			}
		}
		c.checkAccessFrontendAudit(rel, where, audit, topics)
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

// checkAccessBackendAudit 校验 backend：绑定已声明的非 GET HTTP operation，event 是审计 sink 队列。
func (c *Checker) checkAccessBackendAudit(rel, where string, audit accessAudit, queueIDs map[string]bool, queuePayloads map[string]map[string]accessPayloadField, protocolOps map[string]accessProtocolOp) {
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

// checkAccessFrontendAudit 校验 frontend：event 为 topic，action 为广播该 topic 的页面动作 step。
func (c *Checker) checkAccessFrontendAudit(rel, where string, audit accessAudit, topics map[string]*topicInfo) {
	if !match(accessTopicIDPattern, audit.event) {
		c.rulef("access-audit", "%s: %s: frontend event %q must reference a feature.topics.broadcasts.* topic", rel, where, audit.event)
	} else if _, ok := topics[strings.TrimPrefix(audit.event, "feature.topics.broadcasts.")]; !ok {
		c.rulef("access-audit", "%s: %s: frontend event %q is not a declared feature.topics.broadcasts topic", rel, where, audit.event)
	}
	if audit.action == "" {
		c.rulef("access-audit", "%s: %s: frontend action must be a page action step ID", rel, where)
		return
	}
	c.checkAccessFrontendAction(rel, where, audit.event, audit.action)
}

// checkAccessFrontendAction 校验 page action step 引用存在，且是广播 event topic 的 broadcasts step。
func (c *Checker) checkAccessFrontendAction(rel, where, event, ref string) {
	pageID, actionName, stepID, ok := contractid.SplitPageActionStepID(ref)
	if !ok {
		c.rulef("access-audit", "%s: %s: frontend action %q must be a page action step ID (feature.pages.<page>.actions.<action>.steps.<step>)", rel, where, ref)
		return
	}
	page := c.loadPageIndex()[pageID]
	if page == nil {
		c.rulef("access-audit", "%s: %s: frontend action %q references unknown page %s", rel, where, ref, pageID)
		return
	}
	action, ok := page.Actions[actionName]
	if !ok {
		c.rulef("access-audit", "%s: %s: frontend action %q references unknown action %s", rel, where, ref, actionName)
		return
	}
	step := pageActionStep(action, stepID)
	if step == nil {
		c.rulef("access-audit", "%s: %s: frontend action %q references unknown step %s", rel, where, ref, stepID)
		return
	}
	if step.Kind != "broadcasts" || step.Broadcast != event {
		c.rulef("access-audit", "%s: %s: frontend action %q must be a broadcasts step for %s", rel, where, ref, event)
	}
}

// checkAccessCoverage 校验所有非 GET HTTP operation 被 backend protocol 覆盖（audit report service 除外）。
func (c *Checker) checkAccessCoverage(rel string, audits []accessAudit, protocolOps map[string]accessProtocolOp) {
	covered := map[string]bool{}
	for _, audit := range audits {
		if audit.backend {
			covered[audit.protocol] = true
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
		if op.service == accessAuditReportService && op.method == "post" {
			continue
		}
		if !covered[id] {
			c.rulef("access-coverage", "%s: %s HTTP operation %s service %s has no audits.backend coverage", rel, strings.ToUpper(op.method), id, op.service)
		}
	}
}

// checkAccessAuditPolicy 校验 audits 中间件与负向验收。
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
		if idxPermission, ok := order["permission"]; ok && order["audits"] >= idxPermission {
			c.rulef("access-audit-policy", "%s: audits middleware must run before permission", rel)
		}
		for _, token := range []string{"platform.access.audits", "cap.queues.queues.audit_event", "成功", "失败", "anonymous", "access_log", "不影响"} {
			if !strings.Contains(description, token) {
				c.rulef("access-audit-policy", "%s: audits middleware description must contain %q", rel, token)
			}
		}
	}
	c.checkAuditFailureQuality(rel)
}

// loadAccessTableColumns 收集 data.tables 物理表的列（类型/可空），供 storage.records 对账。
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

// checkAccessStorageColumns 校验 storage.tables 的物理表存在，且 records 的 backend/frontend 字段分别与各自审计表的列自洽。
func (c *Checker) checkAccessStorageColumns(rel string, storage map[string]any, records accessRecordsBySide, tableColumns map[string]map[string]accessColumn) {
	for _, side := range accessRecordSideOrder {
		table := accessRecordSideTable[side]
		cols, ok := tableColumns[table]
		if !ok {
			c.rulef("access-audit-storage", "%s: storage.records.%s requires declared table %s", rel, side, table)
			continue
		}
		rec := records[side]
		classified := map[string]bool{}
		for _, field := range sortedKeys(rec.required) {
			classified[field] = true
			col, ok := cols[field]
			if !ok {
				c.rulef("access-audit-storage", "%s: storage.records.%s.required field %s is not a column of %s", rel, side, field, table)
				continue
			}
			if col.nullable {
				c.rulef("access-audit-storage", "%s: storage.records.%s.required field %s must map to a non-null column of %s", rel, side, field, table)
			}
		}
		for _, field := range sortedKeys(rec.optional) {
			classified[field] = true
			col, ok := cols[field]
			if !ok {
				c.rulef("access-audit-storage", "%s: storage.records.%s.optional field %s is not a column of %s", rel, side, field, table)
				continue
			}
			if !col.nullable {
				c.rulef("access-audit-storage", "%s: storage.records.%s.optional field %s must map to a nullable column of %s", rel, side, field, table)
			}
		}
		for _, field := range sortedKeys(rec.forbidden) {
			if _, ok := cols[field]; ok {
				c.rulef("access-audit-storage", "%s: storage.records.%s.forbidden field %s must not be a column of %s", rel, side, field, table)
			}
		}
		for _, field := range sortedKeysOf(cols) {
			if !classified[field] {
				c.rulef("audit-policy", "%s: storage.records.%s is missing column %s", rel, side, field)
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

// parseAccessRecords 解析 storage.records.backend/frontend 各自的 required/optional/forbidden 集合。
func (c *Checker) parseAccessRecords(rel string, storage map[string]any) accessRecordsBySide {
	out := accessRecordsBySide{}
	records, ok := asMap(storage["records"])
	if !ok {
		return out
	}
	for key := range records {
		switch key {
		case "backend", "frontend":
		default:
			c.rulef("schema.unknown-field", "%s: storage.records has unknown field %s", rel, key)
		}
	}
	for _, side := range accessRecordSideOrder {
		rec := accessRecords{required: map[string]bool{}, optional: map[string]bool{}, forbidden: map[string]bool{}}
		raw, exists := records[side]
		if !exists {
			c.rulef("audit-policy", "%s: storage.records is missing %s", rel, side)
			out[side] = rec
			continue
		}
		group, ok := asMap(raw)
		if !ok {
			out[side] = rec
			continue
		}
		for key := range group {
			switch key {
			case "required", "optional", "forbidden":
			default:
				c.rulef("schema.unknown-field", "%s: storage.records.%s has unknown field %s", rel, side, key)
			}
		}
		for _, rawName := range asList(group["required"]) {
			if name, _ := rawName.(string); name != "" {
				rec.required[name] = true
			}
		}
		for _, rawName := range asList(group["optional"]) {
			if name, _ := rawName.(string); name != "" {
				rec.optional[name] = true
			}
		}
		for _, rawName := range asList(group["forbidden"]) {
			if name, _ := rawName.(string); name != "" {
				rec.forbidden[name] = true
			}
		}
		out[side] = rec
	}
	return out
}

// checkAccessRecords 校验 storage.records 两端的 required/optional/forbidden 约束。
func (c *Checker) checkAccessRecords(rel string, records accessRecordsBySide) {
	for _, side := range accessRecordSideOrder {
		rec := records[side]
		prefix := "storage.records." + side
		for _, name := range sortedKeys(rec.optional) {
			if rec.required[name] {
				c.rulef("audit-policy", "%s: %s.optional field %s must not duplicate required", rel, prefix, name)
			}
			if rec.forbidden[name] {
				c.rulef("audit-policy", "%s: %s.optional field %s must not be forbidden", rel, prefix, name)
			}
		}
		for _, name := range sortedKeys(rec.forbidden) {
			if rec.required[name] {
				c.rulef("audit-policy", "%s: %s.required field %s must not be forbidden", rel, prefix, name)
			}
		}
		for _, name := range accessRequiredRecordFields[side] {
			if !rec.required[name] {
				c.rulef("audit-policy", "%s: %s.required is missing %s", rel, prefix, name)
			}
		}
		for _, name := range accessForbiddenRecordFields[side] {
			if !rec.forbidden[name] {
				c.rulef("audit-policy", "%s: %s.forbidden must include %s", rel, prefix, name)
			}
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
			c.rulef("access-limit", "%s: limits[%d].kind %q must be one of global/ip/account/device", rel, i, kind)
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

// checkAccessAuths 校验 auths 与 cap.http_route.auth 的双向一致：
// auths.http 必须精确等于所有 auth=Bearer 的 HTTP operation；当前仅实现 http。
func (c *Checker) checkAccessAuths(rel string, doc map[string]any, protocolOps map[string]accessProtocolOp) {
	raw, ok := asMap(doc["auths"])
	if !ok {
		c.rulef("access-auth", "%s: auths must be a protocol → operation list map", rel)
		return
	}
	for key := range raw {
		if key != "http" {
			c.rulef("access-auth", "%s: auths.%s has no implemented route auth source; only auths.http is supported", rel, key)
		}
	}
	if c.httpRoutes == nil {
		c.rulef("access-auth", "%s: auths requires cap.http_route policies to be loaded", rel)
		return
	}
	httpAuths, ok := asList2(raw["http"])
	if !ok {
		c.rulef("access-auth", "%s: auths.http must be a list of HTTP operation ids", rel)
		return
	}
	expected := map[string]bool{}
	for id := range protocolOps {
		if !strings.HasPrefix(id, "cap.protocols.http.") {
			continue
		}
		if policy, ok := c.httpRoutePolicyForOperationID(id); ok && policy.Auth == "Bearer" {
			expected[id] = true
		}
	}
	seen := map[string]bool{}
	for i, rawID := range httpAuths {
		id, _ := rawID.(string)
		where := fmt.Sprintf("auths.http[%d]", i)
		if id == "" || !strings.HasPrefix(id, "cap.protocols.http.") || !match(accessProtocolOpPattern, id) {
			c.rulef("access-auth", "%s: %s %q must be a declared HTTP operation id", rel, where, id)
			continue
		}
		if seen[id] {
			c.rulef("access-auth", "%s: duplicate auths.http operation %s", rel, id)
			continue
		}
		seen[id] = true
		if _, exists := protocolOps[id]; !exists {
			c.rulef("access-auth", "%s: %s %q is not a declared HTTP operation", rel, where, id)
			continue
		}
		policy, hasPolicy := c.httpRoutePolicyForOperationID(id)
		if !hasPolicy {
			c.rulef("access-auth", "%s: %s %q has no cap.http_route policy", rel, where, id)
			continue
		}
		if policy.Auth != "Bearer" {
			c.rulef("access-auth", "%s: %s %q is listed in auths.http but cap.http_route auth=%q", rel, where, id, policy.Auth)
		}
	}
	missing := make([]string, 0)
	for id := range expected {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	sort.Strings(missing)
	for _, id := range missing {
		c.rulef("access-auth", "%s: cap.http_route auth=Bearer operation %s is missing from auths.http", rel, id)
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
