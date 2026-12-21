package check

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"go.yaml.in/yaml/v4"
)

const versionsTestContract = `id: platform.versions
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
toolchains:
  - { id: go, description: "Go 工具链", version: 1.27.0, manifests: [ apps/api/go.mod ] }
  - { id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/package.json ] }
  - { id: pnpm, description: "pnpm 工具链", version: 1.2.3, manifests: [ apps/web/package.json ] }
tools:
  - { id: docker, description: "容器引擎", version: "24.0", manifests: [ scripts/check-deploys.sh ] }
  - { id: docker_compose, description: "服务编排工具", version: 2.20.0, manifests: [ scripts/check-deploys.sh ] }
  - { id: nginx, description: "静态资源托管工具", version: "1.27", dockers: { nginx: 1.27-alpine }, manifests: [ deploys/web/Dockerfile ] }
services:
  - { id: postgres, description: "示例数据库引擎", version: "17", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }
third_parties:
  - { id: huawei_obs, description: "示例对象存储", provider: huawei_cloud, version: "3.0", manifests: [ contracts/data/storage.yaml ] }
specs:
  - { id: openapi, description: "HTTP 契约输出规范", version: 3.1.0 }
libraries:
  apps.api:
    - { id: lib, description: "示例 Go 库", source: "example.com/lib", version: v1.0.0, manifests: [ apps/api/go.mod ], forbidden: [ ] }
  apps.web:
    - { id: vue, description: "前端框架", source: "vue", version: ^3.5.0, manifests: [ apps/web/package.json ], forbidden: [ ] }
`

const versionsSharedContract = `id: platform.versions
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
toolchains:
  - { id: go, description: "Go 工具链", version: 1.27.0, manifests: [ apps/api/go.mod, scripts/cmd/go.mod ] }
  - { id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/package.json ] }
  - { id: pnpm, description: "pnpm 工具链", version: 1.2.3, manifests: [ apps/web/package.json ] }
tools:
  - { id: docker, description: "容器引擎", version: "24.0", manifests: [ scripts/check-deploys.sh ] }
  - { id: docker_compose, description: "服务编排工具", version: 2.20.0, manifests: [ scripts/check-deploys.sh ] }
  - { id: nginx, description: "静态资源托管工具", version: "1.27", dockers: { nginx: 1.27-alpine }, manifests: [ deploys/web/Dockerfile ] }
services:
  - { id: postgres, description: "示例数据库引擎", version: "17", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }
third_parties:
  - { id: huawei_obs, description: "示例对象存储", provider: huawei_cloud, version: "3.0", manifests: [ contracts/data/storage.yaml ] }
specs:
  - { id: openapi, description: "HTTP 契约输出规范", version: 3.1.0 }
libraries:
  apps.api:
    - { id: lib, description: "示例 Go 库", source: "example.com/lib", version: v1.0.0, manifests: [ apps/api/go.mod ], forbidden: [ ] }
  apps.web:
    - { id: vue, description: "前端框架", source: "vue", version: ^3.5.0, manifests: [ apps/web/package.json ], forbidden: [ ] }
`

const versionsComposeFixture = `services:
  postgres:
    image: postgres:17-alpine
`

const versionsStorageFixture = `id: data.storage
supported_engines: [ postgres ]
supported_cache_engines: [ ]
supported_object_engines: [ huawei_obs ]
`

func versionsFixture(t *testing.T, contract string) string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/versions.yaml", contract)
	writeCapFile(t, root, "contracts/data/storage.yaml", versionsStorageFixture)
	writeCapFile(t, root, "apps/api/go.mod", "module example.com/demo\n\ngo 1.27.0\n\nrequire example.com/lib v1.0.0\n")
	writeCapFile(t, root, "apps/web/package.json", `{
  "name": "demo",
  "packageManager": "pnpm@1.2.3",
  "engines": { "node": ">=26" },
  "dependencies": { "vue": "^3.5.0" }
}`)
	writeCapFile(t, root, "scripts/check-deploys.sh", "#!/usr/bin/env bash\n# docker compose helper\n")
	writeCapFile(t, root, "deploys/compose.yaml", versionsComposeFixture)
	writeCapFile(t, root, "deploys/web/Dockerfile", "FROM nginx:1.27-alpine\n")
	return root
}

func versionsSharedFixture(t *testing.T, contract string) string {
	t.Helper()
	root := versionsFixture(t, contract)
	writeCapFile(t, root, "scripts/cmd/go.mod", "module example.com/tools\n\ngo 1.27.0\n\nrequire example.com/lib v1.0.0\n")
	return root
}

