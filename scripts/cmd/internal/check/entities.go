// entities.go 校验 data.entities：实体到表的投影、字段、身份、关系、校验与反向索引。
//
// 实体是读模型：字段必须能投影回物理列；多表合成只读，JOIN 由 query 负责。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

const (
	baseEntityID   = "data.entities.base"
	baseEntityPath = "contracts/data/entities/_base.yaml"
)

// columnMeta 是物理表的有效列元数据（含继承列）。
type columnMeta struct {
	typ         string
	nullable    bool
	primaryKey  bool
	sensitivity string
}

// entityJoinPair 是一对按位置配对的连接列，用于支持单列与复合关系 join。
type entityJoinPair struct {
	FromRef    string
	FromTable  string
	FromColumn string
	ToRef      string
	ToTable    string
	ToColumn   string
}

// entityFieldInfo 是实体字段（标量或关系）的解析结果。
type entityFieldInfo struct {
	Name              string
	ColumnTable       string
	Column            string
	SourceColumnRef   string
	SourceDescription string
	HasSource         bool
	HasType           bool
	Type              string
	Nullable          bool
	HasNullable       bool
	Sensitivity       string
	HasSensitivity    bool
	JSONName          string
	HasJSONName       bool
	Export            bool
	HasExport         bool
	Description       string
	HasDescription    bool
	IsRelation        bool
	IsList            bool
	TargetID          string
	HasJoin           bool
	JoinFromRefs      []string
	JoinToRefs        []string
	JoinPairs         []entityJoinPair
	HasThrough        bool
	ThroughTable      string
	ThroughFromRefs   []string
	ThroughToRefs     []string
	FromBase          bool
	OverridesBase     bool
	BaseRedeclared    bool
}

// entityInfo 保存单个 entity 的解析结果，供跨文件检查复用。
type entityInfo struct {
	ID          string
	Rel         string
	Doc         map[string]any
	Name        string
	OwnerModule string
	Tables      []string
	Primary     string
	Fields      []entityFieldInfo
}

// entityDoc 保存原始文件，供结构校验使用。
type entityDoc struct {
	rel    string
	fileID string
	doc    map[string]any
}

func baseColumnMeta() map[string]columnMeta {
	return map[string]columnMeta{
		"id":         {typ: "_types.customs.Id", primaryKey: true},
		"status":     {typ: "_types.basics.integer.32"},
		"created_at": {typ: "_types.basics.timestamp.long"},
		"updated_at": {typ: "_types.basics.timestamp.long"},
		"deleted_at": {typ: "_types.basics.timestamp.long", nullable: true},
	}
}

func cloneColumnMeta(src map[string]columnMeta) map[string]columnMeta {
	out := make(map[string]columnMeta, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// loadTableColumns 构建每张物理表的有效列（含继承），并记录物理表名。
func (c *Checker) loadTableColumns(tableIDs map[string]string) {
	c.tableColumns = map[string]map[string]columnMeta{}
	c.tableColumns[c.baseID] = baseColumnMeta()
	docs := map[string]map[string]any{}
	for id, rel := range tableIDs {
		if id == c.baseID {
			continue
		}
		doc, err := c.loadYAML(filepath.Join(c.root, rel))
		if err != nil {
			continue
		}
		docs[id] = doc
	}
	base := baseColumnMeta()
	var resolve func(id string, stack map[string]bool) map[string]columnMeta
	resolve = func(id string, stack map[string]bool) map[string]columnMeta {
		out := cloneColumnMeta(base)
		if stack[id] {
			return out
		}
		stack[id] = true
		doc := docs[id]
		if doc != nil {
			for _, parent := range extendsList(doc) {
				if parent == c.baseID || docs[parent] == nil {
					continue
				}
				for name, meta := range resolve(parent, stack) {
					out[name] = meta
				}
			}
			for _, raw := range asList(doc["columns"]) {
				m, ok := asMap(raw)
				if !ok {
					continue
				}
				name, _ := m["id"].(string)
				if name == "" {
					continue
				}
				if _, isBase := base[name]; isBase {
					continue
				}
				typ, _ := m["type"].(string)
				if typ == "" {
					typ = "string"
				}
				meta := columnMeta{typ: typ}
				meta.nullable, _ = m["nullable"].(bool)
				meta.primaryKey, _ = m["primary_key"].(bool)
				meta.sensitivity, _ = m["sensitivity"].(string)
				meta.sensitivity = normalizeSensitivity(meta.sensitivity)
				out[name] = meta
			}
		}
		delete(stack, id)
		return out
	}
	for id := range docs {
		c.tableColumns[id] = resolve(id, map[string]bool{})
	}
}

// loadEntities 读取 entity 文件并建立解析索引；结构错误在 checkEntities 中报。
func (c *Checker) loadEntities(schema *Schema) {
	c.entityDocs = nil
	c.entityBaseDoc = nil
	c.entityBaseFields = nil
	c.entities = map[string]*entityInfo{}
	c.entityOrder = nil
	if doc, err := c.loadYAML(filepath.Join(c.root, baseEntityPath)); err == nil {
		c.entityBaseDoc = doc
		c.entityBaseFields = parseEntityBaseFields(doc)
	}
	if schema.Targets.Dir == "" || schema.Targets.Glob == "" {
		return
	}
	files := glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob))
	sort.Strings(files)
	for _, file := range files {
		if filepath.Base(file) == "_base.yaml" {
			continue
		}
		rel := relPath(c.root, file)
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		fileID := schema.Targets.FileID(filepath.Base(file))
		if fileID == "" {
			fileID = strings.TrimSuffix(rel, filepath.Ext(rel))
		}
		c.entityDocs = append(c.entityDocs, entityDoc{rel: rel, fileID: fileID, doc: doc})
		e := c.parseEntity(doc, rel)
		if e.ID == "" {
			continue
		}
		if _, exists := c.entities[e.ID]; !exists {
			c.entities[e.ID] = e
			c.entityOrder = append(c.entityOrder, e.ID)
		}
	}
}

func parseEntityBaseFields(doc map[string]any) []entityFieldInfo {
	var out []entityFieldInfo
	for _, raw := range asList(doc["fields"]) {
		m, ok := asMap(raw)
		if !ok {
			continue
		}
		f := parseEntityField(m)
		if f == nil {
			continue
		}
		f.FromBase = true
		out = append(out, *f)
	}
	return out
}

