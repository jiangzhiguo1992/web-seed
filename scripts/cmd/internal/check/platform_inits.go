// platform_inits.go 校验 platform.inits：后端初始化方法与前端按 client 的初始化方法。
package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// loadPlatformInitAnchors 在后端 cron 校验前登记 inits backend 方法与 service 引用。
func (c *Checker) loadPlatformInitAnchors() {
	schema, err := c.loadSchemaByType("platform.inits")
	if err != nil {
		return // checkPlatformContracts 已报 schema.load
	}
	rel := filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	c.initsDoc = doc
	c.initsRel = rel
	c.initsBackendIDs = map[string]bool{}
	for _, raw := range asList(doc["backend"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		if id == "" {
			continue
		}
		methodID := contractid.PathID("platform.inits", "backend", id)
		c.initsBackendIDs[methodID] = true
		if service := stringValue(item["service"]); service != "" {
			c.addServiceUsedBy(service, methodID)
		}
		cron := stringValue(item["cron"])
		if cron == "" {
			continue
		}
		c.stepCronRefs[methodID] = cron
		if c.cronStartSteps[cron] == nil {
			c.cronStartSteps[cron] = map[string]bool{}
		}
		c.cronStartSteps[cron][methodID] = true
	}
}

// checkPlatformInits 校验 backend/frontend 方法引用与 client 归属。
func (c *Checker) checkPlatformInits() {
	if c.initsDoc == nil {
		return
	}
	rel := c.initsRel

	seenBackend := map[string]bool{}
	seenCrons := map[string]bool{}
	for _, raw := range asList(c.initsDoc["backend"]) {
		item, _ := asMap(raw)
		id := stringValue(item["id"])
		if seenBackend[id] {
			c.rulef("inits-structure", "%s: duplicate backend method %s", rel, id)
		}
		seenBackend[id] = true
		service := stringValue(item["service"])
		cron := stringValue(item["cron"])
		rule := strings.TrimSpace(stringValue(item["rule"]))
		targets := 0
		if service != "" {
			targets++
		}
		if cron != "" {
			targets++
		}
		if rule != "" {
			targets++
		}
		if targets != 1 {
			c.rulef("inits-structure", "%s: backend method %s must declare exactly one of service, cron, rule", rel, id)
		}
		if _, ok := item["params"]; ok {
			c.rulef("inits-params", "%s: backend method %s must not declare params", rel, id)
		}
		if service != "" && !c.serviceIDs[service] {
			c.rulef("inits-refs", "%s: backend method %s references unknown service %s", rel, id, service)
		}
		if service != "" && c.serviceIDs[service] && c.serviceKind[service] != "" && c.serviceKind[service] != "public" {
			c.rulef("service-kind", "%s: backend method %s calls %s service %s; platform.inits may only call kind=public services", rel, id, c.serviceKind[service], service)
		}
		if service != "" && c.serviceIDs[service] && !c.initServiceHasOnlyCtx(service) {
			c.rulef("inits-params", "%s: backend method %s references service %s which must declare only ctx", rel, id, service)
		}
		if cron != "" {
			if !c.cronIDs[cron] {
				c.rulef("inits-refs", "%s: backend method %s references unknown cron %s", rel, id, cron)
			}
			if seenCrons[cron] {
				c.rulef("inits-refs", "%s: cron %s is started more than once", rel, cron)
			}
			seenCrons[cron] = true
			if handler := c.cronServices[cron]; handler != "" && !c.initServiceHasOnlyCtx(handler) {
				c.rulef("inits-params", "%s: backend method %s starts cron %s whose handler must declare only ctx", rel, id, cron)
			}
		}
	}

	frontend, _ := asMap(c.initsDoc["frontend"])
	for client, rawMethods := range frontend {
		if _, ok := c.clients[client]; !ok {
			c.rulef("inits-client", "%s: frontend client %s is not a registered platform client", rel, client)
		}
		seenMethods := map[string]bool{}
		seenFlows := map[string]bool{}
		for _, raw := range asList(rawMethods) {
			item, _ := asMap(raw)
			id := stringValue(item["id"])
			if seenMethods[id] {
				c.rulef("inits-structure", "%s: duplicate frontend method %s.%s", rel, client, id)
			}
			seenMethods[id] = true
			if _, ok := item["params"]; ok {
				c.rulef("inits-params", "%s: frontend method %s.%s must not declare params", rel, client, id)
			}
			flow := stringValue(item["flow"])
			rule := strings.TrimSpace(stringValue(item["rule"]))
			targets := 0
			if flow != "" {
				targets++
			}
			if rule != "" {
				targets++
			}
			if targets != 1 {
				c.rulef("inits-structure", "%s: frontend method %s.%s must declare exactly one of flow, rule", rel, client, id)
			}
			if flow != "" {
				if seenFlows[flow] {
					c.rulef("inits-structure", "%s: duplicate frontend flow %s.%s", rel, client, flow)
				}
				seenFlows[flow] = true
				flowID := flowOperationOwner(flow)
				opID := strings.TrimPrefix(flow, flowID+".operations.")
				if flowID == "" || opID == flow || !c.flowOperations[flowID][opID] {
					c.rulef("inits-refs", "%s: frontend method %s.%s references unknown flow operation %s", rel, client, id, flow)
				} else if c.flowOperationHasParams(flow) {
					c.rulef("inits-params", "%s: frontend method %s.%s references flow operation %s with params", rel, client, id, flow)
				} else if owner := c.flowOwnerClient[flowID]; owner != "" {
					ownerClient, ok := clientName(owner)
					if !ok || ownerClient != client {
						c.rulef("inits-client", "%s: frontend method %s.%s belongs to %s, but is listed under %s", rel, client, id, owner, client)
					}
				}
			}
		}
	}
}

// initServiceHasOnlyCtx 报告 service 是否恰好只声明 ctx 参数。
func (c *Checker) initServiceHasOnlyCtx(id string) bool {
	params := c.serviceParamDecls[id]
	if len(params) != 1 {
		return false
	}
	_, ok := params["ctx"]
	return ok
}

// flowOperationHasParams 报告 flow operation 是否声明 params。
func (c *Checker) flowOperationHasParams(id string) bool {
	return len(c.flowOpParams[id]) > 0
}
