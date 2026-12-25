package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"go.yaml.in/yaml/v4"
)

// queryCRUDKinds 是 crud 的四个操作类型；顺序与契约字段顺序一致。
var queryCRUDKinds = contractspec.RuleQueryCRUDKinds

// QueryTableRef 是 queries[].tables 的一项。
type QueryTableRef struct {
	Table   string
	Kind    string
	Columns []string
}

// QueryCRUDTable 是 crud.tables 的一项：手写的表 + 生成的归档/缓存反向索引。
type QueryCRUDTable struct {
	Table    string
	Archives []string
	Caches   []string
}

// QueryCRUD 是一个查询文件由 crud.tables 与 queries[].tables 推导出的列级反向索引。
// Kinds 与 Keys 分离：Kinds 存值，Keys 保留生成顺序（表顺序 + 列顺序）。
type QueryCRUD struct {
	Name     string
	Tables   []QueryCRUDTable
	Kinds    map[string]map[string][]string
	Keys     map[string][]string
	Services []string
}

func newQueryCRUD() *QueryCRUD {
	return &QueryCRUD{
		Kinds: map[string]map[string][]string{},
		Keys:  map[string][]string{},
	}
}

// buildQueryCRUD 把手写的 crud.tables 范围与 queries[].tables 展开成完整的列映射。
// 每个 kind 都显式包含范围内所有表的全部列；没有查询操作的列写空列表。
// tables[].table 是手写范围，可预留尚未被查询使用的表；archives/caches 由 storage 反推。
func buildQueryCRUD(file string, tables []QueryCRUDTable, queries []queryCRUDQuery, tableColumns map[string][]string, storageRefs map[string]string, archivesByTable, cachesByTable map[string][]string) (*QueryCRUD, error) {
	if len(tables) == 0 {
		return nil, fmt.Errorf("%s: crud.tables must not be empty", file)
	}
	crud := newQueryCRUD()
	for _, kind := range queryCRUDKinds {
		crud.Kinds[kind] = map[string][]string{}
	}
	inScope := map[string]bool{}
	shortByID := map[string]string{}
	seenName := map[string]string{}
	for _, table := range tables {
		tableID := storageRefs[table.Table]
		if tableID == "" {
			tableID = table.Table
		}
		columns, ok := tableColumns[tableID]
		if !ok {
			return nil, fmt.Errorf("%s: crud.tables entry %s is not a data.tables contract", file, table.Table)
		}
		short := tableShortName(table.Table)
		if prev, ok := seenName[short]; ok && prev != tableID {
			return nil, fmt.Errorf("%s: tables %s and %s share short name %s", file, prev, tableID, short)
		}
		seenName[short] = tableID
		shortByID[tableID] = short
		inScope[tableID] = true
		crud.Tables = append(crud.Tables, QueryCRUDTable{
			Table:    table.Table,
			Archives: append([]string{}, archivesByTable[tableID]...),
			Caches:   append([]string{}, cachesByTable[tableID]...),
		})
		for _, kind := range queryCRUDKinds {
			for _, column := range columns {
				key := short + "." + column
				if _, exists := crud.Kinds[kind][key]; !exists {
					crud.Kinds[kind][key] = []string{}
					crud.Keys[kind] = append(crud.Keys[kind], key)
				}
			}
		}
	}
	for _, query := range queries {
		for _, ref := range query.Refs {
			if !validQueryCRUDKind(ref.Kind) {
				return nil, fmt.Errorf("%s: query %s table %s has invalid kind %q", file, query.Name, ref.Table, ref.Kind)
			}
			tableID := storageRefs[ref.Table]
			if tableID == "" {
				tableID = ref.Table
			}
			columns, ok := tableColumns[tableID]
			if !ok {
				return nil, fmt.Errorf("%s: query %s table %s is not a data.tables contract", file, query.Name, ref.Table)
			}
			if !inScope[tableID] {
				return nil, fmt.Errorf("%s: query %s table %s is not listed in crud.tables", file, query.Name, ref.Table)
			}
			for _, column := range ref.Columns {
				if !containsString(columns, column) {
					return nil, fmt.Errorf("%s: query %s table %s column %s not found", file, query.Name, ref.Table, column)
				}
				key := shortByID[tableID] + "." + column
				values := crud.Kinds[ref.Kind][key]
				if len(values) == 0 || values[len(values)-1] != query.Name {
					crud.Kinds[ref.Kind][key] = append(values, query.Name)
				}
			}
		}
	}
	return crud, nil
}