// parseEntityField 解析字段的公共部分；标量/关系变体在 checkEntityFields 中收窄。
func parseEntityField(m map[string]any) *entityFieldInfo {
	name, _ := m["id"].(string)
	if name == "" {
		return nil
	}
	f := &entityFieldInfo{Name: name}
	if _, ok := m["json_name"]; ok {
		f.HasJSONName = true
	}
	f.JSONName, _ = m["json_name"].(string)
	if f.JSONName == "" {
		f.JSONName = snakeCase(name)
	}
	if _, ok := m["description"]; ok {
		f.HasDescription = true
	}
	f.Description, _ = m["description"].(string)
	if v, ok := m["type"].(string); ok && v != "" {
		f.Type, f.HasType = v, true
	}
	if v, ok := m["nullable"].(bool); ok {
		f.Nullable, f.HasNullable = v, true
	}
	if v, ok := m["export"].(bool); ok {
		f.Export, f.HasExport = v, true
	}
	if src, ok := asMap(m["source"]); ok {
		f.HasSource = true
		f.SourceColumnRef, _ = src["column"].(string)
		f.SourceDescription, _ = src["description"].(string)
		if t, col, ok := contractid.SplitTableColumn(f.SourceColumnRef); ok {
			f.ColumnTable, f.Column = t, col
		}
		if join, ok := asMap(src["join"]); ok {
			f.HasJoin = true
			f.JoinFromRefs = stringList(join["from"])
			f.JoinToRefs = stringList(join["to"])
			if len(f.JoinFromRefs) > 0 || len(f.JoinToRefs) > 0 {
				f.IsRelation = true
			}
			for i := 0; i < len(f.JoinFromRefs) && i < len(f.JoinToRefs); i++ {
				pair := entityJoinPair{FromRef: f.JoinFromRefs[i], ToRef: f.JoinToRefs[i]}
				pair.FromTable, pair.FromColumn, _ = contractid.SplitTableColumn(pair.FromRef)
				pair.ToTable, pair.ToColumn, _ = contractid.SplitTableColumn(pair.ToRef)
				f.JoinPairs = append(f.JoinPairs, pair)
			}
			if through, ok := asMap(join["through"]); ok {
				f.HasThrough = true
				f.ThroughTable, _ = through["table"].(string)
				f.ThroughFromRefs = stringList(through["from"])
				f.ThroughToRefs = stringList(through["to"])
			}
		}
	}
	if v, ok := m["sensitivity"].(string); ok {
		f.Sensitivity, f.HasSensitivity = v, true
	}
	// 关系意图也由 type 判定，确保缺失 source.join 时走关系分支报错，而不是误报标量类型。
	if target, ok := entityRef(f.Type); ok {
		f.IsRelation = true
		f.TargetID = target
		f.IsList = strings.HasPrefix(normalizeContractType(f.Type), "List<")
	}
	return f
}

func (c *Checker) parseEntity(doc map[string]any, rel string) *entityInfo {
	e := &entityInfo{Rel: rel, Doc: doc}
	e.ID, _ = doc["id"].(string)
	e.OwnerModule, _ = doc["owner_module"].(string)
	if model, ok := asMap(doc["model"]); ok {
		e.Name, _ = model["name"].(string)
		for _, ref := range stringList(model["tables"]) {
			e.Tables = append(e.Tables, c.resolveTableID(ref))
		}
	}
	if len(e.Tables) > 0 {
		e.Primary = e.Tables[0]
	}
	for _, raw := range asList(doc["fields"]) {
		m, ok := asMap(raw)
		if !ok {
			continue
		}
		if f := parseEntityField(m); f != nil {
			e.Fields = append(e.Fields, *f)
		}
	}
	// 基类字段由 _base 继承；Status 允许用枚举类型特化。
	byName := map[string]*entityFieldInfo{}
	for i := range e.Fields {
		byName[e.Fields[i].Name] = &e.Fields[i]
	}
	var inherited []entityFieldInfo
	for _, bf := range c.entityBaseFields {
		if cf := byName[bf.Name]; cf != nil {
			if bf.Name == "Status" && isEnumType(cf.Type) {
				cf.OverridesBase = true
				// source/validation/description 必须显式；其余机械事实可继承基类。
				if !cf.HasType {
					cf.Type, cf.HasType = bf.Type, true
				}
				if cf.JSONName == "" {
					cf.JSONName = bf.JSONName
				}
			} else {
				cf.BaseRedeclared = true
			}
			continue
		}
		nf := bf
		if nf.Column != "" {
			nf.ColumnTable = e.Primary
		}
		inherited = append(inherited, nf)
	}
	e.Fields = append(inherited, e.Fields...)
	c.applyEntityFieldDefaults(e)
	return e
}

// applyEntityFieldDefaults 用来源列补齐实体字段的机械事实：
// id/type/sensitivity；description/validation/source 必须显式。
// 只补可确定的事实，不猜语义（枚举/关系/source.description 仍需显式）。
func (c *Checker) applyEntityFieldDefaults(e *entityInfo) {
	for i := range e.Fields {
		f := &e.Fields[i]
		if f.JSONName == "" {
			f.JSONName = snakeCase(f.Name)
		}
		if f.IsRelation {
			continue
		}
		if f.SourceDescription != "" {
			if f.Sensitivity == "" {
				f.Sensitivity = sensitivityPublic
			}
			continue
		}
		if f.ColumnTable == "" || f.Column == "" {
			continue // 缺失来源由 checkEntityFieldSource 报出
		}
		meta, ok := c.tableColumns[f.ColumnTable][f.Column]
		if !ok {
			continue
		}
		if !f.HasType {
			typ := c.resolvedColumnTypeName(meta.typ)
			family := c.valueType(typ)
			switch {
			case meta.primaryKey && family == "integer":
				typ = "_types.customs.Id"
			case strings.HasPrefix(typ, "_types.customs.") || strings.HasPrefix(typ, "_types.basics."):
				// 已具体化，保留 variant 与自定义类型名。
			case family != "":
				typ = "_types.basics." + family
			default:
				typ = "_types.basics." + normalizeContractType(typ)
			}
			if meta.nullable && !f.HasNullable {
				typ = "*" + typ
			}
			f.Type, f.HasType = typ, true
		}
		if f.Sensitivity == "" {
			f.Sensitivity = normalizeSensitivity(meta.sensitivity)
		}
	}
}

// isEnumType 判断类型（可带 * 前缀）是否引用 data.enums.*。
func isEnumType(typ string) bool {
	base, _ := splitPointer(typ)
	return strings.HasPrefix(base, "data.enums.")
}

// splitPointer 拆分 type 的 * 前缀；* 表示指针（等价可空）。
func splitPointer(typ string) (string, bool) {
	if strings.HasPrefix(typ, "*") {
		return strings.TrimPrefix(typ, "*"), true
	}
	return typ, false
}

