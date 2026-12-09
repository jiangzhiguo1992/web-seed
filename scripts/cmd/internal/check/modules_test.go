package check

import (
	"strings"
	"testing"
)

func TestModuleRegistryOwnerModuleUsesModules(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", `id: platform.registry
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  account:
    summary: "x"
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", "owner_module: platform.registry.modules.ghost\n")
	c := &Checker{root: root}
	c.checkModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "unknown owner_module platform.registry.modules.ghost") {
		t.Fatalf("unknown owner_module not reported: %v", c.errs)
	}
}
