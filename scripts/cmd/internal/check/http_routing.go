// http_routing.go 校验 cap.protocols.http 的路径与方法约定。
package check

import (
	"regexp"
	"strings"
)

var (
	httpPathSegmentRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	httpPathParamRe   = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// httpMethodPolicies 是平台固定的方法语义：是否允许请求体与允许的 2xx。
var httpMethodPolicies = map[string]struct {
	Body     bool
	Statuses []int
}{
	"get":    {Body: false, Statuses: []int{200, 204}},
	"post":   {Body: true, Statuses: []int{200, 201, 202, 204}},
	"put":    {Body: true, Statuses: []int{200, 204}},
	"patch":  {Body: true, Statuses: []int{200, 204}},
	"delete": {Body: false, Statuses: []int{204}},
}

// checkHTTPPathStyle 校验业务路径的 segment/参数命名与尾斜杠/空段/扩展名。
func (c *Checker) checkHTTPPathStyle(rule, rel, where, path string) {
	fail := func(format string, args ...any) {
		if rule == "http-route" {
			c.rulef("http-route", format, args...)
			return
		}
		c.rulef("http-routing", format, args...)
	}
	if path != "/" && strings.HasSuffix(path, "/") {
		fail("%s %s: trailing slash is forbidden", rel, where)
	}
	if strings.Contains(path, "//") {
		fail("%s %s: empty path segment is forbidden", rel, where)
	}
	for _, segment := range strings.Split(strings.Trim(path, "/"), "/") {
		if segment == "" {
			continue
		}
		if strings.Contains(segment, ".") {
			fail("%s %s: path segment %q must not contain an extension", rel, where, segment)
		}
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			if !httpPathParamRe.MatchString(strings.Trim(segment, "{}")) {
				fail("%s %s: path parameter %s must match %s", rel, where, segment, httpPathParamRe.String())
			}
			continue
		}
		if !httpPathSegmentRe.MatchString(segment) {
			fail("%s %s: path segment %q must match %s", rel, where, segment, httpPathSegmentRe.String())
		}
	}
}

// checkHTTPRouteShape 校验单个 operation 的路径、方法与状态。
func (c *Checker) checkHTTPRouteShape(rel, method, path string, op map[string]any) {
	methodPolicy, ok := httpMethodPolicies[method]
	if !ok {
		c.rulef("http-routing", "%s %s %s: method %s is not allowed; HEAD/OPTIONS must not be declared", rel, method, path, method)
		return
	}
	if op["requestBody"] != nil && !methodPolicy.Body {
		c.rulef("http-routing", "%s %s %s: method %s must not declare a request body", rel, method, path, method)
	}
	responses, _ := asMap(op["responses"])
	for status := range responses {
		code := 0
		for _, ch := range status {
			if ch < '0' || ch > '9' {
				code = 0
				break
			}
			code = code*10 + int(ch-'0')
		}
		if code >= 200 && code < 300 && !containsInt(methodPolicy.Statuses, code) {
			c.rulef("http-routing", "%s %s %s: status %d is not allowed for %s", rel, method, path, code, method)
		}
	}
}
