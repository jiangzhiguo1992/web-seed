// step_fields.go 解析 service step 的引用型字段（errors/lifecycles/rules）。
package check

import "strings"

type stepErrorRef struct {
	Code   string
	Source string
}

type stepRuleRef struct {
	Rule   string
	Source string
}

type stepLifecycleRef struct {
	Ref  string
	Kind string
}

// stepErrors 读取 [{error, source}]；source 为空表示本步自身产生。
func stepErrors(raw any) []stepErrorRef {
	var out []stepErrorRef
	for _, item := range asList(raw) {
		if code, ok := item.(string); ok && code != "" {
			out = append(out, stepErrorRef{Code: code})
			continue
		}
		m, ok := asMap(item)
		if !ok {
			continue
		}
		code, _ := m["error"].(string)
		source, _ := m["source"].(string)
		if code == "" {
			continue
		}
		out = append(out, stepErrorRef{Code: code, Source: source})
	}
	return out
}

// stepRules 读取 [{rule, source}]；source 为空表示本步自身规则。
func stepRules(raw any) []stepRuleRef {
	var out []stepRuleRef
	for _, item := range asList(raw) {
		if rule, ok := item.(string); ok && rule != "" {
			out = append(out, stepRuleRef{Rule: rule})
			continue
		}
		m, ok := asMap(item)
		if !ok {
			continue
		}
		rule, _ := m["rule"].(string)
		source, _ := m["source"].(string)
		if rule == "" {
			continue
		}
		out = append(out, stepRuleRef{Rule: rule, Source: source})
	}
	return out
}

// stepLifecycleRefs 读取 [{ref, kind}]。
func stepLifecycleRefs(raw any) []stepLifecycleRef {
	var out []stepLifecycleRef
	for _, item := range asList(raw) {
		if ref, ok := item.(string); ok && ref != "" {
			out = append(out, stepLifecycleRef{Ref: ref, Kind: lifecycleRefKind(ref)})
			continue
		}
		m, ok := asMap(item)
		if !ok {
			continue
		}
		ref, _ := m["ref"].(string)
		kind, _ := m["kind"].(string)
		if ref == "" {
			continue
		}
		out = append(out, stepLifecycleRef{Ref: ref, Kind: kind})
	}
	return out
}

// lifecycleRefKind 从 ref 后缀推断动作类型。
func lifecycleRefKind(ref string) string {
	switch {
	case strings.HasSuffix(ref, ".create"):
		return "create"
	case strings.HasSuffix(ref, ".destroy"):
		return "destroy"
	case strings.Contains(ref, ".transitions."):
		return "transitions"
	case strings.Contains(ref, ".gates."):
		return "gates"
	}
	return ""
}
