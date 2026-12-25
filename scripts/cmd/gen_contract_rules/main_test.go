package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestGeneratedContractRulesAreCurrent(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	v, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := render(v)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "scripts/cmd/internal/contractspec/rule_consts_gen.go")
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is stale; run make gen-contract-rules", path)
	}
	queries, _, err := contractspec.LoadSchemaByType(root, "data.queries")
	if err != nil {
		t.Fatal(err)
	}
	kindField, ok := queries.FieldAt("queries", "tables", "kind")
	if !ok {
		t.Fatal("data.queries queries[].tables[].kind not found")
	}
	if !reflect.DeepEqual(v.queryCRUDKinds, enumStrings(kindField.Enum)) {
		t.Fatalf("query CRUD kinds must come from queries[].tables[].kind.enum: got %v", v.queryCRUDKinds)
	}
}

func TestErrorCodePatternGuardRejectsUnknownFieldPattern(t *testing.T) {
	field := contractspec.Field{
		Name:    "failure",
		Pattern: `^plug\.errors\.[a-z]+\.errors\.[A-Z][A-Za-z0-9]*$`,
	}
	if err := checkErrorCodePatternInFields("demo", []contractspec.Field{field}, contractspec.RuleErrorCodePattern); err == nil {
		t.Fatal("non-canonical plug.errors pattern on a new field must be rejected")
	}
}

func TestReferencePatternFamilyRejectsDrift(t *testing.T) {
	families := []referencePatternFamily{{
		name:      "permission",
		marker:    `plug\.rbac\.permissions\.`,
		canonical: `^plug\.rbac\.permissions\.[a-z][a-zA-Z0-9]*$`,
	}}
	drifted := contractspec.Field{Name: "permissions", Pattern: `^plug\.rbac\.permissions\.[a-z]+$`}
	if err := checkReferencePatternFieldsIn("demo", []contractspec.Field{drifted}, families); err == nil {
		t.Fatal("non-canonical permission reference pattern must be rejected")
	}
	ok := contractspec.Field{Name: "permissions", Pattern: families[0].canonical}
	if err := checkReferencePatternFieldsIn("demo", []contractspec.Field{ok}, families); err != nil {
		t.Fatalf("canonical permission reference pattern must pass: %v", err)
	}
}

func TestReferencePatternExceptionIsPathSpecific(t *testing.T) {
	families := []referencePatternFamily{{
		name:         "demo",
		marker:       `demo\.`,
		canonical:    `^demo\.good$`,
		allowedPaths: map[string]bool{"demo.legacy": true},
	}}
	allowed := contractspec.Field{Name: "legacy", Pattern: `^demo\.legacy$`}
	if err := checkReferencePatternFieldsIn("demo", []contractspec.Field{allowed}, families); err != nil {
		t.Fatalf("explicit allowed path must pass: %v", err)
	}
	renamed := contractspec.Field{Name: "legacy2", Pattern: `^demo\.legacy$`}
	if err := checkReferencePatternFieldsIn("demo", []contractspec.Field{renamed}, families); err == nil {
		t.Fatal("an allowed regex must not exempt another field path")
	}
}

func TestReferencePatternCompositeSkipIsExplicit(t *testing.T) {
	field := contractspec.Field{Name: "union", Pattern: `^(demo\.good|other)$`}
	strict := []referencePatternFamily{{name: "demo", marker: `demo\.`, canonical: `^demo\.good$`}}
	if err := checkReferencePatternFieldsIn("demo", []contractspec.Field{field}, strict); err == nil {
		t.Fatal("composite pattern must not bypass consistency check unless the family opts in")
	}
	composite := []referencePatternFamily{{name: "demo", marker: `demo\.`, canonical: `^demo\.good$`, skipComposites: true}}
	if err := checkReferencePatternFieldsIn("demo", []contractspec.Field{field}, composite); err != nil {
		t.Fatalf("composite pattern should pass for opted-in family: %v", err)
	}
}

func TestReferenceFamilyStaleExceptionsAreRejected(t *testing.T) {
	schema := &contractspec.Schema{Fields: []contractspec.Field{
		{Name: "good", Pattern: `^demo\.good$`},
		{Name: "legacy", Pattern: `^demo\.legacy$`},
	}}
	schemas := map[string]*contractspec.Schema{"demo": schema}
	stalePath := []referencePatternFamily{{
		name: "demo", marker: `demo\.`, canonical: `^demo\.good$`,
		allowedPaths: map[string]bool{"demo.missing": true},
	}}
	if err := validateReferenceFamilyEntries(schemas, stalePath); err == nil {
		t.Fatal("allowedPath that no longer resolves must be rejected")
	}
	livePath := []referencePatternFamily{{
		name: "demo", marker: `demo\.`, canonical: `^demo\.good$`,
		allowedPaths: map[string]bool{"demo.legacy": true},
	}}
	if err := validateReferenceFamilyEntries(schemas, livePath); err != nil {
		t.Fatalf("live allowedPath must pass: %v", err)
	}
	staleCanonical := []referencePatternFamily{{
		name: "demo", marker: `demo\.`, canonical: `^demo\.good$`,
		additionalCanonicals: []string{`^demo\.unused$`},
	}}
	if err := validateReferenceFamilyEntries(schemas, staleCanonical); err == nil {
		t.Fatal("additional canonical that no field uses must be rejected")
	}
}

func TestTemplateMutationFailsCollect(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		file string
		from string
		to   string
	}{
		{
			name: "error pattern drift",
			file: "data.queries.yaml",
			from: `^plug\.errors\.[a-z][a-z0-9_]*\.errors\.[A-Z][A-Za-z0-9]*$`,
			to:   `^plug\.errors\.[a-z][a-z0-9_]*\.errors\.[A-Z][A-Za-z0-9]+$`,
		},
		{
			name: "entity canonical drift",
			file: "data.entities.yaml",
			from: `^data\.entities\.[a-z][a-z0-9_]*$`,
			to:   `^data\.entities\.[a-z][a-z0-9_-]*$`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			copyTestTree(t, filepath.Join(root, "contracts/_meta"), filepath.Join(tmp, "contracts/_meta"))
			copyTestFile(t, filepath.Join(root, "contracts/data/types.yaml"), filepath.Join(tmp, "contracts/data/types.yaml"))
			target := filepath.Join(tmp, "contracts/_meta", tc.file)
			b, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			text := string(b)
			if !strings.Contains(text, tc.from) {
				t.Fatalf("%s does not contain mutation source %q", tc.file, tc.from)
			}
			if err := os.WriteFile(target, []byte(strings.ReplaceAll(text, tc.from, tc.to)), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := collect(tmp); err == nil || !strings.Contains(err.Error(), "canonical") {
				t.Fatalf("collect must fail with canonical pattern error after mutation, got %v", err)
			}
		})
	}
}

func copyTestTree(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		source := filepath.Join(src, entry.Name())
		target := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			copyTestTree(t, source, target)
		} else {
			copyTestFile(t, source, target)
		}
	}
}

func copyTestFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