// validateVersionsContract 用仓库里的 platform.versions 元规范校验夹具契约的
// 字段结构、字段顺序与文案引号规则；语义清单对账由 checkVersions 负责。
func validateVersionsContract(t *testing.T, contract string) []string {
	t.Helper()
	root := versionsFixture(t, contract)
	c := &Checker{root: repoRoot(t)}
	schema, err := c.loadSchemaByType("platform.versions")
	if err != nil {
		t.Fatal(err)
	}
	c.valueTypes = schema.ValueTypes
	rel := "contracts/platform/versions.yaml"
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c.validateDoc(doc, schema.Fields, rel)
	node, err := loadYAMLNode(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c.checkNodeOrder(node, schema.Fields, rel, "", orderRules{})
	c.checkProseQuotes(node, rel)
	return c.errs
}

func TestVersionsValidFixture(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	c := &Checker{root: root}
	c.checkVersions()
	if len(c.errs) != 0 {
		t.Fatalf("valid versions fixture reported: %v", c.errs)
	}
	if errs := validateVersionsContract(t, versionsTestContract); len(errs) != 0 {
		t.Fatalf("valid versions fixture failed schema validation: %v", errs)
	}
	withForbidden := strings.Replace(versionsTestContract,
		`manifests: [ apps/api/go.mod ], forbidden: [ ] }`,
		`manifests: [ apps/api/go.mod ], forbidden: [ { name: example.com/other, reason: "不采用该相似库" }, { name: example.com/third, reason: "维护成本更高" } ] }`, 1)
	if errs := validateVersionsContract(t, withForbidden); len(errs) != 0 {
		t.Fatalf("valid forbidden fixture rejected: %v", errs)
	}
}

func TestVersionsMetaFieldOrderAndLimits(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.versions")
	if err != nil {
		t.Fatal(err)
	}
	names := func(fields []Field) []string {
		out := make([]string, 0, len(fields))
		for _, f := range fields {
			out = append(out, f.Name)
		}
		return out
	}
	checkOrder := func(where string, fields []Field, want ...string) {
		t.Helper()
		got := names(fields)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s field order = %v, want %v", where, got, want)
		}
	}
	topWant := []string{"id", "summary", "schema_version", "stability", "do_not", "toolchains", "tools", "services", "third_parties", "specs", "libraries"}
	checkOrder("platform.versions", schema.Fields, topWant...)

	for _, tc := range []struct {
		field string
		order []string
	}{
		{"toolchains", []string{"id", "description", "version", "dockers", "manifests"}},
		{"tools", []string{"id", "description", "version", "dockers", "manifests"}},
		{"services", []string{"id", "description", "version", "dockers", "manifests"}},
		{"third_parties", []string{"id", "description", "provider", "version", "dockers", "manifests"}},
		{"specs", []string{"id", "description", "version"}},
	} {
		f, ok := contractspec.FindField(schema.Fields, tc.field)
		if !ok {
			t.Fatalf("meta missing %s", tc.field)
		}
		if !f.Required || f.UniqueKey != "id" {
			t.Fatalf("%s must be required with unique_key id: %+v", tc.field, f)
		}
		checkOrder(tc.field, f.ItemFields, tc.order...)
		desc, ok := contractspec.FindField(f.ItemFields, "description")
		if !ok {
			t.Fatalf("%s missing description", tc.field)
		}
		if n, ok := toInt(desc.MaxLen); !ok || n != 20 {
			t.Fatalf("%s.description max_len = %v, want 20", tc.field, desc.MaxLen)
		}
	}
	libs, ok := contractspec.FindField(schema.Fields, "libraries")
	if !ok {
		t.Fatal("meta missing libraries")
	}
	if got := normalizeTypeExpr(libs.Type); got != "map<list<object>>" {
		t.Fatalf("libraries type = %q, want map<list<object>>", libs.Type)
	}
	checkOrder("libraries", libs.ItemFields, "id", "description", "source", "version", "manifests", "forbidden")
	for _, old := range []string{"ecosystem", "name"} {
		if _, ok := contractspec.FindField(libs.ItemFields, old); ok {
			t.Fatalf("libraries item_fields still has legacy field %s", old)
		}
	}
	forbid, ok := contractspec.FindField(libs.ItemFields, "forbidden")
	if !ok || !forbid.Required {
		t.Fatalf("libraries.forbidden must be required: %+v", forbid)
	}
	if forbid.UniqueKey != "name" {
		t.Fatalf("libraries.forbidden unique_key = %q, want name", forbid.UniqueKey)
	}
	checkOrder("forbidden", forbid.ItemFields, "name", "reason")

	for _, typ := range []string{"toolchains", "tools"} {
		f, ok := contractspec.FindField(schema.Fields, typ)
		if !ok {
			t.Fatalf("meta missing %s", typ)
		}
		idField, ok := contractspec.FindField(f.ItemFields, "id")
		if !ok {
			t.Fatalf("%s missing id", typ)
		}
		if len(idField.Enum) != 0 {
			t.Fatalf("%s.id must not be constrained by enum: %v", typ, idField.Enum)
		}
	}
	// 新增类别不得保留旧结构字段，也不得允许未知顶层类别。
	for _, old := range []string{"datastores", "docker", "actions", "ci_actions", "protocols"} {
		if _, ok := contractspec.FindField(schema.Fields, old); ok {
			t.Fatalf("meta unexpectedly declares legacy/duplicate category %s", old)
		}
	}
}

func TestVersionsContractRejectsInvalidShape(t *testing.T) {
	longDesc := "长" + strings.Repeat("用", 20)
	tests := []struct {
		name string
		old  string
		new  string
		want []string
	}{
		{
			name: "description over 20 runes",
			old:  `description: "示例 Go 库"`,
			new:  `description: "` + longDesc + `"`,
			want: []string{"[schema.len]", "length 21 must be <= 20"},
		},
		{
			name: "unquoted description",
			old:  `description: "示例 Go 库"`,
			new:  `description: 示例 Go 库`,
			want: []string{"[schema.quote]", "description must be double-quoted"},
		},
		{
			name: "unquoted source",
			old:  `source: "example.com/lib"`,
			new:  `source: example.com/lib`,
			want: []string{"[schema.quote]", "source must be double-quoted"},
		},
		{
			name: "quoted manifest",
			old:  `manifests: [ apps/api/go.mod ]`,
			new:  `manifests: [ "apps/api/go.mod" ]`,
			want: []string{"[schema.quote]", "manifests items must not be quoted"},
		},
		{
			name: "numeric version must stay quoted",
			old:  `version: "26"`,
			new:  `version: 26`,
			want: []string{"[schema.type]", "must be string"},
		},
		{
			name: "missing forbidden",
			old:  `manifests: [ apps/api/go.mod ], forbidden: [ ] }`,
			new:  `manifests: [ apps/api/go.mod ] }`,
			want: []string{"[schema.required]", `missing required field "forbidden"`},
		},
		{
			name: "duplicate forbidden name",
			old:  `manifests: [ apps/api/go.mod ], forbidden: [ ] }`,
			new:  `manifests: [ apps/api/go.mod ], forbidden: [ { name: other, reason: "不采用该库" }, { name: other, reason: "另一个原因" } ] }`,
			want: []string{"[schema.unique]", `duplicate "other"`},
		},
		{
			name: "missing forbidden reason",
			old:  `manifests: [ apps/api/go.mod ], forbidden: [ ] }`,
			new:  `manifests: [ apps/api/go.mod ], forbidden: [ { name: other } ] }`,
			want: []string{"[schema.required]", `missing required field "reason"`},
		},
		{
			name: "legacy forbiddens field",
			old:  `forbidden: [ ] }`,
			new:  `forbiddens: [ ] }`,
			want: []string{"[schema.unknown-field]", `unknown field "forbiddens"`, "[schema.required]", `missing required field "forbidden"`},
		},
		{
			name: "legacy ecosystem field",
			old:  `source: "example.com/lib", version: v1.0.0`,
			new:  `ecosystem: go, source: "example.com/lib", version: v1.0.0`,
			want: []string{"[schema.unknown-field]", `unknown field "ecosystem"`},
		},
		{
			name: "legacy library name field",
			old:  `source: "example.com/lib"`,
			new:  `name: "example.com/lib"`,
			want: []string{"[schema.required]", `missing required field "source"`, "[schema.unknown-field]"},
		},
		{
			name: "bad group key",
			old:  "  apps.api:",
			new:  "  apps-api:",
			want: []string{"[schema.pattern]"},
		},
		{
			name: "missing tools category",
			old: `tools:
  - { id: docker, description: "容器引擎", version: "24.0", manifests: [ scripts/check-deploys.sh ] }
  - { id: docker_compose, description: "服务编排工具", version: 2.20.0, manifests: [ scripts/check-deploys.sh ] }
`,
			new:  "",
			want: []string{"[schema.required]", `missing required field "tools"`},
		},
		{
			name: "bad tool version",
			old:  `version: "24.0"`,
			new:  `version: "24"`,
			want: []string{"[schema.pattern]"},
		},
		{
			name: "service version range",
			old:  `version: "17"`,
			new:  `version: latest`,
			want: []string{"[schema.pattern]"},
		},
		{
			name: "legacy service kind field",
			old:  `version: "17"`,
			new:  `kind: database, version: "17"`,
			want: []string{"[schema.unknown-field]", `unknown field "kind"`},
		},
		{
			name: "duplicate service id",
			old:  `  - { id: postgres, description: "示例数据库引擎", version: "17", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }`,
			new: `  - { id: postgres, description: "示例数据库引擎", version: "17", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }
  - { id: postgres, description: "示例数据库引擎", version: "17", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }`,
			want: []string{"[schema.unique]", `duplicate "postgres"`},
		},
		{
			name: "non-3.1.0 spec version",
			old:  `version: 3.1.0`,
			new:  `version: 3.1.1`,
			want: []string{"[schema.pattern]"},
		},
		{
			name: "legacy datastores category",
			old:  `services:`,
			new: `datastores:
  - { id: postgres, description: "示例数据库引擎", version: "17", manifests: [ contracts/data/storage.yaml ] }
services:`,
			want: []string{"[schema.unknown-field]", `unknown field "datastores"`},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			contract := strings.Replace(versionsTestContract, tc.old, tc.new, 1)
			if contract == versionsTestContract {
				t.Fatalf("fixture replacement did not match %q", tc.old)
			}
			got := strings.Join(validateVersionsContract(t, contract), "\n")
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Fatalf("missing %q in:\n%s", want, got)
				}
			}
		})
	}
	if got := strings.Join(validateVersionsContract(t, versionsTestContract), "\n"); got != "" {
		t.Fatalf("valid fixture rejected: %s", got)
	}
}

