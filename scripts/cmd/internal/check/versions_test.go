package check

import (
	"strings"
	"testing"
)

const versionsTestContract = `id: platform.versions
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
toolchains:
  - { name: go, version: "1.27.0", manifests: [ "go.mod" ] }
  - { name: node, version: "26", manifests: [ "package.json" ] }
  - { name: pnpm, version: "1.2.3", manifests: [ "package.json" ] }
images: [ ]
libraries:
  - { ecosystem: go, name: "example.com/lib", version: "v1.0.0", manifests: [ "go.mod" ] }
  - { ecosystem: npm, name: "vue", version: "^3.5.0", manifests: [ "package.json" ] }
`

func versionsFixture(t *testing.T, contract string) string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/versions.yaml", contract)
	writeCapFile(t, root, "go.mod", "module example.com/demo\n\ngo 1.27.0\n\nrequire example.com/lib v1.0.0\n")
	writeCapFile(t, root, "package.json", `{
  "name": "demo",
  "packageManager": "pnpm@1.2.3",
  "engines": { "node": ">=26" },
  "dependencies": { "vue": "^3.5.0" }
}`)
	return root
}

func TestVersionsValidFixture(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	c := &Checker{root: root}
	c.checkVersions()
	if len(c.errs) != 0 {
		t.Fatalf("valid versions fixture reported: %v", c.errs)
	}
}

func TestVersionsToolchainMismatch(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "go.mod", "module example.com/demo\n\ngo 1.26.0\n\nrequire example.com/lib v1.0.0\n")
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-toolchain]") || !strings.Contains(got, "declares go 1.26.0") {
		t.Fatalf("toolchain mismatch not reported: %v", c.errs)
	}
}

func TestVersionsNvmrcDiscovery(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "apps/web/.nvmrc", "26\n")
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-toolchain]") || !strings.Contains(got, "apps/web/.nvmrc is not listed") {
		t.Fatalf("unlisted nested .nvmrc not reported: %v", c.errs)
	}
	contract := strings.Replace(versionsTestContract, `name: node, version: "26", manifests: [ "package.json" ]`, `name: node, version: "26", manifests: [ "apps/web/.nvmrc", "package.json" ]`, 1)
	writeCapFile(t, root, "contracts/platform/versions.yaml", contract)
	c = &Checker{root: root}
	c.checkVersions()
	for _, e := range c.errs {
		if strings.Contains(e, "[versions-toolchain]") {
			t.Fatalf("listed nested .nvmrc reported: %s", e)
		}
	}
}

func TestVersionsImageCoverage(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "deploys/web/Dockerfile", "FROM node:20-alpine AS build\n")
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-image]") || !strings.Contains(got, "node:20-alpine") {
		t.Fatalf("unregistered image not reported: %v", c.errs)
	}
	contract := strings.Replace(versionsTestContract, "images: [ ]", "images:\n  - { name: node, version: \"20-alpine\", manifests: [ \"deploys/web/Dockerfile\" ] }", 1)
	writeCapFile(t, root, "contracts/platform/versions.yaml", contract)
	c.errs = nil
	c.checkVersions()
	if strings.Contains(strings.Join(c.errs, "\n"), "[versions-image]") {
		t.Fatalf("registered image still reported: %v", c.errs)
	}
}

func TestVersionsImageMustBePinned(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "deploys/web/Dockerfile", "FROM node\n")
	c := &Checker{root: root}
	c.checkVersions()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[versions-image]") || !strings.Contains(got, "has no explicit tag") {
		t.Fatalf("unpinned image not reported: %v", c.errs)
	}
}

func TestVersionsLibraryMismatchAndMissing(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "package.json", `{
  "name": "demo",
  "packageManager": "pnpm@1.2.3",
  "engines": { "node": ">=26" },
  "dependencies": { "vue": "^3.4.0", "evil": "1.0.0" }
}`)
	c := &Checker{root: root}
	c.checkVersions()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[versions-library]", "vue in package.json is ^3.4.0, matrix says ^3.5.0",
		"declares evil 1.0.0 but platform.versions.libraries has no matching row",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestVersionsArchitectureCoverage(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "contracts/platform/architecture/dependencies.yaml", `id: platform.architecture.dependencies
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
layers:
  - { name: app, language: go, in: "src/**", may_use: [ ], packages: [ "std", "example.com/unversioned" ] }
forbidden_imports: [ ]
`)
	c := &Checker{root: root}
	c.checkVersions()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[versions-coverage]") || !strings.Contains(got, "example.com/unversioned") {
		t.Fatalf("unversioned architecture package not reported: %v", c.errs)
	}
}

func TestVersionsContractOnRepo(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkVersions()
	for _, e := range c.errs {
		if strings.Contains(e, "[versions-") {
			t.Fatalf("platform.versions failed: %s", e)
		}
	}
}

func TestVersionsReportOnRepo(t *testing.T) {
	report, hints := VersionReport(repoRoot(t))
	if len(hints) != 0 {
		t.Fatalf("versions report found drift on repo: %v", hints)
	}
	for _, want := range []string{"工具链:", "go 1.27.0", "node 26", "pnpm 12.18.0", "镜像:", "postgres:17-alpine", "依赖库:"} {
		if !strings.Contains(report, want) {
			t.Fatalf("versions report missing %q:\n%s", want, report)
		}
	}
}

func TestVersionsReportGivesActionableHints(t *testing.T) {
	root := versionsFixture(t, versionsTestContract)
	writeCapFile(t, root, "package.json", `{
  "name": "demo",
  "packageManager": "pnpm@1.2.3",
  "engines": { "node": ">=26" },
  "dependencies": { "vue": "^3.4.0", "evil": "2.0.0" }
}`)
	_, hints := VersionReport(root)
	got := strings.Join(hints, "\n")
	for _, want := range []string{
		"[versions-library]",
		"升级时同步该行 version 或回退 manifest",
		`{ ecosystem: npm, name: "evil", version: "2.0.0", manifests: ["package.json"] }`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing actionable hint %q in:\n%s", want, got)
		}
	}
}
