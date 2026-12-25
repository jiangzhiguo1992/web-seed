package check

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

type viewFlowInfoExpected struct {
	pages, iframes, popups, protocols, exports map[string]bool
}

type viewFlowDoc struct {
	ID    string
	Rel   string
	Doc   map[string]any
	Owner string
	Ops   []*viewFlowOp
}

type viewFlowOp struct {
	ID     string
	FullID string
	FlowID string
	Export bool
	Doc    map[string]any
	Steps  []*viewStep
	Rules  []string
}

func (c *Checker) loadViewFlowDocs() []*viewFlowDoc {
	if c.viewFlowDocsCache != nil {
		return c.viewFlowDocsCache
	}
	schema, err := c.loadSchemaByType("view.flows")
	if err != nil {
		return nil
	}
	var out []*viewFlowDoc
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		id := stringValue(doc["id"])
		if id == "" {
			continue
		}
		fd := &viewFlowDoc{ID: id, Rel: relPath(c.root, file), Doc: doc, Owner: stringValue(doc["owner_client"])}
		for _, raw := range asList(doc["operations"]) {
			opDoc, _ := asMap(raw)
			opID := stringValue(opDoc["id"])
			if opDoc == nil || opID == "" {
				continue
			}
			op := &viewFlowOp{ID: opID, FullID: id + ".operations." + opID, FlowID: id, Doc: opDoc, Export: boolValue(opDoc["export"])}
			op.Steps = c.viewStepList(nil, opDoc)
			for _, rawStep := range asList(opDoc["steps"]) {
				s := parseViewStep(rawStep)
				if s == nil {
					continue
				}
				op.Rules = append(op.Rules, stringList(s.Raw["rules"])...)
			}
			fd.Ops = append(fd.Ops, op)
		}
		out = append(out, fd)
	}
	c.viewFlowDocsCache = out
	return out
}

