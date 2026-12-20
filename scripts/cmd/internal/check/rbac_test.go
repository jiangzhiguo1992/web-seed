package check

import (
	"strings"
	"testing"
)

const rbacBaseDoc = `id: platform.rbac
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
permissions:
  - { id: x_create, resource: x, action: create, description: "x", used_count: 1 }
  - { id: x_read, resource: x, action: read, description: "x", used_count: 1 }
  - { id: x_update, resource: x, action: update, description: "x", used_count: 2 }
  - { id: x_delete, resource: x, action: delete, description: "x", used_count: 1 }
requirements:
  flows:
    - { operation: feature.flows.x.operations.a.steps.p, permissions: [ platform.rbac.permissions.x_create ] }
    - { operation: feature.flows.x.operations.a.steps.q, permissions: [ platform.rbac.permissions.x_delete ] }
  protocols:
    - { protocol: 'cap.protocols.http.x.paths.admin.v1.x.post', permissions: [ platform.rbac.permissions.x_update ] }
  services:
    - { service: cap.services.x.services.s.steps.p, permissions: [ platform.rbac.permissions.x_read ] }
    - { service: cap.services.x.services.s.steps.q, permissions: [ platform.rbac.permissions.x_update ] }
`

const rbacFlowCarriers = `id: feature.flows.x
operations:
  - id: a
    steps:
      - { id: p, kind: frontend, permissions: [ platform.rbac.permissions.x_create ] }
      - { id: q, kind: frontend, permissions: [ platform.rbac.permissions.x_delete ] }
`

const rbacServiceCarriers = `id: cap.services.x
services:
  - id: s
    steps:
      - { id: p, kind: query, permissions: [ platform.rbac.permissions.x_read ] }
      - { id: q, kind: logic, permissions: [ platform.rbac.permissions.x_update ] }
`

func writeRbacFixture(t *testing.T, root, doc string) {
	t.Helper()
	writeCapFile(t, root, "contracts/platform/rbac.yaml", doc)
	writeCapFile(t, root, "contracts/features/flows/x.yaml", rbacFlowCarriers)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", rbacServiceCarriers)
}

func newRbacChecker(t *testing.T, doc string) *Checker {
	t.Helper()
	root := t.TempDir()
	writeRbacFixture(t, root, doc)
	c := &Checker{root: root}
	op := "cap.protocols.http.x.paths.admin.v1.x.post"
	c.httpOps = map[string]httpOpInfo{op: {Method: "post"}}
	c.httpRoutes = map[string]httpRoutePolicy{routeEntryKey("admin", "v1", "x", "post"): {Auth: "Bearer", Permissions: []string{"platform.rbac.permissions.x_update"}}}
	return c
}

func TestRBACPermissionCodeShape(t *testing.T) {
	body := strings.Replace(rbacBaseDoc, "id: x_read, resource: x, action: read", "id: xread, resource: x, action: read", 1)
	body = strings.Replace(body, "id: x_update, resource: x, action: update", "id: y_write, resource: y, action: write", 1)
	c := newRbacChecker(t, body)
	c.checkRbac()
	mustContainRule(t, c.errs, "permission-code-shape")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "code xread must be x_read") {
		t.Fatalf("code/resource/action mismatch not reported: %v", c.errs)
	}
	if !strings.Contains(got, "action write is not in create/read/update/delete") {
		t.Fatalf("unknown action not reported: %v", c.errs)
	}
}

