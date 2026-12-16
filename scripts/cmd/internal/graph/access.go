package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const accessFile = "contracts/platform/access.yaml"

// loadAccessStorageTableUsedBy 计算 platform.access 的 storage.tables[].used_by：
// table 名 → audits.backend/frontend[].table 指向它的审计绑定 id 集合。
func loadAccessStorageTableUsedBy(root string) (map[string][]string, error) {
	path := filepath.Join(root, accessFile)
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
	audits, _ := asMap(doc["audits"])
	for _, group := range []string{"backend", "frontend"} {
		for _, raw := range asList(audits[group]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			table, _ := item["table"].(string)
			if id == "" || table == "" {
				continue
			}
			if sets[table] == nil {
				sets[table] = map[string]bool{}
			}
			sets[table][id] = true
		}
	}
	out := map[string][]string{}
	for table, set := range sets {
		out[table] = sortedKeys(set)
	}
	return out, nil
}

// syncAccessStorageTableUsedBy 把 storage.tables[].used_by 写回 platform.access.yaml；返回是否发生改动。
// 写回保留 block 列表格式与条目内其它字段的顺序；used_by 始终是该条目的最后一个字段。
func (s *Snapshot) syncAccessStorageTableUsedBy(root string) (bool, error) {
	path := filepath.Join(root, accessFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	storageStart := -1
	for i, line := range lines {
		if line == "storage:" {
			storageStart = i
			break
		}
	}
	if storageStart < 0 {
		return false, fmt.Errorf("%s: storage object not found", path)
	}
	tablesLine := -1
	for i := storageStart + 1; i < len(lines); i++ {
		if lines[i] == "  tables:" {
			tablesLine = i
			break
		}
		if lines[i] != "" && !strings.HasPrefix(lines[i], " ") {
			break
		}
	}
	if tablesLine < 0 {
		return false, fmt.Errorf("%s: storage.tables list not found", path)
	}
	type tableItem struct {
		start, end int
		table      string
	}
	var items []tableItem
	for i := tablesLine + 1; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		if lineIndent(lines[i]) < 4 {
			break
		}
		trim := strings.TrimSpace(lines[i])
		if lineIndent(lines[i]) == 4 && strings.HasPrefix(trim, "- table: ") {
			end := len(lines)
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimSpace(lines[j]) != "" && lineIndent(lines[j]) <= 4 {
					end = j
					break
				}
			}
			items = append(items, tableItem{start: i, end: end, table: strings.TrimSpace(strings.TrimPrefix(trim, "- table: "))})
			i = end
			continue
		}
		i++
	}
	changed := false
	for idx := len(items) - 1; idx >= 0; idx-- {
		item := items[idx]
		want := s.StorageTableUsedBy[item.table]
		rendered := []string{"      used_by:"}
		if len(want) == 0 {
			rendered = []string{"      used_by: [ ]"}
		} else {
			for _, id := range want {
				rendered = append(rendered, "        - "+yamlBlockScalar(id))
			}
		}
		usedLine := -1
		for k := item.start + 1; k < item.end; k++ {
			if lineIndent(lines[k]) == 6 && strings.HasPrefix(strings.TrimSpace(lines[k]), "used_by:") {
				usedLine = k
				break
			}
		}
		if usedLine >= 0 {
			fieldEnd := fieldBlockEnd(lines, usedLine+1, item.end, 6)
			if strings.Join(lines[usedLine:fieldEnd], "\n") == strings.Join(rendered, "\n") {
				continue
			}
			lines = append(lines[:usedLine], append(rendered, lines[fieldEnd:]...)...)
			changed = true
			continue
		}
		insert := item.end
		for insert > item.start+1 && strings.TrimSpace(lines[insert-1]) == "" {
			insert--
		}
		lines = append(lines[:insert], append(rendered, lines[insert:]...)...)
		changed = true
	}
	if !changed {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// accessStorageTableUsedByDrift 报告 storage.tables[].used_by 与 audits[].table 计算值不一致的条目。
func (s *Snapshot) accessStorageTableUsedByDrift(root string) ([]string, error) {
	path := filepath.Join(root, accessFile)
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
	storage, _ := asMap(doc["storage"])
	var drift []string
	for i, raw := range asList(storage["tables"]) {
		item, _ := asMap(raw)
		table, _ := item["table"].(string)
		if table == "" {
			continue
		}
		got := stringList(item["used_by"])
		want := s.StorageTableUsedBy[table]
		if !sameSet(got, want) {
			drift = append(drift, fmt.Sprintf("%s: storage.tables[%d] %s.used_by must be %v, got %v", accessFile, i, table, want, got))
		}
	}
	return drift, nil
}
