// query_storage.go 校验 query.caches / query.archive 与 storage 声明的双向一致。
package check

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// checkQueryStorageRefs 校验：
//   - 缓存引用必须是已登记的逻辑缓存，且表在 query.tables 中；
//   - 查询声明了与缓存键同名的入参时，该缓存键列必须出现在同表 index_ref[].columns 中；
//   - 凡引用了某 cache 的 cache_of 表的查询都必须列出该表的全部逻辑缓存；
//   - 归档引用必须存在，promotable 与 storage 一致，源表在 query.tables 中；
//   - 凡对归档源表存在 kind=read 项的查询都必须列出该源表的归档；
//   - 回迁入口：每个 storage promotable 归档至少被一个 archive.promotable:true 查询引用。
func (c *Checker) checkQueryStorageRefs() {
	usedCaches := map[string]bool{}
	usedArchives := map[string]bool{}
	cacheRefs := c.sortedCacheRefs()
	for _, qid := range c.queryOrder {
		q := c.queries[qid]
		if q == nil {
			continue
		}
		where := fmt.Sprintf("%s: query %s", q.File, qid)
		written := map[string]bool{}
		for _, table := range q.Writes {
			written[table] = true
		}
		for _, ref := range q.Caches {
			entry, ok := c.cacheEntries[ref]
			if !ok {
				c.rulef("query-cache-ref", "%s: cache %s is not declared in storage.caches", where, ref)
				continue
			}
			if !q.tableSet()[entry.table] {
				c.rulef("query-cache-ref", "%s: cache %s covers table %s which is not in query tables", where, ref, entry.table)
				continue
			}
			usedCaches[ref] = true
			if written[entry.table] {
				continue // 写同步项没有 key 查找语义
			}
			sources := c.cacheKeySources(q, entry.table)
			paramNames := map[string]bool{}
			for _, param := range q.Params {
				if param.Name != "" {
					paramNames[param.Name] = true
				}
			}
			for _, col := range entry.key {
				columnName := col
				if idx := strings.LastIndex(col, ".columns."); idx >= 0 {
					columnName = col[idx+len(".columns."):]
				}
				if paramNames[columnName] && !sources[col] {
					c.rulef("query-cache-keys", "%s: cache %s key column %s must appear in index_ref[].columns of %s", where, ref, col, entry.table)
				}
			}
		}
		for _, table := range sortedKeys(q.tableSet()) {
			for _, ref := range cacheRefs {
				if c.cacheEntries[ref].table == table && !containsString(q.Caches, ref) {
					c.rulef("query-cache-coverage", "%s: query references %s and must list cache %s", where, table, ref)
				}
			}
		}
		for _, ref := range sortedArchiveRefs(c.archiveEntries) {
			entry := c.archiveEntries[ref]
			readsSource := false
			for _, tref := range q.TableRefs {
				if tref.Kind == "read" && c.resolveTableID(tref.Table) == entry.source {
					readsSource = true
					break
				}
			}
			if !readsSource || hasQueryArchive(q.Archive, ref) {
				continue
			}
			c.rulef("query-archive-read-coverage", "%s: read of archive source %s must list archive %s", where, entry.source, ref)
		}
		for _, ref := range q.Archive {
			entry, ok := c.archiveEntries[ref.Archive]
			if !ok {
				c.rulef("query-archive-ref", "%s: archive %s is not declared in storage.tables", where, ref.Archive)
				continue
			}
			source := entry.source
			if !ref.HasPromotable {
				c.rulef("query-archive-ref", "%s: archive %s requires promotable", where, ref.Archive)
			} else if ref.Promotable != entry.promotable {
				c.rulef("query-archive-ref", "%s: archive %s promotable=%t must match storage promotable=%t", where, ref.Archive, ref.Promotable, entry.promotable)
			}
			if !q.tableSet()[source] {
				c.rulef("query-archive-ref", "%s: archive source %s is not in query tables", where, source)
				continue
			}
			if ref.Promotable && ref.AgeBy == "" {
				c.rulef("query-archive-ref", "%s: archive %s promotable query requires age_by", where, ref.Archive)
			}
			if !ref.Promotable && ref.AgeBy != "" {
				c.rulef("query-archive-ref", "%s: archive %s age_by is only allowed when promotable is true", where, ref.Archive)
			}
			if ref.Promotable {
				usedArchives[ref.Archive] = true
			}
			if ref.Promotable && ref.AgeBy != entry.ageBy {
				c.rulef("query-archive-ref", "%s: archive %s age_by %q must match storage age_by %q", where, ref.Archive, ref.AgeBy, entry.ageBy)
			}
		}
	}
	for _, ref := range cacheRefs {
		if !usedCaches[ref] {
			c.rulef("storage-cache-used-by", "storage cache %s is not referenced by any query", ref)
		}
	}
	sources := make([]string, 0, len(c.archiveEntries))
	for source := range c.archiveEntries {
		sources = append(sources, source)
	}
	sort.Strings(sources)
	for _, source := range sources {
		if c.archiveEntries[source].promotable && !usedArchives[source] {
			c.rulef("query-archive-used-by", "archive %s is promotable but no query declares archive.promotable:true", source)
		}
	}
}

// sortedArchiveRefs 返回排序后的归档 ID，保证错误输出稳定。
func sortedArchiveRefs(entries map[string]storageArchiveEntry) []string {
	out := make([]string, 0, len(entries))
	for ref := range entries {
		out = append(out, ref)
	}
	sort.Strings(out)
	return out
}

// hasQueryArchive 判断 query.archive 是否已列出指定归档。
func hasQueryArchive(refs []queryArchiveRef, archive string) bool {
	for _, ref := range refs {
		if ref.Archive == archive {
			return true
		}
	}
	return false
}

// cacheKeySources 返回读查询可用于缓存键的列：同表 index_ref[].columns。
func (c *Checker) cacheKeySources(q *queryInfo, table string) map[string]bool {
	out := map[string]bool{}
	for _, ref := range q.IndexRef {
		t, _, ok := contractid.SplitTableIndex(ref.Index)
		if !ok || t != table {
			continue
		}
		for _, col := range ref.Columns {
			out[contractid.TableColumnID(table, col)] = true
		}
	}
	return out
}

// sortedCacheRefs 返回排序后的逻辑缓存引用，保证错误输出稳定。
func (c *Checker) sortedCacheRefs() []string {
	out := make([]string, 0, len(c.cacheEntries))
	for ref := range c.cacheEntries {
		out = append(out, ref)
	}
	sort.Strings(out)
	return out
}
