// services.go 校验 biz.services 的文档、服务项与步骤。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// serviceIDFromStepID 从 biz.services.<file>.services.<id>.steps.<step> 取回 service ID。
func serviceIDFromStepID(stepID string) string {
	if idx := strings.Index(stepID, ".steps."); idx >= 0 {
		return stepID[:idx]
	}
	return ""
}

// serviceContractID 从 service / service step ID 取回所在 biz.services.<file>。
func serviceContractID(id string) string {
	if idx := strings.LastIndex(id, ".services."); idx >= 0 {
		return id[:idx]
	}
	return ""
}

// addServiceErrorSources 把一个子 service 的错误来源展开为具体 step ID；
// 没有 step 级信息时回退到 service ID，供局部夹具使用。
func (c *Checker) addServiceErrorSources(add func(string, string), serviceID, code string) {
	if c.serviceStepErrors != nil {
		var sources []string
		for stepID, errs := range c.serviceStepErrors {
			if serviceIDFromStepID(stepID) == serviceID && errs[code] {
				sources = append(sources, stepID)
			}
		}
		if len(sources) > 0 {
			sort.Strings(sources)
			for _, source := range sources {
				add(code, source)
			}
			return
		}
	}
	add(code, serviceID)
}

// stepKindFields 是每种 step kind 的专属字段；公共字段由 checkServiceItem 统一放行。
var stepKindFields = map[string][]string{
	"query":      {"input", "output", "query"},
	"service":    {"input", "output", "service"},
	"protocol":   {"input", "output", "protocol"},
	"queue":      {"input", "output", "queue"},
	"cron_start": {"input", "output", "cron"},
	"cron_stop":  {"input", "output", "cron"},
	"logic":      {"input", "output"},
	"when":       {"input", "output", "when"},
}

// checkServiceStepFields 保证 Go 侧 step 字段白名单与 _meta 的 steps.item_fields 同步：
// 模板新增/删除字段而 checker 未同步时直接失败，避免硬字段静默失效。
// addServiceUsedByDeclared 记录契约里手写的 service.used_by。
func (c *Checker) addServiceUsedByDeclared(serviceID string, raw any) {
	if serviceID == "" {
		return
	}
	if c.serviceUsedByDeclared == nil {
		c.serviceUsedByDeclared = map[string]map[string]bool{}
	}
	c.serviceUsedByDeclared[serviceID] = stringSet(asList(raw))
}

