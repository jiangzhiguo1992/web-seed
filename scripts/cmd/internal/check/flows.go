// flows.go 校验 view.flows：operation 的 params/returns 与规则组装、
// 分层步骤的数据流、页面动作反向认领、规则/错误/页面反向索引。
package check

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

var (
	flowFrontendStepID = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	flowBackendStepID  = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
)

// flowStep 是 operation 内的一个业务步骤。
type flowStep struct {
	ID        string
	Kind      string
	Rules     []string
	Operation string
	Protocol  string
	Input     []flowStepInput
	Output    []flowStepOutput
	Errors    []flowStepError
	Goto      string
}

type flowStepError struct {
	Code    string
	Sources []string
}

type flowStepInput struct {
	ID      string
	Value   string
	Default any
}

type flowStepOutput struct {
	ID       string
	Type     string
	Nullable bool
}

// checkViewFlows 校验流程结构并建立 flow 索引。
// serviceInputFieldNullable 返回 service 入参字段的 nullable；字段不在该 service 时 known=false。
func (c *Checker) serviceInputFieldNullable(serviceID, field string) (bool, bool) {
	if nullable, ok := c.serviceParamNullable[serviceID][field]; ok {
		return nullable, true
	}
	decls := make([]string, 0, len(c.serviceParamDecls[serviceID]))
	for _, typ := range c.serviceParamDecls[serviceID] {
		decls = append(decls, typ)
	}
	sort.Strings(decls)
	for _, typ := range decls {
		def := c.methodTypeDefs[typ]
		if def == nil {
			continue
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			if contractspec.LowerCamel(stringValue(prop["id"])) != field {
				continue
			}
			return boolValue(prop["nullable"]), true
		}
	}
	return false, false
}

func (c *Checker) serviceInputFieldRequired(serviceID, field string) (bool, bool) {
	if c.serviceRequiredParams[serviceID] != nil && c.serviceRequiredParams[serviceID][field] {
		if typ := c.serviceParamDecls[serviceID][field]; typ != "" {
			if class, name, ok := contractspec.SplitTypeRef(typ); ok && class == contractspec.TypeClassCustom {
				if custom, ok := c.valueTypes.CustomTypes[name]; ok {
					if _, hasDefault := custom.Params["default"]; hasDefault {
						return false, true
					}
				}
			}
		}
		return true, true
	}
	if _, ok := c.serviceParamDecls[serviceID][field]; ok {
		return false, true
	}
	decls := make([]string, 0, len(c.serviceParamDecls[serviceID]))
	for _, typ := range c.serviceParamDecls[serviceID] {
		decls = append(decls, typ)
	}
	sort.Strings(decls)
	for _, typ := range decls {
		def := c.methodTypeDefs[typ]
		if def == nil {
			continue
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			if contractspec.LowerCamel(stringValue(prop["id"])) != field {
				continue
			}
			required, _ := prop["required"].(bool)
			return required, true
		}
	}
	return false, false
}

