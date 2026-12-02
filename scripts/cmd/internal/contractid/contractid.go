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
	return PathID("feature.flows."+stem, "rules", id)
}

// FlowKindID 是流程 kind ID：feature.flows.<stem>.kinds.<id>。
func FlowKindID(stem, id string) string {
	if stem == "" {
		return id
	}
	return PathID("feature.flows."+stem, "kinds", id)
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

// AnalyticsEventID 是埋点事件 ID：platform.analytics.events.events.<id>。
func AnalyticsEventID(id string) string { return PathID("platform.analytics.events", "events", id) }

// RouteID 是路由 ID：feature.routes.routes.<id>。
func RouteID(id string) string { return PathID("feature.routes", "routes", id) }

// ScenarioID 是验收场景 ID：<file>.scenarios.<id>。
func ScenarioID(fileID, id string) string { return PathID(fileID, "scenarios", id) }

// StorageTableID 是 storage 表条目 ID：data.storage.tables.<engine>.<id>。
func StorageTableID(engine, id string) string { return PathID("data.storage", "tables", engine, id) }

// StorageCacheID 是 storage 缓存条目 ID：data.storage.caches.<engine>.<id>。
func StorageCacheID(engine, id string) string { return PathID("data.storage", "caches", engine, id) }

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
			if id, _ := op["id"].(string); id != "" {
				op["id"] = HTTPOperationID(fileID, path, method)
			}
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
