// render.go 从 _meta 字段规范渲染 contract-new 的最小骨架。
package contractspec

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"

	"go.yaml.in/yaml/v4"
)

// OwnerClientRef 把 client 名规范为 platform.registry.clients.<name> 全路径 ID。
func OwnerClientRef(name string) string {
	if name == "" || strings.HasPrefix(name, "platform.registry.clients.") {
		return name
	}
	return "platform.registry.clients." + name
}

// OwnerModuleRef 把模块名规范为 platform.registry.modules.<name> 全路径 ID。
func OwnerModuleRef(name string) string {
	if name == "" || strings.HasPrefix(name, "platform.registry.modules.") {
		return name
	}
	return "platform.registry.modules." + name
}

type tableScaffold struct {
	ID            string          `yaml:"id"`
	Summary       string          `yaml:"summary"`
	OwnerModule   string          `yaml:"owner_module"`
	SchemaVersion int             `yaml:"schema_version"`
	Stability     string          `yaml:"stability"`
	DoNot         []string        `yaml:"do_not"`
	Table         tableDef        `yaml:"table"`
	Columns       []columnDef     `yaml:"columns"`
	Constraints   []constraintDef `yaml:"constraints"`
	Indexes       []any           `yaml:"indexes"`
}

type tableDef struct {
	Name         string   `yaml:"name"`
	Extends      []string `yaml:"extends"`
	Entities     []string `yaml:"entities"`
	References   []string `yaml:"references"`
	ReferencedBy []string `yaml:"referenced_by"`
	Queries      []string `yaml:"queries"`
}

type columnDef struct {
	ID       string         `yaml:"id"`
	Type     string         `yaml:"type"`
	Nullable bool           `yaml:"nullable"`
	Comment  string         `yaml:"comment,omitempty"`
	Params   map[string]any `yaml:",inline"`
}

type constraintDef struct {
	ID          string   `yaml:"id"`
	Description string   `yaml:"description"`
	Columns     []string `yaml:"columns"`
	OnViolation string   `yaml:"on_violation"`
	UsedBy      []string `yaml:"used_by"`
}

type enumItemScaffold struct {
	ID          string              `yaml:"id"`
	Description string              `yaml:"description"`
	Lifecycles  []string            `yaml:"lifecycles"`
	Values      []enumValueScaffold `yaml:"values"`
	UsedBy      []string            `yaml:"used_by"`
}

type enumValueScaffold struct {
	Value       string `yaml:"value"`
	Code        int    `yaml:"code"`
	Description string `yaml:"description"`
}

type entityScaffold struct {
	ID            string                `yaml:"id"`
	Summary       string                `yaml:"summary"`
	OwnerModule   string                `yaml:"owner_module"`
	SchemaVersion int                   `yaml:"schema_version"`
	Stability     string                `yaml:"stability"`
	DoNot         []string              `yaml:"do_not"`
	Model         entityModelScaffold   `yaml:"model"`
	Fields        []entityFieldScaffold `yaml:"fields"`
	Validation    []any                 `yaml:"validation"`
}

type entityModelScaffold struct {
	Name       string   `yaml:"name"`
	Extends    []string `yaml:"extends"`
	Tables     []string `yaml:"tables"`
	Includes   []string `yaml:"includes"`
	IncludedBy []string `yaml:"included_by"`
	Queries    []string `yaml:"queries"`
}

