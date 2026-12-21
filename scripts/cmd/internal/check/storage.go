// storage.go 校验 data/storage.yaml 的存储拓扑：
// tables 按引擎与 database 分组；普通条目内聚 id_generation/description/retention，归档条目用 archive_of；
// caches 记录非权威副本及其缓存保留；objects 按引擎与 bucket 记录对象类别及元数据表列映射；
// 引擎版本、连接池、部署拓扑等运行时配置不在契约内。
// gen_db 只消费 tables.<engine> 的权威表列表，不生成 retention/caches/objects 配置。
package check

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// projectName 读取 contracts/project.yaml 的项目标识；缺失时返回空串。
// 项目文件本身的错误由 platform 单例检查报出，这里只做一次读取缓存，
// 避免每个 cache 条目重复解析同一文件。
func (c *Checker) projectName() string {
	if c.projectNameLoaded {
		return c.projectNameValue
	}
	c.projectNameLoaded = true
	if c.root == "" {
		return ""
	}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/project.yaml"))
	if err != nil {
		return ""
	}
	project, _ := asMap(doc["project"])
	name, _ := project["name"].(string)
	c.projectNameValue = name
	return name
}

// storageEntryFields 是普通表条目的字段集（storage-entry-fields）。
// 当前各引擎没有字段差异；出现差异时再按引擎拆分。
var storageEntryFields = storageFieldSet("table", "id_generation", "description", "retention", "retention_age_by", "retention_unit", "retention_ttl")

// storageArchiveFields 是归档条目的字段集：archive_of 指向原表，promotable 决定能否回迁，
// on_conflict 是回迁冲突策略；归档表名是 tables.<engine> 的 key，不写 table。
var storageArchiveFields = storageFieldSet("archive_of", "description", "promotable", "on_conflict", "retention", "retention_age_by", "retention_unit", "retention_ttl", "age_by", "after_unit", "after")

// storageCacheFields 是非权威副本条目的字段集。
var storageCacheFields = storageFieldSet("cache_of", "key", "retention", "unit", "ttl")

// storageObjectFields 是对象存储条目的字段集；对象存储条目不保存字节与 URL，
// 只声明对象类别与权威元数据表的列映射及通用对象存储策略。
var storageObjectFields = storageFieldSet(
	"table", "description", "key_column",
	"filename_column", "content_type_column", "size_column", "checksum_column", "visibility_column",
	"checksum_algorithm", "min_bytes", "max_bytes", "allowed_content_types",
	"storage_class", "encryption",
	"presign", "multipart", "lifecycle",
)

var storagePresignFields = storageFieldSet("upload_ttl_seconds", "download_ttl_seconds", "max_ttl_seconds")

var storageMultipartFields = storageFieldSet("threshold_bytes", "part_size_bytes", "max_parts")

var storageLifecycleFields = storageFieldSet("expire_after_days", "abort_incomplete_multipart_days")

// storageIdentifierRe 约束 database / 对象契约 ID 的 snake_case 形状。
var storageIdentifierRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// storageBucketRe 约束云对象存储 bucket 名（3-63 位，首尾为小写字母或数字）。
var storageBucketRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

// storageEntry 是一张权威表在 storage.yaml 中的登记。
type storageEntry struct {
	table        string
	engine       string
	database     string
	idGeneration string
	retention    *storageRetention
}

// storageRetention 是扁平化 retention 的解析结果；ttl 为 0 表示未声明。
type storageRetention struct {
	unit string
	ttl  int
}

// storageArchiveEntry 是一条归档条目：把 archive_of 的冷数据封存到 key 对应的归档表；
// promotable 表示归档数据能否回迁热表。
type storageArchiveEntry struct {
	ref            string
	engine         string
	database       string
	name           string
	source         string
	promotable     bool
	onConflict     string
	ageBy          string
	unit           string
	after          int
	retentionAgeBy string
	where          string
}

// storageCacheEntry 是一条逻辑缓存：同表同 key 跨引擎视为同一逻辑缓存。
type storageCacheEntry struct {
	ref   string
	table string
	key   []string
}

// storageUnitMinutes 把保留/归档时长归一化为分钟；未知单位返回 0。
func storageUnitMinutes(unit string, n int) int {
	switch unit {
	case "minutes":
		return n
	case "hours":
		return n * 60
	case "days":
		return n * 1440
	}
	return 0
}

func storageFieldSet(names ...string) map[string]bool {
	out := make(map[string]bool, len(names))
	for _, name := range names {
		out[name] = true
	}
	return out
}