func TestVersionsQuoteRules(t *testing.T) {
	check := func(body, rel string) string {
		t.Helper()
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
			t.Fatal(err)
		}
		c := &Checker{}
		c.checkProseQuotes(&doc, rel)
		return strings.Join(c.errs, "\n")
	}
	const versionsRel = "contracts/platform/versions.yaml"

	if got := check("description: 纯文本用途\n", versionsRel); !strings.Contains(got, "description must be double-quoted") {
		t.Fatalf("unquoted versions description should fail: %s", got)
	}
	if got := check("description: \"纯文本用途\"\n", versionsRel); got != "" {
		t.Fatalf("quoted versions description rejected: %s", got)
	}
	if got := check("reason: 不引入该库\n", versionsRel); !strings.Contains(got, "reason must be double-quoted") {
		t.Fatalf("unquoted versions reason should fail: %s", got)
	}
	if got := check("reason: \"不引入该库\"\n", versionsRel); got != "" {
		t.Fatalf("quoted versions reason rejected: %s", got)
	}
	if got := check("reason: 不引入该库\n", "contracts/platform/other.yaml"); !strings.Contains(got, "reason must be double-quoted") {
		t.Fatalf("non-versions reason must still require quotes: %s", got)
	}
	if got := check("source: example.com/lib\n", versionsRel); !strings.Contains(got, "source must be double-quoted") {
		t.Fatalf("unquoted versions source should fail: %s", got)
	}
	if got := check("source: \"example.com/lib\"\n", versionsRel); got != "" {
		t.Fatalf("quoted versions source rejected: %s", got)
	}
	if got := check("manifests: [ apps/api/go.mod ]\n", versionsRel); got != "" {
		t.Fatalf("unquoted versions manifest rejected: %s", got)
	}
	if got := check("manifests: [ \"apps/api/go.mod\" ]\n", versionsRel); !strings.Contains(got, "manifests items must not be quoted") {
		t.Fatalf("quoted versions manifest should fail: %s", got)
	}
	if got := check("summary: plain\n", versionsRel); !strings.Contains(got, "summary must be double-quoted") {
		t.Fatalf("versions top-level summary must still be quoted: %s", got)
	}
}

var yamlNumericScalarRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

