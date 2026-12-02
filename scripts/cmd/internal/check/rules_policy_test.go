//go:build rules

// rules_policy_test.go 是 feature.flows policy 规则的可执行断言。
//
// 断言分三层：
//  1. 规则自身结构：implemented_by / given / when / then 非空；
//  2. 规则引用的契约对象：实体、表列、枚举值、service、错误码必须真实存在；
//  3. 每条 policy 的关键表列/枚举/do_not 期望（policyExpectations）。
//
// 业务实现层的行为（如登录锁定计数）不在契约 checker 内执行；这里保证规则
// 所依赖的契约对象和关键字段可解析，避免规则文本与契约漂移。
package check

import (
	"fmt"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/rulesdsl"
	"gopkg.in/yaml.v3"
)

type policyRule struct {
	ID            string           `yaml:"id"`
	Kind          string           `yaml:"kind"`
	Summary       string           `yaml:"summary"`
	ImplementedBy []string         `yaml:"implemented_by"`
	Assert        string           `yaml:"assert"`
	Decision      []policyDecision `yaml:"decision"`
}

type policyDecision struct {
	When      string   `yaml:"when"`
	Effect    string   `yaml:"effect"`
	Error     string   `yaml:"error"`
	Service   string   `yaml:"service"`
	Entity    string   `yaml:"entity"`
	Field     string   `yaml:"field"`
	Also      []string `yaml:"also"`
	Value     any      `yaml:"value"`
	OnFailure string   `yaml:"on_failure"`
}

type policyRuleDoc struct {
	Rules []policyRule `yaml:"rules"`
}

type policyExpectation struct {
	tables map[string][]string
	enums  map[string][]string
	doNot  []string
}

// policyExpectations 只列可执行断言所需的最小契约锚点（表列/枚举/do_not），
// 不复制 _meta/feature.flows.yaml 的 decision 业务语义；语义以规则 YAML 为准。
var policyExpectations = map[string]policyExpectation{
	"feature.flows.account.rules.number_unique": {
		tables: map[string][]string{"data.tables.account": {"number"}},
	},
	"feature.flows.account.rules.self_only": {
		tables: map[string][]string{"data.tables.account": {"user_id"}},
	},
	"feature.flows.account.rules.deleted_cannot_modify": {
		tables: map[string][]string{"data.tables.account": {"deleted_at"}},
	},
	"feature.flows.account.rules.delete_revokes_auth": {
		tables: map[string][]string{
			"data.tables.verification_body": {"status"},
		},
	},
	"feature.flows.account.rules.activate_requires_pending_or_suspended": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"pending", "suspended"}},
	},
	"feature.flows.account.rules.suspend_requires_active": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"active"}},
	},
	"feature.flows.auth.rules.verification_one_time": {
		tables: map[string][]string{"data.tables.verification_body": {"consumed_at", "status"}},
	},
	"feature.flows.auth.rules.verification_expiry": {
		tables: map[string][]string{"data.tables.verification_body": {"expire_at"}},
	},
	"feature.flows.auth.rules.verification_attempts": {
		tables: map[string][]string{"data.tables.verification_body": {"attempt_count"}},
	},
	"feature.flows.auth.rules.verification_auth_binding": {
		tables: map[string][]string{
			"data.tables.auth_phone":        {"account_id"},
			"data.tables.auth_email":        {"account_id"},
			"data.tables.verification_body": {"account_id"},
		},
	},
	"feature.flows.auth.rules.auth_login_requires_verified": {
		tables: map[string][]string{
			"data.tables.auth_pwd":   {"status"},
			"data.tables.auth_phone": {"status"},
			"data.tables.auth_email": {"status"},
		},
	},
	"feature.flows.auth.rules.auth_login_rejects_pending_account": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"pending"}},
	},
	"feature.flows.auth.rules.auth_login_rejects_suspended_account": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"suspended"}},
	},
	"feature.flows.auth.rules.auth_login_rejects_deleted_account": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"deleted"}},
	},
	"feature.flows.auth.rules.auth_binding_rejects_suspended_account": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"suspended"}},
	},
	"feature.flows.auth.rules.auth_binding_rejects_deleted_account": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"deleted"}},
	},
	"feature.flows.auth.rules.auth_token_requires_active_account": {
		tables: map[string][]string{
			"data.tables.account": {"status"},
		},
		enums: map[string][]string{"data.enums.account.enums.account_status": {"active"}},
	},
	"feature.flows.auth.rules.refresh_reuse_detection": {
		tables: map[string][]string{"data.tables.token": {"account_id", "revoked_at"}},
	},
	"feature.flows.auth.rules.verification_purpose_status": {
		tables: map[string][]string{"data.tables.verification_body": {"purpose"}},
		enums: map[string][]string{
			"data.enums.account.enums.verification_purpose": {"login", "reset_password", "unbind_phone", "unbind_email", "delete_account"},
			"data.enums.account.enums.auth_status":          {"verified", "disabled"},
		},
	},
	"feature.flows.auth.rules.verification_auth_change": {
		tables: map[string][]string{
			"data.tables.verification_body": {"auth_id"},
			"data.tables.auth_phone":        {"status"},
			"data.tables.auth_email":        {"status"},
		},
	},
	"feature.flows.auth.rules.verification_resend": {
		tables: map[string][]string{"data.tables.verification_body": {"status", "auth_id", "purpose"}},
		enums:  map[string][]string{"data.enums.account.enums.verification_status": {"pending", "sent"}},
	},
	"feature.flows.auth.rules.verification_target_normalization": {
		tables: map[string][]string{
			"data.tables.auth_phone": {"number"},
			"data.tables.auth_email": {"username"},
		},
	},
	"feature.flows.auth.rules.verification_no_enumeration": {
		tables: map[string][]string{"data.tables.verification_body": {"auth_id"}},
	},
	"feature.flows.auth.rules.verification_account_active": {
		tables: map[string][]string{"data.tables.account": {"status"}},
		enums:  map[string][]string{"data.enums.account.enums.account_status": {"deleted", "suspended"}},
	},
	"feature.flows.auth.rules.verification_register_account": {
		tables: map[string][]string{"data.tables.verification_body": {"account_id", "purpose"}},
		enums:  map[string][]string{"data.enums.account.enums.verification_purpose": {"register"}},
	},
	"feature.flows.auth.rules.verification_success_sets_verified": {
		tables: map[string][]string{
			"data.tables.auth_phone": {"status"},
			"data.tables.auth_email": {"status"},
		},
		enums: map[string][]string{"data.enums.account.enums.auth_status": {"verified"}},
	},
	"feature.flows.auth.rules.verification_action_recorded": {
		tables: map[string][]string{"data.tables.verification_action": {"result", "account_id", "verification_id"}},
		enums: map[string][]string{"data.enums.account.enums.verification_result": {
			"success", "mismatch", "expired", "attempts_exceeded", "invalid",
		}},
	},
	"feature.flows.auth.rules.verification_action_append_only": {
		tables: map[string][]string{"data.tables.verification_action": {"id"}},
		doNot:  []string{"追加日志类表不提供更新或软删"},
	},
	"feature.flows.auth.rules.login_lockout": {
		tables: map[string][]string{"data.tables.auth_pwd": {"failed_login_count", "locked_until"}},
	},
	"feature.flows.auth.rules.password_strength": {
		tables: map[string][]string{"data.tables.auth_pwd": {"password_hash"}},
	},
}

