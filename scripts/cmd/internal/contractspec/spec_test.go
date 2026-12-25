package contractspec

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func writeMeta(t *testing.T, root, name, body string) {
	t.Helper()
	dir := filepath.Join(root, "contracts/_meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSchemaByType(t *testing.T) {
	root := t.TempDir()
	writeMeta(t, root, "_helpers.yaml", "id: meta._helpers\n")
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "data.tables.yaml", `
id: meta.data.tables
fields:
  - { name: id, type: _types.basics.string }
`)
	s, path, err := LoadSchemaByType(root, "data.tables")
	if err != nil {
		t.Fatal(err)
	}
	if s.Contract != "data.tables" || filepath.Base(path) != "data.tables.yaml" {
		t.Fatalf("unexpected schema: %#v %s", s, path)
	}
	if _, _, err := LoadSchemaByType(root, "missing"); err == nil {
		t.Fatal("missing type must fail")
	}
}

func TestLoadSchemaByTypeRequiresSharedTypes(t *testing.T) {
	root := t.TempDir()
	writeMeta(t, root, "data.tables.yaml", `
id: meta.data.tables
fields:
  - { name: id, type: _types.basics.string }
`)
	if _, _, err := LoadSchemaByType(root, "data.tables"); err == nil {
		t.Fatal("missing _types.yaml must fail for data.tables")
	}
}

func TestLoadSchemaByTypeDuplicate(t *testing.T) {
	root := t.TempDir()
	writeMeta(t, root, "a.yaml", "id: meta.data.tables\nfields:\n  - { name: id, type: _types.basics.string }\n")
	writeMeta(t, root, "b.yaml", "id: meta.data.tables\nfields:\n  - { name: id, type: _types.basics.string }\n")
	if _, _, err := LoadSchemaByType(root, "data.tables"); err == nil {
		t.Fatal("duplicate meta type must fail")
	}
}

func TestLoadSchemaRejectsUnknownField(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "data.tables.yaml")
	body := `
id: meta.data.tables
fields:
  - { name: id, type: _types.basics.string, requred: true }
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSchema(path); err == nil {
		t.Fatal("unknown meta field must fail instead of being ignored")
	}
}

func TestLoadSchemaAcceptsTypeDoNot(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	path := filepath.Join(root, "data.tables.yaml")
	body := `id: meta.data.tables
do_not:
  - "表契约只描述持久化形状。"
fields:
  - { name: id, type: _types.basics.string }
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSchema(path)
	if err != nil {
		t.Fatalf("valid _meta do_not rejected: %v", err)
	}
	if len(s.DoNot) != 1 || s.DoNot[0] != "表契约只描述持久化形状。" {
		t.Fatalf("unexpected meta do_not: %#v", s.DoNot)
	}

	if err := os.WriteFile(path, []byte(strings.Replace(body, `"表契约只描述持久化形状。"`, `""`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSchema(path); err == nil || !strings.Contains(err.Error(), "do_not[0] must not be empty") {
		t.Fatalf("empty _meta do_not accepted: %v", err)
	}

	dup := strings.Replace(body, "fields:", "  - \"表契约只描述持久化形状。\"\nfields:", 1)
	if err := os.WriteFile(path, []byte(dup), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSchema(path); err == nil || !strings.Contains(err.Error(), "do_not has duplicate item") {
		t.Fatalf("duplicate _meta do_not accepted: %v", err)
	}
}

func TestLoadSharedTypesSchemas(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err != nil {
		t.Fatalf("valid _types.yaml rejected: %v", err)
	}

	body := strings.Replace(string(shared), "\n  scalar:\n", "\n  scalar_x:\n", 1)
	writeMeta(t, root, "_types.yaml", body)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "schemas must define scalar") {
		t.Fatalf("missing scalar schema: %v", err)
	}

	body = string(shared)
	lines := strings.Split(body, "\n")
	kept := make([]string, 0, len(lines))
	inItemFields := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "item_fields:" && !inItemFields {
			inItemFields = true
			continue
		}
		if inItemFields {
			if strings.HasPrefix(line, "          ") {
				continue
			}
			inItemFields = false
		}
		kept = append(kept, line)
	}
	body = strings.Join(kept, "\n")
	writeMeta(t, root, "_types.yaml", body)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "properties must define item_fields") {
		t.Fatalf("empty struct item_fields: %v", err)
	}

	body = strings.Replace(string(shared), "\nschemas:\n", "\nschemas:\n  bogus:\n    description: \"x\"\n    keys:\n      - { name: type, type: _types.basics.string, required: true }\n", 1)
	writeMeta(t, root, "_types.yaml", body)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "unknown schema bogus") {
		t.Fatalf("unknown schema kind: %v", err)
	}
}