func (c *Checker) checkViewFlows() {
	schema, err := c.loadSchemaByType("view.flows")
	if err != nil {
		c.rulef("schema.load", "load view.flows schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	flows := c.loadViewFlowDocs()
	allOps := map[string]*viewFlowOp{}
	c.flowOperations = map[string]map[string]bool{}
	c.flowOwnerClient = map[string]string{}
	c.flowOpParams = map[string]map[string]string{}
	for _, f := range flows {
		c.flowOperations[f.ID] = map[string]bool{}
		c.flowOwnerClient[f.ID] = f.Owner
		for _, op := range f.Ops {
			allOps[op.FullID] = op
			c.flowOperations[f.ID][op.ID] = true
			params := map[string]string{}
			for _, rawParam := range asList(op.Doc["params"]) {
				p, _ := asMap(rawParam)
				if name := stringValue(p["id"]); name != "" {
					params[name] = stringValue(p["type"])
				}
			}
			c.flowOpParams[op.FullID] = params
		}
	}
	// Doc structure + identity.
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		rel := relPath(c.root, file)
		doc, err := c.loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", rel, err)
			continue
		}
		c.validateDoc(doc, schema.Fields, rel)
		c.checkFieldOrder(rel, schema.Fields, orderRules{})
		c.checkTargetFileName(schema, filepath.Base(file), rel)
		c.checkStability(doc, rel)
		id := stringValue(doc["id"])
		if want := schema.Targets.FileID(filepath.Base(file)); id != want {
			c.rulef("flow-refs", "%s: id %q must be %q", rel, id, want)
		}
		if name, ok := clientName(stringValue(doc["owner_client"])); !ok || !c.clientSet()[name] {
			c.rulef("flow-info", "%s: owner_client %s must be a registered client", rel, stringValue(doc["owner_client"]))
		}
	}
	// Build expected references from all three container families and from flow calls.
	expected := map[string]*viewFlowInfoExpected{}
	for _, f := range flows {
		expected[f.ID] = &viewFlowInfoExpected{pages: map[string]bool{}, iframes: map[string]bool{}, popups: map[string]bool{}, protocols: map[string]bool{}, exports: map[string]bool{}}
	}
	opUsed := map[string]map[string]bool{}
	for _, f := range flows {
		for _, op := range f.Ops {
			opUsed[op.FullID] = map[string]bool{}
			if op.Export {
				expected[f.ID].exports[op.FullID] = true
			}
		}
	}
	for _, fd := range c.loadViewDocs() {
		for actionName, rawAction := range fd.Actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				s := parseViewStep(rawStep)
				if s == nil || s.Kind != "operations" || s.Operation == "" {
					continue
				}
				flowID := flowIDOfOperation(s.Operation)
				if expected[flowID] == nil {
					continue
				}
				switch fd.Family {
				case "pages":
					expected[flowID].pages[fd.ID] = true
				case "iframes":
					expected[flowID].iframes[fd.ID] = true
				case "popups":
					expected[flowID].popups[fd.ID] = true
				}
				if opUsed[s.Operation] != nil {
					opUsed[s.Operation][fd.ID+".actions."+actionName+".steps."+s.ID] = true
				}
			}
		}
	}
	// protocols + cross-flow consumers
	for _, f := range flows {
		for _, op := range f.Ops {
			for _, s := range op.Steps {
				if s.Protocol != "" {
					expected[f.ID].protocols[s.Protocol] = true
				}
			}
		}
	}
	for _, f := range flows {
		for _, op := range f.Ops {
			for _, s := range op.Steps {
				if s.Kind != "frontend" || s.Operation == "" {
					continue
				}
				callerStep := op.FullID + ".steps." + s.ID
				if target := allOps[s.Operation]; target != nil {
					opUsed[target.FullID][callerStep] = true
				}
			}
		}
	}
	// Per-flow info + per-operation used_by + structural checks.
	flowNames := map[string]string{}
	for _, f := range flows {
		info, _ := asMap(f.Doc["info"])
		if name := stringValue(info["name"]); name != "" {
			c.checkBusinessName(func(format string, args ...any) { c.rulef("flow-info", format, args...) }, f.Rel, businessNameRules.FlowInfo, name)
			if prev, exists := flowNames[name]; exists {
				c.rulef("flow-info", "%s: info.name %q duplicates %s", f.Rel, name, prev)
			} else {
				flowNames[name] = f.Rel
			}
		}
		exp := expected[f.ID]
		checkList := func(key string, want map[string]bool) {
			got := stringList(info[key])
			gotSet := map[string]bool{}
			for _, item := range got {
				gotSet[item] = true
			}
			if !sameSet(gotSet, want) {
				c.rulef("flow-info", "%s: info.%s is stale: got %v, want %v", f.Rel, key, sortedSetKeys(gotSet), sortedSetKeys(want))
			}
		}
		checkList("pages", exp.pages)
		checkList("iframes", exp.iframes)
		checkList("popups", exp.popups)
		checkList("protocols", exp.protocols)
		checkList("exports", exp.exports)
		for _, op := range f.Ops {
			c.checkFlowOperation(f, op, allOps, opUsed, exp)
		}
	}
	c.checkFlowRuleAnchors(flows)
	c.checkFlowOperationCycles(flows, allOps)
}

