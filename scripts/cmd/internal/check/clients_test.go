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
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [], files: [] }
    web: { dirs: [], files: [] }
items:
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
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [], files: [] }
    web: { dirs: [], files: [] }
items:
  admin:
    apps: { api: { app: admin } }
  user:
    status: planned
    apps: { web: { app: user } }
    apis: [ admin ]
    dirs: [ apps/web/user/src ]
    files: [ apps/web/user/package.json ]
`, `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	if len(c.errs) != 0 {
		t.Fatalf("planned client must skip app binding and existence checks: %v", c.errs)
	}
}

func TestClientRegistryWebRequiresAPIs(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [], files: [] }
    web: { dirs: [], files: [] }
items:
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

func TestClientRegistryActiveLayoutMustExist(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/.keep", "")
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [ apps/api/internal/platform ], files: [ apps/api/go.mod ] }
    web: { dirs: [], files: [] }
items:
  admin:
    apps: { api: { app: admin } }
    dirs: [ apps/api/missing ]
`, `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"dir apps/api/internal/platform does not exist",
		"file apps/api/go.mod does not exist",
		"dir apps/api/missing does not exist",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestClientRegistryAPIAppClientMustEqualItem(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [], files: [] }
    web: { dirs: [], files: [] }
items:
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

func TestClientRegistryRejectsUnregisteredFile(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/cmd/adminapi/main.go", "package main\n")
	writeCapFile(t, root, "apps/api/cmd/adminapi/extra.go", "package main\n")
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [], files: [] }
    web: { dirs: [], files: [] }
items:
  admin:
    apps: { api: { app: admin } }
    dirs:
      - { path: apps/api/cmd/adminapi, scan: true }
    files:
      - apps/api/cmd/adminapi/main.go
`, `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[client-registry]") || !strings.Contains(got, "unregistered file apps/api/cmd/adminapi/extra.go") {
		t.Fatalf("unregistered client file not reported: %v", c.errs)
	}
}

func TestClientRegistryRejectsUnregisteredDir(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/cmd/adminapi/main.go", "package main\n")
	writeCapFile(t, root, "apps/api/cmd/adminapi/sub/.gitkeep", "")
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [], files: [] }
    web: { dirs: [], files: [] }
items:
  admin:
    apps: { api: { app: admin } }
    dirs:
      - { path: apps/api/cmd/adminapi, scan: true }
    files:
      - apps/api/cmd/adminapi/main.go
`, `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[client-registry]") || !strings.Contains(got, "unregistered dir apps/api/cmd/adminapi/sub") {
		t.Fatalf("unregistered client dir not reported: %v", c.errs)
	}
}

func TestClientRegistryScanFalseSkipsReverse(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/cmd/adminapi/main.go", "package main\n")
	writeCapFile(t, root, "apps/api/cmd/adminapi/extra.go", "package main\n")
	clientsFixture(t, root, `clients:
  defaults:
    api: { dirs: [], files: [] }
    web: { dirs: [], files: [] }
items:
  admin:
    apps: { api: { app: admin } }
    dirs:
      - { path: apps/api/cmd/adminapi, scan: false }
    files:
      - apps/api/cmd/adminapi/main.go
`, `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkClientRegistry()
	if len(c.errs) != 0 {
		t.Fatalf("scan=false dir must skip reverse check: %v", c.errs)
	}
}
