package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// TestFeatureContractRewriteTemplateShape locks the new feature template fields and order.
func TestFeatureContractRewriteTemplateShape(t *testing.T) {
	root := repoRoot(t)
	for _, typ := range []string{"feature.pages", "feature.iframes", "feature.popups"} {
		schema, _, err := contractspec.LoadSchemaByType(root, typ)
		if err != nil {
			t.Fatal(err)
		}
		info := requireField(t, schema.Fields, "info")
		flows := requireField(t, info.Fields, "flows")
		if !flows.Required || !flows.Generated || flows.MinItems != nil || !strings.Contains(flows.Type, "list") {
			t.Fatalf("%s info.flows must be a required generated list without min_items: %+v", typ, flows)
		}
		requireOrder(t, info.Fields, "routes", "topics", "flows", "exports", "inits")
		topics := requireField(t, info.Fields, "topics")
		if topics.Type != "_types.structures.list<_types.structures.object>" || topics.Generated || !topics.Required {
			t.Fatalf("%s info.topics must be a hand-written list<{topic,consumer}> truth source: %+v", typ, topics)
		}
		requireOrder(t, topics.ItemFields, "topic", "consumer")
		params := requireField(t, info.Fields, "params")
		returns := requireField(t, info.Fields, "returns")
		if params.Required || returns.Required {
			t.Fatalf("%s info.params/info.returns must be optional and omitted when empty: %+v %+v", typ, params, returns)
		}

		node := schema.Nodes["page_widget"]
		bind := requireField(t, node, "bind")
		if !strings.Contains(bind.Pattern, "sources\\.") || !strings.Contains(bind.Pattern, "info\\.(params|returns)") {
			t.Fatalf("%s bind pattern must require full sources/info paths: %+v", typ, bind)
		}
		requireOrder(t, node, "bind", "enable", "visible")
		if _, ok := contractspec.FindField(node, "on_created"); ok {
			t.Fatalf("%s page_widget must not keep on_created", typ)
		}
		if _, ok := contractspec.FindField(node, "on_hided"); !ok {
			t.Fatalf("%s page_widget must expose on_hided", typ)
		}
		triggers := requireField(t, node, "triggers")
		if _, ok := contractspec.FindField(triggers.ItemFields, "enable"); ok {
			t.Fatalf("%s triggers.enable must be removed", typ)
		}
		container := requireField(t, node, "container")
		if _, ok := contractspec.FindField(container.Fields, "items"); ok {
			t.Fatalf("%s container.items must be removed", typ)
		}

		sources := requireField(t, schema.Fields, "sources")
		sourceActions := requireField(t, sources.ItemFields, "actions")
		requireOrder(t, sourceActions.ItemFields, "kind", "action")
		if _, ok := contractspec.FindField(sourceActions.ItemFields, "field"); ok {
			t.Fatalf("%s sources.actions.field must be removed", typ)
		}
		pageActions := requireField(t, schema.Fields, "actions")
		steps := requireField(t, pageActions.ItemFields, "steps")
		errors := requireField(t, steps.ItemFields, "errors")
		show := requireField(t, errors.ItemFields, "show")
		if show.Type != "_types.structures.object" {
			t.Fatalf("%s errors.show must be an object: %+v", typ, show)
		}
		requireOrder(t, show.Fields, "kind", "title", "target")
		if _, ok := contractspec.FindField(errors.ItemFields, "description"); ok {
			t.Fatalf("%s errors.description must move to show.title", typ)
		}
		infoRoutes := requireField(t, info.Fields, "routes")
		for _, key := range []string{"pages", "iframes", "popups"} {
			route := requireField(t, infoRoutes.Fields, key)
			requireOrder(t, route.ItemFields, "target", "action")
		}
	}
	pageActions := requireField(t, mustSchema(t, root, "feature.pages").Fields, "actions")
	steps := requireField(t, pageActions.ItemFields, "steps")
	errors := requireField(t, steps.ItemFields, "errors")
	seqField := requireField(t, requireField(t, errors.ItemFields, "show").Fields, "kind")
	if !strings.Contains(fmt.Sprint(seqField.Enum), "iframes") || strings.Contains(fmt.Sprint(seqField.Enum), "inline") {
		t.Fatalf("errors.show.kind must rename inline to iframes: %v", seqField.Enum)
	}
	views := requireField(t, steps.ItemFields, "views")
	requireOrder(t, views.Fields, "kind", "target", "description")
	kind := requireField(t, views.Fields, "kind")
	if !strings.Contains(fmt.Sprint(kind.Enum), "visible") {
		t.Fatalf("views.kind must include visible: %v", kind.Enum)
	}

	routes := mustSchema(t, root, "feature.routes")
	requireOrder(t, routes.Fields, "redirects", "codes", "clients")
	codes := requireField(t, routes.Fields, "codes")
	if _, ok := contractspec.FindField(codes.ItemFields, "kind"); !ok {
		t.Fatalf("feature.routes.codes item must declare kind/target: %+v", codes)
	}
}