func (c *Checker) checkStorage(tableIDs map[string]string, schema *Schema) {
	rel := "contracts/data/storage.yaml"
	if schema != nil && schema.Targets.Dir != "" && schema.Targets.Glob != "" {
		rel = filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	}
	c.cacheEntries = map[string]storageCacheEntry{}
	c.archiveEntries = map[string]storageArchiveEntry{}
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("storage-registry", "%s: %v", rel, err)
		return
	}
	if schema != nil {
		if err := checkSingletonTargets(schema); err != nil {
			c.rulef("schema.targets", "data.storage: %v", err)
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkStorageFieldSubset(schema)
	}
	c.checkStability(doc, rel)

	rawTables, ok := asMap(doc["tables"])
	if !ok {
		c.rulef("storage-registry", "%s: tables must be a map keyed by engine", rel)
		return
	}
	supported := stringSet(asList(doc["supported_engines"]))
	supportedCache := stringSet(asList(doc["supported_cache_engines"]))
	supportedObject := stringSet(asList(doc["supported_object_engines"]))
	notSupported := stringSet(asList(doc["not_supported_topologies"]))
	for _, name := range sortedStringSetKeys(supported) {
		if notSupported[name] {
			c.rulef("storage-engine", "%s: %s cannot be both supported and not_supported", rel, name)
		}
	}
	for _, name := range sortedStringSetKeys(supportedCache) {
		if notSupported[name] {
			c.rulef("storage-engine", "%s: %s cannot be both supported and not_supported", rel, name)
		}
	}
	for _, name := range sortedStringSetKeys(supportedObject) {
		if notSupported[name] {
			c.rulef("storage-object-engine", "%s: %s cannot be both supported and not_supported", rel, name)
		}
		if supported[name] || supportedCache[name] {
			c.rulef("storage-object-engine", "%s: %s cannot be both a table/cache engine and an object engine", rel, name)
		}
	}
	for _, engine := range sortedAnyKeys(rawTables) {
		if !supported[engine] {
			c.rulef("storage-engine", "%s: tables.%s is not a supported engine", rel, engine)
		}
	}
	for _, engine := range sortedStringSetKeys(supported) {
		if _, ok := rawTables[engine]; !ok {
			c.rulef("storage-engine", "%s: tables.%s is required for supported engine", rel, engine)
		}
	}
	if rawCaches, ok := asMap(doc["caches"]); ok {
		for _, engine := range sortedAnyKeys(rawCaches) {
			if !supportedCache[engine] {
				c.rulef("storage-engine", "%s: caches.%s is not a supported cache engine", rel, engine)
			}
		}
	}
	rawObjects, objectsOK := asMap(doc["objects"])
	if objectsOK {
		for _, engine := range sortedAnyKeys(rawObjects) {
			if !supportedObject[engine] {
				c.rulef("storage-object-engine", "%s: objects.%s is not a supported object engine", rel, engine)
			}
		}
	}
	for _, engine := range sortedStringSetKeys(supportedObject) {
		if _, ok := rawObjects[engine]; !ok {
			c.rulef("storage-object-engine", "%s: objects.%s is required for supported object engine", rel, engine)
		}
	}
	idGenerations := stringSet(asList(doc["id_generation_methods"]))
	entries, archives := c.checkStorageTables(rawTables, tableIDs, idGenerations, rel)
	c.checkStorageArchives(archives, entries, tableIDs)
	c.checkStorageCaches(doc, entries, rel)
	c.checkStorageObjects(doc, entries, rel)
	for _, q := range c.queries {
		for i, ref := range q.Targets {
			q.Targets[i] = c.resolveTableID(ref)
		}
		c.queryTables[q.ID] = q.tableSet()
		for i, ref := range q.Writes {
			q.Writes[i] = c.resolveTableID(ref)
		}
	}
}

