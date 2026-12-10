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
	rid := policy.Headers.RequestID
	if rid.Echo {
		if !seenResp[strings.ToLower(rid.Header)] {
			c.rulef("http-headers", "%s: request_id.echo=true requires %s in response registry", rel, rid.Header)
		}
		if !containsFold(policy.Security.CORSExposedHeaders, rid.Header) {
			c.rulef("http-headers", "%s: request_id.echo=true requires %s in CORS exposed_headers", rel, rid.Header)
		}
	} else {
		if seenReq[strings.ToLower(rid.Header)] || seenResp[strings.ToLower(rid.Header)] {
			c.rulef("http-headers", "%s: request_id.echo=false forbids %s in registries", rel, rid.Header)
		}
		if containsFold(policy.Security.CORSAllowedHeaders, rid.Header) || containsFold(policy.Security.CORSExposedHeaders, rid.Header) {
			c.rulef("http-headers", "%s: request_id.echo=false forbids %s in CORS", rel, rid.Header)
		}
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
