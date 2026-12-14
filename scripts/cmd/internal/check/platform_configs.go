// platform_configs.go 校验 platform.configs：参数唯一性、used_by 单向引用、
// 敏感参数与密钥清单对齐、值域、跨参数关系与环境消费。
package check

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type configParam struct {
	Domain    string
	Group     string
	Name      string
	Path      string
	ID        string
	Kind      string
	Env       string
	Status    string
	Sensitive bool
	Persist   string
	AppliesTo []string
	Default   any
	Values    []any
	Min       *float64
	Max       *float64
	Pattern   string
}

var configDurationRe = regexp.MustCompile(`^[1-9][0-9]*(ns|us|µs|ms|s|m|h|d)$`)

// parseConfigDuration 解析配置时长（ns/us/µs/ms/s/m/h/d），返回纳秒。
func parseConfigDuration(raw any) (int64, bool) {
	value, _ := raw.(string)
	if !configDurationRe.MatchString(value) {
		return 0, false
	}
	i := 0
	for i < len(value) && value[i] >= '0' && value[i] <= '9' {
		i++
	}
	number, err := strconv.ParseInt(value[:i], 10, 64)
	if err != nil || number <= 0 {
		return 0, false
	}
	unit := value[i:]
	multiplier := map[string]int64{
		"ns": 1, "us": 1e3, "µs": 1e3, "ms": 1e6,
		"s": 1e9, "m": 60 * 1e9, "h": 3600 * 1e9, "d": 86400 * 1e9,
	}[unit]
	if multiplier == 0 {
		return 0, false
	}
	return number * multiplier, true
}

func newConfigParam(domain, group string, m map[string]any) configParam {
	p := configParam{Domain: domain, Group: group}
	p.Name, _ = m["name"].(string)
	p.Kind, _ = m["kind"].(string)
	p.Env, _ = m["env"].(string)
	p.Status, _ = m["status"].(string)
	p.Persist, _ = m["persist"].(string)
	p.Sensitive, _ = m["sensitive"].(bool)
	p.Default = m["default"]
	p.Pattern, _ = m["pattern"].(string)
	for _, raw := range asList(m["used_by"]) {
		if ref, _ := raw.(string); ref != "" {
			p.AppliesTo = append(p.AppliesTo, ref)
		}
	}
	p.Values = asList(m["values"])
	if min, ok := toFloat(m["min"]); ok {
		p.Min = &min
	}
	if max, ok := toFloat(m["max"]); ok {
		p.Max = &max
	}
	if p.Name != "" {
		p.Path = domain + "." + group + "." + p.Name
		p.ID = "platform.configs." + p.Path
	}
	return p
}

// eachConfigParam 按排序后的域名/组名遍历参数，保证错误输出稳定。
func eachConfigParam(doc map[string]any, fn func(configParam)) {
	for _, domain := range []string{"backend", "frontend"} {
		groups, _ := asMap(doc[domain])
		names := make([]string, 0, len(groups))
		for group := range groups {
			names = append(names, group)
		}
		sort.Strings(names)
		for _, group := range names {
			for _, raw := range asList(groups[group]) {
				m, _ := asMap(raw)
				if m == nil {
					continue
				}
				fn(newConfigParam(domain, group, m))
			}
		}
	}
}

