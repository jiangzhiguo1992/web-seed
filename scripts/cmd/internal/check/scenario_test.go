package check

import (
	"strings"
	"testing"
)

func TestTableScenarioRules(t *testing.T) {
	c := &Checker{
		queries: map[string]*queryInfo{
			"data.queries.x.queries.get": {
				ID:      "data.queries.x.queries.get",
				Targets: []string{"data.tables.x"},
				Params:  []queryParam{{Name: "id"}},
				Returns: []queryReturn{{Name: "exists", Kind: "scalar", Type: "_types.basics.boolean"}},
			},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"id": {}, "name": {}},
		},
	}
	c.checkTableScenarioItem("where", "scenario.tables.x.scenarios.bad", map[string]any{
		"query":     "data.queries.x.queries.get",
		"dimension": "negative",
		"given": map[string]any{
			"clock":  "2026-01-01T00:00:00Z",
			"id_seq": []any{1},
			"db":     map[string]any{"data.tables.other": []any{}},
		},
		"input": map[string]any{"missing": 1},
		"expect": map[string]any{
			"error": "platform.errors.common.errors.X",
			"db": map[string]any{
				"added":     map[string]any{"data.tables.x": []any{map[string]any{"id": 1}}},
				"changed":   map[string]any{},
				"removed":   map[string]any{},
				"unchanged": "loose",
			},
		},
	})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[table-scenario-refs]", "[table-scenario-db]", "[table-scenario-structure]", "[table-scenario-dimension]", "is not a query parameter", "is not declared by"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	c.errs = nil
	c.checkTableScenarioItem("where", "scenario.tables.x.scenarios.bad", map[string]any{
		"query":     "data.queries.x.queries.get",
		"dimension": "positive",
		"given": map[string]any{
			"clock":  "2026-01-01T00:00:00Z",
			"id_seq": []any{1},
			"db":     map[string]any{"data.tables.x": []any{}},
		},
		"input": map[string]any{"id": 1},
		"expect": map[string]any{
			"error": "platform.errors.common.errors.X",
			"db": map[string]any{
				"added":     map[string]any{},
				"changed":   map[string]any{},
				"removed":   map[string]any{},
				"unchanged": "strict",
			},
		},
	})
	mustContainRule(t, c.errs, "table-scenario-dimension")
	mustContainRule(t, c.errs, "table-scenario-returns")
	if !strings.Contains(strings.Join(c.errs, "\n"), "table data.tables.x is read by data.queries.x.queries.get but not covered") {
		t.Fatalf("empty given table should not count as covered: %v", c.errs)
	}

	c.errs = nil
	c.checkTableScenarioItem("where", "scenario.tables.x.scenarios.negative_returns", map[string]any{
		"query":     "data.queries.x.queries.get",
		"dimension": "negative",
		"given": map[string]any{
			"clock":  "2026-01-01T00:00:00Z",
			"id_seq": []any{1},
			"db":     map[string]any{"data.tables.x": []any{}},
		},
		"input": map[string]any{"id": 1},
		"expect": map[string]any{
			"error":   "platform.errors.common.errors.X",
			"returns": map[string]any{"exists": true},
			"db": map[string]any{
				"added":     map[string]any{},
				"changed":   map[string]any{},
				"removed":   map[string]any{},
				"unchanged": "strict",
			},
		},
	})
	mustContainRule(t, c.errs, "table-scenario-returns")
}

