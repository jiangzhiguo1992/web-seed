// policy.go 是 platform/protocol/http/*.yaml 的唯一加载点，避免 checker 与生成器各自解析。
//
// 契约按变更轴拆成 8 个单例文件；HTTPPolicy 是它们的组合视图，
// 保留 wire 的扁平字段供既有生成器使用，同时暴露 headers/middleware/security/routing/versioning 子结构。
package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var errorCodeIDRe = regexp.MustCompile(`^platform\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Z0-9_]*$`)

// WireErrorCode 是错误 code 到 HTTP 业务码与状态的映射。
type WireErrorCode struct {
	BizCode int
	Status  int
}

// ErrorCodePolicy 是 platform.http.errors 的解析结果。
type ErrorCodePolicy struct {
	Ranges           map[string][][2]int
	MappingRules     map[int]string
	Codes            map[string]WireErrorCode
	Responses        map[int]string
	InternalFallback string
	// InternalMappings 是平台级 internal → wire 转换：wire 错误 ID → 映射到它的 internal 错误 ID。
	InternalMappings map[string][]string
}

// PaginationParam 是分页请求参数。
type PaginationParam struct {
	Name     string
	In       string
	Required bool
	Type     string
}

// PaginationPolicy 是 platform.http.wire.pagination 的解析结果。
type PaginationPolicy struct {
	Style       string
	Request     []PaginationParam
	PageSuffix  string
	Fields      []string
	EmptyStatus int
}

// HeaderDef 是头注册表的一项。
type HeaderDef struct {
	Name        string
	Source      string
	CORS        bool
	Description string
}

// RequestIDPolicy 是 request id 策略。
type RequestIDPolicy struct {
	Header   string
	Echo     bool
	LogField string
}

// HeaderPolicy 是 platform.http.headers 的解析结果。
type HeaderPolicy struct {
	Request   []HeaderDef
	Response  []HeaderDef
	Transport []string
	Forbidden []string
	RequestID RequestIDPolicy
}

// AuthPolicy 是认证中间件配置。
type AuthPolicy struct {
	Scheme         string
	Header         string
	SecurityScheme string
	InjectedParams []string
}

// RateLimitPolicy 是限流机制配置。
type RateLimitPolicy struct {
	Algorithm string
	KeyBy     []string
	FailOpen  bool
	Headers   []string
	Error     string
}

// MiddlewarePolicy 是 platform.http.middleware 的解析结果。
type MiddlewarePolicy struct {
	Chain         []string
	Auth          AuthPolicy
	BindingSource string
	DenyByDefault bool
	RateLimit     RateLimitPolicy
	Timeouts      map[string]string
	Limits        map[string]int
}

// SecurityHeaderDef 是安全响应头。
type SecurityHeaderDef struct {
	Name         string
	Value        string
	Environments []string
}

// SecurityPolicy 是 platform.http.security 的解析结果。
type SecurityPolicy struct {
	RequiredEnvironments []string
	TLSMinVersion        string
	Termination          string
	AllowedOriginsSource string
	AllowCredentials     bool
	CORSMaxAge           int
	CORSAllowedMethods   []string
	CORSAllowedHeaders   []string
	CORSExposedHeaders   []string
	SecurityHeaders      []SecurityHeaderDef
	CSRFMode             string
	CSRFReason           string
	CSRFHeader           string
	CSRFCookie           string
	CSRFSafeMethods      []string
	XSSResponseTypes     []string
	XSSHTML              string
}

// MethodPolicy 是方法允许的 body 与 2xx。
type MethodPolicy struct {
	Body     bool
	Statuses []int
}

// RoutingPolicy 是 platform.http.routing 的解析结果。
type RoutingPolicy struct {
	Segment         string
	Parameter       string
	TrailingSlash   bool
	VersionPrefix   string
	ClientSegment   string
	Methods         map[string]MethodPolicy
	BindingSource   string
	DenyByDefault   bool
	OverviewPath    string
	OverviewColumns []string
}

// VersioningPolicy 是 platform.http.versioning 的解析结果。
type VersioningPolicy struct {
	Scheme    string
	Current   string
	Supported []string
}

