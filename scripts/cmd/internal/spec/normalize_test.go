package spec

import (
	"fmt"
	"strings"
	"testing"
)

func httpDoc(operation map[string]any) map[string]any {
	if operation["name"] == nil {
		operation["name"] = "postX"
	}
	if operation["contract"] == nil {
		operation["contract"] = map[string]any{
			"id":      "cap.protocols.http.x.post",
			"service": "cap.services.x.services.post",
		}
	}
	return map[string]any{
		"mount": map[string]any{},
		"paths": httpPaths(map[string]any{"post": operation}),
	}
}

func httpPaths(operations map[string]any) map[string]any {
	return map[string]any{
		"admin": map[string]any{
			"v1": map[string]any{"x": operations},
		},
	}
}

func testNormalizeOptions(transport ...string) HTTPNormalizeOptions {
	return HTTPNormalizeOptions{
		TransportHeaders: transport,
		BodyTypes: map[string]string{
			"json":      "application/json",
			"form":      "application/x-www-form-urlencoded",
			"multipart": "multipart/form-data",
			"text":      "text/plain",
			"binary":    "application/octet-stream",
		},
		ResponseNames: map[int]string{
			400: "BadRequest",
			401: "Unauthorized",
			403: "Forbidden",
			404: "NotFound",
			405: "MethodNotAllowed",
			409: "Conflict",
			410: "Gone",
			413: "PayloadTooLarge",
			415: "UnsupportedMediaType",
			422: "UnprocessableEntity",
			423: "Locked",
			429: "TooManyRequests",
			500: "Internal",
			503: "ServiceUnavailable",
		},
	}
}

func testResolve(name string) (map[string]any, error) {
	switch name {
	case "_types.basics.integer":
		return map[string]any{"type": "integer"}, nil
	case "_types.basics.string":
		return map[string]any{"type": "string"}, nil
	}
	return nil, fmt.Errorf("unknown type %s", name)
}

func normalizeTestDocument(doc map[string]any, resolve TypeResolver, strict bool, options ...HTTPNormalizeOptions) error {
	expandTestResponseMaps(doc)
	return NormalizeHTTPDocument(doc, resolve, strict, options...)
}

func expandTestResponseMaps(doc map[string]any) {
	paths, _ := doc["paths"].(map[string]any)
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
						if _, ok := resp["code"]; !ok {
							if code >= 200 && code < 300 {
								resp["code"] = 0
							} else {
								resp["code"] = 1
							}
						}
						if msg, _ := resp["msg"].(string); !strings.HasPrefix(msg, "platform.i18n.") {
							resp["msg"] = "platform.i18n.base.strings.ok"
						}
						response[status] = []any{resp}
					}
				}
			}
		}
	}
}

func TestNormalizeHTTPDocumentGrouped(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "Content-Type", "value": "application/json", "required": true, "description": "body"},
			},
			"query": []any{
				map[string]any{"name": "limit", "type": "_types.basics.integer", "required": false, "description": "size", "to": "cap.services.x.services.post.params.limit"},
			},
			"body": map[string]any{
				"kind": "json",
				"type": map[string]any{"$ref": "#/components/schemas/Input"},
				"to":   "cap.services.x.services.post.params.input",
			},
		},
		"response": map[string]any{
			"200": map[string]any{
				"msg": "ok",
				"headers": []any{
					map[string]any{"name": "Content-Type", "value": "application/json", "required": true, "description": "body"},
				},
				"data": map[string]any{
					"kind": "json",
					"type": map[string]any{"$ref": "#/components/schemas/Output"},
				},
			},
		},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	if op["request"] != nil || op["response"] != nil {
		t.Fatalf("request/response must be removed: %v", op)
	}
	params := asList(op["parameters"])
	if len(params) != 1 {
		t.Fatalf("want 1 parameter, got %d: %v", len(params), params)
	}
	kinds := map[string]bool{}
	for _, raw := range params {
		param := asMap(raw)
		in, _ := param["in"].(string)
		name, _ := param["name"].(string)
		kinds[in+" "+name] = true
	}
	for _, want := range []string{"query limit"} {
		if !kinds[want] {
			t.Fatalf("missing parameter %s: %v", want, params)
		}
	}
	body := asMap(op["requestBody"])
	if body == nil || asMap(asMap(body["content"])["application/json"]) == nil {
		t.Fatalf("requestBody not normalized: %v", op["requestBody"])
	}
	serviceParams := asMap(op["x-service-params"])
	if serviceParams["body"] != "cap.services.x.services.post.params.input" {
		t.Fatalf("body target not preserved: %v", serviceParams)
	}
	if got := asList(serviceParams["query"]); len(got) != 1 || asMap(got[0])["to"] != "cap.services.x.services.post.params.limit" {
		t.Fatalf("query target not preserved: %v", serviceParams)
	}
	resp := asMap(asMap(op["responses"])["200"])
	if resp == nil || asMap(asMap(resp["content"])["application/json"]) == nil {
		t.Fatalf("response body not normalized: %v", op["responses"])
	}
}

