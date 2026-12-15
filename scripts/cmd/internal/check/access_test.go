package check

import (
	"strings"
	"testing"
)

const validAccessDoc = `id: platform.access
summary: "x"
schema_version: 1
stability: draft
do_not: []
audits:
  backend:
    - id: x_post
      event: cap.queues.audit_event
      service: cap.services.x.services.post
      table: audit_log
      fields:
        event_id: event.record.event_id
        actor_id: event.record.actor_id
        action: event.record.action
        target_type: event.record.target_type
        target_id: event.record.target_id
        result: event.record.result
        request_id: event.record.request_id
        occurred_at: event.record.occurred_at
        before: event.record.before
        after: event.record.after
        ip: event.record.ip
        device_id: event.record.device_id
        count: event.record.count
    - id: cron_tick
      event: cap.crons.tick
      service: cap.services.x.services.post
      table: audit_log
      fields:
        event_id: literal.audit.cron.tick
        actor_id: ctx.actor_id
        action: literal.cron.tick
        target_type: literal.cron
        target_id: ctx.target_id
        result: ctx.result
        request_id: ctx.request_id
        occurred_at: ctx.occurred_at
        before: ctx.before
        after: ctx.after
        ip: ctx.ip
        device_id: ctx.device_id
        count: ctx.count
  frontend:
    - id: x_frontend
      event: feature.topics.broadcasts.event_t
      protocol: cap.protocols.http.x.paths.admin.v1.x.post
      interval_seconds: 60
      batch_size: 100
      table: audit_log
      fields:
        event_id: input.event_id
        actor_id: ctx.actor_id
        action: input.action
        target_type: input.target_type
        target_id: input.target_id
        result: input.result
        request_id: input.request_id
        occurred_at: input.occurred_at
        before: input.before
        after: input.after
        ip: input.ip
        device_id: input.device_id
        count: input.count
limits:
  - { id: x_global, protocols: [ cap.protocols.http.x, cap.protocols.http.y ], kind: global, count: 100 }
  - { id: x_account, protocols: [ cap.protocols.http.x ], kind: account, count: 10 }
storage:
  records:
    required: [ event_id, actor_id, action, target_type, target_id, result, request_id, occurred_at ]
    optional: [ before, after, ip, device_id, count ]
    forbidden: [ "password", "token", "authorization", "secret", "email", "phone" ]
  tables:
    - table: audit_log
      used_by: [ x_post, cron_tick, x_frontend ]
`

const accessAuditSchema = `id: cap.services.audit
schemas:
  AuditEvent:
    kind: _types.schemas.object
    properties:
      - { id: event_id, schema: { type: _types.basics.string }, required: true }
      - { id: actor_id, schema: { type: _types.basics.string }, required: true }
      - { id: action, schema: { type: _types.basics.string }, required: true }
      - { id: target_type, schema: { type: _types.basics.string }, required: true }
      - { id: target_id, schema: { type: _types.basics.string }, required: true }
      - { id: result, schema: { type: _types.basics.string }, required: true }
      - { id: request_id, schema: { type: _types.basics.string }, required: true }
      - { id: occurred_at, schema: { type: _types.basics.timestamp.long }, required: true }
      - { id: before, schema: { type: _types.basics.json }, nullable: true }
      - { id: after, schema: { type: _types.basics.json }, nullable: true }
      - { id: ip, schema: { type: _types.basics.string }, nullable: true }
      - { id: device_id, schema: { type: _types.basics.string }, nullable: true }
      - { id: count, schema: { type: _types.basics.integer.32 }, nullable: true }
  AuditReportInput:
    kind: _types.schemas.object
    properties:
      - { id: event_id, schema: { type: _types.basics.string }, required: true }
      - { id: action, schema: { type: _types.basics.string }, required: true }
      - { id: target_type, schema: { type: _types.basics.string }, required: true }
      - { id: target_id, schema: { type: _types.basics.string }, required: true }
      - { id: result, schema: { type: _types.basics.string }, required: true }
      - { id: request_id, schema: { type: _types.basics.string }, required: true }
      - { id: occurred_at, schema: { type: _types.basics.timestamp.long }, required: true }
      - { id: before, schema: { type: _types.basics.json }, nullable: true }
      - { id: after, schema: { type: _types.basics.json }, nullable: true }
      - { id: ip, schema: { type: _types.basics.string }, nullable: true }
      - { id: device_id, schema: { type: _types.basics.string }, nullable: true }
      - { id: count, schema: { type: _types.basics.integer.32 }, nullable: true }
`

