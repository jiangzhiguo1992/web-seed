// flows.go 校验 feature.flows：流水线、operation 的 params/returns 与规则组装、
// 分层步骤的数据流、页面动作反向认领、规则/错误/页面反向索引。
package check

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

var (
	flowFrontendStepID = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	flowBackendStepID  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// flowStep 是 operation 内的一个业务步骤。
type flowStep struct {
	ID       string
	Kind     string
	Rules    []flowOperationRule
	Protocol string
	Input    []flowStepInput
	Output   []flowStepOutput
	Errors   []flowStepError
}

type flowStepError struct {
	Code    string
	Sources []string
}

type flowStepInput struct {
	ID    string
	Value string
}

type flowStepOutput struct {
	ID   string
	Type string
}

type flowOperationRule struct {
	Rule          string
	ImplementedBy []string
}

// checkFeatureFlows 校验流程结构，并建立 scenario 校验所需的 flow 索引。
func (c *Checker) checkFeatureFlows() {
	schema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		c.rulef("schema.load", "load feature.flows schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	c.flowIDs = map[string]bool{}
	c.flowOperations = map[string]map[string]bool{}
	c.flowOperationRules = map[string]map[string]map[string]bool{}
	c.flowOperationFrontend = map[string]map[string]map[string]bool{}
	c.flowOperationBackend = map[string]map[string]map[string]bool{}
	c.flowOperationProtocols = map[string]map[string]map[string]bool{}
	c.flowOperationInputs = map[string]map[string]map[string]bool{}
	c.pageActionOwners = map[string]string{}
	pages := c.loadPageIndex()
	ruleOwners := map[string]string{}
	ruleOperations := map[string][]string{}
	usedRules := map[string]bool{}
	flowRuleIDs := map[string]bool{}
	protocolOwner := map[string][2]string{}
	stepErrorUsers := map[string]map[string]bool{}

	// 预扫描全部流程规则 ID，使 step.rules 可以跨流程引用。
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		contractid.NormalizeFlowRules(doc, strings.TrimSuffix(filepath.Base(file), ".yaml"))
		for _, raw := range asList(doc["rules"]) {
			item, _ := asMap(raw)
			if id, _ := item["id"].(string); id != "" {
				flowRuleIDs[id] = true
			}
		}
	}

	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, file), err)
			continue
		}
		rel := relPath(c.root, file)
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkTargetFileName(schema, filepath.Base(file), rel)
		c.checkStability(doc, rel)
		fileID, _ := doc["id"].(string)
		if want := schema.Targets.FileID(filepath.Base(file)); fileID != want {
			c.rulef("flow-refs", "%s: id %q must be %q", rel, fileID, want)
		}
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		contractid.NormalizeFlowRules(doc, stem)
		rulePrefix := contractid.FlowRuleID(stem, "") + "."
		if fileID == "" {
			continue
		}
		c.flowIDs[fileID] = true
		c.flowOperations[fileID] = map[string]bool{}
		c.flowOperationRules[fileID] = map[string]map[string]bool{}
		c.flowOperationFrontend[fileID] = map[string]map[string]bool{}
		c.flowOperationBackend[fileID] = map[string]map[string]bool{}
		c.flowOperationProtocols[fileID] = map[string]map[string]bool{}
		c.flowOperationInputs[fileID] = map[string]map[string]bool{}

		rules := map[string]bool{}
		ruleDocs := map[string]map[string]any{}
		for _, raw := range asList(doc["rules"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			if !strings.HasPrefix(id, rulePrefix) {
				c.rulef("flow-refs", "%s: rule %s must be prefixed with %s", rel, id, rulePrefix)
			}
			if prev := ruleOwners[id]; prev != "" && prev != rel {
				c.rulef("flow-refs", "%s: rule %s already declared in %s", rel, id, prev)
			}
			ruleOwners[id] = rel
			rules[id] = true
			ruleDocs[id] = item
		}

		operations := asList(doc["operations"])
		operationIDs := map[string]bool{}
		operationOrder := []string{}
		for _, raw := range operations {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			if operationIDs[id] {
				c.rulef("flow-structure", "%s: duplicate operation id %s", rel, id)
			}
			operationIDs[id] = true
			operationOrder = append(operationOrder, id)
		}

		for _, raw := range operations {
			item, _ := asMap(raw)
			operationID, _ := item["id"].(string)
			if operationID == "" {
				continue
			}
			operationKey := fileID + ".operations." + operationID
			c.flowOperations[fileID][operationID] = true
			where := fmt.Sprintf("%s.operations.%s", rel, operationID)

			steps := c.parseFlowSteps(where, item)
			stepRuleSet := map[string]bool{}
			frontendRules := map[string]bool{}
			backendRules := map[string]bool{}
			for _, step := range steps {
				for _, rule := range step.Rules {
					ruleID := rule.Rule
					if ruleID == "" {
						continue
					}
					stepRuleSet[ruleID] = true
					usedRules[ruleID] = true
					if step.Kind == "frontend" {
						frontendRules[ruleID] = true
					} else {
						backendRules[ruleID] = true
					}
					if !containsStringValue(ruleOperations[ruleID], operationKey) {
						ruleOperations[ruleID] = append(ruleOperations[ruleID], operationKey)
					}
				}
			}
			c.flowOperationRules[fileID][operationID] = stepRuleSet
			c.flowOperationFrontend[fileID][operationID] = frontendRules
			c.flowOperationBackend[fileID][operationID] = backendRules

			paramTypes := map[string]string{}
			paramRequired := map[string]bool{}
			paramIDs := map[string]bool{}
			for _, rawIn := range asList(item["params"]) {
				in, _ := asMap(rawIn)
				name := stringValue(in["id"])
				if name == "" {
					continue
				}
				if paramIDs[name] {
					c.rulef("flow-operation-io", "%s: duplicate param name %s", where, name)
				}
				paramIDs[name] = true
				paramTypes[name] = stringValue(in["type"])
				paramRequired[name], _ = in["required"].(bool)
			}
			c.flowOperationInputs[fileID][operationID] = paramIDs

			protocols := map[string]bool{}
			for _, step := range steps {
				if step.Protocol != "" {
					opID := step.Protocol
					if _, ok := c.httpOps[opID]; !ok {
						c.rulef("flow-operation-steps", "%s.steps.%s: unknown operation %s", where, step.ID, opID)
						continue
					}
					protocols[opID] = true
					protocolOwner[opID] = [2]string{fileID, operationID}
				}
			}
			if len(protocols) == 0 {
				c.rulef("flow-operation-steps", "%s: operation requires at least one protocol across steps", where)
			}
			c.flowOperationProtocols[fileID][operationID] = protocols
			closure := c.serviceClosure(protocols)
			c.checkFlowOperationIO(where, item, closure)
			c.checkFlowStepIO(where, item, paramTypes, paramRequired, steps, closure)
			c.checkFlowOperationRules(where, steps, closure, flowRuleIDs)
			c.checkFlowOperationUsedBy(where, item, protocols)
			c.checkFlowOperationErrors(where, fileID, operationID, steps, closure, stepErrorUsers)
		}

		pipelines := asList(doc["pipelines"])
		pathIDs := map[string]bool{}
		pathSignatures := map[string]bool{}
		seenOperations := map[string]bool{}
		for _, raw := range pipelines {
			journey, _ := asMap(raw)
			pathID := stringValue(journey["id"])
			where := fmt.Sprintf("%s.pipelines.%s", rel, pathID)
			if pathID == "" {
				c.rulef("flow-structure", "%s: pipelines id is required", rel)
				continue
			}
			if pathIDs[pathID] {
				c.rulef("flow-structure", "%s: duplicate pipelines id %s", rel, pathID)
			}
			pathIDs[pathID] = true
			path := stringList(journey["path"])
			if len(path) == 0 {
				c.rulef("flow-structure", "%s: pipelines path must not be empty", where)
			}
			seen := map[string]bool{}
			for _, operationID := range path {
				if seen[operationID] {
					c.rulef("flow-structure", "%s: path repeats operation %s", where, operationID)
				}
				seen[operationID] = true
				seenOperations[operationID] = true
				if !operationIDs[operationID] {
					c.rulef("flow-structure", "%s: path references unknown operation %s", where, operationID)
				}
			}
			sig := strings.Join(path, "->")
			if pathSignatures[sig] {
				c.rulef("flow-structure", "%s: duplicate pipelines path %s", where, sig)
			}
			pathSignatures[sig] = true
		}
		for _, operationID := range operationOrder {
			if !seenOperations[operationID] {
				c.rulef("flow-structure", "%s: operation %s is missing from every pipelines path", rel, operationID)
			}
		}
		c.checkFlowRuleUsedBy(rel, fileID, rules, ruleDocs, ruleOperations)
	}
	c.checkFlowRuleUsage(ruleOwners, usedRules)

	// 页面动作反向认领 operation；动作的 operation 集合必须等于 operation 的协议集合。
	for pageID, page := range pages {
		for actionName, action := range page.Actions {
			if action.Operation == "" {
				if len(action.Calls) > 0 {
					c.rulef("flow-operation", "contracts/features/pages: action %s.%s calls an API but does not declare flow operation", pageID, actionName)
				}
				continue
			}
			flowID, operationID := splitFlowOperation(action.Operation)
			if !c.flowOperations[flowID][operationID] {
				c.rulef("flow-operation", "contracts/features/pages: action %s.%s references unknown operation %s", pageID, actionName, action.Operation)
				continue
			}
			ownerKey := pageID + "." + actionName
			if prev := c.pageActionOwners[ownerKey]; prev != "" && prev != action.Operation {
				c.rulef("flow-operation", "contracts/features/pages: action %s is already owned by %s", ownerKey, prev)
			}
			c.pageActionOwners[ownerKey] = action.Operation
			actionOps := map[string]bool{}
			for _, call := range action.Calls {
				if call.Operation != "" {
					actionOps[call.Operation] = true
				}
			}
			for opID := range actionOps {
				if !c.flowOperationProtocols[flowID][operationID][opID] {
					c.rulef("flow-operation", "contracts/features/pages: action %s.%s operation %s is not in operation %s", pageID, actionName, opID, action.Operation)
				}
			}
			for opID := range c.flowOperationProtocols[flowID][operationID] {
				if !actionOps[opID] {
					c.rulef("flow-operation", "contracts/features/pages: action %s.%s is missing operation protocol %s", pageID, actionName, opID)
				}
			}
			for _, ruleID := range action.Rules {
				if !c.flowOperationRules[flowID][operationID][ruleID] {
					c.rulef("flow-operation-rules", "contracts/features/pages: action %s.%s rule %s is not in operation %s", pageID, actionName, ruleID, action.Operation)
					continue
				}
				if !c.flowOperationFrontend[flowID][operationID][ruleID] {
					c.rulef("flow-operation-rules", "contracts/features/pages: action %s.%s rule %s is not in a frontend step of operation %s", pageID, actionName, ruleID, action.Operation)
				}
			}
			// 页面动作传递的每个参数都必须是该 operation 声明的业务入参。
			inputs := c.flowOperationInputs[flowID][operationID]
			for _, call := range action.Calls {
				for name := range call.Params {
					if !inputs[name] {
						c.rulef("flow-operation-io", "contracts/features/pages: action %s.%s param %s is not declared in operation %s params", pageID, actionName, name, action.Operation)
					}
				}
			}
		}
		// 读侧 source 参数同样必须是 operation 入参。
		for sourceName, source := range page.Sources {
			owner, ok := protocolOwner[source.Operation]
			if !ok {
				continue
			}
			inputs := c.flowOperationInputs[owner[0]][owner[1]]
			for name := range source.Params {
				if !inputs[name] {
					c.rulef("flow-operation-io", "contracts/features/pages: source %s.%s param %s is not declared in operation params", pageID, sourceName, name)
				}
			}
		}
	}
	// 所有带页面消费者的 operation 必须至少出现在一个 operation 的 step.protocols 中。
	for opID, op := range c.httpOps {
		if len(op.UsedBy) == 0 {
			continue
		}
		covered := false
		for flowID := range c.flowOperationProtocols {
			for operationID := range c.flowOperationProtocols[flowID] {
				if c.flowOperationProtocols[flowID][operationID][opID] {
					covered = true
					break
				}
			}
			if covered {
				break
			}
		}
		if !covered {
			c.rulef("flow-operation", "%s: operation %s has page consumers but is not in any operation step", opID, opID)
		}
	}
	c.checkFlowErrorUsedBy(stepErrorUsers)
	c.checkPageRuleGuards()
}

