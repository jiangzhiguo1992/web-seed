package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

const validAccessDoc = `id: platform.access
summary: "x"
schema_version: 1
stability: draft
do_not: []
audits:
  backend:
    - id: xPost
      table: data.storage.tables.postgres.webseed.audit_backend_log
      record: backend
      event: cap.queues.queues.AuditEvent
      protocol: 'cap.protocols.http.x.paths.admin.v1.x/{id}.post'
  frontend:
    - id: xFrontend
      table: data.storage.tables.postgres.webseed.audit_frontend_log
      record: frontend
      event: feature.topics.broadcasts.eventT
      action: feature.pages.p.actions.notify.steps.notifying
limits:
  - { id: xGlobal, kind: global, count: 100, window_seconds: 60, protocols: [ 'cap.protocols.http.x.paths.admin.v1.x/{id}.post', cap.protocols.http.x.paths.admin.v1.x.get, cap.protocols.http.x.paths.admin.v1.audit/report.post ] }
  - { id: xAccount, kind: account, count: 10, window_seconds: 60, protocols: [ 'cap.protocols.http.x.paths.admin.v1.x/{id}.post' ] }
auths:
  http:
    - 'cap.protocols.http.x.paths.admin.v1.x/{id}.post'
records:
  fields:
    backend:
      required:
        - event_id
        - actor_id
        - action
        - module
        - sub_module
        - target_type
        - target_id
        - result
        - request_id
        - occurred_at
        - trace_id
        - operation
        - method
        - path
        - http_status
        - duration_ms
        - client
        - auth_mode
      optional:
        - before
        - after
        - ip
        - device_id
        - count
        - actor_type
        - user_agent
        - referer
        - role
        - permissions
        - error_code
        - request_bytes
        - response_bytes
        - app
        - target_version
      forbidden:
        - "password"
        - "password_hash"
        - "token"
        - "access_token"
        - "refresh_token"
        - "authorization"
        - "authorization_header"
        - "cookie"
        - "secret"
        - "verification_code"
        - "email"
        - "phone"
        - "request_body"
        - "response_body"
        - "raw_request"
        - "raw_response"
        - "api_key"
        - "private_key"
        - "id_card"
        - "bank_card"
    frontend:
      required:
        - event_id
        - actor_id
        - action
        - module
        - sub_module
        - target_type
        - target_id
        - result
        - request_id
        - occurred_at
        - count
        - client
        - page
        - page_action
        - action_step
      optional:
        - before
        - after
        - ip
        - device_id
        - trace_id
        - trigger
        - page_route
        - app_version
        - platform
        - locale
        - timezone
        - role
        - user_agent
        - referer
        - duration_ms
        - error_code
      forbidden:
        - "password"
        - "password_hash"
        - "token"
        - "access_token"
        - "refresh_token"
        - "authorization"
        - "cookie"
        - "secret"
        - "verification_code"
        - "email"
        - "phone"
        - "local_storage"
        - "session_storage"
        - "clipboard"
        - "form_data"
        - "input_value"
        - "captcha"
        - "geolocation"
        - "password_confirmation"
        - "otp"
  tables:
    - table: data.storage.tables.postgres.webseed.audit_backend_log
      used_by: [ xPost ]
    - table: data.storage.tables.postgres.webseed.audit_frontend_log
      used_by: [ xFrontend ]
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

const accessPageDoc = `id: feature.pages.p
actions:
  notify:
    steps:
      - { id: notifying, kind: broadcasts, broadcast: feature.topics.broadcasts.eventT }
`

const accessAuditBackendColumns = `columns:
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
  - { id: trace_id, type: _types.basics.string, nullable: false }
  - { id: operation, type: _types.basics.string, nullable: false }
  - { id: method, type: _types.basics.string, nullable: false }
  - { id: path, type: _types.basics.string, nullable: false }
  - { id: http_status, type: _types.basics.integer.32, nullable: false }
  - { id: duration_ms, type: _types.basics.integer.32, nullable: false }
  - { id: client, type: _types.basics.string, nullable: false }
  - { id: auth_mode, type: _types.basics.string, nullable: false }
  - { id: actor_type, type: _types.basics.string, nullable: true }
  - { id: user_agent, type: _types.basics.string, nullable: true }
  - { id: referer, type: _types.basics.string, nullable: true }
  - { id: role, type: _types.basics.string, nullable: true }
  - { id: permissions, type: _types.basics.json, nullable: true }
  - { id: error_code, type: _types.basics.string, nullable: true }
  - { id: request_bytes, type: _types.basics.integer.32, nullable: true }
  - { id: response_bytes, type: _types.basics.integer.32, nullable: true }
  - { id: app, type: _types.basics.string, nullable: true }
  - { id: target_version, type: _types.basics.string, nullable: true }