func TestNormalizeHTTPDocumentHeaders(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "Content-Type", "value": "application/json", "required": true, "description": "body"},
				map[string]any{"name": "Accept", "value": "application/json", "required": false, "description": "accept"},
			},
			"body": map[string]any{"kind": "json", "type": "_types.basics.string", "to": "cap.services.x.services.post.params.input"},
		},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	params := asList(op["parameters"])
	if len(params) != 1 || asMap(params[0])["name"] != "Accept" {
		t.Fatalf("non-special headers not normalized: %v", params)
	}
}

func TestNormalizeHTTPDocumentResponseHeaders(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{},
		"response": map[string]any{
			"200": map[string]any{
				"msg": "ok",
				"headers": []any{
					map[string]any{"name": "Content-Type", "value": "application/json", "required": true, "description": "body"},
					map[string]any{"name": "Link", "type": "_types.basics.string", "multiple": true, "required": false, "description": "link"},
					map[string]any{"name": "ETag", "type": "_types.basics.string", "required": false, "description": "etag"},
					map[string]any{"name": "X-Required", "value": "yes", "required": true, "description": "required"},
				},
				"data": map[string]any{"kind": "json", "type": "_types.basics.string"},
			},
		},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	resp := asMap(asMap(op["responses"])["200"])
	headers := asMap(resp["headers"])
	if asMap(headers["ETag"]) == nil {
		t.Fatalf("ETag header missing: %v", headers)
	}
	link := asMap(headers["Link"])
	if asMap(link["schema"])["type"] != "array" {
		t.Fatalf("Link multiple not array: %v", link)
	}
	if asMap(headers["X-Required"])["required"] != true {
		t.Fatalf("required response header not preserved: %v", headers["X-Required"])
	}
	if _, ok := headers["Content-Type"]; ok {
		t.Fatalf("Content-Type must become response content, not header: %v", headers)
	}
}

func TestNormalizeHTTPDocumentHeaderRequiredDefaultsTrue(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "X-Trace", "type": "_types.basics.string", "description": "trace"},
			},
		},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	params := asList(op["parameters"])
	if len(params) != 1 || asMap(params[0])["required"] != true {
		t.Fatalf("header required must default to true: %v", params)
	}
}

func TestNormalizeHTTPDocumentQueryRequiredDefaultsTrue(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"query": []any{
				map[string]any{"name": "q", "type": "_types.basics.string", "description": "query", "to": "cap.services.x.services.post.params.q"},
			},
		},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	params := asList(op["parameters"])
	if len(params) != 1 || asMap(params[0])["required"] != true {
		t.Fatalf("query required must default to true: %v", params)
	}
}

