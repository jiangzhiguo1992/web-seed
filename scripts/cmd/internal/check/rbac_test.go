package check

import (
	"strings"
	"testing"
)

const rbacBaseDoc = `id: plug.rbac
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
permissions:
  - { id: xCreate, resource: x, action: create, description: "x", used_count: 1 }
  - { id: xRead, resource: x, action: read, description: "x", used_count: 1 }
  - { id: xUpdate, resource: x, action: update, description: "x", used_count: 2 }
  - { id: xDelete, resource: x, action: delete, description: "x", used_count: 1 }
requirements:
  flows:
    - { operation: view.flows.x.operations.a.steps.p, permissions: [ plug.rbac.permissions.xCreate ] }
    - { operation: view.flows.x.operations.a.steps.q, permissions: [ plug.rbac.permissions.xDelete ] }
  protocols:
    - { protocol: 'biz.protocols.http.x.paths.admin.v1.x.post', permissions: [ plug.rbac.permissions.xUpdate ] }
  services:
    - { service: biz.services.x.services.s.steps.p, permissions: [ plug.rbac.permissions.xRead ] }
    - { service: biz.services.x.services.s.steps.q, permissions: [ plug.rbac.permissions.xUpdate ] }
`

const rbacFlowCarriers = `id: view.flows.x
operations:
  - id: a
    steps:
      - { id: p, kind: frontend, permissions: [ plug.rbac.permissions.xCreate ] }
      - { id: q, kind: frontend, permissions: [ plug.rbac.permissions.xDelete ] }
`

const rbacServiceCarriers = `id: biz.services.x
services:
  - id: s
    steps:
      - { id: p, kind: query, permissions: [ plug.rbac.permissions.xRead ] }
      - { id: q, kind: logic, permissions: [ plug.rbac.permissions.xUpdate ] }
`

func writeRbacFixture(t *testing.T, root, doc string) {
	t.Helper()
	writeFixtureFile(t, root, "contracts/plug/rbac.yaml", doc)
	writeFixtureFile(t, root, "contracts/view/flows/x.yaml", rbacFlowCarriers)
	writeFixtureFile(t, root, "contracts/biz/services/x.yaml", rbacServiceCarriers)
}

func newRbacChecker(t *testing.T, doc string) *Checker {
	t.Helper()
	root := t.TempDir()
	writeRbacFixture(t, root, doc)
	c := &Checker{root: root}
	op := "biz.protocols.http.x.paths.admin.v1.x.post"
	c.httpOps = map[string]httpOpInfo{op: {Method: "post"}}
	c.httpRoutes = map[string]httpRoutePolicy{routeEntryKey("admin", "v1", "x", "post"): {Auth: "Bearer", Permissions: []string{"plug.rbac.permissions.xUpdate"}}}
	return c
}

func TestRBACPermissionCodeShape(t *testing.T) {
	body := strings.Replace(rbacBaseDoc, "id: xRead, resource: x, action: read", "id: xread, resource: x, action: read", 1)
	body = strings.Replace(body, "id: xUpdate, resource: x, action: update", "id: yWrite, resource: y, action: write", 1)
	c := newRbacChecker(t, body)
	c.checkRbac()
	mustContainRule(t, c.errs, "permission-code-shape")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "code xread must be xRead") {
		t.Fatalf("code/resource/action mismatch not reported: %v", c.errs)
	}
	if !strings.Contains(got, "action write is not in create/read/update/delete") {
		t.Fatalf("unknown action not reported: %v", c.errs)
	}
}

func TestRBACPermissionCatalog(t *testing.T) {
	body := strings.Replace(rbacBaseDoc,
		"permissions: [ plug.rbac.permissions.xUpdate ] }\n  services:",
		"permissions: [ plug.rbac.permissions.missing ] }\n  services:", 1)
	body = strings.Replace(body,
		"    - { operation: view.flows.x.operations.a.steps.q, permissions: [ plug.rbac.permissions.xDelete ] }\n", "", 1)
	c := newRbacChecker(t, body)
	c.checkRbac()
	mustContainRule(t, c.errs, "permission-catalog")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "unknown permission plug.rbac.permissions.missing") {
		t.Fatalf("unknown requirement permission not reported: %v", c.errs)
	}
	if !strings.Contains(got, "permission plug.rbac.permissions.xDelete is not referenced") {
		t.Fatalf("unused permission not reported: %v", c.errs)
	}
}

