// http_headers.go 校验 platform.http.request 的请求头注册表与分页请求参数。
package check

import (
	"strings"
)

// checkHTTPRequestPolicy 校验请求头、传输层头、禁用头与分页请求参数。
func (c *Checker) checkHTTPRequestPolicy(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	seenReq := map[string]bool{}
	for i, header := range policy.Headers.Request {
		name := header.Name
		if seenReq[strings.ToLower(name)] {
			c.rulef("http-headers", "%s: headers[%d] duplicate header %s", rel, i, name)
		}
		seenReq[strings.ToLower(name)] = true
		if name == "Authorization" && header.Source != "auth" {
			c.rulef("http-headers", "%s: Authorization source must be auth", rel)
		}
		if name == "Content-Type" && header.Source != "body" {
			c.rulef("http-headers", "%s: Content-Type source must be body", rel)
		}
	}
	responseHeaders := headerNameSet(policy.Headers.Response)
	for _, name := range policy.Headers.Transport {
		key := strings.ToLower(name)
		if seenReq[key] || responseHeaders[key] {
			c.rulef("http-headers", "%s: transport header %s must not be registered", rel, name)
		}
	}
	for _, name := range policy.Headers.Forbidden {
		key := strings.ToLower(name)
		if seenReq[key] || responseHeaders[key] {
			c.rulef("http-headers", "%s: forbidden header %s must not be registered", rel, name)
		}
	}
	rid := "X-Request-Id"
	ridRegistered := false
	for _, header := range policy.Headers.Request {
		if !strings.EqualFold(header.Name, rid) {
			continue
		}
		ridRegistered = true
		if header.Source != "server" {
			c.rulef("http-headers", "%s: %s source must be server", rel, rid)
		}
		if header.CORS {
			c.rulef("http-headers", "%s: %s cors must be false", rel, rid)
		}
	}
	if !ridRegistered {
		c.rulef("http-headers", "%s: %s must be registered in headers", rel, rid)
	}
	if responseHeaders[strings.ToLower(rid)] {
		c.rulef("http-headers", "%s: %s must not be registered in response headers", rel, rid)
	}
	if containsFold(policy.Security.CORSAllowedHeaders, rid) || containsFold(policy.Security.CORSExposedHeaders, rid) {
		c.rulef("http-headers", "%s: %s must not appear in CORS allowed/exposed headers", rel, rid)
	}

	names := []string{}
	for _, param := range policy.Pagination.Request {
		names = append(names, param.Name)
	}
	if len(names) != 2 || names[0] != "offset" || names[1] != "limit" {
		c.rulef("http-pagination", "%s: pagination.request must be exactly offset,limit", rel)
	}
	wantTypes := map[string]string{"offset": "_types.customs.page_offset", "limit": "_types.customs.page_limit"}
	for _, param := range policy.Pagination.Request {
		if want := wantTypes[param.Name]; want != "" && param.Type != want {
			c.rulef("http-pagination", "%s: pagination.request.%s.type must be %s", rel, param.Name, want)
		}
		if param.Required {
			c.rulef("http-pagination", "%s: pagination.request.%s must be optional", rel, param.Name)
		}
	}
	if policy.Pagination.Style != "offset" {
		c.rulef("http-pagination", "%s: pagination.style must be offset", rel)
	}
}

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}
