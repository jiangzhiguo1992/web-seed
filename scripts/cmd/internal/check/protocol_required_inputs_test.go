package check

import (
	"reflect"
	"testing"
)

func TestHTTPRequiredProtocolInputsCoversAllRequestSections(t *testing.T) {
	svc := "biz.services.x.services.Create"
	schemaID := "biz.services.x.schemas.CreateInput"
	c := &Checker{
		serviceParamDecls: map[string]map[string]string{
			svc: {
				"id":    "_types.customs.Id",
				"q":     "_types.basics.string",
				"trace": "_types.basics.string",
				"body":  schemaID,
			},
		},
		methodTypeDefs: map[string]map[string]any{
			schemaID: {"properties": []any{
				map[string]any{"id": "name", "required": true},
				map[string]any{"id": "note", "required": false},
			}},
		},
	}
	svcParams := map[string]any{
		"path":   []any{map[string]any{"from": "id", "to": svc + ".params.id"}},
		"query":  []any{map[string]any{"from": "q", "to": svc + ".params.q"}},
		"header": []any{map[string]any{"from": "X-Trace", "to": svc + ".params.trace"}},
		"body":   svc + ".params.body",
	}
	parameters := []any{
		map[string]any{"in": "path", "name": "id", "required": true},
		map[string]any{"in": "query", "name": "q", "required": true},
		map[string]any{"in": "header", "name": "X-Trace", "required": true},
		map[string]any{"in": "query", "name": "skippedOptional", "required": false},
		map[string]any{"in": "header", "name": "X-Optional", "required": false},
	}
	info := httpOpInfo{
		Service:        svc,
		RequiredInputs: c.httpRequiredInputs(svc, svcParams, parameters, map[string]any{"required": true}),
	}
	if got, want := c.missingRequiredProtocolInputs(info, map[string]bool{}), []string{"id", "name", "q", "trace"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("missing protocol inputs = %v, want %v (requirements=%+v)", got, want, info.RequiredInputs)
	}
	// requestBody 的 required 字段可由 input body 顶层参数或全部必填字段覆盖。
	if got := c.missingRequiredProtocolInputs(info, map[string]bool{"id": true, "name": true, "q": true, "trace": true}); len(got) != 0 {
		t.Fatalf("all required protocol inputs covered but got missing %v", got)
	}
}

func TestHTTPRequiredBodyAcceptsOptionalFieldObject(t *testing.T) {
	svc := "biz.services.x.services.Move"
	schemaID := "biz.services.x.schemas.MoveInput"
	c := &Checker{
		serviceParamDecls: map[string]map[string]string{
			svc: {"input": schemaID},
		},
		methodTypeDefs: map[string]map[string]any{
			schemaID: {"properties": []any{
				map[string]any{"id": "parent_id", "required": false},
			}},
		},
	}
	svcParams := map[string]any{"body": svc + ".params.input"}
	info := httpOpInfo{
		Service:        svc,
		RequiredInputs: c.httpRequiredInputs(svc, svcParams, nil, map[string]any{"required": true}),
	}
	if got := c.missingRequiredProtocolInputs(info, map[string]bool{}); !reflect.DeepEqual(got, []string{"input"}) {
		t.Fatalf("empty request body coverage = %v, want [input]", got)
	}
	if got := c.missingRequiredProtocolInputs(info, map[string]bool{"parentID": true}); len(got) != 0 {
		t.Fatalf("optional field must satisfy required non-null body object, got missing %v", got)
	}
	if got := c.missingRequiredProtocolInputs(info, map[string]bool{"input": true}); len(got) != 0 {
		t.Fatalf("root body input must satisfy required body, got missing %v", got)
	}
}

func TestHTTPRequiredInputsIgnoreOptionalRequestBody(t *testing.T) {
	svc := "biz.services.x.services.Create"
	schemaID := "biz.services.x.schemas.CreateInput"
	c := &Checker{
		serviceParamDecls: map[string]map[string]string{svc: {"body": schemaID}},
		methodTypeDefs:    map[string]map[string]any{schemaID: {"properties": []any{map[string]any{"id": "name", "required": true}}}},
	}
	info := httpOpInfo{
		Service:        svc,
		RequiredInputs: c.httpRequiredInputs(svc, map[string]any{"body": svc + ".params.body"}, nil, map[string]any{"required": false}),
	}
	if got := c.missingRequiredProtocolInputs(info, map[string]bool{}); len(got) != 0 {
		t.Fatalf("optional request body must not require flow inputs, got %v", got)
	}
}

