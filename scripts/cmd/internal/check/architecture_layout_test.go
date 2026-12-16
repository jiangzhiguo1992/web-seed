package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const layoutTestContract = `id: platform.architecture.layout
summary: "x"
schema_version: 1
stability: draft
do_not: [ "x" ]
root:
  entries: [ "allowed.txt", "apps", "contracts" ]
  local: [ ".local" ]
ignore: [ "**/.gitkeep" ]
fixed:
  - { path: "allowed.txt", kind: file }
modules:
  root: "apps/modules"
zones:
  - path: "apps/modules"
    policy: closed
    allow: [ "m1" ]
  - path: "apps/modules/m1"
    policy: open
    recursive: true
    files: [ "**/*.go" ]
    dirs: [ "**" ]
relations:
  - kind: associates
    from: [ "allowed.txt" ]
    to: [ "apps/modules/m1" ]
`

func layoutFixture(t *testing.T, contract string) string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "allowed.txt", "x")
	writeCapFile(t, root, "apps/modules/m1/main.go", "package m1\n")
	writeCapFile(t, root, "apps/modules/m1/.gitkeep", "")
	writeCapFile(t, root, "contracts/platform/registry.yaml", `modules:
  m1:
    summary: "x"
`)
	writeCapFile(t, root, "contracts/platform/architecture/layout.yaml", contract)
	return root
}

func TestLayoutValidFixture(t *testing.T) {
	root := layoutFixture(t, layoutTestContract)
	c := &Checker{root: root}
	c.checkLayout()
	if len(c.errs) != 0 {
		t.Fatalf("valid layout fixture reported: %v", c.errs)
	}
}

func TestLayoutRootRejectsUnexpectedEntry(t *testing.T) {
	root := layoutFixture(t, layoutTestContract)
	writeCapFile(t, root, "node_modules/leftover/index.js", "")
	writeCapFile(t, root, "compose.yaml", "services: {}\n")
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[layout-root]") || !strings.Contains(got, "node_modules") || !strings.Contains(got, "compose.yaml") {
		t.Fatalf("unexpected root entries not reported: %v", c.errs)
	}
	// .local 是允许存在的本地条目，不报错。
	writeCapFile(t, root, ".local", "x")
	c.errs = nil
	c.checkLayout()
	if strings.Contains(strings.Join(c.errs, "\n"), ".local") {
		t.Fatalf("local entry must be allowed: %v", c.errs)
	}
}

func TestLayoutFixedAndZones(t *testing.T) {
	root := layoutFixture(t, layoutTestContract)
	if err := os.Remove(filepath.Join(root, "allowed.txt")); err != nil {
		t.Fatal(err)
	}
	writeCapFile(t, root, "apps/modules/m1/bad.txt", "x")
	writeCapFile(t, root, "apps/modules/m1/nested/deep/x.go", "package deep\n")
	writeCapFile(t, root, "apps/modules/m1/nested/deep/bad.md", "x")
	writeCapFile(t, root, "contracts/evil.txt", "x")
	writeCapFile(t, root, "contracts/ok.yaml", "x: 1\n")
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[layout-fixed]", "fixed path allowed.txt does not exist",
		"[layout-zone]", "file apps/modules/m1/bad.txt is not allowed",
		"file apps/modules/m1/nested/deep/bad.md is not allowed",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	// contracts 不是 zone：新增文件不会被 layout-zone 报错（由契约索引/类型约束负责）。
	if strings.Contains(got, "contracts/evil.txt") || strings.Contains(got, "contracts/ok.yaml") {
		t.Fatalf("unzoned contracts directory must not be judged by layout zones: %s", got)
	}
}