// checkFlowStepIO 校验 step 的输入来源、输出消费与 operation 的最终产出。
func (c *Checker) checkFlowStepIO(where string, operation map[string]any, paramTypes map[string]string, paramRequired map[string]bool, paramNullable map[string]bool, steps []flowStep, closure map[string]bool) {
	stepIndex := map[string]int{}
	stepOutputs := map[string]map[string]string{}
	stepNullable := map[string]map[string]bool{}
	for i, step := range steps {
		stepIndex[step.ID] = i
		stepOutputs[step.ID] = map[string]string{}
		stepNullable[step.ID] = map[string]bool{}
		for _, out := range step.Output {
			stepOutputs[step.ID][out.ID] = out.Type
			stepNullable[step.ID][out.ID] = out.Nullable
		}
	}

	consumedOutputs := map[string]bool{}
	consumedInputs := map[string]bool{}
	errCount := 0
	returns := asList(operation["returns"])
	if len(returns) == 0 {
		c.rulef("flow-step-io", "%s: returns must end with err error", where)
	} else if last, _ := asMap(returns[len(returns)-1]); stringValue(last["id"]) != "err" || stringValue(last["type"]) != "error" || stringValue(last["value"]) != "*" {
		c.rulef("flow-step-io", "%s: returns must end with {id: err, type: error, value: \"*\"}", where)
	}
	for _, raw := range returns {
		o, _ := asMap(raw)
		name := stringValue(o["id"])
		value := stringValue(o["value"])
		typ := stringValue(o["type"])
		if name == "err" {
			errCount++
			if typ != "error" {
				c.rulef("flow-step-io", "%s: returns err type must be error", where)
			}
			if value != "*" {
				c.rulef("flow-step-io", "%s: returns err value must be \"*\"", where)
			}
			continue
		}
		if value == "" {
			c.rulef("flow-step-io", "%s: return %s requires value", where, name)
			continue
		}
		if strings.HasPrefix(value, "params.") {
			root, rest := splitFlowRoot(strings.TrimPrefix(value, "params."))
			rootType, ok := paramTypes[root]
			if !ok {
				c.rulef("flow-step-io", "%s: return %s references unknown param %s", where, name, root)
				continue
			}
			sourceType := rootType
			if rest != "" {
				resolved, err := c.flowPathType(rootType, rest)
				if err != nil {
					c.rulef("flow-step-io", "%s: return %s value %s: %v", where, name, value, err)
					continue
				}
				sourceType = resolved
			}
			if typ != "" && sourceType != "" && !c.pageTypeCompatible(typ, sourceType) {
				c.rulef("flow-step-io", "%s: return %s type %s does not match value %s type %s", where, name, typ, value, sourceType)
			}
			if paramNullable[root] && !boolValue(o["nullable"]) {
				c.rulef("flow-step-io", "%s: return %s is not nullable but value is nullable", where, name)
			}
			continue
		}
		if strings.HasPrefix(value, "view.flows.") {
			ref, ok := parseFlowStepValue(value)
			if !ok || ref.flow != whereFlowID(where) {
				c.rulef("flow-step-io", "%s: return %s value %s must reference this operation's step output", where, name, value)
				continue
			}
			rootType, ok := c.flowRefOutputType(ref, stepOutputs)
			if !ok {
				c.rulef("flow-step-io", "%s: return %s references unknown step output %s", where, name, value)
				continue
			}
			consumedOutputs[ref.step+"."+ref.out] = true
			sourceType := rootType
			if ref.path != "" {
				resolved, err := c.flowPathType(rootType, ref.path)
				if err != nil {
					c.rulef("flow-step-io", "%s: return %s value %s: %v", where, name, value, err)
					continue
				}
				sourceType = resolved
			}
			if typ != "" && sourceType != "" && !c.pageTypeCompatible(typ, sourceType) {
				c.rulef("flow-step-io", "%s: return %s type %s does not match value %s type %s", where, name, typ, value, sourceType)
			}
			if sourceNullable, _ := c.flowRefOutputNullable(ref, stepNullable); sourceNullable && !boolValue(o["nullable"]) {
				c.rulef("flow-step-io", "%s: return %s is not nullable but value is nullable", where, name)
			}
			continue
		}
		ref, ok := parseFlowStepValue(value)
		if !ok {
			c.rulef("flow-step-io", "%s: return %s value %s is not a step/param reference", where, name, value)
			continue
		}
		if ref.service != "" && !closure[ref.service] {
			c.rulef("flow-step-io", "%s: return %s references service %s outside operation closure", where, name, ref.service)
			continue
		}
		rootType, ok := c.flowRefOutputType(ref, stepOutputs)
		if !ok {
			c.rulef("flow-step-io", "%s: return %s references unknown step output %s", where, name, value)
			continue
		}
		if ref.service == "" {
			consumedOutputs[ref.step+"."+ref.out] = true
		}
		sourceType := rootType
		if ref.path != "" {
			resolved, err := c.flowPathType(rootType, ref.path)
			if err != nil {
				c.rulef("flow-step-io", "%s: return %s value %s: %v", where, name, value, err)
				continue
			}
			sourceType = resolved
		}
		if typ != "" && sourceType != "" && !c.pageTypeCompatible(typ, sourceType) {
			c.rulef("flow-step-io", "%s: return %s type %s does not match value %s type %s", where, name, typ, value, sourceType)
		}
		if sourceNullable, _ := c.flowRefOutputNullable(ref, stepNullable); sourceNullable && !boolValue(o["nullable"]) {
			c.rulef("flow-step-io", "%s: return %s is not nullable but value is nullable", where, name)
		}
	}
	if errCount > 1 {
		c.rulef("flow-step-io", "%s: returns err may appear at most once", where)
	}

	for i, step := range steps {
		for _, in := range step.Input {
			var sourceType string
			switch {
			case strings.HasPrefix(in.Value, "params."):
				root, rest := splitFlowRoot(strings.TrimPrefix(in.Value, "params."))
				rootType, ok := paramTypes[root]
				if !ok {
					c.rulef("flow-step-io", "%s.steps.%s: input %s references unknown param %s", where, step.ID, in.ID, root)
					continue
				}
				consumedInputs[root] = true
				sourceType = rootType
				if rest != "" {
					resolved, err := c.flowPathType(rootType, rest)
					if err != nil {
						c.rulef("flow-step-io", "%s.steps.%s: input %s value %s: %v", where, step.ID, in.ID, in.Value, err)
						continue
					}
					sourceType = resolved
				}
			case strings.HasPrefix(in.Value, "view.flows."):
				ref, ok := parseFlowStepValue(in.Value)
				if !ok || ref.flow != whereFlowID(where) {
					c.rulef("flow-step-io", "%s.steps.%s: input %s value %s must reference this operation's earlier step output", where, step.ID, in.ID, in.Value)
					continue
				}
				if stepIndex[ref.step] >= i {
					c.rulef("flow-step-io", "%s.steps.%s: input %s must reference an earlier step", where, step.ID, in.ID)
					continue
				}
				rootType, ok := c.flowRefOutputType(ref, stepOutputs)
				if !ok {
					c.rulef("flow-step-io", "%s.steps.%s: input %s references unknown step output %s", where, step.ID, in.ID, in.Value)
					continue
				}
				consumedOutputs[ref.step+"."+ref.out] = true
				sourceType = rootType
				if ref.path != "" {
					resolved, err := c.flowPathType(rootType, ref.path)
					if err != nil {
						c.rulef("flow-step-io", "%s.steps.%s: input %s value %s: %v", where, step.ID, in.ID, in.Value, err)
						continue
					}
					sourceType = resolved
				}
			case strings.HasPrefix(in.Value, "biz.services."):
				ref, ok := parseFlowStepValue(in.Value)
				if !ok {
					c.rulef("flow-step-io", "%s.steps.%s: input %s value %s is not a service step reference", where, step.ID, in.ID, in.Value)
					continue
				}
				if ref.service != "" && !closure[ref.service] {
					c.rulef("flow-step-io", "%s.steps.%s: input %s references service %s outside operation closure", where, step.ID, in.ID, ref.service)
					continue
				}
				rootType, ok := c.flowRefOutputType(ref, stepOutputs)
				if !ok {
					c.rulef("flow-step-io", "%s.steps.%s: input %s references unknown service step output %s", where, step.ID, in.ID, in.Value)
					continue
				}
				sourceType = rootType
				if ref.path != "" {
					resolved, err := c.flowPathType(rootType, ref.path)
					if err != nil {
						c.rulef("flow-step-io", "%s.steps.%s: input %s value %s: %v", where, step.ID, in.ID, in.Value, err)
						continue
					}
					sourceType = resolved
				}
			default:
				c.rulef("flow-step-io", "%s.steps.%s: input %s value must start with params., view.flows. or biz.services.", where, step.ID, in.ID)
				continue
			}

			c.checkDefaultType(fmt.Sprintf("%s.steps.%s.%s", where, step.ID, in.ID), in.Default, sourceType)
			if step.Protocol == "" {
				continue
			}
			opID := step.Protocol
			op, ok := c.httpOps[opID]
			if !ok {
				continue
			}
			targetType, ok := c.pageParamTypes[op.Service][in.ID]
			if !ok {
				c.rulef("flow-step-io", "%s.steps.%s: input %s is not a parameter or field of %s", where, step.ID, in.ID, op.Service)
				continue
			}
			if sourceType != "" && targetType != "" && !c.pageTypeCompatible(sourceType, targetType) {
				c.rulef("flow-step-io", "%s.steps.%s: input %s type %s does not match service type %s", where, step.ID, in.ID, sourceType, targetType)
			}
			if strings.HasPrefix(in.Value, "params.") {
				root, _ := splitFlowRoot(strings.TrimPrefix(in.Value, "params."))
				if required, ok := c.serviceInputFieldRequired(op.Service, in.ID); ok {
					opRequired := paramRequired[root]
					if required != opRequired {
						c.rulef("flow-step-io", "%s.steps.%s: input %s is required=%v in operation but required=%v in %s", where, step.ID, in.ID, opRequired, required, op.Service)
					}
				}
				if nullable, ok := c.serviceInputFieldNullable(op.Service, in.ID); ok && paramNullable[root] && !nullable {
					c.rulef("flow-step-io", "%s.steps.%s: input %s is nullable in operation but not in %s", where, step.ID, in.ID, op.Service)
				}
			}
		}

		if step.Protocol == "" {
			continue
		}
		opID := step.Protocol
		op, ok := c.httpOps[opID]
		if !ok {
			continue
		}
		inputIDs := map[string]bool{}
		for _, in := range step.Input {
			inputIDs[in.ID] = true
		}
		for _, missing := range c.missingRequiredFlowInputs(op.Service, inputIDs) {
			c.rulef("flow-step-io", "%s.steps.%s: missing required service input %s", where, step.ID, missing)
		}
		for _, out := range step.Output {
			ret, ok := c.methodReturns[op.Service][out.ID]
			if !ok {
				c.rulef("flow-step-io", "%s.steps.%s: output %s is not a return of %s", where, step.ID, out.ID, op.Service)
				continue
			}
			if out.Type != "" && ret.typ != "" && !c.pageTypeCompatible(out.Type, ret.typ) {
				c.rulef("flow-step-io", "%s.steps.%s: output %s type %s does not match service return %s", where, step.ID, out.ID, out.Type, ret.typ)
			}
			if out.Nullable && !ret.nullable {
				c.rulef("flow-step-io", "%s.steps.%s: output %s must not widen non-null service return to nullable", where, step.ID, out.ID)
			}
		}
	}

	for name := range paramTypes {
		if !consumedInputs[name] {
			c.rulef("flow-step-io", "%s: operation param %s is not consumed by any step", where, name)
		}
	}
	for stepID, outputs := range stepOutputs {
		for name := range outputs {
			if !consumedOutputs[stepID+"."+name] {
				c.rulef("flow-step-io", "%s.steps.%s: output %s is not consumed", where, stepID, name)
			}
		}
	}
}