func TestRequiredObjectWithOnlyOptionalFieldsStillNeedsInputSource(t *testing.T) {
	svc := "biz.services.x.services.Move"
	schemaID := "biz.services.x.schemas.MoveInput"
	c := &Checker{
		serviceRequiredParams: map[string]map[string]bool{svc: {"input": true}},
		serviceParamDecls:     map[string]map[string]string{svc: {"input": schemaID}},
		methodTypeDefs: map[string]map[string]any{
			schemaID: {"properties": []any{map[string]any{"id": "parent_id", "required": false}}},
		},
	}
	if got := c.missingRequiredFlowInputs(svc, map[string]bool{}); !reflect.DeepEqual(got, []string{"input"}) {
		t.Fatalf("omitted required all-optional object param = %v, want [input]", got)
	}
	if got := c.missingRequiredFlowInputs(svc, map[string]bool{"parentID": true}); len(got) != 0 {
		t.Fatalf("a direct field should construct the all-optional object, got missing %v", got)
	}
}

func TestHTTPExposedInputsDoNotExposeRootForFieldMapping(t *testing.T) {
	svc := "biz.services.x.services.Create"
	schemaID := "biz.services.x.schemas.CreateInput"
	c := &Checker{
		serviceParamDecls: map[string]map[string]string{svc: {"input": schemaID}},
		methodTypeDefs: map[string]map[string]any{
			schemaID: {"properties": []any{map[string]any{"id": "name", "required": true}}},
		},
	}
	svcParams := map[string]any{
		"query": []any{map[string]any{"from": "name", "to": svc + ".params.input.name"}},
	}
	got := c.httpExposedServiceInputs(svc, svcParams)
	if len(got) != 1 || !got["name"] {
		t.Fatalf("field mapping exposed = %v, want only [name]", got)
	}
	if got["input"] {
		t.Fatalf("field mapping must not expose the whole object root: %v", got)
	}
	params := []any{map[string]any{"in": "query", "name": "name", "required": true}}
	reqs := c.httpRequiredInputs(svc, svcParams, params, nil)
	if len(reqs) != 1 || reqs[0].Param != "input" || reqs[0].Field != "name" {
		t.Fatalf("field requirement = %+v, want input.name", reqs)
	}
	info := httpOpInfo{Service: svc, RequiredInputs: reqs}
	if got := c.missingRequiredProtocolInputs(info, map[string]bool{"input": true}); !reflect.DeepEqual(got, []string{"name"}) {
		t.Fatalf("whole root must not cover field-specific mapping, got missing %v", got)
	}
}

func TestRequiredListParamNeedsWholeInput(t *testing.T) {
	svc := "biz.services.x.services.Import"
	c := &Checker{
		serviceRequiredParams: map[string]map[string]bool{svc: {"items": true}},
		serviceParamDecls:     map[string]map[string]string{svc: {"items": "_types.structures.list<_types.structures.object>"}},
	}
	if got := c.missingRequiredFlowInputs(svc, map[string]bool{}); !reflect.DeepEqual(got, []string{"items"}) {
		t.Fatalf("missing required list = %v, want [items]", got)
	}
	if got := c.missingRequiredFlowInputs(svc, map[string]bool{"items": true}); len(got) != 0 {
		t.Fatalf("covered list should pass, got %v", got)
	}
}

func TestOptionalObjectPartialInputsRequireRequiredFields(t *testing.T) {
	svc := "biz.services.x.services.Update"
	schemaID := "biz.services.x.schemas.UpdateInput"
	nestedID := "biz.services.x.schemas.Nested"
	c := &Checker{
		serviceRequiredParams: map[string]map[string]bool{svc: {}},
		serviceParamDecls:     map[string]map[string]string{svc: {"input": schemaID}},
		methodTypeDefs: map[string]map[string]any{
			schemaID: {"properties": []any{
				map[string]any{"id": "name", "required": true},
				map[string]any{"id": "details", "required": true, "schema": map[string]any{"type": nestedID}},
				map[string]any{"id": "note", "required": false},
			}},
			nestedID: {"properties": []any{map[string]any{"id": "code", "required": true}}},
		},
	}
	if got := c.missingRequiredOptionalObjectInputs(svc, map[string]bool{}); len(got) != 0 {
		t.Fatalf("omitted optional object must pass, got %v", got)
	}
	if got, want := c.missingRequiredOptionalObjectInputs(svc, map[string]bool{"note": true}), []string{"details", "name"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("partially supplied optional object missing = %v, want %v", got, want)
	}
	if got := c.missingRequiredOptionalObjectInputs(svc, map[string]bool{"details": true, "name": true}); len(got) != 0 {
		t.Fatalf("whole direct fields covering required fields must pass, got %v", got)
	}
	if got := c.missingRequiredOptionalObjectInputs(svc, map[string]bool{"input": true}); len(got) != 0 {
		t.Fatalf("whole optional object root must cover required fields, got %v", got)
	}
}
