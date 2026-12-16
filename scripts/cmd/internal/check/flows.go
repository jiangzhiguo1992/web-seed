// flows.go 校验 feature.flows：流水线、operation 的 params/returns 与规则组装、
// 分层步骤的数据流、页面动作反向认领、规则/错误/页面反向索引。
package check

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

var (
	flowFrontendStepID = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	flowBackendStepID  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// flowStep 是 operation 内的一个业务步骤。
type flowRuleDecl struct {
	rel      string
	fileID   string
	rules    map[string]bool
	ruleDocs map[string]map[string]any
}

type flowStep struct {
	ID        string
	Kind      string
	Rules     []flowOperationRule
	Operation string
	Protocol  string
	Input     []flowStepInput
	Output    []flowStepOutput
	Errors    []flowStepError
	When      []flowStepWhen
	Goto      string
}

type flowStepWhen struct {
	Input string
	Expr  string
	Goto  string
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

type flowOperationRule struct {
	Rule          string
	ImplementedBy []string
}

// checkFeatureFlows 校验流程结构，并建立 scenario 校验所需的 flow 索引。
// flowStepKindFields 是流程 step 的 kind→专属字段；公共字段由 checkStepKindFields 统一放行。
var flowStepKindFields = map[string][]string{
	"frontend": {"operation"},
	"backend":  {"protocol"},
	"when":     {"when"},
}

var flowStepCommonFields = map[string]bool{
	"id": true, "summary": true, "kind": true, "input": true,
	"output": true, "errors": true, "rules": true, "goto": true,
}

func (c *Checker) checkFeatureFlows() {
	schema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		c.rulef("schema.load", "load feature.flows schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	if operations, ok := contractspec.FindField(schema.Fields, "operations"); ok {
		if steps, ok := contractspec.FindField(operations.ItemFields, "steps"); ok {
			c.checkStepKindFields("feature.flows", steps, flowStepCommonFields, flowStepKindFields)
		} else {
			c.rulef("schema.types", "feature.flows: operations.item_fields.steps is missing")
		}
	} else {
		c.rulef("schema.types", "feature.flows: fields.operations is missing")
	}
	c.flowIDs = map[string]bool{}
	c.flowOperations = map[string]map[string]bool{}
	c.flowOperationRules = map[string]map[string]map[string]bool{}
	c.flowOperationBackend = map[string]map[string]map[string]bool{}
	c.flowOperationProtocols = map[string]map[string]map[string]bool{}
	c.flowOwnerClient = map[string]string{}
	c.flowOpParams = map[string]map[string]string{}
	c.flowOpParamRequired = map[string]map[string]bool{}
	c.flowOpParamNullable = map[string]map[string]bool{}
	c.flowOpReturns = map[string]map[string]returnType{}
	c.loadPageIndex()
	operationConsumers := c.pageOperationConsumers()
	ruleOwners := map[string]string{}
	ruleSteps := map[string][]string{}
	usedRules := map[string]bool{}
	flowRuleIDs := map[string]bool{}
	var ruleDecls []flowRuleDecl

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

	flowPipelines, flowOperations, flowRel := c.loadFlowPipelines(schema)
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
		if fileID == "" {
			continue
		}
		c.flowIDs[fileID] = true
		c.flowOperations[fileID] = map[string]bool{}
		c.flowOperationRules[fileID] = map[string]map[string]bool{}
		c.flowOperationBackend[fileID] = map[string]map[string]bool{}
		c.flowOperationProtocols[fileID] = map[string]map[string]bool{}

		rules := map[string]bool{}
		ruleDocs := map[string]map[string]any{}
		for _, raw := range asList(doc["rules"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			ruleOwners[id] = rel
			rules[id] = true
			ruleDocs[id] = item
		}

		operations := asList(doc["operations"])
		operationIDs := map[string]bool{}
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
			c.checkFlowGoto(where, steps)
			stepRuleSet := map[string]bool{}
			backendRules := map[string]bool{}
			for _, step := range steps {
				for _, rule := range step.Rules {
					ruleID := rule.Rule
					if ruleID == "" {
						continue
					}
					stepRuleSet[ruleID] = true
					usedRules[ruleID] = true
					if step.Kind != "frontend" && step.Kind != "when" {
						backendRules[ruleID] = true
					}
					flowStepID := fileID + ".operations." + operationID + ".steps." + step.ID
					if !containsString(ruleSteps[ruleID], flowStepID) {
						ruleSteps[ruleID] = append(ruleSteps[ruleID], flowStepID)
					}
					for _, source := range rule.ImplementedBy {
						if source != "" && source != "self" && !containsString(ruleSteps[ruleID], source) {
							ruleSteps[ruleID] = append(ruleSteps[ruleID], source)
						}
					}
				}
			}
			c.flowOperationRules[fileID][operationID] = stepRuleSet
			c.flowOperationBackend[fileID][operationID] = backendRules
			paramTypes := map[string]string{}
			paramRequired := map[string]bool{}
			paramNullable := map[string]bool{}
			for _, rawIn := range asList(item["params"]) {
				in, _ := asMap(rawIn)
				name := stringValue(in["id"])
				if name == "" {
					continue
				}
				paramTypes[name] = stringValue(in["type"])
				_, hasDefault := in["default"]
				declaredNullable := boolValue(in["nullable"])
				paramRequired[name] = !hasDefault
				paramNullable[name] = declaredNullable
				c.checkDefaultType(fmt.Sprintf("%s.params.%s", where, name), in["default"], stringValue(in["type"]))
				if hasDefault {
					c.checkDefaultNullable(fmt.Sprintf("%s.params.%s", where, name), in["default"], declaredNullable)
				}
			}

			c.flowOpParams[operationKey] = paramTypes
			c.flowOpParamRequired[operationKey] = paramRequired
			c.flowOpParamNullable[operationKey] = paramNullable
			returns := map[string]returnType{}
			for _, raw := range asList(item["returns"]) {
				o, _ := asMap(raw)
				name := stringValue(o["id"])
				if name == "" || name == "err" {
					continue
				}
				returns[name] = returnType{typ: stringValue(o["type"]), nullable: boolValue(o["nullable"])}
			}
			c.flowOpReturns[operationKey] = returns

			protocols := map[string]bool{}
			for _, step := range steps {
				if step.Protocol != "" {
					opID := step.Protocol
					if _, ok := c.httpOps[opID]; !ok {
						c.rulef("flow-operation-steps", "%s.steps.%s: unknown operation %s", where, step.ID, opID)
						continue
					}
					protocols[opID] = true
				}
			}
			if len(protocols) == 0 {
				c.rulef("flow-operation-steps", "%s: operation requires at least one protocol across steps", where)
			}
			c.flowOperationProtocols[fileID][operationID] = protocols
			closure := c.serviceClosure(protocols)
			c.checkFlowOperationIO(where, item, closure)
			c.checkFlowStepIO(where, item, paramTypes, paramRequired, paramNullable, steps, closure)
			c.checkFlowOperationRules(where, steps, closure, flowRuleIDs)
			c.checkFlowOperationUsedBy(where, item, operationConsumers[operationKey], protocols)
			operationProtocol := ""
			for stepID := range protocols {
				if operationProtocol == "" {
					operationProtocol = stepID
				} else if operationProtocol != stepID {
					operationProtocol = "\x00multi"
				}
			}
			c.checkFlowOperationErrors(where, fileID, operationID, steps, closure, operationProtocol)
		}

		info, _ := asMap(doc["info"])
		if info == nil {
			c.rulef("flow-structure", "%s: info is required", rel)
		}
		fileProtocols := map[string]bool{}
		for operationID := range operationIDs {
			for protocol := range c.flowOperationProtocols[fileID][operationID] {
				fileProtocols[protocol] = true
			}
		}
		fileOwnerClient, _ := doc["owner_client"].(string)
		c.flowOwnerClient[fileID] = fileOwnerClient
		for _, protocol := range sortedKeys(fileProtocols) {
			op, ok := c.httpOps[protocol]
			if !ok {
				continue
			}
			if op.OwnerClient != "" && op.OwnerClient != fileOwnerClient {
				c.rulef("flow-info", "%s: protocol %s belongs to %s, but the flow belongs to %s", rel, protocol, op.OwnerClient, fileOwnerClient)
			}
		}
		if info != nil {
			expectedPages := map[string]bool{}
			for operation, consumers := range c.pageOperationConsumers() {
				if !strings.HasPrefix(operation, fileID+".operations.") {
					continue
				}
				for _, consumer := range consumers {
					if pageID, _, _, ok := splitPageActionStep(consumer); ok {
						expectedPages[pageID] = true
					}
				}
			}
			declaredProtocols := stringSet(asList(info["protocols"]))
			if !sameSet(declaredProtocols, fileProtocols) {
				c.rulef("flow-info", "%s: info.protocols must be %v, got %v", rel, sortedKeys(fileProtocols), sortedKeys(declaredProtocols))
			}
			declaredPages := stringSet(asList(info["pages"]))
			if !sameSet(declaredPages, expectedPages) {
				c.rulef("flow-info", "%s: info.pages must be %v, got %v", rel, sortedKeys(expectedPages), sortedKeys(declaredPages))
			}
		}
		ruleDecls = append(ruleDecls, flowRuleDecl{rel: rel, fileID: fileID, rules: rules, ruleDocs: ruleDocs})
	}
	c.checkFlowPipelines(flowPipelines, flowOperations, flowRel)
	for _, decl := range ruleDecls {
		c.checkFlowRuleUsedBy(decl.rel, decl.fileID, decl.rules, decl.ruleDocs, ruleSteps)
	}
	c.checkFlowRuleUsage(ruleOwners, usedRules)

	c.checkFlowOperationCalls()
}

// parseFlowStepRules 解析 step.rules 的有序规则引用。
func (c *Checker) parseFlowStepRules(where, stepID, kind string, step map[string]any) []flowOperationRule {
	operation := stringValue(step["operation"])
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
		switch {
		case kind == "when":
			if len(rule.ImplementedBy) != 1 || rule.ImplementedBy[0] != "self" {
				c.rulef("flow-operation-rule-anchor", "%s.steps.%s: when rule %s implemented_by must be [ self ]", where, stepID, ruleID)
			}
			rule.ImplementedBy = []string{"self"}
		case kind == "frontend" && operation == "":
			if len(rule.ImplementedBy) != 1 || rule.ImplementedBy[0] != "self" {
				c.rulef("flow-operation-rule-anchor", "%s.steps.%s: local frontend rule %s implemented_by must be [ self ]", where, stepID, ruleID)
			}
			rule.ImplementedBy = []string{"self"}
		case kind == "frontend":
			if len(rule.ImplementedBy) == 0 {
				c.rulef("flow-operation-rule-anchor", "%s.steps.%s: frontend operation rule %s requires non-empty implemented_by list", where, stepID, ruleID)
			}
			for _, source := range rule.ImplementedBy {
				if source == "self" {
					c.rulef("flow-operation-rule-anchor", "%s.steps.%s: frontend operation rule %s must list callee steps, not self", where, stepID, ruleID)
				} else if _, _, _, ok := contractid.SplitFlowStepID(source); !ok {
					c.rulef("flow-operation-rule-anchor", "%s.steps.%s: rule %s implemented_by %s must be a flow step ID", where, stepID, ruleID, source)
				}
			}
		default:
			if len(rule.ImplementedBy) == 0 {
				c.rulef("flow-operation-rule-anchor", "%s.steps.%s: backend rule %s requires non-empty implemented_by list", where, stepID, ruleID)
			}
			for _, source := range rule.ImplementedBy {
				if source == "self" {
					c.rulef("flow-operation-rule-anchor", "%s.steps.%s: backend rule %s implemented_by must be service step IDs, not self", where, stepID, ruleID)
				} else if !isServiceStepID(source) {
					c.rulef("flow-operation-rule-anchor", "%s.steps.%s: rule %s implemented_by %s must be a service step ID", where, stepID, ruleID, source)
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
		case "when":
			if !flowBackendStepID.MatchString(id) {
				c.rulef("flow-operation-steps", "%s.steps.%s: when step id must be snake_case", where, id)
			}
		default:
			c.rulef("flow-operation-steps", "%s.steps.%s: kind must be frontend/backend/when", where, id)
		}
		step := flowStep{
			ID:        id,
			Kind:      kind,
			Rules:     c.parseFlowStepRules(where, id, kind, item),
			Operation: stringValue(item["operation"]),
			Protocol:  stringValue(item["protocol"]),
			Goto:      stringValue(item["goto"]),
		}
		for _, rawErr := range asList(item["errors"]) {
			e, _ := asMap(rawErr)
			step.Errors = append(step.Errors, flowStepError{Code: stringValue(e["error"]), Sources: sourceList(e["sources"])})
		}
		for _, rawWhen := range asList(item["when"]) {
			branch, _ := asMap(rawWhen)
			if branch == nil {
				continue
			}
			step.When = append(step.When, flowStepWhen{
				Input: stringValue(branch["input"]),
				Expr:  stringValue(branch["expr"]),
				Goto:  stringValue(branch["goto"]),
			})
		}
		if kind == "backend" && step.Operation != "" {
			c.rulef("flow-operation-steps", "%s.steps.%s: backend step must not declare operation", where, id)
		}
		if kind == "frontend" && step.Protocol != "" {
			c.rulef("flow-operation-steps", "%s.steps.%s: frontend step must not declare protocol", where, id)
		}
		if kind == "frontend" && step.Protocol != "" && step.Operation != "" {
			c.rulef("flow-operation-steps", "%s.steps.%s: operation and protocol are mutually exclusive", where, id)
		}
		if kind == "when" {
			if step.Protocol != "" {
				c.rulef("flow-step-when", "%s.steps.%s: when step must not declare protocol", where, id)
			}
			if step.Operation != "" {
				c.rulef("flow-step-when", "%s.steps.%s: when step must not declare operation", where, id)
			}
			if len(asList(item["output"])) > 0 {
				c.rulef("flow-step-when", "%s.steps.%s: when step must not declare output", where, id)
			}
			if len(asList(item["errors"])) > 0 {
				c.rulef("flow-step-when", "%s.steps.%s: when step must not declare errors", where, id)
			}
			if len(step.When) == 0 {
				c.rulef("flow-step-when", "%s.steps.%s: when step requires when branches", where, id)
			}
		} else if len(step.When) > 0 {
			c.rulef("flow-step-when", "%s.steps.%s: when is only allowed on kind=when", where, id)
		}
		if step.Goto == "" {
			c.rulef("flow-step-goto", "%s.steps.%s: goto is required", where, id)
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
			step.Input = append(step.Input, flowStepInput{ID: name, Value: value, Default: in["default"]})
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
			step.Output = append(step.Output, flowStepOutput{ID: name, Type: typ, Nullable: boolValue(o["nullable"])})
		}
		out = append(out, step)
	}
	return out
}

// serviceInputFieldRequired 返回 service 顶层参数或 input 对象字段的 required。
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
			if stringValue(prop["id"]) != field {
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
		if strings.HasPrefix(value, "feature.flows.") {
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
			case strings.HasPrefix(in.Value, "feature.flows."):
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
			case strings.HasPrefix(in.Value, "cap.services."):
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
				c.rulef("flow-step-io", "%s.steps.%s: input %s value must start with params., feature.flows. or cap.services.", where, step.ID, in.ID)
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
			if step.Kind == "frontend" || step.Kind == "when" {
				frontendDeclared[ruleID] = true
				continue
			}
			want := c.directRuleImplementations(ruleID, closure)
			if !sameStringSet(rule.ImplementedBy, want) {
				c.rulef("flow-operation-rule-anchor", "%s.steps.%s: rule %s implemented_by %v must equal direct implementations %v", where, step.ID, ruleID, rule.ImplementedBy, want)
			}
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

// pageOperationConsumers 返回 flow operation → 引用它的页面 action step 集合。
func (c *Checker) pageOperationConsumers() map[string][]string {
	out := map[string][]string{}
	for pageID, page := range c.pages {
		for actionName, action := range page.Actions {
			for _, step := range action.Steps {
				if step.Kind != "operations" || step.Operation == "" {
					continue
				}
				ref := pageID + ".actions." + actionName + ".steps." + step.ID
				if !containsString(out[step.Operation], ref) {
					out[step.Operation] = append(out[step.Operation], ref)
				}
			}
		}
	}
	for operation := range out {
		sort.Strings(out[operation])
	}
	return out
}

// checkFlowOperationUsedBy 校验 operation.implemented_by 与页面 action step 消费者一致。
func (c *Checker) checkFlowOperationUsedBy(where string, operation map[string]any, want []string, protocols map[string]bool) {
	hasOperationSteps := false
	for _, page := range c.pages {
		for _, action := range page.Actions {
			for _, step := range action.Steps {
				if step.Kind == "operations" {
					hasOperationSteps = true
				}
			}
		}
	}
	if len(want) == 0 && !hasOperationSteps {
		// 单元夹具可能不渲染页面；没有 operations 步骤时回退到 HTTP used_by 的 flow step。
		seen := map[string]bool{}
		for protocol := range protocols {
			if op, ok := c.httpOps[protocol]; ok {
				for _, ref := range op.UsedBy {
					if !seen[ref] {
						seen[ref] = true
						want = append(want, ref)
					}
				}
			}
		}
		sort.Strings(want)
	}
	got := stringList(operation["implemented_by"])
	if !sameStringSet(got, want) {
		c.rulef("flow-operation-used-by", "%s: implemented_by %v must equal page consumers %v", where, got, want)
	}
}

// checkFlowOperationErrors 校验错误来源格式，并建立错误反向索引；闭包覆盖由 operation 调用后置校验完成。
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
				case strings.HasPrefix(source, "cap.protocols."):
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
					baseline := strings.HasPrefix(err.Code, "platform.errors.base.errors.COMMON_")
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
				case strings.HasPrefix(source, "feature.flows."):
					if _, _, _, ok := contractid.SplitFlowStepID(source); !ok {
						found := false
						for _, rule := range step.Rules {
							if rule.Rule == source {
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
							if rule.Rule == source {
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

// checkFlowRuleUsage 校验每条规则至少被一个流程的 step.rules 引用。
// 规则允许跨流程引用，因此使用方不要求与声明方相同。
func (c *Checker) checkFlowRuleUsage(ruleOwners map[string]string, usedRules map[string]bool) {
	for ruleID, rel := range ruleOwners {
		if !usedRules[ruleID] {
			c.rulef("flow-rule-usage", "%s: rule %s is not referenced by any step.rules", rel, ruleID)
		}
	}
}

// checkFlowRuleUsedBy 校验 rules[].used_by 与引用/实现该规则的 step 集合一致。
func (c *Checker) checkFlowRuleUsedBy(rel, fileID string, rules map[string]bool, ruleDocs map[string]map[string]any, ruleSteps map[string][]string) {
	for ruleID := range rules {
		doc := ruleDocs[ruleID]
		if doc == nil {
			continue
		}
		got := stringList(doc["used_by"])
		want := append([]string(nil), ruleSteps[ruleID]...)
		sort.Strings(want)
		if !sameStringSet(got, want) {
			c.rulef("flow-rule-anchor", "%s: rule %s used_by %v must equal steps %v", rel, ruleID, got, want)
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
	if rest, ok := strings.CutPrefix(value, "feature.flows."); ok {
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
		return flowStepRef{flow: "feature.flows." + strings.SplitN(prefix, ".operations.", 2)[0], step: parts[0], out: out, path: path}, true
	}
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
	return "feature.flows." + rest[:end]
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

// checkFeatureDataBoundary 强制只有 scenarios 可以引用 data 持久化对象。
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
			c.rulef("flow-data-boundary", "%s: %s references %s; only scenarios/** may reference data.*", rel, path, node)
		}
	}
}

var dataBoundaryProseKeys = map[string]bool{
	"assert": true, "description": true, "do_not": true, "given": true,
	"summary": true, "text": true, "then": true, "when": true,
}

// checkFlowGoto 校验 flow step 的 goto/when 控制流：必填、向后、无环、全可达。
func (c *Checker) checkFlowGoto(where string, steps []flowStep) {
	index := map[string]int{}
	for i, step := range steps {
		index[step.ID] = i
	}
	for i, step := range steps {
		stepWhere := fmt.Sprintf("%s.steps.%s", where, step.ID)
		if step.Goto != "" {
			checkFlowGotoTarget(c, stepWhere, index, i, step.Goto)
		}
		if step.Kind != "when" {
			continue
		}
		declared := map[string]bool{}
		for _, input := range step.Input {
			declared[input.ID] = true
		}
		referenced := map[string]bool{}
		for _, branch := range step.When {
			if branch.Input == "" || branch.Expr == "" || branch.Goto == "" {
				c.rulef("flow-step-when", "%s: when requires input, expr and goto", stepWhere)
				continue
			}
			refs, err := whenInputRefs(branch.Expr)
			if err != nil {
				c.rulef("flow-step-when", "%s: when.expr %q %s", stepWhere, branch.Expr, err)
				continue
			}
			if !declared[branch.Input] {
				c.rulef("flow-step-when", "%s: when.input %s is not declared in step.input", stepWhere, branch.Input)
			} else if !refs[branch.Input] {
				c.rulef("flow-step-when", "%s: when.expr must reference input.%s", stepWhere, branch.Input)
			}
			for ref := range refs {
				referenced[ref] = true
				if !declared[ref] && ref != branch.Input {
					c.rulef("flow-step-when", "%s: when.expr references undeclared input %s", stepWhere, ref)
				}
			}
			checkFlowGotoTarget(c, stepWhere, index, i, branch.Goto)
		}

		for _, input := range step.Input {
			if !referenced[input.ID] {
				c.rulef("flow-step-when", "%s: when.input %s is not referenced by any branch", stepWhere, input.ID)
			}
		}
	}
	reached := make([]bool, len(steps))
	var walk func(int)
	walk = func(i int) {
		if i < 0 || i >= len(steps) || reached[i] {
			return
		}
		reached[i] = true
		step := steps[i]
		next := i + 1
		if step.Goto == "$end" {
			next = -1
		} else if step.Goto != "" {
			if target, ok := index[step.Goto]; ok {
				next = target
			} else {
				next = -1
			}
		}
		walk(next)
		for _, branch := range step.When {
			if branch.Goto == "" || branch.Goto == "$end" {
				continue
			}
			if target, ok := index[branch.Goto]; ok {
				walk(target)
			}
		}
	}
	walk(0)
	for i, step := range steps {
		if !reached[i] {
			c.rulef("flow-step-goto", "%s.steps.%s is unreachable", where, step.ID)
		}
	}
}

func checkFlowGotoTarget(c *Checker, where string, index map[string]int, from int, target string) {
	if target == "$end" {
		return
	}
	to, ok := index[target]
	if !ok {
		c.rulef("flow-step-goto", "%s: goto target %s does not exist", where, target)
		return
	}
	if to <= from {
		c.rulef("flow-step-goto", "%s: goto target %s must be later", where, target)
	}
}

// flowPathItem 是 pipeline.path 的一项：单个 operation 或整条 pipeline。
type flowPathItem struct {
	Operation string
	Pipeline  string
}

// flowPipelineDef 是一份 flow 文件中的一条 pipeline 声明。
type flowPipelineDef struct {
	Flow string
	ID   string
	Rel  string
	Path []flowPathItem
}

// flowPipelineKey 定位一条 pipeline：flow ID + pipeline 短名。
type flowPipelineKey struct {
	flow string
	id   string
}

// loadFlowPipelines 预扫描全部 flow 文件，建立跨流程组合所需的 operation/pipeline 索引。
func (c *Checker) loadFlowPipelines(schema *Schema) (map[string][]flowPipelineDef, map[string]map[string]bool, map[string]string) {
	pipelines := map[string][]flowPipelineDef{}
	operations := map[string]map[string]bool{}
	rels := map[string]string{}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		flowID := stringValue(doc["id"])
		if flowID == "" {
			continue
		}
		rels[flowID] = relPath(c.root, file)
		ops := map[string]bool{}
		for _, raw := range asList(doc["operations"]) {
			item, _ := asMap(raw)
			if id := stringValue(item["id"]); id != "" {
				ops[id] = true
			}
		}
		operations[flowID] = ops
		info, _ := asMap(doc["info"])
		for _, raw := range asList(info["pipelines"]) {
			item, _ := asMap(raw)
			def := flowPipelineDef{Flow: flowID, ID: stringValue(item["id"]), Rel: rels[flowID]}
			for _, rawPath := range asList(item["path"]) {
				entry, _ := asMap(rawPath)
				def.Path = append(def.Path, flowPathItem{Operation: stringValue(entry["operation"]), Pipeline: stringValue(entry["pipeline"])})
			}
			pipelines[flowID] = append(pipelines[flowID], def)
		}
	}
	return pipelines, operations, rels
}

// checkFlowPipelines 校验 pipeline 组合：引用存在、无环、展开非空且不重复、签名唯一、operation 全覆盖。
func (c *Checker) checkFlowPipelines(pipelines map[string][]flowPipelineDef, operations map[string]map[string]bool, rels map[string]string) {
	defs := map[flowPipelineKey]*flowPipelineDef{}
	for flow, list := range pipelines {
		for i := range list {
			def := &list[i]
			if def.ID == "" {
				c.rulef("flow-structure", "%s: pipelines id is required", def.Rel)
				continue
			}
			k := flowPipelineKey{flow, def.ID}
			if _, exists := defs[k]; exists {
				c.rulef("flow-structure", "%s: duplicate pipelines id %s", def.Rel, def.ID)
				continue
			}
			defs[k] = def
		}
	}
	expanded := map[flowPipelineKey][]string{}
	visiting := map[flowPipelineKey]bool{}
	reportedCycle := map[flowPipelineKey]bool{}
	var resolve func(k flowPipelineKey) []string
	resolve = func(k flowPipelineKey) []string {
		if value, ok := expanded[k]; ok {
			return value
		}
		def := defs[k]
		if def == nil {
			return nil
		}
		if visiting[k] {
			if !reportedCycle[k] {
				c.rulef("flow-structure", "%s: pipeline %s forms a cycle", def.Rel, def.ID)
				reportedCycle[k] = true
			}
			return nil
		}
		visiting[k] = true
		var out []string
		for _, item := range def.Path {
			switch {
			case item.Operation != "" && item.Pipeline == "":
				full, ok := resolveFlowOperation(k.flow, item.Operation, operations)
				if !ok {
					c.rulef("flow-structure", "%s: pipeline %s references unknown operation %s", def.Rel, def.ID, item.Operation)
					continue
				}
				out = append(out, full)
			case item.Pipeline != "" && item.Operation == "":
				target, ok := resolveFlowPipelineRef(k.flow, item.Pipeline)
				if !ok || defs[target] == nil {
					c.rulef("flow-structure", "%s: pipeline %s references unknown pipeline %s", def.Rel, def.ID, item.Pipeline)
					continue
				}
				out = append(out, resolve(target)...)
			default:
				c.rulef("flow-structure", "%s: pipeline %s path item must declare exactly one of operation/pipeline", def.Rel, def.ID)
			}
		}
		visiting[k] = false
		expanded[k] = out
		return out
	}

	covered := map[string]map[string]bool{}
	signatures := map[string]map[string]bool{}
	for k := range defs {
		ops := resolve(k)
		def := defs[k]
		if len(ops) == 0 {
			c.rulef("flow-structure", "%s: pipeline %s expands to an empty path", def.Rel, def.ID)
		}
		seen := map[string]bool{}
		if covered[k.flow] == nil {
			covered[k.flow] = map[string]bool{}
		}
		for _, op := range ops {
			if seen[op] {
				c.rulef("flow-structure", "%s: pipeline %s repeats operation %s", def.Rel, def.ID, op)
			}
			seen[op] = true
			if flowOperationOwner(op) == k.flow {
				covered[k.flow][op] = true
			}
		}
		if len(ops) > 0 {
			sig := strings.Join(ops, "->")
			if signatures[k.flow] == nil {
				signatures[k.flow] = map[string]bool{}
			}
			if signatures[k.flow][sig] {
				c.rulef("flow-structure", "%s: duplicate pipelines path %s", def.Rel, sig)
			}
			signatures[k.flow][sig] = true
		}
	}
	for flow, ops := range operations {
		for op := range ops {
			full := flow + ".operations." + op
			if !covered[flow][full] {
				c.rulef("flow-structure", "%s: operation %s is missing from every pipelines path in its own flow", rels[flow], op)
			}
		}
	}
}

// flowOperationOwner 从全限定 operation ID 取回所属 flow ID。
func flowOperationOwner(id string) string {
	if idx := strings.Index(id, ".operations."); idx >= 0 {
		return id[:idx]
	}
	return ""
}

// resolveFlowOperation 解析短名（本流程）或全限定 operation ID。
func resolveFlowOperation(flow, ref string, operations map[string]map[string]bool) (string, bool) {
	if strings.HasPrefix(ref, "feature.flows.") {
		parts := strings.Split(ref, ".")
		if len(parts) == 5 && parts[0] == "feature" && parts[1] == "flows" && parts[3] == "operations" {
			owner := "feature.flows." + parts[2]
			if operations[owner][parts[4]] {
				return ref, true
			}
		}
		return "", false
	}
	if operations[flow][ref] {
		return flow + ".operations." + ref, true
	}
	return "", false
}

// resolveFlowPipelineRef 解析短名（本流程）或全限定 pipeline ID。
func resolveFlowPipelineRef(flow, ref string) (flowPipelineKey, bool) {
	if strings.HasPrefix(ref, "feature.flows.") {
		parts := strings.Split(ref, ".")
		if len(parts) == 6 && parts[0] == "feature" && parts[1] == "flows" && parts[3] == "info" && parts[4] == "pipelines" {
			return flowPipelineKey{"feature.flows." + parts[2], parts[5]}, true
		}
		return flowPipelineKey{}, false
	}
	return flowPipelineKey{flow, ref}, true
}