// checkStorageTables 校验 tables.<engine>.<database> 的条目形状、覆盖与表级物理事实。
func (c *Checker) checkStorageTables(rawTables map[string]any, tableIDs map[string]string, idGenerations map[string]bool, rel string) (map[string]*storageEntry, []storageArchiveEntry) {
	registered := map[string]*storageEntry{}
	var archives []storageArchiveEntry
	for _, engine := range sortedAnyKeys(rawTables) {
		databases, ok := asMap(rawTables[engine])
		if !ok {
			c.rulef("storage-registry", "%s: tables.%s must be a map keyed by database", rel, engine)
			continue
		}
		if len(databases) == 0 {
			c.rulef("storage-engine", "%s: tables.%s must declare at least one database", rel, engine)
			continue
		}
		for _, database := range sortedAnyKeys(databases) {
			if !storageIdentifierRe.MatchString(database) {
				c.rulef("storage-engine", "%s: tables.%s.%s database name must match %s", rel, engine, database, storageIdentifierRe.String())
			}
			list, ok := asMap(databases[database])
			if !ok {
				c.rulef("storage-registry", "%s: tables.%s.%s must be a map keyed by table ID", rel, engine, database)
				continue
			}
			if len(list) == 0 {
				c.rulef("storage-engine", "%s: tables.%s.%s must declare at least one table entry", rel, engine, database)
				continue
			}
			seen := map[string]bool{}
			for _, key := range sortedAnyKeys(list) {
				where := fmt.Sprintf("%s: tables.%s.%s.%s", rel, engine, database, key)
				entry, ok := asMap(list[key])
				if !ok {
					c.rulef("storage-registry", "%s must be an object", where)
					continue
				}
				_, hasTable := entry["table"]
				archiveOf, hasArchive := entry["archive_of"]
				if hasTable && hasArchive {
					c.rulef("storage-registry", "%s: table and archive_of are mutually exclusive", where)
					continue
				}
				if hasArchive {
					if a := c.parseStorageArchive(engine, database, key, archiveOf, entry, where); a != nil {
						archives = append(archives, *a)
					}
					continue
				}
				for _, key := range sortedAnyKeys(entry) {
					if !storageEntryFields[key] {
						c.rulef("storage-entry-fields", "%s: field %q is not allowed for engine %s", where, key, engine)
					}
				}
				idGeneration, ok := entry["id_generation"].(string)
				if !ok || idGeneration == "" {
					c.rulef("storage-id-generation", "%s: id_generation is required for normal entries", where)
				} else if !idGenerations[idGeneration] {
					c.rulef("storage-id-generation", "%s: id_generation %q is not declared in id_generation_methods", where, idGeneration)
				}
				id, _ := entry["table"].(string)
				if id == "" {
					c.rulef("storage-registry", "%s: table is required", where)
					continue
				}
				if seen[id] {
					c.rulef("storage-registry", "%s: duplicates %s", where, id)
					continue
				}
				seen[id] = true
				if id == c.baseID {
					c.rulef("storage-registry", "%s: %s is the base contract, not a physical table", where, id)
					continue
				}
				if _, ok := tableIDs[id]; !ok {
					c.rulef("storage-registry", "%s: %s does not match any data.tables contract", where, id)
					continue
				}
				if prev, ok := registered[id]; ok {
					c.rulef("storage-engine", "%s: table %s is registered under both %s.%s and %s.%s", where, id, prev.engine, prev.database, engine, database)
					continue
				}
				e := &storageEntry{table: id, engine: engine, database: database, idGeneration: idGeneration}
				if c.storageTables == nil {
					c.storageTables = map[string]string{}
				}
				c.storageTables[contractid.StorageTableID(engine, database, key)] = id
				desc, _ := entry["description"].(string)
				if desc == "" {
					c.rulef("storage-entry-description", "%s: description is required", where)
				} else if summary, _ := c.tableDocs[id]["summary"].(string); desc != summary {
					c.rulef("storage-entry-description", "%s: description %q must equal summary %q", where, desc, summary)
				}
				e.retention = c.parseStorageRetention(entry, where, false)
				c.checkTableRetentionAgeBy(entry, id, where)
				registered[id] = e
			}
		}
	}
	for _, id := range sortedStringMapKeys(tableIDs) {
		if id == c.baseID {
			continue
		}
		if _, ok := registered[id]; !ok {
			c.rulef("storage-registry", "%s: physical table %s is not registered", rel, id)
		}
	}
	return registered, archives
}

// checkStorageCaches 校验非权威副本：条目形状、权威登记与 ttl 上限。
func (c *Checker) checkStorageCaches(doc map[string]any, entries map[string]*storageEntry, rel string) {
	raw, ok := doc["caches"]
	if !ok {
		return
	}
	caches, ok := asMap(raw)
	if !ok {
		c.rulef("storage-registry", "%s: caches must be a map keyed by cache engine", rel)
		return
	}
	for _, engine := range sortedAnyKeys(caches) {
		list, ok := asMap(caches[engine])
		if !ok {
			c.rulef("storage-registry", "%s: caches.%s must be a map keyed by cache key", rel, engine)
			continue
		}
		seen := map[string]bool{}
		for _, cacheKey := range sortedAnyKeys(list) {
			where := fmt.Sprintf("%s: caches.%s.%s", rel, engine, cacheKey)
			entry, ok := asMap(list[cacheKey])
			if !ok {
				c.rulef("storage-registry", "%s must be an object", where)
				continue
			}
			for _, key := range sortedAnyKeys(entry) {
				if !storageCacheFields[key] {
					c.rulef("storage-cache-fields", "%s: field %q is not allowed for cache entries", where, key)
				}
			}
			prefix := cacheKey
			if project := c.projectName(); project != "" && !strings.HasPrefix(prefix, project+":") && !strings.HasPrefix(prefix, project+"-") {
				c.rulef("storage-cache-prefix", "%s: key %q must start with %q or %q", where, prefix, project+":", project+"-")
			}
			id, _ := entry["cache_of"].(string)
			if id == "" {
				c.rulef("storage-registry", "%s: cache_of is required", where)
				continue
			}
			authority, ok := entries[id]
			if !ok {
				c.rulef("storage-registry", "%s: %s is not a registered authority table", where, id)
				continue
			}
			rawKey, ok := entry["key"]
			if !ok {
				c.rulef("storage-cache-key", "%s: key is required", where)
				continue
			}
			keyList, ok := asList2(rawKey)
			if !ok {
				c.rulef("storage-cache-key", "%s: key must be a list", where)
				continue
			}
			keyRefs := stringList(keyList)
			if len(keyRefs) == 0 {
				c.rulef("storage-cache-key", "%s: key must not be empty", where)
				continue
			}
			validKey := true
			seenRefs := map[string]bool{}
			cols := make([]string, 0, len(keyRefs))
			for _, ref := range keyRefs {
				col, ok := cacheKeyColumn(ref, id)
				if !ok {
					c.rulef("storage-cache-key", "%s: key %s is not a column of %s", where, ref, id)
					validKey = false
					continue
				}
				if seenRefs[col] {
					c.rulef("storage-cache-key", "%s: key repeats %s", where, ref)
					validKey = false
					continue
				}
				seenRefs[col] = true
				if !c.columnExists(id, col) {
					c.rulef("storage-cache-key", "%s: key %s is not a column of %s", where, ref, id)
					validKey = false
					continue
				}
				cols = append(cols, ref)
			}
			keyID := id + "\x00" + strings.Join(cols, ",")
			if seen[keyID] {
				c.rulef("storage-cache-key", "%s: duplicates (table,key) %s", where, id)
				continue
			}
			seen[keyID] = true
			if !validKey {
				continue
			}
			ref := contractid.StorageCacheID(engine, cacheKey)
			if c.cacheEntries == nil {
				c.cacheEntries = map[string]storageCacheEntry{}
			}
			if _, ok := c.cacheEntries[ref]; !ok {
				c.cacheEntries[ref] = storageCacheEntry{ref: ref, table: id, key: cols}
			}
			retention := c.parseStorageRetention(entry, where, true)
			if retention == nil || authority.retention == nil || authority.retention.ttl < 1 {
				continue
			}
			if storageUnitMinutes(retention.unit, retention.ttl) > storageUnitMinutes(authority.retention.unit, authority.retention.ttl) {
				c.rulef("storage-ttl-bound", "%s: ttl must not exceed %s retention_ttl", where, id)
			}
		}
	}
}

