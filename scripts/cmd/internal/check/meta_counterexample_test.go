package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// TestMetaCounterexampleMatrix 对每个进入 contract-check 的 _meta 类型构造反例，
// 证明乱写会在通用校验层报出对应的 rule ID 与字段路径。
func TestMetaCounterexampleMatrix(t *testing.T) {
	root := repoRoot(t)
	types := []string{
		"data.tables", "data.enums", "data.entities", "data.queries", "data.storage",
		"cap.services", "cap.topics", "cap.crons", "cap.dispatches", "cap.lifecycles", "cap.protocols.http",
		"feature.flows", "feature.pages", "feature.routes", "feature.topics", "feature.widgets",
		"project",
	}
	for _, typ := range types {
		t.Run(typ, func(t *testing.T) {
			schema, _, err := contractspec.LoadSchemaByType(root, typ)
			if err != nil {
				t.Fatal(err)
			}
			c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
			rel := "fixture.yaml"

			// 1) 缺必填字段。
			c.errs = nil
			c.validateDoc(map[string]any{}, schema.Fields, rel)
			if !hasRule(c.errs, "schema.required") {
				t.Fatalf("missing required fields not reported: %v", c.errs)
			}

			// 2) 必填字段类型错误。
			if f, ok := firstScalarField(schema.Fields); ok {
				c.errs = nil
				c.validateDoc(map[string]any{f.Name: badScalarValue(f)}, schema.Fields, rel)
				if !hasRule(c.errs, "schema.type") || !strings.Contains(strings.Join(c.errs, "\n"), f.Name) {
					t.Fatalf("wrong type for %s not reported: %v", f.Name, c.errs)
				}
			}

			// 3) pattern 不匹配。
			if f, ok := firstPatternField(schema.Fields); ok {
				c.errs = nil
				c.validateDoc(map[string]any{f.Name: "__counterexample__"}, schema.Fields, rel)
				if !hasRule(c.errs, "schema.pattern") || !strings.Contains(strings.Join(c.errs, "\n"), f.Name) {
					t.Fatalf("pattern violation for %s not reported: %v", f.Name, c.errs)
				}
			}

			// 4) enum 不匹配。
			if f, ok := firstEnumField(schema.Fields); ok {
				c.errs = nil
				c.validateDoc(map[string]any{f.Name: badEnumValue(f)}, schema.Fields, rel)
				if !hasRule(c.errs, "schema.enum") || !strings.Contains(strings.Join(c.errs, "\n"), f.Name) {
					t.Fatalf("enum violation for %s not reported: %v", f.Name, c.errs)
				}
			}

			// 5) 未知键（root_map 类型没有固定键集合，跳过）。
			if !hasRootMap(schema.Fields) {
				c.errs = nil
				c.validateDoc(map[string]any{"__unexpected__": true}, schema.Fields, rel)
				if !hasRule(c.errs, "schema.unknown-field") || !strings.Contains(strings.Join(c.errs, "\n"), "__unexpected__") {
					t.Fatalf("unknown key not reported: %v", c.errs)
				}
			}
		})
	}
}

// TestMetaNestedCounterexampleMatrix 把反例下沉到 object / list<object> / map<object>
// 的条目层，证明嵌套字段的未知键、类型与 pattern/enum 同样会被报出。
func TestMetaNestedCounterexampleMatrix(t *testing.T) {
	root := repoRoot(t)
	types := []string{
		"data.tables", "data.enums", "data.entities", "data.queries", "data.storage",
		"cap.services", "cap.topics", "cap.crons", "cap.dispatches", "cap.lifecycles", "cap.protocols.http",
		"feature.flows", "feature.pages", "feature.routes", "feature.topics", "feature.widgets",
		"project",
	}
	for _, typ := range types {
		t.Run(typ, func(t *testing.T) {
			schema, _, err := contractspec.LoadSchemaByType(root, typ)
			if err != nil {
				t.Fatal(err)
			}
			c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
			parent, child, wrap, ok := firstNestedField(schema.Fields)
			if !ok {
				t.Skip("no nested object field")
			}
			rel := "fixture.yaml"

			c.errs = nil
			c.validateDoc(map[string]any{parent.Name: wrap(map[string]any{"__unexpected__": true})}, schema.Fields, rel)
			if !hasRule(c.errs, "schema.unknown-field") ||
				!strings.Contains(strings.Join(c.errs, "\n"), "__unexpected__") ||
				!strings.Contains(strings.Join(c.errs, "\n"), parent.Name) {
				t.Fatalf("nested unknown key of %s not reported: %v", parent.Name, c.errs)
			}

			c.errs = nil
			c.validateDoc(map[string]any{parent.Name: wrap(map[string]any{child.Name: badScalarValue(child)})}, schema.Fields, rel)
			if !hasRule(c.errs, "schema.type") || !strings.Contains(strings.Join(c.errs, "\n"), child.Name) {
				t.Fatalf("nested wrong type for %s not reported: %v", child.Name, c.errs)
			}

			if child.Pattern != "" && stringLeafType(child.Type) {
				c.errs = nil
				c.validateDoc(map[string]any{parent.Name: wrap(map[string]any{child.Name: stringLeafValue(child.Type, "__counterexample__")})}, schema.Fields, rel)
				if !hasRule(c.errs, "schema.pattern") || !strings.Contains(strings.Join(c.errs, "\n"), child.Name) {
					t.Fatalf("nested pattern violation for %s not reported: %v", child.Name, c.errs)
				}
			}
			if len(child.Enum) > 0 && stringLeafType(child.Type) {
				c.errs = nil
				c.validateDoc(map[string]any{parent.Name: wrap(map[string]any{child.Name: stringLeafValue(child.Type, fmt.Sprint(badEnumValue(child)))})}, schema.Fields, rel)
				if !hasRule(c.errs, "schema.enum") || !strings.Contains(strings.Join(c.errs, "\n"), child.Name) {
					t.Fatalf("nested enum violation for %s not reported: %v", child.Name, c.errs)
				}
			}
		})
	}
}

