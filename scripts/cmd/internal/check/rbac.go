// rbac.go 校验 platform.rbac：权限点目录与 requirements 三组索引，并与三类权限载体双向精确对账。
package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// rbacPermissionActions 是权限类型词表：增删改查。
var rbacPermissionActions = map[string]bool{
	"create": true, "read": true, "update": true, "delete": true,
}

func (c *Checker) loadRbacDoc() (map[string]any, string, bool) {
	path := filepath.Join(c.root, "contracts/platform/rbac.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return nil, "", false
	}
	return doc, relPath(c.root, path), true
}

func (c *Checker) permissionExists(id string) bool {
	if c.permissionSet == nil {
		c.permissionSet = map[string]bool{}
		doc, _, ok := c.loadRbacDoc()
		if ok {
			for _, raw := range asList(doc["permissions"]) {
				item, _ := asMap(raw)
				if code, _ := item["id"].(string); code != "" {
					c.permissionSet[contractid.PermissionID(code)] = true
				}
			}
		}
	}
	return c.permissionSet[id]
}

// checkRbac 校验本契约可独立判定的部分：权限点命名、权限类型与权限目录引用。
func (c *Checker) checkRbac() {
	doc, rel, ok := c.loadRbacDoc()
	if !ok {
		return
	}
	c.checkPermissionCodeShape(doc, rel)
	c.checkPermissionCatalog(doc, rel)
	c.checkPermissionUsedBy(doc, rel)
	c.checkRbacRequirementShape(doc, rel)
}

// checkRbacRequirementShape 校验 requirements 三组的重复目标与空 permissions 集合。
func (c *Checker) checkRbacRequirementShape(doc map[string]any, rel string) {
	requirements, _ := asMap(doc["requirements"])
	for _, group := range []struct{ name, field string }{{"actions", "action"}, {"protocols", "protocol"}, {"services", "service"}} {
		seen := map[string]bool{}
		for i, raw := range asList(requirements[group.name]) {
			item, _ := asMap(raw)
			target, _ := item[group.field].(string)
			if target == "" {
				continue
			}
			if seen[target] {
				c.rulef("permission-requirement-sync", "%s: requirements.%s[%d] duplicate target %s", rel, group.name, i, target)
			}
			seen[target] = true
		}
	}
}

// checkPermissionCodeShape 校验权限码由 <resource>_<action> 组成，action 属于增删改查词表。
func (c *Checker) checkPermissionCodeShape(doc map[string]any, rel string) {
	for i, raw := range asList(doc["permissions"]) {
		item, _ := asMap(raw)
		code, _ := item["id"].(string)
		resource, _ := item["resource"].(string)
		action, _ := item["action"].(string)
		if code == "" || resource == "" || action == "" {
			continue // schema.required 负责
		}
		if code != resource+"_"+action {
			c.rulef("permission-code-shape", "%s: permissions[%d] code %s must be %s_%s", rel, i, code, resource, action)
		}
		if !rbacPermissionActions[action] {
			c.rulef("permission-code-shape", "%s: permissions[%d] (%s) action %s is not in create/read/update/delete", rel, i, code, action)
		}
	}
}

// checkPermissionCatalog 校验权限目录的引用：requirements 三组里的每个 permission 必须已声明，
// 每个已声明 permission 至少被 requirements 一条引用。permissions 允许为空。
func (c *Checker) checkPermissionCatalog(doc map[string]any, rel string) {
	permissionActions := map[string]bool{}
	for _, raw := range asList(doc["permissions"]) {
		item, _ := asMap(raw)
		if code, _ := item["id"].(string); code != "" {
			permissionActions[contractid.PermissionID(code)] = true
		}
	}
	usedPermission := map[string]bool{}
	requirements, _ := asMap(doc["requirements"])
	for _, group := range []string{"actions", "protocols", "services"} {
		for i, raw := range asList(requirements[group]) {
			item, _ := asMap(raw)
			permissions := stringList(item["permissions"])
			if len(permissions) == 0 {
				c.rulef("permission-catalog", "%s: requirements.%s[%d] has empty permissions", rel, group, i)
			}
			seenPermission := map[string]bool{}
			for _, permission := range permissions {
				if seenPermission[permission] {
					c.rulef("permission-catalog", "%s: requirements.%s[%d] duplicates permission %s", rel, group, i, permission)
				}
				seenPermission[permission] = true
				if !permissionActions[permission] {
					c.rulef("permission-catalog", "%s: requirements.%s[%d] references unknown permission %s", rel, group, i, permission)
					continue
				}
				usedPermission[permission] = true
			}
		}
	}
	for permission := range permissionActions {
		if !usedPermission[permission] {
			c.rulef("permission-catalog", "%s: permission %s is not referenced by any requirement", rel, permission)
		}
	}
}

