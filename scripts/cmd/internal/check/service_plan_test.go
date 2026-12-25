package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/serviceplan"
	"go.yaml.in/yaml/v4"
)

func TestBizTemplateShape(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	serviceSchema, err := c.loadSchemaByType("biz.services")
	if err != nil {
		t.Fatal(err)
	}
	fieldIndex := func(fields []contractspec.Field, name string) int {
		for i, field := range fields {
			if field.Name == name {
				return i
			}
		}
		return -1
	}
	if doNot, mount, schemas := fieldIndex(serviceSchema.Fields, "do_not"), fieldIndex(serviceSchema.Fields, "mount"), fieldIndex(serviceSchema.Fields, "schemas"); doNot < 0 || mount <= doNot || schemas <= mount {
		t.Fatalf("biz.services mount must sit after do_not and before schemas: %d %d %d", doNot, mount, schemas)
	}
	services, _ := contractspec.FindField(serviceSchema.Fields, "services")
	if fieldIndex(services.ItemFields, "kind") < 0 || fieldIndex(services.ItemFields, "visibility") >= 0 || fieldIndex(services.ItemFields, "tx_mode") >= 0 {
		t.Fatalf("biz.services item scope fields are not migrated: %+v", services.ItemFields)
	}
	steps, _ := contractspec.FindField(services.ItemFields, "steps")
	async, gotoIndex := fieldIndex(steps.ItemFields, "async"), fieldIndex(steps.ItemFields, "goto")
	if async < 0 || gotoIndex != async+1 {
		t.Fatalf("async must immediately precede goto: async=%d goto=%d", async, gotoIndex)
	}
	query, _ := contractspec.FindField(steps.ItemFields, "query")
	if fieldIndex(query.Fields, "ref") != 0 || fieldIndex(query.Fields, "tx") != 1 {
		t.Fatalf("query must be {ref, tx}: %+v", query.Fields)
	}
	tx, _ := contractspec.FindField(query.Fields, "tx")
	if len(tx.Enum) != len(serviceplan.TxValues) {
		t.Fatalf("query.tx enum = %v", tx.Enum)
	}
	for i, raw := range tx.Enum {
		if raw != serviceplan.TxValues[i] {
			t.Fatalf("query.tx enum[%d] = %v, want %s", i, raw, serviceplan.TxValues[i])
		}
	}

	routeSchema, err := c.loadSchemaByType("biz.routes")
	if err != nil {
		t.Fatal(err)
	}
	if fieldIndex(routeSchema.Fields, "http") < 0 || fieldIndex(routeSchema.Fields, "paths") >= 0 {
		t.Fatalf("biz.routes must aggregate protocols under http")
	}
	httpField, _ := contractspec.FindField(routeSchema.Fields, "http")
	get, _ := contractspec.FindField(httpField.ItemFields, "get")
	if fieldIndex(get.Fields, "deprecated") != 0 || fieldIndex(get.Fields, "auth") != 1 {
		t.Fatalf("route deprecated must immediately precede auth: %+v", get.Fields)
	}

	versionsSchema, err := c.loadSchemaByType("plug.versions")
	if err != nil {
		t.Fatal(err)
	}
	libraries, _ := contractspec.FindField(versionsSchema.Fields, "libraries")
	if len(libraries.KeyPatterns) != 1 || libraries.KeyPatterns[0] != `^apps\.[a-z][a-z0-9_]*$` {
		t.Fatalf("plug.versions.libraries must be apps-only: %v", libraries.KeyPatterns)
	}
}

func servicePlanDoc(t *testing.T, body string) serviceplan.Document {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("plan fixture yaml: %v", err)
	}
	fileID, _ := doc["id"].(string)
	return serviceplan.Document{FileID: fileID, Rel: "contracts/biz/services/x.yaml", Doc: doc}
}

func planIssueText(result *serviceplan.Result) string {
	var lines []string
	for _, issue := range result.Issues {
		lines = append(lines, "["+issue.Rule+"] "+issue.Message)
	}
	return strings.Join(lines, "\n")
}