func mustSchema(t *testing.T, root, typ string) *contractspec.Schema {
	t.Helper()
	s, _, err := contractspec.LoadSchemaByType(root, typ)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFeatureContractRewriteBindAndShowRejections(t *testing.T) {
	t.Parallel()
	t.Run("bind requires complete path", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "bind: [sources.list]", "bind: [ list ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "must be sources.<sourceKey> or info.params|returns.<signature>") {
			t.Fatalf("bare bind id must be rejected, got:\n%s", joined)
		}
	})
	t.Run("show target must match kind", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "target: feature.popups.common_alert }", "target: feature.popups.common_toast }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-lifecycle]") || !strings.Contains(joined, "show kind=alert must target feature.popups.common_alert") {
			t.Fatalf("invalid show target must be rejected, got:\n%s", joined)
		}
	})
	t.Run("routes.codes filters page errors", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "            code: 60007", "            code: 99999"},
		})
		// 60007 is not the error's mapped code, so the normal code mismatch must still fire.
		if !strings.Contains(strings.Join(errs, "\n"), "must be 60007") {
			t.Fatalf("expected normal biz-code check, got: %v", errs)
		}
		errs = mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "          - error: platform.errors.account.errors.AccountAlreadyDeleted\n            code: 60007", "          - error: platform.errors.account.errors.AuthTokenExpired\n            code: 60021"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-lifecycle]") || !strings.Contains(joined, "handled by feature.routes.codes") {
			t.Fatalf("routes.codes handled business code must be filtered from page errors, got:\n%s", joined)
		}
	})
	t.Run("info.flows must be generated and exact", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "    - feature.flows.account.operations.browse.steps.load\n", ""},
		})
		if !strings.Contains(strings.Join(errs, "\n"), "info.flows omits referenced flow step") {
			t.Fatalf("missing info.flows entry must be rejected, got: %v", errs)
		}
	})
	t.Run("views.kind=visible accepts a widget target", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "views: {kind: popup_in, target: feature.popups.account_filter_drawer}", "views: {kind: visible, target: feature.pages.account_list.ui.body.accountTable}"},
		})
		joined := strings.Join(errs, "\n")
		if strings.Contains(joined, "unknown views.kind") || strings.Contains(joined, "must be a widget path") {
			t.Fatalf("views.kind=visible must accept a current-container widget target, got:\n%s", joined)
		}
	})
	t.Run("expanded routes.codes filter page errors", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "          - error: platform.errors.account.errors.AccountAlreadyDeleted\n            code: 60007", "          - error: platform.errors.base.errors.CommonInternal\n            code: 10007"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-lifecycle]") || !strings.Contains(joined, "handled by feature.routes.codes") {
			t.Fatalf("expanded routes.codes must filter handled page errors, got:\n%s", joined)
		}
	})
	t.Run("routes.codes target must match kind", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/routes.yaml", `  10007: { kind: alert, target: feature.popups.common_alert }`, `  10007: { kind: alert, target: feature.popups.common_toast }`},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[route-structure]") || !strings.Contains(joined, "alert target must be feature.popups.common_alert") {
			t.Fatalf("invalid routes.codes target must be rejected, got:\n%s", joined)
		}
	})
	t.Run("nested fields require structured parent", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_list.yaml", "value: cap.services.account.schemas.AccountPage.items", "value: cap.services.account.schemas.AccountPage.limit"},
			{"contracts/features/pages/account_list.yaml", "type: _types.structures.list<data.entities.account>", "type: _types.customs.PageLimit"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "not structured and cannot declare nested fields") {
			t.Fatalf("nested fields on scalar parent must be rejected, got:\n%s", joined)
		}
	})
}

