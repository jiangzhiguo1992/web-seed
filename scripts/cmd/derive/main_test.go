package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testProject = `id: project
schema_version: 1
stability: draft
project:
  name: web-seed
  display_name: "Web Seed"
  description: "template"
  version: 0.1.0
  license: MIT
defaults:
  timezone: UTC
  locale: zh-CN
  locales: [ zh-CN ]
  currency: CNY
apps:
  admin:
    kind: api
    description: "admin"
derive:
  go:
    module: github.com/yourorg/web-seed/apps/api
    version: "1.27"
  web:
    package_scope: "@webseed"
    node_version: "26"
    package_manager: pnpm
    package_manager_version: "12.18.0"
  replace:
    - { from: "github.com/yourorg/web-seed", to: "<your-module>" }
    - { from: "@webseed", to: "<your-scope>" }
    - { from: "web-seed", to: "<your-project>" }
  delete_after_derive:
    - docs/old.md
`

func writeTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func testConfig(root string) config {
	return config{
		Root:    root,
		Project: "demo-app",
		Module:  "github.com/acme/demo/apps/api",
		Scope:   "@demo",
		Now:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
}

func TestRunReplacesDeletesAndWritesDerived(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "contracts/project.yaml", testProject)
	writeTestFile(t, root, "apps/api/go.mod", "module github.com/yourorg/web-seed/apps/api\n")
	writeTestFile(t, root, "apps/web/package.json", `{"name":"@webseed/admin"}`+"\n")
	writeTestFile(t, root, "docs/index.md", "# web-seed\n")
	writeTestFile(t, root, "docs/old.md", "delete me\n")
	binary := []byte("bin\x00web-seed")
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "assets/logo.bin"), binary, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run(testConfig(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, root, "apps/api/go.mod"); !strings.Contains(got, "github.com/acme/demo/apps/api") {
		t.Fatalf("go.mod not replaced: %s", got)
	}
	if got := readTestFile(t, root, "apps/web/package.json"); !strings.Contains(got, "@demo/admin") {
		t.Fatalf("package.json not replaced: %s", got)
	}
	if got := readTestFile(t, root, "docs/index.md"); got != "# demo-app\n" {
		t.Fatalf("docs not replaced: %q", got)
	}
	project := readTestFile(t, root, "contracts/project.yaml")
	for _, want := range []string{"name: demo-app", `display_name: "Demo App"`, "module: github.com/acme/demo/apps/api", `package_scope: "@demo"`} {
		if !strings.Contains(project, want) {
			t.Fatalf("project.yaml missing %q:\n%s", want, project)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "docs/old.md")); !os.IsNotExist(err) {
		t.Fatalf("delete_after_derive not removed: %v", err)
	}
	derived := readTestFile(t, root, "docs/DERIVED.md")
	for _, want := range []string{"来源模板: web-seed 0.1.0", "目标项目: demo-app", "github.com/acme/demo/apps/api", "@demo", "2026-01-02"} {
		if !strings.Contains(derived, want) {
			t.Fatalf("DERIVED.md missing %q:\n%s", want, derived)
		}
	}
	if got, err := os.ReadFile(filepath.Join(root, "assets/logo.bin")); err != nil || !bytes.Equal(got, binary) {
		t.Fatalf("binary file must not be rewritten: %v %q", err, got)
	}
}

func TestRunDryRunWritesNothing(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "contracts/project.yaml", testProject)
	writeTestFile(t, root, "docs/index.md", "# web-seed\n")
	writeTestFile(t, root, "docs/old.md", "delete me\n")
	cfg := testConfig(root)
	cfg.DryRun = true
	if err := run(cfg); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, root, "docs/index.md"); got != "# web-seed\n" {
		t.Fatalf("dry-run wrote files: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "docs/old.md")); err != nil {
		t.Fatalf("dry-run deleted files: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs/DERIVED.md")); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote DERIVED.md: %v", err)
	}
}

func TestRunRejectsEscapingDeletePath(t *testing.T) {
	root := t.TempDir()
	body := strings.Replace(testProject, "    - docs/old.md", "    - ../escape", 1)
	writeTestFile(t, root, "contracts/project.yaml", body)
	if err := run(testConfig(root)); err == nil || !strings.Contains(err.Error(), "must stay inside the repo") {
		t.Fatalf("escaping delete path not rejected: %v", err)
	}
}

