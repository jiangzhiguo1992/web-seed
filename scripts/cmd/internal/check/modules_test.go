package check

import (
	"strings"
	"testing"
)

func TestModuleRegistryLayout(t *testing.T) {
	root := repoRoot(t)
	errs := Run(root)
	for _, e := range errs {
		if strings.Contains(e, "[module-registry]") {
			t.Errorf("platform.modules layout rule failed: %s", e)
		}
	}
}

func TestModuleRegistryRejectsMissingDir(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  dirs: [ apps/api/internal/modules ]
  files: [ ]
items:
  - name: missing
    summary: "x"
    dirs: [ apps/api/internal/modules/missing ]
    files: [ apps/api/internal/modules/missing/missing.go ]
`)
	c := &Checker{root: root}
	c.checkModuleLayout()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[module-registry]") || !strings.Contains(got, "dir apps/api/internal/modules/missing does not exist") {
		t.Fatalf("missing module dir not reported: %v", c.errs)
	}
}

func TestModuleRegistryPlannedSkipsExistence(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  dirs: [ apps/api/internal/modules ]
  files: [ ]
items:
  - name: planned
    summary: "x"
    status: planned
    dirs: [ apps/api/internal/modules/planned ]
    files: [ apps/api/internal/modules/planned/planned.go ]
`)
	c := &Checker{root: root}
	c.checkModuleLayout()
	if len(c.errs) != 0 {
		t.Fatalf("planned module must skip existence checks: %v", c.errs)
	}
}

func TestModuleRegistryFileOutsideDirs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  dirs: [ apps/api/internal/modules ]
  files: [ ]
items:
  - name: outside
    summary: "x"
    status: planned
    dirs: [ apps/api/internal/modules/outside ]
    files: [ apps/api/internal/elsewhere/outside.go ]
`)
	c := &Checker{root: root}
	c.checkModuleLayout()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[module-registry]") || !strings.Contains(got, "is not under the module dir") {
		t.Fatalf("module file outside dirs not reported: %v", c.errs)
	}
}

func TestModuleRegistryOwnerModuleUsesItems(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  dirs: [ apps/api/internal/modules ]
  files: [ ]
items:
  - name: account
    summary: "x"
    dirs: [ apps/api/internal/modules/account ]
    files: [ apps/api/internal/modules/account/account.go ]
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", "owner_module: ghost\n")
	c := &Checker{root: root}
	c.checkModules()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "unknown owner_module ghost") {
		t.Fatalf("unknown owner_module not reported: %v", c.errs)
	}
}

func TestModuleRegistryDirOutsideBase(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  dirs: [ apps/api/internal/modules ]
  files: [ ]
items:
  - name: outside
    summary: "x"
    status: planned
    dirs: [ apps/api/elsewhere ]
    files: [ apps/api/elsewhere/outside.go ]
`)
	c := &Checker{root: root}
	c.checkModuleLayout()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[module-registry]") || !strings.Contains(got, "is not under modules.dirs") {
		t.Fatalf("module dir outside base not reported: %v", c.errs)
	}
}

func TestModuleRegistryRejectsUnregisteredFile(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "apps/api/internal/modules/account/account.go", "package account\n")
	writeCapFile(t, root, "apps/api/internal/modules/account/extra.go", "package account\n")
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  dirs: [ apps/api/internal/modules ]
  files: [ ]
items:
  - name: account
    summary: "x"
    dirs: [ apps/api/internal/modules/account ]
    files: [ apps/api/internal/modules/account/account.go ]
`)
	c := &Checker{root: root}
	c.checkModuleLayout()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[module-registry]") || !strings.Contains(got, "unregistered file apps/api/internal/modules/account/extra.go") {
		t.Fatalf("unregistered module file not reported: %v", c.errs)
	}
}

func TestModuleRegistryRejectsUnregisteredModuleDir(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "apps/api/internal/modules/ghost/ghost.go", "package ghost\n")
	writeCapFile(t, root, "contracts/platform/registry/modules.yaml", `id: platform.modules
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
  dirs: [ apps/api/internal/modules ]
  files: [ ]
items:
  - name: account
    summary: "x"
    status: planned
    dirs: [ apps/api/internal/modules/account ]
    files: [ apps/api/internal/modules/account/account.go ]
`)
	c := &Checker{root: root}
	c.checkModuleLayout()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[module-registry]") || !strings.Contains(got, "unregistered module dir apps/api/internal/modules/ghost") {
		t.Fatalf("unregistered module dir not reported: %v", c.errs)
	}
}
