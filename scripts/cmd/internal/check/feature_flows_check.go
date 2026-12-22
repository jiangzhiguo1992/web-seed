package check

import (
	"path/filepath"
	"strings"
)

type featureFlowInfoExpected struct {
	pages, iframes, popups, protocols, exports map[string]bool
}

type featureFlowDoc struct {
	ID    string
	Rel   string
	Doc   map[string]any
	Owner string
	Ops   []*featureFlowOp
}

type featureFlowOp struct {
	ID     string
	FullID string
	FlowID string
	Export bool
	Doc    map[string]any
	Steps  []*featureStep
	Rules  []string
}

func (c *Checker) loadFeatureFlowDocs() []*featureFlowDoc {
	if c.featureFlowDocsCache != nil {
		return c.featureFlowDocsCache
	}
	schema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		return nil
	}
	var out []*featureFlowDoc
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		id := stringValue(doc["id"])
		if id == "" {
			continue
		}
		fd := &featureFlowDoc{ID: id, Rel: relPath(c.root, file), Doc: doc, Owner: stringValue(doc["owner_client"])}
		for _, raw := range asList(doc["operations"]) {
			opDoc, _ := asMap(raw)
			opID := stringValue(opDoc["id"])
			if opDoc == nil || opID == "" {
				continue
			}
			op := &featureFlowOp{ID: opID, FullID: id + ".operations." + opID, FlowID: id, Doc: opDoc, Export: boolValue(opDoc["export"])}
			op.Steps = c.featureStepList(nil, opDoc)
			for _, rawStep := range asList(opDoc["steps"]) {
				s := parseFeatureStep(rawStep)
				if s == nil {
					continue
				}
				op.Rules = append(op.Rules, stringList(s.Raw["rules"])...)
			}
			fd.Ops = append(fd.Ops, op)
		}
		out = append(out, fd)
	}
	c.featureFlowDocsCache = out
	return out
}

