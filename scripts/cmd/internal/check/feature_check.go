// feature_check.go 是 feature.* 契约重构后的统一校验。
//
// 页面（feature.pages）、内联页面（feature.iframes）与弹框（feature.popups）共享
// 容器模型；规则、路由、主题、widget 使用索引都从这三类容器的事实计算后对账。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
)

var pageWidgetKinds = map[string]bool{
	"navigation": true,
	"input":      true,
	"display":    true,
	"action":     true,
	"feedback":   true,
}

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

type featureContainerDoc struct {
	Family       string
	TypeID       string
	Prefix       string
	Rel          string
	Doc          map[string]any
	ID           string
	OwnerClient  string
	Info         map[string]any
	Actions      map[string]any
	Sources      map[string]any
	SourceFields map[string][]map[string]any
	Widgets      []*featureWidgetInfo
	WidgetByPath map[string]*featureWidgetInfo
	WidgetByID   map[string]*featureWidgetInfo
	WidgetPaths  []string
	UIPage       string
}

func featureTypeOfFamily(family string) string { return "feature." + family }
func (c *Checker) featureStructuref(family, format string, args ...any) {
	switch family {
	case "iframes":
		c.rulef("iframe-structure", format, args...)
	case "popups":
		c.rulef("popup-structure", format, args...)
	default:
		c.rulef("page-structure", format, args...)
	}
}

func featureFamilyOfID(id string) string {
	for _, family := range []string{"pages", "iframes", "popups"} {
		if strings.HasPrefix(id, "feature."+family+".") {
			return family
		}
	}
	return ""
}

func (c *Checker) loadFeatureDocs() map[string]*featureContainerDoc {
	if c.featureDocsLoaded {
		return c.featureDocs
	}
	c.featureDocsLoaded = true
	c.featureDocs = map[string]*featureContainerDoc{}
	for _, family := range []string{"pages", "iframes", "popups"} {
		typ := featureTypeOfFamily(family)
		schema, err := c.loadSchemaByType(typ)
		if err != nil {
			continue
		}
		for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
			doc, err := c.loadYAML(file)
			if err != nil {
				continue
			}
			id, _ := doc["id"].(string)
			if id == "" {
				continue
			}
			fd := &featureContainerDoc{
				Family:       family,
				TypeID:       typ,
				Prefix:       "feature." + family + ".",
				Rel:          relPath(c.root, file),
				Doc:          doc,
				ID:           id,
				OwnerClient:  stringValue(doc["owner_client"]),
				WidgetByPath: map[string]*featureWidgetInfo{},
				WidgetByID:   map[string]*featureWidgetInfo{},
			}
			fd.Info, _ = asMap(doc["info"])
			fd.Actions, _ = asMap(doc["actions"])
			fd.Sources, _ = asMap(doc["sources"])
			fd.SourceFields = map[string][]map[string]any{}
			for key, rawSource := range fd.Sources {
				source, _ := asMap(rawSource)
				fd.SourceFields[key] = featureSourceSchemaFields(source)
			}
			if family == "pages" {
				if ui, _ := asMap(doc["ui"]); ui != nil {
					fd.UIPage = stringValue(ui["page"])
				}
			}
			parseFeatureWidgets(fd)
			c.featureDocs[id] = fd
			c.featureDocOrder = append(c.featureDocOrder, id)
		}
	}
	sort.Strings(c.featureDocOrder)
	return c.featureDocs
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

func (c *Checker) checkFeaturePages() {
	c.loadWidgetRegistry()
	c.loadPageTypeFamilies()
	if !c.widgetRegistryErr {
		c.checkWidgetRenderers()
		c.checkWidgetRenders()
	}
	c.loadFeatureDocs()
	for _, family := range []string{"pages", "iframes", "popups"} {
		c.checkFeatureContainerDocs(family)
	}
	for _, id := range c.featureDocOrder {
		if fd := c.featureDocs[id]; fd != nil {
			c.checkFeatureContainer(fd)
		}
	}
	c.checkFeatureRoutesCross()
	c.checkFeatureInfoRoutes()
}

