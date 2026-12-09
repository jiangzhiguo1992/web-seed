// secrets.go 校验密钥清单与 env schema。
package check

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func (c *Checker) checkSecrets() {
	path := filepath.Join(c.root, "contracts/platform/runtime/secrets.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	envProps := map[string]any{}
	if b, err := os.ReadFile(filepath.Join(c.root, "contracts/platform/runtime/env.json")); err == nil {
		var raw map[string]any
		if json.Unmarshal(b, &raw) == nil {
			if props, ok := raw["properties"].(map[string]any); ok {
				envProps = props
			}
		}
	}
	clients := c.loadClients()
	for i, rawSecret := range asList(doc["secrets"]) {
		secret, _ := asMap(rawSecret)
		name, _ := secret["name"].(string)
		env, _ := secret["env"].(string)
		if env != "" && len(envProps) > 0 {
			if _, ok := envProps[env]; !ok {
				c.rulef("secrets-refs", "%s: secrets[%d] env %s is not in platform.config.env", rel, i, env)
			}
		}
		if n, ok := toInt(secret["rotation_days"]); !ok || n < 1 {
			c.rulef("secrets-refs", "%s: secrets[%d] %s rotation_days must be >= 1", rel, i, name)
		}
		for _, rawAudience := range asList(secret["audience"]) {
			ref, _ := rawAudience.(string)
			client, ok := clientName(ref)
			if _, exists := clients[client]; !ok || !exists {
				c.rulef("secrets-refs", "%s: secrets[%d] %s audience %s is not in platform.registry.clients", rel, i, name, ref)
			}
		}
	}
}
