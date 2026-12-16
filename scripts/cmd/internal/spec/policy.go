// policy.go 是 platform/protocol/http/*.yaml 的唯一加载点，避免 checker 与生成器各自解析。
//
// 契约按变更轴拆成 request/response/middleware 三个单例文件；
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

	"go.yaml.in/yaml/v4"
)

var errorCodeIDRe = regexp.MustCompile(`^platform\.errors\.[a-z][a-z0-9_]*\.errors\.[A-Z][A-Z0-9_]*$`)
var mediaTypeRe = regexp.MustCompile(`^[a-z0-9!#$&^_.+-]+/[a-z0-9!#$&^_.+-]+$`)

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
	When              string
	OpenAPIComponents string
}

// ModuleCode 是模块码表的一项。
type ModuleCode struct {
	Code        int
	Description string
}

// ReservedCode 是模块已下线业务码的一项。
type ReservedCode struct {
	Code        int
	Description string
}

// CodeMappingRules 是模块业务码区间与码表；codes/reserved 是手工维护的第一真相源。
type CodeMappingRules struct {
	Ranges   map[string]BizRange
	Codes    map[string][]ModuleCode
	Reserved map[string][]ReservedCode
}

// ErrorCodePolicy 是 platform.protocol.http.response 的错误映射解析结果。
type ErrorCodePolicy struct {
	CodeMappingRules    CodeMappingRules
	StatusMappingRules  map[int]StatusMappingRule
	Codes               map[string]WireErrorCode
	WireMappingFallback string
	// WireMappings 是平台级 backend → wire 转换：wire 错误 ID → 映射到它的 backend 错误 ID。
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

// MiddlewarePolicy 是 platform.protocol.http.middleware 的管线配置。
type MiddlewarePolicy struct {
	Chain []string
}

// HTTPPolicy 是平台 HTTP 基线的组合视图。
type HeaderValues struct {
	Accepts                    []string
	ContentTypes               []string
	AcceptResponseContentTypes map[string][]string
	ContentTypeKinds           map[string]string
}

type HTTPPolicy struct {
	Clients          []string
	Always           []int
	Secured          []int
	Body             []int
	Deprecated       []int
	TransportHeaders []string
	HeaderValues     HeaderValues
	BodyTypes        map[string]string
	ErrorSuccessCode int
	CodeMin          int
	CodeMax          int
	ErrorCodes       ErrorCodePolicy
	HasErrorCodes    bool

	Pagination PaginationPolicy
	Headers    HeaderPolicy
	Middleware MiddlewarePolicy
}

type headerYAML struct {
	Name        string `yaml:"name"`
	Source      string `yaml:"source"`
	CORS        bool   `yaml:"cors"`
	Description string `yaml:"description"`
}

// LoadHTTPPolicy 读取 contracts/platform/protocol/http/{request,response,middleware}.yaml；
// client 注册表在 platform/registry.yaml。
func LoadHTTPPolicy(root string) (HTTPPolicy, error) {
	base := filepath.Join(root, "contracts/platform/protocol/http")

	var requestDoc struct {
		Headers      []headerYAML `yaml:"headers"`
		Transport    []string     `yaml:"transport"`
		Forbidden    []string     `yaml:"forbidden"`
		HeaderValues struct {
			Accepts []struct {
				Value                string   `yaml:"value"`
				ResponseContentTypes []string `yaml:"response_content_types"`
			} `yaml:"accepts"`
			ContentTypes []struct {
				Value string `yaml:"value"`
				Kind  string `yaml:"kind"`
			} `yaml:"content-types"`
		} `yaml:"header_values"`
	}
	if err := readYAML(filepath.Join(base, "request.yaml"), &requestDoc); err != nil {
		return HTTPPolicy{}, err
	}

	var responseDoc struct {
		StatusMappingRules map[string]struct {
			When              string `yaml:"when"`
			OpenAPIComponents string `yaml:"openapi_components"`
		} `yaml:"status_mapping_rules"`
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
			Reserved []struct {
				Code        int    `yaml:"code"`
				Description string `yaml:"description"`
			} `yaml:"reserved"`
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

	var middlewareDoc struct {
		Chain []struct {
			Name string `yaml:"name"`
		} `yaml:"chain"`
	}
	if err := readYAML(filepath.Join(base, "middleware.yaml"), &middlewareDoc); err != nil {
		return HTTPPolicy{}, err
	}

	clients, err := loadPlatformClients(root)
	if err != nil {
		return HTTPPolicy{}, err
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
	headerValues, bodyTypes, err := validateHeaderValues(base, requestDoc.HeaderValues.Accepts, requestDoc.HeaderValues.ContentTypes)
	if err != nil {
		return HTTPPolicy{}, err
	}

	policy := HTTPPolicy{
		Clients:          clients,
		TransportHeaders: requestDoc.Transport,
		HeaderValues:     headerValues,
		BodyTypes:        bodyTypes,
		ErrorSuccessCode: 0,
		Pagination: PaginationPolicy{
			Style:       "offset",
			PageSuffix:  "Page",
			Fields:      []string{"items", "offset", "limit", "has_more"},
			EmptyStatus: 204,
		},
		Headers: HeaderPolicy{
			Transport: requestDoc.Transport,
			Forbidden: requestDoc.Forbidden,
		},
		Middleware: MiddlewarePolicy{
			Chain: chainNames(middlewareDoc.Chain),
		},
	}
	for _, raw := range requestDoc.Headers {
		policy.Headers.Request = append(policy.Headers.Request, HeaderDef{Name: raw.Name, Source: raw.Source, CORS: raw.CORS, Description: raw.Description})
	}
	for _, raw := range responseDoc.Headers {
		policy.Headers.Response = append(policy.Headers.Response, HeaderDef{Name: raw.Name, Source: raw.Source, CORS: raw.CORS, Description: raw.Description})
	}

	// 错误码映射
	policy.ErrorCodes = ErrorCodePolicy{
		CodeMappingRules: CodeMappingRules{
			Ranges:   map[string]BizRange{},
			Codes:    map[string][]ModuleCode{},
			Reserved: map[string][]ReservedCode{},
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
		if status >= 400 && strings.TrimSpace(rule.OpenAPIComponents) == "" {
			return HTTPPolicy{}, fmt.Errorf("%s: status_mapping_rules.%s requires openapi_components", filepath.Join(base, "response.yaml"), rawStatus)
		}
		policy.ErrorCodes.StatusMappingRules[status] = StatusMappingRule{When: rule.When, OpenAPIComponents: rule.OpenAPIComponents}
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
			if interval.Min <= 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.ranges.min must be greater than success code %d", filepath.Join(base, "response.yaml"), module, 0)
			}
			policy.ErrorCodes.CodeMappingRules.Ranges[module] = BizRange{Min: interval.Min, Max: interval.Max}
			allRanges = append(allRanges, codeRange{domain: module, min: interval.Min, max: interval.Max})
			policy.ErrorCodes.CodeMappingRules.Codes[module] = []ModuleCode{}
			policy.ErrorCodes.CodeMappingRules.Reserved[module] = []ReservedCode{}
			seenReserved := map[int]bool{}
			for _, item := range rules.Reserved {
				if strings.TrimSpace(item.Description) == "" {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.reserved code %d requires description", filepath.Join(base, "response.yaml"), module, item.Code)
				}
				if item.Code < interval.Min || item.Code > interval.Max {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.reserved code %d is outside range [%d,%d]", filepath.Join(base, "response.yaml"), module, item.Code, interval.Min, interval.Max)
				}
				if seenReserved[item.Code] {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.reserved code %d is duplicated", filepath.Join(base, "response.yaml"), module, item.Code)
				}
				seenReserved[item.Code] = true
				policy.ErrorCodes.CodeMappingRules.Reserved[module] = append(policy.ErrorCodes.CodeMappingRules.Reserved[module], ReservedCode{Code: item.Code, Description: item.Description})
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
			for _, item := range rules.Reserved {
				if moduleHasCode(policy.ErrorCodes.CodeMappingRules.Codes[module], item.Code) {
					return HTTPPolicy{}, fmt.Errorf("%s: code_mapping_rules.%s.reserved code %d collides with an active code", filepath.Join(base, "response.yaml"), module, item.Code)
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
				return HTTPPolicy{}, fmt.Errorf("%s: codes key %q must be platform.errors.<module>.errors.<CODE>", filepath.Join(base, "response.yaml"), id)
			}
			if item.Code <= 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: codes.%s code %d must be greater than success code %d", filepath.Join(base, "response.yaml"), id, item.Code, 0)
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
		if !errorCodeIDRe.MatchString(policy.ErrorCodes.WireMappingFallback) || !strings.HasPrefix(policy.ErrorCodes.WireMappingFallback, "platform.errors.base.errors.COMMON_") {
			return HTTPPolicy{}, fmt.Errorf("%s: wire_mapping_fallback must be platform.errors.base.errors.COMMON_<CODE>", filepath.Join(base, "response.yaml"))
		}
		seenInternal := map[string]string{}
		for wireID, targets := range responseDoc.WireMappings {
			if !errorCodeIDRe.MatchString(wireID) {
				return HTTPPolicy{}, fmt.Errorf("%s: wire_mappings key %q must be platform.errors.<module>.errors.<CODE>", filepath.Join(base, "response.yaml"), wireID)
			}
			if len(targets) == 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: wire_mappings.%s must not be empty", filepath.Join(base, "response.yaml"), wireID)
			}
			for _, target := range targets {
				if !errorCodeIDRe.MatchString(target) {
					return HTTPPolicy{}, fmt.Errorf("%s: wire_mappings.%s contains invalid backend error %q", filepath.Join(base, "response.yaml"), wireID, target)
				}
				if prev, ok := seenInternal[target]; ok {
					return HTTPPolicy{}, fmt.Errorf("%s: backend error %s is mapped to both %s and %s", filepath.Join(base, "response.yaml"), target, prev, wireID)
				}
				seenInternal[target] = wireID
			}
			policy.ErrorCodes.WireMappings[wireID] = append([]string{}, targets...)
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

// ResponseName 返回状态对应的 OpenAPI 响应组件名。
func (p HTTPPolicy) ResponseName(status int) (string, bool) {
	rule, ok := p.ErrorCodes.StatusMappingRules[status]
	if !ok || rule.OpenAPIComponents == "" {
		return "", false
	}
	return rule.OpenAPIComponents, true
}

// ResponseNames 返回全部状态的 OpenAPI 响应组件名映射。
func (p HTTPPolicy) ResponseNames() map[int]string {
	out := make(map[int]string, len(p.ErrorCodes.StatusMappingRules))
	for status, rule := range p.ErrorCodes.StatusMappingRules {
		if rule.OpenAPIComponents != "" {
			out[status] = rule.OpenAPIComponents
		}
	}
	return out
}

// errorModule 从 platform.errors.<module>.errors.<CODE> 取模块段。
func errorModule(id string) string {
	parts := strings.Split(id, ".")
	if len(parts) != 5 || parts[0] != "platform" || parts[1] != "errors" || parts[3] != "errors" {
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

func validateHeaderValues(base string, accepts []struct {
	Value                string   `yaml:"value"`
	ResponseContentTypes []string `yaml:"response_content_types"`
}, contentTypes []struct {
	Value string `yaml:"value"`
	Kind  string `yaml:"kind"`
}) (HeaderValues, map[string]string, error) {
	if len(accepts) == 0 {
		return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts must not be empty", filepath.Join(base, "request.yaml"))
	}
	if len(contentTypes) == 0 {
		return HeaderValues{}, nil, fmt.Errorf("%s: header_values.content-types must not be empty", filepath.Join(base, "request.yaml"))
	}
	kindRe := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	values := HeaderValues{
		AcceptResponseContentTypes: map[string][]string{},
		ContentTypeKinds:           map[string]string{},
	}
	bodyTypes := map[string]string{}
	kindSource := map[string]string{}
	for _, item := range contentTypes {
		value := item.Value
		if !mediaTypeRe.MatchString(value) {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.content-types value %q must be a media type", filepath.Join(base, "request.yaml"), value)
		}
		if !kindRe.MatchString(item.Kind) {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.content-types kind %q must be snake_case", filepath.Join(base, "request.yaml"), item.Kind)
		}
		key := strings.ToLower(value)
		if _, ok := values.ContentTypeKinds[key]; ok {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.content-types duplicate value %q", filepath.Join(base, "request.yaml"), value)
		}
		if prev, ok := kindSource[item.Kind]; ok && strings.ToLower(prev) != key {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.content-types kind %s maps to both %s and %s", filepath.Join(base, "request.yaml"), item.Kind, prev, value)
		}
		kindSource[item.Kind] = value
		values.ContentTypes = append(values.ContentTypes, value)
		values.ContentTypeKinds[key] = item.Kind
		bodyTypes[item.Kind] = value
	}
	seenAccept := map[string]bool{}
	for _, item := range accepts {
		value := item.Value
		if !mediaTypeRe.MatchString(value) {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts value %q must be a media type", filepath.Join(base, "request.yaml"), value)
		}
		key := strings.ToLower(value)
		if seenAccept[key] {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts duplicate value %q", filepath.Join(base, "request.yaml"), value)
		}
		seenAccept[key] = true
		if _, ok := values.ContentTypeKinds[key]; !ok {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts value %q is not declared in content-types", filepath.Join(base, "request.yaml"), value)
		}
		if len(item.ResponseContentTypes) == 0 {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts.%s requires response_content_types", filepath.Join(base, "request.yaml"), value)
		}
		seenResponse := map[string]bool{}
		for _, responseType := range item.ResponseContentTypes {
			if !mediaTypeRe.MatchString(responseType) {
				return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts.%s response_content_types value %q must be a media type", filepath.Join(base, "request.yaml"), value, responseType)
			}
			rkey := strings.ToLower(responseType)
			if seenResponse[rkey] {
				return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts.%s duplicate response_content_types %q", filepath.Join(base, "request.yaml"), value, responseType)
			}
			seenResponse[rkey] = true
			if _, ok := values.ContentTypeKinds[rkey]; !ok {
				return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts.%s response_content_types %q is not declared in content-types", filepath.Join(base, "request.yaml"), value, responseType)
			}
		}
		if !seenResponse[key] {
			return HeaderValues{}, nil, fmt.Errorf("%s: header_values.accepts.%s value must be included in its response_content_types", filepath.Join(base, "request.yaml"), value)
		}
		values.Accepts = append(values.Accepts, value)
		values.AcceptResponseContentTypes[key] = append([]string{}, item.ResponseContentTypes...)
	}
	return values, bodyTypes, nil
}

func containsString(values map[string]string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

func chainNames(items []struct {
	Name string `yaml:"name"`
}) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Name)
	}
	return out
}