func TestNormalizeHTTPDocumentAllowsOptionalContentType(t *testing.T) {
	doc := map[string]any{
		"id":    "cap.protocols.http.x",
		"mount": map[string]any{},
		"paths": httpPaths(map[string]any{"post": map[string]any{
			"id":      "cap.protocols.http.x.post",
			"name":    "postX",
			"service": "cap.services.x.services.post",
			"request": map[string]any{
				"headers": []any{
					map[string]any{"name": "Content-Type", "value": "application/json", "required": false, "description": "body"},
				},
				"body": map[string]any{"kind": "json", "type": "_types.basics.string", "to": "cap.services.x.services.post.params.input"},
			},
			"response": map[string]any{"204": map[string]any{"msg": "ok"}},
		}}),
	}
	if err := normalizeTestDocument(doc, testResolve, true, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeHTTPDocumentRejectsLegacySchemaField(t *testing.T) {
	doc := map[string]any{
		"id":    "cap.protocols.http.x",
		"mount": map[string]any{},
		"paths": httpPaths(map[string]any{"post": map[string]any{
			"id":      "cap.protocols.http.x.post",
			"name":    "postX",
			"service": "cap.services.x.services.post",
			"request": map[string]any{
				"headers": []any{
					map[string]any{"name": "Content-Type", "value": "application/json", "description": "body"},
				},
				"body": map[string]any{"kind": "json", "schema": "_types.basics.string", "to": "cap.services.x.services.post.params.input"},
			},
			"response": map[string]any{"204": map[string]any{"msg": "ok"}},
		}}),
	}
	err := normalizeTestDocument(doc, testResolve, true, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "request.body.type") {
		t.Fatalf("legacy request.body.schema must be rejected: %v", err)
	}
}

func TestNormalizeHTTPDocumentFormBody(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "Content-Type", "value": "application/x-www-form-urlencoded", "required": true, "description": "body"},
			},
			"body": map[string]any{
				"kind": "form",
				"type": "cap.services.x.schemas.FormInput",
				"to":   "cap.services.x.services.post.params.input",
			},
		},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	body := asMap(op["requestBody"])
	if body == nil || asMap(asMap(body["content"])["application/x-www-form-urlencoded"]) == nil {
		t.Fatalf("form body not normalized: %v", op["requestBody"])
	}
	schema := asMap(asMap(asMap(body["content"])["application/x-www-form-urlencoded"])["schema"])
	if schema["$ref"] != "#/components/schemas/FormInput" {
		t.Fatalf("form body must reference named service schema: %v", schema)
	}
	params := asMap(op["x-service-params"])
	if params["body"] != "cap.services.x.services.post.params.input" || params["form"] != nil {
		t.Fatalf("form body must map via x-service-params.body only: %v", params)
	}
}

func TestNormalizeHTTPDocumentRejectsTransportHeaders(t *testing.T) {
	for _, tc := range []struct {
		name string
		op   map[string]any
	}{
		{"request connection", map[string]any{
			"request": map[string]any{
				"headers": []any{map[string]any{"name": "Connection", "value": "keep-alive", "required": false, "description": "transport"}},
			},
			"response": map[string]any{"204": map[string]any{"msg": "ok"}},
		}},
		{"request expect", map[string]any{
			"request": map[string]any{
				"headers": []any{map[string]any{"name": "Expect", "value": "100-continue", "required": false, "description": "transport"}},
			},
			"response": map[string]any{"204": map[string]any{"msg": "ok"}},
		}},
		{"response content-length", map[string]any{
			"request": map[string]any{},
			"response": map[string]any{
				"200": map[string]any{
					"msg":     "ok",
					"headers": []any{map[string]any{"name": "Content-Length", "type": "_types.basics.integer", "required": false, "description": "length"}},
					"data":    map[string]any{"kind": "json", "type": "_types.basics.string"},
				},
			},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := httpDoc(tc.op)
			err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions("Connection", "Content-Length", "Expect"))
			if err == nil || !strings.Contains(err.Error(), "transport-managed") {
				t.Fatalf("transport header not rejected: %v", err)
			}
		})
	}
}