func TestServiceTransactionInheritanceAcrossCallChain(t *testing.T) {
	doc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: write }, goto: call }
      - { id: call, kind: service, service: biz.services.x.services.child, goto: q2 }
      - { id: q2, kind: query, query: { ref: data.queries.x.queries.Q2, tx: close }, goto: $end }
  - id: child
    kind: internal
    steps:
      - { id: q3, kind: query, query: { ref: data.queries.x.queries.Q3, tx: write }, goto: $end }
  - id: solo
    kind: internal
    steps:
      - { id: q4, kind: query, query: { ref: data.queries.x.queries.Q4, tx: none }, goto: $end }
`)
	result := serviceplan.Analyze([]serviceplan.Document{doc}, map[string]bool{
		"data.queries.x.queries.Q1": true,
		"data.queries.x.queries.Q3": true,
	})
	if len(result.Issues) != 0 {
		t.Fatalf("valid inherited transaction reported: %s", planIssueText(result))
	}
	mount := result.Mounts["biz.services.x"]
	if len(mount.Publics) != 1 || mount.Publics[0] != "biz.services.x.services.run" {
		t.Fatalf("publics = %v", mount.Publics)
	}
	if len(mount.Internals) != 2 || mount.Internals[0] != "biz.services.x.services.child" || mount.Internals[1] != "biz.services.x.services.solo" {
		t.Fatalf("internals = %v", mount.Internals)
	}
	want := []string{
		"biz.services.x.services.run.steps.q1",
		"biz.services.x.services.child.steps.q3",
		"biz.services.x.services.run.steps.q2",
	}
	if len(mount.Transactions) != 1 || strings.Join(mount.Transactions[0], "|") != strings.Join(want, "|") {
		t.Fatalf("transactions = %v, want %v", mount.Transactions, want)
	}
}

func TestServiceTransactionErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "mismatched type inside active transaction",
			body: `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: read }, goto: q2 }
      - { id: q2, kind: query, query: { ref: data.queries.x.queries.Q2, tx: write }, goto: q3 }
      - { id: q3, kind: query, query: { ref: data.queries.x.queries.Q3, tx: close }, goto: $end }
`,
			want: "declares tx=write inside active transaction read",
		},
		{
			name: "close without active transaction",
			body: `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: close }, goto: $end }
`,
			want: "closes a transaction when none is active",
		},
		{
			name: "opened transaction not closed",
			body: `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: write }, goto: $end }
`,
			want: "is not closed by a query with tx: close",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := serviceplan.Analyze([]serviceplan.Document{servicePlanDoc(t, tt.body)}, nil)
			got := planIssueText(result)
			if !strings.Contains(got, "[service-transaction]") || !strings.Contains(got, tt.want) {
				t.Fatalf("want %q with [service-transaction], got:\n%s", tt.want, got)
			}
		})
	}
}

func TestServiceTransactionReadOnlyRejectsWrites(t *testing.T) {
	for _, tx := range []string{"read", "read_shared"} {
		t.Run(tx, func(t *testing.T) {
			doc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: `+tx+` }, goto: q2 }
      - { id: q2, kind: query, query: { ref: data.queries.x.queries.Q2, tx: none }, goto: q3 }
      - { id: q3, kind: query, query: { ref: data.queries.x.queries.Q3, tx: close }, goto: $end }
`)
			result := serviceplan.Analyze([]serviceplan.Document{doc}, map[string]bool{"data.queries.x.queries.Q2": true})
			got := planIssueText(result)
			if !strings.Contains(got, "write query data.queries.x.queries.Q2") || !strings.Contains(got, "cannot run inside read-only transaction "+tx) {
				t.Fatalf("read-only write not reported: %s", got)
			}
		})
	}

	writeDoc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: write }, goto: q2 }
      - { id: q2, kind: query, query: { ref: data.queries.x.queries.Q2, tx: close }, goto: $end }
