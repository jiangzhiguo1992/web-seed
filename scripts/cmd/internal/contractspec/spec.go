// Package contractspec 定义 _meta 字段规范的共享类型与加载入口。
package contractspec

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"gopkg.in/yaml.v3"
)

type Schema struct {
	ID         string                `yaml:"id"`
	Contract   string                `yaml:"-"`
	Title      string                `yaml:"title"`
	Targets    Targets               `yaml:"targets"`
	ValueTypes ValueTypes            `yaml:"-"`
	NodeKinds  map[string]SchemaKind `yaml:"-"`
	// PropertyKeys 是 object.properties[] 条目的键规范；槽位键只允许出现在这里。
	PropertyKeys []Field            `yaml:"-"`
	Fields       []Field            `yaml:"fields"`
	Nodes        map[string][]Field `yaml:"nodes"`
	Rules        []Rule             `yaml:"rules"`
}

// SharedTypes 是 _meta/_types.yaml 的严格解析结果：类型族是元层词汇，
// 由所有契约类型共享；项目级自定义类型在 contracts/data/types.yaml 的 customs。
// Commons 是类型元层按类别共享的字段；当前只有 basics_params，后续可扩展。
type Commons struct {
	BasicsParams map[string]Field `yaml:"basics_params"`
}

type SharedTypes struct {
	ID           string                     `yaml:"id"`
	Title        string                     `yaml:"title"`
	Targets      Targets                    `yaml:"targets"`
	Commons      Commons                    `yaml:"commons"`
	TypeFamilies map[string]ValueTypeFamily `yaml:"basics"`
	Structures   map[string]Structure       `yaml:"structures"`
	Schemas      map[string]SchemaKind      `yaml:"schemas"`
}

// _types 引用的三个命名空间：basics=标量值域（含 _types.customs 自定义类型），
// structures=字段树容器，schemas=schema 节点判别键。
const (
	TypeClassBasics     = "basics"
	TypeClassCustom     = "customs"
	TypeClassStructures = "structures"
	TypeClassSchemas    = "schemas"
)

// MetaTypeFromID 从 `meta.<type>` 提取契约类型；元词汇文件（types/widgets/styles）也满足格式，
// 调用方按需跳过。
func MetaTypeFromID(id string) (string, bool) {
	typ, ok := strings.CutPrefix(id, "meta.")
	return typ, ok && typ != ""
}

// IsMetaVocabularyID 判断只提供词汇、不映射契约实例的 _meta 文件。
func IsMetaVocabularyID(id string) bool {
	return id == "meta.types" || id == "meta.widgets" || id == "meta.pages" || id == "meta.styles"
}

// SplitTypeRef 把 `_types.<class>.<name>` 拆成命名空间与名称。
// 形如 `_types.string` 的旧写法与未知命名空间一律返回 ok=false。
func SplitTypeRef(ref string) (class, name string, ok bool) {
	rest, found := strings.CutPrefix(ref, "_types.")
	if !found {
		return "", "", false
	}
	class, name, found = strings.Cut(rest, ".")
	if !found || class == "" || name == "" {
		return "", "", false
	}
	switch class {
	case TypeClassBasics, TypeClassCustom, TypeClassStructures, TypeClassSchemas:
		return class, name, true
	}
	return "", "", false
}

// SplitColumnRef 拆列引用 `data.tables.<table>.columns.<column>`。
// 列引用只表达“类型同源”，不是外键；解析目标由各消费方按自己的表索引完成。
func SplitColumnRef(ref string) (tableID, column string, ok bool) {
	return contractid.SplitTableColumn(ref)
}

// SplitBasicsRef 拆 `_types.basics.<family>[.<variant>]`。
// 单变体族（types 只有 default）的引用不带 variant；多变体族必须带 variant。
func SplitBasicsRef(ref string) (family, variant string, ok bool) {
	rest, found := strings.CutPrefix(ref, "_types.basics.")
	if !found || rest == "" {
		return "", "", false
	}
	if i := strings.IndexByte(rest, '.'); i >= 0 {
		return rest[:i], rest[i+1:], true
	}
	return rest, "", true
}

var basicsRefRe = regexp.MustCompile(`_types\.basics\.([a-z][a-z0-9_]*)(?:\.[a-z0-9_]+)?`)

// BareTypeName 去掉所有 _types 命名空间前缀与 basics 变体后缀，返回类型族裸名；
// 用于与内部枚举比较（integer.32 -> integer）。
func BareTypeName(ref string) string {
	ref = strings.ReplaceAll(ref, "_types.customs.", "")
	ref = strings.ReplaceAll(ref, "_types.structures.", "")
	ref = strings.ReplaceAll(ref, "_types.schemas.", "")
	ref = basicsRefRe.ReplaceAllString(ref, "$1")
	return ref
}

// Structure 是模板字段的数据结构声明：list/set/array/map/object。
type Structure struct {
	Description string           `yaml:"description"`
	Fields      []Field          `yaml:"fields"`
	Params      map[string]Field `yaml:"params"`
}

// CustomTypesDoc 是 contracts/data/types.yaml 的严格解析结果。
// 自定义类型是 data 层词汇，随项目开发增长，不放在 _meta。
type CustomTypesDoc struct {
	ID            string                     `yaml:"id"`
	Summary       string                     `yaml:"summary"`
	SchemaVersion int                        `yaml:"schema_version"`
	Stability     string                     `yaml:"stability"`
	DoNot         []string                   `yaml:"do_not"`
	CustomTypes   map[string]CustomValueType `yaml:"customs"`
}

// TableOnlyBasicsParams 是只允许出现在表列上的类型族参数。
// 自定义类型、entity、query、service、topic、dispatch 都不得声明这些参数。
var TableOnlyBasicsParams = map[string]bool{
	"auto_increment": true,
}

