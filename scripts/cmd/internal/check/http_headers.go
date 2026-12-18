// http_headers.go 校验 platform.protocol.http.request/response 的头部注册表与 cap 头部的双向引用。
package check

import (
	"fmt"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

// checkHTTPRequestPolicy 校验请求头、传输层头与禁用头。
func (c *Checker) checkHTTPRequestPolicy(rel string, doc map[string]any) {
	policy, err := c.loadHTTPPolicy()
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	seenReq := map[string]bool{}
	acceptRegistered := false
	for i, header := range policy.Headers.Request {
		name := header.Name
		if seenReq[strings.ToLower(name)] {
			c.rulef("http-headers", "%s: headers[%d] duplicate header %s", rel, i, name)
		}
		seenReq[strings.ToLower(name)] = true
		if strings.EqualFold(name, "Authorization") && header.Source != "client" {
			c.rulef("http-headers", "%s: Authorization source must be client", rel)
		}
		if strings.EqualFold(name, "Content-Type") && header.Source != "client" {
			c.rulef("http-headers", "%s: Content-Type source must be client", rel)
		}
		if strings.EqualFold(name, "Accept") {
			acceptRegistered = true
			if header.Source != "client" {
				c.rulef("http-headers", "%s: Accept source must be client", rel)
			}
		}
	}
	if !acceptRegistered {
		c.rulef("http-headers", "%s: Accept must be registered in request headers with source client", rel)
	}
	seenResp := map[string]bool{}
	responseContentType := false
	for _, header := range policy.Headers.Response {
		key := strings.ToLower(header.Name)
		if seenResp[key] {
			c.rulef("http-headers", "%s: headers duplicate response header %s", rel, header.Name)
		}
		seenResp[key] = true
		if strings.EqualFold(header.Name, "Content-Type") {
			responseContentType = true
			if header.Source != "server" {
				c.rulef("http-headers", "%s: response Content-Type source must be server", rel)
			}
		}
	}
	if !responseContentType {
		c.rulef("http-headers", "%s: response headers must register Content-Type with source server", rel)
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
}

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

// checkHTTPHeaderRegistry 校验 cap.protocols.http 声明的请求/响应头都能在
// platform.protocol.http.request/response.headers 中找到，并记录实际使用。
func (c *Checker) checkHTTPHeaderRegistry(rel string, doc map[string]any, policy openapispec.HTTPPolicy) {
	requestHeaders := headerNameSet(policy.Headers.Request)
	responseHeaders := headerNameSet(policy.Headers.Response)
	paths, _ := asMap(doc["paths"])
	acceptSet := map[string]bool{}
	acceptResponses := map[string]map[string]bool{}
	for _, accept := range policy.HeaderValues.Accepts {
		key := strings.ToLower(strings.TrimSpace(accept))
		acceptSet[key] = true
		allowed := policy.HeaderValues.AcceptResponseContentTypes[key]
		if len(allowed) == 0 {
			allowed = []string{accept}
		}
		set := map[string]bool{}
		for _, value := range allowed {
			set[strings.ToLower(strings.TrimSpace(value))] = true
		}
		acceptResponses[key] = set
	}
	contentTypeSet := map[string]bool{}
	for _, contentType := range policy.HeaderValues.ContentTypes {
		contentTypeSet[strings.ToLower(strings.TrimSpace(contentType))] = true
	}
	contentTypeKind := func(mediaType string) string {
		if kind := policy.HeaderValues.ContentTypeKinds[strings.ToLower(mediaType)]; kind != "" {
			return kind
		}
		for kind, value := range policy.BodyTypes {
			if strings.EqualFold(value, mediaType) {
				return kind
			}
		}
		return ""
	}
	contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
		where := fmt.Sprintf("%s %s %s/%s/%s", rel, strings.ToUpper(method), client, version, business)
		request, _ := asMap(op["request"])
		accepted := map[string]bool{}
		acceptDeclared := false
		requestBody, _ := asMap(request["body"])
		requestBodyKind, _ := requestBody["kind"].(string)
		for i, raw := range asList(request["headers"]) {
			header, _ := asMap(raw)
			name, _ := header["name"].(string)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			c.httpUsedRequestHeaders[key] = true
			if !requestHeaders[key] {
				c.rulef("http-headers", "%s request.headers[%d]: header %s is not registered in platform.protocol.http.request.headers", where, i, name)
			}
			if key == "content-type" {
				value, _ := header["value"].(string)
				if mediaType := normalizeMediaType(value); mediaType != "" {
					if !contentTypeSet[mediaType] {
						c.rulef("http-headers", "%s request.headers[%d]: Content-Type %s is not in platform.protocol.http.request.header_values.content-types", where, i, mediaType)
					} else if kind := contentTypeKind(mediaType); kind != "" && requestBodyKind != "" && kind != requestBodyKind {
						c.rulef("http-headers", "%s request.headers[%d]: Content-Type %s maps to kind %s, must equal request.body.kind %s", where, i, mediaType, kind, requestBodyKind)
					}
				}
			}
			if key != "accept" {
				continue
			}
			acceptDeclared = true
			value, _ := header["value"].(string)
			if strings.TrimSpace(value) == "" {
				c.rulef("http-headers", "%s request.headers[%d]: Accept must declare a value from platform.protocol.http.request.header_values.accepts", where, i)
				continue
			}
			for _, rawToken := range strings.Split(value, ",") {
				token := normalizeMediaType(rawToken)
				if token == "" {
					continue
				}
				if !acceptSet[token] {
					c.rulef("http-headers", "%s request.headers[%d]: Accept value %s is not in platform.protocol.http.request.header_values.accepts", where, i, token)
					continue
				}
				for responseType := range acceptResponses[token] {
					accepted[responseType] = true
				}
			}
		}
		var contentTypes []string
		for status, rawResponse := range asMapValue(op["response"]) {
			for variantIndex, rawVariant := range asList(rawResponse) {
				variant, _ := asMap(rawVariant)
				expected := ""
				bodyKind := ""
				if body, _ := asMap(variant["data"]); body != nil {
					bodyKind, _ = body["kind"].(string)
					expected = policy.BodyTypes[bodyKind]
					if expected != "" && !contentTypeSet[strings.ToLower(expected)] {
						c.rulef("http-headers", "%s response.%s[%d]: body kind %s media type %s is not in platform.protocol.http.request.header_values.content-types", where, status, variantIndex, bodyKind, expected)
					}
				}
				declared := ""
				for i, raw := range asList(variant["headers"]) {
					header, _ := asMap(raw)
					name, _ := header["name"].(string)
					if name == "" {
						continue
					}
					key := strings.ToLower(name)
					c.httpUsedResponseHeaders[key] = true
					if !responseHeaders[key] {
						c.rulef("http-headers", "%s response.%s[%d].headers[%d]: header %s is not registered in platform.protocol.http.response.headers", where, status, variantIndex, i, name)
					}
					if key == "content-type" {
						value, _ := header["value"].(string)
						if mediaType := normalizeMediaType(value); mediaType != "" {
							declared = mediaType
							if !contentTypeSet[mediaType] {
								c.rulef("http-headers", "%s response.%s[%d].headers[%d]: Content-Type %s is not in platform.protocol.http.request.header_values.content-types", where, status, variantIndex, i, mediaType)
							} else if bodyKind != "" {
								if kind := contentTypeKind(mediaType); kind != "" && kind != bodyKind {
									c.rulef("http-headers", "%s response.%s[%d].headers[%d]: Content-Type %s maps to kind %s, must equal response.data.kind %s", where, status, variantIndex, i, mediaType, kind, bodyKind)
								}
							}
							contentTypes = append(contentTypes, mediaType)
						}
					}
				}
				if expected != "" && declared != "" && declared != strings.ToLower(expected) {
					c.rulef("http-headers", "%s response.%s[%d]: Content-Type %s must equal body kind media type %s", where, status, variantIndex, declared, expected)
				}
				switch {
				case declared != "":
					contentTypes = append(contentTypes, declared)
				case expected != "":
					contentTypes = append(contentTypes, strings.ToLower(expected))
				}
			}
		}
		if len(contentTypes) > 0 && !acceptDeclared {
			c.rulef("http-headers", "%s: operation declares response Content-Type but request.headers has no Accept", where)
		}
		for _, mediaType := range contentTypes {
			if !accepted[mediaType] {
				c.rulef("http-headers", "%s: response Content-Type %s is not accepted by request Accept", where, mediaType)
			}
		}
	})
}

