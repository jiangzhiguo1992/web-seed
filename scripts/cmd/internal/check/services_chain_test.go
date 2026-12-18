// services_chain_test.go 覆盖 service steps 的输入/输出数据链硬约束。
package check

import (
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func inputList(m map[string]any) []any {
	var items []any
	for name, value := range m {
		items = append(items, map[string]any{"id": name, "value": value, "description": "x"})
	}
	return items
}

func runServiceItem(t *testing.T, doc map[string]any, c *Checker) string {
	t.Helper()
	if c.errCodeSet == nil {
		c.errCodeSet = map[string]bool{"COMMON_INTERNAL": true}
	}
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	return strings.Join(c.errs, "\n")
}

func logicStep(id string) map[string]any {
	return map[string]any{"id": id, "kind": "logic", "summary": "x", "rules": []any{}, "output": []any{}, "errors": []any{}}
}

func TestServiceCronAndProtocolTarget(t *testing.T) {
	base := func(step map[string]any) map[string]any {
		return map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   []any{step},
		}
	}
	cronStep := map[string]any{"id": "entry", "kind": "cron_start", "summary": "x", "input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{}, "goto": "$end"}
	stopStep := map[string]any{"id": "stop", "kind": "cron_stop", "summary": "x", "input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{}, "goto": "$end"}
	protocolStep := map[string]any{"id": "call", "kind": "protocol", "summary": "x", "protocol": "cap.protocols.external.huawei_sms.operations.send_sms", "input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{}, "goto": "$end"}
	run := func(step map[string]any) string {
		c := &Checker{
			cronIDs:      map[string]bool{"cap.crons.crons.cleanup": true},
			cronServices: map[string]string{"cap.crons.crons.cleanup": "cap.services.x.services.other"},
			externalProtocolOps: map[string]externalProtocolOperation{
				"cap.protocols.external.huawei_sms.operations.send_sms": {},
			},
		}
		c.checkServiceItem(base(step), "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}

	valid := map[string]any{}
	for k, v := range cronStep {
		valid[k] = v
	}
	valid["cron"] = "cap.crons.crons.cleanup"
	if got := run(valid); strings.Contains(got, "[service-step-target]") || strings.Contains(got, "[service-ref]") {
		t.Fatalf("valid cron target reported: %s", got)
	}
	stopValid := map[string]any{}
	for k, v := range stopStep {
		stopValid[k] = v
	}
	stopValid["cron"] = "cap.crons.crons.cleanup"
	if got := run(stopValid); strings.Contains(got, "[service-step-target]") || strings.Contains(got, "[service-ref]") {
		t.Fatalf("valid cron_stop target reported: %s", got)
	}
	badShape := map[string]any{}
	for k, v := range valid {
		badShape[k] = v
	}
	badShape["output"] = []any{map[string]any{"id": "x", "type": "_types.basics.string"}}
	if got := run(badShape); !strings.Contains(got, "output must be empty") {
		t.Fatalf("cron_start output not reported: %s", got)
	}
	for field, value := range map[string]any{
		"validations": []any{"data.entities.x.validation.v"},
		"lifecycles":  []any{"cap.lifecycles.x.create"},
	} {
		bad := map[string]any{}
		for k, v := range valid {
			bad[k] = v
		}
		bad[field] = value
		got := run(bad)
		if !strings.Contains(got, "[service-step-fields]") {
			t.Fatalf("cron_start %s not reported: %s", field, got)
		}
		if strings.Contains(got, "[service-errors]") {
			t.Fatalf("cron_start %s produced contradictory service-errors: %s", field, got)
		}
	}
	badStopShape := map[string]any{}
	for k, v := range stopValid {
		badStopShape[k] = v
	}
	badStopShape["errors"] = []any{map[string]any{"error": "platform.errors.x.errors.X", "sources": []any{"self"}}}
	if got := run(badStopShape); !strings.Contains(got, "errors must be empty") {
		t.Fatalf("cron_stop errors not reported: %s", got)
	}
	crossStop := &Checker{
		cronIDs:      map[string]bool{"cap.crons.crons.cleanup": true},
		cronServices: map[string]string{"cap.crons.crons.cleanup": "cap.services.x.services.other"},
	}
	crossStop.checkServiceItem(base(stopValid), "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if strings.Contains(strings.Join(crossStop.errs, "\n"), "belongs to") {
		t.Fatalf("cron_stop must allow cross-service target: %v", crossStop.errs)
	}
	if got := run(cronStep); !strings.Contains(got, "requires cron ref") {
		t.Fatalf("missing cron target not reported: %s", got)
	}
	bad := map[string]any{}
	for k, v := range valid {
		bad[k] = v
	}
	bad["cron"] = "cap.crons.crons.other"
	if got := run(bad); !strings.Contains(got, "unknown cron") {
		t.Fatalf("unknown cron not reported: %s", got)
	}
	handlerSame := &Checker{
		cronIDs:      map[string]bool{"cap.crons.crons.cleanup": true},
		cronServices: map[string]string{"cap.crons.crons.cleanup": "cap.services.x.services.run"},
	}
	handlerSame.checkServiceItem(base(valid), "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(handlerSame.errs, "\n"), "handled by the same service") {
		t.Fatalf("cron_start in handler not reported: %v", handlerSame.errs)
	}
	handlerSame.errs = nil
	handlerSame.checkServiceItem(base(stopValid), "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(handlerSame.errs, "\n"), "handled by the same service") {
		t.Fatalf("cron_stop in handler not reported: %v", handlerSame.errs)
	}
	if got := run(protocolStep); strings.Contains(got, "[service-step-target]") || strings.Contains(got, "[service-ref]") {
		t.Fatalf("valid external protocol target reported: %s", got)
	}
	unknownProtocol := map[string]any{}
	for k, v := range protocolStep {
		unknownProtocol[k] = v
	}
	unknownProtocol["protocol"] = "cap.protocols.external.huawei_sms.operations.missing"
	if got := run(unknownProtocol); !strings.Contains(got, "unknown external protocol operation") || !strings.Contains(got, "[service-ref]") {
		t.Fatalf("unknown external protocol operation not reported: %s", got)
	}
	short := map[string]any{}
	for k, v := range protocolStep {
		short[k] = v
	}
	short["protocol"] = "cap.protocols.http.x.paths.admin.v1.a.get"
	if got := run(short); !strings.Contains(got, "must start with cap.protocols.external.") {
		t.Fatalf("non-external protocol not reported: %s", got)
	}
}

func TestServiceQueryInputRequiredAndExact(t *testing.T) {
	q := &queryInfo{
		ID:      "data.queries.x.queries.q",
		Params:  []queryParam{{Name: "id"}, {Name: "note", Nullable: true}},
		Returns: []queryReturn{{Name: "row", Kind: "scalar", Type: "string"}, {Name: "err", Kind: "error"}},
	}
	base := func(input map[string]any) map[string]any {
		step := map[string]any{"id": "run", "kind": "query", "summary": "x", "input": inputList(input),
			"query": q.ID, "goto": "$end"}
		return map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   []any{step},
		}
	}
	checker := func() *Checker {
		return &Checker{
			queries:          map[string]*queryInfo{q.ID: q},
			queryReturnTypes: map[string]map[string]returnType{q.ID: {"row": {typ: "string"}}},
		}
	}

	if got := runServiceItem(t, base(map[string]any{"id": "params.ctx"}), checker()); strings.Contains(got, "missing required param id") {
		t.Fatalf("nullable param treated as required: %s", got)
	}
	if got := runServiceItem(t, base(nil), checker()); !strings.Contains(got, "missing required param id") {
		t.Fatalf("missing required query param not reported: %s", got)
	}
	if got := runServiceItem(t, base(map[string]any{"id": "params.ctx", "nope": "params.ctx"}), checker()); !strings.Contains(got, "has no param nope") {
		t.Fatalf("extra query param not reported: %s", got)
	}
}

func TestServiceCallInputRequiredAndExact(t *testing.T) {
	target := serviceMeta{
		module:         "x",
		visibility:     "public",
		params:         map[string]bool{"account_id": true, "ctx": true},
		requiredParams: map[string]bool{"account_id": true},
		returns:        map[string]returnType{"value": {typ: "string"}},
	}
	base := func(input map[string]any) map[string]any {
		step := map[string]any{"id": "call", "kind": "service", "summary": "x", "service": "cap.services.x.services.target", "goto": "$end"}
		if input != nil {
			items := make([]any, 0, len(input))
			for name, value := range input {
				items = append(items, map[string]any{"id": name, "value": value, "description": "x"})
			}
			step["input"] = items
		}
		return map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}, map[string]any{"id": "account_id", "type": "integer"}},
			"returns": []any{},
			"steps":   []any{step},
		}
	}
	run := func(doc map[string]any) string {
		c := &Checker{}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{"cap.services.x.services.target": target}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}

	if got := run(base(map[string]any{"account_id": "params.account_id"})); strings.Contains(got, "missing required param") || strings.Contains(got, "must not pass ctx") {
		t.Fatalf("valid service input reported: %s", got)
	}
	if got := run(base(nil)); !strings.Contains(got, "missing required param account_id") {
		t.Fatalf("missing required service param not reported: %s", got)
	}
	if got := run(base(map[string]any{"account_id": "params.account_id", "ctx": "params.ctx"})); !strings.Contains(got, "must not pass ctx") {
		t.Fatalf("ctx input not reported: %s", got)
	}
}

func TestServiceChainOutputAndParamUsage(t *testing.T) {
	base := func(steps []any, params []any, returns []any) map[string]any {
		return map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params": params, "returns": returns, "steps": steps,
		}
	}
	run := func(doc map[string]any) string { return runServiceItem(t, doc, &Checker{}) }

	t.Run("return requires value", func(t *testing.T) {
		doc := base([]any{map[string]any{
			"id": "run", "kind": "logic", "summary": "x",
			"rules":  []any{},
			"errors": []any{}, "output": []any{},
			"goto": "$end",
		}}, []any{map[string]any{"id": "ctx", "type": "context.Context"}}, []any{map[string]any{"id": "value", "type": "string"}})
		if got := run(doc); (!strings.Contains(got, "return value requires value") && !strings.Contains(got, "references value")) || !strings.Contains(got, "[service-output-value]") {
			t.Fatalf("missing return value not reported: %s", got)
		}
	})

	t.Run("return value source must resolve", func(t *testing.T) {
		doc := base([]any{map[string]any{
			"id": "run", "kind": "logic", "summary": "x",
			"rules":  []any{},
			"errors": []any{}, "output": []any{},
			"goto": "$end",
		}}, []any{map[string]any{"id": "ctx", "type": "context.Context"}}, []any{map[string]any{"id": "value", "type": "string", "value": "step.run.value"}})
		if got := run(doc); !strings.Contains(got, "unknown step output value") || !strings.Contains(got, "[service-input-ref]") {
			t.Fatalf("unknown return source not reported: %s", got)
		}
	})

	t.Run("explicit output must be consumed or returned", func(t *testing.T) {
		doc := base([]any{map[string]any{
			"id": "run", "kind": "logic", "summary": "x",
			"rules":  []any{},
			"errors": []any{}, "output": []any{map[string]any{"id": "other", "type": "string"}},
			"goto": "$end",
		}}, []any{map[string]any{"id": "ctx", "type": "context.Context"}}, []any{})
		if got := run(doc); !strings.Contains(got, "output other is not consumed") || !strings.Contains(got, "[service-chain]") {
			t.Fatalf("unused output not reported: %s", got)
		}
	})

	t.Run("output consumed by later step input", func(t *testing.T) {
		doc := base([]any{
			map[string]any{
				"id": "load", "kind": "logic", "summary": "x",
				"rules": []any{}, "errors": []any{}, "output": []any{map[string]any{"id": "value", "type": "string"}},
				"goto": "use",
			},
			map[string]any{
				"id": "use", "kind": "logic", "summary": "x",
				"rules": []any{}, "errors": []any{}, "input": []any{map[string]any{"id": "v", "value": "step.load.value", "description": "x"}},
				"output": []any{},
				"goto":   "$end",
			},
		}, []any{map[string]any{"id": "ctx", "type": "context.Context"}}, []any{})
		if got := run(doc); len(strings.TrimSpace(got)) != 0 {
			t.Fatalf("consumed output reported: %s", got)
		}
	})

	t.Run("return value consumes output", func(t *testing.T) {
		doc := base([]any{
			map[string]any{
				"id": "load", "kind": "logic", "summary": "x",
				"rules": []any{}, "errors": []any{}, "output": []any{map[string]any{"id": "value", "type": "string"}},
				"goto": "$end",
			},
		}, []any{map[string]any{"id": "ctx", "type": "context.Context"}}, []any{map[string]any{"id": "value", "type": "string", "value": "step.load.value"}})
		if got := run(doc); strings.Contains(got, "not consumed") {
			t.Fatalf("return value did not consume output: %s", got)
		}
	})

	t.Run("unused service param", func(t *testing.T) {
		doc := base([]any{map[string]any{
			"id": "run", "kind": "logic", "summary": "x",
			"rules":  []any{},
			"errors": []any{}, "output": []any{},
			"goto": "$end",
		}}, []any{
			map[string]any{"id": "ctx", "type": "context.Context"},
			map[string]any{"id": "value", "type": "string"},
		}, []any{})
		if got := run(doc); !strings.Contains(got, "param value is not consumed") || !strings.Contains(got, "[service-chain]") {
			t.Fatalf("unused param not reported: %s", got)
		}
	})
}

