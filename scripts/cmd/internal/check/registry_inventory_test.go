package check

import (
	"strings"
	"testing"
)

func inventoryRegistry(clientBody, moduleBody string) string {
	return `id: plug.registry
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
clients:
  admin:
    summary: "管理端"
    modules: [ account ]
` + clientBody + `modules:
  account:
    summary: "x"
    clients: [ admin ]
` + moduleBody
}

func TestInventoryPasses(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", inventoryRegistry(`    pages: [ view.pages.a ]
    flows: [ view.flows.a ]
    protocols:
      http: [ biz.protocols.http.a ]
`, `    protocols:
      http: [ biz.protocols.http.a ]
    services: [ biz.services.a ]
    lifecycles: [ biz.lifecycles.a ]
    queries: [ data.queries.a ]
    entities: [ data.entities.a ]
    tables: [ data.tables.a ]
    enums: [ data.enums.a ]
`))
	writeFixtureFile(t, root, "contracts/view/pages/a.yaml", `id: view.pages.a
summary: "x"
owner_client: plug.registry.clients.admin
info:
`)
	writeFixtureFile(t, root, "contracts/view/flows/a.yaml", `id: view.flows.a
summary: "x"
owner_client: plug.registry.clients.admin
info:
`)
	writeFixtureFile(t, root, "contracts/biz/protocols/http/a.yaml", `id: biz.protocols.http.a
summary: "x"
owner_client: plug.registry.clients.admin
owner_module: plug.registry.modules.account
mount:
`)
	writeFixtureFile(t, root, "contracts/biz/services/a.yaml", "id: biz.services.a\nsummary: \"x\"\nowner_module: plug.registry.modules.account\n")
	writeFixtureFile(t, root, "contracts/biz/lifecycles/a.yaml", "id: biz.lifecycles.a\nsummary: \"x\"\nowner_module: plug.registry.modules.account\n")
	writeFixtureFile(t, root, "contracts/data/queries/a.yaml", "id: data.queries.a\nsummary: \"x\"\nowner_module: plug.registry.modules.account\n")
	writeFixtureFile(t, root, "contracts/data/entities/a.yaml", "id: data.entities.a\nsummary: \"x\"\nowner_module: plug.registry.modules.account\n")
	writeFixtureFile(t, root, "contracts/data/tables/a.yaml", "id: data.tables.a\nsummary: \"x\"\nowner_module: plug.registry.modules.account\n")
	writeFixtureFile(t, root, "contracts/data/enums/a.yaml", "id: data.enums.a\nsummary: \"x\"\nowner_module: plug.registry.modules.account\n")
	c := &Checker{root: root}
	c.checkModuleInventory()
	c.checkClientInventory()
	if len(c.errs) != 0 {
		t.Fatalf("valid inventory rejected: %v", c.errs)
	}
}

func TestClientInventoryMissingAndDangling(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", inventoryRegistry(`    pages: [ view.pages.missing ]
    flows: [ ]
    protocols: { }
`, `    protocols: { }
    services: [ ]
    lifecycles: [ ]
    queries: [ ]
    entities: [ ]
    tables: [ ]
    enums: [ ]
`))
	writeFixtureFile(t, root, "contracts/view/pages/a.yaml", `id: view.pages.a
summary: "x"
owner_client: plug.registry.clients.admin
info:
`)
	c := &Checker{root: root}
	c.checkClientInventory()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "view.pages.missing does not exist") || !strings.Contains(got, "view.pages.a is missing from clients.*.pages") {
		t.Fatalf("missing/dangling not reported:\n%s", got)
	}
	mustContainRule(t, c.errs, "client-inventory")
}

func TestModuleInventoryOwnerModuleMismatch(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", inventoryRegistry(`    pages: [ ]
    flows: [ ]
    protocols: { }
`, `    protocols: { }
    services: [ biz.services.a ]
    lifecycles: [ ]
    queries: [ ]
    entities: [ ]
    tables: [ ]
    enums: [ ]
`))
	writeFixtureFile(t, root, "contracts/biz/services/a.yaml", "id: biz.services.a\nsummary: \"x\"\nowner_module: plug.registry.modules.common\n")
	c := &Checker{root: root}
	c.checkModuleInventory()
	if !strings.Contains(strings.Join(c.errs, "\n"), "owner_module plug.registry.modules.common does not match module account") {
		t.Fatalf("owner mismatch not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "module-inventory")
}

func TestOwnerClientValidation(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", inventoryRegistry(`    pages: [ ]
    flows: [ ]
    protocols: { }
`, `    protocols: { }
    services: [ ]
    lifecycles: [ ]
    queries: [ ]
    entities: [ ]
    tables: [ ]
    enums: [ ]
`))
	writeFixtureFile(t, root, "contracts/view/pages/a.yaml", `id: view.pages.a
summary: "x"
owner_client: plug.registry.clients.ghost
info:
`)
	c := &Checker{root: root}
	c.checkModules()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "unknown owner_client plug.registry.clients.ghost") {
		t.Fatalf("unknown owner_client not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "owner-client")
}

func TestClientInventoryRequiresHTTPProtocolRegistration(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", inventoryRegistry(`    pages: [ ]
    flows: [ ]
    protocols: { }
`, `    protocols: { }
    services: [ ]
    lifecycles: [ ]
    queries: [ ]
    entities: [ ]
    tables: [ ]
    enums: [ ]
`))
	writeFixtureFile(t, root, "contracts/biz/protocols/http/a.yaml", `id: biz.protocols.http.a
summary: "x"
owner_client: plug.registry.clients.admin
owner_module: plug.registry.modules.account
mount:
`)
	c := &Checker{root: root}
	c.checkClientInventory()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "biz.protocols.http.a is missing from clients.*.protocols") {
		t.Fatalf("unregistered HTTP contract not reported:\n%s", got)
	}
	mustContainRule(t, c.errs, "client-inventory")
}