// checkEntities 校验实体文件的结构与语义，并建立 relation 反向索引。
func (c *Checker) checkEntities(schema *Schema) {
	c.checkTargets(schema)
	if len(c.entityFiles()) == 0 {
		c.rulef("schema.load", "no contract files match %s/%s", schema.Targets.Dir, schema.Targets.Glob)
	}
	c.checkEntityBase(schema)
	seenIDs := map[string]string{}
	seenNames := map[string]string{}
	usedTables := map[string]bool{}
	for _, ed := range c.entityDocs {
		c.checkTargetFileName(schema, filepath.Base(ed.rel), ed.rel)
		c.validateDoc(ed.doc, schema.Fields, ed.rel)
		c.checkStability(ed.doc, ed.rel)
		id, _ := ed.doc["id"].(string)
		want := schema.Targets.FileID(filepath.Base(ed.rel))
		if want != "" && id != "" && id != want {
			c.rulef("schema.id-from-file", "%s: id must be %s, got %s (file name is the source)", ed.rel, want, id)
		}
		if prev, ok := seenIDs[id]; ok {
			c.rulef("schema.contract-id-unique", "%s: duplicate contract id %s (also %s)", ed.rel, id, prev)
		} else if id != "" {
			seenIDs[id] = ed.rel
		}
		if model, ok := asMap(ed.doc["model"]); ok {
			if name, _ := model["name"].(string); name != "" {
				if prev, ok := seenNames[name]; ok {
					c.rulef("entity-name-unique", "%s: duplicate entity name %s (also %s)", ed.rel, name, prev)
				} else {
					seenNames[name] = ed.rel
				}
			}
		}
		c.checkFieldOrder(ed.rel, schema.Fields, orderRules{top: "entity-key-order", nested: "entity-key-order", model: "entity-model-order"})
		c.checkBaseFieldFirst(ed)
		short := strings.TrimSuffix(filepath.Base(ed.rel), filepath.Ext(ed.rel))
		c.checkEntityDoNot(ed, short)
		var ext []string
		if model, ok := asMap(ed.doc["model"]); ok {
			ext = stringList(model["extends"])
		}
		if len(ext) != 1 || ext[0] != baseEntityID {
			c.rulef("entity-base-only", "%s: extends must be [%s], got %v", ed.rel, baseEntityID, ext)
		}
	}

	expectedIncluded := map[string]map[string]entityRelationEntry{}
	for _, e := range c.entities {
		c.checkEntityModel(e)
		c.checkEntityOwnerModule(e)
		c.checkEntityFields(e)
		c.checkEntityID(e)
		c.checkEntityName(e)
		c.checkEntityFieldMetadata(e)
		c.checkEntityRelations(e, expectedIncluded)
		c.checkEntityValidation(e)
		for _, t := range e.Tables {
			usedTables[t] = true
		}
	}
	for id := range c.tableColumns {
		if id == c.baseID {
			continue
		}
		if !usedTables[id] {
			c.rulef("entity-table-covered", "physical table %s has no data.entities mapping", id)
		}
	}
	for _, e := range c.entities {
		model, _ := asMap(e.Doc["model"])
		c.checkEntityRelationIndex(e, model, "includes", c.entityIncludes(e))
		c.checkEntityRelationIndex(e, model, "included_by", expectedIncluded[e.ID])
	}
}

// entityIncludes 由关系字段推导本实体到目标的基数；key 是 (目标 entity, 本实体字段)。
func (c *Checker) entityIncludes(e *entityInfo) map[string]entityRelationEntry {
	out := map[string]entityRelationEntry{}
	for i := range e.Fields {
		f := &e.Fields[i]
		if !f.IsRelation || f.TargetID == "" {
			continue
		}
		if card := c.relationCardinality(f); card != "" {
			out[relationKey(f.TargetID, f.Name)] = entityRelationEntry{Entity: f.TargetID, Field: f.Name, Cardinality: card}
		}
	}
	return out
}

// checkEntityRelationIndex 对账 model.includes / model.included_by 的对象列表。
func (c *Checker) checkEntityRelationIndex(e *entityInfo, model map[string]any, key string, want map[string]entityRelationEntry) {
	got, duplicate := parseEntityRelationIndex(model[key])
	if duplicate {
		c.rulef("entity-included-by", "%s: model.%s must not repeat (entity, field)", e.Rel, key)
	}
	if want == nil {
		want = map[string]entityRelationEntry{}
	}
	if !sameRelationMap(got, want) {
		c.rulef("entity-included-by", "%s: model.%s must be %v, got %v", e.Rel, key, formatRelationMap(want), formatRelationMap(got))
	}
}

func parseEntityRelationIndex(raw any) (map[string]entityRelationEntry, bool) {
	out := map[string]entityRelationEntry{}
	duplicate := false
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		entity, _ := m["entity"].(string)
		field, _ := m["field"].(string)
		card, _ := m["cardinality"].(string)
		if entity == "" || field == "" {
			continue
		}
		key := relationKey(entity, field)
		if _, ok := out[key]; ok {
			duplicate = true
		}
		out[key] = entityRelationEntry{Entity: entity, Field: field, Cardinality: card}
	}
	return out, duplicate
}

