// policy.go 是 platform/protocol/http_conventions.yaml 的唯一加载点，避免 checker 与生成器各自解析。
package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var errorCodeIDRe = regexp.MustCompile(`^platform\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Z0-9_]*$`)

// WireErrorCode 是错误 code 到 HTTP 业务码与状态的映射。
type WireErrorCode struct {
	BizCode int
	Status  int
}

// ErrorCodePolicy 是 platform.http_conventions.error_codes 的解析结果。
type ErrorCodePolicy struct {
	Ranges           map[string][][2]int
	MappingRules     map[int]string
	Codes            map[string]WireErrorCode
	InternalFallback string
	// InternalMappings 是平台级 internal → wire 转换：wire 错误 ID → 映射到它的 internal 错误 ID。
	InternalMappings map[string][]string
}

// HTTPPolicy 是平台 HTTP 基线：client、按条件注入的错误状态与平台组件。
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
	ErrorCodes       ErrorCodePolicy
	HasErrorCodes    bool
}

// LoadHTTPPolicy 读取 contracts/platform/protocol/http_conventions.yaml；client 注册表在平台存在 contracts/platform/registry.yaml 时以其为准。
func LoadHTTPPolicy(root string) (HTTPPolicy, error) {
	path := filepath.Join(root, "contracts/platform/protocol/http_conventions.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		return HTTPPolicy{}, err
	}
	var doc struct {
		Clients  []string `yaml:"clients"`
		Envelope struct {
			SuccessCode int `yaml:"success_code"`
		} `yaml:"envelope"`
		ErrorResponses struct {
			Always     []int `yaml:"always"`
			Secured    []int `yaml:"secured"`
			Body       []int `yaml:"body"`
			Deprecated []int `yaml:"deprecated"`
		} `yaml:"error_responses"`
		StatusCodes struct {
			Success     []int `yaml:"success"`
			ClientError []int `yaml:"client_error"`
			ServerError []int `yaml:"server_error"`
		} `yaml:"status_codes"`
		ErrorCodes *struct {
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
		} `yaml:"error_codes"`
		TransportHeaders []string       `yaml:"transport_headers"`
		BodyTypes        map[string]any `yaml:"body_types"`
		Components       map[string]any `yaml:"components"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return HTTPPolicy{}, fmt.Errorf("%s: %w", path, err)
	}
	if clients, err := loadPlatformClients(root); err != nil {
		return HTTPPolicy{}, err
	} else if clients != nil {
		doc.Clients = clients
	}
	seen := map[string]bool{}
	for _, name := range doc.TransportHeaders {
		if !validHeaderToken(name) {
			return HTTPPolicy{}, fmt.Errorf("%s: transport_headers contains invalid header token %q", path, name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return HTTPPolicy{}, fmt.Errorf("%s: transport_headers contains duplicate header %q", path, name)
		}
		seen[key] = true
	}
	bodyTypes := map[string]string{}
	mediaOwners := map[string]string{}
	for kind, raw := range doc.BodyTypes {
		value, ok := raw.(string)
		if !ok {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s must be a string", path, kind)
		}
		if kind == "note" {
			continue
		}
		if kind == "" || strings.TrimSpace(value) == "" {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s must be non-empty", path, kind)
		}
		if owner, exists := mediaOwners[value]; exists {
			return HTTPPolicy{}, fmt.Errorf("%s: body_types.%s and body_types.%s share media type %s", path, owner, kind, value)
		}
		mediaOwners[value] = kind
		bodyTypes[kind] = value
	}
	policy := HTTPPolicy{
		Clients:          doc.Clients,
		Always:           doc.ErrorResponses.Always,
		Secured:          doc.ErrorResponses.Secured,
		Body:             doc.ErrorResponses.Body,
		Deprecated:       doc.ErrorResponses.Deprecated,
		SuccessCodes:     doc.StatusCodes.Success,
		ClientErrorCodes: doc.StatusCodes.ClientError,
		ServerErrorCodes: doc.StatusCodes.ServerError,
		TransportHeaders: doc.TransportHeaders,
		BodyTypes:        bodyTypes,
		Components:       doc.Components,
		ErrorSuccessCode: doc.Envelope.SuccessCode,
	}
	if doc.ErrorCodes != nil {
		policy.HasErrorCodes = true
		policy.ErrorCodes = ErrorCodePolicy{
			Ranges:           map[string][][2]int{},
			MappingRules:     map[int]string{},
			Codes:            map[string]WireErrorCode{},
			InternalFallback: doc.ErrorCodes.InternalFallback,
			InternalMappings: map[string][]string{},
		}
		for domain, raw := range doc.ErrorCodes.Ranges {
			if len(raw) == 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.ranges.%s must declare at least one interval", path, domain)
			}
			for _, interval := range raw {
				if interval.Min <= doc.Envelope.SuccessCode || interval.Max < interval.Min {
					return HTTPPolicy{}, fmt.Errorf("%s: error_codes.ranges.%s must be increasing intervals above success code %d", path, domain, doc.Envelope.SuccessCode)
				}
				policy.ErrorCodes.Ranges[domain] = append(policy.ErrorCodes.Ranges[domain], [2]int{interval.Min, interval.Max})
			}
		}
		for _, rule := range doc.ErrorCodes.MappingRules {
			if rule.Status < 100 || rule.Status > 599 {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.mapping_rules status %d must be 100-599", path, rule.Status)
			}
			if strings.TrimSpace(rule.When) == "" {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.mapping_rules status %d requires when", path, rule.Status)
			}
			if _, exists := policy.ErrorCodes.MappingRules[rule.Status]; exists {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.mapping_rules duplicate status %d", path, rule.Status)
			}
			policy.ErrorCodes.MappingRules[rule.Status] = rule.When
		}
		seenBiz := map[int]string{}
		for id, item := range doc.ErrorCodes.Codes {
			if !errorCodeIDRe.MatchString(id) {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.codes key %q must be platform.errors.<CODE>", path, id)
			}
			if item.BizCode <= doc.Envelope.SuccessCode {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.codes.%s biz_code %d must be greater than success code %d", path, id, item.BizCode, doc.Envelope.SuccessCode)
			}
			if _, exists := policy.ErrorCodes.MappingRules[item.Status]; !exists {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.codes.%s status %d is not in mapping_rules", path, id, item.Status)
			}
			if prev, exists := seenBiz[item.BizCode]; exists {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.codes.%s duplicates biz_code %d of %s", path, id, item.BizCode, prev)
			}
			seenBiz[item.BizCode] = id
			policy.ErrorCodes.Codes[id] = WireErrorCode{BizCode: item.BizCode, Status: item.Status}
		}
		if !errorCodeIDRe.MatchString(policy.ErrorCodes.InternalFallback) || !strings.HasPrefix(policy.ErrorCodes.InternalFallback, "platform.errors.base.COMMON_") {
			return HTTPPolicy{}, fmt.Errorf("%s: error_codes.internal_fallback must be platform.errors.base.COMMON_<CODE>", path)
		}
		seenInternal := map[string]string{}
		for wire, internal := range doc.ErrorCodes.InternalMappings {
			if !errorCodeIDRe.MatchString(wire) {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.internal_mappings key %q must be platform.errors.<module>.<CODE>", path, wire)
			}
			if len(internal) == 0 {
				return HTTPPolicy{}, fmt.Errorf("%s: error_codes.internal_mappings.%s must not be empty", path, wire)
			}
			for _, target := range internal {
				if !errorCodeIDRe.MatchString(target) {
					return HTTPPolicy{}, fmt.Errorf("%s: error_codes.internal_mappings.%s contains invalid internal error %q", path, wire, target)
				}
				if prev, ok := seenInternal[target]; ok {
					return HTTPPolicy{}, fmt.Errorf("%s: internal error %s is mapped to both %s and %s", path, target, prev, wire)
				}
				seenInternal[target] = wire
			}
			policy.ErrorCodes.InternalMappings[wire] = append([]string{}, internal...)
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

// loadPlatformClients 读取 contracts/platform/registry.yaml 中全部 client 名；
// 文件缺失时返回 nil，兼容旧测试夹具直接读取 http_conventions.clients。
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
