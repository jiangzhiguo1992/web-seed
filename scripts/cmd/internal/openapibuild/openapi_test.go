package openapibuild

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/spectest"
	"gopkg.in/yaml.v3"
)

func TestGeneratedOpenAPISeparatesSourceVocabulary(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		var doc any
		if err := yaml.Unmarshal(body, &doc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if key, found := forbiddenSourceKey(doc); found {
			t.Fatalf("%s contains source-only key/value %q", name, key)
		}
	}
}

func TestLoadTableColumnsResolvesContractRefs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/data/tables")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"_base.yaml": `id: data.tables.base
columns:
  - { id: id, type: _types.basics.integer.64, nullable: false, primary_key: true }
`,
		"source.yaml": `id: data.tables.source
columns:
  - { id: code, type: _types.basics.string, nullable: false, max_len: 16, pattern: "^[a-z]+$" }
`,
		"ref.yaml": `id: data.tables.ref
columns:
  - { id: copy_code, type: data.tables.source.columns.code, nullable: true }
  - { id: base_id, type: data.tables.base.columns.id, nullable: false }
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	columns, err := loadTableColumns(root)
	if err != nil {
		t.Fatal(err)
	}
	copyCode := columns["data.tables.ref.columns.copy_code"]
	if copyCode.typ != "_types.basics.string" || copyCode.params["max_len"] != 16 || copyCode.params["pattern"] != "^[a-z]+$" {
		t.Fatalf("source ref = %+v", copyCode)
	}
	baseID := columns["data.tables.ref.columns.base_id"]
	if baseID.typ != "_types.basics.integer.64" {
		t.Fatalf("base ref = %+v", baseID)
	}
}

func TestTypeSchemaContainers(t *testing.T) {
	set := typeSchema("_types.structures.set<_types.basics.string>", nil, nil)
	if set["type"] != "array" || set["uniqueItems"] != true {
		t.Fatalf("set schema = %#v", set)
	}
	mapping := typeSchema("_types.structures.map<_types.basics.string, _types.basics.integer.32>", nil, nil)
	if mapping["type"] != "object" {
		t.Fatalf("map schema = %#v", mapping)
	}
	values := asMap(mapping["additionalProperties"])
	if values["type"] != "integer" {
		t.Fatalf("map value schema = %#v", values)
	}
}

func TestScalarSchemaPolymorphicTypes(t *testing.T) {
	bit := scalarSchema("_types.basics.bit", nil)
	if bit["type"] != "integer" {
		t.Fatalf("bit schema = %#v, want integer", bit)
	}
	anyValue := scalarSchema("_types.basics.any", nil)
	if len(anyValue) != 0 {
		t.Fatalf("any schema = %#v, want unconstrained", anyValue)
	}
}

func TestEntitySchemaInheritsColumnParams(t *testing.T) {
	columns := map[string]columnMeta{
		"data.tables.x.columns.name": {
			typ:    "_types.basics.string",
			params: map[string]any{"min_len": 1, "max_len": 255, "pattern": "^[a-z]+$"},
		},
	}
	fields := []any{map[string]any{"id": "Name", "source": map[string]any{"column": "data.tables.x.columns.name"}}}
	schema := entitySchema(fields, nil, columns, nil)
	props, _ := schema["properties"].(map[string]any)
	name, _ := props["name"].(map[string]any)
	if name["minLength"] != 1 || name["maxLength"] != 255 || name["pattern"] != "^[a-z]+$" {
		t.Fatalf("column params not projected: %#v", name)
	}
}

func TestEntitySchemaExcludesInheritedSecretColumns(t *testing.T) {
	columns := map[string]columnMeta{
		"data.tables.x.columns.secret_value": {typ: "_types.basics.string", sensitivity: "secret"},
		"data.tables.x.columns.public_value": {typ: "_types.basics.string"},
	}
	fields := []any{
		map[string]any{"id": "SecretValue", "source": map[string]any{"column": "data.tables.x.columns.secret_value"}},
		map[string]any{"id": "PublicValue", "source": map[string]any{"column": "data.tables.x.columns.public_value"}},
	}
	schema := entitySchema(fields, nil, columns, nil)
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props["secret_value"]; ok {
		t.Fatalf("inherited secret column leaked into schema: %#v", props)
	}
	if _, ok := props["public_value"]; !ok {
		t.Fatalf("public column missing: %#v", props)
	}
}