// checkFlowRuleAnchors 校验流程规则声明、step 引用与 used_by 的全局双向对账。
func (c *Checker) checkFlowRuleAnchors(flows []*viewFlowDoc) {
	type ruleInfo struct {
		flowID string
		rel    string
		id     string
		doc    map[string]any
	}
	declared := map[string]ruleInfo{}
	for _, fd := range flows {
		for _, raw := range asList(fd.Doc["rules"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id == "" {
				continue
			}
			full := fd.ID + ".rules." + id
			declared[full] = ruleInfo{flowID: fd.ID, rel: fd.Rel, id: id, doc: item}
		}
	}
	used := map[string]map[string]bool{}
	for _, fd := range flows {
		for _, op := range fd.Ops {
			for _, step := range op.Steps {
				for _, rid := range stringList(step.Raw["rules"]) {
					if _, ok := declared[rid]; !ok {
						continue // 未知引用由 flow-operation-rules 报出
					}
					if used[rid] == nil {
						used[rid] = map[string]bool{}
					}
					used[rid][op.FullID+".steps."+step.ID] = true
				}
			}
		}
	}
	fulls := make([]string, 0, len(declared))
	for full := range declared {
		fulls = append(fulls, full)
	}
	sort.Strings(fulls)
	for _, full := range fulls {
		info := declared[full]
		got := stringSet(asList(info.doc["used_by"]))
		want := used[full]
		if len(want) == 0 {
			c.rulef("flow-rule-usage", "%s: rule %s is not referenced by any step.rules", info.rel, info.id)
		}
		if !sameSet(got, want) {
			c.rulef("flow-rule-anchor", "%s: rule %s used_by %v must equal flow steps %v", info.rel, info.id, sortedSetKeys(got), sortedSetKeys(want))
		}
	}
}

// serviceClosure 返回 operation api 直接或间接调用的 service 集合。
func (c *Checker) serviceClosure(apis map[string]bool) map[string]bool {
	out := map[string]bool{}
	var visit func(string)
	visit = func(service string) {
		if service == "" || out[service] {
			return
		}
		out[service] = true
		for callee := range c.serviceCalls[service] {
			visit(callee)
		}
	}
	for opID := range apis {
		if op, ok := c.httpOps[opID]; ok {
			visit(op.Service)
		}
	}
	return out
}

// missingRequiredFlowInputs 返回 service 必填参数中尚未被 step input 覆盖的名字。
// 对象参数既允许整体传入参数名，也允许传入全部必填字段。
func (c *Checker) missingRequiredFlowInputs(service string, have map[string]bool) []string {
	var missing []string
	for name := range c.serviceRequiredParams[service] {
		if have[name] {
			continue
		}
		decl := c.serviceParamDecls[service][name]
		def := c.methodTypeDefs[strings.TrimPrefix(normalizeContractType(decl), "*")]
		if def == nil {
			missing = append(missing, name)
			continue
		}
		properties := asList(def["properties"])
		if len(properties) == 0 {
			missing = append(missing, name)
			continue
		}
		var fields []string
		for _, raw := range properties {
			prop, _ := asMap(raw)
			required, _ := prop["required"].(bool)
			field, _ := prop["id"].(string)
			if field != "" && required {
				fields = append(fields, field)
			}
		}
		if len(fields) == 0 {
			continue
		}
		covered := true
		for _, field := range fields {
			if !have[contractspec.LowerCamel(field)] {
				covered = false
				missing = append(missing, contractspec.LowerCamel(field))
			}
		}
		if covered {
			continue
		}
	}
	return missing
}

// serviceParamFieldTypes 把 service 顶层参数及其对象字段（lowerCamel）合成 flow 步骤可寻址的类型表。
// flow 步骤按 lowerCamel 名称引用 service 入参或入参对象字段（如 auth_type → authType）。
func (c *Checker) serviceParamFieldTypes(paramDecls map[string]string) map[string]string {
	fields := map[string]string{}
	for _, name := range sortedTypeKeys(paramDecls) {
		typ := paramDecls[name]
		fields[name] = typ
		def := c.methodTypeDefs[strings.TrimPrefix(normalizeContractType(typ), "*")]
		if def == nil {
			continue
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			propID := stringValue(prop["id"])
			if propID == "" {
				continue
			}
			field := contractspec.LowerCamel(propID)
			if _, exists := fields[field]; exists {
				continue
			}
			if fieldType, ok := c.resolveTypeField(typ, propID); ok {
				fields[field] = fieldType
			}
		}
	}
	return fields
}

// flowPathType 解析 input/step 值中的嵌套字段类型；支持 field[0] 下标。
func (c *Checker) flowPathType(rootType, path string) (string, error) {
	typ := rootType
	for _, segment := range strings.Split(path, ".") {
		if segment == "" {
			continue
		}
		if strings.HasPrefix(segment, "[") {
			indexed, err := indexWhenType(typ)
			if err != nil {
				return "", err
			}
			typ = indexed
			continue
		}
		name := segment
		hasIndex := false
		if idx := strings.IndexByte(name, '['); idx >= 0 {
			name = name[:idx]
			hasIndex = true
		}
		next, ok := c.resolveTypeField(typ, name)
		if !ok {
			return "", fmt.Errorf("unknown field %s of %s", name, typ)
		}
		typ = next
		if hasIndex {
			indexed, err := indexWhenType(typ)
			if err != nil {
				return "", fmt.Errorf("field %s: %v", name, err)
			}
			typ = indexed
		}
	}
	return typ, nil
}

type flowStepRef struct {
	flow    string
	service string
	step    string
	out     string
	path    string
}

// parseFlowStepValue 拆本流程 step 或完全限定 step 引用。
func parseFlowStepValue(value string) (flowStepRef, bool) {
	if rest, ok := strings.CutPrefix(value, "view.flows."); ok {
		idx := strings.Index(rest, ".steps.")
		if idx < 0 {
			return flowStepRef{}, false
		}
		prefix := rest[:idx]
		parts := strings.Split(prefix, ".operations.")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return flowStepRef{}, false
		}
		tail := rest[idx+len(".steps."):]
		parts = strings.Split(tail, ".output.")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return flowStepRef{}, false
		}
		out, path := parts[1], ""
		if i := strings.IndexAny(out, ".["); i >= 0 {
			out, path = out[:i], out[i:]
			if strings.HasPrefix(path, ".") {
				path = path[1:]
			}
		}
		return flowStepRef{flow: "view.flows." + strings.SplitN(prefix, ".operations.", 2)[0], step: parts[0], out: out, path: path}, true
	}
	if rest, ok := strings.CutPrefix(value, "biz.services."); ok {
		service, tail, ok := strings.Cut(rest, ".steps.")
		if !ok {
			return flowStepRef{}, false
		}
		parts := strings.Split(tail, ".output.")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return flowStepRef{}, false
		}
		out, path := parts[1], ""
		if idx := strings.IndexByte(out, '.'); idx >= 0 {
			out, path = out[:idx], out[idx+1:]
		}
		return flowStepRef{service: "biz.services." + service, step: parts[0], out: out, path: path}, true
	}
	rest, ok := strings.CutPrefix(value, "step.")
	if !ok {
		return flowStepRef{}, false
	}
	parts := strings.SplitN(rest, ".", 3)
	if len(parts) < 3 || parts[0] == "" || parts[1] != "output" || parts[2] == "" {
		return flowStepRef{}, false
	}
	out := parts[2]
	ref := flowStepRef{step: parts[0]}
	if idx := strings.IndexByte(out, '['); idx >= 0 {
		ref.out = out[:idx]
		ref.path = out[idx:]
		return ref, true
	}
	if idx := strings.IndexByte(out, '.'); idx >= 0 {
		ref.out = out[:idx]
		ref.path = out[idx+1:]
		return ref, true
	}
	ref.out = out
	return ref, true
}