func TestNormalizeHTTPDocumentAllowsUpgradeInsecureRequests(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "Upgrade-Insecure-Requests", "type": "_types.basics.string", "required": false, "description": "browser hint"},
			},
		},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions("Connection", "Content-Length", "Expect")); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	params := asList(op["parameters"])
	if len(params) != 1 || asMap(params[0])["name"] != "Upgrade-Insecure-Requests" {
		t.Fatalf("Upgrade-Insecure-Requests must remain an ordinary header: %v", params)
	}
}

func TestNormalizeHTTPDocumentMultipartBody(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "Content-Type", "value": "multipart/form-data", "required": true, "description": "body"},
			},
			"body": map[string]any{
				"kind": "multipart",
				"type": "cap.services.x.schemas.UploadInput",
				"to":   "cap.services.x.services.post.params.input",
			},
		},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	body := asMap(op["requestBody"])
	media := asMap(asMap(body["content"])["multipart/form-data"])
	schema := asMap(media["schema"])
	if schema["$ref"] != "#/components/schemas/UploadInput" {
		t.Fatalf("multipart body must reference named service schema: %v", schema)
	}
}

func TestNormalizeHTTPDocumentSecurity(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request":  map[string]any{},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	opts := testNormalizeOptions()
	opts.AuthRequired = map[string]bool{"/x\x00post": true}
	if err := normalizeTestDocument(doc, testResolve, false, opts); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	security := asList(op["security"])
	if len(security) != 1 || asMap(security[0])["Bearer"] == nil {
		t.Fatalf("security not normalized: %v", security)
	}
	params := asMap(op["x-service-params"])
	if params == nil || len(params) != 0 {
		t.Fatalf("auth-injected params must not be stored in x-service-params: %v", params)
	}
}

func TestNormalizeHTTPDocumentErrorCodes(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{},
		"response": map[string]any{
			"204": map[string]any{"msg": "ok", "code": 0},
			"409": map[string]any{"msg": "conflict", "code": 2002},
		},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	responses := asMap(asMap(asMap(doc["paths"])["/x"])["post"])["responses"]
	resp := asMap(asMap(responses)["409"])
	if resp["$ref"] != "#/components/responses/Conflict" {
		t.Fatalf("409 must map to Conflict: %v", resp)
	}
	variants := asList(resp["x-biz-codes"])
	if len(variants) != 1 {
		t.Fatalf("x-biz-codes not preserved: %v", resp)
	}
	if got, _ := toInt(asMap(variants[0])["code"]); got != 2002 {
		t.Fatalf("x-biz-codes code not preserved: %v", resp)
	}
}

func TestNormalizeHTTPDocumentRejectsErrors(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{},
		"response": map[string]any{
			"409": map[string]any{"msg": "conflict", "code": 2002, "errors": []any{map[string]any{"error": "platform.errors.account.errors.AccountNumberTaken"}}},
		},
	})
	err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "only allows code and msg") {
		t.Fatalf("errors not rejected: %v", err)
	}
}

func TestNormalizeHTTPDocumentRejects2xxNonZeroCode(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{},
		"response": map[string]any{
			"200": []any{map[string]any{"msg": "platform.i18n.base.strings.ok", "code": 2002}},
		},
	})
	err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "code must be 0") {
		t.Fatalf("2xx non-zero code not rejected: %v", err)
	}
}

func TestNormalizeHTTPDocumentResponseMsgRequired(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{},
		"response": map[string]any{
			"204": []any{map[string]any{}},
		},
	})
	err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "msg must be a platform.i18n reference") {
		t.Fatalf("missing msg not rejected: %v", err)
	}
}