func (c *Checker) checkFlowOperation(f *viewFlowDoc, op *viewFlowOp, allOps map[string]*viewFlowOp, opUsed map[string]map[string]bool, exp *viewFlowInfoExpected) {
	where := f.Rel + ".operations." + op.ID
	gotUsed := map[string]bool{}
	for _, ref := range stringList(op.Doc["used_by"]) {
		gotUsed[ref] = true
	}
	if !sameSet(gotUsed, opUsed[op.FullID]) {
		c.rulef("flow-operation-used-by", "%s: used_by %v must equal callers %v", where, sortedSetKeys(gotUsed), sortedSetKeys(opUsed[op.FullID]))
	}
	if len(op.Steps) == 0 {
		c.rulef("flow-structure", "%s: steps must not be empty", where)
		return
	}
	index := map[string]int{}
	for i, s := range op.Steps {
		// 重复 step id 由 schema.unique_key 报 schema.unique。
		index[s.ID] = i
	}
	// Operation returns must end with err error.
	returns := viewParamList(op.Doc, "returns")
	if len(returns) == 0 || stringValue(returns[len(returns)-1]["id"]) != "err" || stringValue(returns[len(returns)-1]["type"]) != "error" || stringValue(returns[len(returns)-1]["value"]) != "*" {
		c.rulef("flow-operation-io", "%s: returns must end with {id: err, type: error, value: \"*\"}", where)
	}
	for _, param := range viewParamList(op.Doc, "params") {
		validation := strings.TrimSpace(stringValue(param["validation"]))
		paramID := stringValue(param["id"])
		if validation == "" {
			c.rulef("flow-param-validation", "%s: param %s requires non-empty validation text", where, paramID)
			continue
		}
		if placeholderParamValidation(validation) {
			c.rulef("flow-param-validation", "%s: param %s validation must describe real checks, got placeholder %q", where, paramID, validation)
		}
	}
	for i, s := range op.Steps {
		swhere := where + ".steps." + s.ID
		if s.Kind != "frontend" && s.Kind != "backend" && s.Kind != "when" {
			c.rulef("flow-structure", "%s: unsupported step kind %q", swhere, s.Kind)
		}
		switch s.Kind {
		case "frontend":
			if !flowFrontendStepID.MatchString(s.ID) {
				c.rulef("flow-operation-steps", "%s: frontend step id must be camelCase local function name", swhere)
			}
		case "backend":
			if !flowBackendStepID.MatchString(s.ID) {
				c.rulef("flow-operation-steps", "%s: backend step id must be camelCase local function name", swhere)
			}
		case "when":
			if !flowBackendStepID.MatchString(s.ID) {
				c.rulef("flow-operation-steps", "%s: when step id must be camelCase local function name", swhere)
			}
			if len(s.Outputs) > 0 {
				c.rulef("flow-step-when", "%s: when step must not declare output", swhere)
			}
		}
		if s.Protocol != "" {
			protocol, ok := c.httpOps[s.Protocol]
			if !ok {
				c.rulef("flow-step-protocol", "%s: unknown protocol %s", swhere, s.Protocol)
			} else if protocol.OwnerClient != f.Owner {
				c.rulef("flow-step-protocol", "%s: protocol %s belongs to another client", swhere, s.Protocol)
			}
			if s.Kind != "backend" {
				c.rulef("flow-step-protocol", "%s: only backend steps may declare protocol", swhere)
			}
		}
		if s.Kind == "when" && len(s.When) == 0 {
			c.rulef("flow-step-when", "%s: when step requires branches", swhere)
		}
		if s.Kind != "when" && len(s.When) > 0 {
			c.rulef("flow-step-when", "%s: when branches are only allowed on kind=when", swhere)
		}
		referencedInputs := map[string]bool{}
		for _, raw := range s.When {
			w, _ := asMap(raw)
			inputs := stringList(w["inputs"])
			if len(inputs) == 0 {
				c.rulef("flow-step-when", "%s: when branch requires non-empty inputs", swhere)
			}
			for _, input := range inputs {
				referencedInputs[input] = true
				if !containsString(s.InputIDs, input) {
					c.rulef("flow-step-when", "%s: when inputs contains %s which is not declared in step.input", swhere, input)
				}
			}
			if strings.TrimSpace(stringValue(w["description"])) == "" {
				c.rulef("flow-step-when", "%s: when branch requires non-empty description", swhere)
			}
			target := stringValue(w["goto"])
			if target != "$end" {
				if next, ok := index[target]; !ok || next <= i {
					c.rulef("flow-step-goto", "%s: when goto %s must target a later step", swhere, target)
				}
			}
		}
		if s.Kind == "when" {
			for _, input := range s.InputIDs {
				if !referencedInputs[input] {
					c.rulef("flow-step-when", "%s: when step input %s is not referenced by any branch", swhere, input)
				}
			}
		}
		if s.Kind == "frontend" && s.Operation != "" {
			target := allOps[s.Operation]
			if target == nil {
				c.rulef("flow-step-operation", "%s: unknown operation %s", swhere, s.Operation)
			} else if target.FlowID != f.ID && !target.Export {
				c.rulef("flow-step-operation", "%s: external operation %s is not exported", swhere, s.Operation)
			}
			if target != nil && target.FlowID != f.ID && c.viewFlowOwner(target.FlowID) != f.Owner {
				c.rulef("flow-step-operation", "%s: operation %s belongs to another client", swhere, s.Operation)
			}
		}
		if s.Kind != "frontend" && s.Operation != "" {
			c.rulef("flow-step-operation", "%s: operation calls are only allowed on frontend steps", swhere)
		}
		if s.HasAsync {
			if !s.AsyncWait && s.AsyncGoto == "" {
				c.rulef("flow-step-goto", "%s: async.goto is required when async.wait=false", swhere)
			}
			if !s.AsyncOpen && s.AsyncGoto != "" {
				c.rulef("flow-step-goto", "%s: async.goto requires async.open=true", swhere)
			}
			if s.AsyncGoto != "" && s.AsyncGoto != "$end" {
				if next, ok := index[s.AsyncGoto]; !ok || next <= i {
					c.rulef("flow-step-goto", "%s: async.goto %s must target a later step", swhere, s.AsyncGoto)
				}
			}
		}
		if s.Goto == "" {
			c.rulef("flow-step-goto", "%s: goto is required", swhere)
		} else if s.Goto != "$end" {
			if next, ok := index[s.Goto]; !ok || next <= i {
				c.rulef("flow-step-goto", "%s: goto %s must target a later step", swhere, s.Goto)
			}
		}
		// Optional constraints carried by flow steps.
		for _, raw := range asList(s.Raw["validations"]) {
			vid := stringValue(raw)
			if _, _, ok := c.lookupValidation(vid); !ok {
				c.rulef("flow-structure", "%s: unknown validation %s", swhere, vid)
			}
		}
		for _, raw := range asList(s.Raw["lifecycles"]) {
			ref := stringValue(raw)
			if ref != "" && !c.lifecycleRefs[ref] {
				c.rulef("flow-structure", "%s: unknown lifecycle action/gate %s", swhere, ref)
			}
		}
		for _, raw := range asList(s.Raw["permissions"]) {
			perm := stringValue(raw)
			if perm != "" && !c.permissionExists(perm) {
				c.rulef("permission-catalog", "%s: unknown permission %s", swhere, perm)
			}
		}
		rules := stringList(s.Raw["rules"])
		if len(rules) == 0 {
			c.rulef("flow-operation-rules", "%s: step requires non-empty rules", swhere)
		}
		for _, rid := range rules {
			if rid == "" {
				c.rulef("flow-operation-rules", "%s: rule id must be a non-empty string", swhere)
				continue
			}
			if !c.flowRuleExists(rid) {
				c.rulef("flow-operation-rules", "%s: unknown flow rule %s", swhere, rid)
				continue
			}
			if flowID, _, ok := strings.Cut(rid, ".rules."); ok && c.viewFlowOwner(flowID) != f.Owner {
				c.rulef("flow-operation-rules", "%s: flow rule %s belongs to another client", swhere, rid)
			}
		}
		c.checkFlowStepErrors(f, op, s, allOps)
	}
	c.checkFlowReachability(where, op.Steps, index)
	refStep := func(value string) (string, bool) {
		ref, ok := parseFlowStepValue(value)
		return ref.step, ok && ref.service == "" && ref.flow == f.ID
	}
	c.checkViewAsyncDataflow(where, "flow-step-io", op.Steps, index, viewParamList(op.Doc, "returns"), refStep)
	c.checkFlowOperationDataChain(where, op)
	_ = exp
}