func sameRelationMap(a, b map[string]entityRelationEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func formatRelationMap(m map[string]entityRelationEntry) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		v := m[k]
		out = append(out, v.Entity+"."+v.Field+"("+v.Cardinality+")")
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// checkBaseFieldFirst 要求重声明的基类字段（当前仅 Status）必须是 fields 第一项。
func (c *Checker) checkBaseFieldFirst(ed entityDoc) {
	for i, raw := range asList(ed.doc["fields"]) {
		m, ok := asMap(raw)
		if !ok {
			continue
		}
		name, _ := m["id"].(string)
		if _, isBase := entityBaseShape[name]; isBase && i != 0 {
			c.rulef("entity-base-field-first", "%s: base field %s must be the first field", ed.rel, name)
		}
	}
}

func (c *Checker) checkEntityDoNot(ed entityDoc, short string) {
	// 实体可用自身短名、契约 ID 或任一字段名作为具体标识。
	names := map[string]bool{short: true, contractid.PathID("data.entities", short): true}
	for _, bf := range c.entityBaseFields {
		if bf.Name != "" {
			names[bf.Name] = true
		}
	}
	for _, raw := range asList(ed.doc["fields"]) {
		if m, ok := asMap(raw); ok {
			if n, _ := m["id"].(string); n != "" {
				names[n] = true
			}
		}
	}
	for _, v := range doNotViolations(asList(ed.doc["do_not"]), names) {
		if v.Empty {
			c.rulef("entity-do-not-specific", "%s: do_not entries must not be empty", ed.rel)
			continue
		}
		c.rulef("entity-do-not-specific", "%s: do_not must mention the entity or one of its fields: %s", ed.rel, v.Text)
	}
}

type entityBaseFieldShape struct {
	typ string
}

var entityBaseShape = map[string]entityBaseFieldShape{
	"ID":        {typ: "integer"},
	"Status":    {typ: "integer"},
	"CreatedAt": {typ: "timestamp"},
	"UpdatedAt": {typ: "timestamp"},
	"DeletedAt": {typ: "*timestamp"},
}

// checkEntityBase 校验基类路径/ID/5 字段形状；基类不参与实体映射和 used_by。
func (c *Checker) checkEntityBase(schema *Schema) {
	if c.entityBaseDoc == nil {
		c.rulef("entity-base-file", "%s: missing base contract", baseEntityPath)
		return
	}
	allowed := map[string]bool{
		"schema_version": true, "id": true, "summary": true,
		"stability": true, "do_not": true, "fields": true,
	}
	c.checkFieldOrder(baseEntityPath, schema.Fields, orderRules{top: "entity-key-order", nested: "entity-key-order", model: "entity-model-order"})
	c.validateDoc(c.entityBaseDoc, filterFields(schema.Fields, allowed), baseEntityPath)
	c.checkStability(c.entityBaseDoc, baseEntityPath)
	if id, ok := c.entityBaseDoc["id"].(string); ok && id != baseEntityID {
		c.rulef("entity-base-file", "%s: id must be %s, got %s", baseEntityPath, baseEntityID, id)
	}
	seen := map[string]bool{}
	count := 0
	for i, raw := range asList(c.entityBaseDoc["fields"]) {
		m, ok := asMap(raw)
		if !ok {
			continue
		}
		name, _ := m["id"].(string)
		if name == "" {
			continue
		}
		count++
		where := fmt.Sprintf("%s: fields[%d] (%s)", baseEntityPath, i, name)
		shape, known := entityBaseShape[name]
		if !known {
			c.rulef("entity-base-shape", "%s: unexpected base field", where)
			continue
		}
		if seen[name] {
			c.rulef("entity-base-shape", "%s: duplicate base field", where)
		}
		seen[name] = true
		f := parseEntityField(m)
		if f == nil {
			continue
		}
		ref := contractid.TableColumnID("data.tables.base", snakeCase(name))
		if f.HasType {
			c.rulef("entity-base-shape", "%s: type must be inherited from tables/_base; do not redeclare", where)
		} else if meta, ok := baseColumnMeta()[snakeCase(name)]; ok {
			derived := c.resolvedColumnType(meta.typ)
			if meta.nullable {
				derived = "*" + derived
			}
			if derived != shape.typ {
				c.rulef("entity-base-shape", "%s: inherited type must be %s, got %s", where, shape.typ, derived)
			}
		}
		if f.SourceColumnRef != ref || f.SourceDescription != "" {
			c.rulef("entity-base-shape", "%s: source must be %s", where, ref)
		}
	}
	if count != len(entityBaseShape) {
		c.rulef("entity-base-shape", "%s: must declare exactly %d fields, got %d", baseEntityPath, len(entityBaseShape), count)
	}
	for name := range entityBaseShape {
		if !seen[name] {
			c.rulef("entity-base-shape", "%s: missing base field %s", baseEntityPath, name)
		}
	}
}

func (c *Checker) checkEntityModel(e *entityInfo) {
	for _, t := range e.Tables {
		if t == c.baseID {
			c.rulef("entity-table-shape", "%s: data.tables.base is not a physical table", e.Rel)
			continue
		}
		if _, ok := c.tableColumns[t]; !ok {
			c.rulef("entity-table-shape", "%s: table %s not found", e.Rel, t)
		}
	}
}

// isEntityType 复用 data.tables 的类型族；测试/独立调用时从已加载列兜底。
func (c *Checker) isEntityType(typ string) bool {
	if c.tableTypeFamilies[typ] {
		return true
	}
	for _, cols := range c.tableColumns {
		for _, meta := range cols {
			if c.resolvedColumnType(meta.typ) == typ {
				return true
			}
		}
	}
	return false
}

func (c *Checker) checkEntityFields(e *entityInfo) {
	cols := map[string]string{}
	for _, f := range e.Fields {
		// fields[].id 的重复由 schema.unique_key 报 schema.unique。
		where := fmt.Sprintf("%s: fields.%s", e.Rel, f.Name)
		if f.BaseRedeclared {
			c.rulef("entity-no-base-fields", "%s: redeclares base field; only status may specialize to data.enums.*", where)
		}
		if f.IsRelation {
			c.checkRelationFieldShape(f, where)
			continue
		}
		c.checkScalarField(e, f, where, cols)
	}
	// 多表合成的每张表都必须真正提供字段，否则该表在 entity 中是多余的。
	if len(e.Tables) > 1 {
		used := map[string]bool{}
		for _, f := range e.Fields {
			if !f.IsRelation && f.ColumnTable != "" {
				used[f.ColumnTable] = true
			}
		}
		for _, t := range e.Tables {
			if !used[t] {
				c.rulef("entity-field-column", "%s: table %s is declared but no field references it", e.Rel, t)
			}
		}
	}
}

// checkRelationFieldShape 校验关系字段的键集合与必填项。
func (c *Checker) checkRelationFieldShape(f entityFieldInfo, where string) {
	if f.SourceColumnRef != "" || f.SourceDescription != "" {
		c.rulef("entity-field-variant", "%s: relation field source must be join only", where)
	}
	if f.HasSensitivity {
		c.rulef("entity-field-variant", "%s: relation field must not declare sensitivity", where)
	}
	if f.HasNullable {
		c.rulef("entity-field-variant", "%s: relation field must not declare nullable", where)
	}
	if !f.HasType || len(f.JoinFromRefs) == 0 || len(f.JoinToRefs) == 0 {
		c.rulef("entity-field-variant", "%s: relation field requires type/source.join.from/source.join.to", where)
		return
	}
	if len(f.JoinFromRefs) != len(f.JoinToRefs) {
		c.rulef("entity-field-variant", "%s: source.join.from/to must have same number of columns, got %d and %d", where, len(f.JoinFromRefs), len(f.JoinToRefs))
	}
	if f.HasThrough {
		if f.ThroughTable == "" || len(f.ThroughFromRefs) == 0 || len(f.ThroughToRefs) == 0 {
			c.rulef("entity-field-variant", "%s: source.join.through requires table/from/to", where)
		} else if len(f.ThroughFromRefs) != len(f.JoinFromRefs) || len(f.ThroughToRefs) != len(f.JoinToRefs) {
			c.rulef("entity-field-variant", "%s: source.join.through.from/to must align with join.from/to column counts", where)
		}
	}
	if _, ok := entityRef(f.Type); !ok || strings.Contains(f.Type, "*") {
		c.rulef("entity-relation-type", "%s: relation type must be data.entities.* or _types.structures.list<data.entities.*>, got %s", where, f.Type)
	}
}

// checkScalarField 校验标量字段：来源、类型、指针/可空与敏感标记。
func (c *Checker) checkScalarField(e *entityInfo, f entityFieldInfo, where string, cols map[string]string) {
	if f.HasJoin {
		c.rulef("entity-field-variant", "%s: scalar field must not declare source.join", where)
	}
	hasCol := f.SourceColumnRef != ""
	hasDescription := f.SourceDescription != ""
	sourceCount := 0
	for _, present := range []bool{hasCol, hasDescription} {
		if present {
			sourceCount++
		}
	}
	if sourceCount != 1 {
		c.rulef("entity-field-source", "%s: source must declare exactly one of column/description", where)
	}
	if hasDescription && strings.TrimSpace(f.SourceDescription) == "" {
		c.rulef("entity-field-source", "%s: source description must not be blank", where)
	}
	if !f.HasType {
		c.rulef("entity-field-type", "%s: type is required", where)
		return
	}
	base, star := splitPointer(f.Type)
	base = normalizeContractType(base)
	if f.HasNullable && star {
		c.rulef("entity-field-type", "%s: use nullable:true or * prefix, not both", where)
	}
	pointer := star
	if f.HasNullable {
		pointer = f.Nullable
	}
	if base == "" {
		c.rulef("entity-field-type", "%s: empty type", where)
		return
	}
	if strings.Contains(base, "[]") || strings.HasPrefix(base, "list<") {
		c.rulef("entity-field-type", "%s: list types are not allowed in entity fields", where)
		return
	}
	if strings.HasPrefix(base, "data.tables.") {
		c.rulef("entity-field-type", "%s: entity fields must not reference table row types", where)
		return
	}
	enumRef := strings.HasPrefix(base, "data.enums.")
	if !enumRef && !c.isEntityType(base) {
		c.rulef("entity-field-type", "%s: unknown entity type %s", where, base)
		return
	}
	if hasCol {
		meta, ok := c.tableColumns[f.ColumnTable][f.Column]
		switch {
		case f.ColumnTable == "" || f.Column == "":
			c.rulef("entity-field-column", "%s: malformed column ref %q", where, f.SourceColumnRef)
		case !containsString(e.Tables, f.ColumnTable):
			c.rulef("entity-field-column", "%s: column %s.%s does not belong to entity tables %v", where, f.ColumnTable, f.Column, e.Tables)
		case !ok:
			c.rulef("entity-field-column", "%s: column %s.%s not found", where, f.ColumnTable, f.Column)
		default:
			key := f.ColumnTable + "." + f.Column
			if prev, ok := cols[key]; ok {
				c.rulef("entity-field-column", "%s: column %s already used by field %s", where, key, prev)
			}
			cols[key] = f.Name
			colType := c.resolvedColumnType(meta.typ)
			baseFamily := c.valueType(base)
			if enumRef {
				if colType != "integer" {
					c.rulef("entity-field-type", "%s: enum requires integer column, got %s", where, colType)
				}
			} else if !(baseFamily == colType || (baseFamily == "" && base == colType)) {
				c.rulef("entity-field-type", "%s: type %s does not match column type %s", where, base, colType)
			} else if baseFamily == "integer" {
				if fieldBits, ok := c.typeIntegerBits(f.Type); ok {
					if colBits, ok := c.columnBits(f.ColumnTable, f.Column); ok && fieldBits != colBits {
						c.rulef("entity-field-type", "%s: type %s integer bits %d does not match column %s bits %d", where, f.Type, fieldBits, f.Column, colBits)
					}
				}
			}
			if pointer != meta.nullable {
				c.rulef("entity-field-type", "%s: pointer type %q must match column nullable=%v", where, f.Type, meta.nullable)
			}
			if f.HasSensitivity && sensitivityRank(f.Sensitivity) < sensitivityRank(meta.sensitivity) {
				c.rulef("entity-field-sensitive", "%s: sensitivity %s must not be lower than source column %s", where, normalizeSensitivity(f.Sensitivity), normalizeSensitivity(meta.sensitivity))
			}
		}
	}
	if normalizeSensitivity(f.Sensitivity) == sensitivitySecret && f.exported() {
		c.rulef("entity-field-sensitive", "%s: secret field must be unexported (export: false)", where)
	}
}

func (c *Checker) checkEntityID(e *entityInfo) {
	idField := findEntityField(e, "ID")
	if idField == nil {
		c.rulef("entity-id", "%s: base ID field is missing", e.Rel)
		return
	}
	if _, pointer := splitPointer(idField.Type); pointer {
		c.rulef("entity-id", "%s: ID must not be a pointer type", e.Rel)
	}
	if idField.ColumnTable != e.Primary {
		c.rulef("entity-id", "%s: ID must come from primary table %s", e.Rel, e.Primary)
	}
	if meta, ok := c.tableColumns[idField.ColumnTable][idField.Column]; ok && !meta.primaryKey {
		c.rulef("entity-id", "%s: ID column %s.%s must be a primary key", e.Rel, idField.ColumnTable, idField.Column)
	}
	if pks := c.tablePrimaryKey[e.Primary]; len(pks) > 0 && (len(pks) != 1 || pks[0] != idField.Column) {
		c.rulef("entity-id", "%s: ID column must be the sole primary key of %s, got %v", e.Rel, e.Primary, pks)
	}
}

// checkEntityOwnerModule 要求实体归属与主表 owner_module 一致。
func (c *Checker) checkEntityOwnerModule(e *entityInfo) {
	if e.OwnerModule == "" || e.Primary == "" {
		return
	}
	if owner := c.tableOwners[e.Primary]; owner != "" && owner != e.OwnerModule {
		c.rulef("entity-owner-module", "%s: owner_module %s must equal primary table owner %s", e.Rel, e.OwnerModule, owner)
	}
}

// checkEntityName 校验实体名是 Go 标识符；首字母大小写表达 public/internal。
func (c *Checker) checkEntityName(e *entityInfo) {
	if e.Name == "" {
		c.rulef("entity-name", "%s: name is required", e.Rel)
		return
	}
	if !isGoIdent(e.Name) || goKeywords[e.Name] {
		c.rulef("entity-name", "%s: name %q must be a valid non-keyword Go identifier", e.Rel, e.Name)
	}
}

var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "object": true, "switch": true, "type": true, "var": true,
}