func TestNormalizeHTTPDocumentResponseMsgBecomesDescription(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{},
		"response": map[string]any{
			"200": []any{map[string]any{"msg": "platform.i18n.base.strings.ok", "code": 0}},
		},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	resp := asMap(asMap(asMap(asMap(doc["paths"])["/x"])["post"])["responses"])["200"]
	respMap, _ := resp.(map[string]any)
	if respMap["description"] != "platform.i18n.base.strings.ok" {
		t.Fatalf("msg must become OpenAPI description: %v", resp)
	}
}

func TestNormalizeHTTPDocumentRejectsFlatErrors(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request":  map[string]any{},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
		"errors":   []any{"platform.errors.ACCOUNT_NOT_FOUND"},
	})
	err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "response.<status>.errors") {
		t.Fatalf("flat errors not rejected: %v", err)
	}
}

func TestNormalizeHTTPDocumentRejectsMissingNon2xxCode(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request":  map[string]any{},
		"response": map[string]any{"409": []any{map[string]any{"msg": "platform.i18n.account.strings.illegal_transition"}}},
	})
	err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "code must be greater than 0") {
		t.Fatalf("missing non-2xx code not rejected: %v", err)
	}
}

func TestCollectHTTPOperationMeta(t *testing.T) {
	doc := map[string]any{
		"id":    "cap.protocols.http.x",
		"mount": map[string]any{},
		"paths": httpPaths(map[string]any{
			"get": map[string]any{
				"id":      "cap.protocols.http.x.get",
				"used_by": []any{"feature.pages.x"},
			},
		}),
	}
	meta := CollectHTTPOperationMeta(doc)
	got := meta["cap.protocols.http.x.paths.admin.v1.x.get"]
	if len(got.UsedBy) != 1 || got.UsedBy[0] != "feature.pages.x" {
		t.Fatalf("used_by not collected: %v", got)
	}
}

func TestNormalizeHTTPDocumentRejectsComponents(t *testing.T) {
	doc := map[string]any{"components": map[string]any{}}
	err := normalizeTestDocument(doc, nil, true, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "components") {
		t.Fatalf("components not rejected: %v", err)
	}
}

func TestNormalizeHTTPRequiredDefaults(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "Content-Type", "value": "application/x-www-form-urlencoded", "description": "body"},
				map[string]any{"name": "X-Trace", "value": "1", "description": "trace"},
			},
			"query": []any{
				map[string]any{"name": "limit", "type": "_types.basics.integer", "description": "size", "to": "cap.services.x.services.post.params.limit"},
			},
			"body": map[string]any{
				"kind": "form",
				"type": "cap.services.x.schemas.FormInput",
				"to":   "cap.services.x.services.post.params.input",
			},
		},
		"response": map[string]any{
			"200": map[string]any{
				"msg": "ok",
				"headers": []any{
					map[string]any{"name": "Content-Type", "value": "application/json", "description": "body"},
					map[string]any{"name": "X-Total", "value": "1", "description": "total"},
				},
				"data": map[string]any{"kind": "json", "type": "_types.basics.string"},
			},
		},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	for _, raw := range asList(op["parameters"]) {
		param := asMap(raw)
		name, _ := param["name"].(string)
		if name != "X-Trace" && name != "limit" {
			continue
		}
		if required, _ := param["required"].(bool); !required {
			t.Fatalf("%s required must default to true: %v", name, param)
		}
	}

	body := asMap(op["requestBody"])
	if required, _ := body["required"].(bool); !required {
		t.Fatalf("body required must default to true: %v", body)
	}
	if asMap(op["x-service-params"])["body"] != "cap.services.x.services.post.params.input" {
		t.Fatalf("form body to mapping missing: %v", op["x-service-params"])
	}

	resp := asMap(asMap(op["responses"])["200"])
	total := asMap(asMap(resp["headers"])["X-Total"])
	if required, _ := total["required"].(bool); !required {
		t.Fatalf("response header required must default to true: %v", total)
	}
}