func TestRBACPermissionCatalog(t *testing.T) {
	body := strings.Replace(rbacBaseDoc,
		"permissions: [ platform.rbac.permissions.x_update ] }\n  services:",
		"permissions: [ platform.rbac.permissions.missing ] }\n  services:", 1)
	body = strings.Replace(body,
		"    - { operation: feature.flows.x.operations.a.steps.q, permissions: [ platform.rbac.permissions.x_delete ] }\n", "", 1)
	c := newRbacChecker(t, body)
	c.checkRbac()
	mustContainRule(t, c.errs, "permission-catalog")
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "unknown permission platform.rbac.permissions.missing") {
		t.Fatalf("unknown requirement permission not reported: %v", c.errs)
	}
	if !strings.Contains(got, "permission platform.rbac.permissions.x_delete is not referenced") {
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
		`id: x_create, resource: x, action: create, description: "x", used_count: 1`,
		`id: x_create, resource: x, action: create, description: "x", used_count: 2`, 1)
	c = newRbacChecker(t, body)
	c.checkRbac()
	mustContainRule(t, c.errs, "permission-used-count")
	if !strings.Contains(strings.Join(c.errs, "\n"), "used_count must be 1, got 2") {
		t.Fatalf("wrong permission used_count not reported: %v", c.errs)
	}
}