// flowRefOutputType 解析本地 step 或完全限定 service step 的输出根类型。
func (c *Checker) flowRefOutputType(ref flowStepRef, stepOutputs map[string]map[string]string) (string, bool) {
	if ref.service != "" {
		stepID := ref.service + ".steps." + ref.step
		if c.serviceStepReturns == nil || c.serviceStepReturns[stepID] == nil {
			return "", false
		}
		rt, ok := c.serviceStepReturns[stepID][ref.out]
		if !ok {
			return "", false
		}
		return rt.typ, true
	}
	typ, ok := stepOutputs[ref.step][ref.out]
	return typ, ok
}

// flowRefOutputNullable 返回 step/service 输出声明的 nullable。
func (c *Checker) flowRefOutputNullable(ref flowStepRef, stepNullable map[string]map[string]bool) (bool, bool) {
	if ref.service != "" {
		stepID := ref.service + ".steps." + ref.step
		rt, ok := c.serviceStepReturns[stepID][ref.out]
		if !ok {
			return false, false
		}
		return rt.nullable, true
	}
	nullable, ok := stepNullable[ref.step][ref.out]
	return nullable, ok
}

// splitFlowRoot 拆 input 路径的根名与剩余字段。
// whereFlowID 从 checker 的 where 路径还原 flow 契约 ID。
func whereFlowID(where string) string {
	idx := strings.Index(where, "/flows/")
	if idx < 0 {
		return ""
	}
	rest := where[idx+len("/flows/"):]
	end := strings.Index(rest, ".yaml")
	if end < 0 {
		return ""
	}
	return "view.flows." + rest[:end]
}

