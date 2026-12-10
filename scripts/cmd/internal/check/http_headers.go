// http_headers.go 校验 platform.http.headers 注册表。
package check

import (
	"strings"
)

// checkHTTPHeaderRegistry 校验头注册表的内部一致性。
func (c *Checker) checkHTTPHeaderRegistry(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	seenReq := map[string]bool{}
	seenResp := map[string]bool{}
	for i, header := range policy.Headers.Request {
		name := header.Name
		if seenReq[strings.ToLower(name)] {
			c.rulef("http-headers", "%s: request[%d] duplicate header %s", rel, i, name)
		}
		seenReq[strings.ToLower(name)] = true
		if name == "Authorization" && header.Source != "auth" {
			c.rulef("http-headers", "%s: Authorization source must be auth", rel)
		}
		if name == "Content-Type" && header.Source != "body" {
			c.rulef("http-headers", "%s: Content-Type source must be body", rel)
		}
	}
	for i, header := range policy.Headers.Response {
		name := header.Name
		if seenResp[strings.ToLower(name)] {
			c.rulef("http-headers", "%s: response[%d] duplicate header %s", rel, i, name)
		}
		seenResp[strings.ToLower(name)] = true
		if name == "Content-Type" && header.Source != "body" {
			c.rulef("http-headers", "%s: response Content-Type source must be body", rel)
		}
	}
	for _, name := range policy.Headers.Transport {
		key := strings.ToLower(name)
		if seenReq[key] || seenResp[key] {
			c.rulef("http-headers", "%s: transport header %s must not be registered", rel, name)
		}
	}
	for _, name := range policy.Headers.Forbidden {
		key := strings.ToLower(name)
		if seenReq[key] || seenResp[key] {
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
		c.rulef("http-headers", "%s: %s must be registered in headers.request", rel, rid)
	}
	if seenResp[strings.ToLower(rid)] {
		c.rulef("http-headers", "%s: %s must not be registered in headers.response", rel, rid)
	}
	if containsFold(policy.Security.CORSAllowedHeaders, rid) || containsFold(policy.Security.CORSExposedHeaders, rid) {
		c.rulef("http-headers", "%s: %s must not appear in CORS allowed/exposed headers", rel, rid)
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
