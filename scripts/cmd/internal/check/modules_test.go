package check

import (
	"strings"
	"testing"
)

func TestModuleRegistryOwnerModuleUsesItems(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
items:
  - name: account
    summary: "x"
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", "owner_module: ghost\n")
	c := &Checker{root: root}
	c.checkModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "unknown owner_module ghost") {
		t.Fatalf("unknown owner_module not reported: %v", c.errs)
	}
}
