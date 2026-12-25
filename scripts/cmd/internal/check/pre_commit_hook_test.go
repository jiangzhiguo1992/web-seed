package check

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPreCommitHookPathGate 直接执行 scripts/pre-commit.sh，验证快闸门对不同
// 暂存路径组合只触发预期命令，防止 docs/go.mod/Makefile/测试文件等路径漏检。
func TestPreCommitHookPathGate(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	script, err := os.ReadFile(filepath.Join(root, "scripts", "pre-commit.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		changed []string
		want    []string
	}{
		{name: "docs only", changed: []string{"docs/guide.md"}, want: []string{"check-docs"}},
		{name: "contract docs only", changed: []string{"contracts/README.md"}, want: []string{"check-docs"}},
		{name: "root readme", changed: []string{"README.md"}, want: []string{"check-docs"}},
		{name: "go.mod only", changed: []string{"scripts/cmd/go.mod"}, want: []string{"make contract-check", "make lint-tools"}},
		{name: "go.sum only", changed: []string{"scripts/cmd/go.sum"}, want: []string{"make contract-check", "make lint-tools"}},
		{name: "Makefile only", changed: []string{"Makefile"}, want: []string{"make contract-check", "make quality-check"}},
		{name: "quality config only", changed: []string{"scripts/quality/quality.yaml"}, want: []string{"make quality-check"}},
		{name: "quality checker only", changed: []string{"scripts/cmd/quality_check/main.go"}, want: []string{"make contract-check", "make quality-check", "make lint-tools"}},
		{name: "go test only", changed: []string{"scripts/cmd/internal/check/foo_test.go"}, want: []string{"make contract-check", "make lint-tools"}},
		{name: "contract yaml", changed: []string{"contracts/plug/env.yaml"}, want: []string{"make contract-check"}},
		{name: "contract script", changed: []string{"scripts/contract/validate.sh"}, want: []string{"make contract-check"}},
		{name: "docs checker", changed: []string{"scripts/check-docs.sh"}, want: []string{"check-docs"}},
		{
			name:    "mixed docs and go test",
			changed: []string{"docs/guide.md", "scripts/cmd/internal/check/foo_test.go"},
			want:    []string{"make contract-check", "make lint-tools", "check-docs"},
		},
		{name: "api go file", changed: []string{"apps/api/internal/service/account/service.go"}, want: []string{"make contract-check", "make quality-check", "make lint-api"}},
		{name: "web file", changed: []string{"apps/web/admin/src/app/App.vue"}, want: []string{"make contract-check", "make quality-check", "make lint-web-styles"}},
		{name: "enum yaml", changed: []string{"contracts/data/enums/account.yaml"}, want: []string{"make contract-check", "make contract-compat-staged"}},
		{name: "contract compat tool", changed: []string{"scripts/cmd/contract_compat/main.go"}, want: []string{"make contract-check", "make contract-compat-staged", "make lint-tools"}},
		{name: "contract compat script", changed: []string{"scripts/contract/compat.sh"}, want: []string{"make contract-check", "make contract-compat-staged"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			runGit(t, dir, "init", "-q")
			runGit(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-q", "-m", "init")
			for _, rel := range tc.changed {
				full := filepath.Join(dir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte("x\\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				runGit(t, dir, "add", "--", rel)
			}

			logPath := filepath.Join(dir, "hook.log")
			bin := filepath.Join(dir, "bin")
			if err := os.MkdirAll(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			fakeMake := "#!/usr/bin/env bash\nprintf 'make %s\\n' \"$*\" >> \"$HOOK_LOG\"\n"
			if err := os.WriteFile(filepath.Join(bin, "make"), []byte(fakeMake), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "scripts", "pre-commit.sh"), script, 0o755); err != nil {
				t.Fatal(err)
			}
			fakeDocs := "#!/usr/bin/env bash\nprintf 'check-docs\\n' >> \"$HOOK_LOG\"\n"
			docsPath := filepath.Join(dir, "scripts", "check-docs.sh")
			if err := os.WriteFile(docsPath, []byte(fakeDocs), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(docsPath, 0o755); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command("bash", filepath.Join(dir, "scripts", "pre-commit.sh"))
			cmd.Dir = dir
			env := append([]string{}, os.Environ()...)
			env = append(env, "PATH="+bin+":"+os.Getenv("PATH"), "HOOK_LOG="+logPath)
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("pre-commit hook failed: %v\\n%s", err, out)
			}
			data, err := os.ReadFile(logPath)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			got := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(data) == 0 {
				got = nil
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("commands = %q, want %q", got, tc.want)
			}
		})
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\\n%s", strings.Join(args, " "), err, out)
	}
}
