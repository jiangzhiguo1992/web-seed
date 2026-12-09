package check

import (
	"strings"
	"testing"
)

func clientsFixture(t *testing.T, root, clients, project string) {
	t.Helper()
	writeCapFile(t, root, "contracts/platform/registry/clients.yaml", clients)
	writeCapFile(t, root, "contracts/project.yaml", project)
}

func TestClientRegistryMergedTerminal(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `items:
  admin:
    apps:
      api: { app: admin }
      web: { app: admin-web }
    apis: [ admin ]
`, `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
  admin-web: { kind: web, routes: feature.routes }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	if len(c.errs) != 0 {
		t.Fatalf("merged api/web terminal rejected: %v", c.errs)
	}
}

func TestClientRegistryPlannedSkipsBinding(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `items:
  admin:
    apps: { api: { app: admin } }
  user:
    status: planned
    apps: { web: { app: user } }
    apis: [ admin ]
`, `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	if len(c.errs) != 0 {
		t.Fatalf("planned client must skip app binding checks: %v", c.errs)
	}
}

func TestClientRegistryWebRequiresAPIs(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `items:
  web:
    apps: { web: { app: web } }
`, `apps:
  web: { kind: web, routes: feature.routes }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[client-registry]") || !strings.Contains(got, "requires non-empty apis") {
		t.Fatalf("web client without apis not reported: %v", c.errs)
	}
}

func TestClientRegistryAPIAppClientMustEqualItem(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `items:
  admin:
    apps: { api: { app: admin } }
`, `apps:
  admin: { kind: api, client: other, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, `must declare client "admin"`) {
		t.Fatalf("api app client mismatch not reported: %v", c.errs)
	}
}
