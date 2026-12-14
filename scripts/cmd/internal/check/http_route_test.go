package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestHTTPRouteCoverage(t *testing.T) {
	c := &Checker{
		httpRouteRel: "contracts/capabilities/http_route.yaml",
		httpRoutes: map[string]httpRoutePolicy{
			routeEntryKey("admin", "v1", "only-route", "get"): {Auth: "None"},
		},
	}
	c.checkHTTPRouteCoverage(map[string]bool{
		routeEntryKey("admin", "v1", "only-operation", "post"): true,
	})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-route]") {
		t.Fatalf("expected http-route coverage errors, got %s", got)
	}
	if !strings.Contains(got, "admin/v1/only-operation post") || !strings.Contains(got, "admin/v1/only-route get") {
		t.Fatalf("expected both directions reported, got %s", got)
	}
}

func TestHTTPRouteVersion(t *testing.T) {
	c := &Checker{
		httpRouteVersion:  "v2",
		httpRouteRel:      "contracts/capabilities/http_route.yaml",
		httpRouteVersions: map[string]map[string]bool{"admin": {"v1": true, "v2": true}},
	}
	c.checkHTTPRouteVersion("route.yaml")
	if len(c.errs) != 0 {
		t.Fatalf("valid route version rejected: %v", c.errs)
	}
	c = &Checker{
		httpRouteVersion:  "v2",
		httpRouteRel:      "contracts/capabilities/http_route.yaml",
		httpRouteVersions: map[string]map[string]bool{"admin": {"v1": true}},
	}
	c.checkHTTPRouteVersion("route.yaml")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[http-route-version]") || !strings.Contains(got, "missing current version v2") {
		t.Fatalf("expected http-route-version error, got %s", got)
	}
}

func TestHTTPRouteRequiresBearerSecurity(t *testing.T) {
	c := &Checker{}
	c.checkHTTPOperationSecurity("x", "get", "/x", map[string]any{}, map[string]bool{"Bearer": true}, httpRoutePolicy{Auth: "Bearer"})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-security]") || !strings.Contains(got, "route requires auth: Bearer") {
		t.Fatalf("expected http-security error, got %s", got)
	}
}

func TestHTTPRouteAccessRejectsPermissionsWithoutAuth(t *testing.T) {
	root := t.TempDir()
	copyFile(t, "contracts/_meta/_types.yaml", filepath.Join(root, "contracts/_meta/_types.yaml"))
	copyFile(t, "contracts/_meta/cap.http_route.yaml", filepath.Join(root, "contracts/_meta/cap.http_route.yaml"))
	copyFile(t, "contracts/platform/security/permissions.yaml", filepath.Join(root, "contracts/platform/security/permissions.yaml"))
	writeFile(t, filepath.Join(root, "contracts/capabilities/http_route.yaml"), `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not:
  - "x"
paths:
  admin:
    v1:
      account:
        get: { auth: None, permissions: [ platform.security.permissions.permissions.account_read ] }
`)
	c := &Checker{root: root, strictHTTP: true}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.http_route")
	if err != nil {
		t.Fatal(err)
	}
	if !c.checkHTTPRoutes(schema) {
		t.Fatalf("checkHTTPRoutes failed: %v", c.errs)
	}
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-route-access]") || !strings.Contains(got, "permissions require auth: Bearer") {
		t.Fatalf("expected http-route-access error, got %s", got)
	}
}