func TestFeatureSurvivingRuleIDs(t *testing.T) {
	tests := []struct {
		name, file, old, new, rule string
	}{
		{"page-widget-ref", "contracts/features/pages/account_list.yaml", "  page: _widgets.page.dashboard.variants.default\n", "  page: _widgets.page.dashboard.variants.missing\n", "page-widget-ref"},
		{"page-returns", "contracts/features/pages/account_create.yaml", "        output: [ ]\n        errors: [ ]\n        views: { kind: page_out, target: feature.pages.account_create }\n", "        output: [ { id: value, type: _types.basics.string, nullable: false, description: \"返回值\" } ]\n        errors: [ ]\n        views: { kind: page_out, target: feature.pages.account_create }\n", "page-returns"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateFeatureRepo(t, []featureMutation{{tc.file, tc.old, tc.new}})
			mustContainRule(t, errs, tc.rule)
		})
	}
}

func TestFeatureTopicTruthAndDataChain(t *testing.T) {
	cases := []struct {
		name, file, old, new, rule, text string
	}{
		{
			"info.topics consumer must be local",
			"contracts/features/pages/account_detail.yaml",
			"consumer: feature.pages.account_detail.actions.refreshAfterDelete",
			"consumer: feature.pages.account_detail.actions.ghost",
			"page-topics",
			"consumer feature.pages.account_detail.actions.ghost must be a local action",
		},
		{
			"info.topics topic must exist",
			"contracts/features/pages/account_detail.yaml",
			"topic: feature.topics.broadcasts.accountDeleted",
			"topic: feature.topics.broadcasts.missing",
			"page-topics",
			"is not declared in feature.topics.broadcasts",
		},
		{
			"topics subscribers must match info.topics truth source",
			"contracts/features/topics.yaml",
			"      - feature.pages.account_detail.actions.refreshAfterDelete\n",
			"      - feature.pages.account_detail.actions.ghostSubscriber\n",
			"topic-structure",
			"do not match container info.topics",
		},
		{
			"by_returns action returns must have schema item",
			"contracts/features/pages/account_detail.yaml",
			"- { id: account, type: data.entities.account, value: feature.pages.account_detail.actions.loadDetail.steps.load.output.account, nullable: false, description: \"动作产出 account\" }",
			"- { id: account, type: _types.basics.string, value: feature.pages.account_detail.actions.loadDetail.steps.load.output.account, nullable: false, description: \"动作产出 account\" }",
			"page-widget-binds",
			"has no corresponding schemas item",
		},
		{
			"to_params action param type must match schema field",
			"contracts/features/pages/account_detail.yaml",
			"      - { id: reason, type: _types.customs.AccountSuspendReason, nullable: false, description: \"表单字段 reason\" }",
			"      - { id: reason, type: _types.basics.integer.32, nullable: false, description: \"表单字段 reason\" }",
			"page-widget-binds",
			"does not match action feature.pages.account_detail.actions.suspend param reason type _types.basics.integer.32",
		},
		{
			"empty info params default must be omitted",
			"contracts/features/pages/account_create.yaml",
			"info:\n  name: AccountCreatePage\n",
			"info:\n  name: AccountCreatePage\n  params:\n    default: [ ]\n",
			"page-structure",
			"must declare at least one item; omit the field instead of writing an empty default signature",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateFeatureRepo(t, []featureMutation{{tc.file, tc.old, tc.new}})
			mustContainRule(t, errs, tc.rule)
			if !strings.Contains(strings.Join(errs, "\n"), tc.text) {
				t.Fatalf("expected %q, got:\n%s", tc.text, strings.Join(errs, "\n"))
			}
		})
	}
}