func TestLayoutClosedZoneAndModuleRegistry(t *testing.T) {
	root := layoutFixture(t, layoutTestContract)
	writeCapFile(t, root, "apps/modules/ghost/main.go", "package ghost\n")
	writeCapFile(t, root, "apps/modules/stray.go", "package stray\n")
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{"undeclared entry \"ghost\"", "unregistered module dir apps/modules/ghost", "unexpected file in modules root apps/modules/stray.go"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestLayoutRelations(t *testing.T) {
	contract := strings.Replace(layoutTestContract, `  - kind: associates
    from: [ "allowed.txt" ]
    to: [ "apps/modules/m1" ]
`, `  - kind: derives
    from: [ "allowed.txt" ]
    to: [ "apps/modules/m1/**" ]
    command: "make missing-target"
  - kind: associates
    from: [ "does-not-exist/**" ]
    to: [ "allowed.txt" ]
`, 1)
	root := layoutFixture(t, contract)
	writeCapFile(t, root, "Makefile", "present:\n\ttrue\n")
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[layout-relation]",
		`command target missing-target is not in Makefile`,
		"pattern does-not-exist/** matches no existing path",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestLayoutContractOnRepo(t *testing.T) {
	root := repoRoot(t)
	c := &Checker{root: root}
	c.checkLayout()
	for _, e := range c.errs {
		if strings.Contains(e, "[layout-") {
			t.Fatalf("platform.architecture.layout failed: %s", e)
		}
	}
}

func TestLayoutHardeningInvalidGlob(t *testing.T) {
	contract := strings.Replace(layoutTestContract, `ignore: [ "**/.gitkeep" ]`, `ignore: [ "**/[bad" ]`, 1)
	root := layoutFixture(t, contract)
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[layout-zone]") || !strings.Contains(got, "ignore pattern") {
		t.Fatalf("invalid ignore glob not reported: %v", c.errs)
	}
	contract = strings.Replace(layoutTestContract, `files: [ "**/*.go" ]`, `files: [ "**/[bad.go" ]`, 1)
	root = layoutFixture(t, contract)
	c = &Checker{root: root}
	c.checkLayout()
	got = strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[layout-zone]") || !strings.Contains(got, "not a valid repo-relative glob") {
		t.Fatalf("invalid zone file glob not reported: %v", c.errs)
	}
}

func TestLayoutWildcardZoneMustMatchDirectory(t *testing.T) {
	contract := strings.Replace(layoutTestContract, "relations:\n", "  - path: \"apps/missing-*\"\n    policy: open\n    files: [ \"**\" ]\n    dirs: [ \"**\" ]\nrelations:\n", 1)
	root := layoutFixture(t, contract)
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[layout-zone]") || !strings.Contains(got, "matches no directory") {
		t.Fatalf("empty wildcard zone not reported: %v", c.errs)
	}
}

func TestLayoutDeriveCommandMustBeWiredIntoGen(t *testing.T) {
	contract := layoutTestContract + `  - kind: derives
    from: [ "allowed.txt" ]
    to: [ "apps/modules/m1/main.go" ]
    command: "make present"
`
	root := layoutFixture(t, contract)
	writeCapFile(t, root, "Makefile", "present:\n\ttrue\n")
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	if !strings.Contains(got, "[layout-relation]") || !strings.Contains(got, "target present is not wired into make gen") || !strings.Contains(got, "must be a contracts/ source pattern") {
		t.Fatalf("isolated generator target not reported: %v", c.errs)
	}
}

func TestLayoutIgnoredDeriveTargetNeedNotExist(t *testing.T) {
	contract := strings.Replace(layoutTestContract, `ignore: [ "**/.gitkeep" ]`, `ignore: [ "**/.gitkeep", "**/build/**" ]`, 1)
	contract = strings.Replace(contract, "relations:\n", `  - kind: derives
    from: [ "contracts/platform/dummy.yaml" ]
    to: [ "build/contracts/env.example" ]
    command: "make gen-env"
`, 1)
	root := layoutFixture(t, contract)
	writeCapFile(t, root, "contracts/platform/dummy.yaml", "x: 1\n")
	writeCapFile(t, root, "Makefile", "gen:\n\t$(MAKE) gen-env\ngen-env:\n\t@true\n")
	c := &Checker{root: root}
	c.checkLayout()
	got := strings.Join(c.errs, "\n")
	if strings.Contains(got, "[layout-relation]") {
		t.Fatalf("ignored build target must be allowed to be absent: %v", c.errs)
	}
}