`)
	result := serviceplan.Analyze([]serviceplan.Document{writeDoc}, map[string]bool{
		"data.queries.x.queries.Q1": true,
		"data.queries.x.queries.Q2": true,
	})
	if len(result.Issues) != 0 {
		t.Fatalf("write transaction rejected writes: %s", planIssueText(result))
	}

	closeWriteDoc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: read }, goto: q2 }
      - { id: q2, kind: query, query: { ref: data.queries.x.queries.Q2, tx: close }, goto: $end }
`)
	result = serviceplan.Analyze([]serviceplan.Document{closeWriteDoc}, map[string]bool{"data.queries.x.queries.Q2": true})
	if got := planIssueText(result); !strings.Contains(got, "cannot run inside read-only transaction read") {
		t.Fatalf("write close query under read-only tx not reported: %s", got)
	}
}

func TestServiceTransactionSingleQueryNoneIsAtomic(t *testing.T) {
	doc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: none }, goto: $end }
`)
	result := serviceplan.Analyze([]serviceplan.Document{doc}, map[string]bool{"data.queries.x.queries.Q1": true})
	if len(result.Issues) != 0 || len(result.Mounts["biz.services.x"].Transactions) != 0 {
		t.Fatalf("single none query must be atomic without a close: issues=%s chains=%v", planIssueText(result), result.Mounts["biz.services.x"].Transactions)
	}
}

func TestServiceMountReconciliation(t *testing.T) {
	doc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: none }, goto: $end }
mount:
  handlers: [ ]
  publics: [ biz.services.x.services.missing ]
  internals: [ ]
  transactions: [ ]
  crons: [ ]
  queues: [ ]
`)
	if result := serviceplan.Analyze([]serviceplan.Document{doc}, nil); len(result.Mounts["biz.services.x"].Publics) != 1 {
		t.Fatalf("fixture analysis publics = %+v", result.Mounts["biz.services.x"])
	}
	if _, ok := asMap(doc.Doc["mount"]); !ok {
		t.Fatalf("fixture mount type = %T", doc.Doc["mount"])
	}
	c := &Checker{}
	c.checkServicePlan([]serviceplan.Document{doc})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[service-mount]") || !strings.Contains(got, "mount.publics") {
		t.Fatalf("mount drift not reported: %s", got)
	}

	c = &Checker{}
	doc.Doc["mount"] = map[string]any{
		"handlers": []any{}, "publics": []any{"biz.services.x.services.run"}, "internals": []any{},
		"transactions": []any{}, "crons": []any{}, "queues": []any{},
	}
	c.checkServicePlan([]serviceplan.Document{doc})
	if len(c.errs) != 0 {
		t.Fatalf("matching mount rejected: %v", c.errs)
	}
}

func TestServiceAsyncFieldValidation(t *testing.T) {
	c := &Checker{}
	allIndex := map[string]int{"run": 0, "after": 1}
	c.checkAsyncGoto("f", "run", "after", allIndex, 0)
	if len(c.errs) != 0 {
		t.Fatalf("forward async.goto rejected: %v", c.errs)
	}
	c = &Checker{}
	c.checkAsyncGoto("f", "after", "run", allIndex, 1)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[service-async]") || !strings.Contains(got, "must target a later step") {
		t.Fatalf("backward async.goto not reported: %s", got)
	}
	c = &Checker{}
	c.checkAsyncGoto("f", "run", "missing", allIndex, 0)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[service-async]") || !strings.Contains(got, "unknown step") {
		t.Fatalf("unknown async.goto not reported: %s", got)
	}

	stepOpen := map[string]any{"id": "run", "kind": "logic", "summary": "x", "input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{}, "async": map[string]any{"open": false, "wait": true, "goto": "after"}, "goto": "$end"}
	doc := map[string]any{"summary": "x", "params": []any{}, "returns": []any{}, "steps": []any{stepOpen}}
	c = &Checker{initsBackendIDs: map[string]bool{}}
	c.checkServiceItem(doc, "f", "biz.services.x.services.run", "x", map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[service-async]") || !strings.Contains(got, "async.goto requires async.open: true") {
		t.Fatalf("async.goto without open not reported: %s", got)
	}
}

