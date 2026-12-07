// util.go YAML、集合与路径辅助函数。
package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func match(pattern, s string) bool {
	ok, err := regexp.MatchString(pattern, s)
	return err == nil && ok
}

func inList(list []any, s string) bool {
	for _, x := range list {
		if fmt.Sprint(x) == s {
			return true
		}
	}
	return false
}

// normalizeContractType 把契约写法 _types.structures.list<T> / _types.basics.<name>
// 归一为 checker 内部的 List<T> / <name>；指针前缀保留。用于 Go/SQL 类型槽位，
// schema 节点与列类型不走这里。
func normalizeContractType(s string) string {
	s = strings.TrimSpace(s)
	ptr := ""
	if strings.HasPrefix(s, "*") {
		ptr, s = "*", strings.TrimSpace(strings.TrimPrefix(s, "*"))
	}
	if strings.HasPrefix(s, "_types.structures.list<") && strings.HasSuffix(s, ">") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "_types.structures.list<"), ">"))
		return ptr + "List<" + normalizeContractType(inner) + ">"
	}
	return ptr + contractspec.BareTypeName(s)
}

func asMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case map[string]any:
		return m, true
	case map[any]any:
		out := map[string]any{}
		for k, v := range m {
			out[fmt.Sprint(k)] = v
		}
		return out, true
	default:
		return nil, false
	}
}

func asList(v any) []any {
	l, _ := asList2(v)
	return l
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func asMapValue(v any) map[string]any {
	m, _ := asMap(v)
	return m
}

func asList2(v any) ([]any, bool) {
	l, ok := v.([]any)
	return l, ok
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func isColumnType(t string, ct ValueTypes) bool {
	if isTableColumnType(t) {
		return true
	}
	if class, name, ok := contractspec.SplitTypeRef(t); ok && class == contractspec.TypeClassCustom {
		_, ok := ct.CustomTypes[name]
		return ok
	}
	family, _, ok := contractspec.SplitBasicsRef(t)
	if !ok {
		return false
	}
	if _, ok := ct.TypeFamilies[family]; ok {
		return true
	}
	if _, ok := ct.CustomTypes[family]; ok {
		return true
	}
	return false
}

func isTableColumnType(t string) bool {
	_, _, ok := contractid.SplitTableColumn(t)
	return ok
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// snakeCase 保留包内调用名；实现统一在 contractspec.SnakeCase。
func snakeCase(s string) string {
	return contractspec.SnakeCase(s)
}

func stringSet(list []any) map[string]bool {
	out := map[string]bool{}
	for _, x := range list {
		if s, ok := x.(string); ok {
			out[s] = true
		}
	}
	return out
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedKeysOf[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func glob(root, pattern string) []string {
	files, _ := filepath.Glob(filepath.Join(root, pattern))
	sort.Strings(files)
	return files
}

func walkYAML(root, dir string) []string {
	var files []string
	_ = filepath.Walk(filepath.Join(root, dir), func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml") {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func relPath(root, path string) string {
	r, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return r
}

// collectRefs 递归收集结构化文档中的 $ref。
func collectRefs(v any, fn func(string)) {
	if m, ok := asMap(v); ok {
		for k, child := range m {
			if k == "$ref" {
				if s, ok := child.(string); ok {
					fn(s)
				}
			}
			collectRefs(child, fn)
		}
		return
	}
	for _, item := range asList(v) {
		collectRefs(item, fn)
	}
}

// columnExists 判断列是否存在于已加载的物理表（含继承列）。
func (c *Checker) columnExists(table, col string) bool {
	_, ok := c.tableColumns[table][col]
	return ok
}

// canonicalTypeRef 归一类型引用：去指针/List 包装，basics 保留 variant，custom 解析为底层类型。
// 与 normalizeContractType 不同，它不会丢掉 integer.32/64 的位宽信息。
// data.tables.*.columns.* 是列引用而不是类型，保持原样，不做解析。
func (c *Checker) canonicalTypeRef(typ string) string {
	s := strings.TrimSpace(typ)
	for strings.HasPrefix(s, "*") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "*"))
	}
	for _, g := range []struct{ prefix, wrap string }{
		{"_types.structures.list<", "List<"},
		{"_types.structures.set<", "set<"},
		{"_types.structures.array<", "array<"},
		{"_types.structures.map<", "map<"},
		{"List<", "List<"},
	} {
		if strings.HasPrefix(s, g.prefix) && strings.HasSuffix(s, ">") {
			inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, g.prefix), ">"))
			return g.wrap + c.canonicalTypeRef(inner) + ">"
		}
	}
	if custom, ok := c.valueTypes.CustomTypes[contractspec.BareTypeName(s)]; ok {
		if family, variant, ok := custom.Basics(); ok {
			if variant == "" {
				return family
			}
			return family + "." + variant
		}
	}
	s = strings.ReplaceAll(s, "_types.customs.", "")
	s = strings.ReplaceAll(s, "_types.basics.", "")
	s = strings.ReplaceAll(s, "_types.structures.", "")
	s = strings.ReplaceAll(s, "_types.schemas.", "")
	return s
}

