// http_routing.go 校验 platform.http.route 的路径/方法约定。
package check

import (
	"regexp"
	"strings"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

var routeMethods = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true}

func (c *Checker) checkHTTPRoutingPolicy(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	for _, raw := range []string{policy.Routing.Segment, policy.Routing.Parameter} {
		if raw == "" {
			continue
		}
		re, err := regexp.Compile(raw)
		if err != nil || !strings.HasPrefix(raw, "^") || !strings.HasSuffix(raw, "$") {
			c.rulef("http-routing", "%s: path regex %q must compile and be anchored", rel, raw)
			continue
		}
		if re.MatchString("") {
			c.rulef("http-routing", "%s: path regex %q must not match empty", rel, raw)
		}
	}
	if len(policy.Routing.Methods) != len(routeMethods) {
		c.rulef("http-routing", "%s: methods must declare exactly get/post/put/patch/delete", rel)
	}
	for method, methodPolicy := range policy.Routing.Methods {
		if !routeMethods[method] {
			c.rulef("http-routing", "%s: methods.%s is not allowed", rel, method)
		}
		if len(methodPolicy.Statuses) == 0 {
			c.rulef("http-routing", "%s: methods.%s.statuses must not be empty", rel, method)
		}
		for _, status := range methodPolicy.Statuses {
			if status < 200 || status >= 300 {
				c.rulef("http-routing", "%s: methods.%s.statuses %d must be 2xx", rel, method, status)
			}
		}
	}
	if !c.contractIDs()[policy.Routing.BindingSource] {
		c.rulef("http-routing", "%s: access.binding_source %s is not registered", rel, policy.Routing.BindingSource)
	}
	if !policy.Routing.DenyByDefault {
		c.rulef("http-routing", "%s: access.deny_by_default must be true", rel)
	}
	wantColumns := []string{"method", "path", "version", "service", "owner", "auth", "permissions", "audit", "rate_limit", "success", "errors", "deprecated"}
	if len(policy.Routing.OverviewColumns) != len(wantColumns) {
		c.rulef("http-routing", "%s: overview.columns must be %v", rel, wantColumns)
	} else {
		for i, want := range wantColumns {
			if policy.Routing.OverviewColumns[i] != want {
				c.rulef("http-routing", "%s: overview.columns[%d] must be %s", rel, i, want)
			}
		}
	}
	if policy.Routing.OverviewPath != "docs/contracts/generated/http-routes.md" {
		c.rulef("http-routing", "%s: overview.generated must be docs/contracts/generated/http-routes.md", rel)
	}
}

// checkHTTPRouteShape 校验单个 operation 的路径、方法与状态。
func (c *Checker) checkHTTPRouteShape(rel, method, path string, op map[string]any, policy openapispec.HTTPPolicy) {
	methodPolicy, ok := policy.Routing.Methods[method]
	if !ok {
		c.rulef("http-routing", "%s %s %s: method %s is not allowed; HEAD/OPTIONS must not be declared", rel, method, path, method)
		return
	}
	if path != "/" && strings.HasSuffix(path, "/") {
		c.rulef("http-routing", "%s %s %s: trailing slash is forbidden", rel, method, path)
	}
	if strings.Contains(path, "//") {
		c.rulef("http-routing", "%s %s %s: empty path segment is forbidden", rel, method, path)
	}
	segmentRe, segErr := regexp.Compile(policy.Routing.Segment)
	paramRe, paramErr := regexp.Compile(policy.Routing.Parameter)
	if segErr == nil && paramErr == nil {
		for _, segment := range strings.Split(strings.Trim(path, "/"), "/") {
			if segment == "" {
				continue
			}
			if strings.Contains(segment, ".") {
				c.rulef("http-routing", "%s %s %s: path segment %q must not contain an extension", rel, method, path, segment)
			}
			if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
				if !paramRe.MatchString(strings.Trim(segment, "{}")) {
					c.rulef("http-routing", "%s %s %s: path parameter %s must match %s", rel, method, path, segment, policy.Routing.Parameter)
				}
				continue
			}
			if !segmentRe.MatchString(segment) {
				c.rulef("http-routing", "%s %s %s: path segment %q must match %s", rel, method, path, segment, policy.Routing.Segment)
			}
		}
	}
	if op["requestBody"] != nil && !methodPolicy.Body {
		c.rulef("http-routing", "%s %s %s: method %s must not declare a request body", rel, method, path, method)
	}
	responses, _ := asMap(op["responses"])
	for status, raw := range responses {
		code := 0
		for _, ch := range status {
			if ch < '0' || ch > '9' {
				code = 0
				break
			}
			code = code*10 + int(ch-'0')
		}
		if code >= 200 && code < 300 {
			if !containsInt(methodPolicy.Statuses, code) {
				c.rulef("http-routing", "%s %s %s: status %d is not allowed for %s", rel, method, path, code, method)
			}
			continue
		}
		resp, _ := asMap(raw)
		if len(asList(resp["x-error-codes"])) > 0 || resp["x-biz-code"] != nil || len(asList(resp["x-biz-codes"])) > 0 {
			continue
		}
		if containsInt(policy.Always, code) || containsInt(policy.Secured, code) ||
			containsInt(policy.Body, code) || containsInt(policy.Deprecated, code) {
			continue
		}
		c.rulef("http-routing", "%s %s %s: status %d has no baseline response or errors", rel, method, path, code)
	}
}
