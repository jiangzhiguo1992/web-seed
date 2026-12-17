package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const auditContract = `id: platform.architecture
summary: "audit fixture"
schema_version: 1
stability: draft
do_not: [ "x" ]
tree:
  - id: apps
    props: { description: "apps root", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: false }
    children:
      - id: README.md
        props: { description: "apps readme", kind: file, fixed: false, ignore: none, public: false }
      - id: src
        props: { description: "source dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: true, file_naming: "^[a-z][a-z0-9_]*[.]go$", file_formats: [.go], can_create_dirs: false }
        children:
          - id: a.go
            props: { description: "a source", kind: file, fixed: false, ignore: none, public: false }
      - id: node_modules
        props: { description: "ignored deps", kind: dir, fixed: false, ignore: all, public: false, can_create_files: false, can_create_dirs: false }
`

func fixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "contracts/platform/architecture.yaml", auditContract)
	writeFixture(t, root, "apps/README.md", "# readme\n")
	writeFixture(t, root, "apps/src/a.go", "package src\n")
	writeFixture(t, root, "apps/node_modules/x.js", "x\n")
	// apps 之外的仓库条目不再属于 architecture tree。
	writeFixture(t, root, "README.md", "# repo readme\n")
	writeFixture(t, root, "contracts/platform/extra.yaml", "x: 1\n")
	return root
}

func TestAuditCleanTreeIgnoresNonAppsAndIgnoredSubtree(t *testing.T) {
	root := fixtureRoot(t)
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Drifts) != 0 {
		t.Fatalf("clean fixture reported drift: %+v", rep.Drifts)
	}
}

func TestAuditReportsMissingUndeclaredAndSuggests(t *testing.T) {
	root := fixtureRoot(t)
	if err := os.Remove(filepath.Join(root, "apps/src/a.go")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "apps/src/Bad-Name.go", "package src\n")
	writeFixture(t, root, "apps/src/extra.txt", "x\n")
	writeFixture(t, root, "apps/newdir/readme.md", "# new\n")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Drift{}
	for _, d := range rep.Drifts {
		got[d.Kind+" "+d.Path] = d
	}
	if _, ok := got["missing apps/src/a.go"]; !ok {
		t.Fatalf("missing declared file not reported: %+v", rep.Drifts)
	}
	if _, ok := got["undeclared apps/src/Bad-Name.go"]; !ok {
		t.Fatalf("undeclared file not reported: %+v", rep.Drifts)
	}
	d := got["undeclared apps/src/Bad-Name.go"]
	if d.Suggestion == nil || !strings.Contains(d.Suggestion.YAML, "id: Bad-Name.go") || !strings.Contains(d.Suggestion.YAML, "kind: file") || strings.Contains(d.Suggestion.YAML, "role") {
		t.Fatalf("suggestion missing node fields: %+v", d.Suggestion)
	}
	if d.Suggestion.Warning == "" || !strings.Contains(d.Suggestion.Warning, "file_naming") {
		t.Fatalf("parent naming violation not warned: %+v", d.Suggestion)
	}
	if _, ok := got["undeclared apps/src/extra.txt"]; !ok {
		t.Fatalf("undeclared generic file not reported: %+v", rep.Drifts)
	}
	if _, ok := got["undeclared apps/newdir"]; !ok {
		t.Fatalf("undeclared dir not reported: %+v", rep.Drifts)
	}
	if d := got["undeclared apps/newdir"]; d.Suggestion == nil || !strings.Contains(d.Suggestion.YAML, "can_create_files: false") || !strings.Contains(d.Suggestion.YAML, "props: { ") {
		t.Fatalf("dir suggestion missing dir fields: %+v", d.Suggestion)
	}
	for _, d := range rep.Drifts {
		if !strings.HasPrefix(d.Path, "apps") {
			t.Fatalf("drift outside apps reported: %+v", d)
		}
	}
}

func TestAuditReportsKindMismatch(t *testing.T) {
	root := fixtureRoot(t)
	if err := os.Remove(filepath.Join(root, "apps/README.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "apps/README.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "apps/README.md/x", "x")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range rep.Drifts {
		if d.Kind == "kind-mismatch" && d.Path == "apps/README.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("kind mismatch not reported: %+v", rep.Drifts)
	}
}

func TestAuditAcceptsImplicitOpenDirectoryFile(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "apps/src/good_name.go", "package src\n")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Drifts) != 0 {
		t.Fatalf("implicit file matching file_naming/file_formats reported drift: %+v", rep.Drifts)
	}
}

func TestAuditIgnoresGitkeep(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "apps/src/.gitkeep", "")
	writeFixture(t, root, "apps/.gitkeep", "")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Drifts) != 0 {
		t.Fatalf(".gitkeep must be ignored by tree/audit: %+v", rep.Drifts)
	}
}

