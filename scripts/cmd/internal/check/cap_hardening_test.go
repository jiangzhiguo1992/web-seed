package check

import (
	"strings"
	"testing"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

func TestCronTimezoneValidation(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.crons")
	valid := `id: cap.crons
summary: "x"
schema_version: 1
stability: draft
do_not: []
crons:
  - id: cleanup
    summary: "x"
    service: cap.services.x.services.get
    start_by: [cap.services.x.services.get.steps.entry]
    stop_by: []
    schedule: "*/15 * * * *"
    timezone: UTC
    misfire: skip
    overlap: forbid
    max_concurrency: 1
    execution_timeout: 10m
    lease_ttl: 20m
`
	rel := "contracts/capabilities/crons.yaml"
	services := map[string]serviceMeta{"cap.services.x.services.get": {}}
	c := &Checker{root: root}
	writeCapFile(t, root, rel, valid)
	c.checkCronsDoc(schema, services)
	if len(c.errs) != 0 {
		t.Fatalf("valid cron timezone/misfire reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, strings.Replace(valid, "timezone: UTC", "timezone: Mars/Phobos", 1))
	c.checkCronsDoc(schema, services)
	mustContainRule(t, c.errs, "cron-schedule")
	if !strings.Contains(strings.Join(c.errs, "\n"), "invalid timezone") {
		t.Fatalf("invalid timezone not reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, strings.Replace(valid, "misfire: skip", "misfire: sometimes", 1))
	c.checkCronsDoc(schema, services)
	if !strings.Contains(strings.Join(c.errs, "\n"), "schema.enum") {
		t.Fatalf("invalid misfire not reported: %v", c.errs)
	}
}

func TestHTTPErrorCoverage(t *testing.T) {
	const (
		wire    = "platform.errors.x.errors.Wire"
		backend = "platform.errors.x.errors.Backend"
	)
	policy := httpPolicy{ErrorCodes: openapispec.ErrorCodePolicy{
		Errors:       map[string]openapispec.WireErrorCode{wire: {Code: 40000, Status: 409}},
		WireMappings: map[string][]string{wire: {backend}},
	}}
	c := &Checker{
		wireErrSet:     map[string]bool{wire: true},
		backendErrFull: map[string]bool{backend: true},
	}
	target := serviceMeta{errors: map[string]bool{backend: true}}
	c.checkHTTPErrorCoverage("x.yaml", "get", "/x", "cap.services.x.services.get", target, map[string]any{
		"409": map[string]any{"x-error-codes": []any{map[string]any{"error": wire}}},
	}, policy)
	if len(c.errs) != 0 {
		t.Fatalf("covered service error reported: %v", c.errs)
	}

	c.errs = nil
	c.checkHTTPErrorCoverage("x.yaml", "get", "/x", "cap.services.x.services.get", target, map[string]any{}, policy)
	mustContainRule(t, c.errs, "http-errors")
	if !strings.Contains(strings.Join(c.errs, "\n"), backend) || !strings.Contains(strings.Join(c.errs, "\n"), wire) {
		t.Fatalf("uncovered backend-to-wire error not reported with both ids: %v", c.errs)
	}
}

func TestHTTPReturnBindingCoverage(t *testing.T) {
	target := serviceMeta{returns: map[string]returnType{"value": {typ: "_types.basics.string"}}}
	c := &Checker{}
	c.checkHTTPReturnCoverage("x.yaml", "get", "/x", "cap.services.x.services.get", target, map[string]any{
		"200": map[string]any{"x-contract-return": "cap.services.x.services.get.returns.value"},
	})
	if len(c.errs) != 0 {
		t.Fatalf("bound return reported: %v", c.errs)
	}

	c.errs = nil
	c.checkHTTPReturnCoverage("x.yaml", "get", "/x", "cap.services.x.services.get", target, map[string]any{"200": map[string]any{}})
	mustContainRule(t, c.errs, "http-service-return")

	c.errs = nil
	c.checkHTTPReturnCoverage("x.yaml", "get", "/x", "cap.services.x.services.get", target, map[string]any{
		"200": map[string]any{"x-contract-return": "cap.services.x.services.get.returns.value"},
		"201": map[string]any{"x-contract-return": "cap.services.x.services.get.returns.value"},
	})
	if !strings.Contains(strings.Join(c.errs, "\n"), "bound 2 times") {
		t.Fatalf("duplicate return binding not reported: %v", c.errs)
	}
}

func TestHTTPResponseHeaderReturnBinding(t *testing.T) {
	target := serviceMeta{returns: map[string]returnType{"url": {typ: "_types.basics.string"}}}
	responses := map[string]any{"201": map[string]any{"headers": map[string]any{
		"Location": map[string]any{
			"schema":                   map[string]any{"type": "string"},
			"x-contract-header-return": "cap.services.x.services.get.returns.url",
		},
	}}}
	c := &Checker{}
	c.checkHTTPResponseHeaderReturns("x.yaml", "post", "/x", "cap.services.x.services.get", target, responses, map[string]any{})
	if len(c.errs) != 0 {
		t.Fatalf("valid dynamic response header reported: %v", c.errs)
	}

	c.errs = nil
	c.checkHTTPResponseHeaderReturns("x.yaml", "post", "/x", "cap.services.x.services.get", target, map[string]any{"201": map[string]any{"headers": map[string]any{
		"Location": map[string]any{
			"schema":                   map[string]any{"type": "integer"},
			"x-contract-header-return": "cap.services.x.services.get.returns.url",
		},
	}}}, map[string]any{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "differs from return url") {
		t.Fatalf("incompatible response header return not reported: %v", c.errs)
	}

	c.errs = nil
	c.checkHTTPResponseHeaderReturns("x.yaml", "post", "/x", "cap.services.x.services.get", target, map[string]any{"201": map[string]any{"headers": map[string]any{
		"Location": map[string]any{
			"schema":                   map[string]any{"type": "string"},
			"x-contract-header-return": "cap.services.x.services.get.returns.missing",
		},
	}}}, map[string]any{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "unknown service return") {
		t.Fatalf("unknown response header return not reported: %v", c.errs)
	}
}

func TestHTTPDeprecatedOperation(t *testing.T) {
	doc := map[string]any{
		"id": "cap.protocols.http.x",
		"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{"x": map[string]any{
			"get": map[string]any{"deprecated": true, "response": map[string]any{"200": map[string]any{}}},
		}}}},
	}
	ops := rawHTTPOps(doc, httpPolicy{Deprecated: []int{410}}, "stable", nil)
	if len(ops) != 1 || !ops[0].Statuses[410] {
		t.Fatalf("deprecated operation statuses = %v", ops)
	}

	c := &Checker{}
	c.checkHTTPHeaders("x.yaml", "get", "/x", map[string]any{
		"responses": map[string]any{"200": map[string]any{"headers": map[string]any{}}},
	}, httpPolicy{}, true)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "deprecated operation 2xx response must declare Deprecation header") ||
		!strings.Contains(got, "deprecated operation 2xx response must declare Sunset header") {
		t.Fatalf("deprecated operation header requirement not reported: %v", c.errs)
	}
}

func TestHTTPRequestHeaderMappingValidation(t *testing.T) {
	target := serviceMeta{
		id:             "cap.services.x.services.get",
		paramDecls:     map[string]string{"tenant": "_types.basics.string"},
		requiredParams: map[string]bool{"tenant": true},
	}
	op := map[string]any{
		"parameters": []any{map[string]any{
			"name": "X-Tenant", "in": "header",
			"schema": map[string]any{"type": "string"},
		}},
		"x-service-params": map[string]any{"header": []any{map[string]any{
			"from": "X-Tenant", "to": "cap.services.x.services.get.params.tenant", "type": "_types.basics.string",
		}}},
	}
	c := &Checker{}
	c.checkHTTPRequest("x.yaml", "post", "/x", op, target, map[string]any{}, map[string]bool{}, map[string]map[string]any{}, map[string]string{})
	if len(c.errs) != 0 {
		t.Fatalf("valid header mapping reported: %v", c.errs)
	}

	op["parameters"] = []any{map[string]any{
		"name": "X-Tenant", "in": "header",
		"schema": map[string]any{"type": "integer"},
	}}
	c.errs = nil
	c.checkHTTPRequest("x.yaml", "post", "/x", op, target, map[string]any{}, map[string]bool{}, map[string]map[string]any{}, map[string]string{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "header X-Tenant type differs from service field params.tenant") {
		t.Fatalf("header mapping type mismatch not reported: %v", c.errs)
	}
}

func TestLogicWithErrorsRequiresRules(t *testing.T) {
	c := &Checker{}
	doc := map[string]any{
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "t", "kind": "logic", "summary": "x",
			"input": []any{}, "output": []any{},
			"errors": []any{map[string]any{"error": "platform.errors.x.errors.E", "sources": []any{"self"}}},
			"rules":  []any{},
			"goto":   "$end",
		}},
	}
	c.checkServiceItem(doc, "contracts/capabilities/services/x.yaml", "cap.services.x.services.get", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "kind=logic with errors requires non-empty rules") {
		t.Fatalf("logic step with errors and empty rules not reported: %v", c.errs)
	}
}

func TestWhenRequiresNonEmptyBranches(t *testing.T) {
	c := &Checker{}
	c.checkStepWhen(map[string]any{"when": []any{}}, map[string]any{}, "when", stepTypeContext{}, "x.yaml", "choose", map[string]int{}, 0)
	if !strings.Contains(strings.Join(c.errs, "\n"), "kind=when requires non-empty when branches") {
		t.Fatalf("empty when not reported: %v", c.errs)
	}
}
