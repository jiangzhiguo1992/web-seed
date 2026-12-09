package check

import (
	"strings"
	"testing"
)

func TestArchitectureModuleDependencies(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/registry.yaml", "modules:\n  x:\n    summary: \"x\"\n")
	writeCapFile(t, root, "contracts/platform/architecture/go_arch.yaml", `layers: [ { name: platform, in: "internal/platform/**" } ]
rules: { platform: { may_depend_on: [ platform ] } }
module_dependencies: { }
forbidden_imports: [ ]
`)
	c := &Checker{root: root}
	c.checkArchitecture()
	if !strings.Contains(strings.Join(c.errs, "\n"), "[architecture-module-deps]") {
		t.Fatalf("missing module deps error: %v", c.errs)
	}
}
