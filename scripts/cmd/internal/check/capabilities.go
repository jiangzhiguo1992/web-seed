// capabilities.go 是 capabilities 的主流程与共享类型；各领域校验见 services/lifecycles/queues/crons/http/rules。
package check

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/serviceplan"
	"github.com/yourorg/web-seed/scripts/cmd/internal/stepclosure"
)

type returnType struct {
	typ      string
	nullable bool
}

// addServiceUsedBy 记录一条指向 service 的入边：HTTP operation、异步任务或 kind=service step。
// 放在共享文件，供 services/http/异步任务三个领域文件共同使用。
func (c *Checker) addServiceUsedBy(serviceID, userID string) {
	if serviceID == "" || userID == "" {
		return
	}
	if c.serviceUsedBy == nil {
		c.serviceUsedBy = map[string]map[string]bool{}
	}
	if c.serviceUsedBy[serviceID] == nil {
		c.serviceUsedBy[serviceID] = map[string]bool{}
	}
	c.serviceUsedBy[serviceID][userID] = true
}

// lifecycleSubject 是一个状态维度：实体上的某个状态字段。
type lifecycleSubject struct {
	Entity    string
	Field     string
	Table     string
	ColumnRef string
	Enum      string
}

type serviceMeta struct {
	fileID         string
	module         string
	kind           string
	params         map[string]bool
	requiredParams map[string]bool
	paramTypes     map[string]bool
	paramDecls     map[string]string
	paramNullable  map[string]bool
	typeSchemas    map[string]map[string]any
	errors         map[string]bool
	returns        map[string]returnType
}

// serviceCallableFromService 报告非 protocol 的 kind=service 调用方是否可以调用目标。
// protocol 仅能被 protocol 绑定；internal 只能由同一份 cap.services.<file>（同一包）调用。
func serviceCallableFromService(target serviceMeta, callerFileID string) bool {
	switch target.kind {
	case "public":
		return true
	case "internal":
		return callerFileID != "" && target.fileID == callerFileID
	}
	return false
}

// stepTypeContext 提供 input 值静态类型解析所需的步骤上下文。
type stepTypeContext struct {
	doc         map[string]any
	stepIndex   map[string]int
	steps       []any
	stepOutputs []map[string]returnType
}

// typeShape 是类型名去掉指针/List 包装后的名义形状。
type typeShape struct {
	base  string
	array bool
}

// stepQueryItems 返回 step 声明的 query 项；query 是 {ref, tx} 对象。
func stepQueryItems(step map[string]any) []any {
	if query, _ := step["query"].(map[string]any); query != nil {
		if qid, _ := query["ref"].(string); qid != "" {
			return []any{map[string]any{"ref": qid, "tx": query["tx"]}}
		}
	}
	return nil
}

// stepServiceItems 返回 step 声明的 service 项；service 是单值字符串 ID。
func stepServiceItems(step map[string]any) []any {
	if ref, _ := step["service"].(string); ref != "" {
		return []any{map[string]any{"ref": ref}}
	}
	return nil
}

// payloadField 是消息 payload 字段的静态类型与必填性。
type payloadField struct {
	typ      string
	required bool
}