func (c *Checker) checkFeatureContainerDocs(family string) {
	typ := featureTypeOfFamily(family)
	schema, err := c.loadSchemaByType(typ)
	if err != nil {
		c.rulef("schema.load", "load %s schema: %v", typ, err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		rel := relPath(c.root, file)
		doc, err := c.loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkTargetFileName(schema, filepath.Base(file), rel)
		c.checkStability(doc, rel)
		id := stringValue(doc["id"])
		if want := schema.Targets.FileID(filepath.Base(file)); id != want {
			c.featureStructuref(family, "%s: id %q must be %q", rel, id, want)
		}
	}
}

func (c *Checker) checkFeatureContainer(fd *featureContainerDoc) {
	if fd.OwnerClient == "" {
		c.featureStructuref(fd.Family, "%s: owner_client is required", fd.Rel)
	} else if name, ok := clientName(fd.OwnerClient); !ok || !c.clientSet()[name] {
		c.featureStructuref(fd.Family, "%s: owner_client %s must be a registered platform client", fd.Rel, fd.OwnerClient)
	}
	if fd.Family == "pages" {
		ui, _ := asMap(fd.Doc["ui"])
		if body := asList(ui["body"]); len(body) == 0 {
			c.featureStructuref(fd.Family, "%s: ui.body must not be empty", fd.Rel)
		}
		pageRef := stringValue(ui["page"])
		if _, _, _, ok := splitWidgetRef(pageRef); !ok {
			c.rulef("page-widget-ref", "%s: ui.page must be a full _widgets.page reference, got %q", fd.Rel, pageRef)
		} else if _, _, _, ok := c.resolveWidgetSelection(pageRef); !ok {
			c.rulef("page-widget-ref", "%s: ui.page references unknown page widget or variant %s", fd.Rel, pageRef)
		} else if group, _, _, _ := splitWidgetRef(pageRef); group != "page" {
			c.rulef("page-widget-ref", "%s: ui.page must reference the page group, got %s", fd.Rel, group)
		}
	} else if len(asList(fd.Doc["ui"])) == 0 {
		c.featureStructuref(fd.Family, "%s: ui must not be empty", fd.Rel)
	}
	seenID := map[string]string{}
	for _, w := range fd.Widgets {
		if prev, exists := seenID[w.ID]; exists && prev != w.Path {
			c.featureStructuref(fd.Family, "%s: duplicate widget id %s at %s and %s", fd.Rel, w.ID, prev, w.Path)
		} else {
			seenID[w.ID] = w.Path
		}
		if strings.Count(w.Path, ".children.")+1 > pages.MaxWidgetDepth {
			c.featureStructuref(fd.Family, "%s: widget nesting exceeds %d levels", fd.Rel, pages.MaxWidgetDepth)
		}
	}
	for _, w := range fd.Widgets {
		if !pageWidgetKinds[w.Kind] {
			c.rulef("page-widget-ref", "%s: widget %s has unsupported kind %q", fd.Rel, w.Path, w.Kind)
		}
		if _, _, _, ok := splitWidgetRef(w.Ref); !ok {
			c.rulef("page-widget-ref", "%s: widget %s has invalid widget reference %q", fd.Rel, w.Path, w.Ref)
		} else if _, _, _, ok := c.resolveWidgetSelection(w.Ref); !ok {
			c.rulef("page-widget-ref", "%s: widget %s references unknown widget/variant %s", fd.Rel, w.Path, w.Ref)
		} else if w.Group != w.Kind {
			c.rulef("page-widget-ref", "%s: widget %s group %s must equal kind %s", fd.Rel, w.Path, w.Group, w.Kind)
		}
		if w.Widget == "toast" {
			c.rulef("page-widget-ref", "%s: widget %s must not render toast directly; open feature.popups.common_toast instead", fd.Rel, w.Path)
		}
		if w.Widget == "alert" {
			c.rulef("page-widget-ref", "%s: widget %s must not render alert directly; declare errors.show kind=alert target feature.popups.common_alert instead", fd.Rel, w.Path)
		}
		hasChildren := len(w.ChildIDs) > 0
		if w.HasContainer != hasChildren {
			c.featureStructuref(fd.Family, "%s: widget %s container and children must be declared together", fd.Rel, w.Path)
		}
		if w.HasContainer && hasChildren {
			if _, _, _, ok := splitWidgetRef(w.ContainerLayout); !ok {
				c.rulef("page-widget-ref", "%s: widget %s container.layout must be a full layout widget reference, got %q", fd.Rel, w.Path, w.ContainerLayout)
			} else if _, _, _, ok := c.resolveWidgetSelection(w.ContainerLayout); !ok {
				c.rulef("page-widget-ref", "%s: widget %s container.layout references unknown layout widget or variant %s", fd.Rel, w.Path, w.ContainerLayout)
			} else if group, _, _, _ := splitWidgetRef(w.ContainerLayout); group != "layout" {
				c.rulef("page-widget-ref", "%s: widget %s container.layout must reference the layout group, got %s", fd.Rel, w.Path, group)
			}
		}
		for _, tr := range w.Triggers {
			ref := stringValue(tr["action"])
			if ref == "" {
				continue
			}
			if !strings.HasPrefix(ref, fd.ID+".actions.") {
				c.rulef("page-widget-binding", "%s: widget %s trigger action must reference an action in the same container: %s", fd.Rel, w.Path, ref)
			} else if c.featureAction(fd, ref) == nil {
				c.rulef("page-widget-binding", "%s: widget %s trigger action references unknown action %s", fd.Rel, w.Path, ref)
			}
		}
		for _, field := range []string{"Enable", "Visible", "OnShowed", "OnHided", "OnRefreshed"} {
			var ref string
			switch field {
			case "Enable":
				ref = w.Enable
			case "Visible":
				ref = w.Visible
			case "OnShowed":
				ref = w.OnShowed
			case "OnHided":
				ref = w.OnHided
			case "OnRefreshed":
				ref = w.OnRefreshed
			}
			if ref == "" {
				continue
			}
			if !strings.HasPrefix(ref, fd.ID+".actions.") || c.featureAction(fd, ref) == nil {
				c.rulef("page-widget-binding", "%s: widget %s %s references unknown local action %s", fd.Rel, w.Path, field, ref)
				continue
			}
			if field == "Visible" && !featureActionHasBooleanReturn(c.featureAction(fd, ref), "visible") {
				c.rulef("page-widget-binding", "%s: widget %s visible action %s must declare a boolean visible return", fd.Rel, w.Path, ref)
			}
			if field == "Enable" && !featureActionHasBooleanReturn(c.featureAction(fd, ref), "enabled") {
				c.rulef("page-widget-binding", "%s: widget %s enable action %s must declare a boolean enabled return", fd.Rel, w.Path, ref)
			}
		}
		for _, bind := range w.Bind {
			if key, ok := featureBindSource(bind); ok {
				if _, exists := fd.Sources[key]; !exists {
					c.rulef("page-widget-binds", "%s: widget %s binds unknown source %s", fd.Rel, w.Path, bind)
				}
			} else if !featureBindInfoSignature(fd, bind) {
				c.rulef("page-widget-binds", "%s: widget %s bind %s must be sources.<sourceKey> or info.params|returns.<signature>", fd.Rel, w.Path, bind)
			}
		}
	}
	// sources ↔ widgets 双向
	for key, raw := range fd.Sources {
		source, _ := asMap(raw)
		declaredPaths := stringList(source["widgets"])
		wantPaths := map[string]bool{}
		for _, w := range fd.Widgets {
			if containsString(w.Bind, "sources."+key) {
				wantPaths[w.Path] = true
			}
		}
		gotPaths := map[string]bool{}
		for _, p := range declaredPaths {
			if fd.WidgetByPath[p] == nil {
				c.rulef("page-widget-binds", "%s: source %s lists unknown widget %s", fd.Rel, key, p)
				continue
			}
			gotPaths[p] = true
		}
		if !sameSet(gotPaths, wantPaths) {
			c.rulef("page-widget-binds", "%s: source %s widgets %v must equal widgets binding sources.%s %v", fd.Rel, key, sortedSetKeys(gotPaths), key, sortedSetKeys(wantPaths))
		}
		if len(declaredPaths) == 0 {
			c.rulef("page-widget-binding", "%s: source %s must be bound by at least one widget", fd.Rel, key)
		}
		c.checkFeatureSource(fd, key, source)
	}
	c.usedByFromSourcesAndTriggers(fd)
	c.checkFeatureInfoSignatures(fd)
	c.checkFeatureInfoFlows(fd)
	c.checkFeatureActions(fd)
	c.checkFeatureCopy(fd)
	c.checkFeatureFieldBindings(fd)
	c.checkFeatureFieldSensitivity(fd)
	c.checkFeatureWidgetShape(fd)
}

// featureSourceSchemaFields 递归展开 sources.<key>.schemas[].fields（含嵌套 fields）。
func featureSourceSchemaFields(source map[string]any) []map[string]any {
	var out []map[string]any
	var walk func([]any)
	walk = func(items []any) {
		for _, rawField := range items {
			field, _ := asMap(rawField)
			if field == nil {
				continue
			}
			out = append(out, field)
			if nested := asList(field["fields"]); len(nested) > 0 {
				walk(nested)
			}
		}
	}
	for _, rawSchema := range asList(source["schemas"]) {
		schema, _ := asMap(rawSchema)
		walk(asList(schema["fields"]))
	}
	return out
}

func (c *Checker) featureSourceFields(fd *featureContainerDoc, key string) []map[string]any {
	if fd.SourceFields != nil {
		if fields, ok := fd.SourceFields[key]; ok {
			return fields
		}
	}
	source, _ := asMap(fd.Sources[key])
	fields := featureSourceSchemaFields(source)
	if fd.SourceFields == nil {
		fd.SourceFields = map[string][]map[string]any{}
	}
	fd.SourceFields[key] = fields
	return fields
}

// featureBindSource 从完整 bind 路径中取出 sources.<key> 的 key。
func featureBindSource(bind string) (string, bool) {
	const prefix = "sources."
	if !strings.HasPrefix(bind, prefix) {
		return "", false
	}
	key := strings.TrimPrefix(bind, prefix)
	if key == "" || strings.Contains(key, ".") {
		return "", false
	}
	return key, true
}

// featureBindInfoSignature 校验 bind 是否指向本容器 info.params/returns 的现存签名。
func featureBindInfoSignature(fd *featureContainerDoc, bind string) bool {
	parts := strings.Split(bind, ".")
	if len(parts) != 3 || parts[0] != "info" || (parts[1] != "params" && parts[1] != "returns") {
		return false
	}
	sigs, _ := asMap(fd.Info[parts[1]])
	if sigs == nil {
		return false
	}
	_, ok := sigs[parts[2]]
	return ok
}

func featureActionHasBooleanReturn(action map[string]any, id string) bool {
	for _, ret := range featureParamList(action, "returns") {
		if stringValue(ret["id"]) != id {
			continue
		}
		return normalizeContractType(stringValue(ret["type"])) == "bool" || stringValue(ret["type"]) == "_types.basics.boolean"
	}
	return false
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
			if len(w.Bind) == 0 {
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
			if len(w.Bind) != 1 {
				c.rulef("page-widget-shape", "%s: text widget requires exactly one bind", where)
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

// checkFeatureFieldSensitivity 校验解析到实体 secret 字段的来源字段必须显式 secret/edit，不能作为展示字段。
func (c *Checker) checkFeatureFieldSensitivity(fd *featureContainerDoc) {
	for key, raw := range fd.Sources {
		source, _ := asMap(raw)
		allowed := map[string]string{}
		for _, rawBinding := range asList(source["actions"]) {
			binding, _ := asMap(rawBinding)
			if stringValue(binding["kind"]) != "by_returns" {
				continue
			}
			action := c.featureAction(fd, stringValue(binding["action"]))
			if action == nil {
				continue
			}
			for _, ret := range featureParamList(action, "returns") {
				c.collectTypeFields(stringValue(ret["type"]), allowed, map[string]bool{})
			}
		}
		for _, field := range c.featureSourceFields(fd, key) {
			name := stringValue(field["id"])
			value := stringValue(field["value"])
			sourceName := name
			if idx := strings.LastIndex(value, "."); idx >= 0 {
				sourceName = value[idx+1:]
			}
			if idx := strings.LastIndex(sourceName, "[]"); idx >= 0 {
				sourceName = sourceName[:idx]
			}
			if name == "" || allowed[sourceName] != sensitivitySecret {
				continue
			}
			if !boolValue(field["secret"]) {
				c.rulef("page-field-sensitivity", "%s: source %s secret field %s must declare secret: true", fd.Rel, key, name)
			}
			if !boolValue(field["edit"]) {
				c.rulef("page-field-sensitivity", "%s: source %s display widget must not bind secret field %s", fd.Rel, key, name)
			}
		}
	}
}

// checkFeatureFieldBindings 校验动作参数被 to_params source 或 step.input 消费，且 edit=true 字段被 params 输入消费。
func (c *Checker) checkFeatureFieldBindings(fd *featureContainerDoc) {
	consumedFields := map[string]bool{}
	topics := c.loadTopics()
	for name, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		params := featureParamList(action, "params")
		for _, param := range params {
			paramID := stringValue(param["id"])
			if paramID == "" {
				continue
			}
			consumed := false
			for _, rawSource := range fd.Sources {
				source, _ := asMap(rawSource)
				for _, rawBinding := range asList(source["actions"]) {
					binding, _ := asMap(rawBinding)
					if stringValue(binding["action"]) == fd.ID+".actions."+name && stringValue(binding["kind"]) == "to_params" {
						consumed = true
					}
				}
			}
			for _, rawStep := range asList(action["steps"]) {
				step, _ := asMap(rawStep)
				for _, rawIn := range asList(step["input"]) {
					in, _ := asMap(rawIn)
					value := stringValue(in["value"])
					if value == "params."+paramID || strings.HasPrefix(value, "params."+paramID+".") {
						consumed = true
						consumedFields[paramID] = true
					}
				}
			}
			for _, topic := range topics {
				for _, sub := range topic.Subscribers {
					if sub == fd.ID+".actions."+name {
						consumed = true
					}
				}
			}
			if !consumed {
				c.rulef("page-field-binding", "%s: action %s param %s is not consumed by a source or step.input", fd.Rel, name, paramID)
			}
		}
	}
	for key := range fd.Sources {
		for _, field := range c.featureSourceFields(fd, key) {
			name := stringValue(field["id"])
			if name == "" || !boolValue(field["edit"]) {
				continue
			}
			if !consumedFields[name] {
				c.rulef("page-field-refs", "%s: form field %s is not consumed by any operations step", fd.Rel, name)
			}
		}
	}
}

func (c *Checker) usedByFromSourcesAndTriggers(fd *featureContainerDoc) {
	expected := map[string]map[string]bool{}
	add := func(action, ref string) {
		if action == "" || ref == "" {
			return
		}
		if expected[action] == nil {
			expected[action] = map[string]bool{}
		}
		expected[action][ref] = true
	}
	for _, raw := range fd.Sources {
		source, _ := asMap(raw)
		for _, rawBinding := range asList(source["actions"]) {
			binding, _ := asMap(rawBinding)
			if ref := stringValue(binding["action"]); strings.HasPrefix(ref, fd.ID+".actions.") {
				action := strings.TrimPrefix(ref, fd.ID+".actions.")
				for _, widgetPath := range stringList(source["widgets"]) {
					add(action, fd.ID+"."+widgetPath)
				}
			}
		}
	}
	for _, w := range fd.Widgets {
		for _, trigger := range w.Triggers {
			if ref := stringValue(trigger["action"]); strings.HasPrefix(ref, fd.ID+".actions.") {
				add(strings.TrimPrefix(ref, fd.ID+".actions."), fd.ID+"."+w.Path)
			}
		}
		for _, ref := range []string{w.Enable, w.Visible, w.OnShowed, w.OnHided, w.OnRefreshed} {
			if strings.HasPrefix(ref, fd.ID+".actions.") {
				add(strings.TrimPrefix(ref, fd.ID+".actions."), fd.ID+"."+w.Path)
			}
		}
	}
	for _, rawInit := range asList(fd.Info["inits"]) {
		ref, _ := rawInit.(string)
		if strings.HasPrefix(ref, fd.ID+".actions.") {
			action := strings.TrimPrefix(ref, fd.ID+".actions.")
			add(action, fd.ID+".info.inits."+action)
		}
	}
	for tid, topic := range c.loadTopics() {
		for _, ref := range topic.Subscribers {
			if strings.HasPrefix(ref, fd.ID+".actions.") {
				add(strings.TrimPrefix(ref, fd.ID+".actions."), "feature.topics.broadcasts."+tid)
			}
		}
	}
	var exports []string
	for name, raw := range fd.Actions {
		action, _ := asMap(raw)
		got := map[string]bool{}
		for _, ref := range stringList(action["used_by"]) {
			got[ref] = true
		}
		if !sameSet(got, expected[name]) {
			c.rulef("page-widget-binding", "%s: action %s used_by %v must equal sources/triggers refs %v", fd.Rel, name, sortedSetKeys(got), sortedSetKeys(expected[name]))
		}
		if boolValue(action["export"]) {
			exports = append(exports, fd.ID+".actions."+name)
		}
	}
	sort.Strings(exports)
	if !sameStringSet(stringList(fd.Info["exports"]), exports) {
		c.rulef("page-widget-binding", "%s: info.exports %v must equal exported actions %v", fd.Rel, stringList(fd.Info["exports"]), exports)
	}
}

func (c *Checker) featureAction(fd *featureContainerDoc, ref string) map[string]any {
	prefix := fd.ID + ".actions."
	if !strings.HasPrefix(ref, prefix) {
		return nil
	}
	name := strings.TrimPrefix(ref, prefix)
	action, _ := asMap(fd.Actions[name])
	return action
}

func featureParamList(action map[string]any, key string) []map[string]any {
	var out []map[string]any
	for _, raw := range asList(action[key]) {
		if item, _ := asMap(raw); item != nil {
			out = append(out, item)
		}
	}
	return out
}

func featureFieldByName(items []map[string]any, name string) map[string]any {
	for _, item := range items {
		if stringValue(item["id"]) == name {
			return item
		}
	}
	return nil
}

func featureParamRequired(p map[string]any) bool {
	_, hasDefault := p["default"]
	return !hasDefault
}

func featureTypesCompatible(c *Checker, declared, actual string) bool {
	rawDeclared := strings.TrimPrefix(strings.TrimSpace(declared), "*")
	rawActual := strings.TrimPrefix(strings.TrimSpace(actual), "*")
	if rawDeclared == rawActual || c.pageTypeCompatible(rawDeclared, rawActual) || c.pageTypeCompatible(rawActual, rawDeclared) {
		return true
	}
	declared = strings.TrimPrefix(normalizeContractType(declared), "*")
	actual = strings.TrimPrefix(normalizeContractType(actual), "*")
	if declared == actual {
		return true
	}
	return c.pageTypeCompatible(declared, actual) || c.pageTypeCompatible(actual, declared)
}

func featureSourcePathSegment(segment string) (string, int, bool) {
	arrays := 0
	for strings.HasSuffix(segment, "[]") {
		arrays++
		segment = strings.TrimSuffix(segment, "[]")
	}
	if segment == "" {
		return "", 0, false
	}
	for i, r := range segment {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return "", 0, false
	}
	return segment, arrays, true
}

// featureSourceFieldType 解析 schemas[].type 下的字段或嵌套字段路径，例如 items[].id。
func featureSourceFieldType(c *Checker, fd *featureContainerDoc, source map[string]any, typ, path string) (string, bool, bool) {
	if typ == "_types.structures.object" {
		if strings.ContainsAny(path, ".[]") {
			return "", false, false
		}
		for _, raw := range asList(source["actions"]) {
			binding, _ := asMap(raw)
			if stringValue(binding["kind"]) != "to_params" {
				continue
			}
			action := c.featureAction(fd, stringValue(binding["action"]))
			if action == nil {
				continue
			}
			if param := featureFieldByName(featureParamList(action, "params"), path); param != nil {
				return stringValue(param["type"]), boolValue(param["nullable"]), true
			}
		}
		return "", false, false
	}
	current := stringValue(typ)
	current = normalizeContractType(current)
	nullable := false
	for _, part := range strings.Split(path, ".") {
		name, arrays, ok := featureSourcePathSegment(part)
		if !ok {
			return "", false, false
		}
		current = strings.TrimPrefix(current, "*")
		next, ok := c.resolveTypeField(current, name)
		if !ok {
			return "", false, false
		}
		if fieldNullable, known := c.resolveTypeFieldNullable(current, name); known && fieldNullable {
			nullable = true
		}
		if strings.HasPrefix(strings.TrimSpace(next), "*") {
			nullable = true
		}
		current = strings.TrimPrefix(normalizeContractType(next), "*")
		for i := 0; i < arrays; i++ {
			if !strings.HasPrefix(current, "List<") || !strings.HasSuffix(current, ">") {
				return "", false, false
			}
			inner := strings.TrimSpace(current[len("List<") : len(current)-1])
			current = strings.TrimPrefix(normalizeContractType(inner), "*")
		}
	}
	return current, nullable, true
}

func featureTypeReachable(c *Checker, root, target string) bool {
	root = normalizeContractType(root)
	target = normalizeContractType(target)
	if featureTypesCompatible(c, root, target) {
		return true
	}
	types := map[string]string{}
	c.collectTypeFieldTypes(root, types, map[string]bool{})
	for _, fieldType := range types {
		normalized := normalizeContractType(fieldType)
		for strings.HasPrefix(normalized, "List<") && strings.HasSuffix(normalized, ">") {
			normalized = normalizeContractType(strings.TrimSuffix(strings.TrimPrefix(normalized, "List<"), ">"))
		}
		if featureTypesCompatible(c, normalized, target) {
			return true
		}
	}
	return false
}

func invalidNaturalLanguageDescription(v string) bool {
	t := strings.TrimSpace(v)
	if t == "" || placeholderParamValidation(t) {
		return true
	}
	if strings.ContainsAny(t, "={};<>") || strings.Contains(t, "&&") || strings.Contains(t, "||") {
		return true
	}
	lower := strings.ToLower(t)
	for _, prefix := range []string{"if ", "if(", "for ", "for(", "while ", "return ", "const ", "let ", "function "} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func featureSourceStructuredType(typ string) bool {
	t := strings.TrimPrefix(normalizeContractType(typ), "*")
	if strings.HasPrefix(t, "_types.basics.") || strings.HasPrefix(t, "_types.customs.") || strings.HasPrefix(t, "data.enums.") || t == "error" {
		return false
	}
	return strings.HasPrefix(t, "List<") || strings.HasPrefix(t, "Map<") || strings.HasPrefix(t, "_types.structures.") || strings.HasPrefix(t, "data.entities.") || strings.HasPrefix(t, "cap.services.")
}

// checkFeatureSource 校验 sources.<key>：字段树对账 schema 类型、嵌套字段、动作 params/returns 与 sources.actions.kind。
func (c *Checker) checkFeatureSource(fd *featureContainerDoc, key string, source map[string]any) {
	schemas := asList(source["schemas"])
	if len(schemas) == 0 {
		c.rulef("page-widget-binds", "%s: source %s schemas must not be empty", fd.Rel, key)
		return
	}
	seenField := map[string]bool{}
	topByID := map[string]map[string]any{}
	schemaTypes := []string{}
	schemaTopFields := map[string]map[string]map[string]any{}
	var walkFields func(schemaType string, fields []any)
	walkFields = func(schemaType string, fields []any) {
		for _, rawField := range fields {
			item, _ := asMap(rawField)
			if item == nil {
				continue
			}
			id := stringValue(item["id"])
			value := stringValue(item["value"])
			declaredType := stringValue(item["type"])
			if id == "" || value == "" {
				c.rulef("page-widget-binds", "%s: source %s schemas.%s fields require id and value", fd.Rel, key, schemaType)
				continue
			}
			if seenField[id] {
				c.rulef("page-widget-binds", "%s: source %s repeats field id %s across schemas", fd.Rel, key, id)
				continue
			}
			seenField[id] = true
			if top := schemaTopFields[schemaType]; top == nil {
				schemaTopFields[schemaType] = map[string]map[string]any{}
			}
			prefix := schemaType + "."
			if !strings.HasPrefix(value, prefix) {
				c.rulef("page-widget-binds", "%s: source %s field %s value %s must start with schema type %s plus '.'", fd.Rel, key, id, value, schemaType)
				continue
			}
			sourceName := strings.TrimPrefix(value, prefix)
			if sourceName == "" {
				c.rulef("page-widget-binds", "%s: source %s field %s value %s must be %s followed by a field path", fd.Rel, key, id, value, prefix)
				continue
			}
			actualType, nullable, ok := featureSourceFieldType(c, fd, source, schemaType, sourceName)
			if !ok {
				c.rulef("page-widget-binds", "%s: source %s field %s value %s must reference a field that exists in %s", fd.Rel, key, id, value, schemaType)
				continue
			}
			if declaredType != "" && !featureTypesCompatible(c, declaredType, actualType) {
				c.rulef("page-widget-binds", "%s: source %s field %s type %s does not match %s.%s type %s", fd.Rel, key, id, declaredType, schemaType, sourceName, actualType)
			}
			if nullable && !boolValue(item["nullable"]) {
				c.rulef("page-widget-binds", "%s: source %s field %s is nullable at %s but non-nullable in source", fd.Rel, key, id, value)
			}
			if boolValue(item["edit"]) {
				validation := stringValue(item["validation"])
				if strings.TrimSpace(validation) == "" {
					c.rulef("page-widget-binds", "%s: source %s editable field %s requires validation text", fd.Rel, key, id)
				} else if invalidNaturalLanguageDescription(validation) {
					c.rulef("page-widget-binds", "%s: source %s field %s validation must be natural-language validation text, not an expression or pseudocode, got %q", fd.Rel, key, id, validation)
				}
			}
			nested := asList(item["fields"])
			if len(nested) > 0 {
				if !featureSourceStructuredType(actualType) {
					c.rulef("page-widget-binds", "%s: source %s field %s type %s is not structured and cannot declare nested fields", fd.Rel, key, id, actualType)
				}
				walkFields(schemaType, nested)
			}
		}
	}
	for _, rawSchema := range schemas {
		schema, _ := asMap(rawSchema)
		typ := stringValue(schema["type"])
		fields := asList(schema["fields"])
		if typ == "" || len(fields) == 0 {
			c.rulef("page-widget-binds", "%s: source %s schema requires type and fields", fd.Rel, key)
			continue
		}
		schemaTypes = append(schemaTypes, typ)
		if schemaTopFields[typ] == nil {
			schemaTopFields[typ] = map[string]map[string]any{}
		}
		for _, rawField := range fields {
			field, _ := asMap(rawField)
			if id := stringValue(field["id"]); id != "" {
				if _, exists := schemaTopFields[typ][id]; !exists {
					schemaTopFields[typ][id] = field
				}
				if _, exists := topByID[id]; !exists {
					topByID[id] = field
				}
			}
		}
		walkFields(typ, fields)
	}

	paramOwnedType := map[string]bool{}
	for _, raw := range asList(source["actions"]) {
		binding, _ := asMap(raw)
		if binding == nil || stringValue(binding["kind"]) != "to_params" {
			continue
		}
		action := c.featureAction(fd, stringValue(binding["action"]))
		if action == nil {
			continue
		}
		for _, param := range featureParamList(action, "params") {
			paramID := stringValue(param["id"])
			if paramID == "" {
				continue
			}
			for _, typ := range schemaTypes {
				if _, ok := schemaTopFields[typ][paramID]; ok {
					paramOwnedType[typ] = true
				}
			}
		}
	}

	for _, raw := range asList(source["actions"]) {
		binding, _ := asMap(raw)
		if binding == nil {
			continue
		}
		actionRef := stringValue(binding["action"])
		if !strings.HasPrefix(actionRef, fd.ID+".actions.") {
			c.rulef("page-widget-binds", "%s: source %s action %s must belong to this container", fd.Rel, key, actionRef)
			continue
		}
		action := c.featureAction(fd, actionRef)
		if action == nil {
			c.rulef("page-widget-binds", "%s: source %s references unknown action %s", fd.Rel, key, actionRef)
			continue
		}
		kind := stringValue(binding["kind"])
		switch kind {
		case "to_params":
			for _, param := range featureParamList(action, "params") {
				paramID := stringValue(param["id"])
				if paramID == "" || paramID == "access_token" {
					continue
				}
				field, exists := topByID[paramID]
				if !exists {
					if featureParamRequired(param) {
						c.rulef("page-widget-binds", "%s: source %s schemas are missing required action param %s", fd.Rel, key, paramID)
					}
					continue
				}
				fieldType := stringValue(field["type"])
				paramType := stringValue(param["type"])
				if fieldType != "" && paramType != "" && !featureTypesCompatible(c, fieldType, paramType) {
					c.rulef("page-widget-binds", "%s: source %s field %s type %s does not match action param type %s", fd.Rel, key, paramID, fieldType, paramType)
				}
			}
		case "by_returns":
			returnTypes := []string{}
			for _, ret := range featureParamList(action, "returns") {
				if typ := stringValue(ret["type"]); typ != "" {
					returnTypes = append(returnTypes, typ)
				}
			}
			for _, typ := range schemaTypes {
				reachable := false
				for _, rt := range returnTypes {
					if featureTypeReachable(c, rt, typ) {
						reachable = true
						break
					}
				}
				if reachable || paramOwnedType[typ] {
					continue
				}
				if len(returnTypes) == 0 {
					c.rulef("page-widget-binds", "%s: source %s schema.type %s does not belong to action %s returns (empty)", fd.Rel, key, typ, actionRef)
				} else {
					c.rulef("page-widget-binds", "%s: source %s schema.type %s does not belong to action %s returns type %v", fd.Rel, key, typ, actionRef, returnTypes)
				}
			}
		default:
			c.rulef("page-widget-binds", "%s: source %s action binding kind %q must be to_params or by_returns", fd.Rel, key, kind)
		}
	}
}

func (c *Checker) checkFeatureInfoSignatures(fd *featureContainerDoc) {
	info := fd.Info
	// info.params/returns 的重复 id 由 schema.unique_key 报 schema.unique。
	for _, raw := range asList(info["inits"]) {
		ref := stringValue(raw)
		if !strings.HasPrefix(ref, fd.ID+".actions.") || c.featureAction(fd, ref) == nil {
			c.rulef("page-structure", "%s: info.inits references unknown local action %s", fd.Rel, ref)
		}
	}
}

type featureStepView struct {
	Kind   string
	Target string
}

type featureStep struct {
	ID        string
	Kind      string
	Provider  string
	Action    string
	Operation string
	Protocol  string
	Broadcast string
	Views     *featureStepView
	AsyncOpen bool
	HasAsync  bool
	AsyncGoto string
	Goto      string
	InputIDs  []string
	OutputIDs []string
	Outputs   []map[string]any
	Errors    []map[string]any
	When      []map[string]any
	Raw       map[string]any
}

func parseFeatureStep(raw any) *featureStep {
	m, _ := asMap(raw)
	if m == nil {
		return nil
	}
	step := &featureStep{
		ID: stringValue(m["id"]), Kind: stringValue(m["kind"]), Provider: stringValue(m["provider"]),
		Action: stringValue(m["action"]), Operation: stringValue(m["operation"]), Protocol: stringValue(m["protocol"]),
		Broadcast: stringValue(m["broadcast"]), Goto: stringValue(m["goto"]), Raw: m,
	}
	if v, ok := asMap(m["views"]); ok {
		step.Views = &featureStepView{Kind: stringValue(v["kind"]), Target: stringValue(v["target"])}
	}
	if a, ok := asMap(m["async"]); ok {
		step.HasAsync = true
		step.AsyncOpen = boolValue(a["open"])
		step.AsyncGoto = stringValue(a["goto"])
	}
	for _, rawIn := range asList(m["input"]) {
		if in, _ := asMap(rawIn); in != nil {
			step.InputIDs = append(step.InputIDs, stringValue(in["id"]))
		}
	}
	for _, rawOut := range asList(m["output"]) {
		if out, _ := asMap(rawOut); out != nil {
			step.Outputs = append(step.Outputs, out)
			step.OutputIDs = append(step.OutputIDs, stringValue(out["id"]))
		}
	}
	for _, rawErr := range asList(m["errors"]) {
		if e, _ := asMap(rawErr); e != nil {
			step.Errors = append(step.Errors, e)
		}
	}
	for _, rawWhen := range asList(m["when"]) {
		if w, _ := asMap(rawWhen); w != nil {
			step.When = append(step.When, w)
		}
	}
	return step
}

// checkFeatureInfoFlows 对账容器 info.flows 与 actions.steps[kind=operations] 引用到的 flow step。
func (c *Checker) checkFeatureInfoFlows(fd *featureContainerDoc) {
	want := map[string]bool{}
	for _, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		for _, step := range c.featureStepList(fd, action) {
			if step.Kind != "operations" || step.Operation == "" || step.ID == "" {
				continue
			}
			ref := step.Operation + ".steps." + step.ID
			want[ref] = true
			op := c.featureFlows()[step.Operation]
			if op == nil {
				continue
			}
			if !boolValue(op["export"]) {
				c.rulef("page-protocol", "%s: operation %s must be exported in flows.info.exports", fd.Rel, step.Operation)
			}
		}
	}
	got := map[string]bool{}
	for _, ref := range stringList(fd.Info["flows"]) {
		got[ref] = true
		if _, exists := want[ref]; !exists {
			c.rulef("page-refs", "%s: info.flows contains unreferenced flow step %s", fd.Rel, ref)
		}
		if idx := strings.LastIndex(ref, ".steps."); idx > 0 {
			if op := c.featureFlows()[ref[:idx]]; op == nil || !boolValue(op["export"]) {
				c.rulef("page-protocol", "%s: info.flows step %s does not belong to an exported flow operation", fd.Rel, ref)
			}
		}
	}
	for ref := range want {
		if !got[ref] {
			c.rulef("page-refs", "%s: info.flows omits referenced flow step %s", fd.Rel, ref)
		}
	}
}

func (c *Checker) featureStepList(fd *featureContainerDoc, rawAction any) []*featureStep {
	var out []*featureStep
	action, _ := asMap(rawAction)
	for _, raw := range asList(action["steps"]) {
		if s := parseFeatureStep(raw); s != nil {
			out = append(out, s)
		}
	}
	return out
}

func (c *Checker) checkFeatureActions(fd *featureContainerDoc) {
	var flowOps map[string]*rawFlowOp
	for name, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		steps := c.featureStepList(fd, rawAction)
		if len(steps) == 0 {
			c.rulef("page-action-steps", "%s: actions.%s.steps must not be empty", fd.Rel, name)
			continue
		}
		index := map[string]int{}
		stepByID := map[string]*featureStep{}
		for i, s := range steps {
			// 重复 step id 由 actions.*.steps 的 schema.unique_key 报 schema.unique。
			index[s.ID], stepByID[s.ID] = i, s
		}
		for i, s := range steps {
			where := fmt.Sprintf("%s.actions.%s.steps.%s", fd.Rel, name, s.ID)
			if s.Kind != "operations" && s.Kind != "actions" && s.Kind != "broadcasts" && s.Kind != "providers" && s.Kind != "views" && s.Kind != "when" {
				c.rulef("page-action-steps", "%s: unsupported step kind %q", where, s.Kind)
			}
			if s.Kind == "operations" {
				if s.Operation == "" {
					c.rulef("page-action-steps", "%s: operations step requires operation", where)
				} else {
					c.checkFeatureOperationCall(fd, action, name, where, s, steps[:i])
				}
			}
			if s.Kind == "actions" {
				c.checkFeatureContainerActionCall(fd, action, name, where, s, steps[:i])
			}
			if s.Kind == "broadcasts" && s.Broadcast == "" {
				c.rulef("page-action-steps", "%s: broadcasts step requires broadcast", where)
			}
			if s.Kind == "views" {
				c.checkFeatureView(fd, where, s)
			}
			if s.Kind == "providers" {
				if strings.TrimSpace(s.Provider) == "" {
					c.rulef("page-action-steps", "%s: providers step requires non-empty provider description", where)
				} else if invalidNaturalLanguageDescription(s.Provider) {
					c.rulef("page-action-steps", "%s: providers step provider must be a natural-language step description, not an expression or pseudocode, got %q", where, s.Provider)
				}
			} else if s.Provider != "" {
				c.rulef("page-action-steps", "%s: provider is only allowed on kind=providers", where)
			}
			if s.Kind != "when" && len(s.When) > 0 {
				c.rulef("page-action-steps", "%s: when branches are only allowed on kind=when", where)
			}
			if s.Kind == "when" {
				if len(s.When) == 0 {
					c.rulef("page-action-steps", "%s: when step requires branches", where)
				}
				referenced := map[string]bool{}
				for _, rawWhen := range s.When {
					branch, _ := asMap(rawWhen)
					inputs := stringList(branch["inputs"])
					if len(inputs) == 0 {
						c.rulef("page-action-steps", "%s: when branch requires non-empty inputs", where)
					}
					for _, input := range inputs {
						referenced[input] = true
						if !containsString(s.InputIDs, input) {
							c.rulef("page-action-steps", "%s: when inputs contains %s which is not declared in step.input", where, input)
						}
					}
					if strings.TrimSpace(stringValue(branch["description"])) == "" {
						c.rulef("page-action-steps", "%s: when branch requires non-empty description", where)
					}
				}
				for _, input := range s.InputIDs {
					if !referenced[input] {
						c.rulef("page-action-steps", "%s: when step input %s is not referenced by any branch", where, input)
					}
				}
			}
			if s.HasAsync {
				c.checkFeatureAsync(where, s, index)
			}
			c.checkFeatureStepGoto(where, s, index)
			for _, rawErr := range s.Errors {
				code := stringValue(rawErr["error"])
				if code == "" {
					c.rulef("page-action-steps", "%s: error is required", where)
					continue
				}
				if key, handled := c.featureRouteCode(code, rawErr); handled {
					c.rulef("page-lifecycle", "%s: error %s (code %s) is handled by feature.routes.codes and must not be declared in actions.steps.errors", where, code, key)
					continue
				}
				c.checkFeatureShow(fd, where, rawErr)
				if !c.featureErrorExists(code) {
					c.rulef("page-action-steps", "%s: unknown error %s", where, code)
				}
				if s.Kind == "operations" || s.Kind == "actions" {
					if c.errorIsBackend(code) {
						c.rulef("error-kind", "%s: backend error %s must not be shown by a page", where, code)
					} else if !c.errorCodeDeclared(code) && !c.errorIsFrontendFull(code) {
						c.rulef("page-lifecycle", "%s: error %s is not declared in platform.errors", where, code)
					}
				}
				rawCode, hasCode := rawErr["code"]
				if hasCode {
					if v, ok := toInt(rawCode); ok {
						if want, known := c.errorBizCode[errorCodeName(code)]; known && v != want {
							c.rulef("page-action-steps", "%s: error %s code %d must be %d", where, code, v, want)
						}
					} else {
						c.rulef("page-action-steps", "%s: error %s code must be integer", where, code)
					}
				}
				if s.Kind == "operations" && s.Operation != "" {
					for _, fd2 := range c.loadFeatureFlowDocs() {
						for _, op := range fd2.Ops {
							if op.FullID != s.Operation {
								continue
							}
							for _, fstep := range op.Steps {
								for _, ferr := range fstep.Errors {
									if stringValue(ferr["error"]) != code {
										continue
									}
									if fc, ok := ferr["code"]; ok && fc != nil {
										fcv, _ := toInt(fc)
										if !hasCode {
											c.rulef("page-action-steps", "%s: error %s must declare code %d from flow", where, code, fcv)
										} else if pv, _ := toInt(rawCode); pv != fcv {
											c.rulef("page-action-steps", "%s: error %s code %d must equal flow code %d", where, code, pv, fcv)
										}
									}
								}
							}
						}
					}
				}
				if len(stringList(rawErr["sources"])) == 0 {
					c.rulef("page-action-steps", "%s: error %s requires non-empty sources", where, code)
				}
			}
		}
		for _, s := range steps {
			if s.Kind != "operations" || s.Operation == "" {
				continue
			}
			if flowOps == nil {
				flowOps = c.rawFlowOps()
			}
			op := flowOps[s.Operation]
			if op == nil {
				continue
			}
			closure := c.cachedOperationErrorClosure(op, flowOps)
			sourceSet := c.cachedOperationErrorSources(op, flowOps)
			declared := map[string]bool{}
			for _, rawErr := range s.Errors {
				code := stringValue(rawErr["error"])
				if code == "" {
					continue
				}
				if _, handled := c.featureRouteCode(code, rawErr); handled {
					continue
				}
				declared[code] = true
				if !closure[code] {
					c.rulef("page-lifecycle", "%s.actions.%s.steps.%s: error %s is not in operation %s error closure", fd.Rel, name, s.ID, code, s.Operation)
				}
				for _, source := range stringList(rawErr["sources"]) {
					if !sourceSet[code][source] {
						c.rulef("page-lifecycle", "%s.actions.%s.steps.%s: error %s source %s does not produce the error in %s", fd.Rel, name, s.ID, code, source, s.Operation)
					}
				}
			}
			var missing []string
			for code := range closure {
				if _, handled := c.featureRouteCode(code, nil); handled {
					continue
				}
				if !declared[code] {
					missing = append(missing, code)
				}
			}
			sort.Strings(missing)
			for _, code := range missing {
				c.rulef("page-lifecycle", "%s.actions.%s.steps.%s: error %s from operation %s is not mapped by this step", fd.Rel, name, s.ID, code, s.Operation)
			}
		}
		for _, s := range steps {
			if s.Kind != "actions" || s.Action == "" {
				continue
			}
			idx := strings.LastIndex(s.Action, ".actions.")
			if idx <= 0 {
				continue
			}
			target := c.loadFeatureDocs()[s.Action[:idx]]
			targetDoc := c.featureAction(target, s.Action)
			if targetDoc == nil {
				continue
			}
			expected := map[string]bool{}
			expectedSources := map[string]map[string]bool{}
			for _, rawStep := range asList(targetDoc["steps"]) {
				targetStep, _ := asMap(rawStep)
				stepID := stringValue(targetStep["id"])
				for _, rawErr := range asList(targetStep["errors"]) {
					errEntry, _ := asMap(rawErr)
					if code := stringValue(errEntry["error"]); code != "" {
						if _, handled := c.featureRouteCode(code, errEntry); handled {
							continue
						}
						expected[code] = true
						if expectedSources[code] == nil {
							expectedSources[code] = map[string]bool{}
						}
						if stepID != "" {
							expectedSources[code][s.Action+".steps."+stepID] = true
						}
					}
				}
			}
			declared := map[string]bool{}
			for _, rawErr := range s.Errors {
				code := stringValue(rawErr["error"])
				if code == "" {
					continue
				}
				declared[code] = true
				if !expected[code] {
					c.rulef("page-lifecycle", "%s.actions.%s.steps.%s: error %s is not in %s error closure", fd.Rel, name, s.ID, code, s.Action)
				}
				for _, source := range stringList(rawErr["sources"]) {
					if !expectedSources[code][source] {
						c.rulef("page-lifecycle", "%s.actions.%s.steps.%s: error %s source %s does not produce the error in %s", fd.Rel, name, s.ID, code, source, s.Action)
					}
				}
			}
			var missing []string
			for code := range expected {
				if !declared[code] {
					missing = append(missing, code)
				}
			}
			sort.Strings(missing)
			for _, code := range missing {
				c.rulef("page-lifecycle", "%s.actions.%s.steps.%s: error %s from %s is not mapped by this step", fd.Rel, name, s.ID, code, s.Action)
			}
		}
		c.checkFeatureStepReachability(fd.Rel+".actions."+name, steps, index)
		_ = action
	}
}

func (c *Checker) featureFlows() map[string]map[string]any {
	if c.featureFlowsCache != nil {
		return c.featureFlowsCache
	}
	schema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		return nil
	}
	out := map[string]map[string]any{}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		flowID := stringValue(doc["id"])
		for _, raw := range asList(doc["operations"]) {
			op, _ := asMap(raw)
			if op == nil {
				continue
			}
			id := stringValue(op["id"])
			if id != "" {
				out[flowID+".operations."+id] = op
			}
		}
	}
	c.featureFlowsCache = out
	return out
}

