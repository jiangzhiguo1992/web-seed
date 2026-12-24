// feature_steps.go 校验容器 action 的步骤级编排：operation/action 调用、view 效果、when/goto/async 与可达性。

package check

import (
	"strings"
)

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
