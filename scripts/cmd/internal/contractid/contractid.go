// Package contractid 统一实现契约实例项 ID 的“本地名 → 全限定 ID”派生。
// 严格规则：fileID + YAML 字段名序列 + 项 id；不得使用缩写、别名或大小写派生。
package contractid

import "strings"

var httpMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true,
	"head": true, "options": true,
}

// PrefixID 在本地 ID 前加前缀；已经带前缀的 ID 原样返回，保证幂等。
func PrefixID(prefix, id string) string {
	if id == "" || strings.HasPrefix(id, prefix) {
		return id
	}
	return prefix + id
}

// PathID 按“文件头 ID + 各级 YAML 字段 + 终点局部 ID”拼接全限定 ID。
// 中间段允许 HTTP 路径这类包含 / 或 {} 的字段名，不做转义。
func PathID(fileID string, parts ...string) string {
	out := fileID
	for _, part := range parts {
		if part == "" {
			continue
		}
		if out == "" {
			out = part
			continue
		}
		out += "." + part
	}
	return out
}

// TableColumnID 是表列 ID：<table>.columns.<column>。
func TableColumnID(tableID, column string) string { return PathID(tableID, "columns", column) }

// TableConstraintID 是表约束 ID：<table>.constraints.<id>。
func TableConstraintID(tableID, id string) string { return PathID(tableID, "constraints", id) }

// TableIndexID 是表索引 ID：<table>.indexes.<id>。
func TableIndexID(tableID, id string) string { return PathID(tableID, "indexes", id) }

// TablePKID 是表主键索引 ID：<table>.indexes.pk。
func TablePKID(tableID string) string { return PathID(tableID, "indexes", "pk") }

// QueryItemID 是查询项 ID：<file>.queries.<id>。
func QueryItemID(fileID, item string) string { return PathID(fileID, "queries", item) }

// ServiceID 是服务项 ID：<file>.services.<id>。
func ServiceID(fileID, service string) string { return PathID(fileID, "services", service) }

// ServiceStepID 是服务步骤 ID：<file>.services.<service>.steps.<step>。
func ServiceStepID(fileID, service, step string) string {
	return PathID(ServiceID(fileID, service), "steps", step)
}

// QueueID 是队列 ID：cap.queues.queues.<id>。
func QueueID(queue string) string {
	if strings.HasPrefix(queue, "cap.queues.queues.") {
		return queue
	}
	return PathID("cap.queues", "queues", queue)
}

// QueueConsumerID 是消费项 ID：cap.queues.queues.<queue>.consumers.<id>。
func QueueConsumerID(queue, consumer string) string {
	return PathID(QueueID(queue), "consumers", consumer)
}

// CronID 是定时任务 ID：cap.crons.crons.<id>。
func CronID(cron string) string {
	if strings.HasPrefix(cron, "cap.crons.crons.") {
		return cron
	}
	return PathID("cap.crons", "crons", cron)
}

// HTTPOperationID 是 HTTP operation ID：<file>.paths.<client>.<version>.<业务路径>.<method>。
func HTTPOperationID(fileID, client, version, business, method string) string {
	return PathID(fileID, "paths", client, version, business, method)
}

// ForEachHTTPOperation 遍历 cap.protocols.http 源契约的 paths.<client>.<version>.<业务路径>.<method>。
func ForEachHTTPOperation(paths map[string]any, fn func(client, version, business, method string, op map[string]any)) {
	for client, rawVersions := range paths {
		versions, _ := rawVersions.(map[string]any)
		for version, rawBusinesses := range versions {
			businesses, _ := rawBusinesses.(map[string]any)
			for business, rawMethods := range businesses {
				methods, _ := rawMethods.(map[string]any)
				for method, rawOp := range methods {
					if !httpMethods[method] {
						continue
					}
					op, _ := rawOp.(map[string]any)
					if op == nil {
						continue
					}
					fn(client, version, business, method, op)
				}
			}
		}
	}
}

// FlowRuleID 是流程规则 ID：feature.flows.<stem>.rules.<id>。
func FlowRuleID(stem, id string) string {
	if stem == "" {
		return id
	}
	return PathID(PathID("feature.flows", stem), "rules", id)
}

// FlowOperationID 是流程 operation ID：feature.flows.<stem>.operations.<id>。
func FlowOperationID(stem, id string) string {
	if stem == "" {
		return id
	}
	return PathID(PathID("feature.flows", stem), "operations", id)
}

