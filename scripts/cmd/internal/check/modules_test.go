package check

import (
	"strings"
	"testing"
)

func TestModuleRegistryOwnerModuleUsesModules(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/plug/registry.yaml", `id: plug.registry
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  Account:
    summary: "x"
`)
	writeFixtureFile(t, root, "contracts/biz/services/x.yaml", "owner_module: plug.registry.modules.ghost\n")
	c := &Checker{root: root}
	c.checkModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "unknown owner_module plug.registry.modules.ghost") {
		t.Fatalf("unknown owner_module not reported: %v", c.errs)
	}
}