func TestRBACEmptyPermissionsAllowed(t *testing.T) {
	body := `id: platform.rbac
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
		writeCapFile(t, c.root, "contracts/features/flows/x.yaml", strings.Replace(rbacFlowCarriers,
			"id: q, kind: frontend, permissions: [ platform.rbac.permissions.x_delete ]", "id: other, kind: frontend", 1))
		c.errs = nil
		c.checkRbacRequirements()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "has no matching feature.flows permission step") {
			t.Fatalf("missing action carrier not reported: %v", c.errs)
		}
	})

	t.Run("unlisted carrier and permission drift", func(t *testing.T) {
		c := newRbacChecker(t, rbacBaseDoc)
		writeCapFile(t, c.root, "contracts/capabilities/services/x.yaml", strings.Replace(rbacServiceCarriers,
			"permissions: [ platform.rbac.permissions.x_read ]", "permissions: [ platform.rbac.permissions.x_create ]", 1))
		c.errs = nil
		c.checkRbacRequirements()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "differ from cap.services permission step permissions") {
			t.Fatalf("service permission drift not reported: %v", c.errs)
		}
	})

	t.Run("missing requirement entry", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc,
			"    - { operation: feature.flows.x.operations.a.steps.q, permissions: [ platform.rbac.permissions.x_delete ] }\n", "", 1)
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
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "post")] = httpRoutePolicy{Auth: "Bearer", Permissions: []string{"platform.rbac.permissions.x_read"}}
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "differ from route_policy.permissions") {
		t.Fatalf("protocol permission drift not reported: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "post")] = httpRoutePolicy{Auth: "None", Permissions: []string{"platform.rbac.permissions.x_update"}}
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires auth=Bearer") {
		t.Fatalf("public protocol requirement not reported: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	c.httpOps["cap.protocols.http.x.paths.admin.v1.x.missing"] = httpOpInfo{Method: "post"}
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "missing")] = httpRoutePolicy{Auth: "Bearer", Permissions: []string{"platform.rbac.permissions.x_update"}}
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not listed in requirements.protocols") {
		t.Fatalf("unlisted route permissions not reported: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	delete(c.httpRoutes, routeEntryKey("admin", "v1", "x", "post"))
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-requirement-sync")
	if !strings.Contains(strings.Join(c.errs, "\n"), "has no cap.routes.http policy") {
		t.Fatalf("dangling protocol requirement not reported: %v", c.errs)
	}

}

func TestRBACBearerOperationWithoutPermissionsIsAllowed(t *testing.T) {
	c := newRbacChecker(t, rbacBaseDoc)
	c.httpOps["cap.protocols.http.x.paths.admin.v1.x.delete"] = httpOpInfo{Method: "delete"}
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "delete")] = httpRoutePolicy{Auth: "Bearer"}
	c.checkRbacRequirements()
	if len(c.errs) != 0 {
		t.Fatalf("Bearer operation without permissions must not be rejected: %v", c.errs)
	}
	if knownRuleIDs["permission-coverage"] {
		t.Fatal("permission-coverage rule must be removed")
	}
}

func TestRBACPermissionStep(t *testing.T) {
	c := &Checker{permissionSet: map[string]bool{"platform.rbac.permissions.x_create": true}}
	c.checkPagePermStep("where", pageStepInfo{Kind: "perm"}, map[string]int{"where": 0}, 0)
	mustContainRule(t, c.errs, "permission-step")
	if !strings.Contains(strings.Join(c.errs, "\n"), "requires non-empty permissions") {
		t.Fatalf("missing page permissions not reported: %v", c.errs)
	}

	c = &Checker{permissionSet: map[string]bool{"platform.rbac.permissions.x_create": true}}
	c.checkPagePermStep("where", pageStepInfo{Kind: "perm", Permissions: []string{"platform.rbac.permissions.x_create"}, Output: []pageStepOutput{{ID: "x"}}}, map[string]int{"where": 0}, 0)
	mustContainRule(t, c.errs, "permission-step")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must not declare output/errors") {
		t.Fatalf("page perm output not reported: %v", c.errs)
	}

	c = &Checker{permissionSet: map[string]bool{"platform.rbac.permissions.x_create": true}}
	c.checkPagePermStep("where", pageStepInfo{Kind: "perm", Permissions: []string{"platform.rbac.permissions.x_create", "platform.rbac.permissions.x_create"}}, map[string]int{"where": 0}, 0)
	mustContainRule(t, c.errs, "permission-step")
	if !strings.Contains(strings.Join(c.errs, "\n"), "duplicates permission") {
		t.Fatalf("duplicate page perm step permission not reported: %v", c.errs)
	}

	c = &Checker{root: t.TempDir(), permissionSet: map[string]bool{}}
	writeCapFile(t, c.root, "contracts/platform/rbac.yaml", rbacBaseDoc)
	stepDoc := map[string]any{
		"summary": "x",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "p", "kind": "logic", "summary": "x", "input": []any{}, "output": []any{},
			"errors": []any{}, "rules": []any{}, "permissions": []any{"platform.rbac.permissions.unknown"}, "goto": "$end",
		}},
	}
	c.errCodeSet = map[string]bool{"COMMON_INTERNAL": true}
	c.checkServiceItem(stepDoc, "f", "cap.services.x.services.s", "x", map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	mustContainRule(t, c.errs, "permission-catalog")
	if !strings.Contains(strings.Join(c.errs, "\n"), "step p references unknown permission") {
		t.Fatalf("service step unknown permission not reported: %v", c.errs)
	}
}

func TestRBACRequirementEdgeCases(t *testing.T) {
	t.Run("empty permissions", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc,
			"permissions: [ platform.rbac.permissions.x_create ] }\n    - { operation: feature.flows.x.operations.a.steps.q",
			"permissions: [ ] }\n    - { operation: feature.flows.x.operations.a.steps.q", 1)
		c := newRbacChecker(t, body)
		c.checkRbac()
		mustContainRule(t, c.errs, "permission-catalog")
		if !strings.Contains(strings.Join(c.errs, "\n"), "has empty permissions") {
			t.Fatalf("empty permissions not reported: %v", c.errs)
		}
	})

	t.Run("duplicate requirement target", func(t *testing.T) {
		line := "    - { operation: feature.flows.x.operations.a.steps.q, permissions: [ platform.rbac.permissions.x_delete ] }\n"
		c := newRbacChecker(t, strings.Replace(rbacBaseDoc, line, line+line, 1))
		c.checkRbac()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "duplicate target") {
			t.Fatalf("duplicate requirement target not reported: %v", c.errs)
		}
	})

	t.Run("duplicate requirement permission", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc,
			"permissions: [ platform.rbac.permissions.x_create ] }\n    - { operation: feature.flows.x.operations.a.steps.q",
			"permissions: [ platform.rbac.permissions.x_create, platform.rbac.permissions.x_create ] }\n    - { operation: feature.flows.x.operations.a.steps.q", 1)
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
    - { operation: feature.flows.x.operations.a.steps.p, permissions: [ platform.rbac.permissions.x_create ] }
    - { operation: feature.flows.x.operations.a.steps.q, permissions: [ platform.rbac.permissions.x_delete ] }
  protocols:
    - { protocol: 'cap.protocols.http.x.paths.admin.v1.x.post', permissions: [ platform.rbac.permissions.x_update ] }
  services:
    - { service: cap.services.x.services.s.steps.p, permissions: [ platform.rbac.permissions.x_read ] }
    - { service: cap.services.x.services.s.steps.q, permissions: [ platform.rbac.permissions.x_update ] }
`, "requirements:\n  flows: [ ]\n  protocols: [ ]\n  services: [ ]\n", 1)
		if body == rbacBaseDoc {
			t.Fatal("requirements fixture not replaced")
		}
		c := &Checker{root: t.TempDir()}
		writeCapFile(t, c.root, "contracts/platform/rbac.yaml", body)
		c.checkRbacRequirements()
		if len(c.errs) != 0 {
			t.Fatalf("empty requirement groups rejected: %v", c.errs)
		}
	})
}