func (c *Checker) checkFeatureOperationCall(fd *featureContainerDoc, action map[string]any, actionName, where string, step *featureStep, prior []*featureStep) {
	op := c.featureFlows()[step.Operation]
	if op == nil {
		c.rulef("page-protocol", "%s: unknown flow operation %s", where, step.Operation)
		return
	}
	if !boolValue(op["export"]) {
		c.rulef("page-protocol", "%s: operation %s is not exported (export: true)", where, step.Operation)
	}
	params := featureParamList(op, "params")
	for _, raw := range params {
		p, _ := asMap(raw)
		if !featureParamRequired(p) || stringValue(p["id"]) == "access_token" {
			continue
		}
		if !containsString(step.InputIDs, stringValue(p["id"])) {
			c.rulef("page-protocol", "%s: missing required input %s for %s", where, stringValue(p["id"]), step.Operation)
		}
	}
	for _, id := range step.InputIDs {
		if featureFieldByName(params, id) == nil {
			c.rulef("page-params", "%s: input %s is not a parameter of %s", where, id, step.Operation)
		}
	}
	actionParams := featureParamList(action, "params")
	for _, rawIn := range asList(step.Raw["input"]) {
		in, _ := asMap(rawIn)
		id := stringValue(in["id"])
		value := stringValue(in["value"])
		param := featureFieldByName(params, id)
		if param == nil {
			continue
		}
		var srcType string
		nullable, known := false, false
		if strings.HasPrefix(value, "params.") {
			root := strings.TrimPrefix(value, "params.")
			if i := strings.IndexAny(root, ".["); i >= 0 {
				root = root[:i]
			}
			src := featureFieldByName(actionParams, root)
			if src == nil {
				if root != "access_token" {
					c.rulef("page-action-steps", "%s: input %s references unknown action param %s", where, id, root)
				}
				continue
			}
			srcType = stringValue(src["type"])
			nullable, known = boolValue(src["nullable"]), true
		} else if strings.HasPrefix(value, "feature.pages.") {
			srcType, nullable, known = c.featurePageInputSource(fd, action, actionName, prior, value)
			if !known {
				c.rulef("page-action-steps", "%s: input %s value %s is not a resolvable page source", where, id, value)
				continue
			}
		} else {
			continue
		}
		dstType := stringValue(param["type"])
		if srcType != "" && dstType != "" && srcType != dstType && !c.pageTypeCompatible(srcType, dstType) {
			c.rulef("page-params", "%s: input %s type %s does not match operation param %s type %s", where, id, srcType, id, dstType)
		}
		if known && nullable && !boolValue(param["nullable"]) {
			c.rulef("page-params", "%s: input %s source is nullable but operation param is not", where, id)
		}
	}
	ret := map[string]map[string]any{}
	for _, raw := range featureParamList(op, "returns") {
		r, _ := asMap(raw)
		if id := stringValue(r["id"]); id != "" && id != "err" {
			ret[id] = r
		}
	}
	for _, out := range step.Outputs {
		id := stringValue(out["id"])
		r := ret[id]
		if r == nil {
			c.rulef("page-protocol", "%s: output %s is not returned by %s", where, id, step.Operation)
			continue
		}
		typ := stringValue(out["type"])
		if rt := stringValue(r["type"]); typ != "" && rt != "" && typ != rt && !c.pageTypeCompatible(typ, rt) {
			c.rulef("page-protocol", "%s: output %s type %s does not match %s type %s", where, id, typ, step.Operation, rt)
		}
		if boolValue(r["nullable"]) && !boolValue(out["nullable"]) {
			c.rulef("page-protocol", "%s: output %s cannot narrow nullable return", where, id)
		}
	}
}

