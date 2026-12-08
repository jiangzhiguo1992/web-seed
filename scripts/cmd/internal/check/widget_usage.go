// widget_usage.go 校验 feature.widgets：只记录页面实际使用的 widget 与 pages。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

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
}

// checkWidgetUsageRegistry 校验 widgets 列出全部 _widgets 条目，值为完整页面 widget 路径集合。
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
	actual := map[string]map[string]bool{}
	for pageID, page := range pages {
		for _, id := range page.WidgetOrder {
			widget := page.Widgets[id]
			if widget.Widget == "" {
				continue
			}
			group, ok := c.widgetGroup[widget.Widget]
			if !ok || widget.Group != group {
				continue
			}
			key := group + "." + widget.Widget
			if actual[key] == nil {
				actual[key] = map[string]bool{}
			}
			actual[key][pageID+"."+page.WidgetPaths[id]] = true
		}
	}

	groups, ok := asMap(doc["widgets"])
	if !ok {
		c.rulef("widget-usage-coverage", "%s: widgets must be a mapping", rel)
		return
	}
	knownGroups := map[string]bool{}
	for _, group := range widgetGroupOrder {
		knownGroups[group] = true
	}
	for groupName := range groups {
		if !knownGroups[groupName] {
			c.rulef("widget-usage-coverage", "%s: unknown widget group %q", rel, groupName)
		}
	}
	declared := map[string]map[string]bool{}
	for _, groupName := range widgetGroupOrder {
		rawGroup := widgetsDoc[groupName]
		expectedGroup, _ := asMap(rawGroup)
		group, ok := asMap(groups[groupName])
		if !ok {
			c.rulef("widget-usage-coverage", "%s: missing widget group %s", rel, groupName)
			continue
		}
		for key := range group {
			if strings.HasPrefix(key, "$") {
				c.rulef("widget-usage-coverage", "%s: group %s must not declare %s", rel, groupName, key)
			}
		}
		expectedWidgets := widgetGroupNames(expectedGroup)
		actualWidgets := widgetGroupNames(group)
		if !sameStringSequence(expectedWidgets, actualWidgets) {
			c.rulef("widget-usage-coverage", "%s: group %s widgets are [%s], want [%s]",
				rel, groupName, strings.Join(actualWidgets, ", "), strings.Join(expectedWidgets, ", "))
		}
		for _, widgetName := range expectedWidgets {
			where := fmt.Sprintf("%s: %s.%s", rel, groupName, widgetName)
			rawEntry, ok := group[widgetName]
			if !ok {
				c.rulef("widget-usage-coverage", "%s: missing widget", where)
				continue
			}
			paths, ok := rawEntry.([]any)
			if !ok {
				c.rulef("widget-usage-coverage", "%s: must be a list of full widget paths", where)
				continue
			}
			key := groupName + "." + widgetName
			if declared[key] != nil {
				c.rulef("widget-usage-coverage", "%s: duplicate widget entry", where)
			}
			declared[key] = map[string]bool{}
			for _, rawPath := range paths {
				path := stringValue(rawPath)
				if path == "" {
					c.rulef("widget-usage-coverage", "%s: empty path", where)
					continue
				}
				if declared[key][path] {
					c.rulef("widget-usage-coverage", "%s: duplicate path %s", where, path)
				}
				declared[key][path] = true
				pageID := path
				if idx := strings.Index(path, ".ui."); idx > 0 {
					pageID = path[:idx]
				}
				page := pages[pageID]
				if page == nil || !widgetPathInPage(page, path) {
					c.rulef("widget-usage-coverage", "%s: %s is not a complete page widget path", where, path)
					continue
				}
				id := pathWidgetID(path)
				widget := page.Widgets[id]
				if widget.Group != groupName || widget.Widget != widgetName {
					c.rulef("widget-usage-coverage", "%s: %s points to %s.%s", where, path, widget.Group, widget.Widget)
				}
			}
		}
	}
	for key, paths := range actual {
		declaredPaths, ok := declared[key]
		if !ok {
			c.rulef("widget-usage-coverage", "%s: widget %s is used but has no entry", rel, key)
			continue
		}
		if !sameSet(declaredPaths, paths) {
			c.rulef("widget-usage-coverage", "%s: widget %s paths registered [%s] do not match actual [%s]",
				rel, key, strings.Join(sortedSetKeys(declaredPaths), ", "), strings.Join(sortedSetKeys(paths), ", "))
		}
	}
	for key, paths := range declared {
		if len(paths) == 0 {
			if actual[key] != nil {
				c.rulef("widget-usage-coverage", "%s: widget %s is used but paths are empty", rel, key)
			}
			continue
		}
		if actual[key] == nil {
			c.rulef("widget-usage-coverage", "%s: widget %s has paths but is not used by any page", rel, key)
		}
	}
}

func stringSetFromAny(raw any) map[string]bool {
	out := map[string]bool{}
	for _, item := range stringList(raw) {
		out[item] = true
	}
	return out
}

func duplicateString(items []string) string {
	seen := map[string]bool{}
	for _, item := range items {
		if seen[item] {
			return item
		}
		seen[item] = true
	}
	return ""
}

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