`

const accessAuditFrontendColumns = `columns:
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
  - { id: count, type: _types.basics.integer.32, nullable: false }
  - { id: trace_id, type: _types.basics.string, nullable: true }
  - { id: page, type: _types.basics.string, nullable: false }
  - { id: page_action, type: _types.basics.string, nullable: false }
  - { id: action_step, type: _types.basics.string, nullable: false }
  - { id: trigger, type: _types.basics.string, nullable: true }
  - { id: client, type: _types.basics.string, nullable: false }
  - { id: page_route, type: _types.basics.string, nullable: true }
  - { id: app_version, type: _types.basics.string, nullable: true }
  - { id: platform, type: _types.basics.string, nullable: true }
  - { id: locale, type: _types.basics.string, nullable: true }
  - { id: timezone, type: _types.basics.string, nullable: true }
  - { id: role, type: _types.basics.string, nullable: true }
  - { id: user_agent, type: _types.basics.string, nullable: true }
  - { id: referer, type: _types.basics.string, nullable: true }
  - { id: duration_ms, type: _types.basics.integer.32, nullable: true }
  - { id: error_code, type: _types.basics.string, nullable: true }
`

func writeAccessSupport(t *testing.T, root string) {
	t.Helper()
	actualRoot := repoRoot(t)
	for _, name := range []string{"feature.pages.yaml", "feature.iframes.yaml", "feature.popups.yaml"} {
		b, err := os.ReadFile(filepath.Join(actualRoot, "contracts/_meta", name))
		if err != nil {
			t.Fatal(err)
		}
		writeCapFile(t, root, "contracts/_meta/"+name, string(b))
	}
	writeCapFile(t, root, "contracts/data/tables/audit_backend_log.yaml", "id: data.tables.audit_backend_log\ntable:\n  name: audit_backend_log\n"+accessAuditBackendColumns)
	writeCapFile(t, root, "contracts/data/tables/audit_frontend_log.yaml", "id: data.tables.audit_frontend_log\ntable:\n  name: audit_frontend_log\n"+accessAuditFrontendColumns)
	writeCapFile(t, root, "contracts/data/storage.yaml", "id: data.storage\ntables:\n  postgres:\n    webseed:\n      audit_backend_log: { table: data.tables.audit_backend_log }\n      audit_frontend_log: { table: data.tables.audit_frontend_log }\n")
	writeCapFile(t, root, "contracts/capabilities/services/audit.yaml", accessAuditSchema)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", accessXSchema)
	writeCapFile(t, root, "contracts/capabilities/queues.yaml", `queues:
  - id: AuditEvent
    payload:
      - { id: record, type: cap.services.audit.schemas.AuditEvent, required: true }
  - id: Other
    payload:
      - { id: account_id, type: _types.customs.Id, required: true }
`)
	writeCapFile(t, root, "contracts/features/topics.yaml", `broadcasts:
  - id: eventT
    payload:
      - { id: id, type: _types.customs.Id, required: true }
    publishers:
      - feature.pages.p.actions.notify.steps.notifying
`)
	writeCapFile(t, root, "contracts/features/pages/p.yaml", accessPageDoc)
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
              - { name: id, type: _types.customs.Id, description: "x", to: cap.services.x.services.post.params.id }
            body: { kind: json, type: cap.services.x.schemas.CreateXInput }
      x:
        get:
          service: cap.services.x.services.get
      audit/report:
        post:
          service: cap.services.audit.services.Report
          request:
            body: { kind: json, type: cap.services.audit.schemas.AuditReportInput }
`)
	writeCapFile(t, root, "contracts/capabilities/routes.yaml", `id: cap.routes
http:
  admin:
    v1:
      x/{id}:
        post: { auth: Bearer }
      x:
        get: { auth: None }
      audit/report:
        post: { auth: None }
`)
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - id: request_id
    description: "x"
    rules:
      - "x"
  - id: authentication
    description: "x"
    rules:
      - "x"
  - id: audits
    description: "x"
    rules:
      - "platform.access.audits cap.queues.queues.AuditEvent 成功 失败 anonymous accessLog 不影响"
  - id: permission
    description: "x"
    rules:
      - "x"
  - id: rateLimit
    description: "x"
    rules:
      - "限流取 platform.access.limits"
`)
	writeCapFile(t, root, "contracts/platform/quality.yaml", `id: platform.quality