// checkServiceUsedBy 对账 service.used_by：由 gen-graph 从 HTTP/异步/服务调用反推出入边。
func (c *Checker) checkServiceUsedBy() {
	ids := make([]string, 0, len(c.serviceUsedByDeclared))
	for id := range c.serviceUsedByDeclared {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, sid := range ids {
		declared := c.serviceUsedByDeclared[sid]
		if len(declared) == 0 {
			continue // 空值由 schema.generated-range 报出
		}
		want := c.serviceUsedBy[sid]
		if want == nil {
			want = map[string]bool{}
		}
		if !sameSet(declared, want) {
			c.rulef("service-used-by", "%s: service.used_by must be %v, got %v", sid, sortedKeys(want), sortedKeys(declared))
		}
	}
}

func (c *Checker) checkServiceStepFields(schema *Schema) {
	services, ok := contractspec.FindField(schema.Fields, "services")
	if !ok {
		c.rulef("schema.types", "biz.services: fields.services is missing")
		return
	}
	steps, ok := contractspec.FindField(services.ItemFields, "steps")
	if !ok {
		c.rulef("schema.types", "biz.services: services.item_fields.steps is missing")
		return
	}
	want := map[string]bool{
		"id": true, "kind": true, "summary": true,
		"errors": true, "lifecycles": true, "validations": true, "permissions": true, "rules": true, "async": true, "goto": true,
	}
	for _, fields := range stepKindFields {
		for _, name := range fields {
			want[name] = true
		}
	}
	if query, ok := contractspec.FindField(steps.ItemFields, "query"); ok {
		c.stepQueryPattern = query.Pattern
	}
	if service, ok := contractspec.FindField(steps.ItemFields, "service"); ok {
		c.stepServicePattern = service.Pattern
	}
	got := fieldNameSet(steps.ItemFields)
	for name := range want {
		if !got[name] {
			c.rulef("schema.types", "biz.services: _meta steps.item_fields is missing %q required by checker", name)
		}
	}
	for name := range got {
		if !want[name] {
			c.rulef("schema.types", "biz.services: _meta steps.item_fields declares unknown field %q", name)
		}
	}
	if kind, ok := contractspec.FindField(steps.ItemFields, "kind"); ok {
		for _, raw := range kind.Enum {
			if _, ok := stepKindFields[fmt.Sprint(raw)]; !ok {
				c.rulef("schema.types", "biz.services: kind enum %v has no stepKindFields entry", raw)
			}
		}
	}
}

func (c *Checker) checkServiceDoc(doc map[string]any, rel string, schema *Schema, typeNames map[string]bool) {
	c.nodeKinds = schema.NodeKinds
	c.propertyKeys = schema.PropertyKeys
	c.valueTypes = schema.ValueTypes
	c.invalidateTypeExprCache()
	c.validateDoc(doc, schema.Fields, rel)
	c.checkFieldOrder(rel, schema.Fields, orderRules{})
	c.checkTargetFileName(schema, filepath.Base(rel), rel)
	c.checkStability(doc, rel)
	fileID, _ := doc["id"].(string)
	want := schema.Targets.FileID(filepath.Base(rel))
	if fileID != want {
		c.rulef("service-id", "%s: id %q must be %q", rel, fileID, want)
	}
	if types, ok := asMap(doc["schemas"]); ok {
		c.checkTypeRefs(types, typeNames, rel)
		c.checkPageSchemas(types, rel)
	}
	for _, raw := range asList(doc["services"]) {
		item, _ := asMap(raw)
		name, _ := item["id"].(string)
		c.addServiceUsedByDeclared(contractid.ServiceID(fileID, name), item["used_by"])
		// service/param/return/step 及 step 子项的重复 id 由 schema.unique_key/unique 报 schema.unique。
		params := asList(item["params"])
		if len(params) == 0 {
			c.rulef("service-signature", "%s.%s: params[0] must be ctx", rel, name)
		} else if first, _ := asMap(params[0]); first["id"] != "ctx" || first["type"] != "context.Context" {
			c.rulef("service-signature", "%s.%s: params[0] must be ctx context.Context", rel, name)
		}
		for _, rawParam := range params {
			pm, _ := asMap(rawParam)
			c.checkServiceParamDefault(pm, rel, name)
		}
		returns := asList(item["returns"])
		if len(returns) == 0 {
			c.rulef("service-signature", "%s.%s: returns must end with err error", rel, name)
		} else if last, _ := asMap(returns[len(returns)-1]); last["id"] != "err" || last["type"] != "error" {
			c.rulef("service-signature", "%s.%s: returns must end with err error", rel, name)
		}
		for _, rawReturn := range returns {
			rm, _ := asMap(rawReturn)
			rn, _ := rm["id"].(string)
			if rn == "err" {
				if value, _ := rm["value"].(string); value != "*" {
					c.rulef("service-signature", "%s.%s: return err must declare value \"*\"", rel, name)
				}
			}
		}
		for _, rawParam := range asList(item["params"]) {
			pm, _ := asMap(rawParam)
			c.checkTypeName(pm["type"], typeNames, rel+":"+name)
		}
		for _, rawReturn := range asList(item["returns"]) {
			rm, _ := asMap(rawReturn)
			if rn, _ := rm["id"].(string); rn == "err" {
				continue
			}
			c.checkTypeName(rm["type"], typeNames, rel+":"+name)
		}
	}
}

// checkPageSchemas 要求 *Page schema 使用统一分页形状。
func (c *Checker) checkPageSchemas(types map[string]any, rel string) {
	for name, raw := range types {
		if !strings.HasSuffix(name, "Page") {
			continue
		}
		schema, _ := asMap(raw)
		props := map[string]map[string]any{}
		for _, rawProp := range asList(schema["properties"]) {
			p, _ := asMap(rawProp)
			if field, _ := p["id"].(string); field != "" {
				props[field] = p
			}
		}
		want := map[string]string{
			"items": "_types.schemas.array", "offset": "_types.customs.PageOffset",
			"limit": "_types.customs.PageLimit", "has_more": "_types.basics.boolean",
		}
		for field, typ := range want {
			p := props[field]
			if p == nil {
				c.rulef("service-page-schema", "%s: schema %s is missing pagination field %s", rel, name, field)
				continue
			}
			if required, _ := p["required"].(bool); !required {
				c.rulef("service-page-schema", "%s: schema %s pagination field %s must be required", rel, name, field)
			}
			if got, _ := asMap(p["schema"]); got != nil {
				if field == "items" {
					if kind, _ := got["kind"].(string); kind != "_types.schemas.array" {
						c.rulef("service-page-schema", "%s: schema %s field items kind must be _types.schemas.array, got %s", rel, name, kind)
					}
					continue
				}
				if value, _ := got["type"].(string); value != typ {
					c.rulef("service-page-schema", "%s: schema %s field %s type must be %s, got %s", rel, name, field, typ, value)
				}
			}
		}
	}
}

// isCamelIdentifier 判断 name 是否为仅含 ASCII 字母数字且首字符为字母的驼峰标识符。
func isCamelIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if i == 0 {
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')) {
				return false
			}
			continue
		}
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')) {
			return false
		}
	}
	return true
}