// parseFlowStepRules 解析 step.rules 的有序规则引用。
func (c *Checker) parseFlowStepRules(where, stepID, kind string, step map[string]any) []flowOperationRule {
	var out []flowOperationRule
	seen := map[string]bool{}
	for _, raw := range asList(step["rules"]) {
		item, _ := asMap(raw)
		ruleID := stringValue(item["rule"])
		if ruleID == "" {
			c.rulef("flow-operation-rules", "%s.steps.%s: rule id is required", where, stepID)
			continue
		}
		if seen[ruleID] {
			c.rulef("flow-operation-rules", "%s.steps.%s: duplicate rule %s", where, stepID, ruleID)
			continue
		}
		seen[ruleID] = true
		rule := flowOperationRule{Rule: ruleID, ImplementedBy: sourceList(item["implemented_by"])}
		if kind == "frontend" {
			if len(rule.ImplementedBy) != 1 || rule.ImplementedBy[0] != "self" {
				c.rulef("flow-operation-steps", "%s.steps.%s: frontend rule %s implemented_by must be [ self ]", where, stepID, ruleID)
			}
			rule.ImplementedBy = []string{"self"}
		} else {
			if len(rule.ImplementedBy) == 0 {
				c.rulef("flow-operation-rules", "%s.steps.%s: backend rule %s requires non-empty implemented_by list", where, stepID, ruleID)
			}
			for _, source := range rule.ImplementedBy {
				if source == "self" {
					c.rulef("flow-operation-rules", "%s.steps.%s: backend rule %s implemented_by must be service step IDs, not self", where, stepID, ruleID)
				} else if !isServiceStepID(source) {
					c.rulef("flow-operation-rules", "%s.steps.%s: rule %s implemented_by %s must be a service step ID", where, stepID, ruleID, source)
				}
			}
		}
		out = append(out, rule)
	}
	return out
}

