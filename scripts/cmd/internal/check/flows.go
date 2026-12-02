// flows.go 校验 feature.flows：journey 路径、kind 的 I/O 与分层步骤、
// 页面动作反向认领、规则分层与场景验证。
package check

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/ruletests"
)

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
	c.flowKinds = map[string]map[string]bool{}
	c.flowRules = map[string]map[string]bool{}
	c.flowRuleLayers = map[string]map[string]map[string]bool{}
	c.flowRuleImpl = map[string]map[string][]string{}
	c.ruleLayerIndex = map[string]map[string]bool{}
	c.ruleImplIndex = map[string][]string{}
	c.flowKindRules = map[string]map[string]map[string]bool{}
	c.flowKindProtocols = map[string]map[string]map[string]bool{}
	c.flowKindActions = map[string]map[string]map[string]bool{}
	c.pageActionOwners = map[string]string{}
	pages := c.loadPageIndex()
	scenarioRules := c.scenarioRuleIndex()
	ruleOwners := map[string]string{}
	ruleKinds := map[string][]string{}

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
		c.flowKinds[fileID] = map[string]bool{}
		c.flowRules[fileID] = map[string]bool{}
		c.flowRuleLayers[fileID] = map[string]map[string]bool{}
		c.flowRuleImpl[fileID] = map[string][]string{}
		c.flowKindRules[fileID] = map[string]map[string]bool{}
		c.flowKindProtocols[fileID] = map[string]map[string]bool{}
		c.flowKindActions[fileID] = map[string]map[string]bool{}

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

		kinds := asList(doc["kinds"])
		kindIDs := map[string]bool{}
		kindOrder := []string{}
		for _, raw := range kinds {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			if kindIDs[id] {
				c.rulef("flow-structure", "%s: duplicate kind id %s", rel, id)
			}
			kindIDs[id] = true
			kindOrder = append(kindOrder, id)
		}

		usedRules := map[string]bool{}
		for _, raw := range kinds {
			item, _ := asMap(raw)
			kindID, _ := item["id"].(string)
			if kindID == "" {
				continue
			}
			kindKey := fileID + ".kinds." + kindID
			c.flowKinds[fileID][kindID] = true
			where := fmt.Sprintf("%s.kinds.%s", rel, kindID)
			stepIDs := map[string]bool{}
			protocols := map[string]bool{}
			kindRules := map[string]bool{}
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				stepID := stringValue(step["id"])
				whereStep := where + ".steps." + stepID
				if stepID == "" {
					c.rulef("flow-kind-steps", "%s: step id is required", where)
					continue
				}
				if stepIDs[stepID] {
					c.rulef("flow-kind-steps", "%s: duplicate step id %s", where, stepID)
				}
				stepIDs[stepID] = true
				layer := stringValue(step["layer"])
				for _, opID := range stringList(step["protocols"]) {
					if _, ok := c.httpOps[opID]; !ok {
						c.rulef("flow-kind-steps", "%s: unknown operation %s", whereStep, opID)
						continue
					}
					protocols[opID] = true
				}
				for _, ruleID := range stringList(step["rules"]) {
					if !rules[ruleID] {
						c.rulef("flow-kind-steps", "%s: rule %s is not declared in flow %s", whereStep, ruleID, fileID)
						continue
					}
					if !c.flowRuleLayers[fileID][ruleID][layer] {
						c.rulef("flow-kind-steps", "%s: rule %s does not declare layer %s", whereStep, ruleID, layer)
					}
					kindRules[ruleID] = true
					usedRules[ruleID] = true
					ruleKinds[ruleID] = append(ruleKinds[ruleID], kindKey)
				}
			}
			if len(protocols) == 0 {
				c.rulef("flow-kind-steps", "%s: kind requires at least one protocol across steps", where)
			}
			c.flowKindProtocols[fileID][kindID] = protocols
			c.flowKindRules[fileID][kindID] = kindRules
			c.checkFlowKindIO(where, item, c.serviceClosure(protocols))
		}

		journeys := asList(doc["journeys"])
		pathIDs := map[string]bool{}
		pathSignatures := map[string]bool{}
		seenKinds := map[string]bool{}
		for _, raw := range journeys {
			journey, _ := asMap(raw)
			pathID := stringValue(journey["id"])
			where := fmt.Sprintf("%s.journeys.%s", rel, pathID)
			if pathID == "" {
				c.rulef("flow-structure", "%s: journey id is required", rel)
				continue
			}
			if pathIDs[pathID] {
				c.rulef("flow-structure", "%s: duplicate journey id %s", rel, pathID)
			}
			pathIDs[pathID] = true
			path := stringList(journey["path"])
			if len(path) == 0 {
				c.rulef("flow-structure", "%s: journey path must not be empty", where)
			}
			seen := map[string]bool{}
			for _, kindID := range path {
				if seen[kindID] {
					c.rulef("flow-structure", "%s: path repeats kind %s", where, kindID)
				}
				seen[kindID] = true
				seenKinds[kindID] = true
				if !kindIDs[kindID] {
					c.rulef("flow-structure", "%s: path references unknown kind %s", where, kindID)
				}
			}
			sig := strings.Join(path, "->")
			if pathSignatures[sig] {
				c.rulef("flow-structure", "%s: duplicate journey path %s", where, sig)
			}
			pathSignatures[sig] = true
		}
		for _, kindID := range kindOrder {
			if !seenKinds[kindID] {
				c.rulef("flow-structure", "%s: kind %s is missing from every journey", rel, kindID)
			}
		}
		for ruleID := range rules {
			if !usedRules[ruleID] {
				c.rulef("flow-rule-usage", "%s: rule %s is not referenced by any step", rel, ruleID)
			}
		}
	}

	// 页面动作反向认领 kind；动作的 operation 集合必须等于 kind 的协议集合。
	for pageID, page := range pages {
		for actionName, action := range page.Actions {
			if action.Kind == "" {
				if len(action.Calls) > 0 {
					c.rulef("flow-kind", "contracts/features/pages: action %s.%s calls an API but does not declare flow", pageID, actionName)
				}
				continue
			}
			flowID, kindID := splitFlowKind(action.Kind)
			if !c.flowKinds[flowID][kindID] {
				c.rulef("flow-kind", "contracts/features/pages: action %s.%s references unknown kind %s", pageID, actionName, action.Kind)
				continue
			}
			ownerKey := pageID + "." + actionName
			if prev := c.pageActionOwners[ownerKey]; prev != "" && prev != action.Kind {
				c.rulef("flow-kind", "contracts/features/pages: action %s is already owned by %s", ownerKey, prev)
			}
			c.pageActionOwners[ownerKey] = action.Kind
			if c.flowKindActions[flowID][pageID] == nil {
				c.flowKindActions[flowID][pageID] = map[string]bool{}
			}
			c.flowKindActions[flowID][pageID][actionName] = true
			actionOps := map[string]bool{}
			for _, call := range action.Calls {
				if call.Operation != "" {
					actionOps[call.Operation] = true
				}
			}
			for opID := range actionOps {
				if !c.flowKindProtocols[flowID][kindID][opID] {
					c.rulef("flow-kind", "contracts/features/pages: action %s.%s operation %s is not in kind %s", pageID, actionName, opID, action.Kind)
				}
			}
			for opID := range c.flowKindProtocols[flowID][kindID] {
				if !actionOps[opID] {
					c.rulef("flow-kind", "contracts/features/pages: action %s.%s is missing kind operation %s", pageID, actionName, opID)
				}
			}
			for _, ruleID := range action.Rules {
				if !c.flowKindRules[flowID][kindID][ruleID] {
					c.rulef("page-action-flow", "contracts/features/pages: action %s.%s rule %s is not in kind %s", pageID, actionName, ruleID, action.Kind)
					continue
				}
				if !c.flowRuleLayers[flowID][ruleID]["frontend"] {
					c.rulef("page-action-flow", "contracts/features/pages: action %s.%s rule %s does not declare layer frontend", pageID, actionName, ruleID)
				}
			}
		}
	}
	// 所有带页面消费者的 operation 必须至少出现在一个 kind 的 step.protocols 中。
	for opID, op := range c.httpOps {
		if len(op.UsedBy) == 0 {
			continue
		}
		covered := false
		for flowID := range c.flowKindProtocols {
			for kindID := range c.flowKindProtocols[flowID] {
				if c.flowKindProtocols[flowID][kindID][opID] {
					covered = true
					break
				}
			}
			if covered {
				break
			}
		}
		if !covered {
			c.rulef("flow-kind", "%s: operation %s has page consumers but is not in any kind step", opID, opID)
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
			if layers["backend"] && len(c.flowRuleImpl[flowID][ruleID]) > 0 {
				impls := map[string]bool{}
				for _, impl := range c.flowRuleImpl[flowID][ruleID] {
					impls[impl] = true
				}
				reachable := map[string]bool{}
				for _, kindKey := range ruleKinds[ruleID] {
					kindFlow, kindID := splitFlowKind(kindKey)
					for svc := range c.serviceClosure(c.flowKindProtocols[kindFlow][kindID]) {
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
					c.rulef("flow-rule-usage", "contracts/features/flows/%s: backend rule %s is not implemented by any service in its kinds' call chains", flowID, ruleID)
				}
			}
		}
	}
	c.checkPageRuleGuards()
}

