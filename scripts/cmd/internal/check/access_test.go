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
      protocol: 'cap.protocols.http.x.paths.admin.v1.x/{id}.post'
      table: audit_log
      fields:
        event_id: literal.audit.x.post
        actor_id: ctx.actor_id
        action: literal.x.post
        module: protocol.module
        sub_module: protocol.sub_module
        target_type: literal.x
        target_id: request.body.code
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
      protocol: cap.protocols.http.x.paths.admin.v1.audit/report.post
      interval_seconds: 60
      batch_size: 100
      table: audit_log
      fields:
        event_id: input.event_id
        actor_id: ctx.actor_id
        action: input.action
        module: input.module
        sub_module: input.sub_module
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
  - { id: x_global, kind: global, count: 100, window_seconds: 60, protocols: [ 'cap.protocols.http.x.paths.admin.v1.x/{id}.post', cap.protocols.http.x.paths.admin.v1.x.get, cap.protocols.http.x.paths.admin.v1.audit/report.post ] }
  - { id: x_account, kind: account, count: 10, window_seconds: 60, protocols: [ 'cap.protocols.http.x.paths.admin.v1.x/{id}.post' ] }
storage:
  records:
    required: [ event_id, actor_id, action, module, sub_module, target_type, target_id, result, request_id, occurred_at ]
    optional: [ before, after, ip, device_id, count ]
    forbidden: [ "password", "token", "authorization", "secret", "email", "phone" ]
  tables:
    - table: audit_log
      used_by: [ x_post, x_frontend ]
`

const accessAuditSchema = `id: cap.services.audit
schemas:
  AuditEvent:
    kind: _types.schemas.object
    properties:
      - { id: event_id, schema: { type: _types.basics.string }, required: true }
      - { id: actor_id, schema: { type: _types.basics.string }, required: true }
      - { id: action, schema: { type: _types.basics.string }, required: true }
      - { id: module, schema: { type: _types.basics.string }, required: true }
      - { id: sub_module, schema: { type: _types.basics.string }, required: true }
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
      - { id: module, schema: { type: _types.basics.string }, required: true }
      - { id: sub_module, schema: { type: _types.basics.string }, required: true }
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

const accessXSchema = `id: cap.services.x
schemas:
  CreateXInput:
    kind: _types.schemas.object
    properties:
      - { id: code, schema: { type: _types.basics.string }, required: true }
      - { id: note, schema: { type: _types.basics.string }, required: false, nullable: true }
`