// checkPermissionUsedBy 校验 permissions[].used_by 等于引用该权限的 requirements 条目全限定 ID 集合。
func (c *Checker) checkPermissionUsedBy(doc map[string]any, rel string) {
	wantUsedBy := map[string]map[string]bool{}
	requirements, _ := asMap(doc["requirements"])
	for _, group := range []struct{ name, field string }{{"actions", "action"}, {"protocols", "protocol"}, {"services", "service"}} {
		for _, raw := range asList(requirements[group.name]) {
			item, _ := asMap(raw)
			target, _ := item[group.field].(string)
			if target == "" {
				continue
			}
			requirementID := contractid.RBACRequirementID(group.name, target)
			for _, permission := range stringList(item["permissions"]) {
				if permission == "" {
					continue
				}
				if wantUsedBy[permission] == nil {
					wantUsedBy[permission] = map[string]bool{}
				}
				wantUsedBy[permission][requirementID] = true
			}
		}
	}
	for i, raw := range asList(doc["permissions"]) {
		item, _ := asMap(raw)
		code, _ := item["id"].(string)
		if code == "" {
			continue
		}
		full := contractid.PermissionID(code)
		used := stringList(item["used_by"])
		want := wantUsedBy[full]
		if want == nil {
			want = map[string]bool{}
		}
		if !sameSet(setOf(used), want) || len(used) != len(setOf(used)) {
			c.rulef("permission-used-by", "%s: permissions[%d] (%s).used_by must be %v, got %v", rel, i, code, sortedKeys(want), used)
		}
	}
}

// checkRbacRequirements 在任何一侧都已装载后校验 requirements 索引与三类权限载体的双向一致性。
func (c *Checker) checkRbacRequirements() {
	doc, rel, ok := c.loadRbacDoc()
	if !ok {
		return
	}
	requirements, _ := asMap(doc["requirements"])
	actionRequirements := rbacRequirementSet(requirements["actions"], "action")
	protocolRequirements := rbacRequirementSet(requirements["protocols"], "protocol")
	serviceRequirements := rbacRequirementSet(requirements["services"], "service")

	actionCarriers := c.rbacActionCarriers()
	serviceCarriers := c.rbacServiceCarriers()
	c.syncRbacRequirements(rel, "requirements.actions", "feature.pages kind=perm step", actionRequirements, actionCarriers)
	c.syncRbacRequirements(rel, "requirements.services", "cap.services kind=perm step", serviceRequirements, serviceCarriers)
	c.checkRbacProtocolRequirements(rel, protocolRequirements)
	c.checkRbacCarrierPermissions(rel, actionCarriers)
	c.checkRbacCarrierPermissions(rel, serviceCarriers)
	c.checkRbacMiddleware()
}

// checkRbacMiddleware 校验 middleware 链同时包含 authentication、authorization、permission，
// 且 authorization 负责用户认证、permission 负责权限验证，顺序为 authentication → authorization → permission。
func (c *Checker) checkRbacMiddleware() {
	path := filepath.Join(c.root, "contracts/platform/protocol/http/middleware.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	order := map[string]int{}
	for i, raw := range asList(doc["chain"]) {
		item, _ := asMap(raw)
		if name, _ := item["name"].(string); name != "" {
			order[name] = i
		}
	}
	for _, name := range []string{"authentication", "authorization", "permission"} {
		if _, ok := order[name]; !ok {
			c.rulef("permission-middleware", "%s: middleware chain must include %s", rel, name)
		}
	}
	if ia, ok := order["authentication"]; ok {
		if ib, ok := order["authorization"]; ok && ib <= ia {
			c.rulef("permission-middleware", "%s: authorization must run after authentication", rel)
		}
	}
	if ib, ok := order["authorization"]; ok {
		if ip, ok := order["permission"]; ok && ip <= ib {
			c.rulef("permission-middleware", "%s: permission must run after authorization", rel)
		}
	}
}

// rbacRequirementSet 把 requirements.<group> 读成 ID → permissions 集合；并拒绝重复目标。
func rbacRequirementSet(raw any, targetField string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, item := range asList(raw) {
		entry, _ := asMap(item)
		if entry == nil {
			continue
		}
		target, _ := entry[targetField].(string)
		if target == "" {
			continue
		}
		out[target] = stringSetFromAny(entry["permissions"])
	}
	return out
}

func rbacStringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		out[value] = true
	}
	return out
}

func (c *Checker) syncRbacRequirements(rel, requirementPath, carrierLabel string, requirements, carriers map[string]map[string]bool) {
	for id, want := range requirements {
		got, ok := carriers[id]
		if !ok {
			c.rulef("permission-requirement-sync", "%s: %s %s has no matching %s", rel, requirementPath, id, carrierLabel)
			continue
		}
		if !sameSet(want, got) {
			c.rulef("permission-requirement-sync", "%s: %s %s permissions %v differ from %s permissions %v", rel, requirementPath, id, sortedKeys(want), carrierLabel, sortedKeys(got))
		}
	}
	for id, got := range carriers {
		if _, ok := requirements[id]; !ok {
			c.rulef("permission-requirement-sync", "%s: %s %s kind=perm step permissions %v are not listed in %s", rel, carrierLabel, id, sortedKeys(got), requirementPath)
		}
	}
}

