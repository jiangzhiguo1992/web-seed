package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareEnumsAppendOnly(t *testing.T) {
	before := enumSet{
		"account_status": {Values: map[string]int{"active": 1, "suspended": 2}},
		"token_status":   {Values: map[string]int{"active": 1}},
	}
	after := enumSet{
		"account_status": {Values: map[string]int{"active": 1, "suspended": 2, "deleted": 3}},
		"token_status":   {Values: map[string]int{"active": 1}},
	}
	if got := compareEnums(before, after); len(got) != 0 {
		t.Fatalf("append-only change reported: %v", got)
	}
}

func TestCompareEnumsAllowsSplitWhenValuesPreserved(t *testing.T) {
	before := enumSet{
		"auth_status": {Values: map[string]int{"unverified": 0, "verified": 1, "disabled": 2}},
	}
	after := enumSet{
		"auth_contact_status": {Values: map[string]int{"unverified": 0, "verified": 1, "disabled": 2}},
		"auth_pwd_status":     {Values: map[string]int{"verified": 1, "disabled": 2}},
	}
	if got := compareEnums(before, after); len(got) != 0 {
		t.Fatalf("faithful enum split reported: %v", got)
	}
	after["auth_contact_status"] = enumInfo{Values: map[string]int{"unverified": 0, "verified": 1}}
	after["auth_pwd_status"] = enumInfo{Values: map[string]int{"verified": 1}}
	if got := strings.Join(compareEnums(before, after), "\n"); !strings.Contains(got, "enum auth_status was removed") {
		t.Fatalf("split dropping a value/code must be rejected: %s", got)
	}
}

func TestCompareEnumsRejectsRemovalAndCodeChange(t *testing.T) {
	before := enumSet{
		"account_status": {Values: map[string]int{"active": 1, "suspended": 2}},
		"token_status":   {Values: map[string]int{"active": 1}},
	}
	after := enumSet{
		"account_status": {Values: map[string]int{"active": 9}},
	}
	got := strings.Join(compareEnums(before, after), "\n")
	for _, want := range []string{
		"enum token_status was removed",
		"enum account_status value suspended was removed",
		"enum account_status value active code changed from 1 to 9",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in violations: %s", want, got)
		}
	}
}

func TestMergeEnums(t *testing.T) {
	set := enumSet{}
	err := mergeEnums(set, []byte(`enums:
  - id: account_status
    values:
      - { value: active, code: 1 }
      - { value: suspended, code: 2 }
`))
	if err != nil {
		t.Fatal(err)
	}
	if set["account_status"].Values["active"] != 1 || set["account_status"].Values["suspended"] != 2 {
		t.Fatalf("unexpected enum set: %#v", set)
	}
}

func TestGitBaselineDetectsEnumChanges(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	runGit(t, root, "init")
	runGit(t, root, "config", "user.email", "compat@example.com")
	runGit(t, root, "config", "user.name", "compat")
	runGit(t, root, "config", "commit.gpgsign", "false")
	dir := filepath.Join(root, "contracts/data/enums")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	base := `enums:
  - id: account_status
    values:
      - { value: active, code: 1 }
      - { value: suspended, code: 2 }
`
	file := filepath.Join(dir, "account.yaml")
	if err := os.WriteFile(file, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "contracts/data/enums/account.yaml")
	runGit(t, root, "commit", "-m", "baseline")

	before, err := loadBaseline(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	current := `enums:
  - id: account_status
    values:
      - { value: active, code: 1 }
`
	if err := os.WriteFile(file, []byte(current), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := loadCurrent(root)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(compareEnums(before, after), "\n")
	if !strings.Contains(got, "enum account_status value suspended was removed") {
		t.Fatalf("missing removal violation: %s", got)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestLoadCurrentIndexUsesStagedContent(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	root := t.TempDir()
	runGit(t, root, "init")
	runGit(t, root, "config", "user.email", "compat@example.com")
	runGit(t, root, "config", "user.name", "compat")
	runGit(t, root, "config", "commit.gpgsign", "false")
	dir := filepath.Join(root, "contracts/data/enums")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	base := `enums:
  - id: account_status
    values:
      - { value: active, code: 1 }
      - { value: suspended, code: 2 }
`
	file := filepath.Join(dir, "account.yaml")
	if err := os.WriteFile(file, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "contracts/data/enums/account.yaml")
	runGit(t, root, "commit", "-m", "baseline")

	staged := `enums:
  - id: account_status
    values:
      - { value: active, code: 1 }
`
	if err := os.WriteFile(file, []byte(staged), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "add", "contracts/data/enums/account.yaml")
	if err := os.WriteFile(file, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}

	before, err := loadBaseline(root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	index, err := loadCurrentIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(compareEnums(before, index), "\n"); !strings.Contains(got, "enum account_status value suspended was removed") {
		t.Fatalf("staged removal not detected: %s", got)
	}
	worktree, err := loadCurrent(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := compareEnums(before, worktree); len(got) != 0 {
		t.Fatalf("worktree should still be baseline, got %v", got)
	}
}

func TestCompareEnumsAllowsNamingMigration(t *testing.T) {
	before := enumSet{
		"account_status": {Values: map[string]int{"pending": 0, "active": 1, "suspended": 2}},
		"token_status":   {Values: map[string]int{"active": 1}},
	}
	after := enumSet{
		"AccountStatus": {Values: map[string]int{"Pending": 0, "Active": 1, "Suspended": 2}},
		"TokenStatus":   {Values: map[string]int{"Active": 1}},
	}
	if got := compareEnums(before, after); len(got) != 0 {
		t.Fatalf("case/separator naming migration reported as removal: %v", got)
	}
}
