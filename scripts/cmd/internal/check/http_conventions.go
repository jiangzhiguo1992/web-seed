// http_conventions.go 校验 CORS 与安全响应头。
package check

import (
	"path/filepath"
	"strings"
)

func (c *Checker) checkHTTPConventions(rel string, doc map[string]any) {
	cors, _ := asMap(doc["cors"])
	headers := map[string]bool{}
	for _, raw := range asList(cors["allowed_headers"]) {
		if name, _ := raw.(string); name != "" {
			headers[strings.ToLower(name)] = true
		}
	}
	for _, name := range []string{"authorization", "content-type"} {
		if !headers[name] {
			c.rulef("http-security-headers", "%s: cors.allowed_headers must include %s", rel, name)
		}
	}
	envs := map[string]bool{}
	if edoc, err := loadYAML(filepath.Join(c.root, "contracts/platform/runtime/environments.yaml")); err == nil {
		for _, raw := range asList(edoc["environments"]) {
			item, _ := asMap(raw)
			if name, _ := item["name"].(string); name != "" {
				envs[name] = true
			}
		}
	}
	seen := map[string]bool{}
	for i, raw := range asList(doc["security_headers"]) {
		header, _ := asMap(raw)
		name, _ := header["name"].(string)
		if name != "" {
			if seen[name] {
				c.rulef("http-security-headers", "%s: security_headers[%d] duplicate name %s", rel, i, name)
			}
			seen[name] = true
		}
		for _, rawEnv := range asList(header["environments"]) {
			env, _ := rawEnv.(string)
			if env != "" && len(envs) > 0 && !envs[env] {
				c.rulef("http-security-headers", "%s: security_headers[%d].environments %s is not declared", rel, i, env)
			}
		}
	}
	if len(envs) > 0 {
		for _, env := range []string{"staging", "prod"} {
			if !envs[env] {
				continue
			}
			found := false
			for _, raw := range asList(doc["security_headers"]) {
				header, _ := asMap(raw)
				if name, _ := header["name"].(string); name != "Strict-Transport-Security" {
					continue
				}
				for _, rawEnv := range asList(header["environments"]) {
					if e, _ := rawEnv.(string); e == env {
						found = true
					}
				}
			}
			if !found {
				c.rulef("http-security-headers", "%s: Strict-Transport-Security must apply to %s", rel, env)
			}
		}
	}
}
