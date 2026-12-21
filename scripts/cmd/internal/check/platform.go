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
	"platform.quality",
	"platform.protocol.http.request",
	"platform.protocol.http.response",
	"platform.protocol.http.middleware",
	"platform.logs",
	"platform.architecture",
	"platform.versions",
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

// checkEnvironmentShape 校验 backend/frontend 环境 id 唯一且集合一致，以及 require_https 下的 https 约束。
func (c *Checker) checkEnvironmentShape(rel string, doc map[string]any) {
	sets := map[string]map[string]bool{}
	itemsByDomain := map[string]map[string]map[string]any{}
	for _, domain := range []string{"backend", "frontend"} {
		ids := map[string]bool{}
		items := map[string]map[string]any{}
		for i, raw := range asList(doc[domain]) {
			item, _ := asMap(raw)
			if item == nil {
				continue
			}
			id, _ := item["id"].(string)
			if id != "" {
				if ids[id] {
					c.rulef("environment-shape", "%s: %s[%d] duplicate environment %s", rel, domain, i, id)
				}
				ids[id] = true
				items[id] = item
			}
			if domain == "backend" {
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
		sets[domain] = ids
		itemsByDomain[domain] = items
	}
	for id := range sets["backend"] {
		if !sets["frontend"][id] {
			c.rulef("environment-shape", "%s: environment %s is declared in backend but missing from frontend", rel, id)
		}
	}
	for id := range sets["frontend"] {
		if !sets["backend"][id] {
			c.rulef("environment-shape", "%s: environment %s is declared in frontend but missing from backend", rel, id)
		}
	}
	for id, fe := range itemsByDomain["frontend"] {
		be, ok := itemsByDomain["backend"][id]
		if !ok {
			continue
		}
		for _, key := range []string{"api_base_url", "web_base_url"} {
			if fv, _ := fe[key].(string); fv != "" {
				if bv, _ := be[key].(string); bv != fv {
					c.rulef("environment-shape", "%s: frontend %s.%s %q must equal backend %s", rel, id, key, fv, bv)
				}
			}
		}
	}
}
