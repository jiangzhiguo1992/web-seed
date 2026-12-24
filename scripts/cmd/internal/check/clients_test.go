package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func clientsFixture(t *testing.T, root, clients string) {
	t.Helper()
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", clients)
}

func moduleRegistry(t *testing.T, root, body string) {
	t.Helper()
	path := filepath.Join(root, "contracts/plug/registry.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", string(raw)+"\nmodules:\n"+body)
}

func TestClientSetIncludesAllStatuses(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ account ] }
  user: { modules: [ account ] }
`)
	c := &Checker{root: root}
	active := c.clientSet()
	if !active["admin"] || !active["user"] {
		t.Fatalf("registered clients = %v, want both", active)
	}
}

func TestClientModuleBindingSymmetry(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ account ] }
`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ admin ]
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
  admin: { modules: [ ghost ] }
`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ admin ]
`)
	c := &Checker{root: root}
	c.checkClientModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[client-module-binding]") || !strings.Contains(got, "client admin references unknown module ghost") {
		t.Fatalf("unknown module not reported: %v", c.errs)
	}
}

func TestClientModuleBindingModuleMissingClient(t *testing.T) {
	root := t.TempDir()
	clientsFixture(t, root, `clients:
  admin: { modules: [ account ] }
`)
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
`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ admin ]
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
`)
	moduleRegistry(t, root, `  account:
    summary: "x"
    clients: [ ghost ]
`)
	c := &Checker{root: root}
	c.checkClientModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[client-module-binding]") || !strings.Contains(got, "module account references unknown client ghost") {
		t.Fatalf("unknown client not reported: %v", c.errs)
	}
}

func TestRegistryMetaProtocolPatternsAndMinItems(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "plug.registry")
	if err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"clients", "modules"} {
		field, ok := contractspec.FindField(schema.Fields, domain)
		if !ok {
			t.Fatalf("missing %s", domain)
		}
		link := "modules"
		if domain == "modules" {
			link = "clients"
		}
		links, ok := contractspec.FindField(field.ItemFields, link)
		if !ok || links.MinItems == nil {
			t.Fatalf("%s.%s must declare min_items: %+v", domain, link, links)
		}
		if n, ok := toInt(links.MinItems); !ok || n != 1 {
			t.Fatalf("%s.%s min_items = %v, want 1", domain, link, links.MinItems)
		}
		protocols, ok := contractspec.FindField(field.ItemFields, "protocols")
		if !ok || protocols.Pattern == "" {
			t.Fatalf("%s.protocols must declare item pattern: %+v", domain, protocols)
		}
		if !strings.HasPrefix(protocols.Pattern, "^biz\\.protocols\\.") {
			t.Fatalf("%s.protocols pattern = %q, want biz.protocols prefix", domain, protocols.Pattern)
		}
	}
}

func TestRegistrySchemaRejectsBadProtocolsAndEmptyBindings(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "plug.registry")
	if err != nil {
		t.Fatal(err)
	}
	newChecker := func() *Checker {
		return &Checker{valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
	}
	clients, _ := contractspec.FindField(schema.Fields, "clients")
	modules, _ := contractspec.FindField(clients.ItemFields, "modules")
	protocols, _ := contractspec.FindField(clients.ItemFields, "protocols")
	c := newChecker()
	c.validateValue([]any{}, modules, "clients.modules")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.range]") {
		t.Fatalf("empty clients.modules accepted: %v", c.errs)
	}
	c = newChecker()
	c.validateValue(map[string]any{"http": []any{"biz.protocols.http.account"}}, protocols, "clients.protocols")
	if len(c.errs) != 0 {
		t.Fatalf("valid protocols pattern rejected: %v", c.errs)
	}
	c = newChecker()
	c.validateValue(map[string]any{"http": []any{"http.account"}}, protocols, "clients.protocols")
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.pattern]") {
		t.Fatalf("invalid protocols value accepted: %v", c.errs)
	}
}

func TestRegistryRequiresDisplayName(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "plug.registry")
	if err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"clients", "modules"} {
		field, ok := contractspec.FindField(schema.Fields, domain)
		if !ok {
			t.Fatalf("missing %s", domain)
		}
		name, ok := contractspec.FindField(field.ItemFields, "name")
		if !ok || !name.Required {
			t.Fatalf("%s item must declare required name: %+v", domain, name)
		}
		c := &Checker{valueTypes: schema.ValueTypes, nodeKinds: schema.NodeKinds, propertyKeys: schema.PropertyKeys}
		c.validateValue(map[string]any{"sample": map[string]any{"summary": "x"}}, field, domain)
		if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[schema.required]") || !strings.Contains(got, "name") {
			t.Fatalf("%s without name accepted: %v", domain, c.errs)
		}
	}
}