func (c *Checker) flowRuleExists(id string) bool {
	if c.flowRuleIDsCache == nil {
		ids := map[string]bool{}
		for _, fd := range c.loadViewFlowDocs() {
			for _, raw := range asList(fd.Doc["rules"]) {
				r, _ := asMap(raw)
				if rid := stringValue(r["id"]); rid != "" {
					ids[fd.ID+".rules."+rid] = true
				}
			}
		}
		c.flowRuleIDsCache = ids
	}
	return c.flowRuleIDsCache[id]
}

func (c *Checker) checkFlowOperationCycles(flows []*viewFlowDoc, allOps map[string]*viewFlowOp) {
	color := map[string]int{}
	var visit func(id string)
	visit = func(id string) {
		op := allOps[id]
		if op == nil {
			return
		}
		color[id] = 1
		for _, s := range op.Steps {
			if s.Kind != "frontend" || s.Operation == "" {
				continue
			}
			switch color[s.Operation] {
			case 1:
				c.rulef("flow-step-operation", "%s: operation call cycle through %s", id, s.Operation)
			case 0:
				visit(s.Operation)
			}
		}
		color[id] = 2
	}
	for _, f := range flows {
		for _, op := range f.Ops {
			if color[op.FullID] == 0 {
				visit(op.FullID)
			}
		}
	}
}

