// query_table_derived.go 提供 tables[].references / tables[].redundancy 的生成规则，
// 供 checker 对账与 gen-graph 写回共用同一份推导，避免两处口径漂移。

package check

import (
	"sort"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// StorageRefByTable 把 storage ID → table ID 映射反转成 table ID → storage ID；
// 同表多个 storage 引用时取字典序最小者，保证生成结果稳定。
func StorageRefByTable(storageTables map[string]string) map[string]string {
	out := map[string]string{}
	refs := make([]string, 0, len(storageTables))
	for ref := range storageTables {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	for _, ref := range refs {
		table := storageTables[ref]
		if table == "" {
			continue
		}
		if _, exists := out[table]; !exists {
			out[table] = ref
		}
	}
	return out
}

func tableRefID(storageRefByTable map[string]string, tableID string) string {
	if ref := storageRefByTable[tableID]; ref != "" {
		return ref
	}
	return tableID
}

// QueryTableDeleteReferences 返回引用 targetTable 的所有物理表（storage 或逻辑表 ID，去重排序）。
func QueryTableDeleteReferences(tableDocs map[string]map[string]any, storageRefByTable map[string]string, targetTable string) []string {
	set := map[string]bool{}
	for _, tableID := range sortedTableDocKeys(tableDocs) {
		if tableID == baseContractID {
			continue
		}
		for _, raw := range asList(tableDocs[tableID]["columns"]) {
			col, ok := asMap(raw)
			if !ok {
				continue
			}
			ref, ok := asMap(col["references"])
			if !ok {
				continue
			}
			target, _ := ref["column"].(string)
			refTable, _, ok := contractid.SplitTableColumn(target)
			if !ok || refTable != targetTable {
				continue
			}
			set[tableRefID(storageRefByTable, tableID)] = true
		}
	}
	return sortedKeys(set)
}

// QueryTableUpdateRedundancy 返回触及冗余组对应的其他物理表（去重排序），
// 以及本次 update 的 updatedColumns 是否触及任一冗余组。
// 冗余组按 group 聚合全部表的声明（含非本表声明列），输出为触及组内其他表的并集。
func QueryTableUpdateRedundancy(tableDocs map[string]map[string]any, storageRefByTable map[string]string, targetTable string, updatedColumns []string) ([]string, bool) {
	updated := map[string]bool{}
	for _, col := range updatedColumns {
		updated[col] = true
	}
	groups := map[string]map[string]bool{}
	for _, tableID := range sortedTableDocKeys(tableDocs) {
		if tableID == baseContractID {
			continue
		}
		for _, raw := range asList(tableDocs[tableID]["columns"]) {
			col, ok := asMap(raw)
			if !ok {
				continue
			}
			owner, _ := col["id"].(string)
			list, ok := asList2(col["redundancy"])
			if !ok {
				continue
			}
			for _, item := range list {
				entry, ok := asMap(item)
				if !ok {
					continue
				}
				column, _ := entry["column"].(string)
				group, _ := entry["group"].(string)
				if column == "" || group == "" {
					continue
				}
				if groups[group] == nil {
					groups[group] = map[string]bool{}
				}
				groups[group][column] = true
				if owner != "" {
					groups[group][contractid.TableColumnID(tableID, owner)] = true
				}
			}
		}
	}
	set := map[string]bool{}
	touched := false
	for _, group := range sortedKeysOf(groups) {
		groupTouches := false
		memberTables := map[string]bool{}
		for ref := range groups[group] {
			memberTable, memberCol, ok := contractid.SplitTableColumn(ref)
			if !ok {
				continue
			}
			memberTables[memberTable] = true
			if memberTable == targetTable && updated[memberCol] {
				groupTouches = true
			}
		}
		if !groupTouches {
			continue
		}
		touched = true
		for member := range memberTables {
			if member == targetTable {
				continue
			}
			set[tableRefID(storageRefByTable, member)] = true
		}
	}
	return sortedKeys(set), touched
}

func sortedTableDocKeys(m map[string]map[string]any) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