func (c *Checker) checkFeatureFlows() {
	schema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		c.rulef("schema.load", "load feature.flows schema: %v", err)
		return
	}
	c.checkTargets(schema)
	c.checkRules(schema)
	flows := c.loadFeatureFlowDocs()
	allOps := map[string]*featureFlowOp{}
	c.flowOperations = map[string]map[string]bool{}
	c.flowOwnerClient = map[string]string{}
	c.flowOpParams = map[string]map[string]string{}
	for _, f := range flows {
		c.flowOperations[f.ID] = map[string]bool{}
		c.flowOwnerClient[f.ID] = f.Owner
		for _, op := range f.Ops {
			if op.Export && strings.HasPrefix(op.ID, "_") {
				c.rulef("flow-structure", "%s: exported operation %q must not use the private _ prefix", f.Rel, op.ID)
			}
			if !op.Export && !strings.HasPrefix(op.ID, "_") {
				c.rulef("flow-structure", "%s: unexported operation %q must use the private _ prefix", f.Rel, op.ID)
			}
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
	expected := map[string]*featureFlowInfoExpected{}
	for _, f := range flows {
		expected[f.ID] = &featureFlowInfoExpected{pages: map[string]bool{}, iframes: map[string]bool{}, popups: map[string]bool{}, protocols: map[string]bool{}, exports: map[string]bool{}}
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
	for _, fd := range c.loadFeatureDocs() {
		for actionName, rawAction := range fd.Actions {
			action, _ := asMap(rawAction)
			for _, rawStep := range asList(action["steps"]) {
				s := parseFeatureStep(rawStep)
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
		c.checkFeatureFlowPipelines(f)
		c.checkFlowRules(f)
		for _, op := range f.Ops {
			c.checkFlowOperation(f, op, allOps, opUsed, exp)
		}
	}
	c.checkFlowRuleAnchors(flows)
	c.checkFlowOperationCycles(flows, allOps)
}

func (c *Checker) checkFlowOperation(f *featureFlowDoc, op *featureFlowOp, allOps map[string]*featureFlowOp, opUsed map[string]map[string]bool, exp *featureFlowInfoExpected) {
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
	returns := featureParamList(op.Doc, "returns")
	if len(returns) == 0 || stringValue(returns[len(returns)-1]["id"]) != "err" || stringValue(returns[len(returns)-1]["type"]) != "error" || stringValue(returns[len(returns)-1]["value"]) != "*" {
		c.rulef("flow-operation-io", "%s: returns must end with {id: err, type: error, value: \"*\"}", where)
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
			if _, ok := c.httpOps[s.Protocol]; !ok {
				c.rulef("flow-step-protocol", "%s: unknown protocol %s", swhere, s.Protocol)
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
		for _, raw := range s.When {
			w, _ := asMap(raw)
			input := stringValue(w["input"])
			if input != "" && !containsString(s.InputIDs, input) {
				c.rulef("flow-step-when", "%s: when input %s is not declared in step.input", swhere, input)
			}
			target := stringValue(w["goto"])
			if target != "$end" {
				if next, ok := index[target]; !ok || next <= i {
					c.rulef("flow-step-goto", "%s: when goto %s must target a later step", swhere, target)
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
		}
		if s.Kind != "frontend" && s.Operation != "" {
			c.rulef("flow-step-operation", "%s: operation calls are only allowed on frontend steps", swhere)
		}
		if s.HasAsync {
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
		for _, rid := range stringList(s.Raw["rules"]) {
			if rid != "" && !c.flowRuleExists(rid) {
				c.rulef("flow-structure", "%s: unknown flow rule %s", swhere, rid)
			}
		}
		c.checkFlowStepErrors(f, op, s, allOps)
	}
	c.checkFlowReachability(where, op.Steps, index)
	_ = exp
}

func (c *Checker) flowRuleExists(id string) bool {
	if c.flowRuleIDsCache == nil {
		ids := map[string]bool{}
		for _, fd := range c.loadFeatureFlowDocs() {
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

func (c *Checker) checkFlowRules(f *featureFlowDoc) {
	declared := map[string]bool{}
	for _, raw := range asList(f.Doc["rules"]) {
		r, _ := asMap(raw)
		if rid := stringValue(r["id"]); rid != "" {
			declared[rid] = true
		}
	}
	for _, op := range f.Ops {
		for _, s := range op.Steps {
			for _, rid := range stringList(s.Raw["rules"]) {
				if rid == "" {
					continue
				}
				// Rule references may cross flow files; existence is checked globally.
				if !c.flowRuleExists(rid) {
					c.rulef("flow-structure", "%s.operations.%s.steps.%s: unknown rule %s", f.Rel, op.ID, s.ID, rid)
				}
			}
		}
	}
}

func (c *Checker) checkFeatureFlowPipelines(f *featureFlowDoc) {
	info, _ := asMap(f.Doc["info"])
	pipelines := asList(info["pipelines"])
	pipelineIDs := map[string]bool{}
	for _, raw := range pipelines {
		p, _ := asMap(raw)
		if id := stringValue(p["id"]); id != "" {
			// 重复 pipeline id 由 schema.unique_key 报 schema.unique。
			pipelineIDs[id] = true
		}
	}
	covered := map[string]bool{}
	visiting := map[string]bool{}
	var expand func(id string) []string
	expand = func(id string) []string {
		if visiting[id] {
			c.rulef("flow-structure", "%s: pipeline cycle through %s", f.Rel, id)
			return nil
		}
		visiting[id] = true
		defer delete(visiting, id)
		for _, raw := range pipelines {
			p, _ := asMap(raw)
			if stringValue(p["id"]) != id {
				continue
			}
			var out []string
			for _, rawPath := range asList(p["path"]) {
				item, _ := asMap(rawPath)
				opRef, pipeRef := stringValue(item["operation"]), stringValue(item["pipeline"])
				if (opRef == "") == (pipeRef == "") {
					c.rulef("flow-structure", "%s: pipeline %s path item must declare exactly one of operation/pipeline", f.Rel, id)
					continue
				}
				if opRef != "" {
					full := opRef
					if !strings.HasPrefix(full, "feature.flows.") {
						full = f.ID + ".operations." + opRef
					} else if !strings.HasPrefix(full, f.ID+".operations.") {
						// 跨 flow 的 pipeline 路径同样是外部调用，必须服从 operation.export 闸门。
						var target *featureFlowOp
						for _, other := range c.loadFeatureFlowDocs() {
							for _, candidate := range other.Ops {
								if candidate.FullID == full {
									target = candidate
								}
							}
						}
						if target == nil {
							c.rulef("flow-structure", "%s: pipeline %s references unknown external operation %s", f.Rel, id, full)
						} else if !target.Export {
							c.rulef("flow-structure", "%s: pipeline %s calls external operation %s which is not exported (export: true)", f.Rel, id, full)
						}
					}
					out = append(out, full)
					covered[full] = true
				} else {
					full := pipeRef
					if !strings.Contains(full, ".info.pipelines.") {
						full = f.ID + ".info.pipelines." + pipeRef
					}
					// Cross-flow pipeline IDs are supported if they resolve; expand local ones here.
					parts := strings.Split(full, ".info.pipelines.")
					if len(parts) == 2 {
						for _, other := range c.loadFeatureFlowDocs() {
							if other.ID == parts[0] {
								// Reuse this function only for the current flow to keep cycle state local;
								// cross-flow references are validated for existence and cycle by their file.
								if other.ID == f.ID {
									out = append(out, expand(parts[1])...)
								}
							}
						}
					}
				}
			}
			return out
		}
		return nil
	}
	// pipeline id 的唯一性由 schema.unique_key 负责；这里检查展开后的 operation 序列
	// 不重复、同 flow 的展开签名唯一（语义唯一性，schema 无法表达）。
	signatures := map[string]bool{}
	seenPipeline := map[string]bool{}
	for _, raw := range pipelines {
		p, _ := asMap(raw)
		id := stringValue(p["id"])
		if id == "" || seenPipeline[id] {
			continue
		}
		seenPipeline[id] = true
		ops := expand(id)
		if len(ops) == 0 {
			continue
		}
		seenOps := map[string]bool{}
		for _, op := range ops {
			if seenOps[op] {
				c.rulef("flow-structure", "%s: pipeline %s repeats operation %s", f.Rel, id, op)
			}
			seenOps[op] = true
			covered[op] = true
		}
		sig := strings.Join(ops, "->")
		if signatures[sig] {
			c.rulef("flow-structure", "%s: duplicate pipelines path %s", f.Rel, sig)
		}
		signatures[sig] = true
	}
	for _, op := range f.Ops {
		if !covered[op.FullID] {
			c.rulef("flow-structure", "%s: operation %s is not covered by any pipeline", f.Rel, op.ID)
		}
	}
}

func (c *Checker) checkFlowOperationCycles(flows []*featureFlowDoc, allOps map[string]*featureFlowOp) {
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

func (c *Checker) checkFlowReachability(where string, steps []*featureStep, index map[string]int) {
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

func (c *Checker) checkFlowStepErrors(f *featureFlowDoc, op *featureFlowOp, s *featureStep, allOps map[string]*featureFlowOp) {
	where := f.Rel + ".operations." + op.ID + ".steps." + s.ID
	for _, raw := range s.Errors {
		e, _ := asMap(raw)
		code := stringValue(e["error"])
		if code == "" {
			c.rulef("flow-step-errors", "%s: error is required", where)
			continue
		}
		if !featureErrorCode(c, code) {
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
		} else if s.Kind == "backend" && s.Protocol != "" {
			if want, known := c.errorBizCode[errorCodeName(code)]; known && want != 0 {
				info, ok := c.httpOps[s.Protocol]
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
			if strings.HasPrefix(src, "cap.protocols.") {
				if s.Protocol == "" || !strings.HasPrefix(src, s.Protocol+".response.") {
					c.rulef("flow-step-errors", "%s: error %s protocol source %s does not belong to step protocol %s", where, code, src, s.Protocol)
				}
				continue
			}
			if src == "self" {
				continue
			}
			if strings.HasPrefix(src, "feature.flows.") {
				allowed := false
				for _, rr := range stringList(s.Raw["rules"]) {
					if rr == src {
						allowed = true
					}
				}
				if idx := strings.Index(src, ".steps."); idx > 0 {
					if _, _, _, ok := contractidSplitFlowStep(src); ok {
						allowed = true
					}
				}
				if !allowed {
					c.rulef("flow-step-errors", "%s: error %s source %s is not a declared rule or flow step", where, code, src)
				}
				continue
			}
			c.rulef("flow-step-errors", "%s: error %s source %s is not a valid source ID", where, code, src)
		}
	}
}

func contractidSplitFlowStep(ref string) (string, string, string, bool) {
	const marker = ".operations."
	idx := strings.Index(ref, marker)
	if idx < 0 {
		return "", "", "", false
	}
	flowID, rest := ref[:idx], ref[idx+len(marker):]
	opID, stepID, ok := strings.Cut(rest, ".steps.")
	if !ok || opID == "" || stepID == "" {
		return "", "", "", false
	}
	return flowID, opID, stepID, true
}
