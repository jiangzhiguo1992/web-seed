package check

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

func TestServiceCycle(t *testing.T) {
	c := &Checker{}
	c.checkServiceCycles(map[string][]string{
		"cap.services.a.services.get": {"cap.services.b.services.get"},
		"cap.services.b.services.get": {"cap.services.c.services.get"},
		"cap.services.c.services.get": {},
	})
	if len(c.errs) != 0 {
		t.Fatalf("acyclic services reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceCycles(map[string][]string{
		"cap.services.a.services.get": {"cap.services.b.services.get"},
		"cap.services.b.services.get": {"cap.services.a.services.get"},
	})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-cycle]") {
		t.Fatalf("cycle not reported: %v", c.errs)
	}
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, "cap.services.a.services.get -> cap.services.b.services.get -> cap.services.a.services.get") &&
		!strings.Contains(errs, "cap.services.b.services.get -> cap.services.a.services.get -> cap.services.b.services.get") {
		t.Fatalf("cycle path not reported: %v", c.errs)
	}
}

func TestServiceParamExpr(t *testing.T) {
	doc := map[string]any{
		"params": []any{
			map[string]any{"id": "id", "type": "_types.basics.integer"},
		},
	}
	stepIndex := map[string]int{"load": 0}
	steps := []any{
		map[string]any{
			"id":   "load",
			"kind": "logic",
			"output": []any{
				map[string]any{"id": "account", "type": "data.entities.account"},
			},
		},
	}
	stepOutputs := []map[string]returnType{
		{"account": {typ: "data.entities.account"}},
	}
	c := &Checker{
		entities: map[string]*entityInfo{
			"data.entities.account": {Fields: []entityFieldInfo{
				{Name: "ID", JSONName: "id", Type: "integer"},
			}},
		},
	}
	allIndex := stepIndex
	reach := buildStepReach(steps, allIndex)
	c.checkServiceParamExpr("params.id", doc, stepIndex, allIndex, reach, stepOutputs, steps, "f", "s")
	c.checkServiceParamExpr("step.load.account.id", doc, stepIndex, allIndex, reach, stepOutputs, steps, "f", "s")
	if len(c.errs) != 0 {
		t.Fatalf("valid params reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceParamExpr("params.missing", doc, stepIndex, allIndex, reach, stepOutputs, steps, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-input-ref]") {
		t.Fatalf("unknown input not reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceParamExpr("step.load.missing", doc, stepIndex, allIndex, reach, stepOutputs, steps, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-input-ref]") {
		t.Fatalf("unknown step field not reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceParamExpr("step.after.x", doc, stepIndex, allIndex, reach, stepOutputs, steps, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-input-order]") {
		t.Fatalf("later step reference not reported: %v", c.errs)
	}
}

func TestServiceOutputCoversReturns(t *testing.T) {
	c := &Checker{errCodeSet: map[string]bool{"COMMON_INTERNAL": true}}
	doc := func(output []any) map[string]any {
		return map[string]any{
			"summary": "x",
			"tx_mode": "none",
			"params":  []any{},
			"returns": []any{
				map[string]any{"id": "account", "type": "_types.basics.any", "value": "step.create.account"},
			},
			"steps": []any{
				map[string]any{
					"id":      "create",
					"kind":    "logic",
					"summary": "x",
					"rules":   []any{map[string]any{"rule": "feature.flows.x.rules.r", "source": []any{"self"}}},
					"errors":  []any{map[string]any{"error": "platform.errors.base.errors.COMMON_INTERNAL", "sources": []any{"self"}}},
					"output":  output,
					"goto":    "$end",
				},
			},
		}
	}
	c.checkServiceItem(doc([]any{map[string]any{"id": "account", "type": "_types.basics.any"}}), "f", "cap.services.x.services.create.steps.emit", "x", map[string]serviceMeta{}, map[string]bool{"feature.flows.x.rules.r": true}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if len(c.errs) != 0 {
		t.Fatalf("covered output reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceItem(doc([]any{}), "f", "cap.services.x.services.create.steps.emit", "x", map[string]serviceMeta{}, map[string]bool{"feature.flows.x.rules.r": true}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "unknown step output account") {
		t.Fatalf("missing return not reported: %v", c.errs)
	}
}

func writeCapFile(t *testing.T, root, rel, body string) {
	t.Helper()
	body = upgradeHTTPFixture(rel, body)
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// upgradeHTTPFixture 把夹具里的旧 paths 形状（/path → method）改写为
// client → version → 业务路径 → method；生产契约不再接受旧形状。
func upgradeHTTPFixture(rel, body string) string {
	if !strings.Contains(rel, "contracts/capabilities/protocols/http/") || !strings.Contains(body, "\npaths:\n") {
		return body
	}
	lines := strings.Split(body, "\n")
	start := -1
	for i, line := range lines {
		if line == "paths:" {
			start = i
			break
		}
	}
	if start < 0 {
		return upgradeHTTPResponseList(body)
	}
	first := ""
	for _, line := range lines[start+1:] {
		if strings.TrimSpace(line) != "" {
			first = line
			break
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(first), "/") {
		return upgradeHTTPResponseList(body)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if lines[i] != "" && !strings.HasPrefix(lines[i], " ") {
			end = i
			break
		}
	}
	head := append([]string{}, lines[:start]...)
	// 用空的 mount 替换整个 mount 块；mount 必须有，但路径已在 paths 中。
	mountStart := -1
	for i, line := range head {
		if strings.TrimSpace(line) == "mount:" {
			mountStart = i
			break
		}
		if strings.HasPrefix(line, "mount:") {
			head[i] = "mount: {}"
			mountStart = -2
			break
		}
	}
	if mountStart == -2 {
		// 单行 mount 已改写。
	} else if mountStart >= 0 {
		mountEnd := len(head)
		for i := mountStart + 1; i < len(head); i++ {
			if lines[i] != "" && !strings.HasPrefix(lines[i], " ") {
				mountEnd = i
				break
			}
		}
		head = append(append([]string{}, head[:mountStart]...), append([]string{"mount: {}"}, head[mountEnd:]...)...)
	} else {
		head = append(head, "mount: {}")
	}
	tail := lines[start+1 : end]
	out := make([]string, 0, len(tail))
	for _, line := range tail {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "/") {
			if idx := strings.Index(trimmed, ":"); idx > 0 {
				out = append(out, "      "+strings.TrimPrefix(trimmed[:idx], "/")+trimmed[idx:])
				continue
			}
		}
		if trimmed == "" {
			out = append(out, line)
		} else {
			out = append(out, "    "+line)
		}
	}
	merged := append([]string{}, head...)
	merged = append(merged, "paths:", "  admin:", "    v1:")
	merged = append(merged, out...)
	merged = append(merged, lines[end:]...)
	return upgradeHTTPResponseList(strings.Join(merged, "\n"))
}

// upgradeHTTPResponseList 把测试夹具里的 response.<status> 单对象改写成变体列表。
// 生产契约只接受列表；这里仅服务于旧夹具的可读性与渐进迁移。
func upgradeHTTPResponseList(body string) string {
	if !strings.Contains(body, "response:\n") {
		return body
	}
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	indentOf := func(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) != "response:" {
			out = append(out, line)
			continue
		}
		respIndent := indentOf(line)
		out = append(out, line)
		j := i + 1
		for j < len(lines) {
			if strings.TrimSpace(lines[j]) == "" {
				out = append(out, lines[j])
				j++
				continue
			}
			if indentOf(lines[j]) <= respIndent {
				break
			}
			statusLine := lines[j]
			status := strings.Trim(strings.TrimSpace(statusLine), `"':`)
			statusCode := 0
			fmt.Sscanf(status, "%d", &statusCode)
			if idx := strings.Index(statusLine, "{"); idx >= 0 {
				out = append(out, strings.TrimRight(statusLine[:idx], " "))
				msgRef := "platform.i18n.base.strings.bad_request"
				code := 1
				switch statusCode {
				case 200:
					msgRef, code = "platform.i18n.base.strings.ok", 0
				case 201:
					msgRef, code = "platform.i18n.base.strings.created", 0
				case 202:
					msgRef, code = "platform.i18n.base.strings.accepted", 0
				case 204:
					msgRef, code = "platform.i18n.base.strings.no_content", 0
				}
				out = append(out, strings.Repeat(" ", respIndent+4)+fmt.Sprintf("- { code: %d, msg: %s }", code, msgRef))
				j++
				continue
			}
			out = append(out, statusLine)
			k := j + 1
			block := []string{}
			for k < len(lines) {
				if strings.TrimSpace(lines[k]) == "" {
					block = append(block, lines[k])
					k++
					continue
				}
				if indentOf(lines[k]) <= respIndent+2 {
					break
				}
				block = append(block, lines[k])
				k++
			}
			first := ""
			for _, item := range block {
				if strings.TrimSpace(item) != "" {
					first = strings.TrimSpace(item)
					break
				}
			}
			if strings.HasPrefix(first, "- ") {
				out = append(out, block...)
				j = k
				continue
			}
			hasCode := false
			for _, item := range block {
				if strings.HasPrefix(strings.TrimSpace(item), "code:") {
					hasCode = true
				}
			}
			if !hasCode && (first == "" || strings.HasPrefix(first, "msg:")) {
				code := 1
				if statusCode >= 200 && statusCode < 300 {
					code = 0
				}
				block = append([]string{strings.Repeat(" ", respIndent+4) + "code: " + fmt.Sprint(code)}, block...)
			}
			msgRef := "platform.i18n.base.strings.bad_request"
			switch statusCode {
			case 200:
				msgRef = "platform.i18n.base.strings.ok"
			case 201:
				msgRef = "platform.i18n.base.strings.created"
			case 202:
				msgRef = "platform.i18n.base.strings.accepted"
			case 204:
				msgRef = "platform.i18n.base.strings.no_content"
			}
			wrapped := []string{}
			firstField := true
			for _, item := range block {
				if strings.TrimSpace(item) == "" {
					wrapped = append(wrapped, item)
					continue
				}
				trimmed := strings.TrimSpace(item)
				if strings.HasPrefix(trimmed, "msg:") {
					trimmed = "msg: " + msgRef
				}
				if firstField {
					wrapped = append(wrapped, strings.Repeat(" ", respIndent+4)+"- "+trimmed)
					firstField = false
				} else {
					wrapped = append(wrapped, strings.Repeat(" ", indentOf(item)+2)+trimmed)
				}
			}
			out = append(out, wrapped...)
			j = k
		}
		i = j - 1
	}
	return strings.Join(out, "\n")
}

func TestCheckCapabilitiesServiceCycle(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/_meta/_types.yaml", `id: meta.types
type_families:
  string: { description: "string", params: {} }
`)
	writeCapFile(t, root, "contracts/_meta/_types.yaml", string(mustRead(t, filepath.Join("..", "..", "..", "..", "contracts", "_meta", "_types.yaml"))))
	writeCapFile(t, root, "contracts/_meta/cap.services.yaml", `id: meta.cap.services
targets:
  dir: contracts/capabilities/services
  glob: "*.yaml"
  id: "cap.services.<file>"
fields:
  - {name: id, type: _types.basics.string, description: "id"}
  - {name: summary, type: _types.basics.string, description: "summary"}
  - {name: owner_module, type: _types.basics.string, description: "owner"}
  - {name: schema_version, type: _types.basics.integer, description: "version"}
  - {name: stability, type: _types.basics.string, description: "stability"}
  - {name: do_not, type: _types.structures.list<_types.basics.string>, description: "do_not"}
  - {name: interface, type: _types.basics.any, description: "interface"}
  - {name: persistence, type: _types.basics.any, description: "persistence"}
  - {name: services, type: _types.basics.any, description: "services"}
`)
	for _, typ := range []string{"feature.flows", "cap.lifecycles", "cap.protocols.http"} {
		writeCapFile(t, root, "contracts/_meta/"+typ+".yaml", "id: meta."+typ+`
targets:
  dir: contracts/features/unused
  glob: "*.yaml"
  id: "`+typ+`.<file>"
fields:
  - {name: id, type: _types.basics.string, description: "id"}
`)
	}
	for _, typ := range []string{"cap.queues", "cap.crons"} {
		copyMeta(t, root, typ)
	}
	writeCapFile(t, root, "contracts/capabilities/services/a.yaml", `id: cap.services.a
summary: "a"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
services:
  - id: get
    summary: "a"
    visibility: public
    tx_mode: read_only
    steps:
      - {id: call, kind: service, summary: "x", goto: "$end", service: cap.services.b.services.get}
`)
	writeCapFile(t, root, "contracts/capabilities/services/b.yaml", `id: cap.services.b
summary: "b"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
services:
  - id: get
    summary: "b"
    visibility: public
    tx_mode: read_only
    steps:
      - {id: call, kind: service, summary: "x", goto: "$end", service: cap.services.a.services.get}
`)

	c := &Checker{root: root}
	c.checkCapabilities()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-cycle]") {
		t.Fatalf("service cycle not reported: %v", c.errs)
	}
}

func TestHTTPRequestBodyType(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    post:
      id: "createX"
      contract:
        id: "cap.protocols.http.x.create"
        service: "cap.services.x.services.create"
      request:
        headers:
          - { name: Content-Type, required: true, value: application/json, description: "请求体媒体类型" }
        body:
          kind: json
          type:
            $ref: "#/components/schemas/WrongInput"
          required: true
          to: "params.input"
      response:
        "204":
          msg: "OK"
shared:
  schemas:
    WrongInput:
      source:
        service_type: "cap.services.x.services.schemas.OtherInput"`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {
			visibility:     "public",
			params:         map[string]bool{"input": true},
			requiredParams: map[string]bool{"input": true},
			paramTypes:     map[string]bool{"cap.services.x.services.schemas.XInput": true},
			paramDecls:     map[string]string{"input": "cap.services.x.services.schemas.XInput"},
		},
	}, map[string]bool{"cap.services.x.services.schemas.OtherInput": true}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[http-service-type]") {
		t.Fatalf("requestBody type mismatch not reported: %v", c.errs)
	}
}

func TestHTTPRequestBodyTypeMultipleMedia(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    post:
      id: "createX"
      contract:
        id: "cap.protocols.http.x.create"
        service: "cap.services.x.services.create"
      request:
        headers:
          - { name: Content-Type, required: true, value: application/json, description: "请求体媒体类型" }
        body:
          kind: json
          type:
            $ref: "#/components/schemas/WrongInput"
          required: true
          to: "params.input"
      response:
        "204":
          msg: "OK"
shared:
  schemas:
    WrongInput:
      source:
        service_type: "cap.services.x.services.schemas.OtherInput"`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {
			visibility:     "public",
			params:         map[string]bool{"input": true},
			requiredParams: map[string]bool{"input": true},
			paramTypes:     map[string]bool{"cap.services.x.services.schemas.XInput": true},
			paramDecls:     map[string]string{"input": "cap.services.x.services.schemas.XInput"},
		},
	}, map[string]bool{"cap.services.x.services.schemas.OtherInput": true}, map[string]bool{})
	if got := strings.Count(strings.Join(c.errs, "\n"), "[http-service-type]"); got != 1 {
		t.Fatalf("want 1 http-service-type error for application/json, got %d: %v", got, c.errs)
	}
}

func TestHTTPRequestBodyAnonymousRejected(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    post:
      id: "createX"
      contract:
        id: "cap.protocols.http.x.create"
        service: "cap.services.x.services.create"
      request:
        headers:
          - { name: Content-Type, required: true, value: application/json, description: "请求体媒体类型" }
        body:
          kind: json
          type:
            type: "object"
            additionalProperties: false
            required:
              - "id"
            properties:
              id:
                type: "integer"
          required: true
          to: params.input
      response:
        "204":
          msg: "OK"
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {
			visibility:     "public",
			params:         map[string]bool{"id": true},
			requiredParams: map[string]bool{"id": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer"},
		},
	}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[http-service-type]") {
		t.Fatalf("anonymous requestBody not reported: %v", c.errs)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func copyMeta(t *testing.T, root, typ string) *Schema {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	src := filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "contracts", "_meta", typ+".yaml")
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	writeCapFile(t, root, "contracts/_meta/"+typ+".yaml", string(b))
	for _, name := range []string{"_types.yaml"} {
		if shared, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "contracts", "_meta", name)); err == nil {
			writeCapFile(t, root, "contracts/_meta/"+name, string(shared))
		}
	}
	if typ == "cap.protocols.http" {
		if _, err := os.Stat(filepath.Join(root, "contracts/platform/protocol/http/request.yaml")); os.IsNotExist(err) {
			writeHTTPPolicyLegacy(t, root, `clients: [admin]
body_types: { json: application/json, form: application/x-www-form-urlencoded, multipart: multipart/form-data, text: text/plain, binary: application/octet-stream }
transport_headers: []
`)
		}
	}
	s, _, err := contractspec.LoadSchemaByType(root, typ)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheckLifecycleDoc(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.lifecycles")
	rel := "contracts/capabilities/lifecycles/x.yaml"
	stepIDs := map[string]bool{
		"cap.services.x.services.create.steps.create":       true,
		"cap.services.x.services.delete.steps.soft_delete":  true,
		"cap.services.x.services.activate.steps.transition": true,
	}
	actionSteps := map[string][]string{
		"cap.lifecycles.x.create":               {"cap.services.x.services.create.steps.create"},
		"cap.lifecycles.x.destroy":              {"cap.services.x.services.delete.steps.soft_delete"},
		"cap.lifecycles.x.transitions.activate": {"cap.services.x.services.activate.steps.transition"},
	}
	valid := `id: cap.lifecycles.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
enum: data.enums.x.enums.x_status
states:
  values: [pending, active, deleted]
  initial: pending
  final: [deleted]
subjects:
  - { entity: data.entities.x, field: status }
create:
  requires: [ ]
  implemented_by: [cap.services.x.services.create.steps.create]
destroy:
  requires: [ ]
  implemented_by: [cap.services.x.services.delete.steps.soft_delete]
transitions:
  - id: activate
    description: "a"
    from: [pending]
    to: active
    requires: [ ]
    implemented_by: [cap.services.x.services.activate.steps.transition]
gates: []
`
	writeCapFile(t, root, rel, valid)
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{
		root:       root,
		errCodeSet: map[string]bool{"COMMON_INTERNAL": true},
		enumValues: map[string]map[string]bool{"data.enums.x.enums.x_status": {"pending": true, "active": true, "deleted": true}},
		entities:   map[string]*entityInfo{"data.entities.x": {OwnerModule: "platform.registry.modules.x", Primary: "data.tables.x", Fields: []entityFieldInfo{{Name: "Status", JSONName: "status", Type: "data.enums.x.enums.x_status", SourceColumnRef: "data.tables.x.columns.status"}}}},
	}
	c.checkLifecycleDoc(doc, rel, schema, stepIDs, refsFromActionSteps(actionSteps), map[string]map[string]bool{})
	if len(c.errs) != 0 {
		t.Fatalf("valid lifecycle reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, strings.Replace(valid, "initial: pending", "initial: missing", 1))
	doc, err = loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c.errs = nil
	c.checkLifecycleDoc(doc, rel, schema, stepIDs, refsFromActionSteps(actionSteps), map[string]map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[lifecycle-structure]") {
		t.Fatalf("unknown initial state not reported: %v", c.errs)
	}
}

func refsFromActionSteps(actionSteps map[string][]string) map[string][]stepLifecycleRef {
	out := map[string][]stepLifecycleRef{}
	for action, steps := range actionSteps {
		kind := lifecycleRefKind(action)
		for _, step := range steps {
			out[step] = append(out[step], stepLifecycleRef{Ref: action, Kind: kind})
		}
	}
	return out
}

func TestLifecycleGates(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.lifecycles")
	rel := "contracts/capabilities/lifecycles/x.yaml"
	writeCapFile(t, root, rel, `id: cap.lifecycles.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
enum: data.enums.x.enums.x_status
states:
  values: [active]
  initial: active
  final: [active]
subjects:
  - { entity: data.entities.x, field: status }
create:
  requires: []
  implemented_by: []
gates:
  - id: from_missing
    values: [ active ]
    implemented_by: []
`)
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, errCodeSet: map[string]bool{}}
	c.checkLifecycleDoc(doc, rel, schema, map[string]bool{}, map[string][]stepLifecycleRef{}, map[string]map[string]bool{"cap.lifecycles.x": {"active": true}})
	mustContainRule(t, c.errs, "lifecycle-gates")
}

func serviceGateDoc(lifecycles []any, rules []any) map[string]any {
	return map[string]any{
		"summary": "x", "tx_mode": "read_only",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "run", "kind": "logic", "summary": "x",
			"input": []any{}, "output": []any{}, "errors": []any{},
			"rules": rules, "lifecycles": lifecycles, "goto": "$end",
		}},
	}
}

func TestServiceLifecycleGate(t *testing.T) {
	c := &Checker{
		lifecycleStates: map[string]map[string]bool{"cap.lifecycles.x": {"pending": true, "active": true}},
		lifecycleActionStates: map[string]map[string]map[string]bool{
			"cap.lifecycles.x.transitions.activate": {"cap.lifecycles.x": {"pending": true}},
		},
		lifecycleRefs: map[string]bool{"cap.lifecycles.x.transitions.activate": true},
	}
	doc := serviceGateDoc([]any{"cap.lifecycles.x.transitions.activate"}, []any{})
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, c.lifecycleRefs, map[string]bool{})
	if len(c.errs) != 0 {
		t.Fatalf("action without gate rejected: %v", c.errs)
	}

	c.errs = nil
	bad := serviceGateDoc([]any{"cap.lifecycles.x.gates.missing"}, []any{})
	c.checkServiceItem(bad, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, c.lifecycleRefs, map[string]bool{})
	mustContainRule(t, c.errs, "service-ref")

	c.errs = nil
	c.lifecycleRefs["cap.lifecycles.x.gates.admin"] = true
	gateOnly := serviceGateDoc([]any{"cap.lifecycles.x.gates.admin"}, []any{})
	c.checkServiceItem(gateOnly, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, c.lifecycleRefs, map[string]bool{})
	if len(c.errs) != 0 {
		t.Fatalf("gate-only step rejected: %v", c.errs)
	}

	c.errs = nil
	duplicate := serviceGateDoc([]any{
		"cap.lifecycles.x.gates.admin",
		"cap.lifecycles.x.gates.admin",
	}, []any{})
	c.checkServiceItem(duplicate, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, c.lifecycleRefs, map[string]bool{})
	mustContainRule(t, c.errs, "service-unique")
}

func TestServiceRuleClosure(t *testing.T) {
	rule := "feature.flows.x.rules.r1"
	action := "cap.lifecycles.x.transitions.activate"
	c := &Checker{
		lifecycleStates:        map[string]map[string]bool{"cap.lifecycles.x": {"pending": true}},
		lifecycleActionStates:  map[string]map[string]map[string]bool{action: {"cap.lifecycles.x": {"pending": true}}},
		lifecycleActionRules:   map[string]map[string]bool{action: {rule: true}},
		lifecycleRefs:          map[string]bool{action: true},
		lifecycleGateLifecycle: map[string]string{},
	}
	doc := serviceGateDoc([]any{action}, []any{
		map[string]any{"rule": rule, "source": "cap.services.x.services.other.steps.nope"},
	})
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{rule: true}, map[string]bool{}, c.lifecycleRefs, map[string]bool{})
	mustContainRule(t, c.errs, "service-rule-closure")
}

func TestServiceCycleMultiple(t *testing.T) {
	c := &Checker{}
	c.checkServiceCycles(map[string][]string{
		"a": {"b"}, "b": {"a"},
		"c": {"d"}, "d": {"c"},
	})
	if got := strings.Count(strings.Join(c.errs, "\n"), "[service-cycle]"); got != 2 {
		t.Fatalf("want 2 cycles, got %d: %v", got, c.errs)
	}
}

func TestHTTPComponentFields(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths: {}
shared:
  schemas:
    X:
      source:
        service_type: "cap.services.x.services.schemas.X"
      type: "object"
      properties:
        id:
          type: "_types.basics.string"`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {
			visibility: "public",
			paramTypes: map[string]bool{},
			typeSchemas: map[string]map[string]any{
				"cap.services.x.services.schemas.X": {"properties": map[string]any{"id": map[string]any{"type": "_types.basics.integer"}}},
			},
		},
	}, map[string]bool{"cap.services.x.services.schemas.X": true}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-components]") {
		t.Fatalf("component properties not reported: %v", c.errs)
	}
	if strings.Contains(got, "[http-service-type]") {
		t.Fatalf("component properties must not be compared as a service type: %v", c.errs)
	}
}

