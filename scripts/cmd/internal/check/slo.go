// slo.go 校验 SLO 指标引用与 platform.configs 中的目标/燃烧阈值。
package check

import (
	"path/filepath"
)

func (c *Checker) checkSLO() {
	path := filepath.Join(c.root, "contracts/platform/observability/slo.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	metrics := map[string]bool{}
	if mdoc, err := loadYAML(filepath.Join(c.root, "contracts/platform/observability/metrics.yaml")); err == nil {
		for _, raw := range asList(mdoc["metrics"]) {
			item, _ := asMap(raw)
			if name, _ := item["name"].(string); name != "" {
				metrics[name] = true
			}
		}
	}
	for i, raw := range asList(doc["slis"]) {
		sli, _ := asMap(raw)
		id, _ := sli["id"].(string)
		metric, _ := sli["metric"].(string)
		if metric != "" && !metrics[metric] {
			c.rulef("slo-refs", "%s: slis[%d] metric %s is not in platform.observability.metrics", rel, i, metric)
		}
		if id == "" {
			continue
		}
		prefix := "backend.operations.slo." + id + "."
		for _, name := range []string{"objective", "window"} {
			p, ok := c.configParamByPath(prefix + name)
			if !ok {
				c.rulef("slo-refs", "%s: slis[%d] requires %s%s in platform.configs", rel, i, prefix, name)
				continue
			}
			wantKind := "duration"
			if name == "objective" {
				wantKind = "number"
			}
			if p.Kind != wantKind {
				c.rulef("slo-refs", "%s: slis[%d] %s%s must be %s, got %s", rel, i, prefix, name, wantKind, p.Kind)
			}
		}
		if p, ok := c.configParamByPath(prefix + "threshold"); ok && p.Kind != "duration" {
			c.rulef("slo-refs", "%s: slis[%d] %sthreshold must be duration, got %s", rel, i, prefix, p.Kind)
		}
	}
	fast, fastOK := c.configParamByPath("backend.operations.slo.error_budget.fast_burn")
	slow, slowOK := c.configParamByPath("backend.operations.slo.error_budget.slow_burn")
	if !fastOK || !slowOK {
		c.rulef("slo-refs", "%s: error_budget requires backend.operations.slo.error_budget.{fast_burn,slow_burn} in platform.configs", rel)
		return
	}
	fastN, fastParsed := toFloat(fast.Default)
	slowN, slowParsed := toFloat(slow.Default)
	if fastParsed && slowParsed && fastN <= slowN {
		c.rulef("slo-refs", "%s: error_budget.fast_burn must be greater than slow_burn", rel)
	}
}
