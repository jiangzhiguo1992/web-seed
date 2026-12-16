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
schema_version: 2
stability: draft
do_not: [ "x" ]
tree:
  - id: README.md
    description: "root readme"
    kind: file
    fixed: false
    ignore: none
    public: false
    role: doc
  - id: src
    description: "source dir"
    kind: dir
    fixed: false
    ignore: none
    public: false
    role: directory
    can_create_files: true
    file_naming: "^[a-z][a-z0-9_]*[.]go$"
    file_formats: [ ".go" ]
    can_create_dirs: false
    children:
      - id: a.go
        description: "a source"
        kind: file
        fixed: false
        ignore: none
        public: false
        role: source
  - id: contracts
    description: "contracts root"
    kind: dir
    fixed: false
    ignore: none
    public: false
    role: directory
    can_create_files: false
    can_create_dirs: false
    children:
      - id: platform
        description: "platform contracts"
        kind: dir
        fixed: false
        ignore: none
        public: false
        role: directory
        can_create_files: false
        can_create_dirs: false
        children:
          - id: architecture.yaml
            description: "architecture contract"
            kind: file
            fixed: false
            ignore: none
            public: false
            role: contract
  - id: node_modules
    description: "ignored deps"
    kind: dir
    fixed: false
    ignore: all
    public: false
    role: local
    can_create_files: false
    can_create_dirs: false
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
	if d.Suggestion == nil || !strings.Contains(d.Suggestion.YAML, `id: "Bad-Name.go"`) || !strings.Contains(d.Suggestion.YAML, "role: source") {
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
	if d := got["undeclared newdir"]; d.Suggestion == nil || !strings.Contains(d.Suggestion.YAML, "can_create_files: false") {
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
