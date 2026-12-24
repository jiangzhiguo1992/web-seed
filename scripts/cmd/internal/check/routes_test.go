package check

import (
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func writeTestPageContract(t *testing.T, root, id, name, owner string) {
	t.Helper()
	writeCapFile(t, root, "contracts/features/pages/"+name+".yaml", `id: `+id+`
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
	return `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.missing
redirects: []
admin:
  index: []
  pages:
` + admin + `  iframes: []
  popups: []
web-other:
  index: []
  pages:
` + other + `  iframes: []
  popups: []
`
}

func TestFeatureRoutesOwnerClientMismatch(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "feature.pages.account_list", "account_list", "platform.registry.clients.admin")
	writeCapFile(t, root, "contracts/features/routes.yaml", newRouteFixtureDoc(
		"    - {title: \"x\", id: account_list, path: /account, page: feature.pages.account_list, deprecated: false}\n",
		"    - {title: \"x\", id: account_other, path: /other, page: feature.pages.account_list, deprecated: false}\n"))
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	if !strings.Contains(strings.Join(c.errs, "\n"), "owner_client platform.registry.clients.admin must equal route client platform.registry.clients.web-other") {
		t.Fatalf("owner mismatch not reported: %v", c.errs)
	}
}

func TestFeatureRoutes(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "feature.pages.account_list", "account_list", "platform.registry.clients.admin")
	writeCapFile(t, root, "contracts/features/routes.yaml", newRouteFixtureDoc(
		`    - {title: "账号列表", id: account_list, path: /account, page: feature.pages.account_list, deprecated: false}
    - {title: "缺失", id: missing, path: /missing, page: feature.pages.missing, deprecated: false}
    - {title: "形状A", id: shape_a, path: /account/:id, page: feature.pages.account_list, deprecated: false}
    - {title: "形状B", id: shape_b, path: /account/:name, page: feature.pages.account_list, deprecated: false}
    - {title: "重复参数", id: repeated, path: /repeated/:id/:id, page: feature.pages.account_list, deprecated: false}
`, `    - {title: "孤儿", id: orphan, path: /orphan, page: feature.pages.missing, deprecated: false}
`))
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown page target feature.pages.missing",
		"not_found page feature.pages.missing must exist",
		"route pattern /account/:name collides with /account/:id",
		"route path /repeated/:id/:id repeats parameter id",
		"[route-structure]", "[route-redirect]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestFeatureRoutesRequiresWebClient(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "feature.pages.account", "account", "platform.registry.clients.admin")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.not_found
redirects: []
admin:
  index: []
  pages:
    - {title: "x", id: account, path: /account, page: feature.pages.account, deprecated: false}
  iframes: []
  popups: []
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients: {}\n")
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	if !strings.Contains(strings.Join(c.errs, "\n"), "client admin must be registered") {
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
	writeCapFile(t, root, "contracts/platform/quality.yaml", `schema_version: 1
id: platform.quality
summary: "x"
stability: draft
do_not: []
coverage: {}
must_test:
  - { id: x }
  - { id: x }
e2e:
  tool: playwright
  base_url_source: platform.env
forbidden: [x]
gates:
  - { name: x, command: "make missing-target", blocking: true }
`)
	writeCapFile(t, root, "Makefile", "present:\n\ttrue\n")
	c := &Checker{root: root}
	c.checkQuality()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"missing-target", "duplicate id", "[quality-refs]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}

	writeCapFile(t, root, "contracts/platform/quality.yaml", `schema_version: 1
id: platform.quality
summary: "x"
stability: draft
do_not: []
coverage: {}
must_test: [ { id: x } ]
e2e: { tool: playwright, base_url_source: platform.env }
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
	writeTestPageContract(t, root, "feature.pages.account_list", "account_list", "platform.registry.clients.admin")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.missing
redirects: []
admin:
  index: []
  pages:
    - { title: "账号列表", id: account_list, path: /account, page: feature.pages.account_list }
  iframes:
    - { title: "规范", id: account_list, path: /account, iframe: feature.iframes.guide }
  popups: []
web-other:
  index: []
  pages: []
  iframes: []
  popups: []
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"duplicate route id account_list in client admin",
		"duplicate route path /account",
		"unknown iframe target feature.iframes.guide",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestIframeRoutePathCollisionAcrossClients(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.missing
redirects: []
admin:
  index: []
  pages: []
  iframes:
    - { title: "规范", id: guide, path: /account, iframe: feature.iframes.guide }
  popups: []
web-other:
  index: []
  pages:
    - { title: "页面", id: account, path: /account, page: feature.pages.account }
  iframes: []
  popups: []
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "feature.routes")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[route-structure]") || !strings.Contains(got, "duplicate route path /account") {
		t.Fatalf("cross-client iframe path collision not reported:\n%s", got)
	}
}

func TestIframeRouteIDsAreClientScoped(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.missing
redirects: []
admin:
  index: []
  pages: []
  iframes:
    - { title: "管理端规范", id: guide, path: /admin/guide, iframe: feature.iframes.guide }
  popups: []
web-other:
  index: []
  pages: []
  iframes:
    - { title: "网页端规范", id: guide, path: /web/guide, iframe: feature.iframes.guide }
  popups: []
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "feature.routes")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	got := strings.Join(c.errs, "\n")
	if strings.Contains(got, "duplicate route id") || strings.Contains(got, "duplicate route path") {
		t.Fatalf("client-scoped route ids must be reusable across clients:\n%s", got)
	}
}

func TestIframeRouteNamingPatternsAreEnforced(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.missing
redirects: []
admin:
  index: []
  pages: []
  iframes:
    - { title: "规范", id: attachment-guide, path: /guide/:ID, iframe: feature.iframes.guide }
  popups: []
web-other:
  index: []
  pages: []
  iframes: []
  popups: []
`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", "clients:\n  admin: {}\n  web-other: {}\n")
	copyMeta(t, root, "feature.routes")
	c := &Checker{root: root}
	c.checkFeatureRoutes()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[schema.pattern]") || !strings.Contains(got, "routes.yaml.admin.iframes[0].id") || !strings.Contains(got, "routes.yaml.admin.iframes[0].path") {
		t.Fatalf("iframe route naming boundaries not enforced:\n%s", got)
	}
}

func TestFeatureRoutesRejectReservedClientName(t *testing.T) {
	root := t.TempDir()
	writeTestPageContract(t, root, "feature.pages.account_list", "account_list", "platform.registry.clients.codes")
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
not_found: feature.pages.missing
redirects: []
codes: {}
`)
	copyMeta(t, root, "feature.routes")
	copyMeta(t, root, "feature.pages")
	c := &Checker{root: root}
	c.checkFeatureRoutesCross()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[route-structure]") || !strings.Contains(got, "client codes conflicts with a reserved feature.routes field") {
		t.Fatalf("reserved client name not rejected:\n%s", got)
	}
}
