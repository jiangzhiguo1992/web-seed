// observability.go 校验实现层日志字段切面的分组语义。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// logFieldAspectGroups 是 platform.logs.fields 的固定切面分组，顺序即契约字段顺序。
var logFieldAspectGroups = []string{"queries", "services", "protocols", "flows", "actions"}

type logFieldShape struct {
	typ  string
	pii  bool
	enum string
}

func logFieldShapeOf(item map[string]any) logFieldShape {
	enum := make([]string, 0, len(asList(item["enum"])))
	for _, raw := range asList(item["enum"]) {
		enum = append(enum, fmt.Sprint(raw))
	}
	sort.Strings(enum)
	pii, _ := item["pii"].(bool)
	return logFieldShape{typ: stringValue(item["type"]), pii: pii, enum: strings.Join(enum, "\x00")}
}

func (c *Checker) checkLogFields() {
	path := filepath.Join(c.root, "contracts/platform/logs.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)

	required := map[string]bool{}
	for i, raw := range asList(doc["required"]) {
		item, _ := asMap(raw)
		name := stringValue(item["name"])
		if name == "" {
			continue
		}
		if required[name] {
			c.rulef("log-field-groups", "%s: required[%d] duplicate %s", rel, i, name)
		}
		required[name] = true
	}

	fields, ok := asMap(doc["fields"])
	if !ok {
		c.rulef("log-field-groups", "%s: fields must be an object keyed by the five implementation-layer aspect groups", rel)
		return
	}
	known := map[string]bool{}
	for _, group := range logFieldAspectGroups {
		known[group] = true
	}
	allGroups := make([]string, 0, len(fields))
	for group := range fields {
		allGroups = append(allGroups, group)
	}
	sort.Strings(allGroups)
	for _, group := range allGroups {
		if !known[group] {
			c.rulef("log-field-groups", "%s: fields has unknown aspect group %s", rel, group)
		}
	}

	groupFields := map[string]map[string]bool{}
	shapes := map[string]logFieldShape{}
	owners := map[string]string{}
	for _, group := range logFieldAspectGroups {
		rawGroup, exists := fields[group]
		if !exists {
			c.rulef("log-field-groups", "%s: fields is missing aspect group %s", rel, group)
			continue
		}
		items := asList(rawGroup)
		if len(items) == 0 {
			c.rulef("log-field-groups", "%s: fields.%s must declare at least one field", rel, group)
			continue
		}
		seen := map[string]bool{}
		for i, raw := range items {
			item, _ := asMap(raw)
			name := stringValue(item["name"])
			if name == "" {
				continue
			}
			if seen[name] {
				c.rulef("log-field-groups", "%s: fields.%s[%d] duplicate %s", rel, group, i, name)
			}
			seen[name] = true
			if required[name] {
				c.rulef("log-field-groups", "%s: fields.%s[%d] (%s) must not duplicate required", rel, group, i, name)
			}
			shape := logFieldShapeOf(item)
			if prev, exists := shapes[name]; exists {
				if prev != shape {
					c.rulef("log-field-groups", "%s: fields.%s[%d] (%s) conflicts with fields.%s definition: type/enum/pii must match across groups", rel, group, i, name, owners[name])
				}
			} else {
				shapes[name] = shape
				owners[name] = group
			}
		}
		groupFields[group] = seen
	}

	for _, group := range logFieldAspectGroups {
		fieldsInGroup := groupFields[group]
		if len(fieldsInGroup) == 0 {
			continue
		}
		customized := false
		for name := range fieldsInGroup {
			shared := false
			for _, other := range logFieldAspectGroups {
				if other != group && groupFields[other][name] {
					shared = true
					break
				}
			}
			if !shared {
				customized = true
				break
			}
		}
		if !customized {
			c.rulef("log-field-groups", "%s: fields.%s must declare at least one field unique to this implementation layer (customize fields per layer)", rel, group)
		}
	}
}
