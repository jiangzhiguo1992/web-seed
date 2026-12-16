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
  - { id: x_create, resource: x, action: create, description: "x" }
  - { id: x_read, resource: x, action: read, description: "x" }
  - { id: x_update, resource: x, action: update, description: "x" }
  - { id: x_delete, resource: x, action: delete, description: "x" }
requirements:
  actions:
    - { action: 'feature.pages.x.actions.a.steps.p', permissions: [ platform.rbac.permissions.x_create ] }
    - { action: 'feature.pages.x.actions.a.steps.q', permissions: [ platform.rbac.permissions.x_delete ] }
  protocols:
    - { protocol: 'cap.protocols.http.x.paths.admin.v1.x.post', permissions: [ platform.rbac.permissions.x_update ] }
  services:
    - { service: 'cap.services.x.services.s.steps.p', permissions: [ platform.rbac.permissions.x_read ] }
    - { service: 'cap.services.x.services.s.steps.q', permissions: [ platform.rbac.permissions.x_update ] }
`

const rbacPageCarriers = `id: feature.pages.x
actions:
  a:
    steps:
      - { id: p, kind: perm, permissions: [ platform.rbac.permissions.x_create ] }
      - { id: q, kind: perm, permissions: [ platform.rbac.permissions.x_delete ] }
`

const rbacServiceCarriers = `id: cap.services.x
services:
  - id: s
    steps:
      - { id: p, kind: perm, permissions: [ platform.rbac.permissions.x_read ] }
      - { id: q, kind: perm, permissions: [ platform.rbac.permissions.x_update ] }
`

func writeRbacFixture(t *testing.T, root, doc string) {
	t.Helper()
	writeCapFile(t, root, "contracts/platform/rbac.yaml", doc)
	writeCapFile(t, root, "contracts/features/pages/x.yaml", rbacPageCarriers)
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
		"    - { action: 'feature.pages.x.actions.a.steps.q', permissions: [ platform.rbac.permissions.x_delete ] }\n", "", 1)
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
		writeCapFile(t, c.root, "contracts/features/pages/x.yaml", strings.Replace(rbacPageCarriers,
			"id: q, kind: perm, permissions: [ platform.rbac.permissions.x_delete ]", "id: other, kind: logic", 1))
		c.errs = nil
		c.checkRbacRequirements()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "has no matching feature.pages kind=perm step") {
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
		if !strings.Contains(strings.Join(c.errs, "\n"), "differ from cap.services kind=perm step permissions") {
			t.Fatalf("service permission drift not reported: %v", c.errs)
		}
	})

	t.Run("missing requirement entry", func(t *testing.T) {
		body := strings.Replace(rbacBaseDoc,
			"    - { action: 'feature.pages.x.actions.a.steps.q', permissions: [ platform.rbac.permissions.x_delete ] }\n", "", 1)
		c := newRbacChecker(t, body)
		c.checkRbacRequirements()
		mustContainRule(t, c.errs, "permission-requirement-sync")
		if !strings.Contains(strings.Join(c.errs, "\n"), "are not listed in requirements.actions") {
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
	c.httpOps["cap.protocols.http.x.paths.admin.v1.x.delete"] = httpOpInfo{Method: "delete"}
	c.httpRoutes[routeEntryKey("admin", "v1", "x", "delete")] = httpRoutePolicy{Auth: "Bearer"}
	c.checkRbacRequirements()
	mustContainRule(t, c.errs, "permission-coverage")
	if !strings.Contains(strings.Join(c.errs, "\n"), "has no permissions in cap.http_route") {
		t.Fatalf("Bearer non-GET coverage gap not reported: %v", c.errs)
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

	c = &Checker{root: t.TempDir(), permissionSet: map[string]bool{}}
	writeCapFile(t, c.root, "contracts/platform/rbac.yaml", rbacBaseDoc)
	stepDoc := map[string]any{
		"summary": "x", "tx_mode": "none",
		"params":  []any{map[string]any{"id": "ctx", "type": "context.Context"}},
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "p", "kind": "perm", "summary": "x", "input": []any{}, "output": []any{},
			"errors": []any{}, "rules": []any{}, "permissions": []any{"platform.rbac.permissions.unknown"}, "goto": "$end",
		}},
	}
	c.errCodeSet = map[string]bool{"COMMON_INTERNAL": true}
	c.checkServiceItem(stepDoc, "f", "cap.services.x.services.s", "x", map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	mustContainRule(t, c.errs, "permission-catalog")
	if !strings.Contains(strings.Join(c.errs, "\n"), "kind=perm references unknown permission") {
		t.Fatalf("service perm unknown permission not reported: %v", c.errs)
	}
}