func TestFeatureSourceDataChainBoundaries(t *testing.T) {
	t.Run("to_params nullable source field requires nullable action param", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/login.yaml", "      - { id: password, type: _types.basics.string, nullable: true, description: \"表单字段 password\" }", "      - { id: password, type: _types.basics.string, nullable: false, description: \"表单字段 password\" }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "field password is nullable but action feature.pages.login.actions.submit param password is not") {
			t.Fatalf("nullable source drift must be rejected, got:\n%s", joined)
		}
	})
	t.Run("sources.actions does not validate action reference", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "      - { kind: by_returns, action: feature.pages.account_detail.actions.loadDetail }", "      - { kind: by_returns, action: feature.pages.account_detail.actions.ghost }"},
		})
		if len(errs) != 0 {
			t.Fatalf("sources.actions must only validate parameters, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("by_returns allows schema items beyond action returns", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "          - { id: updatedAt, description: \"账号资料最近更新时间\", value: data.entities.account.updated_at, type: _types.basics.timestamp.long, nullable: true }\n", "          - { id: updatedAt, description: \"账号资料最近更新时间\", value: data.entities.account.updated_at, type: _types.basics.timestamp.long, nullable: true }\n      - type: cap.services.account.schemas.AccountPage\n        fields:\n          - { id: pageLimit, description: \"当前分页大小\", value: cap.services.account.schemas.AccountPage.limit, type: _types.customs.PageLimit, nullable: false }\n"},
		})
		if len(errs) != 0 {
			t.Fatalf("extra source schema item must be allowed, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("source field default null requires nullable", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/dictionary_detail.yaml", "          - { id: sort, description: \"同级字典节点排序值\", value: data.entities.dictionary.sort, type: _types.basics.integer.32, nullable: false, edit: true, validation: \"不得为空；必须满足字段说明对应的类型与格式要求。\" }", "          - { id: sort, description: \"同级字典节点排序值\", value: data.entities.dictionary.sort, type: _types.basics.integer.32, nullable: false, default: null, edit: true, validation: \"不得为空；必须满足字段说明对应的类型与格式要求。\" }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "default null requires nullable: true") {
			t.Fatalf("null default on non-nullable source field must be rejected, got:\n%s", joined)
		}
	})
	t.Run("source field default type must match", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/dictionary_detail.yaml", "          - { id: sort, description: \"同级字典节点排序值\", value: data.entities.dictionary.sort, type: _types.basics.integer.32, nullable: false, edit: true, validation: \"不得为空；必须满足字段说明对应的类型与格式要求。\" }", "          - { id: sort, description: \"同级字典节点排序值\", value: data.entities.dictionary.sort, type: _types.basics.integer.32, nullable: false, default: bad, edit: true, validation: \"不得为空；必须满足字段说明对应的类型与格式要求。\" }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "default bad is not compatible with _types.basics.integer.32") {
			t.Fatalf("wrong-typed source field default must be rejected, got:\n%s", joined)
		}
	})

	t.Run("nullable by_returns propagates to matching source fields", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "- { id: account, type: data.entities.account, value: feature.pages.account_detail.actions.loadDetail.steps.load.output.account, nullable: false, description: \"动作产出 account\" }", "- { id: account, type: data.entities.account, value: feature.pages.account_detail.actions.loadDetail.steps.load.output.account, nullable: true, description: \"动作产出 account\" }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "field nickname is non-nullable but action feature.pages.account_detail.actions.loadDetail return account is nullable") {
			t.Fatalf("nullable return must propagate to source fields, got:\n%s", joined)
		}
	})
	t.Run("multiple by_returns actions may share one source", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "      - { kind: by_returns, action: feature.pages.account_detail.actions.loadDetail }\n    widgets: [ ui.header.numberTitle, ui.header.statusBadge, ui.body.detailFields, ui.body.editForm ]\n", "      - { kind: by_returns, action: feature.pages.account_detail.actions.loadDetail }\n      - { kind: by_returns, action: feature.pages.account_detail.actions.edit }\n    widgets: [ ui.header.numberTitle, ui.header.statusBadge, ui.body.detailFields, ui.body.editForm ]\n"},
		})
		if len(errs) != 0 {
			t.Fatalf("multiple by_returns actions sharing a source must be allowed, got:\n%s", strings.Join(errs, "\n"))
		}
	})

}
