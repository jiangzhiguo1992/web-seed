// flow_ops.go 校验 flow operation 之间的调用、协议数据流与错误/规则闭包。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// rawFlowOp 是后置校验使用的 flow operation 快照。
type rawFlowOp struct {
	ID             string
	Params         map[string]string
	ParamRequired  map[string]bool
	ParamNullable  map[string]bool
	Returns        map[string]string
	ReturnNullable map[string]bool
	Steps          []flowStep
	ErrorSteps     map[string]map[string]bool
}

// rawFlowOps 读取全部 flow operation；结构错误由主流程校验，这里只建索引。
func (c *Checker) rawFlowOps() map[string]*rawFlowOp {
	if c.rawFlowOpsCache != nil {
		return c.rawFlowOpsCache
	}
	out := map[string]*rawFlowOp{}
	schema, err := c.loadSchemaByType("view.flows")
	if err != nil {
		return out
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		flowID, _ := doc["id"].(string)
		if flowID == "" {
			continue
		}
		for _, raw := range asList(doc["operations"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id == "" {
				continue
			}
			op := &rawFlowOp{
				ID:             flowID + ".operations." + id,
				Params:         map[string]string{},
				ParamRequired:  map[string]bool{},
				ParamNullable:  map[string]bool{},
				Returns:        map[string]string{},
				ReturnNullable: map[string]bool{},
				ErrorSteps:     map[string]map[string]bool{},
			}
			for _, rawParam := range asList(item["params"]) {
				param, _ := asMap(rawParam)
				name := stringValue(param["id"])
				if name == "" {
					continue
				}
				op.Params[name] = stringValue(param["type"])
				_, hasDefault := param["default"]
				op.ParamRequired[name] = !hasDefault
				op.ParamNullable[name] = boolValue(param["nullable"])
			}
			for _, rawReturn := range asList(item["returns"]) {
				ret, _ := asMap(rawReturn)
				name := stringValue(ret["id"])
				if name == "" || name == "err" {
					continue
				}
				op.Returns[name] = stringValue(ret["type"])
				op.ReturnNullable[name] = boolValue(ret["nullable"])
			}
			for _, rawStep := range asList(item["steps"]) {
				stepDoc, _ := asMap(rawStep)
				stepID := stringValue(stepDoc["id"])
				if stepID == "" {
					continue
				}
				step := flowStep{
					ID:        stepID,
					Kind:      stringValue(stepDoc["kind"]),
					Operation: stringValue(stepDoc["operation"]),
					Protocol:  stringValue(stepDoc["protocol"]),
				}
				for _, rawIn := range asList(stepDoc["input"]) {
					in, _ := asMap(rawIn)
					if name := stringValue(in["id"]); name != "" {
						step.Input = append(step.Input, flowStepInput{ID: name, Value: stringValue(in["value"])})
					}
				}
				for _, rawOut := range asList(stepDoc["output"]) {
					out, _ := asMap(rawOut)
					if name := stringValue(out["id"]); name != "" {
						step.Output = append(step.Output, flowStepOutput{ID: name, Type: stringValue(out["type"]), Nullable: boolValue(out["nullable"])})
					}
				}
				for _, rawErr := range asList(stepDoc["errors"]) {
					e, _ := asMap(rawErr)
					code := stringValue(e["error"])
					if code == "" {
						continue
					}
					step.Errors = append(step.Errors, flowStepError{Code: code, Sources: sourceList(e["sources"])})
					if op.ErrorSteps[code] == nil {
						op.ErrorSteps[code] = map[string]bool{}
					}
					op.ErrorSteps[code][op.ID+".steps."+stepID] = true
				}
				step.Rules = append(step.Rules, stringList(stepDoc["rules"])...)
				op.Steps = append(op.Steps, step)
			}
			out[op.ID] = op
		}
	}
	c.rawFlowOpsCache = out
	return out
}

// checkFlowOperationCalls 校验 operation 调用链、协议数据流与错误/规则闭包。
func (c *Checker) checkFlowOperationCalls() {
	ops := c.rawFlowOps()
	c.checkOperationCycles(ops)
	for _, opID := range sortedKeysOf(ops) {
		op := ops[opID]
		for _, step := range op.Steps {
			where := fmt.Sprintf("%s.steps.%s", op.ID, step.ID)
			switch step.Kind {
			case "backend":
				c.checkBackendProtocolStep(where, step)
			case "frontend":
				if step.Operation != "" {
					c.checkFrontendOperationStep(where, op, step, ops)
				}
			}
		}
		c.checkOperationErrorCoverage(op, ops, map[string]bool{})
	}
}

// checkOperationCycles 用三色 DFS 检测 operation 调用环；调用图按字典序稳定遍历。
func (c *Checker) checkOperationCycles(ops map[string]*rawFlowOp) {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	reported := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		op := ops[id]
		if op == nil {
			return
		}
		color[id] = gray
		for _, step := range op.Steps {
			if step.Kind != "frontend" || step.Operation == "" {
				continue
			}
			target := step.Operation
			switch color[target] {
			case gray:
				key := id + "\x00" + target
				if !reported[key] {
					reported[key] = true
					c.rulef("flow-step-operation", "%s: operation call cycle through %s", op.ID, target)
				}
			case white:
				visit(target)
			}
		}
		color[id] = black
	}
	for _, id := range sortedKeysOf(ops) {
		if color[id] == white {
			visit(id)
		}
	}
}

