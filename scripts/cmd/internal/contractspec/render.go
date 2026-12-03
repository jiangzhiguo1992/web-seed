// render.go 从 _meta 字段规范渲染 contract-new 的最小骨架。
package contractspec

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pagedef"

	"gopkg.in/yaml.v3"
)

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
	Expr        string   `yaml:"expr"`
	OnViolation string   `yaml:"on_violation"`
	UsedBy      []string `yaml:"used_by"`
}

type enumItemScaffold struct {
	ID          string              `yaml:"id"`
	Description string              `yaml:"description"`
	GoType      string              `yaml:"go_type"`
	TSType      string              `yaml:"ts_type"`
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
	Queries       []queryItemScaffold `yaml:"queries"`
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
	Table string `yaml:"table"`
	Write bool   `yaml:"write,omitempty"`
}

type queryReturnScaffold struct {
	Name string `yaml:"id"`
	Kind string `yaml:"kind"`
	Type string `yaml:"type,omitempty"`
}

type queryParamScaffold struct {
	Name   string `yaml:"id"`
	Type   string `yaml:"type"`
	Column string `yaml:"column,omitempty"`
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
		"id": true, "expr": true, "on_violation": true, "used_by": true,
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
		OwnerModule:   module,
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
		"id": true, "description": true,
		"go_type": true, "ts_type": true, "used_by": true, "values": true,
	}, s.Contract+".enums"); err != nil {
		return nil, err
	}
	valuesField, _ := FindField(enumsField.ItemFields, "values")
	if err := requireSupported(valuesField.ItemFields, map[string]bool{"value": true, "code": true, "description": true}, s.Contract+".enums.values"); err != nil {
		return nil, err
	}
	pc := pascal(name)
	doc := enumItemScaffold{
		ID:          name,
		Description: "TODO: 枚举用途",
		GoType:      pc,
		TSType:      pc,
		Values:      []enumValueScaffold{{Value: name, Code: -1, Description: "TODO: 枚举值说明"}},
		UsedBy:      []string{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# 追加到 %s 的 enums 列表；文件不存在时先创建 id: data.enums.%s、owner_module: %s；示例 value/code 与 used_by 需替换。\n\n", target, module, module)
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
	if !validName(ownerModule) {
		return nil, fmt.Errorf("RenderEntity: invalid owner_module (snake_case required)")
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
		OwnerModule:   ownerModule,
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
func RenderQuery(s *Schema, name, module, tableID, summary string) ([]byte, error) {
	if s == nil || s.Contract != "data.queries" {
		return nil, fmt.Errorf("RenderQuery: want data.queries schema")
	}
	if !validName(name) || !validName(module) || strings.TrimSpace(tableID) == "" {
		return nil, fmt.Errorf("RenderQuery: invalid name/module/tableID")
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderQuery: summary must not be empty")
	}
	top := map[string]bool{
		"schema_version": true, "id": true, "summary": true, "stability": true,
		"owner_module": true, "do_not": true, "queries": true,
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
		"table": true, "write": true,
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
	doc := queryFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		OwnerModule:   module,
		DoNot:         []string{},
		Queries: []queryItemScaffold{{
			ID:          "exists_" + name,
			Description: "TODO: 查询语义",
			Tables:      []queryTableScaffold{{Table: tableID}},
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

// ServiceInterfaceName 按 owner_module + file 派生 Go interface 名：
// owner 与 file 相同（account/account）时折叠为 AccountService，否则为 AccountAuthService。
func ServiceInterfaceName(ownerModule, file string) string {
	owner := pascal(ownerModule)
	stem := pascal(file)
	if strings.EqualFold(owner, stem) {
		return owner + "Service"
	}
	return owner + stem + "Service"
}

func pascal(s string) string {
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if p == "" {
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
	Schemas       map[string]serviceSchemaScaffold `yaml:"schemas,omitempty"`
	Services      []serviceItemScaffold            `yaml:"services"`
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
	ID         string              `yaml:"id"`
	Summary    string              `yaml:"summary"`
	Visibility string              `yaml:"visibility"`
	TxMode     string              `yaml:"tx_mode"`
	Params     []methodArgScaffold `yaml:"params"`
	Returns    []methodArgScaffold `yaml:"returns"`
	Steps      []stepScaffold      `yaml:"steps"`
	UsedBy     []string            `yaml:"used_by"`
}

type stepScaffold struct {
	ID      string              `yaml:"id"`
	Kind    string              `yaml:"kind"`
	Summary string              `yaml:"summary"`
	Input   []inputScaffold     `yaml:"input,omitempty"`
	Output  []outputScaffold    `yaml:"output,omitempty"`
	Errors  []stepErrorScaffold `yaml:"errors,omitempty"`
	Rules   []ruleRefScaffold   `yaml:"rules"`
	Goto    string              `yaml:"goto"`
}

type stepErrorScaffold struct {
	Error  string `yaml:"error"`
	Source string `yaml:"source,omitempty"`
}

type ruleRefScaffold struct {
	Rule   string `yaml:"rule"`
	Source string `yaml:"source,omitempty"`
}

type inputScaffold struct {
	Name        string `yaml:"id"`
	Value       string `yaml:"value"`
	Description string `yaml:"description"`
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

type ruleFileScaffold struct {
	ID            string                  `yaml:"id"`
	Summary       string                  `yaml:"summary"`
	OwnerModule   string                  `yaml:"owner_module"`
	SchemaVersion int                     `yaml:"schema_version"`
	Stability     string                  `yaml:"stability"`
	DoNot         []string                `yaml:"do_not"`
	Pipelines     []pipelineScaffold      `yaml:"pipelines"`
	Operations    []flowOperationScaffold `yaml:"operations"`
	Rules         []ruleScaffold          `yaml:"rules"`
}

type pipelineScaffold struct {
	ID      string   `yaml:"id"`
	Summary string   `yaml:"summary"`
	Path    []string `yaml:"path"`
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
	Rule              string   `yaml:"rule"`
	ImplementedBy     []string `yaml:"implemented_by,omitempty"`
	ImplementedMethod string   `yaml:"implemented_method,omitempty"`
}

type flowInputScaffold struct {
	Name        string `yaml:"id"`
	Type        string `yaml:"type"`
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
}

type flowOutputScaffold struct {
	Name        string `yaml:"id"`
	Type        string `yaml:"type"`
	Value       string `yaml:"value,omitempty"`
	Description string `yaml:"description"`
}

type flowStepScaffold struct {
	ID        string                      `yaml:"id"`
	Summary   string                      `yaml:"summary"`
	Kind      string                      `yaml:"kind"`
	Input     []flowStepInputScaffold     `yaml:"input"`
	Output    []flowStepOutputScaffold    `yaml:"output"`
	Errors    []string                    `yaml:"errors"`
	Rules     []flowOperationRuleScaffold `yaml:"rules"`
	Protocols []string                    `yaml:"protocols,omitempty"`
}

type flowStepInputScaffold struct {
	ID          string `yaml:"id"`
	Value       string `yaml:"value"`
	Description string `yaml:"description"`
}

type flowStepOutputScaffold struct {
	ID          string `yaml:"id"`
	Type        string `yaml:"type"`
	Description string `yaml:"description"`
}

type ruleScaffold struct {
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
	Subjects      []lifecycleSubjectScaffold `yaml:"subjects"`
	States        lifecycleStatesScaffold    `yaml:"states"`
	Create        lifecycleActionScaffold    `yaml:"create"`
	Gates         []lifecycleGateScaffold    `yaml:"gates,omitempty"`
}

type lifecycleGateScaffold struct {
	ID            string   `yaml:"id"`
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

type eventsFileScaffold struct {
	ID            string               `yaml:"id"`
	Summary       string               `yaml:"summary"`
	OwnerModule   string               `yaml:"owner_module"`
	SchemaVersion int                  `yaml:"schema_version"`
	Stability     string               `yaml:"stability"`
	DoNot         []string             `yaml:"do_not"`
	Topics        []eventTopicScaffold `yaml:"topics,omitempty"`
}

type eventTopicScaffold struct {
	ID         string                   `yaml:"id"`
	Summary    string                   `yaml:"summary"`
	Version    int                      `yaml:"version"`
	Idempotent bool                     `yaml:"idempotent"`
	Publish    eventPublishScaffold     `yaml:"publish"`
	Subscribe  []eventSubscribeScaffold `yaml:"subscribe"`
}

type eventSubscribeScaffold struct {
	ID      string `yaml:"id"`
	Summary string `yaml:"summary"`
	Service string `yaml:"service"`
}

type eventPublishScaffold struct {
	Payload   eventPayloadScaffold `yaml:"payload"`
	Errors    []string             `yaml:"errors"`
	EmittedBy []string             `yaml:"emitted_by"`
}

type eventPayloadScaffold struct {
	Kind       string                    `yaml:"kind"`
	Properties []servicePropertyScaffold `yaml:"properties"`
}

type httpMountScaffold struct {
	APIVersion string   `yaml:"api_version"`
	Path       string   `yaml:"path"`
	Audience   []string `yaml:"audience"`
}

type httpResponseScaffold struct {
	Headers []any  `yaml:"headers"`
	Msg     string `yaml:"msg"`
	Body    any    `yaml:"body,omitempty"`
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
	Summary  string                          `yaml:"summary"`
	Service  string                          `yaml:"service"`
	Request  map[string]any                  `yaml:"request"`
	Response map[string]httpResponseScaffold `yaml:"response"`
	UsedBy   []string                        `yaml:"used_by"`
}

type httpFileScaffold struct {
	ID            string            `yaml:"id"`
	Summary       string            `yaml:"summary"`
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
		"stability": true, "do_not": true,
		"schemas": true, "services": true,
	}, "cap.services"); err != nil {
		return nil, err
	}
	if f, ok := FindField(s.Fields, "services"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{
			"id": true, "summary": true, "visibility": true, "params": true,
			"returns": true, "tx_mode": true, "steps": true, "used_by": true,
		}, "cap.services.services"); err != nil {
			return nil, err
		}
		if steps, ok := FindField(f.ItemFields, "steps"); ok {
			if err := requireSupported(steps.ItemFields, map[string]bool{
				"id": true, "kind": true, "summary": true,
				"input": true, "output": true, "errors": true,
				"events": true, "rules": true, "lifecycles": true,
				"goto": true, "when": true, "query": true, "service": true,
			}, "cap.services.steps"); err != nil {
				return nil, err
			}
			if output, ok := FindField(steps.ItemFields, "output"); ok {
				if err := requireSupported(output.ItemFields, map[string]bool{"id": true, "type": true, "description": true, "nullable": true}, "cap.services.steps.output"); err != nil {
					return nil, err
				}
			}
			if input, ok := FindField(steps.ItemFields, "input"); ok {
				if err := requireSupported(input.ItemFields, map[string]bool{"id": true, "value": true, "description": true}, "cap.services.steps.input"); err != nil {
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
		OwnerModule:   module,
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
			ID:         "get",
			Summary:    "TODO: 服务说明",
			Visibility: "public",
			Params:     []methodArgScaffold{{Name: "ctx", Type: "context.Context"}, {Name: "input", Type: fileID + ".schemas.GetInput"}},
			Returns:    []methodArgScaffold{{Name: "value", Type: fileID + ".schemas.GetOutput", Value: fileID + ".services.get.steps.load.output.value"}, {Name: "err", Type: "error", Value: "*"}},
			TxMode:     "read_only",
			UsedBy:     []string{contractid.HTTPOperationID(contractid.PrefixID("cap.protocols.http.", name), "/"+name, "get")},
			Steps: []stepScaffold{
				{
					ID:      "load",
					Kind:    "logic",
					Summary: "TODO: 实现步骤",
					Input:   []inputScaffold{{Name: "input", Value: "params.input", Description: "TODO: 入参用途"}},
					Output:  []outputScaffold{{Name: "value", Type: fileID + ".schemas.GetOutput", Description: "TODO: 产出说明"}},
					Errors:  []stepErrorScaffold{{Error: "platform.errors.common.errors.COMMON_INTERNAL"}},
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

// RenderRule 生成 feature.flows 的最小 policy 骨架。
func RenderRule(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "feature.flows" {
		return nil, fmt.Errorf("RenderRule: want feature.flows schema")
	}
	if !validName(name) || !validName(module) {
		return nil, fmt.Errorf("RenderRule: invalid name/module")
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "owner_module": true, "schema_version": true,
		"stability": true, "do_not": true, "pipelines": true, "operations": true, "rules": true,
	}, "feature.flows"); err != nil {
		return nil, err
	}
	if f, ok := FindField(s.Fields, "pipelines"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "summary": true, "path": true}, "feature.flows.pipelines"); err != nil {
			return nil, err
		}
	}
	if f, ok := FindField(s.Fields, "operations"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "summary": true, "params": true, "returns": true, "steps": true, "implemented_by": true}, "feature.flows.operations"); err != nil {
			return nil, err
		}
		if params, ok := FindField(f.ItemFields, "params"); ok {
			if err := requireSupported(params.ItemFields, map[string]bool{"id": true, "type": true, "required": true, "description": true}, "feature.flows.operations.params"); err != nil {
				return nil, err
			}
		}
		if returns, ok := FindField(f.ItemFields, "returns"); ok {
			if err := requireSupported(returns.ItemFields, map[string]bool{"id": true, "type": true, "value": true, "description": true}, "feature.flows.operations.returns"); err != nil {
				return nil, err
			}
		}
		if steps, ok := FindField(f.ItemFields, "steps"); ok {
			if err := requireSupported(steps.ItemFields, map[string]bool{"id": true, "summary": true, "kind": true, "input": true, "output": true, "errors": true, "rules": true, "protocols": true}, "feature.flows.operations.steps"); err != nil {
				return nil, err
			}
			if input, ok := FindField(steps.ItemFields, "input"); ok {
				if err := requireSupported(input.ItemFields, map[string]bool{"id": true, "value": true, "description": true}, "feature.flows.operations.steps.input"); err != nil {
					return nil, err
				}
			}
			if output, ok := FindField(steps.ItemFields, "output"); ok {
				if err := requireSupported(output.ItemFields, map[string]bool{"id": true, "type": true, "description": true}, "feature.flows.operations.steps.output"); err != nil {
					return nil, err
				}
			}
			if rules, ok := FindField(steps.ItemFields, "rules"); ok {
				if err := requireSupported(rules.ItemFields, map[string]bool{"rule": true, "implemented_by": true, "implemented_method": true}, "feature.flows.operations.steps.rules"); err != nil {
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
	doc := ruleFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 流程级负向约束"},
		OwnerModule:   module,
		Pipelines:     []pipelineScaffold{{ID: "example", Summary: "TODO: 流水线", Path: []string{"example"}}},
		Operations: []flowOperationScaffold{{
			ID:      "example",
			Summary: "TODO: 业务操作",
			Params:  []flowInputScaffold{{Name: "input", Type: "cap.services." + name + ".schemas.GetInput", Required: true, Description: "TODO: 入参说明"}},
			Returns: []flowOutputScaffold{{Name: "value", Type: "cap.services." + name + ".schemas.GetOutput", Value: "step.example.output.value", Description: "TODO: 出参说明"}},
			Steps: []flowStepScaffold{{
				ID:      "example",
				Summary: "TODO: 执行步骤",
				Kind:    "backend",
				Input:   []flowStepInputScaffold{{ID: "input", Value: "params.input", Description: "TODO: 输入来源"}},
				Output:  []flowStepOutputScaffold{{ID: "value", Type: "cap.services." + name + ".schemas.GetOutput", Description: "TODO: 产出说明"}},
				Errors:  []string{},
				Rules:   []flowOperationRuleScaffold{{Rule: contractid.FlowRuleID(name, "example"), ImplementedBy: []string{}}},
				Protocols: []string{
					contractid.HTTPOperationID(contractid.PrefixID("cap.protocols.http.", name), "/"+name, "get"),
				},
			}},
			ImplementedBy: []string{},
		}},
		Rules: []ruleScaffold{{
			ID:      "example",
			Summary: "TODO: 规则说明",
			UsedBy:  []string{contractid.FlowOperationID(name, "example")},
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
		"stability": true, "do_not": true, "subjects": true, "states": true,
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
		if err := requireSupported(f.ItemFields, map[string]bool{"id": true, "values": true, "implemented_by": true}, "cap.lifecycles.gates"); err != nil {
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
		OwnerModule:   module,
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
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

// RenderEvents 生成 cap.events 的最小骨架：一个 topic + 一个订阅它的 job。
func RenderEvents(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "cap.events" {
		return nil, fmt.Errorf("RenderEvents: want cap.events schema")
	}
	if !validName(name) || !validName(module) {
		return nil, fmt.Errorf("RenderEvents: invalid name/module")
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "owner_module": true, "schema_version": true,
		"stability": true, "do_not": true, "topics": true, "crons": true, "dispatches": true,
	}, "cap.events"); err != nil {
		return nil, err
	}
	if f, ok := FindField(s.Fields, "topics"); ok {
		if err := requireSupported(f.ItemFields, map[string]bool{
			"id": true, "name": true, "version": true, "summary": true,
			"idempotent": true, "publish": true, "subscribe": true,
		}, "cap.events.topics"); err != nil {
			return nil, err
		}
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderEvents: cannot derive id from targets.id")
	}
	doc := eventsFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{"TODO: 实例级负向约束"},
		OwnerModule:   module,
		Topics: []eventTopicScaffold{{
			ID:         "created",
			Version:    1,
			Summary:    "TODO: 主题说明",
			Idempotent: false,
			Publish: eventPublishScaffold{
				Payload: eventPayloadScaffold{
					Kind: "_types.schemas.object",
					Properties: []servicePropertyScaffold{{
						Name:        "id",
						Schema:      serviceSchemaScaffold{Type: "_types.customs.id"},
						Required:    true,
						Description: "TODO: id 说明",
					}},
				},
				Errors:    []string{"platform.errors.common.errors.COMMON_INTERNAL"},
				EmittedBy: []string{},
			},
			Subscribe: []eventSubscribeScaffold{{
				ID:      "consume_created",
				Summary: "TODO: 消费者说明",
				Service: "cap.services." + module + ".services.consume",
			}},
		}},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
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
	if err := requireSupported(s.Fields, map[string]bool{"id": true, "summary": true, "owner_module": true, "schema_version": true, "stability": true, "do_not": true, "mount": true, "paths": true}, "cap.protocols.http"); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(service, "cap.services.") {
		return nil, fmt.Errorf("RenderHTTP: service must be cap.services.*")
	}
	if !strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("RenderHTTP: path must start with /")
	}
	if httpMethod == "" {
		httpMethod = "get"
	}
	httpMethod = strings.ToLower(httpMethod)
	_ = httpMethod
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderHTTP: cannot derive id from targets.id")
	}
	response := map[string]httpResponseScaffold{
		"204": {
			Msg:     "OK",
			Headers: []any{},
		},
	}
	if strings.HasSuffix(service, ".services.get") {
		response = map[string]httpResponseScaffold{
			"200": {
				Msg: "OK",
				Headers: []any{
					httpHeaderScaffold{Name: "Content-Type", Value: "application/json", Description: "响应体媒体类型"},
				},
				Body: map[string]any{
					"kind": "json",
					"type": strings.TrimSuffix(service, ".services.get") + ".schemas.GetOutput",
				},
			},
		}
	}
	request := map[string]any{"headers": []any{}}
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
	doc := httpFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{},
		OwnerModule:   module,
		Mount:         httpMountScaffold{APIVersion: "v1", Path: "/", Audience: []string{"admin"}},
		Paths:         map[string]any{path: map[string]any{httpMethod: op}},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

type pageFileScaffold struct {
	ID            string                             `yaml:"id"`
	Summary       string                             `yaml:"summary"`
	SchemaVersion int                                `yaml:"schema_version"`
	Stability     string                             `yaml:"stability"`
	DoNot         []string                           `yaml:"do_not"`
	Page          string                             `yaml:"page"`
	Presentation  string                             `yaml:"presentation"`
	Route         any                                `yaml:"route"`
	Layout        string                             `yaml:"layout"`
	Style         map[string]string                  `yaml:"style,omitempty"`
	Sources       map[string]any                     `yaml:"sources,omitempty"`
	UI            pageUIScaffold                     `yaml:"ui"`
	Actions       map[string]any                     `yaml:"actions,omitempty"`
	Regions       map[string][]pagePlacementScaffold `yaml:"regions"`
	Analytics     map[string]any                     `yaml:"analytics,omitempty"`
}

type pageUIScaffold struct {
	Widgets    []pageWidgetScaffold    `yaml:"widgets"`
	Fields     []pageFieldScaffold     `yaml:"fields,omitempty"`
	Filters    []any                   `yaml:"filters,omitempty"`
	Pagination *pagePaginationScaffold `yaml:"pagination,omitempty"`
	ViewStates pageViewStatesScaffold  `yaml:"view_states"`
	Copy       pageCopyScaffold        `yaml:"copy,omitempty"`
	EmptyCopy  pageCopyScaffold        `yaml:"empty_copy,omitempty"`
}

type pageFieldScaffold struct {
	Name   string `yaml:"id"`
	Widget string `yaml:"widget,omitempty"`
	Label  string `yaml:"label,omitempty"`
	Render string `yaml:"render,omitempty"`
	Secret bool   `yaml:"secret,omitempty"`
}

type pagePaginationScaffold struct {
	Style        string `yaml:"style"`
	Param        string `yaml:"param"`
	LimitDefault int    `yaml:"limit_default,omitempty"`
	LimitMax     int    `yaml:"limit_max,omitempty"`
}

type pageWidgetScaffold struct {
	ID       string                `yaml:"id"`
	Widget   string                `yaml:"widget"`
	Variant  string                `yaml:"variant,omitempty"`
	Variants map[string]string     `yaml:"variants,omitempty"`
	Props    map[string]any        `yaml:"props,omitempty"`
	Style    map[string]string     `yaml:"style,omitempty"`
	Triggers []pageTriggerScaffold `yaml:"triggers,omitempty"`
	States   []string              `yaml:"states,omitempty"`
}

type pageTriggerScaffold struct {
	On     string `yaml:"on"`
	Action string `yaml:"action"`
}

type pagePlacementScaffold struct {
	Widget string `yaml:"widget"`
}

type pageCopyScaffold struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
}

type pageViewStatesScaffold struct {
	Loading   pageStateScaffold `yaml:"loading"`
	Empty     pageStateScaffold `yaml:"empty"`
	Error     pageStateScaffold `yaml:"error"`
	Forbidden pageStateScaffold `yaml:"forbidden"`
}

type pageStateScaffold struct {
	Enabled bool   `yaml:"enabled"`
	Note    string `yaml:"note,omitempty"`
}

// validatePageScaffoldInput 校验 feature.pages 模板与脚手架输入。
func validatePageScaffoldInput(s *Schema, name, summary string) error {
	if s == nil || s.Contract != "feature.pages" {
		return fmt.Errorf("RenderPage: want feature.pages schema")
	}
	if !validName(name) {
		return fmt.Errorf("RenderPage: invalid name")
	}
	if strings.TrimSpace(summary) == "" {
		return fmt.Errorf("RenderPage: summary must not be empty")
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "schema_version": true, "stability": true,
		"do_not": true, "page": true, "presentation": true, "route": true,
		"layout": true, "style": true, "sources": true, "ui": true,
		"actions": true, "regions": true, "analytics": true,
	}, "feature.pages"); err != nil {
		return err
	}
	if f, ok := FindField(s.Fields, "ui"); ok {
		if err := requireSupported(f.Fields, map[string]bool{
			"widgets": true, "fields": true, "filters": true, "pagination": true,
			"view_states": true, "copy": true, "empty_copy": true,
		}, "feature.pages.ui"); err != nil {
			return err
		}
		if widgets, ok := FindField(f.Fields, "widgets"); ok {
			if err := requireSupported(widgets.ItemFields, map[string]bool{
				"id": true, "widget": true, "variant": true, "variants": true,
				"props": true, "style": true, "triggers": true, "states": true,
			}, "feature.pages.ui.widgets"); err != nil {
				return err
			}
		}
		if states, ok := FindField(f.Fields, "view_states"); ok {
			if err := requireSupported(states.ItemFields, map[string]bool{
				"when": true, "show": true, "action": true, "retry": true, "note": true,
			}, "feature.pages.ui.view_states"); err != nil {
				return err
			}
		}
	}
	return nil
}

// legacyPageDoc 是 RenderPage 的兼容版式：empty + body。
func legacyPageDoc() *pagedef.Doc {
	return &pagedef.Doc{
		Presentations: map[string]pagedef.Presentation{
			"route": {Container: "page", Route: "required"},
		},
		Layouts: map[string]pagedef.Layout{
			"empty": {
				Slots:           []pagedef.SlotRule{{Name: "body", Required: true, Max: 5, Accepts: []string{"text", "empty_state"}}},
				RequiredWidgets: []string{"empty_state"},
				MaxWidgets:      5,
			},
		},
	}
}

// RenderPage 生成 feature.pages 的最小合法骨架：固定 empty 版式。
func RenderPage(s *Schema, name, summary string) ([]byte, error) {
	return RenderPageWithLayout(s, legacyPageDoc(), "empty", name, summary)
}

// RenderPageWithLayout 从 _pages.yaml 选择版式与槽位，生成结构完整骨架；
// 非 empty 版式会写入 TODO capability/operation 与字段占位，需人工替换后再 contract-check。
func RenderPageWithLayout(s *Schema, def *pagedef.Doc, layoutName, name, summary string) ([]byte, error) {
	if err := validatePageScaffoldInput(s, name, summary); err != nil {
		return nil, err
	}
	if def == nil {
		return nil, fmt.Errorf("RenderPageWithLayout: page registry is required")
	}
	layout, ok := def.Layouts[layoutName]
	if !ok {
		return nil, fmt.Errorf("RenderPageWithLayout: layout %s is not registered in _pages.yaml", layoutName)
	}
	slot, ok := scaffoldSlot(layout)
	if !ok {
		return nil, fmt.Errorf("RenderPageWithLayout: layout %s has no slot accepting text", layoutName)
	}
	for _, widget := range layout.ForbiddenWidgets {
		if widget == "text" || widget == "empty_state" {
			return nil, fmt.Errorf("RenderPageWithLayout: layout %s forbids scaffold widget %s", layoutName, widget)
		}
	}
	content, err := pageScaffold(layoutName, layout, slot)
	if err != nil {
		return nil, err
	}
	if layout.MaxWidgets > 0 && len(content.Widgets) > layout.MaxWidgets {
		return nil, fmt.Errorf("RenderPageWithLayout: layout %s allows %d top-level widgets, scaffold has %d", layoutName, layout.MaxWidgets, len(content.Widgets))
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderPage: cannot derive id from targets.id")
	}
	doc := pageFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 3),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{fmt.Sprintf("TODO: %s 实例级负向约束", name)},
		Page:          name,
		Presentation:  "route",
		Route:         nil,
		Layout:        layoutName,
		Sources:       content.Sources,
		UI: pageUIScaffold{
			Widgets:    content.Widgets,
			Fields:     content.Fields,
			Pagination: content.Pagination,
			ViewStates: content.ViewStates,
			Copy:       pageCopyScaffold{Title: "TODO: 页面标题", Description: "TODO: 页面说明"},
		},
		Actions: content.Actions,
		Regions: content.Regions,
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# %s\n\n", summary)
	if layoutName != "empty" {
		header += "# TODO: replace TODO capability/operation, fields, triggers and route before make contract-check.\n\n"
	}
	return append([]byte(header), b...), nil
}

// scaffoldSlot 选择 required 槽位；没有 required 时取第一个接受 text 的槽位。
func scaffoldSlot(layout pagedef.Layout) (pagedef.SlotRule, bool) {
	var fallback *pagedef.SlotRule
	for i := range layout.Slots {
		slot := layout.Slots[i]
		if !slices.Contains(slot.Accepts, "text") {
			continue
		}
		if slot.Required {
			return slot, true
		}
		if fallback == nil {
			fallback = &layout.Slots[i]
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return pagedef.SlotRule{}, false
}

type pageScaffoldContent struct {
	Widgets    []pageWidgetScaffold
	Fields     []pageFieldScaffold
	Sources    map[string]any
	Actions    map[string]any
	Regions    map[string][]pagePlacementScaffold
	Pagination *pagePaginationScaffold
	ViewStates pageViewStatesScaffold
}

func pageScaffold(layoutName string, layout pagedef.Layout, body pagedef.SlotRule) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Regions: map[string][]pagePlacementScaffold{},
		ViewStates: pageViewStatesScaffold{
			Loading:   pageStateScaffold{Enabled: true},
			Empty:     pageStateScaffold{Enabled: false},
			Error:     pageStateScaffold{Enabled: true},
			Forbidden: pageStateScaffold{Enabled: true},
		},
	}
	add := func(slotName string, widget pageWidgetScaffold) error {
		rule, ok := layout.Slot(slotName)
		if !ok {
			return fmt.Errorf("layout %s has no slot %s", layoutName, slotName)
		}
		if !slices.Contains(rule.Accepts, widget.Widget) {
			return fmt.Errorf("layout %s slot %s does not accept widget %s", layoutName, slotName, widget.Widget)
		}
		c.Widgets = append(c.Widgets, widget)
		c.Regions[slotName] = append(c.Regions[slotName], pagePlacementScaffold{Widget: widget.ID})
		return nil
	}
	titleSlot := ""
	if rule, ok := layout.Slot("header"); ok && slices.Contains(rule.Accepts, "text") {
		titleSlot = "header"
	} else if slices.Contains(body.Accepts, "text") {
		titleSlot = body.Name
	}
	if titleSlot != "" {
		if err := add(titleSlot, pageWidgetScaffold{ID: "title_copy", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}}); err != nil {
			return nil, err
		}
	}
	primary := pageWidgetScaffold{}
	switch layoutName {
	case "list":
		primary = pageWidgetScaffold{ID: "data_table", Widget: "table", Props: map[string]any{"source": "items", "fields": []any{"id"}}}
		c.Sources = map[string]any{"items": scaffoldSource("todo.items")}
		c.Fields = []pageFieldScaffold{{Name: "id", Render: "text"}}
		c.Pagination = &pagePaginationScaffold{Style: "offset", Param: "offset", LimitDefault: 20, LimitMax: 100}
		c.Actions = map[string]any{"create": map[string]any{"label": "新建"}}
		if err := add("toolbar", pageWidgetScaffold{ID: "create_btn", Widget: "button", Variant: "primary", Triggers: []pageTriggerScaffold{{On: "click", Action: "create"}}}); err != nil {
			return nil, err
		}
		if err := add("footer", pageWidgetScaffold{ID: "pager", Widget: "pagination", Props: map[string]any{"source": "items"}}); err != nil {
			return nil, err
		}
		if err := add(body.Name, pageWidgetScaffold{ID: "empty_panel", Widget: "empty_state", Variant: "default", States: []string{"empty"}}); err != nil {
			return nil, err
		}
		c.ViewStates.Empty = pageStateScaffold{Enabled: true}
	case "detail":
		primary = pageWidgetScaffold{ID: "detail_fields", Widget: "detail", Props: map[string]any{"source": "item", "fields": []any{"id"}}}
		c.Sources = map[string]any{"item": scaffoldSource("todo.item")}
		c.Fields = []pageFieldScaffold{{Name: "id", Render: "text"}}
	case "form":
		primary = pageWidgetScaffold{ID: "main_form", Widget: "form", Props: map[string]any{"fields": []any{"name"}}, Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit"}}}
		c.Fields = []pageFieldScaffold{{Name: "name", Widget: "string", Label: "名称"}}
		c.Actions = map[string]any{"submit": map[string]any{"label": "提交"}}
	case "dashboard":
		primary = pageWidgetScaffold{ID: "main_chart", Widget: "chart", Props: map[string]any{"source": "metrics", "x": "label", "series": []any{"value"}}}
		c.Sources = map[string]any{"metrics": scaffoldSource("todo.metrics")}
		c.Fields = []pageFieldScaffold{
			{Name: "label", Render: "text"},
			{Name: "value", Render: "text"},
		}
	case "activity":
		primary = pageWidgetScaffold{ID: "activity_timeline", Widget: "timeline", Props: map[string]any{"source": "events"}}
		c.Sources = map[string]any{"events": scaffoldSource("todo.events")}
	case "auth":
		primary = pageWidgetScaffold{
			ID:       "main_form",
			Widget:   "form",
			Props:    map[string]any{"fields": []any{"identifier", "password"}},
			Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit"}},
			States:   []string{"loading"},
		}
		c.Fields = []pageFieldScaffold{
			{Name: "identifier", Widget: "string", Label: "账号"},
			{Name: "password", Widget: "password", Label: "密码", Secret: true},
		}
		c.Actions = map[string]any{"submit": map[string]any{"label": "提交"}}
	case "dialog":
		primary = pageWidgetScaffold{ID: "dialog_title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}}
	case "empty":
		primary = pageWidgetScaffold{ID: "empty_state", Widget: "empty_state", Variant: "default", States: []string{"empty"}}
		c.ViewStates.Empty = pageStateScaffold{Enabled: true}
	default:
		return nil, fmt.Errorf("unsupported layout %s", layoutName)
	}
	if err := add(body.Name, primary); err != nil {
		return nil, err
	}
	if layoutName == "empty" || layoutName == "dialog" {
		c.ViewStates.Loading.Enabled = false
		c.ViewStates.Error.Enabled = false
		c.ViewStates.Forbidden.Enabled = false
	}
	if layoutName != "empty" && layoutName != "auth" {
		if rule, ok := layout.Slot(body.Name); ok && slices.Contains(rule.Accepts, "skeleton") {
			skeletonVariant := "detail"
			if layoutName == "list" {
				skeletonVariant = "table"
			}
			if err := add(body.Name, pageWidgetScaffold{ID: "loading_skeleton", Widget: "skeleton", Variant: skeletonVariant, States: []string{"loading"}}); err != nil {
				return nil, err
			}
		}
	}
	if layoutName != "empty" {
		if err := add(body.Name, pageWidgetScaffold{ID: "error_panel", Widget: "alert", Variant: "error", States: []string{"error"}}); err != nil {
			return nil, err
		}
		if err := add(body.Name, pageWidgetScaffold{ID: "forbidden_panel", Widget: "alert", Variant: "forbidden", States: []string{"forbidden"}}); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func scaffoldSource(item string) map[string]any {
	parts := strings.Split(item, ".")
	file, name := parts[0], parts[len(parts)-1]
	return map[string]any{
		"capability": contractid.ServiceID(contractid.PrefixID("cap.services.", file), name),
		"operation":  contractid.HTTPOperationID(contractid.PrefixID("cap.protocols.http.", file), "/"+name, "get"),
	}
}
