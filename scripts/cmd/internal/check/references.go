// references.go 校验 columns[].references（逻辑外键）：
// 目标列唯一、两端类型一致、set_null 要求源列可空；
// 并与 entity 关系字段的 join 列对双向对账，防止表侧级联策略与实体关系漂移。
package check

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// referenceDecl 是一条列级逻辑外键声明。
type referenceDecl struct {
	source   string
	target   string
	onDelete string
	group    string
	where    string
}

// referencePairKey 生成与方向无关的列对标识。
func referencePairKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "\x00" + b
}

func (c *Checker) checkReferences(tableIDs map[string]string) {
	var decls []referenceDecl
	inbound := map[string]map[string]bool{}
	outbound := map[string]map[string]bool{}
	for _, id := range sortedStringMapKeys(tableIDs) {
		if id == c.baseID {
			continue
		}
		for _, raw := range asList(c.tableDocs[id]["columns"]) {
			m, ok := asMap(raw)
			if !ok {
				continue
			}
			rawRef, ok := m["references"]
			if !ok {
				continue
			}
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			where := fmt.Sprintf("%s: columns.%s.references", tableIDs[id], name)
			ref, ok := asMap(rawRef)
			if !ok {
				continue // 结构错误由 schema 校验报出
			}
			target, _ := ref["column"].(string)
			onDelete, _ := ref["on_delete"].(string)
			group, _ := ref["group"].(string)
			if target == "" || onDelete == "" {
				continue
			}
			source := contractid.TableColumnID(id, name)
			if group == "" {
				group = source
			}
			decls = append(decls, referenceDecl{source: source, target: target, onDelete: onDelete, group: group, where: where})
			if targetTable, _, ok := contractid.SplitTableColumn(target); ok {
				if inbound[targetTable] == nil {
					inbound[targetTable] = map[string]bool{}
				}
				inbound[targetTable][source] = true
				if outbound[id] == nil {
					outbound[id] = map[string]bool{}
				}
				outbound[id][target] = true
			}
			c.checkReferenceDecl(source, target, onDelete, where)
		}
	}
	c.checkReferenceGroups(decls)
	c.checkTableReferences(tableIDs, outbound)
	c.checkTableReferencedBy(tableIDs, inbound)
	c.checkReferenceJoins(decls)
}

// checkTableReferences 校验 table.references 与列级 references 的双向一致。
// table.references 是出边（目标列），table.referenced_by 是入边（源列）。
func (c *Checker) checkTableReferences(tableIDs map[string]string, outbound map[string]map[string]bool) {
	for _, id := range sortedStringMapKeys(tableIDs) {
		if id == c.baseID {
			continue
		}
		table, _ := asMap(c.tableDocs[id]["table"])
		got := stringSet(asList(table["references"]))
		want := outbound[id]
		if want == nil {
			want = map[string]bool{}
		}
		if !sameSet(got, want) {
			c.rulef("table-referenced-by", "%s: table.references must be %v, got %v", tableIDs[id], sortedKeys(want), sortedKeys(got))
		}
	}
}

// checkTableReferencedBy 校验 table.referenced_by 与列级 references 的双向一致。
func (c *Checker) checkTableReferencedBy(tableIDs map[string]string, inbound map[string]map[string]bool) {
	for _, id := range sortedStringMapKeys(tableIDs) {
		if id == c.baseID {
			continue
		}
		table, _ := asMap(c.tableDocs[id]["table"])
		got := stringSet(asList(table["referenced_by"]))
		want := inbound[id]
		if want == nil {
			want = map[string]bool{}
		}
		if !sameSet(got, want) {
			c.rulef("table-referenced-by", "%s: table.referenced_by must be %v, got %v", tableIDs[id], sortedKeys(want), sortedKeys(got))
		}
	}
}

// checkReferenceDecl 校验单条逻辑外键的目标与动作。
func (c *Checker) checkReferenceDecl(source, target, onDelete, where string) {
	sourceTable, sourceCol, ok := contractid.SplitTableColumn(source)
	if !ok {
		return
	}
	if c.inheritedCols[sourceTable][sourceCol] {
		c.rulef("reference-target", "%s: source %s must be declared on its own table", where, source)
		return
	}
	sourceMeta, ok := c.tableColumns[sourceTable][sourceCol]
	if !ok {
		return
	}
	targetTable, targetCol, ok := contractid.SplitTableColumn(target)
	if !ok {
		return
	}
	if targetTable == c.baseID {
		c.rulef("reference-target", "%s: target column %s must be a physical table column", where, target)
		return
	}
	targetMeta, ok := c.tableColumns[targetTable][targetCol]
	if !ok {
		c.rulef("reference-target", "%s: target column %s not found", where, target)
		return
	}
	if c.resolvedColumnType(sourceMeta.typ) != c.resolvedColumnType(targetMeta.typ) {
		c.rulef("reference-target", "%s: source %s type %s does not match target %s type %s", where, source, c.resolvedColumnType(sourceMeta.typ), target, c.resolvedColumnType(targetMeta.typ))
	} else if c.resolvedColumnType(sourceMeta.typ) == "integer" {
		sourceBits, sourceOK := c.columnBits(sourceTable, sourceCol)
		targetBits, targetOK := c.columnBits(targetTable, targetCol)
		if sourceOK && targetOK && sourceBits != targetBits {
			c.rulef("reference-target", "%s: source %s integer bits %d must equal target %s bits %d", where, source, sourceBits, target, targetBits)
		}
	}
	if onDelete == "set_null" && !sourceMeta.nullable {
		c.rulef("reference-on-delete", "%s: set_null requires nullable source column %s", where, source)
	}
}