type policyWorld struct {
	tableCols map[string]map[string]bool
	entities  map[string]bool
	services  map[string]bool
	errors    map[string]bool
	enums     map[string]map[string]bool
	baseDoNot string
}

var policyRefRe = regexp.MustCompile(`(?:platform\.errors|cap\.services|data\.entities|data\.tables|data\.enums)\.[A-Za-z0-9_.]+`)

func policyRuleFiles() []string {
	files, _ := filepath.Glob("../../../../contracts/features/flows/*.yaml")
	return files
}

func loadPolicyRule(id string) (policyRule, error) {
	for _, file := range policyRuleFiles() {
		b, err := os.ReadFile(file)
		if err != nil {
			return policyRule{}, err
		}
		var doc policyRuleDoc
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return policyRule{}, err
		}
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, rule := range doc.Rules {
			if contractid.FlowRuleID(stem, rule.ID) == id {
				return rule, nil
			}
		}
	}
	return policyRule{}, fmt.Errorf("policy rule not found")
}

var policyWorldCache *policyWorld

func loadPolicyWorld() (*policyWorld, error) {
	if policyWorldCache != nil {
		return policyWorldCache, nil
	}
	root, err := filepath.Abs("../../../../contracts")
	if err != nil {
		return nil, err
	}
	w := &policyWorld{
		tableCols: map[string]map[string]bool{},
		entities:  map[string]bool{},
		services:  map[string]bool{},
		errors:    map[string]bool{},
		enums:     map[string]map[string]bool{},
	}
	base, err := loadYAML(filepath.Join(root, "data/tables/_base.yaml"))
	if err != nil {
		return nil, err
	}
	baseCols := map[string]bool{}
	for _, raw := range asList(base["columns"]) {
		if m, ok := asMap(raw); ok {
			if name, _ := m["id"].(string); name != "" {
				baseCols[name] = true
			}
		}
	}
	w.baseDoNot = strings.Join(stringList(base["do_not"]), "\n")
	for _, file := range mustGlob(filepath.Join(root, "data/tables/*.yaml")) {
		if filepath.Base(file) == "_base.yaml" {
			continue
		}
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		cols := map[string]bool{}
		for name := range baseCols {
			cols[name] = true
		}
		for _, raw := range asList(doc["columns"]) {
			if m, ok := asMap(raw); ok {
				if name, _ := m["id"].(string); name != "" {
					cols[name] = true
				}
			}
		}
		w.tableCols[id] = cols
	}
	for _, file := range mustGlob(filepath.Join(root, "data/entities/*.yaml")) {
		if filepath.Base(file) == "_base.yaml" {
			continue
		}
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		if id, _ := doc["id"].(string); id != "" {
			w.entities[id] = true
		}
	}
	for _, file := range mustGlob(filepath.Join(root, "capabilities/services/*.yaml")) {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["services"]) {
			if m, ok := asMap(raw); ok {
				if name, _ := m["id"].(string); name != "" {
					w.services[contractid.ServiceID(fileID, name)] = true
				}
			}
		}
	}
	for _, file := range mustGlob(filepath.Join(root, "platform/errors/*.yaml")) {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["errors"]) {
			if m, ok := asMap(raw); ok {
				if code, _ := m["id"].(string); code != "" {
					w.errors[fileID+".errors."+code] = true
				}
			}
		}
	}
	for _, file := range mustGlob(filepath.Join(root, "data/enums/*.yaml")) {
		doc, err := loadYAML(file)
		if err != nil {
			return nil, err
		}
		fileID, _ := doc["id"].(string)
		for _, raw := range asList(doc["enums"]) {
			m, ok := asMap(raw)
			if !ok {
				continue
			}
			name, _ := m["id"].(string)
			if name == "" {
				continue
			}
			values := map[string]bool{}
			for _, v := range asList(m["values"]) {
				if vm, ok := asMap(v); ok {
					if value, _ := vm["value"].(string); value != "" {
						values[value] = true
					}
				}
			}
			w.enums[fileID+".enums."+name] = values
		}
	}
	policyWorldCache = w
	return w, nil
}