func TestLoadSharedTypesStructures(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err != nil {
		t.Fatalf("valid _types.yaml rejected: %v", err)
	}

	body := strings.Replace(string(shared), "\n  list:\n", "\n  bag:\n", 1)
	writeMeta(t, root, "_types.yaml", body)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "unknown structure bag") {
		t.Fatalf("unknown structure: %v", err)
	}

	idx := strings.Index(string(shared), "\nstructures:")
	tail := strings.Replace(string(shared)[idx:], "type: _types.basics.integer.32", "type: _types.basics.bogus.32", 1)
	writeMeta(t, root, "_types.yaml", string(shared)[:idx]+tail)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "unknown basics family") {
		t.Fatalf("unknown structure param type: %v", err)
	}

	idx = strings.Index(string(shared), "\nstructures:")
	tail = strings.Replace(string(shared)[idx:], "max_items:", "len:", 1)
	writeMeta(t, root, "_types.yaml", string(shared)[:idx]+tail)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "does not allow param len") {
		t.Fatalf("invalid list param: %v", err)
	}
}

func TestSplitTypeRef(t *testing.T) {
	cases := []struct {
		ref   string
		class string
		name  string
		ok    bool
	}{
		{"_types.basics.string", TypeClassBasics, "string", true},
		{"_types.structures.list<_types.basics.string>", TypeClassStructures, "list<_types.basics.string>", true},
		{"_types.schemas.*", TypeClassSchemas, "*", true},
		{"_types.string", "", "", false},
		{"_types.unknown.string", "", "", false},
		{"data.entities.account", "", "", false},
	}
	for _, tc := range cases {
		class, name, ok := SplitTypeRef(tc.ref)
		if ok != tc.ok || class != tc.class || name != tc.name {
			t.Fatalf("SplitTypeRef(%q) = (%q,%q,%v), want (%q,%q,%v)", tc.ref, class, name, ok, tc.class, tc.name, tc.ok)
		}
	}
}

func TestSchemaNodeKindRequiresNamespace(t *testing.T) {
	kinds := map[string]SchemaKind{
		"object": {Keys: []Field{{Name: "type"}}},
		"array":  {Keys: []Field{{Name: "type"}}},
		"map":    {Keys: []Field{{Name: "type"}}},
		"scalar": {Keys: []Field{{Name: "type"}}},
		"ref":    {Keys: []Field{{Name: "ref"}}},
	}
	if _, ok := SchemaNodeKind(map[string]any{"type": "_types.object"}, kinds); ok {
		t.Fatal("legacy _types.object must not be a schema node kind")
	}
	if kind, ok := SchemaNodeKind(map[string]any{"kind": "_types.schemas.object"}, kinds); !ok || kind != "object" {
		t.Fatalf("qualified object node = (%q,%v)", kind, ok)
	}
	if kind, ok := SchemaNodeKind(map[string]any{"type": "_types.basics.string"}, kinds); !ok || kind != "scalar" {
		t.Fatalf("qualified scalar node = (%q,%v)", kind, ok)
	}
}

