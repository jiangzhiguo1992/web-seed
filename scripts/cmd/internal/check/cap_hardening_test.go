package check

import (
	"fmt"
	"path/filepath"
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
    sync_errors: []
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
		wire    = "platform.errors.x.errors.WIRE"
		backend = "platform.errors.x.errors.BACKEND"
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
		paramDecls:     map[string]string{"tenant": "_types.basics.string"},
		requiredParams: map[string]bool{"tenant": true},
	}
	op := map[string]any{
		"parameters": []any{map[string]any{
			"name": "X-Tenant", "in": "header",
			"schema": map[string]any{"type": "string"},
		}},
		"x-service-params": map[string]any{"header": []any{map[string]any{
			"from": "X-Tenant", "to": "params.tenant", "type": "_types.basics.string",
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

func TestServiceRequiredLockNestedTransactionRejected(t *testing.T) {
	for _, lock := range []string{"required_lock_r", "required_lock_w"} {
		t.Run(lock, func(t *testing.T) {
			target := serviceMeta{
				module:         "x",
				visibility:     "public",
				txMode:         lock,
				params:         map[string]bool{"ctx": true},
				requiredParams: map[string]bool{},
			}
			doc := map[string]any{
				"summary": "x", "tx_mode": "required",
				"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
				"returns": []any{},
				"steps": []any{
					map[string]any{"id": "call", "kind": "service", "summary": "x", "goto": "$end", "service": "cap.services.x.services.target"},
				},
			}
			c := &Checker{}
			c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
				map[string]serviceMeta{"cap.services.x.services.target": target}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
			got := strings.Join(c.errs, "\n")
			if !strings.Contains(got, "must not call tx_mode="+lock) || !strings.Contains(got, "[service-transaction]") {
				t.Fatalf("nested %s transaction not reported: %v", lock, c.errs)
			}
		})
	}
}

func TestServiceTxModeRequiredLockAccepted(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.services")
	rel := "contracts/capabilities/services/x.yaml"
	for _, mode := range []string{"required_lock_r", "required_lock_w"} {
		writeCapFile(t, root, rel, fmt.Sprintf(`id: cap.services.x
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
    tx_mode: %s
    params:
      - { name: ctx, type: context.Context }
    returns:
      - { name: err, type: error, value: "*" }
    steps:
      - id: load
        kind: logic
        summary: "x"
        input: []
        output: []
        errors: []
        rules: []
        goto: "$end"
`, mode))
		doc, err := loadYAML(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		c := &Checker{root: root, errCodeSet: map[string]bool{}, permissionSet: map[string]bool{}}
		c.checkServiceDoc(doc, rel, schema, map[string]bool{})
		if strings.Contains(strings.Join(c.errs, "\n"), "tx_mode") {
			t.Fatalf("tx_mode=%s rejected by schema: %v", mode, c.errs)
		}
	}
}