// checkStorageObjects 校验对象存储条目：engine -> bucket -> 对象契约，绑定权威元数据表列与通用对象存储策略。
func (c *Checker) checkStorageObjects(doc map[string]any, entries map[string]*storageEntry, rel string) {
	raw, ok := doc["objects"]
	if !ok {
		return
	}
	objects, ok := asMap(raw)
	if !ok {
		c.rulef("storage-object-registry", "%s: objects must be a map keyed by object engine", rel)
		return
	}
	for _, engine := range sortedAnyKeys(objects) {
		buckets, ok := asMap(objects[engine])
		if !ok {
			c.rulef("storage-object-registry", "%s: objects.%s must be a map keyed by bucket", rel, engine)
			continue
		}
		if len(buckets) == 0 {
			c.rulef("storage-object-engine", "%s: objects.%s must declare at least one bucket", rel, engine)
			continue
		}
		for _, bucket := range sortedAnyKeys(buckets) {
			if !storageBucketRe.MatchString(bucket) {
				c.rulef("storage-object-engine", "%s: objects.%s.%s bucket name must match %s", rel, engine, bucket, storageBucketRe.String())
			}
			list, ok := asMap(buckets[bucket])
			if !ok {
				c.rulef("storage-object-registry", "%s: objects.%s.%s must be a map keyed by object contract ID", rel, engine, bucket)
				continue
			}
			if len(list) == 0 {
				c.rulef("storage-object-engine", "%s: objects.%s.%s must declare at least one object entry", rel, engine, bucket)
				continue
			}
			tables := map[string]string{}
			for _, objectID := range sortedAnyKeys(list) {
				where := fmt.Sprintf("%s: objects.%s.%s.%s", rel, engine, bucket, objectID)
				if !storageIdentifierRe.MatchString(objectID) {
					c.rulef("storage-object-engine", "%s: object contract ID %q must match %s", where, objectID, storageIdentifierRe.String())
				}
				entry, ok := asMap(list[objectID])
				if !ok {
					c.rulef("storage-object-registry", "%s must be an object", where)
					continue
				}
				for _, key := range sortedAnyKeys(entry) {
					if !storageObjectFields[key] {
						c.rulef("storage-object-fields", "%s: field %q is not allowed for object entries", where, key)
					}
				}
				table, _ := entry["table"].(string)
				if table == "" {
					c.rulef("storage-object-registry", "%s: table is required", where)
					continue
				}
				if _, ok := entries[table]; !ok {
					c.rulef("storage-object-registry", "%s: %s is not a registered authority table", where, table)
					continue
				}
				if prev, ok := tables[table]; ok {
					c.rulef("storage-object-registry", "%s: table %s already has object class %s in bucket %s", where, table, prev, bucket)
					continue
				}
				tables[table] = objectID

				keyRef, _ := entry["key_column"].(string)
				keyCol := ""
				if keyRef == "" {
					c.rulef("storage-object-registry", "%s: key_column is required", where)
				} else if col, ok := c.storageObjectColumn(table, keyRef); !ok {
					c.rulef("storage-object-registry", "%s: key_column %s is not a column of %s", where, keyRef, table)
				} else {
					keyCol = col
					if got := c.storageObjectColumnType(table, col); got != "string" {
						c.rulef("storage-object-registry", "%s: key_column %s must be a string column, got %s", where, keyRef, got)
					}
				}
				seenCols := map[string]bool{}
				if keyCol != "" {
					seenCols[keyCol] = true
				}
				for _, mapping := range []struct {
					field string
					want  string
				}{
					{"filename_column", "string"},
					{"content_type_column", "string"},
					{"size_column", "integer"},
					{"checksum_column", "string"},
					{"visibility_column", "integer"},
				} {
					ref, _ := entry[mapping.field].(string)
					if ref == "" {
						continue
					}
					col, ok := c.storageObjectColumn(table, ref)
					if !ok {
						c.rulef("storage-object-registry", "%s: %s %s is not a column of %s", where, mapping.field, ref, table)
						continue
					}
					if seenCols[col] {
						c.rulef("storage-object-registry", "%s: %s %s repeats column %s", where, mapping.field, ref, col)
						continue
					}
					seenCols[col] = true
					if got := c.storageObjectColumnType(table, col); got != mapping.want {
						c.rulef("storage-object-registry", "%s: %s %s must be a %s column, got %s", where, mapping.field, ref, mapping.want, got)
					}
				}

				checksumColumn, _ := entry["checksum_column"].(string)
				checksumAlgorithm, _ := entry["checksum_algorithm"].(string)
				if checksumColumn != "" && checksumAlgorithm == "" {
					c.rulef("storage-object-policy", "%s: checksum_column requires checksum_algorithm", where)
				}
				if checksumColumn == "" && checksumAlgorithm != "" {
					c.rulef("storage-object-policy", "%s: checksum_algorithm is only allowed with checksum_column", where)
				}

				minBytes, hasMin := storageObjectInt(c, entry, "min_bytes", where)
				if hasMin && minBytes < 0 {
					c.rulef("storage-object-policy", "%s: min_bytes must be >= 0", where)
				}
				maxBytes, hasMax := storageObjectInt(c, entry, "max_bytes", where)
				if hasMax && maxBytes < 1 {
					c.rulef("storage-object-policy", "%s: max_bytes must be >= 1", where)
				}
				if hasMin && hasMax && minBytes > maxBytes {
					c.rulef("storage-object-policy", "%s: min_bytes must not exceed max_bytes", where)
				}
				if rawTypes, ok := entry["allowed_content_types"]; ok {
					types, ok := asList2(rawTypes)
					if !ok || len(types) == 0 {
						c.rulef("storage-object-policy", "%s: allowed_content_types must be a non-empty list", where)
					} else {
						seenTypes := map[string]bool{}
						for _, rawType := range types {
							mime, _ := rawType.(string)
							lower := strings.ToLower(mime)
							if lower != mime || !validStorageObjectMime(lower) {
								c.rulef("storage-object-policy", "%s: allowed_content_types item %q must be MIME type/subtype or wildcard", where, mime)
							}
							if seenTypes[lower] {
								c.rulef("storage-object-policy", "%s: allowed_content_types repeats %q", where, mime)
							}
							seenTypes[lower] = true
						}
					}
				}
				if rawPresign, ok := entry["presign"]; ok {
					presign, ok := asMap(rawPresign)
					if !ok {
						c.rulef("storage-object-policy", "%s.presign must be an object", where)
					} else {
						c.checkObjectNestedFields(presign, storagePresignFields, where+".presign")
						uploadTTL, hasUpload := storageObjectInt(c, presign, "upload_ttl_seconds", where+".presign")
						downloadTTL, hasDownload := storageObjectInt(c, presign, "download_ttl_seconds", where+".presign")
						maxTTL, hasMaxTTL := storageObjectInt(c, presign, "max_ttl_seconds", where+".presign")
						for _, field := range []struct {
							name  string
							value int64
						}{
							{"upload_ttl_seconds", uploadTTL},
							{"download_ttl_seconds", downloadTTL},
							{"max_ttl_seconds", maxTTL},
						} {
							if _, present := presign[field.name]; present && field.value < 1 {
								c.rulef("storage-object-policy", "%s.presign: %s must be >= 1", where, field.name)
							}
						}
						if (hasUpload || hasDownload) && !hasMaxTTL {
							c.rulef("storage-object-policy", "%s.presign: max_ttl_seconds is required when upload/download TTL is declared", where)
						}
						if hasMaxTTL && ((hasUpload && maxTTL < uploadTTL) || (hasDownload && maxTTL < downloadTTL)) {
							c.rulef("storage-object-policy", "%s.presign: max_ttl_seconds must not be less than upload/download TTL", where)
						}
					}
				}
				if rawMultipart, ok := entry["multipart"]; ok {
					multipart, ok := asMap(rawMultipart)
					if !ok {
						c.rulef("storage-object-policy", "%s.multipart must be an object", where)
					} else {
						c.checkObjectNestedFields(multipart, storageMultipartFields, where+".multipart")
						threshold, hasThreshold := storageObjectInt(c, multipart, "threshold_bytes", where+".multipart")
						partSize, hasPart := storageObjectInt(c, multipart, "part_size_bytes", where+".multipart")
						maxParts, hasParts := storageObjectInt(c, multipart, "max_parts", where+".multipart")
						if hasThreshold && threshold < 1 {
							c.rulef("storage-object-policy", "%s.multipart: threshold_bytes must be >= 1", where)
						}
						if hasPart && partSize < 1 {
							c.rulef("storage-object-policy", "%s.multipart: part_size_bytes must be >= 1", where)
						}
						if hasParts && maxParts < 1 {
							c.rulef("storage-object-policy", "%s.multipart: max_parts must be >= 1", where)
						}
						if hasThreshold && hasMax && threshold > maxBytes {
							c.rulef("storage-object-policy", "%s.multipart: threshold_bytes must not exceed max_bytes", where)
						}
						if hasThreshold && hasPart && threshold < partSize {
							c.rulef("storage-object-policy", "%s.multipart: threshold_bytes must not be less than part_size_bytes", where)
						}
						if hasPart && hasParts && hasMax && partSize*maxParts < maxBytes {
							c.rulef("storage-object-policy", "%s.multipart: part_size_bytes * max_parts must cover max_bytes", where)
						}
					}
				}
				if rawLifecycle, ok := entry["lifecycle"]; ok {
					lifecycle, ok := asMap(rawLifecycle)
					if !ok {
						c.rulef("storage-object-policy", "%s.lifecycle must be an object", where)
					} else {
						c.checkObjectNestedFields(lifecycle, storageLifecycleFields, where+".lifecycle")
						for _, field := range []string{"expire_after_days", "abort_incomplete_multipart_days"} {
							if value, present := storageObjectInt(c, lifecycle, field, where+".lifecycle"); present && value < 1 {
								c.rulef("storage-object-policy", "%s.lifecycle: %s must be >= 1", where, field)
							}
						}
					}
				}
			}
		}
	}
}

