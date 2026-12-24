// feature_widgets.go 解析并校验 page_widget 结构、widget 使用注册与展示绑定形状。

package check

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
)

type featureWidgetInfo struct {
	ID              string
	Path            string
	Summary         string
	Kind            string
	Ref             string
	Group           string
	Widget          string
	Bind            []string
	Triggers        []map[string]any
	Enable          string
	Visible         string
	OnShowed        string
	OnHided         string
	OnRefreshed     string
	HasContainer    bool
	ContainerLayout string
	Children        []*featureWidgetInfo
	ChildIDs        []string
}

func parseFeatureWidgets(fd *featureContainerDoc) {
	var walk func(items []any, prefix string, depth int)
	walk = func(items []any, prefix string, depth int) {
		for _, raw := range items {
			m, _ := asMap(raw)
			if m == nil {
				continue
			}
			id := stringValue(m["id"])
			if id == "" {
				continue
			}
			path := prefix + "." + id
			w := &featureWidgetInfo{
				ID:          id,
				Path:        path,
				Summary:     stringValue(m["summary"]),
				Kind:        stringValue(m["kind"]),
				Ref:         stringValue(m["widget"]),
				Bind:        stringList(m["bind"]),
				Enable:      stringValue(m["enable"]),
				Visible:     stringValue(m["visible"]),
				OnShowed:    stringValue(m["on_showed"]),
				OnHided:     stringValue(m["on_hided"]),
				OnRefreshed: stringValue(m["on_refreshed"]),
			}
			if group, widget, _, ok := splitWidgetRef(w.Ref); ok {
				w.Group, w.Widget = group, widget
			}
			for _, rawTrigger := range asList(m["triggers"]) {
				if trigger, _ := asMap(rawTrigger); trigger != nil {
					w.Triggers = append(w.Triggers, trigger)
				}
			}
			container, hasContainer := asMap(m["container"])
			w.HasContainer = hasContainer
			if hasContainer {
				w.ContainerLayout = stringValue(container["layout"])
			}
			for _, rawChild := range asList(m["children"]) {
				child, _ := asMap(rawChild)
				if child != nil {
					w.ChildIDs = append(w.ChildIDs, stringValue(child["id"]))
				}
			}
			fd.Widgets = append(fd.Widgets, w)
			fd.WidgetPaths = append(fd.WidgetPaths, path)
			fd.WidgetByPath[path] = w
			if _, exists := fd.WidgetByID[id]; !exists {
				fd.WidgetByID[id] = w
			}
			if depth >= pages.MaxWidgetDepth {
				continue
			}
			var children []any
			for _, rawChild := range asList(m["children"]) {
				if child, _ := asMap(rawChild); child != nil {
					children = append(children, child)
					// preserve pointer so we can report nesting independently below
					_ = child
				}
			}
			start := len(fd.Widgets)
			walk(children, path+".children", depth+1)
			for _, child := range fd.Widgets[start:] {
				// attach direct children after recursive parse
				for _, cid := range w.ChildIDs {
					if cid == child.ID {
						w.Children = append(w.Children, child)
						break
					}
				}
			}
		}
	}
	if fd.Family == "pages" {
		ui, _ := asMap(fd.Doc["ui"])
		for _, slot := range []string{"header", "footer", "nav", "aside", "body"} {
			walk(asList(ui[slot]), "ui."+slot, 0)
		}
		return
	}
	walk(asList(fd.Doc["ui"]), "ui", 0)
}

