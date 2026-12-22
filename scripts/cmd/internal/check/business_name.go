package check

import "strings"

// businessNameRule 描述一类业务名字段的禁用统一后缀；集中在此，不写入契约 schema。
type businessNameRule struct {
	field     string
	fieldPath string
	suffixes  []string
}

// businessNameRules 是业务名后缀的唯一集中配置；后续按字段扩展只需在此增加一项。
var businessNameRules = struct {
	ServiceMount businessNameRule
	HTTPMount    businessNameRule
	QueryCRUD    businessNameRule
	FlowInfo     businessNameRule
}{
	ServiceMount: businessNameRule{field: "mount.name", suffixes: []string{"Service"}},
	HTTPMount:    businessNameRule{field: "mount.name", suffixes: []string{"Api"}},
	QueryCRUD:    businessNameRule{field: "crud.name", suffixes: []string{"Queries"}},
	FlowInfo:     businessNameRule{field: "info.name", suffixes: []string{"Flow"}},
}

// checkBusinessName rejects business names carrying a uniform generated suffix (Service/Api/Queries/Flow).
// The reporting callback keeps each caller's rule id as a literal so gen_rule_ids can scan every rule.
func (c *Checker) checkBusinessName(rule func(string, ...any), rel string, spec businessNameRule, name string) {
	for _, suffix := range spec.suffixes {
		if name != "" && strings.HasSuffix(name, suffix) {
			rule("%s: %s %q must be the business name without the uniform %s suffix", rel, spec.field, name, suffix)
			return
		}
	}
}