// checkObjectNestedFields 拒绝对象存储嵌套策略中的未知字段（schema 校验之外的双保险）。
func (c *Checker) checkObjectNestedFields(entry map[string]any, allowed map[string]bool, where string) {
	for _, key := range sortedAnyKeys(entry) {
		if !allowed[key] {
			c.rulef("storage-object-fields", "%s: field %q is not allowed", where, key)
		}
	}
}

// storageObjectColumn 解析并确认列属于对象条目绑定的权威表。
func (c *Checker) storageObjectColumn(table, ref string) (string, bool) {
	t, col, ok := contractid.SplitTableColumn(ref)
	if !ok || t != table || !c.columnExists(t, col) {
		return "", false
	}
	return col, true
}

// storageObjectColumnType 返回列声明类型族；列缺失时返回空串。
func (c *Checker) storageObjectColumnType(table, col string) string {
	meta, ok := c.tableColumns[table][col]
	if !ok {
		return ""
	}
	return c.resolvedColumnType(meta.typ)
}

// storageObjectInt 读取对象条目的可选整数字段；缺失返回 false，类型非法时报告规则错误。
func storageObjectInt(c *Checker, entry map[string]any, field, where string) (int64, bool) {
	raw, ok := entry[field]
	if !ok {
		return 0, false
	}
	value, ok := toInt(raw)
	if !ok {
		c.rulef("storage-object-policy", "%s: %s must be an integer", where, field)
		return 0, false
	}
	return int64(value), true
}

