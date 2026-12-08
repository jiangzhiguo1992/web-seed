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

// EventTopicID 是主题 ID：<file>.topics.<id>。
func EventTopicID(fileID, topic string) string { return PathID(fileID, "topics", topic) }

// EventSubscribeID 是订阅 ID：<file>.topics.<topic>.subscribe.<id>。
func EventSubscribeID(fileID, topic, sub string) string {
	return PathID(EventTopicID(fileID, topic), "subscribe", sub)
}

// EventCronID 是定时任务 ID：<file>.crons.<id>。
func EventCronID(fileID, cron string) string { return PathID(fileID, "crons", cron) }

// EventDispatchID 是命令任务 ID：<file>.dispatches.<id>。
func EventDispatchID(fileID, dispatch string) string { return PathID(fileID, "dispatches", dispatch) }

// HTTPOperationID 是 HTTP operation ID：<file>.paths.<path>.<method>。
func HTTPOperationID(fileID, path, method string) string {
	return PathID(fileID, "paths", path, method)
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

// ErrorID 是错误码 ID：platform.errors.<file>.errors.<id>。
func ErrorID(fileID, id string) string { return PathID(fileID, "errors", id) }

// PermissionID 是权限 ID：platform.security.permissions.permissions.<id>。
func PermissionID(id string) string {
	return PathID("platform.security.permissions", "permissions", id)
}

// RoleID 是角色 ID：platform.security.roles.roles.<id>。
func RoleID(id string) string { return PathID("platform.security.roles", "roles", id) }

// RouteID 是路由 ID：feature.routes.<client>.<id>。
func RouteID(client, id string) string { return PathID("feature.routes", client, id) }

// ScenarioID 是验收场景 ID：<file>.scenarios.<id>。
func ScenarioID(fileID, id string) string { return PathID(fileID, "scenarios", id) }

// StorageTableID 是 storage 表条目 ID：data.storage.tables.<engine>.<id>。
func StorageTableID(engine, id string) string { return PathID("data.storage", "tables", engine, id) }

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

// SplitHTTPOperation 拆 cap.protocols.http.<file>.paths.<path>.<method>。
func SplitHTTPOperation(ref string) (fileID, path, method string, ok bool) {
	if !strings.HasPrefix(ref, "cap.protocols.http.") {
		return "", "", "", false
	}
	rest := strings.TrimPrefix(ref, "cap.protocols.http.")
	fileID, tail, found := strings.Cut(rest, ".paths.")
	if !found || fileID == "" || tail == "" {
		return "", "", "", false
	}
	i := strings.LastIndexByte(tail, '.')
	if i <= 0 || i == len(tail)-1 {
		return "", "", "", false
	}
	path, method = tail[:i], tail[i+1:]
	if !httpMethods[method] {
		return "", "", "", false
	}
	return "cap.protocols.http." + fileID, path, method, true
}

// SplitStorageTable 拆 data.storage.tables.<engine>.<id>。
func SplitStorageTable(ref string) (engine, id string, ok bool) {
	return splitStorageRef(ref, "data.storage.tables.")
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

// SplitError 拆 platform.errors.<file>.errors.<CODE>。
func SplitError(ref string) (fileID, code string, ok bool) {
	return splitRef(ref, "platform.errors.", ".errors.")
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

// NormalizeEventDoc 原地补齐 cap.events 项的全限定 ID。
func NormalizeEventDoc(doc map[string]any) {
	fileID, _ := doc["id"].(string)
	for _, item := range asList(doc["topics"]) {
		node, _ := item.(map[string]any)
		if node == nil {
			continue
		}
		topicID, _ := node["id"].(string)
		if topicID == "" {
			continue
		}
		node["name"] = topicID
		node["id"] = EventTopicID(fileID, topicID)
		for _, sub := range asList(node["subscribe"]) {
			subNode, _ := sub.(map[string]any)
			if subNode == nil {
				continue
			}
			subID, _ := subNode["id"].(string)
			if subID == "" {
				continue
			}
			subNode["name"] = subID
			subNode["id"] = EventSubscribeID(fileID, topicID, subID)
		}
	}
	for _, item := range asList(doc["crons"]) {
		node, _ := item.(map[string]any)
		if node == nil {
			continue
		}
		id, _ := node["id"].(string)
		if id == "" {
			continue
		}
		node["name"] = id
		node["id"] = EventCronID(fileID, id)
	}
	for _, item := range asList(doc["dispatches"]) {
		node, _ := item.(map[string]any)
		if node == nil {
			continue
		}
		id, _ := node["id"].(string)
		if id == "" {
			continue
		}
		node["name"] = id
		node["id"] = EventDispatchID(fileID, id)
	}
}

// NormalizeHTTPDoc 原地把 HTTP operation 的全限定 ID 补进 id。
func NormalizeHTTPDoc(doc map[string]any) {
	fileID, _ := doc["id"].(string)
	paths, _ := doc["paths"].(map[string]any)
	for path, rawPath := range paths {
		pathNode, _ := rawPath.(map[string]any)
		for method, rawOp := range pathNode {
			if !httpMethods[method] {
				continue
			}
			op, _ := rawOp.(map[string]any)
			if op == nil {
				continue
			}
			if contract, _ := op["contract"].(map[string]any); contract != nil {
				if _, ok := contract["id"].(string); ok {
					continue
				}
			}
			op["id"] = HTTPOperationID(fileID, path, method)
		}
	}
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

// FlowStepID 是流程步骤 ID：feature.flows.<stem>.operations.<op>.steps.<step>。
func FlowStepID(flowID, operation, step string) string {
	return PathID(PathID(flowID, "operations", operation), "steps", step)
}

// PageActionID 是页面动作 ID：feature.pages.<page>.actions.<action>。
func PageActionID(pageID, action string) string {
	return PathID(pageID, "actions", action)
}

// PageActionStepID 是页面动作步骤 ID：feature.pages.<page>.actions.<action>.steps.<step>。
func PageActionStepID(pageID, action, step string) string {
	return PathID(PageActionID(pageID, action), "steps", step)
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

// SplitRouteID 拆 feature.routes.<client>.<id>。
func SplitRouteID(ref string) (client, id string, ok bool) {
	rest, ok := strings.CutPrefix(ref, "feature.routes.")
	if !ok {
		return "", "", false
	}
	client, id, ok = strings.Cut(rest, ".")
	if !ok || client == "" || id == "" || strings.Contains(id, ".") {
		return "", "", false
	}
	return client, id, true
}

// SplitProtocolOperationID 拆 cap.protocols.<proto>.<file>.<tail>。
func SplitProtocolOperationID(ref string) (proto, fileID, tail string, ok bool) {
	rest, ok := strings.CutPrefix(ref, "cap.protocols.")
	if !ok {
		return "", "", "", false
	}
	proto, tail, ok = strings.Cut(rest, ".")
	if !ok || proto == "" {
		return "", "", "", false
	}
	file, tail, ok := strings.Cut(tail, ".")
	if !ok || file == "" || tail == "" {
		return "", "", "", false
	}
	return proto, "cap.protocols." + proto + "." + file, tail, true
}

// SplitProtocolResponseID 拆操作 ID + .response.<status>。
func SplitProtocolResponseID(ref string) (opID, status string, ok bool) {
	idx := strings.LastIndex(ref, ".response.")
	if idx < 0 {
		return "", "", false
	}
	return ref[:idx], ref[idx+len(".response."):], true
}