func TestHTTPVersion(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.protocols.http")
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
mount: {}
paths:
  admin:
    v2:
      x:
        get:
          id: "getX"
          contract:
            id: "cap.protocols.http.x.get"
            service: "cap.services.x.services.get"
          request: {}
          response:
            "204":
              msg: "OK"
shared:
  schemas: {}`)
	c := &Checker{root: root, httpRouteVersion: "v1", httpRouteVersions: map[string]map[string]bool{"admin": {"v1": true}}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-version]") || !strings.Contains(got, "is not declared in cap.http_route") {
		t.Fatalf("want http-version error, got %v", c.errs)
	}
}

func TestHTTPServiceParams(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    get:
      id: "getX"
      contract:
        id: "cap.protocols.http.x.get"
        service: "cap.services.x.services.get"
      request:
        query:
          - name: id
            type: { type: integer }
            required: false
            description: "id"
            to: params.missing
      response:
        "204":
          msg: "OK"
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[http-service-params]") {
		t.Fatalf("unknown service field not reported: %v", c.errs)
	}
}

func TestHTTPShape(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.protocols.http")
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    get:
      id: "getX"
      contract:
        id: "cap.protocols.http.x.get"
        service: "cap.services.x.services.get"
      request: {}
      parameters: []
      responses:
        "204":
          msg: "OK"
shared:
  schemas: {}`)
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[http-shape]") {
		t.Fatalf("legacy shape not reported: %v", c.errs)
	}
}

