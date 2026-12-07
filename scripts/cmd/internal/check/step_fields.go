// step_fields.go 解析 service step 的引用型字段（errors/lifecycles/rules）。
package check

import "strings"

type stepErrorRef struct {
	Code    string
	Sources []string
}

type stepRuleRef struct {
	Rule    string
	Sources []string
}

type stepLifecycleRef struct {
	Ref  string
	Kind string
}

// stepErrors 读取 [{error, sources}]；sources 是来源 ID 列表。
func stepErrors(raw any) []stepErrorRef {
	var out []stepErrorRef
	for _, item := range asList(raw) {
		if code, ok := item.(string); ok && code != "" {
			out = append(out, stepErrorRef{Code: code, Sources: []string{"self"}})
			continue
		}
		m, ok := asMap(item)
		if !ok {
			continue
		}
		code, _ := m["error"].(string)
		if code == "" {
			continue
		}
		out = append(out, stepErrorRef{Code: code, Sources: sourceList(m["sources"])})
	}
	return out
}

// stepRules 读取 [{rule, source}]；source 是来源 ID 列表。
func stepRules(raw any) []stepRuleRef {
	var out []stepRuleRef
	for _, item := range asList(raw) {
		if rule, ok := item.(string); ok && rule != "" {
			out = append(out, stepRuleRef{Rule: rule, Sources: []string{"self"}})
			continue
		}
		m, ok := asMap(item)
		if !ok {
			continue
		}
		rule, _ := m["rule"].(string)
		if rule == "" {
			continue
		}
		out = append(out, stepRuleRef{Rule: rule, Sources: sourceList(m["source"])})
	}
	return out
}

// sourceList 读取字符串或字符串列表；兼容迁移前的单值 source。
func sourceList(raw any) []string {
	switch value := raw.(type) {
	case string:
		if value == "" {
			return nil
		}
		return []string{value}
	case []any:
		var out []string
		for _, item := range value {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func hasSelfSource(sources []string) bool {
	if len(sources) == 0 {
		return true
	}
	for _, source := range sources {
		if source == "" || source == "self" {
			return true
		}
	}
	return false
}

// stepLifecycleRefs 读取 lifecycle ID 列表。
func stepLifecycleRefs(raw any) []stepLifecycleRef {
	var out []stepLifecycleRef
	for _, item := range asList(raw) {
		ref, ok := item.(string)
		if !ok || ref == "" {
			continue
		}
		out = append(out, stepLifecycleRef{Ref: ref, Kind: lifecycleRefKind(ref)})
	}
	return out
}

// lifecycleRefKind 从 ref 后缀推断动作类型。
func lifecycleRefKind(ref string) string {
	switch {
	case strings.Contains(ref, ".transitions."):
		return "transitions"
	case strings.Contains(ref, ".gates."):
		return "gates"
	case strings.HasSuffix(ref, ".create"):
		return "create"
	case strings.HasSuffix(ref, ".destroy"):
		return "destroy"
	}
	return ""
}
