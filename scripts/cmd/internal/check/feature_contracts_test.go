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

// TestFeatureContainerRuleIDs 确保新增的 iframe/popup 结构规则已进入规则映射。
func TestFeatureContainerRuleIDs(t *testing.T) {
	for _, marker := range []string{"[iframe-structure]", "[popup-structure]"} {
		id := marker[1 : len(marker)-1]
		if !knownRuleIDs[id] {
			t.Fatalf("rule id %q is missing from knownRuleIDs", id)
		}
	}
}

type featureMutation struct {
	file, old, new string
}

func mutateFeatureRepo(t *testing.T, mutations []featureMutation) []string {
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

// TestFeatureContractHardGates 覆盖迁移后仍必须保留的 feature.* 核心硬约束。
// 所有变异放在同一份 contracts 副本中只跑一次完整 checker，避免逐条重复加载全仓。
func TestFeatureContractHardGates(t *testing.T) {
	t.Parallel()
	mutations := []featureMutation{
		{"contracts/features/flows/account.yaml", "export: true", "export: false"},
		{"contracts/features/flows/account.yaml", "- feature.pages.account_create", "- feature.pages.not_found"},
		{"contracts/features/flows/account.yaml", "platform.rbac.permissions.accountUpdate", "platform.rbac.permissions.accountDelete"},
		{"contracts/features/flows/account.yaml", "code: 60007", "code: 99999"},
		{"contracts/features/pages/account_create.yaml", "- feature.pages.account_create.ui.body.createForm", "- feature.pages.nope.ui.body.createForm"},
		{"contracts/features/pages/login.yaml", "      - type: cap.services.auth.schemas.LoginInput", "      - type: _types.basics.string"},
		{"contracts/features/pages/login.yaml", "        goto: call\n      - id: call", "        async: {open: true, goto: read_device}\n        goto: call\n      - id: call"},
		{"contracts/features/pages/login.yaml", "        kind: providers", "        kind: perm"},
		{"contracts/features/pages/not_found.yaml", "  header: [ ]\n", "  header:\n    - id: backBtn\n      summary: \"重复的页脚按钮 ID\"\n      kind: action\n      widget: _widgets.action.button.variants.secondary\n      triggers:\n        - { event: click, action: feature.pages.not_found.actions.back, summary: \"返回上一页\" }\n"},
		{"contracts/features/pages/attachment_detail.yaml", "views: {kind: iframe_in, target: feature.iframes.attachment_guide}", "views: {kind: iframe_in, target: feature.pages.account_list}"},
		{"contracts/features/popups/account_filter_drawer.yaml", "owner_client: platform.registry.clients.admin", "owner_client: platform.registry.clients.ghost"},
		{"contracts/features/topics.yaml", "- feature.popups.account_delete_confirm.actions.confirm.steps.notify", "- feature.pages.not_found.actions.backHome.steps.nope"},
		{"contracts/features/widgets.yaml", "feature.pages.account_detail.ui.body.detailFields", "feature.pages.nope.ui.body.unknown"},
		{"contracts/features/routes.yaml", "page: feature.pages.account_list", "page: feature.pages.nope"},
	}
	wants := []string{
		"[flow-info]", "[page-protocol]", "[permission-requirement-sync]", "[flow-step-errors]",
		"[page-widget-binding]", "[page-widget-binds]", "[page-action-steps]", "[page-action-steps]",
		"[page-structure]", "[page-action-effects]", "[popup-structure]", "[topic-structure]",
		"[widget-usage-coverage]", "[route-structure]",
	}
	errs := mutateFeatureRepo(t, mutations)
	joined := strings.Join(errs, "\n")
	for _, want := range wants {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected rule %s, got:\n%s", want, joined)
		}
	}
}

func TestFeatureReverseDestructiveGuards(t *testing.T) {
	t.Parallel()
	t.Run("source schema must cover every required action param", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/login.yaml", "          - { id: password, description: \"密码\", value: cap.services.auth.schemas.LoginInput.password, type: _types.basics.string, nullable: true, edit: true, validation: \"可空；填写时必须为文本，不能只包含空白字符，并满足字段长度与格式要求。\", autocomplete: current-password, secret: true }\n", ""},
		})
		joined := strings.Join(errs, "\n")
		want := "schemas are missing required action param password"
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q, got:\n%s", want, joined)
		}
	})
}