type queryCRUDQuery struct {
	Name string
	Refs []QueryTableRef
}

// queryCRUDTableEntries 读取 crud.tables；只取手写的 table 字段，archives/caches 由 storage 重新生成。
func queryCRUDTableEntries(crud map[string]any) []QueryCRUDTable {
	var out []QueryCRUDTable
	for _, raw := range asList(crud["tables"]) {
		m, ok := asMap(raw)
		if !ok {
			continue
		}
		table, _ := m["table"].(string)
		if table == "" {
			continue
		}
		out = append(out, QueryCRUDTable{Table: table})
	}
	return out
}

// queryTableEntries 读取 queries[].tables；旧 string 形状不参与 crud 生成。
func queryTableEntries(m map[string]any) []QueryTableRef {
	var out []QueryTableRef
	for _, raw := range asList(m["tables"]) {
		tm, ok := asMap(raw)
		if !ok {
			continue
		}
		table, _ := tm["table"].(string)
		if table == "" {
			continue
		}
		ref := QueryTableRef{Table: table}
		ref.Kind, _ = tm["kind"].(string)
		ref.Columns = stringList(tm["columns"])
		out = append(out, ref)
	}
	return out
}

func validQueryCRUDKind(kind string) bool {
	for _, allowed := range queryCRUDKinds {
		if kind == allowed {
			return true
		}
	}
	return false
}