must_test:
  - { id: audit_failure_isolated, why: "审计失败不影响业务", where: apps/api/internal/modules/audit/*_test.go, status: planned }
`)
}

func loadAccessPagesForTest(t *testing.T, root string) map[string]*pageInfo {
	t.Helper()
	out := map[string]*pageInfo{}
	for _, file := range glob(root, "contracts/features/pages/*.yaml") {
		doc, err := loadYAML(file)
		if err != nil {
			t.Fatal(err)
		}
		id := stringValue(doc["id"])
		if id != "" {
			out[id] = buildPageInfo(id, doc)
		}
	}
	return out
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
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.access")
	if err != nil {
		t.Fatal(err)
	}
	c := &Checker{root: root, valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	loaded, err := loadYAML(filepath.Join(root, "contracts/platform/access.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c.validateDoc(loaded, schema.Fields, "contracts/platform/access.yaml")
	c.loadStorageTableIndex()
	c.tableDocs = map[string]map[string]any{}
	for id, rel := range map[string]string{
		"data.tables.audit_backend_log":  "contracts/data/tables/audit_backend_log.yaml",
		"data.tables.audit_frontend_log": "contracts/data/tables/audit_frontend_log.yaml",
	} {
		doc, err := loadYAML(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		c.tableDocs[id] = doc
	}
	c.pages = loadAccessPagesForTest(t, root)
	c.httpRoutes = loadAccessHTTPRoutesForTest(t, root)
	c.checkAccess()
	return c.errs
}

func loadAccessHTTPRoutesForTest(t *testing.T, root string) map[string]httpRoutePolicy {
	t.Helper()
	doc, err := loadYAML(filepath.Join(root, "contracts/capabilities/routes.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]httpRoutePolicy{}
	paths, _ := asMap(doc["http"])
	for client, rawVersions := range paths {
		versions, _ := asMap(rawVersions)
		for version, rawPaths := range versions {
			businessPaths, _ := asMap(rawPaths)
			for business, rawMethods := range businessPaths {
				methods, _ := asMap(rawMethods)
				for method, rawPolicy := range methods {
					policy, _ := asMap(rawPolicy)
					auth, _ := policy["auth"].(string)
					out[routeEntryKey(client, version, business, method)] = httpRoutePolicy{Auth: auth}
				}
			}
		}
	}
	return out
}

func TestAccessValid(t *testing.T) {
	if errs := accessErrors(t, validAccessDoc); len(errs) != 0 {
		t.Fatalf("valid access rejected: %v", errs)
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
			old:  "event: cap.queues.queues.AuditEvent",
			new:  "event: feature.topics.broadcasts.eventT",
			want: "must reference a cap.queues.* audit sink queue",
		},
		{
			name: "unknown backend queue",
			old:  "event: cap.queues.queues.AuditEvent",
			new:  "event: cap.queues.queues.Ghost",
			want: "is not a declared cap.queues queue",
		},
		{
			name: "frontend queue event rejected",
			old:  "event: feature.topics.broadcasts.eventT",
			new:  "event: cap.queues.queues.AuditEvent",
			want: "frontend event \"cap.queues.queues.AuditEvent\" must reference a feature.topics.broadcasts.* topic",
		},
		{
			name: "unknown topic",
			old:  "event: feature.topics.broadcasts.eventT",
			new:  "event: feature.topics.broadcasts.ghost",
			want: "is not a declared feature.topics.broadcasts topic",
		},
		{
			name: "duplicate audit id",
			old:  "- id: xFrontend",
			new:  "- id: xPost",
			want: "duplicate audit id \"xPost\"",
		},
		{
			name: "service field is gone",
			old:  "      record: backend\n      event: cap.queues.queues.AuditEvent",
			new:  "      record: backend\n      service: cap.services.x.services.post\n      event: cap.queues.queues.AuditEvent",
			want: "unknown field \"service\"",
			rule: "schema.unknown-field",
		},
		{
			name: "backend table must be audit_backend_log",
			old:  "      table: data.storage.tables.postgres.webseed.audit_backend_log",
			new:  "      table: data.storage.tables.postgres.webseed.audit_frontend_log",
			want: "must be data.storage.tables.postgres.webseed.audit_backend_log for a backend audit",
		},
		{
			name: "frontend table must be audit_frontend_log",
			old:  "      table: data.storage.tables.postgres.webseed.audit_frontend_log",
			new:  "      table: data.storage.tables.postgres.webseed.audit_backend_log",
			want: "must be data.storage.tables.postgres.webseed.audit_frontend_log for a frontend audit",
		},
		{
			name: "backend protocol must be unique",
			old:  "  backend:\n    - id: xPost",
			new:  "  backend:\n    - id: xPostDup\n      table: data.storage.tables.postgres.webseed.audit_backend_log\n      record: backend\n      event: cap.queues.queues.AuditEvent\n      protocol: " + postProto + "\n    - id: xPost",
			want: "is already used by audits.backend[0]",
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

func TestAccessRemovedAuditFields(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "backend fields is gone",
			old:  "    - id: xPost\n      table: data.storage.tables.postgres.webseed.audit_backend_log",
			new:  "    - id: xPost\n      fields: { }\n      table: data.storage.tables.postgres.webseed.audit_backend_log",
			want: "unknown field \"fields\"",
		},
		{
			name: "frontend fields is gone",
			old:  "    - id: xFrontend\n      table: data.storage.tables.postgres.webseed.audit_frontend_log",
			new:  "    - id: xFrontend\n      fields: { }\n      table: data.storage.tables.postgres.webseed.audit_frontend_log",
			want: "unknown field \"fields\"",
		},
		{
			name: "frontend protocol is gone",
			old:  "      action: feature.pages.p.actions.notify.steps.notifying",
			new:  "      protocol: cap.protocols.http.audit.paths.admin.v1.audit/report.post\n      action: feature.pages.p.actions.notify.steps.notifying",
			want: "unknown field \"protocol\"",
		},
		{
			name: "frontend interval_seconds is gone",
			old:  "      action: feature.pages.p.actions.notify.steps.notifying",
			new:  "      interval_seconds: 60\n      action: feature.pages.p.actions.notify.steps.notifying",
			want: "unknown field \"interval_seconds\"",
		},
		{
			name: "frontend batch_size is gone",
			old:  "      action: feature.pages.p.actions.notify.steps.notifying",
			new:  "      batch_size: 100\n      action: feature.pages.p.actions.notify.steps.notifying",
			want: "unknown field \"batch_size\"",
		},
		{
			name: "frontend actions list field is gone",
			old:  "      action: feature.pages.p.actions.notify.steps.notifying\nlimits:",
			new:  "      actions: [ feature.pages.p.actions.notify.steps.notifying ]\n      action: feature.pages.p.actions.notify.steps.notifying\nlimits:",
			want: "unknown field \"actions\"",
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
			mustContainRule(t, errs, "schema.unknown-field")
		})
	}
}

func TestAccessFrontendActions(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "action step must be specific to step",
			old:  "action: feature.pages.p.actions.notify.steps.notifying",
			new:  "action: feature.pages.p.actions.notify",
			want: "must reference a declared feature action step",
		},
		{
			name: "unknown page",
			old:  "action: feature.pages.p.actions.notify.steps.notifying",
			new:  "action: feature.pages.ghost.actions.notify.steps.notifying",
			want: "must reference a declared feature action step",
		},
		{
			name: "unknown action",
			old:  "action: feature.pages.p.actions.notify.steps.notifying",
			new:  "action: feature.pages.p.actions.ghost.steps.notifying",
			want: "must reference a declared feature action step",
		},
		{
			name: "unknown step",
			old:  "action: feature.pages.p.actions.notify.steps.notifying",
			new:  "action: feature.pages.p.actions.notify.steps.ghost",
			want: "must reference a declared feature action step",
		},
		{
			name: "action must not be empty",
			old:  "action: feature.pages.p.actions.notify.steps.notifying",
			new:  `action: ""`,
			want: "frontend action must be a page action step ID",
		},
		{
			name: "action must be a string, not a list",
			old:  "action: feature.pages.p.actions.notify.steps.notifying",
			new:  "action: [ feature.pages.p.actions.notify.steps.notifying ]",
			want: "audits.frontend[0].action must be a string",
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
			mustContainRule(t, errs, "access-audit")
		})
	}

	notBroadcast := `id: feature.pages.p
actions:
  notify:
    steps:
      - { id: notifying, kind: views, views: { kind: close_self } }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/features/pages/p.yaml", notBroadcast)
	if !strings.Contains(strings.Join(errs, "\n"), "must be a broadcasts step for feature.topics.broadcasts.eventT") {
		t.Fatalf("non-broadcast action not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")

	wrongTopic := `id: feature.pages.p
actions:
  notify:
    steps:
      - { id: notifying, kind: broadcasts, broadcast: feature.topics.broadcasts.other_t }
`
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/features/pages/p.yaml", wrongTopic)
	if !strings.Contains(strings.Join(errs, "\n"), "must be a broadcasts step for feature.topics.broadcasts.eventT") {
		t.Fatalf("wrong-topic action not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")
}

func TestAccessFrontendActionUnique(t *testing.T) {
	frontendBlock := `  frontend:
    - id: xFrontend
      table: data.storage.tables.postgres.webseed.audit_frontend_log
      record: frontend
      event: feature.topics.broadcasts.eventT
      action: feature.pages.p.actions.notify.steps.notifying
`
	doc := strings.Replace(validAccessDoc, frontendBlock, frontendBlock+`    - id: xFrontendDup
      table: data.storage.tables.postgres.webseed.audit_frontend_log
      record: frontend
      event: feature.topics.broadcasts.eventT
      action: feature.pages.p.actions.notify.steps.notifying
`, 1)
	doc = strings.Replace(doc, "      used_by: [ xFrontend ]", "      used_by: [ xFrontend, xFrontendDup ]", 1)
	errs := accessErrors(t, doc)
	if !strings.Contains(strings.Join(errs, "\n"), "is already used by audits.frontend[0]") {
		t.Fatalf("duplicate frontend action not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")
}

func TestAccessAuditSinkQueue(t *testing.T) {
	queues := `queues:
  - id: AuditEvent
    payload:
      - { id: record, type: cap.services.x.schemas.CreateXInput, required: true }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/queues.yaml", queues)
	if !strings.Contains(strings.Join(errs, "\n"), "is not an audit sink: payload must carry record: cap.services.audit.schemas.AuditEvent") {
		t.Fatalf("non-sink queue not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit")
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
              - { name: id, type: _types.customs.Id, description: "x", to: cap.services.x.services.post.params.id }
            body: { kind: json, type: cap.services.x.schemas.CreateXInput }
        put:
          service: cap.services.x.services.put
      x:
        get:
          service: cap.services.x.services.get
      audit/report:
        post:
          service: cap.services.audit.services.Report
          request:
            body: { kind: json, type: cap.services.audit.schemas.AuditReportInput }
`
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/protocols/http/x.yaml", protocol)
	if !strings.Contains(strings.Join(errs, "\n"), "PUT HTTP operation cap.protocols.http.x.paths.admin.v1.x/{id}.put service cap.services.x.services.put has no audits.backend coverage") {
		t.Fatalf("uncovered write operation not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-coverage")

	notReport := strings.Replace(protocol, "service: cap.services.audit.services.Report", "service: cap.services.x.services.get", 1)
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/protocols/http/x.yaml", notReport)
	if !strings.Contains(strings.Join(errs, "\n"), "HTTP operation cap.protocols.http.x.paths.admin.v1.audit/report.post service cap.services.x.services.get has no audits.backend coverage") {
		t.Fatalf("audit report service exemption must be service-bound: %v", errs)
	}
	mustContainRule(t, errs, "access-coverage")

	reportPut := strings.Replace(protocol, "      audit/report:\n        post:\n", "      audit/report:\n        put:\n", 1)
	errs = accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/protocols/http/x.yaml", reportPut)
	if !strings.Contains(strings.Join(errs, "\n"), "HTTP operation cap.protocols.http.x.paths.admin.v1.audit/report.put service cap.services.audit.services.Report has no audits.backend coverage") {
		t.Fatalf("audit report service exemption must be POST-only: %v", errs)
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
			name: "used_by missing backend audit",
			old:  "    - table: data.storage.tables.postgres.webseed.audit_backend_log\n      used_by: [ xPost ]",
			new:  "    - table: data.storage.tables.postgres.webseed.audit_backend_log\n      used_by: [ ]",
			want: "used_by is missing audit \"xPost\"",
		},
		{
			name: "used_by missing frontend audit",
			old:  "    - table: data.storage.tables.postgres.webseed.audit_frontend_log\n      used_by: [ xFrontend ]",
			new:  "    - table: data.storage.tables.postgres.webseed.audit_frontend_log\n      used_by: [ ]",
			want: "used_by is missing audit \"xFrontend\"",
		},
		{
			name: "used_by ghost",
			old:  "      used_by: [ xPost ]",
			new:  "      used_by: [ xPost, ghost ]",
			want: "used_by \"ghost\" is not an audit id",
		},
		{
			name: "undeclared audit table",
			old:  "      table: data.storage.tables.postgres.webseed.audit_backend_log",
			new:  "      table: missing_log",
			want: "table \"missing_log\" is not declared in records.tables",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(validAccessDoc, tc.old) {
				t.Fatalf("fixture anchor missing: %q", tc.old)
			}
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			mustContainRule(t, errs, "access-audit-storage")
		})
	}
}

func TestAccessStorageColumnConsistency(t *testing.T) {
	for _, tc := range []struct {
		side    string
		table   string
		columns string
	}{
		{"backend", "audit_backend_log", accessAuditBackendColumns},
		{"frontend", "audit_frontend_log", accessAuditFrontendColumns},
	} {
		t.Run(tc.side, func(t *testing.T) {
			table := "id: data.tables." + tc.table + "\ntable:\n  name: " + tc.table + "\n" + strings.Replace(tc.columns, "id: occurred_at, type: _types.basics.timestamp.long, nullable: false", "id: occurred_at, type: _types.basics.timestamp.long, nullable: true", 1)
			errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/data/tables/"+tc.table+".yaml", table)
			want := "records.fields." + tc.side + ".required field occurred_at must map to a non-null column of " + map[string]string{"backend": "data.storage.tables.postgres.webseed.audit_backend_log", "frontend": "data.storage.tables.postgres.webseed.audit_frontend_log"}[tc.side]
			if !strings.Contains(strings.Join(errs, "\n"), want) {
				t.Fatalf("non-null required column not enforced: %v", errs)
			}
			mustContainRule(t, errs, "access-audit-storage")
		})
	}
}

func TestAccessStorageColumnsAreSideSpecific(t *testing.T) {
	// backend 的 required 字段只对照后端审计表，不得被当成前端审计表的列。
	table := "id: data.tables.audit_backend_log\ntable:\n  name: audit_backend_log\n" + strings.Replace(accessAuditBackendColumns, "  - { id: operation, type: _types.basics.string, nullable: false }\n", "", 1)
	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/data/tables/audit_backend_log.yaml", table)
	if !strings.Contains(strings.Join(errs, "\n"), "records.fields.backend.required field operation is not a column of data.storage.tables.postgres.webseed.audit_backend_log") {
		t.Fatalf("backend column check missing: %v", errs)
	}
	// frontend 的 required 字段缺失应报在 frontend 组，而不是 backend 组。
	errs = accessErrors(t, strings.Replace(validAccessDoc, "        - page\n        - page_action\n", "        - page_action\n", 1))
	if !strings.Contains(strings.Join(errs, "\n"), "records.fields.frontend.required is missing page") {
		t.Fatalf("frontend required field not checked: %v", errs)
	}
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
			old:  "        - actor_type\n",
			new:  "        - password\n        - actor_type\n",
			want: "records.fields.backend.optional field password must not be forbidden",
		},
		{
			name: "required is forbidden",
			old:  "        - auth_mode\n      optional:",
			new:  "        - auth_mode\n        - token\n      optional:",
			want: "records.fields.backend.required field token must not be forbidden",
		},
		{
			name: "missing module backend required field",
			old:  "        - action\n        - module\n        - sub_module\n        - target_type\n        - target_id\n        - result\n        - request_id\n        - occurred_at\n        - trace_id\n",
			new:  "        - action\n        - sub_module\n        - target_type\n        - target_id\n        - result\n        - request_id\n        - occurred_at\n        - trace_id\n",
			want: "records.fields.backend.required is missing module",
		},
		{
			name: "missing forbidden frontend field",
			old:  "      forbidden:\n        - \"password\"\n        - \"password_hash\"\n        - \"token\"\n        - \"access_token\"\n        - \"refresh_token\"\n        - \"authorization\"\n        - \"cookie\"\n        - \"secret\"\n        - \"verification_code\"\n        - \"email\"\n        - \"phone\"\n        - \"local_storage\"\n",
			new:  "      forbidden:\n        - \"password_hash\"\n        - \"token\"\n        - \"access_token\"\n        - \"refresh_token\"\n        - \"authorization\"\n        - \"cookie\"\n        - \"secret\"\n        - \"verification_code\"\n        - \"email\"\n        - \"phone\"\n        - \"local_storage\"\n",
			want: "records.fields.frontend.forbidden must include password",
		},
		{
			name: "missing table column coverage",
			old:  "        - page_route\n",
			new:  "",
			want: "records.fields.frontend is missing column page_route",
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
		rule string
	}{
		{
			name: "protocol type instead of operation id",
			old:  allOps,
			new:  "protocols: [ http ]",
			want: "does not match",
			rule: "schema.pattern",
		},
		{
			name: "protocol file contract instead of operation id",
			old:  allOps,
			new:  "protocols: [ cap.protocols.http.x ]",
			want: "does not match",
			rule: "schema.pattern",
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
			want: "0 items < min_items 1",
			rule: "schema.range",
		},
		{
			name: "duplicate operation inside one limits item",
			old:  allOps,
			new:  "protocols: [ 'cap.protocols.http.x.paths.admin.v1.x/{id}.post', 'cap.protocols.http.x.paths.admin.v1.x/{id}.post' ]",
			want: `duplicate "cap.protocols.http.x.paths.admin.v1.x/{id}.post"`,
			rule: "schema.unique",
		},
		{
			name: "duplicate limit id",
			old:  "id: xAccount",
			new:  "id: xGlobal",
			want: `duplicate "xGlobal"`,
			rule: "schema.unique",
		},
		{
			name: "duplicate operation and kind across items",
			old:  "id: xAccount, kind: account",
			new:  "id: xAccount, kind: global",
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
			want: "not in enum",
			rule: "schema.enum",
		},
		{
			name: "missing window_seconds",
			old:  ", window_seconds: 60",
			new:  "",
			want: `missing required field "window_seconds"`,
			rule: "schema.required",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := accessErrors(t, strings.Replace(validAccessDoc, tc.old, tc.new, 1))
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("missing %q in: %v", tc.want, errs)
			}
			rule := tc.rule
			if rule == "" {
				rule = "access-limit"
			}
			mustContainRule(t, errs, rule)
		})
	}
	for _, kind := range []string{"token", "session"} {
		t.Run("removed limit kind "+kind, func(t *testing.T) {
			errs := accessErrors(t, strings.Replace(validAccessDoc, "kind: global", "kind: "+kind, 1))
			if !strings.Contains(strings.Join(errs, "\n"), "not in enum") {
				t.Fatalf("removed kind %s accepted: %v", kind, errs)
			}
			mustContainRule(t, errs, "schema.enum")
		})
	}
}

func TestAccessLimitsAllowUnboundedCountAndWindow(t *testing.T) {
	doc := strings.Replace(validAccessDoc, "count: 100, window_seconds: 60", "count: 0, window_seconds: -5", 1)
	if errs := accessErrors(t, doc); len(errs) != 0 {
		t.Fatalf("zero count and negative window must be allowed: %v", errs)
	}
}

func TestAccessRateLimitPolicy(t *testing.T) {
	noMiddleware := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - id: request_id
    description: "x"
    rules:
      - "x"
`)
	if !strings.Contains(strings.Join(noMiddleware, "\n"), "limits require a rateLimit item") {
		t.Fatalf("missing rateLimit middleware not reported: %v", noMiddleware)
	}
	mustContainRule(t, noMiddleware, "access-rate-limit-policy")

	noReference := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - id: rateLimit
    description: "x"
    rules:
      - "滑动窗口限流"
`)
	if !strings.Contains(strings.Join(noReference, "\n"), "rateLimit.rules must reference platform.access.limits") {
		t.Fatalf("missing limits reference not reported: %v", noReference)
	}
	mustContainRule(t, noReference, "access-rate-limit-policy")
}

func TestAccessAuditPolicy(t *testing.T) {
	noAudits := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - id: authentication
    description: "x"
    rules:
      - "x"
  - id: permission
    description: "x"
    rules:
      - "x"
  - id: rateLimit
    description: "x"
    rules:
      - "platform.access.limits"
`)
	if !strings.Contains(strings.Join(noAudits, "\n"), "audits middleware is missing") {
		t.Fatalf("missing audits middleware not reported: %v", noAudits)
	}
	mustContainRule(t, noAudits, "access-audit-policy")

	wrongOrder := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - id: audits
    description: "x"
    rules:
      - "platform.access.audits cap.queues.queues.AuditEvent 成功 失败 anonymous accessLog 不影响"
  - id: authentication
    description: "x"
    rules:
      - "x"
  - id: permission
    description: "x"
    rules:
      - "x"
  - id: rateLimit
    description: "x"
    rules:
      - "platform.access.limits"
`)
	if !strings.Contains(strings.Join(wrongOrder, "\n"), "audits middleware must run after authentication") {
		t.Fatalf("audits order not enforced: %v", wrongOrder)
	}
	mustContainRule(t, wrongOrder, "access-audit-policy")

	missingToken := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/protocol/http/middleware.yaml", `id: platform.protocol.http.middleware
chain:
  - id: authentication
    description: "x"
    rules:
      - "x"
  - id: audits
    description: "x"
    rules:
      - "x"
  - id: permission
    description: "x"
    rules:
      - "x"
  - id: rateLimit
    description: "x"
    rules:
      - "platform.access.limits"
`)
	if !strings.Contains(strings.Join(missingToken, "\n"), `audits middleware rules must contain "platform.access.audits"`) {
		t.Fatalf("audits description tokens not enforced: %v", missingToken)
	}
	mustContainRule(t, missingToken, "access-audit-policy")

	errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/platform/quality.yaml", `id: platform.quality
must_test:
  - { id: other_test, why: "x", where: x, status: planned }
`)
	if !strings.Contains(strings.Join(errs, "\n"), "missing audit_failure_isolated negative acceptance") {
		t.Fatalf("missing audit failure quality test not reported: %v", errs)
	}
	mustContainRule(t, errs, "access-audit-policy")
}

func TestAccessUnknownFields(t *testing.T) {
	extraAudit := strings.Replace(validAccessDoc, "      table: data.storage.tables.postgres.webseed.audit_backend_log\n      record: backend", "      table: data.storage.tables.postgres.webseed.audit_backend_log\n      permissions: [ ]\n      record: backend", 1)
	errs := accessErrors(t, extraAudit)
	if !strings.Contains(strings.Join(errs, "\n"), "unknown field \"permissions\"") {
		t.Fatalf("unknown audit field not reported: %v", errs)
	}

	extraLimit := strings.Replace(validAccessDoc, "count: 100", "count: 100, burst: 10", 1)
	errs = accessErrors(t, extraLimit)
	if !strings.Contains(strings.Join(errs, "\n"), "unknown field \"burst\"") {
		t.Fatalf("unknown limit field not reported: %v", errs)
	}
}

func TestAccessAuditRecordReference(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "backend record must be backend",
			old:  "      record: backend\n      event: cap.queues.queues.AuditEvent",
			new:  "      record: frontend\n      event: cap.queues.queues.AuditEvent",
			want: `audits.backend[0].record "frontend" must reference records.fields.backend`,
		},
		{
			name: "frontend record must be frontend",
			old:  "      record: frontend\n      event: feature.topics.broadcasts.eventT",
			new:  "      record: backend\n      event: feature.topics.broadcasts.eventT",
			want: `audits.frontend[0].record "backend" must reference records.fields.frontend`,
		},
		{
			name: "record is required",
			old:  "      record: backend\n",
			new:  "",
			want: `audits.backend[0].record "" must reference records.fields.backend`,
		},
		{
			name: "unknown backend record cannot masquerade as records.fields item",
			old:  "      record: backend\n",
			new:  "      record: backend_extra\n",
			want: `audits.backend[0].record "backend_extra" must reference records.fields.backend`,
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
			mustContainRule(t, errs, "access-audit")
		})
	}
}

func TestAccessAuths(t *testing.T) {
	const bearer = "'cap.protocols.http.x.paths.admin.v1.x/{id}.post'"
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "missing bearer operation",
			old:  "  http:\n    - " + bearer,
			new:  "  http: [ ]",
			want: "cap.routes.http auth=Bearer operation cap.protocols.http.x.paths.admin.v1.x/{id}.post is missing from auths.http",
		},
		{
			name: "auth None operation must not be listed",
			old:  "  http:\n    - " + bearer,
			new:  "  http:\n    - " + bearer + "\n    - cap.protocols.http.x.paths.admin.v1.x.get",
			want: `is listed in auths.http but cap.routes.http auth="None"`,
		},
		{
			name: "unknown operation cannot be listed",
			old:  "  http:\n    - " + bearer,
			new:  "  http:\n    - " + bearer + "\n    - cap.protocols.http.x.paths.admin.v1.ghost.get",
			want: "is not a declared HTTP operation",
		},
		{
			name: "duplicate operation",
			old:  "  http:\n    - " + bearer,
			new:  "  http:\n    - " + bearer + "\n    - " + bearer,
			want: "duplicate auths.http operation cap.protocols.http.x.paths.admin.v1.x/{id}.post",
		},
		{
			name: "invalid protocol prefix",
			old:  "  http:\n    - " + bearer,
			new:  "  http:\n    - rpc.protocols.http.x.paths.admin.v1.x.post",
			want: "must be a declared HTTP operation id",
		},
		{
			name: "unsupported protocol key",
			old:  "auths:\n  http:",
			new:  "auths:\n  rpc:\n    - cap.protocols.http.x.paths.admin.v1.x.get\n  http:",
			want: "auths.rpc has no implemented route auth source",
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
			mustContainRule(t, errs, "access-auth")
		})
	}

	t.Run("route Bearer drift must report missing", func(t *testing.T) {
		route := `id: cap.routes
http:
  admin:
    v1:
      x/{id}:
        post: { auth: Bearer }
      x:
        get: { auth: Bearer }
      audit/report:
        post: { auth: None }
`
		errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/routes.yaml", route)
		if !strings.Contains(strings.Join(errs, "\n"), "cap.routes.http auth=Bearer operation cap.protocols.http.x.paths.admin.v1.x.get is missing from auths.http") {
			t.Fatalf("route Bearer drift not reported: %v", errs)
		}
		mustContainRule(t, errs, "access-auth")
	})

	t.Run("route None drift must report listed operation", func(t *testing.T) {
		route := `id: cap.routes
http:
  admin:
    v1:
      x/{id}:
        post: { auth: None }
      x:
        get: { auth: None }
      audit/report:
        post: { auth: None }
`
		errs := accessErrorsWithSupport(t, validAccessDoc, "contracts/capabilities/routes.yaml", route)
		if !strings.Contains(strings.Join(errs, "\n"), `is listed in auths.http but cap.routes.http auth="None"`) {
			t.Fatalf("route None drift not reported: %v", errs)
		}
		mustContainRule(t, errs, "access-auth")
	})
}

func TestAccessAuthsMetaDeclaresExplicitHTTP(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.access")
	if err != nil {
		t.Fatal(err)
	}
	auths, ok := contractspec.FindField(schema.Fields, "auths")
	if !ok {
		t.Fatal("platform.access auths missing")
	}
	if normalizeTypeExpr(auths.Type) != "object" {
		t.Fatalf("auths type = %q, want object with explicit fields", auths.Type)
	}
	if len(auths.KeyPatterns) != 0 {
		t.Fatalf("auths must not be a free-form map: key_patterns=%v", auths.KeyPatterns)
	}
	http, ok := contractspec.FindField(auths.Fields, "http")
	if !ok || !http.Required {
		t.Fatalf("auths.http must be an explicit required field: %+v", http)
	}
	if !strings.HasPrefix(http.Pattern, "^cap\\.protocols\\.http\\.") {
		t.Fatalf("auths.http item pattern = %q, want cap.protocols.http prefix", http.Pattern)
	}
}

func TestAccessTableMustUseFullStorageID(t *testing.T) {
	doc := strings.ReplaceAll(validAccessDoc, "data.storage.tables.postgres.webseed.audit_backend_log", "audit_backend_log")
	errs := accessErrors(t, doc)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "[schema.pattern]") || !strings.Contains(got, `"audit_backend_log" does not match ^data\.storage\.tables\.`) {
		t.Fatalf("short access table reference must be rejected, got: %v", errs)
	}
}