// placeholderParamValidation 判断 params.validation 是否只是待补充占位文本。
func placeholderParamValidation(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "todo", "tbd", "todo:", "tbd:", "待补充", "待定", "暂无", "无", "占位", "placeholder":
		return true
	}
	return strings.HasPrefix(v, "todo:") || strings.HasPrefix(v, "todo：") || strings.HasPrefix(v, "tbd:") || strings.Contains(v, "待补充")
}

func (c *Checker) checkServiceItem(doc map[string]any, rel, id, module string, serviceMeta map[string]serviceMeta, ruleIDs, queueIDs map[string]bool, lifecycleRefs map[string]bool, typeNames map[string]bool) {
	kind, _ := doc["kind"].(string)
	name, _ := doc["id"].(string)
	if name != "" {
		if !isCamelIdentifier(name) {
			c.rulef("service-kind", "%s: service id %q must be a camelCase Go identifier without underscores", rel, name)
		} else if kind == "internal" && (name[0] < 'a' || name[0] > 'z') {
			c.rulef("service-kind", "%s: kind=internal service id %q must be lowerCamelCase", rel, name)
		} else if kind != "internal" && (name[0] < 'A' || name[0] > 'Z') {
			c.rulef("service-kind", "%s: kind=%s service id %q must be PascalCase", rel, kind, name)
		}
		for i, rawParam := range asList(doc["params"]) {
			param, _ := asMap(rawParam)
			paramID := stringValue(param["id"])
			validation := strings.TrimSpace(stringValue(param["validation"]))
			if validation == "" {
				c.rulef("service-param-validation", "%s: service %s params[%d] (%s) requires non-empty validation text", rel, name, i, paramID)
				continue
			}
			if kind == "protocol" && placeholderParamValidation(validation) {
				c.rulef("service-param-validation", "%s: service %s params[%d] (%s) validation must describe real checks, got placeholder %q", rel, name, i, paramID, validation)
			}
		}
	}
	steps := asList(doc["steps"])
	if len(steps) == 0 {
		return // 空列表由 schema.min_items 报出
	}
	stepOutputs := make([]map[string]returnType, len(steps))
	stepIndex := map[string]int{}
	allIndex := map[string]int{}
	for idx, raw := range steps {
		step, _ := asMap(raw)
		if sid, _ := step["id"].(string); sid != "" {
			allIndex[sid] = idx
		}
	}
	tc := stepTypeContext{doc: doc, stepIndex: stepIndex, steps: steps, stepOutputs: stepOutputs}
	reach := buildStepReach(steps, allIndex)
	stepRefs := make([]map[string]bool, len(steps))
	exitRefs := map[string]bool{}
	consumed := map[string]bool{}
	usedParams := map[string]bool{}
	for i, raw := range steps {
		step, _ := asMap(raw)
		stepID, _ := step["id"].(string)
		if _, exists := stepIndex[stepID]; !exists {
			stepIndex[stepID] = i
		}
		kind, _ := step["kind"].(string)
		stepRefs[i] = map[string]bool{}
		input := c.parseInputMap(step["input"], rel, stepID, "step")
		checkInputValues := func(refs map[string]any) {
			for _, rawExpr := range refs {
				c.checkServiceParamExpr(rawExpr, doc, stepIndex, allIndex, reach, stepOutputs, steps, rel, stepID)
				expr, _ := rawExpr.(string)
				if root, ok := inputExprRoot(expr); ok {
					usedParams[root] = true
				}
				if _, ref, field, ok := contractid.SplitServiceStepValue(expr); ok {
					consumed[ref+"."+outputRoot(field)] = true
					stepRefs[i][ref] = true
				}
			}
		}
		checkInputValues(input)
		c.checkStepWhen(step, input, kind, tc, rel, stepID, allIndex, i)
		if target, _ := step["goto"].(string); target != "" {
			c.checkGoto(rel, stepID, target, allIndex, i)
		}
		if async, ok := asMap(step["async"]); ok {
			open, _ := async["open"].(bool)
			wait := true
			if value, ok := async["wait"].(bool); ok {
				wait = value
			}
			target, _ := async["goto"].(string)
			if !wait && target == "" {
				c.rulef("service-async", "%s: step %s async.goto is required when async.wait=false", rel, stepID)
			}
			if target != "" {
				if !open {
					c.rulef("service-async", "%s: step %s async.goto requires async.open: true", rel, stepID)
				} else {
					c.checkAsyncGoto(rel, stepID, target, allIndex, i)
				}
			}
		}
		allowed := map[string]bool{
			"id": true, "kind": true, "summary": true, "errors": true, "lifecycles": true, "validations": true, "permissions": true, "rules": true, "async": true, "goto": true,
		}
		for _, field := range stepKindFields[kind] {
			allowed[field] = true
		}
		for field := range step {
			if !allowed[field] {
				c.rulef("service-step-fields", "%s: step %s kind=%s does not allow field %s", rel, stepID, kind, field)
			}
		}

		targetServiceRef := ""
		if step["rules"] == nil {
			c.rulef("service-step-shape", "%s: step %s kind=%s requires non-empty rules", rel, stepID, kind)
		}
		expectedErrors := map[string]map[string]bool{}
		addExpected := func(code, source string) {
			if code == "" || source == "" {
				return
			}
			if expectedErrors[code] == nil {
				expectedErrors[code] = map[string]bool{}
			}
			expectedErrors[code][source] = true
		}
		switch kind {
		case "query":
			query, _ := asMap(step["query"])
			qid, _ := query["ref"].(string)
			if qid == "" {
				c.rulef("service-step-target", "%s: step %s kind=query requires query ref", rel, stepID)
			} else if c.stepQueryPattern != "" && !match(c.stepQueryPattern, qid) {
				c.rulef("service-ref", "%s: step %s query ref %s does not match data.queries.<file>.queries.<id>", rel, stepID, qid)
			} else if q, ok := c.queries[qid]; !ok {
				c.rulef("service-ref", "%s: step %s unknown query %s", rel, stepID, qid)
			} else {
				if q.OwnerModule != "" && module != "" && q.OwnerModule != module {
					c.rulef("service-query-module", "%s: step %s query %s belongs to %s; cross-module access must go through kind=service", rel, stepID, qid, q.OwnerModule)
				}
				c.checkQueryInput(input, q, qid, rel, stepID, tc)
				c.checkStepOutputTarget(step, c.queryReturnTypes[qid], "query "+qid, rel, stepID)
				for code := range c.queryErrorSet(q) {
					addExpected(code, qid)
				}
			}
		case "service":
			ref, _ := step["service"].(string)
			targetServiceRef = ref
			if ref == "" {
				c.rulef("service-step-target", "%s: step %s kind=service requires service ref", rel, stepID)
			} else if c.stepServicePattern != "" && !match(c.stepServicePattern, ref) {
				c.rulef("service-ref", "%s: step %s service ref %s does not match biz.services.<file>.services.<id>", rel, stepID, ref)
			} else if target, ok := serviceMeta[ref]; !ok {
				c.rulef("service-ref", "%s: step %s unknown service %s", rel, stepID, ref)
			} else {
				c.addServiceUsedBy(ref, id)
				if !serviceCallableFromService(target, serviceContractID(id)) {
					c.rulef("service-kind", "%s: step %s cannot call %s service %s from %s", rel, stepID, target.kind, ref, target.fileID)
				}
				c.checkServiceInput(input, target, ref, rel, stepID, tc)
				c.checkStepOutputTarget(step, target.returns, "service "+ref, rel, stepID)
				for code := range target.errors {
					c.addServiceErrorSources(addExpected, ref, code)
				}
			}
		case "logic", "protocol":
			if kind == "protocol" {
				ref := stringValue(step["protocol"])
				if ref == "" {
					c.rulef("service-step-target", "%s: step %s kind=protocol requires protocol ref", rel, stepID)
				} else if !strings.HasPrefix(ref, "biz.protocols.external.") {
					c.rulef("service-ref", "%s: step %s protocol ref %s must start with biz.protocols.external.", rel, stepID, ref)
				} else if op, ok := c.externalProtocolOps[ref]; !ok {
					if c.externalProtocolOps != nil {
						c.rulef("service-ref", "%s: step %s unknown external protocol operation %s", rel, stepID, ref)
					}
				} else {
					c.checkExternalProtocolStep(op, input, step, rel, stepID)
					for code := range op.PlugErrors {
						addExpected(code, ref)
					}
				}
			}
			if step["output"] == nil {
				c.rulef("service-step-shape", "%s: step %s kind=%s requires output", rel, stepID, kind)
			}
			if step["errors"] == nil {
				c.rulef("service-step-shape", "%s: step %s kind=%s requires errors", rel, stepID, kind)
			}
		case "queue":
			if len(asList(step["output"])) > 0 {
				c.rulef("service-step-shape", "%s: step %s kind=queue output must be empty", rel, stepID)
			}
			c.checkStepQueueTarget(step, input, rel, stepID, queueIDs, tc)
			if ref := stringValue(step["queue"]); ref != "" {
				for code := range c.queueErrors[ref] {
					addExpected(code, ref)
				}
			}
		case "cron_start", "cron_stop":
			ref := stringValue(step["cron"])
			if ref == "" {
				c.rulef("service-step-target", "%s: step %s kind=%s requires cron ref", rel, stepID, kind)
			} else if c.cronIDs != nil && !c.cronIDs[ref] {
				c.rulef("service-ref", "%s: step %s unknown cron %s", rel, stepID, ref)
			} else if svc := c.cronServices[ref]; svc != "" && svc == id {
				c.rulef("service-ref", "%s: step %s kind=%s cron %s is handled by the same service %s; start/stop steps must be outside the handler", rel, stepID, kind, ref, svc)
			}
			if len(asList(step["input"])) > 0 {
				c.rulef("service-step-shape", "%s: step %s kind=%s input must be empty", rel, stepID, kind)
			}
			if len(asList(step["output"])) > 0 {
				c.rulef("service-step-shape", "%s: step %s kind=%s output must be empty", rel, stepID, kind)
			}
			if ref != "" {
				for code := range c.cronErrors[ref] {
					addExpected(code, ref)
				}
			}
		case "when":
			if len(asList(step["output"])) > 0 {
				c.rulef("service-step-shape", "%s: step %s kind=when output must be empty", rel, stepID)
			}
			if step["when"] == nil {
				c.rulef("service-step-shape", "%s: step %s kind=when requires when", rel, stepID)
			}
		}

		if rawPermissions, ok := step["permissions"]; ok {
			// permissions 为空或重复由 schema.range / schema.unique 校验。
			for _, permission := range stringList(rawPermissions) {
				if !c.permissionExists(permission) {
					c.rulef("permission-catalog", "%s: step %s references unknown permission %s", rel, stepID, permission)
				}
			}
		}

		refs := stepLifecycleRefs(step["lifecycles"])
		for _, lc := range refs {
			if !lifecycleRefs[lc.Ref] {
				c.rulef("service-ref", "%s: step %s unknown lifecycle ref %s", rel, stepID, lc.Ref)
				continue
			}
		}
		if kind == "query" {
			query, _ := asMap(step["query"])
			if q := c.queries[stringValue(query["ref"])]; q != nil {
				c.checkStepQueryLifecycleBindings(rel, stepID, q, refs)
			}
		}

		stepOutput := map[string]returnType{}
		if step["output"] != nil {
			for _, rawOut := range asList(step["output"]) {
				om, _ := asMap(rawOut)
				name, _ := om["id"].(string)
				typ, _ := om["type"].(string)
				c.checkTypeName(om["type"], typeNames, rel+":"+stepID)
				if name != "" && typ != "" {
					nullable, _ := om["nullable"].(bool)
					stepOutput[name] = returnType{typ: typ, nullable: nullable}
				}
			}
		}
		stepOutputs[i] = stepOutput

		for _, lc := range refs {
			if lc.Kind == "gates" {
				continue
			}
			for code := range c.lifecycleActionErrors[lc.Ref] {
				addExpected(code, lc.Ref)
			}
		}
		for _, vid := range stringList(step["validations"]) {
			if code := c.validationErrors[vid]; code != "" {
				addExpected(code, vid)
			}
		}

		declaredErrors := stepErrors(step["errors"])
		seenErrors := map[string]bool{}
		declaredErrorSources := map[string]map[string]bool{}
		for _, item := range declaredErrors {
			// 重复 error 由 schema.unique_key 报 schema.unique；这里只合并来源集合。
			seenErrors[item.Code] = true
			if declaredErrorSources[item.Code] == nil {
				declaredErrorSources[item.Code] = map[string]bool{}
			}
			for _, source := range item.Sources {
				declaredErrorSources[item.Code][source] = true
			}
			if c.errorIsFrontendFull(item.Code) {
				c.rulef("error-kind", "%s: step %s frontend error %s must not be returned by a backend service", rel, stepID, item.Code)
			} else if !c.errorDeclaredAny(item.Code) {
				c.rulef("service-ref", "%s: step %s unknown error %s", rel, stepID, item.Code)
			}
			if len(item.Sources) == 0 {
				c.rulef("service-errors", "%s: step %s error %s requires non-empty source list", rel, stepID, item.Code)
				continue
			}
			for _, source := range item.Sources {
				if source == "self" {
					if kind == "service" && !c.serviceErrorClosure[targetServiceRef][item.Code] {
						c.rulef("service-errors", "%s: step %s error %s source self is not in target service closure", rel, stepID, item.Code)
					}
					continue
				}
				if !expectedErrors[item.Code][source] {
					c.rulef("service-errors", "%s: step %s error %s source %s is not a carrier of this step", rel, stepID, item.Code, source)
				}
			}
		}
		for _, code := range sortedKeysOf(expectedErrors) {
			if !seenErrors[code] {
				c.rulef("service-errors", "%s: step %s missing error %s from %v", rel, stepID, code, sortedKeys(expectedErrors[code]))
				continue
			}
			for _, source := range sortedKeys(expectedErrors[code]) {
				if !declaredErrorSources[code][source] {
					c.rulef("service-errors", "%s: step %s error %s missing source %s", rel, stepID, code, source)
				}
			}
		}

		for _, ruleID := range stepRuleIDs(step["rules"]) {
			if !strings.HasPrefix(ruleID, "biz.services.") || !ruleIDs[ruleID] {
				c.rulef("service-rule-ref", "%s: step %s unknown service rule %s", rel, stepID, ruleID)
				continue
			}
			fullStepID := id + ".steps." + stepID
			if c.serviceRuleUsedBy[ruleID] == nil {
				c.serviceRuleUsedBy[ruleID] = map[string]bool{}
			}
			c.serviceRuleUsedBy[ruleID][fullStepID] = true
		}
	}

	// 业务返回值必须有显式来源；来源的静态类型与 nullable 必须与 returns 声明一致。
	for _, rawReturn := range asList(doc["returns"]) {
		rm, _ := asMap(rawReturn)
		rn, _ := rm["id"].(string)
		if rn == "" {
			continue
		}
		if rn == "err" {
			if value, _ := rm["value"].(string); value != "*" {
				c.rulef("service-signature", "%s: return err must declare value \"*\"", rel)
			}
			continue
		}
		value, _ := rm["value"].(string)
		if value == "*" {
			c.rulef("service-output-value", "%s: return %s must not use \"*\"; only err may", rel, rn)
			continue
		}
		if strings.TrimSpace(value) == "" {
			c.rulef("service-output-value", "%s: return %s requires value (params.<path> or <service>.services.<id>.steps.<id>.output.<path>)", rel, rn)
			continue
		}
		c.checkServiceParamExpr(value, doc, stepIndex, allIndex, reach, stepOutputs, steps, rel, "returns."+rn)
		rtyp, _ := rm["type"].(string)
		rnullable, _ := rm["nullable"].(bool)
		src, err := c.inputValueType(value, tc)
		if err != nil {
			continue
		}
		if !c.sameServiceType(src, rtyp) {
			c.rulef("service-output-type", "%s: return %s type %s does not match source %s type %s", rel, rn, rtyp, value, src)
		} else if nullable, known := c.inputValueNullable(value, tc); known && nullable != rnullable {
			c.rulef("service-output-nullable", "%s: return %s nullability (nullable=%t) does not match source %s nullable=%t", rel, rn, rnullable, value, nullable)
		}
		if _, ref, field, ok := contractid.SplitServiceStepValue(value); ok {
			consumed[ref+"."+outputRoot(field)] = true
			exitRefs[ref] = true
		}
	}
	c.checkServiceMerge(rel, steps, allIndex, reach, stepRefs, exitRefs)

	// 显式 output 必须被后续 step 的 input 消费，或被 returns.value 引用。
	for i, raw := range steps {
		step, _ := asMap(raw)
		stepID, _ := step["id"].(string)
		kind, _ := step["kind"].(string)
		switch kind {
		case "queue", "cron_start", "cron_stop":
			continue
		}
		for name := range stepOutputs[i] {
			if consumed[stepID+"."+name] {
				continue
			}
			c.rulef("service-chain", "%s: step %s output %s is not consumed and is not a service return", rel, stepID, name)
		}
	}

	for _, rawParam := range asList(doc["params"]) {
		pm, _ := asMap(rawParam)
		name, _ := pm["id"].(string)
		if name == "" || name == "ctx" {
			continue
		}
		if !usedParams[name] {
			c.rulef("service-chain", "%s: param %s is not consumed by any step input", rel, name)
		}
	}

	// 每个 step 必须能从首步经 goto/when 分支到达。
	for i := 1; i < len(steps); i++ {
		if !reach[0][i] {
			step, _ := asMap(steps[i])
			stepID, _ := step["id"].(string)
			c.rulef("service-goto", "%s: step %s is unreachable from the first step", rel, stepID)
		}
	}
	c.checkServiceAsyncDataflow(rel, id, doc, steps, allIndex)
}

