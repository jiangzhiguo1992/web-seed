package check

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
)

// TestViewContainerRuleIDs 确保新增的 iframe/popup 结构规则已进入规则映射。
func TestViewContainerRuleIDs(t *testing.T) {
	for _, marker := range []string{"[iframe-structure]", "[popup-structure]"} {
		id := marker[1 : len(marker)-1]
		if !knownRuleIDs[id] {
			t.Fatalf("rule id %q is missing from knownRuleIDs", id)
		}
	}
}

type viewMutation struct {
	file, old, new string
}

func mutateViewRepo(t *testing.T, mutations []viewMutation) []string {
	t.Helper()
	root := repoRoot(t)
	tmp := t.TempDir()
	copyTree(t, filepath.Join(root, "contracts"), filepath.Join(tmp, "contracts"))
	for _, m := range mutations {
		path := filepath.Join(tmp, m.file)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		oldText := string(yamlstyle.SpaceFlowCollections([]byte(m.old)))
		newText := string(yamlstyle.SpaceFlowCollections([]byte(m.new)))
		if !strings.Contains(string(data), oldText) {
			t.Fatalf("mutation target not found in %s: %q", m.file, m.old)
		}
		next := strings.Replace(string(data), oldText, newText, 1)
		if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return RunWithOptions(tmp, Options{AllowMissingRuleTests: true, SkipCodeLayout: true})
}

// TestViewContractHardGates 覆盖迁移后仍必须保留的 view.* 核心硬约束。
// 所有变异放在同一份 contracts 副本中只跑一次完整 checker，避免逐条重复加载全仓。
func TestViewContractHardGates(t *testing.T) {
	t.Parallel()
	mutations := []viewMutation{
		{"contracts/view/flows/account.yaml", "export: true", "export: false"},
		{"contracts/view/flows/account.yaml", "- view.pages.account_create", "- view.pages.not_found"},
		{"contracts/view/flows/account.yaml", "plug.rbac.permissions.accountUpdate", "plug.rbac.permissions.accountDelete"},
		{"contracts/view/flows/account.yaml", "code: 60007", "code: 99999"},
		{"contracts/view/pages/account_create.yaml", "- view.pages.account_create.ui.body.createForm", "- view.pages.nope.ui.body.createForm"},
		{"contracts/view/pages/login.yaml", "        type: biz.services.auth.schemas.LoginInput", "        type: _types.basics.string"},
		{"contracts/view/pages/login.yaml", "        goto: call\n      - id: call", "        async: {open: true, wait: false, goto: read_device}\n        goto: call\n      - id: call"},
		{"contracts/view/pages/login.yaml", "        kind: providers", "        kind: perm"},
		{"contracts/view/pages/not_found.yaml", "  header: [ ]\n", "  header:\n    - id: backBtn\n      summary: \"重复的页脚按钮 ID\"\n      kind: action\n      widget: _widgets.action.button.variants.secondary\n      triggers:\n        - { event: click, summary: \"返回上一页\", action: view.pages.not_found.actions.back, params: [ ] }\n"},
		{"contracts/view/pages/attachment_detail.yaml", "views: { kind: page_in, target: view.pages.attachment_list }", "views: { kind: page_in, target: view.pages.nope }"},
		{"contracts/view/popups/account_filter_drawer.yaml", "owner_client: plug.registry.clients.admin", "owner_client: plug.registry.clients.ghost"},
		{"contracts/view/topics.yaml", "- view.popups.account_delete_confirm.actions.confirm.steps.notify", "- view.pages.not_found.actions.backHome.steps.nope"},
		{"contracts/view/widgets.yaml", "view.pages.account_detail.ui.body.detailFields", "view.pages.nope.ui.body.unknown"},
		{"contracts/view/routes.yaml", "page: view.pages.account_list", "page: view.pages.nope"},
	}
	wants := []string{
		"[flow-info]", "[page-protocol]", "[permission-requirement-sync]", "[flow-step-errors]",
		"[page-widget-binding]", "[page-widget-binds]", "[page-action-steps]", "[page-action-steps]",
		"[page-structure]", "[page-action-effects]", "[client-binding]", "[topic-structure]",
		"[widget-usage-coverage]", "[route-structure]",
	}
	errs := mutateViewRepo(t, mutations)
	joined := strings.Join(errs, "\n")
	for _, want := range wants {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected rule %s, got:\n%s", want, joined)
		}
	}
}