func TestServiceNestedInputPath(t *testing.T) {
	c := &Checker{methodTypeDefs: map[string]map[string]any{
		"Filter": {
			"kind": "_types.schemas.object",
			"properties": []any{
				map[string]any{"id": "status", "schema": map[string]any{"type": "integer"}},
			},
		},
	}}
	doc := map[string]any{"params": []any{
		map[string]any{"id": "ctx", "type": "context.Context"},
		map[string]any{"id": "filter", "type": "Filter"},
	}}
	c.checkServiceParamExpr("params.filter.status", doc, map[string]int{}, map[string]int{}, nil, nil, nil, "f", "s")
	if len(c.errs) != 0 {
		t.Fatalf("valid nested input reported: %v", c.errs)
	}
	c.errs = nil
	c.checkServiceParamExpr("params.filter.missing", doc, map[string]int{}, map[string]int{}, nil, nil, nil, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "unknown field missing") {
		t.Fatalf("unknown nested input not reported: %v", c.errs)
	}
}

func TestServiceExprInputRejected(t *testing.T) {
	c := &Checker{}
	doc := map[string]any{"params": []any{
		map[string]any{"id": "ctx", "type": "context.Context"},
	}}
	c.checkServiceParamExpr("expr: hash(password)", doc, map[string]int{}, map[string]int{}, nil, nil, nil, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "inline expressions are not allowed") {
		t.Fatalf("expr input not rejected: %v", c.errs)
	}
}