// parseInputMap 把 {name, value, description} 列表解析为 name -> value。
// description 的必填由 _meta 的 item_fields 校验。
func (c *Checker) parseInputMap(v any, rel, stepID, where string) map[string]any {
	out := map[string]any{}
	if v == nil {
		return out
	}
	items, ok := asList2(v)
	if !ok {
		c.rulef("service-step-fields", "%s: step %s %s input must be a list", rel, stepID, where)
		return out
	}
	for _, raw := range items {
		item, _ := asMap(raw)
		name, _ := item["id"].(string)
		value, _ := item["value"].(string)
		if name == "" || value == "" {
			c.rulef("service-step-fields", "%s: step %s %s input item requires name and value", rel, stepID, where)
			continue
		}
		out[name] = value
	}
	return out
}

// checkStepQueueTarget 校验 kind=queue 的单值目标与 payload 映射。
func (c *Checker) checkStepQueueTarget(step map[string]any, input map[string]any, rel, stepID string, queueIDs map[string]bool, tc stepTypeContext) {
	ref, _ := step["queue"].(string)
	if ref == "" {
		c.rulef("service-step-target", "%s: step %s kind=queue requires queue ref", rel, stepID)
		return
	}
	if !strings.HasPrefix(ref, "biz.queues.") || !queueIDs[ref] {
		c.rulef("service-ref", "%s: step %s unknown queue %s", rel, stepID, ref)
		return
	}
	fields := c.queuePayloads[ref]
	for name := range input {
		if _, ok := fields[name]; !ok {
			c.rulef("service-input-name", "%s: step %s queue input %s is not a payload field of %s", rel, stepID, name, ref)
		}
	}
	c.checkMessageInput(input, ref, rel, stepID, tc)
}

