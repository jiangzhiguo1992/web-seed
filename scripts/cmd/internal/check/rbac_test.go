package check

import (
	"strings"
	"testing"
)

func TestPermissionCodeShape(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/rbac.yaml", `naming:
  pattern: "<resource>_<action>"
  actions: [read, write]
permissions:
  - { id: account_read, resource: account, action: read }
  - { id: account, resource: account, action: read }
  - { id: role_manage, resource: role, action: manage }
`)
	c := &Checker{root: root}
	c.checkPermissions()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[permission-code-shape]") {
		t.Fatalf("missing rule id: %v", c.errs)
	}
	if !strings.Contains(got, "code account must be account_read") {
		t.Fatalf("code/resource/action mismatch not reported: %v", c.errs)
	}
	if !strings.Contains(got, "action manage is not in naming.actions") {
		t.Fatalf("unknown action not reported: %v", c.errs)
	}
}

func TestPermissionPatternShape(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/rbac.yaml", `naming:
  pattern: "<resource>.<action>"
  actions: [read]
permissions:
  - { id: account_read, resource: account, action: read }
`)
	c := &Checker{root: root}
	c.checkPermissions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "naming.pattern must be <resource>_<action>") {
		t.Fatalf("pattern mismatch not reported: %v", c.errs)
	}
}

func TestRBACRoles(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  security.roles:
    - { name: max_inheritance_depth, description: "x", kind: integer, default: 1, min: 0, persist: public, used_by: [ platform.security.rbac ] }
`)
	writeCapFile(t, root, "contracts/platform/security/rbac.yaml", `id: platform.security.rbac
summary: "x"
schema_version: 1
stability: draft
do_not: []
naming: { pattern: "<resource>_<action>", actions: [read] }
permissions: [ { id: account_read, resource: account, action: read, description: "x" } ]
boundaries:
  wildcard:
    allowed_for: [ platform.security.rbac.roles.admin ]
roles:
  - { id: admin, name: "x", description: "x", inherits: [], permissions: ["*"] }
  - { id: a, name: "x", description: "x", inherits: [platform.security.rbac.roles.b], permissions: [platform.security.rbac.permissions.missing] }
  - { id: b, name: "x", description: "x", inherits: [platform.security.rbac.roles.a], permissions: ["*"] }
constraints: { cycle_forbidden: true, unknown_permission_forbidden: true }
default_role: platform.security.rbac.roles.missing
`)
	c := &Checker{root: root}
	c.checkRbac()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"cycle", "unknown permission", "uses wildcard", "default_role", "[role-inheritance]", "[role-permissions]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRBACRequiresMaxDepthConfig(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/security/rbac.yaml", `id: platform.security.rbac
summary: "x"
schema_version: 1
stability: draft
do_not: []
naming: { pattern: "<resource>_<action>", actions: [read] }
permissions: [ { id: read, resource: "read", action: read, description: "x" } ]
boundaries:
  wildcard:
    allowed_for: [ platform.security.rbac.roles.admin ]
roles:
  - { id: admin, name: "x", description: "x", inherits: [], permissions: ["*"] }
  - { id: viewer, name: "x", description: "x", inherits: [], permissions: [platform.security.rbac.permissions.read] }
  - { id: op, name: "x", description: "x", inherits: [platform.security.rbac.roles.viewer], permissions: [platform.security.rbac.permissions.read] }
  - { id: lead, name: "x", description: "x", inherits: [platform.security.rbac.roles.op], permissions: [platform.security.rbac.permissions.read] }
constraints: { cycle_forbidden: true, unknown_permission_forbidden: true }
default_role: platform.security.rbac.roles.viewer
`)
	c := &Checker{root: root}
	c.checkRbac()
	if !strings.Contains(strings.Join(c.errs, "\n"), "backend.security.roles.max_inheritance_depth is required") {
		t.Fatalf("missing config param not reported: %v", c.errs)
	}

	writeCapFile(t, root, "contracts/platform/configs.yaml", `backend:
  security.roles:
    - { name: max_inheritance_depth, description: "x", kind: integer, default: 1, min: 0, persist: public, used_by: [ platform.security.rbac ] }
`)
	c = &Checker{root: root}
	c.checkRbac()
	if !strings.Contains(strings.Join(c.errs, "\n"), "inheritance depth 2 exceeds 1") {
		t.Fatalf("depth limit from configs not enforced: %v", c.errs)
	}
}