func TestViewReverseDestructiveGuards(t *testing.T) {
	t.Parallel()
	t.Run("to_params required action params must be present in source schema", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/login.yaml", "          - { id: password, description: \"密码\", value: biz.services.auth.schemas.LoginInput.password, type: _types.basics.string, nullable: true, edit: true, validation: \"可空；填写时必须为文本，不能只包含空白字符，并满足字段长度与格式要求。\", autocomplete: current-password, secret: true }\n", ""},
		})
		joined := strings.Join(errs, "\n")
		want := "source form schemas are missing required action param password"
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q, got:\n%s", want, joined)
		}
	})
}

func TestFlowStepAnchorGuards(t *testing.T) {
	t.Parallel()
	const anchor = "        goto: login\n"
	const withRefs = "        validations: [ data.entities.auth_pwd.validation.lock_consistency ]\n        lifecycles: [ biz.lifecycles.account.transitions.activate ]\n        goto: login\n"

	t.Run("missing reverse anchors are reported", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/flows/auth.yaml", anchor, withRefs},
		})
		joined := strings.Join(errs, "\n")
		for _, want := range []string{
			"[entity-validation-used-by]",
			"[lifecycle-anchors]",
		} {
			if !strings.Contains(joined, want) {
				t.Fatalf("expected %s after adding flow step references without reverse anchors, got:\n%s", want, joined)
			}
		}
	})

	t.Run("unknown validation and lifecycle references are reported", func(t *testing.T) {
		bad := "        validations: [ data.entities.auth_pwd.validation.missing ]\n        lifecycles: [ biz.lifecycles.account.transitions.missing ]\n        goto: login\n"
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/flows/auth.yaml", anchor, bad},
		})
		joined := strings.Join(errs, "\n")
		for _, want := range []string{
			"unknown validation data.entities.auth_pwd.validation.missing",
			"unknown lifecycle action/gate biz.lifecycles.account.transitions.missing",
		} {
			if !strings.Contains(joined, want) {
				t.Fatalf("expected %q, got:\n%s", want, joined)
			}
		}
	})
}

func TestExportedIdentifiersDoNotUseUnderscorePrefix(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	flows, _, err := contractspec.LoadSchemaByType(root, "view.flows")
	if err != nil {
		t.Fatal(err)
	}
	ops := requireField(t, flows.Fields, "operations")
	opID := requireField(t, ops.ItemFields, "id")
	for _, tc := range []struct {
		id string
		ok bool
	}{
		{"browse", true},
		{"_browse", false},
	} {
		re := regexp.MustCompile(opID.Pattern)
		if re.MatchString(tc.id) != tc.ok {
			t.Fatalf("view.flows operation id pattern %q on %q: got %v, want %v", opID.Pattern, tc.id, !tc.ok, tc.ok)
		}
	}
	pages, _, err := contractspec.LoadSchemaByType(root, "view.pages")
	if err != nil {
		t.Fatal(err)
	}
	actions := requireField(t, pages.Fields, "actions")
	matched := false
	for _, pattern := range actions.KeyPatterns {
		if pattern == "^[a-z][a-zA-Z0-9]*$" {
			matched = true
		}
	}
	if !matched {
		t.Fatalf("view.pages actions key_patterns must allow lowerCamelCase without underscore prefix: %v", actions.KeyPatterns)
	}
}

func TestFlowInfoNameIsUniqueAcrossFlows(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{
		{"contracts/view/flows/attachment.yaml", "  name: Attachment\n", "  name: Account\n"},
	})
	joined := strings.Join(errs, "\n")
	want := "info.name \"Account\" duplicates contracts/view/flows/account.yaml"
	if !strings.Contains(joined, want) {
		t.Fatalf("expected %q, got:\n%s", want, joined)
	}
	if !strings.Contains(joined, "[flow-info]") {
		t.Fatalf("expected flow-info rule, got:\n%s", joined)
	}
}

func TestBusinessNameRejectsUniformSuffix(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{
		{"contracts/data/queries/account.yaml", "  name: Account\n", "  name: AccountQueries\n"},
		{"contracts/biz/services/account.yaml", "  name: Account\n", "  name: AccountService\n"},
		{"contracts/biz/protocols/http/account.yaml", "  name: Account\n", "  name: AccountApi\n"},
		{"contracts/view/flows/account.yaml", "  name: Account\n", "  name: AccountFlow\n"},
	})
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"crud.name \"AccountQueries\" must be the business name without the uniform Queries suffix",
		"mount.name \"AccountService\" must be the business name without the uniform Service suffix",
		"mount.name \"AccountApi\" must be the business name without the uniform Api suffix",
		"info.name \"AccountFlow\" must be the business name without the uniform Flow suffix",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q, got:\n%s", want, joined)
		}
	}
}

