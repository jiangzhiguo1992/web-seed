// query_crud.go 校验 data.queries 的列级 CRUD 索引。
//
// queries[].tables 是手写的正向声明：(table, kind) → columns；
// crud 是 gen-graph 生成的列级反向索引：kind → <table>.<column> → 查询名。
// 两者必须完全互逆：crud 多一列、少一列、把查询挂到错误的 kind 都会失败。
package check

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// queryCRUDKinds 是 crud 的四个操作类型；顺序与契约字段顺序一致。
var queryCRUDKinds = []string{"create", "delete", "update", "read"}

// isQueryWriteKind 判断该操作是否写表；read 不写。
func isQueryWriteKind(kind string) bool {
	return isQueryKind(kind) && kind != "read"
}

// queryCRUD 是一个查询文件的列级反向索引。
type queryCRUD struct {
	Tables []string
	Kinds  map[string]map[string][]string // kind → "table.column" → 查询名
}

// queryKindColumns 是 (table, kind) 的列集合；四层 map 便于双向对账。
type queryKindColumns map[string]map[string]map[string]map[string]bool // 查询名 → 表 ID → kind → 列 → true

func parseQueryCRUD(doc map[string]any) *queryCRUD {
	m, ok := asMap(doc["crud"])
	if !ok {
		return nil
	}
	crud := &queryCRUD{Tables: stringList(m["tables"]), Kinds: map[string]map[string][]string{}}
	for _, kind := range queryCRUDKinds {
		entries := map[string][]string{}
		raw, _ := asMap(m[kind])
		for key, value := range raw {
			entries[key] = stringList(value)
		}
		crud.Kinds[kind] = entries
	}
	return crud
}

// splitCRUDKey 把 `<table>.<column>` 拆成表名与列名；表名是短名，不含点。
func splitCRUDKey(key string) (table, column string, ok bool) {
	i := strings.IndexByte(key, '.')
	if i <= 0 || i == len(key)-1 || strings.IndexByte(key[i+1:], '.') >= 0 {
		return "", "", false
	}
	return key[:i], key[i+1:], true
}

// tableShortName 返回表 ID 的最后一段；data.storage.tables.postgres.account 与
// data.tables.account 都落到 account，正是 crud 键使用的短名。
func tableShortName(tableID string) string {
	if i := strings.LastIndexByte(tableID, '.'); i >= 0 {
		return tableID[i+1:]
	}
	return tableID
}