// checkRbacProtocolRequirements 校验 requirements.protocols ↔ cap.http_route route_policy.permissions。
func (c *Checker) checkRbacProtocolRequirements(rel string, requirements map[string]map[string]bool) {
	carriers := map[string]map[string]bool{}
	for opID := range c.httpOps {
		policy, ok := c.httpRoutePolicyForOperationID(opID)
		if !ok || len(policy.Permissions) == 0 {
			continue
		}
		carriers[opID] = rbacStringSet(policy.Permissions)
	}
	for opID, want := range requirements {
		_, exists := c.httpOps[opID]
		if !exists {
			c.rulef("permission-requirement-sync", "%s: requirements.protocols %s references unknown HTTP operation", rel, opID)
			continue
		}
		policy, hasRoute := c.httpRoutePolicyForOperationID(opID)
		if !hasRoute {
			c.rulef("permission-requirement-sync", "%s: requirements.protocols %s has no cap.http_route policy", rel, opID)
			continue
		}
		if policy.Auth != "Bearer" {
			c.rulef("permission-requirement-sync", "%s: requirements.protocols %s requires auth=Bearer, got %q", rel, opID, policy.Auth)
		}
		got, ok := carriers[opID]
		if !ok {
			c.rulef("permission-requirement-sync", "%s: requirements.protocols %s has no route_policy.permissions", rel, opID)
			continue
		}
		if !sameSet(want, got) {
			c.rulef("permission-requirement-sync", "%s: requirements.protocols %s permissions %v differ from route_policy.permissions %v", rel, opID, sortedKeys(want), sortedKeys(got))
		}
	}
	for opID, got := range carriers {
		if _, ok := requirements[opID]; !ok {
			c.rulef("permission-requirement-sync", "%s: route_policy.permissions %v for %s is not listed in requirements.protocols", rel, sortedKeys(got), opID)
		}
	}
	for opID, info := range c.httpOps {
		policy, ok := c.httpRoutePolicyForOperationID(opID)
		if !ok || policy.Auth != "Bearer" || info.Method == "get" {
			continue
		}
		if len(policy.Permissions) == 0 {
			c.rulef("permission-coverage", "%s: auth=Bearer %s operation %s has no permissions in cap.http_route", rel, info.Method, opID)
		}
	}
}

func (c *Checker) checkRbacCarrierPermissions(rel string, carriers map[string]map[string]bool) {
	for id, permissions := range carriers {
		for permission := range permissions {
			if !c.permissionExists(permission) {
				c.rulef("permission-catalog", "%s: %s references unknown permission %s", rel, id, permission)
			}
		}
	}
}

// rbacActionCarriers 读取 feature.pages 中 kind=perm 的 action step：全限定 step ID → permissions。
func (c *Checker) rbacActionCarriers() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, file := range glob(c.root, "contracts/features/pages/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		pageID, _ := doc["id"].(string)
		actions, _ := asMap(doc["actions"])
		for actionName, rawAction := range actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				if kind, _ := step["kind"].(string); kind != "perm" {
					continue
				}
				stepID, _ := step["id"].(string)
				id := pageID + ".actions." + actionName + ".steps." + stepID
				out[id] = stringSetFromAny(step["permissions"])
			}
		}
	}
	return out
}

// rbacServiceCarriers 读取 cap.services 中 kind=perm 的 step：全限定 step ID → permissions。
func (c *Checker) rbacServiceCarriers() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, file := range glob(c.root, "contracts/capabilities/services/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		for _, rawService := range asList(doc["services"]) {
			service, _ := asMap(rawService)
			serviceID, _ := service["id"].(string)
			for _, rawStep := range asList(service["steps"]) {
				step, _ := asMap(rawStep)
				if kind, _ := step["kind"].(string); kind != "perm" {
					continue
				}
				stepID, _ := step["id"].(string)
				id := fileID + ".services." + serviceID + ".steps." + stepID
				out[id] = stringSetFromAny(step["permissions"])
			}
		}
	}
	return out
}

// httpRoutePolicyForOperationID 从 HTTP operation ID 拆出 client/version/business/method 并读取 cap.http_route 策略。
func (c *Checker) httpRoutePolicyForOperationID(operation string) (httpRoutePolicy, bool) {
	const marker = ".paths."
	i := strings.Index(operation, marker)
	if i < 0 {
		return httpRoutePolicy{}, false
	}
	parts := strings.Split(operation[i+len(marker):], ".")
	if len(parts) < 4 {
		return httpRoutePolicy{}, false
	}
	client, version := parts[0], parts[1]
	method := parts[len(parts)-1]
	business := strings.Join(parts[2:len(parts)-1], ".")
	return c.routePolicyAt(client, version, business, method)
}