func TestResolveColumnMetaRefs(t *testing.T) {
	columns := map[string]columnMeta{
		"data.tables.sample.columns.id":      {typ: "_types.basics.integer.64", params: map[string]any{"max_len": 10, "default": 5}},
		"data.tables.sample.columns.copy_id": {typ: "data.tables.sample.columns.id", nullable: true, params: map[string]any{"default": 7}},
	}
	if err := resolveColumnMetaRefs(columns); err != nil {
		t.Fatal(err)
	}
	got := columns["data.tables.sample.columns.copy_id"]
	if got.typ != "_types.basics.integer.64" || !got.nullable {
		t.Fatalf("resolved column meta = %+v", got)
	}
	if got.params["max_len"] != 10 || got.params["default"] != 7 {
		t.Fatalf("resolved params = %#v", got.params)
	}

	cycle := map[string]columnMeta{
		"data.tables.cycle.columns.a": {typ: "data.tables.cycle.columns.b"},
		"data.tables.cycle.columns.b": {typ: "data.tables.cycle.columns.a"},
	}
	if err := resolveColumnMetaRefs(cycle); err == nil || !strings.Contains(err.Error(), "cyclic column ref") {
		t.Fatalf("cycle must be rejected, got %v", err)
	}
}

func forbiddenSourceKey(v any) (string, bool) {
	switch value := v.(type) {
	case map[string]any:
		for key, child := range value {
			if (strings.HasPrefix(key, "x-") && key != "x-error-codes" && key != "x-response-msg") || key == "source" || key == "contract" {
				return key, true
			}
			if found, ok := forbiddenSourceKey(child); ok {
				return found, true
			}
		}
	case []any:
		for _, child := range value {
			if found, ok := forbiddenSourceKey(child); ok {
				return found, true
			}
		}
	case string:
		if strings.Contains(value, "_types.") {
			return value, true
		}
	}
	return "", false
}

