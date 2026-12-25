package check

import (
	"strings"
)

// checkMetaDoNotCoverage 要求每个 _meta YAML 都声明非空 do_not，并拒绝跨模板的完全重复项。
// do_not 是类型级软禁止项：可机检的约束应在字段规范、rules/checker 或测试中表达。
func (c *Checker) checkMetaDoNotCoverage() {
	seen := map[string]string{}
	for _, file := range glob(c.root, "contracts/_meta/*.yaml") {
		rel := relPath(c.root, file)
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		raw, ok := doc["do_not"]
		if !ok {
			c.rulef("schema.required", "%s: do_not is required", rel)
			continue
		}
		list, ok := asList2(raw)
		if !ok {
			c.rulef("schema.type", "%s: do_not must be a list", rel)
			continue
		}
		if len(list) == 0 {
			c.rulef("schema.len", "%s: do_not must not be empty", rel)
			continue
		}
		for i, item := range list {
			text, ok := item.(string)
			if !ok || strings.TrimSpace(text) == "" {
				c.rulef("schema.type", "%s: do_not[%d] must be a non-empty string", rel, i)
				continue
			}
			if prev, ok := seen[text]; ok {
				c.rulef("schema.do-not-duplicate", "%s: do_not duplicates %s: %s", rel, prev, text)
				continue
			}
			seen[text] = rel
		}
	}
}