// checkBackendProtocolStep 校验 backend step 的协议参数/返回与响应码来源。
func (c *Checker) checkBackendProtocolStep(where string, step flowStep) {
	info, ok := c.httpOps[step.Protocol]
	if !ok {
		return
	}
	// input 必须覆盖协议真正映射且标为必填的 path/query/header/body 输入；
	// service 侧的必填参数仍由 checkFlowStepIO 校验。
	declared := map[string]bool{}
	for _, input := range step.Input {
		declared[input.ID] = true
	}
	queryNames := map[string]bool{}
	for wireName := range info.Query {
		queryNames[contractspec.LowerCamel(wireName)] = true
	}
	// 归一化成功的协议由 RequiredInputs 统一生成必填要求；归一化失败时
	// ExposedInputs/RequiredInputs 不会被构建，http-shape 已报告源文档错误，不再补报级联的必填缺失。
	if info.ExposedInputs != nil {
		for _, name := range c.missingRequiredProtocolInputs(info, declared) {
			c.rulef("flow-step-protocol", "%s: missing required protocol input %s", where, name)
		}
	}
	for name := range declared {
		if isPlugAuthInjectedParam(name) {
			continue
		}
		if info.ExposedInputs != nil {
			if !info.ExposedInputs[name] {
				c.rulef("flow-step-protocol", "%s: input %s is not exposed by protocol %s", where, name, step.Protocol)
			}
			continue
		}
		if !queryNames[name] && !c.isServiceInputName(info.Service, name) {
			c.rulef("flow-step-protocol", "%s: input %s is not exposed by protocol %s", where, name, step.Protocol)
		}
	}
	for _, output := range step.Output {
		if !c.isServiceReturnName(info.Service, output.ID) {
			c.rulef("flow-step-protocol", "%s: output %s is not exposed by protocol %s", where, output.ID, step.Protocol)
		}
	}
	// 每个 protocol 响应的错误必须被本步声明，且 source 精确到响应码。
	for status, codes := range info.StatusErrors {
		for code := range codes {
			source := step.Protocol + ".response." + strconv.Itoa(status)
			found := false
			for _, entry := range step.Errors {
				if entry.Code != code {
					continue
				}
				for _, candidate := range entry.Sources {
					if candidate == source {
						found = true
					}
				}
			}
			if !found {
				c.rulef("flow-step-errors", "%s: missing error %s from %s", where, code, source)
			}
		}
	}
}

// missingRequiredProtocolInputs 计算协议必填输入中尚未被 flow step input 覆盖的名字。
// Field 型要求必须显式提供该字段；顶层对象参数可由同名顶层 input 或全部必填字段覆盖；
// 若对象没有必填字段，则至少要提供任一直接字段，否则 body 对象无法被构造。
func (c *Checker) missingRequiredProtocolInputs(info httpOpInfo, declared map[string]bool) []string {
	seen := map[string]bool{}
	var missing []string
	add := func(name string) {
		if name == "" || declared[name] || seen[name] {
			return
		}
		seen[name] = true
		missing = append(missing, name)
	}
	for _, req := range info.RequiredInputs {
		if req.Field != "" {
			add(req.Field)
			continue
		}
		for _, name := range c.missingRequiredParamInputs(info.Service, req.Param, declared) {
			add(name)
		}
	}
	sort.Strings(missing)
	return missing
}