func TestProjectApps(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", `clients:
  admin: { }
  other: { }
`)
	writeCapFile(t, root, "contracts/project.yaml", `apps:
  good:
    kind: api
    client: platform.registry.clients.admin
    timeout_ms: 5000
    generated: { spec: openapi/good.yaml }
  missing_client:
    kind: api
    timeout_ms: 5000
    generated: { spec: openapi/missing.yaml }
  invalid_timeout:
    kind: api
    client: platform.registry.clients.admin
    timeout_ms: 0
    generated: { spec: openapi/invalid.yaml }
  other:
    kind: api
    client: platform.registry.clients.other
    timeout_ms: 5000
    generated: { spec: openapi/other.yaml }
  bad_spec:
    kind: api
    client: platform.registry.clients.admin
    timeout_ms: 5000
    generated: { spec: apix/bad.yaml }
  web:
    kind: web
    generated: { spec: ignored }
`)
	c := &Checker{root: root}
	c.checkProjectApps()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "app missing_client requires client") || !strings.Contains(got, "app invalid_timeout timeout_ms must be a positive integer") || !strings.Contains(got, "app bad_spec generated.spec must start with openapi/") || !strings.Contains(got, "[http-client]") || !strings.Contains(got, "[http-version]") {
		t.Fatalf("project app errors not reported: %v", c.errs)
	}
	if strings.Contains(got, "app good") || strings.Contains(got, "app web") {
		t.Fatalf("valid/web app reported: %v", c.errs)
	}
}

func TestHTTPAuthorizationHeaderAccepted(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    get:
      id: "getX"
      contract:
        id: "cap.protocols.http.x.get"
        service: "cap.services.x.services.get"
      request:
        headers:
          - { name: Authorization, required: true, type: _types.basics.string, description: "token" }
      response:
        "204":
          msg: "OK"
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); strings.Contains(got, "Authorization must be declared via cap.http_route.auth") {
		t.Fatalf("Authorization header rejected: %v", c.errs)
	}
}

func TestHTTPSecurityAuthInjection(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    post:
      id: "postX"
      contract:
        id: "cap.protocols.http.x.post"
        service: "cap.services.x.services.post"
      request: {}
      response:
        "204":
          msg: "OK"
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, httpRouteVersion: "v1", httpRouteVersions: map[string]map[string]bool{"admin": {"v1": true}}, httpRoutes: map[string]httpRoutePolicy{routeEntryKey("admin", "v1", "x", "post"): {Auth: "Bearer"}}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.post": {
			visibility:     "public",
			requiredParams: map[string]bool{"account_id": true},
			paramDecls:     map[string]string{"account_id": "_types.basics.integer"},
		},
	}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); strings.Contains(got, "[http-service-params]") {
		t.Fatalf("auth-injected account_id must not require mapping: %v", c.errs)
	}
}

func TestHTTPSecurityRejectsHTTPAuthParam(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    get:
      id: "getX"
      contract:
        id: "cap.protocols.http.x.get"
        service: "cap.services.x.services.get"
      request:
        query:
          - { name: account_id, type: { type: integer }, required: true, description: "account", to: params.account_id }
      response:
        "204": { msg: "OK" }
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {
			visibility:     "public",
			requiredParams: map[string]bool{"account_id": true},
			paramDecls:     map[string]string{"account_id": "_types.basics.integer"},
		},
	}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "must not map to auth-injected") {
		t.Fatalf("HTTP auth param mapping not rejected: %v", c.errs)
	}
}

func TestHTTPHeadersRule(t *testing.T) {
	c := &Checker{}
	op := map[string]any{
		"parameters": []any{
			map[string]any{"name": "X-Test", "in": "header"},
			map[string]any{"name": "x-test", "in": "header"},
		},
		"responses": map[string]any{
			"200": map[string]any{"headers": map[string]any{"Content-Type": map[string]any{}}},
		},
	}
	c.checkHTTPHeaders("x.yaml", "get", "/x", op, openapispec.HTTPPolicy{}, false)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[http-headers]", "duplicate header", "response 200 Content-Type"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
}

func TestHTTPTransportHeadersRejectedAtSource(t *testing.T) {
	c := &Checker{}
	policy := openapispec.HTTPPolicy{Headers: openapispec.HeaderPolicy{Transport: []string{"Connection", "Content-Length"}}}
	c.checkHTTPHeaders("x.yaml", "get", "/x", map[string]any{
		"parameters": []any{map[string]any{"name": "Connection", "in": "header"}},
	}, policy, false)
	if !strings.Contains(strings.Join(c.errs, "\n"), "transport-managed") {
		t.Fatalf("source transport header not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "http-source-headers")
}

func TestHTTPPathParams(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x/{id}:
    get:
      id: "getX"
      contract:
        id: "cap.protocols.http.x.get"
        service: "cap.services.x.services.get"
      request: {}
      response:
        "204":
          msg: "OK"
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-path-params]") || !strings.Contains(got, "{id}") {
		t.Fatalf("path placeholder mismatch not reported: %v", c.errs)
	}
}

func TestCheckLifecycleDocErrors(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.lifecycles")
	rel := "contracts/capabilities/lifecycles/x.yaml"
	stepIDs := map[string]bool{
		"cap.services.x.services.create.steps.create":       true,
		"cap.services.x.services.delete.steps.soft_delete":  true,
		"cap.services.x.services.activate.steps.transition": true,
	}
	actionSteps := map[string][]string{
		"cap.lifecycles.x.create":               {"cap.services.x.services.create.steps.create"},
		"cap.lifecycles.x.destroy":              {"cap.services.x.services.delete.steps.soft_delete"},
		"cap.lifecycles.x.transitions.activate": {"cap.services.x.services.activate.steps.transition"},
	}
	valid := `id: cap.lifecycles.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
enum: data.enums.x.enums.x_status
states:
  values: [pending, active, deleted]
  initial: pending
  final: [deleted]
subjects:
  - { entity: data.entities.x, field: status }
create:
  requires: [ ]
  implemented_by: [cap.services.x.services.create.steps.create]
destroy:
  requires: [ ]
  implemented_by: [cap.services.x.services.delete.steps.soft_delete]
transitions:
  - id: activate
    description: "a"
    from: [pending]
    to: active
    requires: [ ]
    implemented_by: [cap.services.x.services.activate.steps.transition]
`
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "final with outgoing edge",
			body: strings.Replace(valid, "from: [pending]", "from: [deleted]", 1),
			want: "[lifecycle-exhaustive]",
		},
		{
			name: "unreachable final",
			body: strings.Replace(valid, "destroy:\n  requires: [ ]\n  implemented_by: [cap.services.x.services.delete.steps.soft_delete]\n", "", 1),
			want: "[lifecycle-exhaustive]",
		},
		{
			name: "unknown implemented_by step",
			body: strings.Replace(valid, "implemented_by: [cap.services.x.services.activate.steps.transition]", "implemented_by: [cap.services.missing.services.activate]", 1),
			want: "[lifecycle-anchors]",
		},
		{
			name: "missing create step back-reference",
			body: strings.Replace(valid, "implemented_by: [cap.services.x.services.create.steps.create]", "implemented_by: [cap.services.x.services.other.steps.create]", 1),
			want: "[lifecycle-anchors]",
		},
		{
			name: "state not in status enum",
			body: strings.Replace(valid, "values: [pending, active, deleted]", "values: [pending, broken, deleted]", 1),
			want: "[lifecycle-subject]",
		},
		{
			name: "unknown subject field",
			body: strings.Replace(valid, "field: status", "field: missing", 1),
			want: "[lifecycle-subject]",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			writeCapFile(t, root, rel, tc.body)
			doc, err := loadYAML(filepath.Join(root, rel))
			if err != nil {
				t.Fatal(err)
			}
			c := &Checker{
				root:       root,
				errCodeSet: map[string]bool{"COMMON_INTERNAL": true},
				enumValues: map[string]map[string]bool{"data.enums.x.enums.x_status": {"pending": true, "active": true, "deleted": true}},
				entities:   map[string]*entityInfo{"data.entities.x": {OwnerModule: "platform.registry.modules.x", Primary: "data.tables.x", Fields: []entityFieldInfo{{Name: "Status", JSONName: "status", Type: "data.enums.x.enums.x_status", SourceColumnRef: "data.tables.x.columns.status"}}}},
			}
			c.checkLifecycleDoc(doc, rel, schema, stepIDs, refsFromActionSteps(actionSteps), map[string]map[string]bool{})
			if !strings.Contains(strings.Join(c.errs, "\n"), tc.want) {
				t.Fatalf("want %s, got %v", tc.want, c.errs)
			}
		})
	}
}

func TestCheckLifecycleRequires(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.lifecycles")
	rel := "contracts/capabilities/lifecycles/x.yaml"
	stepIDs := map[string]bool{"cap.services.x.services.activate.steps.transition": true, "cap.services.x.services.create.steps.create": true}
	actionSteps := map[string][]string{"cap.lifecycles.x.transitions.activate": {"cap.services.x.services.activate.steps.transition"}, "cap.lifecycles.x.create": {"cap.services.x.services.create.steps.create"}}
	lifecycleStates := map[string]map[string]bool{
		"cap.lifecycles.x": {"pending": true, "active": true, "deleted": true},
		"cap.lifecycles.y": {"active": true},
	}
	valid := `id: cap.lifecycles.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
enum: data.enums.x.enums.x_status
states:
  values: [pending, active]
  initial: pending
  final: [ ]
subjects:
  - { entity: data.entities.x, field: status }
create:
  requires: [ ]
  implemented_by: [cap.services.x.services.create.steps.create]
transitions:
  - id: activate
    description: "a"
    from: [pending]
    to: active
    requires: [ { lifecycle: cap.lifecycles.y, subject: { entity: data.entities.x, field: status }, states: [active], on_violation: platform.errors.base.errors.COMMON_INTERNAL } ]
    implemented_by: [cap.services.x.services.activate.steps.transition]
`
	check := func(body string) string {
		writeCapFile(t, root, rel, body)
		doc, err := loadYAML(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		c := &Checker{
			root:       root,
			errCodeSet: map[string]bool{"COMMON_INTERNAL": true},
			enumValues: map[string]map[string]bool{"data.enums.x.enums.x_status": {"pending": true, "active": true}},
			lifecycleSubjectDims: map[string]map[string]bool{
				"cap.lifecycles.y": {"data.entities.x\x00status": true},
			},
			entities: map[string]*entityInfo{"data.entities.x": {OwnerModule: "platform.registry.modules.x", Primary: "data.tables.x", Fields: []entityFieldInfo{{
				Name: "Status", JSONName: "status", Type: "data.enums.x.enums.x_status", SourceColumnRef: "data.tables.x.columns.status",
			}}}},
		}
		c.checkLifecycleDoc(doc, rel, schema, stepIDs, refsFromActionSteps(actionSteps), lifecycleStates)
		return strings.Join(c.errs, "\n")
	}

	if got := check(valid); strings.Contains(got, "[lifecycle-requires]") {
		t.Fatalf("valid requires reported: %s", got)
	}
	if got := check(strings.Replace(valid, "cap.lifecycles.y", "cap.lifecycles.missing", 1)); !strings.Contains(got, "[lifecycle-requires]") {
		t.Fatalf("unknown requires lifecycle not reported: %s", got)
	}
	if got := check(strings.Replace(valid, "states: [active]", "states: [missing]", 1)); !strings.Contains(got, "[lifecycle-requires]") {
		t.Fatalf("unknown requires state not reported: %s", got)
	}
	if got := check(strings.Replace(valid, ", on_violation: platform.errors.base.errors.COMMON_INTERNAL", "", 1)); !strings.Contains(got, "requires on_violation") {
		t.Fatalf("missing requires on_violation not reported: %s", got)
	}
	if got := check(strings.Replace(valid, "cap.lifecycles.y", "cap.lifecycles.x", 1)); !strings.Contains(got, "requires itself") {
		t.Fatalf("self requires not reported: %s", got)
	}
	if got := check(strings.Replace(valid, "subject: { entity: data.entities.x, field: status }", "subject: { entity: data.entities.missing, field: status }", 1)); !strings.Contains(got, "not declared by cap.lifecycles.y") {
		t.Fatalf("requires subject not declared by target lifecycle not reported: %s", got)
	}
	if got := check(strings.Replace(valid, "subject: { entity: data.entities.x, field: status }, ", "", 1)); !strings.Contains(got, "requires subject") {
		t.Fatalf("missing requires subject not reported: %s", got)
	}
	repeat := strings.Replace(valid, "requires: [ { lifecycle: cap.lifecycles.y, subject: { entity: data.entities.x, field: status }, states: [active], on_violation: platform.errors.base.errors.COMMON_INTERNAL } ]",
		"requires: [ { lifecycle: cap.lifecycles.y, subject: { entity: data.entities.x, field: status }, states: [active], on_violation: platform.errors.base.errors.COMMON_INTERNAL }, { lifecycle: cap.lifecycles.y, subject: { entity: data.entities.x, field: status }, states: [active], on_violation: platform.errors.base.errors.COMMON_INTERNAL } ]", 1)
	if got := check(repeat); !strings.Contains(got, "repeats lifecycle") {
		t.Fatalf("repeated requires lifecycle not reported: %s", got)
	}
}

func TestCheckLifecycleImplementedByAnchor(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.lifecycles")
	rel := "contracts/capabilities/lifecycles/x.yaml"
	stepIDs := map[string]bool{"cap.services.x.services.create.steps.create": true}
	actionSteps := map[string][]string{"cap.lifecycles.x.create": {"cap.services.x.services.create.steps.create"}}
	body := `id: cap.lifecycles.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
enum: data.enums.x.enums.x_status
states:
  values: [active]
  initial: active
  final: [active]
subjects:
  - { entity: data.entities.x, field: status }
create:
  requires: [ ]
  implemented_by: [cap.services.x.services.create.steps.create]
gates: []
`
	check := func(body string) string {
		writeCapFile(t, root, rel, body)
		doc, err := loadYAML(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		c := &Checker{
			root:       root,
			errCodeSet: map[string]bool{},
			enumValues: map[string]map[string]bool{"data.enums.x.enums.x_status": {"active": true}},
			entities: map[string]*entityInfo{"data.entities.x": {OwnerModule: "platform.registry.modules.x", Primary: "data.tables.x", Fields: []entityFieldInfo{{
				Name: "Status", JSONName: "status", Type: "data.enums.x.enums.x_status", SourceColumnRef: "data.tables.x.columns.status",
			}}}},
		}
		c.checkLifecycleDoc(doc, rel, schema, stepIDs, refsFromActionSteps(actionSteps), map[string]map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	if got := check(body); got != "" {
		t.Fatalf("valid implemented_by reported: %s", got)
	}
	wrong := strings.Replace(body, "cap.services.x.services.create.steps.create", "cap.services.x.services.create.steps.other", 1)
	if got := check(wrong); !strings.Contains(got, "[lifecycle-anchors]") {
		t.Fatalf("unknown implemented_by step not reported: %s", got)
	}
}

func TestCheckWhenLiteralInteger(t *testing.T) {
	c := &Checker{}
	c.checkWhenLiteral("integer", float64(1), "rel", "step", "field")
	if len(c.errs) != 0 {
		t.Fatalf("integral float literal reported: %v", c.errs)
	}
	c.errs = nil
	c.checkWhenLiteral("integer", float64(1.5), "rel", "step", "field")
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-when-types]") {
		t.Fatalf("non-integral float literal not reported: %v", c.errs)
	}
}

func TestCheckWhenLiteralCustomID(t *testing.T) {
	c := &Checker{valueTypes: ValueTypes{
		TypeFamilies: map[string]ValueTypeFamily{"integer": {}},
		CustomTypes: map[string]contractspec.CustomValueType{
			"id": {Type: "_types.basics.integer.64"},
		},
	}}
	c.checkWhenLiteral("id", float64(1), "rel", "step", "field")
	if len(c.errs) != 0 {
		t.Fatalf("integral id literal reported: %v", c.errs)
	}
	c.errs = nil
	c.checkWhenLiteral("id", "one", "rel", "step", "field")
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-when-types]") {
		t.Fatalf("string id literal not reported: %v", c.errs)
	}
}

func TestServiceTypesCompatibleIntegerBits(t *testing.T) {
	c := &Checker{valueTypes: ValueTypes{
		TypeFamilies: map[string]ValueTypeFamily{"integer": {}},
		CustomTypes: map[string]contractspec.CustomValueType{
			"id": {Type: "_types.basics.integer.64"},
		},
	}}
	if c.serviceTypesCompatible("_types.basics.integer", "_types.customs.id") {
		t.Fatal("32-bit integer accepted as 64-bit id")
	}
	if c.serviceTypesCompatible("_types.customs.id", "_types.basics.integer") {
		t.Fatal("64-bit id accepted as 32-bit integer")
	}
	if !c.serviceTypesCompatible("_types.customs.id", "_types.customs.id") {
		t.Fatal("matching id types rejected")
	}
	if !c.serviceTypesCompatible("_types.basics.integer", "_types.basics.integer") {
		t.Fatal("matching integer types rejected")
	}
	if c.serviceTypesCompatible("_types.basics.integer.32", "_types.customs.id") {
		t.Fatal("integer.32 accepted as id (integer.64)")
	}
	if !c.serviceTypesCompatible("_types.basics.integer.64", "_types.customs.id") {
		t.Fatal("integer.64 rejected as id (integer.64)")
	}
	if c.sameServiceType("_types.basics.integer.32", "_types.basics.integer.64") {
		t.Fatal("sameServiceType treats integer.32 and integer.64 as equal")
	}
	if !c.sameServiceType("_types.customs.id", "_types.basics.integer.64") {
		t.Fatal("sameServiceType does not resolve custom id to integer.64")
	}
}

func TestLifecycleRequiresCycle(t *testing.T) {
	c := &Checker{}
	c.checkLifecycleRequiresCycles(map[string][]string{
		"cap.lifecycles.a": {"cap.lifecycles.b"},
		"cap.lifecycles.b": {"cap.lifecycles.a"},
		"cap.lifecycles.c": {"cap.lifecycles.d"},
	})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[lifecycle-requires]") || !strings.Contains(got, "cap.lifecycles.a -> cap.lifecycles.b -> cap.lifecycles.a") {
		t.Fatalf("cycle not reported: %v", c.errs)
	}
	if strings.Contains(got, "cap.lifecycles.c") {
		t.Fatalf("acyclic edge reported: %v", c.errs)
	}
}

func TestLifecycleDimensionConflict(t *testing.T) {
	root := t.TempDir()
	for _, typ := range []string{"cap.services", "feature.flows", "cap.lifecycles", "cap.queues", "cap.crons", "cap.protocols.http"} {
		copyMeta(t, root, typ)
	}
	body := func(id, summary string) string {
		return `id: ` + id + `
summary: "` + summary + `"
owner_module: platform.registry.modules.account
schema_version: 1
stability: draft
do_not: []
enum: data.enums.x.enums.x_status
states:
  values: [active]
  initial: active
subjects:
  - { entity: data.entities.account, field: status }
`
	}
	writeCapFile(t, root, "contracts/capabilities/lifecycles/a.yaml", body("cap.lifecycles.a", "a"))
	writeCapFile(t, root, "contracts/capabilities/lifecycles/b.yaml", body("cap.lifecycles.b", "b"))

	c := &Checker{
		root:       root,
		errCodeSet: map[string]bool{},
		enumValues: map[string]map[string]bool{"data.enums.account.enums.account_status": {"active": true}},
		entities: map[string]*entityInfo{"data.entities.account": {OwnerModule: "platform.registry.modules.account", Primary: "data.tables.account", Fields: []entityFieldInfo{{
			Name: "Status", JSONName: "status", Type: "data.enums.account.enums.account_status", SourceColumnRef: "data.tables.account.columns.status",
		}}}},
	}
	c.checkCapabilities()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[lifecycle-dimension]") {
		t.Fatalf("dimension conflict not reported: %v", c.errs)
	}
}

func TestLifecycleEnumCoverage(t *testing.T) {
	c := &Checker{enumValues: map[string]map[string]bool{"data.enums.x.enums.x": {"a": true, "b": true}}}
	c.checkLifecycleEnumCoverage(
		map[string]map[string]bool{"data.enums.x.enums.x": {"a": true}},
		map[string]map[string]bool{"data.enums.x.enums.x": {"cap.lifecycles.x": true}},
	)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "value b is not declared") || !strings.Contains(got, "[lifecycle-enum-coverage]") {
		t.Fatalf("missing enum value not reported: %v", c.errs)
	}

	c.errs = nil
	c.checkLifecycleEnumCoverage(
		map[string]map[string]bool{"data.enums.x.enums.x": {"a": true, "b": true}},
		map[string]map[string]bool{"data.enums.x.enums.x": {"cap.lifecycles.x": true}},
	)
	if len(c.errs) != 0 {
		t.Fatalf("full coverage reported: %v", c.errs)
	}
}

func TestCheckQueuePayloadRef(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	valid := `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: account, type: data.entities.account, required: true, description: "account" }
    emitted_by: [cap.services.x.services.emit.steps.emit]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.consume
        max_concurrency: 1
        execution_timeout: 30s
`
	writeCapFile(t, root, rel, valid)
	c := &Checker{
		root:           root,
		entities:       map[string]*entityInfo{"data.entities.account": {}},
		methodTypeDefs: map[string]map[string]any{"AuthResult": {}},
	}
	services := map[string]serviceMeta{"cap.services.x.services.consume": {}}
	steps := map[string]bool{"cap.services.x.services.emit.steps.emit": true}
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("valid ref reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, strings.Replace(valid, "data.entities.account", "data.entities.missing", 1))
	c.errs = nil
	c.checkQueuesDoc(schema, services, steps)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-ref]") {
		t.Fatalf("unknown ref not reported: %v", c.errs)
	}
}

func TestCheckQueuesDoc(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	valid := `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer, required: true, description: "id" }
    emitted_by: [cap.services.x.services.emit.steps.emit]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.get
        max_concurrency: 1
        execution_timeout: 30s
        lease_ttl: 1h
`
	writeCapFile(t, root, rel, valid)
	services := map[string]serviceMeta{
		"cap.services.x.services.emit": {},
		"cap.services.x.services.get":  {},
	}
	serviceIDs := map[string]bool{"cap.services.x.services.emit.steps.emit": true}
	c := &Checker{root: root}
	asyncServices := c.checkQueuesDoc(schema, services, serviceIDs)
	if len(c.errs) != 0 {
		t.Fatalf("valid queue reported: %v", c.errs)
	}
	if !asyncServices["cap.services.x.services.get"] {
		t.Fatalf("consumer service not collected: %v", asyncServices)
	}

	writeCapFile(t, root, rel, strings.Replace(valid, "service: cap.services.x.services.get", "service: cap.services.y.services.get", 1))
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	mustContainRule(t, c.errs, "queue-service")

	writeCapFile(t, root, rel, strings.Replace(valid, "emitted_by: [cap.services.x.services.emit.steps.emit]", "emitted_by: [cap.services.x.services.missing.steps.emit]", 1))
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	mustContainRule(t, c.errs, "queue-structure")

	writeCapFile(t, root, rel, strings.Replace(valid, "        service: cap.services.x.services.get", "        service: cap.services.x.services.get\n      - id: consume_again\n        summary: \"x\"\n        service: cap.services.x.services.get", 1))
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate queue created binding for service cap.services.x.services.get") {
		t.Fatalf("duplicate consumer binding not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "queue-service")
}

func TestCheckQueueConsumerPayload(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	valid := `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer, required: true, description: "id" }
      - { id: extra, type: _types.basics.string, required: false, description: "payload 可多出未被消费的字段" }
    emitted_by: [ cap.services.x.services.emit.steps.emit ]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.get
        max_concurrency: 1
        execution_timeout: 30s
      - id: consume_second
        summary: "x"
        service: cap.services.x.services.get2
        max_concurrency: 1
        execution_timeout: 30s