func writeAccessSupport(t *testing.T, root string) {
	t.Helper()
	writeCapFile(t, root, "contracts/data/tables/audit_log.yaml", `table:
  name: audit_log
columns:
  - { id: event_id, type: _types.basics.string, nullable: false }
  - { id: actor_id, type: _types.basics.string, nullable: false }
  - { id: action, type: _types.basics.string, nullable: false }
  - { id: module, type: _types.basics.string, nullable: false }
  - { id: sub_module, type: _types.basics.string, nullable: false }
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
	writeCapFile(t, root, "contracts/capabilities/services/audit.yaml", accessAuditSchema)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", accessXSchema)
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `queues:
  - id: audit_event
    payload:
      - { id: record, type: cap.services.audit.schemas.AuditEvent, required: true }
  - id: other
    payload:
      - { id: account_id, type: _types.customs.id, required: true }
`)
	writeCapFile(t, root, "contracts/features/topics.yaml", `broadcasts:
  - id: event_t
    payload:
      - { id: id, type: _types.customs.id, required: true }
    publishers:
      - feature.pages.p.actions.notify.steps.notifying
`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
owner_module: platform.registry.modules.account
paths:
  admin:
    v1:
      x/{id}:
        post:
          service: cap.services.x.services.post
          request:
            path:
              - { name: id, type: _types.customs.id, description: "x", to: params.id }
            body: { kind: json, type: cap.services.x.schemas.CreateXInput }
      x:
        get:
          service: cap.services.x.services.get
      audit/report:
        post:
          service: cap.services.audit.services.report
          request:
            body: { kind: json, type: cap.services.audit.schemas.AuditReportInput }
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: request_id, description: "x" }
  - { name: authentication, description: "x" }
  - { name: audits, description: "platform.access.audits cap.queues.audit_event 成功 失败 anonymous access_log 不影响" }
  - { name: authorization, description: "x" }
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
	return accessErrorsWithSupport(t, doc, "", "")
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
	if errs := accessErrors(t, validAccessDoc); len(errs) != 0 {
		t.Fatalf("valid access rejected: %v", errs)
	}
	// request.path.<name> 也是后端 target_id 的合法来源。
	pathSource := strings.Replace(validAccessDoc, "target_id: request.body.code", "target_id: request.path.id", 1)
	if errs := accessErrors(t, pathSource); len(errs) != 0 {
		t.Fatalf("request.path target source rejected: %v", errs)
	}
}

func TestAccessAuditReferences(t *testing.T) {
	postProto := "'cap.protocols.http.x.paths.admin.v1.x/{id}.post'"
	cases := []struct {
		name string
		old  string
		new  string
		want string
		rule string
	}{
		{
			name: "unknown backend protocol",
			old:  "protocol: " + postProto,
			new:  "protocol: 'cap.protocols.http.x.paths.admin.v1.x.ghost'",
			want: "is not a declared HTTP operation",
		},
		{
			name: "backend protocol must be non-GET",
			old:  "protocol: " + postProto,
			new:  "protocol: cap.protocols.http.x.paths.admin.v1.x.get",
			want: "must be a non-GET HTTP operation",
		},
		{
			name: "backend event must be audit queue",
			old:  "event: cap.queues.audit_event",
			new:  "event: feature.topics.broadcasts.event_t",
			want: "must reference a cap.queues.* audit sink queue",
		},
		{
			name: "unknown backend queue",
			old:  "event: cap.queues.audit_event",
			new:  "event: cap.queues.ghost",
			want: "is not a declared cap.queues queue",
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
			name: "frontend protocol must be POST",
			old:  "protocol: cap.protocols.http.x.paths.admin.v1.audit/report.post",
			new:  "protocol: cap.protocols.http.x.paths.admin.v1.x.get",
			want: "must be a POST operation to report audit counts",
		},
		{
			name: "frontend protocol must be report service",
			old:  "protocol: cap.protocols.http.x.paths.admin.v1.audit/report.post",
			new:  "protocol: " + postProto,
			want: "must be served by cap.services.audit.services.report",
		},
		{
			name: "duplicate audit id",
			old:  "- id: x_frontend",
			new:  "- id: x_post",
			want: "duplicate audit id \"x_post\"",
		},
		{
			name: "service field is gone",
			old:  "      protocol: 'cap.protocols.http.x.paths.admin.v1.x/{id}.post'\n      table: audit_log",
			new:  "      protocol: 'cap.protocols.http.x.paths.admin.v1.x/{id}.post'\n      service: cap.services.x.services.post\n      table: audit_log",
			want: "has unknown field service",
			rule: "schema.unknown-field",
		},
		{
			name: "interval must be positive",
			old:  "interval_seconds: 60",
			new:  "interval_seconds: 0",
			want: "interval_seconds must be a positive integer",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(validAccessDoc, tc.old) {
				t.Fatalf("fixture anchor missing: %q", tc.old)
			}
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in:\n%s", tc.want, strings.Join(errs, "\n"))
			}
			rule := tc.rule
			if rule == "" {
				rule = "access-audit"
			}
			mustContainRule(t, errs, rule)
		})
	}
}

func TestAccessAuditSinkQueue(t *testing.T) {
	queues := `queues:
  - id: audit_event
    payload:
      - { id: record, type: cap.services.x.schemas.CreateXInput, required: true }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/queues.yaml", queues)
	if !strings.Contains(strings.Join(errs, "\n"), "is not an audit sink: payload must carry record: cap.services.audit.schemas.AuditEvent") {
		t.Fatalf("non-sink queue not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")
}

func TestAccessAuditFields(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "missing required module source",
			old:  "        module: protocol.module\n",
			new:  "",
			want: "missing source for required record field module",
		},
		{
			name: "forbidden field mapped",
			old:  "        count: ctx.count",
			new:  "        count: ctx.count\n        password: literal.x",
			want: "must not map forbidden field password",
		},
		{
			name: "unknown field mapped",
			old:  "        count: ctx.count",
			new:  "        count: ctx.count\n        foo: literal.x",
			want: "maps field foo that is not in storage.records.required/optional",
		},
		{
			name: "invalid source prefix",
			old:  "        result: ctx.result",
			new:  "        result: payload.result",
			want: "must start with ctx., protocol., request., input., or literal.",
		},
		{
			name: "backend actor must come from ctx",
			old:  "        actor_id: ctx.actor_id",
			new:  "        actor_id: literal.x",
			want: "must be ctx.actor_id",
		},
		{
			name: "backend module must come from protocol",
			old:  "        module: protocol.module",
			new:  "        module: literal.account",
			want: "must be protocol.module",
		},
		{
			name: "backend event id must be literal",
			old:  "        event_id: literal.audit.x.post",
			new:  "        event_id: ctx.actor_id",
			want: "must use literal.* for a backend audit",
		},
		{
			name: "request body source missing",
			old:  "        target_id: request.body.code",
			new:  "        target_id: request.body.ghost",
			want: "does not resolve in the protocol request path/query/body schema",
		},
		{
			name: "required record field cannot use optional body source",
			old:  "        target_id: request.body.code",
			new:  "        target_id: request.body.note",
			want: "must be required and non-null for a required record field",
		},
		{
			name: "source type must match audit_log column",
			old:  "        before: ctx.before",
			new:  "        before: ctx.actor_id",
			want: "does not match audit_log column before type _types.basics.json",
		},
		{
			name: "frontend actor must come from ctx",
			old:  "        actor_id: ctx.actor_id\n        action: input.action",
			new:  "        actor_id: input.action\n        action: input.action",
			want: "must be ctx.actor_id (Bearer-injected account)",
		},
		{
			name: "frontend input source missing",
			old:  "        module: input.module",
			new:  "        module: input.ghost",
			want: "does not resolve in cap.services.audit.schemas.AuditReportInput",
		},
		{
			name: "frontend module must come from input",
			old:  "        module: input.module",
			new:  "        module: literal.account",
			want: "must be input.module for a frontend audit",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(validAccessDoc, tc.old) {
				t.Fatalf("fixture anchor missing: %q", tc.old)
			}
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in:\n%s", tc.want, strings.Join(errs, "\n"))
			}
			mustContainRule(t, errs, "access-audit-fields")
		})
	}
}