func (c *Checker) isServiceInputName(service, name string) bool {
	for paramName := range c.serviceParamDecls[service] {
		if contractspec.LowerCamel(paramName) == name {
			return true
		}
	}
	for _, typ := range c.serviceParamDecls[service] {
		def := c.methodTypeDefs[strings.TrimPrefix(normalizeContractType(typ), "*")]
		if def == nil {
			continue
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			if contractspec.LowerCamel(stringValue(prop["id"])) == name {
				return true
			}
		}
	}
	return false
}

func (c *Checker) isServiceReturnName(service, name string) bool {
	if c.methodReturns[service] == nil {
		return false
	}
	_, ok := c.methodReturns[service][name]
	return ok
}

// checkFrontendOperationStep 校验调用其他 flow operation 的 input/output/errors/rules。
func (c *Checker) checkFrontendOperationStep(where string, op *rawFlowOp, step flowStep, ops map[string]*rawFlowOp) {
	callee, ok := ops[step.Operation]
	if !ok {
		c.rulef("flow-step-operation", "%s: unknown operation %s", where, step.Operation)
		return
	}
	for _, input := range step.Input {
		paramType, ok := callee.Params[input.ID]
		if !ok {
			c.rulef("flow-step-operation", "%s: input %s is not a parameter of %s", where, input.ID, callee.ID)
			continue
		}
		if sourceType := c.flowStepSourceType(op, input.Value); sourceType != "" && paramType != "" && !c.pageTypeCompatible(sourceType, paramType) {
			c.rulef("flow-step-operation", "%s: input %s type %s does not match %s param type %s", where, input.ID, sourceType, callee.ID, paramType)
		}
	}
	for name, required := range callee.ParamRequired {
		if !required || isPlugAuthInjectedParam(name) {
			continue
		}
		found := false
		for _, input := range step.Input {
			if input.ID == name {
				found = true
			}
		}
		if !found {
			c.rulef("flow-step-operation", "%s: missing required input %s", where, name)
		}
	}
	for _, output := range step.Output {
		retType, ok := callee.Returns[output.ID]
		if !ok {
			c.rulef("flow-step-operation", "%s: output %s is not a return of %s", where, output.ID, callee.ID)
			continue
		}
		if output.Type != "" && retType != "" && !c.pageTypeCompatible(output.Type, retType) {
			c.rulef("flow-step-operation", "%s: output %s type %s does not match return type %s", where, output.ID, output.Type, retType)
		}
		if callee.ReturnNullable[output.ID] && !output.Nullable {
			c.rulef("flow-step-operation", "%s: output %s is not nullable but return is nullable", where, output.ID)
		}
	}
	// 每条声明的错误要么来自 callee，要么有 self 本地来源；不得凭空声明。
	for _, entry := range step.Errors {
		if _, ok := callee.ErrorSteps[entry.Code]; ok {
			continue
		}
		local := false
		for _, source := range entry.Sources {
			if source == "self" {
				local = true
			}
		}
		if !local {
			c.rulef("flow-step-operation", "%s: error %s is not produced by %s and has no self source", where, entry.Code, callee.ID)
		}
	}
	// 被调用 operation 的全部 errors 必须带入，sources 具体到 callee step。
	for code, steps := range callee.ErrorSteps {
		found := false
		for _, entry := range step.Errors {
			if entry.Code != code {
				continue
			}
			found = true
			for _, candidate := range entry.Sources {
				if candidate == "self" || strings.HasPrefix(candidate, callee.ID+".steps.") && steps[candidate] {
					continue
				}
				if !steps[candidate] {
					c.rulef("flow-step-operation", "%s: error %s source %s does not produce the error in %s", where, code, candidate, callee.ID)
				}
			}
			for source := range steps {
				ok := false
				for _, candidate := range entry.Sources {
					if candidate == source {
						ok = true
					}
				}
				if !ok {
					c.rulef("flow-step-operation", "%s: error %s source list must include %s", where, code, source)
				}
			}
		}
		if !found {
			c.rulef("flow-step-operation", "%s: missing error %s from %s", where, code, callee.ID)
		}
	}

}