func TestBaseCommonErrorsAreLoaded(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/platform/errors/_base.yaml", `id: platform.errors.base
summary: "x"
schema_version: 1
stability: draft
do_not: []
errors:
  - id: COMMON_BAD_REQUEST
    kind: wire
    i18n: platform.i18n.base.bad_request
    used_by: [ ]
`)
	writeFixture(t, root, "contracts/platform/i18n/_base.yaml", `id: platform.i18n.base
summary: "x"
schema_version: 1
stability: draft
do_not: []
default_locale: zh-CN
locales: [ zh-CN ]
fallback: zh-CN
formats: []
strings:
  - id: bad_request
    texts:
      - { locale: zh-CN, text: "bad" }
`)
	writeHTTPPolicyFixture(t, root, `envelope: { success_code: 0 }
error_codes:
  code_mapping_rules:
    "400": { when: "bad", response: BadRequest }
  code_biz_ranges:
    base: { min: 1000, max: 1999 }
  codes:
    platform.errors.base.COMMON_BAD_REQUEST: { biz_code: 1001, status: 400 }
  wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
`)
	policy, err := openapispec.LoadHTTPPolicy(root)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := i18nusage.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	common, err := loadCommonErrors(root, policy, catalog)
	if err != nil {
		t.Fatal(err)
	}
	items := common[400]
	if len(items) != 1 || errorItemID(items[0]) != "platform.errors.base.COMMON_BAD_REQUEST" {
		t.Fatalf("base common errors = %+v", common)
	}
	infos, err := loadErrorInfo(root, policy, catalog)
	if err != nil {
		t.Fatal(err)
	}
	if info := infos["platform.errors.base.COMMON_BAD_REQUEST"]; info.BizCode != 1001 || info.Message != "bad" {
		t.Fatalf("base error info = %+v", info)
	}
}

func writeFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	if strings.Contains(rel, "contracts/capabilities/protocols/http/") {
		body = normalizeHTTPFixture(t, root, body)
	}
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// normalizeHTTPFixture 按 operation 生成路由注册表。
func normalizeHTTPFixture(t *testing.T, root, body string) string {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("fixture yaml: %v", err)
	}
	paths, _ := doc["paths"].(map[string]any)
	routePath := filepath.Join(root, "contracts/capabilities/http_route.yaml")
	routeDoc := map[string]any{}
	if b, err := os.ReadFile(routePath); err == nil {
		if err := yaml.Unmarshal(b, &routeDoc); err != nil {
			t.Fatalf("route fixture: %v", err)
		}
	}
	routes, _ := routeDoc["paths"].(map[string]any)
	if routes == nil {
		routes = map[string]any{}
	}
	for client, rawVersions := range paths {
		clientRoutes, _ := routes[client].(map[string]any)
		if clientRoutes == nil {
			clientRoutes = map[string]any{}
			routes[client] = clientRoutes
		}
		for version, rawBusinesses := range rawVersions.(map[string]any) {
			versionRoutes, _ := clientRoutes[version].(map[string]any)
			if versionRoutes == nil {
				versionRoutes = map[string]any{}
				clientRoutes[version] = versionRoutes
			}
			for business, rawMethods := range rawBusinesses.(map[string]any) {
				methods, _ := versionRoutes[business].(map[string]any)
				if methods == nil {
					methods = map[string]any{}
					versionRoutes[business] = methods
				}
				for method := range rawMethods.(map[string]any) {
					if _, ok := methods[method]; ok {
						continue
					}
					methods[method] = map[string]any{"auth": "None", "permissions": []any{}}
				}
			}
		}
	}
	if _, ok := routeDoc["id"]; !ok {
		routeDoc = map[string]any{
			"id": "cap.http_route", "summary": "x", "schema_version": 1,
			"stability": "draft", "do_not": []any{"x"},
		}
	}
	routeDoc["paths"] = routes

	b, err := yaml.Marshal(routeDoc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(routePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(routePath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rawVersions := range paths {
		versions, _ := rawVersions.(map[string]any)
		for _, rawBusinesses := range versions {
			businesses, _ := rawBusinesses.(map[string]any)
			for _, rawMethods := range businesses {
				methods, _ := rawMethods.(map[string]any)
				for _, rawOp := range methods {
					op, _ := rawOp.(map[string]any)
					if op == nil {
						continue
					}
					response, _ := op["response"].(map[string]any)
					for status, rawResp := range response {
						if _, ok := rawResp.([]any); ok {
							continue
						}
						resp, _ := rawResp.(map[string]any)
						if resp == nil {
							continue
						}
						code := 0
						fmt.Sscanf(status, "%d", &code)
						if code < 200 || code >= 300 {
							if _, ok := resp["code"]; !ok {
								resp["code"] = 1
							}
						} else {
							resp["code"] = 0
						}
						if msg, _ := resp["msg"].(string); !strings.HasPrefix(msg, "platform.i18n.") {
							resp["msg"] = "platform.i18n.base.ok"
						}
						response[status] = []any{resp}
					}
				}
			}
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func writeHTTPPolicyFixture(t *testing.T, root, body string) {
	t.Helper()
	spectest.WriteHTTPPolicy(body, func(rel, content string) {
		writeFixture(t, root, rel, content)
	})
}

func writeTypes(t *testing.T, root string) {
	t.Helper()
	writeFixture(t, root, "contracts/data/types.yaml", `id: _types
summary: "test"
schema_version: 1
stability: draft
do_not: ["test"]
customs: {}
`)
	shared, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "contracts/_meta/_types.yaml", string(shared))

	writeFixture(t, root, "contracts/platform/i18n/_base.yaml", `id: platform.i18n.base
summary: "test"
schema_version: 1
stability: draft
do_not: ["test"]
default_locale: zh-CN
locales: [ zh-CN ]
fallback: zh-CN
formats: []
`)
	writeFixture(t, root, "contracts/platform/i18n/x.yaml", `id: platform.i18n.x
summary: "test"
schema_version: 1
stability: draft
do_not: ["test"]
strings:
  - id: x
    texts:
      - { locale: zh-CN, text: "conflict" }
    used_by:
      - { id: platform.errors.x, count: 1 }
`)
	writeFixture(t, root, "contracts/platform/i18n/account.yaml", `id: platform.i18n.account
summary: "test"
schema_version: 1
stability: draft
do_not: ["test"]
strings:
  - id: number_taken
    texts:
      - { locale: zh-CN, text: "taken" }
    used_by:
      - { id: platform.errors.account, count: 1 }
`)
	writeFixture(t, root, "contracts/platform/i18n/common.yaml", `id: platform.i18n.common
summary: "test"
schema_version: 1
stability: draft
do_not: ["test"]
strings:
  - id: internal
    texts:
      - { locale: zh-CN, text: "internal" }
    used_by:
      - { id: platform.errors.common, count: 1 }
`)
}

func writeHTTPPolicy(t *testing.T, root, always, secured string) {
	t.Helper()
	writeHTTPPolicyFixture(t, root, fmt.Sprintf(`clients: [admin]
envelope: { success_code: 0 }
error_responses:
  always: %s
  secured: %s
error_codes:
  code_mapping_rules:
    "409": { when: "conflict", response: Conflict }
  code_biz_ranges:
    common: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    x: { min: 9000, max: 9999 }
  codes:
    platform.errors.x.X: { biz_code: 9001, status: 409 }
    platform.errors.account.ACCOUNT_NUMBER_TAKEN: { biz_code: 2002, status: 409 }
  wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
body_types:
  json: application/json
  form: application/x-www-form-urlencoded
  multipart: multipart/form-data
  text: text/plain
  binary: application/octet-stream
unbound_operations: []
`, always, secured))

}

func testNodeKinds() map[string]contractspec.SchemaKind {
	return map[string]contractspec.SchemaKind{
		"object": {Keys: []contractspec.Field{{Name: "type"}, {Name: "properties"}}},
		"array":  {Keys: []contractspec.Field{{Name: "type"}, {Name: "items"}}},
		"map":    {Keys: []contractspec.Field{{Name: "type"}, {Name: "values"}}},
		"scalar": {Keys: []contractspec.Field{{Name: "type"}}},
		"ref":    {Keys: []contractspec.Field{{Name: "type"}}},
	}
}

func TestMarshalUnquotesStatusKeys(t *testing.T) {
	b, err := marshal(map[string]any{
		"200": map[string]any{"description": "ok"},
		"503": map[string]any{"description": "retry"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"200":`) || strings.Contains(string(b), `"503":`) {
		t.Fatalf("status keys still quoted:\n%s", b)
	}
	if !strings.Contains(string(b), "200:") || !strings.Contains(string(b), "503:") {
		t.Fatalf("status keys missing:\n%s", b)
	}
}

