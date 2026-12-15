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
  - { id: event_q, event: cap.queues.event_q, step: cap.services.x.services.emit.steps.send, table: audit_log }
  - { id: event_t, event: feature.topics.broadcasts.event_t, step: feature.pages.p.actions.notify.steps.notifying, table: audit_log }
  - { id: tick, event: cap.crons.tick, step: cap.services.x.services.emit.steps.start_tick, table: audit_log }
limits:
  - { protocol: cap.protocols.http.x, kind: global, count: 100 }
  - { protocol: cap.protocols.http.x, kind: account, count: 10 }
storage:
  records:
    required: [ event_id, actor_id, action, target_type, target_id, result, request_id, occurred_at ]
    optional: [ before, after ]
    forbidden: [ "password", "token", "authorization", "secret", "email", "phone" ]
  tables:
    - table: audit_log
      used_by: [ event_q, event_t, tick ]
`

func writeAccessSupport(t *testing.T, root string) {
	t.Helper()
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: emit
    steps:
      - { id: send, kind: queue, queue: cap.queues.event_q }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick }
      - { id: stop_tick, kind: cron_stop, cron: cap.crons.tick }
      - { id: plain_logic, kind: logic }
`)
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `queues:
  - { id: event_q }
`)
	writeCapFile(t, root, "contracts/capabilities/crons.yaml", `crons:
  - { id: tick }
`)
	writeCapFile(t, root, "contracts/features/topics.yaml", `broadcasts:
  - id: event_t
    publishers:
      - feature.pages.p.actions.notify.steps.notifying
`)
	writeCapFile(t, root, "contracts/features/pages/p.yaml", `id: feature.pages.p
actions:
  notify:
    steps:
      - { id: notifying, kind: broadcasts, broadcast: feature.topics.broadcasts.event_t }
`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - { name: request_id, description: "x" }
  - { name: rate_limit, description: "限流取 platform.access.limits" }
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
			old:  "event: cap.queues.event_q, step: cap.services.x.services.emit.steps.send",
			new:  "event: audit.x.get, step: cap.services.x.services.emit.steps.send",
			want: "must reference a queue",
		},
		{
			name: "unknown queue",
			old:  "event: cap.queues.event_q",
			new:  "event: cap.queues.ghost",
			want: "is not a declared cap.queues queue",
		},
		{
			name: "unknown cron",
			old:  "event: cap.crons.tick",
			new:  "event: cap.crons.ghost",
			want: "is not a declared cap.crons cron",
		},
		{
			name: "unknown topic",
			old:  "event: feature.topics.broadcasts.event_t",
			new:  "event: feature.topics.broadcasts.ghost",
			want: "is not a declared feature.topics.broadcasts topic",
		},
		{
			name: "unknown step",
			old:  "step: cap.services.x.services.emit.steps.send",
			new:  "step: cap.services.x.services.emit.steps.missing",
			want: "is not a declared service step or page action step",
		},
		{
			name: "queue event with non-queue step",
			old:  "step: cap.services.x.services.emit.steps.send",
			new:  "step: cap.services.x.services.emit.steps.start_tick",
			want: "want kind=queue for queue event",
		},
		{
			name: "cron event with non-cron step",
			old:  "step: cap.services.x.services.emit.steps.start_tick",
			new:  "step: cap.services.x.services.emit.steps.send",
			want: "want kind=cron_start or cron_stop for cron event",
		},
		{
			name: "event must be a string",
			old:  "event: cap.queues.event_q, step:",
			new:  "event: true, step:",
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

func TestAccessAuditCarrierFields(t *testing.T) {
	cases := []struct {
		name string
		rel  string
		body string
		want string
	}{
		{
			name: "queue carrier mismatch",
			rel:  "contracts/capabilities/services/x.yaml",
			body: `id: cap.services.x
services:
  - id: emit
    steps:
      - { id: send, kind: queue, queue: cap.queues.other }
      - { id: start_tick, kind: cron_start, cron: cap.crons.tick }
`,
			want: `carries queue "cap.queues.other", want cap.queues.event_q`,
		},
		{
			name: "cron carrier mismatch",
			rel:  "contracts/capabilities/services/x.yaml",
			body: `id: cap.services.x
services:
  - id: emit
    steps:
      - { id: send, kind: queue, queue: cap.queues.event_q }
      - { id: start_tick, kind: cron_start, cron: cap.crons.other }
`,
			want: `carries cron "cap.crons.other", want cap.crons.tick`,
		},
		{
			name: "topic event with non-broadcast step",
			rel:  "contracts/features/pages/p.yaml",
			body: `id: feature.pages.p
actions:
  notify:
    steps:
      - { id: notifying, kind: views, broadcast: feature.topics.broadcasts.event_t }
`,
			want: "want kind=broadcasts for topic event",
		},
		{
			name: "topic carrier mismatch",
			rel:  "contracts/features/pages/p.yaml",
			body: `id: feature.pages.p
actions:
  notify:
    steps:
      - { id: notifying, kind: broadcasts, broadcast: feature.topics.broadcasts.other }
`,
			want: `carries broadcast "feature.topics.broadcasts.other", want feature.topics.broadcasts.event_t`,
		},
		{
			name: "topic step is not a publisher",
			rel:  "contracts/features/topics.yaml",
			body: `broadcasts:
  - id: event_t
    publishers:
      - feature.pages.other.actions.notify.steps.notifying
`,
			want: "is not a publisher of topic feature.topics.broadcasts.event_t",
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

func TestAccessAuditUniquenessAndTableDeclaration(t *testing.T) {
	dup := strings.Replace(validAccessDoc,
		"  - { id: event_t, event: feature.topics.broadcasts.event_t, step: feature.pages.p.actions.notify.steps.notifying, table: audit_log }",
		"  - { id: event_q, event: feature.topics.broadcasts.event_t, step: feature.pages.p.actions.notify.steps.notifying, table: audit_log }", 1)
	errs := accessErrors(t, dup)
	if !strings.Contains(strings.Join(errs, "\n"), `duplicate audit id "event_q"`) {
		t.Fatalf("duplicate audit id not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")

	undeclared := strings.Replace(validAccessDoc, "step: cap.services.x.services.emit.steps.send, table: audit_log", "step: cap.services.x.services.emit.steps.send, table: missing_log", 1)
	errs = accessErrors(t, undeclared)
	if !strings.Contains(strings.Join(errs, "\n"), `audits[0].table "missing_log" is not declared in storage.tables`) {
		t.Fatalf("undeclared audit table not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-storage")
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
			old:  "used_by: [ event_q, event_t, tick ]",
			new:  "used_by: [ event_q, event_t ]",
			want: `used_by is missing audit "tick"`,
		},
		{
			name: "used_by unknown audit",
			old:  "used_by: [ event_q, event_t, tick ]",
			new:  "used_by: [ event_q, event_t, tick, ghost ]",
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

	wrongTable := strings.Replace(validAccessDoc, "  tables:\n    - table: audit_log\n      used_by: [ event_q, event_t, tick ]\n",
		"  tables:\n    - table: audit_log\n      used_by: [ event_q, event_t ]\n    - table: archive_log\n      used_by: [ tick ]\n", 1)
	errs := accessErrors(t, wrongTable)
	if !strings.Contains(strings.Join(errs, "\n"), `used_by "tick" belongs to table "audit_log"`) {
		t.Fatalf("cross-table used_by not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-storage")

	dupTable := strings.Replace(validAccessDoc, "used_by: [ event_q, event_t, tick ]", "used_by: [ event_q, event_t, tick ]\n    - table: audit_log\n      used_by: [ event_q ]", 1)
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
			old:  "optional: [ before, after ]",
			new:  "optional: [ before, event_id ]",
			want: "storage.records.optional field event_id must not duplicate required",
		},
		{
			name: "optional is forbidden",
			old:  "optional: [ before, after ]",
			new:  "optional: [ before, password ]",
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
			old:  "protocol: cap.protocols.http.x, kind: global",
			new:  "protocol: http, kind: global",
			want: "must reference a concrete protocol contract id",
		},
		{
			name: "unknown protocol contract",
			old:  "protocol: cap.protocols.http.x, kind: global",
			new:  "protocol: cap.protocols.http.ghost, kind: global",
			want: "is not a declared protocol contract",
		},
		{
			name: "unknown limit kind",
			old:  "kind: global, count: 100",
			new:  "kind: tenant, count: 100",
			want: "must be one of global/ip/account/token/session/device",
		},
		{
			name: "non-positive count",
			old:  "kind: global, count: 100",
			new:  "kind: global, count: 0",
			want: "count must be a positive integer",
		},
		{
			name: "duplicate protocol and kind",
			old:  "kind: account, count: 10",
			new:  "kind: global, count: 10",
			want: "duplicate limit for protocol cap.protocols.http.x kind global",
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
	extraAudit := strings.Replace(validAccessDoc, "table: audit_log }\n  - { id: event_t", "table: audit_log, permissions: [ ] }\n  - { id: event_t", 1)
	errs := accessErrors(t, extraAudit)
	if !strings.Contains(strings.Join(errs, "\n"), "audits[0] has unknown field permissions") {
		t.Fatalf("unknown audit field not reported: %v", errs)
	}

	extraLimit := strings.Replace(validAccessDoc, "kind: global, count: 100", "kind: global, count: 100, window_seconds: 60", 1)
	errs = accessErrors(t, extraLimit)
	if !strings.Contains(strings.Join(errs, "\n"), "limits[0] has unknown field window_seconds") {
		t.Fatalf("unknown limit field not reported: %v", errs)
	}
}