func TestRunRejectsSymlinkedDeleteParent(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "contracts/project.yaml", testProject)
	outside := t.TempDir()
	writeTestFile(t, outside, "old.md", "outside\n")
	if err := os.Symlink(outside, filepath.Join(root, "docs")); err != nil {
		t.Fatal(err)
	}
	err := run(testConfig(root))
	if err == nil || !strings.Contains(err.Error(), "must stay inside the repo") {
		t.Fatalf("symlinked delete parent not rejected: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "old.md")); statErr != nil {
		t.Fatalf("outside file was removed: %v", statErr)
	}
	if got := readTestFile(t, root, "contracts/project.yaml"); !strings.Contains(got, "name: web-seed") {
		t.Fatalf("failed run must not rewrite files first:\n%s", got)
	}
}

func TestRunRejectsSymlinkedDerivedWrite(t *testing.T) {
	root := t.TempDir()
	project := strings.Replace(testProject, "  delete_after_derive:\n    - docs/old.md\n", "  delete_after_derive: []\n", 1)
	writeTestFile(t, root, "contracts/project.yaml", project)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "docs")); err != nil {
		t.Fatal(err)
	}
	err := run(testConfig(root))
	if err == nil || !strings.Contains(err.Error(), "must stay inside the repo") {
		t.Fatalf("symlinked docs write not rejected: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "DERIVED.md")); !os.IsNotExist(statErr) {
		t.Fatalf("DERIVED.md escaped the repo: %v", statErr)
	}
}

func TestRunSkipsSymlinkedFiles(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "contracts/project.yaml", testProject)
	outside := t.TempDir()
	writeTestFile(t, outside, "linked.txt", "web-seed\n")
	if err := os.Symlink(filepath.Join(outside, "linked.txt"), filepath.Join(root, "linked.txt")); err != nil {
		t.Fatal(err)
	}
	if err := run(testConfig(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, outside, "linked.txt"); got != "web-seed\n" {
		t.Fatalf("symlink target was rewritten: %q", got)
	}
}

func TestRunSkipsLocalEnvFiles(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "contracts/project.yaml", testProject)
	writeTestFile(t, root, ".env.local", "PROJECT=web-seed\n")
	writeTestFile(t, root, ".env.example", "PROJECT=web-seed\n")
	if err := run(testConfig(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, root, ".env.local"); got != "PROJECT=web-seed\n" {
		t.Fatalf(".env.local must not be rewritten: %q", got)
	}
	if got := readTestFile(t, root, ".env.example"); !strings.Contains(got, "PROJECT=demo-app") {
		t.Fatalf(".env.example must be rewritten: %q", got)
	}
}

func TestRunSkipsHardlinkedFile(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "contracts/project.yaml", testProject)
	outside := t.TempDir()
	writeTestFile(t, outside, "hard.txt", "web-seed\n")
	if err := os.Link(filepath.Join(outside, "hard.txt"), filepath.Join(root, "hard.txt")); err != nil {
		t.Skipf("hardlink not supported: %v", err)
	}
	if err := run(testConfig(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, outside, "hard.txt"); got != "web-seed\n" {
		t.Fatalf("hardlinked file was rewritten: %q", got)
	}
}

func TestRunSkipsOversizedFile(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "contracts/project.yaml", testProject)
	writeTestFile(t, root, "big.txt", strings.Repeat("x", 64)+"web-seed\n")
	old := maxReplaceBytes
	maxReplaceBytes = 16
	t.Cleanup(func() { maxReplaceBytes = old })
	if err := run(testConfig(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, root, "big.txt"); !strings.Contains(got, "web-seed") {
		t.Fatalf("oversized file must be skipped: %q", got)
	}
}

func TestRunRequiresDeriveSource(t *testing.T) {
	root := t.TempDir()
	body := strings.Replace(testProject, "    module: github.com/yourorg/web-seed/apps/api\n", "", 1)
	writeTestFile(t, root, "contracts/project.yaml", body)
	if err := run(testConfig(root)); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("missing derive source not rejected: %v", err)
	}
}