func TestAuditAcceptsImplicitOpenDirectoryDirs(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/platform/architecture.yaml", `id: platform.architecture
summary: "audit dir fixture"
schema_version: 1
stability: draft
do_not: [ "x" ]
tree:
  - id: apps
    props: { description: "apps root", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: false }
    children:
      - id: src
        props: { description: "source dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: true, dir_naming: "^[a-z][a-z0-9_]*$", dir_file_formats: [.go] }
`)
	writeFixture(t, root, "apps/src/account/account.go", "package account\n")
	writeFixture(t, root, "apps/src/account/.gitkeep", "")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Drifts) != 0 {
		t.Fatalf("implicit dirs/files matching rules must not drift: %+v", rep.Drifts)
	}
	writeFixture(t, root, "apps/src/user/user.go", "package user\n")
	writeFixture(t, root, "apps/src/Bad-Name/x.go", "package bad\n")
	writeFixture(t, root, "apps/src/account/bad.md", "# x\n")
	rep, err = audit(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Drift{}
	for _, d := range rep.Drifts {
		got[d.Path] = d
	}
	badDir, okDir := got["apps/src/Bad-Name"]
	badFile, okFile := got["apps/src/account/bad.md"]
	if !okDir || !okFile {
		t.Fatalf("non-rule implicit dir/file must drift: %+v", rep.Drifts)
	}
	if !strings.Contains(badDir.Detail, "does not match dir_naming") || !strings.Contains(badFile.Detail, "outside inherited dir_file_formats") {
		t.Fatalf("implicit boundary drift detail must explain inherited rule: %+v", rep.Drifts)
	}
	if _, ok := got["apps/src/user/user.go"]; ok {
		t.Fatalf("rule-covered implicit entries must not drift: %+v", rep.Drifts)
	}
	if _, ok := got["apps/src/account/account.go"]; ok {
		t.Fatalf("rule-covered implicit entries must not drift: %+v", rep.Drifts)
	}
}

const relationAuditContract = `id: platform.architecture
summary: "audit relation fixture"
schema_version: 1
stability: draft
do_not: [ "x" ]
tree:
  - id: apps
    props: { description: "apps root", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: false }
    children:
      - id: src
        props: { description: "source dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: true, file_naming: "^[a-z][a-z0-9_]*[.]go$", file_formats: [.go], can_create_dirs: false }
      - id: out
        props: { description: "mapped dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: true, file_naming: "^[a-z][a-z0-9_]*[.]txt$", file_formats: [.txt], can_create_dirs: false }
relations:
  - id: src-out
    description: "src 与 out 同名映射"
    primary: "apps/src/{name}.go"
    mapped: [ "apps/out/{name}.txt" ]
`

func relationFixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "contracts/platform/architecture.yaml", relationAuditContract)
	return root
}

func TestAuditRelationsBidirectionalTips(t *testing.T) {
	root := relationFixtureRoot(t)
	writeFixture(t, root, "apps/src/a.go", "package src\n")
	writeFixture(t, root, "apps/out/a.txt", "x\n")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Drifts) != 0 {
		t.Fatalf("clean relation fixture reported drift: %+v", rep.Drifts)
	}

	if err := os.Remove(filepath.Join(root, "apps/out/a.txt")); err != nil {
		t.Fatal(err)
	}
	rep, err = audit(root)
	if err != nil {
		t.Fatal(err)
	}
	var missing *Drift
	for i := range rep.Drifts {
		if rep.Drifts[i].Kind == "relation-mapped-missing" {
			missing = &rep.Drifts[i]
		}
	}
	if missing == nil || missing.Path != "apps/out/a.txt" || !strings.Contains(missing.Detail, "recreated from primary") {
		t.Fatalf("missing mapped relation drift not reported: %+v", rep.Drifts)
	}

	if err := os.Remove(filepath.Join(root, "apps/src/a.go")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "apps/out/orphan.txt", "x\n")
	rep, err = audit(root)
	if err != nil {
		t.Fatal(err)
	}
	var orphan *Drift
	for i := range rep.Drifts {
		if rep.Drifts[i].Kind == "relation-orphan-mapped" {
			orphan = &rep.Drifts[i]
		}
	}
	if orphan == nil || orphan.Path != "apps/out/orphan.txt" || !strings.Contains(orphan.Detail, "must be deleted") {
		t.Fatalf("orphan mapped relation drift not reported: %+v", rep.Drifts)
	}
}

func TestAuditRejectsNonAppsRoot(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "README.md", "# x\n")
	writeFixture(t, root, "contracts/platform/architecture.yaml", `id: platform.architecture
summary: "bad root"
schema_version: 1
stability: draft
do_not: [ "x" ]
tree:
  - id: README.md
    props: { description: "root readme", kind: file, fixed: false, ignore: none, public: false }
`)
	if _, err := audit(root); err == nil || !strings.Contains(err.Error(), "root node apps") {
		t.Fatalf("non-apps root must be rejected, got %v", err)
	}
}
