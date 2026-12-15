// access.go 校验 platform.access：入口限流绑定与审计事件/记录/存储策略。
package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

const (
	accessRel             = "contracts/platform/access.yaml"
	accessRateLimitPrefix = "platform.configs.backend.security.rate_limit."
	accessEventIDPattern  = `^audit\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`
	accessTargetIDPattern = `^cap\.services\.[a-z][a-z0-9_]*\.services\.[a-z][a-z0-9_]*$`
)

type accessPolicy struct {
	audit       bool
	rateLimited bool
}

var auditRequiredRecordFields = []string{
	"event_id", "actor_id", "action", "target_type", "target_id", "result", "request_id", "occurred_at",
}

var auditRequiredRedactions = []string{
	"password", "token", "authorization", "secret", "email", "phone",
}

// checkAccessRateLimitProfile 校验 rate_limit 引用的限流档在 platform.configs 中存在。
func (c *Checker) checkAccessRateLimitProfile(rel, target, ref string) {
	if !strings.HasPrefix(ref, accessRateLimitPrefix) || !match(`^platform\.configs\.backend\.security\.rate_limit\.[a-z][a-z0-9_]*$`, ref) {
		c.rulef("access-rate-limit-profile", "%s: %s rate_limit %q must reference a profile under %s", rel, target, ref, accessRateLimitPrefix)
		return
	}
	profile := strings.TrimPrefix(ref, accessRateLimitPrefix)
	for _, field := range []string{"requests", "window_seconds"} {
		p, ok := c.configParamByPath("backend.security.rate_limit." + profile + "." + field)
		if !ok {
			c.rulef("access-rate-limit-profile", "%s: %s rate_limit profile %s is missing %s in platform.configs", rel, target, profile, field)
			continue
		}
		if p.Kind != "integer" {
			c.rulef("access-rate-limit-profile", "%s: %s rate_limit profile %s.%s must be integer, got %s", rel, target, profile, field, p.Kind)
			continue
		}
		n, ok := toInt(p.Default)
		if p.Default == nil || !ok || n <= 0 {
			c.rulef("access-rate-limit-profile", "%s: %s rate_limit profile %s.%s must declare a positive integer default", rel, target, profile, field)
		}
	}
}

// checkAccessTargets 校验入口策略的 target 必须被至少一个 HTTP operation 暴露。
func (c *Checker) checkAccessTargets() {
	if c.httpOps == nil {
		return // HTTP 契约未加载时由 http 规则报错，避免级联误报
	}
	exposed := map[string]bool{}
	for _, op := range c.httpOps {
		if op.Service != "" {
			exposed[op.Service] = true
		}
	}
	for target := range c.accessBindings {
		if !exposed[target] {
			c.rulef("access-target", accessRel+": %s is not exposed by any http operation", target)
		}
	}
}

func (c *Checker) checkAccess(serviceIDs map[string]bool) {
	if schema, err := c.loadSchemaByType("platform.access"); err == nil {
		c.checkRules(schema)
	}
	path := filepath.Join(c.root, accessRel)
	doc, err := loadYAML(path)
	if err != nil {
		c.rulef("schema.load", "%s: %v", accessRel, err)
		return
	}
	rel := accessRel
	if s, _ := doc["id"].(string); s != "platform.access" {
		c.rulef("schema.required", "%s: id must be platform.access", rel)
	}
	if s, _ := doc["summary"].(string); s == "" {
		c.rulef("schema.required", "%s: summary must not be empty", rel)
	}
	if _, ok := doc["schema_version"]; !ok {
		c.rulef("schema.required", "%s: missing required field schema_version", rel)
	}
	if _, ok := doc["stability"]; !ok {
		c.rulef("schema.required", "%s: missing required field stability", rel)
	}
	if _, ok := doc["do_not"]; !ok {
		c.rulef("schema.required", "%s: missing required field do_not", rel)
	}
	c.accessBindings = map[string]accessPolicy{}
	anyRate := false
	events := map[string]bool{}
	for i, raw := range asList(doc["bindings"]) {
		item, _ := asMap(raw)
		target, _ := item["target"].(string)
		if !match(accessTargetIDPattern, target) {
			c.rulef("schema.pattern", "%s: bindings[%d] target %q must match %s", rel, i, target, accessTargetIDPattern)
		}
		if !serviceIDs[target] {
			c.rulef("schema.ref", "%s: bindings[%d] target %q is not a service item", rel, i, target)
			continue
		}
		if _, exists := c.accessBindings[target]; exists {
			c.rulef("schema.unique", "%s: duplicate binding for %s", rel, target)
			continue
		}
		policy := accessPolicy{}
		for key := range item {
			switch key {
			case "target", "event", "rate_limit":
			default:
				c.rulef("schema.unknown-field", "%s: %s binding has unknown field %s", rel, target, key)
			}
		}
		if rawEvent, ok := item["event"]; ok {
			event, ok := rawEvent.(string)
			if !ok {
				c.rulef("schema.type", "%s: %s event must be a string", rel, target)
			} else if event == "" || !match(accessEventIDPattern, event) {
				c.rulef("schema.pattern", "%s: %s event %q must match %s", rel, target, event, accessEventIDPattern)
			} else {
				if events[event] {
					c.rulef("audit-policy", "%s: duplicate audit event %s", rel, event)
				}
				events[event] = true
				policy.audit = true
			}
		}
		if rawRL, ok := item["rate_limit"]; ok {
			ref, ok := rawRL.(string)
			if !ok {
				c.rulef("schema.type", "%s: %s rate_limit must be a profile reference string", rel, target)
			} else {
				c.checkAccessRateLimitProfile(rel, target, ref)
				policy.rateLimited = true
				anyRate = true
			}
		}
		if !policy.audit && !policy.rateLimited {
			c.rulef("schema.required", "%s: %s must declare event or rate_limit; permissions belong to cap.http_route", rel, target)
		}
		c.accessBindings[target] = policy
	}
	if anyRate {
		policy, err := c.loadHTTPPolicy()
		if err != nil {
			c.rulef("access-rate-limit-policy", "%s: rate_limit requires platform.protocol.http.middleware: %v", rel, err)
		} else if !containsString(policy.Middleware.Chain, "rate_limit") {
			c.rulef("access-rate-limit-policy", "%s: rate_limit requires the rate_limit middleware in platform.protocol.http.middleware.chain", rel)
		}
	}
	c.checkAuditFields(rel, doc)
}

