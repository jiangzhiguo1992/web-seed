package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		if !strings.Contains(string(data), m.old) {
			t.Fatalf("mutation target not found in %s: %q", m.file, m.old)
		}
		next := strings.Replace(string(data), m.old, m.new, 1)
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
		{"contracts/features/pages/account_create.yaml", "- feature.pages.account_create.sources.form", "- feature.pages.nope.sources.x"},
		{"contracts/features/pages/login.yaml", "schema: { type: _types.structures.object", "schema: {type: _types.basics.string"},
		{"contracts/features/pages/login.yaml", "        goto: call\n      - id: call", "        async: {open: true, goto: read_device}\n        goto: call\n      - id: call"},
		{"contracts/features/pages/login.yaml", "        kind: providers", "        kind: perm"},
		{"contracts/features/pages/not_found.yaml", "- { id: titleCopy, layout: \"按父级布局排列\" }", "- { id: nope, layout: \"按父级布局排列\" }"},
		{"contracts/features/pages/attachment_detail.yaml", "views: { kind: iframe_in, target: feature.iframes.attachment_guide }", "views: {kind: iframe_in, target: feature.pages.account_list}"},
		{"contracts/features/popups/account_filter_drawer.yaml", "owner_client: platform.registry.clients.admin", "owner_client: platform.registry.clients.ghost"},
		{"contracts/features/topics.yaml", "- feature.popups.account_delete_confirm.actions._confirm.steps.notify", "- feature.pages.not_found.actions._backHome.steps.nope"},
		{"contracts/features/widgets.yaml", "- feature.pages.account_detail.ui.body.detailError", "- feature.pages.nope.ui.body.x"},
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
	t.Run("cross-flow pipeline cannot call unexported operation", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/flows/dictionary.yaml", "- { operation: list }\n        - { operation: import }", "- { operation: feature.flows.account.operations.browse }\n        - { operation: import }"},
			{"contracts/features/flows/account.yaml", "  - id: browse\n    summary: \"查看账号列表\"\n    export: true", "  - id: browse\n    summary: \"查看账号列表\"\n    export: false"},
		})
		joined := strings.Join(errs, "\n")
		want := "pipeline importData calls external operation feature.flows.account.operations.browse which is not exported"
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q, got:\n%s", want, joined)
		}
	})

	t.Run("source schema must cover every required action param", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/login.yaml", ", { description: \"密码\", name: password, type: _types.basics.string, nullable: false, edit: true, autocomplete: current-password, secret: true }", ""},
		})
		joined := strings.Join(errs, "\n")
		want := "source form schema is missing required action param password"
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q, got:\n%s", want, joined)
		}
	})
}

func TestFlowStepAnchorGuards(t *testing.T) {
	t.Parallel()
	const anchor = "\n          - error: platform.errors.account.errors.AuthLocked\n            code: 60009\n            sources:\n              - self\n        rules:"
	const withRefs = "\n          - error: platform.errors.account.errors.AuthLocked\n            code: 60009\n            sources:\n              - self\n        validations: [ data.entities.auth_pwd.validation.lock_consistency ]\n        lifecycles: [ cap.lifecycles.account.transitions.activate ]\n        rules:"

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
		bad := "\n          - error: platform.errors.account.errors.AuthLocked\n            code: 60009\n            sources:\n              - self\n        validations: [ data.entities.auth_pwd.validation.missing ]\n        lifecycles: [ cap.lifecycles.account.transitions.missing ]\n        rules:"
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

func TestFlowOperationExportPrefixIsEnforced(t *testing.T) {
	t.Parallel()
	const browse = "  - id: browse\n    summary: \"查看账号列表\"\n    export: true\n"
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "unexported operation requires underscore",
			old:  browse,
			new:  "  - id: browse\n    summary: \"查看账号列表\"\n    export: false\n",
			want: "unexported operation \"browse\" must use the private _ prefix",
		},
		{
			name: "exported operation rejects underscore",
			old:  "  - id: browse\n    summary: \"查看账号列表\"\n",
			new:  "  - id: _browse\n    summary: \"查看账号列表\"\n",
			want: "exported operation \"_browse\" must not use the private _ prefix",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateFeatureRepo(t, []featureMutation{
				{"contracts/features/flows/account.yaml", tc.old, tc.new},
			})
			joined := strings.Join(errs, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("expected %q, got:\n%s", tc.want, joined)
			}
			if !strings.Contains(joined, "[flow-structure]") {
				t.Fatalf("expected flow-structure rule, got:\n%s", joined)
			}
		})
	}
}

func TestPageActionExportPrefixIsEnforced(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "unexported action requires underscore",
			old:  "  _loadList:\n",
			new:  "  loadList:\n",
			want: "unexported action loadList must use the private _ prefix",
		},
		{
			name: "exported action rejects underscore",
			old:  "  _loadList:\n    summary: \"加载账号列表\"\n",
			new:  "  _loadList:\n    summary: \"加载账号列表\"\n    export: true\n",
			want: "exported action _loadList must not use the private _ prefix",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateFeatureRepo(t, []featureMutation{
				{"contracts/features/pages/account_list.yaml", tc.old, tc.new},
			})
			joined := strings.Join(errs, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("expected %q, got:\n%s", tc.want, joined)
			}
			if !strings.Contains(joined, "[page-structure]") {
				t.Fatalf("expected page-structure rule, got:\n%s", joined)
			}
		})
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