func writeAccessSupport(t *testing.T, root string) {
	t.Helper()
	writeCapFile(t, root, "contracts/data/tables/audit_log.yaml", `table:
  name: audit_log
columns:
  - { id: event_id, type: _types.basics.string, nullable: false }
  - { id: actor_id, type: _types.basics.string, nullable: false }
  - { id: action, type: _types.basics.string, nullable: false }
  - { id: target_type, type: _types.basics.string, nullable: false }
  - { id: target_id, type: _types.basics.string, nullable: false }
  - { id: result, type: _types.basics.string, nullable: false }
  - { id: request_id, type: _types.basics.string, nullable: false }
  - { id: occurred_at, type: _types.basics.timestamp.long, nullable: false }
  - { id: before, type: _types.basics.json, nullable: true }
  - { id: after, type: _types.basics.json, nullable: true }
  - { id: ip, type: _types.basics.string, nullable: true }
  - { id: device_id, type: _types.basics.string, nullable: true }
  - { id: count, type: _types.basics.integer.32, nullable: true }
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event, goto: $end }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick, goto: $end }
  - id: get
    steps:
      - { id: load, kind: query }
`)
	writeCapFile(t, root, "contracts/capabilities/services/audit.yaml", accessAuditSchema)
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `queues:
  - id: audit_event
    payload:
      - { id: record, type: cap.services.audit.schemas.AuditEvent, required: true }
`)
	writeCapFile(t, root, "contracts/capabilities/crons.yaml", `crons:
  - { id: tick }
`)
	writeCapFile(t, root, "contracts/features/topics.yaml", `broadcasts:
  - id: event_t
    payload:
      - { id: id, type: _types.customs.id, required: true }
    publishers:
      - feature.pages.p.actions.notify.steps.notifying
`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
paths:
  admin:
    v1:
      x:
        post:
          service: cap.services.x.services.post
        get:
          service: cap.services.x.services.get
`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/y.yaml", `id: cap.protocols.http.y
paths:
  admin:
    v1:
      y:
        get:
          service: cap.services.x.services.get
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: request_id, description: "x" }
  - { name: rate_limit, description: "限流取 platform.access.limits" }
`)
	writeCapFile(t, root, "contracts/platform/logs.yaml", `id: platform.logs
fields:
  - { name: audit_event, type: _types.basics.string, pii: false, required_for: [ audit ] }
  - { name: audit_action, type: _types.basics.string, pii: false, required_for: [ audit ] }
  - { name: audit_error, type: _types.basics.string, pii: false, required_for: [ audit ] }
`)
	writeCapFile(t, root, "contracts/platform/quality.yaml", `id: platform.quality
