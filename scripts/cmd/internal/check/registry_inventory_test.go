package check

import (
	"strings"
	"testing"
)

func inventoryRegistry(clientBody, moduleBody string) string {
	return `id: platform.registry
summary: "x"
schema_version: 1
stability: draft
do_not: ["x"]
clients:
  admin:
    summary: "管理端"
    status: planning
    modules: [ account ]
` + clientBody + `modules:
  account:
    summary: "x"
    status: planning
    clients: [ admin ]
` + moduleBody
}

func TestInventoryPasses(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", inventoryRegistry(`    pages: [ feature.pages.a ]
    flows: [ feature.flows.a ]
    protocols:
      http: [ cap.protocols.http.a ]
`, `    protocols:
      http: [ cap.protocols.http.a ]
    services: [ cap.services.a ]
    lifecycles: [ cap.lifecycles.a ]
    queries: [ data.queries.a ]
    entities: [ data.entities.a ]
    tables: [ data.tables.a ]
    enums: [ data.enums.a ]
`))
	writeCapFile(t, root, "contracts/features/pages/a.yaml", `id: feature.pages.a
summary: "x"
owner_client: platform.registry.clients.admin
info:
  clients: [ platform.registry.clients.admin ]
`)
	writeCapFile(t, root, "contracts/features/flows/a.yaml", `id: feature.flows.a
summary: "x"
owner_client: platform.registry.clients.admin
info:
  clients: [ platform.registry.clients.admin ]
`)
	writeCapFile(t, root, "contracts/capabilities/protocols/http/a.yaml", `id: cap.protocols.http.a
summary: "x"
owner_client: platform.registry.clients.admin
owner_module: platform.registry.modules.account
mount:
  clients: [ platform.registry.clients.admin ]
`)
	writeCapFile(t, root, "contracts/capabilities/services/a.yaml", "id: cap.services.a\nsummary: \"x\"\nowner_module: platform.registry.modules.account\n")
	writeCapFile(t, root, "contracts/capabilities/lifecycles/a.yaml", "id: cap.lifecycles.a\nsummary: \"x\"\nowner_module: platform.registry.modules.account\n")
	writeCapFile(t, root, "contracts/data/queries/a.yaml", "id: data.queries.a\nsummary: \"x\"\nowner_module: platform.registry.modules.account\n")
	writeCapFile(t, root, "contracts/data/entities/a.yaml", "id: data.entities.a\nsummary: \"x\"\nowner_module: platform.registry.modules.account\n")
	writeCapFile(t, root, "contracts/data/tables/a.yaml", "id: data.tables.a\nsummary: \"x\"\nowner_module: platform.registry.modules.account\n")
	writeCapFile(t, root, "contracts/data/enums/a.yaml", "id: data.enums.a\nsummary: \"x\"\nowner_module: platform.registry.modules.account\n")
	c := &Checker{root: root}
	c.checkModuleInventory()
	c.checkClientInventory()
	if len(c.errs) != 0 {
		t.Fatalf("valid inventory rejected: %v", c.errs)
	}
}

func TestClientInventoryMissingAndDangling(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", inventoryRegistry(`    pages: [ feature.pages.missing ]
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
	writeCapFile(t, root, "contracts/features/pages/a.yaml", `id: feature.pages.a
summary: "x"
owner_client: platform.registry.clients.admin
info:
  clients: [ platform.registry.clients.admin ]
`)
	c := &Checker{root: root}
	c.checkClientInventory()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "feature.pages.missing does not exist") || !strings.Contains(got, "feature.pages.a is missing from clients.*.pages") {
		t.Fatalf("missing/dangling not reported:\n%s", got)
	}
	mustContainRule(t, c.errs, "client-inventory")
}

func TestModuleInventoryOwnerModuleMismatch(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", inventoryRegistry(`    pages: [ ]
    flows: [ ]
    protocols: { }
`, `    protocols: { }
    services: [ cap.services.a ]
    lifecycles: [ ]
    queries: [ ]
    entities: [ ]
    tables: [ ]
    enums: [ ]
`))
	writeCapFile(t, root, "contracts/capabilities/services/a.yaml", "id: cap.services.a\nsummary: \"x\"\nowner_module: platform.registry.modules.common\n")
	c := &Checker{root: root}
	c.checkModuleInventory()
	if !strings.Contains(strings.Join(c.errs, "\n"), "owner_module platform.registry.modules.common does not match module account") {
		t.Fatalf("owner mismatch not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "module-inventory")
}

func TestOwnerClientMustBelongToFileClients(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", inventoryRegistry(`    pages: [ ]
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
	writeCapFile(t, root, "contracts/features/pages/a.yaml", `id: feature.pages.a
summary: "x"
owner_client: platform.registry.clients.admin
info:
  clients: [ platform.registry.clients.web ]
`)
	c := &Checker{root: root}
	c.checkModules()
	if !strings.Contains(strings.Join(c.errs, "\n"), "owner_client platform.registry.clients.admin must be listed in the file's client set") {
		t.Fatalf("owner_client outside client set not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "owner-client")
}

func TestOwnerClientValidation(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", inventoryRegistry(`    pages: [ ]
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
	writeCapFile(t, root, "contracts/features/pages/a.yaml", `id: feature.pages.a
summary: "x"
owner_client: platform.registry.clients.ghost
info:
  clients: [ platform.registry.clients.ghost ]
`)
	c := &Checker{root: root}
	c.checkModules()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "unknown owner_client platform.registry.clients.ghost") {
		t.Fatalf("unknown owner_client not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "owner-client")
}