func TestDatetimeTypeKeys(t *testing.T) {
	shared, err := LoadSharedTypes(filepath.Join("..", "..", "..", "..", "contracts", "_meta"))
	if err != nil {
		t.Fatal(err)
	}
	fam, ok := shared.TypeFamilies["datetime"]
	if !ok {
		t.Fatal("datetime family missing")
	}
	for _, want := range []string{"timezone", "time"} {
		if _, ok := fam.Types[want]; !ok {
			t.Fatalf("datetime missing type key %q", want)
		}
	}
	if len(fam.Types) != 2 {
		t.Fatalf("datetime type keys = %v", fam.Types)
	}
}

func TestTimestampTypeKeys(t *testing.T) {
	shared, err := LoadSharedTypes(filepath.Join("..", "..", "..", "..", "contracts", "_meta"))
	if err != nil {
		t.Fatal(err)
	}
	fam, ok := shared.TypeFamilies["timestamp"]
	if !ok {
		t.Fatal("timestamp family missing")
	}
	for _, want := range []string{"time", "long"} {
		if _, ok := fam.Types[want]; !ok {
			t.Fatalf("timestamp missing variant %q", want)
		}
	}
	if len(fam.Types) != 2 {
		t.Fatalf("timestamp type keys = %v", fam.Types)
	}
}

func TestSharedTypesConcreteTypes(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err != nil {
		t.Fatalf("valid _types.yaml rejected: %v", err)
	}

	body := strings.Replace(string(shared), "boolean: { go: bool, pg: [ boolean ], ts: boolean }", "bool: { go: bool, pg: [ boolean ], ts: boolean }", 1)
	writeMeta(t, root, "_types.yaml", body)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), `missing concrete type "boolean"`) {
		t.Fatalf("missing concrete type: %v", err)
	}

	body = strings.Replace(string(shared), "pg: [ smallint ]", "pg: [ bogus ]", 1)
	writeMeta(t, root, "_types.yaml", body)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), `invalid pg type "bogus"`) {
		t.Fatalf("invalid pg type: %v", err)
	}

	body = strings.Replace(string(shared), `      pattern: { type: _types.basics.string, required: false, description: "写入前校验正则" }`, "      pattern: { type: _types.basics.string, required: false, description: \"写入前校验正则\" }\n      default: { type: _types.basics.any, required: false, description: \"x\" }", 1)
	writeMeta(t, root, "_types.yaml", body)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "must not redeclare shared param default") {
		t.Fatalf("redeclared default accepted: %v", err)
	}
}

func TestLoadCustomTypesRequiresConcreteType(t *testing.T) {
	root := t.TempDir()
	sharedRaw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(sharedRaw))
	shared, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta"))
	if err != nil {
		t.Fatal(err)
	}
	if fam, ok := shared.TypeFamilies["any"]; !ok || len(fam.Params) != 0 || len(fam.Types) != 0 {
		t.Fatalf("basics.any must be a plain unconstrained family: %#v", fam)
	}

	write := func(body string) error {
		dir := filepath.Join(root, "contracts/data")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "types.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := LoadCustomTypes(root, "data", "types.yaml", shared.TypeFamilies)
		return err
	}

	valid := `id: _types
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
customs:
  id:
    type: _types.basics.integer.64
    description: "id"
  page_offset:
    type: _types.basics.integer.32
    description: "offset"
    params: { min: 0, default: 0 }
`
	if err := write(valid); err != nil {
		t.Fatalf("valid custom types rejected: %v", err)
	}
	if err := write(strings.Replace(valid, "params: { min: 0, default: 0 }", "params: { auto_increment: true }", 1)); err == nil || !strings.Contains(err.Error(), "table-only") {
		t.Fatalf("table-only param accepted in custom type: %v", err)
	}
	if err := write(strings.Replace(valid, "type: _types.basics.integer.64", "type: _types.basics.integer", 1)); err == nil || !strings.Contains(err.Error(), "requires a concrete variant") {
		t.Fatalf("bare integer accepted: %v", err)
	}
	if err := write(strings.Replace(valid, "type: _types.basics.integer.64", "type: _types.basics.string.string", 1)); err == nil || !strings.Contains(err.Error(), "single-variant") {
		t.Fatalf("explicit single-variant suffix accepted: %v", err)
	}
	if err := write(strings.Replace(valid, "type: _types.basics.integer.64", "family: integer", 1)); err == nil || !strings.Contains(err.Error(), "field family not found") {
		t.Fatalf("legacy family key accepted: %v", err)
	}
}

