// migrate_generated 为旧派生项目补齐当前版本新增、允许空值的生成字段。
// 只做结构性补齐；真实 used_by / lifecycles 仍由 make gen-graph 计算。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	changed, err := migrate(abs)
	if err != nil {
		fail(err)
	}
	if len(changed) == 0 {
		fmt.Println("migrate-generated: up to date")
		return
	}
	for _, file := range changed {
		fmt.Println("migrated", file)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "migrate-generated:", err)
	os.Exit(1)
}

func migrate(root string) ([]string, error) {
	var changed []string
	files, err := filepath.Glob(filepath.Join(root, "contracts/platform/errors/*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		ok, err := migrateErrorUsedBy(file)
		if err != nil {
			return nil, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	files, err = filepath.Glob(filepath.Join(root, "contracts/data/enums/*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		ok, err := migrateEnumLifecycles(file)
		if err != nil {
			return nil, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	files, err = filepath.Glob(filepath.Join(root, "contracts/data/tables/*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		ok, err := migrateTableGenerated(file)
		if err != nil {
			return nil, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	files, err = filepath.Glob(filepath.Join(root, "contracts/data/entities/*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		ok, err := migrateEntityGenerated(file)
		if err != nil {
			return nil, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	files, err = filepath.Glob(filepath.Join(root, "contracts/data/queries/*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		ok, err := migrateQueryCRUDTables(file)
		if err != nil {
			return nil, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	return changed, nil
}

// migrateQueryCRUDTables 把旧的 crud.tables 字符串列表改成对象列表（key 仍是 tables）。
// archives/caches 留空，随后由 make gen-graph 按 storage 写回。
func migrateQueryCRUDTables(path string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	inCRUD := false
	tablesAt := -1
	for i, line := range lines {
		if line == "crud:" {
			inCRUD = true
			continue
		}
		if inCRUD && line != "" && !strings.HasPrefix(line, " ") {
			break
		}
		if !inCRUD {
			continue
		}
		if strings.HasPrefix(line, "  tables:") {
			tablesAt = i
		}
	}
	if !inCRUD || tablesAt < 0 {
		return false, nil
	}
	end := tablesAt + 1
	for end < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[end]), "- ") {
		end++
	}
	if end == tablesAt+1 {
		return false, fmt.Errorf("%s: crud.tables is inline or not a block list; migrate manually to object items", path)
	}
	first := strings.TrimPrefix(strings.TrimSpace(lines[tablesAt+1]), "- ")
	if strings.HasPrefix(first, "table:") || strings.HasPrefix(first, "{") {
		return false, nil // 已经是对象项
	}
	block := []string{"  tables:"}
	for _, line := range lines[tablesAt+1 : end] {
		ref := strings.TrimPrefix(strings.TrimSpace(line), "- ")
		block = append(block, "    - table: "+ref, "      archives: [ ]", "      caches: [ ]")
	}
	out := append(lines[:tablesAt], append(block, lines[end:]...)...)
	return true, os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}

func migrateTableGenerated(path string) (bool, error) {
	return insertMissingBlockKeys(path, "table", []string{"entities", "references", "referenced_by"}, "queries")
}

func migrateEntityGenerated(path string) (bool, error) {
	return insertMissingBlockKeys(path, "model", []string{"includes", "included_by"}, "queries")
}

// insertMissingBlockKeys 在顶层 block（table/model）内按 keys 顺序补齐缺失的空列表键。
// 只处理允许空值的生成字段；min_items>0 的字段不能填假值，仍由 gen-graph 计算。
func insertMissingBlockKeys(path, block string, keys []string, nextKey string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	start := -1
	for i, line := range lines {
		if line == block+":" {
			start = i
			break
		}
	}
	if start < 0 {
		return false, nil
	}
	blockEnd := func() int {
		for i := start + 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ") {
				return i
			}
		}
		return len(lines)
	}
	changed := false
	for keyIndex, key := range keys {
		end := blockEnd()
		present := false
		for i := start + 1; i < end; i++ {
			if strings.HasPrefix(lines[i], "  "+key+":") {
				present = true
				break
			}
		}
		if present {
			continue
		}
		insert := end
		for _, later := range keys[keyIndex+1:] {
			for i := start + 1; i < end; i++ {
				if strings.HasPrefix(lines[i], "  "+later+":") {
					if i < insert {
						insert = i
					}
					break
				}
			}
		}
		if insert == end {
			for i := start + 1; i < end; i++ {
				if strings.HasPrefix(lines[i], "  "+nextKey+":") {
					insert = i
					break
				}
			}
		}
		lines = append(lines[:insert], append([]string{"  " + key + ": [ ]"}, lines[insert:]...)...)
		changed = true
	}
	if !changed {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// migrateErrorUsedBy 处理 errors 项的 flow mapping：
// - { id: X, ..., used_by: [...] } 已有则跳过；缺失则在收尾 } 前插入 ", used_by: [ ]"。
func migrateErrorUsedBy(path string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	changed := false
	inErrors := false
	for i, line := range lines {
		if line == "errors:" {
			inErrors = true
			continue
		}
		if inErrors && line != "" && !strings.HasPrefix(line, " ") {
			inErrors = false
		}
		if !inErrors || !strings.HasPrefix(line, "  - {") || strings.Contains(line, "used_by:") {
			continue
		}
		if strings.Contains(line, "exposure: internal") || strings.Contains(line, "kind: internal") {
			continue
		}
		close := strings.LastIndex(line, " }")
		if close < 0 {
			continue
		}
		lines[i] = line[:close] + ", used_by: [ ]" + line[close:]
		changed = true
	}
	if !changed {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// migrateEnumLifecycles 处理 data.enums 的块状 enum 项：
// 在 description 之后、values 之前插入 lifecycles: [ ]；已有则跳过。
func migrateEnumLifecycles(path string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	var out []string
	changed := false
	inEnums := false
	itemStart := -1
	hasLifecycles := false
	flush := func() {
		if itemStart < 0 || hasLifecycles {
			return
		}
		insert := -1
		for j := itemStart + 1; j < len(out); j++ {
			if strings.HasPrefix(out[j], "    values:") {
				insert = j
				break
			}
		}
		if insert < 0 {
			return
		}
		out = append(out[:insert], append([]string{"    lifecycles: [ ]"}, out[insert:]...)...)
		changed = true
	}
	for _, line := range lines {
		if line == "enums:" {
			flush()
			inEnums = true
			itemStart = -1
			hasLifecycles = false
			out = append(out, line)
			continue
		}
		if inEnums && line != "" && !strings.HasPrefix(line, " ") {
			flush()
			inEnums = false
			itemStart = -1
		}
		if inEnums && strings.HasPrefix(line, "  - id:") {
			flush()
			itemStart = len(out)
			hasLifecycles = false
		}
		if inEnums && strings.HasPrefix(line, "    lifecycles:") {
			hasLifecycles = true
		}
		out = append(out, line)
	}
	flush()
	if !changed {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(strings.Join(out, "\n")+"\n"), 0o644)
}
