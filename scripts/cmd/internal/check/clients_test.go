package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func clientsFixture(t *testing.T, root, clients, project string) {
	t.Helper()
	writeCapFile(t, root, "contracts/platform/registry.yaml", clients)
	writeCapFile(t, root, "contracts/project.yaml", project)
}

func moduleRegistry(t *testing.T, root, body string) {
	t.Helper()
	path := filepath.Join(root, "contracts/platform/registry.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeCapFile(t, root, "contracts/platform/registry.yaml", string(raw)+"\nmodules:\n"+body)
}

func TestActiveClientsExcludePlanned(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ platform.registry.modules.account ] }
  user: { status: planned, modules: [ platform.registry.modules.account ] }
`, `apps: { }`)
	c := &Checker{root: root}
	active := c.activeClients()
	if !active["admin"] || active["user"] {
		t.Fatalf("active clients = %v, want only admin", active)
	}
}

func TestClientModuleBindingSymmetry(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ platform.registry.modules.account ] }
`, `apps: { }`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ platform.registry.clients.admin ]
`)
	c := &Checker{root: root}
	c.checkClientModules()
	if len(c.errs) != 0 {
		t.Fatalf("symmetric client/module binding rejected: %v", c.errs)
	}
}

func TestClientModuleBindingUnknownModule(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ platform.registry.modules.ghost ] }
`, `apps: { }`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ platform.registry.clients.admin ]
`)
	c := &Checker{root: root}
	c.checkClientModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[client-module-binding]") || !strings.Contains(got, "client admin references unknown module platform.registry.modules.ghost") {
		t.Fatalf("unknown module not reported: %v", c.errs)
	}
}

func TestClientModuleBindingModuleMissingClient(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ platform.registry.modules.account ] }
`, `apps: { }`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ ]
`)
	c := &Checker{root: root}
	c.checkClientModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[client-module-binding]") || !strings.Contains(got, "module account must list client admin in clients") {
		t.Fatalf("module missing client not reported: %v", c.errs)
	}
}

func TestClientModuleBindingClientMissingModule(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ ] }
`, `apps: { }`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ platform.registry.clients.admin ]
`)
	c := &Checker{root: root}
	c.checkClientModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[client-module-binding]") || !strings.Contains(got, "client admin must list module account in modules") {
		t.Fatalf("client missing module not reported: %v", c.errs)
	}
}

func TestClientModuleBindingUnknownClient(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ ] }
`, `apps: { }`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ platform.registry.clients.ghost ]
`)
	c := &Checker{root: root}
	c.checkClientModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[client-module-binding]") || !strings.Contains(got, "module account references unknown client ghost") {
		t.Fatalf("unknown client not reported: %v", c.errs)
	}
}
