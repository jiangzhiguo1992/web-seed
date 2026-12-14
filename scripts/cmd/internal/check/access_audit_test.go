package check

import (
	"path/filepath"
	"strings"
	"testing"
)

const validAccessAuditDoc = `id: platform.security.access_audit
summary: "x"
schema_version: 1
stability: draft
do_not: []
bindings:
  - { target: cap.services.x.services.get, event: audit.x.get, rate_limit: platform.configs.backend.security.rate_limit.small }
event_naming: "audit.<resource>.<action>"
record:
  required: [ event_id, actor_id, action, target_type, target_id, result, request_id, occurred_at ]
  optional: [ before, after ]
storage: { engine: postgres, table: audit_log, status: planned, mode: append_only }
failure_policy: fail_closed
failure_error: platform.errors.base.COMMON_AUDIT_FAILED
redaction:
  forbidden: [ "password", "token", "authorization", "secret", "email", "phone" ]
`

func writeAccessAuditSupport(t *testing.T, root string) {
	t.Helper()
	writeCapFile(t, root, "contracts/data/storage.yaml", "supported_engines: [ postgres ]\n")
	for _, name := range []string{"request.yaml", "response.yaml", "middleware.yaml"} {
		writeCapFile(t, root, "contracts/platform/protocol/http/"+name, string(mustRead(t, filepath.Join("..", "..", "..", "..", "contracts/platform/protocol/http", name))))
	}
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  security.rate_limit.small:
    - { name: requests, kind: integer, default: 1, description: "x", used_by: [ platform.security.access_audit ] , persist: public }
    - { name: window_seconds, kind: integer, default: 60, description: "x", used_by: [ platform.security.access_audit ] , persist: public }
`)
}

func TestAccessAuditValid(t *testing.T) {
	root := t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", validAccessAuditDoc)
	c := &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true})
	if len(c.errs) != 0 {
		t.Fatalf("valid access_audit rejected: %v", c.errs)
	}
	policy := c.accessBindings["cap.services.x.services.get"]
	if !policy.audit || !policy.rateLimited {
		t.Fatalf("bindings not recorded: %+v", policy)
	}
}

func TestAccessAuditPolicyRules(t *testing.T) {
	root := t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", strings.Replace(validAccessAuditDoc, "event_naming: \"audit.<resource>.<action>\"", "event_naming: \"audit.event\"", 1))
	c := &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "event_naming must contain <resource>") {
		t.Fatalf("missing event_naming token not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "audit-policy")

	root = t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", strings.Replace(validAccessAuditDoc, "engine: postgres", "engine: mysql", 1))
	c = &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "not in data.storage.supported_engines") {
		t.Fatalf("unknown engine not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "audit-policy")

	root = t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", strings.Replace(validAccessAuditDoc, "  required: [ event_id, actor_id, action, target_type, target_id, result, request_id, occurred_at ]", "  required: [ event_id ]", 1))
	c = &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "missing actor_id") {
		t.Fatalf("missing record field not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "audit-policy")

	root = t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", strings.Replace(validAccessAuditDoc, "failure_error: platform.errors.base.COMMON_AUDIT_FAILED", "failure_error: platform.errors.base.COMMON_INTERNAL", 1))
	c = &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "fail_closed must map to COMMON_AUDIT_FAILED") {
		t.Fatalf("bad failure error not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "audit-policy")
}

func TestAccessAuditRateLimitPolicy(t *testing.T) {
	root := t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/protocol/http/middleware.yaml", "id: platform.http.middleware\nchain:\n  - { name: request_id }\n")
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", validAccessAuditDoc)
	c := &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true})
	mustContainRule(t, c.errs, "access-rate-limit-policy")
}

func TestAccessAuditRateLimitProfileMissing(t *testing.T) {
	root := t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/configs.yaml", "backend: { }\n")
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", validAccessAuditDoc)
	c := &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true})
	mustContainRule(t, c.errs, "access-rate-limit-profile")
}

func TestAccessAuditBindings(t *testing.T) {
	root := t.TempDir()
	writeAccessAuditSupport(t, root)
	rel := "contracts/platform/security/access_audit.yaml"
	writeCapFile(t, root, rel, `id: platform.security.access_audit
summary: "x"
schema_version: 1
stability: draft
do_not: []
bindings:
  - { target: cap.services.x.services.get, permissions: [platform.security.rbac.permissions.missing] }
  - { target: cap.services.x.services.create, event: true, rate_limt: { requests: 1, window_seconds: 1 } }
  - { target: cap.services.x.services.missing, event: audit.x.missing }
event_naming: "audit.<resource>.<action>"
record:
  required: [ event_id, actor_id, action, target_type, target_id, result, request_id, occurred_at ]
storage: { engine: postgres, table: audit_log, status: planned, mode: append_only }
failure_policy: fail_closed
failure_error: platform.errors.base.COMMON_AUDIT_FAILED
redaction:
  forbidden: [ "password", "token", "authorization", "secret", "email", "phone" ]
`)
	c := &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true, "cap.services.x.services.create": true})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown field permissions",
		"must declare event or rate_limit",
		"is not a service item",
		"unknown field rate_limt",
		"event must be a string",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestAccessAuditDuplicateEvent(t *testing.T) {
	root := t.TempDir()
	writeAccessAuditSupport(t, root)
	writeCapFile(t, root, "contracts/platform/security/access_audit.yaml", strings.Replace(validAccessAuditDoc, "bindings:\n  - { target: cap.services.x.services.get, event: audit.x.get, rate_limit: platform.configs.backend.security.rate_limit.small }", "bindings:\n  - { target: cap.services.x.services.get, event: audit.x.get }\n  - { target: cap.services.x.services.list, event: audit.x.get }", 1))
	c := &Checker{root: root}
	c.checkAccessAudit(map[string]bool{"cap.services.x.services.get": true, "cap.services.x.services.list": true})
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate audit event audit.x.get") {
		t.Fatalf("duplicate event not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "audit-policy")
}
