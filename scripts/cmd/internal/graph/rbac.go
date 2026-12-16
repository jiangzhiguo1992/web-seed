package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

const rbacFile = "contracts/platform/rbac.yaml"

// loadPermissionUsedCount 计算 permissions[].used_count：
// permission 全限定 ID → requirements.actions/protocols/services[].permissions 中的引用次数。
// requirements 缺失或 permission 目录为空时返回空 map，由 min_count 与引用校验处理。
func loadPermissionUsedCount(root string) (map[string]int, error) {
	path := filepath.Join(root, rbacFile)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return map[string]int{}, nil
		}
		return nil, err
	}
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	requirements, _ := asMap(doc["requirements"])
	for _, group := range []string{"actions", "protocols", "services"} {
		for _, raw := range asList(requirements[group]) {
			item, _ := asMap(raw)
			for _, permission := range stringList(item["permissions"]) {
				if permission != "" {
					counts[permission]++
				}
			}
		}
	}
	return counts, nil
}

// syncPermissionUsedCount 把 permissions[].used_count 写回 platform.rbac.yaml；返回是否发生改动。
// 当前 permissions[].item 为 flow mapping；字段按模板顺序追加在 description 后。
func (s *Snapshot) syncPermissionUsedCount(root string) (bool, error) {
	path := filepath.Join(root, rbacFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	text := strings.TrimSuffix(string(raw), "\n")
	lines := strings.Split(text, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "permissions:") {
			start = i
			break
		}
	}
	if start < 0 {
		return false, fmt.Errorf("%s: list permissions not found", path)
	}
	changed := false
	for i := start + 1; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			i++
			continue
		}
		if !strings.HasPrefix(line, " ") {
			break
		}
		if !isFlowItemStart(line) {
			i++
			continue
		}
		joined := line
		end := i
		open := strings.Index(joined, "{")
		for flowClose(joined, open) < 0 && end+1 < len(lines) {
			end++
			joined += "\n" + lines[end]
		}
		closeAt := flowClose(joined, open)
		if closeAt < 0 {
			return false, fmt.Errorf("%s: unterminated permission flow mapping at line %d", path, i+1)
		}
		id := ""
		for _, entry := range flowEntries(joined[open+1 : closeAt]) {
			if flowScalar(entry.key) == "id" {
				id = flowScalar(entry.value)
				break
			}
		}
		if id == "" {
			i = end + 1
			continue
		}
		want := s.PermissionUsedCount[contractid.PermissionID(id)]
		newText, matched, err := syncFlowRaw(joined, "id", id, "used_count", strconv.Itoa(want))
		if err != nil {
			return false, err
		}
		if matched && newText != joined {
			replaced := strings.Split(newText, "\n")
			lines = append(lines[:i], append(replaced, lines[end+1:]...)...)
			changed = true
			i += len(replaced)
			continue
		}
		i = end + 1
	}
	if !changed {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// permissionUsedCountDrift 报告 permissions[].used_count 与 requirements 统计值不一致的条目。
func (s *Snapshot) permissionUsedCountDrift(root string) ([]string, error) {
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
		got, _ := asInt(item["used_count"])
		want := s.PermissionUsedCount[full]
		if got != want {
			drift = append(drift, fmt.Sprintf("%s: permissions[%d] %s.used_count must be %d, got %d", rbacFile, i, full, want, got))
		}
	}
	return drift, nil
}
