// plug_configs.go 校验 plug.configs：参数唯一性、applies_to 形状、
// 敏感等级与值域、跨参数关系、环境枚举、env 单一配置源与 remote 配置中心元数据。
package check

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type configParam struct {
	Domain       string
	Group        string
	Name         string
	Path         string
	ID           string
	Kind         string
	Env          string
	Persist      string
	AppliesTo    []string
	Default      any
	Values       []any
	Min          *float64
	Max          *float64
	Pattern      string
	Provider     string
	Key          string
	Format       string
	Reload       string
	PollInterval string
	Required     *bool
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
	p.Name, _ = m["id"].(string)
	p.Kind, _ = m["kind"].(string)
	p.Env, _ = m["env"].(string)
	p.Persist, _ = m["persist"].(string)
	p.Provider, _ = m["provider"].(string)
	p.Key, _ = m["key"].(string)
	p.Format, _ = m["format"].(string)
	p.Reload, _ = m["reload"].(string)
	p.PollInterval, _ = m["poll_interval"].(string)
	if required, ok := m["required"].(bool); ok {
		p.Required = &required
	}
	p.Default = m["default"]
	p.Pattern, _ = m["pattern"].(string)
	for _, raw := range asList(m["applies_to"]) {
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
		p.ID = "plug.configs." + p.Path
	}
	return p
}