// checkReferenceGroups 校验同 group 的逻辑外键：on_delete 与源/目标表一致、列不重复，
// 单列组指向单列唯一目标，多列组指向目标表的全局唯一复合索引。
func (c *Checker) checkReferenceGroups(decls []referenceDecl) {
	groups := map[string][]referenceDecl{}
	for _, d := range decls {
		groups[d.group] = append(groups[d.group], d)
	}
	for _, group := range sortedKeysOf(groups) {
		list := groups[group]
		first := list[0]
		sourceTable, _, sourceOK := contractid.SplitTableColumn(first.source)
		targetTable, _, targetOK := contractid.SplitTableColumn(first.target)
		onDelete := first.onDelete
		seenSource := map[string]bool{}
		seenTarget := map[string]bool{}
		targetSet := map[string]bool{}
		for _, d := range list {
			if d.onDelete != onDelete {
				c.rulef("reference-group", "%s: group %s on_delete %s must equal %s", d.where, group, d.onDelete, onDelete)
			}
			st, _, stOK := contractid.SplitTableColumn(d.source)
			tt, targetCol, ttOK := contractid.SplitTableColumn(d.target)
			if sourceOK && stOK && st != sourceTable {
				c.rulef("reference-group", "%s: group %s source table %s must equal %s", d.where, group, st, sourceTable)
			}
			if targetOK && ttOK && tt != targetTable {
				c.rulef("reference-group", "%s: group %s target table %s must equal %s", d.where, group, tt, targetTable)
			}
			if seenSource[d.source] {
				c.rulef("reference-group", "%s: group %s repeats source column %s", d.where, group, d.source)
			}
			seenSource[d.source] = true
			if targetCol != "" {
				if seenTarget[targetCol] {
					c.rulef("reference-group", "%s: group %s repeats target column %s", d.where, group, d.target)
				}
				seenTarget[targetCol] = true
				targetSet[targetCol] = true
			}
		}
		if !sourceOK || !targetOK {
			continue
		}
		if len(list) == 1 {
			_, targetCol, ok := contractid.SplitTableColumn(first.target)
			if ok && !c.columnStableUnique(targetTable, targetCol) {
				c.rulef("reference-target", "%s: target column %s must be a primary key or globally unique single-column index", first.where, first.target)
			}
			continue
		}
		cols := make([]string, 0, len(targetSet))
		for col := range targetSet {
			cols = append(cols, col)
		}
		sort.Strings(cols)
		if !c.columnsStableUnique(targetTable, cols) {
			c.rulef("reference-target", "%s: group %s target columns %v must equal a globally unique index on %s", first.where, group, cols, targetTable)
		}
	}
}

// columnsStableUnique 判断列集合是否等于目标表的全局唯一（live_only: false，且无 expression 附加键）索引列集合。
// 带 expression 的唯一索引唯一性覆盖列 + 表达式，不能推出列集合本身唯一。
func (c *Checker) columnsStableUnique(table string, cols []string) bool {
	want := map[string]bool{}
	for _, col := range cols {
		want[col] = true
	}
	for _, idx := range c.tableIndexes[table] {
		if !idx.unique || idx.liveOnly || idx.expression != "" || len(idx.columns) != len(want) {
			continue
		}
		if sameStringSet(idx.columns, cols) {
			return true
		}
	}
	return false
}

// columnStableUnique 判断列是否为主键或全局唯一（live_only: false 且无 expression 附加键）的单列索引。
// 逻辑外键必须指向稳定身份：live_only 唯一列在软删后可重复；带 expression 的唯一索引覆盖列 + 表达式，均不能作为引用目标。
func (c *Checker) columnStableUnique(table, col string) bool {
	if meta, ok := c.tableColumns[table][col]; ok && meta.primaryKey {
		return true
	}
	for _, idx := range c.tableIndexes[table] {
		if idx.unique && !idx.liveOnly && idx.expression == "" && len(idx.columns) == 1 && idx.columns[0] == col {
			return true
		}
	}
	return false
}

