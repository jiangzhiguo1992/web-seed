// Package graph 计算 query 入边并写回 table/model/query 的反向索引。
//
// gen-graph 维护生成物 table.entities、table.references/referenced_by、table.queries、
// model.includes/included_by/queries、query.used_by 与 storage 普通条目 description；
// checker 负责双向对账。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/check"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
)

type TableUsedBy struct {
	Entities     []string
	Queries      []string
	References   []string
	ReferencedBy []string
	Indexes      map[string][]string
}

type EntityRelation struct {
	Field       string
	Entity      string
	Cardinality string
}

func relationKey(entity, field string) string {
	return entity + "\x00" + field
}

type EntityUsedBy struct {
	Queries    []string
	Includes   []EntityRelation
	IncludedBy []EntityRelation
}

type Snapshot struct {
	Tables              map[string]TableUsedBy
	Entities            map[string]EntityUsedBy
	Queries             map[string][]string // query ID → service item IDs
	Enums               map[string][]string // enum ID → entity/capability/step IDs
	EnumLifecycles      map[string][]string // enum ID → lifecycle IDs
	Validations         map[string][]string // validation ID → service item IDs
	Constraints         map[string][]string // constraint ID → query IDs
	TableSummaries      map[string]string   // table ID → summary；storage 普通条目的 description
	TableFiles          map[string]string
	EntityFiles         map[string]string
	QueryFiles          map[string][]string             // query file → query IDs in item order
	QueryCRUD           map[string]*QueryCRUD           // query file → 列级 CRUD 反向索引
	QueryTableFields    map[string][]QueryTableFields   // query file → 每查询的生成表字段
	QueryStorageFields  map[string][]QueryStorageFields // query file → 每查询的生成归档/缓存字段
	EnumFiles           map[string][]string             // enum file → enum IDs in item order
	Pages               map[string]PageRefs             // page ID → 入边/出边
	PageFiles           map[string]string
	Anchors             *Anchors
	ConfigParams        map[string]ConfigParamLineage // 参数全路径（不含 platform.configs. 前缀）→ 计划应用位置
	PermissionUsedCount map[string]int                // permission 全限定 ID → requirements 中的引用次数
	StorageTableUsedBy  map[string][]string           // platform.access records.tables[].table → audits 绑定 id 集合
}

type tableSet struct {
	entities     map[string]bool
	queries      map[string]bool
	references   map[string]bool
	referencedBy map[string]bool
	indexUsedBy  map[string]map[string]bool
}

type entitySet struct {
	queries    map[string]bool
	includes   map[string]EntityRelation
	includedBy map[string]EntityRelation
}

// scanTarget 是 _meta targets 的扫描路径与 ID 模板。
type scanTarget struct {
	dir  string
	glob string
	id   string
}

// resolveTarget 从 contracts/_meta/*.yaml 读取按文件派生的类型 targets。
// 生产路径必须严格：缺失/重复/解析失败/targets 不完整都直接报错，避免静默清空 used_by。
func resolveTarget(root, typ string) (scanTarget, error) {
	return resolveMetaTarget(root, typ, true)
}

// resolveSingletonTarget 读取单文件契约的 targets：id 固定，不包含 <file>。
func resolveSingletonTarget(root, typ string) (scanTarget, error) {
	return resolveMetaTarget(root, typ, false)
}

func resolveMetaTarget(root, typ string, requireFile bool) (scanTarget, error) {
	files, err := filepath.Glob(filepath.Join(root, "contracts/_meta/*.yaml"))
	if err != nil {
		return scanTarget{}, err
	}
	var found *scanTarget
	var foundPath string
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return scanTarget{}, err
		}
		var head struct {
			ID      string `yaml:"id"`
			Targets struct {
				Dir  string `yaml:"dir"`
				Glob string `yaml:"glob"`
				ID   string `yaml:"id"`
			} `yaml:"targets"`
		}
		if err := yaml.Unmarshal(b, &head); err != nil {
			return scanTarget{}, fmt.Errorf("%s: %w", file, err)
		}
		if got, ok := contractspec.MetaTypeFromID(head.ID); !ok || got != typ {
			continue
		}
		if found != nil {
			return scanTarget{}, fmt.Errorf("duplicate meta type %q: %s and %s", typ, foundPath, file)
		}
		if head.Targets.Dir == "" || head.Targets.Glob == "" || head.Targets.ID == "" {
			return scanTarget{}, fmt.Errorf("%s: targets.dir/glob/id must not be empty", file)
		}
		if requireFile && !strings.Contains(head.Targets.ID, "<file>") {
			return scanTarget{}, fmt.Errorf("%s: targets.id must contain <file>", file)
		}
		if !requireFile && (strings.Contains(head.Targets.ID, "<file>") || strings.Contains(head.Targets.Glob, "*")) {
			return scanTarget{}, fmt.Errorf("%s: singleton targets must use a fixed file, got id=%q glob=%q", file, head.Targets.ID, head.Targets.Glob)
		}
		found = &scanTarget{dir: head.Targets.Dir, glob: head.Targets.Glob, id: head.Targets.ID}
		foundPath = file
	}
	if found == nil {
		return scanTarget{}, fmt.Errorf("no meta target for type %q under contracts/_meta", typ)
	}
	return *found, nil
}