func TestServiceInputSourceIsHardConstrained(t *testing.T) {
	q := &queryInfo{ID: "data.queries.x.queries.q", Params: []queryParam{{Name: "id"}}}
	run := func(input any) string {
		step := map[string]any{"id": "run", "kind": "query", "summary": "x", "input": input,
			"query": q.ID, "goto": "$end"}
		doc := map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}, map[string]any{"id": "id", "type": "integer"}},
			"returns": []any{},
			"steps":   []any{step},
		}
		c := &Checker{queries: map[string]*queryInfo{q.ID: q}}
		return runServiceItem(t, doc, c)
	}

	if got := run(inputList(map[string]any{"id": "input.id"})); !strings.Contains(got, "must be params.<path>") || !strings.Contains(got, "[service-input-format]") {
		t.Fatalf("input.* source not rejected: %s", got)
	}
	if got := run(inputList(map[string]any{"id": "params.nope"})); !strings.Contains(got, "references params.nope") || !strings.Contains(got, "[service-input-ref]") {
		t.Fatalf("unknown params source not rejected: %s", got)
	}
	if got := run(inputList(map[string]any{"id": "expr: step.nope.x"})); !strings.Contains(got, "inline expressions are not allowed") || !strings.Contains(got, "[service-input-format]") {
		t.Fatalf("expr source not rejected: %s", got)
	}
	if got := run(inputList(map[string]any{"id": "step.nope.x"})); !strings.Contains(got, "not an earlier step") || !strings.Contains(got, "[service-input-order]") {
		t.Fatalf("unknown step source not rejected: %s", got)
	}
	if got := run(map[string]any{"id": "params.id"}); !strings.Contains(got, "input must be a list") {
		t.Fatalf("map input not rejected: %s", got)
	}
}

func TestServiceParamDefault(t *testing.T) {
	c := &Checker{}
	c.checkServiceParamDefault(map[string]any{"id": "limit", "type": "integer", "nullable": true, "default": 20}, "f", "s")
	if len(c.errs) != 0 {
		t.Fatalf("valid default reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceParamDefault(map[string]any{"id": "limit", "type": "integer", "default": 20}, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "default requires nullable:true") {
		t.Fatalf("non-nullable default not reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceParamDefault(map[string]any{"id": "limit", "type": "integer", "nullable": true, "default": "x"}, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "default must be an integer") {
		t.Fatalf("wrong default type not reported: %v", c.errs)
	}

	c.errs = nil
	c.checkServiceParamDefault(map[string]any{"id": "ctx", "type": "context.Context", "default": "x"}, "f", "s")
	if !strings.Contains(strings.Join(c.errs, "\n"), "ctx must not declare default") {
		t.Fatalf("ctx default not reported: %v", c.errs)
	}
}

func TestServiceTypeGrammar(t *testing.T) {
	c := &Checker{
		enumIDs:  map[string]bool{"data.enums.account.enums.x": true},
		entities: map[string]*entityInfo{"data.entities.e": {}},
	}
	for _, typ := range []string{"integer", "context.Context", "error", "any", "*data.entities.e", "List<data.entities.e>", "data.enums.account.enums.x"} {
		c.errs = nil
		c.checkTypeName(typ, map[string]bool{"Local": true}, "x")
		if len(c.errs) != 0 {
			t.Fatalf("valid type %s reported: %v", typ, c.errs)
		}
	}
	cases := []struct{ name, typ, want string }{
		{"list-nesting", "List<List<integer>>", "malformed type"},
		{"double-pointer", "**integer", "malformed type"},
		{"empty-list", "List<>", "malformed type"},
		{"map", "Map<integer>", "malformed type"},
		{"unknown-data-type", "data.foo.bar", "unknown type"},
		{"forbidden-data-tables", "data.tables.account", "data.tables.* is not a method type"},
		{"pointer-context", "*context.Context", "must be a bare value"},
		{"pointer-error", "*error", "must be a bare value"},
		{"list-context", "List<context.Context>", "must be a bare value"},
		{"list-error", "List<error>", "must be a bare value"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c.errs = nil
			c.checkTypeName(tc.typ, map[string]bool{"Local": true}, "x")
			got := strings.Join(c.errs, "\n")
			if !strings.Contains(got, tc.want) || !strings.Contains(got, "[service-param-type]") {
				t.Fatalf("%s not reported as %q with service-param-type: %s", tc.typ, tc.want, got)
			}
		})
	}
	t.Run("local-type", func(t *testing.T) {
		c.errs = nil
		c.checkTypeName("Local", map[string]bool{"Local": true}, "x")
		if len(c.errs) != 0 {
			t.Fatalf("local type reported: %v", c.errs)
		}
	})
}

func TestServiceNestedRequiredTransactionRejected(t *testing.T) {
	target := serviceMeta{
		module:         "x",
		visibility:     "public",
		txMode:         "required",
		params:         map[string]bool{"ctx": true},
		requiredParams: map[string]bool{},
	}
	doc := map[string]any{
		"summary": "x", "tx_mode": "read_only",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{
			map[string]any{"id": "call", "kind": "service", "summary": "x", "goto": "$end", "service": "cap.services.x.services.target"},
		},
	}
	c := &Checker{}
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{"cap.services.x.services.target": target}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must not call tx_mode=required") || !strings.Contains(got, "[service-transaction]") {
		t.Fatalf("nested required transaction not reported: %v", c.errs)
	}
}

func TestServiceInputTypeCompatibility(t *testing.T) {
	q := &queryInfo{
		ID:     "data.queries.x.queries.q",
		Params: []queryParam{{Name: "id", Type: "integer"}, {Name: "name", Type: "text"}, {Name: "ids", Type: "List<integer>"}, {Name: "status", Type: "integer"}, {Name: "state", Type: "data.enums.account.enums.account_status"}},
	}
	doc := map[string]any{"params": []any{
		map[string]any{"id": "ctx", "type": "context.Context"},
		map[string]any{"id": "id", "type": "integer"},
		map[string]any{"id": "name", "type": "string"},
		map[string]any{"id": "code", "type": "page_limit"},
		map[string]any{"id": "ids", "type": "List<integer>"},
		map[string]any{"id": "status", "type": "data.enums.account.enums.account_status"},
		map[string]any{"id": "state", "type": "data.enums.account.enums.account_status"},
		map[string]any{"id": "raw", "type": "integer"},
	}}
	tc := stepTypeContext{doc: doc, stepIndex: map[string]int{}, steps: []any{}, stepOutputs: []map[string]returnType{}}
	c := &Checker{valueTypes: contractspec.ValueTypes{
		TypeFamilies: map[string]contractspec.ValueTypeFamily{"integer": {}},
		CustomTypes: map[string]contractspec.CustomValueType{
			"page_limit": {Type: "_types.basics.integer.32"},
		},
	}}
	c.checkQueryInput(map[string]any{
		"id": "params.id", "name": "params.name", "ids": "params.ids", "status": "params.status", "state": "params.state",
	}, q, q.ID, "f", "s", tc)
	if len(c.errs) != 0 {
		t.Fatalf("valid input types reported: %v", c.errs)
	}

	c.errs = nil
	c.checkQueryInput(map[string]any{"id": "params.name", "ids": "params.id", "state": "params.raw", "name": "params.name", "status": "params.status"}, q, q.ID, "f", "s", tc)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"input id type string is not compatible with integer",
		"input ids type integer is not compatible with List<integer>",
		"input state type integer is not compatible with data.enums.account.enums.account_status",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %s", want, got)
		}
	}

	// 列表不能隐式收窄为标量。
	c.errs = nil
	c.checkQueryInput(map[string]any{
		"id": "params.ids", "name": "params.name", "ids": "params.ids", "status": "params.status", "state": "params.state",
	}, q, q.ID, "f", "s", tc)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "input id type List<integer> is not compatible with integer") {
		t.Fatalf("list-to-scalar not reported: %s", got)
	}

	// 自定义类型经类型族比较：page_limit（integer 族）可赋给 integer。
	c.errs = nil
	c.checkQueryInput(map[string]any{
		"id": "params.code", "name": "params.name", "ids": "params.ids", "status": "params.status", "state": "params.state",
	}, q, q.ID, "f", "s", tc)
	if len(c.errs) != 0 {
		t.Fatalf("custom type family reported: %v", c.errs)
	}
}

