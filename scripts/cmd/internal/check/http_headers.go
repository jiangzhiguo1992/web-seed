// http_headers.go 校验 platform.protocol.http.request/response 的头部注册表与 cap 头部的双向引用。
package check

import (
	"fmt"
	"sort"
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
	seenReqRaw := map[string]bool{}
	acceptRegistered := false
	for i, header := range policy.Headers.Request {
		name := header.Name
		if seenReq[strings.ToLower(name)] && !seenReqRaw[name] {
			// 仅大小写不同的重名由 checker 报；完全相同的重名由 schema.unique_key 报。
			c.rulef("http-headers", "%s: headers[%d] duplicate header %s", rel, i, name)
		}
		seenReq[strings.ToLower(name)] = true
		seenReqRaw[name] = true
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
	for _, header := range policy.Headers.Request {
		switch {
		case strings.EqualFold(header.Name, "Content-Type"):
			c.checkHeaderEnum(rel, "request Content-Type", header, policy.HeaderValues.ContentTypes, false)
		case strings.EqualFold(header.Name, "Accept"):
			c.checkHeaderEnum(rel, "request Accept", header, policy.HeaderValues.Accepts, false)
		}
	}
	seenResp := map[string]bool{}
	seenRespRaw := map[string]bool{}
	responseContentType := false
	for _, header := range policy.Headers.Response {
		key := strings.ToLower(header.Name)
		if seenResp[key] && !seenRespRaw[header.Name] {
			// 仅大小写不同的重名由 checker 报；完全相同的重名由 schema.unique_key 报。
			c.rulef("http-headers", "%s: headers duplicate response header %s", rel, header.Name)
		}
		seenResp[key] = true
		seenRespRaw[header.Name] = true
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
	for _, header := range policy.Headers.Response {
		if strings.EqualFold(header.Name, "Content-Type") {
			c.checkHeaderEnum(rel, "response Content-Type", header, responseEligibleContentTypes(policy.HeaderValues), true)
		}
	}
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
	for _, name := range []string{"Host", "User-Agent"} {
		key := strings.ToLower(name)
		inTransport := containsFold(policy.Headers.Transport, name)
		inForbidden := containsFold(policy.Headers.Forbidden, name)
		inHeaders := seenReq[key] || responseHeaders[key]
		switch {
		case inForbidden:
			c.rulef("http-headers", "%s: runtime header %s belongs to transport, not forbidden", rel, name)
		case !inTransport && inHeaders:
			c.rulef("http-headers", "%s: runtime header %s must be registered in transport and must not be registered in headers", rel, name)
		case !inTransport:
			c.rulef("http-headers", "%s: runtime header %s must be registered in transport", rel, name)
		}
		// inTransport && inHeaders 已由上方 transport/headers 重叠校验报错，避免重复。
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

// checkHeaderEnum 校验 headers[].enum 与 header_values 的对应集合双向精确一致。
func (c *Checker) checkHeaderEnum(rel, label string, header openapispec.HeaderDef, expected []string, excludeRequestOnly bool) {
	expectedSet := map[string]bool{}
	for _, value := range expected {
		expectedSet[headerValueToken(value)] = true
	}
	if header.Enum == nil {
		c.rulef("http-headers", "%s: %s must declare enum", rel, label)
		return
	}
	if len(header.Enum) == 0 {
		// meta 的 min_items: 1 已报 schema.range；避免同一空枚举报两次。
		return
	}
	actual := map[string]bool{}
	seenRaw := map[string]bool{}
	for _, raw := range header.Enum {
		if seenRaw[raw] {
			// 完全相同的重复项已由 meta unique: true 报 schema.unique；这里只补大小写/空白归一后的重复。
			continue
		}
		seenRaw[raw] = true
		value := headerValueToken(raw)
		if value == "" {
			continue
		}
		if actual[value] {
			c.rulef("http-headers", "%s: %s enum has duplicate value %s", rel, label, value)
		}
		actual[value] = true
		if !expectedSet[value] {
			if excludeRequestOnly {
				c.rulef("http-headers", "%s: %s enum value %s is not an eligible content-types value (form/multipart are request-only)", rel, label, value)
			} else {
				c.rulef("http-headers", "%s: %s enum value %s is not in header_values", rel, label, value)
			}
		}
	}
	missing := make([]string, 0)
	for value := range expectedSet {
		if value != "" && !actual[value] {
			missing = append(missing, value)
		}
	}
	sort.Strings(missing)
	for _, value := range missing {
		c.rulef("http-headers", "%s: %s enum is missing header_values value %s", rel, label, value)
	}
}

// responseEligibleContentTypes 返回 header_values.content-types 中响应可用的值：
// 排除 kind 为 form / multipart 的请求专属类型。
func responseEligibleContentTypes(values openapispec.HeaderValues) []string {
	out := make([]string, 0, len(values.ContentTypes))
	for _, value := range values.ContentTypes {
		kind := values.ContentTypeKinds[normalizeMediaType(value)]
		if kind == "form" || kind == "multipart" {
			continue
		}
		out = append(out, value)
	}
	return out
}

func enumValueSet(header openapispec.HeaderDef) map[string]bool {
	out := map[string]bool{}
	for _, value := range header.Enum {
		if key := normalizeMediaType(value); key != "" {
			out[key] = true
		}
	}
	return out
}

func findHeader(headers []openapispec.HeaderDef, name string) (openapispec.HeaderDef, bool) {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return header, true
		}
	}
	return openapispec.HeaderDef{}, false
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
	responseContentTypeSet := map[string]bool{}
	for _, contentType := range responseEligibleContentTypes(policy.HeaderValues) {
		responseContentTypeSet[strings.ToLower(strings.TrimSpace(contentType))] = true
	}
	if header, ok := findHeader(policy.Headers.Request, "Accept"); ok && len(header.Enum) > 0 {
		acceptSet = enumValueSet(header)
	}
	if header, ok := findHeader(policy.Headers.Request, "Content-Type"); ok && len(header.Enum) > 0 {
		contentTypeSet = enumValueSet(header)
	}
	if header, ok := findHeader(policy.Headers.Response, "Content-Type"); ok && len(header.Enum) > 0 {
		responseContentTypeSet = enumValueSet(header)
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
		acceptMalformed := false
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
			_, hasType := header["type"]
			if (key == "content-type" || key == "accept") && hasType {
				label := "Content-Type"
				if key == "accept" {
					label = "Accept"
				}
				c.rulef("http-headers", "%s request.headers[%d]: %s must declare a fixed value from platform.protocol.http.request.headers[%s].enum, not type", where, i, name, label)
			}
			if key == "content-type" {
				value, _ := header["value"].(string)
				if mediaType := headerValueToken(value); mediaType != "" {
					if !contentTypeSet[mediaType] {
						c.rulef("http-headers", "%s request.headers[%d]: Content-Type %s is not in platform.protocol.http.request.headers[Content-Type].enum", where, i, mediaType)
					} else if kind := contentTypeKind(mediaType); kind != "" && requestBodyKind != "" && kind != requestBodyKind {
						c.rulef("http-headers", "%s request.headers[%d]: Content-Type %s maps to kind %s, must equal request.body.kind %s", where, i, mediaType, kind, requestBodyKind)
					}
				}
			}
			if key != "accept" {
				continue
			}
			acceptDeclared = true
			if hasType {
				acceptMalformed = true
				continue
			}
			value, _ := header["value"].(string)
			if strings.TrimSpace(value) == "" {
				c.rulef("http-headers", "%s request.headers[%d]: Accept must declare a value from platform.protocol.http.request.header_values.accepts", where, i)
				acceptMalformed = true
				continue
			}
			for _, rawToken := range strings.Split(value, ",") {
				token := headerValueToken(rawToken)
				if token == "" {
					continue
				}
				if !acceptSet[token] {
					c.rulef("http-headers", "%s request.headers[%d]: Accept value %s is not in platform.protocol.http.request.headers[Accept].enum", where, i, token)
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
					if expected != "" && !responseContentTypeSet[strings.ToLower(expected)] {
						c.rulef("http-headers", "%s response.%s[%d]: body kind %s media type %s is not in platform.protocol.http.response.headers[Content-Type].enum", where, status, variantIndex, bodyKind, expected)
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
						if mediaType := headerValueToken(value); mediaType != "" {
							if !responseContentTypeSet[mediaType] {
								c.rulef("http-headers", "%s response.%s[%d].headers[%d]: Content-Type %s is not in platform.protocol.http.response.headers[Content-Type].enum", where, status, variantIndex, i, mediaType)
								continue
							}
							declared = mediaType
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
		if acceptMalformed {
			return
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

// isHTTPHeaderNormalizeDuplicate 识别 normalizer 中已由 http-headers 覆盖的 Content-Type 错误，
// 避免同一媒体类型缺陷被同时报成 http-headers 与 http-shape。
func isHTTPHeaderNormalizeDuplicate(message string) bool {
	if strings.Contains(message, "Content-Type header requires value") {
		return true
	}
	if !strings.Contains(message, "Content-Type ") {
		return false
	}
	return strings.Contains(message, "does not match body.kind") || strings.Contains(message, "does not match data.kind")
}

// headerValueToken 把 cap 契约中显式声明的媒体类型值归一为可比较 token；
// 与 normalizeMediaType 不同，它不剥离参数：契约值必须逐字取自平台枚举，不能靠 charset 等参数绕过。
func headerValueToken(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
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