// featurePageInputSource 解析 feature.pages.* 来源（info.params 或前序 action step output）的类型与 nullable。
func (c *Checker) featurePageInputSource(fd *featureContainerDoc, action map[string]any, actionName string, prior []*featureStep, value string) (string, bool, bool) {
	if pageID, sig, name, ok := splitPageInfoParam(value); ok {
		if pageID != fd.ID {
			return "", false, false
		}
		paramsMap := asMapValue(fd.Info["params"])
		for _, raw := range asList(paramsMap[sig]) {
			param, _ := asMap(raw)
			if stringValue(param["id"]) == name {
				return stringValue(param["type"]), !featureParamRequired(param), true
			}
		}
		return "", false, false
	}
	pageID, actionName2, stepID, outID, path, ok := splitPageStepOutput(value)
	if !ok || pageID != fd.ID {
		return "", false, false
	}
	var srcAction map[string]any
	search := prior
	if actionName2 != actionName {
		srcAction, _ = asMap(fd.Actions[actionName2])
		search = c.featureStepList(fd, srcAction)
	} else {
		srcAction = action
	}
	if srcAction == nil {
		return "", false, false
	}
	for _, st := range search {
		if st.ID != stepID {
			continue
		}
		for _, out := range st.Outputs {
			if stringValue(out["id"]) != outID {
				continue
			}
			typ := stringValue(out["type"])
			if path != "" {
				resolved, err := c.flowPathType(typ, path)
				if err != nil {
					// 嵌套/数组路径不在通用 flow 类型解析器支持范围时，不臆造类型错误。
					return "", boolValue(out["nullable"]), true
				}
				typ = resolved
			}
			return typ, boolValue(out["nullable"]), true
		}
		return "", false, false
	}
	return "", false, false
}