func TestProtocolScenarioRules(t *testing.T) {
	c := &Checker{
		httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.get": {
				Path: "/x/{id}", Method: "get", Service: "cap.services.x.services.get",
				Statuses:      map[int]bool{200: true, 404: true},
				Codes:         map[string]bool{"platform.errors.common.errors.X": true},
				Query:         map[string]bool{"q": true},
				RequiredQuery: map[string]bool{"q": true},
			},
		},
		serviceQueryClosure: map[string]map[string]bool{
			"cap.services.x.services.get": {"data.queries.x.queries.get": true},
		},
		queries: map[string]*queryInfo{
			"data.queries.x.queries.get": {ID: "data.queries.x.queries.get", Targets: []string{"data.tables.x"}, Writes: []string{"data.tables.x"}},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"id": {}, "name": {}},
		},
		tableCases: map[string]tableCaseInfo{},
		ruleIDSet:  map[string]bool{"feature.flows.x.rules.r1": true},
		flowOperationProtocols: map[string]map[string]map[string]bool{
			"feature.flows.x": {"op": {"cap.protocols.http.x.get": true}},
		},
		flowOperationBackend: map[string]map[string]map[string]bool{
			"feature.flows.x": {"op": {"feature.flows.x.rules.r1": true}},
		},
		serviceRules: map[string]map[string]bool{
			"cap.services.x.services.get": {"feature.flows.x.rules.r1": true},
		},
		permissionSet: map[string]bool{"platform.security.permissions.x": true},
		eventPayloads: map[string]map[string]eventField{"cap.events.x.topics.created": {}},
	}
	c.checkProtocolScenarioItem("where", "scenario.protocols.http.x.scenarios.bad", map[string]any{
		"actor": map[string]any{"anonymous": false, "permissions": []any{"platform.security.permissions.missing"}},
		"given": map[string]any{"db": map[string]any{"data.tables.other": []any{}}},
		"steps": []any{map[string]any{
			"id":        "get",
			"dimension": "negative",
			"operation": "cap.protocols.http.x.get",
			"rules":     []any{"feature.flows.x.rules.missing"},
			"tables":    []any{"scenario.tables.x.scenarios.missing"},
			"when":      map[string]any{"path": map[string]any{}, "query": map[string]any{}},
			"then": map[string]any{
				"response": map[string]any{"status": 500},
				"db": map[string]any{
					"added":     map[string]any{"data.tables.x": []any{map[string]any{"id": 1}}},
					"changed":   map[string]any{},
					"removed":   map[string]any{},
					"unchanged": "loose",
				},
				"events": []any{"cap.events.x.topics.missing"},
			},
		}},
	}, map[string]bool{"platform.security.roles.admin": true})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[protocol-scenario-refs]", "[protocol-scenario-db]", "[protocol-scenario-structure]", "[protocol-scenario-tables]", "[protocol-scenario-dimension]", "unknown table scenario", "write table data.tables.x is not covered", "unknown permission"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	c.errs = nil
	c.checkProtocolScenarioItem("where", "scenario.protocols.http.x.scenarios.positive", map[string]any{
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{"data.tables.x": []any{}, "data.tables.other": []any{}}},
		"steps": []any{map[string]any{
			"id":        "get",
			"dimension": "positive",
			"operation": "cap.protocols.http.x.get",
			"tables":    []any{"scenario.tables.x.scenarios.missing"},
			"when":      map[string]any{"path": map[string]any{"id": 1}, "query": map[string]any{"q": "v"}},
			"then": map[string]any{
				"error":    "platform.errors.common.errors.X",
				"response": map[string]any{"status": 500},
				"db":       map[string]any{"added": map[string]any{}, "changed": map[string]any{}, "removed": map[string]any{}, "unchanged": "strict"},
			},
		}},
	}, map[string]bool{})
	mustContainRule(t, c.errs, "protocol-scenario-dimension")
}