func TestRBACPermissionUsedCount(t *testing.T) {
	c := newRbacChecker(t, rbacBaseDoc)
	c.checkRbac()
	if len(c.errs) != 0 {
		t.Fatalf("valid permission used_count rejected: %v", c.errs)
	}

	body := strings.Replace(rbacBaseDoc,
		`id: xCreate, resource: x, action: create, description: "x", used_count: 1`,
		`id: xCreate, resource: x, action: create, description: "x", used_count: 2`, 1)
	c = newRbacChecker(t, body)
	c.checkRbac()
	mustContainRule(t, c.errs, "permission-used-count")
	if !strings.Contains(strings.Join(c.errs, "\n"), "used_count must be 1, got 2") {
		t.Fatalf("wrong permission used_count not reported: %v", c.errs)
	}
}

func TestRBACEmptyPermissionsAllowed(t *testing.T) {
	body := `id: plug.rbac
summary: "x"
do_not: [ "x" ]
permissions: [ ]
requirements:
  flows: [ ]
  protocols: [ ]
  services: [ ]
`
	c := newRbacChecker(t, body)
	c.checkRbac()
	if len(c.errs) != 0 {
		t.Fatalf("empty permissions catalog rejected: %v", c.errs)
	}
}

func TestRBACRequirementSyncActionsAndServices(t *testing.T) {
	c := newRbacChecker(t, rbacBaseDoc)
	c.checkRbacRequirements()
	if len(c.errs) != 0 {
		t.Fatalf("valid requirements rejected: %v", c.errs)
	}

	t.Run("missing action carrier", func(t *testing.T) {
		c := newRbacChecker(t, rbacBaseDoc)
		c.checkRbacRequirements()
		// remove the page carrier by making the requirement target unbacked
		writeFixtureFile(t, c.root, "contracts/view/flows/x.yaml", strings.Replace(rbacFlowCarriers,
			"id: q, kind: frontend, permissions: [ plug.rbac.permissions.xDelete ]", "id: other, kind: frontend", 1))
		c.errs = nil
		c.checkRbacRequirements()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "has no matching view.flows permission step") {
			t.Fatalf("missing action carrier not reported: %v", c.errs)
		}
	})

	t.Run("unlisted carrier and permission drift", func(t *testing.T) {
		c := newRbacChecker(t, rbacBaseDoc)
		writeFixtureFile(t, c.root, "contracts/biz/services/x.yaml", strings.Replace(rbacServiceCarriers,
			"permissions: [ plug.rbac.permissions.xRead ]", "permissions: [ plug.rbac.permissions.xCreate ]", 1))
		c.errs = nil
		c.checkRbacRequirements()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "differ from biz.services permission step permissions") {
			t.Fatalf("service permission drift not reported: %v", c.errs)
		}
	})

	t.Run("missing requirement entry", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc,
			"    - { operation: view.flows.x.operations.a.steps.q, permissions: [ plug.rbac.permissions.xDelete ] }\n", "", 1)
		c := newRbacChecker(t, body)
		c.checkRbacRequirements()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "are not listed in requirements.flows") {
			t.Fatalf("unlisted action step not reported: %v", c.errs)
		}
	})
}

func TestRBACRequirementSyncProtocols(t *testing.T) {
	c := newRbacChecker(t, rbacBaseDoc)
	c.checkRbacRequirements()
	if len(c.errs) != 0 {
		t.Fatalf("valid protocol requirements rejected: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "post")] = httpRoutePolicy{Auth: "Bearer", Permissions: []string{"plug.rbac.permissions.xRead"}}
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "differ from route_policy.permissions") {
		t.Fatalf("protocol permission drift not reported: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "post")] = httpRoutePolicy{Auth: "None", Permissions: []string{"plug.rbac.permissions.xUpdate"}}
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires auth=Bearer") {
		t.Fatalf("public protocol requirement not reported: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	c.httpOps["biz.protocols.http.x.paths.admin.v1.x.missing"] = httpOpInfo{Method: "post"}
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "missing")] = httpRoutePolicy{Auth: "Bearer", Permissions: []string{"plug.rbac.permissions.xUpdate"}}
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not listed in requirements.protocols") {
		t.Fatalf("unlisted route permissions not reported: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	delete(c.httpRoutes, routeEntryKey("admin", "v1", "x", "post"))
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "has no biz.routes.http policy") {
		t.Fatalf("dangling protocol requirement not reported: %v", c.errs)
	}

}

func TestRBACBearerOperationWithoutPermissionsIsAllowed(t *testing.T) {
	c := newRbacChecker(t, rbacBaseDoc)
	c.httpOps["biz.protocols.http.x.paths.admin.v1.x.delete"] = httpOpInfo{Method: "delete"}
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "delete")] = httpRoutePolicy{Auth: "Bearer"}
	c.checkRbacRequirements()
	if len(c.errs) != 0 {
		t.Fatalf("Bearer operation without permissions must not be rejected: %v", c.errs)
	}
	if knownRuleIDs["permission-coverage"] {
		t.Fatal("permission-coverage rule must be removed")
	}
}