// featureWidgetBoundFields 展开 widget.bind 指向的 sources fields 名称（含嵌套）。
func (c *Checker) featureWidgetBoundFields(fd *featureContainerDoc, w *featureWidgetInfo) []string {
	var out []string
	for _, bind := range w.Bind {
		key, ok := featureBindSource(bind)
		if !ok {
			continue
		}
		for _, field := range c.featureSourceFields(fd, key) {
			if id := stringValue(field["id"]); id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

// checkFeatureWidgetShape 校验当前 bind 模型的 widget 形状约束。
func (c *Checker) checkFeatureWidgetShape(fd *featureContainerDoc) {
	paginationCount := 0
	for _, w := range fd.Widgets {
		where := fmt.Sprintf("%s.%s", fd.Rel, w.Path)
		hasTrigger := func(event string) bool {
			for _, trigger := range w.Triggers {
				if stringValue(trigger["event"]) == event {
					return true
				}
			}
			return false
		}
		switch w.Kind {
		case "input", "display", "feedback":
			// display.text 是静态文案，使用 summary 渲染，不绑定展示数据。
			if len(w.Bind) == 0 && w.Widget != "text" {
				c.rulef("page-widget-shape", "%s: kind=%s requires bind", where, w.Kind)
			}
		case "navigation", "action":
			if len(w.Triggers) == 0 {
				c.rulef("page-widget-shape", "%s: kind=%s requires triggers", where, w.Kind)
			}
		}
		switch w.Widget {
		case "form":
			if len(w.Bind) == 0 {
				c.rulef("page-widget-shape", "%s: form requires bind", where)
			} else if len(c.featureWidgetBoundFields(fd, w)) == 0 {
				c.rulef("page-widget-shape", "%s: form bound sources must declare fields", where)
			}
			if !hasTrigger("click") {
				c.rulef("page-widget-shape", "%s: form requires click trigger", where)
			}
		case "table", "detail", "timeline":
			if len(w.Bind) == 0 {
				c.rulef("page-widget-shape", "%s: %s requires bind source fields", where, w.Widget)
			} else if len(c.featureWidgetBoundFields(fd, w)) == 0 {
				c.rulef("page-widget-shape", "%s: %s bound sources must declare fields", where, w.Widget)
			}
		case "chart":
			if len(c.featureWidgetBoundFields(fd, w)) < 2 {
				c.rulef("page-widget-shape", "%s: chart requires at least two source fields (x then series)", where)
			}
		case "pagination":
			paginationCount++
			if len(w.Bind) != 1 {
				c.rulef("page-widget-shape", "%s: pagination requires exactly one bind", where)
			}
		case "field":
			if len(w.Bind) != 1 {
				c.rulef("page-widget-shape", "%s: field widget requires exactly one bind", where)
			}
		case "text":
			if len(w.Bind) > 1 {
				c.rulef("page-widget-shape", "%s: text widget accepts at most one bind", where)
			}
		}
	}
	if paginationCount > 1 {
		c.rulef("page-widget-shape", "%s: at most one pagination widget is supported, got %d", fd.Rel, paginationCount)
	}
}

// checkFeatureCopy 校验 widget 文案与来源字段说明具有业务语义，而不是字段名/类型的机械复述。
func (c *Checker) checkFeatureCopy(fd *featureContainerDoc) {
	for _, w := range fd.Widgets {
		summary := strings.TrimSpace(w.Summary)
		if summary == "" || summary == w.ID || pageMechanicalCopy.MatchString(summary) {
			c.rulef("page-copy", "%s: widget %s summary must be business copy, got %q", fd.Rel, w.ID, w.Summary)
		}
	}
	for key := range fd.Sources {
		for _, field := range c.featureSourceFields(fd, key) {
			id := stringValue(field["id"])
			desc := strings.TrimSpace(stringValue(field["description"]))
			typ := stringValue(field["type"])
			if desc == "" || desc == id || desc == typ || pageMechanicalCopy.MatchString(desc) {
				c.rulef("page-copy", "%s: source %s field %s description must be business copy, got %q", fd.Rel, key, id, stringValue(field["description"]))
			}
		}
	}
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
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	c.validateDoc(doc, schema.Fields, rel)
	c.checkFieldOrder(rel, schema.Fields, orderRules{})
	c.checkStability(doc, rel)
	c.loadWidgetRegistry()
	if c.widgetRegistryErr {
		return
	}
	// Expected group → widget → variant.
	expected := map[string]map[string][]string{}
	for name, spec := range c.widgetRegistry {
		group := c.widgetGroup[name]
		if expected[group] == nil {
			expected[group] = map[string][]string{}
		}
		var variants []string
		for _, v := range spec.Variants {
			variants = append(variants, v.Name)
		}
		expected[group][name] = variants
	}
	// Actual paths from three containers.
	actual := map[string]map[string]map[string]bool{}
	add := func(key, variant, path string) {
		if actual[key] == nil {
			actual[key] = map[string]map[string]bool{}
		}
		if actual[key][variant] == nil {
			actual[key][variant] = map[string]bool{}
		}
		actual[key][variant][path] = true
	}
	for _, fd := range c.loadFeatureDocs() {
		for _, w := range fd.Widgets {
			parts := strings.Split(strings.TrimPrefix(w.Ref, "_widgets."), ".")
			if len(parts) < 4 || parts[2] != "variants" {
				continue
			}
			add(parts[0]+"."+parts[1], parts[3], fd.ID+"."+w.Path)
		}
		if fd.UIPage != "" {
			parts := strings.Split(strings.TrimPrefix(fd.UIPage, "_widgets."), ".")
			if len(parts) >= 4 && parts[2] == "variants" {
				add(parts[0]+"."+parts[1], parts[3], fd.ID+".ui.page")
			}
		}
	}
	docWidgets, _ := asMap(doc["widgets"])
	// Every group/widget/variant must be present with exact key set.
	for group, widgets := range expected {
		gotGroup, ok := asMap(docWidgets[group])
		if !ok {
			c.rulef("widget-usage-coverage", "%s: missing widget group %s", rel, group)
			continue
		}
		for name, variants := range widgets {
			gotWidgetRaw, exists := gotGroup[name]
			if !exists {
				c.rulef("widget-usage-coverage", "%s: missing widget %s.%s", rel, group, name)
				continue
			}
			key := group + "." + name
			if len(variants) == 0 {
				if got, ok := asMap(gotWidgetRaw); !ok || len(got) != 0 {
					c.rulef("widget-usage-coverage", "%s: %s must be an empty mapping", rel, key)
				}
				// No variants: generator paths not tracked.
				continue
			}
			gotVariants, ok := asMap(gotWidgetRaw)
			if !ok {
				c.rulef("widget-usage-coverage", "%s: %s must map variants to path lists", rel, key)
				continue
			}
			for _, v := range variants {
				rawPaths, exists := gotVariants[v]
				if !exists {
					c.rulef("widget-usage-coverage", "%s: %s missing variant %s", rel, key, v)
					continue
				}
				paths := stringList(rawPaths)
				wantSet := actual[key][v]
				gotSet := map[string]bool{}
				for _, p := range paths {
					if gotSet[p] {
						c.rulef("widget-usage-coverage", "%s: %s.%s duplicate path %s", rel, key, v, p)
					}
					gotSet[p] = true
					fdID, path := featureSplitWidgetPath(p)
					fd := c.loadFeatureDocs()[fdID]
					if fd == nil {
						c.rulef("widget-usage-coverage", "%s: %s.%s unknown widget path %s", rel, key, v, p)
						continue
					}
					if path == "ui.page" {
						parts := strings.Split(strings.TrimPrefix(fd.UIPage, "_widgets."), ".")
						if len(parts) < 4 || parts[0]+"."+parts[1] != key || parts[3] != v {
							c.rulef("widget-usage-coverage", "%s: %s.%s points to %s", rel, key, v, fd.UIPage)
						}
						continue
					}
					if fd.WidgetByPath[path] == nil {
						c.rulef("widget-usage-coverage", "%s: %s.%s unknown widget path %s", rel, key, v, p)
					}
				}
				if !sameSet(gotSet, wantSet) {
					c.rulef("widget-usage-coverage", "%s: %s.%s paths %v do not match actual %v", rel, key, v, sortedSetKeys(gotSet), sortedSetKeys(wantSet))
				}
			}
			for v := range gotVariants {
				if !containsString(variants, v) {
					c.rulef("widget-usage-coverage", "%s: %s declares unknown variant %s", rel, key, v)
				}
			}
		}
		for name := range gotGroup {
			if _, ok := widgets[name]; !ok {
				c.rulef("widget-usage-coverage", "%s: unknown widget %s.%s", rel, group, name)
			}
		}
	}
	for group := range docWidgets {
		if _, ok := expected[group]; !ok {
			c.rulef("widget-usage-coverage", "%s: unknown widget group %s", rel, group)
		}
	}
}

func featureSplitWidgetPath(path string) (string, string) {
	if idx := strings.Index(path, ".ui."); idx > 0 {
		return path[:idx], path[idx+1:]
	}
	return "", ""
}
