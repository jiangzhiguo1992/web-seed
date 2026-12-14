// http_middleware.go 校验 platform.http.middleware 的链顺序、认证注入、限流与预算。
package check

import (
	"strings"
	"time"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

var expectedMiddlewareOrder = []string{
	"request_id", "problem_writer", "real_ip", "access_log", "recoverer", "security_headers",
	"cors", "body_limit", "timeout", "authentication", "authorization", "rate_limit", "request_validation",
}

var expectedMiddlewareChain = map[string]bool{
	"request_id": true, "problem_writer": true, "real_ip": true, "access_log": true,
	"recoverer": true, "security_headers": true, "cors": true, "body_limit": true,
	"timeout": true, "authentication": true, "authorization": true,
	"rate_limit": true, "request_validation": true,
}

func (c *Checker) checkHTTPMiddleware(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	seen := map[string]bool{}
	for i, name := range policy.Middleware.Chain {
		if !expectedMiddlewareChain[name] {
			c.rulef("http-middleware", "%s: chain[%d] unknown middleware %s", rel, i, name)
		}
		if seen[name] {
			c.rulef("http-middleware", "%s: chain[%d] duplicate middleware %s", rel, i, name)
		}
		seen[name] = true
	}
	for name := range expectedMiddlewareChain {
		if !seen[name] {
			c.rulef("http-middleware", "%s: chain missing middleware %s", rel, name)
		}
	}
	for i, name := range policy.Middleware.Chain {
		if i < len(expectedMiddlewareOrder) && name != expectedMiddlewareOrder[i] {
			c.rulef("http-middleware", "%s: chain[%d] must be %s, got %s", rel, i, expectedMiddlewareOrder[i], name)
		}
	}

	if policy.Middleware.Auth.Scheme != "Bearer" {
		c.rulef("http-middleware", "%s: auth.scheme must be Bearer", rel)
	}
	requestHeaders := headerNameSet(policy.Headers.Request)
	if auth := policy.Middleware.Auth; auth.Header != "" {
		if !requestHeaders[strings.ToLower(auth.Header)] {
			c.rulef("http-middleware", "%s: auth.header %s is not registered in platform.http.request.headers", rel, auth.Header)
		} else {
			for _, header := range policy.Headers.Request {
				if strings.EqualFold(header.Name, auth.Header) && header.Source != "client" {
					c.rulef("http-middleware", "%s: auth.header %s must be registered with source client", rel, auth.Header)
				}
			}
		}
	}
	if policy.Middleware.Auth.SecurityScheme != "" {
		schemes := asMapValue(asMapValue(policy.Components)["securitySchemes"])
		if schemes[policy.Middleware.Auth.SecurityScheme] == nil {
			c.rulef("http-middleware", "%s: auth.security_scheme %s is not in openapi.components.securitySchemes", rel, policy.Middleware.Auth.SecurityScheme)
		}
	}
	if seen["security_headers"] && len(policy.Security.SecurityHeaders) == 0 {
		c.rulef("http-middleware", "%s: security_headers middleware requires security.security_headers", rel)
	}
	if seen["cors"] && len(policy.Security.CORSAllowedHeaders) == 0 {
		c.rulef("http-middleware", "%s: cors middleware requires security.cors.allowed_headers", rel)
	}
	if !c.contractIDs()[policy.Middleware.BindingSource] {
		c.rulef("http-middleware", "%s: authorization.binding_source %s is not registered", rel, policy.Middleware.BindingSource)
	}
	if !policy.Middleware.DenyByDefault {
		c.rulef("http-middleware", "%s: authorization.deny_by_default must be true", rel)
	}

	responseHeaders := headerNameSet(policy.Headers.Response)
	exposed := lowerStringSet(policy.Security.CORSExposedHeaders)
	for _, name := range policy.Middleware.RateLimit.Headers {
		if !responseHeaders[strings.ToLower(name)] {
			c.rulef("http-middleware", "%s: rate_limit header %s is not registered in platform.http.response.headers", rel, name)
		}
		if !exposed[strings.ToLower(name)] {
			c.rulef("http-middleware", "%s: rate_limit header %s is not CORS exposed", rel, name)
		}
	}
	if !containsFold(policy.Middleware.RateLimit.Headers, "Retry-After") {
		c.rulef("http-middleware", "%s: rate_limit.headers must include Retry-After", rel)
	}
	if policy.Middleware.RateLimit.FailOpen {
		c.rulef("http-middleware", "%s: rate_limit.fail_open must be false", rel)
	}
	if mapping, ok := policy.ErrorCodes.Codes[policy.Middleware.RateLimit.Error]; !ok || mapping.Status != 429 {
		c.rulef("http-middleware", "%s: rate_limit.error %s must be a wire error mapped to 429", rel, policy.Middleware.RateLimit.Error)
	}

	c.checkHTTPTimeouts(rel, policy)
	c.checkHTTPLimits(rel, policy)
	c.checkHTTPSecurity(rel, doc)
}

func (c *Checker) checkHTTPTimeouts(rel string, policy openapispec.HTTPPolicy) {
	values := map[string]time.Duration{}
	for name, raw := range policy.Middleware.Timeouts {
		value, err := time.ParseDuration(raw)
		if err != nil || value <= 0 {
			c.rulef("http-timeouts", "%s: timeouts.%s must be a positive duration, got %q", rel, name, raw)
			continue
		}
		values[name] = value
	}
	for _, name := range []string{"server_read_header", "server_read", "server_write", "server_idle", "handler", "external_call"} {
		if _, ok := values[name]; !ok && policy.Middleware.Timeouts[name] == "" {
			c.rulef("http-timeouts", "%s: timeouts.%s is required", rel, name)
		}
	}
	if a, b := values["server_read_header"], values["server_read"]; a > 0 && b > 0 && a >= b {
		c.rulef("http-timeouts", "%s: server_read_header must be < server_read", rel)
	}
	if a, b := values["server_read"], values["server_write"]; a > 0 && b > 0 && a > b {
		c.rulef("http-timeouts", "%s: server_read must be <= server_write", rel)
	}
	if a, b := values["handler"], values["server_write"]; a > 0 && b > 0 && a >= b {
		c.rulef("http-timeouts", "%s: handler must be < server_write", rel)
	}
	if a, b := values["external_call"], values["handler"]; a > 0 && b > 0 && a > b {
		c.rulef("http-timeouts", "%s: external_call must be <= handler", rel)
	}
}

func (c *Checker) checkHTTPLimits(rel string, policy openapispec.HTTPPolicy) {
	limits := policy.Middleware.Limits
	for _, name := range []string{"max_body_bytes", "max_upload_bytes", "max_header_bytes"} {
		if limits[name] <= 0 {
			c.rulef("http-limits", "%s: limits.%s must be positive", rel, name)
		}
	}
	if limits["max_body_bytes"] > 0 && limits["max_upload_bytes"] > 0 && limits["max_body_bytes"] > limits["max_upload_bytes"] {
		c.rulef("http-limits", "%s: max_body_bytes must be <= max_upload_bytes", rel)
	}
}