func TestRBACRequirementEdgeCases(t *testing.T) {
	t.Run("empty permissions", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc,
			"permissions: [ plug.rbac.permissions.xCreate ] }\n    - { operation: view.flows.x.operations.a.steps.q",
			"permissions: [ ] }\n    - { operation: view.flows.x.operations.a.steps.q", 1)
		c := newRbacChecker(t, body)
		c.checkRbac()
		mustContainRule(t, c.errs, "permission-catalog")
		if !strings.Contains(strings.Join(c.errs, "\n"), "has empty permissions") {
			t.Fatalf("empty permissions not reported: %v", c.errs)
		}
	})

	t.Run("duplicate requirement target", func(t *testing.T) {
		line := "    - { operation: view.flows.x.operations.a.steps.q, permissions: [ plug.rbac.permissions.xDelete ] }\n"
		c := newRbacChecker(t, strings.Replace(rbacBaseDoc, line, line+line, 1))
		c.checkRbac()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate target") {
			t.Fatalf("duplicate requirement target not reported: %v", c.errs)
		}
	})

	t.Run("duplicate requirement permission", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc,
			"permissions: [ plug.rbac.permissions.xCreate ] }\n    - { operation: view.flows.x.operations.a.steps.q",
			"permissions: [ plug.rbac.permissions.xCreate, plug.rbac.permissions.xCreate ] }\n    - { operation: view.flows.x.operations.a.steps.q", 1)
		c := newRbacChecker(t, body)
		c.checkRbac()
		mustContainRule(t, c.errs, "permission-catalog")
		if !strings.Contains(strings.Join(c.errs, "\n"), "duplicates permission") {
			t.Fatalf("duplicate requirement permission not reported: %v", c.errs)
		}
	})

	t.Run("empty requirement groups valid without carriers", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc, `requirements:
  flows:
    - { operation: view.flows.x.operations.a.steps.p, permissions: [ plug.rbac.permissions.xCreate ] }
    - { operation: view.flows.x.operations.a.steps.q, permissions: [ plug.rbac.permissions.xDelete ] }
  protocols:
    - { protocol: 'biz.protocols.http.x.paths.admin.v1.x.post', permissions: [ plug.rbac.permissions.xUpdate ] }
  services:
    - { service: biz.services.x.services.s.steps.p, permissions: [ plug.rbac.permissions.xRead ] }
    - { service: biz.services.x.services.s.steps.q, permissions: [ plug.rbac.permissions.xUpdate ] }
`, "requirements:\n  flows: [ ]\n  protocols: [ ]\n  services: [ ]\n", 1)
		if body == rbacBaseDoc {
			t.Fatal("requirements fixture not replaced")
		}
		c := &Checker{root: t.TempDir()}
		writeFixtureFile(t, c.root, "contracts/plug/rbac.yaml", body)
		c.checkRbacRequirements()
		if len(c.errs) != 0 {
			t.Fatalf("empty requirement groups rejected: %v", c.errs)
		}
	})
}

func TestRBACMiddlewareCoexistence(t *testing.T) {
	middleware := func(chain string) string {
		return "id: plug.protocol.http.middleware\nchain:\n" + chain
	}
	valid := middleware(`  - id: authentication
    description: "x"
    rules:
      - "x"
  - id: authorization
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
`)
	c := newRbacChecker(t, rbacBaseDoc)
	writeFixtureFile(t, c.root, "contracts/plug/protocol/http/middleware.yaml", valid)
	c.checkRbacRequirements()
	if len(c.errs) != 0 {
		t.Fatalf("valid middleware chain rejected: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	writeFixtureFile(t, c.root, "contracts/plug/protocol/http/middleware.yaml", middleware(`  - id: authentication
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
`))
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-middleware")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must include authorization") {
		t.Fatalf("missing authorization middleware not reported: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	writeFixtureFile(t, c.root, "contracts/plug/protocol/http/middleware.yaml", middleware(`  - id: authentication
    description: "x"
    rules:
      - "x"
  - id: permission
    description: "x"
    rules:
      - "x"
  - id: authorization
    description: "x"
    rules:
      - "x"
`))
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-middleware")
	if !strings.Contains(strings.Join(c.errs, "\n"), "permission must run after authorization") {
		t.Fatalf("authorization/permission order not reported: %v", c.errs)
	}
}
