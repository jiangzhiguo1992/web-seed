// refs.go 校验 biz 的表/写查询引用与 used_by。
// entity/query 自身的表引用由 entities.go / queries.go 的类型级规则负责。
package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// checkStringList 校验非空字符串列表；required 为 true 时缺失也报错。
func (c *Checker) checkStringList(raw any, rel, where string, required bool) {
	if raw == nil {
		if required {
			c.rulef("schema.required", "%s: %s is required", rel, where)
		}
		return
	}
	list, ok := asList2(raw)
	if !ok {
		c.rulef("schema.type", "%s: %s must be a list", rel, where)
		return
	}
	if len(list) == 0 {
		if required {
			c.rulef("schema.len", "%s: %s must not be empty", rel, where)
		}
		return
	}
	seen := map[string]bool{}
	for i, v := range list {
		s, _ := v.(string)
		if strings.TrimSpace(s) == "" {
			c.rulef("schema.type", "%s: %s[%d] must be a non-empty string", rel, where, i)
			continue
		}
		if seen[s] {
			c.rulef("schema.unique", "%s: %s has duplicate value %q", rel, where, s)
		}
		seen[s] = true
	}
}

func checkColumnRef(c *Checker, ref string, tableIDs map[string]string, cols map[string]map[string]bool, where string) {
	if ref == "" {
		return
	}
	tid, col, ok := contractid.SplitTableColumn(ref)
	if !ok {
		c.rulef("schema.ref", "%s: column ref must be <table-id>.columns.<column>, got %s", where, ref)
		return
	}
	if _, ok := tableIDs[tid]; !ok {
		c.rulef("schema.ref", "%s: column ref points to unknown table %s", where, tid)
		return
	}
	if set := cols[tid]; set != nil && !set[col] {
		c.rulef("schema.ref", "%s: column ref points to unknown column %s.%s", where, tid, col)
	}
}

// isBaseTableRef 判断引用是否指向非物理的基类表。
// 基类只提供列定义，不能被实体、查询或能力当作物理表引用。
func (c *Checker) isBaseTableRef(ref string) bool {
	if c.baseID == "" {
		return false
	}
	if ref == c.baseID {
		return true
	}
	table, _, ok := contractid.SplitTableColumn(ref)
	return ok && table == c.baseID
}

func (c *Checker) checkBizWrites(tableIDs map[string]string) {
	c.declaredWrites = map[string]bool{}
	for _, f := range walkYAML(c.root, "contracts/biz") {
		doc, err := c.loadYAML(f)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, f), err)
			continue
		}
		rel := relPath(c.root, f)
		id, _ := doc["id"].(string)
		if !strings.HasPrefix(id, "biz.services.") {
			if doc["persistence"] != nil || doc["writes"] != nil {
				c.rulef("owner-write", "%s: only biz.services may declare persistence/writes", rel)
			}
			continue
		}
		module, _ := doc["owner_module"].(string)
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			name, _ := item["id"].(string)
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				var qids []string
				for _, rawQ := range stepQueryItems(step) {
					qo, _ := asMap(rawQ)
					if qid, _ := qo["ref"].(string); qid != "" {
						qids = append(qids, qid)
					}
				}
				for _, qid := range qids {
					q := c.queries[qid]
					if q == nil {
						continue
					}
					for _, target := range q.Writes {
						c.declaredWrites[qid] = true
						if owner := c.tableOwners[target]; owner != "" && owner != module {
							c.rulef("service-owner-write", "%s.%s: module %q cannot write %s via %s (owner_module %q); cross-module writes must go through kind=service", rel, name, module, target, qid, owner)
						}
					}
				}
			}
		}

	}
	for _, qid := range c.queryOrder {
		q := c.queries[qid]
		if q != nil && len(q.Writes) > 0 && !c.declaredWrites[qid] {
			c.rulef("owner-write", "query %s has write tables but is not referenced by any service step", qid)
		}
	}
}

func (c *Checker) checkUsedBy(tableIDs map[string]string) {
	tableEntities := map[string]map[string]bool{}
	tableQueries := map[string]map[string]bool{}
	for id := range tableIDs {
		if id == c.baseID {
			continue
		}
		tableEntities[id] = map[string]bool{}
		tableQueries[id] = map[string]bool{}
	}
	// table.entities 来自 entity.model.tables；查询按查询项 ID 记直接入边。
	for _, e := range c.entities {
		for _, t := range e.Tables {
			if tableEntities[t] != nil {
				tableEntities[t][e.ID] = true
			}
		}
	}
	for _, q := range c.queries {
		for t := range q.tableSet() {
			if tableQueries[t] != nil {
				tableQueries[t][q.ID] = true
			}
		}
	}

	for id, rel := range tableIDs {
		if id == c.baseID {
			continue
		}
		doc, err := c.loadYAML(filepath.Join(c.root, rel))
		if err != nil {
			continue
		}
		table, _ := asMap(doc["table"])
		if table != nil {
			if raw, ok := table["entities"]; ok {
				gotEntities := stringSet(asList(raw))
				if !sameSet(gotEntities, tableEntities[id]) {
					c.rulef("table-entities", "%s: table.entities mismatch: declared %v, actual %v", rel, sortedKeys(gotEntities), sortedKeys(tableEntities[id]))
				}
			}
			raw, ok := table["queries"]
			if !ok {
				continue // 缺失由 schema.required 报出
			}
			wantQueries := tableQueries[id]
			gotQueries := stringSet(asList(raw))
			if len(gotQueries) == 0 {
				continue // 空值由 schema.generated-range 报出
			}
			if !sameSet(gotQueries, wantQueries) {
				c.rulef("table-queries-generated", "%s: table.queries mismatch: declared %v, actual %v", rel, sortedKeys(gotQueries), sortedKeys(wantQueries))
			}
			files := map[string]bool{}
			for qid := range gotQueries {
				if q := c.queries[qid]; q != nil {
					files[q.File] = true
				}
			}
			if len(files) > 1 {
				c.rulef("table-queries-single-file", "%s: table.queries spans multiple query files %v", rel, sortedKeys(files))
			}
		}
	}
}
