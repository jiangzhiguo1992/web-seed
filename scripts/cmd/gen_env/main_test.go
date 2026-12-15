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
    - { name: app_env, description: "运行环境", env: APP_ENV, kind: string, default: dev, persist: public, applies_to: [ platform.env ] }
    - { name: jwt_secret, description: "签名密钥", env: JWT_SECRET, kind: string, persist: encrypted, applies_to: [ platform.protocol.http.middleware ] }
  protocols.http.limits:
    - { name: body_bytes, description: "请求体上限", kind: bytes, default: 1048576, persist: public, applies_to: [ platform.protocol.http.middleware ] }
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