// checkMessageInput 校验消息 payload 映射：字段必须存在、必填字段必须出现、类型必须兼容。
func (c *Checker) checkMessageInput(input map[string]any, queueID, rel, stepID string, tc stepTypeContext) {
	fields := c.queuePayloads[queueID]
	for name, raw := range input {
		field, ok := fields[name]
		if !ok {
			continue
		}
		value, _ := raw.(string)
		src, err := c.inputValueType(value, tc)
		if err != nil {
			continue
		}
		if field.typ != "" && !c.serviceTypesCompatible(src, field.typ) {
			c.rulef("service-input-type", "%s: step %s queue %s input %s type %s is not compatible with %s", rel, stepID, queueID, name, src, field.typ)
		}
		if nullable, known := c.inputValueNullable(value, tc); known && nullable {
			c.rulef("service-input-nullable", "%s: step %s queue %s input %s source is nullable but target payload field is not", rel, stepID, queueID, name)
		}
	}
	for name, field := range fields {
		if !field.required {
			continue
		}
		if _, ok := input[name]; !ok {
			c.rulef("service-input-required", "%s: step %s queue %s missing required payload field %s", rel, stepID, queueID, name)
		}
	}
}

// checkGoto 校验跳转目标是同 service 内更靠后的 step（前向，无环）。
func (c *Checker) checkGoto(rel, stepID, target string, allIndex map[string]int, pos int) {
	if target == "$end" {
		return
	}
	t, ok := allIndex[target]
	if !ok {
		c.rulef("service-goto", "%s: step %s goto unknown step %s", rel, stepID, target)
		return
	}
	if t <= pos {
		c.rulef("service-goto", "%s: step %s goto %s must target a later step", rel, stepID, target)
	}
}

