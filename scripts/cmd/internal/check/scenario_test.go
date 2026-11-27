package check

import (
	"strings"
	"testing"
)

func TestHTTPScenarioRules(t *testing.T) {
	c := &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"get": true}},
		flowKindRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"get": {"feature.flows.x.r1": true}},
		},
		flowKindAPIs: map[string]map[string]map[string]bool{
			"feature.flows.x": {"get": {"cap.protocols.http.x.get": true}},
		},
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.get": {
				Path: "/x", Method: "get", Service: "cap.services.x.get",
				Statuses: map[int]bool{200: true, 404: true},
				Codes:    map[string]bool{"platform.errors.X": true},
			},
		},
		serviceQueryClosure: map[string]map[string]bool{
			"cap.services.x.get": {"data.queries.x.get": true},
		},
		queries: map[string]*queryInfo{
			"data.queries.x.get": {Targets: []string{"data.tables.x"}},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"id": {}, "name": {}},
		},
		permissionSet: map[string]bool{"platform.security.permissions.x": true},
		eventPayloads: map[string]map[string]eventField{"cap.events.x.created": {}},
	}
	c.checkHTTPScenarioItem("where", map[string]any{
		"flow": "feature.flows.x",
		"actor": map[string]any{
			"anonymous":   false,
			"permissions": []any{"platform.security.permissions.missing"},
		},
		"given": map[string]any{
			"db": map[string]any{
				"data.tables.other": []any{},
			},
		},
		"steps": []any{
			map[string]any{
				"id":        "get",
				"kind":      "get",
				"operation": "cap.protocols.http.x.get",
				"rules":     []any{"feature.flows.x.other"},
				"when":      map[string]any{},
				"then": map[string]any{
					"response": map[string]any{"status": 500},
					"db": map[string]any{
						"added":     map[string]any{},
						"changed":   map[string]any{},
						"removed":   map[string]any{"data.tables.other": []any{}},
						"unchanged": "loose",
					},
					"events": []any{"cap.events.x.missing"},
				},
			},
		},
	}, map[string]bool{"platform.security.roles.admin": true})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown permission",
		"unknown event",
		"status 500 is not an effective response",
		"rule feature.flows.x.other is not declared in kind get",
		"given.db table data.tables.other is not in the service chain",
		"then.db.removed table data.tables.other is not written",
		"then.db.unchanged must be strict",
		"table data.tables.x is in the flow service chain but not covered",
		"[scenario-refs]",
		"[scenario-db]",
		"[scenario-structure]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPScenarioUnknownOperation(t *testing.T) {
	c := &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"get": true}},
		flowKindRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"get": {}},
		},
		flowKindAPIs: map[string]map[string]map[string]bool{
			"feature.flows.x": {"get": {}},
		},
		httpOps:       map[string]httpOpInfo{},
		permissionSet: map[string]bool{},
	}
	c.checkHTTPScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{}},
		"steps": []any{
			map[string]any{
				"id":        "get",
				"kind":      "get",
				"operation": "cap.protocols.http.x.missing",
				"when":      map[string]any{},
				"then": map[string]any{
					"response": map[string]any{"status": 200},
					"db":       map[string]any{"added": map[string]any{}, "changed": map[string]any{}, "removed": map[string]any{}, "unchanged": "strict"},
				},
			},
		},
	}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "unknown operation") {
		t.Fatalf("unknown operation not reported: %v", c.errs)
	}
}