// SchemaAlias 在字段规范的 types 列表中代表 schemas 下声明的全部节点种类。
// 使用它可避免在每处 schema 槽位重复枚举 object/array/map/scalar/ref。
const SchemaAlias = "_types.schemas.*"

// SchemaNodeKind 返回 schema 节点的种类：ref 优先，其次由 type 的
// `_types.schemas.object|array|map` 或 `_types.basics.*` 决定。
func SchemaNodeKind(node map[string]any, kinds map[string]SchemaKind) (string, bool) {
	kind, _ := node["kind"].(string)
	typ, _ := node["type"].(string)
	if kind != "" && typ != "" {
		return "", false
	}
	switch kind {
	case "_types.schemas.object":
		return "object", kinds["object"].Keys != nil
	case "_types.schemas.array":
		return "array", kinds["array"].Keys != nil
	case "_types.schemas.map":
		return "map", kinds["map"].Keys != nil
	case "":
	default:
		return "", false
	}
	if typ == "" {
		return "", false
	}
	if class, _, ok := SplitTypeRef(typ); ok && (class == TypeClassBasics || class == TypeClassCustom) {
		return "scalar", kinds["scalar"].Keys != nil
	}
	if strings.HasPrefix(typ, "data.") || (strings.HasPrefix(typ, "cap.services.") && strings.Contains(typ, ".schemas.")) {
		return "ref", kinds["ref"].Keys != nil
	}
	return "", false
}

// SchemaKind 描述一种 schema 节点的判别键与允许键；判别键隐式必填。
// Keys 复用通用 Field 规范；object 的属性条目由 properties.item_fields 承载。
type SchemaKind struct {
	Description string  `yaml:"description"`
	Keys        []Field `yaml:"keys"`
}

type Rule struct {
	ID            string   `yaml:"id"`
	Text          string   `yaml:"text"`
	ImplementedBy []string `yaml:"implemented_by"`
}

// Targets 描述契约实例的落盘位置、ID 模板与命名。
type Targets struct {
	Dir    string `yaml:"dir"`
	Glob   string `yaml:"glob"`
	ID     string `yaml:"id"`
	Naming string `yaml:"naming"`
}

// FileID 按 targets.id 模板生成实例 ID。
func (t Targets) FileID(file string) string {
	if t.ID == "" || !strings.Contains(t.ID, "<file>") {
		return ""
	}
	stem := strings.TrimSuffix(file, filepath.Ext(file))
	return strings.ReplaceAll(t.ID, "<file>", stem)
}

type ValueTypes struct {
	BasicsParams map[string]Field           `yaml:"basics_params"`
	TypeFamilies map[string]ValueTypeFamily `yaml:"basics"`
	CustomTypes  map[string]CustomValueType `yaml:"customs"`
	Structures   map[string]Structure       `yaml:"structures"`
	Schemas      map[string]SchemaKind      `yaml:"schemas"`
}

// CustomValueType 是自定义值类型：一个具体 basics 类型加上固定参数，供表列与 schema 共享。
type CustomValueType struct {
	Type        string         `yaml:"type"`
	Description string         `yaml:"description"`
	Params      map[string]any `yaml:"params"`
}

// Basics 返回自定义类型引用的类型族与 variant；type 必须是 _types.basics.<family>[.<variant>]。
func (c CustomValueType) Basics() (family, variant string, ok bool) {
	return SplitBasicsRef(c.Type)
}

// ValueTypeFamily 描述一个类型族及其允许的扩展字段。
// Params 的 required 表示使用该族时必须声明该扩展字段。
type ValueTypeFamily struct {
	Description string                  `yaml:"description"`
	Params      map[string]Field        `yaml:"params"`
	Types       map[string]ConcreteType `yaml:"types"`
}

// ConcreteType 是一个类型族在 Go / PostgreSQL / TypeScript 端的确定性落型。
// pg 是兼容集合，具体参数化（varchar(n)/numeric(p,s)/timestamptz(6)）由生成器追加。
type ConcreteType struct {
	Go string   `yaml:"go"`
	PG []string `yaml:"pg"`
	TS string   `yaml:"ts"`
}