func TestServiceCallTypeCompatibility(t *testing.T) {
	target := serviceMeta{
		params:         map[string]bool{"ctx": true, "id": true, "label": true},
		requiredParams: map[string]bool{"id": true},
		paramDecls:     map[string]string{"id": "integer", "label": "*string"},
	}
	doc := map[string]any{"params": []any{
		map[string]any{"id": "ctx", "type": "context.Context"},
		map[string]any{"id": "id", "type": "integer"},
		map[string]any{"id": "label", "type": "string"},
	}}
	tc := stepTypeContext{doc: doc, stepIndex: map[string]int{}, steps: []any{}, stepOutputs: []map[string]returnType{}}
	c := &Checker{}
	c.checkServiceInput(map[string]any{"id": "params.id", "label": "params.label"}, target, "cap.services.x.services.y", "f", "s", tc)
	if len(c.errs) != 0 {
		t.Fatalf("valid service input types reported: %v", c.errs)
	}
	c.errs = nil
	c.checkServiceInput(map[string]any{"id": "params.label"}, target, "cap.services.x.services.y", "f", "s", tc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "input id type string is not compatible with integer") {
		t.Fatalf("service input type mismatch not reported: %v", c.errs)
	}
}

func TestServiceWriteClosure(t *testing.T) {
	writes := computeServiceWriteClosure(
		map[string]bool{"cap.services.x.services.writer": true},
		map[string][]string{
			"cap.services.x.services.a": {"cap.services.x.services.b"},
			"cap.services.x.services.b": {"cap.services.x.services.writer"},
		},
	)
	if !writes["cap.services.x.services.a"] || !writes["cap.services.x.services.b"] || !writes["cap.services.x.services.writer"] {
		t.Fatalf("write closure not propagated: %v", writes)
	}
	if writes["cap.services.x.services.reader"] {
		t.Fatalf("unexpected write: %v", writes)
	}
}

func TestServiceReadOnlyRejectsTransitiveWriter(t *testing.T) {
	target := serviceMeta{
		module:     "x",
		visibility: "public",
		txMode:     "none",
		params:     map[string]bool{"ctx": true},
	}
	doc := map[string]any{
		"summary": "x", "tx_mode": "read_only",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{
			map[string]any{"id": "call", "kind": "service", "summary": "x", "goto": "$end", "service": "cap.services.x.services.writer"},
		},
	}
	c := &Checker{serviceWrites: map[string]bool{"cap.services.x.services.writer": true}}
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{"cap.services.x.services.writer": target}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "tx_mode=read_only cannot call service cap.services.x.services.writer that writes tables") || !strings.Contains(got, "[service-transaction]") {
		t.Fatalf("transitive writer not reported: %v", c.errs)
	}
	doc["tx_mode"] = "required_lock_r"
	c = &Checker{serviceWrites: map[string]bool{"cap.services.x.services.writer": true}}
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
		map[string]serviceMeta{"cap.services.x.services.writer": target}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "tx_mode=required_lock_r cannot call service cap.services.x.services.writer that writes tables") || !strings.Contains(got, "[service-transaction]") {
		t.Fatalf("required_lock_r transitive writer not reported: %v", c.errs)
	}
}

func TestServiceQueryOutputMatchesReturns(t *testing.T) {
	q := &queryInfo{ID: "data.queries.x.queries.q"}
	run := func(output []any) string {
		c := &Checker{
			queries:          map[string]*queryInfo{q.ID: q},
			queryReturnTypes: map[string]map[string]returnType{q.ID: {"value": {typ: "string"}}},
		}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps": []any{map[string]any{
				"id": "run", "kind": "query", "summary": "x", "goto": "$end",
				"output": output,
				"query":  q.ID,
			}},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	if got := run([]any{map[string]any{"id": "nope", "type": "string", "description": "x"}}); !strings.Contains(got, "has no return nope") || !strings.Contains(got, "[service-output]") {
		t.Fatalf("unknown query return not reported: %s", got)
	}
	if got := run([]any{map[string]any{"id": "value", "type": "integer", "description": "x"}}); !strings.Contains(got, "does not match") {
		t.Fatalf("query output type mismatch not reported: %s", got)
	}
	if got := run([]any{map[string]any{"id": "value", "type": "string", "description": "x"}}); !strings.Contains(got, "not consumed") {
		t.Fatalf("unconsumed query output not reported: %s", got)
	}
}

func TestServiceReadOnlyRejectsWriteQuery(t *testing.T) {
	q := &queryInfo{
		ID:      "data.queries.x.queries.write",
		Targets: []string{"data.tables.x"},
		Writes:  []string{"data.tables.x"},
	}
	base := func(transaction string) map[string]any {
		return map[string]any{
			"summary": "x", "tx_mode": transaction,
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps": []any{map[string]any{
				"id": "run", "kind": "query", "summary": "x", "goto": "$end",
				"query": q.ID,
			}},
		}
	}
	run := func(transaction string) string {
		c := &Checker{
			queries:          map[string]*queryInfo{q.ID: q},
			queryReturnTypes: map[string]map[string]returnType{q.ID: {}},
		}
		c.checkServiceItem(base(transaction), "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}

	if got := run("read_only"); !strings.Contains(got, "calls write query") || !strings.Contains(got, "[service-transaction]") {
		t.Fatalf("read_only write query not reported: %s", got)
	}
	if got := run("required_lock_r"); !strings.Contains(got, "calls write query") || !strings.Contains(got, "[service-transaction]") {
		t.Fatalf("required_lock_r write query not reported: %s", got)
	}
	if got := run("required"); strings.Contains(got, "calls write query") {
		t.Fatalf("required write query reported: %s", got)
	}
	if got := run("required_lock_w"); strings.Contains(got, "calls write query") {
		t.Fatalf("required_lock_w write query reported: %s", got)
	}
}

func TestServiceReturnTypeMismatch(t *testing.T) {
	base := func(retType, outType string) map[string]any {
		return map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{map[string]any{"id": "account", "type": retType, "value": "step.run.account"}},
			"steps": []any{map[string]any{
				"id": "run", "kind": "logic", "summary": "x", "goto": "$end",
				"errors": []any{},
				"output": []any{map[string]any{"id": "account", "type": outType}},
			}},
		}
	}
	run := func(retType, outType string) string {
		return runServiceItem(t, base(retType, outType), &Checker{})
	}

	if got := run("data.entities.account", "string"); !strings.Contains(got, "does not match source") {
		t.Fatalf("type mismatch not reported: %s", got)
	}
	if got := run("List<data.entities.account>", "List<data.entities.account>"); strings.Contains(got, "does not match") {
		t.Fatalf("same list type reported: %s", got)
	}
	if got := run("*TokenPair", "TokenPair"); strings.Contains(got, "does not match") {
		t.Fatalf("pointer-equivalent type reported: %s", got)
	}
}

