// flows.go 校验 feature.flows：流水线、operation 的 I/O 与规则组装、
// 分层步骤的数据流、页面动作反向认领、规则分层与场景验证。
package check

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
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
	ID        string
	Layer     string
	Rules     []flowOperationRule
	Protocols []string
	Input     []flowStepInput
	Output    []flowStepOutput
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
	c.flowRules = map[string]map[string]bool{}
	c.flowRuleLayers = map[string]map[string]map[string]bool{}
	c.flowRuleDocs = map[string]map[string]map[string]any{}
	c.flowRuleImpl = map[string]map[string][]string{}
	c.ruleLayerIndex = map[string]map[string]bool{}
	c.ruleImplIndex = map[string][]string{}
	c.flowOperationRules = map[string]map[string]map[string]bool{}
	c.flowOperationProtocols = map[string]map[string]map[string]bool{}
	c.flowOperationInputs = map[string]map[string]map[string]bool{}
	c.pageActionOwners = map[string]string{}
	pages := c.loadPageIndex()
	scenarioRules := c.scenarioRuleIndex()
	ruleOwners := map[string]string{}
	ruleOperations := map[string][]string{}
	protocolOwner := map[string][2]string{}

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
		c.flowRules[fileID] = map[string]bool{}
		c.flowRuleLayers[fileID] = map[string]map[string]bool{}
		c.flowRuleDocs[fileID] = map[string]map[string]any{}
		c.flowRuleImpl[fileID] = map[string][]string{}
		c.flowOperationRules[fileID] = map[string]map[string]bool{}
		c.flowOperationProtocols[fileID] = map[string]map[string]bool{}
		c.flowOperationInputs[fileID] = map[string]map[string]bool{}

		rules := map[string]bool{}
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
			layers := map[string]bool{}
			for _, layer := range stringList(item["layers"]) {
				layers[layer] = true
			}
			c.flowRuleLayers[fileID][id] = layers
			c.flowRuleImpl[fileID][id] = stringList(item["implemented_by"])
			c.ruleLayerIndex[id] = layers
			c.ruleImplIndex[id] = stringList(item["implemented_by"])
		}
		c.flowRules[fileID] = rules
		c.checkFlowRuleVerification(rel, doc, scenarioRules)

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

		usedRules := map[string]bool{}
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
			for _, step := range steps {
				for _, rule := range step.Rules {
					ruleID := rule.Rule
					if ruleID == "" {
						continue
					}
					if _, ok := stepRuleSet[ruleID]; !ok {
						stepRuleSet[ruleID] = true
					}
					usedRules[ruleID] = true
					if !containsStringValue(ruleOperations[ruleID], operationKey) {
						ruleOperations[ruleID] = append(ruleOperations[ruleID], operationKey)
					}
				}
			}
			c.flowOperationRules[fileID][operationID] = stepRuleSet

			kindInputs := map[string]string{}
			kindInputRequired := map[string]bool{}
			kindInputIDs := map[string]bool{}
			for _, rawIn := range asList(item["input"]) {
				in, _ := asMap(rawIn)
				name := stringValue(in["id"])
				if name == "" {
					continue
				}
				if kindInputIDs[name] {
					c.rulef("flow-operation-io", "%s: duplicate input name %s", where, name)
				}
				kindInputIDs[name] = true
				kindInputs[name] = stringValue(in["type"])
				kindInputRequired[name], _ = in["required"].(bool)
			}
			c.flowOperationInputs[fileID][operationID] = kindInputIDs

			protocols := map[string]bool{}
			for _, step := range steps {
				for _, opID := range step.Protocols {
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
			c.checkFlowStepIO(where, item, kindInputs, kindInputRequired, steps, closure)
			c.checkFlowOperationRules(where, fileID, operationID, steps, closure, rules)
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
		for ruleID := range rules {
			if !usedRules[ruleID] {
				c.rulef("flow-rule-usage", "%s: rule %s is not referenced by any step.rules", rel, ruleID)
			}
		}
		c.checkFlowRuleImplementation(rel, fileID, rules)
	}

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
				if !c.flowRuleLayers[flowID][ruleID]["frontend"] {
					c.rulef("flow-operation-rules", "contracts/features/pages: action %s.%s rule %s does not declare layer frontend", pageID, actionName, ruleID)
				}
			}
			// 页面动作传递的每个参数都必须是该 operation 声明的业务入参。
			inputs := c.flowOperationInputs[flowID][operationID]
			for _, call := range action.Calls {
				for name := range call.Params {
					if !inputs[name] {
						c.rulef("flow-operation-io", "contracts/features/pages: action %s.%s param %s is not declared in operation %s input", pageID, actionName, name, action.Operation)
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
					c.rulef("flow-operation-io", "contracts/features/pages: source %s.%s param %s is not declared in operation input", pageID, sourceName, name)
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
	// 规则分层职责：backend 必须有实现；frontend 必须被页面动作引用。
	for flowID, rules := range c.flowRuleLayers {
		for ruleID, layers := range rules {
			if layers["backend"] && len(c.flowRuleImpl[flowID][ruleID]) == 0 {
				c.rulef("flow-rule-usage", "contracts/features/flows/%s: backend rule %s requires non-empty implemented_by", flowID, ruleID)
			}
			if layers["frontend"] && !c.pageRuleReferenced(ruleID) {
				c.rulef("flow-rule-usage", "contracts/features/flows/%s: frontend rule %s is not referenced by any page action rules/available_when.rules", flowID, ruleID)
			}
			if len(c.flowRuleImpl[flowID][ruleID]) > 0 && !layers["backend"] {
				c.rulef("flow-rule-usage", "contracts/features/flows/%s: rule %s has implementations but does not declare backend layer", flowID, ruleID)
			}
			if layers["backend"] && len(c.flowRuleImpl[flowID][ruleID]) > 0 {
				impls := map[string]bool{}
				for _, impl := range c.flowRuleImpl[flowID][ruleID] {
					impls[impl] = true
				}
				reachable := map[string]bool{}
				for _, operationKey := range ruleOperations[ruleID] {
					kindFlow, operationID := splitFlowOperation(operationKey)
					for svc := range c.serviceClosure(c.flowOperationProtocols[kindFlow][operationID]) {
						reachable[svc] = true
					}
				}
				found := false
				for impl := range impls {
					if reachable[impl] {
						found = true
						break
					}
				}
				if !found {
					c.rulef("flow-rule-usage", "contracts/features/flows/%s: backend rule %s is not implemented by any service in its operations' call chains", flowID, ruleID)
				}
			}
		}
	}
	c.checkPageRuleGuards()
}

// parseFlowStepRules 解析 step.rules 的有序规则引用。
func (c *Checker) parseFlowStepRules(where, stepID string, step map[string]any) ([]flowOperationRule, map[string]bool) {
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
		impl := stringList(item["implemented_by"])
		for _, svc := range impl {
			if _, ok := c.methodReturns[svc]; !ok {
				c.rulef("flow-operation-rules", "%s.steps.%s: rule %s implemented_by %s is not a declared service", where, stepID, ruleID, svc)
			}
		}
		out = append(out, flowOperationRule{Rule: ruleID, ImplementedBy: impl})
	}
	return out, seen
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
		layer := stringValue(item["layer"])
		switch layer {
		case "frontend":
			if !flowFrontendStepID.MatchString(id) {
				c.rulef("flow-operation-steps", "%s.steps.%s: frontend step id must be camelCase local function name", where, id)
			}
		case "backend":
			if !flowBackendStepID.MatchString(id) {
				c.rulef("flow-operation-steps", "%s.steps.%s: backend step id must be snake_case", where, id)
			}
		default:
			c.rulef("flow-operation-steps", "%s.steps.%s: layer must be frontend/backend", where, id)
		}
		stepRules, _ := c.parseFlowStepRules(where, id, item)
		step := flowStep{
			ID:        id,
			Layer:     layer,
			Rules:     stepRules,
			Protocols: stringList(item["protocols"]),
		}
		if layer == "frontend" && len(step.Protocols) > 0 {
			c.rulef("flow-operation-steps", "%s.steps.%s: frontend step must not declare protocols", where, id)
		}
		if len(step.Rules) == 0 {
			c.rulef("flow-operation-steps", "%s.steps.%s: step requires non-empty rules", where, id)
		}
		if len(step.Protocols) > 1 {
			c.rulef("flow-operation-steps", "%s.steps.%s: step allows at most one protocol", where, id)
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
func (c *Checker) checkFlowStepIO(where string, operation map[string]any, kindInputs map[string]string, kindInputRequired map[string]bool, steps []flowStep, closure map[string]bool) {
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
	for _, raw := range asList(operation["output"]) {
		o, _ := asMap(raw)
		name := stringValue(o["id"])
		value := stringValue(o["value"])
		typ := stringValue(o["type"])
		if name == "err" {
			errCount++
			if typ != "error" {
				c.rulef("flow-step-io", "%s: output err type must be error", where)
			}
			if value != "" {
				c.rulef("flow-step-io", "%s: output err must not declare value", where)
			}
			continue
		}
		if value == "" {
			c.rulef("flow-step-io", "%s: output %s requires value", where, name)
			continue
		}
		if strings.HasPrefix(value, "operation.input.") {
			root, rest := splitFlowRoot(strings.TrimPrefix(value, "operation.input."))
			rootType, ok := kindInputs[root]
			if !ok {
				c.rulef("flow-step-io", "%s: output %s references unknown input %s", where, name, root)
				continue
			}
			consumedInputs[root] = true
			sourceType := rootType
			if rest != "" {
				resolved, err := c.flowPathType(rootType, rest)
				if err != nil {
					c.rulef("flow-step-io", "%s: output %s value %s: %v", where, name, value, err)
					continue
				}
				sourceType = resolved
			}
			if typ != "" && sourceType != "" && !c.pageTypeCompatible(typ, sourceType) {
				c.rulef("flow-step-io", "%s: output %s type %s does not match value %s type %s", where, name, typ, value, sourceType)
			}
			continue
		}
		ref, ok := parseFlowStepValue(value)
		if !ok {
			c.rulef("flow-step-io", "%s: output %s value %s is not a step/input reference", where, name, value)
			continue
		}
		rootType, ok := stepOutputs[ref.step][ref.out]
		if !ok {
			c.rulef("flow-step-io", "%s: output %s references unknown step output %s", where, name, value)
			continue
		}
		consumedOutputs[ref.step+"."+ref.out] = true
		sourceType := rootType
		if ref.path != "" {
			resolved, err := c.flowPathType(rootType, ref.path)
			if err != nil {
				c.rulef("flow-step-io", "%s: output %s value %s: %v", where, name, value, err)
				continue
			}
			sourceType = resolved
		}
		if typ != "" && sourceType != "" && !c.pageTypeCompatible(typ, sourceType) {
			c.rulef("flow-step-io", "%s: output %s type %s does not match value %s type %s", where, name, typ, value, sourceType)
		}
	}
	if errCount > 1 {
		c.rulef("flow-step-io", "%s: output err may appear at most once", where)
	}

	for i, step := range steps {
		for _, in := range step.Input {
			var sourceType string
			switch {
			case strings.HasPrefix(in.Value, "operation.input."):
				root, rest := splitFlowRoot(strings.TrimPrefix(in.Value, "operation.input."))
				rootType, ok := kindInputs[root]
				if !ok {
					c.rulef("flow-step-io", "%s.steps.%s: input %s references unknown operation input %s", where, step.ID, in.ID, root)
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
				rootType, ok := stepOutputs[ref.step][ref.out]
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
			default:
				c.rulef("flow-step-io", "%s.steps.%s: input %s value must start with operation.input. or step.", where, step.ID, in.ID)
				continue
			}

			if len(step.Protocols) == 0 {
				continue
			}
			opID := step.Protocols[0]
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
			if strings.HasPrefix(in.Value, "operation.input.") {
				root, _ := splitFlowRoot(strings.TrimPrefix(in.Value, "operation.input."))
				if required, ok := c.serviceInputFieldRequired(op.Service, in.ID); ok {
					opRequired := kindInputRequired[root]
					if required != opRequired {
						c.rulef("flow-step-io", "%s.steps.%s: input %s is required=%v in operation but required=%v in %s", where, step.ID, in.ID, opRequired, required, op.Service)
					}
				}
			}
		}

		if len(step.Protocols) == 0 {
			continue
		}
		opID := step.Protocols[0]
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

	for name := range kindInputs {
		if !consumedInputs[name] {
			c.rulef("flow-step-io", "%s: operation input %s is not consumed by any step", where, name)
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
func (c *Checker) checkFlowOperationRules(where, fileID, operationID string, steps []flowStep, closure map[string]bool, flowRules map[string]bool) {
	declared := map[string][]string{}
	for _, step := range steps {
		if len(step.Rules) == 0 {
			c.rulef("flow-operation-rules", "%s.steps.%s: step requires non-empty rules", where, step.ID)
		}
		for _, rule := range step.Rules {
			ruleID := rule.Rule
			if ruleID == "" {
				continue
			}
			if !flowRules[ruleID] {
				c.rulef("flow-operation-rules", "%s.steps.%s: rule %s is not declared in flow", where, step.ID, ruleID)
				continue
			}
			layers := c.flowRuleLayers[fileID][ruleID]
			if step.Layer == "frontend" && !layers["frontend"] {
				c.rulef("flow-operation-rules", "%s.steps.%s: frontend step rule %s must declare frontend layer", where, step.ID, ruleID)
			}
			if step.Layer == "backend" && !layers["backend"] {
				c.rulef("flow-operation-rules", "%s.steps.%s: backend step rule %s must declare backend layer", where, step.ID, ruleID)
			}
			if _, ok := declared[ruleID]; !ok {
				declared[ruleID] = rule.ImplementedBy
			}
			if doc := c.flowRuleDocs[fileID][ruleID]; doc != nil {
				c.checkFlowRuleTargets(where, step.ID, doc, closure)
			}
			if c.serviceRules != nil {
				var want []string
				if step.Layer != "frontend" {
					for svc := range closure {
						if c.serviceRules[svc][ruleID] {
							want = append(want, svc)
						}
					}
					sort.Strings(want)
				}
				got := append([]string(nil), rule.ImplementedBy...)
				sort.Strings(got)
				if !equalStrings(got, want) {
					c.rulef("flow-operation-rule-anchor", "%s.steps.%s: rule %s implemented_by %v must equal carrier implementations %v", where, step.ID, ruleID, rule.ImplementedBy, want)
				}
			}
		}
	}

	if c.serviceRules != nil {
		for svc := range closure {
			for ruleID := range c.serviceRules[svc] {
				if _, ok := declared[ruleID]; !ok {
					c.rulef("flow-operation-rules", "%s: service %s implements rule %s outside step.rules", where, svc, ruleID)
				}
			}
		}
	}

	frontend := c.operationFrontendRules(fileID, operationID)
	for ruleID := range frontend {
		if _, ok := declared[ruleID]; !ok {
			c.rulef("flow-operation-rules", "%s: page action rule %s is not declared in any step.rules", where, ruleID)
		}
	}
	for ruleID := range declared {
		implemented := false
		if c.serviceRules != nil {
			for svc := range closure {
				if c.serviceRules[svc][ruleID] {
					implemented = true
					break
				}
			}
		}
		if implemented || frontend[ruleID] {
			continue
		}
		c.rulef("flow-operation-rules", "%s: rule %s is not implemented by any step carrier or page action", where, ruleID)
	}
}

// checkFlowRuleTargets 校验规则目标落在 operation 的 service/实体闭包内。
func (c *Checker) checkFlowRuleTargets(where, stepID string, rule map[string]any, closure map[string]bool) {
	if c.serviceQueryClosure == nil {
		return
	}
	entities := c.operationEntitySet(closure)
	checkEntity := func(entity, label string) {
		if entity == "" || c.entities[entity] == nil || entities[entity] {
			return
		}
		c.rulef("flow-rule-target", "%s.steps.%s: %s entity %s is not in operation service/table closure", where, stepID, label, entity)
	}
	kind, _ := rule["kind"].(string)
	switch kind {
	case "constraint":
		checkEntity(stringValue(rule["entity"]), "constraint")
	case "policy":
		for _, raw := range asList(rule["decision"]) {
			decision, _ := asMap(raw)
			effect := stringValue(decision["effect"])
			switch effect {
			case "call":
				service := stringValue(decision["service"])
				if service != "" && !closure[service] {
					c.rulef("flow-rule-target", "%s.steps.%s: policy call service %s is not in operation closure", where, stepID, service)
				}
			case "set", "normalize":
				field := stringValue(decision["field"])
				if entity := entityOfField(field); entity != "" {
					checkEntity(entity, effect)
				}
				for _, rawAlso := range asList(decision["also"]) {
					if entity := entityOfField(stringValue(rawAlso)); entity != "" {
						checkEntity(entity, effect+" also")
					}
				}
			case "record", "create", "revoke", "forbid":
				checkEntity(stringValue(decision["entity"]), effect)
			}
		}
	}
}

// operationEntitySet 返回 operation 的 service 查询链覆盖的实体。
// 只看 query targets/writes；validation-only 实体由 entity-validation-used-by 保证其 service step 查询该表。
func (c *Checker) operationEntitySet(closure map[string]bool) map[string]bool {
	tables := map[string]bool{}
	for svc := range closure {
		for qid := range c.serviceQueryClosure[svc] {
			q := c.queries[qid]
			if q == nil {
				continue
			}
			for _, table := range q.Targets {
				tables[table] = true
			}
			for _, table := range q.Writes {
				tables[table] = true
			}
		}
	}
	out := map[string]bool{}
	for id, entity := range c.entities {
		for _, table := range entity.Tables {
			if tables[table] {
				out[id] = true
				break
			}
		}
	}
	return out
}

// entityOfField 从 data.entities.<e>.fields.<f> 提取实体 ID。
func entityOfField(field string) string {
	const prefix = "data.entities."
	const marker = ".fields."
	if !strings.HasPrefix(field, prefix) {
		return ""
	}
	if idx := strings.Index(field, marker); idx > len(prefix) {
		return field[:idx]
	}
	return ""
}

// checkFlowRuleImplementation 校验 flow 规则的 implemented_by 与 service steps 完全一致。
func (c *Checker) checkFlowRuleImplementation(rel, fileID string, rules map[string]bool) {
	if c.serviceRules == nil {
		return
	}
	for ruleID := range rules {
		var want []string
		for svc, serviceRules := range c.serviceRules {
			if serviceRules[ruleID] {
				want = append(want, svc)
			}
		}
		sort.Strings(want)
		got := append([]string(nil), c.flowRuleImpl[fileID][ruleID]...)
		sort.Strings(got)
		if !equalStrings(got, want) {
			c.rulef("flow-rule-anchor", "%s: rule %s implemented_by %v must equal service steps %v", rel, ruleID, got, want)
		}
	}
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

// flowPathType 解析 input/step 值中的嵌套字段类型。
func (c *Checker) flowPathType(rootType, path string) (string, error) {
	typ := rootType
	for _, segment := range strings.Split(path, ".") {
		if segment == "" {
			continue
		}
		next, ok := c.resolveTypeField(typ, segment, whenFormula{}, "", "flow")
		if !ok {
			return "", fmt.Errorf("unknown field %s of %s", segment, typ)
		}
		typ = next
	}
	return typ, nil
}

type flowStepRef struct {
	step string
	out  string
	path string
}

// parseFlowStepValue 拆 step.<id>.<output>[.<path>]。
func parseFlowStepValue(value string) (flowStepRef, bool) {
	rest, ok := strings.CutPrefix(value, "step.")
	if !ok {
		return flowStepRef{}, false
	}
	parts := strings.SplitN(rest, ".", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return flowStepRef{}, false
	}
	ref := flowStepRef{step: parts[0], out: parts[1]}
	if len(parts) == 3 {
		ref.path = parts[2]
	}
	return ref, true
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

// pageRuleReferenced 判断规则是否被任意页面动作的 rules/available_when.rules 引用。
func (c *Checker) pageRuleReferenced(ruleID string) bool {
	for _, page := range c.pages {
		for _, action := range page.Actions {
			if containsStringValue(action.Rules, ruleID) || containsStringValue(action.Guards, ruleID) {
				return true
			}
		}
	}
	return false
}

// operationFrontendRules 返回绑定到指定 operation 的页面动作规则集合。
func (c *Checker) operationFrontendRules(flowID, operationID string) map[string]bool {
	out := map[string]bool{}
	owner := flowID + ".operations." + operationID
	for _, page := range c.pages {
		for _, action := range page.Actions {
			if action.Operation != owner {
				continue
			}
			for _, ruleID := range action.Rules {
				out[ruleID] = true
			}
			for _, ruleID := range action.Guards {
				out[ruleID] = true
			}
		}
	}
	return out
}

// operationPageRuleReferenced 判断规则是否被绑定到指定 operation 的页面动作引用。
func (c *Checker) operationPageRuleReferenced(flowID, operationID, ruleID string) bool {
	return c.operationFrontendRules(flowID, operationID)[ruleID]
}

// checkFlowOperationIO 校验 operation.input/output 与协议/服务签名一致。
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
	for _, raw := range asList(operation["input"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("flow-operation-io", "%s: duplicate input name %s", where, name)
		}
		seen[name] = true
		typ, ok := paramTypes[name]
		if !ok {
			c.rulef("flow-operation-io", "%s: input %s is not a parameter or object field of any service in the operation call chain", where, name)
			continue
		}
		if declared := stringValue(item["type"]); declared != "" && typ != "" && !c.pageTypeCompatible(declared, typ) {
			c.rulef("flow-operation-io", "%s: input %s type %s does not match service type %s", where, name, declared, typ)
		}
	}
	seen = map[string]bool{}
	for _, raw := range asList(operation["output"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("flow-operation-io", "%s: duplicate output name %s", where, name)
		}
		seen[name] = true
		typ, ok := returnFields[name]
		if !ok && returnNames[name] {
			ok = true
			typ = ""
		}
		if !ok {
			c.rulef("flow-operation-io", "%s: output %s is not a return name or returned field of any service in the operation call chain", where, name)
			continue
		}
		if declared := stringValue(item["type"]); declared != "" && typ != "" && !c.pageTypeCompatible(declared, typ) {
			c.rulef("flow-operation-io", "%s: output %s type %s does not match service type %s", where, name, declared, typ)
		}
	}
}

// scenarioRuleIndex 建立 scenario item ID → 显式覆盖的规则集合。
func (c *Checker) scenarioRuleIndex() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, dir := range []string{"contracts/features/scenarios/protocols/http", "contracts/features/scenarios/pages"} {
		for _, file := range walkYAML(c.root, dir) {
			doc, err := loadYAML(file)
			if err != nil {
				continue
			}
			fileID, _ := doc["id"].(string)
			for _, raw := range asList(doc["scenarios"]) {
				item, _ := asMap(raw)
				name, _ := item["id"].(string)
				if fileID == "" || name == "" {
					continue
				}
				set := map[string]bool{}
				for _, rawStep := range asList(item["steps"]) {
					step, _ := asMap(rawStep)
					for _, rawRule := range asList(step["rules"]) {
						if ruleID, _ := rawRule.(string); ruleID != "" {
							set[ruleID] = true
						}
					}
				}
				out[fileID+"."+name] = set
			}
		}
	}
	return out
}

// checkFlowRuleVerification 强制 policy/invariant 与 scenario 或测试文件关联。
func (c *Checker) checkFlowRuleVerification(rel string, doc map[string]any, scenarioRules map[string]map[string]bool) {
	if _, err := os.Stat(filepath.Join(c.root, "scripts/cmd")); err != nil {
		if c.allowMissingRuleTests {
			return
		}
		c.rulef("flow-rule-verified", "%s: test toolchain is missing; only contract fixtures may set AllowMissingRuleTests", rel)
		return
	}
	for _, raw := range asList(doc["rules"]) {
		item, _ := asMap(raw)
		kind, _ := item["kind"].(string)
		if kind != "policy" && kind != "invariant" {
			continue
		}
		ruleID, _ := item["id"].(string)
		verified := asList(item["verified_by"])
		if len(verified) == 0 {
			c.rulef("flow-rule-verified", "%s: %s %s requires verified_by (scenario or test file)", rel, kind, ruleID)
			continue
		}
		for _, rawRef := range verified {
			ref, _ := rawRef.(string)
			switch {
			case strings.HasPrefix(ref, "scenario.protocols.http.") || strings.HasPrefix(ref, "scenario.pages."):
				if !scenarioRules[ref][ruleID] {
					c.rulef("flow-rule-verified", "%s: %s %s is not listed in %s steps[].rules", rel, kind, ruleID, ref)
				}
			case strings.HasPrefix(ref, "scripts/cmd/internal/check/"):
				b, err := os.ReadFile(filepath.Join(c.root, ref))
				if err != nil {
					c.rulef("flow-rule-verified", "%s: %s %s references missing test file %s", rel, kind, ruleID, ref)
					continue
				}
				registry := ""
				switch kind {
				case "policy":
					registry = "policyExpectations"
				case "invariant":
					registry = "invariantAssertions"
				}
				keys, ok := registryKeys(string(b), registry)
				if !ok {
					c.rulef("flow-rule-verified", "%s: %s %s test file %s must declare %s", rel, kind, ruleID, ref, registry)
					continue
				}
				if !keys[ruleID] {
					c.rulef("flow-rule-verified", "%s: %s %s is not a key in %s (%s)", rel, kind, ruleID, registry, ref)
				}
			default:
				c.rulef("flow-rule-verified", "%s: %s %s has invalid verified_by %s", rel, kind, ruleID, ref)
			}
		}
	}
}

// registryKeys 读取测试文件中的 map[string]... 变量键集合，用于确认规则确实进入行为注册表。
func registryKeys(content, varName string) (map[string]bool, bool) {
	f, err := parser.ParseFile(token.NewFileSet(), "test.go", content, 0)
	if err != nil {
		return nil, false
	}
	var keys map[string]bool
	ast.Inspect(f, func(n ast.Node) bool {
		decl, ok := n.(*ast.GenDecl)
		if !ok || decl.Tok != token.VAR {
			return true
		}
		for _, spec := range decl.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if name.Name != varName || i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.CompositeLit)
				if !ok {
					continue
				}
				keys = map[string]bool{}
				for _, elt := range lit.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					basic, ok := kv.Key.(*ast.BasicLit)
					if !ok || basic.Kind != token.STRING {
						continue
					}
					keys[strings.Trim(basic.Value, `"`)] = true
				}
			}
		}
		return true
	})
	return keys, keys != nil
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
	"summary": true, "then": true, "when": true,
}