type entityFieldScaffold struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`
}

type queryFileScaffold struct {
	ID            string              `yaml:"id"`
	Summary       string              `yaml:"summary"`
	OwnerModule   string              `yaml:"owner_module"`
	SchemaVersion int                 `yaml:"schema_version"`
	Stability     string              `yaml:"stability"`
	DoNot         []string            `yaml:"do_not"`
	CRUD          queryCRUDScaffold   `yaml:"crud"`
	Queries       []queryItemScaffold `yaml:"queries"`
}

// queryCRUDScaffold 以固定键序输出 crud，避免 Go map 的随机顺序。
type queryCRUDScaffold struct {
	Tables []queryCRUDTableScaffold
	Create []queryCRUDEntry
	Delete []queryCRUDEntry
	Update []queryCRUDEntry
	Read   []queryCRUDEntry
}

// queryCRUDTableScaffold 是 crud.tables 的一项；archives/caches 由 gen-graph 写回。
type queryCRUDTableScaffold struct {
	Table    string
	Archives []string
	Caches   []string
}

type queryCRUDEntry struct {
	Key     string
	Queries []string
}

// crudMapNode 以 flow mapping 输出一列：<table>.<column>: [ query ]。
func crudMapNode(entries []queryCRUDEntry) *yaml.Node {
	node := &yaml.Node{Kind: yaml.MappingNode}
	for _, entry := range entries {
		key := &yaml.Node{Kind: yaml.ScalarNode, Value: entry.Key}
		queries := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, q := range entry.Queries {
			queries.Content = append(queries.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: q})
		}
		node.Content = append(node.Content, key, queries)
	}
	return node
}

// MarshalYAML 固定 crud 子键顺序：tables → create → delete → update → read。
func (c queryCRUDScaffold) MarshalYAML() (any, error) {
	tables := &yaml.Node{Kind: yaml.SequenceNode}
	for _, table := range c.Tables {
		archives := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, ref := range table.Archives {
			archives.Content = append(archives.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: ref})
		}
		caches := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, ref := range table.Caches {
			caches.Content = append(caches.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: ref})
		}
		tables.Content = append(tables.Content, &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "table"},
			{Kind: yaml.ScalarNode, Value: table.Table},
			{Kind: yaml.ScalarNode, Value: "archives"}, archives,
			{Kind: yaml.ScalarNode, Value: "caches"}, caches,
		}})
	}
	return &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: "tables"}, tables,
		{Kind: yaml.ScalarNode, Value: "create"}, crudMapNode(c.Create),
		{Kind: yaml.ScalarNode, Value: "delete"}, crudMapNode(c.Delete),
		{Kind: yaml.ScalarNode, Value: "update"}, crudMapNode(c.Update),
		{Kind: yaml.ScalarNode, Value: "read"}, crudMapNode(c.Read),
	}}, nil
}

type queryItemScaffold struct {
	ID          string                  `yaml:"id"`
	Description string                  `yaml:"description"`
	Tables      []queryTableScaffold    `yaml:"tables"`
	Params      []queryParamScaffold    `yaml:"params"`
	Returns     []queryReturnScaffold   `yaml:"returns"`
	Errors      []string                `yaml:"errors"`
	IndexRef    []queryIndexRefScaffold `yaml:"index_ref"`
	UsedBy      []string                `yaml:"used_by"`
}

type queryIndexRefScaffold struct {
	Index   string
	Columns []string
}

// MarshalYAML 以 flow mapping 输出，保持 index_ref 一行一项。
func (r queryIndexRefScaffold) MarshalYAML() (any, error) {
	cols := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, c := range r.Columns {
		cols.Content = append(cols.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: c})
	}
	return &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: "index"},
		{Kind: yaml.ScalarNode, Value: r.Index},
		{Kind: yaml.ScalarNode, Value: "columns"},
		cols,
	}}, nil
}

type queryTableScaffold struct {
	Table   string
	Kind    string
	Columns []string
}

// MarshalYAML 以 flow mapping 输出单表：{ table, kind, columns }；无连接时不写 join。
func (r queryTableScaffold) MarshalYAML() (any, error) {
	columns := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, c := range r.Columns {
		columns.Content = append(columns.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: c})
	}
	return &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: "table"},
		{Kind: yaml.ScalarNode, Value: r.Table},
		{Kind: yaml.ScalarNode, Value: "kind"},
		{Kind: yaml.ScalarNode, Value: r.Kind},
		{Kind: yaml.ScalarNode, Value: "columns"},
		columns,
	}}, nil
}

type queryReturnScaffold struct {
	Name string `yaml:"id"`
	Kind string `yaml:"kind"`
	Type string `yaml:"type,omitempty"`
}

type queryParamScaffold struct {
	Name string `yaml:"id"`
	Type string `yaml:"type"`
}

func RenderTable(s *Schema, name, module, summary string) ([]byte, error) {
	return RenderTableWithColumnType(s, name, module, summary, "")
}

func RenderTableWithColumnType(s *Schema, name, module, summary, columnTypeOverride string) ([]byte, error) {
	if s == nil || s.Contract != "data.tables" {
		return nil, fmt.Errorf("RenderTable: want data.tables schema")
	}
	if !validName(name) {
		return nil, fmt.Errorf("RenderTable: invalid name %q (snake_case required)", name)
	}
	if !validName(module) {
		return nil, fmt.Errorf("RenderTable: invalid module %q (snake_case required)", module)
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderTable: summary must not be empty")
	}
	top := map[string]bool{
		"schema_version": true, "id": true, "summary": true, "stability": true,
		"owner_module": true, "do_not": true, "table": true,
		"columns": true, "constraints": true, "indexes": true,
	}
	if err := requireSupported(s.Fields, top, "data.tables"); err != nil {
		return nil, err
	}
	tableField, _ := FindField(s.Fields, "table")
	if err := requireSupported(tableField.Fields, map[string]bool{"name": true, "extends": true, "entities": true, "references": true, "queries": true, "referenced_by": true}, s.Contract+".table"); err != nil {
		return nil, err
	}
	columnField, _ := FindField(s.Fields, "columns")
	if err := requireSupported(columnField.ItemFields, map[string]bool{
		"id": true, "type": true, "nullable": true, "comment": true, "redundancy": true, "references": true,
	}, s.Contract+".columns"); err != nil {
		return nil, err
	}
	constraintsField, _ := FindField(s.Fields, "constraints")
	if err := requireSupported(constraintsField.ItemFields, map[string]bool{
		"id": true, "description": true, "columns": true, "on_violation": true, "used_by": true,
	}, s.Contract+".constraints"); err != nil {
		return nil, err
	}
	tableID := s.Targets.FileID(name + ".yaml")
	if tableID == "" {
		return nil, fmt.Errorf("RenderTable: cannot derive id from targets.id")
	}
	const baseTableID = "data.tables.base"
	columnName := firstExample(columnField.ItemFields, "id", "name")
	columnType := defaultString(columnField.ItemFields, "type", "_types.basics.string")
	if columnTypeOverride != "" {
		normalized, err := normalizeScaffoldColumnType(columnTypeOverride, s.ValueTypes)
		if err != nil {
			return nil, fmt.Errorf("RenderTable: %w", err)
		}
		columnType = normalized
	}
	columnParams, err := scaffoldFamilyParams(s, columnType)
	if err != nil {
		return nil, err
	}
	columnNullable := defaultBool(columnField.ItemFields, "nullable", false)
	doc := tableScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            tableID,
		Summary:       summary,
		Stability:     scaffoldStability,
		OwnerModule:   OwnerModuleRef(module),
		DoNot:         []string{},
		Table: tableDef{
			Name:         name,
			Extends:      []string{baseTableID},
			Entities:     []string{},
			References:   []string{},
			Queries:      []string{},
			ReferencedBy: []string{},
		},
		Columns: []columnDef{
			{ID: columnName, Type: columnType, Nullable: columnNullable, Comment: "TODO: 列说明", Params: columnParams},
		},
		Constraints: []constraintDef{},
		Indexes:     []any{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# %s\n\n", summary)
	return append([]byte(header), b...), nil
}

func RenderEnumItem(s *Schema, name, module string) ([]byte, error) {
	if s == nil || s.Contract != "data.enums" {
		return nil, fmt.Errorf("RenderEnumItem: want data.enums schema")
	}
	if !validName(name) {
		return nil, fmt.Errorf("RenderEnumItem: invalid name %q (snake_case required)", name)
	}
	if !validName(module) {
		return nil, fmt.Errorf("RenderEnumItem: invalid module %q (snake_case required)", module)
	}
	if s.Targets.Dir == "" {
		return nil, fmt.Errorf("RenderEnumItem: targets.dir must not be empty")
	}
	target := filepath.Join(s.Targets.Dir, module+".yaml")
	enumsField, _ := FindField(s.Fields, "enums")
	if err := requireSupported(enumsField.ItemFields, map[string]bool{
		"id": true, "description": true, "lifecycles": true,
		"used_by": true, "values": true,
	}, s.Contract+".enums"); err != nil {
		return nil, err
	}
	valuesField, _ := FindField(enumsField.ItemFields, "values")
	if err := requireSupported(valuesField.ItemFields, map[string]bool{"value": true, "code": true, "description": true}, s.Contract+".enums.values"); err != nil {
		return nil, err
	}
	doc := enumItemScaffold{
		ID:          name,
		Description: "TODO: 枚举用途",
		Lifecycles:  []string{},
		Values:      []enumValueScaffold{{Value: name, Code: -1, Description: "TODO: 枚举值说明"}},
		UsedBy:      []string{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# 追加到 %s 的 enums 列表；文件不存在时先创建 id: data.enums.%s、owner_module: platform.registry.modules.%s；示例 value/code 与 used_by 需替换。\n\n", target, module, module)
	return append([]byte(header), b...), nil
}

type queuePayloadScaffold struct {
	ID          string `yaml:"id"`
	Type        string `yaml:"type"`
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
}

type queueConsumerScaffold struct {
	ID               string `yaml:"id"`
	Summary          string `yaml:"summary"`
	Service          string `yaml:"service"`
	MaxConcurrency   int    `yaml:"max_concurrency"`
	ExecutionTimeout string `yaml:"execution_timeout"`
	LeaseTTL         string `yaml:"lease_ttl,omitempty"`
}

type queueItemScaffold struct {
	ID        string                  `yaml:"id"`
	Summary   string                  `yaml:"summary"`
	Kind      string                  `yaml:"kind"`
	Ordering  string                  `yaml:"ordering,omitempty"`
	Payload   []queuePayloadScaffold  `yaml:"payload"`
	Consumers []queueConsumerScaffold `yaml:"consumers"`
}

// RenderQueueItem 生成一个可追加到 contracts/capabilities/queues.yaml 的队列骨架。
// emitted_by 由 gen-graph 从 kind=queue step 反推，骨架不写。
func RenderQueueItem(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "cap.queues" {
		return nil, fmt.Errorf("RenderQueueItem: want cap.queues schema")
	}
	if !validName(name) {
		return nil, fmt.Errorf("RenderQueueItem: invalid name %q (snake_case required)", name)
	}
	if !validName(module) {
		return nil, fmt.Errorf("RenderQueueItem: invalid module %q (snake_case required)", module)
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderQueueItem: summary must not be empty")
	}
	queuesField, ok := FindField(s.Fields, "queues")
	if !ok {
		return nil, fmt.Errorf("RenderQueueItem: schema has no queues field")
	}
	if err := requireSupported(queuesField.ItemFields, map[string]bool{
		"id": true, "summary": true, "kind": true, "ordering": true, "capacity": true,
		"payload": true, "emitted_by": true, "delay": true, "timeout": true,
		"consumers": true,
	}, s.Contract+".queues"); err != nil {
		return nil, err
	}
	payloadField, _ := FindField(queuesField.ItemFields, "payload")
	if err := requireSupported(payloadField.ItemFields, map[string]bool{"id": true, "type": true, "required": true, "description": true}, s.Contract+".queues.payload"); err != nil {
		return nil, err
	}
	consumersField, _ := FindField(queuesField.ItemFields, "consumers")
	if err := requireSupported(consumersField.ItemFields, map[string]bool{"id": true, "summary": true, "service": true, "max_concurrency": true, "execution_timeout": true, "lease_ttl": true, "retry": true}, s.Contract+".queues.consumers"); err != nil {
		return nil, err
	}
	doc := queueItemScaffold{
		ID:      name,
		Summary: summary,
		Kind:    "event",
		Payload: []queuePayloadScaffold{
			{ID: "id", Type: "_types.customs.id", Required: true, Description: "TODO: 载荷字段说明"},
		},
		Consumers: []queueConsumerScaffold{
			{ID: "consume", Summary: "TODO: 消费说明", Service: contractid.ServiceID("cap.services."+module, name), MaxConcurrency: 1, ExecutionTimeout: "30s"},
		},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	target := filepath.Join(s.Targets.Dir, s.Targets.Glob)
	header := fmt.Sprintf("# 追加到 %s 的 queues 列表；替换 TODO 与示例 service。\n# emitted_by 由 make gen-graph 从 kind=queue 的 service step 反推；event 至少一个消费者，command 恰好一个；make contract-check。\n\n", target)
	return append([]byte(header), b...), nil
}

// RenderEntity 生成单表读模型的最小骨架；tableID 是目标表契约 ID。
func RenderEntity(s *Schema, name, tableID, ownerModule, summary string) ([]byte, error) {
	if s == nil || s.Contract != "data.entities" {
		return nil, fmt.Errorf("RenderEntity: want data.entities schema")
	}
	if !validName(name) || strings.TrimSpace(tableID) == "" {
		return nil, fmt.Errorf("RenderEntity: invalid name/tableID")
	}
	ownerModule = OwnerModuleRef(ownerModule)
	if !strings.HasPrefix(ownerModule, "platform.registry.modules.") || !validName(strings.TrimPrefix(ownerModule, "platform.registry.modules.")) {
		return nil, fmt.Errorf("RenderEntity: invalid owner_module (platform.registry.modules.<snake_case> required)")
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderEntity: summary must not be empty")
	}
	top := map[string]bool{
		"id": true, "summary": true, "owner_module": true, "schema_version": true,
		"stability": true, "do_not": true, "model": true, "fields": true, "validation": true,
	}
	if err := requireSupported(s.Fields, top, "data.entities"); err != nil {
		return nil, err
	}
	modelField, ok := FindField(s.Fields, "model")
	if !ok {
		return nil, fmt.Errorf("RenderEntity: model is missing in schema")
	}
	if err := requireSupported(modelField.Fields, map[string]bool{
		"name": true, "extends": true, "tables": true, "includes": true, "queries": true, "included_by": true,
	}, "data.entities.model"); err != nil {
		return nil, err
	}
	fieldsField, ok := FindField(s.Fields, "fields")
	if !ok {
		return nil, fmt.Errorf("RenderEntity: fields is missing in schema")
	}
	if err := requireSupported(fieldsField.ItemFields, map[string]bool{
		"name": true, "id": true, "description": true, "type": true,
		"source": true, "sensitivity": true,
	}, "data.entities.fields"); err != nil {
		return nil, err
	}
	entityID := s.Targets.FileID(name + ".yaml")
	if entityID == "" {
		return nil, fmt.Errorf("RenderEntity: cannot derive id from targets.id")
	}
	doc := entityScaffold{
		ID:            entityID,
		Summary:       summary,
		OwnerModule:   OwnerModuleRef(ownerModule),
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		Stability:     scaffoldStability,
		DoNot:         []string{},
		Model: entityModelScaffold{
			Name:       lowerCamel(name),
			Extends:    []string{"data.entities.base"},
			Tables:     []string{tableID},
			Includes:   []string{},
			Queries:    []string{},
			IncludedBy: []string{},
		},
		Fields:     []entityFieldScaffold{},
		Validation: []any{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# %s\n\n", summary)
	return append([]byte(header), b...), nil
}

// RenderQuery 生成查询文件的最小合法骨架：SELECT EXISTS 只依赖主键 id。
// columns 是该表的全部列（含继承列），用于生成覆盖完整的 crud 索引。
func RenderQuery(s *Schema, name, module, tableID, summary string, columns []string) ([]byte, error) {
	if s == nil || s.Contract != "data.queries" {
		return nil, fmt.Errorf("RenderQuery: want data.queries schema")
	}
	if !validName(name) || !validName(module) || strings.TrimSpace(tableID) == "" {
		return nil, fmt.Errorf("RenderQuery: invalid name/module/tableID")
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderQuery: summary must not be empty")
	}
	if len(columns) == 0 {
		return nil, fmt.Errorf("RenderQuery: table columns must not be empty")
	}
	top := map[string]bool{
		"schema_version": true, "id": true, "summary": true, "stability": true,
		"owner_module": true, "do_not": true, "crud": true, "queries": true,
	}
	if err := requireSupported(s.Fields, top, "data.queries"); err != nil {
		return nil, err
	}
	queriesField, ok := FindField(s.Fields, "queries")
	if !ok {
		return nil, fmt.Errorf("RenderQuery: queries is missing in schema")
	}
	if err := requireSupported(queriesField.ItemFields, map[string]bool{
		"id": true, "description": true, "tables": true,
		"params": true, "returns": true, "errors": true, "index_ref": true, "used_by": true,
	}, "data.queries.queries"); err != nil {
		return nil, err
	}
	tablesField, ok := FindField(queriesField.ItemFields, "tables")
	if !ok {
		return nil, fmt.Errorf("RenderQuery: tables is missing in schema")
	}
	if err := requireSupported(tablesField.ItemFields, map[string]bool{
		"table": true, "kind": true, "columns": true, "join": true, "references": true, "redundancy": true,
	}, "data.queries.queries.tables"); err != nil {
		return nil, err
	}
	paramsField, ok := FindField(queriesField.ItemFields, "params")
	if !ok {
		return nil, fmt.Errorf("RenderQuery: params is missing in schema")
	}
	if err := requireSupported(paramsField.ItemFields, map[string]bool{
		"id": true, "type": true,
	}, "data.queries.queries.params"); err != nil {
		return nil, err
	}
	returnsField, ok := FindField(queriesField.ItemFields, "returns")
	if !ok {
		return nil, fmt.Errorf("RenderQuery: returns is missing in schema")
	}
	if err := requireSupported(returnsField.ItemFields, map[string]bool{
		"id": true, "kind": true,
	}, "data.queries.queries.returns"); err != nil {
		return nil, err
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderQuery: cannot derive id from targets.id")
	}
	queryName := "exists_" + name
	tableName := scaffoldTableName(tableID)
	empty := func() []queryCRUDEntry {
		entries := make([]queryCRUDEntry, 0, len(columns))
		for _, column := range columns {
			entries = append(entries, queryCRUDEntry{Key: tableName + "." + column})
		}
		return entries
	}
	read := make([]queryCRUDEntry, 0, len(columns))
	for _, column := range columns {
		entry := queryCRUDEntry{Key: tableName + "." + column}
		if column == "id" {
			entry.Queries = []string{queryName}
		}
		read = append(read, entry)
	}
	doc := queryFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		OwnerModule:   OwnerModuleRef(module),
		DoNot:         []string{},
		CRUD: queryCRUDScaffold{
			Tables: []queryCRUDTableScaffold{{Table: tableID}},
			Create: empty(),
			Delete: empty(),
			Update: empty(),
			Read:   read,
		},
		Queries: []queryItemScaffold{{
			ID:          queryName,
			Description: "TODO: 查询语义",
			Tables:      []queryTableScaffold{{Table: tableID, Kind: "read", Columns: []string{"id"}}},
			Params:      []queryParamScaffold{{Name: "ctx", Type: "context.Context"}, {Name: "id", Type: "_types.customs.id"}},
			Returns:     []queryReturnScaffold{{Name: "exists", Kind: "scalar", Type: "_types.basics.boolean"}, {Name: "err", Kind: "error"}},
			Errors:      []string{},
			IndexRef:    []queryIndexRefScaffold{{Index: tableID + ".indexes.pk", Columns: []string{"id"}}},
			UsedBy:      []string{},
		}},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# %s\n\n", summary)
	return append([]byte(header), b...), nil
}

// scaffoldTableName 取表 ID 的最后一段，与 crud 键的短表名一致。
func scaffoldTableName(tableID string) string {
	if i := strings.LastIndexByte(tableID, '.'); i >= 0 {
		return tableID[i+1:]
	}
	return tableID
}

// normalizeScaffoldColumnType 把 contract-new 的 column_type 归一为具体类型引用：
// 单变体族用 _types.basics.<family>，integer/float 默认 32/64，其余多变体族取首个 variant。
func normalizeScaffoldColumnType(raw string, vt ValueTypes) (string, error) {
	ref := strings.TrimSpace(raw)
	if !strings.HasPrefix(ref, "_types.basics.") {
		ref = "_types.basics." + strings.TrimPrefix(ref, "_types.")
	}
	family, variant, ok := SplitBasicsRef(ref)
	if !ok {
		return "", fmt.Errorf("unknown column type %q (not a family or custom type)", raw)
	}
	if _, custom := vt.CustomTypes[family]; custom {
		if variant != "" {
			return "", fmt.Errorf("custom type %s does not take a variant", family)
		}
		return "_types.basics." + family, nil
	}
	if family == "any" {
		return "_types.basics.any", nil
	}
	fam, ok := vt.TypeFamilies[family]
	if !ok {
		return "", fmt.Errorf("unknown column type %q (not a family or custom type)", raw)
	}
	if variant == "" && family == "timestamp" {
		variant = "time"
	}
	if variant == "" && family == "datetime" {
		variant = "timezone"
	}
	if variant == "" {
		if len(fam.Types) == 1 {
			if _, ok := fam.Types[family]; ok {
				return "_types.basics." + family, nil
			}
		}
		switch family {
		case "integer":
			variant = "32"
		case "float":
			variant = "64"
		}
		if variant == "" {
			keys := make([]string, 0, len(fam.Types))
			for key := range fam.Types {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			if len(keys) > 0 {
				variant = keys[0]
			}
		}
	}
	if _, ok := fam.Types[variant]; !ok {
		return "", fmt.Errorf("unknown variant %q for column type %s", variant, family)
	}
	if len(fam.Types) == 1 {
		if _, ok := fam.Types[family]; ok && variant == family {
			return "_types.basics." + family, nil
		}
	}
	return "_types.basics." + family + "." + variant, nil
}

func scaffoldFamilyParams(s *Schema, columnType string) (map[string]any, error) {
	family, _, _ := SplitBasicsRef(columnType)
	if family == "" {
		family = columnType
	}
	columnType = family
	if _, custom := s.ValueTypes.CustomTypes[columnType]; custom {
		return nil, nil
	}
	fam, ok := s.ValueTypes.TypeFamilies[columnType]
	if !ok {
		return nil, nil
	}
	hasRequired := false
	for _, def := range fam.Params {
		if def.Required {
			hasRequired = true
			break
		}
	}
	// 只有含 required 参数的类型族才需要骨架扩展字段；
	// string/integer 等可选参数不强行写入，避免生成无意义的 0/false。
	if !hasRequired {
		return nil, nil
	}
	out := map[string]any{}
	for name, def := range fam.Params {
		if def.Default != nil {
			out[name] = def.Default
			continue
		}
		if len(def.Examples) > 0 {
			out[name] = def.Examples[0]
			continue
		}
		if def.Required {
			return nil, fmt.Errorf("scaffold %s.%s: required param has no default/examples", columnType, name)
		}
	}
	return out, nil
}

var snakeNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// scaffoldStability 固定 draft：stable 的进入/退出必须由用户手动修改，生成器不得写入 stable。
const scaffoldStability = "draft"

func validName(s string) bool {
	return snakeNamePattern.MatchString(s)
}

func firstExample(fields []Field, name, fallback string) string {
	for _, f := range fields {
		if f.Name != name {
			continue
		}
		if len(f.Examples) > 0 {
			if s, ok := f.Examples[0].(string); ok && s != "" {
				return s
			}
		}
		if s, ok := f.Default.(string); ok && s != "" {
			return s
		}
	}
	return fallback
}

func defaultString(fields []Field, name, fallback string) string {
	f, ok := FindField(fields, name)
	if !ok {
		return fallback
	}
	if s, ok := f.Default.(string); ok && s != "" {
		return s
	}
	if s, ok := f.Const.(string); ok && s != "" {
		return s
	}
	return fallback
}

func defaultBool(fields []Field, name string, fallback bool) bool {
	f, ok := FindField(fields, name)
	if !ok {
		return fallback
	}
	if b, ok := f.Default.(bool); ok {
		return b
	}
	return fallback
}

func intConst(fields []Field, name string, fallback int) int {
	f, ok := FindField(fields, name)
	if !ok {
		return fallback
	}
	switch v := f.Const.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case uint64:
		return int(v)
	}
	return fallback
}

func lowerCamel(s string) string {
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i == 0 {
			parts[i] = strings.ToLower(p[:1]) + p[1:]
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "")
}

func requireSupported(fields []Field, supported map[string]bool, where string) error {
	for _, f := range fields {
		if f.Required && !supported[f.Name] {
			return fmt.Errorf("%s: required field %q has no scaffold rule", where, f.Name)
		}
	}
	return nil
}

func marshal2(v any) ([]byte, error) {
	var raw bytes.Buffer
	enc := yaml.NewEncoder(&raw)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw.Bytes(), &doc); err != nil {
		return nil, err
	}
	quoteScaffoldProse(&doc)
	var buf bytes.Buffer
	enc = yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var scaffoldProseKeys = map[string]bool{
	"comment": true, "description": true, "label": true, "note": true,
	"summary": true, "text": true, "title": true,
	"semantics": true, "caution": true, "generates": true,
	"when": true,
}

var scaffoldProseListKeys = map[string]bool{"common_mistakes": true, "do_not": true}

// ScaffoldProseKeys 返回 contract-new 会强制双引号的字段名，供 checker 侧做漂移检查。
func ScaffoldProseKeys() []string {
	keys := make([]string, 0, len(scaffoldProseKeys))
	for key := range scaffoldProseKeys {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// ScaffoldProseListKeys 返回 contract-new 会强制列表项双引号的字段名。
func ScaffoldProseListKeys() []string {
	keys := make([]string, 0, len(scaffoldProseListKeys))
	for key := range scaffoldProseListKeys {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// quoteScaffoldProse 让 contract-new 产物满足 contract-check 的双引号规则。
func quoteScaffoldProse(n *yaml.Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, child := range n.Content {
			quoteScaffoldProse(child)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if scaffoldProseKeys[k.Value] && v.Kind == yaml.ScalarNode {
				v.Style = yaml.DoubleQuotedStyle
			}
			if scaffoldProseListKeys[k.Value] && v.Kind == yaml.SequenceNode {
				for _, item := range v.Content {
					if item.Kind == yaml.ScalarNode {
						item.Style = yaml.DoubleQuotedStyle
					}
				}
			}
			quoteScaffoldProse(v)
		}
	}
}

type serviceFileScaffold struct {
	ID            string                           `yaml:"id"`
	Summary       string                           `yaml:"summary"`
	OwnerModule   string                           `yaml:"owner_module"`
	SchemaVersion int                              `yaml:"schema_version"`
	Stability     string                           `yaml:"stability"`
	DoNot         []string                         `yaml:"do_not"`
	Mount         serviceMountScaffold             `yaml:"mount"`
	Schemas       map[string]serviceSchemaScaffold `yaml:"schemas,omitempty"`
	Services      []serviceItemScaffold            `yaml:"services"`
}

type serviceMountScaffold struct {
	Handlers     []string   `yaml:"handlers"`
	Publics      []string   `yaml:"publics"`
	Internals    []string   `yaml:"internals"`
	Transactions [][]string `yaml:"transactions"`
	Crons        []string   `yaml:"crons"`
	Queues       []string   `yaml:"queues"`
}

type serviceSchemaScaffold struct {
	Kind       string                    `yaml:"kind,omitempty"`
	Type       string                    `yaml:"type,omitempty"`
	Properties []servicePropertyScaffold `yaml:"properties,omitempty"`
	Items      *serviceSchemaScaffold    `yaml:"items,omitempty"`
	MinItems   *int                      `yaml:"min_items,omitempty"`
	MaxItems   *int                      `yaml:"max_items,omitempty"`
}

// servicePropertyScaffold 是 object.properties[] 的槽位条目：值域用 schema，
// 方向/存在性/可空/默认值只在这里出现。
type servicePropertyScaffold struct {
	Name        string                `yaml:"id"`
	Schema      serviceSchemaScaffold `yaml:"schema"`
	Required    bool                  `yaml:"required,omitempty"`
	Nullable    bool                  `yaml:"nullable,omitempty"`
	ReadOnly    bool                  `yaml:"read_only,omitempty"`
	WriteOnly   bool                  `yaml:"write_only,omitempty"`
	Default     any                   `yaml:"default,omitempty"`
	Description string                `yaml:"description"`
}

type serviceItemScaffold struct {
	ID      string              `yaml:"id"`
	Summary string              `yaml:"summary"`
	Kind    string              `yaml:"kind"`
	Params  []methodArgScaffold `yaml:"params"`
	Returns []methodArgScaffold `yaml:"returns"`
	Steps   []stepScaffold      `yaml:"steps"`
	UsedBy  []string            `yaml:"used_by"`
}

type stepScaffold struct {
	ID      string              `yaml:"id"`
	Summary string              `yaml:"summary"`
	Kind    string              `yaml:"kind"`
	Input   []inputScaffold     `yaml:"input,omitempty"`
	Output  []outputScaffold    `yaml:"output,omitempty"`
	Errors  []stepErrorScaffold `yaml:"errors,omitempty"`
	Rules   []ruleRefScaffold   `yaml:"rules"`
	Goto    string              `yaml:"goto"`
}

type stepErrorScaffold struct {
	Error   string   `yaml:"error"`
	Sources []string `yaml:"sources,omitempty"`
}

type ruleRefScaffold struct {
	Rule    string   `yaml:"rule"`
	Sources []string `yaml:"source,omitempty"`
}

type inputScaffold struct {
	Name        string `yaml:"id"`
	Value       string `yaml:"value"`
	Description string `yaml:"description"`
	Default     any    `yaml:"default,omitempty"`
}

type outputScaffold struct {
	Name        string `yaml:"id"`
	Type        string `yaml:"type"`
	Description string `yaml:"description"`
}

type methodArgScaffold struct {
	Name     string `yaml:"id"`
	Type     string `yaml:"type"`
	Value    string `yaml:"value,omitempty"`
	Nullable bool   `yaml:"nullable,omitempty"`
	Default  any    `yaml:"default,omitempty"`
}

type flowFileScaffold struct {
	ID            string                  `yaml:"id"`
	Summary       string                  `yaml:"summary"`
	OwnerClient   string                  `yaml:"owner_client"`
	SchemaVersion int                     `yaml:"schema_version"`
	Stability     string                  `yaml:"stability"`
	DoNot         []string                `yaml:"do_not"`
	Info          flowInfoScaffold        `yaml:"info"`
	Operations    []flowOperationScaffold `yaml:"operations"`
	Rules         []flowRuleScaffold      `yaml:"rules"`
}

type flowInfoScaffold struct {
	Pages     []string           `yaml:"pages"`
	Protocols []string           `yaml:"protocols"`
	Pipelines []pipelineScaffold `yaml:"pipelines"`
}

type pipelineScaffold struct {
	ID      string                 `yaml:"id"`
	Summary string                 `yaml:"summary"`
	Path    []pipelinePathScaffold `yaml:"path"`
}

type pipelinePathScaffold struct {
	Operation string `yaml:"operation,omitempty"`
	Pipeline  string `yaml:"pipeline,omitempty"`
}

type flowOperationScaffold struct {
	ID            string               `yaml:"id"`
	Summary       string               `yaml:"summary"`
	Params        []flowInputScaffold  `yaml:"params"`
	Returns       []flowOutputScaffold `yaml:"returns"`
	Steps         []flowStepScaffold   `yaml:"steps"`
	ImplementedBy []string             `yaml:"implemented_by"`
}

type flowOperationRuleScaffold struct {
	Rule          string   `yaml:"rule"`
	ImplementedBy []string `yaml:"implemented_by,omitempty"`
}

type flowInputScaffold struct {
	Name        string `yaml:"id"`
	Type        string `yaml:"type"`
	Nullable    bool   `yaml:"nullable,omitempty"`
	Default     any    `yaml:"default,omitempty"`
	Description string `yaml:"description"`
}

type flowOutputScaffold struct {
	Name        string `yaml:"id"`
	Type        string `yaml:"type"`
	Value       string `yaml:"value,omitempty"`
	Nullable    bool   `yaml:"nullable"`
	Description string `yaml:"description"`
}

type flowStepScaffold struct {
	ID        string                      `yaml:"id"`
	Summary   string                      `yaml:"summary"`
	Kind      string                      `yaml:"kind"`
	Input     []flowStepInputScaffold     `yaml:"input"`
	Output    []flowStepOutputScaffold    `yaml:"output"`
	Errors    []string                    `yaml:"errors"`
	Operation string                      `yaml:"operation,omitempty"`
	Protocol  string                      `yaml:"protocol,omitempty"`
	When      []flowWhenScaffold          `yaml:"when,omitempty"`
	Rules     []flowOperationRuleScaffold `yaml:"rules"`
	Goto      string                      `yaml:"goto"`
}

type flowWhenScaffold struct {
	Input string `yaml:"input"`
	Expr  string `yaml:"expr"`
	Goto  string `yaml:"goto"`
}

type flowStepInputScaffold struct {
	ID          string `yaml:"id"`
	Value       string `yaml:"value"`
	Description string `yaml:"description"`
}

type flowStepOutputScaffold struct {
	ID          string `yaml:"id"`
	Type        string `yaml:"type"`
	Nullable    bool   `yaml:"nullable"`
	Description string `yaml:"description"`
}

type flowRuleScaffold struct {
	ID      string   `yaml:"id"`
	Summary string   `yaml:"summary"`
	UsedBy  []string `yaml:"used_by"`
}

type lifecycleFileScaffold struct {
	ID            string                     `yaml:"id"`
	Summary       string                     `yaml:"summary"`
	OwnerModule   string                     `yaml:"owner_module"`
	SchemaVersion int                        `yaml:"schema_version"`
	Stability     string                     `yaml:"stability"`
	DoNot         []string                   `yaml:"do_not"`
	Enum          string                     `yaml:"enum"`
	States        lifecycleStatesScaffold    `yaml:"states"`
	Subjects      []lifecycleSubjectScaffold `yaml:"subjects"`
	Create        lifecycleActionScaffold    `yaml:"create"`
	Gates         []lifecycleGateScaffold    `yaml:"gates"`
}

type lifecycleGateScaffold struct {
	ID            string   `yaml:"id"`
	Description   string   `yaml:"description"`
	Values        []string `yaml:"values"`
	ImplementedBy []string `yaml:"implemented_by"`
}

type lifecycleActionScaffold struct {
	Requires      []lifecycleRequireScaffold `yaml:"requires"`
	ImplementedBy []string                   `yaml:"implemented_by"`
}

type lifecycleRequireScaffold struct {
	Lifecycle   string   `yaml:"lifecycle"`
	States      []string `yaml:"states"`
	Rules       []string `yaml:"rules,omitempty"`
	OnViolation string   `yaml:"on_violation"`
}

type lifecycleStatesScaffold struct {
	Values  []string `yaml:"values"`
	Initial string   `yaml:"initial"`
	Final   []string `yaml:"final"`
}

type lifecycleSubjectScaffold struct {
	Entity string `yaml:"entity"`
	Field  string `yaml:"field"`
}

type httpMountScaffold struct {
	Resources []string `yaml:"resources"`
	Services  []string `yaml:"services"`
}

type httpResponseScaffold struct {
	Headers []any  `yaml:"headers"`
	Code    int    `yaml:"code"`
	Msg     string `yaml:"msg"`
	Data    any    `yaml:"data,omitempty"`
}

type httpResponseBodyScaffold struct {
	Kind string `yaml:"kind"`
	Type string `yaml:"type"`
	From string `yaml:"from"`
}

type httpHeaderScaffold struct {
	Name        string `yaml:"name"`
	Value       string `yaml:"value"`
	Description string `yaml:"description"`
}

type httpQueryScaffold struct {
	Name        string `yaml:"name"`
	Type        string `yaml:"type"`
	Description string `yaml:"description"`
	To          string `yaml:"to"`
}

type httpOperationScaffold struct {
	Summary  string                            `yaml:"summary"`
	Service  string                            `yaml:"service"`
	Request  map[string]any                    `yaml:"request"`
	Response map[string][]httpResponseScaffold `yaml:"response"`
	UsedBy   []string                          `yaml:"used_by"`
}

type httpFileScaffold struct {
	ID            string            `yaml:"id"`
	Summary       string            `yaml:"summary"`
	OwnerClient   string            `yaml:"owner_client"`
	OwnerModule   string            `yaml:"owner_module"`
	SchemaVersion int               `yaml:"schema_version"`
	Stability     string            `yaml:"stability"`
	DoNot         []string          `yaml:"do_not"`
	Mount         httpMountScaffold `yaml:"mount"`
	Paths         map[string]any    `yaml:"paths"`
}

// RenderService 生成 cap.services 的最小合法骨架。
func RenderService(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "cap.services" {
		return nil, fmt.Errorf("RenderService: want cap.services schema")
	}
	if !validName(name) || !validName(module) {
		return nil, fmt.Errorf("RenderService: invalid name/module")
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderService: summary must not be empty")
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "owner_module": true, "schema_version": true,
		"stability": true, "do_not": true, "mount": true,
		"schemas": true, "services": true,
	}, "cap.services"); err != nil {
		return nil, err
	}
	if f, ok := FindField(s.Fields, "services"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{
			"id": true, "summary": true, "kind": true, "params": true,
			"returns": true, "steps": true, "used_by": true,
		}, "cap.services.services"); err != nil {
			return nil, err
		}
		if steps, ok := FindField(f.ItemFields, "steps"); ok {
			if err := requireSupported(steps.ItemFields, map[string]bool{
				"id": true, "kind": true, "summary": true,
				"input": true, "output": true, "errors": true,
				"queue": true, "rules": true, "lifecycles": true, "validations": true,
				"goto": true, "when": true, "query": true, "service": true, "async": true,
			}, "cap.services.steps"); err != nil {
				return nil, err
			}
			if query, ok := FindField(steps.ItemFields, "query"); ok {
				if err := requireSupported(query.Fields, map[string]bool{"ref": true, "tx": true}, "cap.services.steps.query"); err != nil {
					return nil, err
				}
			}
			if output, ok := FindField(steps.ItemFields, "output"); ok {
				if err := requireSupported(output.ItemFields, map[string]bool{"id": true, "type": true, "description": true, "nullable": true}, "cap.services.steps.output"); err != nil {
					return nil, err
				}
			}
			if input, ok := FindField(steps.ItemFields, "input"); ok {
				if err := requireSupported(input.ItemFields, map[string]bool{"id": true, "value": true, "description": true, "default": true}, "cap.services.steps.input"); err != nil {
					return nil, err
				}
			}
		}
		if f, ok := FindField(f.ItemFields, "params"); ok {
			if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "type": true, "nullable": true, "default": true}, "cap.services.params"); err != nil {
				return nil, err
			}
		}
		if f, ok := FindField(f.ItemFields, "returns"); ok {
			if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "type": true, "value": true, "nullable": true}, "cap.services.returns"); err != nil {
				return nil, err
			}
		}
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderService: cannot derive id from targets.id")
	}
	doc := serviceFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 实例级负向约束"},
		OwnerModule:   OwnerModuleRef(module),
		Mount: serviceMountScaffold{
			Handlers: []string{}, Publics: []string{}, Internals: []string{},
			Transactions: [][]string{}, Crons: []string{}, Queues: []string{},
		},
		Schemas: map[string]serviceSchemaScaffold{
			"GetInput": {
				Kind: "_types.schemas.object",
				Properties: []servicePropertyScaffold{{
					Name:        "id",
					Schema:      serviceSchemaScaffold{Type: "_types.customs.id"},
					Required:    true,
					Description: "TODO: 字段说明",
				}},
			},
			"GetOutput": {
				Kind: "_types.schemas.object",
				Properties: []servicePropertyScaffold{{
					Name:        "value",
					Schema:      serviceSchemaScaffold{Type: "_types.basics.any"},
					Required:    true,
					Description: "TODO: 字段说明",
				}},
			},
		},
		Services: []serviceItemScaffold{{
			ID:      "get",
			Summary: "TODO: 服务说明",
			Kind:    "protocol",
			Params:  []methodArgScaffold{{Name: "ctx", Type: "context.Context"}, {Name: "input", Type: fileID + ".schemas.GetInput"}},
			Returns: []methodArgScaffold{{Name: "value", Type: fileID + ".schemas.GetOutput", Value: fileID + ".services.get.steps.load.output.value"}, {Name: "err", Type: "error", Value: "*"}},
			UsedBy:  []string{contractid.HTTPOperationID(contractid.PrefixID("cap.protocols.http.", name), "admin", "v1", name, "get")},
			Steps: []stepScaffold{
				{
					ID:      "load",
					Kind:    "logic",
					Summary: "TODO: 实现步骤",
					Input:   []inputScaffold{{Name: "input", Value: "params.input", Description: "TODO: 入参用途"}},
					Output:  []outputScaffold{{Name: "value", Type: fileID + ".schemas.GetOutput", Description: "TODO: 产出说明"}},
					Errors:  []stepErrorScaffold{{Error: "platform.errors.base.errors.COMMON_INTERNAL", Sources: []string{"self"}}},
					Rules:   []ruleRefScaffold{},
					Goto:    "$end",
				},
			},
		}},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

// RenderFlow 生成 feature.flows 的最小骨架。
func RenderFlow(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "feature.flows" {
		return nil, fmt.Errorf("RenderFlow: want feature.flows schema")
	}
	if !validName(name) || !validName(module) {
		return nil, fmt.Errorf("RenderFlow: invalid name/module")
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "owner_client": true, "schema_version": true,
		"stability": true, "do_not": true, "info": true, "operations": true, "rules": true,
	}, "feature.flows"); err != nil {
		return nil, err
	}
	if f, ok := FindField(s.Fields, "info"); ok {
		if err := requireSupported(f.Fields, map[string]bool{"pages": true, "protocols": true, "pipelines": true}, "feature.flows.info"); err != nil {
			return nil, err
		}
		if p, ok := FindField(f.Fields, "pipelines"); ok {
			if err := requireSupported(p.ItemFields, map[string]bool{"id": true, "summary": true, "path": true}, "feature.flows.info.pipelines"); err != nil {
				return nil, err
			}
			if path, ok := FindField(p.ItemFields, "path"); ok {
				if err := requireSupported(path.ItemFields, map[string]bool{"operation": true, "pipeline": true}, "feature.flows.info.pipelines.path"); err != nil {
					return nil, err
				}
			}
		}
	}
	if f, ok := FindField(s.Fields, "operations"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "summary": true, "params": true, "returns": true, "steps": true, "implemented_by": true}, "feature.flows.operations"); err != nil {
			return nil, err
		}
		if params, ok := FindField(f.ItemFields, "params"); ok {
			if err := requireSupported(params.ItemFields, map[string]bool{"id": true, "type": true, "nullable": true, "default": true, "description": true}, "feature.flows.operations.params"); err != nil {
				return nil, err
			}
		}
		if returns, ok := FindField(f.ItemFields, "returns"); ok {
			if err := requireSupported(returns.ItemFields, map[string]bool{"id": true, "type": true, "value": true, "nullable": true, "description": true}, "feature.flows.operations.returns"); err != nil {
				return nil, err
			}
		}
		if steps, ok := FindField(f.ItemFields, "steps"); ok {
			if err := requireSupported(steps.ItemFields, map[string]bool{"id": true, "summary": true, "kind": true, "input": true, "output": true, "errors": true, "operation": true, "protocol": true, "when": true, "rules": true, "goto": true}, "feature.flows.operations.steps"); err != nil {
				return nil, err
			}
			if input, ok := FindField(steps.ItemFields, "input"); ok {
				if err := requireSupported(input.ItemFields, map[string]bool{"id": true, "value": true, "description": true, "default": true}, "feature.flows.operations.steps.input"); err != nil {
					return nil, err
				}
			}
			if output, ok := FindField(steps.ItemFields, "output"); ok {
				if err := requireSupported(output.ItemFields, map[string]bool{"id": true, "type": true, "nullable": true, "description": true}, "feature.flows.operations.steps.output"); err != nil {
					return nil, err
				}
			}
			if rules, ok := FindField(steps.ItemFields, "rules"); ok {
				if err := requireSupported(rules.ItemFields, map[string]bool{"rule": true, "implemented_by": true}, "feature.flows.operations.steps.rules"); err != nil {
					return nil, err
				}
			}
			if errors, ok := FindField(steps.ItemFields, "errors"); ok {
				if err := requireSupported(errors.ItemFields, map[string]bool{"error": true, "sources": true}, "feature.flows.operations.steps.errors"); err != nil {
					return nil, err
				}
			}
			if when, ok := FindField(steps.ItemFields, "when"); ok {
				if err := requireSupported(when.ItemFields, map[string]bool{"input": true, "expr": true, "goto": true}, "feature.flows.operations.steps.when"); err != nil {
					return nil, err
				}
			}
		}
	}
	if f, ok := FindField(s.Fields, "rules"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "summary": true, "used_by": true}, "feature.flows.rules"); err != nil {
			return nil, err
		}
	}
	fileID := s.Targets.FileID(name + ".yaml")
	doc := flowFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 流程级负向约束"},
		OwnerClient:   OwnerClientRef("admin"),
		Info: flowInfoScaffold{
			Pages:     []string{"feature.pages." + name},
			Protocols: []string{contractid.HTTPOperationID("cap.protocols.http."+name, "admin", "v1", name, "get")},
			Pipelines: []pipelineScaffold{{ID: "example", Summary: "TODO: 流水线", Path: []pipelinePathScaffold{{Operation: "example"}}}},
		},
		Operations: []flowOperationScaffold{{
			ID:      "example",
			Summary: "TODO: 业务操作",
			Params: []flowInputScaffold{
				{Name: "id", Type: "_types.customs.id", Description: "TODO: 主键"},
				{Name: "input", Type: "cap.services." + name + ".schemas.GetInput", Description: "TODO: 入参说明"},
			},
			Returns: []flowOutputScaffold{
				{Name: "value", Type: "cap.services." + name + ".schemas.GetOutput", Value: "feature.flows." + name + ".operations.example.steps.example.output.value", Nullable: false, Description: "TODO: 出参说明"},
				{Name: "err", Type: "error", Value: "*", Nullable: false, Description: "失败时返回错误"},
			},
			Steps: []flowStepScaffold{{
				ID:      "example",
				Summary: "TODO: 执行步骤",
				Kind:    "backend",
				Input: []flowStepInputScaffold{
					{ID: "id", Value: "params.id", Description: "TODO: 主键来源"},
					{ID: "input", Value: "params.input", Description: "TODO: 输入来源"},
				},
				Output:   []flowStepOutputScaffold{{ID: "value", Type: "cap.services." + name + ".schemas.GetOutput", Nullable: false, Description: "TODO: 产出说明"}},
				Errors:   []string{},
				Rules:    []flowOperationRuleScaffold{{Rule: contractid.FlowRuleID(name, "example"), ImplementedBy: []string{"self"}}},
				Protocol: contractid.HTTPOperationID(contractid.PrefixID("cap.protocols.http.", name), "admin", "v1", name, "get"),
				Goto:     "$end",
			}},
			ImplementedBy: []string{},
		}},
		Rules: []flowRuleScaffold{{
			ID:      "example",
			Summary: "TODO: 规则说明",
			UsedBy:  []string{contractid.FlowOperationID(name, "example") + ".steps.example"},
		}},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

// RenderLifecycle 生成 cap.lifecycles 的最小生命周期骨架。
func RenderLifecycle(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "cap.lifecycles" {
		return nil, fmt.Errorf("RenderLifecycle: want cap.lifecycles schema")
	}
	if !validName(name) || !validName(module) {
		return nil, fmt.Errorf("RenderLifecycle: invalid name/module")
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "owner_module": true, "schema_version": true,
		"stability": true, "do_not": true, "enum": true, "states": true, "subjects": true,
		"create": true, "destroy": true, "transitions": true, "gates": true,
	}, "cap.lifecycles"); err != nil {
		return nil, err
	}
	if f, ok := FindField(s.Fields, "subjects"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{"entity": true, "field": true}, "cap.lifecycles.subjects"); err != nil {
			return nil, err
		}
	}
	if f, ok := FindField(s.Fields, "states"); ok {
		if err := requireSupported(f.Fields, map[string]bool{"values": true, "initial": true, "final": true}, "cap.lifecycles.states"); err != nil {
			return nil, err
		}
	}
	if f, ok := FindField(s.Fields, "gates"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "description": true, "values": true, "implemented_by": true}, "cap.lifecycles.gates"); err != nil {
			return nil, err
		}
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderLifecycle: cannot derive id from targets.id")
	}
	doc := lifecycleFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 实例级负向约束"},
		OwnerModule:   OwnerModuleRef(module),
		Enum:          contractid.PathID("data.enums", module) + ".enums.example",
		Subjects:      []lifecycleSubjectScaffold{{Entity: contractid.PathID("data.entities", name), Field: "status"}},
		States: lifecycleStatesScaffold{
			Values:  []string{"active"},
			Initial: "active",
			Final:   []string{"active"},
		},
		Create: lifecycleActionScaffold{
			Requires:      []lifecycleRequireScaffold{},
			ImplementedBy: []string{contractid.ServiceStepID(contractid.PrefixID("cap.services.", name), "create", "create")},
		},
		Gates: []lifecycleGateScaffold{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

type routesScaffold struct {
	ID            string         `yaml:"id"`
	Summary       string         `yaml:"summary"`
	SchemaVersion int            `yaml:"schema_version"`
	Stability     string         `yaml:"stability"`
	DoNot         []string       `yaml:"do_not"`
	HTTP          map[string]any `yaml:"http"`
}

// RenderRoutes 生成 cap.routes 的最小骨架；路由随后与各 protocol operation 对齐。
func RenderRoutes(s *Schema, summary string) ([]byte, error) {
	if s == nil || s.Contract != "cap.routes" {
		return nil, fmt.Errorf("RenderRoutes: want cap.routes schema")
	}
	if strings.TrimSpace(summary) == "" {
		summary = "协议路由注册表"
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "schema_version": true,
		"stability": true, "do_not": true, "http": true,
	}, "cap.routes"); err != nil {
		return nil, err
	}
	doc := routesScaffold{
		ID:            "cap.routes",
		Summary:       summary,
		SchemaVersion: 1,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 路由级负向约束"},
		HTTP: map[string]any{
			"admin": map[string]any{
				"v1": map[string]any{
					"example": map[string]any{
						"get": map[string]any{"auth": "None"},
					},
				},
			},
		},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte("# 协议路由注册表：按 protocol 汇聚路径、版本与访问策略。\n\n"), b...), nil
}

type initsBackendMethodScaffold struct {
	ID      string `yaml:"id"`
	Summary string `yaml:"summary"`
	Rule    string `yaml:"rule"`
}

type initsFrontendMethodScaffold struct {
	ID      string `yaml:"id"`
	Summary string `yaml:"summary"`
	Rule    string `yaml:"rule"`
}

type initsScaffold struct {
	ID            string                                   `yaml:"id"`
	Summary       string                                   `yaml:"summary"`
	SchemaVersion int                                      `yaml:"schema_version"`
	Stability     string                                   `yaml:"stability"`
	DoNot         []string                                 `yaml:"do_not"`
	Backend       []initsBackendMethodScaffold             `yaml:"backend"`
	Frontend      map[string][]initsFrontendMethodScaffold `yaml:"frontend"`
}

// RenderInits 生成 platform.inits 的最小启动编排骨架。
func RenderInits(s *Schema, summary string) ([]byte, error) {
	if s == nil || s.Contract != "platform.inits" {
		return nil, fmt.Errorf("RenderInits: want platform.inits schema")
	}
	if strings.TrimSpace(summary) == "" {
		summary = "系统启动编排"
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "schema_version": true,
		"stability": true, "do_not": true, "backend": true, "frontend": true,
	}, "platform.inits"); err != nil {
		return nil, err
	}
	doc := initsScaffold{
		ID:            "platform.inits",
		Summary:       summary,
		SchemaVersion: 1,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 启动编排负向约束"},
		Backend:       []initsBackendMethodScaffold{},
		Frontend:      map[string][]initsFrontendMethodScaffold{"admin": {}},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte("# 系统启动编排：后端初始化方法与前端按 client 的初始化方法。\n\n"), b...), nil
}

type configParamScaffold struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Env         string   `yaml:"env,omitempty"`
	Kind        string   `yaml:"kind"`
	Default     any      `yaml:"default,omitempty"`
	Values      []any    `yaml:"values,omitempty"`
	Min         *int     `yaml:"min,omitempty"`
	Max         *int     `yaml:"max,omitempty"`
	Pattern     string   `yaml:"pattern,omitempty"`
	Persist     string   `yaml:"persist"`
	AppliesTo   []string `yaml:"applies_to"`
}

type configsScaffold struct {
	ID            string                           `yaml:"id"`
	Summary       string                           `yaml:"summary"`
	SchemaVersion int                              `yaml:"schema_version"`
	Stability     string                           `yaml:"stability"`
	DoNot         []string                         `yaml:"do_not"`
	Backend       map[string][]configParamScaffold `yaml:"backend"`
	Frontend      map[string][]configParamScaffold `yaml:"frontend"`
}

// RenderConfigs 生成 platform.configs 的最小双域骨架。
func RenderConfigs(s *Schema, summary string) ([]byte, error) {
	if s == nil || s.Contract != "platform.configs" {
		return nil, fmt.Errorf("RenderConfigs: want platform.configs schema")
	}
	if strings.TrimSpace(summary) == "" {
		summary = "平台配置参数注册表（backend / frontend）"
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "schema_version": true,
		"stability": true, "do_not": true, "backend": true, "frontend": true,
	}, "platform.configs"); err != nil {
		return nil, err
	}
	doc := configsScaffold{
		ID:            "platform.configs",
		Summary:       summary,
		SchemaVersion: 1,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 配置参数负向约束"},
		Backend: map[string][]configParamScaffold{
			"runtime": {{
				Name: "app_env", Description: "运行环境", Env: "APP_ENV", Kind: "string", Default: "dev", Values: []any{"dev"},
				Persist: "public", AppliesTo: []string{"platform.env"},
			}},
		},
		Frontend: map[string][]configParamScaffold{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte("# 平台配置参数注册表：只登记参数定义、默认值与敏感性；敏感值不入库。\n\n"), b...), nil
}

// RenderHTTP 生成 cap.protocols.http 的最小单 operation 骨架。
func RenderHTTP(s *Schema, name, module, summary, service, path, httpMethod string) ([]byte, error) {
	if s == nil || s.Contract != "cap.protocols.http" {
		return nil, fmt.Errorf("RenderHTTP: want cap.protocols.http schema")
	}
	if !validName(name) || !validName(module) {
		return nil, fmt.Errorf("RenderHTTP: invalid name/module")
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderHTTP: summary must not be empty")
	}
	if err := requireSupported(s.Fields, map[string]bool{"id": true, "summary": true, "owner_client": true, "owner_module": true, "schema_version": true, "stability": true, "do_not": true, "mount": true, "paths": true}, "cap.protocols.http"); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(service, "cap.services.") {
		return nil, fmt.Errorf("RenderHTTP: service must be cap.services.*")
	}
	if path == "" || strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("RenderHTTP: business path must not start with /")
	}
	if httpMethod == "" {
		httpMethod = "get"
	}
	httpMethod = strings.ToLower(httpMethod)
	switch httpMethod {
	case "get", "post", "put", "delete":
	default:
		return nil, fmt.Errorf("RenderHTTP: unsupported HTTP method %q", httpMethod)
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderHTTP: cannot derive id from targets.id")
	}
	response := map[string][]httpResponseScaffold{
		"204": {{
			Code:    0,
			Msg:     "platform.i18n.base.strings.no_content",
			Headers: []any{},
		}},
	}
	if strings.HasSuffix(service, ".services.get") {
		response = map[string][]httpResponseScaffold{
			"200": {{
				Code: 0,
				Msg:  "platform.i18n.base.strings.ok",
				Headers: []any{
					httpHeaderScaffold{Name: "Content-Type", Value: "application/json", Description: "响应体媒体类型"},
				},
				Data: httpResponseBodyScaffold{
					Kind: "json",
					Type: strings.TrimSuffix(service, ".services.get") + ".schemas.GetOutput",
					From: service + ".returns.value",
				},
			}},
		}
	}
	requestHeaders := []any{}
	if strings.HasSuffix(service, ".services.get") {
		requestHeaders = append(requestHeaders, httpHeaderScaffold{Name: "Accept", Value: "application/json", Description: "期望响应媒体类型"})
	}
	request := map[string]any{"headers": requestHeaders}
	if strings.HasSuffix(service, ".services.get") {
		request["query"] = []httpQueryScaffold{
			{Name: "id", Type: "_types.customs.id", Description: "主键", To: "params.input.id"},
		}
	}
	op := httpOperationScaffold{
		Service:  service,
		Summary:  summary,
		Request:  request,
		Response: response,
		UsedBy:   []string{},
	}
	resource := strings.SplitN(path, "/", 2)[0]
	doc := httpFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		OwnerClient:   OwnerClientRef("admin"),
		Stability:     scaffoldStability,
		DoNot:         []string{},
		OwnerModule:   OwnerModuleRef(module),
		Mount:         httpMountScaffold{Services: []string{service}, Resources: []string{resource}},
		Paths: map[string]any{
			"admin": map[string]any{
				"v1": map[string]any{
					path: map[string]any{httpMethod: op},
				},
			},
		},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}
