package check

import (
	"strings"
	"testing"
)

func placementFixture(t *testing.T, root, apps, modules, project string) {
	t.Helper()
	writeCapFile(t, root, "contracts/platform/architecture/placement.yaml", `id: platform.architecture.placement
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
apps:
`+apps+`
modules:
  root: `+modules+`
`)
	writeCapFile(t, root, "contracts/project.yaml", project)
}

func placementModules(t *testing.T, root, body string) {
	t.Helper()
	writeCapFile(t, root, "contracts/platform/registry.yaml", `id: platform.registry
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
modules:
`+body+`
`)
}

func TestPlacementContract(t *testing.T) {
	root := repoRoot(t)
	errs := Run(root)
	for _, e := range errs {
		if strings.Contains(e, "[placement-registry]") {
			t.Errorf("platform.architecture.placement rule failed: %s", e)
		}
	}
}

func TestPlacementMissingDir(t *testing.T) {
	root := t.TempDir()
	placementModules(t, root, `  account:
    summary: "x"
    status: planning
`)
	placementFixture(t, root, `  admin:
    dirs:
      - { path: apps/api/missing, scan: true }`, "apps/api/internal/modules", `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[placement-registry]") || !strings.Contains(got, "dir apps/api/missing does not exist") {
		t.Fatalf("missing placement dir not reported: %v", c.errs)
	}
}

func TestPlacementRejectsUnregisteredDir(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/cmd/adminapi/sub/.gitkeep", "")
	placementModules(t, root, `  account:
    summary: "x"
    status: planning
`)
	placementFixture(t, root, `  admin:
    dirs:
      - { path: apps/api/cmd/adminapi, scan: true }`, "apps/api/internal/modules", `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[placement-registry]") || !strings.Contains(got, "has unregistered dir apps/api/cmd/adminapi/sub") {
		t.Fatalf("unregistered placement dir not reported: %v", c.errs)
	}
}

func TestPlacementScanFalseStopsRecursion(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/cmd/adminapi/declared/deep/.gitkeep", "")
	placementModules(t, root, `  account:
    summary: "x"
    status: planning
`)
	placementFixture(t, root, `  admin:
    dirs:
      - { path: apps/api/cmd/adminapi, scan: true }
      - { path: apps/api/cmd/adminapi/declared, scan: false }`, "apps/api/internal/modules", `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if len(c.errs) != 0 {
		t.Fatalf("scan=false boundary must stop recursion: %v", c.errs)
	}
}

func TestPlacementActiveModuleDirRequired(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	placementModules(t, root, `  account:
    summary: "x"
    status: developed
`)
	placementFixture(t, root, `  admin:
    dirs:
      - { path: apps/api/internal/modules, scan: false }`, "apps/api/internal/modules", `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[placement-registry]") || !strings.Contains(got, "module account dir apps/api/internal/modules/account does not exist") {
		t.Fatalf("active module dir not required: %v", c.errs)
	}
}

func TestPlacementPlannedModuleDirOptional(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	placementModules(t, root, `  account:
    summary: "x"
    status: planning
`)
	placementFixture(t, root, `  admin:
    dirs:
      - { path: apps/api/internal/modules, scan: false }`, "apps/api/internal/modules", `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if len(c.errs) != 0 {
		t.Fatalf("planned module dir must be optional: %v", c.errs)
	}
}

func TestPlacementRejectsUnregisteredModuleDir(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/internal/modules/.gitkeep", "")
	writeCapFile(t, root, "apps/api/internal/modules/ghost/.gitkeep", "")
	placementModules(t, root, `  account:
    summary: "x"
    status: planning
`)
	placementFixture(t, root, `  admin:
    dirs:
      - { path: apps/api/internal/modules, scan: false }`, "apps/api/internal/modules", `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[placement-registry]") || !strings.Contains(got, "unregistered module dir apps/api/internal/modules/ghost") {
		t.Fatalf("unregistered module dir not reported: %v", c.errs)
	}
}

func TestPlacementUnknownApp(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/.gitkeep", "")
	placementModules(t, root, `  account:
    summary: "x"
    status: planning
`)
	placementFixture(t, root, `  ghost:
    dirs:
      - { path: apps/api, scan: false }`, "apps/api/internal/modules", `apps: { }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[placement-registry]") || !strings.Contains(got, "app ghost is not declared in project.yaml") {
		t.Fatalf("unknown placement app not reported: %v", c.errs)
	}
}

func TestPlacementRequiresEveryProjectApp(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "apps/api/.gitkeep", "")
	placementModules(t, root, `  account:
    summary: "x"
    status: planning
`)
	placementFixture(t, root, `  admin:
    dirs:
      - { path: apps/api, scan: false }`, "apps/api/internal/modules", `apps:
  admin: { kind: api, client: admin, timeout_ms: 5000, generated: { spec: openapi/admin.yaml } }
  web: { kind: web, routes: feature.routes }
`)
	c := &Checker{root: root}
	c.checkPlacement()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[placement-registry]") || !strings.Contains(got, "project app web is missing from placement") {
		t.Fatalf("missing project app placement not reported: %v", c.errs)
	}
}