func mustGlob(pattern string) []string {
	files, _ := filepath.Glob(pattern)
	return files
}

func (w *policyWorld) hasRef(ref string) bool {
	switch {
	case strings.HasPrefix(ref, "platform.errors."):
		if w.errors[ref] {
			return true
		}
		if i := strings.LastIndex(ref, ".errors."); i >= 0 {
			return w.errors[ref[i+len(".errors."):]]
		}
		return w.errors[strings.TrimPrefix(ref, "platform.errors.")]
	case strings.HasPrefix(ref, "cap.services."):
		return w.services[ref]
	case strings.HasPrefix(ref, "data.entities."):
		if w.entities[ref] {
			return true
		}
		entity, field, ok := contractid.SplitEntityField(ref)
		return ok && field != "" && w.entities[entity]
	case strings.HasPrefix(ref, "data.tables."):
		for table := range w.tableCols {
			if ref == table || strings.HasPrefix(ref, table+".") {
				return true
			}
		}
	case strings.HasPrefix(ref, "data.enums."):
		return w.enums[ref] != nil
	}
	return false
}

func checkPolicyRule(id string) error {
	rule, err := loadPolicyRule(id)
	if err != nil {
		return err
	}
	if len(rule.ImplementedBy) == 0 {
		return fmt.Errorf("implemented_by is empty")
	}
	if len(rule.Decision) == 0 {
		return fmt.Errorf("decision must be non-empty")
	}
	for _, d := range rule.Decision {
		if d.When == "" || d.Effect == "" {
			return fmt.Errorf("decision item requires when/effect")
		}
	}
	return nil
}

func policyDecisionText(rule policyRule) string {
	parts := []string{rule.Summary}
	for _, d := range rule.Decision {
		parts = append(parts, d.When, d.Effect, d.Error, d.Service, d.Entity, d.Field, strings.Join(d.Also, " "), fmt.Sprint(d.Value))
	}
	return strings.Join(parts, " ")
}