// typeIntegerBits 返回契约类型引用的 integer 位宽；非 integer 返回 false。
// 位宽只来自类型引用的 variant；自定义类型解析其 type。
func (c *Checker) typeIntegerBits(typ string) (int, bool) {
	base := strings.TrimSpace(typ)
	for strings.HasPrefix(base, "*") {
		base = strings.TrimSpace(strings.TrimPrefix(base, "*"))
	}
	if strings.HasPrefix(base, "_types.structures.list<") && strings.HasSuffix(base, ">") {
		base = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(base, "_types.structures.list<"), ">"))
	}
	if custom, ok := c.valueTypes.CustomTypes[contractspec.BareTypeName(base)]; ok {
		family, variant, ok := custom.Basics()
		if !ok || family != "integer" || variant == "" {
			return 0, false
		}
		bits, err := strconv.Atoi(variant)
		return bits, err == nil
	}
	if base == "integer" {
		return 32, true
	}
	family, variant, ok := contractspec.SplitBasicsRef(base)
	if !ok || family != "integer" {
		return 0, false
	}
	if variant == "" {
		return 32, true
	}
	bits, err := strconv.Atoi(variant)
	return bits, err == nil
}

// normalizeYAMLKeys 把 YAML 数字键等非字符串键统一转成字符串，供 map[string]any 消费。
func normalizeYAMLKeys(v any) any {
	switch value := v.(type) {
	case map[string]any:
		for key, child := range value {
			value[key] = normalizeYAMLKeys(child)
		}
		return value
	case map[any]any:
		out := map[string]any{}
		for key, child := range value {
			out[fmt.Sprint(key)] = normalizeYAMLKeys(child)
		}
		return out
	case []any:
		for i, child := range value {
			value[i] = normalizeYAMLKeys(child)
		}
		return value
	}
	return v
}

// sourceLeafSet 返回页面动作 calls 中来自 prefix.* 的叶子参数名。
// 页面契约与场景契约共用，放在共享文件避免领域文件互相调用。
func sourceLeafSet(action pageActionInfo, prefix string) map[string]bool {
	out := map[string]bool{}
	for _, step := range action.Steps {
		for _, input := range step.Input {
			if !strings.HasPrefix(input.Value, prefix+".") {
				continue
			}
			rest := strings.TrimPrefix(input.Value, prefix+".")
			if idx := strings.LastIndex(rest, "."); idx >= 0 {
				rest = rest[idx+1:]
			}
			if rest != "" {
				out[rest] = true
			}
		}
	}
	return out
}

// sourceRootSet 返回 step.input.value 中 prefix.<root>[.<path>] 的根名集合。
func sourceRootSet(action pageActionInfo, prefix string) map[string]bool {
	out := map[string]bool{}
	for _, step := range action.Steps {
		for _, input := range step.Input {
			if !strings.HasPrefix(input.Value, prefix+".") {
				continue
			}
			rest := strings.TrimPrefix(input.Value, prefix+".")
			if idx := strings.IndexByte(rest, '.'); idx >= 0 {
				rest = rest[:idx]
			}
			if rest != "" {
				out[rest] = true
			}
		}
	}
	return out
}

// pathTemplateParams 返回 /x/{id} 或 /x/:id 中的参数名集合。
func pathTemplateParams(path string) map[string]bool {
	out := map[string]bool{}
	for _, segment := range strings.Split(path, "/") {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") && len(segment) > 2 {
			out[segment[1:len(segment)-1]] = true
		}
		if strings.HasPrefix(segment, ":") && len(segment) > 1 {
			out[segment[1:]] = true
		}
	}
	return out
}

// serviceResponseFields 展开 service 返回类型中的字段名与敏感级别。
func (c *Checker) serviceResponseFields(serviceID string) map[string]string {
	out := map[string]string{}
	for _, rt := range c.methodReturns[serviceID] {
		c.collectTypeFields(rt.typ, out, map[string]bool{})
	}
	return out
}