func TestHTTPRouteRejectsUnknownAuth(t *testing.T) {
	root := t.TempDir()
	copyFile(t, "contracts/_meta/_types.yaml", filepath.Join(root, "contracts/_meta/_types.yaml"))
	copyFile(t, "contracts/_meta/cap.http_route.yaml", filepath.Join(root, "contracts/_meta/cap.http_route.yaml"))
	writeFile(t, filepath.Join(root, "contracts/capabilities/http_route.yaml"), `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v1:
      account:
        get: { auth: none, permissions: [ ] }
`)
	c := &Checker{root: root, strictHTTP: true}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.http_route")
	if err != nil {
		t.Fatal(err)
	}
	c.checkHTTPRoutes(schema)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[http-route]") || !strings.Contains(got, `auth="none" must be Bearer or None`) {
		t.Fatalf("expected http-route auth error, got %s", got)
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../../..", src))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dst, string(b))
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPRoutesParseClientVersions(t *testing.T) {
	root := t.TempDir()
	copyFile(t, "contracts/_meta/_types.yaml", filepath.Join(root, "contracts/_meta/_types.yaml"))
	copyFile(t, "contracts/_meta/cap.http_route.yaml", filepath.Join(root, "contracts/_meta/cap.http_route.yaml"))
	copyFile(t, "contracts/platform/registry.yaml", filepath.Join(root, "contracts/platform/registry.yaml"))
	copyFile(t, "contracts/platform/security/permissions.yaml", filepath.Join(root, "contracts/platform/security/permissions.yaml"))
	writeFile(t, filepath.Join(root, "contracts/capabilities/http_route.yaml"), `id: cap.http_route
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
paths:
  admin:
    v1:
      account:
        get: { auth: Bearer, permissions: [ platform.security.permissions.permissions.account_read ] }
    v2:
      account:
        get: { auth: Bearer, permissions: [ platform.security.permissions.permissions.account_read ] }
  web:
    v1:
      home:
        get: { auth: None, permissions: [ ] }
`)
	c := &Checker{root: root}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.http_route")
	if err != nil {
		t.Fatal(err)
	}
	if !c.checkHTTPRoutes(schema) {
		t.Fatalf("checkHTTPRoutes failed: %v", c.errs)
	}
	if len(c.errs) != 0 {
		t.Fatalf("nested routes rejected: %v", c.errs)
	}
	if !c.httpRouteVersions["admin"]["v1"] || !c.httpRouteVersions["admin"]["v2"] || !c.httpRouteVersions["web"]["v1"] {
		t.Fatalf("route versions = %v", c.httpRouteVersions)
	}
	if c.httpRouteVersion != "v1" {
		t.Fatalf("current version must be the highest shared version, got %q", c.httpRouteVersion)
	}
	if policy, ok := c.routePolicyAt("admin", "v2", "account", "get"); !ok || policy.Auth != "Bearer" {
		t.Fatalf("admin v2 policy = %+v, ok=%v", policy, ok)
	}
	if policy, ok := c.routePolicyAt("web", "v1", "home", "get"); !ok || policy.Auth != "None" {
		t.Fatalf("web v1 policy = %+v, ok=%v", policy, ok)
	}
}

func TestHTTPRouteCoverageMultiClientVersions(t *testing.T) {
	c := &Checker{
		httpRouteRel: "contracts/capabilities/http_route.yaml",
		httpRoutes: map[string]httpRoutePolicy{
			routeEntryKey("admin", "v1", "account", "get"): {Auth: "Bearer"},
			routeEntryKey("admin", "v2", "account", "get"): {Auth: "Bearer"},
			routeEntryKey("web", "v1", "home", "get"):      {Auth: "None"},
		},
	}
	c.checkHTTPRouteCoverage(map[string]bool{
		routeEntryKey("admin", "v1", "account", "get"): true,
		routeEntryKey("admin", "v2", "account", "get"): true,
		routeEntryKey("web", "v1", "home", "get"):      true,
	})
	if len(c.errs) != 0 {
		t.Fatalf("matching multi-client routes rejected: %v", c.errs)
	}
	c = &Checker{
		httpRouteRel: "contracts/capabilities/http_route.yaml",
		httpRoutes: map[string]httpRoutePolicy{
			routeEntryKey("admin", "v1", "account", "get"): {Auth: "Bearer"},
			routeEntryKey("admin", "v2", "account", "get"): {Auth: "Bearer"},
		},
	}
	c.checkHTTPRouteCoverage(map[string]bool{
		routeEntryKey("admin", "v1", "account", "get"): true,
	})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "admin/v2/account get") {
		t.Fatalf("missing version coverage not reported: %v", c.errs)
	}
}

func TestHTTPRouteVersionRequiresCurrentPerClient(t *testing.T) {
	c := &Checker{
		httpRouteVersion: "v1",
		httpRouteRel:     "contracts/capabilities/http_route.yaml",
		httpRouteVersions: map[string]map[string]bool{
			"admin": {"v1": true},
			"web":   {"v2": true},
		},
	}
	c.checkHTTPRouteVersion("route.yaml")
	if !strings.Contains(strings.Join(c.errs, "\n"), "client web is missing current version v1") {
		t.Fatalf("per-client current version not checked: %v", c.errs)
	}
}

