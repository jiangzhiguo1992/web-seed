// slo.go 校验 SLO 指标引用与错误预算。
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
		metric, _ := sli["metric"].(string)
		if metric != "" && !metrics[metric] {
			c.rulef("slo-refs", "%s: slis[%d] metric %s is not in platform.observability.metrics", rel, i, metric)
		}
	}
	budget, _ := asMap(doc["error_budget"])
	fast, fastOK := toFloat(budget["fast_burn"])
	slow, slowOK := toFloat(budget["slow_burn"])
	if fastOK && slowOK && fast <= slow {
		c.rulef("slo-refs", "%s: error_budget.fast_burn must be greater than slow_burn", rel)
	}
}