func (c *Checker) checkFlowReachability(where string, steps []*viewStep, index map[string]int) {
	if len(steps) == 0 {
		return
	}
	edges := map[string][]string{}
	add := func(from, to string) {
		if to == "" || to == "$end" {
			return
		}
		if _, ok := index[to]; ok {
			edges[from] = append(edges[from], to)
		}
	}
	for _, s := range steps {
		add(s.ID, s.Goto)
		for _, raw := range s.When {
			w, _ := asMap(raw)
			add(s.ID, stringValue(w["goto"]))
		}
		if s.AsyncOpen {
			add(s.ID, s.AsyncGoto)
		}
	}
	seen := map[string]bool{steps[0].ID: true}
	q := []string{steps[0].ID}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		for _, next := range edges[cur] {
			if !seen[next] {
				seen[next] = true
				q = append(q, next)
			}
		}
	}
	for _, s := range steps {
		if !seen[s.ID] {
			c.rulef("flow-step-goto", "%s: step %s is unreachable", where, s.ID)
		}
	}
}

func (c *Checker) checkFlowStepErrors(f *viewFlowDoc, op *viewFlowOp, s *viewStep, allOps map[string]*viewFlowOp) {
	where := f.Rel + ".operations." + op.ID + ".steps." + s.ID
	protocol := s.Protocol
	if s.Kind == "when" && len(s.Errors) > 0 {
		c.rulef("flow-step-when", "%s: when step must not declare errors", where)
	}
	for _, raw := range s.Errors {
		e, _ := asMap(raw)
		code := stringValue(e["error"])
		if code == "" {
			c.rulef("flow-step-errors", "%s: error is required", where)
			continue
		}
		if !viewErrorCode(c, code) {
			c.rulef("flow-step-errors", "%s: unknown error %s", where, code)
		}
		if c.errorIsBackendFull(code) {
			c.rulef("error-kind", "%s: backend error %s must not be returned by a flow", where, code)
		}
		if s.Kind == "backend" && c.errorIsFrontendFull(code) {
			c.rulef("error-kind", "%s: frontend error %s must not be returned by a backend flow step", where, code)
		}
		sourceItems := asList(e["sources"])
		if len(sourceItems) == 0 {
			c.rulef("flow-step-errors", "%s: error %s requires non-empty sources", where, code)
		}
		biz, hasCode := e["code"]
		if hasCode {
			v, ok := toInt(biz)
			if !ok {
				c.rulef("flow-step-errors", "%s: error %s code must be integer", where, code)
			}
			if want, known := c.errorBizCode[errorCodeName(code)]; known && ok && v != want {
				c.rulef("flow-step-errors", "%s: error %s code %d must be %d", where, code, v, want)
			}
		} else if s.Kind == "backend" && protocol != "" {
			if want, known := c.errorBizCode[errorCodeName(code)]; known && want != 0 {
				info, ok := c.httpOps[protocol]
				if ok && info.Codes[code] {
					c.rulef("flow-step-errors", "%s: protocol error %s requires code %d", where, code, want)
				}
			}
		}
		for _, rawSource := range sourceItems {
			src := stringValue(rawSource)
			if src == "" {
				c.rulef("flow-step-errors", "%s: error %s source must be a non-empty ID string", where, code)
				continue
			}
			if strings.HasPrefix(src, "biz.protocols.") {
				opID, status, ok := contractid.SplitProtocolResponseID(src)
				if !ok {
					c.rulef("flow-step-errors", "%s: error %s source %s must end with .response.<status>", where, code, src)
					continue
				}
				info, exists := c.httpOps[opID]
				if !exists {
					c.rulef("flow-step-errors", "%s: error %s source %s is not a known operation", where, code, opID)
					continue
				}
				if info.StatusErrors == nil {
					// 归一化已报错，原始 operation 元数据没有错误索引，不再级联。
					continue
				}
				if protocol == "" || opID != protocol {
					c.rulef("flow-step-errors", "%s: error %s protocol source %s does not belong to step protocol %s", where, code, src, protocol)
					continue
				}
				n, convErr := strconv.Atoi(status)
				if convErr != nil {
					c.rulef("flow-step-errors", "%s: error %s source %s has invalid response status", where, code, src)
					continue
				}
				baseline := strings.HasPrefix(code, "plug.errors.base.errors.Common")
				if !info.Statuses[n] && (!baseline || c.errorStatus[errorCodeName(code)] != n) {
					c.rulef("flow-step-errors", "%s: error %s source %s has unknown response status", where, code, src)
					continue
				}
				if !baseline && !info.StatusErrors[n][code] {
					c.rulef("flow-step-errors", "%s: error %s is not declared in response %s", where, code, src)
				}
				if s.Kind == "frontend" {
					c.rulef("flow-step-errors", "%s: frontend error %s must not use protocol response source", where, code)
				}
				continue
			}
			if src == "self" {
				continue
			}
			if strings.HasPrefix(src, "view.flows.") {
				if strings.Contains(src, ".rules.") {
					allowed := false
					for _, rr := range stringList(s.Raw["rules"]) {
						if rr == src {
							allowed = true
						}
					}
					if !allowed {
						c.rulef("flow-step-errors", "%s: error %s source %s is not this step's declared rule", where, code, src)
					}
					continue
				}
				flowID, opID, stepID, ok := contractid.SplitFlowStepID(src)
				if !ok {
					c.rulef("flow-step-errors", "%s: error %s source %s is not a valid flow step ID", where, code, src)
					continue
				}
				target := allOps[flowID+".operations."+opID]
				if target == nil {
					c.rulef("flow-step-errors", "%s: error %s source %s is not a declared operation", where, code, src)
					continue
				}
				found := false
				for _, ts := range target.Steps {
					if ts.ID == stepID {
						found = true
						break
					}
				}
				if !found {
					c.rulef("flow-step-errors", "%s: error %s source %s is not a declared step", where, code, src)
					continue
				}
				if s.Kind != "frontend" || s.Operation == "" || s.Operation != target.FullID {
					c.rulef("flow-step-errors", "%s: error %s source %s must belong to the called operation %s", where, code, src, s.Operation)
				}
				continue
			}
			c.rulef("flow-step-errors", "%s: error %s source %s is not a valid source ID", where, code, src)
		}
	}
}