func assertPolicy(id string) error {
	rule, err := loadPolicyRule(id)
	if err != nil {
		return err
	}
	if err := checkPolicyRule(id); err != nil {
		return err
	}
	w, err := loadPolicyWorld()
	if err != nil {
		return err
	}
	for _, svc := range rule.ImplementedBy {
		if !w.services[svc] {
			return fmt.Errorf("implemented_by %s is not a declared service", svc)
		}
	}
	text := policyDecisionText(rule)
	for _, ref := range policyRefRe.FindAllString(text, -1) {
		if !w.hasRef(ref) {
			return fmt.Errorf("reference %s does not resolve", ref)
		}
	}
	exp, ok := policyExpectations[id]
	if !ok {
		return fmt.Errorf("no policy expectation registered")
	}
	if len(exp.tables) == 0 && len(exp.enums) == 0 && len(exp.doNot) == 0 {
		return fmt.Errorf("policy expectation has no contract anchor")
	}
	for table, cols := range exp.tables {
		got, ok := w.tableCols[table]
		if !ok {
			return fmt.Errorf("table %s does not exist", table)
		}
		for _, col := range cols {
			if !got[col] {
				return fmt.Errorf("column %s.%s does not exist", table, col)
			}
		}
	}
	for enum, values := range exp.enums {
		got, ok := w.enums[enum]
		if !ok {
			return fmt.Errorf("enum %s does not exist", enum)
		}
		for _, value := range values {
			if !got[value] {
				return fmt.Errorf("enum %s value %s does not exist", enum, value)
			}
		}
	}
	for _, want := range exp.doNot {
		if !strings.Contains(w.baseDoNot, want) {
			return fmt.Errorf("base do_not is missing %q", want)
		}
	}
	return nil
}

// policyAssertions 由 registerPolicyAssertions 填充；实现层可覆盖为业务断言。
var policyAssertions = map[string]func() error{}

func registerPolicyAssertions() {
	for _, file := range policyRuleFiles() {
		b, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		var doc policyRuleDoc
		if err := yaml.Unmarshal(b, &doc); err != nil {
			continue
		}
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, rule := range doc.Rules {
			if rule.Kind != "policy" {
				continue
			}
			id := contractid.FlowRuleID(stem, rule.ID)
			if _, exists := policyAssertions[id]; exists {
				continue
			}
			policyAssertions[id] = func() error { return assertPolicy(id) }
		}
	}
}

func TestPolicyExpectationsCoverPolicyRules(t *testing.T) {
	rules := map[string]bool{}
	for _, file := range policyRuleFiles() {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc policyRuleDoc
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, rule := range doc.Rules {
			if rule.Kind == "policy" {
				rules[contractid.FlowRuleID(stem, rule.ID)] = true
			}
		}
	}
	for id := range policyExpectations {
		if !rules[id] {
			t.Errorf("policy expectation %s has no policy rule", id)
		}
	}
	for id := range rules {
		if _, ok := policyExpectations[id]; !ok {
			t.Errorf("policy rule %s has no expectation", id)
		}
	}
}

// anchorAliases 把契约锚点映射到规则正文里的中英文短名。
// 每个 policyExpectation 的锚点都必须至少有一个别名出现在规则文本中。
var anchorAliases = map[string][]string{
	"data.tables.account":                             {"账号", "account"},
	"data.tables.account.number":                      {"编号", "number"},
	"data.tables.account.user_id":                     {"用户", "user_id"},
	"data.tables.account.deleted_at":                  {"软删", "deleted_at"},
	"data.tables.account.status":                      {"状态", "status"},
	"data.tables.token":                               {"token", "令牌"},
	"data.tables.token.account_id":                    {"账号", "account_id"},
	"data.tables.token.revoked_at":                    {"吊销", "revoked_at"},
	"data.tables.verification_body":                   {"验证体", "验证码", "verification_body", "验证"},
	"data.tables.verification_body.status":            {"状态", "status", "pending", "sent"},
	"data.tables.verification_body.consumed_at":       {"consumed_at", "消费"},
	"data.tables.verification_body.expire_at":         {"expire_at", "过期"},
	"data.tables.verification_body.attempt_count":     {"attempt_count", "次数"},
	"data.tables.verification_body.account_id":        {"account_id", "账号"},
	"data.tables.verification_body.auth_id":           {"auth_id", "认证"},
	"data.tables.verification_body.purpose":           {"purpose", "用途"},
	"data.tables.auth_phone":                          {"auth_phone", "手机", "phone"},
	"data.tables.auth_phone.account_id":               {"account_id", "账号"},
	"data.tables.auth_phone.status":                   {"状态", "status"},
	"data.tables.auth_phone.number":                   {"number", "phone", "手机"},
	"data.tables.auth_email":                          {"auth_email", "邮箱", "email"},
	"data.tables.auth_email.account_id":               {"account_id", "账号"},
	"data.tables.auth_email.status":                   {"状态", "status"},
	"data.tables.auth_email.username":                 {"username", "email", "邮箱"},
	"data.tables.auth_pwd":                            {"auth_pwd", "密码"},
	"data.tables.auth_pwd.status":                     {"状态", "status"},
	"data.tables.auth_pwd.failed_login_count":         {"failed_login_count", "失败"},
	"data.tables.auth_pwd.locked_until":               {"locked_until", "锁定"},
	"data.tables.auth_pwd.password_hash":              {"password", "密码"},
	"data.tables.verification_action":                 {"verification_action", "动作", "日志"},
	"data.tables.verification_action.result":          {"result", "结果"},
	"data.tables.verification_action.account_id":      {"account_id", "账号"},
	"data.tables.verification_action.verification_id": {"verification_id", "验证", "校验"},
	"data.tables.verification_action.id":              {"动作", "日志"},
	"data.enums.account.enums.account_status":         {"account_status", "状态", "pending", "suspended", "active", "deleted"},
	"data.enums.account.enums.verification_purpose":   {"purpose", "login", "reset_password", "unbind_phone", "unbind_email", "delete_account", "register"},
	"data.enums.account.enums.auth_status":            {"auth_status", "verified", "disabled"},
	"data.enums.account.enums.verification_status":    {"status", "pending", "sent", "验证码"},
	"data.enums.account.enums.verification_result":    {"result", "success", "mismatch", "expired", "attempts_exceeded", "invalid"},
}

