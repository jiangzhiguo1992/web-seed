// widget_usage.go 校验 feature.widgets：全量镜像 _widgets，并与页面实际引用双向一致。
package check

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// widgetUsageInfo 是单个 widget 的页面使用汇总。
type widgetUsageInfo struct {
	Pages    map[string]bool
	Variants map[string]bool
}

func (c *Checker) checkFeatureWidgets() {
	schema, err := c.loadSchemaByType("feature.widgets")
	if err != nil {
		c.rulef("schema.load", "load feature.widgets schema: %v", err)
		return
	}
	if err := checkSingletonTargets(schema); err != nil {
		c.rulef("schema.targets", "%s: %v", schema.ID, err)
	}
	c.checkRules(schema)
	rel := filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	doc, err := loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	c.validateDoc(doc, schema.Fields, rel)
	c.checkFieldOrder(rel, schema.Fields, orderRules{})
	c.checkStability(doc, rel)
	c.checkWidgetUsageRegistry(rel, doc)
	c.checkWidgetComponents(rel, doc)
	c.checkWidgetRenders()
}

// checkWidgetComponents 校验 renders 的组件都能落到组件清单，且清单路径有效。
func (c *Checker) checkWidgetComponents(rel string, doc map[string]any) {
	if c.widgetRegistryErr {
		return
	}
	components, _ := asMap(doc["components"])
	if components == nil {
		c.rulef("widget-component-registry", "%s: components must be a mapping", rel)
		return
	}
	for name := range c.actualComponents() {
		if _, ok := components[name]; !ok {
			c.rulef("widget-component-registry", "%s: component %s is exported by ui-kit but not listed in components", rel, name)
		}
	}
	for name, spec := range c.widgetRegistry {
		if spec.Renders.Component != "" {
			if _, ok := components[spec.Renders.Component]; !ok {
				c.rulef("widget-component-registry", "%s: widget %s renders.component %q is not listed in components", rel, name, spec.Renders.Component)
			}
		}
		for variant, component := range spec.Renders.Variants {
			if _, ok := components[component]; !ok {
				c.rulef("widget-component-registry", "%s: widget %s variant %s component %q is not listed in components", rel, name, variant, component)
			}
		}
	}
	names := make([]string, 0, len(components))
	for name := range components {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry, _ := asMap(components[name])
		if entry == nil {
			c.rulef("widget-component-registry", "%s: component %s must be a mapping", rel, name)
			continue
		}
		kind := stringValue(entry["kind"])
		if kind != "sfc" && kind != "generated" {
			c.rulef("widget-component-registry", "%s: component %s kind must be sfc or generated", rel, name)
		}
		for key := range entry {
			if key != "kind" && key != "path" && key != "used_by" {
				c.rulef("widget-component-registry", "%s: component %s has unknown field %s", rel, name, key)
			}
		}
		if _, ok := entry["used_by"]; !ok {
			c.rulef("widget-component-registry", "%s: component %s missing used_by", rel, name)
		}
		path := stringValue(entry["path"])
		if path == "" {
			c.rulef("widget-component-registry", "%s: component %s missing path", rel, name)
		} else if _, err := os.Stat(filepath.Join(c.root, "apps/web/packages/ui-kit/src")); err == nil {
			if _, err := os.Stat(filepath.Join(c.root, path)); err != nil {
				c.rulef("widget-component-registry", "%s: component %s path %s does not exist", rel, name, path)
			}
		}
		for _, widget := range stringList(entry["used_by"]) {
			group, widgetName, ok := strings.Cut(widget, ".")
			if !ok || c.widgetGroup[widgetName] != group {
				c.rulef("widget-component-registry", "%s: component %s used_by %q is not a _widgets entry", rel, name, widget)
			}
		}
	}
}