`
	writeCapFile(t, root, rel, valid)
	services := map[string]serviceMeta{
		"cap.services.x.services.emit": {},
		"cap.services.x.services.get": {
			params:         map[string]bool{"ctx": true, "id": true},
			requiredParams: map[string]bool{"id": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer"},
		},
		"cap.services.x.services.get2": {
			params:         map[string]bool{"ctx": true, "id": true},
			requiredParams: map[string]bool{"id": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer"},
		},
	}
	serviceIDs := map[string]bool{"cap.services.x.services.emit.steps.emit": true}
	c := &Checker{root: root}
	c.checkQueuesDoc(schema, services, serviceIDs)
	if len(c.errs) != 0 {
		t.Fatalf("valid consumer payload reported: %v", c.errs)
	}

	services["cap.services.x.services.get"] = serviceMeta{
		params:         map[string]bool{"ctx": true, "missing": true},
		requiredParams: map[string]bool{"missing": true},
		paramDecls:     map[string]string{"missing": "_types.basics.string"},
	}
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "consumer param missing has no payload field") {
		t.Fatalf("consumer param without payload field not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "queue-structure")
}

func TestCheckQueueConsumerEntityPayload(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	writeCapFile(t, root, rel, `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: changed
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: account, type: data.entities.account, required: true, description: "account" }
    emitted_by: [ cap.services.x.services.emit.steps.emit ]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.get
        max_concurrency: 1
        execution_timeout: 30s
`)
	services := map[string]serviceMeta{
		"cap.services.x.services.emit": {},
		"cap.services.x.services.get": {
			params:         map[string]bool{"ctx": true, "id": true, "account": true},
			requiredParams: map[string]bool{"id": true, "account": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer.64", "account": "data.entities.account"},
		},
	}
	c := &Checker{root: root, entities: map[string]*entityInfo{"data.entities.account": {}}}
	c.checkQueuesDoc(schema, services, map[string]bool{"cap.services.x.services.emit.steps.emit": true})
	if len(c.errs) != 0 {
		t.Fatalf("entity payload consumer must not be statically field-matched: %v", c.errs)
	}
}

func TestCheckQueueCommandDoc(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	valid := `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: send
    summary: "x"
    kind: command
    sync_errors: []
    delay: 30m
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "id" }
      - { id: order_id, type: _types.basics.integer, required: true, description: "id" }
    emitted_by: [ cap.services.x.services.issue.steps.emit ]
    consumers:
      - id: send
        summary: "x"
        service: cap.services.x.services.send
        max_concurrency: 1
        execution_timeout: 30s
`
	writeCapFile(t, root, rel, valid)
	services := map[string]serviceMeta{
		"cap.services.x.services.send": {
			params:         map[string]bool{"ctx": true, "id": true, "order_id": true},
			requiredParams: map[string]bool{"id": true, "order_id": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer.64", "order_id": "_types.basics.integer"},
		},
		"cap.services.x.services.issue": {},
	}
	stepIDs := map[string]bool{"cap.services.x.services.send.steps.emit": true, "cap.services.x.services.issue.steps.emit": true}
	c := &Checker{root: root}
	async := c.checkQueuesDoc(schema, services, stepIDs)
	if len(c.errs) != 0 {
		t.Fatalf("valid command reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, strings.Replace(valid, "id: order_id", "id: missing", 1))
	c.checkQueuesDoc(schema, services, stepIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "has no consumer param") {
		t.Fatalf("unknown payload field not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "queue-structure")

	c.errs = nil
	services["cap.services.x.services.send"] = serviceMeta{
		params:         map[string]bool{"ctx": true, "id": true, "order_id": true, "extra": true},
		requiredParams: map[string]bool{"id": true, "order_id": true, "extra": true},
		paramDecls:     map[string]string{"id": "_types.basics.integer.64", "order_id": "_types.basics.integer", "extra": "_types.basics.string"},
	}
	writeCapFile(t, root, rel, valid)
	c.checkQueuesDoc(schema, services, stepIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "consumer param extra has no payload field") {
		t.Fatalf("extra consumer param not reported: %v", c.errs)
	}
	if !async["cap.services.x.services.send"] {
		t.Fatalf("command service not collected: %v", async)
	}

	c.errs = nil
	writeCapFile(t, root, rel, strings.Replace(valid, "emitted_by: [ cap.services.x.services.issue.steps.emit ]", "emitted_by: [ ]", 1))
	c.checkQueuesDoc(schema, services, stepIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[schema.generated-range]") {
		t.Fatalf("empty command emitted_by not reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, strings.Replace(valid, "cap.services.x.services.send", "cap.services.y.services.send", 1))
	c.errs = nil
	c.checkQueuesDoc(schema, map[string]serviceMeta{}, map[string]bool{})
	mustContainRule(t, c.errs, "queue-service")

	writeCapFile(t, root, rel, `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: send
    summary: "x"
    kind: command
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "id" }
    emitted_by: [ cap.services.x.services.issue.steps.emit ]
    consumers:
      - id: first
        summary: "x"
        service: cap.services.x.services.send
        max_concurrency: 1
        execution_timeout: 30s
      - id: second
        summary: "x"
        service: cap.services.x.services.other
        max_concurrency: 1
        execution_timeout: 30s
`)
	c.errs = nil
	c.checkQueuesDoc(schema, map[string]serviceMeta{
		"cap.services.x.services.send": {}, "cap.services.x.services.other": {},
	}, stepIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "command queue must have exactly one consumer") {
		t.Fatalf("multi-consumer command not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "queue-structure")
}

func TestCheckStepQueueTarget(t *testing.T) {
	c := &Checker{queuePayloads: map[string]map[string]payloadField{
		"cap.queues.queues.send": {"order_id": {typ: "_types.basics.integer", required: true}},
	}}
	step := map[string]any{"queue": "cap.queues.queues.send"}
	input := map[string]any{"order_id": "params.order_id"}
	c.checkStepQueueTarget(step, input, "x.yaml", "emit", map[string]bool{"cap.queues.queues.send": true}, stepTypeContext{})
	if len(c.errs) != 0 {
		t.Fatalf("queue ref rejected: %v", c.errs)
	}

	c.errs = nil
	c.checkStepQueueTarget(map[string]any{}, input, "x.yaml", "emit", map[string]bool{"cap.queues.queues.send": true}, stepTypeContext{})
	mustContainRule(t, c.errs, "service-step-target")

	c.errs = nil
	c.checkStepQueueTarget(step, input, "x.yaml", "emit", map[string]bool{}, stepTypeContext{})
	mustContainRule(t, c.errs, "service-ref")
}

func TestCheckQueueShape(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	valid := `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer, required: true, description: "id" }
    emitted_by: [cap.services.x.services.get.steps.emit]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.get
        max_concurrency: 1
        execution_timeout: 30s
`
	writeCapFile(t, root, rel, valid)
	services := map[string]serviceMeta{"cap.services.x.services.get": {}}
	serviceIDs := map[string]bool{"cap.services.x.services.get.steps.emit": true}
	c := &Checker{root: root}
	c.checkQueuesDoc(schema, services, serviceIDs)
	if len(c.errs) != 0 {
		t.Fatalf("valid file reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues: []
`)
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	if len(c.errs) != 0 {
		t.Fatalf("empty queues must be allowed: %v", c.errs)
	}

	writeCapFile(t, root, rel, valid+`  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer, required: true, description: "id" }
    emitted_by: [cap.services.x.services.get.steps.emit]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.get
        max_concurrency: 1
        execution_timeout: 30s
`)
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[schema.unique]") {
		t.Fatalf("duplicate queue id not reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, strings.Replace(valid, "emitted_by: [cap.services.x.services.get.steps.emit]", "emitted_by: []", 1))
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[schema.generated-range]") {
		t.Fatalf("empty queue emitted_by not reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, strings.Replace(valid, `        service: cap.services.x.services.get`, `        service: cap.services.x.services.get
      - id: consume
        summary: "x"
        service: cap.services.x.services.get`, 1))
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[schema.unique]") {
		t.Fatalf("duplicate consumer id not reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, strings.Replace(valid, `summary: "x"`, "summary: \"x\"\nowner_module: platform.registry.modules.x", 1))
	c.errs = nil
	c.checkQueuesDoc(schema, services, serviceIDs)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[schema.unknown-field]") {
		t.Fatalf("owner_module must be rejected: %v", c.errs)
	}
}

func TestCheckCronsDoc(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.crons")
	rel := "contracts/capabilities/crons.yaml"
	valid := `id: cap.crons
summary: "x"
schema_version: 1
stability: draft
do_not: []
crons:
  - id: cleanup
    summary: "x"
    sync_errors: []
    service: cap.services.x.services.get
    start_by: [cap.services.x.services.get.steps.entry]
    stop_by: []
    schedule: "*/15 0-6 1,15 * 1-5"
    timezone: UTC
    misfire: skip
    overlap: forbid
    max_concurrency: 1
    execution_timeout: 10m
    lease_ttl: 20m
`
	writeCapFile(t, root, rel, valid)
	services := map[string]serviceMeta{"cap.services.x.services.get": {}}
	c := &Checker{root: root}
	c.checkCronsDoc(schema, services)
	if len(c.errs) != 0 {
		t.Fatalf("valid cron reported: %v", c.errs)
	}

	for _, bad := range []string{"0 * * *", "60 * * * *", "0 24 * * *", "0 0 0 * *", "0 0 * 13 *", "0 0 * * 8", "*/0 * * * *"} {
		writeCapFile(t, root, rel, strings.Replace(valid, `"*/15 0-6 1,15 * 1-5"`, `"`+bad+`"`, 1))
		c.errs = nil
		c.checkCronsDoc(schema, services)
		if !strings.Contains(strings.Join(c.errs, "\n"), "[cron-schedule]") {
			t.Fatalf("bad cron %q not reported: %v", bad, c.errs)
		}
	}

	writeCapFile(t, root, rel, strings.Replace(valid, "cap.services.x.services.get", "cap.services.x.services.missing", 1))
	c.errs = nil
	c.checkCronsDoc(schema, services)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[cron-service]") {
		t.Fatalf("unknown cron service not reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, valid+`  - id: cleanup_again
    summary: "x"
    sync_errors: []
    service: cap.services.x.services.get
    schedule: "0 * * * *"
    timezone: UTC
    misfire: skip
    overlap: forbid
    max_concurrency: 1
    execution_timeout: 10m
    lease_ttl: 20m
`)
	c.errs = nil
	c.checkCronsDoc(schema, services)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[cron-structure]") {
		t.Fatalf("duplicate cron service not reported: %v", c.errs)
	}
}

func TestHTTPJobServiceBinding(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
owner_module: "platform.registry.modules.x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /job:
    post:
      id: "job"
      contract:
        id: "cap.protocols.http.x.job"
        service: "cap.services.x.services.job"
      request: {}
      response:
        "200":
          msg: "ok"
shared:
  schemas: {}`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.job": {visibility: "public", paramTypes: map[string]bool{}},
	}, map[string]bool{}, map[string]bool{"cap.services.x.services.job": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[async-service]") {
		t.Fatalf("job service http binding not reported: %v", c.errs)
	}
}

func TestHTTPDocStructure(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.protocols.http")
	rel := "contracts/capabilities/protocols/http/x.yaml"
	writeCapFile(t, root, rel, `id: "cap.http.x"
summary: "x"
schema_version: 1
stability: "draft"
paths:
  /x:
    get:
      id: get
      service: "cap.services.x.services.get"
      request: {}
      response:
        "200":
          msg: "OK"

    post:
      id: get
      service: "cap.services.x.services.get"
      request: {}
      response:
        "200":
          msg: "OK"
default_error_responses:
  - 418
  - 503`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/y.yaml", `id: "cap.http.x"
summary: "x"
schema_version: 1
stability: "draft"
paths:
  /x:
    get:
      id: get
      service: "cap.services.x.services.get"
      request: {}
      response:
        "200":
          msg: "OK"
`)
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get.steps.emit": {visibility: "public", paramTypes: map[string]bool{}},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`id "cap.http.x" must be "cap.protocols.http.x"`,
		"duplicate operationId",
		"[http-file]",
		"[http-operation]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestServiceDocConventions(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.services")
	rel := "contracts/capabilities/services/x.yaml"
	writeCapFile(t, root, rel, `id: cap.services.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
schemas: {}
services:
  - id: get
    summary: "x"
    visibility: public
    tx_mode: read_only
    params:
      - {name: id, type: _types.basics.integer}
    returns:
      - {name: err, type: error}
      - {name: value, type: _types.basics.string}
    steps:
      - id: load
        kind: logic
        summary: "x"
        output: []
`)
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, errCodeSet: map[string]bool{}, permissionSet: map[string]bool{}}
	c.checkServiceDoc(doc, rel, schema, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"params[0] must be ctx",
		"returns must end with err error",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestLogicRulesValidated(t *testing.T) {
	c := &Checker{}
	doc := map[string]any{
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "t", "kind": "logic", "summary": "x",
			"lifecycles": []any{"cap.lifecycles.x.transitions.t"},
			"rules":      []any{map[string]any{"rule": "feature.flows.x.rules.missing"}},
			"output":     []any{},
			"errors":     []any{},
		}},
	}
	c.checkServiceItem(doc, "contracts/capabilities/services/x.yaml", "cap.services.x.services.get", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{},
		map[string]bool{"cap.lifecycles.x.transitions.t": true}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "unknown rule feature.flows.x.rules.missing") {
		t.Fatalf("logic rule not validated: %v", c.errs)
	}
}

func TestHTTPResponseCodes(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.protocols.http")
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
owner_client: platform.registry.clients.admin
owner_module: platform.registry.modules.account
schema_version: 1
stability: "draft"
do_not: []
mount:
  resources: [ x ]
  services: [ cap.services.x.services.get ]
paths:
  admin:
    v1:
      x:
        get:
          summary: "x"
          service: "cap.services.x.services.get"
          request: {}
          response:
            "204":
              code: 0
              msg: "OK"
            "409":
              code: 2001
              msg: "conflict"
            "422":
              code: 2002
              msg: "unprocessable"
          used_by: []
          x-typo: true`)
	c := &Checker{root: root,
		wireErrSet:       map[string]bool{"platform.errors.x.errors.X": true, "platform.errors.x.errors.Y": true},
		backendErrFull:   map[string]bool{},
		httpRouteVersion: "v1",
	}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public", errors: map[string]bool{}},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown operation extension x-typo",
		"status 422 + code 2002 is not a platform.protocol.http.response.errors entry",
		"[http-errors]",
		"[http-operation]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestQueryErrorPropagation(t *testing.T) {
	query := &queryInfo{
		ID:     "data.queries.x.queries.q",
		File:   "contracts/data/queries/x.yaml",
		Errors: []string{"platform.errors.x.errors.A"},
	}
	base := func(step map[string]any) map[string]any {
		if _, ok := step["rules"]; !ok {
			step["rules"] = []any{}
		}
		return map[string]any{
			"summary": "x",
			"tx_mode": "required",
			"steps":   []any{step},
		}
	}
	check := func(t *testing.T, doc map[string]any) []string {
		t.Helper()
		c := &Checker{
			errCodeSet: map[string]bool{"A": true, "B": true},
			queries:    map[string]*queryInfo{"data.queries.x.queries.q": query},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run.steps.emit", "x", map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return c.errs
	}
	want := func(t *testing.T, errs []string, text string) {
		t.Helper()
		if !strings.Contains(strings.Join(errs, "\n"), text) {
			t.Fatalf("want %q, got %v", text, errs)
		}
	}

	t.Run("query step carries query errors", func(t *testing.T) {
		doc := base(map[string]any{
			"id": "run", "kind": "query", "summary": "x",
			"query": "data.queries.x.queries.q",
			"errors": []any{map[string]any{
				"error": "platform.errors.x.errors.A", "sources": []any{"data.queries.x.queries.q"},
			}},
		})
		if errs := check(t, doc); len(errs) != 0 {
			t.Fatalf("valid query error reported: %v", errs)
		}
	})

	t.Run("query step must declare query errors", func(t *testing.T) {
		doc := base(map[string]any{
			"id": "run", "kind": "query", "summary": "x",
			"query": "data.queries.x.queries.q",
		})
		want(t, check(t, doc), "missing error platform.errors.x.errors.A")
	})

	t.Run("query step may add local errors", func(t *testing.T) {
		doc := base(map[string]any{
			"id": "run", "kind": "query", "summary": "x",
			"query": "data.queries.x.queries.q",
			"errors": []any{
				map[string]any{"error": "platform.errors.x.errors.A", "sources": []any{"data.queries.x.queries.q"}},
				map[string]any{"error": "platform.errors.x.errors.B", "sources": []any{"self"}},
			},
		})
		if errs := check(t, doc); len(errs) != 0 {
			t.Fatalf("local query error rejected: %v", errs)
		}
	})
}

func TestServiceSchemaTemplate(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.services")
	rel := "contracts/capabilities/services/x.yaml"
	writeCapFile(t, root, rel, `id: cap.services.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
schemas:
  XInput:
    kind: _types.schemas.object
    properties:
      - id: nested
        schema:
          kind: _types.schemas.object
          properties:
            - { id: id, schema: { type: _types.basics.integer }, description: "id" }
            - id: typo
              schema:
                type: _types.basics.string
                bogus: 1
              description: "typo"
        description: "nested"
services:
  - id: get
    summary: "x"
    visibility: public
    params:
      - {name: ctx, type: context.Context}
      - {name: input, type: XInput}
    returns:
      - {name: err, type: error}
      - {name: value, type: _types.basics.string}
    tx_mode: read_only
    steps:
      - {id: load, kind: logic, summary: "x", errors: [], output: []}
`)
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, errCodeSet: map[string]bool{}, permissionSet: map[string]bool{}}
	c.checkServiceDoc(doc, rel, schema, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, `unknown schema key "bogus"`) {
		t.Fatalf("nested schema node not rejected: %v", c.errs)
	}
}