// validStorageObjectMime 接受 type/subtype、type/* 与 */*。
func validStorageObjectMime(value string) bool {
	parts := strings.Split(value, "/")
	if len(parts) != 2 {
		return false
	}
	for _, part := range parts {
		if part == "*" {
			continue
		}
		if part == "" {
			return false
		}
		for _, r := range part {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '+' || r == '-' {
				continue
			}
			return false
		}
	}
	return true
}

// asMapField 用于可选嵌套对象字段。
func asMapField(doc map[string]any, key string) (map[string]any, bool) {
	raw, ok := doc[key]
	if !ok {
		return nil, false
	}
	m, ok := asMap(raw)
	return m, ok
}

// checkStorageFieldSubset 防止 Go 的精确字段集与模板声明的条目键集漂移。
func (c *Checker) checkStorageFieldSubset(schema *Schema) {
	tables, ok := contractspec.FindField(schema.Fields, "tables")
	if !ok {
		c.rulef("schema.types", "data.storage: fields.tables is missing")
		return
	}
	tableKeys := fieldNameSet(tables.ItemFields)
	for name := range storageEntryFields {
		if !tableKeys[name] {
			c.rulef("schema.types", "data.storage: entry field %q is missing from _meta/data.storage.yaml", name)
		}
	}
	for name := range storageArchiveFields {
		if !tableKeys[name] {
			c.rulef("schema.types", "data.storage: archive field %q is missing from _meta/data.storage.yaml", name)
		}
	}
	for name := range tableKeys {
		if !storageEntryFields[name] && !storageArchiveFields[name] {
			c.rulef("schema.types", "data.storage: _meta/data.storage.yaml declares unknown table entry field %q", name)
		}
	}
	caches, ok := contractspec.FindField(schema.Fields, "caches")
	if !ok {
		return
	}
	cacheKeys := fieldNameSet(caches.ItemFields)
	for name := range storageCacheFields {
		if !cacheKeys[name] {
			c.rulef("schema.types", "data.storage: cache field %q is missing from _meta/data.storage.yaml", name)
		}
	}
	for name := range cacheKeys {
		if !storageCacheFields[name] {
			c.rulef("schema.types", "data.storage: _meta/data.storage.yaml declares unknown cache field %q", name)
		}
	}
	objects, ok := contractspec.FindField(schema.Fields, "objects")
	if !ok {
		c.rulef("schema.types", "data.storage: fields.objects is missing")
		return
	}
	objectKeys := fieldNameSet(objects.ItemFields)
	for name := range storageObjectFields {
		if !objectKeys[name] {
			c.rulef("schema.types", "data.storage: object field %q is missing from _meta/data.storage.yaml", name)
		}
	}
	for name := range objectKeys {
		if !storageObjectFields[name] {
			c.rulef("schema.types", "data.storage: _meta/data.storage.yaml declares unknown object field %q", name)
		}
	}
}

