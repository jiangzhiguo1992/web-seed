// rbac.go 校验 platform.security.rbac：权限码形状、角色继承、权限映射与约束。
package check

import (
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

func (c *Checker) permissionExists(id string) bool {
	if c.permissionSet == nil {
		c.permissionSet = map[string]bool{}
		doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/security/rbac.yaml"))
		if err == nil {
			for _, raw := range asList(doc["permissions"]) {
				if m, ok := asMap(raw); ok {
					if code, _ := m["id"].(string); code != "" {
						c.permissionSet[contractid.PermissionID(code)] = true
					}
				}
			}
		}
	}
	return c.permissionSet[id]
}

// roleIDs 读取 platform.security.rbac 的角色 ID 集合。
func (c *Checker) roleIDs() map[string]bool {
	out := map[string]bool{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/security/rbac.yaml"))
	if err != nil {
		return out
	}
	for _, raw := range asList(doc["roles"]) {
		item, _ := asMap(raw)
		if code, _ := item["id"].(string); code != "" {
			out[contractid.RoleID(code)] = true
		}
	}
	return out
}

func (c *Checker) checkRbac() {
	c.checkPermissions()
	path := filepath.Join(c.root, "contracts/platform/security/rbac.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	roles := map[string]map[string]any{}
	order := []string{}
	for _, raw := range asList(doc["roles"]) {
		item, _ := asMap(raw)
		code, _ := item["id"].(string)
		if code == "" {
			continue
		}
		roles[contractid.RoleID(code)] = item
		order = append(order, contractid.RoleID(code))
	}
	constraints, _ := asMap(doc["constraints"])
	maxDepth := 0
	if p, ok := c.configParamByPath("backend.security.roles.max_inheritance_depth"); ok {
		maxDepth, _ = toInt(p.Default)
	} else {
		c.rulef("role-inheritance", "%s: backend.security.roles.max_inheritance_depth is required in platform.configs", rel)
	}
	cycleForbidden, _ := constraints["cycle_forbidden"].(bool)
	unknownForbidden, _ := constraints["unknown_permission_forbidden"].(bool)
	depth := map[string]int{}
	var resolve func(id string, stack map[string]bool) int
	resolve = func(id string, stack map[string]bool) int {
		if d, ok := depth[id]; ok {
			return d
		}
		item := roles[id]
		if item == nil {
			return 0
		}
		if stack[id] {
			if cycleForbidden {
				c.rulef("role-inheritance", "%s: inheritance cycle at %s", rel, id)
			}
			return 0
		}
		stack[id] = true
		max := 0
		for _, raw := range asList(item["inherits"]) {
			parent, _ := raw.(string)
			if parent == id {
				c.rulef("role-inheritance", "%s: role %s inherits itself", rel, id)
				continue
			}
			if roles[parent] == nil {
				c.rulef("role-inheritance", "%s: role %s inherits unknown %s", rel, id, parent)
				continue
			}
			if d := resolve(parent, stack); d+1 > max {
				max = d + 1
			}
		}
		delete(stack, id)
		depth[id] = max
		return max
	}
	for _, id := range order {
		if d := resolve(id, map[string]bool{}); maxDepth > 0 && d > maxDepth {
			c.rulef("role-inheritance", "%s: role %s inheritance depth %d exceeds %d", rel, id, d, maxDepth)
		}
	}
	allowedWildcard := c.wildcardRoles(rel, roles)
	for _, id := range order {
		item := roles[id]
		for _, raw := range asList(item["permissions"]) {
			perm, _ := raw.(string)
			if perm == "*" {
				if !allowedWildcard[id] {
					c.rulef("role-permissions", "%s: role %s uses wildcard but is not in boundaries.wildcard.allowed_for", rel, id)
				}
				continue
			}
			if unknownForbidden && !c.permissionExists(perm) {
				c.rulef("role-permissions", "%s: role %s references unknown permission %s", rel, id, perm)
			}
		}
	}
	if defaultRole, _ := doc["default_role"].(string); defaultRole != "" && roles[defaultRole] == nil {
		c.rulef("role-permissions", "%s: default_role %s is not a declared role", rel, defaultRole)
	}
}

// checkPermissions 校验权限码由 <resource>_<action> 组成，action 来自 naming.actions。
func (c *Checker) checkPermissions() {
	path := filepath.Join(c.root, "contracts/platform/security/rbac.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	naming, _ := asMap(doc["naming"])
	if pattern, _ := naming["pattern"].(string); pattern != "<resource>_<action>" {
		c.rulef("permission-code-shape", "%s: naming.pattern must be <resource>_<action>, got %q", rel, pattern)
	}
	actions := map[string]bool{}
	for _, raw := range asList(naming["actions"]) {
		action, _ := raw.(string)
		if action != "" {
			actions[action] = true
		}
	}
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
		if !actions[action] {
			c.rulef("permission-code-shape", "%s: permissions[%d] (%s) action %s is not in naming.actions", rel, i, code, action)
		}
	}
}

// wildcardRoles 读取 boundaries.wildcard.allowed_for，并校验其角色引用。
func (c *Checker) wildcardRoles(rel string, roles map[string]map[string]any) map[string]bool {
	out := map[string]bool{}
	path := filepath.Join(c.root, "contracts/platform/security/rbac.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return out
	}
	boundaries, _ := asMap(doc["boundaries"])
	wildcard, _ := asMap(boundaries["wildcard"])
	for _, raw := range asList(wildcard["allowed_for"]) {
		id, _ := raw.(string)
		if id == "" {
			continue
		}
		out[id] = true
		if roles[id] == nil {
			c.rulef("role-permissions", "%s: wildcard allowed_for references unknown role %s", rel, id)
		}
	}
	return out
}