func TestServiceSchemaKeyOrder(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.services")
	rel := "contracts/capabilities/services/x.yaml"
	writeCapFile(t, root, rel, `id: cap.services.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
schemas:
  XInput:
    kind: _types.schemas.object
    properties:
      - id: nested
        description: "nested"
        schema:
          kind: _types.schemas.object
          properties:
            - { id: id, schema: { type: _types.basics.integer }, description: "id" }
services:
  - id: get
    summary: "x"
    visibility: public
    params:
      - {name: ctx, type: context.Context}
      - {name: input, type: XInput}
    returns:
      - {name: err, type: error}
      - {name: value, type: _types.basics.string}
    tx_mode: read_only
    steps:
      - {id: load, kind: logic, summary: "x", errors: [], output: []}
`)
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, errCodeSet: map[string]bool{}, permissionSet: map[string]bool{}}
	c.checkServiceDoc(doc, rel, schema, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "schema.field-order") {
		t.Fatalf("schema key order not enforced: %v", c.errs)
	}
}

func TestSchemaEmptyTypeAndRef(t *testing.T) {
	c := &Checker{nodeKinds: map[string]SchemaKind{
		"scalar": {Keys: []contractspec.Field{{Name: "type"}}},
		"ref":    {Keys: []contractspec.Field{{Name: "type"}}},
	}}
	c.validateSchemaNode(map[string]any{"type": ""}, "x")
	c.validateSchemaNode(map[string]any{"type": ""}, "y")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "x: schema node must have exactly one of kind or type") ||
		!strings.Contains(got, "y: schema node must have exactly one of kind or type") {
		t.Fatalf("empty type/kind accepted: %v", c.errs)
	}
}

func TestSchemaPropertyDefault(t *testing.T) {
	propertyKeys := []contractspec.Field{
		{Name: "name", Type: "_types.basics.string"},
		{Name: "schema", Types: []string{"object", "array", "scalar", "ref"}},
		{Name: "default", Type: "_types.basics.any"},
		{Name: "description", Type: "_types.basics.string"},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"object": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "properties", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: propertyKeys},
			}},
			"scalar": {Keys: []contractspec.Field{{Name: "type", Type: "_types.basics.string"}}},
			"ref":    {Keys: []contractspec.Field{{Name: "type", Type: "_types.basics.string"}}},
		},
		propertyKeys: propertyKeys,
		valueTypes: contractspec.ValueTypes{
			TypeFamilies: map[string]contractspec.ValueTypeFamily{
				"integer": {Description: "integer"},
			},
		},
		enumIDs: map[string]bool{"data.enums.mode.enums.mode": true},
		enumValues: map[string]map[string]bool{
			"data.enums.mode.enums.mode": {"a": true, "b": true},
		},
	}
	c.validateSchemaNode(map[string]any{
		"kind": "_types.schemas.object",
		"properties": []any{
			map[string]any{"name": "ok_enum", "schema": map[string]any{"type": "data.enums.mode.enums.mode"}, "default": "a", "description": "ok"},
			map[string]any{"name": "bad_enum", "schema": map[string]any{"type": "data.enums.mode.enums.mode"}, "default": "z", "description": "bad"},
			map[string]any{"name": "bad_int", "schema": map[string]any{"type": "_types.basics.integer"}, "default": "x", "description": "bad"},
		},
	}, "x")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`x.properties[1].default: z is not a value of data.enums.mode.enums.mode`,
		`x.properties[2].default: must be integer for type integer`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
	if strings.Contains(got, "x.properties[0].default") {
		t.Fatalf("valid enum default rejected: %v", c.errs)
	}
}

func TestSchemaNestedValueIsValidated(t *testing.T) {
	propertyKeys := []contractspec.Field{
		{Name: "id", Type: "_types.basics.string", Required: true},
		{Name: "schema", Types: []string{"object", "array", "scalar", "ref"}, Required: true},
		{Name: "description", Type: "_types.basics.string", Required: true},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"object": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "properties", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: propertyKeys},
			}},
			"array": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "items", Types: []string{"object", "array", "scalar", "ref"}},
			}},
		},
		propertyKeys: propertyKeys,
	}
	c.validateSchemaNode(map[string]any{"kind": "_types.schemas.array", "items": 42}, "a")
	c.validateSchemaNode(map[string]any{
		"kind": "_types.schemas.object",
		"properties": []any{
			map[string]any{"name": "x", "schema": 42, "description": "x"},
		},
	}, "o")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"a.items: must be a schema object",
		"o.properties[0].schema: must be a schema object",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
}

func TestSchemaTypesConstraint(t *testing.T) {
	propertyKeys := []contractspec.Field{
		{Name: "name", Type: "_types.basics.string", Required: true},
		{Name: "schema", Types: []string{"scalar"}, Required: true},
		{Name: "description", Type: "_types.basics.string", Required: true},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"object": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "properties", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: propertyKeys},
			}},
			"scalar": {Keys: []contractspec.Field{{Name: "type", Type: "_types.basics.string"}}},
		},
		propertyKeys: propertyKeys,
		valueTypes: contractspec.ValueTypes{
			TypeFamilies: map[string]contractspec.ValueTypeFamily{
				"string": {Description: "string"},
			},
		},
	}
	c.validateSchemaNode(map[string]any{
		"kind": "_types.schemas.object",
		"properties": []any{
			map[string]any{"name": "ok", "schema": map[string]any{"type": "_types.basics.string"}, "description": "ok"},
			map[string]any{"name": "bad", "schema": map[string]any{"kind": "_types.schemas.object", "properties": []any{}}, "description": "bad"},
		},
	}, "x")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "x.properties[1].schema: schema kind object is not allowed here (allowed: [scalar])") {
		t.Fatalf("types constraint not enforced: %v", c.errs)
	}
	if strings.Contains(got, "x.properties[0].schema") {
		t.Fatalf("valid scalar rejected: %v", c.errs)
	}
}

func TestValidateFieldTypesSchemaKinds(t *testing.T) {
	cases := []struct {
		name  string
		field Field
		valid bool
	}{
		{"valid kinds", Field{Name: "x", Types: []string{"_types.schemas.object", "_types.schemas.scalar"}}, true},
		{"valid map", Field{Name: "x", Type: "_types.structures.map", Types: []string{"_types.schemas.object"}}, true},
		{"valid types with required", Field{Name: "x", Types: []string{"_types.schemas.object"}, Required: true}, true},
		{"unknown kind", Field{Name: "x", Types: []string{"object", "bogus"}}, false},
		{"duplicate kind", Field{Name: "x", Types: []string{"_types.schemas.object", "_types.schemas.object"}}, false},
		{"empty types", Field{Name: "x", Types: []string{}}, false},
		{"type and types", Field{Name: "x", Type: "_types.basics.string", Types: []string{"_types.schemas.scalar"}}, false},
		{"map without types", Field{Name: "x", Type: "_types.structures.map"}, false},
		{"types with pattern", Field{Name: "x", Types: []string{"_types.schemas.scalar"}, Pattern: "^a$"}, false},
		{"types multi with default", Field{Name: "x", Types: []string{"_types.schemas.scalar", "_types.schemas.object"}, Default: 1}, false},
		{"unique_key on non list", Field{Name: "x", Type: "_types.basics.string", UniqueKey: "name"}, false},
		{"unique_key on list", Field{Name: "x", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: []Field{{Name: "name", Type: "_types.basics.string"}}}, true},
		{"unique_key non string", Field{Name: "x", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: []Field{{Name: "name", Type: "_types.basics.integer.32"}}}, false},
	}
	for _, tc := range cases {
		err := validateFieldTypes([]Field{tc.field}, testValueTypes(), false)
		if tc.valid && err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.name, err)
		}
		if !tc.valid && err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
}

func TestObjectValidation(t *testing.T) {
	propertyKeys := []contractspec.Field{
		{Name: "id", Type: "_types.basics.string", Required: true},
		{Name: "schema", Types: []string{"object", "array", "scalar", "ref"}, Required: true},
		{Name: "description", Type: "_types.basics.string", Required: true},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"object": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "properties", Type: "_types.structures.list<_types.structures.object>", ItemFields: propertyKeys},
				{Name: "validation", Type: "_types.structures.list<_types.structures.object>", ItemFields: []contractspec.Field{
					{Name: "rule", Type: "_types.basics.string", Required: true},
					{Name: "message", Type: "_types.basics.string", Required: true},
				}},
			}},
			"scalar": {Keys: []contractspec.Field{{Name: "type", Type: "_types.basics.string"}}},
		},
		propertyKeys: propertyKeys,
	}
	c.validateSchemaNode(map[string]any{
		"kind": "_types.schemas.object",
		"properties": []any{
			map[string]any{"id": "status", "schema": map[string]any{"type": "_types.basics.string"}, "description": "状态"},
			map[string]any{"id": "own_type", "schema": map[string]any{"type": "_types.basics.string"}, "description": "归属"},
		},
		"validation": []any{
			map[string]any{"rule": "input.status != null || input.own_type != null", "message": "至少一个条件"},
			map[string]any{"rule": "input.missing == 1", "message": "未知属性"},
			map[string]any{"rule": "input.status ==", "message": "语法错误"},
		},
	}, "x")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"x.validation[1].rule: unknown property missing",
		"x.validation[2].rule: missing right operand",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
	if strings.Contains(got, "x.validation[0]") {
		t.Fatalf("valid rule rejected: %v", c.errs)
	}
}

func TestNodeValidationKinds(t *testing.T) {
	ruleKeys := []contractspec.Field{
		{Name: "rule", Type: "_types.basics.string", Required: true},
		{Name: "message", Type: "_types.basics.string", Required: true},
	}
	propertyKeys := []contractspec.Field{
		{Name: "name", Type: "_types.basics.string", Required: true},
		{Name: "schema", Types: []string{"scalar", "object", "array", "ref"}, Required: true},
		{Name: "description", Type: "_types.basics.string", Required: true},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"object": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "properties", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: propertyKeys},
				{Name: "validation", Type: "_types.structures.list<_types.structures.object>", ItemFields: ruleKeys},
			}},
			"array": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "items", Types: []string{"scalar"}},
				{Name: "validation", Type: "_types.structures.list<_types.structures.object>", ItemFields: ruleKeys},
			}},
			"scalar": {Keys: []contractspec.Field{
				{Name: "type", Type: "_types.basics.string"},
				{Name: "validation", Type: "_types.structures.list<_types.structures.object>", ItemFields: ruleKeys},
			}},
			"ref": {Keys: []contractspec.Field{
				{Name: "type", Type: "_types.basics.string"},
				{Name: "validation", Type: "_types.structures.list<_types.structures.object>", ItemFields: ruleKeys},
			}},
		},
		propertyKeys:   propertyKeys,
		methodTypeDefs: map[string]map[string]any{"cap.services.x.services.schemas.X": {"kind": "_types.schemas.object"}},
		valueTypes: contractspec.ValueTypes{
			TypeFamilies: map[string]contractspec.ValueTypeFamily{"string": {Description: "string"}},
		},
	}
	c.validateSchemaNode(map[string]any{"type": "_types.basics.string", "validation": []any{
		map[string]any{"rule": "value != null", "message": "ok"},
	}}, "scalar_ok")
	c.validateSchemaNode(map[string]any{"type": "_types.basics.string", "validation": []any{
		map[string]any{"rule": "value.x != null", "message": "bad"},
	}}, "scalar_bad")
	c.validateSchemaNode(map[string]any{"type": "cap.services.x.services.schemas.X", "validation": []any{
		map[string]any{"rule": "value.status != null", "message": "ok"},
	}}, "ref_ok")
	c.validateSchemaNode(map[string]any{"kind": "_types.schemas.array", "items": map[string]any{"type": "_types.basics.string"}, "validation": []any{
		map[string]any{"rule": "value.x != null", "message": "bad"},
	}}, "array_bad")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"scalar_bad.validation[0].rule: scalar nodes may only reference value",
		"array_bad.validation[0].rule: array nodes may only reference value",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
	if strings.Contains(got, "scalar_ok") || strings.Contains(got, "ref_ok") {
		t.Fatalf("valid rules rejected: %v", c.errs)
	}
}

func TestRefValidationEntityPath(t *testing.T) {
	ruleKeys := []contractspec.Field{
		{Name: "rule", Type: "_types.basics.string"},
		{Name: "message", Type: "_types.basics.string"},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"ref": {Keys: []contractspec.Field{
				{Name: "type", Type: "_types.basics.string"},
				{Name: "validation", Type: "_types.structures.list<_types.structures.object>", ItemFields: ruleKeys},
			}},
		},
		entities: map[string]*entityInfo{
			"data.entities.account": {Fields: []entityFieldInfo{
				{Name: "Status", JSONName: "status", Type: "data.enums.account.enums.account_status"},
				{Name: "Own", JSONName: "own", Type: "data.entities.own"},
			}},
			"data.entities.own": {Fields: []entityFieldInfo{
				{Name: "Kind", JSONName: "kind"},
			}},
		},
		enumValues: map[string]map[string]bool{
			"data.enums.account.enums.account_status": {"pending": true, "active": true},
		},
	}
	c.validateSchemaNode(map[string]any{
		"type": "data.entities.account",
		"validation": []any{
			map[string]any{"rule": "value.status != \"active\"", "message": "ok enum"},
			map[string]any{"rule": "value.own.kind == 1", "message": "ok nested"},
			map[string]any{"rule": "value.own.missing == 1", "message": "bad nested"},
			map[string]any{"rule": "value.missing == 1", "message": "bad"},
			map[string]any{"rule": "value.status.x == 1", "message": "bad traverse"},
			map[string]any{"rule": "value.status == \"deleted\"", "message": "bad enum"},
			map[string]any{"rule": "value.own == \"x\"", "message": "bad entity compare"},
			map[string]any{"rule": "value.own == null", "message": "ok null"},
		},
	}, "x")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"x.validation[2].rule: unknown entity field missing",
		"x.validation[3].rule: unknown entity field missing",
		"x.validation[4].rule: status is not an entity; cannot traverse",
		`x.validation[5].rule: "deleted" is not a value of data.enums.account.enums.account_status`,
		"x.validation[6].rule: value.own is an entity; compare with null only",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
	for _, idx := range []string{"x.validation[0]", "x.validation[1]", "x.validation[7]"} {
		if strings.Contains(got, idx) {
			t.Fatalf("valid rule rejected (%s): %v", idx, c.errs)
		}
	}
}