// OpenAPIPolicy 是 platform.http.openapi 的文档级约定。
type OpenAPIPolicy struct {
	Version              string
	ServersFrom          string
	ServersPath          string
	NamingSchema         string
	NamingResponse       string
	NamingHeader         string
	NamingSecurityScheme string
}

// HTTPPolicy 是平台 HTTP 基线的组合视图。
type HTTPPolicy struct {
	Clients          []string
	Always           []int
	Secured          []int
	Body             []int
	Deprecated       []int
	SuccessCodes     []int
	ClientErrorCodes []int
	ServerErrorCodes []int
	TransportHeaders []string
	BodyTypes        map[string]string
	Components       map[string]any
	ErrorSuccessCode int
	CodeMin          int
	CodeMax          int
	ErrorCodes       ErrorCodePolicy
	HasErrorCodes    bool

	Pagination PaginationPolicy
	Headers    HeaderPolicy
	Middleware MiddlewarePolicy
	Security   SecurityPolicy
	Routing    RoutingPolicy
	Versioning VersioningPolicy
	OpenAPI    OpenAPIPolicy
}

// LoadHTTPPolicy 读取 contracts/platform/protocol/http/*.yaml；client 注册表在 platform/registry.yaml。
func LoadHTTPPolicy(root string) (HTTPPolicy, error) {
	base := filepath.Join(root, "contracts/platform/protocol/http")

	var wire struct {
		Response struct {
			EmptyStatus int `yaml:"empty_status"`
		} `yaml:"response"`
		Envelope struct {
			SuccessCode int    `yaml:"success_code"`
			CodeMin     int    `yaml:"code_min"`
			CodeMax     int    `yaml:"code_max"`
			CodeSource  string `yaml:"code_source"`
		} `yaml:"envelope"`
		StatusCodes struct {
			Success     []int `yaml:"success"`
			ClientError []int `yaml:"client_error"`
			ServerError []int `yaml:"server_error"`
		} `yaml:"status_codes"`
		ErrorResponses struct {
			Always     []int `yaml:"always"`
			Secured    []int `yaml:"secured"`
			Body       []int `yaml:"body"`
			Deprecated []int `yaml:"deprecated"`
		} `yaml:"error_responses"`
		BodyTypes  map[string]any `yaml:"body_types"`
		Pagination struct {
			Style   string `yaml:"style"`
			Request []struct {
				Name     string `yaml:"name"`
				In       string `yaml:"in"`
				Required bool   `yaml:"required"`
				Type     string `yaml:"type"`
			} `yaml:"request"`
			Response struct {
				PageSuffix string   `yaml:"page_suffix"`
				Fields     []string `yaml:"fields"`
			} `yaml:"response"`
		} `yaml:"pagination"`
	}
	if err := readYAML(filepath.Join(base, "wire.yaml"), &wire); err != nil {
		return HTTPPolicy{}, err
	}

	var errorsDoc struct {
		Ranges map[string][]struct {
			Min int `yaml:"min"`
			Max int `yaml:"max"`
		} `yaml:"ranges"`
		MappingRules []struct {
			Status int    `yaml:"status"`
			When   string `yaml:"when"`
		} `yaml:"mapping_rules"`
		Codes map[string]struct {
			BizCode int `yaml:"biz_code"`
			Status  int `yaml:"status"`
		} `yaml:"codes"`
		InternalFallback string              `yaml:"internal_fallback"`
		InternalMappings map[string][]string `yaml:"internal_mappings"`
		Responses        map[string]string   `yaml:"responses"`
	}
	if err := readYAML(filepath.Join(base, "errors.yaml"), &errorsDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var headersDoc struct {
		Request []struct {
			Name        string `yaml:"name"`
			Source      string `yaml:"source"`
			CORS        bool   `yaml:"cors"`
			Description string `yaml:"description"`
		} `yaml:"request"`
		Response []struct {
			Name        string `yaml:"name"`
			Source      string `yaml:"source"`
			CORS        bool   `yaml:"cors"`
			Description string `yaml:"description"`
		} `yaml:"response"`
		Transport []string `yaml:"transport"`
		Forbidden []string `yaml:"forbidden"`
		RequestID struct {
			Source   string `yaml:"source"`
			Header   string `yaml:"header"`
			Echo     bool   `yaml:"echo"`
			LogField string `yaml:"log_field"`
		} `yaml:"request_id"`
	}
	if err := readYAML(filepath.Join(base, "headers.yaml"), &headersDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var middlewareDoc struct {
		Chain []struct {
			Name string `yaml:"name"`
		} `yaml:"chain"`
		Auth struct {
			Scheme         string   `yaml:"scheme"`
			Header         string   `yaml:"header"`
			SecurityScheme string   `yaml:"security_scheme"`
			InjectedParams []string `yaml:"injected_params"`
		} `yaml:"auth"`
		Authorization struct {
			BindingSource string `yaml:"binding_source"`
			DenyByDefault bool   `yaml:"deny_by_default"`
		} `yaml:"authorization"`
		RateLimit struct {
			Algorithm string   `yaml:"algorithm"`
			KeyBy     []string `yaml:"key_by"`
			FailOpen  bool     `yaml:"fail_open"`
			Headers   []string `yaml:"headers"`
			Error     string   `yaml:"error"`
		} `yaml:"rate_limit"`
		Timeouts map[string]string `yaml:"timeouts"`
		Limits   map[string]int    `yaml:"limits"`
	}
	if err := readYAML(filepath.Join(base, "middleware.yaml"), &middlewareDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var securityDoc struct {
		HTTPS struct {
			Termination          string   `yaml:"termination"`
			RequiredEnvironments []string `yaml:"required_environments"`
			TLSMinVersion        string   `yaml:"tls_min_version"`
			Plaintext            string   `yaml:"plaintext"`
			APIRedirect          string   `yaml:"api_redirect"`
		} `yaml:"https"`
		CORS struct {
			AllowedOriginsSource string   `yaml:"allowed_origins_source"`
			AllowCredentials     bool     `yaml:"allow_credentials"`
			MaxAgeSeconds        int      `yaml:"max_age_seconds"`
			AllowedMethods       []string `yaml:"allowed_methods"`
			AllowedHeaders       []string `yaml:"allowed_headers"`
			ExposedHeaders       []string `yaml:"exposed_headers"`
		} `yaml:"cors"`
		SecurityHeaders []struct {
			Name         string   `yaml:"name"`
			Value        string   `yaml:"value"`
			Environments []string `yaml:"environments"`
		} `yaml:"security_headers"`
		CSRF struct {
			Mode        string   `yaml:"mode"`
			Reason      string   `yaml:"reason"`
			TokenHeader string   `yaml:"token_header"`
			TokenCookie string   `yaml:"token_cookie"`
			SafeMethods []string `yaml:"safe_methods"`
		} `yaml:"csrf"`
		XSS struct {
			ResponseMediaTypes []string `yaml:"response_media_types"`
			HTML               string   `yaml:"html"`
		} `yaml:"xss"`
	}
	if err := readYAML(filepath.Join(base, "security.yaml"), &securityDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var routingDoc struct {
		Path struct {
			Segment       string `yaml:"segment"`
			Parameter     string `yaml:"parameter"`
			TrailingSlash bool   `yaml:"trailing_slash"`
		} `yaml:"path"`
		Mount struct {
			VersionPrefix string `yaml:"version_prefix"`
			ClientSegment string `yaml:"client_segment"`
		} `yaml:"mount"`
		Methods map[string]struct {
			Body     bool  `yaml:"body"`
			Statuses []int `yaml:"statuses"`
		} `yaml:"methods"`
		Access struct {
			BindingSource string `yaml:"binding_source"`
			DenyByDefault bool   `yaml:"deny_by_default"`
		} `yaml:"access"`
		Overview struct {
			Generated string   `yaml:"generated"`
			Columns   []string `yaml:"columns"`
		} `yaml:"overview"`
	}
	if err := readYAML(filepath.Join(base, "routing.yaml"), &routingDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var versioningDoc struct {
		API struct {
			Scheme    string   `yaml:"scheme"`
			Current   string   `yaml:"current"`
			Supported []string `yaml:"supported"`
		} `yaml:"api"`
	}
	if err := readYAML(filepath.Join(base, "versioning.yaml"), &versioningDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var openapiDoc struct {
		Version string `yaml:"version"`
		Servers struct {
			From string `yaml:"from"`
			Path string `yaml:"path"`
		} `yaml:"servers"`
		Naming struct {
			Schema         string `yaml:"schema"`
			Response       string `yaml:"response"`
			Header         string `yaml:"header"`
			SecurityScheme string `yaml:"security_scheme"`
		} `yaml:"naming"`
		Components map[string]any `yaml:"components"`
	}
	if err := readYAML(filepath.Join(base, "openapi.yaml"), &openapiDoc); err != nil {
		return HTTPPolicy{}, err
	}

	clients, err := loadPlatformClients(root)
	if err != nil {
		return HTTPPolicy{}, err
	}

	// wire
	bodyTypes := map[string]string{}
	mediaOwners := map[string]string{}
	for kind, raw := range wire.BodyTypes {
		value, ok := raw.(string)
		if !ok {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s must be a string", filepath.Join(base, "wire.yaml"), kind)
		}
		if kind == "" || strings.TrimSpace(value) == "" {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s must be non-empty", filepath.Join(base, "wire.yaml"), kind)
		}
		if owner, exists := mediaOwners[value]; exists {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s and body_types.%s share media type %s", filepath.Join(base, "wire.yaml"), owner, kind, value)
		}
		mediaOwners[value] = kind
		bodyTypes[kind] = value
	}
	seenTransport := map[string]bool{}
	for _, name := range headersDoc.Transport {
		if !validHeaderToken(name) {
			return HTTPPolicy{}, fmt.Errorf("%s: transport contains invalid header token %q", filepath.Join(base, "headers.yaml"), name)
		}
		key := strings.ToLower(name)
		if seenTransport[key] {
			return HTTPPolicy{}, fmt.Errorf("%s: transport contains duplicate header %q", filepath.Join(base, "headers.yaml"), name)
		}
		seenTransport[key] = true
	}

	// errors
	policy := HTTPPolicy{
		Clients:          clients,
		Always:           wire.ErrorResponses.Always,
		Secured:          wire.ErrorResponses.Secured,
		Body:             wire.ErrorResponses.Body,
		Deprecated:       wire.ErrorResponses.Deprecated,
		SuccessCodes:     wire.StatusCodes.Success,
		ClientErrorCodes: wire.StatusCodes.ClientError,
		ServerErrorCodes: wire.StatusCodes.ServerError,
		TransportHeaders: headersDoc.Transport,
		BodyTypes:        bodyTypes,
		Components:       openapiDoc.Components,
		ErrorSuccessCode: wire.Envelope.SuccessCode,
		CodeMin:          wire.Envelope.CodeMin,
		CodeMax:          wire.Envelope.CodeMax,
		Pagination: PaginationPolicy{
			Style:       wire.Pagination.Style,
			PageSuffix:  wire.Pagination.Response.PageSuffix,
			Fields:      wire.Pagination.Response.Fields,
			EmptyStatus: wire.Response.EmptyStatus,
		},
		Headers: HeaderPolicy{
			Transport: headersDoc.Transport,
			Forbidden: headersDoc.Forbidden,
			RequestID: RequestIDPolicy{
				Header:   headersDoc.RequestID.Header,
				Echo:     headersDoc.RequestID.Echo,
				LogField: headersDoc.RequestID.LogField,
			},
		},
		Middleware: MiddlewarePolicy{
			Auth: AuthPolicy{
				Scheme:         middlewareDoc.Auth.Scheme,
				Header:         middlewareDoc.Auth.Header,
				SecurityScheme: middlewareDoc.Auth.SecurityScheme,
				InjectedParams: middlewareDoc.Auth.InjectedParams,
			},
			BindingSource: middlewareDoc.Authorization.BindingSource,
			DenyByDefault: middlewareDoc.Authorization.DenyByDefault,
			RateLimit: RateLimitPolicy{
				Algorithm: middlewareDoc.RateLimit.Algorithm,
				KeyBy:     middlewareDoc.RateLimit.KeyBy,
				FailOpen:  middlewareDoc.RateLimit.FailOpen,
				Headers:   middlewareDoc.RateLimit.Headers,
				Error:     middlewareDoc.RateLimit.Error,
			},
			Timeouts: middlewareDoc.Timeouts,
			Limits:   middlewareDoc.Limits,
		},
		Security: SecurityPolicy{
			RequiredEnvironments: securityDoc.HTTPS.RequiredEnvironments,
			TLSMinVersion:        securityDoc.HTTPS.TLSMinVersion,
			Termination:          securityDoc.HTTPS.Termination,
			AllowedOriginsSource: securityDoc.CORS.AllowedOriginsSource,
			AllowCredentials:     securityDoc.CORS.AllowCredentials,
			CORSMaxAge:           securityDoc.CORS.MaxAgeSeconds,
			CORSAllowedMethods:   securityDoc.CORS.AllowedMethods,
			CORSAllowedHeaders:   securityDoc.CORS.AllowedHeaders,
			CORSExposedHeaders:   securityDoc.CORS.ExposedHeaders,
			CSRFMode:             securityDoc.CSRF.Mode,
			CSRFReason:           securityDoc.CSRF.Reason,
			CSRFHeader:           securityDoc.CSRF.TokenHeader,
			CSRFCookie:           securityDoc.CSRF.TokenCookie,
			CSRFSafeMethods:      securityDoc.CSRF.SafeMethods,
			XSSResponseTypes:     securityDoc.XSS.ResponseMediaTypes,
			XSSHTML:              securityDoc.XSS.HTML,
		},
		Routing: RoutingPolicy{
			Segment:         routingDoc.Path.Segment,
			Parameter:       routingDoc.Path.Parameter,
			TrailingSlash:   routingDoc.Path.TrailingSlash,
			VersionPrefix:   routingDoc.Mount.VersionPrefix,
			ClientSegment:   routingDoc.Mount.ClientSegment,
			BindingSource:   routingDoc.Access.BindingSource,
			DenyByDefault:   routingDoc.Access.DenyByDefault,
			OverviewPath:    routingDoc.Overview.Generated,
			OverviewColumns: routingDoc.Overview.Columns,
		},
		Versioning: VersioningPolicy{
			Scheme:    versioningDoc.API.Scheme,
			Current:   versioningDoc.API.Current,
			Supported: versioningDoc.API.Supported,
		},
		OpenAPI: OpenAPIPolicy{
			Version:              openapiDoc.Version,
			ServersFrom:          openapiDoc.Servers.From,
			ServersPath:          openapiDoc.Servers.Path,
			NamingSchema:         openapiDoc.Naming.Schema,
			NamingResponse:       openapiDoc.Naming.Response,
			NamingHeader:         openapiDoc.Naming.Header,
			NamingSecurityScheme: openapiDoc.Naming.SecurityScheme,
		},
	}
	for _, raw := range headersDoc.Request {
		policy.Headers.Request = append(policy.Headers.Request, HeaderDef{Name: raw.Name, Source: raw.Source, CORS: raw.CORS, Description: raw.Description})
	}
	for _, raw := range headersDoc.Response {
		policy.Headers.Response = append(policy.Headers.Response, HeaderDef{Name: raw.Name, Source: raw.Source, CORS: raw.CORS, Description: raw.Description})
	}
	for _, raw := range securityDoc.SecurityHeaders {
		policy.Security.SecurityHeaders = append(policy.Security.SecurityHeaders, SecurityHeaderDef{Name: raw.Name, Value: raw.Value, Environments: raw.Environments})
	}
	for _, raw := range middlewareDoc.Chain {
		policy.Middleware.Chain = append(policy.Middleware.Chain, raw.Name)
	}
	for method, raw := range routingDoc.Methods {
		if policy.Routing.Methods == nil {
			policy.Routing.Methods = map[string]MethodPolicy{}
		}
		policy.Routing.Methods[method] = MethodPolicy{Body: raw.Body, Statuses: raw.Statuses}
	}
	for _, raw := range wire.Pagination.Request {
		policy.Pagination.Request = append(policy.Pagination.Request, PaginationParam{Name: raw.Name, In: raw.In, Required: raw.Required, Type: raw.Type})
	}

	// error code mapping
	policy.ErrorCodes = ErrorCodePolicy{
		Ranges:           map[string][][2]int{},
		MappingRules:     map[int]string{},
		Codes:            map[string]WireErrorCode{},
		Responses:        map[int]string{},
		InternalFallback: errorsDoc.InternalFallback,
		InternalMappings: map[string][]string{},
	}
	for rawStatus, name := range errorsDoc.Responses {
		status, err := strconv.Atoi(rawStatus)
		if err != nil || status < 100 || status > 599 {
			return HTTPPolicy{}, fmt.Errorf("%s: responses key %q must be a 3-digit HTTP status", filepath.Join(base, "errors.yaml"), rawStatus)
		}
		if strings.TrimSpace(name) == "" {
			return HTTPPolicy{}, fmt.Errorf("%s: responses.%s must not be empty", filepath.Join(base, "errors.yaml"), rawStatus)
		}
		policy.ErrorCodes.Responses[status] = name
	}
	if wire.Envelope.CodeSource != "" {
		policy.HasErrorCodes = true
		type codeRange struct {
			domain   string
			min, max int
		}
		var allRanges []codeRange
		for domain, raw := range errorsDoc.Ranges {
			if len(raw) == 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: ranges.%s must declare at least one interval", filepath.Join(base, "errors.yaml"), domain)
			}
			prevMax := wire.Envelope.SuccessCode
			for i, interval := range raw {
				if interval.Max < interval.Min {
					return HTTPPolicy{}, fmt.Errorf("%s: ranges.%s[%d] max must be >= min", filepath.Join(base, "errors.yaml"), domain, i)
				}
				if interval.Min <= wire.Envelope.SuccessCode {
					return HTTPPolicy{}, fmt.Errorf("%s: ranges.%s[%d] must start above success code %d", filepath.Join(base, "errors.yaml"), domain, i, wire.Envelope.SuccessCode)
				}
				if interval.Min <= prevMax {
					return HTTPPolicy{}, fmt.Errorf("%s: ranges.%s must be ascending and non-overlapping", filepath.Join(base, "errors.yaml"), domain)
				}
				prevMax = interval.Max
				policy.ErrorCodes.Ranges[domain] = append(policy.ErrorCodes.Ranges[domain], [2]int{interval.Min, interval.Max})
				allRanges = append(allRanges, codeRange{domain: domain, min: interval.Min, max: interval.Max})
			}
		}
		sort.Slice(allRanges, func(i, j int) bool { return allRanges[i].min < allRanges[j].min })
		for i := 1; i < len(allRanges); i++ {
			if allRanges[i].min <= allRanges[i-1].max {
				return HTTPPolicy{}, fmt.Errorf("%s: ranges.%s [%d,%d] overlaps ranges.%s [%d,%d]", filepath.Join(base, "errors.yaml"), allRanges[i].domain, allRanges[i].min, allRanges[i].max, allRanges[i-1].domain, allRanges[i-1].min, allRanges[i-1].max)
			}
		}
		for _, rule := range errorsDoc.MappingRules {
			if rule.Status < 100 || rule.Status > 599 {
				return HTTPPolicy{}, fmt.Errorf("%s: mapping_rules status %d must be 100-599", filepath.Join(base, "errors.yaml"), rule.Status)
			}
			if strings.TrimSpace(rule.When) == "" {
				return HTTPPolicy{}, fmt.Errorf("%s: mapping_rules status %d requires when", filepath.Join(base, "errors.yaml"), rule.Status)
			}
			if _, exists := policy.ErrorCodes.MappingRules[rule.Status]; exists {
				return HTTPPolicy{}, fmt.Errorf("%s: mapping_rules duplicate status %d", filepath.Join(base, "errors.yaml"), rule.Status)
			}
			policy.ErrorCodes.MappingRules[rule.Status] = rule.When
		}
		seenBiz := map[int]string{}
		for id, item := range errorsDoc.Codes {
			if !errorCodeIDRe.MatchString(id) {
				return HTTPPolicy{}, fmt.Errorf("%s: codes key %q must be platform.errors.<CODE>", filepath.Join(base, "errors.yaml"), id)
			}
			if item.BizCode <= wire.Envelope.SuccessCode {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s biz_code %d must be greater than success code %d", filepath.Join(base, "errors.yaml"), id, item.BizCode, wire.Envelope.SuccessCode)
			}
			if _, exists := policy.ErrorCodes.MappingRules[item.Status]; !exists {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s status %d is not in mapping_rules", filepath.Join(base, "errors.yaml"), id, item.Status)
			}
			if prev, exists := seenBiz[item.BizCode]; exists {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s duplicates biz_code %d of %s", filepath.Join(base, "errors.yaml"), id, item.BizCode, prev)
			}
			seenBiz[item.BizCode] = id
			policy.ErrorCodes.Codes[id] = WireErrorCode{BizCode: item.BizCode, Status: item.Status}
		}
		if !errorCodeIDRe.MatchString(policy.ErrorCodes.InternalFallback) || !strings.HasPrefix(policy.ErrorCodes.InternalFallback, "platform.errors.base.COMMON_") {
			return HTTPPolicy{}, fmt.Errorf("%s: internal_fallback must be platform.errors.base.COMMON_<CODE>", filepath.Join(base, "errors.yaml"))
		}
		seenInternal := map[string]string{}
		for wireID, internal := range errorsDoc.InternalMappings {
			if !errorCodeIDRe.MatchString(wireID) {
				return HTTPPolicy{}, fmt.Errorf("%s: internal_mappings key %q must be platform.errors.<module>.<CODE>", filepath.Join(base, "errors.yaml"), wireID)
			}
			if len(internal) == 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: internal_mappings.%s must not be empty", filepath.Join(base, "errors.yaml"), wireID)
			}
			for _, target := range internal {
				if !errorCodeIDRe.MatchString(target) {
					return HTTPPolicy{}, fmt.Errorf("%s: internal_mappings.%s contains invalid internal error %q", filepath.Join(base, "errors.yaml"), wireID, target)
				}
				if prev, ok := seenInternal[target]; ok {
					return HTTPPolicy{}, fmt.Errorf("%s: internal error %s is mapped to both %s and %s", filepath.Join(base, "errors.yaml"), target, prev, wireID)
				}
				seenInternal[target] = wireID
			}
			policy.ErrorCodes.InternalMappings[wireID] = append([]string{}, internal...)
		}
	}
	return policy, nil
}

// EffectiveStatuses 合并 operation 自身状态与平台基线状态。
func (p HTTPPolicy) EffectiveStatuses(base []int, secured, hasBody, deprecated bool) []int {
	seen := map[int]bool{}
	out := []int{}
	add := func(values []int) {
		for _, value := range values {
			if !seen[value] {
				seen[value] = true
				out = append(out, value)
			}
		}
	}
	add(base)
	add(p.Always)
	if secured {
		add(p.Secured)
	}
	if hasBody {
		add(p.Body)
	}
	if deprecated {
		add(p.Deprecated)
	}
	sort.Ints(out)
	return out
}

// ResponseName 返回状态对应的 OpenAPI 组件名。
func (p HTTPPolicy) ResponseName(status int) (string, bool) {
	name, ok := p.ErrorCodes.Responses[status]
	return name, ok
}

func validHeaderToken(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case strings.ContainsRune("!#$%&'*+-.^_`|~", r):
		default:
			return false
		}
	}
	return true
}

func readYAML(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// loadPlatformClients 读取 contracts/platform/registry.yaml 中全部 client 名；
// 文件缺失时返回 nil，兼容只复制 contracts/ 的夹具。
func loadPlatformClients(root string) ([]string, error) {
	path := filepath.Join(root, "contracts/platform/registry.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var doc struct {
		Clients map[string]struct{} `yaml:"clients"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := make([]string, 0, len(doc.Clients))
	for name := range doc.Clients {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}