func (c *Checker) checkCapabilities() {
	c.validationRefs = map[string]map[string]bool{}
	c.serviceStepIDs = map[string]bool{}
	c.flowStepIDs = map[string]bool{}
	c.serviceOwner = map[string]string{}
	c.serviceStepReturns = map[string]map[string]returnType{}
	c.stepService = map[string]string{}
	c.serviceUsedBy = map[string]map[string]bool{}
	c.serviceUsedByDeclared = map[string]map[string]bool{}
	c.serviceKind = map[string]string{}
	c.serviceQueueSteps = map[string]map[string]bool{}
	c.cronIDs = map[string]bool{}
	c.cronServices = map[string]string{}
	c.cronStartSteps = map[string]map[string]bool{}
	c.cronStopSteps = map[string]map[string]bool{}
	c.stepCronRefs = map[string]string{}
	c.loadPlatformInitAnchors()
	serviceSchema, err := c.loadSchemaByType("cap.services")
	if err != nil {
		c.rulef("schema.load", "load cap.services schema: %v", err)
		return
	}
	ruleSchema, err := c.loadSchemaByType("feature.flows")
	if err != nil {
		c.rulef("schema.load", "load feature.flows schema: %v", err)
		return
	}
	lifecycleSchema, err := c.loadSchemaByType("cap.lifecycles")
	if err != nil {
		c.rulef("schema.load", "load cap.lifecycles schema: %v", err)
		return
	}
	queuesSchema, err := c.loadSchemaByType("cap.queues")
	if err != nil {
		c.rulef("schema.load", "load cap.queues schema: %v", err)
		return
	}
	cronSchema, err := c.loadSchemaByType("cap.crons")
	if err != nil {
		c.rulef("schema.load", "load cap.crons schema: %v", err)
		return
	}
	httpSchema, err := c.loadSchemaByType("cap.protocols.http")
	if err != nil {
		c.rulef("schema.load", "load cap.protocols.http schema: %v", err)
		return
	}
	externalSchema, err := c.loadSchemaByType("cap.protocols.external")
	if err != nil {
		if _, statErr := os.Stat(filepath.Join(c.root, "contracts/_meta/cap.protocols.external.yaml")); statErr == nil {
			c.rulef("schema.load", "load cap.protocols.external schema: %v", err)
			return
		}
		// 局部夹具未复制外部协议 meta 时跳过，完整仓库必须加载。
		externalSchema = nil
	}
	routeRel := filepath.Join("contracts/capabilities", "routes.yaml")
	routeSchema, err := c.loadSchemaByType("cap.routes")
	if err != nil {
		// 局部夹具可能只复制被检查类型的 meta；生产仓库同时存在路由实例时必须可加载。
		if _, statErr := os.Stat(filepath.Join(c.root, routeRel)); statErr == nil {
			c.rulef("schema.load", "load cap.routes schema: %v", err)
			return
		}
		routeSchema = nil
	} else {
		routeRel = filepath.Join(routeSchema.Targets.Dir, routeSchema.Targets.Glob)
	}
	// feature.flows 的 rules/targets 由 checkFeatureFlows 统一校验，避免重复执行。
	for _, s := range []*Schema{serviceSchema, lifecycleSchema, httpSchema, externalSchema} {
		if s == nil {
			continue
		}
		c.checkRules(s)
		c.checkTargets(s)
	}
	for _, s := range []*Schema{queuesSchema, cronSchema} {
		c.checkRules(s)
		if err := checkSingletonTargets(s); err != nil {
			c.rulef("schema.targets", "%s: %v", s.ID, err)
		}
	}
	routeInstance := filepath.Join(c.root, routeRel)
	if _, statErr := os.Stat(routeInstance); os.IsNotExist(statErr) {
		if c.contractIDs()["cap.routes"] {
			c.rulef("schema.load", "%s: missing while registered in contracts/index.yaml", relPath(c.root, routeInstance))
		}
		routeSchema = nil
	}
	if routeSchema != nil {
		c.checkRules(routeSchema)
		if err := checkSingletonTargets(routeSchema); err != nil {
			c.rulef("schema.targets", "%s: %v", routeSchema.ID, err)
		}
		if !c.checkHTTPRoutes(routeSchema) {
			return
		}
	}
	c.checkServiceStepFields(serviceSchema)
	if externalSchema != nil {
		c.checkExternalProtocols(externalSchema)
	}

	serviceFiles := glob(c.root, filepath.Join(serviceSchema.Targets.Dir, serviceSchema.Targets.Glob))
	lifecycleFiles := glob(c.root, filepath.Join(lifecycleSchema.Targets.Dir, lifecycleSchema.Targets.Glob))
	tableFiles := []string{}
	if c.tableTargets.Dir != "" && c.tableTargets.Glob != "" {
		tableFiles = glob(c.root, filepath.Join(c.tableTargets.Dir, c.tableTargets.Glob))
	}
	model, err := stepclosure.Load(stepclosure.Sources{
		Services:   serviceFiles,
		Queries:    c.queryFiles(),
		Entities:   c.entityFiles(),
		Lifecycles: lifecycleFiles,
		Tables:     tableFiles,
		Queues:     glob(c.root, filepath.Join(queuesSchema.Targets.Dir, queuesSchema.Targets.Glob)),
		Crons:      glob(c.root, filepath.Join(cronSchema.Targets.Dir, cronSchema.Targets.Glob)),
		ExternalProtocols: func() []string {
			if externalSchema == nil {
				return nil
			}
			return glob(c.root, filepath.Join(externalSchema.Targets.Dir, externalSchema.Targets.Glob))
		}(),
	})
	if err != nil {
		c.rulef("schema.load", "load step closure: %v", err)
		return
	}
	c.closure = model
	c.lifecycleStates = model.Lifecycles
	c.lifecycleActionStates = model.ActionStatesByLifecycle()
	c.lifecycleRefs = model.LifecycleRefs()
	c.lifecycleActionRules = model.ActionRules()
	c.lifecycleActionErrors = model.ActionErrors()
	c.lifecycleGateLifecycle = model.GateLifecycles()
	c.validationErrors = model.Validations
	typeNames := map[string]bool{}
	typeOwners := map[string]string{}
	bareTypeOwners := map[string]string{}
	c.methodTypeDefs = map[string]map[string]any{}
	c.methodReturns = map[string]map[string]returnType{}
	c.serviceRules = map[string]map[string]bool{}
	c.serviceRequiredParams = map[string]map[string]bool{}
	c.serviceParamNullable = map[string]map[string]bool{}
	c.serviceParamDecls = map[string]map[string]string{}
	c.serviceQueries = map[string]map[string]bool{}
	for _, file := range serviceFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		fileID, _ := doc["id"].(string)
		types, _ := asMap(doc["schemas"])
		for name, raw := range types {
			if prev, ok := bareTypeOwners[name]; ok && prev != rel {
				c.rulef("service-schema", "%s: schema name %s already defined in %s; OpenAPI component names are global", rel, name, prev)
			}
			bareTypeOwners[name] = rel
			id := fileID + ".schemas." + name
			if prev, ok := typeOwners[id]; ok && prev != rel {
				c.rulef("service-schema", "%s: type %s already defined in %s", rel, id, prev)
			}
			typeOwners[id] = rel
			typeNames[id] = true
			if def, ok := asMap(raw); ok {
				c.methodTypeDefs[id] = def
			}
		}
	}

	// pass 1：收集 service item 元数据与返回类型。
	serviceIDs := map[string]bool{}
	serviceEdges := map[string][]string{}
	serviceMetaByID := map[string]serviceMeta{}
	serviceItemIDs := map[string]bool{}
	stepIDs := map[string]bool{}
	stepLifecycle := map[string][]stepLifecycleRef{}
	for _, file := range serviceFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		module, _ := doc["owner_module"].(string)
		if fileID != "" {
			c.serviceOwner[fileID] = module
		}
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			name, _ := item["id"].(string)
			if name == "" {
				continue
			}
			id := contractid.ServiceID(fileID, name)
			if serviceIDs[id] {
				c.rulef("service-id", "%s: duplicate service id %s", relPath(c.root, file), id)
			}
			serviceIDs[id] = true
			serviceItemIDs[id] = true
			kind, _ := item["kind"].(string)
			params := map[string]bool{}
			requiredParams := map[string]bool{}
			paramTypes := map[string]bool{}
			paramDecls := map[string]string{}
			paramNullable := map[string]bool{}
			typeSchemas := map[string]map[string]any{}
			if types, ok := asMap(doc["schemas"]); ok {
				for name, raw := range types {
					if def, ok := asMap(raw); ok {
						typeSchemas[fileID+".schemas."+name] = def
					}
				}
			}
			for _, rawParam := range asList(item["params"]) {
				pm, _ := asMap(rawParam)
				pn, _ := pm["id"].(string)
				if pn != "" {
					params[pn] = true
					// ctx 由生成器注入，不作为调用方 input。
					if pn != "ctx" {
						if nullable, _ := pm["nullable"].(bool); !nullable {
							requiredParams[pn] = true
						}
					}
				}
				nullable, _ := pm["nullable"].(bool)
				paramNullable[pn] = nullable
				pt, _ := pm["type"].(string)
				if pt != "" {
					paramDecls[pn] = pt
				}
				pt = normalizeContractType(pt)
				if strings.HasPrefix(pt, "List<") && strings.HasSuffix(pt, ">") {
					pt = strings.TrimSuffix(strings.TrimPrefix(pt, "List<"), ">")
				}
				if pt != "" {
					paramTypes[pt] = true
				}
			}
			// service 不再声明 errors：错误集由各 step 的声明与 query 默认值推导，
			// 用于 kind=service 的 step.errors 子集校验。
			errs := map[string]bool{}
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				kind, _ := step["kind"].(string)
				if kind == "query" && step["errors"] == nil {
					for _, rawQ := range stepQueryItems(step) {
						qo, _ := asMap(rawQ)
						qid, _ := qo["ref"].(string)
						if q, ok := c.queries[qid]; ok {
							for code := range c.queryErrorSet(q) {
								errs[code] = true
							}
						}
					}
					continue
				}
				for _, item := range stepErrors(step["errors"]) {
					if item.Code != "" {
						errs[item.Code] = true
					}
				}
			}
			returns := map[string]returnType{}
			for _, rawReturn := range asList(item["returns"]) {
				rm, _ := asMap(rawReturn)
				rn, _ := rm["id"].(string)
				rt, _ := rm["type"].(string)
				nullable, _ := rm["nullable"].(bool)
				if rn != "" && rt != "" && rn != "err" {
					returns[rn] = returnType{typ: rt, nullable: nullable}
				}
			}
			c.methodReturns[id] = returns
			c.serviceRequiredParams[id] = requiredParams
			c.serviceParamNullable[id] = paramNullable
			c.serviceParamDecls[id] = paramDecls
			c.serviceKind[id] = kind
			serviceMetaByID[id] = serviceMeta{fileID: fileID, module: module, kind: kind, params: params, requiredParams: requiredParams, paramTypes: paramTypes, paramDecls: paramDecls, paramNullable: paramNullable, typeSchemas: typeSchemas, errors: errs, returns: returns}
			stepQueries := map[string]bool{}
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				if c.serviceRules[id] == nil {
					c.serviceRules[id] = map[string]bool{}
				}
				for _, item := range stepRules(step["rules"]) {
					if item.Rule != "" {
						c.serviceRules[id][item.Rule] = true
					}
				}
				for _, rawS := range stepServiceItems(step) {
					so, _ := asMap(rawS)
					if ref, _ := so["ref"].(string); ref != "" {
						serviceEdges[id] = append(serviceEdges[id], ref)
					}
				}
				for _, rawQ := range stepQueryItems(step) {
					qo, _ := asMap(rawQ)
					qid, _ := qo["ref"].(string)
					if qid == "" {
						continue
					}
					stepQueries[qid] = true
				}
			}
			c.serviceQueries[id] = stepQueries
			for _, rawStep := range asList(item["steps"]) {
				step, _ := asMap(rawStep)
				sid, _ := step["id"].(string)
				if sid == "" {
					continue
				}
				stepID := contractid.PathID(id, "steps", sid)
				stepIDs[stepID] = true
				c.serviceStepIDs[stepID] = true
				switch kind := stringValue(step["kind"]); kind {
				case "queue":
					if ref := stringValue(step["queue"]); ref != "" {
						if c.serviceQueueSteps[ref] == nil {
							c.serviceQueueSteps[ref] = map[string]bool{}
						}
						c.serviceQueueSteps[ref][stepID] = true
					}
				case "cron_start":
					if ref := stringValue(step["cron"]); ref != "" {
						c.stepCronRefs[stepID] = ref
						if c.cronStartSteps[ref] == nil {
							c.cronStartSteps[ref] = map[string]bool{}
						}
						c.cronStartSteps[ref][stepID] = true
					}
				case "cron_stop":
					if ref := stringValue(step["cron"]); ref != "" {
						c.stepCronRefs[stepID] = ref
						if c.cronStopSteps[ref] == nil {
							c.cronStopSteps[ref] = map[string]bool{}
						}
						c.cronStopSteps[ref][stepID] = true
					}
				}
				c.serviceStepReturns[stepID] = map[string]returnType{}
				for _, rawOut := range asList(step["output"]) {
					out, _ := asMap(rawOut)
					outID, _ := out["id"].(string)
					outType, _ := out["type"].(string)
					nullable, _ := out["nullable"].(bool)
					if outID != "" && outType != "" {
						c.serviceStepReturns[stepID][outID] = returnType{typ: outType, nullable: nullable}
					}
				}
				c.stepService[stepID] = id
				for _, rawV := range asList(step["validations"]) {
					vid, _ := rawV.(string)
					if vid == "" {
						continue
					}
					if c.validationRefs[vid] == nil {
						c.validationRefs[vid] = map[string]bool{}
					}
					c.validationRefs[vid][stepID] = true
				}
				for _, lc := range stepLifecycleRefs(step["lifecycles"]) {
					stepLifecycle[stepID] = append(stepLifecycle[stepID], lc)
				}
			}
		}
	}

	c.serviceCalls = map[string]map[string]bool{}
	for caller, callees := range serviceEdges {
		set := map[string]bool{}
		for _, callee := range callees {
			set[callee] = true
		}
		c.serviceCalls[caller] = set
	}
	c.checkAccess()

	// query 返回类型：供 step 输出路径解析；err 不参与结果形状。
	c.queryReturnTypes = map[string]map[string]returnType{}
	for qid, q := range c.queries {
		m := map[string]returnType{}
		for _, r := range q.Returns {
			if r.Kind == "error" {
				continue
			}
			typ := r.Type
			switch r.Kind {
			case "entity":
				typ = r.Entity
			case "scalar":
				typ = r.Type
			}
			if typ == "" {
				typ = "any"
			}
			if r.List {
				typ = "List<" + typ + ">"
			}
			m[r.Name] = returnType{typ: typ, nullable: r.Nullable}
		}
		c.queryReturnTypes[qid] = m
	}

	c.serviceIDs = serviceIDs

	// pass 2：校验 services 文档。
	var serviceDocs []serviceplan.Document
	for _, file := range serviceFiles {
		doc, err := loadYAML(file)
		if err != nil {
			c.rulef("schema.load", "%s: %v", relPath(c.root, file), err)
			continue
		}
		c.checkServiceDoc(doc, relPath(c.root, file), serviceSchema, typeNames)
		fileID, _ := doc["id"].(string)
		serviceDocs = append(serviceDocs, serviceplan.Document{FileID: fileID, Rel: relPath(c.root, file), Doc: doc})
	}
	c.checkServicePlan(serviceDocs)
	c.checkSchemaCycles()

	// rules / states / queues 先收集 ID，再互相校验。
	ruleIDs := map[string]bool{}
	for _, file := range glob(c.root, filepath.Join(ruleSchema.Targets.Dir, ruleSchema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		contractid.NormalizeFlowRules(doc, strings.TrimSuffix(filepath.Base(file), ".yaml"))
		for _, raw := range asList(doc["rules"]) {
			item, _ := asMap(raw)
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			if ruleIDs[id] {
				c.rulef("flow-refs", "%s: duplicate rule id %s", relPath(c.root, file), id)
			}
			ruleIDs[id] = true
		}
	}
	c.ruleIDSet = ruleIDs
	queueIDs := map[string]bool{}
	c.queuePayloads = map[string]map[string]payloadField{}
	if doc, err := loadYAML(filepath.Join(c.root, queuesSchema.Targets.Dir, queuesSchema.Targets.Glob)); err == nil {
		for _, raw := range asList(doc["queues"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id == "" {
				continue
			}
			full := contractid.QueueID(id)
			queueIDs[full] = true
			c.queuePayloads[full] = messagePayloadFields(item["payload"])
		}
	}
	if doc, err := loadYAML(filepath.Join(c.root, cronSchema.Targets.Dir, cronSchema.Targets.Glob)); err == nil {
		for _, raw := range asList(doc["crons"]) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if id == "" {
				continue
			}
			full := contractid.CronID(id)
			c.cronIDs[full] = true
			c.cronServices[full] = stringValue(item["service"])
		}
	}
	c.lifecycleSubjectTables = map[string]map[string]bool{}
	c.lifecycleSubjectEntities = map[string]map[string]bool{}
	c.lifecycleSubjectDims = map[string]map[string]bool{}
	c.lifecycleColumns = map[string]map[string]bool{}
	requiresGraph := map[string][]string{}
	dimensions := map[string]string{}
	enumStates := map[string]map[string]bool{}
	enumOwners := map[string]map[string]bool{}
	for _, file := range glob(c.root, filepath.Join(lifecycleSchema.Targets.Dir, lifecycleSchema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		fileID, _ := doc["id"].(string)
		subjects := c.lifecycleSubjects(doc["subjects"])
		states := map[string]bool{}
		statesObj, _ := asMap(doc["states"])
		for _, name := range lifecycleStateValues(statesObj["values"]) {
			states[name] = true
		}
		for _, subj := range subjects {
			if subj.Entity == "" || subj.Field == "" {
				continue
			}
			if subj.Table != "" {
				if c.lifecycleSubjectTables[fileID] == nil {
					c.lifecycleSubjectTables[fileID] = map[string]bool{}
				}
				c.lifecycleSubjectTables[fileID][subj.Table] = true
			}
			if subj.Entity != "" {
				if c.lifecycleSubjectEntities[fileID] == nil {
					c.lifecycleSubjectEntities[fileID] = map[string]bool{}
				}
				c.lifecycleSubjectEntities[fileID][subj.Entity] = true
			}
			if c.lifecycleSubjectDims[fileID] == nil {
				c.lifecycleSubjectDims[fileID] = map[string]bool{}
			}
			c.lifecycleSubjectDims[fileID][subj.Entity+"\x00"+subj.Field] = true
			if subj.ColumnRef != "" {
				if c.lifecycleColumns[subj.ColumnRef] == nil {
					c.lifecycleColumns[subj.ColumnRef] = map[string]bool{}
				}
				c.lifecycleColumns[subj.ColumnRef][fileID] = true
			}
			key := subj.Entity + "." + subj.Field
			if prev, ok := dimensions[key]; ok {
				c.rulef("lifecycle-dimension", "%s: dimension %s already declared by %s", rel, key, prev)
			}
			dimensions[key] = fileID
			if subj.Enum != "" && len(states) > 0 {
				if enumStates[subj.Enum] == nil {
					enumStates[subj.Enum] = map[string]bool{}
				}
				for name := range states {
					enumStates[subj.Enum][name] = true
				}
				if enumOwners[subj.Enum] == nil {
					enumOwners[subj.Enum] = map[string]bool{}
				}
				enumOwners[subj.Enum][fileID] = true
			}
		}
		collectRequires := func(item map[string]any) {
			for _, rawReq := range asList(item["requires"]) {
				rm, _ := asMap(rawReq)
				ref, _ := rm["lifecycle"].(string)
				if ref != "" && ref != fileID {
					requiresGraph[fileID] = append(requiresGraph[fileID], ref)
				}
			}
		}
		if create, ok := asMap(doc["create"]); ok {
			collectRequires(create)
		}
		if destroy, ok := asMap(doc["destroy"]); ok {
			collectRequires(destroy)
		}
		for _, raw := range asList(doc["transitions"]) {
			item, _ := asMap(raw)
			collectRequires(item)
		}
	}

	c.checkLifecycleEnumCoverage(enumStates, enumOwners)
	c.checkLifecycleRequiresCycles(requiresGraph)
	c.serviceRules = model.ServiceRules()
	c.serviceStepRules = model.StepRules()
	c.serviceStepErrors = model.StepErrors()
	c.serviceErrorClosure = model.ServiceErrors()
	c.queueErrors = model.QueueErrorClosure()
	c.cronErrors = model.CronErrorClosure()
	for id, errs := range c.serviceErrorClosure {
		meta := serviceMetaByID[id]
		meta.errors = errs
		serviceMetaByID[id] = meta
	}

	// pass 3：按 kind 回查 step 引用。
	for _, file := range serviceFiles {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		fileID, _ := doc["id"].(string)
		module, _ := doc["owner_module"].(string)
		for _, raw := range asList(doc["services"]) {
			item, _ := asMap(raw)
			name, _ := item["id"].(string)
			if name == "" {
				continue
			}
			c.checkServiceItem(item, relPath(c.root, file), contractid.ServiceID(fileID, name), module, serviceMetaByID, ruleIDs, queueIDs, c.lifecycleRefs, typeNames)
		}
	}

	c.checkServiceCycles(serviceEdges)

	// feature.flows 的 step.validations/lifecycles 与 service step 共用同一组反向锚点。
	if flowSchema, err := c.loadSchemaByType("feature.flows"); err == nil {
		for _, file := range glob(c.root, filepath.Join(flowSchema.Targets.Dir, flowSchema.Targets.Glob)) {
			doc, err := loadYAML(file)
			if err != nil {
				continue
			}
			flowID, _ := doc["id"].(string)
			for _, rawOp := range asList(doc["operations"]) {
				op, _ := asMap(rawOp)
				opID, _ := op["id"].(string)
				for _, rawStep := range asList(op["steps"]) {
					step, _ := asMap(rawStep)
					sid, _ := step["id"].(string)
					if flowID == "" || opID == "" || sid == "" {
						continue
					}
					stepID := flowID + ".operations." + opID + ".steps." + sid
					stepIDs[stepID] = true
					c.flowStepIDs[stepID] = true
					for _, rawV := range asList(step["validations"]) {
						vid, _ := rawV.(string)
						if vid == "" {
							continue
						}
						if c.validationRefs[vid] == nil {
							c.validationRefs[vid] = map[string]bool{}
						}
						c.validationRefs[vid][stepID] = true
					}
					for _, lc := range stepLifecycleRefs(step["lifecycles"]) {
						stepLifecycle[stepID] = append(stepLifecycle[stepID], lc)
					}
				}
			}
		}
	}

	// pass 4：states / queues / crons；feature.flows 文档由 checkFeatureFlows 统一校验。
	for _, file := range glob(c.root, filepath.Join(lifecycleSchema.Targets.Dir, lifecycleSchema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		c.checkLifecycleDoc(doc, relPath(c.root, file), lifecycleSchema, stepIDs, stepLifecycle, c.lifecycleStates)
	}
	jobServices := c.checkQueuesDoc(queuesSchema, serviceMetaByID, stepIDs)
	for svc := range c.checkCronsDoc(cronSchema, serviceMetaByID) {
		jobServices[svc] = true
	}
	c.checkHTTPBindings(httpSchema, serviceMetaByID, typeNames, jobServices)
	c.checkServiceUsedBy()
}