// checkHTTPHeaderUsage 反向校验：operation 自有的注册头必须被至少一个
// cap.protocols.http operation 使用；平台注入头不得出现在源契约。
func (c *Checker) checkHTTPHeaderUsage(policy openapispec.HTTPPolicy) {
	for _, header := range policy.Headers.Request {
		key := strings.ToLower(header.Name)
		switch header.Source {
		case "client":
			if key == "authorization" {
				continue
			}
			if !c.httpUsedRequestHeaders[key] {
				c.rulef("http-headers", "platform.protocol.http.request.headers.%s is registered but not used by any cap.protocols.http request", header.Name)
			}
		case "proxy", "server":
			if c.httpUsedRequestHeaders[key] {
				c.rulef("http-headers", "platform.protocol.http.request.headers.%s is platform-managed and must not be declared in cap.protocols.http", header.Name)
			}
		}
	}
	for _, header := range policy.Headers.Response {
		if header.Source != "client" {
			continue
		}
		if c.httpUsedResponseHeaders[strings.ToLower(header.Name)] {
			c.rulef("http-headers", "platform.protocol.http.response.headers.%s is platform-echoed and must not be declared in cap.protocols.http", header.Name)
		}
	}
}

func normalizeMediaType(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
}

func headerNameSet(headers []openapispec.HeaderDef) map[string]bool {
	out := map[string]bool{}
	for _, header := range headers {
		out[strings.ToLower(header.Name)] = true
	}
	return out
}