func TestPageScenarioRules(t *testing.T) {
	page := &pageInfo{
		ID:     "feature.pages.x",
		Fields: map[string]pageFieldInfo{"name": {}},
		Widgets: map[string]pageWidgetInfo{
			"form":  {ID: "form", Widget: "form"},
			"table": {ID: "table", Widget: "table", Source: "list"},
		},
		Sources: map[string]pageSourceInfo{"list": {
			Actions: []pageSourceAction{{Action: "feature.pages.x.actions.load", From: "params", Field: "id"}},
			Widgets: []string{"table"},
		}},
		Actions: map[string]pageActionInfo{
			"load": {Params: []pageActionParam{{ID: "id", Type: "_types.basics.integer"}}},
			"submit": {Steps: []pageStepInfo{{
				Kind:      "operations",
				Operation: "feature.flows.x.operations.create",
				Input:     []pageStepInput{{ID: "name", Value: "form.name"}},
				Errors:    []pageErrorInfo{{Code: "platform.errors.common.errors.X", Show: "toast"}},
			}}},
		},
	}
	c := &Checker{
		flowIDs:        map[string]bool{"feature.flows.x": true},
		flowOperations: map[string]map[string]bool{"feature.flows.x": {"create": true}},
		pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.create": {ID: "feature.flows.x.operations.create", Protocols: []string{"cap.protocols.http.x.create"}, Errors: map[string]bool{"platform.errors.common.errors.X": true}},
		},
		flowOperationRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"create": {"feature.flows.x.rules.r1": true}},
		},
		protocolCases: map[string]map[string]bool{
			"scenario.protocols.http.x.scenarios.create_success": {"cap.protocols.http.x.create": true},
		},
		pages: map[string]*pageInfo{"feature.pages.x": page},
		serviceQueryClosure: map[string]map[string]bool{
			"cap.services.x.services.create": {"data.queries.x.queries.create": true},
		},
		queries: map[string]*queryInfo{
			"data.queries.x.queries.create": {Targets: []string{"data.tables.x"}, Writes: []string{"data.tables.x"}},
		},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.x": {"id": {}, "name": {}},
		},
		routeIDSet:      map[string]bool{"feature.routes.web-admin.x": true},
		routePaths:      map[string]string{"feature.routes.web-admin.x": "/x/:id"},
		pageRouteByPage: map[string]string{"feature.pages.x": "feature.routes.web-admin.x"},
		permissionSet:   map[string]bool{"platform.security.permissions.x": true},
		eventPayloads:   map[string]map[string]eventField{"cap.events.x.topics.created": {}},
	}
	c.checkPageScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": false, "permissions": []any{"platform.security.permissions.missing"}},
		"given": map[string]any{"db": map[string]any{"data.tables.other": []any{}}},
		"steps": []any{map[string]any{
			"id":          "create",
			"dimension":   "negative",
			"kind":        "missing",
			"page":        "feature.pages.x",
			"action":      "submit",
			"rules":       []any{"feature.flows.x.rules.missing"},
			"protocols":   []any{"scenario.protocols.http.x.scenarios.missing"},
			"input":       map[string]any{"missing": "v"},
			"path_params": map[string]any{},
			"row":         map[string]any{"table": "missing", "key": map[string]any{"id": 1}},
			"then": map[string]any{
				"route":   "feature.routes.web-admin.missing",
				"state":   "missing",
				"visible": []any{"missing"},
				"hidden":  []any{"missing"},
				"data":    map[string]any{"missing": 1},
				"db": map[string]any{
					"added":     map[string]any{"data.tables.x": []any{map[string]any{"id": 1}}},
					"changed":   map[string]any{},
					"removed":   map[string]any{},
					"unchanged": "loose",
				},
				"events": []any{"cap.events.x.topics.missing"},
			},
		}},
	}, map[string]bool{"platform.security.roles.admin": true})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"[page-scenario-refs]", "[page-scenario-structure]", "[page-scenario-protocols]", "[page-scenario-db]", "[page-scenario-dimension]", "unknown permission", "does not invoke"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	c.errs = nil
	c.checkPageScenarioItem("where", map[string]any{"flow": "feature.flows.x", "actor": map[string]any{"anonymous": true}, "given": map[string]any{"db": map[string]any{}}, "steps": []any{}}, map[string]bool{})
	mustContainRule(t, c.errs, "page-scenario-structure")
}

func TestPageScenarioProtocolsOptionalWithoutCalls(t *testing.T) {
	page := &pageInfo{
		ID:     "feature.pages.x",
		Fields: map[string]pageFieldInfo{},
		Widgets: map[string]pageWidgetInfo{
			"btn": {ID: "btn", Widget: "button"},
		},
		Actions: map[string]pageActionInfo{
			"go": {Steps: []pageStepInfo{{Kind: "operations", Operation: "feature.flows.x.operations.go"}}},
		},
	}
	c := &Checker{
		flowIDs: map[string]bool{"feature.flows.x": true},
		flowOperations: map[string]map[string]bool{
			"feature.flows.x": {"go": true},
		},
		pageFlowOps: map[string]pageFlowOp{
			"feature.flows.x.operations.go": {ID: "feature.flows.x.operations.go"},
		},
		flowOperationRules: map[string]map[string]map[string]bool{
			"feature.flows.x": {"go": {}},
		},
		pages:           map[string]*pageInfo{"feature.pages.x": page},
		routeIDSet:      map[string]bool{"feature.routes.web-admin.x": true},
		routePaths:      map[string]string{"feature.routes.web-admin.x": "/x"},
		pageRouteByPage: map[string]string{"feature.pages.x": "feature.routes.web-admin.x"},
		permissionSet:   map[string]bool{},
	}
	c.checkPageScenarioItem("where", map[string]any{
		"flow":  "feature.flows.x",
		"actor": map[string]any{"anonymous": true},
		"given": map[string]any{"db": map[string]any{}},
		"steps": []any{map[string]any{
			"id":        "go",
			"dimension": "positive",
			"kind":      "go",
			"page":      "feature.pages.x",
			"action":    "go",
			"then": map[string]any{
				"db": map[string]any{
					"added":     map[string]any{},
					"changed":   map[string]any{},
					"removed":   map[string]any{},
					"unchanged": "strict",
				},
			},
		}},
	}, map[string]bool{})
	if strings.Contains(strings.Join(c.errs, "\n"), "page-scenario-protocols") {
		t.Fatalf("no-call action should not require protocols: %v", c.errs)
	}
}