func TestServiceAsyncWaitConditionalGoto(t *testing.T) {
	check := func(async map[string]any) string {
		step := map[string]any{
			"id": "run", "kind": "logic", "summary": "x",
			"input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{},
			"async": async, "goto": "$end",
		}
		doc := map[string]any{"summary": "x", "params": []any{}, "returns": []any{}, "steps": []any{step}}
		c := &Checker{initsBackendIDs: map[string]bool{}}
		c.checkServiceItem(doc, "f", "biz.services.x.services.run", "x", map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	if got := check(map[string]any{"open": true, "wait": false}); !strings.Contains(got, "[service-async]") || !strings.Contains(got, "async.goto is required when async.wait=false") {
		t.Fatalf("missing async.goto with wait=false not reported: %s", got)
	}
	if got := check(map[string]any{"open": true, "wait": true}); got != "" {
		t.Fatalf("wait=true without async.goto rejected: %s", got)
	}
	if got := check(map[string]any{"open": true, "wait": false, "goto": "$end"}); got != "" {
		t.Fatalf("wait=false with async.goto rejected: %s", got)
	}
}

func TestServiceAsyncWaitDataflow(t *testing.T) {
	makeSteps := func(wait bool) ([]any, map[string]int) {
		steps := []any{
			map[string]any{
				"id": "load", "kind": "logic", "summary": "x", "input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{},
				"async": map[string]any{"open": true, "wait": wait, "goto": "onLoaded"}, "goto": "sync",
			},
			map[string]any{
				"id": "sync", "kind": "logic", "summary": "x", "output": []any{}, "errors": []any{}, "rules": []any{}, "goto": "$end",
				"input": []any{map[string]any{"id": "value", "value": "step.load.output.value"}},
			},
			map[string]any{
				"id": "onLoaded", "kind": "logic", "summary": "x", "output": []any{}, "errors": []any{}, "rules": []any{}, "goto": "$end",
				"input": []any{map[string]any{"id": "value", "value": "step.load.output.value"}},
			},
		}
		return steps, map[string]int{"load": 0, "sync": 1, "onLoaded": 2}
	}
	steps, index := makeSteps(false)
	doc := map[string]any{"returns": []any{map[string]any{"id": "result", "value": "step.load.output.value"}}}
	c := &Checker{}
	c.checkServiceAsyncDataflow("f", "biz.services.x.services.run", doc, steps, index)
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "reads output of async step load while async.wait=false") != 2 {
		t.Fatalf("sync-path and return output use must be rejected exactly twice, got:\n%s", got)
	}
	steps, index = makeSteps(true)
	doc["returns"] = []any{}
	c = &Checker{}
	c.checkServiceAsyncDataflow("f", "biz.services.x.services.run", doc, steps, index)
	if len(c.errs) != 0 {
		t.Fatalf("wait=true output use rejected: %v", c.errs)
	}
}

func TestServiceKindCallerBoundaries(t *testing.T) {
	internal := serviceMeta{kind: "internal", fileID: "biz.services.x"}
	if !serviceCallableFromService(internal, "biz.services.x") {
		t.Fatal("internal service must be callable in the same biz.services package")
	}
	if serviceCallableFromService(internal, "biz.services.y") {
		t.Fatal("internal service must not be callable from another package")
	}
	if serviceCallableFromService(serviceMeta{kind: "protocol", fileID: "biz.services.x"}, "biz.services.x") {
		t.Fatal("protocol service must not be callable by kind=service")
	}
	if !serviceCallableFromService(serviceMeta{kind: "public", fileID: "biz.services.y"}, "biz.services.x") {
		t.Fatal("public service must be callable across packages")
	}

	c := &Checker{}
	c.bindAsyncService("queues.yaml", "queue q", "c", "biz.queues.queues.Q.consumers.c", "biz.services.x.services.worker", "queue-service", "queue-service",
		map[string]serviceMeta{"biz.services.x.services.worker": {kind: "internal", fileID: "biz.services.x"}}, map[string]bool{}, map[string]bool{})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[service-kind]") || !strings.Contains(got, "must be kind=public") {
		t.Fatalf("non-public async handler not reported: %s", got)
	}
	c = &Checker{}
	c.bindAsyncService("queues.yaml", "queue q", "c", "biz.queues.queues.Q.consumers.c", "biz.services.x.services.worker", "queue-service", "queue-service",
		map[string]serviceMeta{"biz.services.x.services.worker": {kind: "public", fileID: "biz.services.x"}}, map[string]bool{}, map[string]bool{})
	if len(c.errs) != 0 {
		t.Fatalf("public async handler rejected: %v", c.errs)
	}
}

