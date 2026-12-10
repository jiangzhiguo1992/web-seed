// http_errors.go 校验 platform.http.errors 的状态到 OpenAPI 响应组件映射。
package check

func (c *Checker) checkHTTPErrorPolicy(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	if len(policy.ErrorCodes.MappingRules) == 0 {
		c.rulef("http-response-components", "%s: mapping_rules must not be empty", rel)
	}
	if len(policy.ErrorCodes.Responses) != len(policy.ErrorCodes.MappingRules) {
		c.rulef("http-response-components", "%s: responses status set must equal mapping_rules status set", rel)
	}
	components := asMapValue(policy.Components)
	componentResponses := asMapValue(components["responses"])
	used := map[string]int{}
	for status := range policy.ErrorCodes.MappingRules {
		name, ok := policy.ErrorCodes.Responses[status]
		if !ok {
			c.rulef("http-response-components", "%s: mapping_rules status %d has no responses entry", rel, status)
			continue
		}
		used[name]++
		if componentResponses[name] == nil {
			c.rulef("http-response-components", "%s: responses.%d references missing component %s", rel, status, name)
		}
	}
	for name := range componentResponses {
		if used[name] == 0 {
			c.rulef("http-response-components", "%s: components.responses.%s is not used by any status", rel, name)
		}
		if used[name] > 1 {
			c.rulef("http-response-components", "%s: components.responses.%s is used by multiple statuses", rel, name)
		}
	}
}