// flowStepSourceType 解析 flow step input 的来源类型。
func (c *Checker) flowStepSourceType(op *rawFlowOp, value string) string {
	switch {
	case strings.HasPrefix(value, "params."):
		return op.Params[strings.Split(strings.TrimPrefix(value, "params."), ".")[0]]
	case strings.HasPrefix(value, "view.flows."):
		idx := strings.Index(value, ".output.")
		if idx < 0 {
			return ""
		}
		flowID, operation, stepID, ok := contractid.SplitFlowStepID(value[:idx])
		if !ok || flowID+".operations."+operation != op.ID {
			return ""
		}
		rest := value[idx+len(".output."):]
		outID := rest
		if idx := strings.IndexAny(outID, ".["); idx >= 0 {
			outID = outID[:idx]
		}
		for _, step := range op.Steps {
			if step.ID != stepID {
				continue
			}
			for _, out := range step.Output {
				if out.ID == outID {
					return out.Type
				}
			}
		}
	case strings.HasPrefix(value, "biz.services."):
		ref, ok := parseFlowStepValue(value)
		if !ok {
			return ""
		}
		rt, ok := c.serviceStepReturns[ref.service+".steps."+ref.step][ref.out]
		if ok {
			return rt.typ
		}
	}
	return ""
}

func (c *Checker) cachedOperationErrorClosure(op *rawFlowOp, ops map[string]*rawFlowOp) map[string]bool {
	if c.operationClosureCache == nil {
		c.operationClosureCache = map[string]map[string]bool{}
	}
	if v, ok := c.operationClosureCache[op.ID]; ok {
		return v
	}
	v := c.operationErrorClosure(op, ops, map[string]bool{})
	c.operationClosureCache[op.ID] = v
	return v
}

func (c *Checker) cachedOperationErrorSources(op *rawFlowOp, ops map[string]*rawFlowOp) map[string]map[string]bool {
	if c.operationSourcesCache == nil {
		c.operationSourcesCache = map[string]map[string]map[string]bool{}
	}
	if v, ok := c.operationSourcesCache[op.ID]; ok {
		return v
	}
	v := c.operationErrorSources(op, ops, map[string]bool{})
	c.operationSourcesCache[op.ID] = v
	return v
}

// operationErrorSources 返回 operation error closure 内每个错误对应的 flow step 来源集合。
func (c *Checker) operationErrorSources(op *rawFlowOp, ops map[string]*rawFlowOp, stack map[string]bool) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	if stack[op.ID] {
		return out
	}
	stack[op.ID] = true
	defer delete(stack, op.ID)
	for _, step := range op.Steps {
		for _, entry := range step.Errors {
			if entry.Code == "" {
				continue
			}
			if out[entry.Code] == nil {
				out[entry.Code] = map[string]bool{}
			}
			out[entry.Code][op.ID+".steps."+step.ID] = true
		}
	}
	for _, step := range op.Steps {
		if step.Kind != "frontend" || step.Operation == "" {
			continue
		}
		if callee := ops[step.Operation]; callee != nil {
			for code, sources := range c.operationErrorSources(callee, ops, stack) {
				if out[code] == nil {
					out[code] = map[string]bool{}
				}
				for source := range sources {
					out[code][source] = true
				}
			}
		}
	}
	return out
}

// checkOperationErrorCoverage 校验 operation 的每个错误都出现在某个 step.errors。
func (c *Checker) operationErrorClosure(op *rawFlowOp, ops map[string]*rawFlowOp, stack map[string]bool) map[string]bool {
	closure := map[string]bool{}
	if stack[op.ID] {
		return closure
	}
	stack[op.ID] = true
	defer delete(stack, op.ID)
	for _, step := range op.Steps {
		switch step.Kind {
		case "backend":
			if info, ok := c.httpOps[step.Protocol]; ok {
				for _, codes := range info.StatusErrors {
					for code := range codes {
						closure[code] = true
					}
				}
			}
		case "frontend":
			if step.Operation != "" {
				if callee := ops[step.Operation]; callee != nil {
					for code := range c.operationErrorClosure(callee, ops, stack) {
						closure[code] = true
					}
				}
			}
		}
		for _, entry := range step.Errors {
			if entry.Code != "" {
				closure[entry.Code] = true
			}
		}
	}
	return closure
}

func (c *Checker) checkOperationErrorCoverage(op *rawFlowOp, ops map[string]*rawFlowOp, stack map[string]bool) map[string]bool {
	closure := c.operationErrorClosure(op, ops, stack)
	declared := map[string]bool{}
	for _, step := range op.Steps {
		for _, entry := range step.Errors {
			declared[entry.Code] = true
		}
	}
	var missing []string
	for code := range closure {
		if !declared[code] {
			missing = append(missing, code)
		}
	}
	sort.Strings(missing)
	for _, code := range missing {
		c.rulef("flow-step-errors", "%s: error %s is not declared by any step", op.ID, code)
	}
	return closure
}