func TestAccessCoverage(t *testing.T) {
	protocol := `id: cap.protocols.http.x
owner_module: platform.registry.modules.account
paths:
  admin:
    v1:
      x/{id}:
        post:
          service: cap.services.x.services.post
          request:
            path:
              - { name: id, type: _types.customs.id, description: "x", to: params.id }
            body: { kind: json, type: cap.services.x.schemas.CreateXInput }
        patch:
          service: cap.services.x.services.patch
      x:
        get:
          service: cap.services.x.services.get
      audit/report:
        post:
          service: cap.services.audit.services.report
          request:
            body: { kind: json, type: cap.services.audit.schemas.AuditReportInput }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/protocols/http/x.yaml", protocol)
	if !strings.Contains(strings.Join(errs, "\n"), "PATCH HTTP operation cap.protocols.http.x.paths.admin.v1.x/{id}.patch service cap.services.x.services.patch has no audits.backend coverage") {
		t.Fatalf("uncovered write operation not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-coverage")
}

func TestAccessAuditStorage(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "used_by missing audit",
			old:  "used_by: [ x_post, x_frontend ]",
			new:  "used_by: [ x_post ]",
			want: "used_by is missing audit \"x_frontend\"",
		},
		{
			name: "used_by ghost",
			old:  "used_by: [ x_post, x_frontend ]",
			new:  "used_by: [ x_post, x_frontend, ghost ]",
			want: "used_by \"ghost\" is not an audit id",
		},
		{
			name: "undeclared audit table",
			old:  "      table: audit_log\n      fields:\n        event_id: literal.audit.x.post",
			new:  "      table: missing_log\n      fields:\n        event_id: literal.audit.x.post",
			want: "table \"missing_log\" is not declared in storage.tables",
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
}

func TestAccessStorageColumnConsistency(t *testing.T) {
	table := `table:
  name: audit_log
columns:
  - { id: event_id, type: _types.basics.string, nullable: false }
  - { id: actor_id, type: _types.basics.string, nullable: false }
  - { id: action, type: _types.basics.string, nullable: false }
  - { id: module, type: _types.basics.string, nullable: false }
  - { id: sub_module, type: _types.basics.string, nullable: false }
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

func TestAccessRecordsPolicy(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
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
			name: "missing module required field",
			old:  "action, module, ",
			new:  "action, ",
			want: "storage.records.required is missing module",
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
	const allOps = "protocols: [ 'cap.protocols.http.x.paths.admin.v1.x/{id}.post', cap.protocols.http.x.paths.admin.v1.x.get, cap.protocols.http.x.paths.admin.v1.audit/report.post ]"
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "protocol type instead of operation id",
			old:  allOps,
			new:  "protocols: [ http ]",
			want: "must reference a concrete HTTP operation id",
		},
		{
			name: "protocol file contract instead of operation id",
			old:  allOps,
			new:  "protocols: [ cap.protocols.http.x ]",
			want: "must reference a concrete HTTP operation id",
		},
		{
			name: "unknown operation",
			old:  allOps,
			new:  "protocols: [ cap.protocols.http.x.paths.admin.v1.x.ghost ]",
			want: "is not a declared HTTP operation",
		},
		{
			name: "empty protocols array",
			old:  allOps,
			new:  "protocols: [ ]",
			want: "protocols must be a non-empty array",
		},
		{
			name: "duplicate operation inside one limits item",
			old:  allOps,
			new:  "protocols: [ 'cap.protocols.http.x.paths.admin.v1.x/{id}.post', 'cap.protocols.http.x.paths.admin.v1.x/{id}.post' ]",
			want: "protocols has duplicate operation cap.protocols.http.x.paths.admin.v1.x/{id}.post",
		},
		{
			name: "duplicate limit id",
			old:  "id: x_account",
			new:  "id: x_global",
			want: "duplicate limit id \"x_global\"",
		},
		{
			name: "duplicate operation and kind across items",
			old:  "id: x_account, kind: account",
			new:  "id: x_account, kind: global",
			want: "duplicate limit for operation cap.protocols.http.x.paths.admin.v1.x/{id}.post kind global",
		},
		{
			name: "operation without any limit",
			old:  ", cap.protocols.http.x.paths.admin.v1.x.get",
			new:  "",
			want: "HTTP operation cap.protocols.http.x.paths.admin.v1.x.get has no limits entry",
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
		{
			name: "non-positive window_seconds",
			old:  "window_seconds: 60",
			new:  "window_seconds: 0",
			want: "window_seconds must be a positive integer",
		},
		{
			name: "missing window_seconds",
			old:  ", window_seconds: 60",
			new:  "",
			want: "window_seconds must be a positive integer",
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

func TestAccessAuditPolicy(t *testing.T) {
	noAudits := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: authentication, description: "x" }
  - { name: authorization, description: "x" }
  - { name: rate_limit, description: "platform.access.limits" }
`)
	if !strings.Contains(strings.Join(noAudits, "\n"), "audits middleware is missing") {
		t.Fatalf("missing audits middleware not reported: %v", noAudits)
	}
	mustContainRule(t, noAudits, "access-audit-policy")

	wrongOrder := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: audits, description: "platform.access.audits cap.queues.audit_event 成功 失败 anonymous access_log 不影响" }
  - { name: authentication, description: "x" }
  - { name: authorization, description: "x" }
  - { name: rate_limit, description: "platform.access.limits" }
`)
	if !strings.Contains(strings.Join(wrongOrder, "\n"), "audits middleware must run after authentication") {
		t.Fatalf("audits order not enforced: %v", wrongOrder)
	}
	mustContainRule(t, wrongOrder, "access-audit-policy")

	missingToken := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: authentication, description: "x" }
  - { name: audits, description: "x" }
  - { name: authorization, description: "x" }
  - { name: rate_limit, description: "platform.access.limits" }
`)
	if !strings.Contains(strings.Join(missingToken, "\n"), `audits middleware description must contain "platform.access.audits"`) {
		t.Fatalf("audits description tokens not enforced: %v", missingToken)
	}
	mustContainRule(t, missingToken, "access-audit-policy")

	missingLogField := `id: platform.logs
fields:
  - { name: audit_event, type: _types.basics.string, pii: false, required_for: [ audit ] }
  - { name: audit_action, type: _types.basics.string, pii: false, required_for: [ audit ] }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/logs.yaml", missingLogField)
	if !strings.Contains(strings.Join(errs, "\n"), "missing audit failure field audit_error") {
		t.Fatalf("missing audit log field not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-policy")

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
	mustContainRule(t, errs, "access-audit-policy")

	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/quality.yaml", `id: platform.quality
must_test:
  - { id: other_test, why: "x", where: x, status: planned }
`)
	if !strings.Contains(strings.Join(errs, "\n"), "missing audit_failure_isolated negative acceptance") {
		t.Fatalf("missing audit failure quality test not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-policy")
}

func TestAccessUnknownFields(t *testing.T) {
	extraAudit := strings.Replace(validAccessDoc, "      table: audit_log\n      fields:\n        event_id: literal.audit.x.post", "      table: audit_log\n      permissions: [ ]\n      fields:\n        event_id: literal.audit.x.post", 1)
	errs := accessErrors(t, extraAudit)
	if !strings.Contains(strings.Join(errs, "\n"), "audits.backend[0] has unknown field permissions") {
		t.Fatalf("unknown audit field not reported: %v", errs)
	}

	extraLimit := strings.Replace(validAccessDoc, "count: 100", "count: 100, burst: 10", 1)
	errs = accessErrors(t, extraLimit)
	if !strings.Contains(strings.Join(errs, "\n"), "limits[0] has unknown field burst") {
		t.Fatalf("unknown limit field not reported: %v", errs)
	}
}