func TestServiceReturnNullability(t *testing.T) {
	base := func(retNullable, outNullable bool) map[string]any {
		ret := map[string]any{"id": "account", "type": "string", "value": "step.run.account"}
		if retNullable {
			ret["nullable"] = true
		}
		out := map[string]any{"id": "account", "type": "string"}
		if outNullable {
			out["nullable"] = true
		}
		return map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{ret},
			"steps": []any{map[string]any{
				"id": "run", "kind": "logic", "summary": "x", "goto": "$end",
				"errors": []any{}, "rules": []any{}, "output": []any{out},
			}},
		}
	}
	run := func(retNullable, outNullable bool) string {
		return runServiceItem(t, base(retNullable, outNullable), &Checker{})
	}

	if got := run(false, false); strings.Contains(got, "nullability") {
		t.Fatalf("matching non-nullable reported: %s", got)
	}
	if got := run(true, true); strings.Contains(got, "nullability") {
		t.Fatalf("matching nullable reported: %s", got)
	}
	if got := run(true, false); !strings.Contains(got, "nullability") {
		t.Fatalf("nullable return from non-nullable output not reported: %s", got)
	}
	if got := run(false, true); !strings.Contains(got, "nullability") {
		t.Fatalf("non-nullable return from nullable output not reported: %s", got)
	}
}

func TestServiceQueueStep(t *testing.T) {
	run := func(step map[string]any, queueIDs map[string]bool, payloads map[string]map[string]payloadField) string {
		c := &Checker{queuePayloads: payloads}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params": []any{
				map[string]any{"id": "ctx", "type": "context.Context"},
				map[string]any{"id": "id", "type": "integer"},
			},
			"returns": []any{},
			"steps":   []any{step},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, queueIDs, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	queues := map[string]bool{"cap.queues.queues.created": true}
	payloads := map[string]map[string]payloadField{
		"cap.queues.queues.created": {"id": {typ: "integer", required: true}},
	}

	if got := run(map[string]any{
		"id": "emit", "kind": "queue", "summary": "x", "goto": "$end",
		"input":  []any{map[string]any{"id": "id", "value": "params.id", "description": "x"}},
		"queue":  "cap.queues.queues.created",
		"output": []any{},
		"errors": []any{},
		"rules":  []any{},
	}, queues, payloads); got != "" {
		t.Fatalf("valid queue step reported: %s", got)
	}
	if got := run(map[string]any{"id": "emit", "kind": "queue", "summary": "x", "goto": "$end", "output": []any{}, "errors": []any{}, "rules": []any{}}, queues, payloads); !strings.Contains(got, "kind=queue requires queue") {
		t.Fatalf("missing queue not reported: %s", got)
	}
	if got := run(map[string]any{
		"id": "emit", "kind": "queue", "summary": "x", "goto": "$end",
		"queue":  "cap.queues.queues.created",
		"output": []any{map[string]any{"id": "x", "type": "string", "description": "x"}},
		"errors": []any{}, "rules": []any{},
	}, queues, payloads); !strings.Contains(got, "output must be empty") {
		t.Fatalf("queue step output not reported: %s", got)
	}
	if got := run(map[string]any{
		"id": "emit", "kind": "queue", "summary": "x", "goto": "$end",
		"queue": "cap.queues.queues.missing", "output": []any{}, "errors": []any{}, "rules": []any{},
	}, queues, payloads); !strings.Contains(got, "unknown queue") {
		t.Fatalf("unknown queue not reported: %s", got)
	}
	if got := run(map[string]any{
		"id": "emit", "kind": "queue", "summary": "x", "goto": "$end",
		"input": []any{map[string]any{"id": "nope", "value": "params.ctx", "description": "x"}},
		"queue": "cap.queues.queues.created", "output": []any{}, "errors": []any{}, "rules": []any{},
	}, queues, payloads); !strings.Contains(got, "is not a payload field of cap.queues.queues.created") {
		t.Fatalf("unknown payload field not reported: %s", got)
	}
}