func TestPageScenarioRules(t *testing.T) {
	page := &pageInfo{
		ID:         "feature.pages.x",
		Fields:     map[string]bool{"name": true, "id": true},
		ViewStates: map[string]bool{"idle": true, "error": true},
		Elements: map[string]pageElementInfo{
			"form": {ID: "form", Kind: "form", Action: "submit"},
		},
		Actions: map[string]pageActionInfo{
			"submit": {Calls: []pageCallInfo{{Capability: "cap.services.x.create", Operation: "cap.protocols.http.x.create"}}},
		},
	}
	c := &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"create": true}},
		flowKindActions: map[string]map[string]map[string]bool{
			"feature.flows.x": {"feature.pages.x": {"submit": true}},
		},
		flowKindRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"create": {"feature.flows.x.r1": true}},
		},
		pageActionOwners: map[string]string{"feature.pages.x.submit": "feature.flows.x.create"},
		pages:            map[string]*pageInfo{"feature.pages.x": page},
		serviceQueryClosure: map[string]map[string]bool{
			"cap.services.x.create": {"data.queries.x.create": true},
		},
		queries: map[string]*queryInfo{
			"data.queries.x.create": {Targets: []string{"data.tables.x"}, Writes: []string{"data.tables.x"}},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"id": {}, "name": {}},
		},
		permissionSet: map[string]bool{"platform.security.permissions.x": true},
		eventPayloads: map[string]map[string]eventField{"cap.events.x.created": {}},
	}
	c.checkPageScenarioItem("where", map[string]any{
		"flow": "feature.flows.x",
		"actor": map[string]any{
			"anonymous":   false,
			"permissions": []any{"platform.security.permissions.missing"},
		},
		"given": map[string]any{
			"db": map[string]any{"data.tables.x": []any{}},
		},
		"steps": []any{
			map[string]any{
				"id":     "create",
				"kind":   "create",
				"page":   "feature.pages.x",
				"action": "submit",
				"rules":  []any{"feature.flows.x.other"},
				"input":  map[string]any{"missing": "v"},
				"then": map[string]any{
					"route":   "feature.routes.missing",
					"state":   "missing",
					"visible": []any{"missing"},
					"hidden":  []any{"missing"},
					"db": map[string]any{
						"added":     map[string]any{"data.tables.x": []any{map[string]any{"id": 1, "name": "x"}}},
						"changed":   map[string]any{},
						"removed":   map[string]any{},
						"unchanged": "strict",
					},
					"events": []any{"cap.events.x.missing"},
				},
			},
		},
	}, map[string]bool{"platform.security.roles.admin": true})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[page-scenario-refs]",
		"unknown permission",
		"rule feature.flows.x.other is not declared in kind create",
		"input missing is not a field of page feature.pages.x",
		"unknown route feature.routes.missing",
		"state missing is not a view_state of feature.pages.x",
		"visible element missing is not in page feature.pages.x layout",
		"hidden element missing is not in page feature.pages.x layout",
		"unknown event cap.events.x.missing",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestPageScenarioStructureAndDBRules(t *testing.T) {
	c := &Checker{}
	c.checkPageScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{}},
		"steps": []any{},
	}, map[string]bool{})
	mustContainRule(t, c.errs, "page-scenario-structure")

	page := &pageInfo{
		ID:     "feature.pages.x",
		Fields: map[string]bool{"name": true},
		Actions: map[string]pageActionInfo{
			"submit": {Calls: []pageCallInfo{{Capability: "cap.services.x.create"}}},
		},
	}
	c = &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"create": true}},
		flowKindActions: map[string]map[string]map[string]bool{
			"feature.flows.x": {"feature.pages.x": {"submit": true}},
		},
		flowKindRules:    map[string]map[string]map[string]bool{"feature.flows.x": {"create": {}}},
		pageActionOwners: map[string]string{"feature.pages.x.submit": "feature.flows.x.create"},
		pages:            map[string]*pageInfo{"feature.pages.x": page},
		serviceQueryClosure: map[string]map[string]bool{
			"cap.services.x.create": {"data.queries.x.create": true},
		},
		queries: map[string]*queryInfo{
			"data.queries.x.create": {Targets: []string{"data.tables.x"}, Writes: []string{"data.tables.x"}},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"id": {}},
		},
		permissionSet: map[string]bool{},
		eventPayloads: map[string]map[string]eventField{},
	}
	c.checkPageScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{"data.tables.x": []any{}}},
		"steps": []any{
			map[string]any{
				"id": "create", "kind": "create", "page": "feature.pages.x", "action": "submit",
				"then": map[string]any{
					"db": map[string]any{
						"added":     map[string]any{"data.tables.other": []any{}},
						"changed":   map[string]any{},
						"removed":   map[string]any{},
						"unchanged": "strict",
					},
				},
			},
		},
	}, map[string]bool{})
	mustContainRule(t, c.errs, "page-scenario-db")
}

