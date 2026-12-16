package graph

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

const rbacFile = "contracts/platform/rbac.yaml"

// loadPermissionUsedBy 计算 permissions[].used_by：permission 全限定 ID → 引用它的 requirements 条目全限定 ID。
// requirements 条目 ID 形如 platform.rbac.requirements.<actions|protocols|services>.<action|protocol|service>。
func loadPermissionUsedBy(root string) (map[string][]string, error) {
	path := filepath.Join(root, rbacFile)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return map[string][]string{}, nil
		}
		return nil, err
	}
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	sets := map[string]map[string]bool{}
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
				if sets[permission] == nil {
					sets[permission] = map[string]bool{}
				}
				sets[permission][requirementID] = true
			}
		}
	}
	out := map[string][]string{}
	for permission, set := range sets {
		out[permission] = sortedKeys(set)
	}
	return out, nil
}

// syncPermissionUsedBy 把 permissions[].used_by 写回 platform.rbac.yaml；返回是否发生改动。
func (s *Snapshot) syncPermissionUsedBy(root string) (bool, error) {
	path := filepath.Join(root, rbacFile)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	doc, err := loadYAML(path)
	if err != nil {
		return false, err
	}
	changed := false
	for _, raw := range asList(doc["permissions"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		ok, err := syncItemFieldBlock(path, "permissions", "id", id, "used_by", s.PermissionUsedBy[contractid.PermissionID(id)])
		if err != nil {
			return false, err
		}
		if ok {
			changed = true
		}
	}
	return changed, nil
}

// permissionUsedByDrift 报告 permissions[].used_by 与 requirements 计算值不一致的条目。
func (s *Snapshot) permissionUsedByDrift(root string) ([]string, error) {
	path := filepath.Join(root, rbacFile)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	var drift []string
	for i, raw := range asList(doc["permissions"]) {
		item, _ := asMap(raw)
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		full := contractid.PermissionID(id)
		got := stringList(item["used_by"])
		want := s.PermissionUsedBy[full]
		if !sameSet(got, want) {
			drift = append(drift, fmt.Sprintf("%s: permissions[%d] %s.used_by must be %v, got %v", rbacFile, i, full, want, got))
		}
	}
	return drift, nil
}
