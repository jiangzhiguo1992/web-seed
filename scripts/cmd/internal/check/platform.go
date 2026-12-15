// platform.go 校验无实例增长的单例契约（project + platform.*）的字段规范与字段顺序。
// 这些契约 targets 使用固定文件而不是 <file> 模板；
// 语义检查仍由 modules/access/errors 等领域文件负责。
package check

import (
	"fmt"
	"path/filepath"
	"strings"
)

var platformSingletonTypes = []string{
	"project",
	"platform.inits",
	"platform.env",
	"platform.registry",
	"platform.architecture.components",
	"platform.quality",
	"platform.protocol.http.request",
	"platform.protocol.http.response",
	"platform.protocol.http.middleware",
	"platform.logs",
	"platform.architecture.go_arch",
	"platform.architecture.placement",
	"platform.access",
	"platform.rbac",
	"platform.configs",
}

func (c *Checker) checkPlatformContracts() {
	for _, typ := range platformSingletonTypes {
		schema, err := c.loadSchemaByType(typ)
		if err != nil {
			c.rulef("schema.load", "load %s schema: %v", typ, err)
			continue
		}
		c.checkRules(schema)
		if err := checkSingletonTargets(schema); err != nil {
			c.rulef("schema.targets", "%s: %v", schema.ID, err)
			continue
		}
		c.valueTypes = schema.ValueTypes
		c.nodeKinds = schema.NodeKinds
		c.propertyKeys = schema.PropertyKeys
		rel := filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
		doc, err := loadYAML(filepath.Join(c.root, rel))
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkStability(doc, rel)
		if id, _ := doc["id"].(string); id != schema.Targets.ID {
			c.rulef("schema.id-from-file", "%s: id must be %s, got %q", rel, schema.Targets.ID, id)
		}
		if typ == "platform.env" {
			c.checkEnvironmentShape(rel, doc)
		}
		if typ == "platform.architecture.components" {
			c.checkPlatformComponents(rel, doc)
		}
		switch typ {
		case "platform.protocol.http.request":
			c.checkHTTPRequestPolicy(rel, doc)
		case "platform.protocol.http.response":
			c.checkHTTPResponsePolicy(rel, doc)
		case "platform.configs":
			c.checkPlatformConfigs(rel, doc)
		}
	}
}

// checkSingletonTargets 校验单文件契约的 targets：固定文件，不允许 <file>。
func checkSingletonTargets(schema *Schema) error {
	t := schema.Targets
	if t.Dir == "" || t.Glob == "" || t.ID == "" {
		return fmt.Errorf("targets.dir/glob/id must not be empty")
	}
	if strings.Contains(t.ID, "<file>") || strings.Contains(t.Glob, "*") {
		return fmt.Errorf("singleton targets must use a fixed file, got id=%q glob=%q", t.ID, t.Glob)
	}
	return nil
}

// checkEnvironmentShape 校验 configs[].name 唯一，以及 require_https 下 API/Web 基地址使用 https。
func (c *Checker) checkEnvironmentShape(rel string, doc map[string]any) {
	envs := map[string]bool{}
	for _, raw := range asList(doc["configs"]) {
		item, _ := asMap(raw)
		if item == nil {
			continue
		}
		if name, _ := item["name"].(string); name != "" {
			if envs[name] {
				c.rulef("environment-shape", "%s: duplicate environment %s", rel, name)
			}
			envs[name] = true
		}
		security, _ := asMap(item["security"])
		if require, _ := security["require_https"].(bool); require {
			for _, key := range []string{"api_base_url", "web_base_url"} {
				if value, _ := item[key].(string); value != "" && !strings.HasPrefix(value, "https://") {
					c.rulef("environment-shape", "%s: %s must use https when security.require_https is true", rel, key)
				}
			}
		}
	}
}
