// observability.go 校验实现层日志字段切面的分组语义。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// logFieldAspectGroups 是 plug.logs.fields 的固定切面分组，顺序即契约字段顺序。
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
	path := filepath.Join(c.root, "contracts/plug/logs.yaml")
	doc, err := c.loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)

	required := map[string]bool{}
	for _, raw := range asList(doc["required"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		required[name] = true
	}

	fields, ok := asMap(doc["fields"])
	if !ok {
		return
	}
	groupFields := map[string]map[string]bool{}
	fieldEnums := map[string][]string{}
	shapes := map[string]logFieldShape{}
	owners := map[string]string{}
	for _, group := range logFieldAspectGroups {
		rawGroup, exists := fields[group]
		if !exists {
			continue
		}
		items := asList(rawGroup)
		if len(items) == 0 {
			continue
		}
		seen := map[string]bool{}
		for i, raw := range items {
			item, _ := asMap(raw)
			name := stringValue(item["id"])
			if name == "" {
				continue
			}
			seen[name] = true
			if required[name] {
				c.rulef("log-field-groups", "%s: fields.%s[%d] (%s) must not duplicate required", rel, group, i, name)
			}
			if _, seenEnum := fieldEnums[name]; !seenEnum && len(asList(item["enum"])) > 0 {
				vals := make([]string, 0, len(asList(item["enum"])))
				for _, raw := range asList(item["enum"]) {
					vals = append(vals, fmt.Sprint(raw))
				}
				sort.Strings(vals)
				fieldEnums[name] = vals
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
	c.checkLogFieldEnums(rel, fieldEnums)
}

// checkLogFieldEnums 对账日志字段枚举与其声明来源模板，防止手工复制后漂移。
func (c *Checker) checkLogFieldEnums(rel string, actual map[string][]string) {
	sources := []struct {
		logField string
		typ      string
		path     []string
	}{
		{"queryKind", "data.queries", []string{"queries", "tables", "kind"}},
		{"stepKind", "biz.services", []string{"services", "steps", "kind"}},
		{"tx", "biz.services", []string{"services", "steps", "query", "tx"}},
		{"side", "view.flows", []string{"operations", "steps", "kind"}},
		{"actionStepKind", "view.pages", []string{"actions", "steps", "kind"}},
	}
	for _, source := range sources {
		got, present := actual[source.logField]
		if !present {
			continue
		}
		want := c.logEnumsFromSchema(source.typ, source.path...)
		if len(want) == 0 || len(got) == 0 || !sameStringList(got, want) {
			c.rulef("log-field-groups", "%s: field %s enum %v must equal %s template enum %v", rel, source.logField, got, source.typ, want)
		}
	}
}

func (c *Checker) logEnumsFromSchema(typ string, path ...string) []string {
	schema, err := c.loadSchemaByType(typ)
	if err != nil {
		return nil
	}
	fields := schema.Fields
	var target Field
	for _, name := range path {
		field, ok := contractspec.FindField(fields, name)
		if !ok {
			return nil
		}
		target = field
		fields = append(append([]Field{}, field.Fields...), field.ItemFields...)
	}
	values := make([]string, 0, len(target.Enum))
	for _, raw := range target.Enum {
		values = append(values, fmt.Sprint(raw))
	}
	sort.Strings(values)
	return values
}

func sameStringList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