func (c *Checker) hasTable(id string) bool {
	_, ok := c.tableOwners[id]
	return ok
}

func (c *Checker) checkAuditFields(rel string, doc map[string]any) {
	storage, _ := asMap(doc["storage"])
	engine, _ := storage["engine"].(string)
	status, _ := storage["status"].(string)
	table, _ := storage["table"].(string)
	if status == "active" && table != "" && !c.hasTable("data.tables."+table) {
		c.rulef("audit-policy", "%s: storage.table %s has status active but no data.tables.%s contract", rel, table, table)
	}
	if status == "planned" && table != "" && c.hasTable("data.tables."+table) {
		c.rulef("audit-policy", "%s: storage.table %s must not exist while status is planned", rel, table)
	}
	if engine != "" {
		if sdoc, err := loadYAML(filepath.Join(c.root, "contracts/data/storage.yaml")); err == nil {
			allowed := false
			for _, raw := range asList(sdoc["supported_engines"]) {
				if name, _ := raw.(string); name == engine {
					allowed = true
				}
			}
			if !allowed {
				c.rulef("audit-policy", "%s: storage.engine %s is not in data.storage.supported_engines", rel, engine)
			}
		}
	}
	naming, _ := doc["event_naming"].(string)
	for _, token := range []string{"<resource>", "<action>"} {
		if !strings.Contains(naming, token) {
			c.rulef("audit-policy", "%s: event_naming must contain %s", rel, token)
		}
	}
	if naming != "" && naming != "audit.<resource>.<action>" {
		c.rulef("audit-policy", "%s: event_naming must be audit.<resource>.<action>, got %q", rel, naming)
	}
	record, _ := asMap(doc["record"])
	required := map[string]bool{}
	for _, raw := range asList(record["required"]) {
		if name, _ := raw.(string); name != "" {
			required[name] = true
		}
	}
	for _, raw := range asList(record["optional"]) {
		if name, _ := raw.(string); name != "" && required[name] {
			c.rulef("audit-policy", "%s: record.optional field %s must not duplicate required", rel, name)
		}
	}
	for _, name := range auditRequiredRecordFields {
		if !required[name] {
			c.rulef("audit-policy", "%s: record.required is missing %s", rel, name)
		}
	}
	redaction, _ := asMap(doc["redaction"])
	forbidden := map[string]bool{}
	for _, raw := range asList(redaction["forbidden"]) {
		if name, _ := raw.(string); name != "" {
			forbidden[name] = true
		}
	}
	for _, name := range auditRequiredRedactions {
		if !forbidden[name] {
			c.rulef("audit-policy", "%s: redaction.forbidden must include %s", rel, name)
		}
	}
	failurePolicy, _ := doc["failure_policy"].(string)
	failureError, _ := doc["failure_error"].(string)
	_, code, _ := contractid.SplitError(failureError)
	if failurePolicy == "fail_closed" && failureError != "" {
		if code != "COMMON_AUDIT_FAILED" {
			c.rulef("audit-policy", "%s: fail_closed must map to COMMON_AUDIT_FAILED", rel)
		} else if len(c.errorStatus) > 0 {
			if st, ok := c.errorStatus[code]; !ok || st != 500 {
				c.rulef("audit-policy", "%s: COMMON_AUDIT_FAILED must be a 500 wire error", rel)
			}
		}
	}
}