// parseFlowSteps 解析并校验 step 的结构与命名。
func (c *Checker) parseFlowSteps(where string, operation map[string]any) []flowStep {
	var out []flowStep
	seen := map[string]bool{}
	for _, raw := range asList(operation["steps"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		if id == "" {
			c.rulef("flow-operation-steps", "%s: step id is required", where)
			continue
		}
		if seen[id] {
			c.rulef("flow-operation-steps", "%s: duplicate step id %s", where, id)
		}
		seen[id] = true
		kind := stringValue(item["kind"])
		switch kind {
		case "frontend":
			if !flowFrontendStepID.MatchString(id) {
				c.rulef("flow-operation-steps", "%s.steps.%s: frontend step id must be camelCase local function name", where, id)
			}
		case "backend":
			if !flowBackendStepID.MatchString(id) {
				c.rulef("flow-operation-steps", "%s.steps.%s: backend step id must be snake_case", where, id)
			}
		default:
			c.rulef("flow-operation-steps", "%s.steps.%s: kind must be frontend/backend", where, id)
		}
		step := flowStep{
			ID:       id,
			Kind:     kind,
			Rules:    c.parseFlowStepRules(where, id, kind, item),
			Protocol: stringValue(item["protocols"]),
		}
		for _, rawErr := range asList(item["errors"]) {
			e, _ := asMap(rawErr)
			step.Errors = append(step.Errors, flowStepError{Code: stringValue(e["error"]), Sources: sourceList(e["source"])})
		}
		if kind == "frontend" && step.Protocol != "" {
			c.rulef("flow-operation-steps", "%s.steps.%s: frontend step must not declare protocols", where, id)
		}
		if len(step.Rules) == 0 {
			c.rulef("flow-operation-steps", "%s.steps.%s: step requires non-empty rules", where, id)
		}
		inputSeen := map[string]bool{}
		for _, rawIn := range asList(item["input"]) {
			in, _ := asMap(rawIn)
			name := stringValue(in["id"])
			value := stringValue(in["value"])
			if name == "" {
				c.rulef("flow-step-io", "%s.steps.%s: input id is required", where, id)
				continue
			}
			if inputSeen[name] {
				c.rulef("flow-step-io", "%s.steps.%s: duplicate input %s", where, id, name)
			}
			inputSeen[name] = true
			step.Input = append(step.Input, flowStepInput{ID: name, Value: value})
		}
		outputSeen := map[string]bool{}
		for _, rawOut := range asList(item["output"]) {
			o, _ := asMap(rawOut)
			name := stringValue(o["id"])
			typ := stringValue(o["type"])
			if name == "" {
				c.rulef("flow-step-io", "%s.steps.%s: output id is required", where, id)
				continue
			}
			if outputSeen[name] {
				c.rulef("flow-step-io", "%s.steps.%s: duplicate output %s", where, id, name)
			}
			outputSeen[name] = true
			step.Output = append(step.Output, flowStepOutput{ID: name, Type: typ})
		}
		out = append(out, step)
	}
	return out
}

// serviceInputFieldRequired 返回 service 顶层参数或 input 对象字段的 required。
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
	if typ, ok := c.serviceParamDecls[serviceID][field]; ok {
		_ = typ
		return false, true
	}
	for _, typ := range c.serviceParamDecls[serviceID] {
		def := c.methodTypeDefs[typ]
		if def == nil {
			continue
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			if stringValue(prop["id"]) != field {
				continue
			}
			required, _ := prop["required"].(bool)
			return required, true
		}
	}
	return false, false
}

