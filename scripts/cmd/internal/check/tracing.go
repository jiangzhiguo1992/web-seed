// tracing.go 校验 platform.observability.tracing 的 span 词汇。
package check

import (
	"path/filepath"
)

func (c *Checker) checkTracing() {
	path := filepath.Join(c.root, "contracts/platform/observability/tracing.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	propagation, _ := doc["propagation"].(string)
	if propagation != "w3c_tracecontext" {
		c.rulef("tracing-refs", "%s: propagation must be w3c_tracecontext", rel)
	}
	seen := map[string]bool{}
	for i, raw := range asList(doc["spans"]) {
		span, _ := asMap(raw)
		name, _ := span["name"].(string)
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("tracing-refs", "%s: spans[%d] duplicate name %s", rel, i, name)
		}
		seen[name] = true
		attrs := map[string]bool{}
		for _, rawAttr := range asList(span["attributes"]) {
			attr, _ := rawAttr.(string)
			if attr == "" {
				continue
			}
			if attrs[attr] {
				c.rulef("tracing-refs", "%s: spans[%d].%s duplicate attribute %s", rel, i, name, attr)
			}
			attrs[attr] = true
		}
	}
}
