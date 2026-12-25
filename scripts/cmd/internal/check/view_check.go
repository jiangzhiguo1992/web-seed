// view_check.go 是 view.* 契约的容器模型与主流程校验入口。
//
// 页面（view.pages）、内联页面（view.iframes）与弹框（view.popups）共享
// 容器模型；sources / actions+steps / widgets 校验分别在同包的 view_sources.go、
// view_actions.go、view_steps.go、view_widgets.go，规则、路由、主题对账留在这里。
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

type viewContainerDoc struct {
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
	Widgets      []*viewWidgetInfo
	WidgetByPath map[string]*viewWidgetInfo
	WidgetByID   map[string]*viewWidgetInfo
	WidgetPaths  []string
	UIPage       string
}

func viewTypeOfFamily(family string) string { return "view." + family }
func (c *Checker) viewStructuref(family, format string, args ...any) {
	switch family {
	case "iframes":
		c.rulef("iframe-structure", format, args...)
	case "popups":
		c.rulef("popup-structure", format, args...)
	default:
		c.rulef("page-structure", format, args...)
	}
}

func viewFamilyOfID(id string) string {
	for _, family := range []string{"pages", "iframes", "popups"} {
		if strings.HasPrefix(id, "view."+family+".") {
			return family
		}
	}
	return ""
}

func (c *Checker) loadViewDocs() map[string]*viewContainerDoc {
	if c.viewDocsLoaded {
		return c.viewDocs
	}
	c.viewDocsLoaded = true
	c.viewDocs = map[string]*viewContainerDoc{}
	for _, family := range []string{"pages", "iframes", "popups"} {
		typ := viewTypeOfFamily(family)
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
			fd := &viewContainerDoc{
				Family:       family,
				TypeID:       typ,
				Prefix:       "view." + family + ".",
				Rel:          relPath(c.root, file),
				Doc:          doc,
				ID:           id,
				OwnerClient:  stringValue(doc["owner_client"]),
				WidgetByPath: map[string]*viewWidgetInfo{},
				WidgetByID:   map[string]*viewWidgetInfo{},
			}
			fd.Info, _ = asMap(doc["info"])
			fd.Actions, _ = asMap(doc["actions"])
			fd.Sources, _ = asMap(doc["sources"])
			fd.SourceFields = map[string][]map[string]any{}
			for key, rawSource := range fd.Sources {
				source, _ := asMap(rawSource)
				fd.SourceFields[key] = viewSourceSchemaFields(source)
			}
			if family == "pages" {
				if ui, _ := asMap(doc["ui"]); ui != nil {
					fd.UIPage = stringValue(ui["page"])
				}
			}
			parseViewWidgets(fd)
			c.viewDocs[id] = fd
			c.viewDocOrder = append(c.viewDocOrder, id)
		}
	}
	sort.Strings(c.viewDocOrder)
	return c.viewDocs
}

func (c *Checker) checkViewPages() {
	c.loadWidgetRegistry()
	c.loadPageTypeFamilies()
	if !c.widgetRegistryErr {
		c.checkWidgetRenderers()
		c.checkWidgetRenders()
	}
	c.loadViewDocs()
	for _, family := range []string{"pages", "iframes", "popups"} {
		c.checkViewContainerDocs(family)
	}
	for _, id := range c.viewDocOrder {
		if fd := c.viewDocs[id]; fd != nil {
			c.checkViewContainer(fd)
		}
	}
	c.checkViewIframeEmbeddingCycles()
	c.checkViewInfoRoutes()
}

func (c *Checker) checkViewContainerDocs(family string) {
	typ := viewTypeOfFamily(family)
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
			c.viewStructuref(family, "%s: id %q must be %q", rel, id, want)
		}
	}
}

