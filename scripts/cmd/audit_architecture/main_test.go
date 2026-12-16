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
  - id: README.md
    props: { description: "root readme", kind: file, fixed: false, ignore: none, public: false }
  - id: src
    props: { description: "source dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: true, file_naming: "^[a-z][a-z0-9_]*[.]go$", file_formats: [.go], can_create_dirs: false }
    children:
      - id: a.go
        props: { description: "a source", kind: file, fixed: false, ignore: none, public: false }
  - id: contracts
    props: { description: "contracts root", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: false }
    children:
      - id: platform
        props: { description: "platform contracts", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: false }
        children:
          - id: architecture.yaml
            props: { description: "architecture contract", kind: file, fixed: false, ignore: none, public: false }
  - id: node_modules
    props: { description: "ignored deps", kind: dir, fixed: false, ignore: all, public: false, can_create_files: false, can_create_dirs: false }
`

func fixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "contracts/platform/architecture.yaml", auditContract)
	writeFixture(t, root, "README.md", "# readme\n")
	writeFixture(t, root, "src/a.go", "package src\n")
	writeFixture(t, root, "node_modules/x.js", "x\n")
	return root
}

func TestAuditCleanTreeIgnoresIgnoredSubtree(t *testing.T) {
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
	if err := os.Remove(filepath.Join(root, "src/a.go")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "src/Bad-Name.go", "package src\n")
	writeFixture(t, root, "extra.txt", "x\n")
	writeFixture(t, root, "newdir/readme.md", "# new\n")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Drift{}
	for _, d := range rep.Drifts {
		got[d.Kind+" "+d.Path] = d
	}
	if _, ok := got["missing src/a.go"]; !ok {
		t.Fatalf("missing declared file not reported: %+v", rep.Drifts)
	}
	if _, ok := got["undeclared src/Bad-Name.go"]; !ok {
		t.Fatalf("undeclared file not reported: %+v", rep.Drifts)
	}
	d := got["undeclared src/Bad-Name.go"]
	if d.Suggestion == nil || !strings.Contains(d.Suggestion.YAML, `id: "Bad-Name.go"`) || !strings.Contains(d.Suggestion.YAML, "kind: file") || strings.Contains(d.Suggestion.YAML, "role") {
		t.Fatalf("suggestion missing node fields: %+v", d.Suggestion)
	}
	if d.Suggestion.Warning == "" || !strings.Contains(d.Suggestion.Warning, "file_naming") {
		t.Fatalf("parent naming violation not warned: %+v", d.Suggestion)
	}
	if _, ok := got["undeclared extra.txt"]; !ok {
		t.Fatalf("undeclared root file not reported: %+v", rep.Drifts)
	}
	if _, ok := got["undeclared newdir"]; !ok {
		t.Fatalf("undeclared root dir not reported: %+v", rep.Drifts)
	}
	if d := got["undeclared newdir"]; d.Suggestion == nil || !strings.Contains(d.Suggestion.YAML, "can_create_files: false") || !strings.Contains(d.Suggestion.YAML, "props: { ") {
		t.Fatalf("dir suggestion missing dir fields: %+v", d.Suggestion)
	}
}

func TestAuditReportsKindMismatch(t *testing.T) {
	root := fixtureRoot(t)
	if err := os.Remove(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "README.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "README.md/x", "x")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range rep.Drifts {
		if d.Kind == "kind-mismatch" && d.Path == "README.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("kind mismatch not reported: %+v", rep.Drifts)
	}
}

func TestAuditAcceptsImplicitOpenDirectoryFile(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/good_name.go", "package src\n")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Drifts) != 0 {
		t.Fatalf("implicit file matching file_naming/file_formats reported drift: %+v", rep.Drifts)
	}
}

const relationAuditContract = `id: platform.architecture
summary: "audit relation fixture"
schema_version: 1
stability: draft
do_not: [ "x" ]
tree:
  - id: contracts
    props: { description: "contracts dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: true, dir_naming: "^[a-z]+$", dir_file_formats: [.yaml] }
    children:
      - id: platform
        props: { description: "platform dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: false, can_create_dirs: false }
        children:
          - id: architecture.yaml
            props: { description: "architecture contract", kind: file, fixed: false, ignore: none, public: false }
  - id: src
    props: { description: "source dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: true, file_naming: "^[a-z][a-z0-9_]*[.]go$", file_formats: [.go], can_create_dirs: false }
  - id: out
    props: { description: "mapped dir", kind: dir, fixed: false, ignore: none, public: false, can_create_files: true, file_naming: "^[a-z][a-z0-9_]*[.]txt$", file_formats: [.txt], can_create_dirs: false }
relations:
  - id: src-out
    description: "src 与 out 同名映射"
    primary: "src/{name}.go"
    mapped: [ "out/{name}.txt" ]
`

func relationFixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "contracts/platform/architecture.yaml", relationAuditContract)
	return root
}

func TestAuditRelationsBidirectionalTips(t *testing.T) {
	root := relationFixtureRoot(t)
	writeFixture(t, root, "src/a.go", "package src\n")
	writeFixture(t, root, "out/a.txt", "x\n")
	rep, err := audit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Drifts) != 0 {
		t.Fatalf("clean relation fixture reported drift: %+v", rep.Drifts)
	}

	if err := os.Remove(filepath.Join(root, "out/a.txt")); err != nil {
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
	if missing == nil || missing.Path != "out/a.txt" || !strings.Contains(missing.Detail, "recreate it from primary") {
		t.Fatalf("missing mapped relation drift not reported: %+v", rep.Drifts)
	}

	if err := os.Remove(filepath.Join(root, "src/a.go")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "out/orphan.txt", "x\n")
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
	if orphan == nil || orphan.Path != "out/orphan.txt" || !strings.Contains(orphan.Detail, "must be deleted") {
		t.Fatalf("orphan mapped relation drift not reported: %+v", rep.Drifts)
	}
}
