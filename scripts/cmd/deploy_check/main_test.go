package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "deploys/compose.yaml", "name: x\n")
	writeFile(t, root, "apps/api/.dockerignore", "")
	writeFile(t, root, "apps/web/.dockerignore", "")
	writeFile(t, root, "apps/api/go.mod", "module x\n")
	writeFile(t, root, "apps/web/package.json", "{}")
	writeFile(t, root, "deploys/api/Dockerfile", "# 构建上下文：apps/api\nFROM scratch\nCOPY go.mod ./\nCOPY . .\n")
	writeFile(t, root, "deploys/web/Dockerfile", "# 构建上下文：apps/web\nFROM scratch\nCOPY package.json ./\nCOPY . .\n")
	return root
}

func TestDeployCheckFixturePasses(t *testing.T) {
	if errs := run(fixture(t)); len(errs) != 0 {
		t.Fatalf("valid deploy fixture failed: %v", errs)
	}
}

func TestDeployCheckMissingCopySource(t *testing.T) {
	root := fixture(t)
	writeFile(t, root, "deploys/api/Dockerfile", "# 构建上下文：apps/api\nFROM scratch\nCOPY missing.mod ./\n")
	errs := run(root)
	if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), `COPY source "missing.mod" does not exist`) {
		t.Fatalf("missing COPY source not reported: %v", errs)
	}
}

func TestDeployCheckRequiresContextComment(t *testing.T) {
	root := fixture(t)
	writeFile(t, root, "deploys/web/Dockerfile", "FROM scratch\n")
	errs := run(root)
	if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), "missing header comment") {
		t.Fatalf("missing context comment not reported: %v", errs)
	}
}

func TestDeployCheckRejectsRootArtifacts(t *testing.T) {
	root := fixture(t)
	writeFile(t, root, "compose.yaml", "name: x\n")
	writeFile(t, root, "node_modules/x", "x")
	errs := run(root)
	got := strings.Join(errs, "\n")
	for _, want := range []string{"forbidden root/app deploy artifact", "compose.yaml", "node_modules"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %v", want, errs)
		}
	}
}

func TestDeployCheckRepo(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if errs := run(root); len(errs) != 0 {
		t.Fatalf("repo deploy assets failed: %v", errs)
	}
}
