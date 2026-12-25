// view_actions.go 校验容器 action 顶层编排、flow operation 引用、错误映射与 used_by 对账。

package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

func viewActionHasBooleanReturn(action map[string]any, id string) bool {
	for _, ret := range viewParamList(action, "returns") {
		if stringValue(ret["id"]) != id {
			continue
		}
		return normalizeContractType(stringValue(ret["type"])) == "bool" || stringValue(ret["type"]) == "_types.basics.boolean"
	}
	return false
}

func (c *Checker) checkViewActionUsedBy(fd *viewContainerDoc) {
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
	for _, w := range fd.Widgets {
		for _, trigger := range w.Triggers {
			if ref := stringValue(trigger["action"]); strings.HasPrefix(ref, fd.ID+".actions.") {
				add(strings.TrimPrefix(ref, fd.ID+".actions."), fd.ID+"."+w.Path)
			}
		}
		for _, ref := range []string{w.Disabled, w.Visible, w.OnShowed, w.OnHided, w.OnRefreshed, w.OnFocused} {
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
	for _, raw := range asList(fd.Info["topics"]) {
		entry, _ := asMap(raw)
		ref := stringValue(entry["consumer"])
		if strings.HasPrefix(ref, fd.ID+".actions.") {
			add(strings.TrimPrefix(ref, fd.ID+".actions."), stringValue(entry["topic"]))
		}
	}
	var exports []string
	for name, raw := range fd.Actions {
		action, _ := asMap(raw)
		got := map[string]bool{}
		for _, ref := range stringList(action["used_by"]) {
			got[ref] = true
		}
		// expected 由 widget triggers/lifecycle、inits 与 topic 订阅正向构造，
		// 与声明的 used_by 做集合相等对账，天然覆盖缺失与多余两个方向。
		if !sameSet(got, expected[name]) {
			c.rulef("page-widget-binding", "%s: action %s used_by %v must equal trigger/lifecycle/inits/topic refs %v", fd.Rel, name, sortedSetKeys(got), sortedSetKeys(expected[name]))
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

func (c *Checker) viewAction(fd *viewContainerDoc, ref string) map[string]any {
	prefix := fd.ID + ".actions."
	if !strings.HasPrefix(ref, prefix) {
		return nil
	}
	name := strings.TrimPrefix(ref, prefix)
	action, _ := asMap(fd.Actions[name])
	return action
}

func viewParamList(action map[string]any, key string) []map[string]any {
	var out []map[string]any
	for _, raw := range asList(action[key]) {
		if item, _ := asMap(raw); item != nil {
			out = append(out, item)
		}
	}
	return out
}

func viewFieldByName(items []map[string]any, name string) map[string]any {
	for _, item := range items {
		if stringValue(item["id"]) == name {
			return item
		}
	}
	return nil
}

func viewParamRequired(p map[string]any) bool {
	_, hasDefault := p["default"]
	return !hasDefault
}

func (c *Checker) checkViewActions(fd *viewContainerDoc) {
	var flowOps map[string]*rawFlowOp
	for name, rawAction := range fd.Actions {
		action, _ := asMap(rawAction)
		for _, rawParam := range viewParamList(action, "params") {
			param, _ := asMap(rawParam)
			paramID := stringValue(param["id"])
			if def, has := param["default"]; has {
				where := fmt.Sprintf("%s.actions.%s.params.%s", fd.Rel, name, paramID)
				c.checkDefaultNullable(where, def, boolValue(param["nullable"]))
				c.checkDefaultType(where, def, stringValue(param["type"]))
			}
		}
		steps := c.viewStepList(fd, rawAction)
		if len(steps) == 0 {
			c.rulef("page-action-steps", "%s: actions.%s.steps must not be empty", fd.Rel, name)
			continue
		}
		c.checkViewActionReturns(fd, name, action, steps)
		c.checkViewActionOutputConsumption(fd, name, action, steps)
		index := map[string]int{}
		stepByID := map[string]*viewStep{}
		for i, s := range steps {
			// 重复 step id 由 actions.*.steps 的 schema.unique_key 报 schema.unique。
			index[s.ID], stepByID[s.ID] = i, s
		}
		for i, s := range steps {
			where := fmt.Sprintf("%s.actions.%s.steps.%s", fd.Rel, name, s.ID)
			if s.Kind != "operations" && s.Kind != "actions" && s.Kind != "broadcasts" && s.Kind != "providers" && s.Kind != "views" && s.Kind != "when" {
				c.rulef("page-action-steps", "%s: unsupported step kind %q", where, s.Kind)
			}
			if s.Kind != "operations" && s.Kind != "actions" && len(s.Errors) > 0 {
				c.rulef("page-lifecycle", "%s: kind=%s step must not declare errors", where, s.Kind)
			}
			if s.Kind == "operations" {
				if s.Operation == "" {
					c.rulef("page-action-steps", "%s: operations step requires operation", where)
				} else {
					c.checkViewOperationCall(fd, action, name, where, s, steps[:i])
				}
			}
			if s.Kind == "actions" {
				c.checkViewContainerActionCall(fd, action, name, where, s, steps[:i])
			}
			if s.Kind == "broadcasts" && s.Broadcast == "" {
				c.rulef("page-action-steps", "%s: broadcasts step requires broadcast", where)
			}
			if s.Kind == "views" {
				c.checkViewView(fd, action, name, where, s, steps[:i])
			}
			if !viewStepInputsCoveredByCall(s) {
				c.checkViewStepInputRefs(fd, action, name, s, steps[:i], where)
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
				c.checkViewAsync(where, s, index)
			}
			c.checkViewStepGoto(where, s, index)
			for _, rawErr := range s.Errors {
				code := stringValue(rawErr["error"])
				if code == "" {
					c.rulef("page-action-steps", "%s: error is required", where)
					continue
				}
				if key, handled := c.viewRouteCode(code, rawErr); handled {
					c.rulef("page-lifecycle", "%s: error %s (code %s) is handled by view.routes.codes and must not be declared in actions.steps.errors", where, code, key)
					continue
				}
				c.checkViewShow(fd, where, rawErr)
				if !c.viewErrorExists(code) {
					c.rulef("page-action-steps", "%s: unknown error %s", where, code)
				}
				if s.Kind == "operations" || s.Kind == "actions" {
					if c.errorIsBackend(code) {
						c.rulef("error-kind", "%s: backend error %s must not be shown by a page", where, code)
					} else if !c.errorCodeDeclared(code) && !c.errorIsFrontendFull(code) {
						c.rulef("page-lifecycle", "%s: error %s is not declared in plug.errors", where, code)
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
					for _, fd2 := range c.loadViewFlowDocs() {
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
				if _, handled := c.viewRouteCode(code, rawErr); handled {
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
				if _, handled := c.viewRouteCode(code, nil); handled {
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
			target := c.loadViewDocs()[s.Action[:idx]]
			targetDoc := c.viewAction(target, s.Action)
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
						if _, handled := c.viewRouteCode(code, errEntry); handled {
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
		c.checkViewStepReachability(fd.Rel+".actions."+name, steps, index)
		refStep := func(value string) (string, bool) {
			containerID, actionName, stepID, _, _, ok := splitViewStepOutput(value)
			return stepID, ok && containerID == fd.ID && actionName == name
		}
		c.checkViewAsyncDataflow(fd.Rel+".actions."+name, "page-action-steps", steps, index, viewParamList(action, "returns"), refStep)
		_ = action
	}
}

// checkViewActionReturns 校验动作出参 value 指向本动作前序 step 输出，且类型与 nullable 对账。
// 这是 view 反向上游链（step 输出 → action returns → source by_returns）的闭合点。
func (c *Checker) checkViewActionReturns(fd *viewContainerDoc, name string, action map[string]any, steps []*viewStep) {
	for _, ret := range viewParamList(action, "returns") {
		retID := stringValue(ret["id"])
		where := fmt.Sprintf("%s.actions.%s.returns.%s", fd.Rel, name, retID)
		value := stringValue(ret["value"])
		if retID == "" {
			c.rulef("page-returns", "%s: return id is required", where)
			continue
		}
		if value == "" {
			c.rulef("page-returns", "%s: return %s requires value", where, retID)
			continue
		}
		containerID, actionName, _, _, _, ok := splitViewStepOutput(value)
		if !ok || containerID != fd.ID || actionName != name {
			c.rulef("page-returns", "%s: return %s value %s must be a full path to an earlier step output of this action", where, retID, value)
			continue
		}
		srcType, srcNullable, known := c.viewViewInputSource(fd, action, name, steps, value)
		if !known {
			c.rulef("page-returns", "%s: return %s value %s must reference an existing earlier step output", where, retID, value)
			continue
		}
		if declared := stringValue(ret["type"]); declared != "" && srcType != "" && !c.pageTypeCompatible(declared, srcType) {
			c.rulef("page-returns", "%s: return %s type %s does not match value %s type %s", where, retID, declared, value, srcType)
		}
		if srcNullable && !boolValue(ret["nullable"]) {
			c.rulef("page-returns", "%s: return %s is not nullable but step output is nullable on the success path", where, retID)
		}
	}
}

// checkViewActionOutputConsumption 拒绝页面动作里的悬空产出层：
// 除 views.*_out（由 view 返回签名消费）外，每个 step.output 必须被后续 step input
// 或本动作 returns.value 引用；仅声明不消费的输出会形成漂移的数据参数层。
func (c *Checker) checkViewActionOutputConsumption(fd *viewContainerDoc, name string, action map[string]any, steps []*viewStep) {
	returns := viewParamList(action, "returns")
	for i, step := range steps {
		if step.Kind == "views" && step.Views != nil {
			switch step.Views.Kind {
			case "page_out", "iframe_out", "popup_out":
				continue
			}
		}
		for _, rawOut := range asList(step.Raw["output"]) {
			out, _ := asMap(rawOut)
			outID := stringValue(out["id"])
			if outID == "" {
				continue
			}
			full := fd.ID + ".actions." + name + ".steps." + step.ID + ".output." + outID
			consumed := false
			for j := i + 1; j < len(steps) && !consumed; j++ {
				for _, rawIn := range asList(steps[j].Raw["input"]) {
					in, _ := asMap(rawIn)
					if viewValueReferencesPath(stringValue(in["value"]), full) {
						consumed = true
						break
					}
				}
			}
			for _, ret := range returns {
				if viewValueReferencesPath(stringValue(ret["value"]), full) {
					consumed = true
					break
				}
			}
			if !consumed {
				c.rulef("page-action-steps", "%s.actions.%s.steps.%s: output %s is not consumed by any later step input or action return", fd.Rel, name, step.ID, outID)
			}
		}
	}
}

func (c *Checker) viewFlows() map[string]map[string]any {
	if c.viewFlowsCache != nil {
		return c.viewFlowsCache
	}
	schema, err := c.loadSchemaByType("view.flows")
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
	c.viewFlowsCache = out
	return out
}

// viewFlowOwner 返回 flow 的 owner_client；找不到或文件非法时返回空串。
func (c *Checker) viewFlowOwner(flowID string) string {
	for _, flow := range c.loadViewFlowDocs() {
		if flow.ID == flowID {
			return flow.Owner
		}
	}
	return ""
}

// viewRouteCode 判断错误是否由 view.routes.codes 统一处理，返回命中的业务码字符串。
func (c *Checker) viewRouteCode(errorID string, rawErr map[string]any) (string, bool) {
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

// checkViewShow 校验 errors.show 的 {kind,target} 是否指向真实视图/组件。
func (c *Checker) checkViewShow(fd *viewContainerDoc, where string, rawErr map[string]any) {
	show, ok := asMap(rawErr["show"])
	if !ok {
		c.rulef("page-lifecycle", "%s: errors.show must be a {kind,title,target} mapping", where)
		return
	}
	kind := stringValue(show["kind"])
	target := stringValue(show["target"])
	if kind == "" || target == "" || strings.TrimSpace(stringValue(show["title"])) == "" {
		c.rulef("page-lifecycle", "%s: errors.show requires kind, title and target", where)
		return
	}
	docs := c.loadViewDocs()
	switch kind {
	case "page":
		if t := docs[target]; t == nil || t.Family != "pages" {
			c.rulef("page-lifecycle", "%s: show target %s must be an existing view.pages contract", where, target)
		}
	case "iframes":
		if t := docs[target]; t == nil || t.Family != "iframes" {
			c.rulef("page-lifecycle", "%s: show target %s must be an existing view.iframes contract", where, target)
		}
	case "alert":
		if target != "view.popups.common_alert" {
			c.rulef("page-lifecycle", "%s: show kind=alert must target view.popups.common_alert, got %s", where, target)
		}
	case "toast":
		if target != "view.popups.common_toast" {
			c.rulef("page-lifecycle", "%s: show kind=toast must target view.popups.common_toast, got %s", where, target)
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

func (c *Checker) viewErrorExists(id string) bool {
	if c.wireErrSet[id] || c.frontendErrFull[id] || c.backendErrFull[id] {
		return true
	}
	_, _, ok := contractid.SplitError(id)
	return ok && c.errorCodeDeclared(id)
}

func (c *Checker) viewActionByFullID(ref string) map[string]any {
	if idx := strings.LastIndex(ref, ".actions."); idx > 0 {
		if fd := c.loadViewDocs()[ref[:idx]]; fd != nil {
			return c.viewAction(fd, ref)
		}
	}
	return nil
}

func (c *Checker) viewStepByFullID(ref string) *viewStep {
	const marker = ".steps."
	idx := strings.LastIndex(ref, marker)
	if idx < 0 {
		return nil
	}
	actionRef, stepID := ref[:idx], ref[idx+len(marker):]
	action := c.viewActionByFullID(actionRef)
	if action == nil {
		return nil
	}
	for _, raw := range asList(action["steps"]) {
		s := parseViewStep(raw)
		if s != nil && s.ID == stepID {
			return s
		}
	}
	return nil
}

// viewErrorCode 在错误码目录中判断是否存在（用于 page/flow step errors）。
func viewErrorCode(c *Checker, id string) bool {
	if c.errorCodeDeclared(id) || c.frontendErrFull[id] || c.backendErrFull[id] {
		return true
	}
	_, code, ok := contractid.SplitError(id)
	if !ok {
		return false
	}
	return c.backendErrSet[code] || c.wireErrSet[id] || c.frontendErrSet[code]
}