func TestSchemaCycle(t *testing.T) {
	c := &Checker{methodTypeDefs: map[string]map[string]any{
		"cap.services.x.services.schemas.A": {"kind": "_types.schemas.object", "properties": []any{
			map[string]any{"name": "b", "schema": map[string]any{"type": "cap.services.x.services.schemas.B"}, "description": "b"},
		}},
		"cap.services.x.services.schemas.B": {"kind": "_types.schemas.object", "properties": []any{
			map[string]any{"name": "a", "schema": map[string]any{"type": "cap.services.x.services.schemas.A"}, "description": "a"},
		}},
	}}
	c.checkSchemaCycles()
	if !strings.Contains(strings.Join(c.errs, "\n"), "schema.cycle") {
		t.Fatalf("cycle not reported: %v", c.errs)
	}
}

func TestCustomTypeParamConsistency(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "data.tables")
	if schema.ValueTypes.CustomTypes == nil {
		schema.ValueTypes.CustomTypes = map[string]CustomValueType{}
	}
	schema.ValueTypes.CustomTypes["bad"] = CustomValueType{
		Type:        "_types.basics.string",
		Description: "bad",
		Params:      map[string]any{"min_len": 10, "max_len": 5},
	}
	c := &Checker{}
	c.checkSharedTypes(schema)
	if !strings.Contains(strings.Join(c.errs, "\n"), "family-length") {
		t.Fatalf("custom type length mismatch not reported: %v", c.errs)
	}
}

func TestSchemaFieldSpecs(t *testing.T) {
	propertyKeys := []contractspec.Field{
		{Name: "name", Type: "_types.basics.string"},
		{Name: "schema", Types: []string{"object", "array", "scalar", "ref"}},
		{Name: "required", Type: "_types.basics.boolean"},
		{Name: "nullable", Type: "_types.basics.boolean"},
		{Name: "read_only", Type: "_types.basics.boolean"},
		{Name: "write_only", Type: "_types.basics.boolean"},
		{Name: "default", Type: "_types.basics.any"},
		{Name: "description", Type: "_types.basics.string"},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"object": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "properties", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: propertyKeys},
			}},
			"scalar": {Keys: []contractspec.Field{
				{Name: "type", Type: "_types.basics.string"},
			}},
		},
		propertyKeys: propertyKeys,
		valueTypes: contractspec.ValueTypes{
			TypeFamilies: map[string]contractspec.ValueTypeFamily{
				"string": {Description: "string"},
			},
		},
	}
	c.validateSchemaNode(map[string]any{
		"kind": "_types.schemas.object",
		"properties": []any{
			map[string]any{
				"name":        "id",
				"schema":      map[string]any{"type": "_types.basics.string"},
				"nullable":    "yes",
				"description": "id",
				"read_only":   true,
				"write_only":  true,
			},
			map[string]any{
				"name":        "id",
				"schema":      map[string]any{"type": "_types.basics.string"},
				"description": "duplicate",
			},
			map[string]any{
				"name":        "ok",
				"schema":      map[string]any{"type": "_types.basics.string"},
				"description": "missing schema field",
				"required":    "yes",
			},
			map[string]any{
				"name":        "ro_default",
				"schema":      map[string]any{"type": "_types.basics.string"},
				"description": "read_only with default",
				"read_only":   true,
				"default":     "x",
			},
		},
		"read_only": true,
	}, "x")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"x.properties[0].nullable: must be boolean",
		"read_only and write_only cannot both be true",
		`x.properties[1]: duplicate "id"`,
		"x.properties[2].required: must be boolean",
		`x: "read_only" is a property key and must not appear on a schema node`,
		"x.properties[3]: read_only must not declare default",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
}

func TestSchemaPropertyRequiresSchemaAndDescription(t *testing.T) {
	propertyKeys := []contractspec.Field{
		{Name: "id", Type: "_types.basics.string", Required: true},
		{Name: "schema", Types: []string{"object", "array", "scalar", "ref"}, Required: true},
		{Name: "description", Type: "_types.basics.string", Required: true},
	}
	c := &Checker{
		nodeKinds: map[string]SchemaKind{
			"object": {Keys: []contractspec.Field{
				{Name: "kind", Type: "_types.basics.string"},
				{Name: "properties", Type: "_types.structures.list<_types.structures.object>", UniqueKey: "name", ItemFields: propertyKeys},
			}},
		},
		propertyKeys: propertyKeys,
	}
	c.validateSchemaNode(map[string]any{
		"kind": "_types.schemas.object",
		"properties": []any{
			map[string]any{"name": "id"},
		},
	}, "x")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`x.properties[0]: missing required field "schema"`,
		`x.properties[0]: missing required field "description"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
}

func TestServiceStepRuleIDs(t *testing.T) {
	baseStep := func(kind string) map[string]any {
		return map[string]any{
			"id": "s", "kind": kind, "summary": "x",
			"input": []any{}, "output": []any{}, "errors": []any{},
			"rules": []any{}, "goto": "$end",
		}
	}
	cases := []struct {
		name string
		step map[string]any
		want string
	}{
		{"target", baseStep("query"), "service-step-target"},
		{"shape", func() map[string]any { s := baseStep("logic"); delete(s, "rules"); return s }(), "service-step-shape"},
		{"fields", func() map[string]any { s := baseStep("logic"); s["query"] = "data.queries.x.queries.q"; return s }(), "service-step-fields"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{errCodeSet: map[string]bool{}, permissionSet: map[string]bool{}}
			doc := map[string]any{
				"id": "get", "summary": "x", "visibility": "public", "tx_mode": "read_only",
				"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
				"returns": []any{map[string]any{"id": "err", "type": "error"}},
				"steps":   []any{tc.step},
			}
			c.checkServiceItem(doc, "contracts/capabilities/services/x.yaml", "cap.services.x.services.get", "x",
				map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
			got := strings.Join(c.errs, "\n")
			if !strings.Contains(got, "["+tc.want+"]") {
				t.Fatalf("want [%s], got:\n%s", tc.want, got)
			}
		})
	}
}

func TestServiceInputRuleIDs(t *testing.T) {
	tc := stepTypeContext{doc: map[string]any{"params": []any{
		map[string]any{"id": "id", "type": "_types.basics.integer"},
		map[string]any{"id": "maybe", "type": "integer", "nullable": true},
	}}}
	q := &queryInfo{
		ID: "data.queries.x.queries.q", File: "x",
		Params: []queryParam{
			{Name: "ctx", Type: "context.Context"},
			{Name: "id", Type: "integer"},
			{Name: "maybe", Type: "integer", Nullable: true},
		},
	}
	cases := []struct {
		name  string
		q     *queryInfo
		input map[string]any
		want  string
	}{
		{"name", q, map[string]any{"id": "params.id", "extra": "params.id"}, "service-input-name"},
		{"nullable", q, map[string]any{"id": "params.maybe"}, "service-input-nullable"},
		{"required", q, map[string]any{}, "service-input-required"},
		{"type", &queryInfo{ID: "data.queries.x.queries.q", File: "x", Params: []queryParam{{Name: "ctx", Type: "context.Context"}, {Name: "id", Type: "_types.basics.string"}}}, map[string]any{"id": "params.id"}, "service-input-type"},
		{"default", nil, nil, "service-param-default"},
	}
	for _, tcCase := range cases {
		t.Run(tcCase.name, func(t *testing.T) {
			c := &Checker{errCodeSet: map[string]bool{}, permissionSet: map[string]bool{}}
			if tcCase.name == "default" {
				c.checkServiceParamDefault(map[string]any{"id": "id", "type": "integer", "default": 1}, "x", "get")
			} else {
				c.checkQueryInput(tcCase.input, tcCase.q, tcCase.q.ID, "x", "s", tc)
			}
			got := strings.Join(c.errs, "\n")
			if !strings.Contains(got, "["+tcCase.want+"]") {
				t.Fatalf("want [%s], got:\n%s", tcCase.want, got)
			}
		})
	}
}

func TestHTTPServiceReturnMissing(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    get:
      id: "getX"
      contract:
        id: "cap.protocols.http.x.get"
        service: "cap.services.x.services.get"
      request: {}
      response:
        "200":
          msg: "OK"
          headers:
            - { name: Content-Type, required: true, value: application/json, description: "响应体媒体类型" }
          data:
            kind: json
            type:
              type: "object"
              additionalProperties: false
              x-service-return: "data.entities.missing"
      `)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public", returns: map[string]returnType{}},
	}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[http-service-return]") {
		t.Fatalf("missing service return not reported: %v", c.errs)
	}
}

