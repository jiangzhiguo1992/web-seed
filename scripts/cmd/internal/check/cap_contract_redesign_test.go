package check

import (
	"strings"
	"testing"
)

func TestQueueCapacityShape(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.queues")
	rel := "contracts/capabilities/queues.yaml"
	body := func(capacityLine string) string {
		return `id: cap.queues
summary: "x"
schema_version: 1
stability: draft
do_not: []
queues:
  - id: bounded
    summary: "x"
    kind: event
` + capacityLine + `    payload:
      - { id: id, type: _types.basics.string, required: true, description: "id" }
    emitted_by: [ cap.services.x.services.emit.steps.emit ]
    consumers:
      - id: c
        summary: "x"
        service: cap.services.x.services.consume
        max_concurrency: 1
        execution_timeout: 30s
`
	}
	services := map[string]serviceMeta{"cap.services.x.services.consume": {}}
	steps := map[string]bool{"cap.services.x.services.emit.steps.emit": true}
	capacity := `    capacity:
      max_messages: 10
      on_full: drop
`

	c := &Checker{root: root}
	writeCapFile(t, root, rel, body(capacity))
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("valid capacity/drop reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, body(""))
	c.checkQueuesDoc(schema, services, steps)
	if len(c.errs) != 0 {
		t.Fatalf("omitted capacity must mean unlimited: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, body(strings.Replace(capacity, "max_messages: 10", "max_messages: 0", 1)))
	c.checkQueuesDoc(schema, services, steps)
	mustContainRule(t, c.errs, "schema.range")
}

func TestQueueOrderingFieldMustBeRequired(t *testing.T) {
	c := &Checker{}
	c.checkQueueOrdering("f", "q", "seq", map[string]payloadField{"seq": {required: false}})
	mustContainRule(t, c.errs, "queue-ordering")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must be required") {
		t.Fatalf("optional ordering field not reported: %v", c.errs)
	}
}

func TestCronConcurrencyRules(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "cap.crons")
	rel := "contracts/capabilities/crons.yaml"
	body := func(overlap string, maxConcurrency string, leaseLine string) string {
		return `id: cap.crons
summary: "x"
schema_version: 1
stability: draft
do_not: []
crons:
  - id: cleanup
    summary: "x"
    service: cap.services.x.services.get
    start_by: [ cap.services.x.services.entry.steps.start ]
    stop_by: [ ]
    schedule: "*/15 * * * *"
    timezone: UTC
    misfire: skip
    overlap: ` + overlap + `
    max_concurrency: ` + maxConcurrency + `
    execution_timeout: 10m
` + leaseLine
	}
	services := map[string]serviceMeta{"cap.services.x.services.get": {}}
	c := &Checker{root: root, initsBackendIDs: map[string]bool{}}

	writeCapFile(t, root, rel, body("forbid", "1", "    lease_ttl: 20m\n"))
	c.checkCronsDoc(schema, services)
	if len(c.errs) != 0 {
		t.Fatalf("valid forbid cron reported: %v", c.errs)
	}

	c.errs = nil
	writeCapFile(t, root, rel, body("forbid", "2", "    lease_ttl: 20m\n"))
	c.checkCronsDoc(schema, services)
	mustContainRule(t, c.errs, "cron-concurrency")

	c.errs = nil
	writeCapFile(t, root, rel, body("forbid", "1", ""))
	c.checkCronsDoc(schema, services)
	mustContainRule(t, c.errs, "cron-concurrency")

	c.errs = nil
	writeCapFile(t, root, rel, body("allow", "1", "    lease_ttl: 20m\n"))
	c.checkCronsDoc(schema, services)
	mustContainRule(t, c.errs, "cron-concurrency")

	c.errs = nil
	writeCapFile(t, root, rel, body("allow", "2", "    lease_ttl: 5m\n"))
	c.checkCronsDoc(schema, services)
	mustContainRule(t, c.errs, "cron-concurrency")
}

func TestProtocolErrorsFlowIntoServiceSteps(t *testing.T) {
	queueID := "cap.queues.queues.q"
	cronID := "cap.crons.crons.c"
	protocolID := "cap.protocols.external.ext.operations.op"
	queueErr := "platform.errors.x.errors.QUEUE_SYNC"
	cronErr := "platform.errors.x.errors.CRON_SYNC"
	protocolErr := "platform.errors.x.errors.PROTOCOL_SYNC"

	step := func(id, kind, field, ref string) map[string]any {
		s := map[string]any{
			"id": id, "kind": kind, "summary": "x", "input": []any{}, "output": []any{},
			"errors": []any{}, "rules": []any{}, "goto": "$end",
		}
		if field != "" {
			s[field] = ref
		}
		return s
	}
	steps := []any{
		step("emit", "queue", "queue", queueID),
		step("start", "cron_start", "cron", cronID),
		step("call", "protocol", "protocol", protocolID),
	}
	doc := map[string]any{
		"summary": "x", "tx_mode": "read_only",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps":   steps,
	}
	c := &Checker{
		errCodeSet:    map[string]bool{"QUEUE_SYNC": true, "CRON_SYNC": true, "PROTOCOL_SYNC": true},
		queuePayloads: map[string]map[string]payloadField{queueID: {}},
		queueErrors:   map[string]map[string]bool{queueID: {queueErr: true}},
		cronIDs:       map[string]bool{cronID: true},
		cronServices:  map[string]string{cronID: "cap.services.x.services.other"},
		cronErrors:    map[string]map[string]bool{cronID: {cronErr: true}},
		externalProtocolOps: map[string]externalProtocolOperation{
			protocolID: {RequestFields: map[string]externalProtocolField{}, ResponseFields: map[string]externalProtocolField{}, PlatformErrors: map[string]bool{protocolErr: true}},
		},
	}
	check := func() string {
		c.errs = nil
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x", map[string]serviceMeta{},
			map[string]bool{}, map[string]bool{queueID: true, cronID: true}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}

	got := check()
	for _, tc := range []struct{ code, source string }{
		{queueErr, queueID}, {cronErr, cronID}, {protocolErr, protocolID},
	} {
		if !strings.Contains(got, tc.code) || !strings.Contains(got, tc.source) {
			t.Fatalf("missing protocol error closure for %s from %s: %s", tc.code, tc.source, got)
		}
	}
	for _, s := range steps {
		m := s.(map[string]any)
		source := map[string]string{"queue": queueID, "cron_start": cronID, "protocol": protocolID}[m["kind"].(string)]
		code := map[string]string{"queue": queueErr, "cron_start": cronErr, "protocol": protocolErr}[m["kind"].(string)]
		m["errors"] = []any{map[string]any{"error": code, "sources": []any{source}}}
	}
	if got := check(); strings.Contains(got, "[service-errors]") {
		t.Fatalf("declared protocol sync errors still reported: %s", got)
	}
}

func TestServiceQueryLifecycleBindings(t *testing.T) {
	c := &Checker{lifecycleColumns: map[string]map[string]bool{
		"data.tables.verification_body.columns.status": {"cap.lifecycles.verification": true},
	}}
	updateQuery := &queryInfo{
		ID: "data.queries.verification.queries.update_verification",
		TableRefs: []queryTableRef{{
			Table: "data.tables.verification_body", Kind: "update", Columns: []string{"status"},
		}},
	}
	refs := func(values ...string) []stepLifecycleRef {
		raw := make([]any, len(values))
		for i, v := range values {
			raw[i] = v
		}
		return stepLifecycleRefs(raw)
	}

	c.checkStepQueryLifecycleBindings("f", "increment", updateQuery, nil)
	mustContainRule(t, c.errs, "service-query-lifecycle")

	c.errs = nil
	c.checkStepQueryLifecycleBindings("f", "increment", updateQuery, refs("cap.lifecycles.other.transitions.activate"))
	mustContainRule(t, c.errs, "service-query-lifecycle")

	c.errs = nil
	c.checkStepQueryLifecycleBindings("f", "increment", updateQuery, refs("cap.lifecycles.verification.gates.from_sent"))
	if len(c.errs) != 0 {
		t.Fatalf("valid update lifecycle gate reported: %v", c.errs)
	}

	createQuery := &queryInfo{
		ID: "data.queries.x.queries.create",
		TableRefs: []queryTableRef{{
			Table: "data.tables.verification_body", Kind: "create", Columns: []string{"status"},
		}},
	}
	c.errs = nil
	c.checkStepQueryLifecycleBindings("f", "create", createQuery, refs("cap.lifecycles.verification.gates.from_sent"))
	mustContainRule(t, c.errs, "service-query-lifecycle")
	c.errs = nil
	c.checkStepQueryLifecycleBindings("f", "create", createQuery, refs("cap.lifecycles.verification.create"))
	if len(c.errs) != 0 {
		t.Fatalf("valid create lifecycle reported: %v", c.errs)
	}

	deleteQuery := &queryInfo{
		ID: "data.queries.x.queries.delete",
		TableRefs: []queryTableRef{{
			Table: "data.tables.verification_body", Kind: "delete", Columns: []string{"status"},
		}},
	}
	c.errs = nil
	c.checkStepQueryLifecycleBindings("f", "destroy", deleteQuery, refs("cap.lifecycles.verification.transitions.revoke"))
	mustContainRule(t, c.errs, "service-query-lifecycle")
	c.errs = nil
	c.checkStepQueryLifecycleBindings("f", "destroy", deleteQuery, refs("cap.lifecycles.verification.destroy"))
	if len(c.errs) != 0 {
		t.Fatalf("valid destroy lifecycle reported: %v", c.errs)
	}
}
