package spectest

import (
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestWriteHTTPPolicyDefaultsChainFromContract(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "contracts/platform/protocol/http")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	contract := `id: platform.protocol.http.middleware
chain:
  - { name: custom_middleware, description: "来自契约" }
`
	if err := os.WriteFile(filepath.Join(dir, "middleware.yaml"), []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
	var got string
	WriteHTTPPolicy(root, "clients: [admin]\n", func(rel, body string) {
		if rel == "contracts/platform/protocol/http/middleware.yaml" {
			got = body
		}
	})
	if got == "" {
		t.Fatal("middleware fixture not written")
	}
	var doc struct {
		Chain []struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		} `yaml:"chain"`
	}
	if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Chain) != 1 || doc.Chain[0].Name != "custom_middleware" || doc.Chain[0].Description != "来自契约" {
		t.Fatalf("chain = %+v", doc.Chain)
	}
}