func (c *Checker) checkFeatureContainerActionCall(fd *featureContainerDoc, action map[string]any, actionName, where string, step *featureStep, prior []*featureStep) {
	if step.Action == "" {
		c.rulef("page-action-steps", "%s: actions step requires action", where)
		return
	}
	family := featureFamilyOfID(step.Action)
	if family == "" {
		c.rulef("page-action-call", "%s: invalid action reference %s", where, step.Action)
		return
	}
	targetID := ""
	if idx := strings.LastIndex(step.Action, ".actions."); idx > 0 {
		targetID = step.Action[:idx]
	}
	target := c.loadFeatureDocs()[targetID]
	if target == nil {
		c.rulef("page-action-call", "%s: unknown action %s", where, step.Action)
		return
	}
	targetDoc := c.featureAction(target, step.Action)
	if targetDoc == nil {
		c.rulef("page-action-call", "%s: unknown action %s", where, step.Action)
		return
	}
	if targetID != fd.ID && !boolValue(targetDoc["export"]) {
		c.rulef("page-action-call", "%s: external action %s must declare export: true", where, step.Action)
	}
	currentRef := fd.ID + ".actions." + actionName
	if c.featureActionCallReachable(step.Action, currentRef, map[string]bool{}) {
		c.rulef("page-action-call", "%s: action call cycle through %s", where, step.Action)
		return
	}
	targetParams := featureParamList(targetDoc, "params")
	for _, rawParam := range targetParams {
		param, _ := asMap(rawParam)
		if !featureParamRequired(param) || stringValue(param["id"]) == "access_token" {
			continue
		}
		if !containsString(step.InputIDs, stringValue(param["id"])) {
			c.rulef("page-action-call", "%s: actions step is missing required input %s", where, stringValue(param["id"]))
		}
	}
	for _, rawIn := range asList(step.Raw["input"]) {
		in, _ := asMap(rawIn)
		id := stringValue(in["id"])
		value := stringValue(in["value"])
		param := featureFieldByName(targetParams, id)
		if param == nil {
			c.rulef("page-action-call", "%s: input %s is not a parameter of %s", where, id, step.Action)
			continue
		}
		srcType, nullable, known := c.featureInputSource(fd, action, actionName, prior, value)
		if !known {
			continue
		}
		dstType := stringValue(param["type"])
		if srcType != "" && dstType != "" && srcType != dstType && !c.pageTypeCompatible(srcType, dstType) {
			c.rulef("page-action-call", "%s: input %s type %s does not match %s param type %s", where, id, srcType, step.Action, dstType)
		}
		if nullable && !boolValue(param["nullable"]) {
			c.rulef("page-action-call", "%s: input %s source is nullable but action param is not", where, id)
		}
	}
	targetReturns := featureParamList(targetDoc, "returns")
	for _, rawOut := range asList(step.Raw["output"]) {
		out, _ := asMap(rawOut)
		id := stringValue(out["id"])
		ret := featureFieldByName(targetReturns, id)
		if ret == nil {
			c.rulef("page-action-call", "%s: output %s is not a return of %s", where, id, step.Action)
			continue
		}
		outType := stringValue(out["type"])
		retType := stringValue(ret["type"])
		if outType != "" && retType != "" && outType != retType && !c.pageTypeCompatible(outType, retType) {
			c.rulef("page-action-call", "%s: output %s type %s does not match return type %s", where, id, outType, retType)
		}
		if boolValue(ret["nullable"]) && !boolValue(out["nullable"]) {
			c.rulef("page-action-call", "%s: output %s is not nullable but return %s is nullable", where, id, id)
		}
	}
}