func TestVersionsItemQuoteStyle(t *testing.T) {
	path := filepath.Join(repoRoot(t), "contracts/platform/versions.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	top := versionMappingNode(t, doc.Content[0], "versions")
	checkItem := func(item *yaml.Node, where string) {
		t.Helper()
		if item.Kind != yaml.MappingNode {
			t.Fatalf("%s: item must be mapping", where)
		}
		if item.Style != yaml.FlowStyle {
			t.Fatalf("%s: item must stay on one inline flow-style line", where)
		}
		for i := 0; i+1 < len(item.Content); i += 2 {
			key, value := item.Content[i].Value, item.Content[i+1]
			if key == "manifests" {
				if value.Kind != yaml.SequenceNode || len(value.Content) == 0 {
					t.Fatalf("%s.manifests: must be non-empty sequence", where)
				}
				for _, manifest := range value.Content {
					if manifest.Kind != yaml.ScalarNode || manifest.Tag != "!!str" || manifest.Style != 0 {
						t.Fatalf("%s.manifests: manifest %q must be an unquoted string", where, manifest.Value)
					}
				}
				continue
			}
			if key == "forbidden" {
				if value.Kind != yaml.SequenceNode {
					t.Fatalf("%s.forbidden: must be sequence", where)
				}
				if value.Style != yaml.FlowStyle {
					t.Fatalf("%s.forbidden: must stay inline flow style", where)
				}
				for _, forbidden := range value.Content {
					if forbidden.Kind != yaml.MappingNode {
						t.Fatalf("%s.forbidden: item must be mapping", where)
					}
					if forbidden.Style != yaml.FlowStyle {
						t.Fatalf("%s.forbidden: entry must stay inline flow style", where)
					}
					for j := 0; j+1 < len(forbidden.Content); j += 2 {
						fk, fv := forbidden.Content[j].Value, forbidden.Content[j+1]
						if fk != "name" && fk != "reason" {
							t.Fatalf("%s.forbidden: unexpected field %q", where, fk)
						}
						if fv.Kind != yaml.ScalarNode || fv.Tag != "!!str" {
							t.Fatalf("%s.forbidden.%s: must be a string scalar, got tag=%s style=%v", where, fk, fv.Tag, fv.Style)
						}
						if fk == "reason" {
							if fv.Style != yaml.DoubleQuotedStyle {
								t.Fatalf("%s.forbidden.reason must be double-quoted (value=%q)", where, fv.Value)
							}
							continue
						}
						scopedName := fk == "name" && strings.HasPrefix(fv.Value, "@")
						if scopedName {
							if fv.Style != yaml.DoubleQuotedStyle {
								t.Fatalf("%s.forbidden.name=%q: @scope name must be double-quoted", where, fv.Value)
							}
						} else if fv.Style != 0 {
							t.Fatalf("%s.forbidden.%s: must be unquoted, got style=%v value=%q", where, fk, fv.Style, fv.Value)
						}
					}
				}
				continue
			}
			if key == "dockers" {
				if value.Kind != yaml.MappingNode || value.Style != yaml.FlowStyle {
					t.Fatalf("%s.dockers: must be an inline flow mapping", where)
				}
				for j := 0; j+1 < len(value.Content); j += 2 {
					dk, dv := value.Content[j].Value, value.Content[j+1]
					if dv.Kind != yaml.ScalarNode || dv.Tag != "!!str" {
						t.Fatalf("%s.dockers.%s: must be a string scalar, got tag=%s style=%v", where, dk, dv.Tag, dv.Style)
					}
					if yamlNumericScalarRe.MatchString(dv.Value) && dv.Style != yaml.DoubleQuotedStyle {
						t.Fatalf("%s.dockers.%s=%q: numeric-looking value must stay double-quoted", where, dk, dv.Value)
					}
				}
				continue
			}
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
				t.Fatalf("%s.%s: must be a string scalar, got kind=%v tag=%s", where, key, value.Kind, value.Tag)
			}
			if key == "description" || key == "source" {
				if value.Style != yaml.DoubleQuotedStyle {
					t.Fatalf("%s.%s: must be double-quoted (value=%q)", where, key, value.Value)
				}
				continue
			}
			if yamlNumericScalarRe.MatchString(value.Value) {
				if value.Style != yaml.DoubleQuotedStyle {
					t.Fatalf("%s.%s=%q: numeric-looking value must stay double-quoted", where, key, value.Value)
				}
				continue
			}
			if value.Style != 0 {
				t.Fatalf("%s.%s: must be unquoted (style=%v value=%q)", where, key, value.Style, value.Value)
			}
		}
	}
	for _, field := range []string{"toolchains", "tools", "services", "third_parties", "specs"} {
		seq := top[field]
		if seq == nil || seq.Kind != yaml.SequenceNode {
			t.Fatalf("%s must be sequence", field)
		}
		for _, item := range seq.Content {
			checkItem(item, field+"[]")
		}
	}
	libs := top["libraries"]
	if libs == nil || libs.Kind != yaml.MappingNode {
		t.Fatal("libraries must be mapping")
	}
	for i := 0; i+1 < len(libs.Content); i += 2 {
		group, seq := libs.Content[i].Value, libs.Content[i+1]
		if seq.Kind != yaml.SequenceNode {
			t.Fatalf("libraries.%s must be sequence", group)
		}
		for _, item := range seq.Content {
			checkItem(item, "libraries."+group+"[]")
		}
	}
}

func versionMappingNode(t *testing.T, n *yaml.Node, where string) map[string]*yaml.Node {
	t.Helper()
	if n == nil || n.Kind != yaml.MappingNode {
		t.Fatalf("%s: must be mapping", where)
	}
	out := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		out[n.Content[i].Value] = n.Content[i+1]
	}
	return out
}

func TestVersionsToolchainMismatch(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "apps/api/go.mod", "module example.com/demo\n\ngo 1.26.0\n\nrequire example.com/lib v1.0.0\n")
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-toolchain]") || !strings.Contains(got, "declares go 1.26.0") {
		t.Fatalf("toolchain mismatch not reported: %v", c.errs)
	}
}

func TestVersionsNvmrcDiscovery(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "apps/web/.nvmrc", "26\n")
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-toolchain]") || !strings.Contains(got, "apps/web/.nvmrc is not listed") {
		t.Fatalf("unlisted nested .nvmrc not reported: %v", c.errs)
	}
	contract := strings.Replace(versionsTestContract, `id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/package.json ]`, `id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/.nvmrc, apps/web/package.json ]`, 1)
	writeCapFile(t, root, "contracts/platform/versions.yaml", contract)
	c = &Checker{root: root}
	c.checkVersions()
	for _, e := range c.errs {
		if strings.Contains(e, "[versions-toolchain]") {
			t.Fatalf("listed nested .nvmrc reported: %s", e)
		}
	}
}

func TestVersionsImageCoverage(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "deploys/web/Dockerfile", "FROM nginx:1.27-alpine\nFROM node:20-alpine AS build\n")
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-image]") || !strings.Contains(got, "node:20-alpine") {
		t.Fatalf("unregistered image not reported: %v", c.errs)
	}
	contract := strings.Replace(versionsTestContract,
		`  - { id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/package.json ] }`,
		`  - { id: node, description: "Node 工具链", version: "26", dockers: { node: 20-alpine }, manifests: [ apps/web/package.json ] }`, 1)
	writeCapFile(t, root, "contracts/platform/versions.yaml", contract)
	c.errs = nil
	c.checkVersions()
	if strings.Contains(strings.Join(c.errs, "\n"), "[versions-image]") {
		t.Fatalf("registered image still reported: %v", c.errs)
	}
}

func TestVersionsImageMustBePinned(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "deploys/web/Dockerfile", "FROM node\n")
	c := &Checker{root: root}
	c.checkVersions()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[versions-image]") || !strings.Contains(got, "has no explicit tag") {
		t.Fatalf("unpinned image not reported: %v", c.errs)
	}
}