func TestRBACPermStepWhenBranches(t *testing.T) {
	c := &Checker{permissionSet: map[string]bool{"platform.rbac.permissions.x_create": true}}
	c.checkPagePermStep("where", pageStepInfo{
		Kind:        "perm",
		Permissions: []string{"platform.rbac.permissions.x_create"},
		When:        []pageStepWhen{{Input: "missing", Expr: "input.missing == 1", Goto: "$end"}},
	}, map[string]int{"where": 0}, 0)
	mustContainRule(t, c.errs, "page-action-steps")
	if !strings.Contains(strings.Join(c.errs, "\n"), "when.input missing is not declared") {
		t.Fatalf("page perm when undeclared input not reported: %v", c.errs)
	}

	ok := &Checker{permissionSet: map[string]bool{"platform.rbac.permissions.x_create": true}}
	ok.checkPagePermStep("where", pageStepInfo{
		Kind:        "perm",
		Permissions: []string{"platform.rbac.permissions.x_create"},
		Input:       []pageStepInput{{ID: "flag", Value: "params.flag", Description: "x"}},
		When:        []pageStepWhen{{Input: "flag", Expr: "input.flag == true", Goto: "$end"}},
	}, map[string]int{"where": 0}, 0)
	if len(ok.errs) != 0 {
		t.Fatalf("valid page perm when branch rejected: %v", ok.errs)
	}

	doc := map[string]any{
		"summary": "x",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "p", "kind": "when", "summary": "x", "input": []any{}, "output": []any{}, "errors": []any{}, "rules": []any{},
			"permissions": []any{"platform.rbac.permissions.x_create"},
			"when":        []any{map[string]any{"input": "flag", "expr": "input.flag == true", "goto": "$end"}},
			"goto":        "$end",
		}},
	}
	sc := &Checker{root: t.TempDir(), permissionSet: map[string]bool{"platform.rbac.permissions.x_create": true}}
	writeCapFile(t, sc.root, "contracts/platform/rbac.yaml", rbacBaseDoc)
	got := runServiceItem(t, doc, sc)
	mustContainRule(t, sc.errs, "service-when-refs")
	if !strings.Contains(got, "when input flag is not declared by step input") {
		t.Fatalf("service perm when undeclared input not reported: %s", got)
	}
}

func TestRBACMiddlewareCoexistence(t *testing.T) {
	middleware := func(chain string) string {
		return "id: platform.protocol.http.middleware\nchain:\n" + chain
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
	writeCapFile(t, c.root, "contracts/platform/protocol/http/middleware.yaml", valid)
	c.checkRbacRequirements()
	if len(c.errs) != 0 {
		t.Fatalf("valid middleware chain rejected: %v", c.errs)
	}

	c = newRbacChecker(t, rbacBaseDoc)
	writeCapFile(t, c.root, "contracts/platform/protocol/http/middleware.yaml", middleware(`  - id: authentication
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
	writeCapFile(t, c.root, "contracts/platform/protocol/http/middleware.yaml", middleware(`  - id: authentication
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