func TestHTTPClientAndConsumer(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.protocols.http")
	writeHTTPPolicyLegacy(t, root, `clients: [admin]
body_types: { json: application/json, form: application/x-www-form-urlencoded, multipart: multipart/form-data, text: text/plain, binary: application/octet-stream }
error_responses:
  always: [400, 409, 503]
components:
  responses:
    ServiceUnavailable:
      description: "503"
`)
	writeCapFile(t, root, "contracts/project.yaml", `apps:
  admin:
    kind: api
    client: admin
    includes: [cap.protocols.http.x]
`)
	writeCapFile(t, root, "contracts/features/pages/x.yaml", `id: feature.pages.x
actions: {}
`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount:
  path: /
paths:
  /ok:
    get:
      summary: "x"
      id: ok
      service: cap.services.x.services.get
      used_by: [feature.pages.x]
      request: {}
      response:
        "204":
          msg: "OK"
  /open:
    get:
      summary: "x"
      id: open
      service: cap.services.x.services.open
      request: {}
      response:
        "204":
          msg: "OK"
  /orphan:
    get:
      summary: "x"
      id: orphan
      service: cap.services.x.services.orphan
      request: {}
      response:
        "204":
          msg: "OK"
  /missing:
    get:
      summary: "x"
      id: missing
      service: cap.services.x.services.get
      request: {}
      response:
        "204":
          msg: "OK"
`)
	c := &Checker{root: root, strictHTTP: true}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get":    {visibility: "public"},
		"cap.services.x.services.open":   {visibility: "public"},
		"cap.services.x.services.orphan": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[http-consumer]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPBodyTypesMismatch(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{}
	c.checkHTTPBodyTypes(schema, map[string]string{"json": "application/json"})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[http-body-types]") {
		t.Fatalf("body type drift not reported: %v", c.errs)
	}
}

func TestHTTPOperationFieldOrder(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
mount: { path: / }
paths:
  /x:
    get:
      service: cap.services.x.services.get
      summary: "x"
      request: { headers: [] }
      response:
        "204": { msg: "OK" }
      used_by: [feature.pages.x]
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, strictHTTP: true}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "field summary must come before service") {
		t.Fatalf("operation field order not reported: %v", c.errs)
	}
}

func TestHTTPPathsValidation(t *testing.T) {
	root := t.TempDir()
	c := &Checker{root: root, httpRouteVersion: "v1", httpRouteVersions: map[string]map[string]bool{"web": {"v1": true}}}
	clients := map[string]bool{"admin": true}
	c.checkHTTPPaths("x.yaml", map[string]any{
		"owner_client": "platform.registry.clients.admin",
		"paths": map[string]any{
			"web": map[string]any{
				"v2": map[string]any{
					"account": map[string]any{"get": map[string]any{}},
				},
			},
		},
	}, clients)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-client]") || !strings.Contains(got, "must equal owner_client") {
		t.Fatalf("client mismatch not reported: %v", c.errs)
	}
	if !strings.Contains(got, "[http-version]") || !strings.Contains(got, "missing current version") {
		t.Fatalf("missing current version not reported: %v", c.errs)
	}
	if !strings.Contains(got, "is not declared in cap.http_route for client web") {
		t.Fatalf("unused version not reported: %v", c.errs)
	}
}

func TestHTTPMountServices(t *testing.T) {
	c := &Checker{}
	services := map[string]serviceMeta{
		"cap.services.x.services.get": {module: "platform.registry.modules.account"},
	}
	c.checkHTTPMountServices("x.yaml", openapispec.HTTPMount{Services: []string{"cap.services.x.services.get", "cap.services.x.services.missing"}}, "platform.registry.modules.account", services, map[string]bool{"cap.services.x.services.get": true})
	mustContainRule(t, c.errs, "http-mount")

	c.errs = nil
	c.checkHTTPMountServices("x.yaml", openapispec.HTTPMount{Services: []string{"cap.services.x.services.get"}}, "platform.registry.modules.other", services, map[string]bool{"cap.services.x.services.get": true})
	mustContainRule(t, c.errs, "http-module")

	c.errs = nil
	c.checkHTTPMountServices("x.yaml", openapispec.HTTPMount{Services: []string{"cap.services.x.services.get"}}, "platform.registry.modules.account", services, map[string]bool{
		"cap.services.x.services.get":   true,
		"cap.services.x.services.other": true,
	})
	if !strings.Contains(strings.Join(c.errs, "\n"), "mount.services is missing cap.services.x.services.other") {
		t.Fatalf("missing mount service not reported: %v", c.errs)
	}
}

func TestHTTPFormBody(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount: { path: / }
paths:
  /x:
    post:
      id: create
      service: cap.services.x.services.create
      summary: "x"
      used_by: [feature.pages.x]
      request:
        headers:
          - { name: Content-Type, required: true, value: application/x-www-form-urlencoded, description: "body" }
        body:
          kind: form
          fields:
            - { name: username, type: _types.basics.string, required: true, description: "name", to: params.input.username }
      response:
        "204": { msg: "OK" }
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, valueTypes: ValueTypes{TypeFamilies: map[string]ValueTypeFamily{"string": {}}}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {
			visibility:     "public",
			requiredParams: map[string]bool{"input": true},
			paramDecls:     map[string]string{"input": "cap.services.x.services.schemas.Input"},
			typeSchemas: map[string]map[string]any{
				"cap.services.x.services.schemas.Input": {"properties": []any{
					map[string]any{"id": "username", "schema": map[string]any{"type": "_types.basics.string"}, "required": true},
				}},
			},
		},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if strings.Contains(got, "[http-service-params]") || strings.Contains(got, "[http-service-type]") {
		t.Fatalf("valid form body rejected: %v", c.errs)
	}
}

func TestHTTPFormBodyMissingRequiredField(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount: { path: / }
paths:
  /x:
    post:
      id: create
      service: cap.services.x.services.create
      summary: "x"
      used_by: [feature.pages.x]
      request:
        headers:
          - { name: Content-Type, required: true, value: application/x-www-form-urlencoded, description: "body" }
        body:
          kind: form
          fields:
            - { name: username, type: _types.basics.string, required: true, description: "name", to: params.input.username }
      response:
        "204": { msg: "OK" }
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, valueTypes: ValueTypes{TypeFamilies: map[string]ValueTypeFamily{"string": {}}}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {
			visibility:     "public",
			requiredParams: map[string]bool{"input": true},
			paramDecls:     map[string]string{"input": "cap.services.x.services.schemas.Input"},
			typeSchemas: map[string]map[string]any{
				"cap.services.x.services.schemas.Input": {"properties": []any{
					map[string]any{"id": "username", "schema": map[string]any{"type": "_types.basics.string"}, "required": true},
					map[string]any{"id": "nickname", "schema": map[string]any{"type": "_types.basics.string"}, "required": true},
				}},
			},
		},
	}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "form field nickname is required") {
		t.Fatalf("missing required form field not reported: %v", c.errs)
	}
}

func TestHTTPTextRequestBody(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount: { path: / }
paths:
  /x:
    post:
      id: post
      service: cap.services.x.services.post
      summary: "x"
      request:
        headers:
          - { name: Content-Type, required: true, value: text/plain, description: "body" }
        body:
          kind: text
          type: _types.basics.string
          to: params.input
      response:
        "204": { msg: "OK" }
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, valueTypes: ValueTypes{TypeFamilies: map[string]ValueTypeFamily{"string": {}}}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.post": {
			visibility:     "public",
			requiredParams: map[string]bool{"input": true},
			paramDecls:     map[string]string{"input": "_types.basics.string"},
		},
	}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); strings.Contains(got, "[http-service-type]") || strings.Contains(got, "[http-service-params]") {
		t.Fatalf("valid text request body rejected: %v", c.errs)
	}
}

func TestHTTPBinaryResponseBody(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount: { path: / }
paths:
  /x:
    get:
      id: get
      service: cap.services.x.services.get
      summary: "x"
      request: {}
      response:
        "200":
          msg: "OK"
          headers:
            - { name: Content-Type, required: true, value: application/octet-stream, description: "body" }
          data:
            kind: binary
            type: _types.basics.string
            from: cap.services.x.services.get.returns.data
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, valueTypes: ValueTypes{TypeFamilies: map[string]ValueTypeFamily{"string": {}}}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {
			visibility: "public",
			returns:    map[string]returnType{"data": {typ: "_types.basics.string"}},
		},
	}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); strings.Contains(got, "[http-service-return]") || strings.Contains(got, "[http-service-type]") {
		t.Fatalf("valid binary response body rejected: %v", c.errs)
	}
}

func TestHTTPRequiredBody(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount: { path: / }
paths:
  /x:
    post:
      id: create
      service: cap.services.x.services.create
      summary: "x"
      used_by: [feature.pages.x]
      request:
        headers:
          - { name: Content-Type, required: true, value: application/json, description: "请求体媒体类型" }
        body:
          kind: json
          type: cap.services.x.services.schemas.Input
          required: false
          to: "params.input"
      response:
        "204": { msg: "OK" }
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {
			visibility:     "public",
			requiredParams: map[string]bool{"input": true},
			paramDecls:     map[string]string{"input": "cap.services.x.services.schemas.Input"},
			paramTypes:     map[string]bool{"cap.services.x.services.schemas.Input": true},
		},
	}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "requestBody must be required") {
		t.Fatalf("optional body for required service param not reported: %v", c.errs)
	}
}

func TestHTTPDuplicateServiceBinding(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
owner_client: platform.registry.clients.admin
mount:
  path: /x
  services: [ cap.services.x.services.get ]
paths:
  /a:
    get:
      summary: "a"
      service: cap.services.x.services.get
      request: { headers: [] }
      response:
        "204": { msg: OK }
      used_by: [ ]
  /b:
    get:
      summary: "b"
      service: cap.services.x.services.get
      request: { headers: [] }
      response:
        "204": { msg: OK }
      used_by: [ ]
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, strictHTTP: true}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {visibility: "public"},
	}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "bound by 2 operations") {
		t.Fatalf("duplicate service binding not reported: %v", c.errs)
	}
}

func TestHTTPStatusCodes(t *testing.T) {
	c := &Checker{}
	c.checkHTTPStatusCodes("x.yaml", "get", "/x", map[string]any{
		"200": map[string]any{"description": "ok"},
		"418": map[string]any{"description": "teapot"},
	}, httpPolicy{
		ErrorCodes: openapispec.ErrorCodePolicy{Status: map[int]openapispec.StatusMappingRule{
			200: {When: "ok"},
			400: {When: "bad", OpenAPIComponents: "BadRequest"},
		}},
	})
	if !strings.Contains(strings.Join(c.errs, "\n"), "status 418") || !strings.Contains(strings.Join(c.errs, "\n"), "[http-status]") {
		t.Fatalf("unlisted status not reported: %v", c.errs)
	}
}

func TestCustomTypeNameCollision(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "data.tables")
	if schema.ValueTypes.CustomTypes == nil {
		schema.ValueTypes.CustomTypes = map[string]CustomValueType{}
	}
	schema.ValueTypes.CustomTypes["object"] = CustomValueType{Type: "_types.basics.string", Description: "bad"}
	schema.ValueTypes.CustomTypes["ref"] = CustomValueType{Type: "_types.basics.string", Description: "bad"}
	c := &Checker{}
	c.checkSharedTypes(schema)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"_types.customs.object: name collides with a structure", "_types.customs.ref: name collides with a schema kind"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %v", want, c.errs)
		}
	}
}

func TestHTTPHeaderKinds(t *testing.T) {
	doc := map[string]any{
		"paths": map[string]any{
			"admin": map[string]any{
				"v1": map[string]any{
					"x": map[string]any{
						"get": map[string]any{
							"request": map[string]any{
								"headers": []any{
									map[string]any{"name": "Authorization", "required": true, "value": "v"},
									map[string]any{"name": "X-Both", "required": true, "value": "v", "type": "_types.basics.string"},
									map[string]any{"name": "X-None", "required": true},
									map[string]any{"name": "X-Empty", "required": true, "value": ""},
								},
							},
							"response": map[string]any{
								"200": map[string]any{
									"headers": []any{
										map[string]any{"name": "X-Ok", "required": true, "type": "_types.basics.string"},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	c := &Checker{}
	c.checkHTTPHeaderKinds("x.yaml", doc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"exactly one of value/type", "X-None", "X-Both", "X-Empty", "value must not be empty", "Authorization must declare type, not a fixed value"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	if strings.Contains(got, "X-Ok") {
		t.Fatalf("valid headers reported: %v", c.errs)
	}
}

func TestHTTPHeaderKindsResponseAuth(t *testing.T) {
	doc := map[string]any{
		"paths": map[string]any{
			"admin": map[string]any{
				"v1": map[string]any{
					"x": map[string]any{
						"get": map[string]any{
							"request": map[string]any{
								"headers": []any{
									map[string]any{"name": "Authorization", "required": true, "value": "v"},
								},
							},
							"response": map[string]any{
								"200": []any{
									map[string]any{
										"headers": []any{
											map[string]any{"name": "X-Auth", "required": true, "auth": "Bearer"},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	c := &Checker{}
	c.checkHTTPHeaderKinds("x.yaml", doc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"response.200.headers[0] (X-Auth): header must declare exactly one of value/type", "Authorization must declare type, not a fixed value"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
}

func TestHTTPResponseHeaderFromAndValue(t *testing.T) {
	doc := map[string]any{
		"paths": map[string]any{
			"admin": map[string]any{
				"v1": map[string]any{
					"x": map[string]any{
						"get": map[string]any{
							"request": map[string]any{"headers": []any{}},
							"response": map[string]any{
								"200": []any{map[string]any{"headers": []any{
									map[string]any{"name": "X-Ok-From", "required": true, "type": "_types.basics.string", "from": "cap.services.x.services.get.returns.url"},
									map[string]any{"name": "X-Ok-Value", "required": true, "value": "fixed"},
									map[string]any{"name": "X-From-No-Type", "required": true, "from": "cap.services.x.services.get.returns.url"},
									map[string]any{"name": "X-Both-From-Value", "required": true, "type": "_types.basics.string", "from": "cap.services.x.services.get.returns.url", "value": "fixed"},
									map[string]any{"name": "X-Both-Type-Value", "required": true, "type": "_types.basics.string", "value": "fixed"},
								}}},
							},
						},
					},
				},
			},
		},
	}
	c := &Checker{}
	c.checkHTTPHeaderKinds("x.yaml", doc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"X-From-No-Type): response header from requires type",
		"X-Both-From-Value): response header must declare from or value, not both",
		"X-Both-Type-Value): response header must declare value or type, not both",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, c.errs)
		}
	}
	for _, name := range []string{"X-Ok-From", "X-Ok-Value"} {
		if strings.Contains(got, name) {
			t.Fatalf("valid response header %s reported: %v", name, c.errs)
		}
	}
}

func TestStorageSupportedNotSupportedDisjoint(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `supported_engines: [postgres]
not_supported_topologies: [sharding]
id_generation_methods: [auto_increment]
tables:
  postgres:
    webseed:
      x: { table: data.tables.x, id_generation: auto_increment, description: "x" }
`
	if err := os.WriteFile(filepath.Join(dir, "storage.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root}
	c.checkStorage(map[string]string{"data.tables.x": "x.yaml"}, nil)
	if strings.Contains(strings.Join(c.errs, "\n"), "cannot be both supported and not_supported") {
		t.Fatalf("disjoint engines reported: %v", c.errs)
	}
}

func TestStorageWithoutNotSupported(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/data/storage.yaml", `supported_engines: [postgres]
id_generation_methods: [auto_increment]
tables:
  postgres:
    webseed:
      x: { table: data.tables.x, id_generation: auto_increment, description: "x" }
`)
	c := &Checker{root: root}
	c.checkStorage(map[string]string{"data.tables.x": "x.yaml"}, nil)
	if strings.Contains(strings.Join(c.errs, "\n"), "cannot be both supported and not_supported") {
		t.Fatalf("missing not_supported_topologies reported: %v", c.errs)
	}
}

func TestCanonicalTypeRef(t *testing.T) {
	c := &Checker{valueTypes: ValueTypes{CustomTypes: map[string]contractspec.CustomValueType{
		"id":         {Type: "_types.basics.integer.64"},
		"page_limit": {Type: "_types.basics.integer.32"},
		"money":      {Type: "_types.basics.decimal"},
	}}}
	cases := []struct {
		in   string
		want string
	}{
		{"_types.basics.integer.64", "integer.64"},
		{"*_types.basics.integer.64", "integer.64"},
		{"_types.structures.list<_types.basics.integer.64>", "List<integer.64>"},
		{"List<_types.basics.integer.64>", "List<integer.64>"},
		{"_types.structures.set<_types.basics.integer.64>", "set<integer.64>"},
		{"_types.structures.array<_types.basics.integer.64>", "array<integer.64>"},
		{"_types.structures.map<_types.basics.integer.64>", "map<integer.64>"},
		{"_types.basics.integer.32", "integer.32"},
		{"_types.customs.page_limit", "integer.32"},
		{"_types.customs.money", "decimal"},
		{"data.enums.x.enums.x", "data.enums.x.enums.x"},
		{"_types.schemas.object", "object"},
		{"data.tables.x.columns.id", "data.tables.x.columns.id"},
		{"_types.structures.map<_types.structures.list<_types.structures.set<_types.basics.integer.64>>>", "map<List<set<integer.64>>>"},
	}
	for _, tc := range cases {
		if got := c.canonicalTypeRef(tc.in); got != tc.want {
			t.Fatalf("canonicalTypeRef(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if !c.sameServiceType("*_types.basics.integer.64", "_types.basics.integer.64") {
		t.Fatal("pointer id must equal integer.64")
	}
	if !c.sameServiceType("_types.structures.list<_types.basics.integer.64>", "List<_types.basics.integer.64>") {
		t.Fatal("list of custom id must equal List<integer.64>")
	}
	if !c.sameServiceType("_types.structures.map<_types.basics.integer.64>", "_types.structures.map<_types.basics.integer.64>") {
		t.Fatal("map of custom id must equal map of integer.64")
	}
	if c.sameServiceType("_types.structures.set<_types.basics.integer.64>", "_types.structures.set<_types.basics.integer.32>") {
		t.Fatal("set of integer.64 must not equal set of integer.32")
	}
	if c.sameServiceType("data.tables.x.columns.id", "_types.basics.integer.64") {
		t.Fatal("column ref must not equal a type ref")
	}
	if !c.sameServiceType(
		"_types.structures.map<_types.structures.list<_types.structures.set<_types.basics.integer.64>>>",
		"_types.structures.map<_types.structures.list<_types.structures.set<_types.basics.integer.64>>>",
	) {
		t.Fatal("nested generic custom id must equal nested generic integer.64")
	}
}

func TestHTTPIntegerBits(t *testing.T) {
	c := &Checker{valueTypes: ValueTypes{
		TypeFamilies: map[string]ValueTypeFamily{"integer": {}, "string": {}},
		CustomTypes: map[string]contractspec.CustomValueType{
			"id":          {Type: "_types.basics.integer.64"},
			"page_offset": {Type: "_types.basics.integer.32"},
		},
	}}
	cases := []struct {
		httpType    string
		serviceType string
		mismatch    bool
		httpBits    int
		serviceBits int
	}{
		{"_types.basics.integer.32", "_types.basics.integer.64", true, 32, 64},
		{"_types.basics.integer.64", "_types.basics.integer.64", false, 64, 64},
		{"_types.customs.page_offset", "_types.basics.integer.32", false, 32, 32},
		{"_types.customs.page_offset", "_types.basics.integer.64", true, 32, 64},
		{"_types.basics.string", "_types.basics.integer.32", false, 0, 0},
		{"_types.basics.integer.32", "_types.basics.timestamp.long", false, 0, 0},
	}
	for _, tc := range cases {
		hb, sb, bad := c.httpIntegerBits(tc.httpType, tc.serviceType)
		if hb != tc.httpBits || sb != tc.serviceBits || bad != tc.mismatch {
			t.Fatalf("httpIntegerBits(%q, %q) = (%d,%d,%t), want (%d,%d,%t)", tc.httpType, tc.serviceType, hb, sb, bad, tc.httpBits, tc.serviceBits, tc.mismatch)
		}
	}
}

func TestHTTPQueryIntegerBits(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount: { path: /x }
paths:
  /items:
    get:
      id: get
      summary: "x"
      service: cap.services.x.services.get
      request:
        query:
          - { name: id, type: _types.basics.integer.32, required: true, description: "id", to: params.id }
      response:
        204: { msg: "OK" }
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, valueTypes: ValueTypes{
		TypeFamilies: map[string]ValueTypeFamily{"integer": {}},
		CustomTypes: map[string]contractspec.CustomValueType{
			"id": {Type: "_types.basics.integer.64"},
		},
	}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.get": {
			visibility:     "public",
			requiredParams: map[string]bool{"id": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer.64"},
		},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-service-params]") || !strings.Contains(got, "integer bits 32") || !strings.Contains(got, "bits 64") {
		t.Fatalf("query integer width mismatch not reported: %v", c.errs)
	}
}

func TestHTTPFormIntegerBits(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
mount: { path: / }
paths:
  /x:
    post:
      id: create
      service: cap.services.x.services.create
      summary: "x"
      used_by: [feature.pages.x]
      request:
        headers:
          - { name: Content-Type, required: true, value: application/x-www-form-urlencoded, description: "body" }
        body:
          kind: form
          fields:
            - { name: sort, type: _types.basics.integer.64, required: true, description: "sort", to: params.input.sort }
      response:
        204: { msg: "OK" }
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, valueTypes: ValueTypes{
		TypeFamilies: map[string]ValueTypeFamily{"integer": {}},
		CustomTypes: map[string]contractspec.CustomValueType{
			"id": {Type: "_types.basics.integer.64"},
		},
	}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {
			visibility:     "public",
			requiredParams: map[string]bool{"input": true},
			paramDecls:     map[string]string{"input": "cap.services.x.services.schemas.Input"},
			typeSchemas: map[string]map[string]any{
				"cap.services.x.services.schemas.Input": {"properties": []any{
					map[string]any{"id": "sort", "schema": map[string]any{"type": "_types.basics.integer.32"}, "required": true},
				}},
			},
		},
	}, map[string]bool{}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-service-params]") || !strings.Contains(got, "form field sort integer bits 64") || !strings.Contains(got, "bits 32") {
		t.Fatalf("form integer width mismatch not reported: %v", c.errs)
	}
}

func TestServiceUsedByMismatch(t *testing.T) {
	c := &Checker{
		serviceUsedBy: map[string]map[string]bool{
			"cap.services.a.services.svc": {"cap.services.b.services.call": true},
		},
		serviceUsedByDeclared: map[string]map[string]bool{
			"cap.services.a.services.svc": {"cap.services.b.services.other": true},
		},
	}
	c.checkServiceUsedBy()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-used-by]") {
		t.Fatalf("service.used_by mismatch not reported: %v", c.errs)
	}
}

func TestServiceUsedByUnion(t *testing.T) {
	c := &Checker{
		serviceUsedBy: map[string]map[string]bool{
			"cap.services.a.services.svc": {
				"cap.protocols.http.x.get":                    true,
				"cap.queues.queues.created.consumers.consume": true,
				"cap.services.b.services.call":                true,
			},
		},
		serviceUsedByDeclared: map[string]map[string]bool{
			"cap.services.a.services.svc": {
				"cap.protocols.http.x.get":                    true,
				"cap.queues.queues.created.consumers.consume": true,
				"cap.services.b.services.call":                true,
			},
		},
	}
	c.checkServiceUsedBy()
	if len(c.errs) != 0 {
		t.Fatalf("matching union rejected: %v", c.errs)
	}
}

func TestLifecycleGateValues(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.lifecycles")
	rel := "contracts/capabilities/lifecycles/x.yaml"
	writeCapFile(t, root, rel, `id: cap.lifecycles.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: []
enum: data.enums.x.enums.x_status
states:
  values: [pending, active]
  initial: pending
  final: [active]
gates:
  - id: admin
    values: [admin, owner]
    implemented_by: [cap.services.x.services.run.steps.run]
`)
	doc, err := loadYAML(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, valueTypes: ValueTypes{TypeFamilies: map[string]ValueTypeFamily{"string": {}}}, errCodeSet: map[string]bool{}}
	c.lifecycleStates = map[string]map[string]bool{"cap.lifecycles.x": {"pending": true, "active": true}}
	c.checkLifecycleDoc(doc, rel, schema,
		map[string]bool{"cap.services.x.services.run.steps.run": true},
		map[string][]stepLifecycleRef{"cap.services.x.services.run.steps.run": {
			{Ref: "cap.lifecycles.x.gates.admin", Kind: "gates"},
		}}, c.lifecycleStates)
	if strings.Contains(strings.Join(c.errs, "\n"), "[lifecycle-gates]") {
		t.Fatalf("independent gate rejected: %v", c.errs)
	}
}

func TestCronMarker(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.crons")
	svc := "cap.services.x.services.handler"
	start := "cap.services.x.services.watch.steps.start"
	stop := "cap.services.x.services.watch.steps.stop"
	doc := func(startBy, stopBy string) string {
		return fmt.Sprintf(`id: cap.crons
summary: "x"
schema_version: 1
stability: draft
do_not: []
crons:
  - id: cleanup
    summary: "x"
    sync_errors: []
    service: %s
    start_by: %s
    stop_by: %s
    schedule: "*/5 * * * *"
    timezone: UTC
    misfire: skip
    overlap: forbid
    max_concurrency: 1
    execution_timeout: 10m
    lease_ttl: 20m
`, svc, startBy, stopBy)
	}
	stepSet := func(ids ...string) map[string]bool {
		out := map[string]bool{}
		for _, id := range ids {
			out[id] = true
		}
		return out
	}
	cronKey := "cap.crons.crons.cleanup"
	check := func(startBy, stopBy string, startSteps, stopSteps map[string]map[string]bool, ids map[string]bool) []string {
		t.Helper()
		writeCapFile(t, root, "contracts/capabilities/crons.yaml", doc(startBy, stopBy))
		c := &Checker{
			root:           root,
			cronStartSteps: startSteps,
			cronStopSteps:  stopSteps,
			serviceStepIDs: ids,
		}
		c.checkCronsDoc(schema, map[string]serviceMeta{svc: {}})
		return c.errs
	}
	if errs := check("["+start+"]", "[]",
		map[string]map[string]bool{cronKey: stepSet(start)},
		map[string]map[string]bool{},
		stepSet(start),
	); len(errs) != 0 {
		t.Fatalf("valid start_by reported: %v", errs)
	}
	if errs := check("[]", "[]", map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]bool{}); !strings.Contains(strings.Join(errs, "\n"), "min_items 1") {
		t.Fatalf("empty start_by not reported: %v", errs)
	}
	if errs := check("[system]", "[]", map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]bool{}); !strings.Contains(strings.Join(errs, "\n"), "[cron-marker]") {
		t.Fatalf("system start_by not reported: %v", errs)
	}
	errs := check("["+start+"]", "[]",
		map[string]map[string]bool{cronKey: stepSet(stop)},
		map[string]map[string]bool{},
		stepSet(start, stop),
	)
	mustContainRule(t, errs, "cron-marker")
	if !strings.Contains(strings.Join(errs, "\n"), "start_by is missing "+stop) {
		t.Fatalf("missing start_by entry not reported: %v", errs)
	}
	if errs := check("["+start+"]", "["+stop+"]",
		map[string]map[string]bool{cronKey: stepSet(start)},
		map[string]map[string]bool{cronKey: stepSet(stop)},
		stepSet(start, stop),
	); len(errs) != 0 {
		t.Fatalf("valid stop_by reported: %v", errs)
	}
	if errs := check("["+start+"]", "["+start+"]",
		map[string]map[string]bool{cronKey: stepSet(start)},
		map[string]map[string]bool{cronKey: stepSet(stop)},
		stepSet(start, stop),
	); !strings.Contains(strings.Join(errs, "\n"), "stop_by "+start+" is not a kind=cron_stop step") {
		t.Fatalf("wrong stop_by entry not reported: %v", errs)
	}
	if errs := check("["+start+"]", "[]",
		map[string]map[string]bool{cronKey: stepSet(start)},
		map[string]map[string]bool{},
		map[string]bool{},
	); !strings.Contains(strings.Join(errs, "\n"), "unknown start_by step") {
		t.Fatalf("unknown start_by step not reported: %v", errs)
	}
	if errs := check("[system]", "[system]",
		map[string]map[string]bool{},
		map[string]map[string]bool{},
		map[string]bool{},
	); !strings.Contains(strings.Join(errs, "\n"), "[schema.pattern]") {
		t.Fatalf("stop_by system not reported: %v", errs)
	}
	if errs := check("[system]", "[]",
		map[string]map[string]bool{},
		map[string]map[string]bool{cronKey: stepSet(stop)},
		stepSet(stop),
	); !strings.Contains(strings.Join(errs, "\n"), "stop_by is missing "+stop) {
		t.Fatalf("missing stop_by entry not reported: %v", errs)
	}
}

func TestQueueCommandEmittedByReverse(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: notify
    summary: "x"
    kind: command
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
    emitted_by: [cap.services.x.services.emit.steps.send]
    consumers:
      - id: notify
        summary: "x"
        service: cap.services.x.services.consume
        max_concurrency: 1
        execution_timeout: 30s
`)
	c := &Checker{
		root: root,
		serviceQueueSteps: map[string]map[string]bool{
			"cap.queues.queues.notify": {
				"cap.services.x.services.emit.steps.send":  true,
				"cap.services.x.services.emit.steps.retry": true,
			},
		},
	}
	c.checkQueuesDoc(schema, map[string]serviceMeta{"cap.services.x.services.consume": {}}, map[string]bool{
		"cap.services.x.services.emit.steps.send":  true,
		"cap.services.x.services.emit.steps.retry": true,
	})
	if !strings.Contains(strings.Join(c.errs, "\n"), "emitted_by is missing cap.services.x.services.emit.steps.retry") {
		t.Fatalf("missing command emitter not reported: %v", c.errs)
	}
}

