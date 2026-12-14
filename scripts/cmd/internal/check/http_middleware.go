// http_middleware.go 校验 platform.http.middleware 的链顺序；其余语义是 description 中的软约束。
package check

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
}