// loadMetaSchemas 加载 contracts/_meta 下除 _types 外的全部类型规范。
func loadMetaSchemas(t *testing.T) []*Schema {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "..", "contracts", "_meta")
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var out []*Schema
	for _, file := range files {
		base := filepath.Base(file)
		if base == "_types.yaml" || base == "_widgets.yaml" || base == "_styles.yaml" {
			continue
		}
		s, err := LoadSchema(file)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		t.Fatal("no meta schemas loaded")
	}
	return out
}

func walkMetaFields(fields []Field, fn func(Field)) {
	for _, f := range fields {
		fn(f)
		walkMetaFields(f.Fields, fn)
		walkMetaFields(f.ItemFields, fn)
	}
}

// TestMetaPatternsAreAnchored 防止正则退化成前缀匹配：字段与 key 的正则必须整体锚定。
func TestMetaPatternsAreAnchored(t *testing.T) {
	if violations := metaPatternViolations(loadMetaSchemas(t)); len(violations) > 0 {
		t.Fatalf("unanchored patterns: %v", violations)
	}
}

func TestMetaPatternsAreAnchoredRejectsPrefix(t *testing.T) {
	bad := &Schema{Contract: "x", Fields: []Field{
		{Name: "prefix", Pattern: `^prefix`},
		{Name: "key", KeyPatterns: []string{`^[a-z]+`}},
	}}
	violations := metaPatternViolations([]*Schema{bad})
	if len(violations) != 2 {
		t.Fatalf("want 2 violations, got %v", violations)
	}
}

func metaPatternViolations(schemas []*Schema) []string {
	var out []string
	for _, s := range schemas {
		walkMetaFields(s.Fields, func(f Field) {
			if f.Pattern != "" && (!strings.HasPrefix(f.Pattern, "^") || !strings.HasSuffix(f.Pattern, "$")) {
				out = append(out, fmt.Sprintf("%s.%s: pattern must be anchored: %q", s.Contract, f.Name, f.Pattern))
			}
			for _, p := range f.KeyPatterns {
				if !strings.HasPrefix(p, "^") || !strings.HasSuffix(p, "$") {
					out = append(out, fmt.Sprintf("%s.%s: key_pattern must be anchored: %q", s.Contract, f.Name, p))
				}
			}
		})
	}
	return out
}

// TestMetaGeneratedFieldsAreMarked 保证生成字段同时标记 generated/write，并在 description 说明来源。
func TestMetaGeneratedFieldsAreMarked(t *testing.T) {
	for _, s := range loadMetaSchemas(t) {
		walkMetaFields(s.Fields, func(f Field) {
			if f.Generated {
				if f.Write != "forbidden" {
					t.Errorf("%s.%s: generated field must set write: forbidden", s.Contract, f.Name)
				}
				if !strings.Contains(f.Description, "gen-") {
					t.Errorf("%s.%s: generated field description must name its generator (gen-*)", s.Contract, f.Name)
				}
			}
			if strings.Contains(f.Description, "gen-graph") && !f.Generated {
				t.Errorf("%s.%s: gen-graph field must set generated: true", s.Contract, f.Name)
			}
		})
	}
}

// TestMetaErrorPatternsCanonical 统一 plug.errors 引用的正则，避免前缀匹配吞掉空错误码。
func TestMetaErrorPatternsCanonical(t *testing.T) {
	const canonical = `^plug\.errors\.[a-z][a-z0-9_]*\.errors\.[A-Z][A-Za-z0-9]*$`
	for _, s := range loadMetaSchemas(t) {
		walkMetaFields(s.Fields, func(f Field) {
			if (f.Name == "errors" || f.Name == "on_violation") && f.Pattern != "" && f.Pattern != canonical {
				t.Errorf("%s.%s: error reference pattern must be %q, got %q", s.Contract, f.Name, canonical, f.Pattern)
			}
		})
	}
}