// EntityFieldID 是实体字段 ID：<entity>.fields.<id>。
func EntityFieldID(entityID, field string) string { return PathID(entityID, "fields", field) }

// EntityValidationID 是实体校验 ID：<entity>.validation.<id>。
func EntityValidationID(entityID, id string) string { return PathID(entityID, "validation", id) }

// EnumID 是枚举 ID：data.enums.<file>.enums.<id>。
func EnumID(fileID, enum string) string { return PathID(fileID, "enums", enum) }

// ErrorFileID 是错误文件 ID：platform.errors.<module>。
func ErrorFileID(module string) string { return PathID("platform.errors", module) }

// ErrorID 是错误码全限定 ID：platform.errors.<module>.errors.<CODE>。
func ErrorID(module, code string) string { return PathID("platform.errors", module, "errors", code) }

// PermissionID 是权限 ID：platform.rbac.permissions.<id>。
func PermissionID(id string) string {
	return PathID("platform.rbac", "permissions", id)
}

// RouteID 是路由 ID：feature.routes.<client>.<id>。
func RouteID(client, id string) string { return PathID("feature.routes", client, id) }

// ScenarioID 是验收场景 ID：<file>.scenarios.<id>。
func ScenarioID(fileID, id string) string { return PathID(fileID, "scenarios", id) }

// StorageTableID 是 storage 表条目 ID：data.storage.tables.<engine>.<database>.<id>。
func StorageTableID(engine, database, id string) string {
	return PathID("data.storage", "tables", engine, database, id)
}

// StorageCacheID 是 storage 缓存条目 ID：data.storage.caches.<engine>.<id>。
func StorageCacheID(engine, id string) string { return PathID("data.storage", "caches", engine, id) }

// SplitTableColumn 拆 data.tables.<table>.columns.<column>。
func SplitTableColumn(ref string) (table, column string, ok bool) {
	table, column, ok = splitRef(ref, "data.tables.", ".columns.")
	return table, column, ok
}

// SplitTableConstraint 拆 data.tables.<table>.constraints.<id>。
func SplitTableConstraint(ref string) (table, id string, ok bool) {
	return splitRef(ref, "data.tables.", ".constraints.")
}

// SplitTableIndex 拆 data.tables.<table>.indexes.<id>。
func SplitTableIndex(ref string) (table, id string, ok bool) {
	return splitRef(ref, "data.tables.", ".indexes.")
}

// SplitEntityField 拆 data.entities.<entity>.fields.<id>。
func SplitEntityField(ref string) (entity, field string, ok bool) {
	return splitRef(ref, "data.entities.", ".fields.")
}

// SplitEntityValidation 拆 data.entities.<entity>.validation.<id>。
func SplitEntityValidation(ref string) (entity, id string, ok bool) {
	return splitRef(ref, "data.entities.", ".validation.")
}

// ServiceSchemaID 校验并返回 cap.services.<file>.schemas.<Name> 全限定 ID。
func ServiceSchemaID(ref string) (string, bool) {
	if _, _, ok := SplitServiceSchema(ref); !ok {
		return "", false
	}
	return ref, true
}

// SplitServiceSchema 拆 cap.services.<file>.schemas.<Name>，返回文件 ID 与 schema 名。
func SplitServiceSchema(ref string) (fileID, name string, ok bool) {
	if !strings.HasPrefix(ref, "cap.services.") {
		return "", "", false
	}
	rest := strings.TrimPrefix(ref, "cap.services.")
	parts := strings.Split(rest, ".schemas.")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.Contains(parts[1], ".") {
		return "", "", false
	}
	return "cap.services." + parts[0], parts[1], true
}