// Compute 扫描 tables/entities/queries/methods，计算反向索引。
func Compute(root string) (*Snapshot, error) {
	tableTarget, err := resolveTarget(root, "data.tables")
	if err != nil {
		return nil, err
	}
	entityTarget, err := resolveTarget(root, "data.entities")
	if err != nil {
		return nil, err
	}
	queryTarget, err := resolveTarget(root, "data.queries")
	if err != nil {
		return nil, err
	}
	serviceTarget, err := resolveTarget(root, "cap.services")
	if err != nil {
		return nil, err
	}
	for name, target := range map[string]scanTarget{
		"data.tables": tableTarget, "data.entities": entityTarget, "data.queries": queryTarget,
		"cap.services": serviceTarget,
	} {
		info, err := os.Stat(filepath.Join(root, target.dir))
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s: missing %s target dir %s", root, name, target.dir)
		}
	}
	storageRefs, err := loadStorageRefs(root)
	if err != nil {
		return nil, err
	}
	storageRefByTable := check.StorageRefByTable(storageRefs)
	archivesByTable, cachesByTable, err := loadStorageCRUDRefs(root)
	if err != nil {
		return nil, err
	}
	tables := map[string]*tableSet{}
	entities := map[string]*entitySet{}
	tableFiles := map[string]string{}
	entityFiles := map[string]string{}
	queryFiles := map[string][]string{}
	queryTableFields := map[string][]QueryTableFields{}
	queryStorageFields := map[string][]QueryStorageFields{}
	queryCRUDEntries := map[string][]queryCRUDQuery{}
	queryCRUDScopes := map[string][]QueryCRUDTable{}
	queryCRUDNames := map[string]string{}
	queryServices := map[string]map[string]bool{}
	validationServices := map[string]map[string]bool{}
	constraintQueries := map[string]map[string]bool{}

	tableIDTemplate := contractspec.Targets{ID: tableTarget.id}
	tableDocs := map[string]map[string]any{}
	tableSummaries := map[string]string{}
	tableUnique := map[string][][]string{}
	tableIndexColumns := map[string]map[string][]string{}
	for _, f := range glob(root, filepath.Join(tableTarget.dir, tableTarget.glob)) {
		if filepath.Base(f) == "_base.yaml" {
			continue
		}
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		id := tableIDTemplate.FileID(filepath.Base(f))
		if id == "" {
			continue
		}
		tableDocs[id] = doc
		if summary, _ := doc["summary"].(string); summary != "" {
			tableSummaries[id] = summary
		}
		tables[id] = &tableSet{entities: map[string]bool{}, queries: map[string]bool{}, references: map[string]bool{}, referencedBy: map[string]bool{}, indexUsedBy: map[string]map[string]bool{}}
		tableFiles[id] = rel(root, f)
		uniqueSets := [][]string{{"id"}}
		for _, raw := range asList(doc["indexes"]) {
			idx, _ := asMap(raw)
			uniqueFlag, _ := idx["unique"].(bool)
			liveOnly, _ := idx["live_only"].(bool)
			cols := stringList(idx["columns"])
			if uniqueFlag && !liveOnly && len(cols) > 0 {
				uniqueSets = append(uniqueSets, cols)
			}
		}
		tableUnique[id] = uniqueSets
		indexCols := map[string][]string{"pk": {"id"}}
		for _, raw := range asList(doc["indexes"]) {
			idx, _ := asMap(raw)
			if name, _ := idx["id"].(string); name != "" {
				indexCols[name] = stringList(idx["columns"])
			}
		}
		tableIndexColumns[id] = indexCols
	}
	tableColumns, err := loadTableColumns(root, tableTarget.dir, tableDocs, storageRefs)
	if err != nil {
		return nil, err
	}
	// constraints：先登记全部声明的约束，再接收 query.constraints 入边。
	for id, doc := range tableDocs {
		for _, raw := range asList(doc["constraints"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name != "" {
				constraintQueries[contractid.TableConstraintID(id, name)] = map[string]bool{}
			}
		}
	}
	// table.referenced_by：把每条列级 references 的源列登记到目标表。
	for id, doc := range tableDocs {
		for _, raw := range asList(doc["columns"]) {
			col, _ := asMap(raw)
			ref, _ := asMap(col["references"])
			target, _ := ref["column"].(string)
			targetTable, _, ok := contractid.SplitTableColumn(target)
			if !ok {
				continue
			}
			name, _ := col["id"].(string)
			if name == "" {
				continue
			}
			if ts := tables[targetTable]; ts != nil {
				ts.referencedBy[contractid.TableColumnID(id, name)] = true
				tables[id].references[target] = true
			} else {
				return nil, fmt.Errorf("%s: columns.%s.references target %s is not a data.tables contract", tableFiles[id], name, target)
			}
		}
	}
	entityIDTemplate := contractspec.Targets{ID: entityTarget.id}
	entityDocs := map[string]map[string]any{}
	for _, f := range glob(root, filepath.Join(entityTarget.dir, entityTarget.glob)) {
		if filepath.Base(f) == "_base.yaml" {
			continue
		}
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		id := entityIDTemplate.FileID(filepath.Base(f))
		if id == "" {
			continue
		}
		entityDocs[id] = doc
		entities[id] = &entitySet{queries: map[string]bool{}, includes: map[string]EntityRelation{}, includedBy: map[string]EntityRelation{}}
		entityFiles[id] = rel(root, f)
		model, _ := asMap(doc["model"])
		for _, ref := range stringList(model["tables"]) {
			table := storageRefs[ref]
			if table == "" {
				table = ref
			}
			ts := tables[table]
			if ts == nil {
				return nil, fmt.Errorf("%s: model.tables %s is not a data.tables contract", entityFiles[id], ref)
			}
			ts.entities[id] = true
		}
	}
	// validation：先登记全部声明的校验，再接收 service step.validations 入边。
	for id, doc := range entityDocs {
		for _, raw := range asList(doc["validation"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name != "" {
				validationServices[contractid.EntityValidationID(id, name)] = map[string]bool{}
			}
		}
	}
	// model.included_by：把关系字段的来源实体登记到目标实体。
	for id, doc := range entityDocs {
		for _, raw := range asList(doc["fields"]) {
			field, _ := asMap(raw)
			typ, _ := field["type"].(string)
			targetID := entityTypeID(typ)
			if targetID == "" {
				continue
			}
			src, _ := asMap(field["source"])
			if _, ok := asMap(src["join"]); !ok {
				continue
			}
			target := entities[targetID]
			if target == nil {
				name, _ := field["id"].(string)
				return nil, fmt.Errorf("%s: fields.%s type %s is not a data.entities contract", entityFiles[id], name, typ)
			}
			card := relationCardinalityFromDoc(field, tableUnique)
			if card == "" {
				continue
			}
			fieldID, _ := field["id"].(string)
			fieldName, _ := field["id"].(string)
			key := relationKey(targetID, fieldID)
			target.includedBy[relationKey(id, fieldID)] = EntityRelation{Field: fieldName, Entity: id, Cardinality: inverseCardinality(card)}
			entities[id].includes[key] = EntityRelation{Field: fieldName, Entity: targetID, Cardinality: card}
		}
	}
	queryIDTemplate := contractspec.Targets{ID: queryTarget.id}
	seenQueries := map[string]string{}
	for _, f := range glob(root, filepath.Join(queryTarget.dir, queryTarget.glob)) {
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		fileID := queryIDTemplate.FileID(filepath.Base(f))
		fileRel := rel(root, f)
		crudDoc, _ := asMap(doc["crud"])
		queryCRUDScopes[fileRel] = queryCRUDTableEntries(crudDoc)
		queryCRUDNames[fileRel], _ = crudDoc["name"].(string)
		for _, raw := range asList(doc["queries"]) {
			m, ok := asMap(raw)
			if !ok {
				continue
			}
			name, _ := m["id"].(string)
			qid := contractspec.QueryID(fileID, name)
			if qid == "" {
				continue
			}
			if prev, ok := seenQueries[qid]; ok {
				return nil, fmt.Errorf("duplicate query id %s: %s and %s", qid, prev, rel(root, f))
			}
			seenQueries[qid] = rel(root, f)
			queryFiles[fileRel] = append(queryFiles[fileRel], qid)
			queryCRUDEntries[fileRel] = append(queryCRUDEntries[fileRel], queryCRUDQuery{Name: name, Refs: queryTableEntries(m)})
			tableFields := QueryTableFields{ID: name}
			storageFields := QueryStorageFields{ID: name}
			seenStorageTables := map[string]bool{}
			for _, rawTable := range asList(m["tables"]) {
				tm, _ := asMap(rawTable)
				table, _ := tm["table"].(string)
				kind, _ := tm["kind"].(string)
				if table == "" {
					continue
				}
				resolved := storageRefs[table]
				if resolved == "" {
					resolved = table
				}
				if !seenStorageTables[resolved] {
					seenStorageTables[resolved] = true
					storageFields.Caches = append(storageFields.Caches, cachesByTable[resolved]...)
				}
				if kind == "read" {
					storageFields.Archive = append(storageFields.Archive, archivesByTable[resolved]...)
				}
				entry := QueryTableFieldsEntry{Kind: kind}
				switch kind {
				case "delete":
					entry.References = check.QueryTableDeleteReferences(tableDocs, storageRefByTable, resolved)
				case "update":
					redundancy, touched := check.QueryTableUpdateRedundancy(tableDocs, storageRefByTable, resolved, stringList(tm["columns"]))
					if touched {
						entry.Redundancy = redundancy
						entry.EmitRedundancy = true
					}
				}
				tableFields.Tables = append(tableFields.Tables, entry)
			}
			sort.Strings(storageFields.Caches)
			storageFields.Caches = uniqueStrings(storageFields.Caches)
			sort.Strings(storageFields.Archive)
			storageFields.Archive = uniqueStrings(storageFields.Archive)
			queryStorageFields[fileRel] = append(queryStorageFields[fileRel], storageFields)
			for _, rawC := range asList(m["constraints"]) {
				cid, _ := rawC.(string)
				if cid == "" {
					continue
				}
				if constraintQueries[cid] == nil {
					return nil, fmt.Errorf("%s: constraints %s is not a data.tables.*.ck_* constraint", fileRel, cid)
				}
				constraintQueries[cid][qid] = true
			}
			for _, ref := range queryTableRefs(m) {
				t := storageRefs[ref]
				if t == "" {
					t = ref
				}
				if ts := tables[t]; ts != nil {
					ts.queries[qid] = true
					// model.queries 是「操作本实体映射表的查询」：反向挂到该表映射的每个 entity。
					for entityID := range ts.entities {
						if es := entities[entityID]; es != nil {
							es.queries[qid] = true
						}
					}
				}
			}
			for _, entityID := range queryEntityRefsFromRaw(m) {
				es := entities[entityID]
				if es == nil {
					return nil, fmt.Errorf("%s: query %s references entity %s which is not a data.entities contract", fileRel, name, entityID)
				}
				es.queries[qid] = true
			}
			for _, rawRef := range asList(m["index_ref"]) {
				ref, _ := asMap(rawRef)
				index, _ := ref["index"].(string)
				table, name, ok := contractid.SplitTableIndex(index)
				// 索引无法解析时保留原声明，让 checker 报引用错误，避免生成器把列清空。
				cols := stringList(ref["columns"])
				if ok {
					if name == "pk" {
						cols = []string{"id"}
					} else if found, exists := tableIndexColumns[table][name]; exists {
						cols = append([]string{}, found...)
					}
				}
				tableFields.IndexRef = append(tableFields.IndexRef, QueryIndexRefFields{Index: index, Columns: cols})
				if !ok || name == "pk" {
					continue
				}
				if ts := tables[table]; ts != nil {
					if ts.indexUsedBy[name] == nil {
						ts.indexUsedBy[name] = map[string]bool{}
					}
					ts.indexUsedBy[name][qid] = true
				}
			}
			queryTableFields[fileRel] = append(queryTableFields[fileRel], tableFields)
		}
	}

	queryCRUD := map[string]*QueryCRUD{}
	for file, queries := range queryCRUDEntries {
		crud, err := buildQueryCRUD(file, queryCRUDScopes[file], queries, tableColumns, storageRefs, archivesByTable, cachesByTable)
		if err != nil {
			return nil, err
		}
		crud.Name = queryCRUDNames[file]
		queryCRUD[file] = crud
	}
	for _, f := range glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)) {
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		if fileID == "" {
			continue
		}
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			name, _ := item["id"].(string)
			if name == "" {
				continue
			}
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				stepID, _ := step["id"].(string)
				if kind, _ := step["kind"].(string); kind == "query" {
					query, _ := asMap(step["query"])
					if qid, _ := query["ref"].(string); qid != "" && stepID != "" {
						if queryServices[qid] == nil {
							queryServices[qid] = map[string]bool{}
						}
						queryServices[qid][contractid.ServiceStepID(fileID, name, stepID)] = true
					}
				}
				for _, rawV := range asList(step["validations"]) {
					vid, _ := rawV.(string)
					if vid == "" {
						continue
					}
					if validationServices[vid] == nil {
						return nil, fmt.Errorf("%s: validations %s is not a data.entities.* validation", rel(root, f), vid)
					}
					if stepID != "" {
						validationServices[vid][contractid.ServiceStepID(fileID, name, stepID)] = true
					}
				}
			}
		}
	}

	for file, crud := range queryCRUD {
		steps := map[string]bool{}
		for _, qid := range queryFiles[file] {
			for stepID := range queryServices[qid] {
				steps[stepID] = true
			}
		}
		crud.Services = sortedKeys(steps)
	}

	// validation：flow step 与 service step 共用 data.entities.validation.used_by 反向索引。
	if flowTarget, err := resolveTarget(root, "feature.flows"); err == nil {
		for _, f := range glob(root, filepath.Join(flowTarget.dir, flowTarget.glob)) {
			doc, err := loadYAML(f)
			if err != nil {
				return nil, err
			}
			flowID, _ := doc["id"].(string)
			for _, rawOp := range asList(doc["operations"]) {
				op, _ := asMap(rawOp)
				opID, _ := op["id"].(string)
				for _, rawStep := range asList(op["steps"]) {
					step, _ := asMap(rawStep)
					stepID, _ := step["id"].(string)
					if flowID == "" || opID == "" || stepID == "" {
						continue
					}
					fullStepID := flowID + ".operations." + opID + ".steps." + stepID
					for _, rawV := range asList(step["validations"]) {
						vid, _ := rawV.(string)
						if vid == "" {
							continue
						}
						if validationServices[vid] == nil {
							return nil, fmt.Errorf("%s: flow step %s validations %s is not a data.entities.* validation", rel(root, f), fullStepID, vid)
						}
						validationServices[vid][fullStepID] = true
					}
				}
			}
		}
	}

	anchors, err := computeAnchors(root, serviceTarget)
	if err != nil {
		return nil, err
	}
	pageRefs, pageFiles, err := computePageRefs(root)
	if err != nil {
		return nil, err
	}
	configParams, err := loadConfigLineage(root)
	if err != nil {
		return nil, err
	}
	permissionUsedCount, err := loadPermissionUsedCount(root)
	if err != nil {
		return nil, err
	}
	storageTableUsedBy, err := loadAccessStorageTableUsedBy(root)
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{
		Anchors:             anchors,
		Pages:               pageRefs,
		PageFiles:           pageFiles,
		ConfigParams:        configParams,
		PermissionUsedCount: permissionUsedCount,
		StorageTableUsedBy:  storageTableUsedBy,
		Tables:              map[string]TableUsedBy{},
		Entities:            map[string]EntityUsedBy{},
		Queries:             map[string][]string{},
		Validations:         map[string][]string{},
		Constraints:         map[string][]string{},
		TableSummaries:      tableSummaries,
		TableFiles:          tableFiles,
		EntityFiles:         entityFiles,
		QueryFiles:          queryFiles,
		QueryCRUD:           queryCRUD,
		QueryTableFields:    queryTableFields,
		QueryStorageFields:  queryStorageFields,
	}
	for id, ts := range tables {
		indexes := map[string][]string{}
		for name, qs := range ts.indexUsedBy {
			indexes[name] = sortedKeys(qs)
		}
		snap.Tables[id] = TableUsedBy{Entities: sortedKeys(ts.entities), Queries: sortedKeys(ts.queries), References: sortedKeys(ts.references), ReferencedBy: sortedKeys(ts.referencedBy), Indexes: indexes}
	}
	for id, es := range entities {
		snap.Entities[id] = EntityUsedBy{Queries: sortedKeys(es.queries), Includes: sortedRelations(es.includes), IncludedBy: sortedRelations(es.includedBy)}
	}
	for id, qs := range queryServices {
		snap.Queries[id] = sortedKeys(qs)
	}
	for id, ss := range validationServices {
		snap.Validations[id] = sortedKeys(ss)
	}
	for id, qs := range constraintQueries {
		snap.Constraints[id] = sortedKeys(qs)
	}
	return snap, nil
}