// isGoIdent 判断是否是仅含字母数字、且以字母开头的 Go 标识符。
func isGoIdent(s string) bool {
	if s == "" || !isASCIILetter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isASCIILetter(s[i]) && (s[i] < '0' || s[i] > '9') {
			return false
		}
	}
	return true
}

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func isExportedName(s string) bool {
	return s != "" && s[0] >= 'A' && s[0] <= 'Z'
}

// exported 返回字段是否声明为可导出；未显式声明时按 Go 命名约定判断。
func (f entityFieldInfo) exported() bool {
	if f.HasExport {
		return f.Export
	}
	if f.Name == "" {
		return true
	}
	return isExportedName(f.Name)
}

// checkEntityFieldMetadata 校验字段 id 与 json_name 这类生成语义。
func (c *Checker) checkEntityFieldMetadata(e *entityInfo) {
	jsonNames := map[string]string{}
	for _, f := range e.Fields {
		where := fmt.Sprintf("%s: fields.%s", e.Rel, f.Name)
		if !isGoIdent(f.Name) || goKeywords[f.Name] {
			c.rulef("entity-field-name", "%s: field id %q must be a valid non-keyword Go identifier", where, f.Name)
		}
		if f.HasExport && f.Export != isExportedName(f.Name) {
			wantCase := "lowercase"
			if f.Export {
				wantCase = "uppercase"
			}
			c.rulef("entity-field-export", "%s: export:%t requires field id %q to start %s", where, f.Export, f.Name, wantCase)
		}
		if !f.exported() && f.HasJSONName {
			c.rulef("entity-field-export", "%s: unexported field must not declare json_name", where)
		}
		if !f.exported() {
			continue
		}
		jsonName := f.JSONName
		if prev, ok := jsonNames[jsonName]; ok {
			c.rulef("entity-field-json-name", "%s: json_name %q already used by field %s", where, jsonName, prev)
		} else {
			jsonNames[jsonName] = f.Name
		}
	}
}

// entityRelationEntry 是 model.includes / model.included_by 的一项。
type entityRelationEntry struct {
	Entity      string
	Field       string
	Cardinality string
}

func relationKey(entity, field string) string {
	return entity + "\x00" + field
}