func policyAnchorSet() map[string]bool {
	anchors := map[string]bool{}
	for _, exp := range policyExpectations {
		for table, cols := range exp.tables {
			anchors[table] = true
			for _, col := range cols {
				anchors[table+"."+col] = true
			}
		}
		for enum := range exp.enums {
			anchors[enum] = true
		}
	}
	return anchors
}

func TestPolicyAnchorAliasesHaveNoExtraKeys(t *testing.T) {
	anchors := policyAnchorSet()
	for key := range anchorAliases {
		if !anchors[key] {
			t.Errorf("anchorAliases has extra key %s", key)
		}
	}
}

func TestPolicyAnchorAliasesCoverExpectations(t *testing.T) {
	for anchor := range policyAnchorSet() {
		if _, ok := anchorAliases[anchor]; !ok {
			t.Errorf("anchor %s has no alias mapping", anchor)
		}
	}
}

func TestPolicyExpectationsAreAnchored(t *testing.T) {
	for id, exp := range policyExpectations {
		if len(exp.tables) == 0 && len(exp.enums) == 0 && len(exp.doNot) == 0 {
			t.Errorf("policy expectation %s has no contract anchor", id)
		}
	}
}

func TestPolicyRulesImplemented(t *testing.T) {
	registerPolicyAssertions()
	for _, file := range policyRuleFiles() {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc policyRuleDoc
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		stem := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, rule := range doc.Rules {
			if rule.Kind != "policy" {
				continue
			}
			rule := rule
			full := contractid.FlowRuleID(stem, rule.ID)
			t.Run(rule.ID, func(t *testing.T) {
				assert, ok := policyAssertions[full]
				if !ok {
					t.Fatalf("policy rule %s has no behavior assertion", full)
				}
				if err := assert(); err != nil {
					t.Fatalf("policy rule %s failed: %v", rule.ID, err)
				}
			})
		}
	}
}

func TestPolicyDecisionsParse(t *testing.T) {
	for _, file := range policyRuleFiles() {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc policyRuleDoc
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		for _, rule := range doc.Rules {
			if rule.Kind != "policy" {
				continue
			}
			if len(rule.Decision) == 0 {
				t.Fatalf("policy %s has no decision", rule.ID)
			}
			for i, d := range rule.Decision {
				if err := rulesdsl.Validate(d.When); err != nil {
					t.Fatalf("policy %s decision[%d]: %v", rule.ID, i, err)
				}
			}
		}
	}
}