type Field struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`
	// Types 声明 schema 节点允许的种类；与 Type 互斥，用于代替抽象的 type: schema。
	Types    []string `yaml:"types"`
	Required bool     `yaml:"required"`
	Const    any      `yaml:"const"`
	Enum     []any    `yaml:"enum"`
	// Soft 标记无结构校验的 soft zone；当前只允许 type: any。
	Soft bool `yaml:"soft"`
	Min  any  `yaml:"min"`
	Max  any  `yaml:"max"`
	// MinItems/MaxItems 约束集合元素数：list/set/map。
	MinItems any `yaml:"min_items"`
	MaxItems any `yaml:"max_items"`
	// MinLen/MaxLen 约束字符串长度。
	MinLen  any    `yaml:"min_len"`
	MaxLen  any    `yaml:"max_len"`
	Len     any    `yaml:"len"`
	Pattern string `yaml:"pattern"`
	// KeyPatterns 是 map 键的正则列表；string key 时必须全部匹配。
	KeyPatterns []string `yaml:"key_patterns"`
	Description string   `yaml:"description"`
	Examples    []any    `yaml:"examples"`
	Default     any      `yaml:"default"`
	Generated   bool     `yaml:"generated"`
	Write       string   `yaml:"write"`
	Unique      bool     `yaml:"unique"`
	// UniqueKey 声明 list<object> 按哪个字段判重，例如 properties 用 name。
	UniqueKey  string  `yaml:"unique_key"`
	Fields     []Field `yaml:"fields"`
	ItemFields []Field `yaml:"item_fields"`
	// NodeRef 引用 Schema.Nodes 中的命名节点；NodeFields 是加载后解析出的目标字段树。
	NodeRef    string  `yaml:"node_ref"`
	NodeFields []Field `yaml:"-"`
	// Unordered 标记运行时注入的字段（如类型族参数），不参与模板顺序校验。
	Unordered bool `yaml:"-"`
	// RootMap 标记“键直接展开在文档顶层”的 map 字段：字段名不是 YAML 键，
	// 顶层未声明的键按 KeyPatterns 校验，值按该字段的 Type/ItemFields 校验。
	RootMap bool `yaml:"root_map"`
}

// LoadSchemaByType 在 contracts/_meta/*.yaml 中按 id=meta.<type> 查找 meta。
// 文件本身即 registry，不维护第二份类型映射；无 id 的辅助文件跳过。
func LoadSchemaByType(root, typ string) (*Schema, string, error) {
	dir := filepath.Join(root, "contracts/_meta")
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, "", err
	}
	sort.Strings(files)
	var found *Schema
	var foundPath string
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, "", err
		}
		var head struct {
			ID string `yaml:"id"`
		}
		if err := yaml.Unmarshal(b, &head); err != nil {
			return nil, "", fmt.Errorf("%s: %w", file, err)
		}
		if got, ok := MetaTypeFromID(head.ID); !ok || got != typ {
			continue
		}
		if found != nil {
			return nil, "", fmt.Errorf("duplicate meta type %q: %s and %s", typ, foundPath, file)
		}
		s, err := LoadSchema(file)
		if err != nil {
			return nil, "", err
		}
		found = s
		foundPath = file
	}
	if found == nil {
		return nil, "", fmt.Errorf("no meta schema for type %q under %s", typ, dir)
	}
	if needsSharedTypes(typ) && len(found.ValueTypes.TypeFamilies) == 0 {
		return nil, "", fmt.Errorf("%s: missing %s (basics is empty)", foundPath, filepath.Join(dir, "_types.yaml"))
	}
	if needsSharedSchemas(typ) && len(found.NodeKinds) == 0 {
		return nil, "", fmt.Errorf("%s: missing schemas (kinds is empty) in %s", foundPath, filepath.Join(dir, "_types.yaml"))
	}
	if needsSharedTypes(typ) {
		shared, err := LoadSharedTypes(dir)
		if err != nil {
			return nil, "", err
		}
		doc, err := LoadCustomTypes(root, shared.Targets.Dir, shared.Targets.Glob, found.ValueTypes.TypeFamilies, found.ValueTypes.BasicsParams)
		if err != nil {
			return nil, "", err
		}
		found.ValueTypes.CustomTypes = doc.CustomTypes
	}
	return found, foundPath, nil
}

// needsSharedTypes 标记依赖 `_meta/_types.yaml` 类型族的契约类型。
func needsSharedTypes(typ string) bool {
	switch typ {
	case "data.tables", "data.entities", "data.queries", "cap.services", "cap.topics", "cap.crons", "cap.dispatches":
		return true
	}
	return false
}

func needsSharedSchemas(typ string) bool {
	switch typ {
	case "cap.services":
		return true
	}
	return false
}

// LoadSharedTypes 严格解析 `_meta/_types.yaml`；文件缺失时返回 os.ErrNotExist。
func LoadSharedTypes(dir string) (*SharedTypes, error) {
	path := filepath.Join(dir, "_types.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var t SharedTypes
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if t.ID != "meta.types" {
		return nil, fmt.Errorf("%s: id must be meta.types, got %q", path, t.ID)
	}
	if t.Targets.ID != "_types" {
		return nil, fmt.Errorf("%s: targets.id must be _types, got %q", path, t.Targets.ID)
	}
	if t.Targets.Dir != "data" {
		return nil, fmt.Errorf("%s: targets.dir must be data, got %q", path, t.Targets.Dir)
	}
	if t.Targets.Glob != "types.yaml" {
		return nil, fmt.Errorf("%s: targets.glob must be types.yaml, got %q", path, t.Targets.Glob)
	}
	if len(t.TypeFamilies) == 0 {
		return nil, fmt.Errorf("%s: basics must not be empty", path)
	}
	if len(t.Structures) == 0 {
		return nil, fmt.Errorf("%s: structures must not be empty", path)
	}
	if err := validateTypeFamilies(path, t.TypeFamilies); err != nil {
		return nil, err
	}
	if err := validateBasicsParams(path, t.Commons.BasicsParams, t.TypeFamilies); err != nil {
		return nil, err
	}
	for famName, fam := range t.TypeFamilies {
		for pname := range t.Commons.BasicsParams {
			if _, ok := fam.Params[pname]; ok {
				return nil, fmt.Errorf("%s: family %s must not redeclare basics param %s", path, famName, pname)
			}
		}
	}
	if err := validateSchemas(path, t.Schemas); err != nil {
		return nil, err
	}
	if err := validateStructures(path, t.Structures, t.TypeFamilies); err != nil {
		return nil, err
	}
	if err := validateSharedPatterns(path, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// validateSharedPatterns 对 _types.yaml 自身的 pattern/key_patterns 执行同样的锚定校验；
// 它不经过 _meta 字段树，必须单独覆盖。
func validateSharedPatterns(path string, t *SharedTypes) error {
	for name, def := range t.Commons.BasicsParams {
		if err := validateFieldPattern(def, path+".commons.basics_params."+name); err != nil {
			return err
		}
	}
	for name, family := range t.TypeFamilies {
		for param, def := range family.Params {
			if err := validateFieldPattern(def, path+".basics."+name+".params."+param); err != nil {
				return err
			}
		}
	}
	for name, structure := range t.Structures {
		if err := validateFieldPatterns(structure.Fields, path+".structures."+name+".fields"); err != nil {
			return err
		}
		for param, def := range structure.Params {
			if err := validateFieldPattern(def, path+".structures."+name+".params."+param); err != nil {
				return err
			}
		}
	}
	for name, kind := range t.Schemas {
		if err := validateFieldPatterns(kind.Keys, path+".schemas."+name+".keys"); err != nil {
			return err
		}
	}
	return nil
}

// LoadCustomTypes 严格解析 _types targets.dir + targets.glob 指向的自定义类型文件；文件缺失视为没有自定义类型。
func LoadCustomTypes(root, dir, glob string, families map[string]ValueTypeFamily, basicsParams map[string]Field) (*CustomTypesDoc, error) {
	if dir == "" {
		dir = "data"
	}
	if glob == "" {
		glob = "types.yaml"
	}
	path := filepath.Join(root, "contracts", dir, glob)
	files := []string{path}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		files = nil
	} else if err != nil {
		return nil, err
	}
	merged := &CustomTypesDoc{ID: "_types", CustomTypes: map[string]CustomValueType{}}
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		dec := yaml.NewDecoder(bytes.NewReader(b))
		dec.KnownFields(true)
		var doc CustomTypesDoc
		if err := dec.Decode(&doc); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if doc.ID != "_types" {
			return nil, fmt.Errorf("%s: id must be _types, got %q", path, doc.ID)
		}
		if doc.SchemaVersion != 1 {
			return nil, fmt.Errorf("%s: schema_version must be 1", path)
		}
		if strings.TrimSpace(doc.Summary) == "" {
			return nil, fmt.Errorf("%s: summary must not be empty", path)
		}
		if len(doc.DoNot) == 0 {
			return nil, fmt.Errorf("%s: do_not must not be empty", path)
		}
		switch doc.Stability {
		case "stable", "draft", "deprecated":
		default:
			return nil, fmt.Errorf("%s: stability must be stable/draft/deprecated, got %q", path, doc.Stability)
		}
		for name, typ := range doc.CustomTypes {
			if _, exists := merged.CustomTypes[name]; exists {
				return nil, fmt.Errorf("%s: duplicate custom type %s", path, name)
			}
			merged.CustomTypes[name] = typ
		}
	}
	if err := validateCustomTypes(path, families, basicsParams, merged.CustomTypes); err != nil {
		return nil, err
	}
	return merged, nil
}

// schemaNodeRequiredKeys 是 SchemaNodeKind 硬编码的四种节点及其结构键。
// 加新 kind 必须同时改 SchemaNodeKind，元规范不能单方面扩展种类。
var schemaNodeRequiredKeys = map[string][]string{
	"object": {"kind", "properties"},
	"array":  {"kind", "items"},
	"map":    {"kind", "values"},
	"scalar": {"type"},
	"ref":    {"type"},
}

// validateStructures 校验 _types.structures：key 必须是已知容器，
// 每个 param 的 type 必须命中 _types.basics.* 或 _types.structures.*，required 与 default 互斥。
func validateStructures(path string, structures map[string]Structure, families map[string]ValueTypeFamily) error {
	if len(structures) == 0 {
		return fmt.Errorf("%s: structures must not be empty", path)
	}
	known := map[string]bool{"list": true, "set": true, "array": true, "map": true, "object": true}
	allowedParams := map[string]map[string]bool{
		"list":   {"min_items": true, "max_items": true},
		"set":    {"min_items": true, "max_items": true},
		"array":  {"len": true},
		"map":    {"min_items": true, "max_items": true, "key_patterns": true},
		"object": {},
	}
	for name, st := range structures {
		if !known[name] {
			return fmt.Errorf("%s: unknown structure %s (list/set/array/map/object)", path, name)
		}
		if strings.TrimSpace(st.Description) == "" {
			return fmt.Errorf("%s: structure %s missing description", path, name)
		}
		switch name {
		case "map":
			for _, required := range []string{"key", "value"} {
				f, ok := FindField(st.Fields, required)
				if !ok || f.Type != "*" || !f.Required {
					return fmt.Errorf("%s: structure map field %s must be type \"*\" and required", path, required)
				}
			}
			key, _ := FindField(st.Fields, "key")
			if len(key.Enum) != 2 || !enumHas(key.Enum, "string") || !enumHas(key.Enum, "integer") {
				return fmt.Errorf("%s: structure map key enum must be [string, integer]", path)
			}
		case "list", "set", "array":
			f, ok := FindField(st.Fields, "item")
			if !ok || f.Type != "*" || !f.Required {
				return fmt.Errorf("%s: structure %s field item must be type \"*\" and required", path, name)
			}
		}
		for pname, p := range st.Params {
			if strings.TrimSpace(pname) == "" {
				return fmt.Errorf("%s: structure %s param name must not be empty", path, name)
			}
			if !allowedParams[name][pname] {
				return fmt.Errorf("%s: structure %s does not allow param %s", path, name, pname)
			}
			if p.Name != "" && p.Name != pname {
				return fmt.Errorf("%s: structure %s param %s has mismatched name %q", path, name, pname, p.Name)
			}
			class, t, ok := SplitTypeRef(p.Type)
			if !ok {
				return fmt.Errorf("%s: structure %s param %s must be a _types.<class>.<name> reference, got %q", path, name, pname, p.Type)
			}
			switch class {
			case TypeClassBasics:
				if err := validateBasicsRef(p.Type, families); err != nil {
					return fmt.Errorf("%s: structure %s param %s: %w", path, name, pname, err)
				}
			case TypeClassStructures:
				if _, ok := structures[t]; !ok && !strings.Contains(t, "<") {
					return fmt.Errorf("%s: structure %s param %s has unknown structure type %q", path, name, pname, p.Type)
				}
			default:
				return fmt.Errorf("%s: structure %s param %s must not reference %s", path, name, pname, class)
			}
			if p.Required && p.Default != nil {
				return fmt.Errorf("%s: structure %s param %s: required and default are mutually exclusive", path, name, pname)
			}
		}
	}
	return nil
}

// validateSchemas 校验 _types.schemas：必须定义 object/array/map/scalar/ref 五种节点，
// 判别键必填，struct 的 properties 必须有 item_fields，其他节点不得定义 properties。
func validateSchemas(path string, schemas map[string]SchemaKind) error {
	if len(schemas) == 0 {
		return fmt.Errorf("%s: schemas must not be empty", path)
	}
	for kind, required := range schemaNodeRequiredKeys {
		spec, ok := schemas[kind]
		if !ok {
			return fmt.Errorf("%s: schemas must define %s", path, kind)
		}
		for _, name := range required {
			key, ok := findSchemaKey(spec.Keys, name)
			if !ok {
				return fmt.Errorf("%s: schema %s keys must define %s", path, kind, name)
			}
			if !key.Required {
				return fmt.Errorf("%s: schema %s key %s must be required", path, kind, name)
			}
		}
	}
	for name := range schemas {
		if _, ok := schemaNodeRequiredKeys[name]; !ok {
			return fmt.Errorf("%s: unknown schema %s (SchemaNodeKind supports object/array/map/scalar/ref)", path, name)
		}
	}
	keyTypes := map[string]bool{
		"":                         true,
		"_types.basics.string":     true,
		"_types.basics.boolean":    true,
		"_types.basics.integer.32": true,
		"_types.basics.any":        true,
		"_types.structures.map":    true,
		"_types.structures.list<_types.structures.object>": true,
		"_types.structures.list<_types.basics.string>":     true,
	}
	for name, kind := range schemas {
		if strings.TrimSpace(kind.Description) == "" {
			return fmt.Errorf("%s: schema %s missing description", path, name)
		}
		if err := validateSchemaKeys(path, "schema "+name, kind.Keys, keyTypes); err != nil {
			return err
		}
	}
	structKind := schemas["object"]
	propsKey, ok := findSchemaKey(structKind.Keys, "properties")
	if !ok || len(propsKey.ItemFields) == 0 {
		return fmt.Errorf("%s: schema struct properties must define item_fields", path)
	}
	if err := validateSchemaKeys(path, "schema struct properties item_fields", propsKey.ItemFields, keyTypes); err != nil {
		return err
	}
	for name, kind := range schemas {
		if name != "object" {
			if _, ok := findSchemaKey(kind.Keys, "properties"); ok {
				return fmt.Errorf("%s: schema %s must not define properties (only struct has properties)", path, name)
			}
		}
	}
	return nil
}

// sharedObjectPropertyKeys 返回 struct.properties 的条目键规范。
func sharedObjectPropertyKeys(schemas map[string]SchemaKind) []Field {
	if obj, ok := schemas["object"]; ok {
		if key, ok := findSchemaKey(obj.Keys, "properties"); ok {
			return key.ItemFields
		}
	}
	return nil
}

// findSchemaKey 按名返回 schema 键规范。
func findSchemaKey(keys []Field, name string) (Field, bool) {
	for _, key := range keys {
		if key.Name == name {
			return key, true
		}
	}
	return Field{}, false
}

// validateSchemaKeys 校验一组 schema 键规范：非空、唯一、类型合法、说明完整。
func validateSchemaKeys(path, where string, keys []Field, keyTypes map[string]bool) error {
	if len(keys) == 0 {
		return fmt.Errorf("%s: %s keys must not be empty", path, where)
	}
	seen := map[string]bool{}
	for _, key := range keys {
		if strings.TrimSpace(key.Name) == "" {
			return fmt.Errorf("%s: %s key name must not be empty", path, where)
		}
		if seen[key.Name] {
			return fmt.Errorf("%s: %s duplicate key %s", path, where, key.Name)
		}
		seen[key.Name] = true
		if key.Type != "" && !keyTypes[key.Type] {
			return fmt.Errorf("%s: %s key %s has invalid type %q", path, where, key.Name, key.Type)
		}
		if len(key.Types) > 0 {
			if key.Type != "" && key.Type != "map" {
				return fmt.Errorf("%s: %s key %s: type and types are mutually exclusive", path, where, key.Name)
			}
			if key.Const != nil || len(key.Enum) > 0 || key.Pattern != "" || key.Min != nil || key.Max != nil ||
				key.MinItems != nil || key.MaxItems != nil || key.MinLen != nil || key.MaxLen != nil || key.Len != nil ||
				key.Unique || key.UniqueKey != "" || key.Soft || key.Default != nil || len(key.Examples) > 0 ||
				len(key.Fields) > 0 || len(key.ItemFields) > 0 || key.NodeRef != "" || key.RootMap ||
				key.Generated || key.Write != "" {
				return fmt.Errorf("%s: %s key %s: types only accepts required/description/key_patterns/type=map", path, where, key.Name)
			}
			kindSeen := map[string]bool{}
			for _, kind := range key.Types {
				if kind == SchemaAlias {
					if kindSeen[kind] {
						return fmt.Errorf("%s: %s key %s has duplicate schema kind %q", path, where, key.Name, kind)
					}
					kindSeen[kind] = true
					continue
				}
				if _, ok := schemaNodeRequiredKeys[kind]; !ok {
					return fmt.Errorf("%s: %s key %s has unknown schema kind %q", path, where, key.Name, kind)
				}
				if kindSeen[kind] {
					return fmt.Errorf("%s: %s key %s has duplicate schema kind %q", path, where, key.Name, kind)
				}
				kindSeen[kind] = true
			}
		} else if key.Types != nil {
			return fmt.Errorf("%s: %s key %s: types must not be empty", path, where, key.Name)
		} else if key.Type == "map" {
			return fmt.Errorf("%s: %s key %s: map requires types", path, where, key.Name)
		} else if key.Type == "" {
			return fmt.Errorf("%s: %s key %s must declare type or types", path, where, key.Name)
		}
		if key.Pattern != "" {
			if _, err := regexp.Compile(key.Pattern); err != nil {
				return fmt.Errorf("%s: %s key %s has invalid pattern %q: %w", path, where, key.Name, key.Pattern, err)
			}
		}
		if key.UniqueKey != "" && BareTypeName(key.Type) != "list<object>" {
			return fmt.Errorf("%s: %s key %s: unique_key requires list<object>", path, where, key.Name)
		}
		if len(key.Types) > 1 && key.Default != nil {
			return fmt.Errorf("%s: %s key %s: types with multiple kinds must not declare default", path, where, key.Name)
		}
		if key.Default != nil && len(key.Enum) > 0 && !enumHas(key.Enum, fmt.Sprint(key.Default)) {
			return fmt.Errorf("%s: %s key %s: default %v not in enum %v", path, where, key.Name, key.Default, key.Enum)
		}
		if strings.TrimSpace(key.Description) == "" {
			return fmt.Errorf("%s: %s key %s missing description", path, where, key.Name)
		}
	}
	return nil
}

func LoadSchema(path string) (*Schema, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// 字段规范自身也必须严格：拼错的键（如 requred）若被静默忽略，
	// 会把硬约束降级成无效文本，且不会触发任何 contract 实例错误。
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var s Schema
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// 类型族是项目级共享源；单文件加载时若同目录存在 _types.yaml 就注入，
	// LoadSchemaByType 再对依赖类型族的契约类型强制要求它存在。
	if t, err := LoadSharedTypes(filepath.Dir(path)); err == nil {
		s.ValueTypes = ValueTypes{
			BasicsParams: t.Commons.BasicsParams,
			TypeFamilies: t.TypeFamilies,
			Structures:   t.Structures,
			Schemas:      t.Schemas,
		}
		s.NodeKinds = t.Schemas
		s.PropertyKeys = sharedObjectPropertyKeys(t.Schemas)
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	contract, ok := MetaTypeFromID(s.ID)
	if !ok {
		return nil, fmt.Errorf("%s: id must be meta.<type>, got %q", path, s.ID)
	}
	if len(s.Fields) == 0 {
		return nil, fmt.Errorf("%s: empty schema (fields)", path)
	}
	s.Contract = contract
	if err := validateMetaFieldTypes(s.Fields); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := validateFieldPatterns(s.Fields, "fields"); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for name, fields := range s.Nodes {
		if err := validateMetaFieldTypes(fields); err != nil {
			return nil, fmt.Errorf("%s: nodes.%s: %w", path, name, err)
		}
		if err := validateFieldPatterns(fields, "nodes."+name); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if err := resolveNodeRefs(&s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := validateNodeTermination(s.Nodes); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	injectFamilyParams(&s)
	return &s, nil
}

// resolveNodeRefs 把 node_ref 解析成 NodeFields；节点自身也递归解析。
func resolveNodeRefs(s *Schema) error {
	for name, fields := range s.Nodes {
		if err := resolveFieldNodes(fields, s.Nodes); err != nil {
			return fmt.Errorf("nodes.%s: %w", name, err)
		}
	}
	if err := resolveFieldNodes(s.Fields, s.Nodes); err != nil {
		return err
	}
	return nil
}

func resolveFieldNodes(fields []Field, nodes map[string][]Field) error {
	for i := range fields {
		f := &fields[i]
		if f.NodeRef != "" {
			node, ok := nodes[f.NodeRef]
			if !ok {
				return fmt.Errorf("field %s: unknown node_ref %s", f.Name, f.NodeRef)
			}
			f.NodeFields = node
		}
		if err := resolveFieldNodes(f.Fields, nodes); err != nil {
			return err
		}
		if err := resolveFieldNodes(f.ItemFields, nodes); err != nil {
			return err
		}
	}
	return nil
}

// validateNodeTermination 拒绝“必填单对象”引用形成的无界递归；经过可空/可空列表的递归是合法树。
func validateNodeTermination(nodes map[string][]Field) error {
	for name := range nodes {
		if err := walkNodeTermination(name, map[string]bool{}, nodes); err != nil {
			return err
		}
	}
	return nil
}

func walkNodeTermination(name string, stack map[string]bool, nodes map[string][]Field) error {
	if stack[name] {
		return fmt.Errorf("node_ref cycle through required object/container fields: %s", name)
	}
	stack[name] = true
	defer delete(stack, name)
	for _, f := range nodes[name] {
		if err := walkFieldTermination(f, stack, nodes); err != nil {
			return err
		}
	}
	return nil
}

func walkFieldTermination(f Field, stack map[string]bool, nodes map[string][]Field) error {
	if mandatoryNodeRef(f) {
		if err := walkNodeTermination(f.NodeRef, stack, nodes); err != nil {
			return err
		}
	}
	for _, nested := range f.Fields {
		if err := walkFieldTermination(nested, stack, nodes); err != nil {
			return err
		}
	}
	for _, nested := range f.ItemFields {
		if err := walkFieldTermination(nested, stack, nodes); err != nil {
			return err
		}
	}
	return nil
}

// mandatoryNodeRef 判断 node_ref 是否形成必须存在的递归边：
// 必填 object，或必填且至少一个元素的 list/set/array/map。
func mandatoryNodeRef(f Field) bool {
	if f.NodeRef == "" || !f.Required {
		return false
	}
	if f.Type == "_types.structures.object" {
		return true
	}
	switch {
	case strings.HasPrefix(f.Type, "_types.structures.list<"), strings.HasPrefix(f.Type, "_types.structures.set<"):
		return positiveInt(f.MinItems)
	case strings.HasPrefix(f.Type, "_types.structures.array<"):
		return positiveInt(f.Len) || positiveInt(f.MinItems)
	case strings.HasPrefix(f.Type, "_types.structures.map<"):
		return positiveInt(f.MinItems)
	}
	return false
}

func positiveInt(v any) bool {
	switch n := v.(type) {
	case int:
		return n > 0
	case int64:
		return n > 0
	case float64:
		return n > 0
	}
	return false
}

// validateFieldPatterns 校验字段规范与实例共用的正则约束：必须能编译且整体锚定。
// 锚定缺失会退化为子串匹配，必须在这里拦住，不能只靠单测。
func validateFieldPatterns(fields []Field, where string) error {
	for _, f := range fields {
		if err := validateFieldPattern(f, where+"."+f.Name); err != nil {
			return err
		}
		if err := validateFieldPatterns(f.Fields, where+"."+f.Name+".fields"); err != nil {
			return err
		}
		if err := validateFieldPatterns(f.ItemFields, where+"."+f.Name+".item_fields"); err != nil {
			return err
		}
	}
	return nil
}

func validateFieldPattern(f Field, where string) error {
	if f.Pattern != "" {
		if _, err := regexp.Compile(f.Pattern); err != nil {
			return fmt.Errorf("%s.pattern: %w", where, err)
		}
		if !strings.HasPrefix(f.Pattern, "^") || !strings.HasSuffix(f.Pattern, "$") {
			return fmt.Errorf("%s.pattern must be anchored with ^...$: %q", where, f.Pattern)
		}
	}
	for _, pattern := range f.KeyPatterns {
		if pattern == "" {
			return fmt.Errorf("%s.key_patterns must not contain empty regex", where)
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("%s.key_patterns: %w", where, err)
		}
		if !strings.HasPrefix(pattern, "^") || !strings.HasSuffix(pattern, "$") {
			return fmt.Errorf("%s.key_pattern must be anchored with ^...$: %q", where, pattern)
		}
	}
	return nil
}

// validateMetaFieldTypes 要求 _meta 字段规范的 type 统一写
// _types.<basics|structures|schemas>.<name> 或 "*"。
// Unordered 是运行时注入的类型族参数，不参与检查。
func validateMetaFieldTypes(fields []Field) error {
	for _, f := range fields {
		if f.Unordered {
			continue
		}
		if f.Type != "" && f.Type != "*" {
			class, _, ok := SplitTypeRef(f.Type)
			if !ok || class == TypeClassSchemas {
				return fmt.Errorf("field %s: meta type must be _types.<basics|structures>.<name> or \"*\", got %q", f.Name, f.Type)
			}
		}
		if err := validateMetaFieldTypes(f.Fields); err != nil {
			return err
		}
		if err := validateMetaFieldTypes(f.ItemFields); err != nil {
			return err
		}
	}
	return nil
}

// injectFamilyParams 把所有类型族的扩展字段名加入 columns.item_fields。
// 类型族参数各自只对特定族合法，具体类型/范围由 contractcheck 按族校验；
// 这里只负责让通用字段校验不把扩展字段当成未知字段。
func injectFamilyParams(s *Schema) {
	idx := -1
	for i := range s.Fields {
		if s.Fields[i].Name == "columns" {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	seen := make(map[string]bool, len(s.Fields[idx].ItemFields))
	for _, f := range s.Fields[idx].ItemFields {
		seen[f.Name] = true
	}
	for _, fam := range s.ValueTypes.TypeFamilies {
		for name := range fam.Params {
			if seen[name] {
				continue
			}
			s.Fields[idx].ItemFields = append(s.Fields[idx].ItemFields, Field{Name: name, Type: "_types.basics.any", Required: false, Unordered: true})
			seen[name] = true
		}
	}
	for name, def := range s.ValueTypes.BasicsParams {
		if seen[name] {
			continue
		}
		s.Fields[idx].ItemFields = append(s.Fields[idx].ItemFields, Field{Name: name, Type: def.Type, Required: def.Required, Unordered: true})
		seen[name] = true
	}
}

var (
	goConcreteRe = regexp.MustCompile(`^(map\[string\](any|string)|\[\]byte|[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*)$`)
	pgConcrete   = map[string]bool{
		"smallint": true, "integer": true, "bigint": true,
		"smallserial": true, "serial": true, "bigserial": true,
		"text": true, "char": true,
		"tsvector": true, "tsquery": true,
		"numeric": true, "boolean": true, "real": true, "double precision": true,
		"date": true, "time": true, "timetz": true, "timestamp": true, "timestamptz": true,
		"json": true, "jsonb": true, "bytea": true,
		"bit": true, "varbit": true, "xml": true,
	}
	tsConcrete = map[string]bool{"string": true, "number": true, "boolean": true, "unknown": true}
)

// typeFamilyVariants 是固定 variant 词汇：多变体族的键必须与这里完全一致，
// 防止 AI 在 _types.yaml 里新增生成器无法确定性落型的 variant。
var typeFamilyVariants = map[string][]string{
	"integer":   {"8", "16", "32", "64"},
	"float":     {"32", "64"},
	"timestamp": {"time", "long"},
	"datetime":  {"timezone", "time"},
}

// validateTypeFamilies 校验每个族的 types 落型：多变体族恰好覆盖全部 variant，
// 单变体族的 key 必须是族名；go/pg/ts 必须是已知的确定性类型名。
func validateTypeFamilies(path string, families map[string]ValueTypeFamily) error {
	for name, fam := range families {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(fam.Description) == "" {
			return fmt.Errorf("%s: family %s must have a name and description", path, name)
		}
		if len(fam.Types) == 0 {
			if name == "any" {
				continue
			}
			return fmt.Errorf("%s: family %s must declare types", path, name)
		}
		expected := []string{name}
		if len(fam.Types) > 1 {
			// 多 variant 族（integer/float/timestamp/datetime）以 types 的键为准。
			expected = expected[:0]
			for key := range fam.Types {
				expected = append(expected, key)
			}
		}
		for _, key := range expected {
			if _, ok := fam.Types[key]; !ok {
				return fmt.Errorf("%s: family %s missing concrete type %q", path, name, key)
			}
		}
		for key := range fam.Types {
			if !containsString(expected, key) {
				return fmt.Errorf("%s: family %s has unexpected concrete type %q", path, name, key)
			}
		}
		if variants, fixed := typeFamilyVariants[name]; fixed {
			for _, key := range variants {
				if _, ok := fam.Types[key]; !ok {
					return fmt.Errorf("%s: family %s missing variant %q", path, name, key)
				}
			}
			for key := range fam.Types {
				if !containsString(variants, key) {
					return fmt.Errorf("%s: family %s has unknown variant %q (allowed: %s)", path, name, key, strings.Join(variants, "/"))
				}
			}
		}
		for key, ct := range fam.Types {
			where := fmt.Sprintf("%s: family %s concrete type %q", path, name, key)
			if !goConcreteRe.MatchString(ct.Go) {
				return fmt.Errorf("%s: invalid go type %q", where, ct.Go)
			}
			if strings.TrimSpace(ct.TS) == "" || !tsConcrete[ct.TS] {
				return fmt.Errorf("%s: invalid ts type %q", where, ct.TS)
			}
			if name != "any" && len(ct.PG) == 0 {
				return fmt.Errorf("%s: pg must not be empty", where)
			}
			for _, pg := range ct.PG {
				if !pgConcrete[pg] {
					return fmt.Errorf("%s: invalid pg type %q", where, pg)
				}
			}
		}
	}
	return nil
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func validateBasicsParams(path string, params map[string]Field, families map[string]ValueTypeFamily) error {
	for name, def := range params {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(def.Description) == "" {
			return fmt.Errorf("%s: basics param %s must have a name and description", path, name)
		}
		if def.Name != "" && def.Name != name {
			return fmt.Errorf("%s: basics param %s has mismatched name %q", path, name, def.Name)
		}
		if err := validateBasicsRef(def.Type, families); err != nil {
			return fmt.Errorf("%s: basics param %s: %w", path, name, err)
		}
		if def.Required && def.Default != nil {
			return fmt.Errorf("%s: basics param %s: required and default are mutually exclusive", path, name)
		}
	}
	return nil
}

// validateBasicsRef 要求引用具体到无歧义的类型：多变体族必须写 variant，
// 单变体族可写族名；any 没有 variant。
func validateBasicsRef(ref string, families map[string]ValueTypeFamily) error {
	family, variant, ok := SplitBasicsRef(ref)
	if !ok {
		return fmt.Errorf("must be a _types.basics.<family>[.<variant>] reference, got %q", ref)
	}
	fam, ok := families[family]
	if !ok {
		return fmt.Errorf("unknown basics family %q", family)
	}
	if len(fam.Types) == 0 {
		if variant != "" {
			return fmt.Errorf("family %s has no concrete variant", family)
		}
		return nil
	}
	if variant == "" {
		if len(fam.Types) == 1 {
			if _, ok := fam.Types[family]; ok {
				return nil
			}
		}
		return fmt.Errorf("family %s requires a concrete variant (%s)", family, strings.Join(sortedTypeKeys(fam.Types), "/"))
	}
	if len(fam.Types) == 1 {
		if _, ok := fam.Types[family]; ok {
			return fmt.Errorf("family %s is single-variant; write _types.basics.%s without a variant", family, family)
		}
	}
	if _, ok := fam.Types[variant]; !ok {
		return fmt.Errorf("unknown variant %q for family %s", variant, family)
	}
	return nil
}

func sortedTypeKeys(types map[string]ConcreteType) []string {
	out := make([]string, 0, len(types))
	for key := range types {
		out = append(out, key)
	}
	sort.Slice(out, func(i, j int) bool {
		a, aerr := strconv.Atoi(out[i])
		b, berr := strconv.Atoi(out[j])
		if aerr == nil && berr == nil {
			return a < b
		}
		return out[i] < out[j]
	})
	return out
}

func validateCustomTypes(path string, families map[string]ValueTypeFamily, basicsParams map[string]Field, customs map[string]CustomValueType) error {
	for name, custom := range customs {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(custom.Description) == "" {
			return fmt.Errorf("%s: custom type %s must have a name and description", path, name)
		}
		if _, ok := families[name]; ok {
			return fmt.Errorf("%s: custom type %s collides with a family", path, name)
		}
		family, err := resolveCustomFamily(custom.Type, families)
		if err != nil {
			return fmt.Errorf("%s: custom type %s: %w", path, name, err)
		}
		fam := families[family]
		for pname := range custom.Params {
			if TableOnlyBasicsParams[pname] {
				return fmt.Errorf("%s: custom type %s param %s is table-only", path, name, pname)
			}
			if _, ok := fam.Params[pname]; ok {
				continue
			}
			if _, ok := basicsParams[pname]; ok {
				continue
			}
			return fmt.Errorf("%s: custom type %s param %s not allowed by type %s", path, name, pname, custom.Type)
		}
		for pname, def := range fam.Params {
			if def.Required {
				if _, ok := custom.Params[pname]; !ok {
					return fmt.Errorf("%s: custom type %s missing required param %s", path, name, pname)
				}
			}
		}
		for pname, def := range basicsParams {
			if def.Required {
				if _, ok := custom.Params[pname]; !ok {
					return fmt.Errorf("%s: custom type %s missing required param %s", path, name, pname)
				}
			}
		}
	}
	return nil
}

// resolveCustomFamily 校验自定义类型的 type 引用并返回其族名。
func resolveCustomFamily(ref string, families map[string]ValueTypeFamily) (string, error) {
	if err := validateBasicsRef(ref, families); err != nil {
		return "", err
	}
	family, _, _ := SplitBasicsRef(ref)
	return family, nil
}

func FindField(fields []Field, name string) (Field, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

func enumHas(values []any, want string) bool {
	for _, v := range values {
		if s, ok := v.(string); ok && s == want {
			return true
		}
	}
	return false
}