func TestVersionsTools(t *testing.T) {
	t.Run("missing required tool", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`  - { id: docker_compose, description: "服务编排工具", version: 2.20.0, manifests: [ scripts/check-deploys.sh ] }
`, "", 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-tool]") || !strings.Contains(got, "missing required tool docker_compose") {
			t.Fatalf("missing tool not reported: %v", c.errs)
		}
	})
	t.Run("missing manifest", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`version: "24.0", manifests: [ scripts/check-deploys.sh ]`,
			`version: "24.0", manifests: [ scripts/missing.sh ]`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-tool]") || !strings.Contains(got, "scripts/missing.sh is not a readable file") {
			t.Fatalf("missing tool manifest not reported: %v", c.errs)
		}
	})
	t.Run("manifest is a directory", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`version: "24.0", manifests: [ scripts/check-deploys.sh ]`,
			`version: "24.0", manifests: [ scripts ]`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-tool]") || !strings.Contains(got, "scripts is not a readable file") {
			t.Fatalf("directory tool manifest not reported: %v", c.errs)
		}
	})
	t.Run("empty version", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`version: "24.0"`, `version: ""`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-tool]") || !strings.Contains(got, "has no version") {
			t.Fatalf("empty version not reported: %v", c.errs)
		}
	})
	t.Run("invalid version format", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`version: "24.0"`, `version: "v24"`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-tool]") || !strings.Contains(got, `must be a numeric dotted version`) {
			t.Fatalf("invalid tool version not reported: %v", c.errs)
		}
	})
}

func TestVersionsAdditionalToolIDs(t *testing.T) {
	extra := strings.Replace(versionsTestContract,
		`  - { id: pnpm, description: "pnpm 工具链", version: 1.2.3, manifests: [ apps/web/package.json ] }
`,
		`  - { id: pnpm, description: "pnpm 工具链", version: 1.2.3, manifests: [ apps/web/package.json ] }
  - { id: python, description: "Python 工具链", version: 3.12.0, manifests: [ tools/python-version.txt ] }
`, 1)
	extra = strings.Replace(extra,
		`  - { id: docker_compose, description: "服务编排工具", version: 2.20.0, manifests: [ scripts/check-deploys.sh ] }
`,
		`  - { id: docker_compose, description: "服务编排工具", version: 2.20.0, manifests: [ scripts/check-deploys.sh ] }
  - { id: git, description: "版本控制工具", version: 2.40.0, manifests: [ scripts/check-deploys.sh ] }
`, 1)
	if extra == versionsTestContract || strings.Count(extra, "id: git") != 1 || strings.Count(extra, "id: python") != 1 {
		t.Fatal("extra toolchain/tool fixture replacement did not match")
	}
	root := versionsFixture(t, extra)
	writeCapFile(t, root, "tools/python-version.txt", "3.12.0\n")
	c := &Checker{root: root}
	c.checkVersions()
	if len(c.errs) != 0 {
		t.Fatalf("additional toolchain/tool ids should be accepted: %v", c.errs)
	}
	if errs := validateVersionsContract(t, extra); len(errs) != 0 {
		t.Fatalf("additional toolchain/tool ids rejected by schema: %v", errs)
	}

	t.Run("unknown toolchain manifest must exist", func(t *testing.T) {
		contract := strings.Replace(extra, `manifests: [ tools/python-version.txt ]`, `manifests: [ tools/missing-version.txt ]`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-toolchain]") || !strings.Contains(got, "toolchain python manifest tools/missing-version.txt is not a readable file") {
			t.Fatalf("missing custom toolchain manifest not reported: %v", c.errs)
		}
	})
}

func TestVersionsToolchainDuplicatesAndNodeBoundary(t *testing.T) {
	t.Run("duplicate toolchain id", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`  - { id: go, description: "Go 工具链", version: 1.27.0, manifests: [ apps/api/go.mod ] }
`,
			`  - { id: go, description: "Go 工具链", version: 1.27.0, manifests: [ apps/api/go.mod ] }
  - { id: go, description: "Go 工具链重复项", version: 1.27.0, manifests: [ apps/api/go.mod ] }
`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-toolchain]") || !strings.Contains(got, "duplicate toolchain id go") {
			t.Fatalf("duplicate toolchain not reported: %v", c.errs)
		}
	})
	t.Run("node engines substring must be standalone version", func(t *testing.T) {
		root := versionsFixture(t, versionsTestContract)
		writeCapFile(t, root, "apps/web/package.json", `{
  "name": "demo",
  "packageManager": "pnpm@1.2.3",
  "engines": { "node": ">=126" },
  "dependencies": { "vue": "^3.5.0" }
}`)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-toolchain]") || !strings.Contains(got, `engines.node ">=126" does not declare node 26`) {
			t.Fatalf("engines substring false positive not rejected: %v", c.errs)
		}
	})
}

func TestNodeEngineDeclares(t *testing.T) {
	tests := []struct {
		nodeRange, version string
		want               bool
	}{
		{">=26", "26", true},
		{"^26.0.0", "26", true},
		{">=26.1", "26", true},
		{">=126", "26", false},
		{">=2.26", "26", false},
		{">=260", "26", false},
		{"", "26", false},
	}
	for _, tc := range tests {
		if got := nodeEngineDeclares(tc.nodeRange, tc.version); got != tc.want {
			t.Fatalf("nodeEngineDeclares(%q, %q) = %v; want %v", tc.nodeRange, tc.version, got, tc.want)
		}
	}
}

func TestServiceImageTagMatches(t *testing.T) {
	tests := []struct {
		version, tag string
		want         bool
	}{
		{"17", "17", true},
		{"17", "17-alpine", true},
		{"17", "17.2-alpine", true},
		{"17", "170-alpine", false},
		{"17", "17beta", false},
		{"17.2", "17.2-alpine", true},
		{"17.2", "17-alpine", false},
		{"8", "8-alpine", true},
		{"", "17-alpine", false},
	}
	for _, tc := range tests {
		if got := serviceImageTagMatches(tc.version, tc.tag); got != tc.want {
			t.Fatalf("serviceImageTagMatches(%q, %q) = %v; want %v", tc.version, tc.tag, got, tc.want)
		}
	}
}