// platformConfigParams 返回参数全路径索引；校验由 checkPlatformConfigs 统一执行。
func (c *Checker) platformConfigParams() map[string]configParam {
	if c.configParamsLoaded {
		return c.configParams
	}
	c.configParamsLoaded = true
	c.configParams = map[string]configParam{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/configs.yaml"))
	if err != nil {
		return c.configParams
	}
	eachConfigParam(doc, func(p configParam) {
		if p.Path != "" {
			c.configParams[p.Path] = p
		}
	})
	return c.configParams
}

// configParamByPath 按 backend.group.name 取参数。
func (c *Checker) configParamByPath(path string) (configParam, bool) {
	p, ok := c.platformConfigParams()[path]
	return p, ok
}

// secretEnvStatuses 返回 platform.runtime.secrets 的 env → status。
func (c *Checker) secretEnvStatuses() map[string]string {
	out := map[string]string{}
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/runtime/secrets.yaml"))
	if err != nil {
		return out
	}
	for _, raw := range asList(doc["secrets"]) {
		item, _ := asMap(raw)
		env, _ := item["env"].(string)
		if env != "" {
			out[env], _ = item["status"].(string)
		}
	}
	return out
}

func (c *Checker) checkPlatformConfigs(rel string, doc map[string]any) {
	ids := c.contractIDs()
	secrets := c.secretEnvStatuses()
	params := map[string]configParam{}
	seenPath := map[string]bool{}
	seenEnv := map[string]bool{}

	eachConfigParam(doc, func(p configParam) {
		if p.Path == "" {
			return
		}
		if seenPath[p.Path] {
			c.rulef("config-unique", "%s: duplicate config param %s", rel, p.Path)
		}
		seenPath[p.Path] = true
		params[p.Path] = p
		paramRel := fmt.Sprintf("%s.%s", rel, p.Path)

		if p.Env != "" {
			if seenEnv[p.Env] {
				c.rulef("config-unique", "%s: env %s is used by more than one config param", rel, p.Env)
			}
			seenEnv[p.Env] = true
		}

		if len(ids) > 0 {
			for _, ref := range p.AppliesTo {
				if !ids[ref] {
					c.rulef("config-used-by", "%s: used_by %s is not a registered contract", paramRel, ref)
				}
			}
		}

		c.checkConfigParamValue(paramRel, p)
		c.checkConfigParamSecret(paramRel, p, secrets)
	})

	c.checkConfigCross(rel, params)
	c.checkConfigEnvConsumers(rel, doc)
	c.checkConfigEnvEnums(rel, params)
}

func (c *Checker) checkConfigParamValue(where string, p configParam) {
	switch p.Kind {
	case "string", "integer", "number", "boolean", "duration", "bytes", "list":
	default:
		c.rulef("config-value", "%s: unknown kind %q", where, p.Kind)
		return
	}
	if p.Kind == "list" && len(p.Values) > 0 {
		c.rulef("config-value", "%s: values is not allowed for kind list", where)
	}
	if p.Pattern != "" {
		if p.Kind != "string" {
			c.rulef("config-value", "%s: pattern is only allowed for kind string", where)
		}
		if _, err := regexp.Compile(p.Pattern); err != nil {
			c.rulef("config-value", "%s: pattern does not compile: %v", where, err)
		} else if !strings.HasPrefix(p.Pattern, "^") || !strings.HasSuffix(p.Pattern, "$") {
			c.rulef("config-value", "%s: pattern must be anchored with ^...$", where)
		}
	}
	if p.Min != nil || p.Max != nil {
		switch p.Kind {
		case "integer", "number", "bytes":
		default:
			c.rulef("config-value", "%s: min/max are only allowed for integer/number/bytes", where)
		}
	}
	if p.Min != nil && p.Max != nil && *p.Min > *p.Max {
		c.rulef("config-value", "%s: min %v must not exceed max %v", where, *p.Min, *p.Max)
	}

	checkOne := func(field string, value any) {
		switch p.Kind {
		case "string":
			s, ok := value.(string)
			if !ok {
				c.rulef("config-value", "%s: %s must be a string", where, field)
				return
			}
			if p.Pattern != "" && !match(p.Pattern, s) {
				c.rulef("config-value", "%s: %s %q does not match pattern %s", where, field, s, p.Pattern)
			}
		case "integer":
			n, ok := toInt(value)
			if !ok {
				c.rulef("config-value", "%s: %s must be an integer", where, field)
				return
			}
			if p.Min != nil && float64(n) < *p.Min {
				c.rulef("config-value", "%s: %s %d is below min %v", where, field, n, *p.Min)
			}
			if p.Max != nil && float64(n) > *p.Max {
				c.rulef("config-value", "%s: %s %d is above max %v", where, field, n, *p.Max)
			}
		case "bytes":
			n, ok := toInt(value)
			if !ok || n <= 0 {
				c.rulef("config-value", "%s: %s must be a positive integer", where, field)
				return
			}
			if p.Min != nil && float64(n) < *p.Min {
				c.rulef("config-value", "%s: %s %d is below min %v", where, field, n, *p.Min)
			}
			if p.Max != nil && float64(n) > *p.Max {
				c.rulef("config-value", "%s: %s %d is above max %v", where, field, n, *p.Max)
			}
		case "number":
			n, ok := toFloat(value)
			if !ok {
				c.rulef("config-value", "%s: %s must be a number", where, field)
				return
			}
			if p.Min != nil && n < *p.Min {
				c.rulef("config-value", "%s: %s %v is below min %v", where, field, n, *p.Min)
			}
			if p.Max != nil && n > *p.Max {
				c.rulef("config-value", "%s: %s %v is above max %v", where, field, n, *p.Max)
			}
		case "boolean":
			if _, ok := value.(bool); !ok {
				c.rulef("config-value", "%s: %s must be a boolean", where, field)
			}
		case "duration":
			if _, ok := parseConfigDuration(value); !ok {
				c.rulef("config-value", "%s: %s must be a positive duration (ns/us/µs/ms/s/m/h/d)", where, field)
			}
		case "list":
			if _, ok := asList2(value); !ok {
				c.rulef("config-value", "%s: %s must be a list", where, field)
			}
		}
	}

	if p.Default != nil {
		checkOne("default", p.Default)
	}
	seenValues := map[string]bool{}
	for i, value := range p.Values {
		checkOne(fmt.Sprintf("values[%d]", i), value)
		key := fmt.Sprint(value)
		if seenValues[key] {
			c.rulef("config-value", "%s: duplicate values[%d] %v", where, i, value)
		}
		seenValues[key] = true
	}
	if p.Default != nil && len(p.Values) > 0 && p.Kind != "list" && !inList(p.Values, fmt.Sprint(p.Default)) {
		c.rulef("config-value", "%s: default %v is not in values", where, p.Default)
	}
}

func (c *Checker) checkConfigParamSecret(where string, p configParam, secrets map[string]string) {
	if !p.Sensitive {
		if p.Persist != "committed" {
			c.rulef("config-secret", "%s: non-sensitive param must use persist committed, got %q", where, p.Persist)
		}
		return
	}
	if p.Env == "" {
		c.rulef("config-secret", "%s: sensitive param must declare env", where)
	}
	if p.Default != nil {
		c.rulef("config-secret", "%s: sensitive param must not declare default", where)
	}
	if p.Persist == "committed" || p.Persist == "" {
		c.rulef("config-secret", "%s: sensitive param must use persist gitignored or encrypted", where)
	}
	if p.Env != "" {
		if _, ok := secrets[p.Env]; !ok {
			c.rulef("config-secret", "%s: sensitive env %s is not registered in platform.runtime.secrets", where, p.Env)
		}
	}
}

// checkConfigCross 校验跨参数关系；参数缺失时同样报错，避免关系被静默跳过。
func (c *Checker) checkConfigCross(rel string, params map[string]configParam) {
	requireOrder := func(lessPath, greaterPath string) {
		less, lessOK := params[lessPath]
		greater, greaterOK := params[greaterPath]
		if !lessOK || !greaterOK {
			c.rulef("config-cross", "%s: %s and %s must both exist", rel, lessPath, greaterPath)
			return
		}
		lessN, lessParsed := parseConfigDuration(less.Default)
		greaterN, greaterParsed := parseConfigDuration(greater.Default)
		if lessParsed && greaterParsed && lessN >= greaterN {
			c.rulef("config-cross", "%s: %s must be shorter than %s", rel, lessPath, greaterPath)
		}
	}
	requireOrder("backend.security.auth.access_ttl", "backend.security.auth.refresh_ttl")
	requireOrder("backend.security.session.idle_timeout", "backend.security.session.absolute_timeout")
}

func (c *Checker) checkConfigEnvConsumers(rel string, doc map[string]any) {
	if !c.appTreeExists() {
		return
	}
	b, err := os.ReadFile(filepath.Join(c.root, "apps/api/internal/platform/config/config.go"))
	if err != nil {
		return
	}
	read := map[string]bool{}
	re := regexp.MustCompile(`(?:getenv|os\.Getenv)\("([A-Z][A-Z0-9_]*)"`)
	for _, match := range re.FindAllStringSubmatch(string(b), -1) {
		read[match[1]] = true
	}
	eachConfigParam(doc, func(p configParam) {
		if p.Domain != "backend" || p.Env == "" {
			return
		}
		switch p.Status {
		case "active":
			if !read[p.Env] {
				c.rulef("config-env-consumers", "%s: active env %s is not read by config.go", rel, p.Env)
			}
		case "planned":
			if read[p.Env] {
				c.rulef("config-env-consumers", "%s: planned env %s is already read by config.go", rel, p.Env)
			}
		}
	})
}

func (c *Checker) checkConfigEnvEnums(rel string, params map[string]configParam) {
	appEnv, appOK := params["backend.runtime.app_env"]
	if !appOK {
		c.rulef("config-env-enums", "%s: backend.runtime.app_env is required", rel)
	} else if appEnv.Status != "active" {
		c.rulef("config-env-enums", "%s: backend.runtime.app_env must be active", rel)
	}
	if _, ok := params["backend.runtime.http_addr"]; !ok {
		c.rulef("config-env-enums", "%s: backend.runtime.http_addr is required", rel)
	} else if params["backend.runtime.http_addr"].Status != "active" {
		c.rulef("config-env-enums", "%s: backend.runtime.http_addr must be active", rel)
	}
	logLevel, logOK := params["backend.runtime.log_level"]
	if !logOK {
		c.rulef("config-env-enums", "%s: backend.runtime.log_level is required", rel)
	}

	envs := map[string]bool{}
	if env, err := loadYAML(filepath.Join(c.root, "contracts/platform/runtime/environments.yaml")); err == nil {
		for _, raw := range asList(env["environments"]) {
			item, _ := asMap(raw)
			if name, _ := item["name"].(string); name != "" {
				envs[name] = true
			}
		}
	}
	if appOK && len(envs) > 0 {
		c.compareConfigValues(rel, "app_env", "platform.environments", appEnv.Values, envs)
	}

	levels := map[string]bool{}
	if lf, err := loadYAML(filepath.Join(c.root, "contracts/platform/observability/log_fields.yaml")); err == nil {
		for _, raw := range asList(lf["required"]) {
			item, _ := asMap(raw)
			if name, _ := item["name"].(string); name == "level" {
				for _, rawLevel := range asList(item["enum"]) {
					if level, _ := rawLevel.(string); level != "" {
						levels[level] = true
					}
				}
			}
		}
	}
	if logOK && len(levels) > 0 {
		c.compareConfigValues(rel, "log_level", "platform.observability.log_fields level", logLevel.Values, levels)
	}
}

// compareConfigValues 校验配置参数的值域与来源集合完全一致。
func (c *Checker) compareConfigValues(rel, param, source string, values []any, want map[string]bool) {
	got := map[string]bool{}
	for _, raw := range values {
		s, _ := raw.(string)
		if s == "" {
			continue
		}
		got[s] = true
		if !want[s] {
			c.rulef("config-env-enums", "%s: %s value %s is not declared in %s", rel, param, s, source)
		}
	}
	for name := range want {
		if !got[name] {
			c.rulef("config-env-enums", "%s: %s is missing %s", rel, param, name)
		}
	}
}
