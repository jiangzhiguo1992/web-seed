// flows.go 校验 feature.flows：业务 kind 闭环、UI/HTTP 绑定、内嵌规则与场景绑定。
package check

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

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
	c.flowKindRules = map[string]map[string]map[string]bool{}
	c.flowKindActions = map[string]map[string]map[string]bool{}
	c.flowKindAPIs = map[string]map[string]map[string]bool{}
	c.pageActionOwners = map[string]string{}
	pages := c.loadPageIndex()
	scenarioRules := c.scenarioRuleIndex()
	ruleOwners := map[string]string{}
	opOwners := map[string]int{}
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
		if fileID == "" {
			continue
		}
		c.flowIDs[fileID] = true
		c.flowKinds[fileID] = map[string]bool{}
		c.flowKindRules[fileID] = map[string]map[string]bool{}
		c.flowKindActions[fileID] = map[string]map[string]bool{}
		c.flowKindAPIs[fileID] = map[string]map[string]bool{}
		rules := map[string]bool{}
		ruleImpl := map[string][]string{}
		for _, raw := range asList(doc["rules"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id != "" {
				ruleImpl[id] = stringList(item["implemented_by"])
			}
			if id == "" {
				continue
			}
			if !strings.HasPrefix(id, fileID+".") {
				c.rulef("flow-refs", "%s: rule %s must be prefixed with %s.", rel, id, fileID)
			}
			if prev := ruleOwners[id]; prev != "" && prev != rel {
				c.rulef("flow-refs", "%s: rule %s already declared in %s", rel, id, prev)
			}
			ruleOwners[id] = rel
			rules[id] = true
		}
		c.flowRules[fileID] = rules
		c.checkFlowRuleVerification(rel, doc, scenarioRules)

		kinds := asList(doc["kinds"])
		kindIDs := map[string]bool{}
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
		}
		journey := stringList(doc["journey"])
		seenJourney := map[string]bool{}
		for _, id := range journey {
			if seenJourney[id] {
				c.rulef("flow-structure", "%s: journey repeats kind %s", rel, id)
			}
			seenJourney[id] = true
			if !kindIDs[id] {
				c.rulef("flow-structure", "%s: journey references unknown kind %s", rel, id)
			}
		}
		for id := range kindIDs {
			if !seenJourney[id] {
				c.rulef("flow-structure", "%s: kind %s is missing from journey", rel, id)
			}
		}

		usedRules := map[string]bool{}
		for _, raw := range kinds {
			item, _ := asMap(raw)
			kindID, _ := item["id"].(string)
			if kindID == "" {
				continue
			}
			kindKey := fileID + "." + kindID
			c.flowKinds[fileID][kindID] = true
			where := fmt.Sprintf("%s.kinds.%s", rel, kindID)
			apiSet := map[string]bool{}
			for _, opID := range stringList(item["api"]) {
				if _, ok := c.httpOps[opID]; !ok {
					c.rulef("flow-kind", "%s: unknown operation %s", where, opID)
					continue
				}
				apiSet[opID] = true
				opOwners[opID]++
			}
			if len(apiSet) == 0 {
				c.rulef("flow-kind", "%s: kind requires at least one api", where)
			}
			expectedOps := map[string]bool{}
			for _, rawUI := range asList(item["ui"]) {
				trigger, _ := asMap(rawUI)
				pageID, _ := trigger["page"].(string)
				action, _ := trigger["action"].(string)
				page := pages[pageID]
				if page == nil {
					c.rulef("flow-kind", "%s: unknown page %s", where, pageID)
					continue
				}
				if page.Route == "" {
					c.rulef("flow-kind", "%s: ui page %s has no route", where, pageID)
				}
				actionInfo, ok := page.Actions[action]
				if !ok {
					c.rulef("flow-kind", "%s: action %s is not declared on page %s", where, action, pageID)
					continue
				}
				ownerKey := pageID + "." + action
				if prev := c.pageActionOwners[ownerKey]; prev != "" && prev != kindKey {
					c.rulef("flow-kind", "%s: page action %s is already owned by %s", where, ownerKey, prev)
				}
				c.pageActionOwners[ownerKey] = kindKey
				if c.flowKindActions[fileID][pageID] == nil {
					c.flowKindActions[fileID][pageID] = map[string]bool{}
				}
				c.flowKindActions[fileID][pageID][action] = true
				for _, call := range actionInfo.Calls {
					if call.Operation != "" {
						expectedOps[call.Operation] = true
					}
				}
			}
			if len(asList(item["ui"])) > 0 {
				for opID := range expectedOps {
					if !apiSet[opID] {
						c.rulef("flow-kind", "%s: api is missing UI-triggered operation %s", where, opID)
					}
				}
				for opID := range apiSet {
					if !expectedOps[opID] {
						c.rulef("flow-kind", "%s: operation %s is not triggered by any ui action", where, opID)
					}
				}
			}
			kindRules := stringList(item["rules"])
			c.flowKindRules[fileID][kindID] = map[string]bool{}
			for _, ruleID := range kindRules {
				if !rules[ruleID] {
					c.rulef("flow-kind", "%s: rule %s is not declared in flow %s", where, ruleID, fileID)
					continue
				}
				c.flowKindRules[fileID][kindID][ruleID] = true
				usedRules[ruleID] = true
			}
			reachable := c.serviceClosure(apiSet)
			for _, ruleID := range kindRules {
				impls := ruleImpl[ruleID]
				if len(impls) == 0 {
					continue
				}
				found := false
				for _, impl := range impls {
					if reachable[impl] {
						found = true
						break
					}
				}
				if !found {
					c.rulef("flow-kind", "%s: rule %s is not implemented by any service in the kind's call chain", where, ruleID)
				}
			}
			c.flowKindAPIs[fileID][kindID] = apiSet
		}
		for ruleID := range rules {
			if !usedRules[ruleID] {
				c.rulef("flow-rule-usage", "%s: rule %s is not referenced by any kind", rel, ruleID)
			}
		}
	}
	// 闭合检查：所有带调用的页面动作必须且只能归属一个 kind。
	for pageID, page := range pages {
		for action, info := range page.Actions {
			if len(info.Calls) == 0 {
				continue
			}
			if c.pageActionOwners[pageID+"."+action] == "" {
				c.rulef("flow-kind", "contracts/features/pages: action %s.%s calls an API but is not bound to a flow kind", pageID, action)
			}
		}
	}
	// 闭合检查：所有带页面消费者的 operation 必须至少出现在一个 kind 的 api 中。
	for opID, op := range c.httpOps {
		if len(op.UsedBy) > 0 && opOwners[opID] == 0 {
			c.rulef("flow-kind", "%s: operation %s has page consumers but is not bound to a flow kind", opID, opID)
		}
	}
	c.checkPageRuleGuards()
}