func TestBusinessNameSuffixAudit(t *testing.T) {
	cases := []struct {
		name     string
		suffixes []string
		want     bool
	}{
		{"Account", []string{"Service"}, false},
		{"AccountService", []string{"Service"}, true},
		{"AccountServiceService", []string{"Service"}, true},
		{"Accountservice", []string{"Service"}, false},
		{"AccountServices", []string{"Service"}, false},
		{"Service", []string{"Service"}, true},
		{"", []string{"Service"}, false},
		{"AccountQueries", []string{"Service", "Queries"}, true},
		{"AccountQueriesQueries", []string{"Queries"}, true},
		{"AccountFlow", []string{"Flow"}, true},
	}
	for _, tc := range cases {
		c := &Checker{}
		c.checkBusinessName(func(format string, args ...any) { c.rulef("service-mount", format, args...) }, "x.yaml", businessNameRule{field: "mount.name", suffixes: tc.suffixes}, tc.name)
		if got := len(c.errs) > 0; got != tc.want {
			t.Fatalf("checkBusinessName(%q, %v) reported=%v, want %v: %v", tc.name, tc.suffixes, got, tc.want, c.errs)
		}
	}
}

func TestViewPageSchemaReworkEnforcement(t *testing.T) {
	t.Parallel()
	mutations := []viewMutation{
		{
			"contracts/view/pages/account_list.yaml",
			"      kind: display\n      widget: _widgets.display.table.variants.default",
			"      kind: action\n      widget: _widgets.display.table.variants.default",
		},
		{
			"contracts/view/pages/account_list.yaml",
			"value: \"biz.services.account.schemas.AccountPage.items[].nickname\"",
			"value: \"biz.services.account.schemas.AccountPage.items[].ghost_field\"",
		},
		{
			"contracts/view/pages/account_list.yaml",
			`validation: "可空；填写时必须为文本，不能只包含空白字符，并满足字段长度与格式要求。"`,
			`validation: "TODO"`,
		},
		{
			"contracts/view/pages/account_list.yaml",
			"inputs: [status]",
			"inputs: [status, ghost]",
		},
		{
			"contracts/view/pages/login.yaml",
			`provider: "读取浏览器本地保存的当前设备标识，缺失时由客户端生成并持久化。"`,
			`provider: "if (deviceId) { readDevice() }"`,
		},
		{
			"contracts/view/pages/current_account.yaml",
			"        provider: \"从本地会话存储读取当前用户的刷新令牌，为刷新 JWT 准备凭据。\"\n",
			"",
		},
		{
			"contracts/view/pages/account_detail.yaml",
			"      kind: display\n      widget: _widgets.display.detail.variants.default",
			"      kind: feedback\n      widget: _widgets.feedback.toast.variants.info",
		},
		{
			"contracts/view/pages/not_found.yaml",
			"    - id: notFoundState\n      summary: \"页面不存在时的空态提示\"\n      kind: feedback\n      widget: _widgets.feedback.empty_state.variants.not_found\n",
			"    - id: notFoundState\n      summary: \"页面不存在时的空态提示\"\n      kind: feedback\n      widget: _widgets.feedback.empty_state.variants.not_found\n      container:\n        scroll: none\n        overflow: clip\n        stretch: false\n      children:\n        - id: extraCopy\n          summary: \"附加提示\"\n          kind: feedback\n          widget: _widgets.feedback.empty_state.variants.default\n",
		},
	}
	errs := mutateViewRepo(t, mutations)
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"group display must equal kind action",
		"must reference a field that exists in biz.services.account.schemas.AccountPage",
		"validation must be natural-language validation text",
		"when inputs contains ghost which is not declared in step.input",
		"providers step provider must be a natural-language step description",
		"providers step requires non-empty provider description",
		"widget ui.body.notFoundState may declare container or children only when kind=layout",
		"must not render toast directly; open view.popups.common_toast instead",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q, got:\n%s", want, joined)
		}
	}
}

func TestViewPageWhenAcceptsMultipleInputs(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{
		{
			"contracts/view/pages/account_list.yaml",
			"          - { id: status, value: view.pages.account_list.actions.loadList.steps.load.output.page.items.status, description: \"输入 status\" }\n",
			"          - {id: status, value: view.pages.account_list.actions.loadList.steps.load.output.page.items.status,\n            description: \"输入 status\"}\n          - {id: nickname, value: view.pages.account_list.actions.loadList.steps.load.output.page.items.nickname, description: \"输入昵称\"}\n",
		},
		{
			"contracts/view/pages/account_list.yaml",
			"inputs: [status]",
			"inputs: [status, nickname]",
		},
	})
	if len(errs) != 0 {
		t.Fatalf("multi-input page when was rejected:\n%s", strings.Join(errs, "\n"))
	}
}