func TestViewRoutesPathPattern(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	s, _, err := LoadSchemaByType(root, "view.routes")
	if err != nil {
		t.Fatal(err)
	}
	clients, ok := FindField(s.Fields, "clients")
	if !ok || !clients.RootMap {
		t.Fatal("root_map clients field missing")
	}
	pagesField, ok := FindField(clients.Fields, "pages")
	if !ok {
		t.Fatal("clients.pages field missing")
	}
	path, ok := FindField(pagesField.ItemFields, "path")
	if !ok || path.Pattern == "" {
		t.Fatal("path pattern missing")
	}
	re := regexp.MustCompile(path.Pattern)
	for _, valid := range []string{"/", "/account", "/account/:id", "/account/:id/security"} {
		if !re.MatchString(valid) {
			t.Errorf("valid path rejected: %q", valid)
		}
	}
	for _, invalid := range []string{"", "//", "/account/", "/account//x", "/:"} {
		if re.MatchString(invalid) {
			t.Errorf("invalid path accepted: %q", invalid)
		}
	}
}

func TestLoadSchemaRejectsUnanchoredPattern(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/_meta/x.yaml")
	writeMeta(t, root, "x.yaml", `
id: meta.x
fields:
  - { name: id, type: _types.basics.string, pattern: '^x' }
`)
	if _, err := LoadSchema(path); err == nil || !strings.Contains(err.Error(), "anchored") {
		t.Fatalf("unanchored meta pattern accepted: %v", err)
	}
}

func TestLoadSchemaRejectsAllowedKey(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/_meta/x.yaml")
	writeMeta(t, root, "x.yaml", `
id: meta.x
fields:
  - { name: id, type: _types.basics.string, allowed: [a] }
`)
	if _, err := LoadSchema(path); err == nil || !strings.Contains(err.Error(), "allowed") {
		t.Fatalf("removed allowed key accepted: %v", err)
	}
}

func TestSharedTypesRejectUnanchoredPattern(t *testing.T) {
	dir := t.TempDir()
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(body), "pattern: '^[a-z][a-z0-9_]*$'", "pattern: '^[a-z][a-z0-9_]*'", 1)
	if bad == string(body) {
		t.Fatal("fixture pattern not found")
	}
	if err := os.WriteFile(filepath.Join(dir, "_types.yaml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSharedTypes(dir); err == nil || !strings.Contains(err.Error(), "anchored") {
		t.Fatalf("unanchored shared pattern accepted: %v", err)
	}
}

func TestSharedTypesRejectUnknownVariant(t *testing.T) {
	dir := t.TempDir()
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(body),
		"      64: { go: int64, pg: [ bigint, bigserial ], ts: number }",
		"      64: { go: int64, pg: [ bigint, bigserial ], ts: number }\n      128: { go: int64, pg: [ bigint ], ts: number }", 1)
	if bad == string(body) {
		t.Fatal("fixture integer types not found")
	}
	if err := os.WriteFile(filepath.Join(dir, "_types.yaml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSharedTypes(dir); err == nil || !strings.Contains(err.Error(), "unknown variant") {
		t.Fatalf("unknown variant accepted: %v", err)
	}
}

func TestLoadSharedTypesRequiresDataTypesTarget(t *testing.T) {
	root := t.TempDir()
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(body))
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err != nil {
		t.Fatalf("valid _types.yaml rejected: %v", err)
	}
	bad := strings.Replace(string(body), "  dir: \"data\"", "  dir: \"data/types\"", 1)
	writeMeta(t, root, "_types.yaml", bad)
	if _, err := LoadSharedTypes(filepath.Join(root, "contracts/_meta")); err == nil || !strings.Contains(err.Error(), "targets.dir must be data") {
		t.Fatalf("wrong targets.dir accepted: %v", err)
	}
}