func splitFlowRoot(path string) (string, string) {
	dot := strings.IndexByte(path, '.')
	bracket := strings.IndexByte(path, '[')
	if bracket >= 0 && (dot < 0 || bracket < dot) {
		return path[:bracket], path[bracket:]
	}
	if dot >= 0 {
		return path[:dot], path[dot+1:]
	}
	return path, ""
}

func sortedTypeKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedReturnKeys(m map[string]returnType) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// checkFlowOperationIO 校验 operation.params/returns 与协议/服务签名一致。
func (c *Checker) checkFlowOperationIO(where string, operation map[string]any, closure map[string]bool) {
	if len(closure) == 0 {
		return
	}
	paramTypes := map[string]string{}
	returnFields := map[string]string{}
	returnTypes := map[string]string{}
	services := make([]string, 0, len(closure))
	for svc := range closure {
		services = append(services, svc)
	}
	sort.Strings(services)
	paramConflict := map[string]bool{}
	returnConflict := map[string]bool{}
	for _, svc := range services {
		for _, name := range sortedTypeKeys(c.pageParamTypes[svc]) {
			typ := c.pageParamTypes[svc][name]
			if prev, ok := paramTypes[name]; ok && prev != "" && typ != "" && !c.pageTypeCompatible(prev, typ) && !c.pageTypeCompatible(typ, prev) {
				if !paramConflict[name] {
					c.rulef("flow-operation-io", "%s: param %s has conflicting types %s and %s across services in the operation call chain", where, name, prev, typ)
					paramConflict[name] = true
				}
				continue
			}
			if _, ok := paramTypes[name]; !ok || paramTypes[name] == "" {
				paramTypes[name] = typ
			}
		}
		for _, name := range sortedReturnKeys(c.methodReturns[svc]) {
			rt := c.methodReturns[svc][name]
			if name != "err" {
				if prev, ok := returnTypes[name]; ok && prev != "" && rt.typ != "" && !c.pageTypeCompatible(prev, rt.typ) && !c.pageTypeCompatible(rt.typ, prev) {
					if !returnConflict[name] {
						c.rulef("flow-operation-io", "%s: return %s has conflicting types %s and %s across services in the operation call chain", where, name, prev, rt.typ)
						returnConflict[name] = true
					}
				} else if _, ok := returnTypes[name]; !ok || returnTypes[name] == "" {
					returnTypes[name] = rt.typ
				}
			}
			c.collectTypeFieldTypes(rt.typ, returnFields, map[string]bool{})
		}
	}
	for _, raw := range asList(operation["params"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		// 重复 param/return id 由 schema.unique_key 报 schema.unique。
		typ, ok := paramTypes[name]
		if !ok {
			c.rulef("flow-operation-io", "%s: param %s is not a parameter or object field of any service in the operation call chain", where, name)
			continue
		}
		if declared := stringValue(item["type"]); declared != "" && typ != "" && !c.pageTypeCompatible(declared, typ) {
			c.rulef("flow-operation-io", "%s: param %s type %s does not match service type %s", where, name, declared, typ)
		}
	}
	for _, raw := range asList(operation["returns"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		if name == "err" {
			continue
		}
		typ, ok := returnTypes[name]
		if !ok {
			typ, ok = returnFields[name]
		}
		if !ok {
			c.rulef("flow-operation-io", "%s: return %s is not a return name or returned field of any service in the operation call chain", where, name)
			continue
		}
		if declared := stringValue(item["type"]); declared != "" && typ != "" && !c.pageTypeCompatible(declared, typ) {
			c.rulef("flow-operation-io", "%s: return %s type %s does not match service type %s", where, name, declared, typ)
		}
	}
}

// checkFlowOperationDataChain 恢复 operation 级双向数据链校验：
// 入参沿 step.input 流到 protocol/service，产出沿 step.output/returns 回到调用方；
// 同时核对 operation 声明的 params/returns 类型必来自调用链上的 service。
func (c *Checker) checkFlowOperationDataChain(where string, operation *viewFlowOp) {
	paramTypes := map[string]string{}
	paramRequired := map[string]bool{}
	paramNullable := map[string]bool{}
	for _, raw := range asList(operation.Doc["params"]) {
		param, _ := asMap(raw)
		name := stringValue(param["id"])
		if name == "" {
			continue
		}
		paramTypes[name] = stringValue(param["type"])
		paramRequired[name] = viewParamRequired(param)
		paramNullable[name] = boolValue(param["nullable"])
		if def, has := param["default"]; has {
			paramWhere := where + ".params." + name
			c.checkDefaultNullable(paramWhere, def, paramNullable[name])
			c.checkDefaultType(paramWhere, def, paramTypes[name])
		}
	}
	steps := make([]flowStep, 0, len(operation.Steps))
	for _, step := range operation.Steps {
		fs := flowStep{
			ID: step.ID, Kind: step.Kind, Operation: step.Operation,
			Protocol: step.Protocol, Goto: step.Goto, Rules: stringList(step.Raw["rules"]),
		}
		for _, raw := range asList(step.Raw["input"]) {
			in, _ := asMap(raw)
			fs.Input = append(fs.Input, flowStepInput{ID: stringValue(in["id"]), Value: stringValue(in["value"]), Default: in["default"]})
		}
		for _, raw := range asList(step.Raw["output"]) {
			out, _ := asMap(raw)
			fs.Output = append(fs.Output, flowStepOutput{ID: stringValue(out["id"]), Type: stringValue(out["type"]), Nullable: boolValue(out["nullable"])})
		}
		steps = append(steps, fs)
	}
	protocols := map[string]bool{}
	for _, step := range operation.Steps {
		if step.Protocol != "" {
			protocols[step.Protocol] = true
		}
	}
	closure := c.serviceClosure(protocols)
	c.checkFlowStepIO(where, operation.Doc, paramTypes, paramRequired, paramNullable, steps, closure)
	if len(closure) > 0 {
		c.checkFlowOperationIO(where, operation.Doc, closure)
	}
}

// checkViewDataBoundary 强制 view 契约不得引用 data 持久化对象。
func (c *Checker) checkViewDataBoundary() {
	for _, file := range walkYAML(c.root, "contracts/view") {
		rel := relPath(c.root, file)
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		c.scanDataRefs(rel, "", doc)
	}
}

func (c *Checker) scanDataRefs(rel, path string, value any) {
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			if dataBoundaryProseKeys[key] {
				continue
			}
			c.scanDataRefs(rel, joinPath(path, key), child)
		}
	case []any:
		for i, child := range node {
			c.scanDataRefs(rel, fmt.Sprintf("%s[%d]", path, i), child)
		}
	case string:
		if strings.HasPrefix(node, "data.tables.") || strings.HasPrefix(node, "data.queries.") || node == "data.storage" {
			c.rulef("flow-data-boundary", "%s: %s references %s; view contracts must not reference data.*", rel, path, node)
		}
	}
}