// columnBits 返回 integer 列的有效位宽；非 integer 返回 false。
// 位宽来自列类型引用的 variant、custom type 的 type variant 或列引用目标；裸 integer 缺省 32。
func (c *Checker) columnBits(table, col string) (int, bool) {
	seen := map[string]bool{}
	for {
		key := table + ".columns." + col
		if seen[key] {
			return 0, false
		}
		seen[key] = true
		decl, ok := c.findColumnDecl(table, col, map[string]bool{})
		if !ok {
			switch col {
			case "id":
				return 64, true
			case "status":
				return 32, true
			}
			return 0, false
		}
		typ, _ := decl["type"].(string)
		if class, name, ok := contractspec.SplitTypeRef(typ); ok && class == contractspec.TypeClassCustom {
			if custom, ok := c.valueTypes.CustomTypes[name]; ok {
				return c.typeIntegerBits(custom.Type)
			}
		}
		family, variant, isBasics := contractspec.SplitBasicsRef(typ)
		if isBasics {
			typ = family
		}
		if typ == "integer" {
			if variant == "" {
				return 32, true
			}
			bits, err := strconv.Atoi(variant)
			return bits, err == nil
		}
		nextTable, nextCol, ok := contractid.SplitTableColumn(typ)
		if !ok {
			return 0, false
		}
		table, col = nextTable, nextCol
	}
}

// findColumnDecl 在表自身与祖先中查找列声明；基类列不在这里返回。
func (c *Checker) findColumnDecl(table, col string, seen map[string]bool) (map[string]any, bool) {
	if seen[table] || table == c.baseID {
		return nil, false
	}
	seen[table] = true
	doc := c.tableDocs[table]
	if doc == nil {
		return nil, false
	}
	for _, raw := range asList(doc["columns"]) {
		m, ok := asMap(raw)
		if !ok {
			continue
		}
		if name, _ := m["id"].(string); name == col {
			return m, true
		}
	}
	for _, parent := range extendsList(doc) {
		if parent == c.baseID {
			continue
		}
		if m, ok := c.findColumnDecl(parent, col, seen); ok {
			return m, true
		}
	}
	return nil, false
}

// checkReferenceJoins 对账 references 与 entity 关系字段的 join 列对。
// 单列 join 以 pair 为单位对齐；复合 join 必须完整覆盖同一 reference group 的全部列对（按位置配对），
// 不允许部分覆盖或跨 group 混搭。比较不看 from/to 方向。
func (c *Checker) checkReferenceJoins(decls []referenceDecl) {
	type joinField struct {
		where string
		keys  map[string]bool
	}
	var joinFields []joinField
	joinWhere := map[string][]string{}
	groupPairs := map[string]map[string]bool{}
	pairGroup := map[string]string{}
	for _, d := range decls {
		key := referencePairKey(d.source, d.target)
		if groupPairs[d.group] == nil {
			groupPairs[d.group] = map[string]bool{}
		}
		groupPairs[d.group][key] = true
		pairGroup[key] = d.group
	}
	for _, id := range c.entityOrder {
		e := c.entities[id]
		for _, f := range e.Fields {
			if !f.IsRelation || !f.HasJoin || len(f.JoinPairs) == 0 {
				continue
			}
			keys := map[string]bool{}
			valid := true
			for _, pair := range f.JoinPairs {
				if _, ok := c.tableColumns[pair.FromTable][pair.FromColumn]; !ok {
					valid = false
					break
				}
				if _, ok := c.tableColumns[pair.ToTable][pair.ToColumn]; !ok {
					valid = false
					break
				}
				key := referencePairKey(pair.FromRef, pair.ToRef)
				keys[key] = true
				joinWhere[key] = append(joinWhere[key], fmt.Sprintf("%s: fields.%s", e.Rel, f.Name))
			}
			if !valid || len(keys) == 0 {
				continue
			}
			joinFields = append(joinFields, joinField{where: fmt.Sprintf("%s: fields.%s", e.Rel, f.Name), keys: keys})
		}
	}

	refPairs := map[string]bool{}
	for _, d := range decls {
		key := referencePairKey(d.source, d.target)
		refPairs[key] = true
		if _, ok := joinWhere[key]; !ok {
			c.rulef("reference-join", "%s: no entity relation join covers %s -> %s", d.where, d.source, d.target)
		}
	}
	for _, jf := range joinFields {
		groups := map[string]bool{}
		for key := range jf.keys {
			if g, ok := pairGroup[key]; ok {
				groups[g] = true
			}
		}
		if len(groups) > 1 {
			c.rulef("reference-join", "%s: join columns span multiple reference groups %v", jf.where, sortedKeys(groups))
			continue
		}
		if len(groups) == 1 {
			for g := range groups {
				want := groupPairs[g]
				if !sameSet(jf.keys, want) {
					c.rulef("reference-join", "%s: join columns must cover full reference group %s (%v), got %v", jf.where, g, sortedKeys(want), sortedKeys(jf.keys))
				}
			}
		}
	}
	keys := make([]string, 0, len(joinWhere))
	for key := range joinWhere {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if refPairs[key] {
			continue
		}
		for _, where := range joinWhere[key] {
			c.rulef("reference-join", "%s: join columns have no matching columns[].references", where)
		}
	}
}