func TestLoadSchemaResolvesNodeRef(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "view.pages.yaml", `
id: meta.view.pages
fields:
  - name: body
    type: _types.structures.list<_types.structures.object>
    node_ref: page_widget
nodes:
  page_widget:
    - { name: id, type: _types.basics.string, required: true }
    - name: widgets
      type: _types.structures.list<_types.structures.object>
      node_ref: page_widget
`)
	s, _, err := LoadSchemaByType(root, "view.pages")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Fields[0].NodeFields) != 2 || s.Fields[0].NodeFields[1].NodeRef != "page_widget" {
		t.Fatalf("node_ref was not resolved: %#v", s.Fields[0])
	}
}

func TestLoadSchemaRejectsUnknownNodeRef(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "view.pages.yaml", `
id: meta.view.pages
fields:
  - name: body
    type: _types.structures.list<_types.structures.object>
    node_ref: missing
`)
	if _, _, err := LoadSchemaByType(root, "view.pages"); err == nil || !strings.Contains(err.Error(), "unknown node_ref") {
		t.Fatalf("unknown node_ref must fail, got %v", err)
	}
}

func TestLoadSchemaRejectsUnboundedNodeCycle(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "view.pages.yaml", `
id: meta.view.pages
fields:
  - { name: id, type: _types.basics.string }
nodes:
  loop:
    - { name: child, type: _types.structures.object, required: true, node_ref: loop }
`)
	if _, _, err := LoadSchemaByType(root, "view.pages"); err == nil || !strings.Contains(err.Error(), "node_ref cycle") {
		t.Fatalf("unbounded required node cycle must fail, got %v", err)
	}
}

func TestLoadSchemaRejectsRequiredListCycle(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "view.pages.yaml", `
id: meta.view.pages
fields:
  - { name: id, type: _types.basics.string }
nodes:
  loop:
    - { name: children, type: "_types.structures.list<_types.structures.object>", required: true, min_items: 1, node_ref: loop }
`)
	if _, _, err := LoadSchemaByType(root, "view.pages"); err == nil || !strings.Contains(err.Error(), "node_ref cycle") {
		t.Fatalf("required recursive list must fail, got %v", err)
	}
}

func TestLoadSchemaAllowsOptionalListCycle(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "view.pages.yaml", `
id: meta.view.pages
fields:
  - { name: id, type: _types.basics.string }
nodes:
  tree:
    - { name: children, type: "_types.structures.list<_types.structures.object>", required: false, node_ref: tree }
`)
	if _, _, err := LoadSchemaByType(root, "view.pages"); err != nil {
		t.Fatalf("optional recursive list must be allowed, got %v", err)
	}
}

func TestLoadSchemaRejectsRequiredMapCycle(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "view.pages.yaml", `
id: meta.view.pages
fields:
  - { name: id, type: _types.basics.string }
nodes:
  loop:
    - { name: entries, type: "_types.structures.map<_types.structures.object>", required: true, min_items: 1, node_ref: loop }
`)
	if _, _, err := LoadSchemaByType(root, "view.pages"); err == nil || !strings.Contains(err.Error(), "node_ref cycle") {
		t.Fatalf("required recursive map must fail, got %v", err)
	}
}

func TestLoadSchemaRejectsRequiredArrayCycle(t *testing.T) {
	root := t.TempDir()
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeMeta(t, root, "_types.yaml", string(shared))
	writeMeta(t, root, "view.pages.yaml", `
id: meta.view.pages
fields:
  - { name: id, type: _types.basics.string }
nodes:
  loop:
    - { name: entries, type: "_types.structures.array<_types.structures.object>", required: true, len: 1, node_ref: loop }
`)
	if _, _, err := LoadSchemaByType(root, "view.pages"); err == nil || !strings.Contains(err.Error(), "node_ref cycle") {
		t.Fatalf("required recursive array must fail, got %v", err)
	}
}