func (c *Checker) checkEntityRelations(e *entityInfo, expected map[string]map[string]entityRelationEntry) {
	for i := range e.Fields {
		r := &e.Fields[i]
		if !r.IsRelation {
			continue
		}
		where := fmt.Sprintf("%s: fields.%s", e.Rel, r.Name)
		targetID := r.TargetID
		if targetID == "" {
			targetID = r.Type
		}
		target := c.entities[targetID]
		if target == nil {
			c.rulef("entity-relation-target", "%s: type %s is not an entity", where, r.Type)
			continue
		}
		if len(r.JoinPairs) == 0 || len(r.JoinFromRefs) != len(r.JoinToRefs) {
			c.rulef("entity-relation-via", "%s: source.join.from/to must be non-empty equal-length column lists", where)
			continue
		}
		fromTable := r.JoinPairs[0].FromTable
		toTable := r.JoinPairs[0].ToTable
		shapeOK := true
		for _, pair := range r.JoinPairs {
			if pair.FromTable != fromTable || pair.ToTable != toTable {
				c.rulef("entity-relation-via", "%s: join columns must belong to one source table (%s) and one target table (%s)", where, fromTable, toTable)
				shapeOK = false
				break
			}
		}
		if !shapeOK {
			continue
		}
		if fromTable == "" || c.tableColumns[fromTable] == nil {
			c.rulef("entity-relation-via", "%s: source.join.from table %s not found", where, fromTable)
			continue
		}
		if toTable == "" || c.tableColumns[toTable] == nil {
			c.rulef("entity-relation-target", "%s: source.join.to table %s not found", where, toTable)
			continue
		}
		if !containsString(target.Tables, toTable) {
			c.rulef("entity-relation-target", "%s: source.join.to table %s is not mapped by %s", where, toTable, targetID)
			continue
		}
		if !containsString(e.Tables, fromTable) {
			c.rulef("entity-relation-via", "%s: source.join.from table %s is not mapped by %s", where, fromTable, e.ID)
			continue
		}
		fatalOK := true
		for _, pair := range r.JoinPairs {
			fromMeta, fromOK := c.tableColumns[pair.FromTable][pair.FromColumn]
			if !fromOK {
				c.rulef("entity-relation-via", "%s: source.join.from %s not found", where, pair.FromRef)
				fatalOK = false
				continue
			}
			toMeta, toOK := c.tableColumns[pair.ToTable][pair.ToColumn]
			if !toOK {
				c.rulef("entity-relation-via", "%s: source.join.to %s not found", where, pair.ToRef)
				fatalOK = false
				continue
			}
			if c.resolvedColumnType(fromMeta.typ) != c.resolvedColumnType(toMeta.typ) {
				c.rulef("entity-relation-via", "%s: join column type %s does not match %s type %s", where, c.resolvedColumnType(fromMeta.typ), pair.ToRef, c.resolvedColumnType(toMeta.typ))
				fatalOK = false
				continue
			}
			if !r.HasThrough {
				fromRef := c.columnReferenceTarget(pair.FromTable, pair.FromColumn)
				toRef := c.columnReferenceTarget(pair.ToTable, pair.ToColumn)
				if fromRef != pair.ToRef && toRef != pair.FromRef {
					c.rulef("entity-relation-via", "%s: join columns must be linked by column-level references", where)
				}
			}
		}
		if !fatalOK {
			continue
		}
		if r.HasThrough {
			c.checkRelationThrough(r, where)
		}
		card := c.relationCardinality(r)
		if card == "" {
			c.rulef("entity-relation-cardinality", "%s: one side of join columns must be unique (PK or unique index), or source.join.through must be declared", where)
			continue
		}
		if expected[targetID] == nil {
			expected[targetID] = map[string]entityRelationEntry{}
		}
		expected[targetID][relationKey(e.ID, r.Name)] = entityRelationEntry{Entity: e.ID, Field: r.Name, Cardinality: inverseCardinality(card)}
		if (card == "one_to_many" || card == "many_to_many") && !r.IsList {
			c.rulef("entity-relation-arity", "%s: %s relation must use _types.structures.list<data.entities.*>, got %s", where, card, r.Type)
		}
		if card != "one_to_many" && card != "many_to_many" && r.IsList {
			c.rulef("entity-relation-arity", "%s: _types.structures.list<data.entities.*> requires one_to_many/many_to_many cardinality, got %s", where, card)
		}
	}
}

// checkRelationThrough 校验多对多中间表：两列列表等长、逐位置属于中间表，
// 且分别 references 到 join.from/to 对应位置的列。
func (c *Checker) checkRelationThrough(r *entityFieldInfo, where string) {
	if r.ThroughTable == "" || len(r.ThroughFromRefs) == 0 || len(r.ThroughToRefs) == 0 {
		c.rulef("entity-relation-via", "%s: source.join.through requires table/from/to", where)
		return
	}
	if len(r.ThroughFromRefs) != len(r.JoinFromRefs) || len(r.ThroughToRefs) != len(r.JoinToRefs) {
		c.rulef("entity-relation-via", "%s: source.join.through.from/to must align with join.from/to column counts", where)
		return
	}
	throughTable := c.resolveTableID(r.ThroughTable)
	if c.tableColumns[throughTable] == nil {
		c.rulef("entity-relation-via", "%s: through table %s not found", where, r.ThroughTable)
		return
	}
	for i := range r.JoinRefs() {
		throughFrom := r.ThroughFromRefs[i]
		throughTo := r.ThroughToRefs[i]
		fromTable, fromCol, okFrom := contractid.SplitTableColumn(throughFrom)
		if !okFrom || fromTable != throughTable {
			c.rulef("entity-relation-via", "%s: through column %s must belong to %s", where, throughFrom, throughTable)
			return
		}
		toTable, toCol, okTo := contractid.SplitTableColumn(throughTo)
		if !okTo || toTable != throughTable {
			c.rulef("entity-relation-via", "%s: through column %s must belong to %s", where, throughTo, throughTable)
			return
		}
		if target := c.columnReferenceTarget(fromTable, fromCol); target != r.JoinFromRefs[i] {
			c.rulef("entity-relation-via", "%s: through.from %s must reference %s, got %s", where, throughFrom, r.JoinFromRefs[i], target)
		}
		if target := c.columnReferenceTarget(toTable, toCol); target != r.JoinToRefs[i] {
			c.rulef("entity-relation-via", "%s: through.to %s must reference %s, got %s", where, throughTo, r.JoinToRefs[i], target)
		}
		fromMeta, fromOK := c.tableColumns[fromTable][fromCol]
		toMeta, toOK := c.tableColumns[toTable][toCol]
		if !fromOK || !toOK {
			continue
		}
		joinFromTable, joinFromCol, okJoinFrom := contractid.SplitTableColumn(r.JoinFromRefs[i])
		joinToTable, joinToCol, okJoinTo := contractid.SplitTableColumn(r.JoinToRefs[i])
		if okJoinFrom {
			if srcMeta, ok := c.tableColumns[joinFromTable][joinFromCol]; ok && c.resolvedColumnType(fromMeta.typ) != c.resolvedColumnType(srcMeta.typ) {
				c.rulef("entity-relation-via", "%s: through.from type %s does not match %s type %s", where, c.resolvedColumnType(fromMeta.typ), r.JoinFromRefs[i], c.resolvedColumnType(srcMeta.typ))
			}
		}
		if okJoinTo {
			if dstMeta, ok := c.tableColumns[joinToTable][joinToCol]; ok && c.resolvedColumnType(toMeta.typ) != c.resolvedColumnType(dstMeta.typ) {
				c.rulef("entity-relation-via", "%s: through.to type %s does not match %s type %s", where, c.resolvedColumnType(toMeta.typ), r.JoinToRefs[i], c.resolvedColumnType(dstMeta.typ))
			}
		}
	}
}