// pageRuleReferenced 判断规则是否被任一页面动作的 rules/available_when.rules 引用。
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

// checkFlowKindIO 校验 kind.input/output 与协议/服务签名一致。
func (c *Checker) checkFlowKindIO(where string, kind map[string]any, closure map[string]bool) {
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
	for _, raw := range asList(kind["input"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("flow-kind-io", "%s: duplicate input name %s", where, name)
		}
		seen[name] = true
		typ, ok := paramTypes[name]
		if !ok {
			c.rulef("flow-kind-io", "%s: input %s is not a parameter or object field of any service in the kind call chain", where, name)
			continue
		}
		if declared := stringValue(item["type"]); declared != "" && typ != "" && !c.pageTypeCompatible(declared, typ) {
			c.rulef("flow-kind-io", "%s: input %s type %s does not match service type %s", where, name, declared, typ)
		}
	}
	seen = map[string]bool{}
	for _, raw := range asList(kind["output"]) {
		item, _ := asMap(raw)
		name := stringValue(item["id"])
		if name == "" {
			continue
		}
		if seen[name] {
			c.rulef("flow-kind-io", "%s: duplicate output name %s", where, name)
		}
		seen[name] = true
		typ, ok := returnFields[name]
		if !ok && returnNames[name] {
			ok = true
			typ = ""
		}
		if !ok {
			c.rulef("flow-kind-io", "%s: output %s is not a return name or returned field of any service in the kind call chain", where, name)
			continue
		}
		if declared := stringValue(item["type"]); declared != "" && typ != "" && !c.pageTypeCompatible(declared, typ) {
			c.rulef("flow-kind-io", "%s: output %s type %s does not match service type %s", where, name, declared, typ)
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
				if registry != "" {
					if keys, ok := registryKeys(string(b), registry); ok {
						if keys[ruleID] {
							continue
						}
						c.rulef("flow-rule-verified", "%s: %s %s is not a key in %s (%s)", rel, kind, ruleID, registry, ref)
						continue
					}
				}
				refs := ruletests.RefsIn(string(b), []string{ruleID})
				if refs[ruleID].Asserted == 0 && refs[ruleID].Dynamic == 0 {
					c.rulef("flow-rule-verified", "%s: %s %s is not asserted by test file %s (use %s or mustContainRule)", rel, kind, ruleID, ref, registry)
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

// serviceClosure 返回 kind api 直接或间接调用的 service 集合。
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

// checkPageRuleGuards 校验页面动作的 available_when.rules 已绑定到对应 kind。
func (c *Checker) checkPageRuleGuards() {
	for pageID, page := range c.pages {
		for name, action := range page.Actions {
			if len(action.Guards) == 0 {
				continue
			}
			if action.Kind == "" {
				c.rulef("page-action-lifecycle", "contracts/features/pages: action %s.%s available_when.rules has no owning flow kind", pageID, name)
				continue
			}
			flowID, kindID := splitFlowKind(action.Kind)
			for _, ruleID := range action.Guards {
				if !c.flowKindRules[flowID][kindID][ruleID] {
					c.rulef("page-action-lifecycle", "contracts/features/pages: action %s.%s available_when.rules %s is not in kind %s", pageID, name, ruleID, action.Kind)
				}
			}
		}
	}
}

// splitFlowKind 把 feature.flows.<flow>.kinds.<kind> 拆成 flow 与 kind。
func splitFlowKind(owner string) (string, string) {
	idx := strings.LastIndex(owner, ".kinds.")
	if idx < 0 {
		return owner, ""
	}
	return owner[:idx], owner[idx+len(".kinds."):]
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
