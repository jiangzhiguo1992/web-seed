package check

import (
	"strings"
	"testing"
)

func TestAuditPolicy(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/data/storage.yaml", "supported_engines: [ postgres ]\n")
	valid := `id: platform.security.audit
event_naming: "audit.<resource>.<action>"
record:
  required: [ event_id, actor_id, action, target_type, target_id, result, request_id, occurred_at ]
  optional: [ before, after ]
storage:
  engine: postgres
  table: audit_log
  status: planned
  mode: append_only
  retention_days: 365
failure_policy: fail_closed
failure_error: platform.errors.common.COMMON_AUDIT_FAILED
redaction:
  forbidden: [ "password", "token", "authorization", "secret", "email", "phone" ]
service_events:
  - { service: cap.services.x.services.y, event: audit.x.y }
`
	writeCapFile(t, root, "contracts/platform/security/audit.yaml", valid)
	c := &Checker{root: root}
	c.checkAuditPolicy()
	if len(c.errs) != 0 {
		t.Fatalf("valid audit policy rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/security/audit.yaml", strings.Replace(valid, "engine: postgres", "engine: mysql", 1))
	c = &Checker{root: root}
	c.checkAuditPolicy()
	if !strings.Contains(strings.Join(c.errs, "\n"), "not in data.storage.supported_engines") {
		t.Fatalf("unknown engine not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "audit-policy")
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/security/audit.yaml", strings.Replace(valid, "  required: [ event_id, actor_id, action, target_type, target_id, result, request_id, occurred_at ]", "  required: [ event_id ]", 1))
	c = &Checker{root: root}
	c.checkAuditPolicy()
	if !strings.Contains(strings.Join(c.errs, "\n"), "missing actor_id") {
		t.Fatalf("missing record field not reported: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/security/audit.yaml", valid)
	c = &Checker{root: root, accessBindings: map[string]accessPolicy{"cap.services.x.services.z": {audit: true}}}
	c.checkAuditPolicy()
	if !strings.Contains(strings.Join(c.errs, "\n"), "has no service_events entry") {
		t.Fatalf("missing service event not reported: %v", c.errs)
	}
}
