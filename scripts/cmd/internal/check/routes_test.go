package check

import (
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func writeTestPageContract(t *testing.T, root, id, name, owner string) {
	t.Helper()
	writeFixtureFile(t, root, "contracts/view/pages/"+name+".yaml", `id: `+id+`
summary: "x"
owner_client: `+owner+`
schema_version: 1
stability: draft
do_not: []
info:
  name: `+contractspec.Pascal(name)+`Page
  params: {}
  returns: {}
  exports: []
  topics: []
  inits: []
  routes: {entry: [], exit: [], pages: [], iframes: [], popups: []}
ui: {header: [], footer: [], nav: [], aside: [], body: [{id: title, summary: "x", widget: _widgets.display.text.variants.body, bind: [info]}]}
sources: {}
actions: {}
`)
}

func newRouteFixtureDoc(admin, other string) string {
	return `id: view.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: view.pages.missing
redirects: []
client_admin:
  index: []
  pages:
` + admin + `  iframes: []
  popups: []
client_web-other:
  index: []
  pages:
` + other + `  iframes: []
  popups: []
`
}

func TestViewRoutesOwnerClientMismatch(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "view.pages.account_list", "account_list", "plug.registry.clients.admin")
	writeFixtureFile(t, root, "contracts/view/routes.yaml", newRouteFixtureDoc(
		"    - {title: \"x\", id: account_list, path: /account, page: view.pages.account_list, deprecated: false}\n",
		"    - {title: \"x\", id: account_other, path: /other, page: view.pages.account_list, deprecated: false}\n"))
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "view.routes")
	copyMeta(t, root, "view.pages")
	c := &Checker{root: root}
	c.checkViewRoutes()
	if !strings.Contains(strings.Join(c.errs, "\n"), "owner_client plug.registry.clients.admin must equal route client plug.registry.clients.web-other") {
		t.Fatalf("owner mismatch not reported: %v", c.errs)
	}
}

func TestViewRoutes(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "view.pages.account_list", "account_list", "plug.registry.clients.admin")
	writeFixtureFile(t, root, "contracts/view/routes.yaml", newRouteFixtureDoc(
		`    - {title: "账号列表", id: account_list, path: /account, page: view.pages.account_list, deprecated: false}
    - {title: "缺失", id: missing, path: /missing, page: view.pages.missing, deprecated: false}
    - {title: "形状A", id: shape_a, path: /account/:id, page: view.pages.account_list, deprecated: false}
    - {title: "形状B", id: shape_b, path: /account/:name, page: view.pages.account_list, deprecated: false}
    - {title: "重复参数", id: repeated, path: /repeated/:id/:id, page: view.pages.account_list, deprecated: false}
`, `    - {title: "孤儿", id: orphan, path: /orphan, page: view.pages.missing, deprecated: false}
`))
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "view.routes")
	copyMeta(t, root, "view.pages")
	c := &Checker{root: root}
	c.checkViewRoutes()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown page target view.pages.missing",
		"not_found page view.pages.missing must exist",
		"route pattern /account/:name collides with /account/:id",
		"route path /repeated/:id/:id repeats parameter id",
		"[route-structure]", "[route-redirect]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestViewRoutesRequiresWebClient(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "view.pages.account", "account", "plug.registry.clients.admin")
	writeFixtureFile(t, root, "contracts/view/routes.yaml", `id: view.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: view.pages.not_found
redirects: []
client_admin:
  index: []
  pages:
    - {title: "x", id: account, path: /account, page: view.pages.account, deprecated: false}
  iframes: []
  popups: []
`)
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients: {}\n")
	copyMeta(t, root, "view.routes")
	copyMeta(t, root, "view.pages")
	c := &Checker{root: root}
	c.checkViewRoutes()
	c.checkClientBindings()
	if !strings.Contains(strings.Join(c.errs, "\n"), "routes client client_admin must be a registered plug client") {
		t.Fatalf("missing client registration not reported: %v", c.errs)
	}
}

func TestRouteRedirectTargetsAndCycles(t *testing.T) {
	c := &Checker{}
	c.checkRouteRedirects("routes.yaml", []any{
		map[string]any{"from": "/account", "to": "/account"},
		map[string]any{"from": "/missing", "to": "/nope"},
		map[string]any{"from": "/a", "to": "/b"},
		map[string]any{"from": "/b", "to": "/a"},
		map[string]any{"from": "/account/42", "to": "/account"},
	}, map[string]bool{"/account": true, "/account/:id": true})
	joined := strings.Join(c.errs, "\n")
	for _, want := range []string{"conflicts with a route path", "target /nope is not a route path", "contains a cycle"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}
}

func TestServicePageSchema(t *testing.T) {
	c := &Checker{}
	c.checkPageSchemas(map[string]any{
		"BadPage": map[string]any{"properties": []any{}},
	}, "x.yaml")
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-page-schema]") {
		t.Fatalf("page schema not reported: %v", c.errs)
	}
}