func TestPolicyDecisionTruthTables(t *testing.T) {
	type evalCase struct {
		index int
		env   rulesdsl.Env
		want  bool
	}
	cases := map[string][]evalCase{
		"feature.flows.account.rules.activate_requires_pending_or_suspended": {
			{0, rulesdsl.Env{"target_account": map[string]any{"status": "pending"}}, false},
			{0, rulesdsl.Env{"target_account": map[string]any{"status": "active"}}, true},
		},
		"feature.flows.account.rules.suspend_requires_active": {
			{0, rulesdsl.Env{"target_account": map[string]any{"status": "active"}}, false},
			{0, rulesdsl.Env{"target_account": map[string]any{"status": "suspended"}}, true},
		},
		"feature.flows.auth.rules.password_strength": {
			{0, rulesdsl.Env{"password": "short", "auth_policy": map[string]any{"password": map[string]any{"min_length": 12}}}, true},
			{0, rulesdsl.Env{"password": "long-enough-password", "auth_policy": map[string]any{"password": map[string]any{"min_length": 12}}}, false},
		},
		"feature.flows.auth.rules.verification_purpose_status": {
			{0, rulesdsl.Env{"verification": map[string]any{"purpose": "login"}, "auth": map[string]any{"status": "pending"}}, true},
			{0, rulesdsl.Env{"verification": map[string]any{"purpose": "bind_phone"}, "auth": map[string]any{"status": "pending"}}, false},
		},
		"feature.flows.auth.rules.verification_one_time": {
			{0, rulesdsl.Env{"verification": map[string]any{"status": "pending", "consumed_at": nil}}, false},
			{0, rulesdsl.Env{"verification": map[string]any{"status": "consumed", "consumed_at": "2026-01-01"}}, true},
		},
	}
	for id, evals := range cases {
		id, evals := id, evals
		t.Run(id, func(t *testing.T) {
			rule, err := loadPolicyRule(id)
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range evals {
				d := rule.Decision[tc.index]
				v, err := rulesdsl.Eval(d.When, tc.env)
				if err != nil {
					t.Fatalf("eval %s: %v", d.When, err)
				}
				got, ok := v.(bool)
				if !ok {
					t.Fatalf("eval %s = %T, want bool", d.When, v)
				}
				if got != tc.want {
					t.Fatalf("eval %s with %v = %v, want %v", d.When, tc.env, got, tc.want)
				}
			}
		})
	}
}

// TestPolicyDecisionMultiBranchEffects 覆盖多 decision policy 的非首个 effect。
func TestPolicyDecisionMultiBranchEffects(t *testing.T) {
	type want struct {
		id      string
		index   int
		effect  string
		service string
		entity  string
		value   string
		errCode string
	}
	cases := []want{
		{"feature.flows.auth.rules.refresh_reuse_detection", 1, "deny", "", "", "", "platform.errors.token.errors.AUTH_TOKEN_INVALID"},
		{"feature.flows.auth.rules.verification_resend", 1, "create", "", "data.entities.verification_body", "", ""},
		{"feature.flows.auth.rules.verification_action_append_only", 1, "forbid", "", "data.entities.verification_action", "delete", ""},
		{"feature.flows.auth.rules.login_lockout", 1, "call", "cap.services.auth.services.record_login_failure", "", "", ""},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.id, func(t *testing.T) {
			rule, err := loadPolicyRule(tc.id)
			if err != nil {
				t.Fatal(err)
			}
			if len(rule.Decision) <= tc.index {
				t.Fatalf("decision[%d] missing", tc.index)
			}
			d := rule.Decision[tc.index]
			if d.Effect != tc.effect || d.Service != tc.service || d.Entity != tc.entity || d.Error != tc.errCode {
				t.Fatalf("decision[%d] = %+v", tc.index, d)
			}
			value, _ := d.Value.(string)
			if value != tc.value {
				t.Fatalf("decision[%d].value = %q, want %q", tc.index, value, tc.value)
			}
		})
	}
}

// TestPolicyDecisionExpressionsEvaluate 对每条 policy.decision.when 至少执行一次，
// 确认表达式不依赖未声明的标识符或错误类型；语义真值表由 TestPolicyDecisionTruthTables 覆盖。
func TestPolicyDecisionExpressionsEvaluate(t *testing.T) {
	env := rulesdsl.Env{
		"request":                 map[string]any{"number": "ACC-0001"},
		"existing_active_numbers": []any{"ACC-0001"},
		"current_user":            map[string]any{"is_admin": false, "id": "u1"},
		"target_account":          map[string]any{"user_id": "u2", "status": "active", "deleted_at": nil, "missing": false, "deleted": false},
		"target":                  map[string]any{"missing": false},
		"auth":                    map[string]any{"account_id": "a1", "status": "verified", "changed": false, "missing": false, "disabled": false, "target": "t1"},
		"auth_pwd":                map[string]any{"status": "verified", "failed_login_count": 0},
		"auth_contact":            map[string]any{"status": "verified"},
		"verification":            map[string]any{"account_id": "a1", "consumed_at": nil, "status": "pending", "expire_at": "2027-01-01", "attempt_count": 0, "purpose": "login", "verified": true, "pending_exists": false, "result": nil},
		"verification_action":     map[string]any{"exists": false},
		"old_token":               map[string]any{"revoked_at": nil},
		"phone":                   map[string]any{"is_e164": true},
		"email":                   map[string]any{"is_lowercase": true},
		"password":                "long-enough-password",
		"now":                     "2026-01-01",
		"auth_policy": map[string]any{
			"verification": map[string]any{"max_attempts": 5},
			"password":     map[string]any{"max_attempts": 5, "min_length": 12},
		},
	}
	for _, file := range policyRuleFiles() {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc policyRuleDoc
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		for _, rule := range doc.Rules {
			if rule.Kind != "policy" {
				continue
			}
			for i, d := range rule.Decision {
				v, err := rulesdsl.Eval(d.When, env)
				if err != nil {
					t.Fatalf("policy %s decision[%d] %q: %v", rule.ID, i, d.When, err)
				}
				if _, ok := v.(bool); !ok {
					t.Fatalf("policy %s decision[%d] %q = %T, want bool", rule.ID, i, d.When, v)
				}
			}
		}
	}
}