// checkAsyncGoto 校验异步完成后的跳转：只能是 $end 或本 service 内更靠后的 step。
func (c *Checker) checkAsyncGoto(rel, stepID, target string, allIndex map[string]int, pos int) {
	if target == "$end" {
		return
	}
	t, ok := allIndex[target]
	if !ok {
		c.rulef("service-async", "%s: step %s async.goto unknown step %s", rel, stepID, target)
		return
	}
	if t <= pos {
		c.rulef("service-async", "%s: step %s async.goto %s must target a later step", rel, stepID, target)
	}
}

func setKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	return out
}

// checkStepWhen 校验 kind=when 的分支：input 必须是本步输入，description 是软约束描述，goto 必须合法。
func (c *Checker) checkStepWhen(step map[string]any, input map[string]any, kind string, tc stepTypeContext, rel, stepID string, allIndex map[string]int, pos int) {
	whens := asList(step["when"])
	if len(whens) == 0 {
		if kind == "when" {
			c.rulef("service-when-shape", "%s: step %s kind=when requires non-empty when branches", rel, stepID)
		}
		return
	}
	if kind != "when" {
		c.rulef("service-when-shape", "%s: step %s when is only allowed on kind=when", rel, stepID)
	}
	for _, rawWhen := range whens {
		wm, _ := asMap(rawWhen)
		if wm == nil {
			c.rulef("service-when-shape", "%s: step %s when item must be an object", rel, stepID)
			continue
		}
		subjects := stringList(wm["inputs"])
		if len(subjects) == 0 {
			c.rulef("service-when-shape", "%s: step %s when item requires non-empty inputs", rel, stepID)
		}
		for _, subject := range subjects {
			if _, ok := input[subject]; !ok {
				c.rulef("service-when-refs", "%s: step %s when inputs contains %s which is not declared by step input", rel, stepID, subject)
			}
		}
		if desc, _ := wm["description"].(string); strings.TrimSpace(desc) == "" {
			c.rulef("service-when-shape", "%s: step %s when item requires description", rel, stepID)
		}
		if target, _ := wm["goto"].(string); target == "" {
			c.rulef("service-when-shape", "%s: step %s when item requires goto", rel, stepID)
		} else {
			c.checkGoto(rel, stepID, target, allIndex, pos)
		}
	}
}