func TestHTTPRouteVersionRequiresSharedVersion(t *testing.T) {
	c := &Checker{
		httpRouteRel: "contracts/capabilities/http_route.yaml",
		httpRouteVersions: map[string]map[string]bool{
			"admin": {"v1": true},
			"web":   {"v2": true},
		},
	}
	c.checkHTTPRouteVersion("route.yaml")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "no version is shared by all clients") {
		t.Fatalf("missing shared version not reported: %v", c.errs)
	}
}

func TestHTTPRouteAuthHeaderBidirectional(t *testing.T) {
	c := &Checker{httpRoutes: map[string]httpRoutePolicy{
		routeEntryKey("admin", "v1", "secure", "get"): {Auth: "Bearer"},
		routeEntryKey("admin", "v1", "open", "post"):  {Auth: "None"},
	}}
	doc := map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{
		"secure": map[string]any{"get": map[string]any{"request": map[string]any{"headers": []any{}}}},
		"open": map[string]any{"post": map[string]any{"request": map[string]any{"headers": []any{
			map[string]any{"name": "Authorization"},
		}}}},
	}}}}
	c.checkHTTPRouteAuthHeaders("x.yaml", doc)
	got := strings.Join(c.errs, "\n")
	mustContainRule(t, c.errs, "http-route-auth-header")
	if !strings.Contains(got, "auth=Bearer requires Authorization") {
		t.Fatalf("missing Bearer Authorization not reported: %v", c.errs)
	}
	if !strings.Contains(got, "auth=None must not declare Authorization") {
		t.Fatalf("unexpected Authorization not reported: %v", c.errs)
	}

	c = &Checker{httpRoutes: map[string]httpRoutePolicy{
		routeEntryKey("admin", "v1", "secure", "get"): {Auth: "Bearer"},
		routeEntryKey("admin", "v1", "open", "post"):  {Auth: "None"},
	}}
	valid := map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{
		"secure": map[string]any{"get": map[string]any{"request": map[string]any{"headers": []any{
			map[string]any{"name": "authorization"},
		}}}},
		"open": map[string]any{"post": map[string]any{"request": map[string]any{"headers": []any{}}}},
	}}}}
	c.checkHTTPRouteAuthHeaders("x.yaml", valid)
	if len(c.errs) != 0 {
		t.Fatalf("valid Authorization correspondence rejected: %v", c.errs)
	}

	c = &Checker{httpRoutes: map[string]httpRoutePolicy{
		routeEntryKey("admin", "v1", "secure", "get"): {Auth: "Bearer"},
	}}
	duplicate := map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{
		"secure": map[string]any{"get": map[string]any{"request": map[string]any{"headers": []any{
			map[string]any{"name": "Authorization"},
			map[string]any{"name": "authorization"},
		}}}},
	}}}}
	c.checkHTTPRouteAuthHeaders("x.yaml", duplicate)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "Authorization must be declared at most once") {
		t.Fatalf("duplicate Authorization not reported: %v", c.errs)
	}

	c = &Checker{httpRoutes: map[string]httpRoutePolicy{
		routeEntryKey("admin", "v1", "secure", "get"): {Auth: "Bearer"},
	}}
	optional := map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{
		"secure": map[string]any{"get": map[string]any{"request": map[string]any{"headers": []any{
			map[string]any{"name": "Authorization", "required": false},
		}}}},
	}}}}
	c.checkHTTPRouteAuthHeaders("x.yaml", optional)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "Authorization must be required") {
		t.Fatalf("optional Authorization not reported: %v", c.errs)
	}

	c = &Checker{httpRoutes: map[string]httpRoutePolicy{
		routeEntryKey("admin", "v1", "secure", "get"): {Auth: "Bearer"},
	}}
	multiple := map[string]any{"paths": map[string]any{"admin": map[string]any{"v1": map[string]any{
		"secure": map[string]any{"get": map[string]any{"request": map[string]any{"headers": []any{
			map[string]any{"name": "Authorization", "multiple": true},
		}}}},
	}}}}
	c.checkHTTPRouteAuthHeaders("x.yaml", multiple)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "Authorization must not allow multiple values") {
		t.Fatalf("multiple Authorization not reported: %v", c.errs)
	}
}
