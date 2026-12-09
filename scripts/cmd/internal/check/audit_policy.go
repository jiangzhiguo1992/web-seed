// audit_policy.go 校验 platform.security.audit 与 access.audit 的一致性。
package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

var auditRequiredRecordFields = []string{
	"event_id", "actor_id", "action", "target_type", "target_id", "result", "request_id", "occurred_at",
}

var auditRequiredRedactions = []string{
	"password", "token", "authorization", "secret", "email", "phone",
}

func (c *Checker) checkAuditPolicy() {
	path := filepath.Join(c.root, "contracts/platform/security/audit.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	storage, _ := asMap(doc["storage"])
	engine, _ := storage["engine"].(string)
	status, _ := storage["status"].(string)
	table, _ := storage["table"].(string)
	if status == "active" && table != "" && !c.hasTable("data.tables."+table) {
		c.rulef("audit-policy", "%s: storage.table %s has status active but no data.tables.%s contract", rel, table, table)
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
	record, _ := asMap(doc["record"])
	required := map[string]bool{}
	for _, raw := range asList(record["required"]) {
		if name, _ := raw.(string); name != "" {
			required[name] = true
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
			if status, ok := c.errorStatus[code]; !ok || status != 500 {
				c.rulef("audit-policy", "%s: COMMON_AUDIT_FAILED must be a 500 wire error", rel)
			}
		}
	}
	if len(c.accessBindings) > 0 {
		events := map[string]bool{}
		for i, raw := range asList(doc["service_events"]) {
			item, _ := asMap(raw)
			service, _ := item["service"].(string)
			event, _ := item["event"].(string)
			if service == "" || event == "" {
				c.rulef("audit-policy", "%s: service_events[%d] requires service and event", rel, i)
				continue
			}
			if events[service] {
				c.rulef("audit-policy", "%s: duplicate service_events service %s", rel, service)
			}
			events[service] = true
		}
		for target, policy := range c.accessBindings {
			if policy.audit && !events[target] {
				c.rulef("audit-policy", "%s: audit: true service %s has no service_events entry", rel, target)
			}
			if !policy.audit && events[target] {
				c.rulef("audit-policy", "%s: service_events %s is not audit: true", rel, target)
			}
		}
	}
}