// JoinRefs 返回按位置配对后的连接列引用列表，便于与 through 对齐。
func (r *entityFieldInfo) JoinRefs() []entityJoinPair {
	return r.JoinPairs
}

// columnReferenceTarget 返回列级 references 的目标列；未声明时返回空。
func (c *Checker) columnReferenceTarget(table, col string) string {
	doc := c.tableDocs[table]
	for _, raw := range asList(doc["columns"]) {
		m, _ := asMap(raw)
		if name, _ := m["id"].(string); name != col {
			continue
		}
		ref, _ := asMap(m["references"])
		target, _ := ref["column"].(string)
		return target
	}
	return ""
}

// inverseCardinality 翻转关系方向：one_to_many ↔ many_to_one，其余不变。
func inverseCardinality(card string) string {
	switch card {
	case "one_to_many":
		return "many_to_one"
	case "many_to_one":
		return "one_to_many"
	}
	return card
}

// relationCardinality 由两端列的唯一性推断关系基数；through 存在时固定 many_to_many。
//   - 两端唯一: one_to_one
//   - from 唯一: one_to_many
//   - to 唯一: many_to_one
func (c *Checker) relationCardinality(r *entityFieldInfo) string {
	if r.HasThrough {
		return "many_to_many"
	}
	fromUnique := c.joinSideUnique(r.JoinFromRefs)
	toUnique := c.joinSideUnique(r.JoinToRefs)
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

// joinSideUnique 判断连接列集合是否构成主键或全局唯一（live_only: false）索引（单列或复合，忽略列顺序）。
// live_only 唯一索引只在未软删行内唯一，不推出关系基数；nullable 列不改变判定（NULL 不参与等值连接）。
func (c *Checker) joinSideUnique(refs []string) bool {
	if len(refs) == 0 {
		return false
	}
	table := ""
	var cols []string
	seen := map[string]bool{}
	for _, ref := range refs {
		t, col, ok := contractid.SplitTableColumn(ref)
		if !ok || (table != "" && t != table) || seen[col] {
			return false
		}
		table = t
		seen[col] = true
		cols = append(cols, col)
	}
	if len(cols) == 1 {
		return c.columnStableUnique(table, cols[0])
	}
	return c.columnsStableUnique(table, cols)
}

// resolvedColumnTypeName 把列引用链解析为最终列声明的类型串（可能是自定义类型）；
// 非引用/断链/成环时原样返回。
func (c *Checker) resolvedColumnTypeName(typ string) string {
	seen := map[string]bool{}
	for {
		table, col, ok := contractspec.SplitColumnRef(typ)
		if !ok {
			return typ
		}
		if seen[typ] {
			return typ
		}
		seen[typ] = true
		meta, found := c.tableColumns[table][col]
		if !found {
			return typ
		}
		typ = meta.typ
	}
}

// resolvedColumnType 把列引用链解析为实际类型族；非引用/断链/成环时原样返回。
func (c *Checker) resolvedColumnType(typ string) string {
	seen := map[string]bool{}
	for {
		if family, _, ok := contractspec.SplitBasicsRef(typ); ok {
			typ = family
		}
		customName := typ
		if class, name, ok := contractspec.SplitTypeRef(typ); ok && class == contractspec.TypeClassCustom {
			customName = name
		}
		if customType, ok := c.valueTypes.CustomTypes[customName]; ok {
			if family, _, ok := customType.Basics(); ok {
				return family
			}
		}
		if !strings.HasPrefix(typ, "data.tables.") {
			return typ
		}
		if seen[typ] {
			return typ
		}
		seen[typ] = true
		t, col, ok := contractid.SplitTableColumn(typ)
		if !ok {
			return typ
		}
		meta, found := c.tableColumns[t][col]
		if !found {
			return typ
		}
		typ = meta.typ
	}
}

func (c *Checker) checkEntityValidation(e *entityInfo) {
	for _, raw := range asList(e.Doc["validation"]) {
		m, ok := asMap(raw)
		if !ok {
			continue
		}
		name, _ := m["id"].(string)
		where := fmt.Sprintf("%s: validation.%s", e.Rel, name)
		// validation[].id 的重复由 schema.unique_key 报 schema.unique。
		if code, _ := m["on_violation"].(string); code != "" {
			if c.errorIsFrontendFull(code) {
				c.rulef("error-kind", "%s: frontend error %s must not be referenced by backend validation", where, code)
			} else if errs := c.errorCodes(); len(errs) > 0 && !c.errorDeclaredAny(code) {
				c.rulef("entity-validation", "%s: unknown error code %s", where, code)
			} else if c.errorOwnerMismatch(code, e.OwnerModule) {
				c.rulef("entity-error-owner", "%s: error %s must belong to %s or platform.errors.base/system", where, code, e.OwnerModule)
			}
		}
		c.checkEntityValidationUsedBy(e, m, where, name)
	}
}

// checkEntityValidationUsedBy 对账 validation.used_by：它由 gen-graph 从
// service/flow step 的 validations[] 反向生成，这里只校验声明值自洽且与生成集合一致。
func (c *Checker) checkEntityValidationUsedBy(e *entityInfo, m map[string]any, where, name string) {
	raw, present := m["used_by"]
	declared := stringSet(asList(raw))
	if !present || len(declared) == 0 {
		return // 缺失/空列表由 schema.required 与 schema.generated-range 报出
	}
	bad := false
	for stepID := range declared {
		if strings.HasPrefix(stepID, "feature.flows.") {
			if c.flowStepIDs != nil && !c.flowStepIDs[stepID] {
				c.rulef("entity-validation-used-by", "%s: unknown flow step %s", where, stepID)
				bad = true
			}
			continue
		}
		if !strings.HasPrefix(stepID, "cap.services.") || !strings.Contains(stepID, ".steps.") {
			c.rulef("entity-validation-used-by", "%s: used_by must be cap.services.* or feature.flows.* step IDs, got %s", where, stepID)
			bad = true
			continue
		}
		if c.serviceStepIDs != nil && !c.serviceStepIDs[stepID] {
			c.rulef("entity-validation-used-by", "%s: unknown step %s", where, stepID)
			bad = true
			continue
		}
		serviceID := c.serviceForStep(stepID)
		if c.methodReturns != nil {
			if _, found := c.methodReturns[serviceID]; !found {
				c.rulef("entity-validation-used-by", "%s: unknown service %s", where, serviceID)
				bad = true
				continue
			}
		}
		if c.serviceQueries != nil && !c.serviceQueriesTable(serviceID, e.Primary) {
			c.rulef("entity-validation-used-by", "%s: service %s for step %s does not query entity table %s", where, serviceID, stepID, e.Primary)
			bad = true
		}
	}
	if bad {
		return
	}
	want := c.validationRefs[contractid.EntityValidationID(e.ID, name)]
	if !sameSet(declared, want) {
		c.rulef("entity-validation-used-by", "%s: used_by must be %v, got %v", where, sortedKeys(want), sortedKeys(declared))
	}
}

// serviceForStep 返回 step 所属 service 项；优先用 checkCapabilities 建立的索引。
func (c *Checker) serviceForStep(stepID string) string {
	if c.stepService != nil {
		if sid := c.stepService[stepID]; sid != "" {
			return sid
		}
	}
	if i := strings.LastIndex(stepID, "."); i > 0 {
		return stepID[:i]
	}
	return ""
}

// serviceQueriesTable 报告 service 项是否直接查询了指定表。
func (c *Checker) serviceQueriesTable(sid, tableID string) bool {
	for qid := range c.serviceQueries[sid] {
		if c.queryTables[qid][tableID] {
			return true
		}
	}
	return false
}

// checkValidationRefs 校验 service step 的 validations[] 引用存在且所属服务查询主表。
func (c *Checker) checkValidationRefs() {
	for vid, steps := range c.validationRefs {
		e, _, ok := c.lookupValidation(vid)
		if !ok {
			c.rulef("entity-validation-ref", "unknown validation %s", vid)
			continue
		}
		for stepID := range steps {
			if strings.HasPrefix(stepID, "feature.flows.") {
				if c.flowStepIDs != nil && !c.flowStepIDs[stepID] {
					c.rulef("entity-validation-ref", "%s: unknown flow step %s", vid, stepID)
				}
				continue
			}
			if c.serviceStepIDs != nil && !c.serviceStepIDs[stepID] {
				c.rulef("entity-validation-ref", "%s: unknown step %s", vid, stepID)
				continue
			}
			serviceID := c.serviceForStep(stepID)
			if c.methodReturns != nil {
				if _, found := c.methodReturns[serviceID]; !found {
					c.rulef("entity-validation-ref", "%s: unknown service %s", vid, serviceID)
					continue
				}
			}
			if !c.serviceQueriesTable(serviceID, e.Primary) {
				c.rulef("entity-validation-ref", "%s: service %s for step %s does not query entity table %s", vid, serviceID, stepID, e.Primary)
			}
		}
	}
}

// lookupValidation 解析 data.entities.<entity>.<name> 并确认校验项存在。
func (c *Checker) lookupValidation(vid string) (*entityInfo, string, bool) {
	entityID, name, ok := contractid.SplitEntityValidation(vid)
	if !ok {
		return nil, "", false
	}
	e := c.entities[entityID]
	if e == nil {
		return nil, "", false
	}
	for _, raw := range asList(e.Doc["validation"]) {
		m, _ := asMap(raw)
		if n, _ := m["id"].(string); n == name {
			return e, n, true
		}
	}
	return nil, "", false
}

// checkEntityUsedBy 在 query 解析完成后对账 model.queries：
// 期望值是「操作本实体映射表的 query 集合」，由 queries[].tables 经 table.entities 反推。
func (c *Checker) checkEntityUsedBy() {
	tableEntities := map[string]map[string]bool{}
	for _, e := range c.entities {
		for _, table := range e.Tables {
			if tableEntities[table] == nil {
				tableEntities[table] = map[string]bool{}
			}
			tableEntities[table][e.ID] = true
		}
	}
	expectedQueries := map[string]map[string]bool{}
	for _, q := range c.queries {
		for table := range q.tableSet() {
			for entityID := range tableEntities[table] {
				if expectedQueries[entityID] == nil {
					expectedQueries[entityID] = map[string]bool{}
				}
				expectedQueries[entityID][q.ID] = true
			}
		}
		for entityID := range queryEntityRefs(q) {
			if c.entities[entityID] == nil {
				c.rulef("query-entity-ref", "%s: query %s references unknown entity %s", q.File, q.ID, entityID)
				continue
			}
			if expectedQueries[entityID] == nil {
				expectedQueries[entityID] = map[string]bool{}
			}
			expectedQueries[entityID][q.ID] = true
		}
	}
	for _, id := range c.entityOrder {
		e := c.entities[id]
		model, _ := asMap(e.Doc["model"])
		if model == nil {
			continue
		}
		raw, ok := model["queries"]
		if !ok {
			continue
		}
		gotQueries := stringSet(asList(raw))
		wantQueries := expectedQueries[id]
		if wantQueries == nil {
			wantQueries = map[string]bool{}
		}
		if len(gotQueries) == 0 {
			continue // 空值由 schema.generated-range 报出
		}
		if !sameSet(gotQueries, wantQueries) {
			c.rulef("entity-used-by", "%s: model.queries must be %v, got %v", e.Rel, sortedKeys(wantQueries), sortedKeys(gotQueries))
		}
	}
}

// queryEntityRefs 收集 query.params 与 query.returns 类型中直接引用的 entity。
func queryEntityRefs(q *queryInfo) map[string]bool {
	out := map[string]bool{}
	if q == nil {
		return out
	}
	for _, p := range q.Params {
		if id, ok := entityRef(p.Type); ok {
			out[id] = true
		}
	}
	for _, r := range q.Returns {
		if r.Entity != "" {
			out[r.Entity] = true
			continue
		}
		if id, ok := entityRef(r.Type); ok {
			out[id] = true
		}
	}
	return out
}

func entityRef(s string) (string, bool) {
	s = normalizeContractType(s)
	if strings.HasPrefix(s, "List<") && strings.HasSuffix(s, ">") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "List<"), ">")
	}
	s = strings.TrimPrefix(strings.TrimSpace(s), "*")
	if strings.HasPrefix(s, "data.entities.") {
		return s, true
	}
	return "", false
}

// errorCodes 汇总 contracts/platform/errors/*.yaml 的错误码；文件缺失时返回空。
func (c *Checker) errorCodes() map[string]bool {
	if c.errCodeSet != nil {
		return c.errCodeSet
	}
	c.errCodeSet = map[string]bool{}
	for _, file := range glob(c.root, "contracts/platform/errors/*.yaml") {
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		for _, raw := range asList(doc["errors"]) {
			if m, ok := asMap(raw); ok {
				if kind, _ := m["kind"].(string); kind != "wire" {
					continue
				}
				if code, _ := m["id"].(string); code != "" {
					c.errCodeSet[code] = true
				}
			}
		}
	}
	return c.errCodeSet
}

// errorCodeDeclared 判断 wire 错误是否已声明；frontend/backend 条目由各自 helper 识别。
func (c *Checker) errorCodeDeclared(ref string) bool {
	_, code, ok := contractid.SplitError(ref)
	return ok && c.errorCodes()[code]
}

// errorDeclaredAny 判断 wire 或 backend 错误是否已声明；供数据/能力层的错误来源使用。
func (c *Checker) errorDeclaredAny(ref string) bool {
	return c.errorCodeDeclared(ref) || c.errorIsBackendFull(ref)
}