func TestVersionsServices(t *testing.T) {
	t.Run("storage engine missing service", func(t *testing.T) {
		root := versionsFixture(t, versionsTestContract)
		writeCapFile(t, root, "contracts/data/storage.yaml", "supported_engines: [ postgres, mysql ]\nsupported_cache_engines: [ ]\n")
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-service]") || !strings.Contains(got, "data storage engine mysql is not registered") {
			t.Fatalf("unregistered storage engine not reported: %v", c.errs)
		}
	})
	t.Run("storage cache engine missing service", func(t *testing.T) {
		root := versionsFixture(t, versionsTestContract)
		writeCapFile(t, root, "contracts/data/storage.yaml", "supported_engines: [ postgres ]\nsupported_cache_engines: [ redis ]\n")
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-service]") || !strings.Contains(got, "data cache engine redis is not registered") {
			t.Fatalf("unregistered cache engine not reported: %v", c.errs)
		}
	})
	t.Run("image tag mismatch", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`postgres: 17-alpine`, `postgres: 16-alpine`, 1)
		root := versionsFixture(t, contract)
		writeCapFile(t, root, "deploys/compose.yaml", "services:\n  postgres:\n    image: postgres:16-alpine\n")
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-service]") || !strings.Contains(got, "does not match service postgres version 17") {
			t.Fatalf("service/image tag mismatch not reported: %v", c.errs)
		}
	})
	t.Run("manifest does not mention service", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }`,
			`dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml, README.md ] }`, 1)
		root := versionsFixture(t, contract)
		writeCapFile(t, root, "README.md", "no engine here\n")
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-service]") || !strings.Contains(got, "service postgres manifest README.md does not mention postgres") {
			t.Fatalf("manifest without service id not reported: %v", c.errs)
		}
	})
	t.Run("service outside storage allowed with manifests", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`  - { id: postgres, description: "示例数据库引擎", version: "17", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }`,
			`  - { id: postgres, description: "示例数据库引擎", version: "17", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }
  - { id: smtp, description: "外部邮件服务", version: "1", manifests: [ smtp.yaml ] }`, 1)
		root := versionsFixture(t, contract)
		writeCapFile(t, root, "smtp.yaml", "smtp endpoint\n")
		c := &Checker{root: root}
		c.checkVersions()
		if len(c.errs) != 0 {
			t.Fatalf("service outside data.storage should be allowed: %v", c.errs)
		}
	})
	t.Run("service without image", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`, dockers: { postgres: 17-alpine }`, "", 1)
		root := versionsFixture(t, contract)
		writeCapFile(t, root, "deploys/compose.yaml", "services: {}\n")
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "has no container image in its dockers") {
			t.Fatalf("service without image not reported: %v", c.errs)
		}
	})
}

func TestVersionsThirdParties(t *testing.T) {
	t.Run("object storage engine missing third party", func(t *testing.T) {
		root := versionsFixture(t, versionsTestContract)
		writeCapFile(t, root, "contracts/data/storage.yaml", "supported_engines: [ postgres ]\nsupported_cache_engines: [ ]\nsupported_object_engines: [ huawei_obs, minio ]\n")
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-third-party]") || !strings.Contains(got, "data object storage engine minio is not registered") {
			t.Fatalf("unregistered object storage engine not reported: %v", c.errs)
		}
	})
	t.Run("duplicate third party", func(t *testing.T) {
		const line = `  - { id: huawei_obs, description: "示例对象存储", provider: huawei_cloud, version: "3.0", manifests: [ contracts/data/storage.yaml ] }`
		contract := strings.Replace(versionsTestContract, line, line+"\n"+line, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-third-party]") || !strings.Contains(got, "duplicate third-party id huawei_obs") {
			t.Fatalf("duplicate third-party not reported: %v", c.errs)
		}
	})
	t.Run("third party manifest does not mention id", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`manifests: [ contracts/data/storage.yaml ] }`,
			`manifests: [ contracts/data/storage.yaml, README.md ] }`, 1)
		root := versionsFixture(t, contract)
		writeCapFile(t, root, "README.md", "no integration here\n")
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-third-party]") || !strings.Contains(got, "third-party huawei_obs manifest README.md does not mention huawei_obs") {
			t.Fatalf("manifest without third-party id not reported: %v", c.errs)
		}
	})
	t.Run("third party must not also be a service", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			"services:\n  - { id: postgres, description: \"示例数据库引擎\", version: \"17\", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }",
			"services:\n  - { id: postgres, description: \"示例数据库引擎\", version: \"17\", dockers: { postgres: 17-alpine }, manifests: [ contracts/data/storage.yaml, deploys/compose.yaml ] }\n  - { id: sentry, description: \"示例监控服务\", version: \"7\", manifests: [ contracts/platform/versions.yaml ] }", 1)
		contract = strings.Replace(contract, "third_parties:\n", "third_parties:\n  - { id: sentry, description: \"示例监控\", provider: sentry, version: \"7\", manifests: [ contracts/platform/versions.yaml ] }\n", 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-third-party]") || !strings.Contains(got, "third-party sentry must not also be registered in services") {
			t.Fatalf("third-party registered as service not reported: %v", c.errs)
		}
	})
	t.Run("third party version format", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract, `version: "3.0"`, `version: "latest"`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		if !strings.Contains(got, "[versions-third-party]") || !strings.Contains(got, "must be a numeric version") {
			t.Fatalf("non-numeric third-party version not reported: %v", c.errs)
		}
	})
}

func TestVersionsSpecs(t *testing.T) {
	t.Run("missing openapi spec", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`specs:
  - { id: openapi, description: "HTTP 契约输出规范", version: 3.1.0 }
