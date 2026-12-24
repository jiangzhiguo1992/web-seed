// feature_check.go 是 feature.* 契约的容器模型与主流程校验入口。
//
// 页面（feature.pages）、内联页面（feature.iframes）与弹框（feature.popups）共享
// 容器模型；sources / actions+steps / widgets 校验分别在同包的 feature_sources.go、
// feature_actions.go、feature_steps.go、feature_widgets.go，规则、路由、主题对账留在这里。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var pageWidgetKinds = map[string]bool{
	"layout":     true,
	"navigation": true,
	"input":      true,
	"display":    true,
	"action":     true,
	"feedback":   true,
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
	c.checkFeatureIframeEmbeddingCycles()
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
		if strings.Count(w.Path, ".children.")+1 > featureMaxWidgetDepth {
			c.featureStructuref(fd.Family, "%s: widget nesting exceeds %d levels", fd.Rel, featureMaxWidgetDepth)
		}
	}
	for _, w := range fd.Widgets {
		if !pageWidgetKinds[w.Kind] {
			c.rulef("page-widget-ref", "%s: widget %s has unsupported kind %q", fd.Rel, w.Path, w.Kind)
		}
		if strings.HasPrefix(w.Ref, "feature.iframes.") {
			target := c.loadFeatureDocs()[w.Ref]
			if target == nil || target.Family != "iframes" {
				c.rulef("page-widget-ref", "%s: widget %s references unknown iframe %s", fd.Rel, w.Path, w.Ref)
			} else if match := MatchFeatureIframeBind(fd.Info, fd.Sources, target.Info, w.Bind); match.Reason != "" {
				switch match.Reason {
				case FeatureBindMissingParams:
					c.rulef("page-widget-binds", "%s: widget %s embeds %s with bind data but the iframe declares no info.params", fd.Rel, w.Path, w.Ref)
				case FeatureBindAmbiguous:
					c.rulef("page-widget-binds", "%s: widget %s bind data types match multiple info.params signatures of %s", fd.Rel, w.Path, w.Ref)
				default:
					c.rulef("page-widget-binds", "%s: widget %s bind data types do not match any info.params signature of %s", fd.Rel, w.Path, w.Ref)
				}
			}
			if w.Kind == "layout" {
				c.rulef("page-widget-ref", "%s: widget %s kind=layout must reference _widgets.layout, not iframe %s", fd.Rel, w.Path, w.Ref)
			}
		} else {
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
		}
		if w.Kind == "layout" {
			if !w.HasContainer {
				c.rulef("page-widget-ref", "%s: layout widget %s must declare container", fd.Rel, w.Path)
			}
			if len(w.ChildIDs) == 0 {
				c.rulef("page-widget-ref", "%s: layout widget %s children must contain at least one item", fd.Rel, w.Path)
			}
		} else if w.HasContainer || len(w.ChildIDs) > 0 {
			c.rulef("page-widget-ref", "%s: widget %s may declare container or children only when kind=layout", fd.Rel, w.Path)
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
		for _, field := range []string{"Disabled", "Visible", "OnShowed", "OnHided", "OnRefreshed"} {
			var ref string
			switch field {
			case "Disabled":
				ref = w.Disabled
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
			if field == "Disabled" && !featureActionHasBooleanReturn(c.featureAction(fd, ref), "enabled") {
				c.rulef("page-widget-binding", "%s: widget %s disabled action %s must declare a boolean enabled return", fd.Rel, w.Path, ref)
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
		if w.Kind == "display" {
			if len(w.Bind) == 0 {
				c.rulef("page-widget-binds", "%s: display widget %s must declare bind to sources", fd.Rel, w.Path)
			}
			for _, bind := range w.Bind {
				if _, ok := featureBindSource(bind); !ok {
					c.rulef("page-widget-binds", "%s: display widget %s bind %s must reference sources.<sourceKey>", fd.Rel, w.Path, bind)
				}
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
		c.checkFeatureSource(fd, key, source)
	}
	c.checkFeatureActionUsedBy(fd)
	c.checkFeatureInfoSignatures(fd)
	c.checkFeatureInfoFlows(fd)
	c.checkFeatureActions(fd)
	c.checkFeatureCopy(fd)
	c.checkFeatureFieldBindings(fd)
	c.checkFeatureFieldSensitivity(fd)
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

func (c *Checker) checkFeatureInfoSignatures(fd *featureContainerDoc) {
	info := fd.Info
	for _, direction := range []string{"params", "returns"} {
		raw, exists := info[direction]
		if !exists {
			continue
		}
		signatures, ok := asMap(raw)
		if !ok || len(signatures) == 0 {
			c.rulef("page-structure", "%s: info.%s must be omitted when empty, not an empty map or signature list", fd.Rel, direction)
			continue
		}
		names := make([]string, 0, len(signatures))
		for name := range signatures {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if len(asList(signatures[name])) == 0 {
				c.rulef("page-structure", "%s: info.%s.%s must not be an empty signature; omit info.%s when it has no items", fd.Rel, direction, name, direction)
			}
		}
	}
	for _, raw := range asList(info["inits"]) {
		ref := stringValue(raw)
		if !strings.HasPrefix(ref, fd.ID+".actions.") || c.featureAction(fd, ref) == nil {
			c.rulef("page-structure", "%s: info.inits references unknown local action %s", fd.Rel, ref)
		}
	}
}

// checkFeatureIframeEmbeddingCycles 拒绝 iframe 之间形成 page_widget 嵌入环。
// 宿主 view 可以是 page/iframe/popup，但只有 iframe 能继续作为被嵌入目标。
func (c *Checker) checkFeatureIframeEmbeddingCycles() {
	docs := c.loadFeatureDocs()
	adjacency := map[string][]string{}
	for _, id := range c.featureDocOrder {
		fd := docs[id]
		if fd == nil {
			continue
		}
		seen := map[string]bool{}
		for _, w := range fd.Widgets {
			if !strings.HasPrefix(w.Ref, "feature.iframes.") || seen[w.Ref] || docs[w.Ref] == nil {
				continue
			}
			seen[w.Ref] = true
			adjacency[id] = append(adjacency[id], w.Ref)
		}
	}
	state := map[string]int{}
	var stack []string
	var visit func(string)
	visit = func(id string) {
		state[id] = 1
		stack = append(stack, id)
		for _, next := range adjacency[id] {
			if state[next] == 1 {
				start := 0
				for i, item := range stack {
					if item == next {
						start = i
						break
					}
				}
				cycle := append(append([]string(nil), stack[start:]...), next)
				c.rulef("iframe-structure", "%s: iframe embedding cycle: %s", docs[id].Rel, strings.Join(cycle, " -> "))
				continue
			}
			if state[next] == 0 {
				visit(next)
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = 2
	}
	for _, id := range c.featureDocOrder {
		if state[id] == 0 && docs[id] != nil {
			visit(id)
		}
	}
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
		if schemaFieldName(schema.Fields, client) {
			c.rulef("route-structure", "contracts/features/routes.yaml: client %s conflicts with a reserved feature.routes field", client)
			continue
		}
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

type featureRouteRow struct {
	View   string
	Action string
	Target string
	Value  string
}

func featureRouteRowKey(row featureRouteRow) string {
	return row.View + "\x00" + row.Action + "\x00" + row.Target + "\x00" + row.Value
}

func featureRouteRowKeys(rows []featureRouteRow) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, featureRouteRowKey(row))
	}
	sort.Strings(out)
	return out
}

func (c *Checker) checkFeatureInfoRoutes() {
	docs := c.loadFeatureDocs()
	rows := map[string]map[string][]featureRouteRow{}
	add := func(id, key string, row featureRouteRow) {
		if rows[id] == nil {
			rows[id] = map[string][]featureRouteRow{}
		}
		for _, existing := range rows[id][key] {
			if existing == row {
				return
			}
		}
		rows[id][key] = append(rows[id][key], row)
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
							add(t.ID, "entry", featureRouteRow{View: fd.ID, Action: stepRef})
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
					add(target.ID, "entry", featureRouteRow{Action: stepRef, Value: featureSignature(target.Info, "params", s.InputIDs)})
					add(fd.ID, "pages", featureRouteRow{Action: stepRef, Target: target.ID})
				case "iframe_in":
					add(target.ID, "entry", featureRouteRow{View: fd.ID, Value: featureSignature(target.Info, "params", s.InputIDs)})
					add(fd.ID, "iframes", featureRouteRow{Action: stepRef, Target: target.ID})
				case "popup_in":
					add(target.ID, "entry", featureRouteRow{View: fd.ID, Action: stepRef, Value: featureSignature(target.Info, "params", s.InputIDs)})
					add(fd.ID, "popups", featureRouteRow{Action: stepRef, Target: target.ID})
				case "page_out":
					add(target.ID, "exit", featureRouteRow{Action: stepRef, Value: featureSignature(target.Info, "returns", s.OutputIDs)})
				case "iframe_out", "popup_out":
					// 弹框不记录关闭动作；popup_out 仍由 action-effects 校验目标与 output。
				}
			}
		}
	}
	// iframe 的入边来自宿主 view 的 page_widget 引用（iframe_in step 在上方
	// 也按宿主 view 写入）；宿主可以是 page/iframe/popup，按 (view, 签名) 去重。
	for _, host := range docs {
		for _, w := range host.Widgets {
			if !strings.HasPrefix(w.Ref, "feature.iframes.") {
				continue
			}
			target := docs[w.Ref]
			if target == nil || target.Family != "iframes" {
				continue
			}
			match := MatchFeatureIframeBind(host.Info, host.Sources, target.Info, w.Bind)
			add(target.ID, "entry", featureRouteRow{View: host.ID, Value: match.Signature})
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
				add(indexID, "entry", featureRouteRow{Action: "index"})
				add(indexID, "exit", featureRouteRow{Action: "index"})
			}
			if notFound := stringValue(routes["not_found"]); notFound != "" {
				add(notFound, "entry", featureRouteRow{Action: "*"})
			}
		}
	}
	for _, fd := range docs {
		gotRaw, _ := asMap(fd.Info["routes"])
		keys := []string{"entry", "pages", "iframes", "popups"}
		if fd.Family == "pages" {
			keys = []string{"entry", "exit", "pages", "iframes", "popups"}
		}
		for _, key := range keys {
			var got []featureRouteRow
			for _, raw := range asList(gotRaw[key]) {
				m, _ := asMap(raw)
				row := featureRouteRow{}
				switch key {
				case "entry":
					row.View = stringValue(m["view"])
					row.Action = stringValue(m["action"])
					row.Value = stringValue(m["value"])
				case "exit":
					row.Action = stringValue(m["action"])
					row.Value = stringValue(m["value"])
				case "pages", "iframes", "popups":
					row.Target = stringValue(m["target"])
					row.Action = stringValue(m["action"])
				}
				got = append(got, row)
			}
			gotK, wantK := featureRouteRowKeys(got), featureRouteRowKeys(rows[fd.ID][key])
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
	c.loadTopics()
	pubs := map[string]map[string]bool{}
	declaredSubs := map[string]map[string]bool{}
	for _, raw := range asList(doc["broadcasts"]) {
		topic, _ := asMap(raw)
		id := stringValue(topic["id"])
		if id == "" {
			continue
		}
		pubs[id] = map[string]bool{}
		declaredSubs[id] = map[string]bool{}
		for _, ref := range stringList(topic["subscribers"]) {
			declaredSubs[id][ref] = true
		}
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
	// info.topics 是订阅事实的第一真相源；subscribers 只是 gen-graph 据此写回的派生字段。
	actualSubs := map[string]map[string]bool{}
	for _, fd := range c.loadFeatureDocs() {
		for _, raw := range asList(fd.Info["topics"]) {
			entry, _ := asMap(raw)
			topicID := stringValue(entry["topic"])
			consumer := stringValue(entry["consumer"])
			tid := strings.TrimPrefix(topicID, "feature.topics.broadcasts.")
			topic := c.topicRegistry[tid]
			if topic == nil {
				c.rulef("page-topics", "%s: info.topics topic %s is not declared in feature.topics.broadcasts", fd.Rel, topicID)
				continue
			}
			action := c.featureAction(fd, consumer)
			if action == nil {
				c.rulef("page-topics", "%s: info.topics consumer %s must be a local action of %s", fd.Rel, consumer, fd.ID)
				continue
			}
			if actualSubs[tid] == nil {
				actualSubs[tid] = map[string]bool{}
			}
			actualSubs[tid][consumer] = true
			params := featureParamList(action, "params")
			for name, payloadType := range topic.Payload {
				p := featureFieldByName(params, name)
				if p == nil {
					c.rulef("topic-structure", "%s: topic %s subscriber %s missing payload param %s", rel, tid, consumer, name)
					continue
				}
				if typ := stringValue(p["type"]); typ != payloadType && !c.pageTypeCompatible(typ, payloadType) {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s type %s does not match payload %s", rel, tid, consumer, name, typ, payloadType)
				}
				if featureParamRequired(p) != topic.PayloadRequired[name] {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s required mismatch", rel, tid, consumer, name)
				}
			}
			for _, p := range params {
				name := stringValue(p["id"])
				if _, ok := topic.Payload[name]; !ok {
					c.rulef("topic-structure", "%s: topic %s subscriber %s has extra param %s", rel, tid, consumer, name)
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
		if !sameSet(declaredSubs[id], actualSubs[id]) {
			c.rulef("topic-structure", "%s: topic %s subscribers %v do not match container info.topics %v", rel, id, sortedSetKeys(declaredSubs[id]), sortedSetKeys(actualSubs[id]))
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
	}
}

// 保留 strconv 引用供错误码映射扩展使用。
var _ = strconv.Itoa