func TestServiceWhenBranches(t *testing.T) {
	run := func(steps []any) string {
		c := &Checker{enumValues: map[string]map[string]bool{
			"data.enums.account.enums.auth_type": {"phone": true, "email": true},
		}}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params": []any{
				map[string]any{"id": "ctx", "type": "context.Context"},
				map[string]any{"id": "auth_type", "type": "data.enums.account.enums.auth_type"},
			},
			"returns": []any{},
			"steps":   steps,
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	doc := func(when []any, gotoStep string) []any {
		branch := map[string]any{
			"id": "branch", "kind": "when", "summary": "x",
			"input": []any{
				map[string]any{"id": "auth_type", "value": "params.auth_type", "description": "x"},
				map[string]any{"id": "verified", "value": "step.check.verified", "description": "x"},
			},
			"when": when,
		}
		branch["goto"] = gotoStep
		return []any{
			map[string]any{
				"id": "check", "kind": "logic", "summary": "x", "goto": "branch",
				"rules":  []any{},
				"output": []any{map[string]any{"id": "verified", "type": "boolean", "description": "x"}},
				"errors": []any{},
			},
			branch,
			func() map[string]any { s := logicStep("a"); s["goto"] = "b"; return s }(),
			func() map[string]any { s := logicStep("b"); s["goto"] = "done"; return s }(),
			func() map[string]any { s := logicStep("done"); s["goto"] = "$end"; return s }(),
		}
	}
	valid := []any{
		map[string]any{"input": "verified", "expr": "input.verified == false", "goto": "done"},
		map[string]any{"input": "auth_type", "expr": "input.auth_type == 'phone'", "goto": "a"},
		map[string]any{"input": "auth_type", "expr": "input.auth_type == 'email'", "goto": "b"},
	}

	if got := run(doc(valid, "done")); strings.Contains(got, "service-when") || strings.Contains(got, "service-goto") {
		t.Fatalf("valid when reported: %s", got)
	}
	allEnd := doc([]any{
		map[string]any{"input": "verified", "expr": "input.verified == false", "goto": "$end"},
		map[string]any{"input": "verified", "expr": "input.verified == true", "goto": "$end"},
	}, "$end")
	if b, ok := allEnd[1].(map[string]any); ok {
		b["input"] = []any{map[string]any{"id": "verified", "value": "step.check.verified", "description": "x"}}
	}
	if got := run(allEnd); strings.Contains(got, "service-when") {
		t.Fatalf("valid all-$end when reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "auth_type", "expr": "input.auth_type == 'phone'"}}, "done")); !strings.Contains(got, "requires goto") || !strings.Contains(got, "[service-when-shape]") {
		t.Fatalf("missing branch goto not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "auth_type", "expr": "input.auth_type == 'phone'", "goto": "missing"}}, "done")); !strings.Contains(got, "goto unknown step") {
		t.Fatalf("unknown goto not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "auth_type", "expr": "input.auth_type == 'phone'", "goto": "check"}}, "done")); !strings.Contains(got, "must target a later step") {
		t.Fatalf("backward goto not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "auth_type", "expr": "output.auth_type == 'phone'", "goto": "a"}}, "done")); (!strings.Contains(got, "must be input.<path>") && !strings.Contains(got, "may only reference input")) || !strings.Contains(got, "[service-when-shape]") {
		t.Fatalf("non-input reference not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "auth_type", "expr": "input.missing == 'phone'", "goto": "a"}}, "done")); !strings.Contains(got, "is not declared by step input") || !strings.Contains(got, "[service-when-refs]") {
		t.Fatalf("unknown condition not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "verified", "expr": "input.verified == 'yes'", "goto": "a"}}, "done")); !strings.Contains(got, "expects boolean") || !strings.Contains(got, "[service-when-types]") {
		t.Fatalf("type mismatch not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "auth_type", "expr": "input.auth_type == 'nope'", "goto": "a"}}, "done")); !strings.Contains(got, "unknown enum value") {
		t.Fatalf("unknown enum value not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"expr": "input.auth_type == 'phone'", "goto": "a"}}, "done")); !strings.Contains(got, "requires input") || !strings.Contains(got, "[service-when-shape]") {
		t.Fatalf("missing when input not reported: %s", got)
	}
	if got := run(doc([]any{map[string]any{"input": "auth_type", "expr": "input.missing == 'phone'", "goto": "a"}}, "done")); !strings.Contains(got, "is not declared by step input") || !strings.Contains(got, "[service-when-refs]") {
		t.Fatalf("undeclared when input not reported: %s", got)
	}
	if got := run(doc([]any{
		map[string]any{"input": "verified", "expr": "input.auth_type == 'phone'", "goto": "a"},
	}, "done")); !strings.Contains(got, "must be referenced by expr") || !strings.Contains(got, "[service-when-refs]") {
		t.Fatalf("unreferenced when input not reported: %s", got)
	}
}

func TestServiceQueryOutputRejected(t *testing.T) {
	q := &queryInfo{ID: "data.queries.x.queries.q"}
	run := func(output any, extra []any) string {
		c := &Checker{
			queries:          map[string]*queryInfo{q.ID: q},
			queryReturnTypes: map[string]map[string]returnType{q.ID: {"value": {typ: "string"}}},
		}
		step := map[string]any{"id": "q", "kind": "query", "summary": "x", "goto": "$end", "query": q.ID}
		if output != nil {
			step["output"] = output
		}
		if len(extra) > 0 {
			step["goto"] = "use"
		}
		steps := append([]any{step}, extra...)
		doc := map[string]any{
			"summary": "x", "tx_mode": "read_only",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   steps,
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	use := func(value string) map[string]any {
		return map[string]any{
			"id": "use", "kind": "logic", "summary": "x", "goto": "$end",
			"input":  []any{map[string]any{"id": "v", "value": value, "description": "x"}},
			"output": []any{}, "errors": []any{}, "rules": []any{},
		}
	}
	if got := run([]any{map[string]any{"id": "value", "type": "string", "description": "x"}}, []any{use("step.q.value")}); got != "" {
		t.Fatalf("declared query return reported: %s", got)
	}
	if got := run(nil, []any{use("step.q.value")}); !strings.Contains(got, "unknown step output value") {
		t.Fatalf("undeclared query return not reported: %s", got)
	}
	if got := run(nil, []any{use("step.q.missing")}); !strings.Contains(got, "unknown step output missing") {
		t.Fatalf("unknown query return not reported: %s", got)
	}
}

func TestServiceServiceReturnReference(t *testing.T) {
	target := serviceMeta{module: "platform.registry.modules.x", visibility: "public", txMode: "none", returns: map[string]returnType{"value": {typ: "string"}}}
	run := func(steps []any) string {
		if len(steps) > 1 {
			if first, ok := steps[0].(map[string]any); ok {
				first["goto"] = "use"
			}
		}
		c := &Checker{methodReturns: map[string]map[string]returnType{
			"cap.services.x.services.target": {"value": {typ: "string"}},
		}}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   steps,
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{"cap.services.x.services.target": target}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	call := map[string]any{"id": "call", "kind": "service", "summary": "x", "goto": "$end",
		"output":  []any{map[string]any{"id": "value", "type": "string", "description": "x"}},
		"service": "cap.services.x.services.target"}
	use := func(value string) map[string]any {
		return map[string]any{
			"id": "use", "kind": "logic", "summary": "x", "goto": "$end",
			"input":  []any{map[string]any{"id": "v", "value": value, "description": "x"}},
			"output": []any{}, "errors": []any{}, "rules": []any{},
		}
	}
	if got := run([]any{call}); !strings.Contains(got, "not consumed") {
		t.Fatalf("unconsumed service return not reported: %s", got)
	}
	if got := run([]any{call, use("step.call.value")}); got != "" {
		t.Fatalf("known service return reported: %s", got)
	}
	if got := run([]any{call, use("step.call.missing")}); !strings.Contains(got, "unknown step output missing") {
		t.Fatalf("unknown service return not reported: %s", got)
	}
}

func TestServiceStepReachability(t *testing.T) {
	run := func(steps []any) string {
		c := &Checker{}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   steps,
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	a := logicStep("a")
	a["output"] = []any{map[string]any{"id": "x", "type": "string", "description": "x"}}
	a["goto"] = "d"
	b := logicStep("b")
	b["goto"] = "d"
	c := logicStep("c")
	c["input"] = []any{map[string]any{"id": "v", "value": "step.a.x", "description": "x"}}
	c["goto"] = "$end"
	d := logicStep("d")
	d["goto"] = "$end"

	if got := run([]any{a, b, c, d}); !strings.Contains(got, "not reachable") {
		t.Fatalf("unreachable branch reference not reported: %s", got)
	}
	if got := run([]any{a, b, d}); strings.Contains(got, "not reachable") {
		t.Fatalf("reachable steps reported: %s", got)
	}
}

func TestServiceLogicRequiresRules(t *testing.T) {
	run := func(rules any) string {
		c := &Checker{}
		step := map[string]any{"id": "run", "kind": "logic", "summary": "x", "goto": "$end", "output": []any{}, "errors": []any{}}
		if rules != nil {
			step["rules"] = rules
		}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   []any{step},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	if got := run(nil); !strings.Contains(got, "kind=logic requires rules") {
		t.Fatalf("missing rules not reported: %s", got)
	}
	if got := run([]any{}); strings.Contains(got, "kind=logic requires rules") {
		t.Fatalf("empty rules reported: %s", got)
	}
}

func TestServiceWhenConditionsOnlyUseInput(t *testing.T) {
	run := func(output []any) string {
		c := &Checker{}
		branch := map[string]any{
			"id": "branch", "kind": "when", "summary": "x", "goto": "$end",
			"rules": []any{},
			"input": []any{map[string]any{"id": "status", "value": "params.ctx", "description": "x"}},
			"when":  []any{map[string]any{"input": "status", "expr": "output.status == 'active'", "goto": "$end"}},
		}
		if output != nil {
			branch["output"] = output
		}
		done := logicStep("done")
		done["goto"] = "$end"
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   []any{branch, done},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	statusOut := []any{map[string]any{"id": "status", "type": "string", "description": "x"}}

	if got := run(statusOut); !strings.Contains(got, "must be input.<path>") && !strings.Contains(got, "may only reference input") {
		t.Fatalf("output condition not rejected: %s", got)
	}
	if got := run(nil); !strings.Contains(got, "must be input.<path>") && !strings.Contains(got, "may only reference input") {
		t.Fatalf("output condition not reported without output: %s", got)
	}
}

func TestServiceGoto(t *testing.T) {
	run := func(steps []any) string {
		c := &Checker{}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   steps,
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	logicStep := func(id string, gotoStep string) map[string]any {
		step := map[string]any{"id": id, "kind": "logic", "summary": "x", "rules": []any{}, "output": []any{}, "errors": []any{}}
		if gotoStep != "" {
			step["goto"] = gotoStep
		}
		return step
	}

	if got := run([]any{logicStep("a", "b"), logicStep("b", "$end")}); strings.Contains(got, "service-goto") {
		t.Fatalf("valid forward goto reported: %s", got)
	}
	if got := run([]any{logicStep("a", "$end")}); strings.Contains(got, "service-goto") {
		t.Fatalf("valid $end goto reported: %s", got)
	}
	if got := run([]any{logicStep("a", "missing")}); !strings.Contains(got, "goto unknown step") {
		t.Fatalf("unknown goto not reported: %s", got)
	}
	if got := run([]any{logicStep("a", "a")}); !strings.Contains(got, "must target a later step") {
		t.Fatalf("self goto not reported: %s", got)
	}
	if got := run([]any{logicStep("a", "b"), logicStep("b", "a")}); !strings.Contains(got, "must target a later step") {
		t.Fatalf("backward goto not reported: %s", got)
	}
	if got := run([]any{logicStep("a", "$end"), logicStep("b", "$end")}); !strings.Contains(got, "is unreachable from the first step") {
		t.Fatalf("unreachable step not reported: %s", got)
	}
}

func TestServiceAtomicKinds(t *testing.T) {
	q := &queryInfo{ID: "data.queries.x.queries.q"}
	target := serviceMeta{module: "platform.registry.modules.x", visibility: "public", txMode: "none"}
	run := func(step map[string]any) string {
		c := &Checker{queries: map[string]*queryInfo{q.ID: q}}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
			"returns": []any{},
			"steps":   []any{step},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{"cap.services.x.services.target": target}, map[string]bool{},
			map[string]bool{"cap.queues.queues.created": true}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}

	if got := run(map[string]any{
		"id": "run", "kind": "query", "summary": "x", "goto": "$end",
	}); !strings.Contains(got, "kind=query requires query") {
		t.Fatalf("missing query not reported: %s", got)
	}
	if got := run(map[string]any{
		"id": "run", "kind": "service", "summary": "x", "goto": "$end",
	}); !strings.Contains(got, "kind=service requires service") {
		t.Fatalf("missing service not reported: %s", got)
	}
	if got := run(map[string]any{
		"id": "emit", "kind": "queue", "summary": "x", "goto": "$end",
	}); !strings.Contains(got, "kind=queue requires queue") {
		t.Fatalf("missing queue not reported: %s", got)
	}
}

func TestServiceMergeCut(t *testing.T) {
	params := []any{
		map[string]any{"id": "ctx", "type": "context.Context"},
		map[string]any{"id": "flag", "type": "boolean"},
	}
	run := func(steps []any) string {
		c := &Checker{}
		doc := map[string]any{
			"summary": "x", "tx_mode": "none",
			"params": params, "returns": []any{}, "steps": steps,
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	branch := func(defaultGoto string) map[string]any {
		return map[string]any{
			"id": "branch", "kind": "when", "summary": "x", "goto": defaultGoto,
			"input": []any{map[string]any{"id": "flag", "value": "params.flag", "description": "x"}},
			"when":  []any{map[string]any{"input": "flag", "expr": "input.flag == true", "goto": "pa"}},
		}
	}
	producer := func(id, out, next string) map[string]any {
		s := logicStep(id)
		s["output"] = []any{map[string]any{"id": out, "type": "string", "description": "x"}}
		s["goto"] = next
		return s
	}
	merge := func(inputs ...map[string]any) map[string]any {
		s := logicStep("merge")
		list := make([]any, 0, len(inputs))
		for _, in := range inputs {
			list = append(list, in)
		}
		s["input"] = list
		s["goto"] = "$end"
		return s
	}

	bad := run([]any{
		branch("merge"),
		producer("pa", "x", "merge"),
		merge(map[string]any{"id": "a", "value": "step.pa.x", "description": "x"}),
	})
	if !strings.Contains(bad, "[service-merge]") || !strings.Contains(bad, "without executing any of them") {
		t.Fatalf("missing cut not reported: %s", bad)
	}

	good := run([]any{
		branch("pb"),
		producer("pa", "x", "merge"),
		producer("pb", "y", "merge"),
		merge(
			map[string]any{"id": "a", "value": "step.pa.x", "description": "x"},
			map[string]any{"id": "b", "value": "step.pb.y", "description": "x"},
		),
	})
	if strings.Contains(good, "[service-merge]") {
		t.Fatalf("valid mutually exclusive merge reported: %s", good)
	}
}

func TestServiceNullableInput(t *testing.T) {
	q := &queryInfo{
		ID:     "data.queries.x.queries.q",
		Params: []queryParam{{Name: "id"}, {Name: "note", Nullable: true}},
	}
	doc := map[string]any{"params": []any{
		map[string]any{"id": "ctx", "type": "context.Context"},
		map[string]any{"id": "opt", "type": "string", "nullable": true},
		map[string]any{"id": "num", "type": "integer", "nullable": true},
		map[string]any{"id": "n", "type": "integer"},
	}}
	tc := stepTypeContext{doc: doc, stepIndex: map[string]int{}, steps: []any{}, stepOutputs: []map[string]returnType{}}
	c := &Checker{}
	c.checkQueryInput(map[string]any{"id": "params.opt"}, q, q.ID, "f", "s", tc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "source is nullable but target param is not") {
		t.Fatalf("nullable query input not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkQueryInput(map[string]any{"id": "params.n", "note": "params.opt"}, q, q.ID, "f", "s", tc)
	if len(c.errs) != 0 {
		t.Fatalf("nullable target reported: %v", c.errs)
	}

	target := serviceMeta{
		params:        map[string]bool{"ctx": true, "id": true, "note": true},
		paramDecls:    map[string]string{"id": "string", "note": "string"},
		paramNullable: map[string]bool{"id": false, "note": true},
	}
	c.errs = nil
	c.checkServiceInput(map[string]any{"id": "params.opt"}, target, "cap.services.x.services.y", "f", "s", tc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "source is nullable but target param is not") {
		t.Fatalf("nullable service input not reported: %v", c.errs)
	}
	c.errs = nil
	c.checkServiceInput(map[string]any{"note": "params.opt"}, target, "cap.services.x.services.y", "f", "s", tc)
	if len(c.errs) != 0 {
		t.Fatalf("nullable service target reported: %v", c.errs)
	}

	c.errs = nil
	c.queuePayloads = map[string]map[string]payloadField{
		"cap.queues.queues.created": {"id": {typ: "integer"}},
	}
	c.checkMessageInput(map[string]any{"id": "params.num"}, "cap.queues.queues.created", "f", "s", tc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "target payload field is not") {
		t.Fatalf("nullable message input not reported: %v", c.errs)
	}
}

func TestServiceErrorSubset(t *testing.T) {
	doc := map[string]any{
		"summary": "x", "tx_mode": "read_only",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "run", "kind": "service", "summary": "x", "goto": "$end",
			"service": "cap.services.x.services.child",
			"input":   []any{}, "output": []any{},
			"errors": []any{"platform.errors.x.errors.OTHER"},
		}},
	}
	meta := map[string]serviceMeta{
		"cap.services.x.services.run":   {module: "platform.registry.modules.x", visibility: "public", errors: map[string]bool{}},
		"cap.services.x.services.child": {module: "platform.registry.modules.x", visibility: "public", errors: map[string]bool{"platform.errors.x.errors.CHILD": true}},
	}
	c := &Checker{errCodeSet: map[string]bool{"CHILD": true, "OTHER": true}}
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
		meta, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	mustContainRule(t, c.errs, "service-errors")
}

func TestBatchParamFieldsCrossCheck(t *testing.T) {
	schemaPrefix := "cap.services.dictionary.schemas."
	c := &Checker{
		methodTypeDefs: map[string]map[string]any{
			schemaPrefix + "DictionaryScalarInput": {
				"kind": "_types.schemas.object",
				"properties": []any{map[string]any{
					"id":     "items",
					"schema": map[string]any{"kind": "_types.schemas.array", "items": map[string]any{"type": "_types.basics.string"}},
				}},
			},
			schemaPrefix + "DictionaryImportInput": {
				"kind": "_types.schemas.object",
				"properties": []any{
					map[string]any{
						"id": "items",
						"schema": map[string]any{
							"kind":  "array",
							"items": map[string]any{"type": schemaPrefix + "DictionaryImportItem"},
						},
					},
				},
			},
			schemaPrefix + "DictionaryRefInput": {
				"kind": "_types.schemas.object",
				"properties": []any{map[string]any{
					"id":     "items",
					"schema": map[string]any{"type": schemaPrefix + "DictionaryImportItems"},
				}},
			},
			schemaPrefix + "DictionaryImportItems": {
				"kind":  "array",
				"items": map[string]any{"type": schemaPrefix + "DictionaryImportItem"},
			},
			schemaPrefix + "DictionaryImportItem": {
				"kind": "_types.schemas.object",
				"properties": []any{
					map[string]any{"id": "parent_id", "schema": map[string]any{"type": "_types.customs.id"}, "nullable": true},
					map[string]any{"id": "code", "schema": map[string]any{"type": "_types.basics.string"}, "required": true},
				},
			},
		},
		valueTypes: contractspec.ValueTypes{TypeFamilies: map[string]contractspec.ValueTypeFamily{
			"string": {}, "integer": {},
		}},
	}
	q := &queryInfo{
		ID: "data.queries.dictionary.queries.bulk_create_dictionaries",
		Params: []queryParam{
			{Name: "ctx", Type: "context.Context"},
			{
				Name: "items", Type: "_types.structures.list<_types.structures.object>", HasFields: true,
				Fields: []queryParamField{
					{Name: "parent_id", Type: "_types.customs.id"},
					{Name: "code", Type: "_types.basics.string", Required: true},
				},
			},
		},
	}
	tc := stepTypeContext{doc: map[string]any{"params": []any{
		map[string]any{"id": "input", "type": schemaPrefix + "DictionaryImportInput"},
	}}}
	c.checkQueryInput(map[string]any{"items": "params.input.items"}, q, q.ID, "f", "s", tc)
	if len(c.errs) != 0 {
		t.Fatalf("matching fields reported: %v", c.errs)
	}

	c.errs = nil
	q.Params[1].Fields = []queryParamField{
		{Name: "parent_id", Type: "_types.basics.integer"},
		{Name: "code", Type: "_types.basics.string", Required: true},
	}
	c.checkQueryInput(map[string]any{"items": "params.input.items"}, q, q.ID, "f", "s", tc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "does not match source") {
		t.Fatalf("field type mismatch not reported: %v", c.errs)
	}

	c.errs = nil
	q.Params[1].Fields = []queryParamField{{Name: "code", Type: "_types.basics.string", Required: true}}
	c.checkQueryInput(map[string]any{"items": "params.input.items"}, q, q.ID, "f", "s", tc)
	if !strings.Contains(strings.Join(c.errs, "\n"), "from source schema is missing") {
		t.Fatalf("missing source field not reported: %v", c.errs)
	}

	c.errs = nil
	scalarTC := stepTypeContext{doc: map[string]any{"params": []any{
		map[string]any{"id": "input", "type": schemaPrefix + "DictionaryScalarInput"},
	}}}
	q.Params[1].Fields = nil
	q.Params[1].HasFields = false
	c.checkQueryInput(map[string]any{"items": "params.input.items"}, q, q.ID, "f", "s", scalarTC)
	if !strings.Contains(strings.Join(c.errs, "\n"), "not an object schema") {
		t.Fatalf("scalar array source not reported: %v", c.errs)
	}

	c.errs = nil
	rawTC := stepTypeContext{doc: map[string]any{"params": []any{
		map[string]any{"id": "raw", "type": "_types.structures.list<_types.structures.object>"},
	}}}
	c.checkQueryInput(map[string]any{"items": "params.raw"}, q, q.ID, "f", "s", rawTC)
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires a typed source service schema") {
		t.Fatalf("untyped batch source not reported: %v", c.errs)
	}

	c.errs = nil
	stepTC := stepTypeContext{
		doc:       map[string]any{"params": []any{}},
		stepIndex: map[string]int{"emit": 0},
		steps:     []any{map[string]any{"id": "emit"}},
		stepOutputs: []map[string]returnType{{
			"items": {typ: "_types.structures.list<_types.structures.object>"},
		}},
	}
	c.checkQueryInput(map[string]any{"items": "step.emit.items"}, q, q.ID, "f", "s", stepTC)
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires a typed source service schema") {
		t.Fatalf("untyped step output not reported: %v", c.errs)
	}

	c.errs = nil
	refTC := stepTypeContext{doc: map[string]any{"params": []any{
		map[string]any{"id": "input", "ref": schemaPrefix + "DictionaryRefInput"},
	}}}
	q.Params[1].Fields = []queryParamField{
		{Name: "parent_id", Type: "_types.customs.id"},
		{Name: "code", Type: "_types.basics.string", Required: true},
	}
	c.checkQueryInput(map[string]any{"items": "params.input.items"}, q, q.ID, "f", "s", refTC)
	if len(c.errs) != 0 {
		t.Fatalf("ref array source reported: %v", c.errs)
	}
}

func TestServiceQueryModule(t *testing.T) {
	q := &queryInfo{ID: "data.queries.x.queries.q", OwnerModule: "platform.registry.modules.y"}
	c := &Checker{queries: map[string]*queryInfo{q.ID: q}}
	doc := map[string]any{
		"summary": "x", "tx_mode": "none",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "run", "kind": "query", "summary": "x", "goto": "$end",
			"input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{},
			"query": q.ID,
		}},
	}
	c.checkServiceItem(doc, "f", "cap.services.x.services.run", "platform.registry.modules.x",
		map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	mustContainRule(t, c.errs, "service-query-module")
}