func TestPageScenarioPathParamsAndRow(t *testing.T) {
	page := &pageInfo{
		ID:     "feature.pages.x",
		Route:  "feature.routes.x",
		Fields: map[string]bool{"name": true},
		Data: map[string]pageDataInfo{
			"list": {Capability: "cap.services.x.list", Operation: "cap.protocols.http.x.list"},
		},
		Elements: map[string]pageElementInfo{
			"account_table": {ID: "account_table", Kind: "table", Data: "list"},
		},
		Actions: map[string]pageActionInfo{
			"submit": {Calls: []pageCallInfo{{Capability: "cap.services.x.create", Params: map[string]any{"id": map[string]any{"from": "row.id"}}}}},
			"edit":   {Calls: []pageCallInfo{{Capability: "cap.services.x.update", Params: map[string]any{"name": map[string]any{"from": "form.name"}}}}},
		},
	}
	c := &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"create": true, "update": true}},
		flowKindActions: map[string]map[string]map[string]bool{
			"feature.flows.x": {"feature.pages.x": {"submit": true, "edit": true}},
		},
		flowKindRules: map[string]map[string]map[string]bool{"feature.flows.x": {"create": {}, "update": {}}},
		pageActionOwners: map[string]string{
			"feature.pages.x.submit": "feature.flows.x.create",
			"feature.pages.x.edit":   "feature.flows.x.update",
		},
		pages:         map[string]*pageInfo{"feature.pages.x": page},
		routePaths:    map[string]string{"feature.routes.x": "/x/:id"},
		permissionSet: map[string]bool{},
		eventPayloads: map[string]map[string]eventField{},
	}
	c.checkPageScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{}},
		"steps": []any{
			map[string]any{
				"id": "submit", "kind": "create", "page": "feature.pages.x", "action": "submit",
				"path_params": map[string]any{"other": 1},
				"then":        map[string]any{"db": map[string]any{"added": map[string]any{}, "changed": map[string]any{}, "removed": map[string]any{}, "unchanged": "strict"}},
			},
			map[string]any{
				"id": "edit", "kind": "update", "page": "feature.pages.x", "action": "edit",
				"path_params": map[string]any{"id": 1},
				"row":         map[string]any{"table": "account_table", "key": map[string]any{"id": 1}},
				"then":        map[string]any{"db": map[string]any{"added": map[string]any{}, "changed": map[string]any{}, "removed": map[string]any{}, "unchanged": "strict"}},
			},
		},
	}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"path_params missing route parameter id",
		"path_params.other is not a route parameter",
		"reads row.* but step.row is missing",
		"step.row is only allowed for actions reading row.*",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPScenarioPathParams(t *testing.T) {
	c := &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"get": true}},
		flowKindRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"get": {}},
		},
		flowKindAPIs: map[string]map[string]map[string]bool{
			"feature.flows.x": {"get": {"cap.protocols.http.x.get": true}},
		},
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.get": {
				Path: "/x/{id}", Method: "get", Service: "cap.services.x.get",
				Statuses:      map[int]bool{200: true},
				Codes:         map[string]bool{},
				Query:         map[string]bool{"limit": true, "status": true},
				RequiredQuery: map[string]bool{"limit": true},
			},
		},
		permissionSet: map[string]bool{},
		eventPayloads: map[string]map[string]eventField{},
	}
	c.checkHTTPScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{}},
		"steps": []any{
			map[string]any{
				"id": "get", "kind": "get", "operation": "cap.protocols.http.x.get",
				"when": map[string]any{"path": map[string]any{"other": 1}, "query": map[string]any{"other": 1}},
				"then": map[string]any{
					"response": map[string]any{"status": 200},
					"db":       map[string]any{"added": map[string]any{}, "changed": map[string]any{}, "removed": map[string]any{}, "unchanged": "strict"},
				},
			},
		},
	}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"when.path missing route parameter id",
		"when.path.other is not a route parameter",
		"when.query.other is not a query parameter",
		"when.query missing required parameter limit",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPScenarioIgnoreColumns(t *testing.T) {
	c := &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"create": true}},
		flowKindRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"create": {}},
		},
		flowKindAPIs: map[string]map[string]map[string]bool{
			"feature.flows.x": {"create": {"cap.protocols.http.x.create": true}},
		},
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.create": {
				Path: "/x", Method: "post", Service: "cap.services.x.create",
				Statuses: map[int]bool{201: true},
				Codes:    map[string]bool{},
			},
		},
		serviceQueryClosure: map[string]map[string]bool{
			"cap.services.x.create": {"data.queries.x.create": true},
		},
		queries: map[string]*queryInfo{
			"data.queries.x.create": {Targets: []string{"data.tables.x"}, Writes: []string{"data.tables.x"}},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"id": {}, "code_hash": {sensitivity: "secret"}},
		},
		permissionSet: map[string]bool{},
		eventPayloads: map[string]map[string]eventField{},
	}
	step := map[string]any{
		"id": "create", "kind": "create", "operation": "cap.protocols.http.x.create",
		"then": map[string]any{
			"response": map[string]any{"status": 201},
			"db": map[string]any{
				"added": map[string]any{
					"data.tables.x": []any{map[string]any{"id": 1, "code_hash": "random"}},
				},
				"changed":        map[string]any{},
				"removed":        map[string]any{},
				"ignore_columns": map[string]any{"data.tables.x": []any{"id", "code_hash"}},
				"unchanged":      "strict",
			},
		},
	}
	c.checkHTTPScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{}},
		"steps": []any{step},
	}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"ignore_columns.data.tables.x.id must be a secret column",
		"then.db.added.data.tables.x[0] must omit ignored column code_hash",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestHTTPScenarioIgnoreFields(t *testing.T) {
	c := &Checker{
		flowIDs:   map[string]bool{"feature.flows.x": true},
		flowKinds: map[string]map[string]bool{"feature.flows.x": {"login": true}},
		flowKindRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"login": {}},
		},
		flowKindAPIs: map[string]map[string]map[string]bool{
			"feature.flows.x": {"login": {"cap.protocols.http.x.login": true}},
		},
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.login": {
				Path: "/x", Method: "post", Service: "cap.services.x.login",
				Statuses:      map[int]bool{200: true},
				Codes:         map[string]bool{},
				ResponseTypes: map[int]string{200: "cap.services.x.schemas.Result"},
			},
		},
		methodTypeDefs: map[string]map[string]any{
			"cap.services.x.schemas.Result": {"properties": []any{
				map[string]any{"name": "access_token", "schema": map[string]any{"type": "_types.basics.string"}, "read_only": true},
				map[string]any{"name": "optional_token", "schema": map[string]any{"type": "_types.basics.string"}, "read_only": true},
				map[string]any{"name": "status", "schema": map[string]any{"type": "_types.basics.string"}},
				map[string]any{"name": "tokens", "schema": map[string]any{"type": "cap.services.x.schemas.Token"}},
				map[string]any{"name": "items", "schema": map[string]any{"kind": "_types.schemas.array", "items": map[string]any{"type": "cap.services.x.schemas.Token"}}},
			}},
			"cap.services.x.schemas.Token": {"properties": []any{
				map[string]any{"name": "access_token", "schema": map[string]any{"type": "_types.basics.string"}, "read_only": true},
			}},
		},
		permissionSet: map[string]bool{},
		eventPayloads: map[string]map[string]eventField{},
	}
	c.checkHTTPScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{}},
		"steps": []any{map[string]any{
			"id": "login", "kind": "login", "operation": "cap.protocols.http.x.login",
			"then": map[string]any{
				"response": map[string]any{
					"status":        200,
					"ignore_fields": []any{"data.access_token", "data.optional_token", "data.tokens.access_token", "data.items.access_token", "data.status", "data.missing"},
				},
				"db": map[string]any{"added": map[string]any{}, "changed": map[string]any{}, "removed": map[string]any{}, "unchanged": "strict"},
			},
		}},
	}, map[string]bool{})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"field status must be read_only",
		"field missing is not declared in cap.services.x.schemas.Result",
		"field items is an array; array paths are not supported",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
