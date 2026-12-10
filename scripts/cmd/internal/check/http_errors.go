// http_errors.go 校验 platform.http.errors 的状态到 OpenAPI 响应组件映射。
package check

import "strings"

func (c *Checker) checkHTTPErrorPolicy(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	if len(policy.ErrorCodes.CodeMappingRules) == 0 {
		c.rulef("http-response-components", "%s: code_mapping_rules must not be empty", rel)
	}
	components := asMapValue(policy.Components)
	componentResponses := asMapValue(components["responses"])
	used := map[string]int{}
	for status, rule := range policy.ErrorCodes.CodeMappingRules {
		if strings.TrimSpace(rule.Response) == "" {
			c.rulef("http-response-components", "%s: code_mapping_rules.%d.response must not be empty", rel, status)
			continue
		}
		used[rule.Response]++
		if componentResponses[rule.Response] == nil {
			c.rulef("http-response-components", "%s: code_mapping_rules.%d references missing component %s", rel, status, rule.Response)
		}
	}
	for name := range componentResponses {
		if used[name] == 0 {
			c.rulef("http-response-components", "%s: components.responses.%s is not used by any code_mapping_rules entry", rel, name)
		}
		if used[name] > 1 {
			c.rulef("http-response-components", "%s: components.responses.%s is used by multiple code_mapping_rules entries", rel, name)
		}
	}
}