func TestFlowStepAnchorGuards(t *testing.T) {
	t.Parallel()
	const anchor = "        goto: login\n"
	const withRefs = "        validations: [ data.entities.auth_pwd.validation.lock_consistency ]\n        lifecycles: [ cap.lifecycles.account.transitions.activate ]\n        goto: login\n"

	t.Run("missing reverse anchors are reported", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/flows/auth.yaml", anchor, withRefs},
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
		bad := "        validations: [ data.entities.auth_pwd.validation.missing ]\n        lifecycles: [ cap.lifecycles.account.transitions.missing ]\n        goto: login\n"
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/flows/auth.yaml", anchor, bad},
		})
		joined := strings.Join(errs, "\n")
		for _, want := range []string{
			"unknown validation data.entities.auth_pwd.validation.missing",
			"unknown lifecycle action/gate cap.lifecycles.account.transitions.missing",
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
	flows, _, err := contractspec.LoadSchemaByType(root, "feature.flows")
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
			t.Fatalf("feature.flows operation id pattern %q on %q: got %v, want %v", opID.Pattern, tc.id, !tc.ok, tc.ok)
		}
	}
	pages, _, err := contractspec.LoadSchemaByType(root, "feature.pages")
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
		t.Fatalf("feature.pages actions key_patterns must allow lowerCamelCase without underscore prefix: %v", actions.KeyPatterns)
	}
}

func TestFlowInfoNameIsUniqueAcrossFlows(t *testing.T) {
	t.Parallel()
	errs := mutateFeatureRepo(t, []featureMutation{
		{"contracts/features/flows/attachment.yaml", "  name: Attachment\n", "  name: Account\n"},
	})
	joined := strings.Join(errs, "\n")
	want := "info.name \"Account\" duplicates contracts/features/flows/account.yaml"
	if !strings.Contains(joined, want) {
		t.Fatalf("expected %q, got:\n%s", want, joined)
	}
	if !strings.Contains(joined, "[flow-info]") {
		t.Fatalf("expected flow-info rule, got:\n%s", joined)
	}
}

