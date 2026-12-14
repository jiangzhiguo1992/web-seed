// policy.go 是 platform/protocol/http/*.yaml 的唯一加载点，避免 checker 与生成器各自解析。
//
// 契约按变更轴拆成 request/response/route/middleware/openapi 五个单例文件；
// HTTPPolicy 是它们的组合视图，保留 checker 与生成器使用的扁平字段。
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
	Code   int
	Status int
}

// BizRange 是模块 biz_code 的闭区间。
type BizRange struct {
	Min int
	Max int
}

// StatusMappingRule 是 HTTP 状态到适用场景与响应组件的映射。
type StatusMappingRule struct {
	When     string
	Response string
}

// ModuleCode 是模块码表的一项。
type ModuleCode struct {
	Code        int
	Description string
}

// CodeMappingRules 是模块业务码区间与码表。
type CodeMappingRules struct {
	Ranges   map[string]BizRange
	Codes    map[string][]ModuleCode
	Reserved map[string][]int
}

// ErrorCodePolicy 是 platform.http.response 的错误映射解析结果。
type ErrorCodePolicy struct {
	CodeMappingRules    CodeMappingRules
	StatusMappingRules  map[int]StatusMappingRule
	Codes               map[string]WireErrorCode
	WireMappingFallback string
	// WireMappings 是平台级 internal → wire 转换：wire 错误 ID → 映射到它的 internal 错误 ID。
	WireMappings map[string][]string
}

// PaginationParam 是分页请求参数。
type PaginationParam struct {
	Name     string
	In       string
	Required bool
	Type     string
}

// PaginationPolicy 是分页请求与响应形状的组合视图。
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

