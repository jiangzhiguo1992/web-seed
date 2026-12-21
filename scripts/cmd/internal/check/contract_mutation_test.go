package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContractRuleMutationsEndToEnd 在完整 contracts 副本上做破坏性变更，
// 通过完整 checker 验证关键硬约束确实接入契约数据流。
func TestContractRuleMutationsEndToEnd(t *testing.T) {
	root := repoRoot(t)
	baseline := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(baseline, "contracts"))
	if errs := RunWithOptions(baseline, Options{AllowMissingRuleTests: true, SkipCodeLayout: true}); len(errs) != 0 {
		t.Fatalf("baseline contracts rejected: %v", errs)
	}
	cases := []struct {
		name     string
		file     string
		old      string
		new      string
		wantRule string
		wantText string
	}{
		{
			name:     "cross module error reference in description",
			file:     "contracts/platform/errors/account.yaml",
			old:      "do_not:\n  - \"账号错误与认证错误同属 account；认证失败不要暴露账号是否存在\"",
			new:      "do_not:\n  - \"账号错误与认证错误同属 account；认证失败不要暴露账号是否存在\"\n  - \"平台错误 platform.errors.common.errors.DICTIONARY_INVALID\"",
			wantRule: "error-ref-owner",
			wantText: "platform.errors.common.errors.DICTIONARY_INVALID",
		},
		{
			name:     "cross module i18n reference in description",
			file:     "contracts/capabilities/services/account.yaml",
			old:      "  - \"写操作前必须先完成校验；不要把校验逻辑放在写查询之后\"",
			new:      "  - \"写操作前必须先完成校验；不要把校验逻辑放在写查询之后 platform.i18n.common.strings.dictionary.invalid\"",
			wantRule: "i18n-ref-owner",
			wantText: "platform.i18n.common.strings.dictionary.invalid",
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
			old:      "data: { kind: json, type: data.entities.account",
			new:      "data: { kind: text, type: data.entities.account",
			wantRule: "http-headers",
			wantText: "must equal body kind media type",
		},
		{
			name:     "response msg must equal wire error i18n",
			file:     "contracts/capabilities/protocols/http/account.yaml",
			old:      "{ code: 60002, msg: platform.i18n.account.strings.number_taken }",
			new:      "{ code: 60002, msg: platform.i18n.account.strings.not_found }",
			wantRule: "http-errors",
			wantText: "must equal platform.i18n.account.strings.number_taken",
		},
		{
			name:     "wire error requires http code",
			file:     "contracts/platform/protocol/http/response.yaml",
			old:      "  platform.errors.account.errors.ACCOUNT_NUMBER_INVALID: { code: 60003, status: 422 }\n",
			new:      "",
			wantRule: "http-error-codes",
			wantText: "wire error platform.errors.account.errors.ACCOUNT_NUMBER_INVALID has no errors entry",
		},
		{
			name:     "backend error must not be returned by flow",
			file:     "contracts/features/flows/account.yaml",
			old:      "          - error: platform.errors.account.errors.ACCOUNT_NUMBER_TAKEN\n            code: 60002\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.409",
			new:      "          - error: platform.errors.account.errors.ACCOUNT_NOTIFIER_UNAVAILABLE\n            code: 60002\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.409",
			wantRule: "error-kind",
			wantText: "backend error platform.errors.account.errors.ACCOUNT_NOTIFIER_UNAVAILABLE",
		},
		{
			name:     "frontend error must not be returned by backend step",
			file:     "contracts/features/flows/account.yaml",
			old:      "          - error: platform.errors.account.errors.ACCOUNT_NUMBER_INVALID\n            code: 60003\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.422",
			new:      "          - error: platform.errors.account.errors.ACCOUNT_USER_ID_INVALID\n            code: 60003\n            sources:\n              - cap.protocols.http.account.paths.admin.v1.account.post.response.422",
			wantRule: "error-kind",
			wantText: "frontend error platform.errors.account.errors.ACCOUNT_USER_ID_INVALID",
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
			wantRule: "log-field-groups",
			wantText: "fields.queries[1] duplicate query",
		},
		{
			name:     "backend message must be ASCII English",
			file:     "contracts/platform/errors/account.yaml",
			old:      "message: \"Account deletion notifier unavailable\"",
			new:      "message: \"Account d\u00e9letion notifier unavailable\"",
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
			old:      "    - { id: profile, summary: \"调用认证流程恢复当前账号\", flow: feature.flows.auth.operations.profile }",
			new:      "    - { id: profile, summary: \"调用认证流程恢复当前账号\", flow: feature.flows.auth.operations.profile }\n    - { id: profile2, summary: \"重复恢复当前账号\", flow: feature.flows.auth.operations.profile }",
			wantRule: "inits-structure",
			wantText: "duplicate frontend flow",
		},
		{
			name:     "inits methods must not declare params",
			file:     "contracts/platform/inits.yaml",
			old:      "- { id: init_logging, summary: \"初始化结构化日志\", rule: \"初始化结构化日志，加载日志级别与输出配置\" }",
			new:      "- { id: init_logging, summary: \"初始化结构化日志\", rule: \"初始化结构化日志，加载日志级别与输出配置\", params: [ ] }",
			wantRule: "inits-params",
			wantText: "backend method init_logging must not declare params",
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
			old:      "      used_by:\n        - account_delete_broadcast",
			new:      "      used_by: [ ]",
			wantRule: "access-audit-storage",
			wantText: "used_by is missing audit \"account_delete_broadcast\"",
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
			wantRule: "access-limit",
			wantText: "must reference a concrete HTTP operation id",
		},
		{
			name:     "permission requirement protocol must reference an existing HTTP operation",
			file:     "contracts/platform/rbac.yaml",
			old:      "protocol: 'cap.protocols.http.account.paths.admin.v1.account.post', permissions: [ platform.rbac.permissions.account_create ]",
			new:      "protocol: 'cap.protocols.http.account.paths.admin.v1.account.missing', permissions: [ platform.rbac.permissions.account_create ]",
			wantRule: "permission-requirement-sync",
			wantText: "references unknown HTTP operation",
		},
		{
			name:     "permission used_count must equal requirement references",
			file:     "contracts/platform/rbac.yaml",
			old:      `id: dictionary_create, resource: dictionary, action: create, description: "创建字典", used_count: 1`,
			new:      `id: dictionary_create, resource: dictionary, action: create, description: "创建字典", used_count: 2`,
			wantRule: "permission-used-count",
			wantText: "used_count must be 1, got 2",
		},
		{
			name:     "permission used_count must satisfy min_count",
			file:     "contracts/platform/rbac.yaml",
			old:      `id: dictionary_create, resource: dictionary, action: create, description: "创建字典", used_count: 1`,
			new:      `id: dictionary_create, resource: dictionary, action: create, description: "创建字典", used_count: 0`,
			wantRule: "schema.range",
			wantText: "< min_count 1",
		},
		{
			name:     "wire mappings target list must not be empty",
			file:     "contracts/platform/protocol/http/response.yaml",
			old:      "  platform.errors.base.errors.COMMON_INTERNAL:\n    - platform.errors.account.errors.ACCOUNT_NOTIFIER_UNAVAILABLE\n    - platform.errors.system.errors.INFRA_DB_CONSTRAINT_VIOLATED",
			new:      "  platform.errors.base.errors.COMMON_INTERNAL: [ ]",
			wantRule: "http-error-codes",
			wantText: "wire_mappings.platform.errors.base.errors.COMMON_INTERNAL must not be empty",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
			path := filepath.Join(tmp, tc.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			body := string(data)
			if !strings.Contains(body, tc.old) {
				t.Fatalf("mutation target not found in %s: %q", tc.file, tc.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(body, tc.old, tc.new, 1)), 0o644); err != nil {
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
