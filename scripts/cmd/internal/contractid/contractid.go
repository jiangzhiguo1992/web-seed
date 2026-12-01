// Package contractid 统一实现契约实例项 ID 的“本地名 → 全限定 ID”派生。
// 实例 YAML 只写本地名，外部引用仍使用全限定 ID。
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

// EventItemID 把 topic/cron/dispatch/subscribe 的本地 ID 变成 cap.events.<file>.<local>。
func EventItemID(fileID, id string) string {
	if fileID == "" {
		return id
	}
	return PrefixID(fileID+".", id)
}

// HTTPOperationID 把 operation 的本地 ID 变成 cap.protocols.http.<file>.<local>。
func HTTPOperationID(fileID, id string) string {
	if fileID == "" {
		return id
	}
	return PrefixID(fileID+".", id)
}

// FlowRuleID 把规则本地 ID 变成 feature.flows.rules.<file>.<local>。
func FlowRuleID(stem, id string) string {
	if stem == "" {
		return id
	}
	return PrefixID("feature.flows.rules."+stem+".", id)
}

// NormalizeEventDoc 原地补齐 cap.events 项的全限定 ID：ID 由 name 派生。
func NormalizeEventDoc(doc map[string]any) {
	fileID, _ := doc["id"].(string)
	normalizeItems(doc["topics"], fileID, true)
	normalizeItems(doc["crons"], fileID, false)
	normalizeItems(doc["dispatches"], fileID, false)
}

func normalizeItems(raw any, fileID string, nested bool) {
	for _, item := range asList(raw) {
		node, _ := item.(map[string]any)
		if node == nil {
			continue
		}
		if name, _ := node["name"].(string); name != "" {
			node["id"] = EventItemID(fileID, name)
		}
		if nested {
			normalizeItems(node["subscribe"], fileID, false)
		}
	}
}

// NormalizeHTTPDoc 原地把 HTTP operation 的全限定 ID 补进 id；ID 由 name 派生。
func NormalizeHTTPDoc(doc map[string]any) {
	fileID, _ := doc["id"].(string)
	paths, _ := doc["paths"].(map[string]any)
	for _, rawPath := range paths {
		path, _ := rawPath.(map[string]any)
		for method, rawOp := range path {
			if !httpMethods[method] {
				continue
			}
			op, _ := rawOp.(map[string]any)
			if op == nil {
				continue
			}
			if _, ok := op["id"].(string); ok {
				continue
			}
			if contract, _ := op["contract"].(map[string]any); contract != nil {
				if _, ok := contract["id"].(string); ok {
					continue
				}
			}
			if name, _ := op["name"].(string); name != "" {
				op["id"] = HTTPOperationID(fileID, name)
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
		if name, _ := node["name"].(string); name != "" {
			node["id"] = FlowRuleID(stem, name)
		}
	}
}

func asList(raw any) []any {
	items, _ := raw.([]any)
	return items
}