func fieldNameSet(fields []Field) map[string]bool {
	out := make(map[string]bool, len(fields))
	for _, f := range fields {
		out[f.Name] = true
	}
	return out
}

// checkTableRetentionAgeBy 校验 retention_age_by 必须指向当前表存在的列；缺省按默认 created_at 处理。
func (c *Checker) checkTableRetentionAgeBy(entry map[string]any, table, where string) {
	ageBy := "created_at"
	if raw, ok := entry["retention_age_by"]; ok {
		value, ok := raw.(string)
		if !ok {
			return // schema 负责类型错误
		}
		if value != "" {
			ageBy = value
		}
	}
	if table != "" && !c.columnExists(table, ageBy) {
		c.rulef("storage-duration", "%s: retention_age_by column %s not found on %s", where, ageBy, table)
	}
}

// parseStorageRetention 解析扁平 retention：retention 是开关，保留单位与时长是同级字段。
func (c *Checker) parseStorageRetention(entry map[string]any, where string, cache bool) *storageRetention {
	raw, ok := entry["retention"]
	if !ok {
		if cache {
			c.rulef("storage-retention", "%s: retention is required for cache entries", where)
		}
		c.rejectRetentionFields(entry, where, cache)
		return nil
	}
	enabled, ok := raw.(bool)
	if !ok {
		c.rulef("storage-retention", "%s: retention must be a boolean", where)
		c.rejectRetentionFields(entry, where, cache)
		return nil
	}
	if !enabled {
		if cache {
			c.rulef("storage-retention", "%s: retention must be true for cache entries", where)
		}
		c.rejectRetentionFields(entry, where, cache)
		return nil
	}
	unitField := "retention_unit"
	if cache {
		unitField = "unit"
	}
	unit := c.retentionUnit(entry, where, unitField)
	if cache {
		rawTTL, ok := entry["ttl"]
		if !ok {
			c.rulef("storage-duration", "%s: ttl is required when retention is true", where)
			return nil
		}
		ttl, ok := toInt(rawTTL)
		if !ok || ttl < 1 {
			c.rulef("storage-duration", "%s: ttl must be an integer >= 1", where)
			return nil
		}
		return &storageRetention{unit: unit, ttl: ttl}
	}
	rawTTL, ok := entry["retention_ttl"]
	if !ok {
		c.rulef("storage-duration", "%s: retention requires retention_ttl", where)
		return &storageRetention{unit: unit}
	}
	ttl, ok := toInt(rawTTL)
	if !ok || ttl < 1 {
		c.rulef("storage-duration", "%s: retention_ttl must be an integer >= 1", where)
	}
	return &storageRetention{unit: unit, ttl: ttl}
}

// rejectRetentionFields 拒绝 retention 未开启时出现的保留字段。
func (c *Checker) rejectRetentionFields(entry map[string]any, where string, cache bool) {
	keys := []string{"retention_unit", "retention_ttl"}
	if cache {
		keys = []string{"unit", "ttl"}
	}
	for _, key := range keys {
		if _, ok := entry[key]; ok {
			c.rulef("storage-retention", "%s: %s is only allowed when retention is true", where, key)
		}
	}
}

// retentionUnit 校验并返回 unit / retention_unit；缺失或非法时返回空串。
func (c *Checker) retentionUnit(entry map[string]any, where, field string) string {
	rawUnit, ok := entry[field]
	if !ok {
		c.rulef("storage-duration", "%s: %s is required when retention is true", where, field)
		return ""
	}
	unit, ok := rawUnit.(string)
	if !ok {
		c.rulef("storage-duration", "%s: %s must be a string", where, field)
		return ""
	}
	if unit != "minutes" && unit != "hours" && unit != "days" {
		c.rulef("storage-duration", "%s: %s must be minutes/hours/days, got %q", where, field, unit)
		return ""
	}
	return unit
}