// HeaderPolicy 是请求头与响应头注册表的组合视图。
type HeaderPolicy struct {
	Request   []HeaderDef
	Response  []HeaderDef
	Transport []string
	Forbidden []string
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

// MiddlewarePolicy 是 platform.http.middleware 的管线配置。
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

// SecurityPolicy 是 platform.http.middleware 的传输层安全配置。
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

// RoutingPolicy 是 platform.http.route 的路由配置。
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

// VersioningPolicy 是 platform.http.route 的版本配置。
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

type headerYAML struct {
	Name        string `yaml:"name"`
	Source      string `yaml:"source"`
	CORS        bool   `yaml:"cors"`
	Description string `yaml:"description"`
}

// LoadHTTPPolicy 读取 contracts/platform/protocol/http/{request,response,route,middleware,openapi}.yaml；
// client 注册表在 platform/registry.yaml。
func LoadHTTPPolicy(root string) (HTTPPolicy, error) {
	base := filepath.Join(root, "contracts/platform/protocol/http")

	var requestDoc struct {
		Headers    []headerYAML `yaml:"headers"`
		Transport  []string     `yaml:"transport"`
		Forbidden  []string     `yaml:"forbidden"`
		Pagination struct {
			Style   string `yaml:"style"`
			Request []struct {
				Name     string `yaml:"name"`
				In       string `yaml:"in"`
				Required bool   `yaml:"required"`
				Type     string `yaml:"type"`
			} `yaml:"request"`
		} `yaml:"pagination"`
	}
	if err := readYAML(filepath.Join(base, "request.yaml"), &requestDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var responseDoc struct {
		Response struct {
			EmptyStatus int `yaml:"empty_status"`
		} `yaml:"response"`
		Envelope struct {
			SuccessCode int `yaml:"success_code"`
		} `yaml:"envelope"`
		StatusMappingRules map[string]struct {
			When     string `yaml:"when"`
			Response string `yaml:"response"`
		} `yaml:"status_mapping_rules"`
		ErrorResponses struct {
			Always     []int `yaml:"always"`
			Secured    []int `yaml:"secured"`
			Body       []int `yaml:"body"`
			Deprecated []int `yaml:"deprecated"`
		} `yaml:"error_responses"`
		BodyTypes  map[string]any `yaml:"body_types"`
		Pagination struct {
			Response struct {
				PageSuffix string   `yaml:"page_suffix"`
				Fields     []string `yaml:"fields"`
			} `yaml:"response"`
		} `yaml:"pagination"`
		Headers          []headerYAML `yaml:"headers"`
		CodeMappingRules map[string]struct {
			Ranges struct {
				Min int `yaml:"min"`
				Max int `yaml:"max"`
			} `yaml:"ranges"`
			Codes []struct {
				Code        int    `yaml:"code"`
				Description string `yaml:"description"`
			} `yaml:"codes"`
			Reserved []int `yaml:"reserved"`
		} `yaml:"code_mapping_rules"`
		Codes map[string]struct {
			Code   int `yaml:"code"`
			Status int `yaml:"status"`
		} `yaml:"codes"`
		WireMappingFallback string              `yaml:"wire_mapping_fallback"`
		WireMappings        map[string][]string `yaml:"wire_mappings"`
	}
	if err := readYAML(filepath.Join(base, "response.yaml"), &responseDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var routeDoc struct {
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
		API struct {
			Scheme    string   `yaml:"scheme"`
			Current   string   `yaml:"current"`
			Supported []string `yaml:"supported"`
		} `yaml:"api"`
	}
	if err := readYAML(filepath.Join(base, "route.yaml"), &routeDoc); err != nil {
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
		HTTPS    struct {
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
	if err := readYAML(filepath.Join(base, "middleware.yaml"), &middlewareDoc); err != nil {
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

	bodyTypes := map[string]string{}
	mediaOwners := map[string]string{}
	for kind, raw := range responseDoc.BodyTypes {
		value, ok := raw.(string)
		if !ok {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s must be a string", filepath.Join(base, "response.yaml"), kind)
		}
		if kind == "" || strings.TrimSpace(value) == "" {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s must be non-empty", filepath.Join(base, "response.yaml"), kind)
		}
		if owner, exists := mediaOwners[value]; exists {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s and body_types.%s share media type %s", filepath.Join(base, "response.yaml"), owner, kind, value)
		}
		mediaOwners[value] = kind
		bodyTypes[kind] = value
	}
	seenTransport := map[string]bool{}
	for _, name := range requestDoc.Transport {
		if !validHeaderToken(name) {
			return HTTPPolicy{}, fmt.Errorf("%s: transport contains invalid header token %q", filepath.Join(base, "request.yaml"), name)
		}
		key := strings.ToLower(name)
		if seenTransport[key] {
			return HTTPPolicy{}, fmt.Errorf("%s: transport contains duplicate header %q", filepath.Join(base, "request.yaml"), name)
		}
		seenTransport[key] = true
	}

	policy := HTTPPolicy{
		Clients:          clients,
		Always:           responseDoc.ErrorResponses.Always,
		Secured:          responseDoc.ErrorResponses.Secured,
		Body:             responseDoc.ErrorResponses.Body,
		Deprecated:       responseDoc.ErrorResponses.Deprecated,
		TransportHeaders: requestDoc.Transport,
		BodyTypes:        bodyTypes,
		Components:       openapiDoc.Components,
		ErrorSuccessCode: responseDoc.Envelope.SuccessCode,
		Pagination: PaginationPolicy{
			Style:       requestDoc.Pagination.Style,
			PageSuffix:  responseDoc.Pagination.Response.PageSuffix,
			Fields:      responseDoc.Pagination.Response.Fields,
			EmptyStatus: responseDoc.Response.EmptyStatus,
		},
		Headers: HeaderPolicy{
			Transport: requestDoc.Transport,
			Forbidden: requestDoc.Forbidden,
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
			RequiredEnvironments: middlewareDoc.HTTPS.RequiredEnvironments,
			TLSMinVersion:        middlewareDoc.HTTPS.TLSMinVersion,
			Termination:          middlewareDoc.HTTPS.Termination,
			AllowedOriginsSource: middlewareDoc.CORS.AllowedOriginsSource,
			AllowCredentials:     middlewareDoc.CORS.AllowCredentials,
			CORSMaxAge:           middlewareDoc.CORS.MaxAgeSeconds,
			CORSAllowedMethods:   middlewareDoc.CORS.AllowedMethods,
			CORSAllowedHeaders:   middlewareDoc.CORS.AllowedHeaders,
			CORSExposedHeaders:   middlewareDoc.CORS.ExposedHeaders,
			CSRFMode:             middlewareDoc.CSRF.Mode,
			CSRFReason:           middlewareDoc.CSRF.Reason,
			CSRFHeader:           middlewareDoc.CSRF.TokenHeader,
			CSRFCookie:           middlewareDoc.CSRF.TokenCookie,
			CSRFSafeMethods:      middlewareDoc.CSRF.SafeMethods,
			XSSResponseTypes:     middlewareDoc.XSS.ResponseMediaTypes,
			XSSHTML:              middlewareDoc.XSS.HTML,
		},
		Routing: RoutingPolicy{
			Segment:         routeDoc.Path.Segment,
			Parameter:       routeDoc.Path.Parameter,
			TrailingSlash:   routeDoc.Path.TrailingSlash,
			VersionPrefix:   routeDoc.Mount.VersionPrefix,
			ClientSegment:   routeDoc.Mount.ClientSegment,
			BindingSource:   routeDoc.Access.BindingSource,
			DenyByDefault:   routeDoc.Access.DenyByDefault,
			OverviewPath:    routeDoc.Overview.Generated,
			OverviewColumns: routeDoc.Overview.Columns,
		},
		Versioning: VersioningPolicy{
			Scheme:    routeDoc.API.Scheme,
			Current:   routeDoc.API.Current,
			Supported: routeDoc.API.Supported,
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
	for _, raw := range requestDoc.Headers {
		policy.Headers.Request = append(policy.Headers.Request, HeaderDef{Name: raw.Name, Source: raw.Source, CORS: raw.CORS, Description: raw.Description})
	}
	for _, raw := range responseDoc.Headers {
		policy.Headers.Response = append(policy.Headers.Response, HeaderDef{Name: raw.Name, Source: raw.Source, CORS: raw.CORS, Description: raw.Description})
	}
	for _, raw := range middlewareDoc.SecurityHeaders {
		policy.Security.SecurityHeaders = append(policy.Security.SecurityHeaders, SecurityHeaderDef{Name: raw.Name, Value: raw.Value, Environments: raw.Environments})
	}
	for _, raw := range middlewareDoc.Chain {
		policy.Middleware.Chain = append(policy.Middleware.Chain, raw.Name)
	}
	for method, raw := range routeDoc.Methods {
		if policy.Routing.Methods == nil {
			policy.Routing.Methods = map[string]MethodPolicy{}
		}
		policy.Routing.Methods[method] = MethodPolicy{Body: raw.Body, Statuses: raw.Statuses}
	}
	for _, raw := range requestDoc.Pagination.Request {
		policy.Pagination.Request = append(policy.Pagination.Request, PaginationParam{Name: raw.Name, In: raw.In, Required: raw.Required, Type: raw.Type})
	}

	// 错误码映射
	policy.ErrorCodes = ErrorCodePolicy{
		CodeMappingRules: CodeMappingRules{
			Ranges:   map[string]BizRange{},
			Codes:    map[string][]ModuleCode{},
			Reserved: map[string][]int{},
		},
		StatusMappingRules:  map[int]StatusMappingRule{},
		Codes:               map[string]WireErrorCode{},
		WireMappingFallback: responseDoc.WireMappingFallback,
		WireMappings:        map[string][]string{},
	}
	for rawStatus, rule := range responseDoc.StatusMappingRules {
		status, err := strconv.Atoi(rawStatus)
		if err != nil || status < 100 || status > 599 {
			return HTTPPolicy{}, fmt.Errorf("%s: status_mapping_rules key %q must be a 3-digit HTTP status", filepath.Join(base, "response.yaml"), rawStatus)
		}
		if strings.TrimSpace(rule.When) == "" {
			return HTTPPolicy{}, fmt.Errorf("%s: status_mapping_rules.%s requires when", filepath.Join(base, "response.yaml"), rawStatus)
		}
		if status >= 400 && strings.TrimSpace(rule.Response) == "" {
			return HTTPPolicy{}, fmt.Errorf("%s: status_mapping_rules.%s requires response", filepath.Join(base, "response.yaml"), rawStatus)
		}
		policy.ErrorCodes.StatusMappingRules[status] = StatusMappingRule{When: rule.When, Response: rule.Response}
	}
	if len(policy.ErrorCodes.StatusMappingRules) == 0 {
		return HTTPPolicy{}, fmt.Errorf("%s: status_mapping_rules must not be empty", filepath.Join(base, "response.yaml"))
	}

	if responseDoc.WireMappingFallback != "" {
		policy.HasErrorCodes = true
		type codeRange struct {
			domain   string
			min, max int
		}
		var allRanges []codeRange
		seenCode := map[int]string{}
		for module, rules := range responseDoc.CodeMappingRules {
			interval := rules.Ranges
			if interval.Max < interval.Min {
				return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.ranges max must be >= min", filepath.Join(base, "response.yaml"), module)
			}
			if interval.Min <= responseDoc.Envelope.SuccessCode {
				return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.ranges.min must be greater than success code %d", filepath.Join(base, "response.yaml"), module, responseDoc.Envelope.SuccessCode)
			}
			policy.ErrorCodes.CodeMappingRules.Ranges[module] = BizRange{Min: interval.Min, Max: interval.Max}
			allRanges = append(allRanges, codeRange{domain: module, min: interval.Min, max: interval.Max})
			policy.ErrorCodes.CodeMappingRules.Codes[module] = []ModuleCode{}
			policy.ErrorCodes.CodeMappingRules.Reserved[module] = []int{}
			seenReserved := map[int]bool{}
			for _, code := range rules.Reserved {
				if code < interval.Min || code > interval.Max {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.reserved code %d is outside range [%d,%d]", filepath.Join(base, "response.yaml"), module, code, interval.Min, interval.Max)
				}
				if seenReserved[code] {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.reserved code %d is duplicated", filepath.Join(base, "response.yaml"), module, code)
				}
				seenReserved[code] = true
				policy.ErrorCodes.CodeMappingRules.Reserved[module] = append(policy.ErrorCodes.CodeMappingRules.Reserved[module], code)
			}
			for _, item := range rules.Codes {
				if strings.TrimSpace(item.Description) == "" {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.codes code %d requires description", filepath.Join(base, "response.yaml"), module, item.Code)
				}
				if item.Code < interval.Min || item.Code > interval.Max {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.codes code %d is outside range [%d,%d]", filepath.Join(base, "response.yaml"), module, item.Code, interval.Min, interval.Max)
				}
				if prev, exists := seenCode[item.Code]; exists {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.codes code %d duplicates %s", filepath.Join(base, "response.yaml"), module, item.Code, prev)
				}
				seenCode[item.Code] = module
				policy.ErrorCodes.CodeMappingRules.Codes[module] = append(policy.ErrorCodes.CodeMappingRules.Codes[module], ModuleCode{Code: item.Code, Description: item.Description})
			}
			for _, code := range rules.Reserved {
				if moduleHasCode(policy.ErrorCodes.CodeMappingRules.Codes[module], code) {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.reserved code %d collides with an active code", filepath.Join(base, "response.yaml"), module, code)
				}
			}
		}
		sort.Slice(allRanges, func(i, j int) bool { return allRanges[i].min < allRanges[j].min })
		for i := 1; i < len(allRanges); i++ {
			if allRanges[i].min <= allRanges[i-1].max {
				return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s [%d,%d] overlaps %s [%d,%d]", filepath.Join(base, "response.yaml"), allRanges[i].domain, allRanges[i].min, allRanges[i].max, allRanges[i-1].domain, allRanges[i-1].min, allRanges[i-1].max)
			}
		}
		if len(allRanges) > 0 {
			policy.CodeMin = allRanges[0].min
			policy.CodeMax = allRanges[len(allRanges)-1].max
		}
		seenStatusCode := map[string]string{}
		for id, item := range responseDoc.Codes {
			if !errorCodeIDRe.MatchString(id) {
				return HTTPPolicy{}, fmt.Errorf("%s: codes key %q must be platform.errors.<module>.<CODE>", filepath.Join(base, "response.yaml"), id)
			}
			if item.Code <= responseDoc.Envelope.SuccessCode {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s code %d must be greater than success code %d", filepath.Join(base, "response.yaml"), id, item.Code, responseDoc.Envelope.SuccessCode)
			}
			if _, exists := policy.ErrorCodes.StatusMappingRules[item.Status]; !exists {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s status %d is not in status_mapping_rules", filepath.Join(base, "response.yaml"), id, item.Status)
			}
			module := errorModule(id)
			if module == "" {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s has no module segment", filepath.Join(base, "response.yaml"), id)
			}
			if !moduleHasCode(policy.ErrorCodes.CodeMappingRules.Codes[module], item.Code) {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s code %d is not in code_mapping_rules.%s.codes", filepath.Join(base, "response.yaml"), id, item.Code, module)
			}
			pair := fmt.Sprintf("%d/%d", item.Status, item.Code)
			if prev, exists := seenStatusCode[pair]; exists {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s duplicates status+code %s of %s", filepath.Join(base, "response.yaml"), id, pair, prev)
			}
			seenStatusCode[pair] = id
			policy.ErrorCodes.Codes[id] = WireErrorCode{Code: item.Code, Status: item.Status}
		}
		if !errorCodeIDRe.MatchString(policy.ErrorCodes.WireMappingFallback) || !strings.HasPrefix(policy.ErrorCodes.WireMappingFallback, "platform.errors.base.COMMON_") {
			return HTTPPolicy{}, fmt.Errorf("%s: wire_mapping_fallback must be platform.errors.base.COMMON_<CODE>", filepath.Join(base, "response.yaml"))
		}
		seenInternal := map[string]string{}
		for wireID, internal := range responseDoc.WireMappings {
			if !errorCodeIDRe.MatchString(wireID) {
				return HTTPPolicy{}, fmt.Errorf("%s: wire_mappings key %q must be platform.errors.<module>.<CODE>", filepath.Join(base, "response.yaml"), wireID)
			}
			if len(internal) == 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: wire_mappings.%s must not be empty", filepath.Join(base, "response.yaml"), wireID)
			}
			for _, target := range internal {
				if !errorCodeIDRe.MatchString(target) {
					return HTTPPolicy{}, fmt.Errorf("%s: wire_mappings.%s contains invalid internal error %q", filepath.Join(base, "response.yaml"), wireID, target)
				}
				if prev, ok := seenInternal[target]; ok {
					return HTTPPolicy{}, fmt.Errorf("%s: internal error %s is mapped to both %s and %s", filepath.Join(base, "response.yaml"), target, prev, wireID)
				}
				seenInternal[target] = wireID
			}
			policy.ErrorCodes.WireMappings[wireID] = append([]string{}, internal...)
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
	rule, ok := p.ErrorCodes.StatusMappingRules[status]
	if !ok || rule.Response == "" {
		return "", false
	}
	return rule.Response, true
}

// ResponseNames 返回全部状态的 OpenAPI 组件名映射。
func (p HTTPPolicy) ResponseNames() map[int]string {
	out := make(map[int]string, len(p.ErrorCodes.StatusMappingRules))
	for status, rule := range p.ErrorCodes.StatusMappingRules {
		if rule.Response != "" {
			out[status] = rule.Response
		}
	}
	return out
}

// errorModule 从 platform.errors.<module>.<CODE> 取模块段。
func errorModule(id string) string {
	parts := strings.Split(id, ".")
	if len(parts) != 4 || parts[0] != "platform" || parts[1] != "errors" {
		return ""
	}
	return parts[2]
}

func moduleHasCode(codes []ModuleCode, code int) bool {
	for _, item := range codes {
		if item.Code == code {
			return true
		}
	}
	return false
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