// featureInputSource 统一解析 step.input.value 的来源类型与 nullable。
func (c *Checker) featureInputSource(fd *featureContainerDoc, action map[string]any, actionName string, prior []*featureStep, value string) (string, bool, bool) {
	if strings.HasPrefix(value, "params.") {
		root := strings.TrimPrefix(value, "params.")
		if i := strings.IndexAny(root, ".["); i >= 0 {
			root = root[:i]
		}
		src := featureFieldByName(featureParamList(action, "params"), root)
		if src == nil {
			return "", false, false
		}
		return stringValue(src["type"]), boolValue(src["nullable"]), true
	}
	if strings.HasPrefix(value, "feature.pages.") {
		return c.featurePageInputSource(fd, action, actionName, prior, value)
	}
	return "", false, false
}

// featureActionCallReachable 判断 from 是否能沿 kind=actions 调用链到达 target。
func (c *Checker) featureActionCallReachable(from, target string, seen map[string]bool) bool {
	if from == target {
		return true
	}
	if seen[from] {
		return false
	}
	seen[from] = true
	idx := strings.LastIndex(from, ".actions.")
	if idx <= 0 {
		return false
	}
	page := c.loadFeatureDocs()[from[:idx]]
	action := c.featureAction(page, from)
	if action == nil {
		return false
	}
	for _, rawStep := range asList(action["steps"]) {
		s := parseFeatureStep(rawStep)
		if s == nil || s.Kind != "actions" || s.Action == "" {
			continue
		}
		if c.featureActionCallReachable(s.Action, target, seen) {
			return true
		}
	}
	return false
}

func (c *Checker) checkFeatureView(fd *featureContainerDoc, where string, step *featureStep) {
	if step.Views == nil {
		c.rulef("page-action-effects", "%s: views step requires views", where)
		return
	}
	v := step.Views
	inKinds := map[string]string{"page_in": "pages", "iframe_in": "iframes", "popup_in": "popups"}
	outKinds := map[string]string{"page_out": "pages", "iframe_out": "iframes", "popup_out": "popups"}
	if family, ok := inKinds[v.Kind]; ok {
		target := c.loadFeatureDocs()[v.Target]
		if target == nil || target.Family != family {
			c.rulef("page-action-effects", "%s: %s target %s must be an existing %s contract", where, v.Kind, v.Target, family)
			return
		}
		c.checkFeatureTargetSignature(where, target, step.InputIDs, "params")
	} else if family, ok := outKinds[v.Kind]; ok {
		target := c.loadFeatureDocs()[v.Target]
		if target == nil || target.Family != family {
			c.rulef("page-action-effects", "%s: %s target %s must be an existing %s contract", where, v.Kind, v.Target, family)
			return
		}
		if v.Target != fd.ID {
			c.rulef("page-action-effects", "%s: %s must target the current container %s, got %s", where, v.Kind, fd.ID, v.Target)
		}
		c.checkFeatureTargetSignature(where, target, step.OutputIDs, "returns")
	} else if v.Kind == "refresh" || v.Kind == "animation" || v.Kind == "visible" {
		widgetPath := strings.TrimPrefix(v.Target, fd.ID+".")
		w := fd.WidgetByPath[widgetPath]
		if w == nil {
			c.rulef("page-action-effects", "%s: %s target %s must be a widget path in %s", where, v.Kind, v.Target, fd.ID)
			return
		}
		if v.Kind == "refresh" && w.OnRefreshed == "" {
			c.rulef("page-action-effects", "%s: refresh target %s must declare on_refreshed", where, v.Target)
		}
	} else {
		c.rulef("page-action-steps", "%s: unknown views.kind %q", where, v.Kind)
	}
}