func TestEnvironmentShape(t *testing.T) {
	c := &Checker{}
	c.checkEnvironmentShape("x.yaml", map[string]any{
		"backend": []any{
			map[string]any{"id": "dev"},
			map[string]any{"id": "dev"},
			map[string]any{
				"id": "prod", "api_base_url": "http://api.example.com",
				"web_base_url": "https://admin.example.com",
				"security":     map[string]any{"require_https": true},
			},
		},
	})
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"api_base_url must use https",
		"[environment-shape]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestQualityRefs(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/quality.yaml", `schema_version: 1
id: plug.quality
summary: "x"
stability: draft
do_not: []
coverage: {}
must_test:
  - { id: x }
  - { id: x }
e2e:
  tool: playwright
  base_url_source: plug.env
forbidden: [x]
gates:
  - { name: x, command: "make missing-target", blocking: true }
`)
	writeFixtureFile(t, root, "Makefile", "present:\n\ttrue\n")
	c := &Checker{root: root}
	c.checkQuality()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"missing-target", "duplicate id", "[quality-refs]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	writeFixtureFile(t, root, "contracts/plug/quality.yaml", `schema_version: 1
id: plug.quality
summary: "x"
stability: draft
do_not: []
coverage: {}
must_test: [ { id: x } ]
e2e: { tool: playwright, base_url_source: plug.env }
forbidden: [x]
gates:
  - { name: x, command: "make present", blocking: false }
`)
	c.errs = nil
	c.checkQuality()
	if !strings.Contains(strings.Join(c.errs, "\n"), "at least one blocking gate") {
		t.Fatalf("missing blocking gate not reported: %v", c.errs)
	}
}

func TestIframeRoutesShareClientRouteUniqueness(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "view.pages.account_list", "account_list", "plug.registry.clients.admin")
	writeFixtureFile(t, root, "contracts/view/routes.yaml", `id: view.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: view.pages.missing
redirects: []
client_admin:
  index: []
  pages:
    - { title: "账号列表", id: account_list, path: /account, page: view.pages.account_list }
  iframes:
    - { title: "规范", id: account_list, path: /account, iframe: view.iframes.guide }
  popups: []
client_web-other:
  index: []
  pages: []
  iframes: []
  popups: []
`)
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "view.routes")
	copyMeta(t, root, "view.pages")
	c := &Checker{root: root}
	c.checkViewRoutes()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"duplicate route id account_list in client client_admin",
		"duplicate route path /account",
		"unknown iframe target view.iframes.guide",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestIframeRoutePathCollisionAcrossClients(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/view/routes.yaml", `id: view.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: view.pages.missing
redirects: []
client_admin:
  index: []
  pages: []
  iframes:
    - { title: "规范", id: guide, path: /account, iframe: view.iframes.guide }
  popups: []
client_web-other:
  index: []
  pages:
    - { title: "页面", id: account, path: /account, page: view.pages.account }
  iframes: []
  popups: []
`)
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "view.routes")
	c := &Checker{root: root}
	c.checkViewRoutes()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[route-structure]") || !strings.Contains(got, "duplicate route path /account") {
		t.Fatalf("cross-client iframe path collision not reported:\n%s", got)
	}
}

func TestIframeRouteIDsAreClientScoped(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/view/routes.yaml", `id: view.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: view.pages.missing
redirects: []
client_admin:
  index: []
  pages: []
  iframes:
    - { title: "管理端规范", id: guide, path: /admin/guide, iframe: view.iframes.guide }
  popups: []
client_web-other:
  index: []
  pages: []
  iframes:
    - { title: "网页端规范", id: guide, path: /web/guide, iframe: view.iframes.guide }
  popups: []
`)
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "view.routes")
	c := &Checker{root: root}
	c.checkViewRoutes()
	got := strings.Join(c.errs, "\n")
	if strings.Contains(got, "duplicate route id") || strings.Contains(got, "duplicate route path") {
		t.Fatalf("client-scoped route ids must be reusable across clients:\n%s", got)
	}
}

func TestIframeRouteNamingPatternsAreEnforced(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/view/routes.yaml", `id: view.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: view.pages.missing
redirects: []
client_admin:
  index: []
  pages: []
  iframes:
    - { title: "规范", id: attachment-guide, path: /guide/:ID, iframe: view.iframes.guide }
  popups: []
client_web-other:
  index: []
  pages: []
  iframes: []
  popups: []
`)
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "view.routes")
	c := &Checker{root: root}
	c.checkViewRoutes()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.pattern]") || !strings.Contains(got, "routes.yaml.client_admin.iframes[0].id") || !strings.Contains(got, "routes.yaml.client_admin.iframes[0].path") {
		t.Fatalf("iframe route naming boundaries not enforced:\n%s", got)
	}
}

func TestViewRoutesRequirePrefixedClientKey(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "view.pages.account_list", "account_list", "plug.registry.clients.admin")
	writeFixtureFile(t, root, "contracts/view/routes.yaml", `id: view.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: view.pages.missing
redirects: []
codes: {}
admin:
  index: []
  pages:
    - { title: "账号列表", id: account_list, path: /account, page: view.pages.account_list }
  iframes: []
  popups: []
`)
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", "clients:\n  admin: {}\n")
	copyMeta(t, root, "view.routes")
	copyMeta(t, root, "view.pages")
	c := &Checker{root: root}
	c.checkViewRoutes()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.pattern]") || !strings.Contains(got, "client key admin must match client_<name>") {
		t.Fatalf("unprefixed client key not rejected:\n%s", got)
	}
}
