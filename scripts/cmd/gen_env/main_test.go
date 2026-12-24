package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateEnvExample(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/plug/configs.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `backend:
  runtime:
    - { id: app_env, description: "运行环境", env: APP_ENV, kind: string, default: dev, persist: public, applies_to: [ plug.env ] }
    - { id: jwt_secret, description: "签名密钥", env: JWT_SECRET, kind: string, persist: encrypted, applies_to: [ plug.protocol.http.middleware ] }
  protocols.http.limits:
    - { id: body_bytes, description: "请求体上限", kind: bytes, default: 1048576, persist: public, applies_to: [ plug.protocol.http.middleware ] }
remote:
  runtime:
    - { id: maintenance_enabled, description: "维护开关", env: MAINTENANCE_ENABLED, kind: boolean, default: false, persist: public, applies_to: [ plug.protocol.http.middleware ] }
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := generate(root)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{
		"APP_ENV=dev\n",
		"JWT_SECRET=\n",
		"# persist: encrypted\n",
		"# persist: public\n",
		"# remote.runtime.maintenance_enabled: 维护开关\n",
		"MAINTENANCE_ENABLED=false\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "body_bytes") || strings.Contains(got, "1048576") {
		t.Fatalf("non-env param must be excluded:\n%s", got)
	}
	if strings.Contains(got, "JWT_SECRET=any") || strings.Contains(got, "JWT_SECRET=null") {
		t.Fatalf("sensitive param must have empty value:\n%s", got)
	}
}

func TestRunWritesBuildContractProjection(t *testing.T) {
	root := t.TempDir()
	writeFixture := func(body string) {
		path := filepath.Join(root, "contracts/plug/configs.yaml")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	body := `backend:
  runtime:
    - { id: app_env, description: "运行环境", env: APP_ENV, kind: string, default: dev, persist: public, applies_to: [ plug.env ] }
`
	writeFixture(body)
	if err := run(root, true); err == nil || !strings.Contains(err.Error(), "apps/build/contracts/env.example is stale") {
		t.Fatalf("missing projection must fail check with build path hint, got %v", err)
	}
	if err := run(root, false); err != nil {
		t.Fatal(err)
	}
	projection := filepath.Join(root, "apps/build/contracts/env.example")
	if _, err := os.Stat(projection); err != nil {
		t.Fatalf("projection not written to apps/build/contracts: %v", err)
	}
	if err := run(root, true); err != nil {
		t.Fatalf("fresh projection check failed: %v", err)
	}
	writeFixture(strings.Replace(body, "default: dev", "default: prod", 1))
	if err := run(root, true); err == nil || !strings.Contains(err.Error(), "apps/build/contracts/env.example is stale") {
		t.Fatalf("stale projection must fail check: %v", err)
	}
}