// firstNestedField 返回第一个可注入对象的父字段、子字段与包装函数。
// stringLeafType 判断字段的值最终落到 string 叶子（list/set/array 看元素，map 看 value）。
func stringLeafType(typ string) bool {
	t := normalizeTypeExpr(typ)
	switch t {
	case "string":
		return true
	case "list<string>", "set<string>", "array<string>", "map<string>", "map<list<string>>":
		return true
	}
	return false
}

func stringLeafValue(typ, value string) any {
	t := normalizeTypeExpr(typ)
	switch t {
	case "list<string>", "set<string>", "array<string>":
		return []any{value}
	case "map<string>":
		return map[string]any{"k": value}
	case "map<list<string>>":
		return map[string]any{"k": []any{value}}
	}
	return value
}

func firstNestedField(fields []Field) (parent, child Field, wrap func(map[string]any) any, ok bool) {
	for _, f := range fields {
		if f.RootMap || len(f.Types) > 0 {
			continue
		}
		children := f.ItemFields
		if len(children) == 0 {
			children = f.Fields
		}
		if len(children) == 0 {
			continue
		}
		for _, ch := range children {
			if ch.Type == "" || ch.Soft {
				continue
			}
			if !ch.Required && ch.Pattern == "" && len(ch.Enum) == 0 {
				continue
			}
			w, ok := nestedWrapper(f.Type)
			if !ok {
				continue
			}
			return f, ch, w, true
		}
	}
	return Field{}, Field{}, nil, false
}

func nestedWrapper(typ string) (func(map[string]any) any, bool) {
	switch normalizeTypeExpr(typ) {
	case "object":
		return func(obj map[string]any) any { return obj }, true
	case "list<object>", "set<object>", "array<object>":
		return func(obj map[string]any) any { return []any{obj} }, true
	case "map<object>":
		return func(obj map[string]any) any { return map[string]any{"k": obj} }, true
	case "map<list<object>>":
		return func(obj map[string]any) any { return map[string]any{"k": []any{obj}} }, true
	case "map<map<object>>":
		return func(obj map[string]any) any { return map[string]any{"group": map[string]any{"k": obj}} }, true
	case "list<map<object>>":
		return func(obj map[string]any) any { return []any{map[string]any{"k": obj}} }, true
	}
	return nil, false
}

func hasRule(errs []string, rule string) bool {
	return strings.Contains(strings.Join(errs, "\n"), "["+rule+"]")
}

func hasRootMap(fields []Field) bool {
	for _, f := range fields {
		if f.RootMap {
			return true
		}
	}
	return false
}

// firstScalarField 返回第一个可判定标量/容器类型的必填字段。
func firstScalarField(fields []Field) (Field, bool) {
	for _, f := range fields {
		if !f.Required || f.Type == "" || len(f.Types) > 0 {
			continue
		}
		if f.Type == "_types.basics.any" {
			continue
		}
		return f, true
	}
	return Field{}, false
}

func badScalarValue(f Field) any {
	switch normalizeTypeExpr(f.Type) {
	case "integer", "number", "float", "decimal", "boolean", "list<object>":
		return "not-the-expected-type"
	}
	if strings.Contains(normalizeTypeExpr(f.Type), "<") || normalizeTypeExpr(f.Type) == "map" || normalizeTypeExpr(f.Type) == "object" {
		return "not-the-expected-type"
	}
	return []any{}
}

func firstPatternField(fields []Field) (Field, bool) {
	for _, f := range fields {
		if f.Pattern != "" && normalizeTypeExpr(f.Type) == "string" {
			return f, true
		}
	}
	return Field{}, false
}

func firstEnumField(fields []Field) (Field, bool) {
	for _, f := range fields {
		if len(f.Enum) > 0 && normalizeTypeExpr(f.Type) == "string" {
			return f, true
		}
	}
	return Field{}, false
}

func badEnumValue(f Field) any {
	seen := map[string]bool{}
	for _, raw := range f.Enum {
		seen[fmt.Sprint(raw)] = true
	}
	for _, candidate := range []string{"__counterexample__", "not_a_member", "zzz"} {
		if !seen[candidate] {
			return candidate
		}
	}
	return "___counterexample___"
}
