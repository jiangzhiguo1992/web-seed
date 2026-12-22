package check

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type contractMutationCase struct {
	name     string
	file     string
	old      string
	new      string
	wantRule string
	wantText string
}

// TestContractRuleMutationsEndToEnd 在完整 contracts 副本上做破坏性变更，
// 通过完整 checker 验证关键硬约束确实接入契约数据流。
func TestContractRuleMutationsEndToEnd(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	baseline := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(baseline, "contracts"))
	if errs := RunWithOptions(baseline, Options{AllowMissingRuleTests: true, SkipCodeLayout: true}); len(errs) != 0 {
		t.Fatalf("baseline contracts rejected: %v", errs)
	}
	cases := []contractMutationCase{
		{
			name:     "cross module error reference in description",
			file:     "contracts/platform/errors/account.yaml",
			old:      "do_not:\n  - \"账号错误与认证错误同属 account；认证失败不要暴露账号是否存在\"",
			new:      "do_not:\n  - \"账号错误与认证错误同属 account；认证失败不要暴露账号是否存在\"\n  - \"平台错误 platform.errors.common.errors.DictionaryInvalid\"",
			wantRule: "error-ref-owner",
			wantText: "platform.errors.common.errors.DictionaryInvalid",
		},
		{
			name:     "cross module i18n reference in description",
			file:     "contracts/capabilities/services/account.yaml",
			old:      "  - \"写操作前必须先完成校验；不要把校验逻辑放在写查询之后\"",
			new:      "  - \"写操作前必须先完成校验；不要把校验逻辑放在写查询之后 platform.i18n.common.strings.Dictionary.Invalid\"",
			wantRule: "i18n-ref-owner",
			wantText: "platform.i18n.common.strings.Dictionary.Invalid",
		},
		{
			name:     "accept source must be client",
			file:     "contracts/platform/protocol/http/request.yaml",
			old:      "{ name: Accept, source: client, cors: true",
			new:      "{ name: Accept, source: server, cors: true",
			wantRule: "http-headers",
			wantText: "Accept source must be client",
		},
		{
			name:     "response content type must be accepted by request accept",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "{ name: Accept, required: false, value: application/json, description: \"期望响应媒体类型\" }",
			new:      "{ name: Accept, required: false, value: text/plain, description: \"期望响应媒体类型\" }",
			wantRule: "http-headers",
			wantText: "response Content-Type application/json is not accepted by request Accept",
		},
		{
			name:     "response Content-Type must come from shared content-types table",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "            201:\n              - headers:\n                  - { name: Content-Type, value: application/json, description: \"响应体媒体类型\" }",
			new:      "            201:\n              - headers:\n                  - { name: Content-Type, value: text/html, description: \"响应体媒体类型\" }",
			wantRule: "http-headers",
			wantText: "response.201[0].headers[0]: Content-Type text/html is not in platform.protocol.http.response.headers[Content-Type].enum",
		},
		{
			name:     "response content type must match data kind",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "                data: { kind: json, type: data.entities.account",
			new:      "                data: { kind: text, type: data.entities.account",
			wantRule: "http-headers",
			wantText: "must equal body kind media type",
		},
		{
			name:     "response msg must equal wire error i18n",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "{ code: 60002, msg: platform.i18n.account.strings.NumberTaken }",
			new:      "{ code: 60002, msg: platform.i18n.account.strings.NotFound }",
			wantRule: "http-errors",
			wantText: "must equal platform.i18n.account.strings.NumberTaken",
		},
		{
			name:     "wire error requires http code",
			file:     "contracts/platform/protocol/http/response.yaml",
			old:      "  platform.errors.account.errors.AccountNumberInvalid: { code: 60003, status: 422 }\n",
			new:      "",
			wantRule: "http-error-codes",
			wantText: "wire error platform.errors.account.errors.AccountNumberInvalid has no errors entry",
		},
		{
			name:     "backend error must not be returned by flow",
			file:     "contracts/features/flows/account.yaml",
			old:      "          - error: platform.errors.account.errors.AccountNumberTaken\n            code: 60002\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.409",
			new:      "          - error: platform.errors.account.errors.AccountNotifierUnavailable\n            code: 60002\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.409",
			wantRule: "error-kind",
			wantText: "backend error platform.errors.account.errors.AccountNotifierUnavailable",
		},
		{
			name:     "frontend error must not be returned by backend step",
			file:     "contracts/features/flows/account.yaml",
			old:      "          - error: platform.errors.account.errors.AccountNumberInvalid\n            code: 60003\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.422",
			new:      "          - error: platform.errors.account.errors.AccountUserIdInvalid\n            code: 60003\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.422",
			wantRule: "error-kind",
			wantText: "frontend error platform.errors.account.errors.AccountUserIdInvalid",
		},
		{
			name:     "201 response requires Location",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "                  - { name: Location, required: true, type: _types.basics.string, description: \"新账号资源地址\" }\n",
			new:      "",
			wantRule: "http-headers",
			wantText: "201 response must declare Location header",
		},
		{
			name:     "201 Location must be required",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "name: Location, required: true, type: _types.basics.string",
			new:      "name: Location, required: false, type: _types.basics.string",
			wantRule: "http-headers",
			wantText: "201 response Location must be required",
		},
		{
			name:     "platform response must register Deprecation and Sunset",
			file:     "contracts/platform/protocol/http/response.yaml",
			old:      "  - { name: Deprecation, source: server, cors: true, description: \"deprecated operation 的 2xx 响应必填；非 2xx 平台组件不携带\" }\n",
			new:      "",
			wantRule: "http-headers",
			wantText: "response headers must register Deprecation",
		},
		{
			name:     "deprecated operation requires Deprecation and Sunset",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "stability: draft",
			new:      "stability: deprecated",
			wantRule: "http-headers",
			wantText: "deprecated operation 2xx response must declare Deprecation header",
		},
		{
			name:     "platform response must register Retry-After",
			file:     "contracts/platform/protocol/http/response.yaml",
			old:      "  - { name: Retry-After, source: server, cors: true, description: \"423/429/503 必填，由平台响应组件自动注入；423 锁定、429 限流、503 不可用\" }\n",
			new:      "",
			wantRule: "http-headers",
			wantText: "response headers must register Retry-After",
		},
		{
			name:     "config-cross requires parseable duration default",
			file:     "contracts/platform/configs.yaml",
			old:      "id: access_ttl, description: \"access JWT 有效期；必须小于 refresh_ttl\", kind: duration, default: \"15m\", persist: public",
			new:      "id: access_ttl, description: \"access JWT 有效期；必须小于 refresh_ttl\", kind: duration, persist: public",
			wantRule: "config-cross",
			wantText: "backend.security.auth.access_ttl must declare a parseable duration default",
		},
		{
			name:     "log aspect fields must be unique inside a group",
			file:     "contracts/platform/logs.yaml",
			old:      "  queries:\n",
			new:      "  queries:\n    - { id: query, type: _types.basics.string, pii: false }\n",
			wantRule: "schema.unique",
			wantText: `duplicate "query"`,
		},
		{
			name:     "backend message must be ASCII English",
			file:     "contracts/platform/errors/account.yaml",
			old:      "    message: \"Account deletion notifier unavailable\"",
			new:      "    message: \"Account déletion notifier unavailable\"",
			wantRule: "error-entry-no-cjk",
			wantText: "field message must be ASCII English developer wording",
		},
		{
			name:     "i18n fallback must equal default locale",
			file:     "contracts/platform/i18n/_base.yaml",
			old:      "fallback: zh-CN",
			new:      "fallback: en",
			wantRule: "i18n-refs",
			wantText: "fallback en must equal default_locale zh-CN",
		},
		{
			name:     "response headers must be unique case-insensitively",
			file:     "contracts/platform/protocol/http/response.yaml",
			old:      "  - { name: Content-Type, source: server, cors: false, enum: [ application/json, text/plain, application/octet-stream ], description: \"有 body 时必填；值只能取本项 enum（与 platform.protocol.http.request.header_values.content-types 中非 form/multipart 项双向一致）且 kind 等于响应 body.kind\" }\n",
			new:      "  - { name: Content-Type, source: server, cors: false, enum: [ application/json, text/plain, application/octet-stream ], description: \"有 body 时必填；值只能取本项 enum（与 platform.protocol.http.request.header_values.content-types 中非 form/multipart 项双向一致）且 kind 等于响应 body.kind\" }\n  - { name: content-type, source: server, cors: false, enum: [ application/json ], description: \"dup\" }\n",
			wantRule: "http-headers",
			wantText: "headers duplicate response header content-type",
		},
		{
			name:     "inits frontend flow must be unique per client",
			file:     "contracts/platform/inits.yaml",
			old:      "    - { id: _profile, summary: \"调用认证流程恢复当前账号\", flow: feature.flows.auth.operations.profile }",
			new:      "    - { id: _profile, summary: \"调用认证流程恢复当前账号\", flow: feature.flows.auth.operations.profile }\n    - { id: profile2, summary: \"重复恢复当前账号\", flow: feature.flows.auth.operations.profile }",
			wantRule: "inits-structure",
			wantText: "duplicate frontend flow",
		},
		{
			name:     "inits methods must not declare params",
			file:     "contracts/platform/inits.yaml",
			old:      "  - { id: initLogging, summary: \"初始化结构化日志\", rule: \"初始化结构化日志，加载日志级别与输出配置\" }",
			new:      "  - { id: initLogging, summary: \"初始化结构化日志\", rule: \"初始化结构化日志，加载日志级别与输出配置\", params: [ ] }",
			wantRule: "inits-params",
			wantText: "backend method initLogging must not declare params",
		},
		{
			name:     "access record optional must not overlap required",
			file:     "contracts/platform/access.yaml",
			old:      "      optional:\n        - before\n        - after",
			new:      "      optional:\n        - event_id\n        - before\n        - after",
			wantRule: "audit-policy",
			wantText: "records.fields.backend.optional field event_id must not duplicate required",
		},
		{
			name:     "access audit storage used_by must not omit audited table user",
			file:     "contracts/platform/access.yaml",
			old:      "      used_by:\n        - accountDeleteBroadcast",
			new:      "      used_by: [ ]",
			wantRule: "access-audit-storage",
			wantText: "used_by is missing audit \"accountDeleteBroadcast\"",
		},
		{
			name:     "access audit backend protocol must be non-GET",
			file:     "contracts/platform/access.yaml",
			old:      "protocol: cap.protocols.http.account.paths.admin.v1.account.post",
			new:      "protocol: cap.protocols.http.account.paths.admin.v1.account.get",
			wantRule: "access-audit",
			wantText: "must be a non-GET HTTP operation",
		},
		{
			name:     "access limit protocol must be a concrete HTTP operation id",
			file:     "contracts/platform/access.yaml",
			old:      "protocols: [ cap.protocols.http.account.paths.admin.v1.account.get, cap.protocols.http.account.paths.admin.v1.account.post",
			new:      "protocols: [ cap.protocols.http.account, cap.protocols.http.account.paths.admin.v1.account.get, cap.protocols.http.account.paths.admin.v1.account.post",
			wantRule: "schema.pattern",
			wantText: "does not match",
		},
		{
			name:     "permission requirement protocol must reference an existing HTTP operation",
			file:     "contracts/platform/rbac.yaml",
			old:      "protocol: 'cap.protocols.http.account.paths.admin.v1.account.post', permissions: [ platform.rbac.permissions.accountCreate ]",
			new:      "protocol: 'cap.protocols.http.account.paths.admin.v1.account.missing', permissions: [ platform.rbac.permissions.accountCreate ]",
			wantRule: "permission-requirement-sync",
			wantText: "references unknown HTTP operation",
		},
		{
			name:     "permission used_count must equal requirement references",
			file:     "contracts/platform/rbac.yaml",
			old:      `id: dictionaryCreate, resource: dictionary, action: create, description: "创建字典", used_count: 1`,
			new:      `id: dictionaryCreate, resource: dictionary, action: create, description: "创建字典", used_count: 2`,
			wantRule: "permission-used-count",
			wantText: "used_count must be 1, got 2",
		},
		{
			name:     "permission used_count must satisfy min_count",
			file:     "contracts/platform/rbac.yaml",
			old:      `id: dictionaryCreate, resource: dictionary, action: create, description: "创建字典", used_count: 1`,
			new:      `id: dictionaryCreate, resource: dictionary, action: create, description: "创建字典", used_count: 0`,
			wantRule: "schema.range",
			wantText: "< min_count 1",
		},
		{
			name:     "duplicate page widget id across slots",
			file:     "contracts/features/pages/not_found.yaml",
			old:      "  header: [ ]\n",
			new:      "  header:\n    - id: backBtn\n      summary: \"重复的页脚按钮 ID\"\n      widget: _widgets.action.button.variants.secondary\n      triggers:\n        - { event: click, action: feature.pages.not_found.actions._back, summary: \"返回上一页\" }\n",
			wantRule: "page-structure",
			wantText: "duplicate widget id backBtn",
		},
		{
			name:     "duplicate page topic consumer",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "    - { id: accountDeleted, consumer: feature.pages.account_detail.actions._refreshAfterDelete }\n",
			new:      "    - { id: accountDeleted, consumer: feature.pages.account_detail.actions._refreshAfterDelete }\n    - { id: account_updated, consumer: feature.pages.account_detail.actions._refreshAfterDelete }\n",
			wantRule: "page-topics",
			wantText: "duplicate topic consumer feature.pages.account_detail.actions._refreshAfterDelete",
		},
		{
			name:     "duplicate page route entry",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "      - { action: feature.pages.account_create.actions._submit.steps.navigate, value: default }\n",
			new:      "      - { action: feature.pages.account_create.actions._submit.steps.navigate, value: default }\n      - { action: feature.pages.account_create.actions._submit.steps.navigate, value: default }\n",
			wantRule: "page-refs",
			wantText: "info.routes.entry is stale",
		},
		{
			name:     "flow pipeline repeats operation",
			file:     "contracts/features/flows/account.yaml",
			old:      "    - id: listActions\n      summary: \"在列表页直接执行行级激活与删除\"\n      path:\n        - { operation: browse }\n        - { operation: activate }\n        - { operation: delete }\n",
			new:      "    - id: listActions\n      summary: \"在列表页直接执行行级激活与删除\"\n      path:\n        - { operation: browse }\n        - { operation: browse }\n        - { operation: activate }\n        - { operation: delete }\n",
			wantRule: "flow-structure",
			wantText: "pipeline listActions repeats operation feature.flows.account.operations.browse",
		},
		{
			name:     "duplicate flow pipeline signature",
			file:     "contracts/features/flows/account.yaml",
			old:      "    - id: profile\n      summary: \"查看并修改账号资料\"\n      path:\n        - { operation: view }\n        - { operation: update }\n",
			new:      "    - id: profile\n      summary: \"查看并修改账号资料\"\n      path:\n        - { operation: browse }\n        - { operation: create }\n        - { operation: view }\n",
			wantRule: "flow-structure",
			wantText: "duplicate pipelines path feature.flows.account.operations.browse->feature.flows.account.operations.create->feature.flows.account.operations.view",
		},
		{
			name:     "duplicate route id across categories",
			file:     "contracts/features/routes.yaml",
			old:      "    - { title: \"字典列表\", id: dictionary_list, path: /dictionary, page: feature.pages.dictionary_list }\n",
			new:      "    - { title: \"字典列表\", id: account_list, path: /dictionary, page: feature.pages.dictionary_list }\n",
			wantRule: "route-structure",
			wantText: "duplicate route id account_list in client admin",
		},
		{
			name:     "duplicate route path",
			file:     "contracts/features/routes.yaml",
			old:      "    - { title: \"字典列表\", id: dictionary_list, path: /dictionary, page: feature.pages.dictionary_list }\n",
			new:      "    - { title: \"字典列表\", id: dictionary_list, path: /account, page: feature.pages.dictionary_list }\n",
			wantRule: "route-structure",
			wantText: "duplicate route path /account",
		},
		{
			name:     "page operations input must be an operation param",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "          - { id: number, value: params.number, description: \"输入 number\" }\n",
			new:      "          - { id: ghost, value: params.number, description: \"输入 number\" }\n",
			wantRule: "page-params",
			wantText: "input ghost is not a parameter of feature.flows.account.operations.create",
		},
		{
			name:     "page operation input type must match operation param",
			file:     "contracts/features/pages/dictionary_detail.yaml",
			old:      "          - { id: parentID, value: params.id, description: \"输入 parent_id\" }\n",
			new:      "          - { id: parentID, value: params.offset, description: \"输入 parent_id\" }\n",
			wantRule: "page-params",
			wantText: "input parentID type _types.customs.PageOffset does not match operation param parentID type _types.customs.Id",
		},
		{
			name:     "page error must belong to operation error closure",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "          - error: platform.errors.account.errors.AccountUserIdInvalid\n",
			new:      "          - error: platform.errors.base.errors.CommonForbidden\n",
			wantRule: "page-lifecycle",
			wantText: "error platform.errors.base.errors.CommonForbidden is not in operation feature.flows.account.operations.create error closure",
		},
		{
			name:     "page lifecycle must map missing operation error",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "          - error: platform.errors.account.errors.AccountUserIdInvalid\n",
			new:      "          - error: platform.errors.account.errors.AccountNicknameInvalid\n",
			wantRule: "page-lifecycle",
			wantText: "error platform.errors.account.errors.AccountUserIdInvalid from operation feature.flows.account.operations.create is not mapped by this step",
		},
		{
			name:     "page info params source type must match operation param",
			file:     "contracts/features/pages/dictionary_detail.yaml",
			old:      "      - { id: id, type: _types.customs.Id, required: true, description: \"字典节点 ID\" }\n",
			new:      "      - { id: id, type: _types.basics.integer.32, required: true, description: \"字典节点 ID\" }\n",
			wantRule: "page-params",
			wantText: "input id type _types.basics.integer.32 does not match operation param id type _types.customs.Id",
		},
		{
			name:     "page actions error must belong to target action error closure",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "          - error: platform.errors.base.errors.CommonForbidden\n            code: 10003\n            show: alert\n            description: \"无权限查看账号\"\n",
			new:      "          - error: platform.errors.account.errors.AccountUserIdInvalid\n            code: 10003\n            show: alert\n            description: \"无权限查看账号\"\n",
			wantRule: "page-lifecycle",
			wantText: "error platform.errors.account.errors.AccountUserIdInvalid is not in feature.pages.account_detail.actions._loadDetail error closure",
		},
		{
			name:     "page actions lifecycle must map missing target action error",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "          - error: platform.errors.account.errors.AccountNotFound\n            code: 60001\n            show: alert\n            description: \"账号不存在\"\n            sources:\n              - feature.pages.account_detail.actions._loadDetail.steps.load\n",
			new:      "          - error: platform.errors.base.errors.CommonForbidden\n            code: 60001\n            show: alert\n            description: \"账号不存在\"\n            sources:\n              - feature.pages.account_detail.actions._loadDetail.steps.load\n",
			wantRule: "page-lifecycle",
			wantText: "error platform.errors.account.errors.AccountNotFound from feature.pages.account_detail.actions._loadDetail is not mapped by this step",
		},
		{
			name:     "page action call input must be a target param",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "          - { id: id, value: params.id, description: \"账号 ID\" }\n",
			new:      "          - { id: ghost, value: params.id, description: \"账号 ID\" }\n",
			wantRule: "page-action-call",
			wantText: "input ghost is not a parameter of feature.pages.account_detail.actions._loadDetail",
		},
		{
			name:     "page action call input type must match target param",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "      - { id: id, type: _types.customs.Id, nullable: false, description: \"被删除账号的标识\" }\n",
			new:      "      - { id: id, type: _types.basics.integer.32, nullable: false, description: \"被删除账号的标识\" }\n",
			wantRule: "page-action-call",
			wantText: "input id type _types.basics.integer.32 does not match feature.pages.account_detail.actions._loadDetail param type _types.customs.Id",
		},
		{
			name:     "page action call must not form a cycle",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "        action: feature.pages.account_detail.actions._loadDetail\n",
			new:      "        action: feature.pages.account_detail.actions._refreshAfterDelete\n",
			wantRule: "page-action-call",
			wantText: "action call cycle through feature.pages.account_detail.actions._refreshAfterDelete",
		},
		{
			name:     "page action call output must be a target return",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "        output: [ ]\n        errors:\n          - error: platform.errors.account.errors.AccountNotFound\n            code: 60001\n            show: alert\n            description: \"账号不存在\"\n            sources:\n              - feature.pages.account_detail.actions._loadDetail.steps.load\n",
			new:      "        output:\n          - { id: ghost, type: _types.basics.string, nullable: false }\n        errors:\n          - error: platform.errors.account.errors.AccountNotFound\n            code: 60001\n            show: alert\n            description: \"账号不存在\"\n            sources:\n              - feature.pages.account_detail.actions._loadDetail.steps.load\n",
			wantRule: "page-action-call",
			wantText: "output ghost is not a return of feature.pages.account_detail.actions._loadDetail",
		},
		{
			name:     "page operation error source must produce error",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "              - feature.flows.account.operations.create.steps.validateUser\n",
			new:      "              - feature.flows.account.operations.create.steps.validateForm\n",
			wantRule: "page-lifecycle",
			wantText: "error platform.errors.account.errors.AccountUserIdInvalid source feature.flows.account.operations.create.steps.validateForm does not produce the error in feature.flows.account.operations.create",
		},
		{
			name:     "page action error source must produce error",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "          - error: platform.errors.account.errors.AccountNotFound\n            code: 60001\n            show: alert\n            description: \"账号不存在\"\n            sources:\n              - feature.pages.account_detail.actions._loadDetail.steps.load\n",
			new:      "          - error: platform.errors.account.errors.AccountNotFound\n            code: 60001\n            show: alert\n            description: \"账号不存在\"\n            sources:\n              - feature.pages.account_detail.actions._loadDetail.steps.call\n",
			wantRule: "page-lifecycle",
			wantText: "error platform.errors.account.errors.AccountNotFound source feature.pages.account_detail.actions._loadDetail.steps.call does not produce the error in feature.pages.account_detail.actions._loadDetail",
		},
		{
			name:     "page error must not show backend error",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "          - error: platform.errors.account.errors.AccountNumberTaken\n",
			new:      "          - error: platform.errors.account.errors.AccountNotifierUnavailable\n",
			wantRule: "error-kind",
			wantText: "backend error platform.errors.account.errors.AccountNotifierUnavailable must not be shown by a page",
		},
		{
			name:     "page error must be declared in platform errors",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "          - error: platform.errors.account.errors.AccountUserIdInvalid\n",
			new:      "          - error: platform.errors.account.errors.UnknownPageError\n",
			wantRule: "page-lifecycle",
			wantText: "error platform.errors.account.errors.UnknownPageError is not declared in platform.errors",
		},
		{
			name:     "flow frontend step id must be camelCase",
			file:     "contracts/features/flows/account.yaml",
			old:      "      - id: validateForm\n",
			new:      "      - id: validate_form\n",
			wantRule: "flow-operation-steps",
			wantText: "frontend step id must be camelCase local function name",
		},
		{
			name:     "page widget form requires click trigger",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "        - { event: click, action: feature.pages.account_create.actions._submit, summary: \"创建账号\" }\n",
			new:      "        - { event: submit, action: feature.pages.account_create.actions._submit, summary: \"创建账号\" }\n",
			wantRule: "page-widget-shape",
			wantText: "form requires click trigger",
		},
		{
			name:     "page widget pagination requires exactly one bind",
			file:     "contracts/features/pages/account_list.yaml",
			old:      "      summary: \"账号列表分页导航\"\n      widget: _widgets.navigation.pagination.variants.default\n      bind: [ list ]\n",
			new:      "      summary: \"账号列表分页导航\"\n      widget: _widgets.navigation.pagination.variants.default\n      bind: [ ]\n",
			wantRule: "page-widget-shape",
			wantText: "pagination requires exactly one bind",
		},
		{
			name:     "page widget table bind must resolve to source fields",
			file:     "contracts/features/pages/account_list.yaml",
			old:      "      summary: \"账号列表表格\"\n      widget: _widgets.display.table.variants.default\n      bind: [ list ]\n",
			new:      "      summary: \"账号列表表格\"\n      widget: _widgets.display.table.variants.default\n      bind: [ info ]\n",
			wantRule: "page-widget-shape",
			wantText: "table bound sources must declare fields",
		},
		{
			name:     "page widget form bind must resolve to source fields",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "      widget: _widgets.input.form.variants.default\n      bind: [ form ]\n",
			new:      "      widget: _widgets.input.form.variants.default\n      bind: [ info ]\n",
			wantRule: "page-widget-shape",
			wantText: "form bound sources must declare fields",
		},
		{
			name:     "page widget detail requires bind source fields",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "      summary: \"账号资料详情\"\n      widget: _widgets.display.detail.variants.default\n      bind: [ detail ]\n",
			new:      "      summary: \"账号资料详情\"\n      widget: _widgets.display.detail.variants.default\n      bind: [ ]\n",
			wantRule: "page-widget-shape",
			wantText: "detail requires bind source fields",
		},
		{
			name:     "page widget field requires exactly one bind",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "    - id: numberTitle\n      summary: \"账号编号展示\"\n      widget: _widgets.input.field.variants.default\n      bind: [ detail ]\n",
			new:      "    - id: numberTitle\n      summary: \"账号编号展示\"\n      widget: _widgets.input.field.variants.default\n      bind: [ ]\n",
			wantRule: "page-widget-shape",
			wantText: "field widget requires exactly one bind",
		},
		{
			name:     "page widget text requires exactly one bind",
			file:     "contracts/features/pages/not_found.yaml",
			old:      "        - id: titleCopy\n          summary: \"404 提示标题\"\n          widget: _widgets.display.text.variants.body\n          bind: [ info ]\n",
			new:      "        - id: titleCopy\n          summary: \"404 提示标题\"\n          widget: _widgets.display.text.variants.body\n          bind: [ ]\n",
			wantRule: "page-widget-shape",
			wantText: "text widget requires exactly one bind",
		},
		{
			name:     "page widget button requires trigger binding",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "    - id: securityBtn\n      summary: \"账号安全\"\n      widget: _widgets.action.button.variants.secondary\n      triggers:\n        - { event: click, action: feature.pages.account_detail.actions._openSecurity,\n            summary: \"账号安全\" }\n",
			new:      "    - id: securityBtn\n      summary: \"账号安全\"\n      widget: _widgets.action.button.variants.secondary\n      triggers: [ ]\n",
			wantRule: "page-widget-shape",
			wantText: "button requires a trigger binding",
		},
		{
			name:     "page widget form requires bind",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "      widget: _widgets.input.form.variants.default\n      bind: [ form ]\n",
			new:      "      widget: _widgets.input.form.variants.default\n      bind: [ ]\n",
			wantRule: "page-widget-shape",
			wantText: "form requires bind",
		},
		{
			name:     "page widget at most one pagination",
			file:     "contracts/features/pages/account_list.yaml",
			old:      "      summary: \"账号列表表格\"\n      widget: _widgets.display.table.variants.default\n",
			new:      "      summary: \"账号列表表格\"\n      widget: _widgets.navigation.pagination.variants.default\n",
			wantRule: "page-widget-shape",
			wantText: "at most one pagination widget is supported, got 2",
		},
		{
			name:     "page mechanical summary copy",
			file:     "contracts/features/pages/not_found.yaml",
			old:      "          summary: \"404 提示标题\"\n",
			new:      "          summary: \"字段展示：标题\"\n",
			wantRule: "page-copy",
			wantText: "summary must be business copy",
		},
		{
			name:     "page action param must be consumed",
			file:     "contracts/features/pages/account_detail.yaml",
			old:      "          - { id: id, value: params.id, description: \"输入 id\" }\n",
			new:      "          - { id: id, value: params.other, description: \"输入 id\" }\n",
			wantRule: "page-field-binding",
			wantText: "action _loadDetail param id is not consumed by a source or step.input",
		},
		{
			name:     "edit source field must be consumed by step input",
			file:     "contracts/features/pages/account_create.yaml",
			old:      "          - { id: number, value: params.number, description: \"输入 number\" }\n",
			new:      "          - { id: number, value: params.nickname, description: \"输入 number\" }\n",
			wantRule: "page-field-refs",
			wantText: "form field number is not consumed by any operations step",
		},
		{
			name:     "flow backend input must be exposed by protocol",
			file:     "contracts/features/flows/account.yaml",
			old:      "          - { id: status, value: params.status, description: \"状态筛选\" }\n",
			new:      "          - { id: ghost, value: params.status, description: \"状态筛选\" }\n",
			wantRule: "flow-step-protocol",
			wantText: "input ghost is not exposed by protocol",
		},
		{
			name:     "wire mappings target list must not be empty",
			file:     "contracts/platform/protocol/http/response.yaml",
			old:      "  platform.errors.base.errors.CommonInternal:\n    - platform.errors.account.errors.AccountNotifierUnavailable\n    - platform.errors.system.errors.InfraDbConstraintViolated",
			new:      "  platform.errors.base.errors.CommonInternal: [ ]",
			wantRule: "http-error-codes",
			wantText: "wire_mappings.platform.errors.base.errors.CommonInternal must not be empty",
		},
	}
	sources := map[string]string{}
	for _, tc := range cases {
		if _, ok := sources[tc.file]; ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, tc.file))
		if err != nil {
			t.Fatal(err)
		}
		sources[tc.file] = string(data)
	}
	batches := planContractMutationBatches(cases, sources)
	for bi, batch := range batches {
		bi, batch := bi, batch
		t.Run("batch-"+strconv.Itoa(bi), func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
			bodies := map[string]string{}
			for _, tc := range batch {
				body, ok := bodies[tc.file]
				if !ok {
					body = sources[tc.file]
				}
				if !strings.Contains(body, tc.old) {
					t.Fatalf("mutation target not found in %s: %q", tc.file, tc.old)
				}
				bodies[tc.file] = strings.Replace(body, tc.old, tc.new, 1)
			}
			for file, body := range bodies {
				path := filepath.Join(tmp, file)
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
			got := strings.Join(errs, "\n")
			for _, tc := range batch {
				if !strings.Contains(got, "["+tc.wantRule+"]") || !strings.Contains(got, tc.wantText) {
					t.Fatalf("%s: want [%s] containing %q, got:\n%s", tc.name, tc.wantRule, tc.wantText, got)
				}
			}
		})
	}
}

