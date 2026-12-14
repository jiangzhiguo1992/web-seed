// secrets.go 校验密钥清单与 platform.configs 的敏感参数对齐。
package check

import (
	"path/filepath"
)

func (c *Checker) checkSecrets() {
	path := filepath.Join(c.root, "contracts/platform/runtime/secrets.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	envParams := map[string]configParam{}
	for _, p := range c.platformConfigParams() {
		if p.Env != "" {
			envParams[p.Env] = p
		}
	}
	clients := c.loadClients()
	for i, rawSecret := range asList(doc["secrets"]) {
		secret, _ := asMap(rawSecret)
		name, _ := secret["name"].(string)
		env, _ := secret["env"].(string)
		status, _ := secret["status"].(string)
		if env != "" && len(envParams) > 0 {
			p, ok := envParams[env]
			if !ok {
				c.rulef("secrets-refs", "%s: secrets[%d] env %s is not declared in platform.configs", rel, i, env)
			} else {
				if !p.Sensitive {
					c.rulef("secrets-refs", "%s: secrets[%d] env %s must set sensitive: true in platform.configs", rel, i, env)
				}
				if p.Status != "" && status != "" && p.Status != status {
					c.rulef("secrets-refs", "%s: secrets[%d] status %s must match platform.configs status %s for %s", rel, i, status, p.Status, env)
				}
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