// policyBaseEnv 提供 policy decision 的完整符号环境；每个用例复制一份后再改字段。
func policyBaseEnv() rulesdsl.Env {
	return rulesdsl.Env{
		"request":                 map[string]any{"number": "ACC-0001"},
		"existing_active_numbers": []any{"ACC-0001"},
		"current_user":            map[string]any{"is_admin": false, "id": "u1"},
		"target_account":          map[string]any{"user_id": "u2", "status": "active", "deleted_at": nil, "missing": false, "deleted": false},
		"target":                  map[string]any{"missing": false},
		"auth":                    map[string]any{"account_id": "a1", "status": "verified", "changed": false, "missing": false, "disabled": false, "target": "t1"},
		"auth_pwd":                map[string]any{"status": "verified", "failed_login_count": 0},
		"auth_contact":            map[string]any{"status": "verified"},
		"verification":            map[string]any{"account_id": "a1", "consumed_at": nil, "status": "pending", "expire_at": "2027-01-01", "attempt_count": 0, "purpose": "login", "verified": true, "pending_exists": false, "result": nil},
		"verification_action":     map[string]any{"exists": false},
		"old_token":               map[string]any{"revoked_at": nil},
		"phone":                   map[string]any{"is_e164": true},
		"email":                   map[string]any{"is_lowercase": true},
		"password":                "long-enough-password",
		"now":                     "2026-01-01",
		"auth_policy": map[string]any{
			"verification": map[string]any{"max_attempts": 5},
			"password":     map[string]any{"max_attempts": 5, "min_length": 12},
		},
	}
}

