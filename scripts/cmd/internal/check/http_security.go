// http_security.go 校验 platform.http.middleware：HTTPS、CORS、安全头、CSRF 与 XSS。
package check

import (
	"path/filepath"
	"strings"

	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

// checkHTTPSecurity 校验 platform/http/security.yaml 的内部与跨契约约束。
func (c *Checker) checkHTTPSecurity(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	envs := c.environmentSet()
	requireHTTPS := c.requireHTTPSEnvironments()
	required := lowerStringSet(policy.Security.RequiredEnvironments)
	if len(envs) > 0 {
		for env := range required {
			if !envs[env] {
				c.rulef("https-policy", "%s: required_environments %s is not declared", rel, env)
			}
		}
		for env := range requireHTTPS {
			if !required[env] {
				c.rulef("https-policy", "%s: required_environments missing %s (security.require_https=true)", rel, env)
			}
		}
		for env := range required {
			if !requireHTTPS[env] {
				c.rulef("https-policy", "%s: required_environments %s is not require_https in platform.environments", rel, env)
			}
		}
	}

	corsHeaders := lowerStringSet(policy.Security.CORSAllowedHeaders)
	if !corsHeaders["authorization"] || !corsHeaders["content-type"] {
		c.rulef("cors-policy", "%s: allowed_headers must include Authorization and Content-Type", rel)
	}
	requestHeaders := headerNameSet(policy.Headers.Request)
	responseHeaders := headerNameSet(policy.Headers.Response)
	for _, name := range policy.Security.CORSAllowedHeaders {
		if !requestHeaders[strings.ToLower(name)] {
			c.rulef("cors-policy", "%s: allowed_headers %s is not registered in platform.http.request.headers", rel, name)
		}
	}
	for _, name := range policy.Security.CORSExposedHeaders {
		if !responseHeaders[strings.ToLower(name)] {
			c.rulef("cors-policy", "%s: exposed_headers %s is not registered in platform.http.response.headers", rel, name)
		}
	}
	for _, method := range policy.Security.CORSAllowedMethods {
		lower := strings.ToLower(method)
		if lower == "options" || lower == "head" {
			continue
		}
		if _, ok := policy.Routing.Methods[lower]; !ok {
			c.rulef("cors-policy", "%s: allowed_methods %s is not declared in platform.http.route.methods", rel, method)
		}
	}
	if policy.Security.AllowCredentials && policy.Security.CSRFMode == "not_applicable" {
		c.rulef("cors-policy", "%s: allow_credentials=true requires csrf.mode=double_submit", rel)
	}
	if policy.Security.AllowedOriginsSource != "platform.environments" {
		c.rulef("cors-policy", "%s: allowed_origins_source must be platform.environments", rel)
	}

	nosniffEnvs := map[string]bool{}
	for _, raw := range asList(doc["security_headers"]) {
		header, _ := asMap(raw)
		name, _ := header["name"].(string)
		value, _ := header["value"].(string)
		if name == "X-Content-Type-Options" && value == "nosniff" {
			for _, rawEnv := range asList(header["environments"]) {
				if env, _ := rawEnv.(string); env != "" {
					nosniffEnvs[env] = true
				}
			}
		}
		for _, rawEnv := range asList(header["environments"]) {
			env, _ := rawEnv.(string)
			if env != "" && len(envs) > 0 && !envs[env] {
				c.rulef("http-security-headers", "%s: security_headers %s environments %s is not declared", rel, name, env)
			}
		}
		switch name {
		case "Content-Security-Policy":
			if !strings.Contains(value, "frame-ancestors 'none'") || !strings.Contains(value, "object-src 'none'") {
				c.rulef("http-security-headers", "%s: Content-Security-Policy must contain frame-ancestors 'none' and object-src 'none'", rel)
			}
		case "X-Content-Type-Options":
			if value != "nosniff" {
				c.rulef("http-security-headers", "%s: X-Content-Type-Options must be nosniff", rel)
			}
		}
	}
	seen := map[string]bool{}
	for _, raw := range asList(doc["security_headers"]) {
		header, _ := asMap(raw)
		name, _ := header["name"].(string)
		if name != "" {
			if seen[name] {
				c.rulef("http-security-headers", "%s: duplicate security header %s", rel, name)
			}
			seen[name] = true
		}
	}
	if len(envs) > 0 {
		for env := range envs {
			if !nosniffEnvs[env] {
				c.rulef("http-security-headers", "%s: X-Content-Type-Options must cover environment %s", rel, env)
			}
		}
	}
	for _, env := range []string{"staging", "prod"} {
		if len(envs) > 0 && !envs[env] {
			continue
		}
		found := false
		for _, raw := range asList(doc["security_headers"]) {
			header, _ := asMap(raw)
			if name, _ := header["name"].(string); name != "Strict-Transport-Security" {
				continue
			}
			for _, rawEnv := range asList(header["environments"]) {
				if e, _ := rawEnv.(string); e == env {
					found = true
				}
				if e, _ := rawEnv.(string); e != "" && len(envs) > 0 && !required[e] {
					c.rulef("https-policy", "%s: Strict-Transport-Security environment %s is not in required_environments", rel, e)
				}
			}
		}
		if !found {
			c.rulef("http-security-headers", "%s: Strict-Transport-Security must apply to %s", rel, env)
		}
	}

	forbidden := lowerStringSet(policy.Headers.Forbidden)
	switch policy.Security.CSRFMode {
	case "not_applicable":
		if policy.Security.AllowCredentials {
			c.rulef("csrf-policy", "%s: not_applicable requires cors.allow_credentials=false", rel)
		}
		for _, name := range []string{"Cookie", "Set-Cookie"} {
			if !forbidden[strings.ToLower(name)] {
				c.rulef("csrf-policy", "%s: not_applicable requires platform.http.request.forbidden to contain %s", rel, name)
			}
		}
		if policy.Security.CSRFHeader != "" || policy.Security.CSRFCookie != "" || len(policy.Security.CSRFSafeMethods) > 0 {
			c.rulef("csrf-policy", "%s: not_applicable must not declare token_header/token_cookie/safe_methods", rel)
		}
	case "double_submit":
		if policy.Security.CSRFHeader == "" || policy.Security.CSRFCookie == "" || len(policy.Security.CSRFSafeMethods) == 0 {
			c.rulef("csrf-policy", "%s: double_submit requires token_header/token_cookie/safe_methods", rel)
		}
		for _, name := range []string{"Cookie", "Set-Cookie"} {
			if forbidden[strings.ToLower(name)] {
				c.rulef("csrf-policy", "%s: double_submit requires %s to be registered, not forbidden", rel, name)
			}
		}
		if !requestHeaders[strings.ToLower("Cookie")] || !responseHeaders[strings.ToLower("Set-Cookie")] {
			c.rulef("csrf-policy", "%s: double_submit requires Cookie in platform.http.request.headers and Set-Cookie in platform.http.response.headers", rel)
		}
	default:
		c.rulef("csrf-policy", "%s: unknown csrf.mode %q", rel, policy.Security.CSRFMode)
	}

	bodyTypes := map[string]bool{}
	for _, media := range policy.BodyTypes {
		bodyTypes[media] = true
	}
	for _, media := range policy.Security.XSSResponseTypes {
		if !bodyTypes[media] {
			c.rulef("xss-policy", "%s: response_media_types %s is not a platform.http.response.body_types value", rel, media)
		}
		if strings.EqualFold(media, "text/html") {
			c.rulef("xss-policy", "%s: text/html is forbidden", rel)
		}
	}
	if policy.Security.XSSHTML != "" && policy.Security.XSSHTML != "forbidden" {
		c.rulef("xss-policy", "%s: xss.html must be forbidden", rel)
	}

}

// environmentSet 返回 platform.environments 的环境名集合。
func (c *Checker) environmentSet() map[string]bool {
	out := map[string]bool{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/runtime/environments.yaml"))
	if err != nil {
		return out
	}
	for _, raw := range asList(doc["environments"]) {
		item, _ := asMap(raw)
		if name, _ := item["name"].(string); name != "" {
			out[name] = true
		}
	}
	return out
}

// requireHTTPSEnvironments 返回 security.require_https=true 的环境集合。
func (c *Checker) requireHTTPSEnvironments() map[string]bool {
	out := map[string]bool{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/runtime/environments.yaml"))
	if err != nil {
		return out
	}
	for _, raw := range asList(doc["environments"]) {
		item, _ := asMap(raw)
		name, _ := item["name"].(string)
		security, _ := asMap(item["security"])
		if require, _ := security["require_https"].(bool); require && name != "" {
			out[name] = true
		}
	}
	return out
}

func lowerStringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		out[strings.ToLower(value)] = true
	}
	return out
}

func headerNameSet(headers []openapispec.HeaderDef) map[string]bool {
	out := map[string]bool{}
	for _, header := range headers {
		out[strings.ToLower(header.Name)] = true
	}
	return out
}