func (c *Checker) checkFeatureTargetSignature(where string, target *featureContainerDoc, ids []string, direction string) {
	sigs := asMapValue(target.Info[direction])
	if len(sigs) == 0 {
		if direction == "params" && len(ids) > 0 {
			c.rulef("page-action-effects", "%s: target %s declares no params signature", where, target.ID)
		}
		if direction == "returns" && len(ids) > 0 {
			c.rulef("page-returns", "%s: target %s declares no returns signature", where, target.ID)
		}
		return
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	matches := 0
	var matchFields map[string]any
	for _, raw := range sigs {
		fields := map[string]any{}
		for _, item := range asList(raw) {
			m, _ := asMap(item)
			if id := stringValue(m["id"]); id != "" {
				fields[id] = m
			}
		}
		ok := true
		for id := range want {
			if _, exists := fields[id]; !exists {
				ok = false
				break
			}
		}
		if ok {
			matches++
			matchFields = fields
		}
	}
	if matches != 1 {
		c.rulef("page-action-effects", "%s: inputs/outputs [%s] must select exactly one %s signature of %s", where, strings.Join(ids, ", "), direction, target.ID)
		return
	}
	if direction == "params" || direction == "returns" {
		for _, raw := range asList(target.Info[direction]) {
			_ = raw
		}
	}
	_ = matchFields
}

func (c *Checker) checkFeatureAsync(where string, step *featureStep, index map[string]int) {
	if !step.AsyncOpen && step.AsyncGoto != "" {
		c.rulef("page-action-steps", "%s: async.goto requires async.open=true", where)
		return
	}
	if step.AsyncOpen && step.AsyncGoto != "" && step.AsyncGoto != "$end" {
		next, ok := index[step.AsyncGoto]
		if !ok || next <= index[step.ID] {
			c.rulef("page-action-steps", "%s: async.goto %s must target a later step or $end", where, step.AsyncGoto)
		}
	}
}

func (c *Checker) checkFeatureStepGoto(where string, step *featureStep, index map[string]int) {
	if step.Goto == "" {
		c.rulef("page-action-steps", "%s: goto is required", where)
		return
	}
	if step.Goto == "$end" {
		return
	}
	next, ok := index[step.Goto]
	if !ok || next <= index[step.ID] {
		c.rulef("page-action-steps", "%s: goto %s must target a later step in this action", where, step.Goto)
	}
	for _, raw := range step.When {
		target := stringValue(raw["goto"])
		if target == "$end" {
			continue
		}
		if next, ok := index[target]; !ok || next <= index[step.ID] {
			c.rulef("page-action-steps", "%s: when branch goto %s must target a later step", where, target)
		}
	}
}

func (c *Checker) checkFeatureStepReachability(where string, steps []*featureStep, index map[string]int) {
	if len(steps) == 0 {
		return
	}
	edges := map[string][]string{}
	add := func(from, to string) {
		if to == "$end" || to == "" {
			return
		}
		if _, ok := index[to]; ok {
			edges[from] = append(edges[from], to)
		}
	}
	for _, s := range steps {
		add(s.ID, s.Goto)
		for _, raw := range s.When {
			add(s.ID, stringValue(raw["goto"]))
		}
		if s.AsyncOpen {
			add(s.ID, s.AsyncGoto)
		}
	}
	reachable := map[string]bool{steps[0].ID: true}
	queue := []string{steps[0].ID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range edges[cur] {
			if !reachable[next] {
				reachable[next] = true
				queue = append(queue, next)
			}
		}
	}
	for _, s := range steps {
		if !reachable[s.ID] {
			c.rulef("page-action-steps", "%s: step %s is unreachable", where, s.ID)
		}
	}
}

// featureRouteCode 判断错误是否由 feature.routes.codes 统一处理，返回命中的业务码字符串。
func (c *Checker) featureRouteCode(errorID string, rawErr map[string]any) (string, bool) {
	if len(c.routeCodeEntries) == 0 {
		return "", false
	}
	if rawErr != nil {
		if v, ok := toInt(rawErr["code"]); ok {
			key := strconv.Itoa(v)
			if _, exists := c.routeCodeEntries[key]; exists {
				return key, true
			}
		}
	}
	if n, ok := c.errorBizCode[errorCodeName(errorID)]; ok && n != 0 {
		key := strconv.Itoa(n)
		if _, exists := c.routeCodeEntries[key]; exists {
			return key, true
		}
	}
	return "", false
}

// checkFeatureShow 校验 errors.show 的 {kind,target} 是否指向真实视图/组件。
func (c *Checker) checkFeatureShow(fd *featureContainerDoc, where string, rawErr map[string]any) {
	show, ok := asMap(rawErr["show"])
	if !ok {
		c.rulef("page-lifecycle", "%s: errors.show must be a {kind,target} mapping", where)
		return
	}
	kind := stringValue(show["kind"])
	target := stringValue(show["target"])
	if kind == "" || target == "" {
		c.rulef("page-lifecycle", "%s: errors.show requires kind and target", where)
		return
	}
	docs := c.loadFeatureDocs()
	switch kind {
	case "page":
		if t := docs[target]; t == nil || t.Family != "pages" {
			c.rulef("page-lifecycle", "%s: show target %s must be an existing feature.pages contract", where, target)
		}
	case "iframes":
		if t := docs[target]; t == nil || t.Family != "iframes" {
			c.rulef("page-lifecycle", "%s: show target %s must be an existing feature.iframes contract", where, target)
		}
	case "alert":
		if target != "feature.popups.common_alert" {
			c.rulef("page-lifecycle", "%s: show kind=alert must target feature.popups.common_alert, got %s", where, target)
		}
	case "toast":
		if target != "feature.popups.common_toast" {
			c.rulef("page-lifecycle", "%s: show kind=toast must target feature.popups.common_toast, got %s", where, target)
		}
	case "field":
		prefix := fd.ID + "."
		w := fd.WidgetByPath[strings.TrimPrefix(target, prefix)]
		if !strings.HasPrefix(target, prefix) || w == nil {
			c.rulef("page-lifecycle", "%s: show kind=field target %s must be a widget path in %s", where, target, fd.ID)
		}
	default:
		c.rulef("page-lifecycle", "%s: unsupported errors.show.kind %q", where, kind)
	}
}

func (c *Checker) featureErrorExists(id string) bool {
	if c.wireErrSet[id] || c.frontendErrFull[id] || c.backendErrFull[id] {
		return true
	}
	_, _, ok := contractid.SplitError(id)
	return ok && c.errorCodeDeclared(id)
}

// ---- routes ----

func (c *Checker) checkFeatureRoutes() {
	schema, err := c.loadSchemaByType("feature.routes")
	if err != nil {
		c.rulef("schema.load", "load feature.routes schema: %v", err)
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
	docs := c.loadFeatureDocs()
	c.routeCodeEntries = map[string]map[string]any{}
	bizToError := map[int]string{}
	for short, biz := range c.errorBizCode {
		bizToError[biz] = short
	}
	codesDoc, hasCodes := asMap(doc["codes"])
	if !hasCodes {
		c.rulef("route-structure", "%s: codes must be a mapping", rel)
	} else {
		for key, raw := range codesDoc {
			item, _ := asMap(raw)
			kind, target := stringValue(item["kind"]), stringValue(item["target"])
			if len(key) == 0 || strings.TrimLeft(key, "0123456789") != "" {
				c.rulef("route-structure", "%s: codes key %q must be a numeric business code string", rel, key)
				continue
			}
			if _, ok := bizToError[atoiSafe(key)]; !ok {
				c.rulef("route-structure", "%s: codes key %s does not map to any declared error business code", rel, key)
			}
			if item == nil || kind == "" || target == "" {
				c.rulef("route-structure", "%s: codes.%s requires {kind,target}", rel, key)
				continue
			}
			switch kind {
			case "page":
				if d := docs[target]; d == nil || d.Family != "pages" {
					c.rulef("route-structure", "%s: codes.%s target %s must be an existing feature.pages contract", rel, key, target)
				}
			case "iframes":
				if d := docs[target]; d == nil || d.Family != "iframes" {
					c.rulef("route-structure", "%s: codes.%s target %s must be an existing feature.iframes contract", rel, key, target)
				}
			case "alert":
				if target != "feature.popups.common_alert" {
					c.rulef("route-structure", "%s: codes.%s alert target must be feature.popups.common_alert, got %s", rel, key, target)
				}
			case "toast":
				if target != "feature.popups.common_toast" {
					c.rulef("route-structure", "%s: codes.%s toast target must be feature.popups.common_toast, got %s", rel, key, target)
				}
			default:
				c.rulef("route-structure", "%s: codes.%s kind %q is not supported", rel, key, kind)
			}
			c.routeCodeEntries[key] = item
		}
	}
	c.routeIDSet = map[string]bool{}
	c.routePaths = map[string]string{}
	paths := map[string]bool{}
	shapes := map[string]string{}
	notFound := stringValue(doc["not_found"])
	clients := map[string]bool{}
	for key, raw := range doc {
		if schemaFieldName(schema.Fields, key) {
			continue
		}
		group, ok := asMap(raw)
		if !ok {
			continue
		}
		clients[key] = true
		if !c.clientSet()[key] {
			c.rulef("route-structure", "%s: client %s must be registered", rel, key)
		}
		seenRouteIDByClient := map[string]string{}
		for _, cat := range []string{"index", "pages", "iframes", "popups"} {
			for i, rawItem := range asList(group[cat]) {
				item, _ := asMap(rawItem)
				if item == nil {
					continue
				}
				where := fmt.Sprintf("%s.%s.%s[%d]", rel, key, cat, i)
				id, path := stringValue(item["id"]), stringValue(item["path"])
				full := "feature.routes." + key + "." + cat + "." + id
				if id == "" || path == "" {
					continue
				}
				if prevCat, exists := seenRouteIDByClient[id]; exists && prevCat != cat {
					// 同类别列表内的重复 id 由 schema.unique_key 报 schema.unique；
					// 跨类别（index/pages/iframes/popups）仍由 checker 报客户端内重复。
					c.rulef("route-structure", "%s: duplicate route id %s in client %s", where, id, key)
				} else if !exists {
					seenRouteIDByClient[id] = cat
				}
				if paths[path] {
					c.rulef("route-structure", "%s: duplicate route path %s", where, path)
				}
				paths[path] = true
				shape := routeShape(path)
				if prev, ok := shapes[shape]; ok && prev != path {
					c.rulef("route-structure", "%s: route pattern %s collides with %s", where, path, prev)
				}
				shapes[shape] = path
				if dup := duplicatePathParams(path); len(dup) > 0 {
					c.rulef("route-structure", "%s: route path %s repeats parameter %s", where, path, strings.Join(dup, ", "))
				}
				c.routeIDSet[full] = true
				c.routePaths[full] = path
				targetField := map[string]string{"index": "page", "pages": "page", "iframes": "iframe", "popups": "popup"}[cat]
				targetID := stringValue(item[targetField])
				target := docs[targetID]
				if target == nil {
					c.rulef("route-structure", "%s: unknown %s target %s", where, targetField, targetID)
				} else if target.Family != map[string]string{"index": "pages", "pages": "pages", "iframes": "iframes", "popups": "popups"}[cat] {
					c.rulef("route-structure", "%s: route category %s cannot mount %s", where, cat, targetID)
				} else if target.OwnerClient != clientRef(key) {
					c.rulef("route-structure", "%s: %s owner_client %s must equal route client %s", where, targetID, target.OwnerClient, clientRef(key))
				}
				if targetID == notFound {
					c.rulef("route-structure", "%s: not_found page %s must not be mounted", where, notFound)
				}
			}
		}
		if len(asList(group["index"]))+len(asList(group["pages"]))+len(asList(group["iframes"]))+len(asList(group["popups"])) == 0 {
			c.rulef("route-structure", "%s: client %s must have at least one route", rel, key)
		}
	}
	c.checkRouteRedirects(rel, doc["redirects"], paths)
	if notFound == "" || docs[notFound] == nil || docs[notFound].Family != "pages" {
		c.rulef("route-redirect", "%s: not_found page %s must exist", rel, notFound)
	}
	for id, fd := range docs {
		client, ok := clientName(fd.OwnerClient)
		if ok && !clients[client] {
			c.rulef("route-structure", "%s: owner_client %s has no routes group", rel, fd.OwnerClient)
		}
		_ = id
	}
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func schemaFieldName(fields []Field, name string) bool {
	for _, f := range fields {
		if f.Name == name {
			return true
		}
	}
	return false
}

func (c *Checker) checkFeatureRoutesCross() {
	// A client group is required for every owner client and vice versa.
	schema, err := c.loadSchemaByType("feature.routes")
	if err != nil {
		return
	}
	doc, err := c.loadYAML(filepath.Join(c.root, schema.Targets.Dir, schema.Targets.Glob))
	if err != nil {
		return
	}
	routesClients := map[string]bool{}
	for key, raw := range doc {
		if schemaFieldName(schema.Fields, key) {
			continue
		}
		if _, ok := asMap(raw); ok {
			routesClients[key] = true
		}
	}
	ownerClients := map[string]bool{}
	for _, fd := range c.loadFeatureDocs() {
		if name, ok := clientName(fd.OwnerClient); ok {
			ownerClients[name] = true
		}
	}
	for client := range ownerClients {
		if !routesClients[client] {
			c.rulef("route-structure", "contracts/features/routes.yaml: client %s has pages but no routes group", client)
		}
	}
	for client := range routesClients {
		if !ownerClients[client] {
			c.rulef("route-structure", "contracts/features/routes.yaml: client %s has no feature contract owner", client)
		}
	}
}

// ---- info.routes 生成字段 ----

type featureRefRow struct{ A, B string }

func featureRefKey(list []featureRefRow) []string {
	out := make([]string, 0, len(list))
	for _, r := range list {
		out = append(out, r.A+"\x00"+r.B)
	}
	sort.Strings(out)
	return out
}

func (c *Checker) checkFeatureInfoRoutes() {
	docs := c.loadFeatureDocs()
	rows := map[string]map[string][]featureRefRow{}
	add := func(id, key, a, b string) {
		if rows[id] == nil {
			rows[id] = map[string][]featureRefRow{}
		}
		for _, old := range rows[id][key] {
			if old.A == a && old.B == b {
				return
			}
		}
		rows[id][key] = append(rows[id][key], featureRefRow{a, b})
	}
	for _, fd := range docs {
		for actionName, rawAction := range fd.Actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				s := parseFeatureStep(rawStep)
				if s == nil {
					continue
				}
				stepRef := fd.ID + ".actions." + actionName + ".steps." + s.ID
				for _, rawErr := range asList(s.Raw["errors"]) {
					errEntry, _ := asMap(rawErr)
					show, _ := asMap(errEntry["show"])
					switch stringValue(show["kind"]) {
					case "alert", "toast":
						if t := docs[stringValue(show["target"])]; t != nil {
							add(t.ID, "entry", stepRef, "")
						}
					}
				}
				if s.Kind != "views" || s.Views == nil {
					continue
				}
				v := s.Views
				target := docs[v.Target]
				if target == nil {
					continue
				}
				switch v.Kind {
				case "page_in":
					add(target.ID, "entry", stepRef, featureSignature(target.Info, "params", s.InputIDs))
					add(fd.ID, "pages", stepRef, target.ID)
				case "iframe_in":
					add(target.ID, "entry", stepRef, featureSignature(target.Info, "params", s.InputIDs))
					add(fd.ID, "iframes", stepRef, target.ID)
				case "popup_in":
					add(target.ID, "entry", stepRef, featureSignature(target.Info, "params", s.InputIDs))
					add(fd.ID, "popups", stepRef, target.ID)
				case "page_out":
					add(target.ID, "exit", stepRef, featureSignature(target.Info, "returns", s.OutputIDs))
				case "iframe_out":
					add(target.ID, "exit", stepRef, featureSignature(target.Info, "returns", s.OutputIDs))
				case "popup_out":
					add(target.ID, "exit", stepRef, featureSignature(target.Info, "returns", s.OutputIDs))
				}
			}
		}
	}
	// index / not_found
	routesSchema, err := c.loadSchemaByType("feature.routes")
	if err == nil {
		routes, err := c.loadYAML(filepath.Join(c.root, routesSchema.Targets.Dir, routesSchema.Targets.Glob))
		if err == nil {
			targetPath := ""
			for _, raw := range asList(routes["redirects"]) {
				m, _ := asMap(raw)
				if stringValue(m["from"]) == "/" {
					targetPath = stringValue(m["to"])
					break
				}
			}
			indexID := ""
			for key, rawGroup := range routes {
				if schemaFieldName(routesSchema.Fields, key) {
					continue
				}
				group, _ := asMap(rawGroup)
				for _, raw := range asList(group["index"]) {
					item, _ := asMap(raw)
					if targetPath != "" && stringValue(item["path"]) == targetPath {
						indexID = stringValue(item["page"])
						break
					}
				}
			}
			if indexID != "" {
				add(indexID, "entry", "index", "")
				add(indexID, "exit", "index", "")
			}
			if notFound := stringValue(routes["not_found"]); notFound != "" {
				add(notFound, "entry", "*", "")
			}
		}
	}
	for _, fd := range docs {
		gotRaw, _ := asMap(fd.Info["routes"])
		for _, key := range []string{"entry", "exit", "pages", "iframes", "popups"} {
			var got []featureRefRow
			for _, raw := range asList(gotRaw[key]) {
				m, _ := asMap(raw)
				if key == "entry" || key == "exit" {
					got = append(got, featureRefRow{stringValue(m["action"]), stringValue(m["value"])})
				} else {
					got = append(got, featureRefRow{stringValue(m["action"]), stringValue(m["target"])})
				}
			}
			want := rows[fd.ID][key]
			gotK, wantK := featureRefKey(got), featureRefKey(want)
			if strings.Join(gotK, "|") != strings.Join(wantK, "|") {
				c.rulef("page-refs", "%s: info.routes.%s is stale: got %v, want %v", fd.Rel, key, gotK, wantK)
			}
		}
	}
}

func featureSignature(info map[string]any, direction string, ids []string) string {
	sigs := asMapValue(info[direction])
	if len(sigs) == 0 {
		return ""
	}
	have := map[string]bool{}
	for _, id := range ids {
		have[id] = true
	}
	if len(sigs) == 1 {
		for key, raw := range sigs {
			fields := map[string]bool{}
			for _, item := range asList(raw) {
				m, _ := asMap(item)
				fields[stringValue(m["id"])] = true
			}
			ok := true
			for id := range have {
				if !fields[id] {
					ok = false
					break
				}
			}
			if ok {
				return key
			}
		}
		return ""
	}
	matched := []string{}
	for key, raw := range sigs {
		fields := map[string]bool{}
		for _, item := range asList(raw) {
			m, _ := asMap(item)
			fields[stringValue(m["id"])] = true
		}
		ok := true
		for id := range have {
			if !fields[id] {
				ok = false
				break
			}
		}
		if ok {
			matched = append(matched, key)
		}
	}
	if len(matched) == 1 {
		return matched[0]
	}
	return ""
}

// ---- widgets usage ----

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

// ---- topics ----

func (c *Checker) checkFeatureTopics() {
	schema, err := c.loadSchemaByType("feature.topics")
	if err != nil {
		c.rulef("schema.load", "load feature.topics schema: %v", err)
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
	c.topicRegistry = map[string]*topicInfo{}
	pubs := map[string]map[string]bool{}
	expectedTopicsByContainer := map[string]map[string]bool{}
	for _, raw := range asList(doc["broadcasts"]) {
		topic, _ := asMap(raw)
		id := stringValue(topic["id"])
		if id == "" {
			continue
		}
		c.topicRegistry[id] = &topicInfo{
			ID:              id,
			Payload:         map[string]string{},
			PayloadRequired: map[string]bool{},
			Publishers:      stringList(topic["publishers"]),
			Subscribers:     stringList(topic["subscribers"]),
		}
		for _, rawField := range asList(topic["payload"]) {
			field, _ := asMap(rawField)
			name := stringValue(field["id"])
			if name != "" {
				c.topicRegistry[id].Payload[name] = stringValue(field["type"])
				c.topicRegistry[id].PayloadRequired[name] = boolValue(field["required"])
			}
		}
		pubs[id] = map[string]bool{}
	}
	for _, fd := range c.loadFeatureDocs() {
		for actionName, rawAction := range fd.Actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				s := parseFeatureStep(rawStep)
				if s != nil && s.Kind == "broadcasts" {
					tid := strings.TrimPrefix(s.Broadcast, "feature.topics.broadcasts.")
					if _, ok := c.topicRegistry[tid]; ok {
						pubs[tid][fd.ID+".actions."+actionName+".steps."+s.ID] = true
					}
				}
			}
		}
	}
	for _, raw := range asList(doc["broadcasts"]) {
		topic, _ := asMap(raw)
		id := stringValue(topic["id"])
		if id == "" {
			continue
		}
		declaredPubs := map[string]bool{}
		for _, p := range stringList(topic["publishers"]) {
			declaredPubs[p] = true
		}
		if !sameSet(declaredPubs, pubs[id]) {
			c.rulef("topic-structure", "%s: topic %s publishers %v do not match actual %v", rel, id, sortedSetKeys(declaredPubs), sortedSetKeys(pubs[id]))
		}
		payload := c.topicRegistry[id].Payload
		for ref := range pubs[id] {
			step := c.featureStepByFullID(ref)
			if step == nil {
				continue
			}
			inIDs := map[string]bool{}
			for _, in := range step.InputIDs {
				inIDs[in] = true
			}
			for name := range payload {
				if !inIDs[name] {
					c.rulef("topic-structure", "%s: topic %s publisher %s is missing payload input %s", rel, id, ref, name)
				}
			}
			for name := range inIDs {
				if _, ok := payload[name]; !ok {
					c.rulef("topic-structure", "%s: topic %s publisher %s has extra input %s", rel, id, ref, name)
				}
			}
		}
		for _, ref := range stringList(topic["subscribers"]) {
			action := c.featureActionByFullID(ref)
			if action == nil {
				c.rulef("topic-structure", "%s: topic %s subscriber %s is not a declared container action", rel, id, ref)
				continue
			}
			if idx := strings.Index(ref, ".actions."); idx > 0 {
				containerID := ref[:idx]
				if expectedTopicsByContainer[containerID] == nil {
					expectedTopicsByContainer[containerID] = map[string]bool{}
				}
				expectedTopicsByContainer[containerID]["feature.topics.broadcasts."+id] = true
			}
			params := featureParamList(action, "params")
			for name, payloadType := range payload {
				p := featureFieldByName(params, name)
				if p == nil {
					c.rulef("topic-structure", "%s: topic %s subscriber %s missing payload param %s", rel, id, ref, name)
					continue
				}
				if typ := stringValue(p["type"]); typ != payloadType && !c.pageTypeCompatible(typ, payloadType) {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s type %s does not match payload %s", rel, id, ref, name, typ, payloadType)
				}
				if featureParamRequired(p) != c.topicRegistry[id].PayloadRequired[name] {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s required mismatch", rel, id, ref, name)
				}
			}
			for _, p := range params {
				name := stringValue(p["id"])
				if _, ok := payload[name]; !ok {
					c.rulef("topic-structure", "%s: topic %s subscriber %s has extra param %s", rel, id, ref, name)
				}
			}
		}
	}
	for _, fd := range c.loadFeatureDocs() {
		got := map[string]bool{}
		for _, ref := range stringList(fd.Info["topics"]) {
			got[ref] = true
		}
		want := expectedTopicsByContainer[fd.ID]
		if want == nil {
			want = map[string]bool{}
		}
		if !sameSet(got, want) {
			c.rulef("page-topics", "%s: info.topics %v must equal topics subscribed by this container %v", fd.Rel, sortedSetKeys(got), sortedSetKeys(want))
		}
	}
}