// planContractMutationBatches 把互不覆盖锚点的 mutation 合到一次完整 checker 运行中；
// 锚点被前一条替换覆盖的 mutation 自动进入下一批，避免相互覆盖。语义上相互影响的个别
// HTTP mutation 仍由后续测试验证并隔离。
func planContractMutationBatches(cases []contractMutationCase, sources map[string]string) [][]contractMutationCase {
	var batches [][]contractMutationCase
	var remaining []contractMutationCase
	for _, tc := range cases {
		// 这些 mutation 会破坏全局 schema/HTTP 基础数据，使同批其它规则的诊断被抑制，必须逐条运行。
		if tc.file == "contracts/capabilities/protocols/http/account.yaml" ||
			strings.HasPrefix(tc.name, "page action call ") ||
			strings.HasPrefix(tc.name, "page error must ") ||
			strings.HasPrefix(tc.name, "page widget ") ||
			strings.HasPrefix(tc.name, "flow frontend step id ") ||
			strings.HasSuffix(tc.name, "error source must produce error") ||
			(tc.file == "contracts/platform/protocol/http/response.yaml" && tc.name == "wire mappings target list must not be empty") {
			batches = append(batches, []contractMutationCase{tc})
			continue
		}
		remaining = append(remaining, tc)
	}
	for len(remaining) > 0 {
		bodies := map[string]string{}
		var batch, next []contractMutationCase
		for _, tc := range remaining {
			body, ok := bodies[tc.file]
			if !ok {
				body = sources[tc.file]
			}
			if strings.Contains(body, tc.old) {
				bodies[tc.file] = strings.Replace(body, tc.old, tc.new, 1)
				batch = append(batch, tc)
			} else {
				next = append(next, tc)
			}
		}
		if len(batch) == 0 {
			batch = append(batch, remaining[0])
			next = remaining[1:]
		}
		batches = append(batches, batch)
		remaining = next
	}
	return batches
}

// TestHTTPHeaderEnumMutationReportsSingleHTTPHeadersError 保证媒体类型 enum 违例归到 http-headers，
// 不产生 http-shape 或“错误码未使用”等级联/重复报错。
func TestHTTPHeaderEnumMutationReportsSingleHTTPHeadersError(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	path := filepath.Join(tmp, "contracts/capabilities/protocols/http/account.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := "{ name: Content-Type, value: application/json, description: \"请求体媒体类型\" }"
	new := "{ name: Content-Type, value: \"application/json; charset=utf-8\", description: \"请求体媒体类型\" }"
	if !strings.Contains(string(data), old) {
		t.Fatalf("mutation target not found in %s", path)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	errs := RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
	if len(errs) != 1 || !strings.Contains(errs[0], "[http-headers]") || !strings.Contains(errs[0], "is not in platform.protocol.http.request.headers[Content-Type].enum") {
		t.Fatalf("media type enum violation must yield exactly one http-headers error, got %d: %v", len(errs), errs)
	}
}
