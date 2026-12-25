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
			name:     "forward flow protocol step missing required protocol field",
			file:     authFlow,
			old:      loginStepBlock,
			new:      "      - id: login\n        summary: \"校验凭据并签发令牌\"\n        kind: backend\n        input:\n          - { id: authType, value: params.authType, description: \"认证方式\" }\n          - { id: password, value: params.password, description: \"密码\" }\n",
			wantRule: "flow-step-protocol", wantText: "missing required protocol input identifier",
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
		{
			name:     "route path param must exist in page info params",
			file:     "contracts/view/pages/account_detail.yaml",
			old:      "      - { id: id, type: _types.customs.Id, required: true, description: \"账号 ID\" }\n",
			new:      "      - { id: id, type: _types.customs.Id, required: true, description: \"账号 ID\" }\n      - { id: ghost, type: _types.customs.Id, required: false, description: \"幽灵页面参数\" }\n",
			wantRule: "page-structure", wantText: "view.pages.account_detail.info.params.default declares ghost which is not a :param of route path /account/:id",
		},
		{
			name:     "initializer action must accept page info params",
			file:     "contracts/view/pages/account_detail.yaml",
			old:      "      - { id: id, type: _types.customs.Id, nullable: false, description: \"页面参数 id\" }\n",
			new:      "      - { id: id, type: _types.basics.string, nullable: false, description: \"页面参数 id\" }\n",
			wantRule: "page-structure", wantText: "initializer action loadDetail param id type _types.basics.string does not match page param type _types.customs.Id",
		},
		{
			name:     "uninitialized page info param is phantom input",
			file:     "contracts/view/pages/dictionary_import.yaml",
			old:      "  name: DictionaryImportPage\n  routes:\n",
			new:      "  name: DictionaryImportPage\n  params:\n    default:\n      - { id: ghost, type: _types.customs.Id, required: false, description: \"幽灵页面参数\" }\n  routes:\n",
			wantRule: "page-params", wantText: "page param default.ghost is not consumed by any initializer, action step input, or widget bind",
		},
		{
			name:     "page out output requires same-id input source",
			file:     "contracts/view/pages/dictionary_create.yaml",
			old:      "        input:\n          - { id: id, value: view.pages.dictionary_create.actions.submit.steps.call.output.dictionary.id, description: \"输入 id\" }\n          - { id: code, value: params.code, description: \"输入 code\" }\n        output:\n          - { id: id, type: _types.customs.Id, nullable: false }\n          - { id: code, type: _types.basics.string, nullable: false }\n",
			new:      "        input: [ ]\n        output:\n          - { id: id, type: _types.customs.Id, nullable: false }\n          - { id: code, type: _types.basics.string, nullable: false }\n",
			wantRule: "page-returns", wantText: "page_out output id must have a same-id step input carrying the return value",
		},
		{
			name:     "page step output must be consumed",
			file:     "contracts/view/pages/account_detail.yaml",
			old:      "        input:\n          - { id: id, value: params.id, description: \"账号 ID\" }\n        output: [ ]\n        errors:\n          - error: plug.errors.account.errors.AccountNotFound\n            code: 60001\n            show: { kind: alert, title: \"账号不存在\", target: view.popups.common_alert }\n            sources:\n              - view.pages.account_detail.actions.loadDetail.steps.load\n",
			new:      "        input:\n          - { id: id, value: params.id, description: \"账号 ID\" }\n        output:\n          - { id: account, type: data.entities.account, nullable: false, description: \"幽灵产出\" }\n        errors:\n          - error: plug.errors.account.errors.AccountNotFound\n            code: 60001\n            show: { kind: alert, title: \"账号不存在\", target: view.popups.common_alert }\n            sources:\n              - view.pages.account_detail.actions.loadDetail.steps.load\n",
			wantRule: "page-action-steps", wantText: "output account is not consumed by any later step input or action return",
		},
		{
			name:     "info return must be produced by out step",
			file:     "contracts/view/pages/dictionary_create.yaml",
			old:      "      - { id: code, type: _types.basics.string, required: true, description: \"新建字典编码\" }\n",
			new:      "      - { id: code, type: _types.basics.string, required: true, description: \"新建字典编码\" }\n      - { id: ghost, type: _types.basics.string, required: false, description: \"幽灵页面返参\" }\n",
			wantRule: "page-returns", wantText: "info returns default.ghost is not produced by any page_out step",
		},
		{
			name:     "required protocol path input must be covered",
			file:     "contracts/view/flows/account.yaml",
			old:      "      - id: read\n        summary: \"读取账号\"\n        kind: backend\n        input:\n          - { id: id, value: params.id, description: \"账号 ID\" }\n",
			new:      "      - id: read\n        summary: \"读取账号\"\n        kind: backend\n        input: [ ]\n",
			wantRule: "flow-step-protocol", wantText: "missing required protocol input id",
		},
		{
			name:     "required protocol body input must be covered",
			file:     "contracts/view/flows/dictionary.yaml",
			old:      "        input:\n          - { id: id, value: params.id, description: \"字典 ID\" }\n          - { id: parentID, value: params.parentID, description: \"新父节点 ID\" }\n        output:\n          - { id: dictionary, type: data.entities.dictionary, nullable: false, description: \"移动后的字典\" }\n",
			new:      "        input:\n          - { id: id, value: params.id, description: \"字典 ID\" }\n        output:\n          - { id: dictionary, type: data.entities.dictionary, nullable: false, description: \"移动后的字典\" }\n",
			wantRule: "flow-step-protocol", wantText: "missing required protocol input input",
		},
		{
			name:     "flow input must be mapped by protocol request",
			file:     "contracts/biz/protocols/http/attachment.yaml",
			old:      "              - { name: purpose, required: false, type: _types.basics.string, description: \"用途过滤\", to: biz.services.attachment.services.List.params.purpose }\n",
			new:      "",
			wantRule: "flow-step-protocol", wantText: "input purpose is not exposed by protocol biz.protocols.http.attachment.paths.admin.v1.attachment.get",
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

// TestFlowStepMustCoverRequiredProtocolQuery 用两个文件的联动变异验证：
// HTTP query 从可选变为必填后，flow backend step 不能再省略对应输入。
func TestFlowStepMustCoverRequiredProtocolQuery(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	edits := []struct {
		file, old, new string
	}{
		{
			"contracts/biz/protocols/http/account.yaml",
			"- { name: status, required: false, type: data.enums.account.enums.AccountStatus, description: \"账号状态过滤\", to: biz.services.account.services.List.params.status }",
			"- { name: status, type: data.enums.account.enums.AccountStatus, description: \"账号状态过滤\", to: biz.services.account.services.List.params.status }",
		},
		{
			"contracts/view/flows/account.yaml",
			"        summary: \"读取账号分页\"\n        kind: backend\n        input:\n          - { id: status, value: params.status, description: \"状态筛选\" }\n          - { id: offset, value: params.offset, description: \"分页偏移\" }\n",
			"        summary: \"读取账号分页\"\n        kind: backend\n        input:\n          - { id: offset, value: params.offset, description: \"分页偏移\" }\n",
		},
	}
	for _, edit := range edits {
		path := filepath.Join(tmp, edit.file)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), edit.old) {
			t.Fatalf("mutation anchor not found in %s: %q", edit.file, edit.old)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit.old, edit.new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	if got := strings.Join(errs, "\n"); !strings.Contains(got, "[flow-step-protocol]") || !strings.Contains(got, "missing required protocol input status") {
		t.Fatalf("want flow-step-protocol missing required protocol input status, got:\n%s", got)
	}
}

// TestProtocolMissingInputIsReportedOnce 确认同一缺失的协议必填输入不再同时由
// flow-step-io 与 flow-step-protocol 重复报告。
func TestProtocolMissingInputIsReportedOnce(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	path := filepath.Join(tmp, "contracts/view/flows/account.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := "      - id: read\n        summary: \"读取账号\"\n        kind: backend\n        input:\n          - { id: id, value: params.id, description: \"账号 ID\" }\n"
	new := "      - id: read\n        summary: \"读取账号\"\n        kind: backend\n        input: [ ]\n"
	if !strings.Contains(string(data), old) {
		t.Fatalf("mutation anchor not found: %q", old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	got := strings.Join(errs, "\n")
	if n := strings.Count(got, "missing required protocol input id"); n != 1 {
		t.Fatalf("protocol missing input id reported %d times, want 1:\n%s", n, got)
	}
	if strings.Contains(got, "missing required service input id") {
		t.Fatalf("duplicate flow-step-io missing service input id remained:\n%s", got)
	}
}

// TestServiceOnlyMissingInputStaysFlowStepIO 验证分工的另一半：service 必填但协议
// 未要求必填的输入仍由 flow-step-io 报告，不会被去重逻辑误吞。
func TestServiceOnlyMissingInputStaysFlowStepIO(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	edits := []struct {
		file, old, new string
	}{
		{
			"contracts/biz/services/account.yaml",
			"- { id: status, type: data.enums.account.enums.AccountStatus, nullable: true, description: \"状态\", validation: \"可为 null；非 null 时必须满足：必须为 data.enums.account.enums.AccountStatus 已声明的合法枚举值之一。\" }",
			"- { id: status, type: data.enums.account.enums.AccountStatus, description: \"状态\", validation: \"不得为 null；必须为 data.enums.account.enums.AccountStatus 已声明的合法枚举值之一。\" }",
		},
		{
			"contracts/view/flows/account.yaml",
			"        summary: \"读取账号分页\"\n        kind: backend\n        input:\n          - { id: status, value: params.status, description: \"状态筛选\" }\n          - { id: offset, value: params.offset, description: \"分页偏移\" }\n",
			"        summary: \"读取账号分页\"\n        kind: backend\n        input:\n          - { id: offset, value: params.offset, description: \"分页偏移\" }\n",
		},
	}
	for _, edit := range edits {
		path := filepath.Join(tmp, edit.file)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), edit.old) {
			t.Fatalf("mutation anchor not found in %s: %q", edit.file, edit.old)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit.old, edit.new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "[flow-step-io]") || !strings.Contains(got, "missing required service input status") {
		t.Fatalf("want flow-step-io missing required service input status, got:\n%s", got)
	}
	if strings.Contains(got, "missing required protocol input status") {
		t.Fatalf("protocol check must not report an optional-query service requirement, got:\n%s", got)
	}
}

// TestFlowStepMustCoverRequiredProtocolHeader 通过注册自定义 client header 并映射到
// 可选 service 参数，端到端验证 required header 的 to 映射进入 flow 输入覆盖校验。
func TestFlowStepMustCoverRequiredProtocolHeader(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	edits := []struct {
		file, old, new string
	}{
		{
			"contracts/plug/protocol/http/request.yaml",
			"  - { name: Accept, source: client, cors: true, enum: [ application/json, text/plain, application/octet-stream ], description: \"可选；声明客户端可接受的响应媒体类型，值只能取本项 enum（与 header_values.accepts 双向一致）且覆盖响应 Content-Type\" }\n",
			"  - { name: Accept, source: client, cors: true, enum: [ application/json, text/plain, application/octet-stream ], description: \"可选；声明客户端可接受的响应媒体类型，值只能取本项 enum（与 header_values.accepts 双向一致）且覆盖响应 Content-Type\" }\n  - { name: X-Account-Status, source: client, cors: true, description: \"按账号状态过滤\" }\n",
		},
		{
			"contracts/biz/protocols/http/account.yaml",
			"              - { name: Accept, required: false, value: application/json, description: \"期望响应媒体类型\" }\n            query:\n              - { name: status, required: false, type: data.enums.account.enums.AccountStatus, description: \"账号状态过滤\", to: biz.services.account.services.List.params.status }\n",
			"              - { name: Accept, required: false, value: application/json, description: \"期望响应媒体类型\" }\n              - { name: X-Account-Status, type: data.enums.account.enums.AccountStatus, description: \"账号状态请求头\", to: biz.services.account.services.List.params.status }\n            query:\n              - { name: status, required: false, type: data.enums.account.enums.AccountStatus, description: \"账号状态过滤\", to: biz.services.account.services.List.params.status }\n",
		},
		{
			"contracts/view/flows/account.yaml",
			"        summary: \"读取账号分页\"\n        kind: backend\n        input:\n          - { id: status, value: params.status, description: \"状态筛选\" }\n          - { id: offset, value: params.offset, description: \"分页偏移\" }\n",
			"        summary: \"读取账号分页\"\n        kind: backend\n        input:\n          - { id: offset, value: params.offset, description: \"分页偏移\" }\n",
		},
	}
	for _, edit := range edits {
		path := filepath.Join(tmp, edit.file)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), edit.old) {
			t.Fatalf("mutation anchor not found in %s: %q", edit.file, edit.old)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit.old, edit.new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "[flow-step-protocol]") || !strings.Contains(got, "missing required protocol input status") {
		t.Fatalf("want flow-step-protocol missing required protocol input status, got:\n%s", got)
	}
	if strings.Contains(got, "missing required service input status") {
		t.Fatalf("optional service param must not produce flow-step-io duplicate, got:\n%s", got)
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