func TestBusinessNameRejectsUniformSuffix(t *testing.T) {
	t.Parallel()
	errs := mutateFeatureRepo(t, []featureMutation{
		{"contracts/data/queries/account.yaml", "  name: Account\n", "  name: AccountQueries\n"},
		{"contracts/capabilities/services/account.yaml", "  name: Account\n", "  name: AccountService\n"},
		{"contracts/capabilities/protocols/http/account.yaml", "  name: Account\n", "  name: AccountApi\n"},
		{"contracts/features/flows/account.yaml", "  name: Account\n", "  name: AccountFlow\n"},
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

func TestFeaturePageSchemaReworkEnforcement(t *testing.T) {
	t.Parallel()
	mutations := []featureMutation{
		{
			"contracts/features/pages/account_list.yaml",
			"      kind: display\n      widget: _widgets.display.table.variants.default",
			"      kind: action\n      widget: _widgets.display.table.variants.default",
		},
		{
			"contracts/features/pages/account_list.yaml",
			"value: \"cap.services.account.schemas.AccountPage.items[].nickname\"",
			"value: \"cap.services.account.schemas.AccountPage.items[].ghost_field\"",
		},
		{
			"contracts/features/pages/account_list.yaml",
			`validation: "可空；填写时必须为文本，不能只包含空白字符，并满足字段长度与格式要求。"`,
			`validation: "TODO"`,
		},
		{
			"contracts/features/pages/account_list.yaml",
			"inputs: [status]",
			"inputs: [status, ghost]",
		},
		{
			"contracts/features/pages/login.yaml",
			`provider: "读取浏览器本地保存的当前设备标识，缺失时由客户端生成并持久化。"`,
			`provider: "if (deviceId) { readDevice() }"`,
		},
		{
			"contracts/features/pages/current_account.yaml",
			"        provider: \"从本地会话存储读取当前用户的刷新令牌，为刷新 JWT 准备凭据。\"\n",
			"",
		},
		{
			"contracts/features/pages/account_detail.yaml",
			"      kind: display\n      widget: _widgets.display.detail.variants.default",
			"      kind: feedback\n      widget: _widgets.feedback.toast.variants.info",
		},
		{
			"contracts/features/pages/not_found.yaml",
			"    - id: titleCopy\n      summary: \"404 提示标题\"\n      kind: display\n      widget: _widgets.display.text.variants.body\n      bind: [ info.params.default ]\n",
			"    - id: titleCopy\n      summary: \"404 提示标题\"\n      kind: display\n      widget: _widgets.display.text.variants.body\n      bind: [ info.params.default ]\n      container:\n        layout: _widgets.page.page.variants.default\n        scroll: none\n        overflow: clip\n        stretch: false\n      children:\n        - id: extraCopy\n          summary: \"附加提示\"\n          kind: display\n          widget: _widgets.display.text.variants.body\n          bind: [ info.params.default ]\n",
		},
	}
	errs := mutateFeatureRepo(t, mutations)
	joined := strings.Join(errs, "\n")
	for _, want := range []string{
		"group display must equal kind action",
		"must reference a field that exists in cap.services.account.schemas.AccountPage",
		"validation must be natural-language validation text",
		"when inputs contains ghost which is not declared in step.input",
		"providers step provider must be a natural-language step description",
		"providers step requires non-empty provider description",
		"container.layout must reference the layout group",
		"must not render toast directly; open feature.popups.common_toast instead",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q, got:\n%s", want, joined)
		}
	}
}

func TestFeaturePageWhenAcceptsMultipleInputs(t *testing.T) {
	t.Parallel()
	errs := mutateFeatureRepo(t, []featureMutation{
		{
			"contracts/features/pages/account_list.yaml",
			"          - { id: status, value: feature.pages.account_list.actions.loadList.steps.load.output.page.items.status, description: \"输入 status\" }\n",
			"          - {id: status, value: feature.pages.account_list.actions.loadList.steps.load.output.page.items.status,\n            description: \"输入 status\"}\n          - {id: nickname, value: feature.pages.account_list.actions.loadList.steps.load.output.page.items.nickname, description: \"输入昵称\"}\n",
		},
		{
			"contracts/features/pages/account_list.yaml",
			"inputs: [status]",
			"inputs: [status, nickname]",
		},
	})
	if len(errs) != 0 {
		t.Fatalf("multi-input page when was rejected:\n%s", strings.Join(errs, "\n"))
	}
}

func TestFeatureSourceNestedValuePathValidation(t *testing.T) {
	t.Parallel()
	errs := mutateFeatureRepo(t, []featureMutation{
		{
			"contracts/features/pages/attachment_list.yaml",
			`cap.services.attachment.schemas.AttachmentPage.items[].original_name`,
			`cap.services.attachment.schemas.AttachmentPage.items[].ghost_name`,
		},
		{
			"contracts/features/pages/attachment_list.yaml",
			`cap.services.attachment.schemas.AttachmentPage.items[].content_type`,
			`cap.services.attachment.schemas.AttachmentPage.items.content_type`,
		},
		{
			"contracts/features/pages/attachment_list.yaml",
			`cap.services.attachment.schemas.AttachmentPage.items[].size_bytes`,
			`cap.services.attachment.schemas.AttachmentPage.items[].size_bytes[]`,
		},
		{
			"contracts/features/pages/attachment_detail.yaml",
			`data.entities.attachment.replaces.original_name`,
			`data.entities.attachment.replaces.ghost_name`,
		},
	})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[page-widget-binds]") {
		t.Fatalf("nested source path mutations were not rejected: %s", joined)
	}
	if got := strings.Count(joined, "must reference a field that exists in cap.services.attachment.schemas.AttachmentPage"); got != 3 {
		t.Fatalf("expected three invalid array/item paths, got %d:\n%s", got, joined)
	}
	if !strings.Contains(joined, "must reference a field that exists in data.entities.attachment") {
		t.Fatalf("invalid nested object path was not rejected: %s", joined)
	}
}