// eachConfigParam 按排序后的域名/组名遍历参数，保证错误输出稳定。
func eachConfigParam(doc map[string]any, fn func(configParam)) {
	for _, domain := range []string{"backend", "frontend", "remote"} {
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

// plugConfigParams 返回参数全路径索引；校验由 checkPlugConfigs 统一执行。
func (c *Checker) plugConfigParams() map[string]configParam {
	if c.configParamsLoaded {
		return c.configParams
	}
	c.configParamsLoaded = true
	c.configParams = map[string]configParam{}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/plug/configs.yaml"))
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

// configParamByPath 按 backend.group.id 取参数。
func (c *Checker) configParamByPath(path string) (configParam, bool) {
	p, ok := c.plugConfigParams()[path]
	return p, ok
}

func (c *Checker) checkPlugConfigs(rel string, doc map[string]any) {
	params := map[string]configParam{}
	seenEnv := map[string]bool{}

	eachConfigParam(doc, func(p configParam) {
		if p.Path == "" {
			return
		}
		// 同一组内的重复 id（同全路径）由 configs 的 schema.unique_key 报错，这里只建索引。
		params[p.Path] = p
		paramRel := fmt.Sprintf("%s.%s", rel, p.Path)

		if p.Env != "" {
			if seenEnv[p.Env] {
				c.rulef("config-unique", "%s: env %s is used by more than one config param", rel, p.Env)
			}
			seenEnv[p.Env] = true
		}

		c.checkConfigParamValue(paramRel, p)
		c.checkConfigParamSecret(paramRel, p)
		if p.Group == "protocols.http.cors" && (p.Name == "allowed_headers" || p.Name == "exposed_headers") {
			c.rulef("http-headers", "%s: CORS %s must be derived from headers[].cors, not configured separately", paramRel, p.Name)
		}
	})

	c.checkConfigCross(rel, params)
	c.checkConfigEnvEnums(rel, params)
	c.checkConfigSingleSource(rel, params)
	c.checkConfigRemote(rel, params)
	c.checkConfigRefs(params)
}

// checkConfigSingleSource 校验 plug.env.backend/frontend[] 中声明的环境配置字段
// 没有在 plug.configs 中重复登记为同名参数。
func (c *Checker) checkConfigSingleSource(rel string, params map[string]configParam) {
	env, err := c.loadYAML(filepath.Join(c.root, "contracts/plug/env.yaml"))
	if err != nil {
		return
	}
	for _, domain := range []string{"backend", "frontend"} {
		envFields := map[string]bool{}
		for _, raw := range asList(env[domain]) {
			item, _ := asMap(raw)
			for key := range item {
				if key == "id" || key == "description" {
					continue
				}
				envFields[key] = true
			}
		}
		if len(envFields) == 0 {
			continue
		}
		byName := map[string][]string{}
		for path, p := range params {
			if p.Domain != domain {
				continue
			}
			byName[p.Name] = append(byName[p.Name], path)
		}
		for _, name := range sortedKeys(envFields) {
			for _, path := range byName[name] {
				c.rulef("config-single-source", "%s: config param %s duplicates plug.env.%s field %s", rel, path, domain, name)
			}
		}
	}
}

var configPathRefRe = regexp.MustCompile(`plug\.configs\.(?:backend|frontend|remote)(?:\.[a-z0-9_]+)+`)

// checkConfigRefs 校验契约文本中出现的 plug.configs.* 路径命中已声明参数或分组前缀。
func (c *Checker) checkConfigRefs(params map[string]configParam) {
	if len(params) == 0 {
		return
	}
	contractsRoot := filepath.Join(c.root, "contracts")
	_ = filepath.WalkDir(contractsRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		relPath, err := filepath.Rel(c.root, path)
		if err != nil {
			return nil
		}
		relPath = filepath.ToSlash(relPath)
		if !strings.HasSuffix(relPath, ".yaml") || strings.HasPrefix(relPath, "contracts/_meta/") || relPath == "contracts/plug/configs.yaml" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, ref := range configPathRefRe.FindAllString(string(b), -1) {
			paramPath := strings.TrimPrefix(strings.TrimSuffix(ref, "."), "plug.configs.")
			if _, ok := params[paramPath]; ok {
				continue
			}
			known := false
			for p := range params {
				if strings.HasPrefix(p, paramPath+".") {
					known = true
					break
				}
			}
			if !known {
				c.rulef("config-refs", "%s: references unknown config param %s", relPath, ref)
			}
		}
		return nil
	})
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

func (c *Checker) checkConfigParamSecret(where string, p configParam) {
	switch p.Persist {
	case "public":
		return
	case "sensitive", "encrypted":
	default:
		c.rulef("config-secret", "%s: unknown persist %q", where, p.Persist)
		return
	}
	if p.Env == "" {
		c.rulef("config-secret", "%s: %s param must declare env", where, p.Persist)
	}
	if p.Default != nil {
		c.rulef("config-secret", "%s: %s param must not declare default", where, p.Persist)
	}
}

var (
	configRemoteProviders = map[string]bool{"etcd": true, "consul": true, "nacos": true, "apollo": true}
	configRemoteFormats   = map[string]bool{"string": true, "json": true, "yaml": true, "toml": true}
	configRemoteReloads   = map[string]bool{"watch": true, "poll": true, "none": true}
)

// checkConfigRemote 校验 remote 参数的远程配置中心元数据，
// 并与 plug.env.backend[].remote 中的环境连接声明双向对账。
func (c *Checker) checkConfigRemote(rel string, params map[string]configParam) {
	usedProviders := map[string]bool{}
	seenKeys := map[string]string{}
	for _, path := range sortedKeysOf(params) {
		p := params[path]
		if p.Domain != "remote" {
			continue
		}
		where := fmt.Sprintf("%s.%s", rel, path)
		if !configRemoteProviders[p.Provider] {
			c.rulef("config-remote", "%s: unknown or missing provider %q", where, p.Provider)
		} else {
			usedProviders[p.Provider] = true
		}
		if strings.TrimSpace(p.Key) == "" {
			c.rulef("config-remote", "%s: remote param must declare key", where)
		} else if p.Provider != "" {
			key := p.Provider + "\x00" + p.Key
			if prev, ok := seenKeys[key]; ok {
				c.rulef("config-remote", "%s: remote key %s is already used by %s", where, p.Key, prev)
			} else {
				seenKeys[key] = path
			}
		}
		if !configRemoteFormats[p.Format] {
			c.rulef("config-remote", "%s: unknown or missing format %q", where, p.Format)
		} else if p.Format == "string" && p.Kind == "list" {
			c.rulef("config-remote", "%s: kind=list requires format json/yaml/toml", where)
		}
		if !configRemoteReloads[p.Reload] {
			c.rulef("config-remote", "%s: unknown or missing reload %q", where, p.Reload)
		}
		if p.Reload == "poll" {
			if p.PollInterval == "" {
				c.rulef("config-remote", "%s: reload=poll requires poll_interval", where)
			} else if _, ok := parseConfigDuration(p.PollInterval); !ok {
				c.rulef("config-remote", "%s: poll_interval must be a positive duration (ns/us/µs/ms/s/m/h/d)", where)
			}
		} else if p.PollInterval != "" {
			c.rulef("config-remote", "%s: poll_interval is only allowed when reload=poll", where)
		}
		if p.Required == nil {
			c.rulef("config-remote", "%s: required must be declared", where)
		} else if *p.Required && p.Default != nil {
			c.rulef("config-remote", "%s: required=true remote param must not declare default", where)
		}
	}

	env, err := c.loadYAML(filepath.Join(c.root, "contracts/plug/env.yaml"))
	if err != nil {
		return
	}
	for _, raw := range asList(env["backend"]) {
		item, _ := asMap(raw)
		envID, _ := item["id"].(string)
		envProviders := map[string]bool{}
		for _, rawCenter := range asList(item["remote"]) {
			center, _ := asMap(rawCenter)
			provider, _ := center["provider"].(string)
			if provider == "" {
				continue
			}
			if envProviders[provider] {
				c.rulef("config-remote", "%s: environment %s declares provider %s more than once", rel, envID, provider)
			}
			envProviders[provider] = true
		}
		for _, provider := range sortedKeys(usedProviders) {
			if !envProviders[provider] {
				c.rulef("config-remote", "%s: environment %s is missing remote center for provider %s", rel, envID, provider)
			}
		}
		for _, provider := range sortedKeys(envProviders) {
			if !usedProviders[provider] {
				c.rulef("config-remote", "%s: environment %s declares remote center provider %s but no remote param uses it", rel, envID, provider)
			}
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
		if less.Default == nil || !lessParsed {
			c.rulef("config-cross", "%s: %s must declare a parseable duration default", rel, lessPath)
		}
		greaterN, greaterParsed := parseConfigDuration(greater.Default)
		if greater.Default == nil || !greaterParsed {
			c.rulef("config-cross", "%s: %s must declare a parseable duration default", rel, greaterPath)
		}
		if lessParsed && greaterParsed && lessN >= greaterN {
			c.rulef("config-cross", "%s: %s must be shorter than %s", rel, lessPath, greaterPath)
		}
	}
	requireOrder("backend.security.auth.access_ttl", "backend.security.auth.refresh_ttl")
	requireOrder("backend.security.session.idle_timeout", "backend.security.session.absolute_timeout")
	requireNotExceed := func(smallerPath, largerPath string) {
		smaller, smallerOK := params[smallerPath]
		larger, largerOK := params[largerPath]
		if !smallerOK || !largerOK {
			c.rulef("config-cross", "%s: %s and %s must both exist", rel, smallerPath, largerPath)
			return
		}
		smallerN, smallerParsed := toFloat(smaller.Default)
		if smaller.Default == nil || !smallerParsed {
			c.rulef("config-cross", "%s: %s must declare a numeric default", rel, smallerPath)
		}
		largerN, largerParsed := toFloat(larger.Default)
		if larger.Default == nil || !largerParsed {
			c.rulef("config-cross", "%s: %s must declare a numeric default", rel, largerPath)
		}
		if smallerParsed && largerParsed && smallerN > largerN {
			c.rulef("config-cross", "%s: %s must not exceed %s", rel, smallerPath, largerPath)
		}
	}
	requireNotExceed("backend.runtime.database_max_idle_conns", "backend.runtime.database_max_conns")
}

func (c *Checker) checkConfigEnvEnums(rel string, params map[string]configParam) {
	appEnv, appOK := params["backend.runtime.app_env"]
	if !appOK {
		c.rulef("config-env-enums", "%s: backend.runtime.app_env is required", rel)
	}
	if _, ok := params["backend.runtime.http_addr"]; !ok {
		c.rulef("config-env-enums", "%s: backend.runtime.http_addr is required", rel)
	}
	logLevel, logOK := params["backend.runtime.log_level"]
	if !logOK {
		c.rulef("config-env-enums", "%s: backend.runtime.log_level is required", rel)
	}

	envs := map[string]bool{}
	if env, err := c.loadYAML(filepath.Join(c.root, "contracts/plug/env.yaml")); err == nil {
		for _, raw := range asList(env["backend"]) {
			item, _ := asMap(raw)
			if id, _ := item["id"].(string); id != "" {
				envs[id] = true
			}
		}
	}
	if appOK && len(envs) > 0 {
		c.compareConfigValues(rel, "app_env", "plug.env", appEnv.Values, envs)
	}

	levels := map[string]bool{}
	if lf, err := c.loadYAML(filepath.Join(c.root, "contracts/plug/logs.yaml")); err == nil {
		for _, raw := range asList(lf["required"]) {
			item, _ := asMap(raw)
			if name, _ := item["id"].(string); name == "level" {
				for _, rawLevel := range asList(item["enum"]) {
					if level, _ := rawLevel.(string); level != "" {
						levels[level] = true
					}
				}
			}
		}
	}
	if logOK && len(levels) > 0 {
		c.compareConfigValues(rel, "log_level", "plug.logs level", logLevel.Values, levels)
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