func TestQueueEventEmittedByReverse(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: account_id, type: _types.basics.string, required: true, description: "账号 ID" }
    emitted_by: [cap.services.x.services.create.steps.emit_a]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.consume
        max_concurrency: 1
        execution_timeout: 30s
`)
	c := &Checker{
		root: root,
		serviceQueueSteps: map[string]map[string]bool{
			"cap.queues.queues.created": {
				"cap.services.x.services.create.steps.emit_a": true,
				"cap.services.x.services.create.steps.emit_b": true,
			},
		},
	}
	c.checkQueuesDoc(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {}, "cap.services.x.services.consume": {},
	}, map[string]bool{
		"cap.services.x.services.create.steps.emit_a": true,
		"cap.services.x.services.create.steps.emit_b": true,
	})
	if !strings.Contains(strings.Join(c.errs, "\n"), "emitted_by is missing cap.services.x.services.create.steps.emit_b") {
		t.Fatalf("missing emitter not reported: %v", c.errs)
	}

	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: account_id, type: _types.basics.string, required: true, description: "账号 ID" }
    emitted_by: [cap.services.x.services.create.steps.emit_b]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.consume
        max_concurrency: 1
        execution_timeout: 30s
`)
	c = &Checker{
		root: root,
		serviceQueueSteps: map[string]map[string]bool{
			"cap.queues.queues.created": {"cap.services.x.services.create.steps.emit_a": true},
		},
	}
	c.checkQueuesDoc(schema, map[string]serviceMeta{
		"cap.services.x.services.create": {}, "cap.services.x.services.consume": {},
	}, map[string]bool{
		"cap.services.x.services.create.steps.emit_a": true,
		"cap.services.x.services.create.steps.emit_b": true,
	})
	mustContainRule(t, c.errs, "queue-structure")
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not a kind=queue step targeting this queue") {
		t.Fatalf("non-queue emitter not reported: %v", c.errs)
	}
}

func TestQueueCommandCrossQueueConsumerAllowed(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: first
    summary: "x"
    kind: command
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: order_id, type: _types.basics.integer, required: true, description: "id" }
    emitted_by: [cap.services.x.services.emit.steps.a]
    consumers:
      - id: handle
        summary: "x"
        service: cap.services.x.services.handle
        max_concurrency: 1
        execution_timeout: 30s
  - id: second
    summary: "x"
    kind: command
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: order_id, type: _types.basics.integer, required: true, description: "id" }
    emitted_by: [cap.services.x.services.emit.steps.b]
    consumers:
      - id: handle
        summary: "x"
        service: cap.services.x.services.handle
        max_concurrency: 1
        execution_timeout: 30s
`)
	steps := map[string]bool{
		"cap.services.x.services.emit.steps.a": true,
		"cap.services.x.services.emit.steps.b": true,
	}
	services := map[string]serviceMeta{
		"cap.services.x.services.handle": {
			params:         map[string]bool{"ctx": true, "id": true, "order_id": true},
			requiredParams: map[string]bool{"id": true, "order_id": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer.64", "order_id": "_types.basics.integer"},
		},
		"cap.services.x.services.emit": {},
	}
	c := &Checker{root: root}
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("same service consuming two identical command queues must be allowed: %v", c.errs)
	}
}

func TestQueueCommandZeroConsumers(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: send
    summary: "x"
    kind: command
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
    emitted_by: [cap.services.x.services.emit.steps.emit]
    consumers: []
`)
	c := &Checker{root: root}
	c.checkQueuesDoc(schema, map[string]serviceMeta{"cap.services.x.services.emit": {}}, map[string]bool{"cap.services.x.services.emit.steps.emit": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "command queue must have exactly one consumer") {
		t.Fatalf("zero-consumer command not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "queue-structure")
}

func TestQueuePayloadIdentity(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	valid := `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: created
    summary: "x"
    kind: event
    sync_errors: []
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: account_id, type: _types.basics.integer.64, required: true, description: "账号 ID" }
    emitted_by: [cap.services.x.services.emit.steps.emit]
    consumers:
      - id: consume
        summary: "x"
        service: cap.services.x.services.get
        max_concurrency: 1
        execution_timeout: 30s
`
	writeCapFile(t, root, rel, valid)
	services := map[string]serviceMeta{
		"cap.services.x.services.emit": {},
		"cap.services.x.services.get": {
			params:         map[string]bool{"ctx": true, "id": true, "account_id": true},
			requiredParams: map[string]bool{"id": true, "account_id": true},
			paramDecls:     map[string]string{"id": "_types.basics.integer.64", "account_id": "_types.basics.integer.64"},
		},
	}
	steps := map[string]bool{"cap.services.x.services.emit.steps.emit": true}
	c := &Checker{root: root}
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("valid payload identity reported: %v", c.errs)
	}

	badFirst := strings.Replace(valid,
		"      - { id: id, type: _types.basics.integer.64, required: true, description: \"message id\" }\n      - { id: account_id, type: _types.basics.integer.64, required: true, description: \"账号 ID\" }",
		"      - { id: account_id, type: _types.basics.integer.64, required: true, description: \"账号 ID\" }\n      - { id: id, type: _types.basics.integer.64, required: true, description: \"message id\" }", 1)
	writeCapFile(t, root, rel, badFirst)
	c.errs = nil
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-payload-id")
	if !strings.Contains(strings.Join(c.errs, "\n"), "payload first field must be id") {
		t.Fatalf("non-id first payload field not reported: %v", c.errs)
	}

	optionalID := strings.Replace(valid,
		`{ id: id, type: _types.basics.integer.64, required: true, description: "message id" }`,
		`{ id: id, type: _types.basics.integer.64, required: false, description: "message id" }`, 1)
	writeCapFile(t, root, rel, optionalID)
	c.errs = nil
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-payload-id")
	if !strings.Contains(strings.Join(c.errs, "\n"), "payload field id must be required") {
		t.Fatalf("optional payload id not reported: %v", c.errs)
	}

	writeCapFile(t, root, rel, valid)
	services["cap.services.x.services.get"] = serviceMeta{
		params:         map[string]bool{"ctx": true, "account_id": true},
		requiredParams: map[string]bool{"account_id": true},
		paramDecls:     map[string]string{"account_id": "_types.basics.integer.64"},
	}
	c.errs = nil
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-payload-id")
	if !strings.Contains(strings.Join(c.errs, "\n"), "consumer must accept payload field id") {
		t.Fatalf("consumer without message id not reported: %v", c.errs)
	}
}

func TestQueueConcurrencyAndOrdering(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	body := func(maxConcurrency, executionTimeout, leaseLine, orderingLine string) string {
		return `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: send
    summary: "x"
    kind: command
    sync_errors: []
` + orderingLine + `    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
      - { id: sequence, type: _types.basics.integer, required: true, description: "排序号" }
    emitted_by: [cap.services.x.services.emit.steps.emit]
    consumers:
      - id: send
        summary: "x"
        service: cap.services.x.services.send
        max_concurrency: ` + maxConcurrency + `
        execution_timeout: ` + executionTimeout + `
` + leaseLine + `
`
	}
	rel := "contracts/capabilities/queues.yaml"
	services := map[string]serviceMeta{"cap.services.x.services.send": {}, "cap.services.x.services.emit": {}}
	steps := map[string]bool{"cap.services.x.services.emit.steps.emit": true}
	c := &Checker{root: root}

	writeCapFile(t, root, rel, body("1", "30s", "        lease_ttl: 1m\n", ""))
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("omitted ordering must be valid: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, body("1", "30s", "        lease_ttl: 1m\n", "    ordering: sequence\n"))
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("payload field ordering key reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, body("1", "30s", "        lease_ttl: 1m\n", "    ordering: none\n"))
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-ordering")
	if strings.Contains(strings.Join(c.errs, "\n"), "schema.enum") {
		t.Fatalf("ordering must not be an enum: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, body("1", "30s", "        lease_ttl: 1m\n", "    ordering: order\n"))
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-ordering")

	c.errs = nil
	writeCapFile(t, root, rel, body("1", "1m", "        lease_ttl: 1m\n", ""))
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-concurrency")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be greater than execution_timeout") {
		t.Fatalf("lease_ttl not greater than execution_timeout not reported: %v", c.errs)
	}
}

func TestQueueTiming(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	body := func(delay, ttl string) string {
		return `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: send
    summary: "x"
    kind: command
    sync_errors: []
    delay: ` + delay + `
    timeout: ` + ttl + `
    payload:
      - { id: id, type: _types.basics.integer.64, required: true, description: "message id" }
    emitted_by: [cap.services.x.services.emit.steps.emit]
    consumers:
      - id: send
        summary: "x"
        service: cap.services.x.services.send
        max_concurrency: 1
        execution_timeout: 30s
`
	}
	rel := "contracts/capabilities/queues.yaml"
	services := map[string]serviceMeta{"cap.services.x.services.send": {}, "cap.services.x.services.emit": {}}
	steps := map[string]bool{"cap.services.x.services.emit.steps.emit": true}

	writeCapFile(t, root, rel, body("2h", "1h"))
	c := &Checker{root: root}
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-timing")

	c.errs = nil
	writeCapFile(t, root, rel, body("30m", "1h"))
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("valid timing reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, body("60m", "1h"))
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "queue-timing")
}

func TestHTTPRouteAccessAuthInjectedRequiresBearer(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: "cap.protocols.http.x"
owner_client: platform.registry.clients.admin
summary: "x"
schema_version: 1
stability: "draft"
do_not: []
paths:
  /x:
    post:
      id: "postX"
      contract:
        id: "cap.protocols.http.x.post"
        service: "cap.services.x.services.post"
      request: {}
      response:
        "204":
          msg: "OK"
`)
	schema := copyMeta(t, root, "cap.protocols.http")
	c := &Checker{root: root, httpRouteVersion: "v1", httpRouteVersions: map[string]map[string]bool{"admin": {"v1": true}}, httpRoutes: map[string]httpRoutePolicy{routeEntryKey("admin", "v1", "x", "post"): {Auth: "None"}}}
	c.checkHTTPBindings(schema, map[string]serviceMeta{
		"cap.services.x.services.post": {
			visibility:     "public",
			params:         map[string]bool{"account_id": true},
			requiredParams: map[string]bool{"account_id": true},
			paramDecls:     map[string]string{"account_id": "_types.basics.integer"},
		},
	}, map[string]bool{}, map[string]bool{})
	mustContainRule(t, c.errs, "http-route-access")
}