func TestBuildExpandsServiceTypes(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicy(t, root, "[]", "[]")
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.x]
    generated:
      spec: openapi/x.yaml
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      x:
        get:
          id: "get"
          service: "cap.services.x.services.get"
          request: {}
          response:
            "200":
              msg: "OK"
              headers:
                - { name: Content-Type, required: true, value: application/json, description: "响应体媒体类型" }
              body:
                kind: json
                type: cap.services.x.schemas.X`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas:
  X:
    kind: _types.schemas.object
    properties:
      - { id: id, schema: { type: _types.basics.integer }, required: true, description: "id" }
services: []
`)
	writeFixture(t, root, "contracts/data/enums/account.yaml", `id: data.enums
enums: []
`)
	if err := os.MkdirAll(filepath.Join(root, "contracts/capabilities/services"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "contracts/data/entities"), 0o755); err != nil {
		t.Fatal(err)
	}

	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	for _, want := range []string{"openapi: 3.1.0", "cap.protocols.http.x.paths.admin.v1.x.get", "properties", "id:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("generated spec missing %q:\n%s", want, out)
		}
	}
}

func TestBuildAppsShareFiles(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicyFixture(t, root, `clients: [admin]
envelope: { success_code: 0 }
error_codes:
  code_mapping_rules:
    "409": { when: "conflict", response: Conflict }
  code_biz_ranges:
    common: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    x: { min: 9000, max: 9999 }
  codes:
    platform.errors.x.X: { biz_code: 9001, status: 409 }
    platform.errors.account.ACCOUNT_NUMBER_TAKEN: { biz_code: 2002, status: 409 }
  wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
body_types:
  json: application/json
  form: application/x-www-form-urlencoded
  multipart: multipart/form-data
  text: text/plain
  binary: application/octet-stream
error_responses: { always: [], secured: [] }
components:
  responses:
    Conflict: { description: "409" }
`)
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  v1:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.x]
    generated:
      spec: openapi/v1.yaml
  v2:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.x]
    generated:
      spec: openapi/v2.yaml
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      x:
        get:
          id: "get"
          service: "cap.services.x.services.get"
          request: {}
          response:
            "200":
              msg: "OK"
            "409":
              code: 9001
              msg: "conflict"
`)
	writeFixture(t, root, "contracts/platform/errors/x.yaml", `id: platform.errors.x
errors:
  - { id: X, kind: wire, i18n: platform.i18n.x.x, used_by: [] }