// parseStorageArchive 解析归档条目：archive_of 指向原表，归档表名是条目 key。
func (c *Checker) parseStorageArchive(engine, database, id string, rawArchiveOf any, entry map[string]any, where string) *storageArchiveEntry {
	archiveOf, _ := rawArchiveOf.(string)
	if archiveOf == "" {
		c.rulef("storage-archive-source", "%s: archive_of must be a non-empty table ID", where)
		return nil
	}
	if desc, _ := entry["description"].(string); strings.TrimSpace(desc) == "" {
		c.rulef("storage-entry-description", "%s: description is required", where)
	}
	for _, key := range sortedAnyKeys(entry) {
		if !storageArchiveFields[key] {
			c.rulef("storage-archive-fields", "%s: field %q is not allowed for archive entries", where, key)
		}
	}
	promotable := false
	if rawPromotable, ok := entry["promotable"]; !ok {
		c.rulef("storage-archive-source", "%s: promotable is required", where)
	} else if p, ok := rawPromotable.(bool); !ok {
		c.rulef("storage-archive-source", "%s: promotable must be a boolean", where)
	} else {
		promotable = p
	}
	onConflict := ""
	if raw, ok := entry["on_conflict"]; ok {
		switch v, _ := raw.(string); v {
		case "skip", "overwrite", "error":
			onConflict = v
		default:
			c.rulef("storage-archive-source", "%s: on_conflict must be skip/overwrite/error", where)
		}
	}
	if promotable {
		if _, ok := entry["on_conflict"]; !ok {
			c.rulef("storage-archive-source", "%s: promotable archive requires on_conflict", where)
		}
	} else if _, ok := entry["on_conflict"]; ok {
		c.rulef("storage-archive-source", "%s: on_conflict is only allowed when promotable is true", where)
	}
	ref := contractid.StorageTableID(engine, database, id)
	name := id
	c.parseStorageRetention(entry, where, false)
	ageBy := "created_at"
	if rawAgeBy, ok := entry["age_by"].(string); ok && rawAgeBy != "" {
		ageBy = rawAgeBy
	}
	afterUnit, _ := entry["after_unit"].(string)
	if afterUnit != "minutes" && afterUnit != "hours" && afterUnit != "days" {
		c.rulef("storage-archive-source", "%s: after_unit must be minutes/hours/days, got %q", where, afterUnit)
	}
	rawAfter, ok := entry["after"]
	if !ok {
		c.rulef("storage-archive-source", "%s: after is required", where)
		return nil
	}
	after, ok := toInt(rawAfter)
	if !ok || after < 1 {
		c.rulef("storage-archive-source", "%s: after must be an integer >= 1", where)
		return nil
	}
	retentionAgeBy := "created_at"
	if rawAgeBy, ok := entry["retention_age_by"].(string); ok && rawAgeBy != "" {
		retentionAgeBy = rawAgeBy
	}
	return &storageArchiveEntry{ref: ref, engine: engine, database: database, name: name, source: archiveOf, promotable: promotable, onConflict: onConflict, ageBy: ageBy, unit: afterUnit, after: after, retentionAgeBy: retentionAgeBy, where: where}
}

// checkStorageArchives 校验归档条目：原表已登记、一表一条、表名唯一、age_by 存在。
func (c *Checker) checkStorageArchives(archives []storageArchiveEntry, registered map[string]*storageEntry, tableIDs map[string]string) {
	sources := map[string]string{}
	names := map[string]string{}
	physical := map[string]string{}
	for _, id := range sortedStringMapKeys(tableIDs) {
		if id == c.baseID {
			continue
		}
		if name := c.physicalTableName(id); name != "" {
			physical[name] = id
		}
	}
	for _, a := range archives {
		authority, ok := registered[a.source]
		if !ok {
			c.rulef("storage-archive-ref", "%s: archive_of %s is not a registered authority table", a.where, a.source)
			continue
		}
		if a.engine != authority.engine || a.database != authority.database {
			c.rulef("storage-archive-ref", "%s: archive must be in the same engine/database as %s (got %s.%s, want %s.%s)", a.where, a.source, a.engine, a.database, authority.engine, authority.database)
			continue
		}
		if prev, ok := sources[a.source]; ok {
			c.rulef("storage-archive-ref", "%s: %s already has archive %s", a.where, a.source, prev)
			continue
		}
		sources[a.source] = a.name
		if prev, ok := names[a.name]; ok {
			c.rulef("storage-archive-ref", "%s: archive table %s already declared by %s", a.where, a.name, prev)
			continue
		}
		names[a.name] = a.where
		if prev, ok := physical[a.name]; ok {
			c.rulef("storage-archive-ref", "%s: archive table %s conflicts with physical table %s", a.where, a.name, prev)
		}
		if _, ok := c.tableColumns[a.source][a.ageBy]; !ok {
			c.rulef("storage-archive-ref", "%s: age_by column %s not found on %s", a.where, a.ageBy, a.source)
		}
		retentionAgeBy := a.retentionAgeBy
		if retentionAgeBy == "" {
			retentionAgeBy = "created_at"
		}
		if _, ok := c.tableColumns[a.source][retentionAgeBy]; !ok {
			c.rulef("storage-duration", "%s: retention_age_by column %s not found on %s", a.where, retentionAgeBy, a.source)
		}
		if c.archiveEntries == nil {
			c.archiveEntries = map[string]storageArchiveEntry{}
		}
		c.archiveEntries[a.ref] = a
	}
}

// cacheKeyColumn 解析缓存 key：支持 account_id、col.account_id 与完整列引用。
func cacheKeyColumn(ref, table string) (string, bool) {
	t, col, ok := contractid.SplitTableColumn(ref)
	if !ok || t != table {
		return "", false
	}
	return col, true
}

// physicalTableName 取物理表名；缺失时回退到契约 ID 的 file stem。
func (c *Checker) physicalTableName(id string) string {
	if table, ok := asMap(c.tableDocs[id]["table"]); ok {
		if name, _ := table["name"].(string); name != "" {
			return name
		}
	}
	return strings.TrimPrefix(id, "data.tables.")
}

func sortedAnyKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedStringSetKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedStringMapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
