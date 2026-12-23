package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestServiceRuleReferenceAndAnchor 校验 cap.services 规则引用的悬空与 used_by 漂移。
func TestServiceRuleReferenceAndAnchor(t *testing.T) {
	c := &Checker{serviceRuleIDs: map[string]bool{"cap.services.x.rules.r1": true}, serviceRuleUsedBy: map[string]map[string]bool{}}
	doc := map[string]any{
		"returns": []any{},
		"steps": []any{map[string]any{
			"id": "t", "kind": "logic", "summary": "x",
			"rules":  []any{"cap.services.x.rules.missing"},
			"output": []any{}, "errors": []any{},
		}},
	}
	c.checkServiceItem(doc, "f", "cap.services.x.services.get", "x",
		map[string]serviceMeta{}, c.serviceRuleIDs, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-rule-ref]") {
		t.Fatalf("unknown service rule not reported: %v", c.errs)
	}

	root := t.TempDir()
	path := filepath.Join(root, "contracts/capabilities/services/x.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`id: cap.services.x
rules:
  - id: r1
    summary: "x"
    used_by: []
`), 0o644); err != nil {
		t.Fatal(err)
	}
	c = &Checker{root: root, serviceRuleUsedBy: map[string]map[string]bool{
		"cap.services.x.rules.r1": {"cap.services.x.services.get.steps.t": true},
	}}
	c.checkServiceRuleAnchors(&Schema{Targets: Targets{Dir: "contracts/capabilities/services", Glob: "*.yaml"}})
	if !strings.Contains(strings.Join(c.errs, "\n"), "[service-rule-anchor]") {
		t.Fatalf("stale service rule used_by not reported: %v", c.errs)
	}
}

// TestServiceWhenDescriptionIsSoftConstraint 校验 when 分支不再承载可执行表达式。
func TestServiceWhenDescriptionIsSoftConstraint(t *testing.T) {
	whenStep := func(description string) map[string]any {
		branch := map[string]any{"inputs": []any{"flag"}, "goto": "$end"}
		if description != "" {
			branch["description"] = description
		}
		return map[string]any{
			"id": "branch", "kind": "when", "summary": "x",
			"input": []any{map[string]any{"id": "flag", "value": "params.flag", "description": "开关"}},
			"when":  []any{branch},
			"rules": []any{}, "output": []any{}, "errors": []any{}, "goto": "$end",
		}
	}
	run := func(step map[string]any) string {
		c := &Checker{}
		doc := map[string]any{
			"summary": "x",
			"params": []any{
				map[string]any{"id": "ctx", "type": "context.Context"},
				map[string]any{"id": "flag", "type": "_types.basics.boolean"},
			},
			"returns": []any{},
			"steps":   []any{step},
		}
		c.checkServiceItem(doc, "f", "cap.services.x.services.run", "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	if got := run(whenStep("开关为真时进入该分支")); strings.Contains(got, "service-when") {
		t.Fatalf("valid description-only when reported: %s", got)
	}
	if got := run(whenStep("")); !strings.Contains(got, "[service-when-shape]") {
		t.Fatalf("missing when description not reported: %s", got)
	}
}

// TestServiceIDCaseAndParamValidation 校验 service id 按 kind 的首字母大小写，
// 以及 params.validation 的必填与 protocol 非占位约束。
func TestServiceIDCaseAndParamValidation(t *testing.T) {
	makeDoc := func(kind, id, validation string) map[string]any {
		return map[string]any{
			"id": id, "kind": kind, "summary": "x",
			"params": []any{map[string]any{
				"id": "input", "type": "_types.basics.string", "description": "输入",
				"validation": validation,
			}},
			"returns": []any{},
			"steps":   []any{},
		}
	}
	run := func(doc map[string]any) string {
		c := &Checker{}
		c.checkServiceItem(doc, "f", "cap.services.x.services."+doc["id"].(string), "x",
			map[string]serviceMeta{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
		return strings.Join(c.errs, "\n")
	}
	valid := map[string]string{"protocol": "Get", "public": "List", "internal": "helper"}
	for kind, id := range valid {
		if got := run(makeDoc(kind, id, "必须为非空字符串并校验格式")); strings.Contains(got, "service-kind") || strings.Contains(got, "service-param-validation") {
			t.Fatalf("%s service %s rejected: %s", kind, id, got)
		}
	}
	if got := run(makeDoc("protocol", "get", "必须为非空字符串")); !strings.Contains(got, "[service-kind]") || !strings.Contains(got, "PascalCase") {
		t.Fatalf("protocol service lowercase id not reported: %s", got)
	}
	if got := run(makeDoc("public", "list", "必须为非空字符串")); !strings.Contains(got, "[service-kind]") {
		t.Fatalf("public service lowercase id not reported: %s", got)
	}
	if got := run(makeDoc("internal", "Helper", "必须为非空字符串")); !strings.Contains(got, "[service-kind]") || !strings.Contains(got, "lowerCamelCase") {
		t.Fatalf("internal service uppercase id not reported: %s", got)
	}
	if got := run(makeDoc("protocol", "Bind_password", "必须为非空字符串")); !strings.Contains(got, "[service-kind]") || !strings.Contains(got, "without underscores") {
		t.Fatalf("underscored protocol service id not reported: %s", got)
	}
	if got := run(makeDoc("internal", "record_login_success", "必须为非空字符串")); !strings.Contains(got, "[service-kind]") {
		t.Fatalf("underscored internal service id not reported: %s", got)
	}
	if got := run(makeDoc("protocol", "Get", "")); !strings.Contains(got, "[service-param-validation]") {
		t.Fatalf("missing validation not reported: %s", got)
	}
	if got := run(makeDoc("protocol", "Get", "TODO: 待补充")); !strings.Contains(got, "[service-param-validation]") || !strings.Contains(got, "placeholder") {
		t.Fatalf("protocol placeholder validation not reported: %s", got)
	}
	if got := run(makeDoc("public", "List", "")); !strings.Contains(got, "[service-param-validation]") {
		t.Fatalf("empty validation not reported on public service: %s", got)
	}
}

// TestHTTPBindingEnumUsedBy 锁住认证状态枚举经 service schema 进入 HTTP used_by 的引用链。
func TestHTTPBindingEnumUsedBy(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "contracts/data/enums/account.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	block := func(id string) string {
		start := strings.Index(s, "- id: "+id+"\n")
		if start < 0 {
			t.Fatalf("enum %s not found", id)
		}
		rest := s[start+len("- id: "+id+"\n"):]
		if end := strings.Index(rest, "\n  - id: "); end >= 0 {
			rest = rest[:end]
		}
		return rest
	}
	for _, want := range []string{
		"cap.protocols.http.auth.paths.admin.v1.auth/bind/password.post",
	} {
		if !strings.Contains(block("AuthPwdStatus"), want) {
			t.Fatalf("auth_pwd_status.used_by missing %s", want)
		}
	}
	for _, want := range []string{
		"cap.protocols.http.auth.paths.admin.v1.auth/bind/email.post",
		"cap.protocols.http.auth.paths.admin.v1.auth/bind/phone.post",
	} {
		if !strings.Contains(block("AuthContactStatus"), want) {
			t.Fatalf("auth_contact_status.used_by missing %s", want)
		}
	}
}

// TestHTTPRequestBodyFieldsRejected 验证 HTTP request.body 不再允许内联 fields，必须引用 service schema。
func TestHTTPRequestBodyFieldsRejected(t *testing.T) {
	root := t.TempDir()
	copyTree(t, filepath.Join(repoRoot(t), "contracts"), filepath.Join(root, "contracts"))
	path := filepath.Join(root, "contracts/capabilities/protocols/http/auth.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := "body: { kind: json, type: cap.services.auth.schemas.LoginInput, to: cap.services.auth.services.Login.params.input }"
	if !strings.Contains(string(b), old) {
		t.Fatalf("fixture anchor not found")
	}
	updated := strings.Replace(string(b), old, strings.TrimSuffix(old, " }")+", fields: [] }", 1)
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range RunWithOptions(root, Options{AllowMissingRuleTests: true, SkipCodeLayout: true}) {
		if strings.Contains(e, "request.body") && strings.Contains(e, "fields") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("request.body.fields was not rejected")
	}
}