must_test:
  - { id: audit_failure_isolated, why: "审计失败不影响业务", where: apps/api/internal/modules/audit/*_test.go, status: planned }
`)
}

func accessErrors(t *testing.T, doc string) []string {
	t.Helper()
	root := t.TempDir()
	writeAccessSupport(t, root)
	writeCapFile(t, root, "contracts/platform/access.yaml", doc)
	c := &Checker{root: root}
	c.checkAccess()
	return c.errs
}

func accessErrorsWithSupport(t *testing.T, doc, rel, body string) []string {
	t.Helper()
	root := t.TempDir()
	writeAccessSupport(t, root)
	if rel != "" {
		writeCapFile(t, root, rel, body)
	}
	writeCapFile(t, root, "contracts/platform/access.yaml", doc)
	c := &Checker{root: root}
	c.checkAccess()
	return c.errs
}

func TestAccessValid(t *testing.T) {
	errs := accessErrors(t, validAccessDoc)
	if len(errs) != 0 {
		t.Fatalf("valid access rejected: %v", errs)
	}
}

func TestAccessAuditReferences(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "unknown event kind",
			old:  "event: cap.queues.audit_event\n      service: cap.services.x.services.post",
			new:  "event: audit.x.get\n      service: cap.services.x.services.post",
			want: "must reference a cap.queues.* or cap.crons.* id",
		},
		{
			name: "backend cannot use topic",
			old:  "event: cap.queues.audit_event\n      service: cap.services.x.services.post",
			new:  "event: feature.topics.broadcasts.event_t\n      service: cap.services.x.services.post",
			want: "backend event \"feature.topics.broadcasts.event_t\" must be a queue or cron",
		},
		{
			name: "unknown queue",
			old:  "event: cap.queues.audit_event",
			new:  "event: cap.queues.ghost",
			want: "is not a declared cap.queues queue",
		},
		{
			name: "unknown service",
			old:  "service: cap.services.x.services.post\n      table: audit_log\n      fields:\n        event_id: event.record.event_id",
			new:  "service: cap.services.x.services.ghost\n      table: audit_log\n      fields:\n        event_id: event.record.event_id",
			want: "is not a declared service item",
		},
		{
			name: "unknown cron",
			old:  "event: cap.crons.tick",
			new:  "event: cap.crons.ghost",
			want: "is not a declared cap.crons cron",
		},
		{
			name: "frontend queue event rejected",
			old:  "event: feature.topics.broadcasts.event_t",
			new:  "event: cap.queues.audit_event",
			want: "frontend event \"cap.queues.audit_event\" must reference a feature.topics.broadcasts.* topic",
		},
		{
			name: "unknown topic",
			old:  "event: feature.topics.broadcasts.event_t",
			new:  "event: feature.topics.broadcasts.ghost",
			want: "is not a declared feature.topics.broadcasts topic",
		},
		{
			name: "unknown protocol operation",
			old:  "protocol: cap.protocols.http.x.paths.admin.v1.x.post",
			new:  "protocol: cap.protocols.http.x.paths.admin.v1.x.ghost",
			want: "is not a declared protocol operation",
		},
		{
			name: "frontend protocol must be post",
			old:  "protocol: cap.protocols.http.x.paths.admin.v1.x.post",
			new:  "protocol: cap.protocols.http.x.paths.admin.v1.x.get",
			want: "must be a POST operation to report audit counts",
		},
		{
			name: "audit id must be snake_case",
			old:  "- id: x_frontend",
			new:  "- id: X-Frontend",
			want: "must match ^[a-z][a-z0-9_]*$",
		},
		{
			name: "event must be a string",
			old:  "event: cap.queues.audit_event",
			new:  "event: true",
			want: "event must be a string",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(validAccessDoc, tc.old) {
				t.Fatalf("fixture anchor missing: %q", tc.old)
			}
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			got := strings.Join(errs, "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("missing %q in:\n%s", tc.want, got)
			}
			mustContainRule(t, errs, "access-audit")
		})
	}
}

func TestAccessBackendCarrierSteps(t *testing.T) {
	cases := []struct {
		name string
		rel  string
		body string
		want string
	}{
		{
			name: "queue step missing",
			rel:  "contracts/capabilities/services/x.yaml",
			body: `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: logic }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick }
  - id: get
    steps:
      - { id: load, kind: query }
`,
			want: "does not trigger queue event cap.queues.audit_event: need a kind=queue step with queue=cap.queues.audit_event",
		},
		{
			name: "queue carrier mismatch",
			rel:  "contracts/capabilities/services/x.yaml",
			body: `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.other }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick }
  - id: get
    steps:
      - { id: load, kind: query }
`,
			want: "does not trigger queue event cap.queues.audit_event: need a kind=queue step with queue=cap.queues.audit_event",
		},
		{
			name: "cron step missing",
			rel:  "contracts/capabilities/services/x.yaml",
			body: `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event }
      - { id: start_tick, kind: logic }
  - id: get
    steps:
      - { id: load, kind: query }
`,
			want: "does not trigger cron event cap.crons.tick: need a kind=cron_start or cron_stop step with cron=cap.crons.tick",
		},
		{
			name: "cron carrier mismatch",
			rel:  "contracts/capabilities/services/x.yaml",
			body: `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event }
      - { id: start_tick, kind: cron_start, cron: cap.crons.other }
  - id: get
    steps:
      - { id: load, kind: query }
`,
			want: "does not trigger cron event cap.crons.tick: need a kind=cron_start or cron_stop step with cron=cap.crons.tick",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := accessErrorsWithSupport(t, validAccessDoc, tc.rel, tc.body)
			got := strings.Join(errs, "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("missing %q in:\n%s", tc.want, got)
			}
			mustContainRule(t, errs, "access-audit")
		})
	}
}

func TestAccessAuditFields(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "missing required field source",
			old:  "        result: event.record.result\n",
			new:  "",
			want: "is missing source for required record field result",
		},
		{
			name: "forbidden field mapped",
			old:  "        count: event.record.count",
			new:  "        count: event.record.count\n        password: literal.x",
			want: "must not map forbidden field password",
		},
		{
			name: "unknown field mapped",
			old:  "        count: event.record.count",
			new:  "        count: event.record.count\n        foo: literal.x",
			want: "maps field foo that is not in storage.records.required/optional",
		},
		{
			name: "invalid source prefix",
			old:  "        result: event.record.result",
			new:  "        result: payload.result",
			want: "must start with event., ctx., input., or literal.",
		},
		{
			name: "event source missing in payload schema",
			old:  "        result: event.record.result",
			new:  "        result: event.record.nope",
			want: "does not resolve in the event payload/schema",
		},
		{
			name: "required record field cannot use nullable source",
			old:  "        result: event.record.result",
			new:  "        result: event.record.before",
			want: "must be required and non-null for a required record field",
		},
		{
			name: "ctx key outside whitelist",
			old:  "        actor_id: event.record.actor_id",
			new:  "        actor_id: ctx.nope",
			want: "is not in the hardcoded context whitelist",
		},
		{
			name: "empty literal",
			old:  "        action: event.record.action",
			new:  "        action: literal.",
			want: "literal source must not be empty",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(validAccessDoc, tc.old) {
				t.Fatalf("fixture anchor missing: %q", tc.old)
			}
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			got := strings.Join(errs, "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("missing %q in:\n%s", tc.want, got)
			}
			mustContainRule(t, errs, "access-audit-fields")
		})
	}

	// 前端 input.* 必须解析到 AuditReportInput schema 的属性。
	missingTopicField := accessErrors(t, strings.Replace(validAccessDoc, "target_id: input.target_id", "target_id: input.other", 1))
	if !strings.Contains(strings.Join(missingTopicField, "\n"), "does not resolve in cap.services.audit.schemas.AuditReportInput") {
		t.Fatalf("topic payload source not resolved: %v", missingTopicField)
	}
	mustContainRule(t, missingTopicField, "access-audit-fields")

	// 后端 queue 审计的 required 不能全部用 literal 绕过；且类型必须与列一致。
	literalRequired := validAccessDoc
	for _, field := range []string{"event_id", "actor_id", "action", "target_type", "target_id", "result", "request_id", "occurred_at"} {
		literalRequired = strings.Replace(literalRequired, "        "+field+": event.record."+field+"\n", "        "+field+": literal.x\n", 1)
	}
	errs := accessErrors(t, literalRequired)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, `source "literal.x" must be "event.record.result" for a backend queue audit`) {
		t.Fatalf("literal bypass for backend required field not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-fields")

	swapped := strings.Replace(validAccessDoc, "        occurred_at: event.record.occurred_at", "        occurred_at: event.record.request_id", 1)
	errs = accessErrors(t, swapped)
	if !strings.Contains(strings.Join(errs, "\n"), "does not match audit_log column occurred_at type _types.basics.timestamp.long") {
		t.Fatalf("event source type mismatch not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-fields")

	actorFromInput := strings.Replace(validAccessDoc, "        actor_id: ctx.actor_id\n        action: input.action", "        actor_id: input.action\n        action: input.action", 1)
	errs = accessErrors(t, actorFromInput)
	if !strings.Contains(strings.Join(errs, "\n"), "must be ctx.actor_id (Bearer-injected account)") {
		t.Fatalf("frontend actor source not enforced: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-fields")
}

func TestAccessAuditUniquenessAndTableDeclaration(t *testing.T) {
	dup := strings.Replace(validAccessDoc,
		"    - id: x_frontend\n      event: feature.topics.broadcasts.event_t",
		"    - id: x_post\n      event: feature.topics.broadcasts.event_t", 1)
	errs := accessErrors(t, dup)
	if !strings.Contains(strings.Join(errs, "\n"), `duplicate audit id "x_post"`) {
		t.Fatalf("duplicate audit id not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")

	undeclared := strings.Replace(validAccessDoc, "      service: cap.services.x.services.post\n      table: audit_log\n      fields:\n        event_id: event.record.event_id", "      service: cap.services.x.services.post\n      table: missing_log\n      fields:\n        event_id: event.record.event_id", 1)
	errs = accessErrors(t, undeclared)
	if !strings.Contains(strings.Join(errs, "\n"), `table "missing_log" is not declared in storage.tables`) {
		t.Fatalf("undeclared audit table not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-storage")
}

func TestAccessCoverage(t *testing.T) {
	protocol := `id: cap.protocols.http.x
paths:
  admin:
    v1:
      x:
        post:
          service: cap.services.x.services.post
        get:
          service: cap.services.x.services.get
        patch:
          service: cap.services.x.services.get
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/protocols/http/x.yaml", protocol)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "service cap.services.x.services.get has no audits.backend coverage") {
		t.Fatalf("uncovered write operation not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-coverage")

	// frontend.protocol 指向非审计上报 service 的写 operation 时，不得借豁免绕过 coverage。
	bypass := strings.Replace(validAccessDoc, "protocol: cap.protocols.http.x.paths.admin.v1.x.post", "protocol: cap.protocols.http.x.paths.admin.v1.x.patch", 1)
	errs = accessErrorsWithSupport(t, bypass, "contracts/capabilities/protocols/http/x.yaml", protocol)
	if !strings.Contains(strings.Join(errs, "\n"), "service cap.services.x.services.get has no audits.backend coverage") {
		t.Fatalf("coverage exemption bypass not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-coverage")
}

func TestAccessAuditStorageBidirectional(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "used_by missing audit",
			old:  "used_by: [ x_post, cron_tick, x_frontend ]",
			new:  "used_by: [ x_post, x_frontend ]",
			want: `used_by is missing audit "cron_tick"`,
		},
		{
			name: "used_by unknown audit",
			old:  "used_by: [ x_post, cron_tick, x_frontend ]",
			new:  "used_by: [ x_post, cron_tick, x_frontend, ghost ]",
			want: `used_by "ghost" is not an audit id`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			mustContainRule(t, errs, "access-audit-storage")
		})
	}

	wrongTable := strings.Replace(validAccessDoc, "  tables:\n    - table: audit_log\n      used_by: [ x_post, cron_tick, x_frontend ]\n",
		"  tables:\n    - table: audit_log\n      used_by: [ x_post, cron_tick ]\n    - table: archive_log\n      used_by: [ x_frontend ]\n", 1)
	errs := accessErrors(t, wrongTable)
	if !strings.Contains(strings.Join(errs, "\n"), `used_by "x_frontend" belongs to table "audit_log"`) {
		t.Fatalf("cross-table used_by not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-storage")

	dupTable := strings.Replace(validAccessDoc, "used_by: [ x_post, cron_tick, x_frontend ]", "used_by: [ x_post, cron_tick, x_frontend ]\n    - table: audit_log\n      used_by: [ x_post ]", 1)
	errs = accessErrors(t, dupTable)
	if !strings.Contains(strings.Join(errs, "\n"), `duplicate storage table "audit_log"`) {
		t.Fatalf("duplicate table not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-storage")
}

func TestAccessRecordsPolicy(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "optional duplicates required",
			old:  "optional: [ before, after, ip, device_id, count ]",
			new:  "optional: [ before, event_id, count ]",
			want: "storage.records.optional field event_id must not duplicate required",
		},
		{
			name: "optional is forbidden",
			old:  "optional: [ before, after, ip, device_id, count ]",
			new:  "optional: [ before, password, count ]",
			want: "storage.records.optional field password must not be forbidden",
		},
		{
			name: "required is forbidden",
			old:  "required: [ event_id, actor_id",
			new:  "required: [ token, event_id, actor_id",
			want: "storage.records.required field token must not be forbidden",
		},
		{
			name: "missing required field",
			old:  "actor_id, ",
			new:  "",
			want: "storage.records.required is missing actor_id",
		},
		{
			name: "missing forbidden field",
			old:  `"password", `,
			new:  "",
			want: "storage.records.forbidden must include password",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			mustContainRule(t, errs, "audit-policy")
		})
	}
}

func TestAccessLimits(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "protocol type instead of protocol contract id",
			old:  "protocols: [ cap.protocols.http.x, cap.protocols.http.y ]",
			new:  "protocols: [ http ]",
			want: "must reference a concrete protocol contract id",
		},
		{
			name: "unknown protocol contract",
			old:  "protocols: [ cap.protocols.http.x, cap.protocols.http.y ]",
			new:  "protocols: [ cap.protocols.http.x, cap.protocols.http.ghost ]",
			want: "is not a declared protocol contract",
		},
		{
			name: "empty protocols array",
			old:  "protocols: [ cap.protocols.http.x, cap.protocols.http.y ]",
			new:  "protocols: [ ]",
			want: "protocols must be a non-empty array",
		},
		{
			name: "duplicate protocol inside one limits item",
			old:  "protocols: [ cap.protocols.http.x, cap.protocols.http.y ]",
			new:  "protocols: [ cap.protocols.http.x, cap.protocols.http.x ]",
			want: "protocols has duplicate protocol cap.protocols.http.x",
		},
		{
			name: "duplicate limit id",
			old:  "id: x_account",
			new:  "id: x_global",
			want: "duplicate limit id \"x_global\"",
		},
		{
			name: "duplicate protocol and kind across items",
			old:  "id: x_account, protocols: [ cap.protocols.http.x ], kind: account",
			new:  "id: x_account, protocols: [ cap.protocols.http.x ], kind: global",
			want: "duplicate limit for protocol cap.protocols.http.x kind global",
		},
		{
			name: "protocol without any limit",
			old:  ", cap.protocols.http.y",
			new:  "",
			want: "protocol cap.protocols.http.y has no limits entry",
		},
		{
			name: "unknown limit kind",
			old:  "kind: global",
			new:  "kind: tenant",
			want: "must be one of global/ip/account/token/session/device",
		},
		{
			name: "non-positive count",
			old:  "count: 100",
			new:  "count: 0",
			want: "count must be a positive integer",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			mustContainRule(t, errs, "access-limit")
		})
	}
}

func TestAccessRateLimitPolicy(t *testing.T) {
	noMiddleware := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: request_id, description: "x" }
`)
	if !strings.Contains(strings.Join(noMiddleware, "\n"), "limits require a rate_limit item") {
		t.Fatalf("missing rate_limit middleware not reported: %v", noMiddleware)
	}
	mustContainRule(t, noMiddleware, "access-rate-limit-policy")

	noReference := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: rate_limit, description: "滑动窗口限流" }
`)
	if !strings.Contains(strings.Join(noReference, "\n"), "rate_limit.description must reference platform.access.limits") {
		t.Fatalf("missing limits reference not reported: %v", noReference)
	}
	mustContainRule(t, noReference, "access-rate-limit-policy")
}

func TestAccessUnknownFields(t *testing.T) {
	extraAudit := strings.Replace(validAccessDoc, "      table: audit_log\n      fields:\n        event_id: event.record.event_id", "      table: audit_log\n      permissions: [ ]\n      fields:\n        event_id: event.record.event_id", 1)
	errs := accessErrors(t, extraAudit)
	if !strings.Contains(strings.Join(errs, "\n"), "audits.backend[0] has unknown field permissions") {
		t.Fatalf("unknown audit field not reported: %v", errs)
	}

	extraLimit := strings.Replace(validAccessDoc, "count: 100", "count: 100, window_seconds: 60", 1)
	errs = accessErrors(t, extraLimit)
	if !strings.Contains(strings.Join(errs, "\n"), "limits[0] has unknown field window_seconds") {
		t.Fatalf("unknown limit field not reported: %v", errs)
	}
}

func TestAccessAuditTerminalPaths(t *testing.T) {
	bypass := `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event, goto: $end }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick, goto: $end }
      - { id: early, kind: logic, goto: $end }
  - id: get
    steps:
      - { id: load, kind: query }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/services/x.yaml", bypass)
	if !strings.Contains(strings.Join(errs, "\n"), `terminal step "early" bypasses its backend audit events`) {
		t.Fatalf("terminal bypass not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-terminal-paths")

	noTerminal := `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick }
  - id: get
    steps:
      - { id: load, kind: query }
`
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/services/x.yaml", noTerminal)
	if !strings.Contains(strings.Join(errs, "\n"), `has backend audits but no terminal carrier step`) {
		t.Fatalf("missing terminal step not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-terminal-paths")
}

func TestAccessAuditFailureIsolation(t *testing.T) {
	syncCall := `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event, goto: $end }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick, goto: $end }
      - { id: call_audit, kind: service, service: cap.services.audit.services.record }
  - id: get
    steps:
      - { id: load, kind: query }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/services/x.yaml", syncCall)
	if !strings.Contains(strings.Join(errs, "\n"), `synchronously calls audit service "cap.services.audit.services.record"`) {
		t.Fatalf("synchronous audit call not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-failure-isolation")

	triggerErrors := `id: cap.services.x
services:
  - id: post
    steps:
      - id: send
        kind: queue
        queue: cap.queues.audit_event
        errors: [ { error: platform.errors.base.COMMON_AUDIT_FAILED, sources: [ self ] } ]
        goto: $end
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick, goto: $end }
  - id: get
    steps:
      - { id: load, kind: query }
`
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/services/x.yaml", triggerErrors)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "audit trigger step") || !strings.Contains(got, "must declare errors: []") {
		t.Fatalf("audit trigger errors not reported: %v", errs)
	}
	if !strings.Contains(got, "declares audit failure error") {
		t.Fatalf("audit failure error code not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-failure-isolation")

	auditServiceErrors := accessAuditSchema + `
services:
  - id: record
    steps:
      - { id: log, kind: logic, errors: [ { error: platform.errors.system.INFRA_DB_CONSTRAINT_VIOLATED, sources: [ self ] } ] }
`
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/services/audit.yaml", auditServiceErrors)
	if !strings.Contains(strings.Join(errs, "\n"), `audit service "cap.services.audit.services.record" step "log" must not declare errors`) {
		t.Fatalf("audit writer step errors not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-failure-isolation")

	missingLogField := `id: platform.logs
fields:
  - { name: audit_event, type: _types.basics.string, pii: false, required_for: [ audit ] }
  - { name: audit_action, type: _types.basics.string, pii: false, required_for: [ audit ] }
`
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/logs.yaml", missingLogField)
	if !strings.Contains(strings.Join(errs, "\n"), "missing audit failure field audit_error") {
		t.Fatalf("missing audit log field not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-failure-isolation")

	piiLogField := `id: platform.logs
fields:
  - { name: audit_event, type: _types.basics.string, pii: false, required_for: [ audit ] }
  - { name: audit_action, type: _types.basics.string, pii: false, required_for: [ audit ] }
  - { name: audit_error, type: _types.basics.string, pii: true, required_for: [ audit ] }
`
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/logs.yaml", piiLogField)
	if !strings.Contains(strings.Join(errs, "\n"), "audit_error must be pii: false") {
		t.Fatalf("pii audit log field not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-failure-isolation")

	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/quality.yaml", `id: platform.quality
must_test:
  - { id: other_test, why: "x", where: x, status: planned }
`)
	if !strings.Contains(strings.Join(errs, "\n"), "missing audit_failure_isolated negative acceptance") {
		t.Fatalf("missing audit failure quality test not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-failure-isolation")
}

func TestAccessFrontendReportCadence(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "interval must be positive",
			old:  "interval_seconds: 60",
			new:  "interval_seconds: 0",
			want: "interval_seconds must be a positive integer",
		},
		{
			name: "batch must be positive",
			old:  "batch_size: 100",
			new:  "batch_size: 0",
			want: "batch_size must be a positive integer",
		},
		{
			name: "interval must be integer",
			old:  "interval_seconds: 60",
			new:  "interval_seconds: soon",
			want: "interval_seconds must be a positive integer",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			mustContainRule(t, errs, "access-audit")
		})
	}
}

func TestAccessAuditSink(t *testing.T) {
	queues := `queues:
  - id: audit_event
    payload:
      - { id: record, type: cap.services.audit.schemas.AuditEvent, required: true }
  - id: other
    payload:
      - { id: account_id, type: _types.customs.id, required: true }
`
	doc := strings.Replace(validAccessDoc, "event: cap.queues.audit_event", "event: cap.queues.other", 1)
	errs := accessErrorsWithSupport(t, doc, "contracts/capabilities/queues.yaml", queues)
	if !strings.Contains(strings.Join(errs, "\n"), `event "cap.queues.other" is not an audit sink`) {
		t.Fatalf("non-sink queue event not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")
}

func TestAccessStorageColumnConsistency(t *testing.T) {
	table := `table:
  name: audit_log
columns:
  - { id: event_id, type: _types.basics.string, nullable: false }
  - { id: actor_id, type: _types.basics.string, nullable: false }
  - { id: action, type: _types.basics.string, nullable: false }
  - { id: target_type, type: _types.basics.string, nullable: false }
  - { id: target_id, type: _types.basics.string, nullable: false }
  - { id: result, type: _types.basics.string, nullable: false }
  - { id: request_id, type: _types.basics.string, nullable: false }
  - { id: occurred_at, type: _types.basics.timestamp.long, nullable: true }
  - { id: before, type: _types.basics.json, nullable: true }
  - { id: after, type: _types.basics.json, nullable: true }
  - { id: ip, type: _types.basics.string, nullable: true }
  - { id: device_id, type: _types.basics.string, nullable: true }
  - { id: count, type: _types.basics.integer.32, nullable: true }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/data/tables/audit_log.yaml", table)
	if !strings.Contains(strings.Join(errs, "\n"), "storage.records.required field occurred_at must map to a non-null column of audit_log") {
		t.Fatalf("non-null required column not enforced: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-storage")
}

func TestAccessAuditChainErrorsAndTransitiveCall(t *testing.T) {
	prepareErrors := `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event, goto: $end }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick, goto: $end }
      - id: prepare_audit
        kind: logic
        errors: [ { error: platform.errors.system.INFRA_DB_CONSTRAINT_VIOLATED, sources: [ self ] } ]
        goto: emit_audit
  - id: get
    steps:
      - { id: load, kind: query }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/services/x.yaml", prepareErrors)
	if !strings.Contains(strings.Join(errs, "\n"), `audit chain step "prepare_audit" of service "cap.services.x.services.post" must declare errors: []`) {
		t.Fatalf("prepare_audit errors not reported: %v", errs)
	}
	mustContainRule(t, errs, "audit-failure-isolation")

	wrapper := `id: cap.services.x
services:
  - id: post
    steps:
      - { id: send, kind: queue, queue: cap.queues.audit_event, goto: $end }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick, goto: $end }
      - { id: wrap, kind: service, service: cap.services.wrapper.services.forward }
  - id: get
    steps:
      - { id: load, kind: query }
`
	wrapperExtra := `id: cap.services.wrapper
services:
  - id: forward
    steps:
      - { id: call, kind: service, service: cap.services.audit.services.record }
`
	root := t.TempDir()
	writeAccessSupport(t, root)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", wrapper)
	writeCapFile(t, root, "contracts/capabilities/services/wrapper.yaml", wrapperExtra)
	writeCapFile(t, root, "contracts/platform/access.yaml", validAccessDoc)
	c := &Checker{root: root}
	c.checkAccess()
	if !strings.Contains(strings.Join(c.errs, "\n"), `service "cap.services.x.services.post" synchronously reaches audit service "cap.services.audit.services.record"`) {
		t.Fatalf("transitive audit call not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "audit-failure-isolation")
}