func setPolicyEnv(env rulesdsl.Env, path string, value any) {
	if path == "" {
		return
	}
	parts := strings.Split(path, ".")
	current := map[string]any(env)
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

// TestPolicyDecisionTruthTablesAll 为每条 policy 的 decision[0] 固定一个真值；
// 现有 5 条复杂 policy 的双向真值表在 TestPolicyDecisionTruthTables。
func TestPolicyDecisionTruthTablesAll(t *testing.T) {
	type tc struct {
		id    string
		path  string
		value any
		want  bool
	}
	cases := []tc{
		{"feature.flows.account.rules.number_unique", "request.number", "ACC-9999", false},
		{"feature.flows.account.rules.self_only", "current_user.id", "u2", false},
		{"feature.flows.account.rules.deleted_cannot_modify", "", nil, false},
		{"feature.flows.account.rules.delete_revokes_auth", "", nil, true},
		{"feature.flows.account.rules.activate_requires_pending_or_suspended", "target_account.status", "pending", false},
		{"feature.flows.account.rules.suspend_requires_active", "", nil, false},
		{"feature.flows.auth.rules.verification_one_time", "", nil, false},
		{"feature.flows.auth.rules.verification_expiry", "", nil, false},
		{"feature.flows.auth.rules.verification_attempts", "", nil, false},
		{"feature.flows.auth.rules.verification_auth_binding", "", nil, false},
		{"feature.flows.auth.rules.auth_login_requires_verified", "", nil, false},
		{"feature.flows.auth.rules.auth_login_rejects_pending_account", "", nil, false},
		{"feature.flows.auth.rules.auth_login_rejects_suspended_account", "", nil, false},
		{"feature.flows.auth.rules.auth_login_rejects_deleted_account", "", nil, false},
		{"feature.flows.auth.rules.auth_binding_rejects_suspended_account", "", nil, false},
		{"feature.flows.auth.rules.auth_binding_rejects_deleted_account", "", nil, false},
		{"feature.flows.auth.rules.auth_token_requires_active_account", "", nil, false},
		{"feature.flows.auth.rules.refresh_reuse_detection", "", nil, false},
		{"feature.flows.auth.rules.verification_purpose_status", "", nil, false},
		{"feature.flows.auth.rules.verification_auth_change", "", nil, false},
		{"feature.flows.auth.rules.verification_resend", "", nil, false},
		{"feature.flows.auth.rules.verification_target_normalization", "", nil, false},
		{"feature.flows.auth.rules.verification_no_enumeration", "", nil, false},
		{"feature.flows.auth.rules.verification_account_active", "", nil, false},
		{"feature.flows.auth.rules.verification_register_account", "", nil, false},
		{"feature.flows.auth.rules.verification_success_sets_verified", "", nil, false},
		{"feature.flows.auth.rules.verification_action_recorded", "", nil, false},
		{"feature.flows.auth.rules.verification_action_append_only", "", nil, false},
		{"feature.flows.auth.rules.login_lockout", "", nil, false},
		{"feature.flows.auth.rules.password_strength", "", nil, false},
		{"feature.flows.account.rules.number_unique", "", nil, true},
		{"feature.flows.account.rules.self_only", "", nil, true},
		{"feature.flows.account.rules.deleted_cannot_modify", "target_account.deleted_at", "2026-01-01", true},
		{"feature.flows.account.rules.activate_requires_pending_or_suspended", "", nil, true},
		{"feature.flows.account.rules.suspend_requires_active", "target_account.status", "suspended", true},
		{"feature.flows.auth.rules.verification_one_time", "verification.consumed_at", "2026-01-01", true},
		{"feature.flows.auth.rules.verification_expiry", "verification.expire_at", "2025-01-01", true},
		{"feature.flows.auth.rules.verification_attempts", "verification.attempt_count", 5, true},
		{"feature.flows.auth.rules.verification_auth_binding", "auth.account_id", "a2", true},
		{"feature.flows.auth.rules.auth_login_requires_verified", "auth_pwd.status", "pending", true},
		{"feature.flows.auth.rules.auth_login_rejects_pending_account", "target_account.status", "pending", true},
		{"feature.flows.auth.rules.auth_login_rejects_suspended_account", "target_account.status", "suspended", true},
		{"feature.flows.auth.rules.auth_login_rejects_deleted_account", "target_account.status", "deleted", true},
		{"feature.flows.auth.rules.auth_binding_rejects_suspended_account", "target_account.status", "suspended", true},
		{"feature.flows.auth.rules.auth_binding_rejects_deleted_account", "target_account.status", "deleted", true},
		{"feature.flows.auth.rules.auth_token_requires_active_account", "target_account.status", "pending", true},
		{"feature.flows.auth.rules.refresh_reuse_detection", "old_token.revoked_at", "2026-01-01", true},
		{"feature.flows.auth.rules.verification_purpose_status", "auth.status", "pending", true},
		{"feature.flows.auth.rules.verification_auth_change", "auth.changed", true, true},
		{"feature.flows.auth.rules.verification_resend", "verification.pending_exists", true, true},
		{"feature.flows.auth.rules.verification_target_normalization", "phone.is_e164", false, true},
		{"feature.flows.auth.rules.verification_no_enumeration", "target.missing", true, true},
		{"feature.flows.auth.rules.verification_account_active", "target_account.missing", true, true},
		{"feature.flows.auth.rules.verification_register_account", "verification", map[string]any{"purpose": "register", "account_id": nil}, true},
		{"feature.flows.auth.rules.verification_success_sets_verified", "verification.purpose", "register", true},
		{"feature.flows.auth.rules.verification_action_recorded", "verification.result", "success", true},
		{"feature.flows.auth.rules.verification_action_append_only", "verification_action.exists", true, true},
		{"feature.flows.auth.rules.login_lockout", "auth_pwd.failed_login_count", 5, true},
		{"feature.flows.auth.rules.password_strength", "password", "short", true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.id, func(t *testing.T) {
			rule, err := loadPolicyRule(tc.id)
			if err != nil {
				t.Fatal(err)
			}
			if len(rule.Decision) == 0 {
				t.Fatalf("policy %s has no decision", tc.id)
			}
			env := policyBaseEnv()
			setPolicyEnv(env, tc.path, tc.value)
			v, err := rulesdsl.Eval(rule.Decision[0].When, env)
			if err != nil {
				t.Fatalf("eval %s: %v", rule.Decision[0].When, err)
			}
			got, ok := v.(bool)
			if !ok {
				t.Fatalf("eval %s = %T, want bool", rule.Decision[0].When, v)
			}
			if got != tc.want {
				t.Fatalf("eval %s = %v, want %v", rule.Decision[0].When, got, tc.want)
			}
		})
	}
}
