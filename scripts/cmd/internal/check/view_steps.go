// view_steps.go 校验容器 action 的步骤级编排：operation/action 调用、view 效果、when/goto/async 与可达性。

package check

import (
	"strings"
)

type viewStepView struct {
	Kind   string
	Target string
}

type viewStep struct {
	ID        string
	Kind      string
	Provider  string
	Action    string
	Operation string
	Protocol  string
	Broadcast string
	Views     *viewStepView
	AsyncOpen bool
	HasAsync  bool
	AsyncWait bool
	AsyncGoto string
	Goto      string
	InputIDs  []string
	OutputIDs []string
	Outputs   []map[string]any
	Errors    []map[string]any
	When      []map[string]any
	Raw       map[string]any
}

func parseViewStep(raw any) *viewStep {
	m, _ := asMap(raw)
	if m == nil {
		return nil
	}
	step := &viewStep{
		ID: stringValue(m["id"]), Kind: stringValue(m["kind"]), Provider: stringValue(m["provider"]),
		Action: stringValue(m["action"]), Operation: stringValue(m["operation"]), Protocol: stringValue(m["protocol"]),
		Broadcast: stringValue(m["broadcast"]), Goto: stringValue(m["goto"]), Raw: m,
	}
	if v, ok := asMap(m["views"]); ok {
		step.Views = &viewStepView{Kind: stringValue(v["kind"]), Target: stringValue(v["target"])}
	}
	if a, ok := asMap(m["async"]); ok {
		step.HasAsync = true
		step.AsyncOpen = boolValue(a["open"])
		step.AsyncWait = true
		if wait, ok := a["wait"].(bool); ok {
			step.AsyncWait = wait
		}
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

// checkViewInfoFlows 对账容器 info.flows 与 actions.steps[kind=operations] 引用到的 flow step。
func (c *Checker) checkViewInfoFlows(fd *viewContainerDoc) {
	want := map[string]bool{}
	for _, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		for _, step := range c.viewStepList(fd, action) {
			if step.Kind != "operations" || step.Operation == "" || step.ID == "" {
				continue
			}
			ref := step.Operation + ".steps." + step.ID
			want[ref] = true
			op := c.viewFlows()[step.Operation]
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
			if op := c.viewFlows()[ref[:idx]]; op == nil || !boolValue(op["export"]) {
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

func (c *Checker) viewStepList(fd *viewContainerDoc, rawAction any) []*viewStep {
	var out []*viewStep
	action, _ := asMap(rawAction)
	for _, raw := range asList(action["steps"]) {
		if s := parseViewStep(raw); s != nil {
			out = append(out, s)
		}
	}
	return out
}

func (c *Checker) checkViewOperationCall(fd *viewContainerDoc, action map[string]any, actionName, where string, step *viewStep, prior []*viewStep) {
	op := c.viewFlows()[step.Operation]
	if op == nil {
		c.rulef("page-protocol", "%s: unknown flow operation %s", where, step.Operation)
		return
	}
	if owner := c.viewFlowOwner(flowIDOfOperation(step.Operation)); owner != "" && owner != fd.OwnerClient {
		c.rulef("page-protocol", "%s: flow operation %s belongs to another client", where, step.Operation)
	}
	if !boolValue(op["export"]) {
		c.rulef("page-protocol", "%s: operation %s is not exported (export: true)", where, step.Operation)
	}
	params := viewParamList(op, "params")
	for _, raw := range params {
		p, _ := asMap(raw)
		if !viewParamRequired(p) || isPlugAuthInjectedParam(stringValue(p["id"])) {
			continue
		}
		if !containsString(step.InputIDs, stringValue(p["id"])) {
			c.rulef("page-protocol", "%s: missing required input %s for %s", where, stringValue(p["id"]), step.Operation)
		}
	}
	for _, id := range step.InputIDs {
		if viewFieldByName(params, id) == nil {
			c.rulef("page-params", "%s: input %s is not a parameter of %s", where, id, step.Operation)
		}
	}
	actionParams := viewParamList(action, "params")
	for _, rawIn := range asList(step.Raw["input"]) {
		in, _ := asMap(rawIn)
		id := stringValue(in["id"])
		value := stringValue(in["value"])
		param := viewFieldByName(params, id)
		if param == nil {
			continue
		}
		if strings.HasPrefix(value, "params.") {
			root := strings.TrimPrefix(value, "params.")
			if i := strings.IndexAny(root, ".["); i >= 0 {
				root = root[:i]
			}
			src := viewFieldByName(actionParams, root)
			if src == nil {
				if !isPlugAuthInjectedParam(root) {
					c.rulef("page-action-steps", "%s: input %s references unknown action param %s", where, id, root)
				}
				continue
			}
		}
		srcType, nullable, known := c.viewInputSource(fd, action, actionName, prior, value)
		if !known {
			if strings.HasPrefix(value, "params.") {
				root := strings.TrimPrefix(value, "params.")
				if i := strings.IndexAny(root, ".["); i >= 0 {
					root = root[:i]
				}
				if isPlugAuthInjectedParam(root) {
					continue
				}
			}
			c.rulef("page-action-steps", "%s: input %s value %s is not a resolvable view source", where, id, value)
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
	for _, raw := range viewParamList(op, "returns") {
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

// viewViewInputSource 解析本容器 view.<family>.* 来源（info.params 或前序 action step output）的类型与 nullable。
func (c *Checker) viewViewInputSource(fd *viewContainerDoc, action map[string]any, actionName string, prior []*viewStep, value string) (string, bool, bool) {
	if containerID, sig, name, ok := splitViewInfoParam(value); ok {
		if containerID != fd.ID {
			return "", false, false
		}
		paramsMap := asMapValue(fd.Info["params"])
		for _, raw := range asList(paramsMap[sig]) {
			param, _ := asMap(raw)
			if stringValue(param["id"]) == name {
				return stringValue(param["type"]), !viewParamRequired(param), true
			}
		}
		return "", false, false
	}
	containerID, actionName2, stepID, outID, path, ok := splitViewStepOutput(value)
	if !ok || containerID != fd.ID {
		return "", false, false
	}
	var srcAction map[string]any
	search := prior
	if actionName2 != actionName {
		srcAction, _ = asMap(fd.Actions[actionName2])
		search = c.viewStepList(fd, srcAction)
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
				resolved, ok := c.viewStepPathType(typ, path)
				if !ok {
					return "", boolValue(out["nullable"]), false
				}
				typ = resolved
			}
			return typ, boolValue(out["nullable"]), true
		}
		return "", false, false
	}
	return "", false, false
}

func (c *Checker) checkViewContainerActionCall(fd *viewContainerDoc, action map[string]any, actionName, where string, step *viewStep, prior []*viewStep) {
	if step.Action == "" {
		c.rulef("page-action-steps", "%s: actions step requires action", where)
		return
	}
	family := viewFamilyOfID(step.Action)
	if family == "" {
		c.rulef("page-action-call", "%s: invalid action reference %s", where, step.Action)
		return
	}
	targetID := ""
	if idx := strings.LastIndex(step.Action, ".actions."); idx > 0 {
		targetID = step.Action[:idx]
	}
	target := c.loadViewDocs()[targetID]
	if target == nil {
		c.rulef("page-action-call", "%s: unknown action %s", where, step.Action)
		return
	}
	targetDoc := c.viewAction(target, step.Action)
	if targetDoc == nil {
		c.rulef("page-action-call", "%s: unknown action %s", where, step.Action)
		return
	}
	if target.OwnerClient != fd.OwnerClient {
		c.rulef("page-action-call", "%s: action %s belongs to another client", where, step.Action)
	}
	if targetID != fd.ID && !boolValue(targetDoc["export"]) {
		c.rulef("page-action-call", "%s: external action %s must declare export: true", where, step.Action)
	}
	currentRef := fd.ID + ".actions." + actionName
	if c.viewActionCallReachable(step.Action, currentRef, map[string]bool{}) {
		c.rulef("page-action-call", "%s: action call cycle through %s", where, step.Action)
		return
	}
	targetParams := viewParamList(targetDoc, "params")
	for _, rawParam := range targetParams {
		param, _ := asMap(rawParam)
		if !viewParamRequired(param) || isPlugAuthInjectedParam(stringValue(param["id"])) {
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
		param := viewFieldByName(targetParams, id)
		if param == nil {
			c.rulef("page-action-call", "%s: input %s is not a parameter of %s", where, id, step.Action)
			continue
		}
		srcType, nullable, known := c.viewInputSource(fd, action, actionName, prior, value)
		if !known {
			c.rulef("page-action-steps", "%s: input %s value %s is not a resolvable view source", where, id, value)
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
	targetReturns := viewParamList(targetDoc, "returns")
	for _, rawOut := range asList(step.Raw["output"]) {
		out, _ := asMap(rawOut)
		id := stringValue(out["id"])
		ret := viewFieldByName(targetReturns, id)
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

// viewInputSource 统一解析 step.input.value 的来源类型与 nullable。
func (c *Checker) viewInputSource(fd *viewContainerDoc, action map[string]any, actionName string, prior []*viewStep, value string) (string, bool, bool) {
	if strings.HasPrefix(value, "params.") {
		path := strings.TrimPrefix(value, "params.")
		root, rest := path, ""
		if i := strings.IndexAny(path, ".["); i >= 0 {
			root = path[:i]
			if path[i] == '.' {
				rest = path[i+1:]
			} else {
				rest = path[i:]
			}
		}
		src := viewFieldByName(viewParamList(action, "params"), root)
		if src == nil {
			return "", false, false
		}
		typ := stringValue(src["type"])
		if rest != "" {
			resolved, ok := c.viewStepPathType(typ, rest)
			if !ok {
				return "", false, false
			}
			typ = resolved
		}
		return typ, boolValue(src["nullable"]), true
	}
	if strings.HasPrefix(value, "view.") {
		return c.viewViewInputSource(fd, action, actionName, prior, value)
	}
	return "", false, false
}

// viewStepPathType 解析页面 step.input 的嵌套字段路径。
// 与 flow 路径不同，页面列表字段可以直接用 items.id 投影到元素字段（无需显式索引），
// 也允许 schema pattern 约束的 items[0].id 下标写法。
func (c *Checker) viewStepPathType(rootType, path string) (string, bool) {
	current := strings.TrimSpace(rootType)
	for _, raw := range strings.Split(path, ".") {
		if raw == "" {
			return "", false
		}
		segment := raw
		brackets := ""
		if i := strings.IndexByte(raw, '['); i >= 0 {
			if !strings.HasSuffix(raw, "]") {
				return "", false
			}
			segment, brackets = raw[:i], raw[i:]
			if segment == "" {
				inner, ok := viewListElement(current)
				if !ok {
					return "", false
				}
				current = inner
				continue
			}
		}
		current = strings.TrimPrefix(strings.TrimSpace(current), "*")
		if inner, isList := viewListElement(current); isList {
			current = inner
		}
		current = strings.TrimPrefix(strings.TrimSpace(current), "*")
		next, ok := c.resolveTypeField(current, segment)
		if !ok {
			return "", false
		}
		current = next
		if brackets != "" {
			inner, ok := viewListElement(current)
			if !ok {
				return "", false
			}
			current = inner
		}
	}
	return current, true
}

func viewListElement(typ string) (string, bool) {
	typ = strings.TrimPrefix(strings.TrimSpace(typ), "*")
	typ = normalizeContractType(typ)
	if strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
		return strings.TrimSpace(typ[len("List<") : len(typ)-1]), true
	}
	return "", false
}

// viewStepInputsCoveredByCall 标记其 input.value 已由具体调用类型检查覆盖的步骤。
// operations/actions 与 views 的 *_in 分支会按目标签名逐项校验并报告来源错误。
func viewStepInputsCoveredByCall(step *viewStep) bool {
	switch step.Kind {
	case "operations", "actions":
		return true
	case "views":
		if step.Views != nil {
			switch step.Views.Kind {
			case "page_in", "iframe_in", "popup_in":
				return true
			}
		}
	}
	return false
}

// checkViewStepInputRefs 校验 when/providers/broadcasts 与非 *_in views 步骤的 input.value。
// 这些步骤没有目标签名可比对，但仍必须落在当前动作 params 或前序 step 输出上。
func (c *Checker) checkViewStepInputRefs(fd *viewContainerDoc, action map[string]any, actionName string, step *viewStep, prior []*viewStep, where string) {
	actionParams := viewParamList(action, "params")
	for _, raw := range asList(step.Raw["input"]) {
		in, _ := asMap(raw)
		id := stringValue(in["id"])
		value := stringValue(in["value"])
		if value == "" {
			continue
		}
		if strings.HasPrefix(value, "params.") {
			root := strings.TrimPrefix(value, "params.")
			if i := strings.IndexAny(root, ".["); i >= 0 {
				root = root[:i]
			}
			if viewFieldByName(actionParams, root) == nil {
				c.rulef("page-action-steps", "%s: input %s references unknown action param %s", where, id, root)
				continue
			}
			if _, _, ok := c.viewInputSource(fd, action, actionName, prior, value); !ok {
				c.rulef("page-action-steps", "%s: input %s value %s is not a resolvable view source", where, id, value)
			}
			continue
		}
		if strings.HasPrefix(value, "view.") {
			if _, _, ok := c.viewInputSource(fd, action, actionName, prior, value); !ok {
				c.rulef("page-action-steps", "%s: input %s value %s is not a resolvable view source", where, id, value)
			}
		}
	}
}

// viewActionCallReachable 判断 from 是否能沿 kind=actions 调用链到达 target。
func (c *Checker) viewActionCallReachable(from, target string, seen map[string]bool) bool {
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
	page := c.loadViewDocs()[from[:idx]]
	action := c.viewAction(page, from)
	if action == nil {
		return false
	}
	for _, rawStep := range asList(action["steps"]) {
		s := parseViewStep(rawStep)
		if s == nil || s.Kind != "actions" || s.Action == "" {
			continue
		}
		if c.viewActionCallReachable(s.Action, target, seen) {
			return true
		}
	}
	return false
}

func (c *Checker) checkViewView(fd *viewContainerDoc, action map[string]any, actionName, where string, step *viewStep, prior []*viewStep) {
	if step.Views == nil {
		c.rulef("page-action-effects", "%s: views step requires views", where)
		return
	}
	v := step.Views
	inKinds := map[string]string{"page_in": "pages", "iframe_in": "iframes", "popup_in": "popups"}
	outKinds := map[string]string{"page_out": "pages", "iframe_out": "iframes", "popup_out": "popups"}
	if family, ok := inKinds[v.Kind]; ok {
		target := c.loadViewDocs()[v.Target]
		if target == nil || target.Family != family {
			c.rulef("page-action-effects", "%s: %s target %s must be an existing %s contract", where, v.Kind, v.Target, family)
			return
		}
		if target.OwnerClient != fd.OwnerClient {
			c.rulef("page-action-effects", "%s: %s target %s belongs to another client", where, v.Kind, v.Target)
		}
		if params, ok := c.checkViewTargetSignature(where, target, step.InputIDs, "params"); ok {
			c.checkViewViewInputs(fd, action, actionName, prior, where, target, params, step)
		}
	} else if family, ok := outKinds[v.Kind]; ok {
		target := c.loadViewDocs()[v.Target]
		if target == nil || target.Family != family {
			c.rulef("page-action-effects", "%s: %s target %s must be an existing %s contract", where, v.Kind, v.Target, family)
			return
		}
		if v.Target != fd.ID {
			c.rulef("page-action-effects", "%s: %s must target the current container %s, got %s", where, v.Kind, fd.ID, v.Target)
		}
		if returns, ok := c.checkViewTargetSignature(where, target, step.OutputIDs, "returns"); ok {
			c.checkViewViewOutputs(where, target, returns, step)
			c.checkViewOutStepSources(fd, action, actionName, prior, where, step)
		}
	} else if v.Kind == "disable" || v.Kind == "visible" || v.Kind == "refresh" || v.Kind == "focus" || v.Kind == "animation" {
		widgetPath := strings.TrimPrefix(v.Target, fd.ID+".")
		w := fd.WidgetByPath[widgetPath]
		if w == nil {
			c.rulef("page-action-effects", "%s: %s target %s must be a widget path in %s", where, v.Kind, v.Target, fd.ID)
			return
		}
		if field, ref := viewWidgetEffectRef(w, v.Kind); field != "" && ref == "" {
			c.rulef("page-action-effects", "%s: %s target %s must declare %s", where, v.Kind, v.Target, field)
		}
	} else {
		c.rulef("page-action-steps", "%s: unknown views.kind %q", where, v.Kind)
	}
}

func viewWidgetEffectRef(w *viewWidgetInfo, kind string) (field, ref string) {
	if w == nil {
		return "", ""
	}
	switch kind {
	case "disable":
		return "disabled", w.Disabled
	case "visible":
		return "visible", w.Visible
	case "refresh":
		return "on_refreshed", w.OnRefreshed
	case "focus":
		return "on_focused", w.OnFocused
	default:
		return "", ""
	}
}

// checkViewWidgetEffectTargets 对 widget 效果字段做反向对账：disabled / visible /
// on_refreshed / on_focused 若被声明，必须至少有一个对应的
// views.kind=disable / visible / refresh / focus 指向同一 widget。
func (c *Checker) checkViewWidgetEffectTargets(fd *viewContainerDoc) {
	referenced := map[string]map[string]bool{"disable": {}, "visible": {}, "refresh": {}, "focus": {}}
	for _, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		for _, rawStep := range asList(action["steps"]) {
			step := parseViewStep(rawStep)
			if step == nil || step.Kind != "views" || step.Views == nil {
				continue
			}
			kind := step.Views.Kind
			if _, ok := referenced[kind]; !ok {
				continue
			}
			widgetPath := strings.TrimPrefix(step.Views.Target, fd.ID+".")
			if fd.WidgetByPath[widgetPath] != nil {
				referenced[kind][widgetPath] = true
			}
		}
	}
	for _, w := range fd.Widgets {
		if w.Disabled != "" && !referenced["disable"][w.Path] {
			c.rulef("page-widget-binding", "%s: widget %s declares disabled without a views.kind=disable target", fd.Rel, w.Path)
		}
		if w.Visible != "" && !referenced["visible"][w.Path] {
			c.rulef("page-widget-binding", "%s: widget %s declares visible without a views.kind=visible target", fd.Rel, w.Path)
		}
		if w.OnRefreshed != "" && !referenced["refresh"][w.Path] {
			c.rulef("page-widget-binding", "%s: widget %s declares on_refreshed without a views.kind=refresh target", fd.Rel, w.Path)
		}
		if w.OnFocused != "" && !referenced["focus"][w.Path] {
			c.rulef("page-widget-binding", "%s: widget %s declares on_focused without a views.kind=focus target", fd.Rel, w.Path)
		}
	}
}

func (c *Checker) checkViewTargetSignature(where string, target *viewContainerDoc, ids []string, direction string) ([]any, bool) {
	sigs := asMapValue(target.Info[direction])
	if len(sigs) == 0 {
		if direction == "params" && len(ids) > 0 {
			c.rulef("page-action-effects", "%s: target %s declares no params signature", where, target.ID)
		}
		if direction == "returns" && len(ids) > 0 {
			c.rulef("page-returns", "%s: target %s declares no returns signature", where, target.ID)
		}
		return nil, len(ids) == 0
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	matches := 0
	var matched []any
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
			matched = asList(raw)
		}
	}
	if matches != 1 {
		c.rulef("page-action-effects", "%s: inputs/outputs [%s] must select exactly one %s signature of %s", where, strings.Join(ids, ", "), direction, target.ID)
		return nil, false
	}
	return matched, true
}

// checkViewViewInputs 在命中目标 params 签名后，校验必填参数覆盖及每个输入的来源类型。
func (c *Checker) checkViewViewInputs(fd *viewContainerDoc, action map[string]any, actionName string, prior []*viewStep, where string, target *viewContainerDoc, params []any, step *viewStep) {
	declared := map[string]map[string]any{}
	for _, raw := range params {
		param, _ := asMap(raw)
		if id := stringValue(param["id"]); id != "" {
			declared[id] = param
		}
	}
	inputs := map[string]map[string]any{}
	for _, raw := range asList(step.Raw["input"]) {
		in, _ := asMap(raw)
		if id := stringValue(in["id"]); id != "" {
			inputs[id] = in
		}
	}
	for id, param := range declared {
		if boolValue(param["required"]) && inputs[id] == nil {
			c.rulef("page-action-effects", "%s: missing required input %s for %s", where, id, target.ID)
		}
	}
	for _, id := range step.InputIDs {
		in := inputs[id]
		param := declared[id]
		if in == nil || param == nil {
			continue
		}
		srcType, _, known := c.viewInputSource(fd, action, actionName, prior, stringValue(in["value"]))
		if !known {
			c.rulef("page-action-effects", "%s: input %s value %s is not a resolvable view source", where, id, stringValue(in["value"]))
			continue
		}
		dstType := stringValue(param["type"])
		if srcType != "" && dstType != "" && srcType != dstType && !c.pageTypeCompatible(srcType, dstType) {
			c.rulef("page-action-effects", "%s: input %s type %s does not match %s param type %s", where, id, srcType, target.ID, dstType)
		}
	}
}

// checkViewViewOutputs 校验 page_out/popup_out 的输出覆盖目标 returns 必填项且类型兼容。
func (c *Checker) checkViewViewOutputs(where string, target *viewContainerDoc, returns []any, step *viewStep) {
	declared := map[string]map[string]any{}
	for _, raw := range returns {
		ret, _ := asMap(raw)
		if id := stringValue(ret["id"]); id != "" {
			declared[id] = ret
		}
	}
	outputs := map[string]map[string]any{}
	for _, out := range step.Outputs {
		if id := stringValue(out["id"]); id != "" {
			outputs[id] = out
		}
	}
	for id, ret := range declared {
		if boolValue(ret["required"]) && outputs[id] == nil {
			c.rulef("page-returns", "%s: missing required output %s for %s", where, id, target.ID)
		}
	}
	for _, out := range step.Outputs {
		id := stringValue(out["id"])
		ret := declared[id]
		if ret == nil {
			continue
		}
		outType := stringValue(out["type"])
		retType := stringValue(ret["type"])
		if outType != "" && retType != "" && outType != retType && !c.pageTypeCompatible(outType, retType) {
			c.rulef("page-returns", "%s: output %s type %s does not match %s return type %s", where, id, outType, target.ID, retType)
		}
	}
}

// checkViewOutStepSources 校验 *_out 步骤的 output 有同名 input 承载真实数据：
// 每个 output 必须由同名 input 提供值、类型兼容且不得把可空来源收窄为非空；
// input 也不得凭空多出没有对应 output 的参数层。
func (c *Checker) checkViewOutStepSources(fd *viewContainerDoc, action map[string]any, actionName string, prior []*viewStep, where string, step *viewStep) {
	if step.Views == nil {
		return
	}
	inputs := map[string]map[string]any{}
	for _, raw := range asList(step.Raw["input"]) {
		in, _ := asMap(raw)
		if id := stringValue(in["id"]); id != "" {
			inputs[id] = in
		}
	}
	outputs := map[string]map[string]any{}
	for _, raw := range step.Outputs {
		out, _ := asMap(raw)
		if id := stringValue(out["id"]); id != "" {
			outputs[id] = out
		}
	}
	for _, id := range sortedKeysOf(outputs) {
		out := outputs[id]
		in := inputs[id]
		if in == nil {
			c.rulef("page-returns", "%s: %s output %s must have a same-id step input carrying the return value", where, step.Views.Kind, id)
			continue
		}
		srcType, srcNullable, known := c.viewInputSource(fd, action, actionName, prior, stringValue(in["value"]))
		if !known {
			continue // 悬空来源由 page-action-steps 报出
		}
		if outType := stringValue(out["type"]); outType != "" && srcType != "" && outType != srcType && !c.pageTypeCompatible(outType, srcType) {
			c.rulef("page-returns", "%s: %s output %s type %s does not match input %s source type %s", where, step.Views.Kind, id, outType, id, srcType)
		}
		if srcNullable && !boolValue(out["nullable"]) {
			c.rulef("page-returns", "%s: %s output %s is not nullable but input %s source is nullable", where, step.Views.Kind, id, id)
		}
	}
	for _, id := range sortedKeysOf(inputs) {
		if outputs[id] == nil {
			c.rulef("page-returns", "%s: %s input %s has no matching output in the return signature", where, step.Views.Kind, id)
		}
	}
}

func (c *Checker) checkViewAsync(where string, step *viewStep, index map[string]int) {
	if step.HasAsync && !step.AsyncWait && step.AsyncGoto == "" {
		c.rulef("page-action-steps", "%s: async.goto is required when async.wait=false", where)
	}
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

func viewStepAsyncDetached(step *viewStep) bool {
	return step != nil && step.HasAsync && step.AsyncOpen && !step.AsyncWait
}

// viewStepSyncTargets 返回不经过异步完成边就能继续的控制流目标。
func viewStepSyncTargets(step *viewStep) []string {
	if step == nil {
		return nil
	}
	targets := []string{step.Goto}
	if step.Kind == "when" {
		for _, raw := range step.When {
			targets = append(targets, stringValue(raw["goto"]))
		}
	}
	return targets
}

// viewStepAllTargets 返回步骤的全部控制流目标（异步完成边仅 open=true 时成立）。
func viewStepAllTargets(step *viewStep) []string {
	targets := viewStepSyncTargets(step)
	if step != nil && step.HasAsync && step.AsyncOpen && step.AsyncGoto != "" {
		targets = append(targets, step.AsyncGoto)
	}
	return targets
}

// checkViewAsyncDataflow 约束 wait=false 的异步输出只能在 async.goto 的完成分支上消费。
// wait=true 表示同步流程已经等待异步返回，后续步骤可以直接读取该 step 输出。
func (c *Checker) checkViewAsyncDataflow(where, rule string, steps []*viewStep, index map[string]int, returns []map[string]any, refStep func(string) (string, bool)) {
	adj := map[string][]string{}
	for _, step := range steps {
		for _, target := range viewStepAllTargets(step) {
			if target == "" || target == "$end" {
				continue
			}
			if _, ok := index[target]; ok {
				adj[step.ID] = append(adj[step.ID], target)
			}
		}
	}
	for _, producer := range steps {
		if !viewStepAsyncDetached(producer) {
			continue
		}
		unsafe := map[string]bool{}
		queue := []string{}
		for _, target := range viewStepSyncTargets(producer) {
			if target == "" || target == "$end" || unsafe[target] {
				continue
			}
			if _, ok := index[target]; !ok {
				continue
			}
			unsafe[target] = true
			queue = append(queue, target)
		}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, next := range adj[cur] {
				if !unsafe[next] {
					unsafe[next] = true
					queue = append(queue, next)
				}
			}
		}
		for _, consumer := range steps {
			if !unsafe[consumer.ID] {
				continue
			}
			for _, rawInput := range asList(consumer.Raw["input"]) {
				input, _ := asMap(rawInput)
				ref, ok := refStep(stringValue(input["value"]))
				if !ok || ref != producer.ID {
					continue
				}
				c.emitAsyncRule(rule, "%s: step %s input %s reads output of async step %s while async.wait=false on the sync path; set async.wait=true or consume it only after async.goto", where, consumer.ID, stringValue(input["id"]), producer.ID)
			}
		}
		for _, ret := range returns {
			ref, ok := refStep(stringValue(ret["value"]))
			if !ok || ref != producer.ID {
				continue
			}
			c.emitAsyncRule(rule, "%s: return %s reads output of async step %s while async.wait=false; set async.wait=true or await it before returning", where, stringValue(ret["id"]), producer.ID)
		}
	}
}

func (c *Checker) checkViewStepGoto(where string, step *viewStep, index map[string]int) {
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

func (c *Checker) checkViewStepReachability(where string, steps []*viewStep, index map[string]int) {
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