`, "", 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-spec]") || !strings.Contains(got, "specs missing required spec openapi") {
			t.Fatalf("missing openapi spec not reported: %v", c.errs)
		}
	})
	t.Run("wrong openapi line", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`version: 3.1.0`, `version: 3.1.1`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-spec]") || !strings.Contains(got, "must be 3.1.0") {
			t.Fatalf("wrong openapi version not reported: %v", c.errs)
		}
	})
	t.Run("unknown spec", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`specs:
  - { id: openapi, description: "HTTP 契约输出规范", version: 3.1.0 }`,
			`specs:
  - { id: openapi, description: "HTTP 契约输出规范", version: 3.1.0 }
  - { id: graphql, description: "未消费的规范", version: 3.1.0 }`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "unknown spec graphql") {
			t.Fatalf("unknown spec not reported: %v", c.errs)
		}
	})
}

func TestVersionsLibraryMismatchAndMissing(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "apps/web/package.json", `{
  "name": "demo",
  "packageManager": "pnpm@1.2.3",
  "engines": { "node": ">=26" },
  "dependencies": { "vue": "^3.4.0", "evil": "1.0.0" }
}`)
	c := &Checker{root: root}
	c.checkVersions()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[versions-library]", "vue in apps/web/package.json is ^3.4.0, matrix says ^3.5.0",
		"declares evil 1.0.0 but platform.versions.libraries.apps.web has no matching row",
		"libraries.apps.web 增加条目（source=evil version=1.0.0 manifests 含 apps/web/package.json",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestVersionsLibraryGroups(t *testing.T) {
	root := versionsSharedFixture(t, versionsSharedContract)
	c := &Checker{root: root}
	c.checkVersions()
	if len(c.errs) != 0 {
		t.Fatalf("scripts manifests must be outside the apps-only libraries matrix: %v", c.errs)
	}

	t.Run("non-apps group rejected", func(t *testing.T) {
		contract := versionsTestContract + `  scripts.cmd:
    - { id: lib, description: "示例 Go 库", source: "example.com/lib", version: v1.0.0, manifests: [ scripts/cmd/go.mod ], forbidden: [ ] }
