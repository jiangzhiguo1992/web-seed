// session.go 校验会话超时关系。
package check

import (
	"path/filepath"
)

func (c *Checker) checkSession() {
	path := filepath.Join(c.root, "contracts/platform/security/session.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	idle, idleOK := authTTLSeconds(doc["idle_timeout"])
	absolute, absoluteOK := authTTLSeconds(doc["absolute_timeout"])
	if idleOK && absoluteOK && idle >= absolute {
		c.rulef("session-policy", "%s: idle_timeout must be shorter than absolute_timeout", rel)
	}
}
