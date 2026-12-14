package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateEnvExample(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "contracts/platform/configs.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `backend:
  runtime:
    - { name: app_env, env: APP_ENV, kind: string, default: dev, description: "运行环境", used_by: [ platform.environments ], sensitive: false, persist: committed, status: active }
    - { name: jwt_secret, env: JWT_SECRET, kind: string, description: "签名密钥", used_by: [ platform.security.auth_policy ], sensitive: true, persist: encrypted, status: planned }
  protocols.http.limits:
    - { name: body_bytes, kind: bytes, default: 1048576, description: "请求体上限", used_by: [ platform.http.middleware ], sensitive: false, persist: committed, status: planned }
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
		"# status: planned; sensitive: true; persist: encrypted\n",
		"# status: active\n",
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
