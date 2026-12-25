package qualityconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePolicy(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, filepath.FromSlash(RelPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

const validPolicy = `schema_version: 1
coverage:
  api:
    packages: [ internal/modules, internal/plug ]
    line: 70
must_test:
  - { id: required_case, why: "x", where: apps/api/x_test.go, status: required }
  - { id: planned_case, why: "x", where: apps/api/planned_test.go, status: planned }
`

func TestLoadValid(t *testing.T) {
	root := writePolicy(t, validPolicy)
	policy, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if *policy.Coverage.API.Line != 70 {
		t.Fatalf("line = %d, want 70", *policy.Coverage.API.Line)
	}
	got := strings.Join(policy.APIPackagePatterns(), " ")
	if got != "./internal/modules/... ./internal/plug/..." {
		t.Fatalf("package patterns = %q", got)
	}
}

func TestLoadRejectsInvalidPolicy(t *testing.T) {
	cases := []struct {
		name string
		edit func(string) string
		want string
	}{
		{
			name: "unknown field",
			edit: func(s string) string {
				return strings.Replace(s, "schema_version: 1", "schema_version: 1\nbogus: true", 1)
			},
			want: "field bogus not found",
		},
		{
			name: "missing api",
			edit: func(s string) string {
				return strings.Replace(s, "coverage:\n  api:\n    packages: [ internal/modules, internal/plug ]\n    line: 70\n", "coverage: {}\n", 1)
			},
			want: "coverage.api is required",
		},
		{
			name: "missing line",
			edit: func(s string) string { return strings.Replace(s, "    line: 70\n", "", 1) },
			want: "line is required",
		},
		{
			name: "line out of range",
			edit: func(s string) string { return strings.Replace(s, "line: 70", "line: 101", 1) },
			want: "between 0 and 100",
		},
		{
			name: "unknown nested field",
			edit: func(s string) string {
				return strings.Replace(s, "    line: 70\n", "    line: 70\n    bogus: true\n", 1)
			},
			want: "field bogus not found",
		},
		{
			name: "empty packages",
			edit: func(s string) string {
				return strings.Replace(s, "packages: [ internal/modules, internal/plug ]", "packages: []", 1)
			},
			want: "packages must contain at least one item",
		},
		{
			name: "package escapes api root",
			edit: func(s string) string {
				return strings.Replace(s, "packages: [ internal/modules, internal/plug ]", "packages: [ internal/modules, ../elsewhere ]", 1)
			},
			want: "must be a clean relative directory path under apps/api",
		},
		{
			name: "package contains whitespace",
			edit: func(s string) string {
				return strings.Replace(s, "packages: [ internal/modules, internal/plug ]", `packages: [ "internal/modules extra" ]`, 1)
			},
			want: "must not contain whitespace",
		},
		{
			name: "duplicate must_test id",
			edit: func(s string) string { return strings.Replace(s, "id: planned_case", "id: required_case", 1) },
			want: "is duplicated",
		},
		{
			name: "invalid must_test id",
			edit: func(s string) string { return strings.Replace(s, "id: planned_case", "id: Planned-Case", 1) },
			want: "must match",
		},
		{
			name: "unknown status",
			edit: func(s string) string { return strings.Replace(s, "status: planned", "status: optional", 1) },
			want: "must be required or planned",
		},
		{
			name: "missing why",
			edit: func(s string) string { return strings.Replace(s, `why: "x"`, `why: ""`, 1) },
			want: "why is required",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := writePolicy(t, tc.edit(validPolicy))
			_, err := Load(root)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load() error = %v, want substring %q", err, tc.want)
			}
		})
	}
}