func (c *Checker) checkViewContainer(fd *viewContainerDoc) {
	if fd.Family == "pages" {
		ui, _ := asMap(fd.Doc["ui"])
		if body := asList(ui["body"]); len(body) == 0 {
			c.viewStructuref(fd.Family, "%s: ui.body must not be empty", fd.Rel)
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
		c.viewStructuref(fd.Family, "%s: ui must not be empty", fd.Rel)
	}
	seenID := map[string]string{}
	for _, w := range fd.Widgets {
		if prev, exists := seenID[w.ID]; exists && prev != w.Path {
			c.viewStructuref(fd.Family, "%s: duplicate widget id %s at %s and %s", fd.Rel, w.ID, prev, w.Path)
		} else {
			seenID[w.ID] = w.Path
		}
		if strings.Count(w.Path, ".children.")+1 > viewMaxWidgetDepth {
			c.viewStructuref(fd.Family, "%s: widget nesting exceeds %d levels", fd.Rel, viewMaxWidgetDepth)
		}
	}
	for _, w := range fd.Widgets {
		if !pageWidgetKinds[w.Kind] {
			c.rulef("page-widget-ref", "%s: widget %s has unsupported kind %q", fd.Rel, w.Path, w.Kind)
		}
		if strings.HasPrefix(w.Ref, "view.iframes.") {
			target := c.loadViewDocs()[w.Ref]
			if target == nil || target.Family != "iframes" {
				c.rulef("page-widget-ref", "%s: widget %s references unknown iframe %s", fd.Rel, w.Path, w.Ref)
			} else if target.OwnerClient != fd.OwnerClient {
				c.rulef("page-widget-ref", "%s: widget %s embeds iframe %s from another client", fd.Rel, w.Path, w.Ref)
			} else if match := MatchViewIframeBind(fd.Info, fd.Sources, target.Info, w.Bind); match.Reason != "" {
				switch match.Reason {
				case ViewBindMissingParams:
					c.rulef("page-widget-binds", "%s: widget %s embeds %s with bind data but the iframe declares no info.params", fd.Rel, w.Path, w.Ref)
				case ViewBindAmbiguous:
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
				c.rulef("page-widget-ref", "%s: widget %s must not render toast directly; open view.popups.common_toast instead", fd.Rel, w.Path)
			}
			if w.Widget == "alert" {
				c.rulef("page-widget-ref", "%s: widget %s must not render alert directly; declare errors.show kind=alert target view.popups.common_alert instead", fd.Rel, w.Path)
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
			event := stringValue(tr["event"])
			if spec, ok := c.widgetRegistry[w.Widget]; ok && !spec.Triggers[event] {
				c.rulef("page-widget-binding", "%s: widget %s trigger event %q is not declared by widget %s", fd.Rel, w.Path, event, w.Widget)
			}
			if ref == "" {
				continue
			}
			if !strings.HasPrefix(ref, fd.ID+".actions.") {
				c.rulef("page-widget-binding", "%s: widget %s trigger action must reference an action in the same container: %s", fd.Rel, w.Path, ref)
			} else if c.viewAction(fd, ref) == nil {
				c.rulef("page-widget-binding", "%s: widget %s trigger action references unknown action %s", fd.Rel, w.Path, ref)
			}
			c.checkViewTriggerParams(fd, w, tr)
		}
		for _, field := range []string{"Disabled", "Visible", "OnShowed", "OnHided", "OnRefreshed", "OnFocused"} {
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
			case "OnFocused":
				ref = w.OnFocused
			}
			if ref == "" {
				continue
			}
			if !strings.HasPrefix(ref, fd.ID+".actions.") || c.viewAction(fd, ref) == nil {
				c.rulef("page-widget-binding", "%s: widget %s %s references unknown local action %s", fd.Rel, w.Path, field, ref)
				continue
			}
			if field == "Visible" && !viewActionHasBooleanReturn(c.viewAction(fd, ref), "visible") {
				c.rulef("page-widget-binding", "%s: widget %s visible action %s must declare a boolean visible return", fd.Rel, w.Path, ref)
			}
			if field == "Disabled" && !viewActionHasBooleanReturn(c.viewAction(fd, ref), "enabled") {
				c.rulef("page-widget-binding", "%s: widget %s disabled action %s must declare a boolean enabled return", fd.Rel, w.Path, ref)
			}
		}
		for _, bind := range w.Bind {
			if key, ok := viewBindSource(bind); ok {
				if _, exists := fd.Sources[key]; !exists {
					c.rulef("page-widget-binds", "%s: widget %s binds unknown source %s", fd.Rel, w.Path, bind)
				}
			} else if !viewBindInfoSignature(fd, bind) {
				c.rulef("page-widget-binds", "%s: widget %s bind %s must be sources.<sourceKey> or info.params|returns.<signature>", fd.Rel, w.Path, bind)
			}
		}
		if w.Kind == "display" {
			if len(w.Bind) == 0 {
				c.rulef("page-widget-binds", "%s: display widget %s must declare bind to sources", fd.Rel, w.Path)
			}
			for _, bind := range w.Bind {
				if _, ok := viewBindSource(bind); !ok {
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
		c.checkViewSource(fd, key, source)
	}
	c.checkViewActionUsedBy(fd)
	c.checkViewInfoSignatures(fd)
	c.checkViewInfoParamWiring(fd)
	c.checkViewPageInfoParamUsage(fd)
	c.checkViewInfoReturnsCoverage(fd)
	c.checkViewInfoFlows(fd)
	c.checkViewActions(fd)
	c.checkViewWidgetEffectTargets(fd)
	c.checkViewCopy(fd)
	c.checkViewFieldBindings(fd)
	c.checkViewFieldSensitivity(fd)
}

// checkViewRoutePageParams 校验路由输入与页面 info.params 签名逐项对齐：
// 带 :param 的路由必须恰好命中一个签名，参数名集合相等且路径参数必须为 required。
func (c *Checker) checkViewRoutePageParams(where, path string, target *viewContainerDoc) {
	sigs := asMapValue(target.Info["params"])
	pathParams := routePathParams(path)
	if len(sigs) > 1 {
		c.rulef("page-structure", "%s: route page %s declares %d info.params signatures; routed pages may declare at most one", where, target.ID, len(sigs))
		return
	}
	if len(pathParams) == 0 {
		return
	}
	if len(sigs) == 0 {
		c.rulef("page-structure", "%s: route path %s declares params %v but %s has no info.params signature", where, path, sortedSetKeys(pathParams), target.ID)
		return
	}
	sigNames := make([]string, 0, len(sigs))
	for name := range sigs {
		sigNames = append(sigNames, name)
	}
	sort.Strings(sigNames)
	sigName := sigNames[0]
	sigParams := map[string]map[string]any{}
	for _, raw := range asList(sigs[sigName]) {
		param, _ := asMap(raw)
		if id := stringValue(param["id"]); id != "" {
			sigParams[id] = param
		}
	}
	for _, id := range sortedSetKeys(pathParams) {
		param := sigParams[id]
		if param == nil {
			c.rulef("page-structure", "%s: route path %s param %s is missing in %s.info.params.%s", where, path, id, target.ID, sigName)
			continue
		}
		if !boolValue(param["required"]) {
			c.rulef("page-structure", "%s: route path %s param %s must be required: true in %s.info.params.%s", where, path, id, target.ID, sigName)
		}
	}
	for _, id := range sortedKeysOf(sigParams) {
		if !pathParams[id] {
			c.rulef("page-structure", "%s: %s.info.params.%s declares %s which is not a :param of route path %s", where, target.ID, sigName, id, path)
		}
	}
}

// checkViewInfoReturnsCoverage 校验容器 info.returns 的每一项至少被一个当前容器的
// *_out step 产出；否则返回签名是悬空的出参契约，无法从真实步骤输出到达调用方。
func (c *Checker) checkViewInfoReturnsCoverage(fd *viewContainerDoc) {
	rets := asMapValue(fd.Info["returns"])
	if len(rets) == 0 {
		return
	}
	produced := map[string]bool{}
	for _, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		for _, rawStep := range asList(action["steps"]) {
			step := parseViewStep(rawStep)
			if step == nil || step.Kind != "views" || step.Views == nil {
				continue
			}
			switch step.Views.Kind {
			case "page_out", "iframe_out", "popup_out":
				if step.Views.Target == fd.ID {
					for _, raw := range step.Outputs {
						out, _ := asMap(raw)
						if id := stringValue(out["id"]); id != "" {
							produced[id] = true
						}
					}
				}
			}
		}
	}
	for _, sigName := range sortedKeysOf(rets) {
		for _, raw := range asList(rets[sigName]) {
			ret, _ := asMap(raw)
			id := stringValue(ret["id"])
			if id != "" && !produced[id] {
				c.rulef("page-returns", "%s: info returns %s.%s is not produced by any %s_out step", fd.Rel, sigName, id, strings.TrimSuffix(fd.Family, "s"))
			}
		}
	}
}

// checkViewInfoParamWiring 校验页面入口参数能被 info.inits 动作承接：每个 info 参数必须在每个
// initializer 动作中有同名同类型且同必填语义的参数；initializer 额外参数必须有默认值，否则无从注入。
func (c *Checker) checkViewInfoParamWiring(fd *viewContainerDoc) {
	type infoParamUse struct {
		id    string
		param map[string]any
	}
	var infoParams []infoParamUse
	infoParamIDs := map[string]bool{}
	sigs := asMapValue(fd.Info["params"])
	for _, sigName := range sortedKeysOf(sigs) {
		for _, raw := range asList(sigs[sigName]) {
			param, _ := asMap(raw)
			if id := stringValue(param["id"]); id != "" {
				infoParams = append(infoParams, infoParamUse{id: id, param: param})
				infoParamIDs[id] = true
			}
		}
	}
	for _, rawInit := range asList(fd.Info["inits"]) {
		initRef := stringValue(rawInit)
		action := c.viewAction(fd, initRef)
		if action == nil {
			continue
		}
		actionName := strings.TrimPrefix(initRef, fd.ID+".actions.")
		actionParams := map[string]map[string]any{}
		for _, raw := range viewParamList(action, "params") {
			param, _ := asMap(raw)
			if id := stringValue(param["id"]); id != "" {
				actionParams[id] = param
			}
		}
		missingReported := map[string]bool{}
		for _, use := range infoParams {
			actionParam := actionParams[use.id]
			if actionParam == nil {
				if !missingReported[use.id] {
					c.rulef("page-structure", "%s: initializer action %s must declare page param %s", fd.Rel, actionName, use.id)
					missingReported[use.id] = true
				}
				continue
			}
			if infoType, actionType := stringValue(use.param["type"]), stringValue(actionParam["type"]); infoType != actionType && !viewTypesCompatible(c, infoType, actionType) {
				c.rulef("page-structure", "%s: initializer action %s param %s type %s does not match page param type %s", fd.Rel, actionName, use.id, actionType, infoType)
			}
			infoRequired := boolValue(use.param["required"])
			actionRequired := viewParamRequired(actionParam)
			if infoRequired != actionRequired {
				c.rulef("page-structure", "%s: initializer action %s param %s required=%t does not match page param required=%t", fd.Rel, actionName, use.id, actionRequired, infoRequired)
			}
		}
		for _, id := range sortedKeysOf(actionParams) {
			if infoParamIDs[id] {
				continue
			}
			if viewParamRequired(actionParams[id]) && !c.viewSourceSuppliesActionParam(fd, initRef, id) {
				c.rulef("page-structure", "%s: initializer action %s param %s is required but is not supplied by page info.params or a bound source schema", fd.Rel, actionName, id)
			}
		}
	}
}

// viewSourceSuppliesActionParam 判断本容器是否有 to_params 绑定把某个 source schema 的顶层字段
// 提供给指定动作的同名参数；用于识别 initializer 额外必填参数是否仍有契约内数据来源。
func (c *Checker) viewSourceSuppliesActionParam(fd *viewContainerDoc, actionRef, paramID string) bool {
	for _, rawSource := range fd.Sources {
		source, _ := asMap(rawSource)
		for _, rawBinding := range asList(source["actions"]) {
			binding, _ := asMap(rawBinding)
			if stringValue(binding["kind"]) != "to_params" || stringValue(binding["action"]) != actionRef {
				continue
			}
			for _, value := range stringList(binding["values"]) {
				_, schemaID, ok := parseViewSourceSchemaValue(value)
				if !ok {
					continue
				}
				for _, rawSchema := range asList(source["schemas"]) {
					schema, _ := asMap(rawSchema)
					if stringValue(schema["id"]) != schemaID {
						continue
					}
					for _, rawField := range asList(schema["fields"]) {
						field, _ := asMap(rawField)
						if stringValue(field["id"]) == paramID {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// checkViewPageInfoParamUsage 校验路由页面的每个 info 参数都有真实消费者：
// 被 initializer 动作同名参数承接、被步骤以完整 info.params 路径引用，或被 widget.bind 绑定整个签名。
func (c *Checker) checkViewPageInfoParamUsage(fd *viewContainerDoc) {
	if fd.Family != "pages" {
		return
	}
	sigs := asMapValue(fd.Info["params"])
	if len(sigs) == 0 {
		return
	}
	initParams := map[string]map[string]bool{}
	for _, rawInit := range asList(fd.Info["inits"]) {
		action := c.viewAction(fd, stringValue(rawInit))
		id := stringValue(rawInit)
		if action == nil {
			continue
		}
		name := strings.TrimPrefix(id, fd.ID+".actions.")
		if initParams[name] == nil {
			initParams[name] = map[string]bool{}
		}
		for _, raw := range viewParamList(action, "params") {
			param, _ := asMap(raw)
			initParams[name][stringValue(param["id"])] = true
		}
	}
	refs := map[string]bool{}
	for _, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		for _, rawStep := range asList(action["steps"]) {
			step, _ := asMap(rawStep)
			for _, rawIn := range asList(step["input"]) {
				in, _ := asMap(rawIn)
				refs[stringValue(in["value"])] = true
			}
		}
	}
	boundSigs := map[string]bool{}
	for _, w := range fd.Widgets {
		for _, bind := range w.Bind {
			if strings.HasPrefix(bind, "info.params.") {
				boundSigs[strings.TrimPrefix(bind, "info.params.")] = true
			}
		}
	}
	for _, sigName := range sortedKeysOf(sigs) {
		for _, raw := range asList(sigs[sigName]) {
			param, _ := asMap(raw)
			id := stringValue(param["id"])
			if id == "" {
				continue
			}
			if boundSigs[sigName] {
				continue
			}
			consumed := false
			full := fd.ID + ".info.params." + sigName + "." + id
			for value := range refs {
				if viewValueReferencesPath(value, full) {
					consumed = true
					break
				}
			}
			for _, params := range initParams {
				if params[id] {
					consumed = true
				}
			}
			if !consumed {
				c.rulef("page-params", "%s: page param %s.%s is not consumed by any initializer, action step input, or widget bind", fd.Rel, sigName, id)
			}
		}
	}
}

// checkViewTriggerParams 将 trigger 的来源 schema 列表与 widget.bind 和 source.actions.to_params 双向对账。
func (c *Checker) checkViewTriggerParams(fd *viewContainerDoc, w *viewWidgetInfo, trigger map[string]any) {
	action := stringValue(trigger["action"])
	boundSchemas := map[string]bool{}
	for _, bind := range w.Bind {
		key, ok := viewBindSource(bind)
		if !ok {
			continue
		}
		source, _ := asMap(fd.Sources[key])
		for _, rawSchema := range asList(source["schemas"]) {
			schema, _ := asMap(rawSchema)
			if id := stringValue(schema["id"]); id != "" {
				boundSchemas["sources."+key+".schemas."+id] = true
			}
		}
	}
	got := map[string]bool{}
	for _, path := range stringList(trigger["params"]) {
		got[path] = true
		if !boundSchemas[path] {
			c.rulef("page-widget-binds", "%s: widget %s trigger action %s param %s must reference a schema bound to this widget", fd.Rel, w.Path, action, path)
		}
	}
	want := map[string]bool{}
	for _, bind := range w.Bind {
		key, ok := viewBindSource(bind)
		if !ok {
			continue
		}
		source, _ := asMap(fd.Sources[key])
		for _, rawBinding := range asList(source["actions"]) {
			binding, _ := asMap(rawBinding)
			if stringValue(binding["kind"]) != "to_params" || stringValue(binding["action"]) != action {
				continue
			}
			for _, path := range stringList(binding["values"]) {
				want[path] = true
			}
		}
	}
	if !sameSet(got, want) {
		c.rulef("page-widget-binds", "%s: widget %s trigger action %s params %v must equal bound source to_params values %v", fd.Rel, w.Path, action, sortedSetKeys(got), sortedSetKeys(want))
	}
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

func (c *Checker) checkViewInfoSignatures(fd *viewContainerDoc) {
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
		if !strings.HasPrefix(ref, fd.ID+".actions.") || c.viewAction(fd, ref) == nil {
			c.rulef("page-structure", "%s: info.inits references unknown local action %s", fd.Rel, ref)
		}
	}
}

// checkViewIframeEmbeddingCycles 拒绝 iframe 之间形成 page_widget 嵌入环。
// 宿主 view 可以是 page/iframe/popup，但只有 iframe 能继续作为被嵌入目标。
func (c *Checker) checkViewIframeEmbeddingCycles() {
	docs := c.loadViewDocs()
	adjacency := map[string][]string{}
	for _, id := range c.viewDocOrder {
		fd := docs[id]
		if fd == nil {
			continue
		}
		seen := map[string]bool{}
		for _, w := range fd.Widgets {
			if !strings.HasPrefix(w.Ref, "view.iframes.") || seen[w.Ref] || docs[w.Ref] == nil {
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
	for _, id := range c.viewDocOrder {
		if state[id] == 0 && docs[id] != nil {
			visit(id)
		}
	}
}

// ---- routes ----

func (c *Checker) checkViewRoutes() {
	schema, err := c.loadSchemaByType("view.routes")
	if err != nil {
		c.rulef("schema.load", "load view.routes schema: %v", err)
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
	docs := c.loadViewDocs()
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
					c.rulef("route-structure", "%s: codes.%s target %s must be an existing view.pages contract", rel, key, target)
				}
			case "iframes":
				if d := docs[target]; d == nil || d.Family != "iframes" {
					c.rulef("route-structure", "%s: codes.%s target %s must be an existing view.iframes contract", rel, key, target)
				}
			case "alert":
				if target != "view.popups.common_alert" {
					c.rulef("route-structure", "%s: codes.%s alert target must be view.popups.common_alert, got %s", rel, key, target)
				}
			case "toast":
				if target != "view.popups.common_toast" {
					c.rulef("route-structure", "%s: codes.%s toast target must be view.popups.common_toast, got %s", rel, key, target)
				}
			default:
				c.rulef("route-structure", "%s: codes.%s kind %q is not supported", rel, key, kind)
			}
			c.routeCodeEntries[key] = item
		}
	}
	paths := map[string]bool{}
	shapes := map[string]string{}
	notFound := stringValue(doc["not_found"])
	for key, raw := range doc {
		if schemaFieldName(schema.Fields, key) {
			continue
		}
		group, ok := asMap(raw)
		if !ok {
			continue
		}
		client, ok := viewClientName(key)
		if !ok {
			c.rulef("route-structure", "%s: client key %s must match client_<name>", rel, key)
			continue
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
				targetField := map[string]string{"index": "page", "pages": "page", "iframes": "iframe", "popups": "popup"}[cat]
				targetID := stringValue(item[targetField])
				target := docs[targetID]
				if target == nil {
					c.rulef("route-structure", "%s: unknown %s target %s", where, targetField, targetID)
				} else if target.Family != map[string]string{"index": "pages", "pages": "pages", "iframes": "iframes", "popups": "popups"}[cat] {
					c.rulef("route-structure", "%s: route category %s cannot mount %s", where, cat, targetID)
				} else if target.OwnerClient != clientRef(client) {
					c.rulef("route-structure", "%s: %s owner_client %s must equal route client %s", where, targetID, target.OwnerClient, clientRef(client))
				}
				if targetID == notFound {
					c.rulef("route-structure", "%s: not_found page %s must not be mounted", where, notFound)
				}
				if (cat == "index" || cat == "pages") && target != nil && target.Family == "pages" {
					c.checkViewRoutePageParams(where, path, target)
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

// ---- info.routes 生成字段 ----

type viewRouteRow struct {
	View   string
	Action string
	Target string
	Value  string
}

func viewRouteRowKey(row viewRouteRow) string {
	return row.View + "\x00" + row.Action + "\x00" + row.Target + "\x00" + row.Value
}

func viewRouteRowKeys(rows []viewRouteRow) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, viewRouteRowKey(row))
	}
	sort.Strings(out)
	return out
}

func (c *Checker) checkViewInfoRoutes() {
	docs := c.loadViewDocs()
	rows := map[string]map[string][]viewRouteRow{}
	add := func(id, key string, row viewRouteRow) {
		if rows[id] == nil {
			rows[id] = map[string][]viewRouteRow{}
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
				s := parseViewStep(rawStep)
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
							add(t.ID, "entry", viewRouteRow{View: fd.ID, Action: stepRef})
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
					add(target.ID, "entry", viewRouteRow{Action: stepRef, Value: viewSignature(target.Info, "params", s.InputIDs)})
					add(fd.ID, "pages", viewRouteRow{Action: stepRef, Target: target.ID})
				case "iframe_in":
					add(target.ID, "entry", viewRouteRow{View: fd.ID, Value: viewSignature(target.Info, "params", s.InputIDs)})
					add(fd.ID, "iframes", viewRouteRow{Action: stepRef, Target: target.ID})
				case "popup_in":
					add(target.ID, "entry", viewRouteRow{View: fd.ID, Action: stepRef, Value: viewSignature(target.Info, "params", s.InputIDs)})
					add(fd.ID, "popups", viewRouteRow{Action: stepRef, Target: target.ID})
				case "page_out":
					add(target.ID, "exit", viewRouteRow{Action: stepRef, Value: viewSignature(target.Info, "returns", s.OutputIDs)})
				case "iframe_out", "popup_out":
					add(target.ID, "exit", viewRouteRow{Action: stepRef, Value: viewSignature(target.Info, "returns", s.OutputIDs)})
				}
			}
		}
	}
	// iframe 的入边来自宿主 view 的 page_widget 引用（iframe_in step 在上方
	// 也按宿主 view 写入）；宿主可以是 page/iframe/popup，按 (view, 签名) 去重。
	for _, host := range docs {
		for _, w := range host.Widgets {
			if !strings.HasPrefix(w.Ref, "view.iframes.") {
				continue
			}
			target := docs[w.Ref]
			if target == nil || target.Family != "iframes" {
				continue
			}
			match := MatchViewIframeBind(host.Info, host.Sources, target.Info, w.Bind)
			add(target.ID, "entry", viewRouteRow{View: host.ID, Value: match.Signature})
		}
	}
	// index / not_found
	routesSchema, err := c.loadSchemaByType("view.routes")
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
				add(indexID, "entry", viewRouteRow{Action: "index"})
				add(indexID, "exit", viewRouteRow{Action: "index"})
			}
			if notFound := stringValue(routes["not_found"]); notFound != "" {
				add(notFound, "entry", viewRouteRow{Action: "*"})
			}
		}
	}
	for _, fd := range docs {
		gotRaw, _ := asMap(fd.Info["routes"])
		keys := []string{"entry", "exit", "pages", "iframes", "popups"}
		for _, key := range keys {
			var got []viewRouteRow
			for _, raw := range asList(gotRaw[key]) {
				m, _ := asMap(raw)
				row := viewRouteRow{}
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
			gotK, wantK := viewRouteRowKeys(got), viewRouteRowKeys(rows[fd.ID][key])
			if strings.Join(gotK, "|") != strings.Join(wantK, "|") {
				c.rulef("page-refs", "%s: info.routes.%s is stale: got %v, want %v", fd.Rel, key, gotK, wantK)
			}
		}
	}
}

func viewSignature(info map[string]any, direction string, ids []string) string {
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

func (c *Checker) checkViewTopics() {
	schema, err := c.loadSchemaByType("view.topics")
	if err != nil {
		c.rulef("schema.load", "load view.topics schema: %v", err)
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
	rows := ViewTopicRows(doc)
	pubs := map[string]map[string]bool{}
	declaredSubs := map[string]map[string]bool{}
	for _, row := range rows {
		if row.Client == "" {
			continue
		}
		if !c.clientSet()[row.Client] {
			c.rulef("topic-structure", "%s: client %s must be registered", rel, row.ClientKey)
		}
		pubs[row.FullID] = map[string]bool{}
		declaredSubs[row.FullID] = map[string]bool{}
		for _, ref := range stringList(row.Item["subscribers"]) {
			declaredSubs[row.FullID][ref] = true
		}
	}
	for _, fd := range c.loadViewDocs() {
		owner, _ := clientName(fd.OwnerClient)
		for actionName, rawAction := range fd.Actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				s := parseViewStep(rawStep)
				if s != nil && s.Kind == "broadcasts" {
					if topic := c.topicRegistry[s.Broadcast]; topic != nil {
						pubs[s.Broadcast][fd.ID+".actions."+actionName+".steps."+s.ID] = true
						if topic.Client != owner {
							c.rulef("page-topics", "%s: broadcasts step %s topic %s belongs to client %s, not container client %s", fd.Rel, fd.ID+".actions."+actionName+".steps."+s.ID, s.Broadcast, topic.ClientKey, viewClientKey(owner))
						}
					}
				}
			}
		}
	}
	// info.topics 是订阅事实的第一真相源；subscribers 只是 gen-graph 据此写回的派生字段。
	actualSubs := map[string]map[string]bool{}
	for _, fd := range c.loadViewDocs() {
		owner, _ := clientName(fd.OwnerClient)
		for _, raw := range asList(fd.Info["topics"]) {
			entry, _ := asMap(raw)
			topicID := stringValue(entry["topic"])
			consumer := stringValue(entry["consumer"])
			topic := c.topicRegistry[topicID]
			if topic == nil {
				c.rulef("page-topics", "%s: info.topics topic %s is not declared in view.topics", fd.Rel, topicID)
			} else if topic.Client != owner {
				c.rulef("page-topics", "%s: info.topics topic %s belongs to client %s, not container client %s", fd.Rel, topicID, topic.ClientKey, viewClientKey(owner))
			}
			action := c.viewAction(fd, consumer)
			if action == nil {
				c.rulef("page-topics", "%s: info.topics consumer %s must be a local action of %s", fd.Rel, consumer, fd.ID)
				continue
			}
			if topic == nil {
				continue
			}
			if actualSubs[topicID] == nil {
				actualSubs[topicID] = map[string]bool{}
			}
			actualSubs[topicID][consumer] = true
			params := viewParamList(action, "params")
			for name, payloadType := range topic.Payload {
				p := viewFieldByName(params, name)
				if p == nil {
					c.rulef("topic-structure", "%s: topic %s subscriber %s missing payload param %s", rel, topicID, consumer, name)
					continue
				}
				if typ := stringValue(p["type"]); typ != payloadType && !c.pageTypeCompatible(typ, payloadType) {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s type %s does not match payload %s", rel, topicID, consumer, name, typ, payloadType)
				}
				if viewParamRequired(p) != topic.PayloadRequired[name] {
					c.rulef("topic-structure", "%s: topic %s subscriber %s param %s required mismatch", rel, topicID, consumer, name)
				}
			}
			for _, p := range params {
				name := stringValue(p["id"])
				if _, ok := topic.Payload[name]; !ok {
					c.rulef("topic-structure", "%s: topic %s subscriber %s has extra param %s", rel, topicID, consumer, name)
				}
			}
		}
	}
	for _, row := range rows {
		if row.Client == "" {
			continue
		}
		id := row.FullID
		topic := row.Item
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
			step := c.viewStepByFullID(ref)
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