var dataBoundaryProseKeys = map[string]bool{
	"assert": true, "description": true, "do_not": true, "given": true,
	"summary": true, "text": true, "then": true, "when": true,
}

// flowOperationOwner 从全限定 operation ID 取回所属 flow ID。
func flowOperationOwner(id string) string {
	if idx := strings.Index(id, ".operations."); idx >= 0 {
		return id[:idx]
	}
	return ""
}

func (c *Checker) checkFlowOperationErrors(where, flowID, operationID string, steps []flowStep, closure map[string]bool, operationProtocol string) {
	_ = closure
	for _, step := range steps {
		if step.Kind == "when" {
			continue
		}
		for _, err := range step.Errors {
			if err.Code == "" {
				c.rulef("flow-step-errors", "%s.steps.%s: error is required", where, step.ID)
				continue
			}
			if len(err.Sources) == 0 {
				c.rulef("flow-step-errors", "%s.steps.%s: error %s requires non-empty source list", where, step.ID, err.Code)
				continue
			}
			if c.errorIsBackend(err.Code) {
				c.rulef("error-kind", "%s.steps.%s: backend error %s must not be returned by a flow", where, step.ID, err.Code)
			} else if c.errorIsFrontend(err.Code) {
				if step.Kind != "frontend" {
					c.rulef("error-kind", "%s.steps.%s: frontend error %s must not be returned by a backend flow step", where, step.ID, err.Code)
				}
			} else if !c.errorCodeDeclared(err.Code) {
				c.rulef("flow-step-errors", "%s.steps.%s: unknown error %s", where, step.ID, err.Code)
			}
			proto := step.Protocol
			if proto == "" {
				proto = operationProtocol
			}
			for _, source := range err.Sources {
				switch {
				case source == "self":
					if step.Kind != "frontend" {
						c.rulef("flow-step-errors", "%s.steps.%s: backend error %s must use a protocol response source", where, step.ID, err.Code)
					}
				case strings.HasPrefix(source, "biz.protocols."):
					opID, status, ok := contractid.SplitProtocolResponseID(source)
					if !ok {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s must end with .response.<status>", where, step.ID, err.Code, source)
						continue
					}
					info, exists := c.httpOps[opID]
					if !exists {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s is not a known operation", where, step.ID, err.Code, opID)
						continue
					}
					if proto == "" || proto == "\x00multi" || opID != proto {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s must be the operation protocol %s", where, step.ID, err.Code, opID, proto)
						continue
					}
					n, convErr := strconv.Atoi(status)
					if convErr != nil {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s has invalid response status", where, step.ID, err.Code, source)
						continue
					}
					baseline := strings.HasPrefix(err.Code, "plug.errors.base.errors.Common")
					if !info.Statuses[n] && (!baseline || c.errorStatus[errorCodeName(err.Code)] != n) {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s has unknown response status", where, step.ID, err.Code, source)
						continue
					}
					if !baseline && !info.StatusErrors[n][err.Code] {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s is not declared in response %s", where, step.ID, err.Code, source)
					}
					if step.Kind == "frontend" {
						c.rulef("flow-step-errors", "%s.steps.%s: frontend error %s must not use protocol response source", where, step.ID, err.Code)
					}
				case strings.HasPrefix(source, "view.flows."):
					if _, _, _, ok := contractid.SplitFlowStepID(source); !ok {
						found := false
						for _, rule := range step.Rules {
							if rule == source {
								found = true
							}
						}
						if !found || step.Kind != "frontend" {
							c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s must be a flow step ID or this step rule", where, step.ID, err.Code, source)
						}
						continue
					}
					if step.Kind != "frontend" || step.Operation == "" {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s flow source is only allowed on frontend operation calls", where, step.ID, err.Code)
					}
				default:
					if step.Kind == "frontend" {
						found := false
						for _, rule := range step.Rules {
							if rule == source {
								found = true
							}
						}
						if !found {
							c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s is not self, a step rule, or a flow step", where, step.ID, err.Code, source)
						}
					} else {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s must be a protocol response", where, step.ID, err.Code, source)
					}
				}
			}
		}
	}
}
