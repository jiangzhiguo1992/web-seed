// observability.go 校验日志字段与指标标签。
package check

import (
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func (c *Checker) checkLogFields() {
	path := filepath.Join(c.root, "contracts/platform/logs.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	seen := map[string]bool{}
	allowed := map[string]bool{"http": true, "job": true, "worker": true, "cli": true, "test": true}
	neverSeen := map[string]bool{}
	neverPatternRe := regexp.MustCompile(`^(\*_[a-z][a-z0-9_]*|[a-z][a-z0-9_]*)$`)
	for i, raw := range asList(doc["never_log"]) {
		name, _ := raw.(string)
		if name == "" {
			continue
		}
		if !neverPatternRe.MatchString(name) {
			c.rulef("log-field-refs", "%s: never_log[%d] %s must be snake_case or *suffix", rel, i, name)
		}
		if neverSeen[name] {
			c.rulef("log-field-refs", "%s: never_log[%d] duplicate %s", rel, i, name)
		}
		neverSeen[name] = true
	}
	neverLog := neverLogPatterns(doc)
	if len(neverLog) > 0 {
		files, _ := filepath.Glob(filepath.Join(c.root, "contracts/data/tables/*.yaml"))
		for _, file := range files {
			if filepath.Base(file) == "_base.yaml" {
				continue
			}
			table, err := loadYAML(file)
			if err != nil {
				continue
			}
			tableID, _ := table["id"].(string)
			for _, rawCol := range asList(table["columns"]) {
				col, _ := asMap(rawCol)
				sensitivity, _ := col["sensitivity"].(string)
				if sensitivity != "pii" && sensitivity != "secret" {
					continue
				}
				name, _ := col["id"].(string)
				if name != "" && !matchesNeverLog(name, neverLog) {
					c.rulef("log-field-refs", "%s: %s column %s (%s) is not covered by never_log", rel, tableID, name, sensitivity)
				}
			}
		}
	}
	for i, raw := range asList(doc["fields"]) {
		item, _ := asMap(raw)
		name, _ := item["name"].(string)
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("log-field-refs", "%s: fields[%d] duplicate %s", rel, i, name)
		}
		seen[name] = true
		if pii, _ := item["pii"].(bool); !pii && matchesNeverLog(name, neverLog) {
			c.rulef("log-field-refs", "%s: fields[%d] (%s): pii=false but is covered by never_log", rel, i, name)
		}
		for _, rawScope := range asList(item["required_for"]) {
			scope, _ := rawScope.(string)
			if scope != "" && !allowed[scope] {
				c.rulef("log-field-refs", "%s: fields[%d] unknown required_for %s", rel, i, scope)
			}
		}
	}
	requiredSeen := map[string]bool{}
	for i, raw := range asList(doc["required"]) {
		item, _ := asMap(raw)
		name, _ := item["name"].(string)
		if name == "" {
			continue
		}
		if requiredSeen[name] {
			c.rulef("log-field-refs", "%s: required[%d] duplicate %s", rel, i, name)
		}
		requiredSeen[name] = true
		if seen[name] {
			c.rulef("log-field-refs", "%s: required[%d] (%s) must not duplicate fields", rel, i, name)
		}
	}
	levelField, _ := doc["level_field"].(string)
	if levelField != "" && !seen[levelField] {
		declared := false
		for _, raw := range asList(doc["required"]) {
			if item, ok := asMap(raw); ok {
				if name, _ := item["name"].(string); name == levelField {
					declared = true
					break
				}
			}
		}
		if !declared {
			c.rulef("log-field-refs", "%s: level_field %s is not declared in required or fields", rel, levelField)
		}
	}
}

func (c *Checker) checkMonitoring() {
	path := filepath.Join(c.root, "contracts/platform/monitoring.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	labelRules, _ := asMap(doc["label_rules"])
	forbidden := map[string]bool{}
	for _, raw := range asList(labelRules["forbidden_labels"]) {
		if name, _ := raw.(string); name != "" {
			forbidden[name] = true
		}
	}
	naming, _ := asMap(doc["naming"])
	if pattern, _ := naming["pattern"].(string); pattern != "<subsystem>_<name>[_<unit>]" {
		c.rulef("metric-shape", "%s: naming.pattern must be <subsystem>_<name>[_<unit>], got %q", rel, pattern)
	}
	metricNameRe := regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z][a-z0-9]*)+$`)
	unitSuffixes := stringSet(asList(naming["unit_suffixes"]))
	seen := map[string]bool{}
	for i, raw := range asList(doc["metrics"]) {
		item, _ := asMap(raw)
		name, _ := item["name"].(string)
		if name == "" {
			continue
		}
		where := rel + ".metrics[" + strconv.Itoa(i) + "]"
		if seen[name] {
			c.rulef("metric-shape", "%s: duplicate metric %s", where, name)
		}
		seen[name] = true
		if !metricNameRe.MatchString(name) {
			c.rulef("metric-shape", "%s: metric name %s must match naming.pattern <subsystem>_<name>[_<unit>]", where, name)
		}
		kind, _ := item["kind"].(string)
		if kind != "" && kind != "counter" && kind != "gauge" && kind != "histogram" {
			c.rulef("metric-shape", "%s: unknown kind %s", where, kind)
		}
		switch kind {
		case "counter":
			if !strings.HasSuffix(name, "_total") {
				c.rulef("metric-shape", "%s: counter name must end with _total", where)
			}
		case "histogram":
			if !hasUnitSuffix(name, unitSuffixes) {
				c.rulef("metric-shape", "%s: histogram name must end with a unit suffix (%v)", where, sortedKeys(unitSuffixes))
			}
		}
		buckets := asList(item["buckets"])
		if len(buckets) > 0 {
			if kind != "histogram" {
				c.rulef("metric-shape", "%s: buckets are only allowed for histogram", where)
			}
			prev := 0.0
			for j, rawBucket := range buckets {
				value, ok := toFloat(rawBucket)
				if !ok || value <= 0 || (j > 0 && value <= prev) {
					c.rulef("metric-shape", "%s: buckets[%d] must be positive and strictly increasing", where, j)
					break
				}
				prev = value
			}
		}
		labels := map[string]bool{}
		for _, rawLabel := range asList(item["labels"]) {
			label, _ := rawLabel.(string)
			if label == "" {
				continue
			}
			if labels[label] {
				c.rulef("metric-shape", "%s: duplicate label %s", where, label)
			}
			labels[label] = true
			if forbidden[label] {
				c.rulef("metric-shape", "%s: forbidden label %s", where, label)
			}
		}
	}
	exporter, _ := asMap(doc["exporter"])
	options := stringSet(asList(exporter["options"]))
	if def, _ := exporter["default"].(string); def != "" {
		if len(options) > 0 && !options[def] {
			c.rulef("metric-shape", "%s: exporter.default %s is not in exporter.options", rel, def)
		}
	}
	configSource, _ := exporter["config_source"].(string)
	if strings.TrimSpace(configSource) == "" {
		c.rulef("metric-shape", "%s: exporter.config_source is required", rel)
	} else if !strings.HasPrefix(configSource, "platform.configs.") {
		c.rulef("metric-shape", "%s: exporter.config_source %s must be a platform.configs parameter", rel, configSource)
	} else {
		p, ok := c.configParamByPath(strings.TrimPrefix(configSource, "platform.configs."))
		if !ok {
			c.rulef("metric-shape", "%s: exporter.config_source %s is not declared in platform.configs", rel, configSource)
		} else {
			if p.Kind != "string" {
				c.rulef("metric-shape", "%s: exporter.config_source %s must have kind string, got %s", rel, configSource, p.Kind)
			}
			if len(options) > 0 {
				values := stringSet(p.Values)
				if len(values) == 0 {
					c.rulef("metric-shape", "%s: exporter.config_source %s must declare values matching exporter.options", rel, configSource)
				} else {
					for value := range options {
						if !values[value] {
							c.rulef("metric-shape", "%s: exporter.config_source %s is missing option %s", rel, configSource, value)
						}
					}
					for value := range values {
						if !options[value] {
							c.rulef("metric-shape", "%s: exporter.config_source %s has option %s not in exporter.options", rel, configSource, value)
						}
					}
				}
			}
		}
	}
	alertSeen := map[string]bool{}
	for i, raw := range asList(doc["alerts"]) {
		alert, _ := asMap(raw)
		if name, _ := alert["name"].(string); name != "" {
			if alertSeen[name] {
				c.rulef("slo-refs", "%s: alerts[%d] duplicate %s", rel, i, name)
			}
			alertSeen[name] = true
		}
	}
	for i, raw := range asList(doc["slis"]) {
		sli, _ := asMap(raw)
		id, _ := sli["id"].(string)
		metric, _ := sli["metric"].(string)
		if metric != "" && !seen[metric] {
			c.rulef("slo-refs", "%s: slis[%d] metric %s is not in platform.monitoring metrics", rel, i, metric)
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
	if fast.Default == nil || !fastParsed {
		c.rulef("slo-refs", "%s: error_budget.fast_burn must declare a numeric default", rel)
	}
	slowN, slowParsed := toFloat(slow.Default)
	if slow.Default == nil || !slowParsed {
		c.rulef("slo-refs", "%s: error_budget.slow_burn must declare a numeric default", rel)
	}
	if fastParsed && slowParsed && fastN <= slowN {
		c.rulef("slo-refs", "%s: error_budget.fast_burn must be greater than slow_burn", rel)
	}
}

// hasUnitSuffix 报告指标名是否以 unit_suffixes 中的单位结尾；_total 只用于 counter。
func hasUnitSuffix(name string, suffixes map[string]bool) bool {
	for suffix := range suffixes {
		if suffix != "_total" && strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func neverLogPatterns(doc map[string]any) []string {
	out := make([]string, 0, len(asList(doc["never_log"])))
	for _, raw := range asList(doc["never_log"]) {
		if name, _ := raw.(string); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func matchesNeverLog(name string, patterns []string) bool {
	for _, pattern := range patterns {
		if ok, _ := path.Match(pattern, name); ok {
			return true
		}
	}
	return false
}
