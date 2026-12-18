package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// TestSchemaNodeOrderUsesKind 证明 schemas.* 的节点顺序按 _types.yaml 的 keys 校验。
// schema 节点用 kind 判别，不再使用旧的 type: object/array/map 写法。
func TestNestedMapEntryOrder(t *testing.T) {
	dir := t.TempDir()
	rel := "contracts/data/storage.yaml"
	body := "tables:\n  postgres:\n    account: { description: \"账号\", table: data.tables.account }\n"
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	fields := []Field{{
		Name: "tables",
		Type: "_types.structures.map<_types.structures.map<_types.structures.object>>",
		ItemFields: []Field{
			{Name: "table", Type: "_types.basics.string"},
			{Name: "description", Type: "_types.basics.string"},
		},
	}}
	c := &Checker{root: dir}
	c.checkFieldOrder(rel, fields, orderRules{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.field-order]") || !strings.Contains(got, "field table must come before description") {
		t.Fatalf("nested map entry order not checked: %v", c.errs)
	}
}

// TestFieldOrderFollowsTemplate 证明字段顺序的唯一来源是模板；同一实例在模板顺序
// 改变后校验结果随之改变，checker 没有按字段名写死顺序。
func TestFieldOrderFollowsTemplate(t *testing.T) {
	root := t.TempDir()
	rel := "contracts/x.yaml"
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("b: 1\na: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	templateAB := []Field{{Name: "a", Type: "string"}, {Name: "b", Type: "string"}}
	c := &Checker{root: root}
	c.checkFieldOrder(rel, templateAB, orderRules{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "field a must come before b") {
		t.Fatalf("template order A,B not enforced: %v", c.errs)
	}
	c = &Checker{root: root}
	c.checkFieldOrder(rel, []Field{{Name: "b", Type: "string"}, {Name: "a", Type: "string"}}, orderRules{})
	if len(c.errs) != 0 {
		t.Fatalf("template order B,A should accept the same document: %v", c.errs)
	}
}

func TestSchemaNodeOrderUsesKind(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "object keys",
			body: "schemas:\n  X:\n    properties: [ ]\n    kind: _types.schemas.object\n",
			want: "field kind must come before properties",
		},
		{
			name: "map value keys",
			body: "schemas:\n  X:\n    kind: _types.schemas.map\n    values:\n      validation: [ ]\n      type: _types.basics.string\n",
			want: "field type must come before validation",
		},
		{
			name: "property keys",
			body: "schemas:\n  X:\n    kind: _types.schemas.object\n    properties:\n      - description: \"a\"\n        name: a\n        schema:\n          type: _types.basics.string\n",
			want: "field schema must come before description",
		},
		{
			name: "nested property schema keys",
			body: "schemas:\n  X:\n    kind: _types.schemas.object\n    properties:\n      - name: a\n        schema:\n          validation: [ ]\n          type: _types.basics.string\n        description: \"a\"\n",
			want: "field type must come before validation",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			rel := "contracts/capabilities/services/x.yaml"
			path := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			c := &Checker{root: dir, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
			c.checkFieldOrder(rel, schema.Fields, orderRules{})
			got := strings.Join(c.errs, "\n")
			if !strings.Contains(got, "[schema.field-order]") || !strings.Contains(got, tc.want) {
				t.Fatalf("schema node order not checked: %v", c.errs)
			}
		})
	}
}
