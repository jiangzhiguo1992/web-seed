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
		httpRouteRel: "contracts/capabilities/routes.yaml",
		httpRoutes: map[string]httpRoutePolicy{
			routeEntryKey("admin", "v1", "only-route", "get"): {Auth: "None"},
		},
	}
	c.checkHTTPRouteCoverage(map[string]bool{
		routeEntryKey("admin", "v1", "only-operation", "post"): true,
	})
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[routes-coverage]") {
		t.Fatalf("expected routes-coverage coverage errors, got %s", got)
	}
	if !strings.Contains(got, "admin/v1/only-operation post") || !strings.Contains(got, "admin/v1/only-route get") {
		t.Fatalf("expected both directions reported, got %s", got)
	}
}

func TestHTTPRouteVersion(t *testing.T) {
	c := &Checker{
		httpRouteVersion:  "v2",
		httpRouteRel:      "contracts/capabilities/routes.yaml",
		httpRouteVersions: map[string]map[string]bool{"admin": {"v1": true, "v2": true}},
	}
	c.checkHTTPRouteVersion("route.yaml")
	if len(c.errs) != 0 {
		t.Fatalf("valid route version rejected: %v", c.errs)
	}
	c = &Checker{
		httpRouteVersion:  "v2",
		httpRouteRel:      "contracts/capabilities/routes.yaml",
		httpRouteVersions: map[string]map[string]bool{"admin": {"v1": true}},
	}
	c.checkHTTPRouteVersion("route.yaml")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[routes-version]") || !strings.Contains(got, "missing current version v2") {
		t.Fatalf("expected routes-version error, got %s", got)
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

func TestHTTPRouteRejectsUnknownAuth(t *testing.T) {
	root := t.TempDir()
	copyFile(t, "contracts/_meta/_types.yaml", filepath.Join(root, "contracts/_meta/_types.yaml"))
	copyFile(t, "contracts/_meta/cap.routes.yaml", filepath.Join(root, "contracts/_meta/cap.routes.yaml"))
	writeFile(t, filepath.Join(root, "contracts/capabilities/routes.yaml"), `id: cap.routes
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
http:
  admin:
    v1:
      account:
        get: { auth: none }
`)
	c := &Checker{root: root, strictHTTP: true}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.routes")
	if err != nil {
		t.Fatal(err)
	}
	c.checkHTTPRoutes(schema)
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[routes-coverage]") || !strings.Contains(got, `auth="none" must be Bearer or None`) {
		t.Fatalf("expected routes-coverage auth error, got %s", got)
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
	copyFile(t, "contracts/_meta/cap.routes.yaml", filepath.Join(root, "contracts/_meta/cap.routes.yaml"))
	copyFile(t, "contracts/platform/registry.yaml", filepath.Join(root, "contracts/platform/registry.yaml"))
	copyFile(t, "contracts/platform/rbac.yaml", filepath.Join(root, "contracts/platform/rbac.yaml"))
	writeFile(t, filepath.Join(root, "contracts/capabilities/routes.yaml"), `id: cap.routes
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
http:
  admin:
    v1:
      account:
        get: { auth: Bearer }
    v2:
      account:
        get: { auth: Bearer }
  web:
    v1:
      home:
        get: { auth: None }
`)
	c := &Checker{root: root}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.routes")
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
		httpRouteRel: "contracts/capabilities/routes.yaml",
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
		httpRouteRel: "contracts/capabilities/routes.yaml",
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
		httpRouteRel:     "contracts/capabilities/routes.yaml",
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
		httpRouteRel: "contracts/capabilities/routes.yaml",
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
	mustContainRule(t, c.errs, "routes-auth-header")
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

func TestRouteDeprecatedBidirectional(t *testing.T) {
	key := routeEntryKey("admin", "v1", "secure", "get")
	check := func(routeDeprecated bool, fileStability string, opDeprecated bool) string {
		c := &Checker{httpRoutes: map[string]httpRoutePolicy{
			key: {Auth: "Bearer", Deprecated: routeDeprecated},
		}}
		c.checkRouteDeprecated("x.yaml", "admin", "v1", "secure", "get", fileStability, opDeprecated)
		return strings.Join(c.errs, "\n")
	}
	if got := check(true, "draft", true); got != "" {
		t.Fatalf("matching route/operation deprecated rejected: %s", got)
	}
	if got := check(false, "draft", true); !strings.Contains(got, "[routes-deprecated]") || !strings.Contains(got, "entry deprecated=false does not match operation deprecated=true") {
		t.Fatalf("operation deprecation missing from route not reported: %s", got)
	}
	if got := check(true, "draft", false); !strings.Contains(got, "[routes-deprecated]") || !strings.Contains(got, "entry deprecated=true does not match operation deprecated=false") {
		t.Fatalf("route deprecation missing from operation not reported: %s", got)
	}
	if got := check(false, "deprecated", false); !strings.Contains(got, "[routes-deprecated]") {
		t.Fatalf("file stability=deprecated effective drift not reported: %s", got)
	}
	if got := check(true, "deprecated", false); got != "" {
		t.Fatalf("deprecated file with explicit route deprecation rejected: %s", got)
	}
}

func TestHTTPRoutesDeprecatedFieldParsed(t *testing.T) {
	root := t.TempDir()
	copyFile(t, "contracts/_meta/_types.yaml", filepath.Join(root, "contracts/_meta/_types.yaml"))
	copyFile(t, "contracts/_meta/cap.routes.yaml", filepath.Join(root, "contracts/_meta/cap.routes.yaml"))
	copyFile(t, "contracts/platform/registry.yaml", filepath.Join(root, "contracts/platform/registry.yaml"))
	copyFile(t, "contracts/platform/rbac.yaml", filepath.Join(root, "contracts/platform/rbac.yaml"))
	writeFile(t, filepath.Join(root, "contracts/capabilities/routes.yaml"), `id: cap.routes
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
http:
  admin:
    v1:
      account:
        get: { deprecated: true, auth: Bearer }
        post: { auth: None }
`)
	c := &Checker{root: root}
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.routes")
	if err != nil {
		t.Fatal(err)
	}
	if !c.checkHTTPRoutes(schema) {
		t.Fatalf("checkHTTPRoutes failed: %v", c.errs)
	}
	if got, ok := c.routePolicyAt("admin", "v1", "account", "get"); !ok || !got.Deprecated {
		t.Fatalf("explicit deprecated=true not parsed: %+v ok=%v", got, ok)
	}
	if got, ok := c.routePolicyAt("admin", "v1", "account", "post"); !ok || got.Deprecated {
		t.Fatalf("omitted deprecated must default false: %+v ok=%v", got, ok)
	}
}