func TestNormalizeHTTPHeaderMappings(t *testing.T) {
	doc := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "X-Tenant", "type": "_types.basics.string", "to": "cap.services.x.services.post.params.tenant", "description": "tenant"},
			},
		},
		"response": map[string]any{"201": map[string]any{
			"msg": "ok",
			"headers": []any{
				map[string]any{"name": "Location", "type": "_types.basics.string", "from": "cap.services.x.services.post.returns.url", "description": "location"},
			},
		}},
	})
	if err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions()); err != nil {
		t.Fatal(err)
	}
	op := asMap(asMap(asMap(doc["paths"])["/x"])["post"])
	serviceParams := asMap(op["x-service-params"])
	mappings := asList(serviceParams["header"])
	if len(mappings) != 1 {
		t.Fatalf("header mapping missing: %v", serviceParams)
	}
	mapping := asMap(mappings[0])
	if mapping["from"] != "X-Tenant" || mapping["to"] != "cap.services.x.services.post.params.tenant" || mapping["type"] != "_types.basics.string" {
		t.Fatalf("unexpected header mapping: %v", mapping)
	}
	resp := asMap(asMap(op["responses"])["201"])
	location := asMap(asMap(resp["headers"])["Location"])
	if location["x-contract-header-return"] != "cap.services.x.services.post.returns.url" {
		t.Fatalf("response header return source missing: %v", location)
	}

	bad := httpDoc(map[string]any{
		"request": map[string]any{
			"headers": []any{
				map[string]any{"name": "X-Tenant", "type": "_types.basics.string", "to": "cap.services.x.services.post.params.tenant", "description": "tenant"},
			},
		},
		"response": map[string]any{"204": map[string]any{"msg": "ok"}},
	})
	badHeaders := asMap(asMap(asMap(asMap(bad["paths"])["admin"])["v1"])["x"])["post"].(map[string]any)["request"].(map[string]any)["headers"].([]any)
	badHeaders[0].(map[string]any)["type"] = "not-a-type-id"
	err := normalizeTestDocument(bad, testResolve, false, testNormalizeOptions())
	if err == nil || !strings.Contains(err.Error(), "to") && !strings.Contains(err.Error(), "type") {
		t.Fatalf("normalize invalid header mapping must fail on type/to: %v", err)
	}
}

func TestNormalizeHTTPResponseHeaderFromValueConflicts(t *testing.T) {
	cases := []struct {
		name   string
		header map[string]any
		want   string
	}{
		{name: "value-type", header: map[string]any{"name": "X-Test", "value": "fixed", "type": "_types.basics.string", "description": "x"}, want: "type or value, not both"},
		{name: "from-no-type", header: map[string]any{"name": "X-Test", "from": "cap.services.x.services.post.returns.url", "description": "x"}, want: "from requires type"},
		{name: "from-value", header: map[string]any{"name": "X-Test", "from": "cap.services.x.services.post.returns.url", "value": "fixed", "description": "x"}, want: "from or value, not both"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := httpDoc(map[string]any{
				"request": map[string]any{"headers": []any{}},
				"response": map[string]any{"201": map[string]any{
					"msg": "ok", "headers": []any{tc.header},
				}},
			})
			err := normalizeTestDocument(doc, testResolve, false, testNormalizeOptions())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error %q, got %v", tc.want, err)
			}
		})
	}
}

func TestEnsureDirectComponentsUsesEntityModelName(t *testing.T) {
	doc := map[string]any{
		"paths": map[string]any{
			"x": map[string]any{"get": map[string]any{"type": "data.entities.account"}},
		},
	}
	if err := ensureDirectComponents(doc, map[string]string{"data.entities.account": "RenamedAccount"}); err != nil {
		t.Fatal(err)
	}
	schemas := asMap(asMap(doc["components"])["schemas"])
	if schemas["RenamedAccount"] == nil {
		t.Fatalf("direct entity component must use model.name, got %#v", schemas)
	}
	if schemas["Account"] != nil {
		t.Fatalf("direct entity component must not derive a second name from file id, got %#v", schemas)
	}
}