// uniqueStrings 按首次出现顺序去重。
func uniqueStrings(list []string) []string {
	seen := make(map[string]bool, len(list))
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

// addKindColumn 往三层集合写一项。
func addKindColumn(set queryKindColumns, query, table, kind, column string) {
	if set[query] == nil {
		set[query] = map[string]map[string]map[string]bool{}
	}
	if set[query][table] == nil {
		set[query][table] = map[string]map[string]bool{}
	}
	if set[query][table][kind] == nil {
		set[query][table][kind] = map[string]bool{}
	}
	set[query][table][kind][column] = true
}

// checkQueryCRUD 对每个查询文件校验 crud 与 queries[].tables 的互逆关系。
func (c *Checker) checkQueryCRUD() {
	for _, qd := range c.queryDocs {
		c.checkQueryCRUDDoc(qd)
	}
}

func (c *Checker) checkQueryCRUDDoc(qd queryDoc) {
	if qd.crud == nil {
		return // 缺失由 schema.required 报出；没有 crud 无法继续对账
	}
	where := qd.rel

	// 本文件的查询名：以文档为准，覆盖被重名丢弃的项。
	names := map[string]bool{}
	for _, raw := range asList(qd.doc["queries"]) {
		m, _ := asMap(raw)
		name, _ := m["id"].(string)
		if name != "" {
			names[name] = true
		}
	}
	local := map[string]*queryInfo{}
	for _, id := range c.queryOrder {
		q := c.queries[id]
		if q != nil && q.File == qd.rel {
			local[q.Name] = q
		}
	}

	// crud.tables：全路径、去重、存在；短名必须能唯一解析。
	crudTable := map[string]string{} // 短名 → 规范表 ID
	for _, raw := range qd.crud.Tables {
		tableID := c.resolveTableID(raw)
		if tableID == c.baseID {
			c.rulef("query-crud-scope", "%s: crud.tables references data.tables.base", where)
			continue
		}
		if _, ok := c.tableColumns[tableID]; !ok {
			c.rulef("query-crud-scope", "%s: crud.tables target %s not found", where, raw)
			continue
		}
		name := tableShortName(tableID)
		if prev, ok := crudTable[name]; ok {
			c.rulef("query-crud-scope", "%s: crud.tables has duplicate table name %s (%s and %s)", where, name, prev, tableID)
			continue
		}
		crudTable[name] = tableID
	}

	// crud 键：表名必须解析到 crud.tables，列必须属于该表，查询名必须存在。
	expected := queryKindColumns{}
	for _, kind := range queryCRUDKinds {
		for _, key := range sortedStrings(qd.crud.Kinds[kind]) {
			tableName, column, ok := splitCRUDKey(key)
			if !ok {
				continue // schema.pattern 已报
			}
			tableID, ok := crudTable[tableName]
			if !ok {
				c.rulef("query-crud-scope", "%s: crud.%s key %s does not resolve to any crud.tables entry", where, kind, key)
				continue
			}
			if _, ok := c.tableColumns[tableID][column]; !ok {
				c.rulef("query-crud-scope", "%s: crud.%s key %s: column %s not found on %s", where, kind, key, column, tableID)
				continue
			}
			seen := map[string]bool{}
			for _, query := range qd.crud.Kinds[kind][key] {
				if seen[query] {
					c.rulef("query-crud-scope", "%s: crud.%s key %s lists query %s twice", where, kind, key, query)
					continue
				}
				seen[query] = true
				if !names[query] {
					c.rulef("query-crud-scope", "%s: crud.%s key %s references unknown query %s", where, kind, key, query)
					continue
				}
				addKindColumn(expected, query, tableID, kind, column)
			}
		}
	}

	// 覆盖：每个 kind 映射都必须显式列出每张表的全部列（空列表表示该 kind 不操作该列）。
	for _, name := range sortedKeysOf(crudTable) {
		tableID := crudTable[name]
		for _, column := range sortedKeysOf(c.tableColumns[tableID]) {
			var missing []string
			for _, kind := range queryCRUDKinds {
				if _, ok := qd.crud.Kinds[kind][name+"."+column]; !ok {
					missing = append(missing, kind)
				}
			}
			if len(missing) > 0 {
				c.rulef("query-crud-coverage", "%s: crud does not place column %s.%s in kind(s) %s", where, name, column, strings.Join(missing, "/"))
			}
		}
	}
	// 覆盖：每个查询都必须至少出现在一个 kind 中。
	for _, name := range sortedKeys(names) {
		if len(expected[name]) == 0 {
			c.rulef("query-crud-coverage", "%s: query %s is not placed in any crud kind", where, name)
		}
	}

	// 查询表必须落在手写的 crud.tables 范围内；范围可以预留未使用的表。
	for name, q := range local {
		for _, ref := range q.TableRefs {
			tableID := c.resolveTableID(ref.Table)
			if crudTable[tableShortName(tableID)] != tableID {
				c.rulef("query-crud-scope", "%s: query %s operates on %s not listed in crud.tables", where, name, ref.Table)
			}
		}
	}

	actual := queryKindColumns{}
	for name, q := range local {
		pairs := map[string]bool{}
		for _, ref := range q.TableRefs {
			if !isQueryKind(ref.Kind) {
				continue
			}
			tableID := c.resolveTableID(ref.Table)
			pair := tableID + "|" + ref.Kind
			if pairs[pair] {
				continue // 重复项已由 checkQueryTableKinds 报出
			}
			pairs[pair] = true
			for _, column := range ref.Columns {
				if meta, ok := c.tableColumns[tableID]; ok {
					if _, found := meta[column]; !found {
						continue // 未知列已由 checkQueryTableKinds 报出
					}
				}
				addKindColumn(actual, name, tableID, ref.Kind, column)
			}
		}
	}
	c.compareQueryKinds(where, expected, actual)
}

// isQueryKind 判断 kind 是否属于 crud 的四种操作；非法值由 schema.enum 报出。
func isQueryKind(kind string) bool {
	for _, allowed := range queryCRUDKinds {
		if kind == allowed {
			return true
		}
	}
	return false
}

// compareQueryKinds 双向对账 expected（crud）与 actual（tables）。
func (c *Checker) compareQueryKinds(where string, expected, actual queryKindColumns) {
	for _, query := range unionQueryNames(expected, actual) {
		for _, table := range unionTables(expected[query], actual[query]) {
			for _, kind := range unionKinds(expected[query][table], actual[query][table]) {
				want := expected[query][table][kind]
				got := actual[query][table][kind]
				if sameSet(want, got) {
					continue
				}
				var missing, extra []string
				for column := range want {
					if !got[column] {
						missing = append(missing, column)
					}
				}
				for column := range got {
					if !want[column] {
						extra = append(extra, column)
					}
				}
				sort.Strings(missing)
				sort.Strings(extra)
				c.rulef("query-table-kind", "%s: query %s %s %s mismatch: crud missing columns %v, tables declares extra columns %v",
					where, query, tableShortName(table), kind, missing, extra)
			}
		}
	}
}

// checkQueryTableKinds 校验 tables 的 (table, kind) 唯一性与列存在性；
// 与 crud 的逐列对账在 checkQueryCRUD 中完成。
func (c *Checker) checkQueryTableKinds(q *queryInfo) {
	where := fmt.Sprintf("%s: query %s", q.File, q.ID)
	seen := map[string]bool{}
	for _, ref := range q.TableRefs {
		tableID := c.resolveTableID(ref.Table)
		pair := tableID + "|" + ref.Kind
		if seen[pair] {
			c.rulef("query-table-kind", "%s: duplicate (table, kind) entry %s/%s", where, ref.Table, ref.Kind)
			continue
		}
		seen[pair] = true
		if !isQueryKind(ref.Kind) {
			continue // schema.enum 已报
		}
		if _, ok := c.tableColumns[tableID]; !ok {
			continue // query-table-shape 已报
		}
		for _, column := range ref.Columns {
			if _, ok := c.tableColumns[tableID][column]; !ok {
				c.rulef("query-table-kind", "%s: table %s column %s not found", where, ref.Table, column)
			}
		}
	}
}

// checkQueryTableDerived 校验 tables[].columns 是否包含可机械派生的列。
// 只覆盖能由契约确定的事实：只读查询的 params、同表 index_ref、kind=columns、
// entity 返回的整表列，以及 create 的 params；update/delete 的语义列必须手写。
func (c *Checker) checkQueryTableDerived(q *queryInfo) {
	where := fmt.Sprintf("%s: query %s", q.File, q.ID)
	add := func(set map[string]map[string]bool, table, column string) {
		if table == "" || column == "" {
			return
		}
		table = c.resolveTableID(table)
		if set[table] == nil {
			set[table] = map[string]bool{}
		}
		set[table][column] = true
	}

	targets := map[string]bool{}
	for _, ref := range q.TableRefs {
		targets[c.resolveTableID(ref.Table)] = true
	}

	read := map[string]map[string]bool{}
	if len(q.Writes) == 0 {
		for _, p := range q.Params {
			if p.Column == "" {
				continue
			}
			if table, column, ok := contractid.SplitTableColumn(p.Column); ok {
				add(read, table, column)
			}
		}
	}
	for _, ref := range q.IndexRef {
		table, _, ok := contractid.SplitTableIndex(ref.Index)
		if !ok || c.queryRefFor(q, table, "read") == nil {
			// 索引也可能只用于写入（如 ON CONFLICT）；没有 read 项时不要求读列。
			continue
		}
		if c.queryRefFor(q, table, "create") != nil {
			// create 的索引可能是 ON CONFLICT 冲突目标，不是读取；该表的读列由作者手写。
			continue
		}
		for _, column := range ref.Columns {
			add(read, table, column)
		}
	}
	for _, r := range q.Returns {
		switch r.Kind {
		case "columns":
			for _, ref := range r.Columns {
				if table, column, ok := contractid.SplitTableColumn(ref); ok {
					add(read, table, column)
				}
			}
		case "entity":
			if e := c.entities[r.Entity]; e != nil {
				for _, table := range e.Tables {
					if !targets[table] {
						continue
					}
					for column := range c.tableColumns[table] {
						add(read, table, column)
					}
				}
			}
		}
	}
	for _, tableID := range sortedKeysOf(read) {
		ref := c.queryRefFor(q, tableID, "read")
		if ref == nil {
			c.rulef("query-table-derived", "%s: table %s needs a read entry for derived columns", where, tableID)
			continue
		}
		for _, column := range sortedKeys(read[tableID]) {
			if !containsString(ref.Columns, column) {
				c.rulef("query-table-derived", "%s: table %s read columns must include derived column %s", where, tableID, column)
			}
		}
	}

	create := map[string]map[string]bool{}
	for _, p := range q.Params {
		if p.Column == "" {
			continue
		}
		table, column, ok := contractid.SplitTableColumn(p.Column)
		if !ok {
			continue
		}
		if c.queryRefFor(q, c.resolveTableID(table), "create") != nil {
			add(create, table, column)
		}
	}
	for _, tableID := range sortedKeysOf(create) {
		ref := c.queryRefFor(q, tableID, "create")
		for _, column := range sortedKeys(create[tableID]) {
			if !containsString(ref.Columns, column) {
				c.rulef("query-table-derived", "%s: table %s create columns must include param column %s", where, tableID, column)
			}
		}
	}
}

// queryRefFor 返回查询中指定表/kind 的 tables 项；表 ID 统一解析为规范 ID。
func (c *Checker) queryRefFor(q *queryInfo, tableID, kind string) *queryTableRef {
	for i := range q.TableRefs {
		if q.TableRefs[i].Kind == kind && q.TableRefs[i].Table != "" {
			if c.resolveTableID(q.TableRefs[i].Table) == tableID {
				return &q.TableRefs[i]
			}
		}
	}
	return nil
}

// sortedStrings 返回 map 的稳定键序，保证错误输出可复现。
func sortedStrings(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func unionQueryNames(a, b queryKindColumns) []string {
	set := map[string]bool{}
	for name := range a {
		set[name] = true
	}
	for name := range b {
		set[name] = true
	}
	return sortedKeys(set)
}

func unionTables(a, b map[string]map[string]map[string]bool) []string {
	set := map[string]bool{}
	for table := range a {
		set[table] = true
	}
	for table := range b {
		set[table] = true
	}
	return sortedKeys(set)
}

func unionKinds(a, b map[string]map[string]bool) []string {
	set := map[string]bool{}
	for kind := range a {
		set[kind] = true
	}
	for kind := range b {
		set[kind] = true
	}
	return sortedKeys(set)
}