// checkWidgetUsageRegistry 校验 widgets 分组与 _widgets 全量一致，并核对 pages/used_variants。
// actualComponents 扫描 ui-kit 实际导出的组件名；repo 不存在时返回空集。
func (c *Checker) actualComponents() map[string]bool {
	out := map[string]bool{}
	base := filepath.Join(c.root, "apps/web/packages/ui-kit/src")
	if _, err := os.Stat(base); err != nil {
		return out
	}
	files, _ := filepath.Glob(filepath.Join(base, "*.vue"))
	for _, file := range files {
		out[strings.TrimSuffix(filepath.Base(file), ".vue")] = true
	}
	exportRe := regexp.MustCompile(`export\s+const\s+([A-Z][A-Za-z0-9_]*)`)
	generated, _ := filepath.Glob(filepath.Join(base, "generated/*.ts"))
	for _, file := range generated {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		for _, match := range exportRe.FindAllStringSubmatch(string(raw), -1) {
			out[match[1]] = true
		}
	}
	return out
}

func (c *Checker) checkWidgetUsageRegistry(rel string, doc map[string]any) {
	c.loadWidgetRegistry()
	if c.widgetRegistryErr {
		return
	}
	widgetsDoc, err := loadYAML(filepath.Join(c.root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		c.rulef("schema.load", "contracts/_meta/_widgets.yaml: %v", err)
		return
	}
	pages := c.loadPageIndex()
	actual := map[string]*widgetUsageInfo{}
	for pageID, page := range pages {
		for _, widgetID := range page.WidgetOrder {
			widget := page.Widgets[widgetID]
			if widget.Widget == "" {
				continue
			}
			group, ok := c.widgetGroup[widget.Widget]
			if !ok || widget.Group != group {
				continue
			}
			key := group + "." + widget.Widget
			entry := actual[key]
			if entry == nil {
				entry = &widgetUsageInfo{Pages: map[string]bool{}, Variants: map[string]bool{}}
				actual[key] = entry
			}
			entry.Pages[pageID] = true
			for _, variant := range widget.Variants {
				entry.Variants[variant] = true
			}
		}
	}

	groups, _ := asMap(doc["widgets"])
	if groups == nil {
		c.rulef("widget-registry-mirror", "%s: widgets must be a group map", rel)
		return
	}
	knownGroups := map[string]bool{}
	for _, group := range widgetGroupOrder {
		knownGroups[group] = true
	}
	for group := range groups {
		if !knownGroups[group] {
			c.rulef("widget-registry-mirror", "%s: unknown widget group %q", rel, group)
		}
	}
	for _, group := range widgetGroupOrder {
		rawGroup := widgetsDoc[group]
		expectedGroup, _ := asMap(rawGroup)
		actualGroup, ok := asMap(groups[group])
		if !ok {
			c.rulef("widget-registry-mirror", "%s: missing widget group %s", rel, group)
			continue
		}
		if expectedGroup == nil {
			continue
		}
		if _, ok := actualGroup["$description"]; !ok {
			c.rulef("widget-registry-mirror", "%s: group %s missing $description", rel, group)
		}
		if want := stringValue(expectedGroup["$description"]); want != "" && stringValue(actualGroup["$description"]) != want {
			c.rulef("widget-registry-mirror", "%s: group %s $description must equal _widgets", rel, group)
		}
		expectedWidgets := widgetGroupNames(expectedGroup)
		actualWidgets := widgetGroupNames(actualGroup)
		if !sameStringSequence(expectedWidgets, actualWidgets) {
			c.rulef("widget-registry-mirror", "%s: group %s widgets are [%s], want [%s]",
				rel, group, strings.Join(actualWidgets, ", "), strings.Join(expectedWidgets, ", "))
		}
		for _, widget := range expectedWidgets {
			expected, _ := asMap(expectedGroup[widget])
			entry, ok := asMap(actualGroup[widget])
			if !ok || expected == nil {
				c.rulef("widget-registry-mirror", "%s: group %s missing widget %s", rel, group, widget)
				continue
			}
			where := fmt.Sprintf("%s: %s.%s", rel, group, widget)
			for _, field := range []string{"$description", "renders", "placements", "variants", "used_variants", "pages"} {
				if _, ok := entry[field]; !ok {
					c.rulef("widget-registry-mirror", "%s: missing %s", where, field)
				}
			}
			if want := stringValue(expected["$description"]); want != "" && stringValue(entry["$description"]) != want {
				c.rulef("widget-registry-mirror", "%s: $description must equal _widgets", where)
			}
			if !reflect.DeepEqual(entry["renders"], expected["renders"]) {
				c.rulef("widget-registry-mirror", "%s: renders must equal _widgets", where)
			}
			if !sameSet(placementSet(entry["placements"]), placementSet(expected["placements"])) {
				c.rulef("widget-registry-mirror", "%s: placements must equal _widgets", where)
			}
			declared := declaredVariantSet(expected)
			if !sameSet(stringSetFromAny(entry["variants"]), declared) {
				c.rulef("widget-registry-mirror", "%s: variants must equal _widgets", where)
			}
			for _, field := range []string{"variants", "used_variants", "pages"} {
				if duplicate := duplicateString(asList(entry[field])); duplicate != "" {
					c.rulef("widget-usage-coverage", "%s: %s contains duplicate %q", where, field, duplicate)
				}
			}
			for _, variant := range stringList(entry["used_variants"]) {
				if !declared[variant] {
					c.rulef("widget-usage-coverage", "%s: used_variant %q is not declared by _widgets", where, variant)
				}
			}
			for _, pageID := range stringList(entry["pages"]) {
				if _, ok := pages[pageID]; !ok {
					c.rulef("widget-usage-coverage", "%s: page %q does not exist", where, pageID)
				}
			}
			used := actual[group+"."+widget]
			wantPages := map[string]bool{}
			wantVariants := map[string]bool{}
			if used != nil {
				wantPages = used.Pages
				wantVariants = used.Variants
			}
			if !sameSet(stringSetFromAny(entry["pages"]), wantPages) {
				c.rulef("widget-usage-coverage", "%s: pages registered [%s] do not match actual [%s]",
					where, strings.Join(sortedSetKeys(stringSetFromAny(entry["pages"])), ", "), strings.Join(sortedSetKeys(wantPages), ", "))
			}
			if !sameSet(stringSetFromAny(entry["used_variants"]), wantVariants) {
				c.rulef("widget-usage-coverage", "%s: used_variants registered [%s] do not match actual [%s]",
					where, strings.Join(sortedSetKeys(stringSetFromAny(entry["used_variants"])), ", "), strings.Join(sortedSetKeys(wantVariants), ", "))
			}
		}
	}
}

// widgetGroupNames 返回分组下的 widget 名，按 YAML map 的稳定排序。
func widgetGroupNames(group map[string]any) []string {
	out := make([]string, 0, len(group))
	for name := range group {
		if strings.HasPrefix(name, "$") {
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func placementSet(raw any) map[string]bool {
	return stringSetFromAny(raw)
}

func stringSetFromAny(raw any) map[string]bool {
	out := map[string]bool{}
	for _, item := range asList(raw) {
		if value := stringValue(item); value != "" {
			out[value] = true
		}
	}
	return out
}

func declaredVariantSet(widget map[string]any) map[string]bool {
	out := map[string]bool{}
	for name := range asMapValue(widget["variants"]) {
		if !strings.HasPrefix(name, "$") {
			out[name] = true
		}
	}
	return out
}

func sameStringSequence(a, b []string) bool {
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

func duplicateString(items []any) string {
	seen := map[string]bool{}
	for _, item := range items {
		value := stringValue(item)
		if value == "" {
			continue
		}
		if seen[value] {
			return value
		}
		seen[value] = true
	}
	return ""
}
