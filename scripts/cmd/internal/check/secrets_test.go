package check

import (
	"strings"
	"testing"
)

func TestSecretsRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/runtime/env.json", `{"properties":{"JWT_SECRET":{"type":"string"}}}`)
	writeCapFile(t, root, "contracts/platform/registry.yaml", `clients:
  admin: { modules: [] }
`)
	valid := `secrets:
  - { name: JWT_SECRET, env: JWT_SECRET, owner: security, rotation_days: 90, audience: [ platform.registry.clients.admin ], consumers: [ api ], status: active }
`
	writeCapFile(t, root, "contracts/platform/runtime/secrets.yaml", valid)
	c := &Checker{root: root}
	c.checkSecrets()
	if len(c.errs) != 0 {
		t.Fatalf("valid secrets rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/runtime/secrets.yaml", strings.Replace(valid, "env: JWT_SECRET", "env: MISSING", 1))
	c = &Checker{root: root}
	c.checkSecrets()
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not in platform.config.env") {
		t.Fatalf("missing env not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "secrets-refs")

	c.errs = nil
	writeCapFile(t, root, "contracts/platform/runtime/secrets.yaml", strings.Replace(valid, "platform.registry.clients.admin", "platform.registry.clients.ghost", 1))
	c = &Checker{root: root}
	c.checkSecrets()
	if !strings.Contains(strings.Join(c.errs, "\n"), "audience platform.registry.clients.ghost is not in platform.registry.clients") {
		t.Fatalf("unknown audience not reported: %v", c.errs)
	}
	mustContainRule(t, c.errs, "secrets-refs")
}
