// step_fields.go 解析 step 的引用型字段，并对账 kind→字段白名单与模板。
package check

import (
	"fmt"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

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

// sourceList 读取 source ID 列表；空项忽略。
func sourceList(raw any) []string {
	var out []string
	for _, item := range asList(raw) {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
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

// checkStepKindFields 保证 kind→专属字段的代码白名单与模板 steps.item_fields 同步：
// 模板新增/删除字段而 checker 未同步时直接失败，避免硬字段静默失效。
func (c *Checker) checkStepKindFields(where string, steps Field, common map[string]bool, kindFields map[string][]string) {
	want := map[string]bool{}
	for name := range common {
		want[name] = true
	}
	for _, fields := range kindFields {
		for _, name := range fields {
			want[name] = true
		}
	}
	got := fieldNameSet(steps.ItemFields)
	for name := range want {
		if !got[name] {
			c.rulef("schema.types", "%s: _meta steps.item_fields is missing %q required by checker", where, name)
		}
	}
	for name := range got {
		if !want[name] {
			c.rulef("schema.types", "%s: _meta steps.item_fields declares unknown field %q", where, name)
		}
	}
	if kind, ok := contractspec.FindField(steps.ItemFields, "kind"); ok {
		for _, raw := range kind.Enum {
			if _, ok := kindFields[fmt.Sprint(raw)]; !ok {
				c.rulef("schema.types", "%s: kind enum %v has no step kind entry", where, raw)
			}
		}
	}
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