// checkStepOutputTarget 校验 query/service step 的 output 与目标 returns 完全一致。
func (c *Checker) checkStepOutputTarget(step map[string]any, target map[string]returnType, where, rel, stepID string) {
	for _, raw := range asList(step["output"]) {
		om, _ := asMap(raw)
		name, _ := om["id"].(string)
		typ, _ := om["type"].(string)
		if name == "" || typ == "" {
			continue // 结构错误由通用校验报
		}
		rt, ok := target[name]
		if !ok {
			c.rulef("service-output", "%s: step %s %s has no return %s", rel, stepID, where, name)
			continue
		}
		if !c.sameServiceType(typ, rt.typ) {
			c.rulef("service-output-type", "%s: step %s output %s type %s does not match %s return type %s", rel, stepID, name, typ, where, rt.typ)
			continue
		}
		nullable, _ := om["nullable"].(bool)
		targetNullable := rt.nullable || strings.HasPrefix(strings.TrimSpace(rt.typ), "*")
		if nullable != targetNullable {
			c.rulef("service-output-nullable", "%s: step %s output %s nullable=%t does not match %s return nullable=%t", rel, stepID, name, nullable, where, targetNullable)
		}
	}
}

// checkStepQueryLifecycleBindings 校验非 read 查询写入生命周期列时，
// 调用步骤必须声明该列所属生命周期的正确载体引用。
func (c *Checker) checkStepQueryLifecycleBindings(rel, stepID string, q *queryInfo, refs []stepLifecycleRef) {
	if q == nil {
		return
	}
	reported := map[string]bool{}
	for _, tableRef := range q.TableRefs {
		if tableRef.Kind == "" || tableRef.Kind == "read" {
			continue
		}
		tableID := c.resolveTableID(tableRef.Table)
		for _, column := range tableRef.Columns {
			fullColumn := tableID + ".columns." + column
			for lifecycleID := range c.lifecycleColumns[fullColumn] {
				key := lifecycleID + "\x00" + tableRef.Kind + "\x00" + fullColumn
				if reported[key] {
					continue
				}
				reported[key] = true
				ok := false
				for _, ref := range refs {
					if !strings.HasPrefix(ref.Ref, lifecycleID+".") {
						continue
					}
					switch tableRef.Kind {
					case "create":
						ok = ok || ref.Ref == lifecycleID+".create"
					case "delete":
						ok = ok || ref.Ref == lifecycleID+".destroy"
					default:
						ok = ok || ref.Kind == "transitions" || ref.Kind == "gates"
					}
				}
				if !ok {
					c.rulef("service-query-lifecycle", "%s: step %s query %s writes lifecycle column %s but lifecycles lacks the required %s reference for %s", rel, stepID, q.ID, fullColumn, tableRef.Kind, lifecycleID)
				}
			}
		}
	}
}

// checkServiceRuleAnchors 校验 biz.services 顶层规则与 service step 引用的双向使用关系。
func (c *Checker) checkServiceRuleAnchors(schema *Schema) {
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := c.loadYAML(file)
		if err != nil {
			continue
		}
		rel := relPath(c.root, file)
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["rules"]) {
			rule, _ := asMap(raw)
			id, _ := rule["id"].(string)
			if id == "" {
				continue
			}
			full := fileID + ".rules." + id
			want := c.serviceRuleUsedBy[full]
			got := stringSet(asList(rule["used_by"]))
			if len(want) == 0 {
				c.rulef("service-rule-anchor", "%s: service rule %s is not referenced by any service step", rel, id)
			}
			if !sameSet(got, want) {
				c.rulef("service-rule-anchor", "%s: service rule %s used_by %v must equal service steps %v", rel, id, sortedSetKeys(got), sortedSetKeys(want))
			}
		}
	}
}