// AddEnums 计算枚举 used_by 并登记 enum 文件。
// 只在完整仓库上调用：它需要 checker 解析 entity/capability 的引用。
func (s *Snapshot) AddEnums(root string) error {
	enumTarget, err := resolveTarget(root, "data.enums")
	if err != nil {
		return err
	}
	usedBy, lifecycles, err := check.EnumRefs(root)
	if err != nil {
		return err
	}
	files := map[string][]string{}
	for _, f := range glob(root, filepath.Join(enumTarget.dir, enumTarget.glob)) {
		doc, err := loadYAML(f)
		if err != nil {
			return err
		}
		relFile := rel(root, f)
		fileID, _ := doc["id"].(string)
		var ids []string
		for _, raw := range asList(doc["enums"]) {
			m, _ := asMap(raw)
			if name, _ := m["id"].(string); name != "" {
				ids = append(ids, contractid.EnumID(fileID, name))
			}
		}
		files[relFile] = ids
	}
	s.Enums = usedBy
	s.EnumLifecycles = lifecycles
	s.EnumFiles = files
	return nil
}

// Write 把 table.queries / model.queries / query.used_by / method.used_by.flows 写回文件。
func (s *Snapshot) Write(root string) ([]string, error) {
	var changed []string
	for _, id := range sortedFileKeys(s.TableFiles) {
		file := s.TableFiles[id]
		ok, err := syncNestedListFile(filepath.Join(root, file), "table", "extends", "entities", s.Tables[id].Entities)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
		ok, err = syncNestedListFile(filepath.Join(root, file), "table", "entities", "references", s.Tables[id].References)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
		ok, err = syncNestedListFile(filepath.Join(root, file), "table", "references", "referenced_by", s.Tables[id].ReferencedBy)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
		ok, err = syncNestedListFile(filepath.Join(root, file), "table", "referenced_by", "queries", s.Tables[id].Queries)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	for _, id := range sortedFileKeys(s.TableFiles) {
		file := s.TableFiles[id]
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return changed, err
		}
		for _, raw := range asList(doc["constraints"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			ok, err := syncItemFieldBlock(filepath.Join(root, file), "constraints", "id", name, "used_by", s.Constraints[contractid.TableConstraintID(id, name)])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
		for _, raw := range asList(doc["indexes"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			ok, err := syncItemFieldBlock(filepath.Join(root, file), "indexes", "id", name, "used_by", s.Tables[id].Indexes[name])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, id := range sortedFileKeys(s.EntityFiles) {
		file := s.EntityFiles[id]
		ok, err := syncNestedRelationListFile(filepath.Join(root, file), "model", "tables", "includes", s.Entities[id].Includes, true)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
		ok, err = syncNestedRelationListFile(filepath.Join(root, file), "model", "includes", "included_by", s.Entities[id].IncludedBy, false)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
		ok, err = syncNestedListFile(filepath.Join(root, file), "model", "included_by", "queries", s.Entities[id].Queries)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	for _, id := range sortedFileKeys(s.EntityFiles) {
		file := s.EntityFiles[id]
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return changed, err
		}
		for _, raw := range asList(doc["validation"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			ok, err := syncItemFieldBlock(filepath.Join(root, file), "validation", "id", name, "used_by", s.Validations[contractid.EntityValidationID(id, name)])
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedQueryFiles(s.QueryFiles) {
		ids := s.QueryFiles[file]
		usedBy := make([][]string, len(ids))
		for i, qid := range ids {
			usedBy[i] = s.Queries[qid]
		}
		ok, err := syncQueryUsedByFile(filepath.Join(root, file), usedBy)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
		if crud := s.QueryCRUD[file]; crud != nil {
			ok, err := syncQueryCRUDFile(filepath.Join(root, file), crud)
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
		if fields := s.QueryTableFields[file]; fields != nil {
			ok, err := syncQueryTableFieldsFile(filepath.Join(root, file), fields)
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
		if fields := s.QueryStorageFields[file]; fields != nil {
			ok, err := syncQueryStorageFieldsFile(filepath.Join(root, file), fields)
			if err != nil {
				return changed, err
			}
			if ok {
				changed = append(changed, file)
			}
		}
	}
	for _, file := range sortedQueryFiles(s.EnumFiles) {
		ids := s.EnumFiles[file]
		usedBy := make([][]string, len(ids))
		lifecycles := make([][]string, len(ids))
		for i, id := range ids {
			usedBy[i] = s.Enums[id]
			lifecycles[i] = s.EnumLifecycles[id]
		}
		ok, err := syncEnumFieldsFile(filepath.Join(root, file), lifecycles, usedBy)
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	for _, id := range sortedFileKeys(s.PageFiles) {
		file := s.PageFiles[id]
		ok, err := syncPageRefsFile(filepath.Join(root, file), s.Pages[id])
		if err != nil {
			return changed, err
		}
		if ok {
			changed = append(changed, file)
		}
	}
	if s.Anchors != nil {
		files, err := s.Anchors.Write(root)
		if err != nil {
			return changed, err
		}
		changed = append(changed, files...)
	}
	ok, err := syncStorageDescriptions(root, s.TableSummaries)
	if err != nil {
		return changed, err
	}
	if ok {
		changed = append(changed, storageRel)
	}
	if ok, err := s.syncPermissionUsedCount(root); err != nil {
		return changed, err
	} else if ok {
		changed = append(changed, rbacFile)
	}
	if ok, err := s.syncAccessStorageTableUsedBy(root); err != nil {
		return changed, err
	} else if ok {
		changed = append(changed, accessFile)
	}
	featureChanged, err := writeFeatureDerived(root)
	if err != nil {
		return changed, err
	}
	changed = append(changed, featureChanged...)
	return changed, nil
}

// Check 返回与计算结果不一致的反向索引；不写文件。
func (s *Snapshot) Check(root string) ([]string, error) {
	var drift []string
	for _, id := range sortedFileKeys(s.TableFiles) {
		file := s.TableFiles[id]
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		gotEntities, entitiesPresent := nestedListValue(doc, "table", "entities")
		wantEntities := s.Tables[id].Entities
		if !entitiesPresent || !sameSet(gotEntities, wantEntities) {
			drift = append(drift, fmt.Sprintf("%s: table.entities must be %v, got %v", file, wantEntities, gotEntities))
		}
		gotRefsOut, refsOutPresent := nestedListValue(doc, "table", "references")
		wantRefsOut := s.Tables[id].References
		if !refsOutPresent || !sameSet(gotRefsOut, wantRefsOut) {
			drift = append(drift, fmt.Sprintf("%s: table.references must be %v, got %v", file, wantRefsOut, gotRefsOut))
		}
		gotRefs, refsPresent := nestedListValue(doc, "table", "referenced_by")
		wantRefs := s.Tables[id].ReferencedBy
		if !refsPresent || !sameSet(gotRefs, wantRefs) {
			drift = append(drift, fmt.Sprintf("%s: table.referenced_by must be %v, got %v", file, wantRefs, gotRefs))
		}
		got, queriesPresent := nestedListValue(doc, "table", "queries")
		want := s.Tables[id].Queries
		if !queriesPresent || !sameSet(got, want) {
			drift = append(drift, fmt.Sprintf("%s: table.queries must be %v, got %v", file, want, got))
		}
		for _, raw := range asList(doc["constraints"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			gotUsed := stringList(m["used_by"])
			wantUsed := s.Constraints[contractid.TableConstraintID(id, name)]
			if !sameSet(gotUsed, wantUsed) {
				drift = append(drift, fmt.Sprintf("%s: constraints[%s].used_by must be %v, got %v", file, name, wantUsed, gotUsed))
			}
		}
		for _, raw := range asList(doc["indexes"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			gotUsed := stringList(m["used_by"])
			wantUsed := s.Tables[id].Indexes[name]
			if !sameSet(gotUsed, wantUsed) {
				drift = append(drift, fmt.Sprintf("%s: indexes[%s].used_by must be %v, got %v", file, name, wantUsed, gotUsed))
			}
		}
	}
	for _, id := range sortedFileKeys(s.EntityFiles) {
		file := s.EntityFiles[id]
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		gotIncludes, includesPresent := nestedRelationListValue(doc, "model", "includes")
		wantIncludes := s.Entities[id].Includes
		if !includesPresent || !sameRelations(gotIncludes, wantIncludes) {
			drift = append(drift, fmt.Sprintf("%s: model.includes must be %v, got %v", file, formatRelations(wantIncludes), formatRelations(gotIncludes)))
		}
		gotIncluded, includedPresent := nestedRelationListValue(doc, "model", "included_by")
		wantIncluded := s.Entities[id].IncludedBy
		if !includedPresent || !sameRelations(gotIncluded, wantIncluded) {
			drift = append(drift, fmt.Sprintf("%s: model.included_by must be %v, got %v", file, formatRelations(wantIncluded), formatRelations(gotIncluded)))
		}
		got, queriesPresent := nestedListValue(doc, "model", "queries")
		want := s.Entities[id].Queries
		if !queriesPresent || !sameSet(got, want) {
			drift = append(drift, fmt.Sprintf("%s: model.queries must be %v, got %v", file, want, got))
		}
		for _, raw := range asList(doc["validation"]) {
			m, _ := asMap(raw)
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			gotUsed := stringList(m["used_by"])
			wantUsed := s.Validations[contractid.EntityValidationID(id, name)]
			if !sameSet(gotUsed, wantUsed) {
				drift = append(drift, fmt.Sprintf("%s: validation[%s].used_by must be %v, got %v", file, name, wantUsed, gotUsed))
			}
		}
	}
	for _, file := range sortedQueryFiles(s.QueryFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		ids := s.QueryFiles[file]
		got := queryItemUsedBy(doc)
		if len(got) != len(ids) {
			drift = append(drift, fmt.Sprintf("%s: query count changed, run make gen-graph", file))
			continue
		}
		for i, qid := range ids {
			want := s.Queries[qid]
			if !sameSet(got[i], want) {
				drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", file, qid, want, got[i]))
			}
		}
		if crud := s.QueryCRUD[file]; crud != nil {
			msg, err := queryCRUDDrift(filepath.Join(root, file), file, crud)
			if err != nil {
				return nil, err
			}
			if msg != "" {
				drift = append(drift, msg)
			}
		}
		if fields := s.QueryTableFields[file]; fields != nil {
			msg, err := queryTableFieldsDrift(filepath.Join(root, file), file, fields)
			if err != nil {
				return nil, err
			}
			if msg != "" {
				drift = append(drift, msg)
			}
		}
		if fields := s.QueryStorageFields[file]; fields != nil {
			msg, err := queryStorageDrift(filepath.Join(root, file), file, fields)
			if err != nil {
				return nil, err
			}
			if msg != "" {
				drift = append(drift, msg)
			}
		}
	}
	for _, file := range sortedQueryFiles(s.EnumFiles) {
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		ids := s.EnumFiles[file]
		got := enumItemUsedBy(doc)
		gotLifecycles := enumItemLifecycles(doc)
		lifecyclePresent := enumItemLifecyclePresent(doc)
		if len(got) != len(ids) {
			drift = append(drift, fmt.Sprintf("%s: enum count changed, run make gen-graph", file))
			continue
		}
		for i, id := range ids {
			want := s.Enums[id]
			if !sameSet(got[i], want) {
				drift = append(drift, fmt.Sprintf("%s: %s.used_by must be %v, got %v", file, id, want, got[i]))
			}
			if wantLifecycles := s.EnumLifecycles[id]; !lifecyclePresent[i] || !sameSet(gotLifecycles[i], wantLifecycles) {
				drift = append(drift, fmt.Sprintf("%s: %s.lifecycles must be %v, got %v", file, id, wantLifecycles, gotLifecycles[i]))
			}
		}
	}
	for _, id := range sortedFileKeys(s.PageFiles) {
		file := s.PageFiles[id]
		doc, err := loadYAML(filepath.Join(root, file))
		if err != nil {
			return nil, err
		}
		want := s.Pages[id]
		got, present := pageRefsValue(doc)
		if !present || !samePageRefs(got.Entry, want.Entry) || !samePageRefs(got.Exit, want.Exit) ||
			!samePageRefs(got.Pages, want.Pages) || !samePageRefs(got.Iframes, want.Iframes) || !samePageRefs(got.Popups, want.Popups) {
			drift = append(drift, fmt.Sprintf("%s: %s.routes must be entry=%s exit=%s pages=%s iframes=%s popups=%s, got entry=%s exit=%s pages=%s iframes=%s popups=%s; run make gen-graph",
				file, id, formatPageRefs(want.Entry), formatPageRefs(want.Exit), formatPageRefs(want.Pages), formatPageRefs(want.Iframes), formatPageRefs(want.Popups),
				formatPageRefs(got.Entry), formatPageRefs(got.Exit), formatPageRefs(got.Pages), formatPageRefs(got.Iframes), formatPageRefs(got.Popups)))
		}
	}
	if s.Anchors != nil {
		anchors, err := s.Anchors.Check(root)
		if err != nil {
			return nil, err
		}
		drift = append(drift, anchors...)
	}
	storageDrift, err := storageDescriptionDrift(root, s.TableSummaries)
	if err != nil {
		return nil, err
	}
	drift = append(drift, storageDrift...)
	permissionDrift, err := s.permissionUsedCountDrift(root)
	if err != nil {
		return nil, err
	}
	drift = append(drift, permissionDrift...)
	accessStorageDrift, err := s.accessStorageTableUsedByDrift(root)
	if err != nil {
		return nil, err
	}
	drift = append(drift, accessStorageDrift...)
	featureDrift, err := checkFeatureDerived(root)
	if err != nil {
		return nil, err
	}
	drift = append(drift, featureDrift...)
	return drift, nil
}

func syncNestedListFile(path, parentKey, afterKey, childKey string, values []string) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	cur, present := nestedListValue(doc, parentKey, childKey)
	if present && sameSet(cur, values) {
		return false, nil
	}
	out, err := applyNestedList(src, parentKey, afterKey, childKey, values)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, writeAtomic(path, out)
}

// syncNestedRelationListFile 写入关系对象列表；用 flow mapping 保持一行一项。
// fieldFirst=true 渲染 { field, entity, cardinality }（includes）；false 渲染 { entity, field, cardinality }（included_by）。
func syncNestedRelationListFile(path, parentKey, afterKey, childKey string, values []EntityRelation, fieldFirst bool) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if cur, present := nestedRelationListValue(doc, parentKey, childKey); present && sameRelations(cur, values) {
		return false, nil
	}
	items := make([]string, len(values))
	for i, v := range values {
		if fieldFirst {
			items[i] = fmt.Sprintf("{ field: %s, entity: %s, cardinality: %s }", v.Field, v.Entity, v.Cardinality)
		} else {
			items[i] = fmt.Sprintf("{ entity: %s, field: %s, cardinality: %s }", v.Entity, v.Field, v.Cardinality)
		}
	}
	out, err := applyNestedList(src, parentKey, afterKey, childKey, items)
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, writeAtomic(path, out)
}

func nestedRelationListValue(doc map[string]any, parentKey, childKey string) ([]EntityRelation, bool) {
	p, ok := asMap(doc[parentKey])
	if !ok {
		return nil, false
	}
	raw, ok := p[childKey]
	if !ok {
		return nil, false
	}
	var out []EntityRelation
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		out = append(out, EntityRelation{
			Field:       stringValue(m["field"]),
			Entity:      stringValue(m["entity"]),
			Cardinality: stringValue(m["cardinality"]),
		})
	}
	return out, true
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func sameRelations(a, b []EntityRelation) bool {
	if len(a) != len(b) {
		return false
	}
	index := map[string]string{}
	for _, r := range a {
		index[relationKey(r.Entity, r.Field)] = r.Cardinality
	}
	for _, r := range b {
		if index[relationKey(r.Entity, r.Field)] != r.Cardinality {
			return false
		}
	}
	return true
}

func formatRelations(values []EntityRelation) string {
	out := make([]string, len(values))
	for i, r := range values {
		out[i] = r.Entity + "." + r.Field + "(" + r.Cardinality + ")"
	}
	return "[" + strings.Join(out, ", ") + "]"
}

func syncQueryUsedByFile(path string, usedBy [][]string) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	got := queryItemUsedBy(doc)
	if len(got) == len(usedBy) {
		ok := true
		for i := range got {
			if !sameSet(got[i], usedBy[i]) {
				ok = false
				break
			}
		}
		if ok {
			return false, nil
		}
	}
	out := src
	for i := len(usedBy) - 1; i >= 0; i-- {
		out, err = applyListItemUsedBy(out, "queries", "index_ref", i, usedBy[i])
		if err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
	}
	return true, writeAtomic(path, out)
}

func syncEnumFieldsFile(path string, lifecycles, usedBy [][]string) (bool, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	doc := map[string]any{}
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	got := enumItemUsedBy(doc)
	gotLifecycles := enumItemLifecycles(doc)
	if len(got) == len(usedBy) {
		ok := true
		for i := range got {
			if !sameSet(got[i], usedBy[i]) || !sameSet(gotLifecycles[i], lifecycles[i]) {
				ok = false
				break
			}
		}
		if ok {
			return false, nil
		}
	}
	out := src
	for i := len(usedBy) - 1; i >= 0; i-- {
		out, err = applyListItemList(out, "enums", i, "lifecycles", "description", "    ", lifecycles[i])
		if err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
		out, err = applyListItemList(out, "enums", i, "used_by", "values", "    ", usedBy[i])
		if err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
	}
	return true, writeAtomic(path, out)
}

func writeAtomic(path string, out []byte) error {
	out = yamlstyle.SpaceEmptyCollections(out)
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".graph-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(info.Mode()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// nestedListValue 读取 table/model 下的列表字段，并区分“缺失”与“空列表”。
func nestedListValue(doc map[string]any, parentKey, childKey string) ([]string, bool) {
	p, ok := asMap(doc[parentKey])
	if !ok {
		return nil, false
	}
	raw, ok := p[childKey]
	if !ok {
		return nil, false
	}
	return stringList(raw), true
}

// queryItemUsedBy 按 queries 列表顺序返回每项的 used_by。
func queryItemUsedBy(doc map[string]any) [][]string {
	var out [][]string
	for _, raw := range asList(doc["queries"]) {
		m, _ := asMap(raw)
		out = append(out, stringList(m["used_by"]))
	}
	return out
}

func enumItemUsedBy(doc map[string]any) [][]string {
	var out [][]string
	for _, raw := range asList(doc["enums"]) {
		m, _ := asMap(raw)
		out = append(out, stringList(m["used_by"]))
	}
	return out
}

func enumItemLifecycles(doc map[string]any) [][]string {
	var out [][]string
	for _, raw := range asList(doc["enums"]) {
		m, _ := asMap(raw)
		out = append(out, stringList(m["lifecycles"]))
	}
	return out
}

func enumItemLifecyclePresent(doc map[string]any) []bool {
	var out []bool
	for _, raw := range asList(doc["enums"]) {
		m, _ := asMap(raw)
		_, ok := m["lifecycles"]
		out = append(out, ok)
	}
	return out
}

// applyNestedList 在 parentKey 指向的 mapping 内替换或插入 childKey 列表。
func applyNestedList(src []byte, parentKey, afterKey, childKey string, values []string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty document")
	}
	root := doc.Content[0]
	_, parentEnd, parent, ok := topLevelNode(root, parentKey, totalLines(src))
	if !ok || parent.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("missing %s mapping", parentKey)
	}
	block := renderListBlock("  ", childKey, values)
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	if start, boundary, found := mappingKeyBoundary(parent, childKey, parentEnd); found {
		end := trimTrailingBlankComments(lines, start, boundary)
		return yamlstyle.SpaceEmptyCollections(replaceLines(lines, start, end, block)), nil
	}
	return yamlstyle.SpaceEmptyCollections(insertLines(lines, mappingInsertLine(parent, afterKey, parentEnd, lines), block)), nil
}

// applyListItemUsedBy 在 parentKey[itemIndex] 的 item 内替换或插入 used_by。
func applyListItemUsedBy(src []byte, parentKey, afterKey string, itemIndex int, values []string) ([]byte, error) {
	return applyListItemList(src, parentKey, itemIndex, "used_by", afterKey, "    ", values)
}

func applyListItemList(src []byte, parentKey string, itemIndex int, field, afterKey, indent string, values []string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("empty document")
	}
	root := doc.Content[0]
	_, seqEnd, seq, ok := topLevelNode(root, parentKey, totalLines(src))
	if !ok || seq.Kind != yaml.SequenceNode || itemIndex >= len(seq.Content) {
		return nil, fmt.Errorf("missing %s[%d]", parentKey, itemIndex)
	}
	item := seq.Content[itemIndex]
	if item.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s[%d] must be a mapping", parentKey, itemIndex)
	}
	itemEnd := seqEnd
	if itemIndex+1 < len(seq.Content) {
		if next := seq.Content[itemIndex+1].Line; next > item.Line {
			itemEnd = next
		}
	}
	block := renderListBlock(indent, field, values)
	lines := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")
	if start, boundary, found := mappingKeyBoundary(item, field, itemEnd); found {
		end := trimTrailingBlankComments(lines, start, boundary)
		return replaceLines(lines, start, end, block), nil
	}
	return insertLines(lines, mappingInsertLine(item, afterKey, itemEnd, lines), block), nil
}

func topLevelNode(root *yaml.Node, key string, total int) (int, int, *yaml.Node, bool) {
	if root.Kind != yaml.MappingNode {
		return 0, 0, nil, false
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != key {
			continue
		}
		start := root.Content[i].Line
		end := total + 1
		if i+2 < len(root.Content) {
			if next := root.Content[i+2].Line; next > start {
				end = next
			}
		}
		return start, end, root.Content[i+1], true
	}
	return 0, 0, nil, false
}

// mappingKeyBoundary 返回 key 所在行（1-based）与未裁剪的边界行（exclusive）。
// 边界取下一个同级 key 或 parentEnd；不依赖 blockEnd，避免多行 flow 的闭合符被漏掉。
func mappingKeyBoundary(m *yaml.Node, key string, parentEnd int) (int, int, bool) {
	start, boundary, _, ok := mappingKeyLookup(m, key, parentEnd)
	return start, boundary, ok
}

func mappingKeyLookup(m *yaml.Node, key string, parentEnd int) (int, int, *yaml.Node, bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return 0, 0, nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != key {
			continue
		}
		start := m.Content[i].Line
		end := parentEnd
		if i+2 < len(m.Content) {
			if next := m.Content[i+2].Line; next > start {
				end = next
			}
		}
		return start, end, m.Content[i+1], true
	}
	return 0, 0, nil, false
}

func mappingInsertLine(m *yaml.Node, afterKey string, parentEnd int, lines []string) int {
	if afterKey != "" {
		if start, boundary, ok := mappingKeyBoundary(m, afterKey, parentEnd); ok {
			return trimTrailingBlankComments(lines, start, boundary)
		}
	}
	if len(m.Content) >= 2 {
		return blockEnd(m.Content[len(m.Content)-1], parentEnd)
	}
	return m.Line + 1
}

func blockEnd(n *yaml.Node, fallback int) int {
	switch n.Kind {
	case yaml.MappingNode, yaml.SequenceNode:
		if len(n.Content) == 0 {
			return n.Line + 1
		}
		return blockEnd(n.Content[len(n.Content)-1], fallback)
	case yaml.ScalarNode:
		return n.Line + strings.Count(n.Value, "\n") + 1
	default:
		return fallback
	}
}

func totalLines(src []byte) int {
	n := strings.Count(string(src), "\n")
	if !strings.HasSuffix(string(src), "\n") {
		n++
	}
	return n
}

func replaceLines(lines []string, start, end int, block []string) []byte {
	if start < 1 {
		start = 1
	}
	if end > len(lines)+1 {
		end = len(lines) + 1
	}
	before := append([]string{}, lines[:start-1]...)
	after := append([]string{}, lines[end-1:]...)
	out := append(before, block...)
	out = append(out, after...)
	return []byte(strings.Join(out, "\n") + "\n")
}

func insertLines(lines []string, at int, block []string) []byte {
	if at < 1 {
		at = 1
	}
	if at > len(lines)+1 {
		at = len(lines) + 1
	}
	for at > 1 && strings.TrimSpace(lines[at-2]) == "" {
		at--
	}
	before := append([]string{}, lines[:at-1]...)
	after := append([]string{}, lines[at-1:]...)
	out := append(before, block...)
	out = append(out, after...)
	return []byte(strings.Join(out, "\n") + "\n")
}

func renderListBlock(indent, key string, values []string) []string {
	if len(values) == 0 {
		return []string{indent + key + ": [ ]"}
	}
	out := []string{indent + key + ":"}
	for _, v := range values {
		out = append(out, indent+"  - "+v)
	}
	return out
}

func glob(root, pattern string) []string {
	files, _ := filepath.Glob(filepath.Join(root, pattern))
	sort.Strings(files)
	return files
}

func rel(root, path string) string {
	r, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(r)
}

func loadYAML(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return doc, nil
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

// asStringMap 兼容 YAML 数字键（如 HTTP status 200）导致的 map[any]any。
func asStringMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	if m, ok := v.(map[any]any); ok {
		out := make(map[string]any, len(m))
		for key, value := range m {
			out[fmt.Sprint(key)] = value
		}
		return out
	}
	return nil
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// queryTableRefs 读取查询的 tables；兼容旧 string 形状，生产契约使用 {table, kind, columns}。
func queryTableRefs(m map[string]any) []string {
	var out []string
	for _, raw := range asList(m["tables"]) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
			continue
		}
		tm, ok := asMap(raw)
		if !ok {
			continue
		}
		if s, _ := tm["table"].(string); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// queryEntityRefsFromRaw 收集 params/returns 的 type 中直接引用的 entity ID。
func queryEntityRefsFromRaw(m map[string]any) []string {
	set := map[string]bool{}
	add := func(raw any) {
		if typ, ok := raw.(string); ok {
			if id := entityTypeID(typ); id != "" {
				set[id] = true
			}
		}
	}
	for _, raw := range asList(m["params"]) {
		p, _ := asMap(raw)
		add(p["type"])
	}
	for _, raw := range asList(m["returns"]) {
		r, _ := asMap(raw)
		add(r["type"])
	}
	return sortedKeys(set)
}

func stringList(v any) []string {
	var out []string
	for _, raw := range asList(v) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedRelations(set map[string]EntityRelation) []EntityRelation {
	out := make([]EntityRelation, 0, len(set))
	for _, rel := range set {
		out = append(out, rel)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Entity != out[j].Entity {
			return out[i].Entity < out[j].Entity
		}
		return out[i].Field < out[j].Field
	})
	return out
}

func sortedFileKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedQueryFiles(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]bool{}
	for _, s := range a {
		seen[s] = true
	}
	for _, s := range b {
		if !seen[s] {
			return false
		}
	}
	return true
}

// relationCardinalityFromDoc 从实体字段与表唯一索引推导关系基数；through 固定 many_to_many。
// join.from/to 为等长列列表，按列集合匹配单列或复合唯一索引。
func relationCardinalityFromDoc(field map[string]any, tableUnique map[string][][]string) string {
	src, _ := asMap(field["source"])
	join, _ := asMap(src["join"])
	if join == nil {
		return ""
	}
	if _, ok := asMap(join["through"]); ok {
		return "many_to_many"
	}
	from := stringList(join["from"])
	to := stringList(join["to"])
	if len(from) == 0 || len(from) != len(to) {
		return ""
	}
	fromTable, fromCols, ok1 := joinSideColumns(from)
	toTable, toCols, ok2 := joinSideColumns(to)
	if !ok1 || !ok2 {
		return ""
	}
	fromUnique := uniqueSetExists(tableUnique[fromTable], fromCols)
	toUnique := uniqueSetExists(tableUnique[toTable], toCols)
	switch {
	case fromUnique && toUnique:
		return "one_to_one"
	case fromUnique:
		return "one_to_many"
	case toUnique:
		return "many_to_one"
	}
	return ""
}

func joinSideColumns(refs []string) (string, []string, bool) {
	table := ""
	var cols []string
	for _, ref := range refs {
		t, col, ok := contractid.SplitTableColumn(ref)
		if !ok || (table != "" && t != table) {
			return "", nil, false
		}
		table = t
		cols = append(cols, col)
	}
	return table, cols, table != "" && len(cols) > 0
}

func uniqueSetExists(sets [][]string, cols []string) bool {
	want := map[string]bool{}
	for _, c := range cols {
		want[c] = true
	}
	for _, set := range sets {
		if len(set) != len(want) {
			continue
		}
		ok := true
		for _, c := range set {
			if !want[c] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func inverseCardinality(card string) string {
	switch card {
	case "one_to_many":
		return "many_to_one"
	case "many_to_one":
		return "one_to_many"
	}
	return card
}

// entityTypeID 从实体字段 type 提取目标 entity ID，兼容 *T、List<T> 与 _types.structures.list<T>。
func entityTypeID(typ string) string {
	typ = strings.TrimSpace(typ)
	typ = strings.TrimPrefix(typ, "*")
	if strings.HasPrefix(typ, "_types.structures.list<") && strings.HasSuffix(typ, ">") {
		typ = "List<" + strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "_types.structures.list<"), ">")) + ">"
	}
	if strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
		typ = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "List<"), ">"))
		typ = strings.TrimPrefix(typ, "*")
	}
	if strings.HasPrefix(typ, "data.entities.") {
		return typ
	}
	return ""
}

// loadStorageCRUDRefs 读取 storage 的归档/缓存反向索引：data.tables ID → storage ID 列表。
// crud.tables[].archives/caches 由 storage 的 archive_of/cache_of 反推，不读手写值。
func loadStorageCRUDRefs(root string) (map[string][]string, map[string][]string, error) {
	doc, err := loadYAML(filepath.Join(root, "contracts/data/storage.yaml"))
	if err != nil {
		if os.IsNotExist(err) {
			return map[string][]string{}, map[string][]string{}, nil
		}
		return nil, nil, err
	}
	archives := map[string][]string{}
	caches := map[string][]string{}
	tables, _ := asMap(doc["tables"])
	for engine, rawDatabases := range tables {
		databases, _ := asMap(rawDatabases)
		for database, raw := range databases {
			entries, _ := asMap(raw)
			for key, rawEntry := range entries {
				entry, _ := asMap(rawEntry)
				if entry == nil {
					continue
				}
				if source, _ := entry["archive_of"].(string); source != "" {
					archives[source] = append(archives[source], contractid.StorageTableID(engine, database, key))
				}
			}
		}
	}
	cacheEngines, _ := asMap(doc["caches"])
	for engine, raw := range cacheEngines {
		entries, _ := asMap(raw)
		for key, rawEntry := range entries {
			entry, _ := asMap(rawEntry)
			if entry == nil {
				continue
			}
			if source, _ := entry["cache_of"].(string); source != "" {
				caches[source] = append(caches[source], contractid.StorageCacheID(engine, key))
			}
		}
	}
	for table := range archives {
		sort.Strings(archives[table])
	}
	for table := range caches {
		sort.Strings(caches[table])
	}
	return archives, caches, nil
}

// loadStorageRefs 读取 data.storage.tables 的 storage ID -> data.tables ID 映射。
func loadStorageRefs(root string) (map[string]string, error) {
	doc, err := loadYAML(filepath.Join(root, "contracts/data/storage.yaml"))
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	out := map[string]string{}
	tables, _ := asMap(doc["tables"])
	for engine, rawDatabases := range tables {
		databases, _ := asMap(rawDatabases)
		for database, raw := range databases {
			entries, _ := asMap(raw)
			for key, rawEntry := range entries {
				entry, _ := asMap(rawEntry)
				if entry == nil {
					continue
				}
				if _, archive := entry["archive_of"]; archive {
					continue
				}
				table, _ := entry["table"].(string)
				if table != "" {
					out[contractid.StorageTableID(engine, database, key)] = table
				}
			}
		}
	}
	return out, nil
}