`
		root := versionsSharedFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "libraries may only declare apps.<app> groups, got scripts.cmd") {
			t.Fatalf("non-apps libraries group not rejected:\n%s", got)
		}
	})

	t.Run("manifest outside group", func(t *testing.T) {
		contract := strings.Replace(versionsTestContract,
			`source: "example.com/lib", version: v1.0.0, manifests: [ apps/api/go.mod ]`,
			`source: "example.com/lib", version: v1.0.0, manifests: [ apps/api/go.mod, apps/web/package.json ]`, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		got := strings.Join(c.errs, "\n")
		want := "library example.com/lib manifest apps/web/package.json belongs to group apps.web, not apps.api"
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	})

	t.Run("duplicate library id in group", func(t *testing.T) {
		row := `    - { id: lib, description: "示例 Go 库", source: "example.com/lib", version: v1.0.0, manifests: [ apps/api/go.mod ], forbidden: [ ] }`
		contract := strings.Replace(versionsTestContract, row, row+"\n"+row, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "libraries.apps.api duplicate library id lib") {
			t.Fatalf("duplicate library id not reported:\n%s", got)
		}
	})

	t.Run("missing group", func(t *testing.T) {
		webGroup := "  apps.web:\n    - { id: vue, description: \"前端框架\", source: \"vue\", version: ^3.5.0, manifests: [ apps/web/package.json ], forbidden: [ ] }\n"
		contract := strings.Replace(versionsTestContract, webGroup, "", 1)
		if contract == versionsTestContract {
			t.Fatal("web group replacement did not match")
		}
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "libraries missing group apps.web") {
			t.Fatalf("missing libraries group not reported:\n%s", got)
		}
	})

	t.Run("unknown group", func(t *testing.T) {
		row := `    - { id: vue, description: "前端框架", source: "vue", version: ^3.5.0, manifests: [ apps/web/package.json ], forbidden: [ ] }`
		contract := strings.Replace(versionsTestContract, row, row+"\n  apps.bin:\n"+row, 1)
		root := versionsFixture(t, contract)
		c := &Checker{root: root}
		c.checkVersions()
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "libraries has group apps.bin but no go.mod/package.json lives under apps/bin") {
			t.Fatalf("unknown libraries group not reported:\n%s", got)
		}
	})

	t.Run("empty package does not require empty group", func(t *testing.T) {
		root := versionsFixture(t, versionsTestContract)
		writeCapFile(t, root, "tools/empty/package.json", `{"name":"empty","private":true}`)
		c := &Checker{root: root}
		c.checkVersions()
		if len(c.errs) != 0 {
			t.Fatalf("dependency-free package should not require a libraries group: %v", c.errs)
		}
	})

	t.Run("root manifest is outside apps-only libraries scope", func(t *testing.T) {
		root := versionsSharedFixture(t, versionsSharedContract)
		c := &Checker{root: root}
		c.checkVersions()
		if len(c.errs) != 0 {
			t.Fatalf("non-apps manifest must not be checked as a libraries group: %v", c.errs)
		}
	})
}

func TestVersionsContractOnRepo(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkVersions()
	for _, e := range c.errs {
		if strings.Contains(e, "[versions-") {
			t.Fatalf("platform.versions failed: %s", e)
		}
	}
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/versions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	parties := map[string]string{}
	for _, raw := range asList(doc["third_parties"]) {
		item, _ := asMap(raw)
		parties[stringValue(item["id"])] = stringValue(item["provider"])
	}
	for id, provider := range map[string]string{
		"huawei_sms": "huawei_cloud",
		"sentry":     "sentry",
		"huawei_obs": "huawei_cloud",
	} {
		if parties[id] != provider {
			t.Fatalf("platform.versions.third_parties.%s provider = %q, want %q", id, parties[id], provider)
		}
	}
}

func TestVersionsReportOnRepo(t *testing.T) {
	report, hints := VersionReport(repoRoot(t))
	if len(hints) != 0 {
		t.Fatalf("versions report found drift on repo: %v", hints)
	}
	for _, want := range []string{
		"全仓外部版本矩阵", "工具链: go 1.27.0 · node 26 · pnpm 12.18.0",
		"工具: docker >=24.0 · docker_compose >=2.20.0 · nginx >=1.27",
		"镜像:", "postgres:17-alpine", "redis:8-alpine",
		"服务引擎: postgres 17 · redis 8",
		"第三方服务: sentry 7 · huawei_sms 1 · huawei_obs 3.0",
		"契约规范: openapi 3.1.0",
		"依赖库: 25 行（apps.api 9 / apps.web 16）",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("versions report missing %q:\n%s", want, report)
		}
	}
}

func TestVersionsReportGivesActionableHints(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "apps/web/package.json", `{
  "name": "demo",
  "packageManager": "pnpm@1.2.3",
  "engines": { "node": ">=26" },
  "dependencies": { "vue": "^3.4.0", "evil": "2.0.0" }
}`)
	_, hints := VersionReport(root)
	got := strings.Join(hints, "\n")
	for _, want := range []string{
		"[versions-library]",
		"升级时同步该行 version 或回退 manifest",
		"libraries.apps.web 增加条目（source=evil version=2.0.0 manifests 含 apps/web/package.json",
		"并补齐 id、description 与 forbidden",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing actionable hint %q in:\n%s", want, got)
		}
	}
}

func TestVersionsToolsOnRepo(t *testing.T) {
	tools, err := LoadVersionTools(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, tool := range tools {
		got[tool.ID] = tool.Version
	}
	if got["docker"] == "" || got["docker_compose"] == "" {
		t.Fatalf("tools = %v, want docker and docker_compose", got)
	}
	if _, ok := got["nginx"]; ok {
		t.Fatalf("container-only tools with dockers must be excluded from host CLI checks: %v", got)
	}
	script, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts/check-deploys.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "versions_report -root \"$ROOT\" -check-tools") {
		t.Fatalf("check-deploys.sh does not enforce platform.versions.tools minimums")
	}
}

func TestVersionsDockersMetaAndData(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.versions")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := contractspec.FindField(schema.Fields, "images"); ok {
		t.Fatal("platform.versions still declares top-level images")
	}
	for _, kind := range []string{"toolchains", "tools", "services", "third_parties"} {
		field, ok := contractspec.FindField(schema.Fields, kind)
		if !ok {
			t.Fatalf("missing %s", kind)
		}
		dockers, ok := contractspec.FindField(field.ItemFields, "dockers")
		if !ok || dockers.Required {
			t.Fatalf("%s.dockers must exist and be optional: %+v", kind, dockers)
		}
		if dockers.Type != "_types.structures.map<_types.basics.string, _types.basics.string>" {
			t.Fatalf("%s.dockers type = %q, want map<string,string>", kind, dockers.Type)
		}
	}
	root := repoRoot(t)
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/versions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dockers := versionsDockers(doc)
	refs := map[string]bool{}
	for _, d := range dockers {
		refs[d.ID+":"+d.Version] = true
	}
	for _, want := range []string{"golang:1.27-alpine", "gcr.io/distroless/static-debian12:nonroot", "node:26-alpine", "nginx:1.27-alpine", "postgres:17-alpine", "redis:8-alpine"} {
		if !refs[want] {
			t.Fatalf("dockers missing %s: %v", want, refs)
		}
	}
	seenNginx := false
	for _, raw := range asList(doc["tools"]) {
		item, _ := asMap(raw)
		if stringValue(item["id"]) == "nginx" {
			seenNginx = true
			if d, _ := asMap(item["dockers"]); stringValue(d["nginx"]) != "1.27-alpine" {
				t.Fatalf("nginx tool dockers = %v", item["dockers"])
			}
		}
	}
	if !seenNginx {
		t.Fatal("nginx must be registered in platform.versions.tools")
	}
}

func TestVersionsDockerMustBeReferenced(t *testing.T) {
	contract := strings.Replace(versionsTestContract,
		`  - { id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/package.json ] }`,
		`  - { id: node, description: "Node 工具链", version: "26", dockers: { node: 26-alpine }, manifests: [ apps/web/package.json ] }`, 1)
	root := versionsFixture(t, contract)
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-image]") || !strings.Contains(got, "is not referenced by any Dockerfile") {
		t.Fatalf("unused dockers entry not reported: %v", c.errs)
	}
}

func TestVersionsDockersEmptyTagRejected(t *testing.T) {
	contract := strings.Replace(versionsTestContract,
		`  - { id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/package.json ] }`,
		`  - { id: node, description: "Node 工具链", version: "26", dockers: { node: "" }, manifests: [ apps/web/package.json ] }`, 1)
	root := versionsFixture(t, contract)
	c := &Checker{root: root}
	c.checkVersions()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[versions-image]") || !strings.Contains(got, "requires a non-empty tag") {
		t.Fatalf("empty dockers tag not reported: %v", c.errs)
	}
}

func TestVersionsDockersSchemaKeyAndMinItems(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.versions")
	if err != nil {
		t.Fatal(err)
	}
	toolchains, _ := contractspec.FindField(schema.Fields, "toolchains")
	dockers, ok := contractspec.FindField(toolchains.ItemFields, "dockers")
	if !ok {
		t.Fatal("toolchains.dockers missing")
	}
	newChecker := func() *Checker {
		return &Checker{valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	}
	c := newChecker()
	c.validateValue(map[string]any{"localhost:5000/nginx": "1.27-alpine"}, dockers, "toolchains.dockers")
	if len(c.errs) != 0 {
		t.Fatalf("registry-port image id rejected: %v", c.errs)
	}
	c = newChecker()
	c.validateValue(map[string]any{}, dockers, "toolchains.dockers")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.range]") {
		t.Fatalf("empty dockers map accepted: %v", c.errs)
	}
}

func TestVersionsMetaDockersStaysSingleLineFlow(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "contracts/_meta/platform.versions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.Contains(line, "name: dockers") {
			continue
		}
		count++
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "- {") || !strings.Contains(line, "type: '_types.structures.map<_types.basics.string, _types.basics.string>'") {
			t.Fatalf("dockers meta field must stay on a single flow-mapping line with quoted map type: %q", line)
		}
	}
	if count != 4 {
		t.Fatalf("dockers meta fields = %d, want 4", count)
	}
}

func TestVersionsDockersSchemaOwnedErrorsNotDuplicated(t *testing.T) {
	baseLine := `  - { id: node, description: "Node 工具链", version: "26", manifests: [ apps/web/package.json ] }`
	for _, tc := range []struct {
		name, newLine, wantSchema string
	}{
		{"empty key", `  - { id: node, description: "Node 工具链", version: "26", dockers: { '': 26-alpine }, manifests: [ apps/web/package.json ] }`, "[schema.non-empty]"},
		{"non-string tag", `  - { id: node, description: "Node 工具链", version: "26", dockers: { node: 26 }, manifests: [ apps/web/package.json ] }`, "[schema.type]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contract := strings.Replace(versionsTestContract, baseLine, tc.newLine, 1)
			if contract == versionsTestContract {
				t.Fatal("fixture replacement did not match")
			}
			if got := strings.Join(validateVersionsContract(t, contract), "\n"); !strings.Contains(got, tc.wantSchema) {
				t.Fatalf("missing %s in schema errors: %s", tc.wantSchema, got)
			}
			root := versionsFixture(t, contract)
			c := &Checker{root: root}
			c.checkVersions()
			if got := strings.Join(c.errs, "\n"); strings.Contains(got, "[versions-image]") {
				t.Fatalf("schema-owned dockers error duplicated by versions-image: %v", c.errs)
			}
		})
	}
}