func (c *Checker) collectTypeFields(typ string, out map[string]string, seen map[string]bool) {
	typ = strings.TrimPrefix(normalizeContractType(typ), "*")
	for strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
		typ = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "List<"), ">"))
	}
	if strings.HasPrefix(typ, "Map<") && strings.HasSuffix(typ, ">") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "Map<"), ">"))
		if idx := strings.LastIndex(inner, ","); idx >= 0 {
			typ = strings.TrimSpace(inner[idx+1:])
		}
	}
	if typ == "" || seen[typ] {
		return
	}
	seen[typ] = true
	if strings.HasPrefix(typ, "data.entities.") {
		entity := c.entities[typ]
		if entity == nil {
			return
		}
		for _, field := range entity.Fields {
			name := field.JSONName
			if name == "" {
				name = snakeCase(field.Name)
			}
			out[name] = field.Sensitivity
			if field.IsRelation && field.Type != "" {
				c.collectTypeFields(field.Type, out, seen)
			}
		}
		return
	}
	if strings.HasPrefix(typ, "cap.services.") && strings.Contains(typ, ".schemas.") {
		def := c.methodTypeDefs[typ]
		if def == nil {
			return
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			name, _ := prop["id"].(string)
			if name == "" {
				continue
			}
			out[name] = ""
			schema, _ := asMap(prop["schema"])
			if schema == nil {
				continue
			}
			if t, _ := schema["type"].(string); t != "" {
				c.collectTypeFields(t, out, seen)
			}
			if r, _ := schema["ref"].(string); r != "" {
				c.collectTypeFields(r, out, seen)
			}
			if items, _ := asMap(schema["items"]); items != nil {
				if t, _ := items["type"].(string); t != "" {
					c.collectTypeFields(t, out, seen)
				}
				if r, _ := items["ref"].(string); r != "" {
					c.collectTypeFields(r, out, seen)
				}
			}
		}
	}
}

func containsStringValue(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

func setOf(values []string) map[string]bool {
	out := map[string]bool{}
	for _, v := range values {
		out[v] = true
	}
	return out
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]bool{}
	for _, value := range a {
		seen[value] = true
	}
	for _, value := range b {
		if !seen[value] {
			return false
		}
	}
	return true
}

func sortedSetKeys(m map[string]bool) []string {
	out := setKeys(m)
	sort.Strings(out)
	return out
}

// collectTypeFieldTypes 收集类型字段名 → 值类型；与 collectTypeFields 的遍历保持一致。
func (c *Checker) collectTypeFieldTypes(typ string, out map[string]string, seen map[string]bool) {
	typ = strings.TrimPrefix(normalizeContractType(typ), "*")
	for strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
		typ = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "List<"), ">"))
	}
	if strings.HasPrefix(typ, "Map<") && strings.HasSuffix(typ, ">") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "Map<"), ">"))
		if idx := strings.LastIndex(inner, ","); idx >= 0 {
			typ = strings.TrimSpace(inner[idx+1:])
		}
	}
	if typ == "" || seen[typ] {
		return
	}
	seen[typ] = true
	if strings.HasPrefix(typ, "data.entities.") {
		entity := c.entities[typ]
		if entity == nil {
			return
		}
		for _, field := range entity.Fields {
			name := field.JSONName
			if name == "" {
				name = snakeCase(field.Name)
			}
			if _, exists := out[name]; !exists {
				if field.HasType && field.Type != "" {
					out[name] = field.Type
				} else {
					out[name] = ""
				}
			}
			if field.IsRelation && field.Type != "" {
				c.collectTypeFieldTypes(field.Type, out, seen)
			}
		}
		return
	}
	if strings.HasPrefix(typ, "cap.services.") && strings.Contains(typ, ".schemas.") {
		def := c.methodTypeDefs[typ]
		if def == nil {
			return
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			name, _ := prop["id"].(string)
			if name == "" {
				continue
			}
			if _, exists := out[name]; !exists {
				out[name] = ""
			}
			schema, _ := asMap(prop["schema"])
			if schema == nil {
				continue
			}
			if t, _ := schema["type"].(string); t != "" {
				if out[name] == "" {
					out[name] = t
				}
				c.collectTypeFieldTypes(t, out, seen)
			}
			if r, _ := schema["ref"].(string); r != "" {
				if out[name] == "" {
					out[name] = r
				}
				c.collectTypeFieldTypes(r, out, seen)
			}
			if items, _ := asMap(schema["items"]); items != nil {
				if t, _ := items["type"].(string); t != "" {
					c.collectTypeFieldTypes(t, out, seen)
				}
				if r, _ := items["ref"].(string); r != "" {
					c.collectTypeFieldTypes(r, out, seen)
				}
			}
		}
	}
}