// SplitServiceStep 拆 cap.services.<file>.services.<service>.steps.<step>。
func SplitServiceStep(ref string) (fileID, service, step string, ok bool) {
	if !strings.HasPrefix(ref, "cap.services.") {
		return "", "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(ref, "cap.services."), ".")
	if len(parts) != 5 || parts[0] == "" || parts[1] != "services" || parts[2] == "" || parts[3] != "steps" || parts[4] == "" {
		return "", "", "", false
	}
	return "cap.services." + parts[0], parts[2], parts[4], true
}

// SplitServiceStepValue 拆 step 引用：step.<id>.<path> 或
// cap.services.<file>.services.<service>.steps.<step>.output.<path>。
// 返回的 service 为空表示旧式 step.<id>.<path>。
func SplitServiceStepValue(expr string) (service, step, path string, ok bool) {
	if strings.HasPrefix(expr, "step.") {
		step, path, ok = SplitStepField(expr)
		return "", step, path, ok
	}
	rest, found := strings.CutPrefix(expr, "cap.services.")
	if !found {
		return "", "", "", false
	}
	beforeOutput, output, found := strings.Cut(rest, ".output.")
	if !found || beforeOutput == "" || output == "" {
		return "", "", "", false
	}
	parts := strings.Split(beforeOutput, ".")
	if len(parts) != 5 || parts[0] == "" || parts[1] != "services" || parts[2] == "" || parts[3] != "steps" || parts[4] == "" {
		return "", "", "", false
	}
	return "cap.services." + parts[0] + ".services." + parts[2], parts[4], output, true
}

// SplitStepField 拆分旧式 step.<id>.<path> 为 id 与 path。
func SplitStepField(field string) (step, path string, ok bool) {
	parts := strings.SplitN(field, ".", 3)
	if len(parts) != 3 || parts[0] != "step" || parts[1] == "" || parts[2] == "" {
		return "", "", false
	}
	return parts[1], parts[2], true
}

// SplitLifecycle 拆 cap.lifecycles.<file>[.<action>]，返回生命周期文件 ID 与剩余动作。
func SplitLifecycle(ref string) (lifecycleID, action string, ok bool) {
	if !strings.HasPrefix(ref, "cap.lifecycles.") {
		return "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(ref, "cap.lifecycles."), ".")
	if len(parts) < 1 || parts[0] == "" {
		return "", "", false
	}
	return "cap.lifecycles." + parts[0], strings.Join(parts[1:], "."), true
}

// SplitFlowRule 拆 feature.flows.<flow>.rules.<id>。
func SplitFlowRule(ref string) (flow, id string, ok bool) {
	flow, id, ok = splitRef(ref, "feature.flows.", ".rules.")
	return flow, id, ok
}

// SplitFlowOperation 拆 feature.flows.<flow>.operations.<id>。
func SplitFlowOperation(ref string) (flow, id string, ok bool) {
	return splitRef(ref, "feature.flows.", ".operations.")
}

// SplitHTTPOperation 拆 cap.protocols.http.<file>.paths.<client>.<version>.<业务路径>.<method>。
func SplitHTTPOperation(ref string) (fileID, client, version, business, method string, ok bool) {
	if !strings.HasPrefix(ref, "cap.protocols.http.") {
		return "", "", "", "", "", false
	}
	rest := strings.TrimPrefix(ref, "cap.protocols.http.")
	fileID, tail, found := strings.Cut(rest, ".paths.")
	if !found || fileID == "" || tail == "" {
		return "", "", "", "", "", false
	}
	parts := strings.Split(tail, ".")
	if len(parts) != 4 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", "", "", false
	}
	client, version, business, method = parts[0], parts[1], parts[2], parts[3]
	if !httpMethods[method] {
		return "", "", "", "", "", false
	}
	return "cap.protocols.http." + fileID, client, version, business, method, true
}

// SplitStorageTable 拆 data.storage.tables.<engine>.<database>.<id>。
func SplitStorageTable(ref string) (engine, database, id string, ok bool) {
	const prefix = "data.storage.tables."
	if !strings.HasPrefix(ref, prefix) {
		return "", "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(ref, prefix), ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// SplitStorageCache 拆 data.storage.caches.<engine>.<id>。
func SplitStorageCache(ref string) (engine, id string, ok bool) {
	return splitStorageRef(ref, "data.storage.caches.")
}

func splitStorageRef(ref, prefix string) (engine, id string, ok bool) {
	if !strings.HasPrefix(ref, prefix) {
		return "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(ref, prefix), ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.Contains(parts[1], ".") {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// SplitEnum 拆 data.enums.<file>.enums.<id>。
func SplitEnum(ref string) (fileID, id string, ok bool) {
	return splitRef(ref, "data.enums.", ".enums.")
}

// SplitError 拆 platform.errors.<module>.errors.<CODE>；返回模块与 code。
func SplitError(ref string) (module, code string, ok bool) {
	rest, found := strings.CutPrefix(ref, "platform.errors.")
	if !found || rest == "" {
		return "", "", false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] != "errors" || parts[2] == "" {
		return "", "", false
	}
	return parts[0], parts[2], true
}

// SplitQueryItem 拆 data.queries.<file>.queries.<id>。
func SplitQueryItem(ref string) (fileID, id string, ok bool) {
	return splitRef(ref, "data.queries.", ".queries.")
}

func splitRef(ref, prefix, marker string) (left, right string, ok bool) {
	if !strings.HasPrefix(ref, prefix) {
		return "", "", false
	}
	parts := strings.Split(strings.TrimPrefix(ref, prefix), marker)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.Contains(parts[1], ".") {
		return "", "", false
	}
	return leftOf(prefix, parts[0]), parts[1], true
}

func leftOf(prefix, name string) string {
	return strings.TrimSuffix(prefix, ".") + "." + name
}

// NormalizeQueuesDoc 原地补齐 cap.queues.queues 队列与消费项的全限定 ID。
func NormalizeQueuesDoc(doc map[string]any) {
	for _, item := range asList(doc["queues"]) {
		node, _ := item.(map[string]any)
		if node == nil {
			continue
		}
		queueID, _ := node["id"].(string)
		if queueID == "" {
			continue
		}
		queueName := strings.TrimPrefix(queueID, "cap.queues.queues.")
		node["name"] = queueName
		node["id"] = QueueID(queueName)
		for _, rawConsumer := range asList(node["consumers"]) {
			consumer, _ := rawConsumer.(map[string]any)
			if consumer == nil {
				continue
			}
			consumerID, _ := consumer["id"].(string)
			if consumerID == "" {
				continue
			}
			consumerName := strings.TrimPrefix(consumerID, "cap.queues.queues."+queueName+".consumers.")
			consumer["name"] = consumerName
			consumer["id"] = QueueConsumerID(queueName, consumerName)
		}
	}
}

// NormalizeHTTPDoc 原地把 HTTP operation 的全限定 ID 补进 id。
func NormalizeHTTPDoc(doc map[string]any) {
	fileID, _ := doc["id"].(string)
	paths, _ := doc["paths"].(map[string]any)
	ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
		if contract, _ := op["contract"].(map[string]any); contract != nil {
			if _, ok := contract["id"].(string); ok {
				return
			}
		}
		op["id"] = HTTPOperationID(fileID, client, version, business, method)
	})
}

// NormalizeFlowRules 原地把 flow 规则的 name 派生为全限定 ID。
func NormalizeFlowRules(doc map[string]any, stem string) {
	for _, item := range asList(doc["rules"]) {
		node, _ := item.(map[string]any)
		if node == nil {
			continue
		}
		if id, _ := node["id"].(string); id != "" {
			node["name"] = id
			node["id"] = FlowRuleID(stem, id)
		}
	}
}

func asList(raw any) []any {
	items, _ := raw.([]any)
	return items
}

// TopicBroadcastID 是页面广播 topic 全限定 ID：feature.topics.broadcasts.<id>。
func TopicBroadcastID(topic string) string {
	return PathID("feature.topics", "broadcasts", topic)
}

// SplitFlowStepID 拆 feature.flows.<stem>.operations.<op>.steps.<step>。
func SplitFlowStepID(ref string) (flowID, operation, step string, ok bool) {
	rest, ok := strings.CutPrefix(ref, "feature.flows.")
	if !ok {
		return "", "", "", false
	}
	flow, tail, ok := strings.Cut(rest, ".operations.")
	if !ok || flow == "" {
		return "", "", "", false
	}
	op, step, ok := strings.Cut(tail, ".steps.")
	if !ok || op == "" || step == "" || strings.Contains(step, ".") {
		return "", "", "", false
	}
	return "feature.flows." + flow, op, step, true
}

// SplitPageActionStepID 拆 feature.pages.<page>.actions.<action>.steps.<step>。
func SplitPageActionStepID(ref string) (pageID, action, step string, ok bool) {
	rest, ok := strings.CutPrefix(ref, "feature.pages.")
	if !ok {
		return "", "", "", false
	}
	page, tail, ok := strings.Cut(rest, ".actions.")
	if !ok || page == "" {
		return "", "", "", false
	}
	act, step, ok := strings.Cut(tail, ".steps.")
	if !ok || act == "" || step == "" || strings.Contains(step, ".") {
		return "", "", "", false
	}
	return "feature.pages." + page, act, step, true
}

// SplitProtocolResponseID 拆操作 ID + .response.<status>。
func SplitProtocolResponseID(ref string) (opID, status string, ok bool) {
	idx := strings.LastIndex(ref, ".response.")
	if idx < 0 {
		return "", "", false
	}
	return ref[:idx], ref[idx+len(".response."):], true
}