func (c *Checker) featureActionByFullID(ref string) map[string]any {
	if idx := strings.LastIndex(ref, ".actions."); idx > 0 {
		if fd := c.loadFeatureDocs()[ref[:idx]]; fd != nil {
			return c.featureAction(fd, ref)
		}
	}
	return nil
}

func (c *Checker) featureStepByFullID(ref string) *featureStep {
	const marker = ".steps."
	idx := strings.LastIndex(ref, marker)
	if idx < 0 {
		return nil
	}
	actionRef, stepID := ref[:idx], ref[idx+len(marker):]
	action := c.featureActionByFullID(actionRef)
	if action == nil {
		return nil
	}
	for _, raw := range asList(action["steps"]) {
		s := parseFeatureStep(raw)
		if s != nil && s.ID == stepID {
			return s
		}
	}
	return nil
}

// featureErrorCode 在错误码目录中判断是否存在（用于 page/flow step errors）。
func featureErrorCode(c *Checker, id string) bool {
	if c.errorCodeDeclared(id) || c.frontendErrFull[id] || c.backendErrFull[id] {
		return true
	}
	_, code, ok := contractid.SplitError(id)
	if !ok {
		return false
	}
	return c.backendErrSet[code] || c.wireErrSet[id] || c.frontendErrSet[code]
}

// 保留 strconv 引用供错误码映射扩展使用。
var _ = strconv.Itoa