func TestViewSourceNestedValuePathValidation(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{
		{
			"contracts/view/pages/attachment_list.yaml",
			`biz.services.attachment.schemas.AttachmentPage.items[].original_name`,
			`biz.services.attachment.schemas.AttachmentPage.items[].ghost_name`,
		},
		{
			"contracts/view/pages/attachment_list.yaml",
			`biz.services.attachment.schemas.AttachmentPage.items[].content_type`,
			`biz.services.attachment.schemas.AttachmentPage.items.content_type`,
		},
		{
			"contracts/view/pages/attachment_list.yaml",
			`biz.services.attachment.schemas.AttachmentPage.items[].size_bytes`,
			`biz.services.attachment.schemas.AttachmentPage.items[].size_bytes[]`,
		},
		{
			"contracts/view/pages/attachment_detail.yaml",
			`data.entities.attachment.replaces.original_name`,
			`data.entities.attachment.replaces.ghost_name`,
		},
	})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[page-widget-binds]") {
		t.Fatalf("nested source path mutations were not rejected: %s", joined)
	}
	if got := strings.Count(joined, "must reference a field that exists in biz.services.attachment.schemas.AttachmentPage"); got != 3 {
		t.Fatalf("expected three invalid array/item paths, got %d:\n%s", got, joined)
	}
	if !strings.Contains(joined, "must reference a field that exists in data.entities.attachment") {
		t.Fatalf("invalid nested object path was not rejected: %s", joined)
	}
}

func TestViewAsyncWaitRequiresGoto(t *testing.T) {
	check := func(open, wait bool, gotoStep string) string {
		step := &viewStep{ID: "run", HasAsync: true, AsyncOpen: open, AsyncWait: wait, AsyncGoto: gotoStep}
		c := &Checker{}
		c.checkViewAsync("view.pages.x.actions.run.steps.run", step, map[string]int{"run": 0})
		return strings.Join(c.errs, "\n")
	}
	if got := check(true, false, ""); !strings.Contains(got, "[page-action-steps]") || !strings.Contains(got, "async.goto is required when async.wait=false") {
		t.Fatalf("missing async.goto with wait=false not reported: %s", got)
	}
	if got := check(true, true, ""); got != "" {
		t.Fatalf("wait=true without async.goto rejected: %s", got)
	}
	if got := check(true, false, "$end"); got != "" {
		t.Fatalf("wait=false with async.goto rejected: %s", got)
	}
}

func TestViewAsyncWaitDataflow(t *testing.T) {
	refStep := func(value string) (string, bool) {
		containerID, action, stepID, _, _, ok := splitViewStepOutput(value)
		return stepID, ok && containerID == "view.pages.x" && action == "run"
	}
	makeSteps := func(wait bool) []*viewStep {
		return []*viewStep{
			{
				ID: "load", HasAsync: true, AsyncOpen: true, AsyncWait: wait, AsyncGoto: "onLoaded", Goto: "sync",
				Raw: map[string]any{"id": "load"},
			},
			{ID: "sync", Goto: "$end", Raw: map[string]any{"input": []any{map[string]any{"id": "value", "value": "view.pages.x.actions.run.steps.load.output.value"}}}},
			{ID: "onLoaded", Goto: "$end", Raw: map[string]any{"input": []any{map[string]any{"id": "value", "value": "view.pages.x.actions.run.steps.load.output.value"}}}},
		}
	}
	index := map[string]int{"load": 0, "sync": 1, "onLoaded": 2}
	returns := []map[string]any{{"id": "result", "value": "view.pages.x.actions.run.steps.load.output.value"}}
	c := &Checker{}
	c.checkViewAsyncDataflow("view.pages.x.actions.run", "page-action-steps", makeSteps(false), index, returns, refStep)
	got := strings.Join(c.errs, "\n")
	if strings.Count(got, "reads output of async step load while async.wait=false") != 2 {
		t.Fatalf("sync-path and return output use must be rejected exactly twice, got:\n%s", got)
	}
	c = &Checker{}
	c.checkViewAsyncDataflow("view.pages.x.actions.run", "page-action-steps", makeSteps(true), index, nil, refStep)
	if len(c.errs) != 0 {
		t.Fatalf("wait=true output use rejected: %v", c.errs)
	}
}