func TestServiceTransactionCrossFileChain(t *testing.T) {
	parent := servicePlanDoc(t, `id: biz.services.a
services:
  - id: parent
    kind: public
    steps:
      - { id: q_open, kind: query, query: { ref: data.queries.a.queries.Open, tx: write }, goto: call }
      - { id: call, kind: service, service: biz.services.b.services.child, goto: q_close }
      - { id: q_close, kind: query, query: { ref: data.queries.a.queries.Close, tx: close }, goto: $end }
`)
	child := servicePlanDoc(t, `id: biz.services.b
services:
  - id: child
    kind: public
    steps:
      - { id: q_child, kind: query, query: { ref: data.queries.b.queries.Child, tx: none }, goto: $end }
`)
	result := serviceplan.Analyze([]serviceplan.Document{parent, child}, nil)
	if len(result.Issues) != 0 {
		t.Fatalf("valid cross-file transaction rejected: %s", planIssueText(result))
	}
	want := strings.Join([]string{
		"biz.services.a.services.parent.steps.q_open",
		"biz.services.b.services.child.steps.q_child",
		"biz.services.a.services.parent.steps.q_close",
	}, "|")
	chains := result.Mounts["biz.services.a"].Transactions
	if len(chains) != 1 || strings.Join(chains[0], "|") != want {
		t.Fatalf("cross-file transaction chain = %v, want [%s]", chains, want)
	}
	if len(result.Mounts["biz.services.b"].Transactions) != 0 {
		t.Fatalf("transaction chain must be mounted under its opener file, got %v", result.Mounts["biz.services.b"].Transactions)
	}
}

func TestServiceTransactionReadOnlyAcrossServiceCall(t *testing.T) {
	parent := servicePlanDoc(t, `id: biz.services.a
services:
  - id: parent
    kind: public
    steps:
      - { id: q_open, kind: query, query: { ref: data.queries.a.queries.Open, tx: read }, goto: call }
      - { id: call, kind: service, service: biz.services.b.services.child, goto: q_close }
      - { id: q_close, kind: query, query: { ref: data.queries.a.queries.Close, tx: close }, goto: $end }
`)
	child := servicePlanDoc(t, `id: biz.services.b
services:
  - id: child
    kind: public
    steps:
      - { id: q_write, kind: query, query: { ref: data.queries.b.queries.Write, tx: none }, goto: $end }
`)
	result := serviceplan.Analyze([]serviceplan.Document{parent, child}, map[string]bool{
		"data.queries.b.queries.Write": true,
	})
	got := planIssueText(result)
	if !strings.Contains(got, "write query data.queries.b.queries.Write") ||
		!strings.Contains(got, "cannot run inside read-only transaction read") {
		t.Fatalf("cross-service read-only write not reported: %s", got)
	}
}

func TestServiceTransactionBranchAndSequentialChains(t *testing.T) {
	doc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: write }, goto: branch }
      - id: branch
        kind: when
        when:
          - { inputs: [ flag ], description: "flag 为真时跳转", goto: c1 }
        goto: c2
      - { id: c1, kind: query, query: { ref: data.queries.x.queries.C1, tx: close }, goto: after }
      - { id: c2, kind: query, query: { ref: data.queries.x.queries.C2, tx: close }, goto: after }
      - { id: after, kind: query, query: { ref: data.queries.x.queries.Q3, tx: read }, goto: c3 }
      - { id: c3, kind: query, query: { ref: data.queries.x.queries.C3, tx: close }, goto: $end }