func tableShortName(tableID string) string {
	if i := strings.LastIndexByte(tableID, '.'); i >= 0 {
		return tableID[i+1:]
	}
	return tableID
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// tableColumnIDs 读取表契约声明的列 ID。
func tableColumnIDs(doc map[string]any) []string {
	var out []string
	for _, raw := range asList(doc["columns"]) {
		m, _ := asMap(raw)
		if id, _ := m["id"].(string); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// tableExtends 读取 table.extends。
func tableExtends(doc map[string]any) []string {
	table, _ := asMap(doc["table"])
	return stringList(table["extends"])
}

// loadTableColumns 解析每张表的完整列顺序：基类列 → 父表列 → 本表列。
func loadTableColumns(root, dir string, docs map[string]map[string]any, storageRefs map[string]string) (map[string][]string, error) {
	var base []string
	if doc, err := loadYAML(filepath.Join(root, dir, "_base.yaml")); err == nil {
		base = tableColumnIDs(doc)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	memo := map[string][]string{}
	var collect func(id string, stack map[string]bool) []string
	collect = func(id string, stack map[string]bool) []string {
		if columns, ok := memo[id]; ok {
			return columns
		}
		if stack[id] {
			return nil // 环由 contract-check 报出
		}
		stack[id] = true
		doc := docs[id]
		out := append([]string{}, base...)
		for _, parent := range tableExtends(doc) {
			resolved := storageRefs[parent]
			if resolved == "" {
				resolved = parent
			}
			if resolved == "data.tables.base" {
				continue
			}
			if _, ok := docs[resolved]; ok {
				out = append(out, collect(resolved, stack)...)
			}
		}
		out = append(out, tableColumnIDs(doc)...)
		stack[id] = false
		memo[id] = uniqueStrings(out)
		return memo[id]
	}
	out := map[string][]string{}
	for id := range docs {
		out[id] = collect(id, map[string]bool{})
	}
	return out, nil
}

func uniqueStrings(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

// renderQueryCRUDBlock 生成 crud 文本块；键序由 Keys 固定。
func renderQueryCRUDBlock(crud *QueryCRUD) []string {
	lines := []string{"crud:"}
	if crud.Name != "" {
		lines = append(lines, "  name: "+crud.Name)
	}
	lines = append(lines, "  tables:")
	for _, table := range crud.Tables {
		lines = append(lines, "    - { table: "+table.Table+", archives: "+renderCRUDFlowList(table.Archives)+", caches: "+renderCRUDFlowList(table.Caches)+" }")
	}
	for _, kind := range queryCRUDKinds {
		lines = append(lines, "  "+kind+":")
		for _, key := range crud.Keys[kind] {
			values := crud.Kinds[kind][key]
			if len(values) == 0 {
				lines = append(lines, "    "+key+": [ ]")
				continue
			}
			lines = append(lines, "    "+key+": [ "+strings.Join(values, ", ")+" ]")
		}
	}
	if len(crud.Services) == 0 {
		lines = append(lines, "  services: [ ]")
	} else {
		lines = append(lines, "  services:")
		for _, service := range crud.Services {
			lines = append(lines, "    - "+service)
		}
	}
	return lines
}

// renderCRUDFlowList 用契约统一的 flow list 写法；空列表写成 [ ]。
func renderCRUDFlowList(values []string) string {
	if len(values) == 0 {
		return "[ ]"
	}
	return "[ " + strings.Join(values, ", ") + " ]"
}

// syncQueryCRUDFile 把 crud 写回查询文件；只替换该块，保留其余排版。
func syncQueryCRUDFile(path string, crud *QueryCRUD) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if len(root.Content) == 0 {
		return false, fmt.Errorf("%s: empty document", path)
	}
	if root.Content[0].Kind != yaml.MappingNode {
		return false, fmt.Errorf("%s: top-level document must be a mapping", path)
	}
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	block := renderQueryCRUDBlock(crud)
	if start, boundary, ok := mappingKeyBoundary(root.Content[0], "crud", totalLines(src)); ok {
		end := trimTrailingBlankComments(lines, start, boundary)
		if sameTextBlock(lines[start-1:end-1], block) {
			return false, nil
		}
		return true, writeAtomic(path, replaceLines(lines, start, end, block))
	}
	// crud 必须位于 queries 之前；缺失时插到 queries 行前，没有 queries 才退回 do_not 之后。
	at := 0
	if start, _, ok := mappingKeyBoundary(root.Content[0], "queries", totalLines(src)); ok {
		at = start
	} else {
		at = mappingInsertLine(root.Content[0], "do_not", totalLines(src), lines)
	}
	return true, writeAtomic(path, insertLines(lines, at, append([]string{""}, block...)))
}

// queryCRUDDrift 对比文件中的 crud 块与期望值。
func queryCRUDDrift(path, file string, crud *QueryCRUD) (string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	if len(root.Content) == 0 {
		return fmt.Sprintf("%s: empty document", file), nil
	}
	if root.Content[0].Kind != yaml.MappingNode {
		return "", fmt.Errorf("%s: top-level document must be a mapping", file)
	}
	start, boundary, ok := mappingKeyBoundary(root.Content[0], "crud", totalLines(src))
	if !ok {
		return fmt.Sprintf("%s: crud is missing; run make gen-graph", file), nil
	}
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	end := trimTrailingBlankComments(lines, start, boundary)
	if sameTextBlock(lines[start-1:end-1], renderQueryCRUDBlock(crud)) {
		return "", nil
	}
	return fmt.Sprintf("%s: crud is stale; run make gen-graph", file), nil
}

// sameTextBlock 逐行比较；允许实际块尾部多一个空行。
func sameTextBlock(got, want []string) bool {
	for len(got) > 0 && strings.TrimSpace(got[len(got)-1]) == "" {
		got = got[:len(got)-1]
	}
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