// scenarioRuleIndex 建立 scenario item ID → 显式覆盖的规则集合。
func (c *Checker) scenarioRuleIndex() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, dir := range []string{"contracts/features/scenarios/http", "contracts/features/scenarios/pages"} {
		for _, file := range walkYAML(c.root, dir) {
			doc, err := loadYAML(file)
			if err != nil {
				continue
			}
			fileID, _ := doc["id"].(string)
			for _, raw := range asList(doc["scenarios"]) {
				item, _ := asMap(raw)
				name, _ := item["name"].(string)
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
			case strings.HasPrefix(ref, "scenario.http.") || strings.HasPrefix(ref, "scenario.pages."):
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
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		return
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		pageID, _ := doc["id"].(string)
		actions, _ := asMap(doc["actions"])
		for name, raw := range actions {
			action, _ := asMap(raw)
			guard, _ := asMap(action["available_when"])
			owner := c.pageActionOwners[pageID+"."+name]
			for _, rawRule := range asList(guard["rules"]) {
				ruleID, _ := rawRule.(string)
				if ruleID == "" {
					continue
				}
				if owner == "" {
					c.rulef("page-action-lifecycle", "%s: actions.%s available_when.rule %s has no owning flow kind", rel, name, ruleID)
					continue
				}
				flowID, kindID := splitFlowKind(owner)
				if !c.flowKindRules[flowID][kindID][ruleID] {
					c.rulef("page-action-lifecycle", "%s: actions.%s available_when.rule %s is not in kind %s", rel, name, ruleID, owner)
				}
			}
		}
	}
}

// splitFlowKind 把 feature.flows.<flow>.<kind> 拆成 flow 与 kind。
func splitFlowKind(owner string) (string, string) {
	idx := strings.LastIndex(owner, ".")
	if idx < 0 {
		return owner, ""
	}
	return owner[:idx], owner[idx+1:]
}

// checkPageActionLifecycle 校验动作的错误码、刷新 key 与规则引用。
func (c *Checker) checkPageActionLifecycle(rel string, doc map[string]any) {
	dataKeys := map[string]bool{}
	data, _ := asMap(doc["data"])
	for key := range data {
		dataKeys[key] = true
	}
	actions, _ := asMap(doc["actions"])
	for name, raw := range actions {
		action, _ := asMap(raw)
		guard, _ := asMap(action["available_when"])
		for _, rawRule := range asList(guard["rules"]) {
			ruleID, _ := rawRule.(string)
			if ruleID != "" && !c.ruleIDSet[ruleID] {
				c.rulef("page-action-lifecycle", "%s: actions.%s available_when.rule %s does not exist", rel, name, ruleID)
			}
		}
		for _, rawErr := range asList(action["on_error"]) {
			item, _ := asMap(rawErr)
			code, _ := item["error"].(string)
			if code != "" && !c.errorCodeDeclared(code) {
				c.rulef("page-action-lifecycle", "%s: actions.%s on_error references unknown error %s", rel, name, code)
			}
		}
		for _, rawKey := range asList(action["invalidates"]) {
			key, _ := rawKey.(string)
			if key != "" && !dataKeys[key] {
				c.rulef("page-action-lifecycle", "%s: actions.%s invalidates unknown data key %s", rel, name, key)
			}
		}
	}
}

// pageFieldSources 汇总页面字段允许来源：service 返回字段、params 的 from 取值。
// queries 单独返回，供 filters 只接受 query 参数。
func (c *Checker) pageFieldSources(doc map[string]any) (map[string]string, map[string]bool) {
	allowed := map[string]string{}
	queries := map[string]bool{}
	addParams := func(node map[string]any) {
		params, _ := asMap(node["params"])
		for _, raw := range params {
			param, _ := asMap(raw)
			from, _ := param["from"].(string)
			if from == "" {
				continue
			}
			prefix, rest, ok := strings.Cut(from, ".")
			if !ok || rest == "" {
				continue
			}
			leaf := rest
			if idx := strings.LastIndex(rest, "."); idx >= 0 {
				leaf = rest[idx+1:]
			}
			switch prefix {
			case "query":
				queries[leaf] = true
				allowed[leaf] = ""
			case "form", "row", "route", "device", "user", "page":
				allowed[leaf] = ""
			}
		}
	}
	data, _ := asMap(doc["data"])
	for _, raw := range data {
		item, _ := asMap(raw)
		capability, _ := item["capability"].(string)
		for name, sensitivity := range c.serviceResponseFields(capability) {
			allowed[name] = sensitivity
		}
		addParams(item)
	}
	actions, _ := asMap(doc["actions"])
	for _, raw := range actions {
		item, _ := asMap(raw)
		for _, rawCall := range asList(item["calls"]) {
			call, _ := asMap(rawCall)
			capability, _ := call["capability"].(string)
			for name, sensitivity := range c.serviceResponseFields(capability) {
				allowed[name] = sensitivity
			}
			addParams(call)
		}
	}
	return allowed, queries
}

// checkPageFieldRefs 校验页面字段/筛选项来自 data/actions 的返回字段或取值来源。
func (c *Checker) checkPageFieldRefs(rel string, doc map[string]any) {
	allowed, queries := c.pageFieldSources(doc)
	if len(allowed) == 0 {
		return
	}
	for i, raw := range asList(doc["fields"]) {
		field, _ := asMap(raw)
		name, _ := field["name"].(string)
		if name == "" {
			continue
		}
		sensitivity, ok := allowed[name]
		if !ok {
			c.rulef("page-field-refs", "%s: fields[%d] %s is not provided by any data/action source", rel, i, name)
			continue
		}
		if sensitivity == "secret" {
			secret, _ := field["secret"].(bool)
			if !secret {
				c.rulef("page-field-sensitivity", "%s: fields[%d] %s is secret; only an input field with secret: true is allowed", rel, i, name)
			}
		}
	}
	for i, raw := range asList(doc["filters"]) {
		filter, _ := asMap(raw)
		name, _ := filter["name"].(string)
		if name == "" {
			continue
		}
		if !queries[name] {
			c.rulef("page-field-refs", "%s: filters[%d] %s is not a query parameter in data/actions", rel, i, name)
		}
	}
}

// serviceResponseFields 展开 service 返回类型中的字段名与敏感级别。
func (c *Checker) serviceResponseFields(serviceID string) map[string]string {
	out := map[string]string{}
	for _, rt := range c.methodReturns[serviceID] {
		c.collectTypeFields(rt.typ, out, map[string]bool{})
	}
	return out
}

func (c *Checker) collectTypeFields(typ string, out map[string]string, seen map[string]bool) {
	typ = strings.TrimPrefix(normalizeContractType(typ), "*")
	for strings.HasPrefix(typ, "List<") && strings.HasSuffix(typ, ">") {
		typ = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "List<"), ">"))
	}
	if strings.HasPrefix(typ, "Map<") && strings.HasSuffix(typ, ">") {
		inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(typ, "Map<"), ">"))
		if idx := strings.LastIndex(inner, ","); idx >= 0 {
			typ = strings.TrimSpace(inner[idx+1:])
		}
	}
	if typ == "" || seen[typ] {
		return
	}
	seen[typ] = true
	if strings.HasPrefix(typ, "data.entities.") {
		entity := c.entities[typ]
		if entity == nil {
			return
		}
		for _, field := range entity.Fields {
			name := field.JSONName
			if name == "" {
				name = snakeCase(field.Name)
			}
			out[name] = field.Sensitivity
			if field.IsRelation && field.Type != "" {
				c.collectTypeFields(field.Type, out, seen)
			}
		}
		return
	}
	if strings.HasPrefix(typ, "cap.services.") && strings.Contains(typ, ".schemas.") {
		def := c.methodTypeDefs[typ]
		if def == nil {
			return
		}
		for _, raw := range asList(def["properties"]) {
			prop, _ := asMap(raw)
			name, _ := prop["name"].(string)
			if name == "" {
				continue
			}
			out[name] = ""
			schema, _ := asMap(prop["schema"])
			if schema == nil {
				continue
			}
			if t, _ := schema["type"].(string); t != "" {
				c.collectTypeFields(t, out, seen)
			}
			if r, _ := schema["ref"].(string); r != "" {
				c.collectTypeFields(r, out, seen)
			}
			if items, _ := asMap(schema["items"]); items != nil {
				if t, _ := items["type"].(string); t != "" {
					c.collectTypeFields(t, out, seen)
				}
				if r, _ := items["ref"].(string); r != "" {
					c.collectTypeFields(r, out, seen)
				}
			}
		}
	}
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
