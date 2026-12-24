package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDataChainMutationsEndToEnd 用完整 checker 验证 view↔biz↔data 双向数据链的
// 关键硬约束：悬空引用、类型漂移、缺失必填字段、无消费参数层与 nullable 矛盾都必须让校验失败。
// 这些用例是 view.flows 重构后丢失的旧检查重新接线后的回归锚点。
func TestDataChainMutationsEndToEnd(t *testing.T) {
	root := repoRoot(t)
	baseline := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(baseline, "contracts"))
	if errs := RunWithOptions(baseline, Options{AllowMissingRuleTests: true, SkipCodeLayout: true}); len(errs) != 0 {
		t.Fatalf("baseline contracts rejected: %v", errs)
	}

	const authFlow = "contracts/view/flows/auth.yaml"
	const loginPage = "contracts/view/pages/login.yaml"
	loginStepBlock := "      - id: login\n        summary: \"校验凭据并签发令牌\"\n        kind: backend\n        input:\n          - { id: authType, value: params.authType, description: \"认证方式\" }\n          - { id: identifier, value: params.identifier, description: \"账号标识\" }\n          - { id: password, value: params.password, description: \"密码\" }\n"
	cases := []struct {
		name, file, old, new, wantRule, wantText string
	}{
		{
			name:     "forward flow step input dangling param",
			file:     authFlow,
			old:      "      - id: validate\n        summary: \"校验认证记录、账号状态与锁定\"\n        kind: backend\n        input:\n          - { id: authType, value: params.authType, description: \"认证方式\" }\n          - { id: identifier, value: params.identifier, description: \"账号标识\" }\n",
			new:      "      - id: validate\n        summary: \"校验认证记录、账号状态与锁定\"\n        kind: backend\n        input:\n          - { id: authType, value: params.authType, description: \"认证方式\" }\n          - { id: identifier, value: params.ghost, description: \"账号标识\" }\n",
			wantRule: "flow-step-io", wantText: "input identifier references unknown param ghost",
		},
		{
			name:     "forward flow step input type drift against service field",
			file:     authFlow,
			old:      "      - id: send\n        summary: \"创建并发送验证体\"\n        kind: backend\n        input:\n          - { id: authType, value: params.authType, description: \"认证方式\" }\n          - { id: accountID, value: params.accountID, description: \"目标账号 ID\" }\n",
			new:      "      - id: send\n        summary: \"创建并发送验证体\"\n        kind: backend\n        input:\n          - { id: authType, value: params.authType, description: \"认证方式\" }\n          - { id: accountID, value: params.authType, description: \"目标账号 ID\" }\n",
			wantRule: "flow-step-io", wantText: "input accountID type data.enums.account.enums.AuthType does not match service type _types.customs.Id",
		},
		{
			name:     "forward flow protocol step missing required service field",
			file:     authFlow,
			old:      loginStepBlock,
			new:      "      - id: login\n        summary: \"校验凭据并签发令牌\"\n        kind: backend\n        input:\n          - { id: authType, value: params.authType, description: \"认证方式\" }\n          - { id: password, value: params.password, description: \"密码\" }\n",
			wantRule: "flow-step-io", wantText: "missing required service input identifier",
		},
		{
			name:     "reverse flow return value dangling step output",
			file:     authFlow,
			old:      "value: view.flows.auth.operations.login.steps.login.output.result, nullable: false, description: \"登录结果\" }",
			new:      "value: view.flows.auth.operations.login.steps.login.output.nope, nullable: false, description: \"登录结果\" }",
			wantRule: "flow-step-io", wantText: "return result references unknown step output view.flows.auth.operations.login.steps.login.output.nope",
		},
		{
			name:     "reverse flow step output type drift against service return",
			file:     authFlow,
			old:      "          - { id: result, type: biz.services.auth.schemas.AuthResult, nullable: false, description: \"登录结果\" }\n",
			new:      "          - { id: result, type: _types.basics.string, nullable: false, description: \"登录结果\" }\n",
			wantRule: "flow-step-io", wantText: "output result type _types.basics.string does not match service return biz.services.auth.schemas.AuthResult",
		},
		{
			name:     "flow operation phantom unused param",
			file:     authFlow,
			old:      "      - { id: deviceID, type: _types.basics.string, nullable: true, default: null, description: \"设备标识\", validation: \"可为 null；非 null 时必须为非空字符串且长度不超过 128 个字符。\" }\n    returns:\n      - { id: result, type: biz.services.auth.schemas.AuthResult",
			new:      "      - { id: deviceID, type: _types.basics.string, nullable: true, default: null, description: \"设备标识\", validation: \"可为 null；非 null 时必须为非空字符串且长度不超过 128 个字符。\" }\n      - { id: ghostParam, type: _types.basics.string, description: \"幽灵参数\", validation: \"幽灵参数\" }\n    returns:\n      - { id: result, type: biz.services.auth.schemas.AuthResult",
			wantRule: "flow-step-io", wantText: "operation param ghostParam is not consumed by any step",
		},
		{
			name:     "flow operation default null requires nullable",
			file:     authFlow,
			old:      "      - { id: password, type: _types.basics.string, nullable: true, default: null, description: \"密码\", validation: \"可为 null；非 null 时必须为非空字符串；密码登录必须提供密码并满足密码强度策略。\" }\n",
			new:      "      - { id: password, type: _types.basics.string, nullable: false, default: null, description: \"密码\", validation: \"可为 null；非 null 时必须为非空字符串；密码登录必须提供密码并满足密码强度策略。\" }\n",
			wantRule: "schema.type", wantText: "default null requires nullable: true",
		},
		{
			name:     "reverse page action return value type drift",
			file:     loginPage,
			old:      "      - { id: result, type: biz.services.auth.schemas.AuthResult, value: view.pages.login.actions.submit.steps.call.output.result, nullable: false, description: \"动作产出 result\" }\n",
			new:      "      - { id: result, type: biz.services.auth.schemas.AuthResult, value: view.pages.login.actions.submit.steps.readDevice.output.deviceID, nullable: false, description: \"动作产出 result\" }\n",
			wantRule: "page-returns", wantText: "return result type biz.services.auth.schemas.AuthResult does not match value view.pages.login.actions.submit.steps.readDevice.output.deviceID type _types.basics.string",
		},
		{
			name:     "page action default null requires nullable",
			file:     loginPage,
			old:      "  submit:\n    summary: \"登录\"\n    params:\n      - { id: authType, type: data.enums.account.enums.AuthType, nullable: false, description: \"表单字段 auth_type\" }\n",
			new:      "  submit:\n    summary: \"登录\"\n    params:\n      - { id: authType, type: data.enums.account.enums.AuthType, nullable: false, default: null, description: \"表单字段 auth_type\" }\n",
			wantRule: "schema.type", wantText: ".actions.submit.params.authType: default null requires nullable: true",
		},
		{
			name:     "page source field default type incompatible",
			file:     loginPage,
			old:      "          - { id: password, description: \"密码\", value: biz.services.auth.schemas.LoginInput.password, type: _types.basics.string, nullable: true, edit: true, validation: \"可空；填写时必须为文本，不能只包含空白字符，并满足字段长度与格式要求。\", autocomplete: current-password, secret: true }\n",
			new:      "          - { id: password, description: \"密码\", value: biz.services.auth.schemas.LoginInput.password, type: _types.basics.string, nullable: true, default: 42, edit: true, validation: \"可空；填写时必须为文本，不能只包含空白字符，并满足字段长度与格式要求。\", autocomplete: current-password, secret: true }\n",
			wantRule: "schema.type", wantText: "default 42 is not compatible with _types.basics.string",
		},
		{
			name:     "forward page when step input dangling output field",
			file:     "contracts/view/pages/account_list.yaml",
			old:      "          - { id: status, value: view.pages.account_list.actions.loadList.steps.load.output.page.items.status, description: \"输入 status\" }\n",
			new:      "          - { id: status, value: view.pages.account_list.actions.loadList.steps.load.output.page.items.ghost, description: \"输入 status\" }\n",
			wantRule: "page-action-steps", wantText: "input status value view.pages.account_list.actions.loadList.steps.load.output.page.items.ghost is not a resolvable view source",
		},
		{
			name:     "forward page action call input dangling param",
			file:     "contracts/view/pages/account_detail.yaml",
			old:      "        kind: actions\n        summary: \"调用加载详情动作\"\n        input:\n          - { id: id, value: params.id, description: \"账号 ID\" }\n",
			new:      "        kind: actions\n        summary: \"调用加载详情动作\"\n        input:\n          - { id: id, value: params.ghost, description: \"账号 ID\" }\n",
			wantRule: "page-action-steps", wantText: "input id value params.ghost is not a resolvable view source",
		},
		{
			name:     "forward page list projection field type drift",
			file:     "contracts/view/pages/attachment_list.yaml",
			old:      "        kind: operations\n        summary: \"调用删除接口\"\n        input:\n          - { id: id, value: view.pages.attachment_list.actions.loadList.steps.load.output.page.items.id, description: \"输入 id\" }\n",
			new:      "        kind: operations\n        summary: \"调用删除接口\"\n        input:\n          - { id: id, value: view.pages.attachment_list.actions.loadList.steps.load.output.page.items.status, description: \"输入 id\" }\n",
			wantRule: "page-params", wantText: "input id type data.enums.common.enums.AttachmentStatus does not match operation param id type _types.customs.Id",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
			path := filepath.Join(tmp, tc.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), tc.old) {
				t.Fatalf("mutation anchor not found in %s: %q", tc.file, tc.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), tc.old, tc.new, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
			got := strings.Join(errs, "\n")
			if !strings.Contains(got, "["+tc.wantRule+"]") || !strings.Contains(got, tc.wantText) {
				t.Fatalf("want [%s] containing %q, got:\n%s", tc.wantRule, tc.wantText, got)
			}
		})
	}
}

// TestServiceParamFieldTypesUsesFlowCamelNames 校验 service 入参对象字段按 flow 的
// lowerCamel 名称索引，避免 auth_type 与 authType 之间出现无校验漂移。
func TestServiceParamFieldTypesUsesFlowCamelNames(t *testing.T) {
	c := &Checker{
		valueTypes: testValueTypes(),
		methodTypeDefs: map[string]map[string]any{
			"biz.services.x.schemas.Input": {
				"properties": []any{
					map[string]any{"id": "auth_type", "schema": map[string]any{"type": "data.enums.account.enums.AuthType"}, "required": true},
					map[string]any{"id": "account_id", "schema": map[string]any{"type": "_types.customs.Id"}, "required": true},
				},
			},
		},
	}
	fields := c.serviceParamFieldTypes(map[string]string{"input": "biz.services.x.schemas.Input"})
	if fields["authType"] != "data.enums.account.enums.AuthType" || fields["accountID"] != "_types.customs.Id" {
		t.Fatalf("service fields must be indexed by flow lowerCamel names, got %v", fields)
	}
	if _, exists := fields["auth_type"]; exists {
		t.Fatalf("service fields must not expose raw snake_case flow names, got %v", fields)
	}
}