// checkFlowStepIO 校验 step 的输入来源、输出消费与 operation 的最终产出。
func (c *Checker) checkFlowStepIO(where string, operation map[string]any, paramTypes map[string]string, paramRequired map[string]bool, steps []flowStep, closure map[string]bool) {
	stepIndex := map[string]int{}
	stepOutputs := map[string]map[string]string{}
	for i, step := range steps {
		stepIndex[step.ID] = i
		stepOutputs[step.ID] = map[string]string{}
		for _, out := range step.Output {
			stepOutputs[step.ID][out.ID] = out.Type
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
			consumedInputs[root] = true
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
			continue
		}
		ref, ok := parseFlowStepValue(value)
		if !ok {
			c.rulef("flow-step-io", "%s: return %s value %s is not a step/param reference", where, name, value)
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
			case strings.HasPrefix(in.Value, "step."):
				ref, ok := parseFlowStepValue(in.Value)
				if !ok {
					c.rulef("flow-step-io", "%s.steps.%s: input %s value %s is not a step reference", where, step.ID, in.ID, in.Value)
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
			case strings.HasPrefix(in.Value, "cap.services."):
				ref, ok := parseFlowStepValue(in.Value)
				if !ok {
					c.rulef("flow-step-io", "%s.steps.%s: input %s value %s is not a service step reference", where, step.ID, in.ID, in.Value)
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
				c.rulef("flow-step-io", "%s.steps.%s: input %s value must start with params., step. or cap.services.", where, step.ID, in.ID)
				continue
			}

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

// checkFlowOperationRules 校验 step.rules 的载体覆盖与双向并集。
func (c *Checker) checkFlowOperationRules(where string, steps []flowStep, closure map[string]bool, flowRuleIDs map[string]bool) {
	declared := map[string]bool{}
	frontendDeclared := map[string]bool{}
	for _, step := range steps {
		if len(step.Rules) == 0 {
			c.rulef("flow-operation-rules", "%s.steps.%s: step requires non-empty rules", where, step.ID)
		}
		for _, rule := range step.Rules {
			ruleID := rule.Rule
			if ruleID == "" {
				continue
			}
			if !flowRuleIDs[ruleID] {
				c.rulef("flow-operation-rules", "%s.steps.%s: rule %s is not declared in any flow", where, step.ID, ruleID)
				continue
			}
			declared[ruleID] = true
			if step.Kind == "frontend" {
				frontendDeclared[ruleID] = true
				continue
			}
			want := c.directRuleImplementations(ruleID, closure)
			for _, source := range rule.ImplementedBy {
				if !containsString(want, source) {
					c.rulef("flow-operation-rule-anchor", "%s.steps.%s: rule %s implemented_by %s must be one of direct implementations %v", where, step.ID, ruleID, source, want)
				}
			}
			if !sameStringSet(rule.ImplementedBy, want) {
				c.rulef("flow-operation-rule-anchor", "%s.steps.%s: rule %s implemented_by %v must equal direct implementations %v", where, step.ID, ruleID, rule.ImplementedBy, want)
			}
		}
	}
	for _, step := range steps {
		if step.Kind == "backend" {
			c.checkFlowRuleBranchSources(where, step)
		}
	}

	if c.serviceStepRules != nil {
		for stepID, rules := range c.serviceStepRules {
			if !closure[serviceIDFromStepID(stepID)] {
				continue
			}
			for ruleID := range rules {
				if !declared[ruleID] {
					c.rulef("flow-operation-rules", "%s: service step %s implements rule %s outside step.rules", where, stepID, ruleID)
				}
			}
		}
	} else if c.serviceRules != nil {
		for svc := range closure {
			for ruleID := range c.serviceRules[svc] {
				if !declared[ruleID] {
					c.rulef("flow-operation-rules", "%s: service %s implements rule %s outside step.rules", where, svc, ruleID)
				}
			}
		}
	}

	for ruleID := range declared {
		if frontendDeclared[ruleID] || len(c.ruleImplementationSources(ruleID, closure)) > 0 {
			continue
		}
		c.rulef("flow-operation-rules", "%s: rule %s is not implemented by any step carrier", where, ruleID)
	}
}

// checkFlowRuleBranchSources 要求同一 lifecycle 动作的多分支实现同时出现在
// 无 protocol step 的同一错误 source 列表中；protocol step 已有完整闭包校验，跳过。
func (c *Checker) checkFlowRuleBranchSources(where string, step flowStep) {
	if step.Protocol != "" || c.closure == nil || c.serviceStepErrors == nil {
		return
	}
	reported := map[string]bool{}
	for _, rule := range step.Rules {
		implemented := map[string]bool{}
		for _, source := range rule.ImplementedBy {
			implemented[source] = true
		}
		for _, err := range step.Errors {
			sources := map[string]bool{}
			for _, source := range err.Sources {
				sources[source] = true
			}
			for _, source := range err.Sources {
				if !isServiceStepID(source) {
					continue
				}
				for actionID, action := range c.closure.Actions {
					if !action.Rules[rule.Rule] || !containsString(action.Steps, source) {
						continue
					}
					for _, sibling := range action.Steps {
						if sibling == source || !implemented[sibling] || sources[sibling] {
							continue
						}
						if !c.serviceStepErrors[sibling][err.Code] {
							continue
						}
						key := err.Code + "|" + source + "|" + sibling
						if reported[key] {
							continue
						}
						reported[key] = true
						c.rulef("flow-operation-rule-anchor", "%s.steps.%s: rule %s error %s source %s misses branch sibling %s from lifecycle action %s", where, step.ID, rule.Rule, err.Code, source, sibling, actionID)
					}
				}
			}
		}
	}
}

// directRuleImplementations 返回 operation 闭包内规则的全部直接实现 step。
// 没有 closure 的单元测试回退到 carrier 集合。
func (c *Checker) directRuleImplementations(ruleID string, closure map[string]bool) []string {
	if c.closure == nil {
		return c.ruleImplementationSources(ruleID, closure)
	}
	var out []string
	for _, stepID := range c.closure.RuleImplementations(ruleID) {
		if closure[serviceIDFromStepID(stepID)] {
			out = append(out, stepID)
		}
	}
	sort.Strings(out)
	return out
}

// ruleImplementationSources 返回 operation 闭包内实现指定规则的 step ID；
// 没有 step 级信息时回退到 service ID。
func (c *Checker) ruleImplementationSources(ruleID string, closure map[string]bool) []string {
	var out []string
	if c.serviceStepRules != nil {
		for stepID, rules := range c.serviceStepRules {
			if closure[serviceIDFromStepID(stepID)] && rules[ruleID] {
				out = append(out, stepID)
			}
		}
	} else if c.serviceRules != nil {
		for svc := range closure {
			if c.serviceRules[svc][ruleID] {
				out = append(out, svc)
			}
		}
	}
	sort.Strings(out)
	return out
}

// checkFlowOperationUsedBy 校验 operation.implemented_by 与 protocols 的页面消费者一致。
func (c *Checker) checkFlowOperationUsedBy(where string, operation map[string]any, protocols map[string]bool) {
	want := map[string]bool{}
	for opID := range protocols {
		op, ok := c.httpOps[opID]
		if !ok {
			continue
		}
		for _, page := range op.UsedBy {
			want[page] = true
		}
	}
	got := stringList(operation["implemented_by"])
	if !sameStringSet(got, sortedSetKeys(want)) {
		c.rulef("flow-operation-used-by", "%s: implemented_by %v must equal page consumers %v", where, got, sortedSetKeys(want))
	}
}

// checkFlowOperationErrors 校验每个 step 的错误来源与闭包，并建立错误反向索引。
func (c *Checker) checkFlowOperationErrors(where, flowID, operationID string, steps []flowStep, closure map[string]bool, stepErrorUsers map[string]map[string]bool) {
	operationErrors := map[string]bool{}
	for svc := range closure {
		for code := range c.serviceErrorClosure[svc] {
			operationErrors[code] = true
		}
	}
	got := map[string]bool{}
	for _, step := range steps {
		stepID := flowID + ".operations." + operationID + ".steps." + step.ID
		declared := map[string]map[string]bool{}
		for _, err := range step.Errors {
			if err.Code == "" {
				c.rulef("flow-step-errors", "%s.steps.%s: error is required", where, step.ID)
				continue
			}
			if declared[err.Code] == nil {
				declared[err.Code] = map[string]bool{}
			}
			if len(err.Sources) == 0 {
				c.rulef("flow-step-errors", "%s.steps.%s: error %s requires non-empty source list", where, step.ID, err.Code)
				continue
			}
			if !c.errorCodeDeclared(err.Code) {
				c.rulef("flow-step-errors", "%s.steps.%s: unknown error %s", where, step.ID, err.Code)
			}
			for _, source := range err.Sources {
				declared[err.Code][source] = true
			}
			got[err.Code] = true
			if stepErrorUsers[err.Code] == nil {
				stepErrorUsers[err.Code] = map[string]bool{}
			}
			stepErrorUsers[err.Code][stepID] = true
		}
		if step.Kind == "frontend" {
			rules := map[string]bool{}
			for _, rule := range step.Rules {
				if rule.Rule != "" {
					rules[rule.Rule] = true
				}
			}
			for code, sources := range declared {
				for source := range sources {
					if source != "self" && !rules[source] {
						c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s is not self or a frontend rule ref of this step", where, step.ID, code, source)
					}
				}
				if len(sources) > 0 && !operationErrors[code] {
					c.rulef("flow-step-errors", "%s.steps.%s: frontend error %s is not in operation service closure", where, step.ID, code)
				}
			}
			continue
		}

		// 后端 step：来源只能是本步 protocol 或 implemented_by 的 service step，且必须覆盖来源闭包内全部错误。
		carriers := map[string]map[string]bool{}
		if step.Protocol != "" {
			if op, ok := c.httpOps[step.Protocol]; ok {
				carriers[step.Protocol] = c.serviceErrorClosure[op.Service]
				protoClosure := c.serviceClosure(map[string]bool{step.Protocol: true})
				for candidate, errs := range c.serviceStepErrors {
					if protoClosure[serviceIDFromStepID(candidate)] {
						carriers[candidate] = errs
					}
				}
			}
		}
		for _, rule := range step.Rules {
			for _, source := range rule.ImplementedBy {
				if source == "" || source == "self" || carriers[source] != nil {
					continue
				}
				if c.serviceStepErrors != nil && isServiceStepID(source) {
					carriers[source] = c.serviceStepErrors[source]
					continue
				}
				if svc := serviceIDFromStepID(source); svc != "" {
					carriers[source] = c.serviceErrorClosure[svc]
				}
			}
		}
		expected := map[string]map[string]bool{}
		for source, errors := range carriers {
			// 无 protocol 的 step 以自身 errors.source 为准，不继承 implemented_by 的全部错误。
			if step.Protocol == "" {
				break
			}
			// protocol 是粗粒度 carrier；有具体 step producer 时只要求 step。
			if source == step.Protocol {
				continue
			}
			for code := range errors {
				if expected[code] == nil {
					expected[code] = map[string]bool{}
				}
				expected[code][source] = true
			}
		}
		if step.Protocol != "" {
			for code := range carriers[step.Protocol] {
				if len(expected[code]) == 0 {
					expected[code] = map[string]bool{step.Protocol: true}
				}
			}
		}
		for code, sources := range declared {
			for source := range sources {
				if source == "self" {
					c.rulef("flow-step-errors", "%s.steps.%s: backend error %s must use protocol or service step source", where, step.ID, code)
					continue
				}
				if source == step.Protocol && len(expected[code]) > 0 && !expected[code][step.Protocol] {
					c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s is redundant; list step producers %v", where, step.ID, code, source, sortedSetKeys(expected[code]))
					continue
				}
				errors, ok := carriers[source]
				if !ok {
					c.rulef("flow-step-errors", "%s.steps.%s: error %s source %s is not a carrier of this step", where, step.ID, code, source)
					continue
				}
				if !errors[code] {
					c.rulef("flow-step-errors", "%s.steps.%s: error %s is not in closure of source %s", where, step.ID, code, source)
				}
			}
		}
		for code, sources := range expected {
			declaredSources := declared[code]
			if len(declaredSources) == 0 {
				c.rulef("flow-step-errors", "%s.steps.%s: missing error %s from %v", where, step.ID, code, sortedSetKeys(sources))
				continue
			}
			var missing []string
			for source := range sources {
				if !declaredSources[source] {
					missing = append(missing, source)
				}
			}
			if len(missing) > 0 {
				sort.Strings(missing)
				c.rulef("flow-step-errors", "%s.steps.%s: error %s source list must include all producers; missing %v", where, step.ID, code, missing)
			}
		}
	}
	if !sameSet(got, operationErrors) {
		c.rulef("flow-step-errors", "%s: step errors %v must equal service error closure %v", where, sortedSetKeys(got), sortedSetKeys(operationErrors))
	}
}

// flowOperationBackendRule 判断规则是否出现在包含指定 HTTP operation 的 backend step。
func (c *Checker) flowOperationBackendRule(ruleID, httpOpID string) bool {
	for flowID, ops := range c.flowOperationProtocols {
		for opID, protocols := range ops {
			if protocols[httpOpID] && c.flowOperationBackend[flowID][opID][ruleID] {
				return true
			}
		}
	}
	return false
}

// checkFlowErrorUsedBy 校验 platform.errors.errors[].used_by 与 flow step 集合一致。
func (c *Checker) checkFlowErrorUsedBy(stepErrorUsers map[string]map[string]bool) {
	seen := map[string]bool{}
	for code, steps := range stepErrorUsers {
		seen[code] = true
		want := sortedSetKeys(steps)
		got := c.errorUsedBy[code]
		if !sameStringSet(got, want) {
			c.rulef("error-used-by", "%s: used_by %v must equal flow steps %v", code, got, want)
		}
	}
	for code, got := range c.errorUsedBy {
		if len(got) > 0 && !seen[code] {
			c.rulef("error-used-by", "%s: used_by %v has no flow step declaring it", code, got)
		}
	}
}

// checkFlowRuleUsage 校验每条规则至少被一个流程的 step.rules 引用。
// 规则允许跨流程引用，因此使用方不要求与声明方相同。
func (c *Checker) checkFlowRuleUsage(ruleOwners map[string]string, usedRules map[string]bool) {
	for ruleID, rel := range ruleOwners {
		if !usedRules[ruleID] {
			c.rulef("flow-rule-usage", "%s: rule %s is not referenced by any step.rules", rel, ruleID)
		}
	}
}

// checkFlowRuleUsedBy 校验 rules[].used_by 与引用该规则的 operation 集合一致。
func (c *Checker) checkFlowRuleUsedBy(rel, fileID string, rules map[string]bool, ruleDocs map[string]map[string]any, ruleOperations map[string][]string) {
	for ruleID := range rules {
		doc := ruleDocs[ruleID]
		if doc == nil {
			continue
		}
		got := stringList(doc["used_by"])
		want := append([]string(nil), ruleOperations[ruleID]...)
		sort.Strings(want)
		if !sameStringSet(got, want) {
			c.rulef("flow-rule-anchor", "%s: rule %s used_by %v must equal operations %v", rel, ruleID, got, want)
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
			if !have[field] {
				covered = false
				missing = append(missing, field)
			}
		}
		if covered {
			continue
		}
	}
	return missing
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
		next, ok := c.resolveTypeField(typ, name, whenFormula{}, "", "flow")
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
	service string
	step    string
	out     string
	path    string
}

// parseFlowStepValue 拆 step.<id>.output.<output>[.<path>]。
func parseFlowStepValue(value string) (flowStepRef, bool) {
	if rest, ok := strings.CutPrefix(value, "cap.services."); ok {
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
		return flowStepRef{service: "cap.services." + service, step: parts[0], out: out, path: path}, true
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

// splitFlowRoot 拆 input 路径的根名与剩余字段。
func splitFlowRoot(path string) (string, string) {
	if idx := strings.IndexByte(path, '.'); idx >= 0 {
		return path[:idx], path[idx+1:]
	}
	return path, ""
}

func equalStrings(a, b []string) bool {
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

// checkFlowOperationIO 校验 operation.params/returns 与协议/服务签名一致。
func (c *Checker) checkFlowOperationIO(where string, operation map[string]any, closure map[string]bool) {
	paramTypes := map[string]string{}
	returnFields := map[string]string{}
	returnNames := map[string]bool{}
	for svc := range closure {
		for name, typ := range c.pageParamTypes[svc] {
			paramTypes[name] = typ
		}
		returnNames["err"] = true
		for name, rt := range c.methodReturns[svc] {
			returnNames[name] = true
			c.collectTypeFields(rt.typ, returnFields, map[string]bool{})
		}
	}
	seen := map[string]bool{}
	for _, raw := range asList(operation["params"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("flow-operation-io", "%s: duplicate param name %s", where, name)
		}
		seen[name] = true
		typ, ok := paramTypes[name]
		if !ok {
			c.rulef("flow-operation-io", "%s: param %s is not a parameter or object field of any service in the operation call chain", where, name)
			continue
		}
		if declared := stringValue(item["type"]); declared != "" && typ != "" && !c.pageTypeCompatible(declared, typ) {
			c.rulef("flow-operation-io", "%s: param %s type %s does not match service type %s", where, name, declared, typ)
		}
	}
	seen = map[string]bool{}
	for _, raw := range asList(operation["returns"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("flow-operation-io", "%s: duplicate return name %s", where, name)
		}
		seen[name] = true
		typ, ok := returnFields[name]
		if !ok && returnNames[name] {
			ok = true
			typ = ""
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

// checkPageRuleGuards 校验页面动作的 available_when.rules 已绑定到对应 operation。
func (c *Checker) checkPageRuleGuards() {
	for pageID, page := range c.pages {
		for name, action := range page.Actions {
			if len(action.Guards) == 0 {
				continue
			}
			if action.Operation == "" {
				c.rulef("page-action-lifecycle", "contracts/features/pages: action %s.%s available_when.rules has no owning flow operation", pageID, name)
				continue
			}
			flowID, operationID := splitFlowOperation(action.Operation)
			for _, ruleID := range action.Guards {
				if !c.flowOperationRules[flowID][operationID][ruleID] {
					c.rulef("page-action-lifecycle", "contracts/features/pages: action %s.%s available_when.rules %s is not in operation %s", pageID, name, ruleID, action.Operation)
				}
			}
		}
	}
}

// splitFlowOperation 把 feature.flows.<flow>.operations.<operation> 拆成 flow 与 operation。
func splitFlowOperation(owner string) (string, string) {
	idx := strings.LastIndex(owner, ".operations.")
	if idx < 0 {
		return owner, ""
	}
	return owner[:idx], owner[idx+len(".operations."):]
}

// checkFeatureDataBoundary 强制只有 features/scenarios 可以引用 data 持久化对象。
func (c *Checker) checkFeatureDataBoundary() {
	for _, file := range walkYAML(c.root, "contracts/features") {
		rel := relPath(c.root, file)
		if strings.Contains(rel, "/scenarios/") {
			continue
		}
		doc, err := loadYAML(file)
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
			c.rulef("flow-data-boundary", "%s: %s references %s; only features/scenarios/** may reference data.*", rel, path, node)
		}
	}
}

var dataBoundaryProseKeys = map[string]bool{
	"assert": true, "description": true, "do_not": true, "given": true,
	"summary": true, "text": true, "then": true, "when": true,
}