`)
	result := serviceplan.Analyze([]serviceplan.Document{doc}, nil)
	if len(result.Issues) != 0 {
		t.Fatalf("valid branching transactions rejected: %s", planIssueText(result))
	}
	prefix := "biz.services.x.services.run.steps."
	got := map[string]bool{}
	for _, chain := range result.Mounts["biz.services.x"].Transactions {
		got[strings.Join(chain, "|")] = true
	}
	for _, want := range [][]string{
		{prefix + "q1", prefix + "c1"},
		{prefix + "q1", prefix + "c2"},
		{prefix + "after", prefix + "c3"},
	} {
		if !got[strings.Join(want, "|")] {
			t.Fatalf("missing transaction chain %v in %v", want, got)
		}
	}
	if len(got) != 3 {
		t.Fatalf("transaction chains = %v, want 3", got)
	}

	unclosed := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - { id: q1, kind: query, query: { ref: data.queries.x.queries.Q1, tx: write }, goto: branch }
      - id: branch
        kind: when
        when:
          - { inputs: [ flag ], description: "flag 为真时跳转", goto: c1 }
        goto: $end
      - { id: c1, kind: query, query: { ref: data.queries.x.queries.C1, tx: close }, goto: $end }
`)
	result = serviceplan.Analyze([]serviceplan.Document{unclosed}, nil)
	if got := planIssueText(result); !strings.Contains(got, "opened at biz.services.x.services.run.steps.q1 is not closed") {
		t.Fatalf("unclosed default branch not reported: %s", got)
	}
}

func TestServiceTransactionAsyncBranches(t *testing.T) {
	doc := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - id: q_open
        kind: query
        query: { ref: data.queries.x.queries.Q1, tx: write }
        async: { open: true, wait: false, goto: c_async }
        goto: c_main
      - { id: c_main, kind: query, query: { ref: data.queries.x.queries.C1, tx: close }, goto: $end }
      - { id: c_async, kind: query, query: { ref: data.queries.x.queries.C2, tx: close }, goto: $end }
`)
	result := serviceplan.Analyze([]serviceplan.Document{doc}, nil)
	if len(result.Issues) != 0 {
		t.Fatalf("valid async transaction branches rejected: %s", planIssueText(result))
	}
	prefix := "biz.services.x.services.run.steps."
	got := map[string]bool{}
	for _, chain := range result.Mounts["biz.services.x"].Transactions {
		got[strings.Join(chain, "|")] = true
	}
	for _, want := range []string{prefix + "q_open|" + prefix + "c_main", prefix + "q_open|" + prefix + "c_async"} {
		if !got[want] {
			t.Fatalf("missing async transaction chain %s in %v", want, got)
		}
	}

	noAsyncGoto := servicePlanDoc(t, `id: biz.services.x
services:
  - id: run
    kind: public
    steps:
      - id: q_open
        kind: query
        query: { ref: data.queries.x.queries.Q1, tx: write }
        async: { open: true, wait: true }
        goto: c_main
      - { id: c_main, kind: query, query: { ref: data.queries.x.queries.C1, tx: close }, goto: $end }
`)
	result = serviceplan.Analyze([]serviceplan.Document{noAsyncGoto}, nil)
	if got := planIssueText(result); got != "" {
		t.Fatalf("waited async must not create a detached exit branch: %s", got)
	}
	got = map[string]bool{}
	for _, chain := range result.Mounts["biz.services.x"].Transactions {
		got[strings.Join(chain, "|")] = true
	}
	if !got[prefix+"q_open|"+prefix+"c_main"] || len(got) != 1 {
		t.Fatalf("waited async transaction chains = %v, want only q_open|c_main", got)
	}
}

func TestServicePlanHandlesConvergingBranches(t *testing.T) {
	const depth = 24
	var body strings.Builder
	body.WriteString("id: biz.services.x\nservices:\n  - id: run\n    kind: public\n    steps:\n")
	for i := 0; i < depth; i++ {
		next := fmt.Sprintf("b%d", i+1)
		if i == depth-1 {
			next = "$end"
		}
		fmt.Fprintf(&body, "      - id: b%d\n        kind: when\n        when:\n          - { inputs: [ flag ], description: \"flag 为真时跳转\", goto: l%da }\n        goto: l%db\n", i, i, i)
		fmt.Fprintf(&body, "      - { id: l%da, kind: logic, goto: %s }\n", i, next)
		fmt.Fprintf(&body, "      - { id: l%db, kind: logic, goto: %s }\n", i, next)
	}
	result := serviceplan.Analyze([]serviceplan.Document{servicePlanDoc(t, body.String())}, nil)
	if len(result.Issues) != 0 {
		t.Fatalf("converging branches reported issues: %s", planIssueText(result))
	}
}