`)
	for _, dir := range []string{"contracts/capabilities/services", "contracts/data/entities"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"openapi/v1.yaml", "openapi/v2.yaml"} {
		out := string(files[key])
		if !strings.Contains(out, "/x:") {
			t.Fatalf("%s missing mounted path /x:\n%s", key, out)
		}
		if !strings.Contains(out, "url: /v1") {
			t.Fatalf("%s missing mount-derived server /v1:\n%s", key, out)
		}
		if !strings.Contains(out, "cap.protocols.http.x.paths.admin.v1.x.get") {
			t.Fatalf("%s missing shared operation:\n%s", key, out)
		}
		if !strings.Contains(out, "biz_code: 9001") {
			t.Fatalf("%s missing shared error codes:\n%s", key, out)
		}
	}
}

func TestBuildEventPayloads(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicy(t, root, "[]", "[]")
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: []
    generated:
      spec: openapi/x.yaml
`)
	for _, dir := range []string{
		"contracts/capabilities/protocols/http",
		"contracts/capabilities/services",
		"contracts/data/enums",
		"contracts/data/entities",
	} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	meta, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "_meta", "cap.queues.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "contracts/_meta/cap.queues.yaml", string(meta))
	writeFixture(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "created"
    kind: event
    idempotent: false
    payload:
      - { id: id, type: _types.basics.integer, required: true, description: "id" }
      - { id: account, type: data.entities.account, required: true, description: "account" }
    emitted_by: [ cap.services.x.services.get.steps.emit ]
    consumers:
      - { id: consume, summary: "x", service: cap.services.x.services.get }
  - id: send
    summary: "send"
    kind: command
    idempotent: false
    payload:
      - { id: order_id, type: _types.basics.integer, required: true, description: "id" }
    emitted_by: [ cap.services.x.services.get.steps.emit ]
    consumers:
      - { id: send, summary: "x", service: cap.services.x.services.get }
`)
	writeFixture(t, root, "contracts/data/entities/account.yaml", `id: data.entities.account
fields:
  - { id: id, json_name: id, type: _types.basics.integer, description: "id" }
`)
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	for _, want := range []string{
		"EventCreated",
		"additionalProperties:",
		"Account:",
		"$ref: '#/components/schemas/Account'",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("queue event payload missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "EventSend") {
		t.Fatalf("command queue must not be projected into OpenAPI components:\n%s", out)
	}
}

func TestLoadHTTPRouteIndex(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/capabilities/http_route.yaml", `id: cap.http_route
summary: x
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v2:
      x:
        get: { auth: Bearer, permissions: [ p ] }
`)
	writeFixture(t, root, "contracts/platform/protocol/http/route.yaml", `api:
  current: v2
`)
	version, routes, err := loadHTTPRouteIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if version != "v2" || routes["admin\x00v2\x00x\x00get"] != "Bearer" {
		t.Fatalf("route index = %q %v", version, routes)
	}
}

func TestGeneratedSpecsOmitTransportHeaders(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	specs, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"openapi/admin.yaml"} {
		out := string(specs[name])
		if out == "" {
			t.Fatalf("%s not produced", name)
		}
		for _, forbidden := range []string{"name: Connection", "name: Content-Length", "name: Set-Cookie", "Set-Cookie:"} {
			if strings.Contains(out, forbidden) {
				t.Fatalf("%s contains transport header %q", name, forbidden)
			}
		}
	}
}

func TestBuildTextResponse(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicy(t, root, "[]", "[]")
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.x]
    generated:
      spec: openapi/x.yaml
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      x:
        get:
          id: get
          service: cap.services.x.services.get
          request: {}
          response:
            "200":
              msg: "OK"
              headers:
                - { name: Content-Type, required: true, value: text/plain, description: "body" }
              body:
                kind: text
                type: _types.basics.string
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas: {}
services: []
`)
	writeFixture(t, root, "contracts/data/enums/account.yaml", `id: data.enums
enums: []
`)
	if err := os.MkdirAll(filepath.Join(root, "contracts/data/entities"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	if !strings.Contains(out, "text/plain") {
		t.Fatalf("text response media type missing:\n%s", out)
	}
	if strings.Contains(out, "ApiStringResponse") {
		t.Fatalf("text response must not be wrapped in JSON envelope:\n%s", out)
	}
}

func TestBuildFormBody(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicy(t, root, "[]", "[]")
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.x]
    generated:
      spec: openapi/x.yaml
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      x:
        post:
          id: cap.protocols.http.x.create
          service: cap.services.x.services.create
          request:
            headers:
              - { name: Content-Type, required: true, value: application/x-www-form-urlencoded, description: "body" }
            body:
              kind: form
              fields:
                - { name: username, type: _types.basics.string, required: true, description: "name", to: params.input.username }
          response:
            "204":
              msg: "OK"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas:
  Input:
    kind: _types.schemas.object
    properties:
      - { id: username, schema: { type: _types.basics.string }, required: true, description: "name" }
services: []
`)
	writeFixture(t, root, "contracts/data/enums/account.yaml", `id: data.enums
enums: []
`)
	if err := os.MkdirAll(filepath.Join(root, "contracts/data/entities"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	for _, want := range []string{"application/x-www-form-urlencoded", "username", "required:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("generated form spec missing %q:\n%s", want, out)
		}
	}
}

func TestBuildMultipartBody(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicy(t, root, "[]", "[]")
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.x]
    generated:
      spec: openapi/x.yaml
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      x:
        post:
          id: cap.protocols.http.x.create
          service: cap.services.x.services.create
          request:
            headers:
              - { name: Content-Type, required: true, value: multipart/form-data, description: "body" }
            body:
              kind: multipart
              fields:
                - { name: avatar, kind: file, required: false, description: "file", to: params.input.avatar }
          response:
            "204":
              msg: "OK"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas: {}
services: []
`)
	writeFixture(t, root, "contracts/data/enums/account.yaml", `id: data.enums
enums: []
`)
	if err := os.MkdirAll(filepath.Join(root, "contracts/data/entities"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	for _, want := range []string{"multipart/form-data", "avatar", "format: binary"} {
		if !strings.Contains(out, want) {
			t.Fatalf("generated multipart spec missing %q:\n%s", want, out)
		}
	}
}

func TestBuildInjectsPlatformBaseline(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicyFixture(t, root, `clients: [admin]
envelope: { success_code: 0 }
error_codes:
  code_mapping_rules:
    "400": { when: "bad", response: BadRequest }
    "401": { when: "unauthorized", response: Unauthorized }
    "403": { when: "forbidden", response: Forbidden }
    "409": { when: "conflict", response: Conflict }
    "429": { when: "rate limited", response: TooManyRequests }
    "500": { when: "internal", response: Internal }
    "503": { when: "unavailable", response: ServiceUnavailable }
  code_biz_ranges:
    common: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    x: { min: 9000, max: 9999 }
  codes:
    platform.errors.x.X: { biz_code: 9001, status: 409 }
    platform.errors.account.ACCOUNT_NUMBER_TAKEN: { biz_code: 2002, status: 409 }
  wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
body_types:
  json: application/json
  form: application/x-www-form-urlencoded
  multipart: multipart/form-data
  text: text/plain
  binary: application/octet-stream
error_responses:
  always: [400, 429, 500, 503]
  secured: [401, 403]
components:
  securitySchemes:
    Bearer: { type: http, scheme: bearer }
  responses:
    BadRequest: { description: "400" }
    Unauthorized: { description: "401" }
    Forbidden: { description: "403" }
    TooManyRequests: { description: "429" }
    Internal: { description: "500" }
    ServiceUnavailable: { description: "503" }
`)
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.a, cap.protocols.http.b]
    generated:
      spec: openapi/x.yaml
`)
	writeFixture(t, root, "contracts/capabilities/http_route.yaml", `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v1:
      a: { get: { auth: Bearer, permissions: [ ] } }
      b: { get: { auth: None, permissions: [ ] } }
`)
	writeFixture(t, root, "contracts/platform/protocol/http/route.yaml", `api:
  current: v1
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/a.yaml", `id: "cap.protocols.http.a"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      a:
        get:
          id: "cap.protocols.http.a.paths.admin.v1.a.get"
          service: "cap.services.x.services.get"
          request: {}
          response:
            "200":
              msg: "OK"
`)
	writeFixture(t, root, "contracts/platform/errors/x.yaml", `id: platform.errors.x
errors:
  - { id: X, kind: wire, i18n: platform.i18n.x.x, used_by: [] }
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/b.yaml", `id: "cap.protocols.http.b"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      b:
        get:
          id: "cap.protocols.http.b.get"
          service: "cap.services.x.services.get"
          request: {}
          response:
            "200":
              msg: "OK"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas: {}
services: []
`)
	writeFixture(t, root, "contracts/data/enums/account.yaml", `id: data.enums
enums: []
`)
	if err := os.MkdirAll(filepath.Join(root, "contracts/data/entities"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	a := out[strings.Index(out, "/a:"):strings.Index(out, "/b:")]
	b := out[strings.Index(out, "/b:"):]
	for _, want := range []string{"401:", "403:", "503:"} {
		if !strings.Contains(a, want) {
			t.Fatalf("secured operation missing %s:\n%s", want, a)
		}
	}
	for _, want := range []string{"400:", "429:", "500:", "503:"} {
		if !strings.Contains(b, want) {
			t.Fatalf("public operation missing %s:\n%s", want, b)
		}
	}
	if strings.Contains(b, "401:") || strings.Contains(b, "403:") {
		t.Fatalf("public operation must not get secured baseline:\n%s", b)
	}
}

func TestBuildInjectsPlatformComponents(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicyFixture(t, root, `clients: [admin]
envelope: { success_code: 0 }
error_codes:
  code_mapping_rules:
    "409": { when: "conflict", response: Conflict }
  code_biz_ranges:
    common: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    x: { min: 9000, max: 9999 }
  codes:
    platform.errors.x.X: { biz_code: 9001, status: 409 }
    platform.errors.account.ACCOUNT_NUMBER_TAKEN: { biz_code: 2002, status: 409 }
  wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
body_types:
  json: application/json
  form: application/x-www-form-urlencoded
  multipart: multipart/form-data
  text: text/plain
  binary: application/octet-stream
error_responses:
  always: [409]
components:
  securitySchemes:
    Bearer: { type: http, scheme: bearer }
  schemas:
    ApiErrorResponse:
      type: object
      additionalProperties: false
      properties:
        code: { type: integer }
  responses:
    Conflict:
      description: "409"
      content:
        application/json:
          schema: { $ref: "#/components/schemas/ApiErrorResponse" }
`)
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.a]
    generated:
      spec: openapi/x.yaml
`)
	writeFixture(t, root, "contracts/capabilities/http_route.yaml", `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v1:
      a: { get: { auth: Bearer, permissions: [ ] } }
`)
	writeFixture(t, root, "contracts/platform/protocol/http/route.yaml", `api:
  current: v1
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/a.yaml", `id: "cap.protocols.http.a"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      a:
        get:
          id: cap.protocols.http.a.paths.admin.v1.a.get
          service: cap.services.x.services.get
          summary: "a"
          used_by: [feature.pages.x]
          request: {}
          response:
            "200":
              msg: "OK"
              headers:
                - { name: Content-Type, required: true, value: application/json, description: "响应体媒体类型" }
              body:
                kind: json
                type: cap.services.x.schemas.X
            "409":
              code: 9001
              msg: "conflict"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas:
  X:
    kind: _types.schemas.object
    properties:
      - { id: id, schema: { type: _types.basics.integer }, required: true, description: "id" }
services: []
`)
	writeFixture(t, root, "contracts/platform/errors/x.yaml", `id: platform.errors.x
errors:
  - { id: X, kind: wire, i18n: platform.i18n.x.x, used_by: [] }
`)
	for _, dir := range []string{"contracts/data/enums", "contracts/data/entities"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	for _, want := range []string{
		"/a:",
		"Bearer:",
		"ApiErrorResponse:",
		"Conflict:",
		"url: /v1",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("generated spec missing %q:\n%s", want, out)
		}
	}
}

func TestBuildEmitsErrorCodes(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicyFixture(t, root, `clients: [admin]
envelope: { success_code: 0 }
error_codes:
  code_mapping_rules:
    "409": { when: "conflict", response: Conflict }
  code_biz_ranges:
    common: { min: 1000, max: 1999 }
    account: { min: 2000, max: 2999 }
    x: { min: 9000, max: 9999 }
  codes:
    platform.errors.x.X: { biz_code: 9001, status: 409 }
    platform.errors.account.ACCOUNT_NUMBER_TAKEN: { biz_code: 2002, status: 409 }
  wire_mapping_fallback: platform.errors.base.COMMON_INTERNAL
body_types:
  json: application/json
  form: application/x-www-form-urlencoded
  multipart: multipart/form-data
  text: text/plain
  binary: application/octet-stream
error_responses: { always: [], secured: [] }
components:
  responses:
    Conflict: { description: "409" }
`)
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  api:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.a]
    generated:
      spec: openapi/x.yaml
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/a.yaml", `id: "cap.protocols.http.a"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      a:
        post:
          id: "cap.protocols.http.a.create"
          service: "cap.services.x.services.create"
          request: {}
          response:
            "204":
              msg: "OK"
            "409":
              code: 2002
              msg: "conflict"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas: {}
services: []
`)
	writeFixture(t, root, "contracts/data/enums/account.yaml", `id: data.enums
enums: []
`)
	writeFixture(t, root, "contracts/platform/errors/account.yaml", `id: platform.errors.account
errors:
  - { id: ACCOUNT_NUMBER_TAKEN, kind: wire, i18n: platform.i18n.account.number_taken, used_by: [] }
`)
	if err := os.MkdirAll(filepath.Join(root, "contracts/data/entities"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/x.yaml"])
	for _, want := range []string{"x-error-codes:", "code: platform.errors.account.ACCOUNT_NUMBER_TAKEN", "biz_code: 2002", "msg: taken"} {
		if !strings.Contains(out, want) {
			t.Fatalf("generated spec missing %q:\n%s", want, out)
		}
	}
}

func TestBuildFiltersByClient(t *testing.T) {
	root := t.TempDir()
	writeTypes(t, root)
	writeHTTPPolicy(t, root, "[]", "[]")
	writeFixture(t, root, "contracts/project.yaml", `project:
  name: test
  version: "1"
apps:
  admin:
    kind: api
    client: admin
    timeout_ms: 5000
    includes: [cap.protocols.http.a, cap.protocols.http.b]
    generated:
      spec: openapi/admin.yaml
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/a.yaml", `id: "cap.protocols.http.a"
owner_client: platform.registry.clients.admin
mount: {}
paths:
  admin:
    v1:
      admin:
        get:
          id: "admin"
          service: "cap.services.x.services.get"
          request: {}
          response:
            "204":
              msg: "OK"
`)
	writeFixture(t, root, "contracts/capabilities/protocols/http/b.yaml", `id: "cap.protocols.http.b"
owner_client: platform.registry.clients.user
mount: {}
paths:
  user:
    v1:
      user:
        get:
          id: "user"
          service: "cap.services.x.services.get"
          request: {}
          response:
            "204":
              msg: "OK"
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
schemas: {}
services: []
`)
	writeFixture(t, root, "contracts/data/enums/account.yaml", `id: data.enums
enums: []
`)
	if err := os.MkdirAll(filepath.Join(root, "contracts/data/entities"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	out := string(files["openapi/admin.yaml"])
	if !strings.Contains(out, "cap.protocols.http.a.paths.admin.v1.admin.get") {
		t.Fatalf("admin operation filtered out:\n%s", out)
	}
	if strings.Contains(out, "cap.protocols.http.b.paths.user.v1.user.get") || strings.Contains(out, "/user:") {
		t.Fatalf("user operation leaked into admin spec:\n%s", out)
	}
}

func TestRenderSchemaAnnotations(t *testing.T) {
	obj := map[string]any{
		"kind": "_types.schemas.object",
		"properties": []any{
			map[string]any{
				"id":          "id",
				"schema":      map[string]any{"type": "_types.basics.string"},
				"description": "id",
				"nullable":    true,
				"read_only":   true,
				"required":    true,
			},
		},
	}
	out, err := renderSchemaNode(obj, nil, nil, map[string]bool{}, testNodeKinds())
	if err != nil {
		t.Fatal(err)
	}
	child := asMap(asMap(out["properties"])["id"])
	if child["description"] != "id" || child["nullable"] != true || child["readOnly"] != true {
		t.Fatalf("property annotations lost: %#v", child)
	}
	req := asList(out["required"])
	if len(req) != 1 || req[0] != "id" {
		t.Fatalf("required aggregation lost: %#v", out)
	}

	list := map[string]any{"kind": "_types.schemas.array", "items": map[string]any{"type": "_types.basics.string"}}
	out, err = renderSchemaNode(list, nil, nil, map[string]bool{}, testNodeKinds())
	if err != nil {
		t.Fatal(err)
	}
	item := asMap(out["items"])
	if item["type"] != "string" {
		t.Fatalf("array items lost: %#v", item)
	}

	m := map[string]any{"kind": "_types.schemas.map", "values": map[string]any{"type": "_types.basics.string"}}
	out, err = renderSchemaNode(m, nil, nil, map[string]bool{}, testNodeKinds())
	if err != nil {
		t.Fatal(err)
	}
	ap := asMap(out["additionalProperties"])
	if out["type"] != "object" || ap["type"] != "string" {
		t.Fatalf("map values lost: %#v", out)
	}
}

func TestGeneratedSpecsValidateWithKinOpenAPI(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	loader := openapi3.NewLoader()
	for name, body := range files {
		doc, err := loader.LoadFromData(body)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := doc.Validate(context.Background()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestScalarParamsIncludeNormalize(t *testing.T) {
	out := map[string]any{}
	applyScalarParams(out, map[string]any{"normalize": "upper", "min_len": 1})
	if out["x-normalize"] != "upper" {
		t.Fatalf("normalize not emitted: %#v", out)
	}
	if out["minLength"] != 1 {
		t.Fatalf("minLength not emitted: %#v", out)
	}
}
