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
			t.Fatalf("%s info.params/info.returns must be optional so empty signatures are omitted: %+v %+v", typ, params, returns)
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
		if _, ok := contractspec.FindField(container.Fields, "layout"); ok {
			t.Fatalf("%s container.layout must move to page_widget.kind=layout", typ)
		}
		widget := requireField(t, node, "widget")
		if !strings.Contains(widget.Pattern, "feature\\.iframes") || !strings.Contains(widget.Pattern, "layout") {
			t.Fatalf("%s page_widget.widget must accept _widgets.layout and feature.iframes refs: %+v", typ, widget)
		}

		sources := requireField(t, schema.Fields, "sources")
		schemas := requireField(t, sources.ItemFields, "schemas")
		schemaID := requireField(t, schemas.ItemFields, "id")
		if !schemaID.Required || schemaID.Pattern != "^[a-z][a-zA-Z0-9]*$" {
			t.Fatalf("%s source schema id must be required lowerCamelCase: %+v", typ, schemaID)
		}
		requireOrder(t, schemas.ItemFields, "id", "type", "fields")
		sourceActions := requireField(t, sources.ItemFields, "actions")
		requireOrder(t, sourceActions.ItemFields, "kind", "action", "values")
		values := requireField(t, sourceActions.ItemFields, "values")
		if !values.Required || !values.Unique || values.MinItems == nil || fmt.Sprint(values.MinItems) != "1" {
			t.Fatalf("%s sources.actions.values must be a required unique non-empty list: %+v", typ, values)
		}
		if values.Pattern != "^sources\\.[a-z][a-z0-9_]*\\.schemas\\.[a-z][a-zA-Z0-9]*$" {
			t.Fatalf("%s sources.actions.values must use full source-to-schema paths: %q", typ, values.Pattern)
		}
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
	t.Run("source.widgets must match widgets binding it", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "    widgets: [ ui.header.numberTitle, ui.header.statusBadge, ui.body.detailFields, ui.body.editForm ]", "    widgets: [ ui.header.numberTitle, ui.header.statusBadge, ui.body.detailFields ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "must equal widgets binding sources.detail") {
			t.Fatalf("source.widgets drift must be rejected, got:\n%s", joined)
		}
	})
	t.Run("widget.bind must name an existing source", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "      bind: [ sources.detail ]", "      bind: [ sources.ghost ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "binds unknown source sources.ghost") {
			t.Fatalf("unknown source bind must be rejected, got:\n%s", joined)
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
	t.Run("sources.actions must reference a local action", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "      - { kind: by_returns, action: feature.pages.account_detail.actions.loadDetail, values: [ sources.detail.schemas.account ] }", "      - { kind: by_returns, action: feature.pages.account_detail.actions.ghost, values: [ sources.detail.schemas.account ] }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "unknown local action feature.pages.account_detail.actions.ghost") {
			t.Fatalf("unknown local action must be rejected, got:\n%s", joined)
		}
	})
	t.Run("sources.actions.values must resolve to an existing schema", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "values: [ sources.detail.schemas.account ]", "values: [ sources.detail.schemas.ghost ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "references unknown schema ghost") {
			t.Fatalf("dangling schema value must be rejected, got:\n%s", joined)
		}
	})
	t.Run("sources.actions.values cannot cross source keys", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "values: [ sources.detail.schemas.account ]", "values: [ sources.form.schemas.suspendAccountInput ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "must stay within source detail") {
			t.Fatalf("cross-source value must be rejected, got:\n%s", joined)
		}
	})
	t.Run("every source schema must be referenced by values", func(t *testing.T) {
		old := "    actions:\n      - { kind: by_returns, action: feature.pages.account_detail.actions.loadDetail, values: [ sources.detail.schemas.account ] }"
		extra := "      - id: unusedAccount\n        type: data.entities.account\n        fields:\n          - { id: unusedNickname, description: \"未被引用的账号昵称\", value: data.entities.account.nickname, type: _types.customs.AccountNickname, nullable: false }\n"
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", old, extra + old},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "schema unusedAccount is not referenced by any sources.actions.values") {
			t.Fatalf("unreferenced schema must be rejected, got:\n%s", joined)
		}
	})
	t.Run("by_returns selected schema type must match action returns", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "      - { kind: to_params, action: feature.pages.account_detail.actions.suspend, values: [ sources.form.schemas.suspendAccountInput ] }", "      - { kind: by_returns, action: feature.pages.account_detail.actions.suspend, values: [ sources.form.schemas.suspendAccountInput ] }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "has no corresponding return in action feature.pages.account_detail.actions.suspend") {
			t.Fatalf("by_returns schema/return mismatch must be rejected, got:\n%s", joined)
		}
	})
	t.Run("to_params selected schema must provide an action param", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_create.yaml", "      - { kind: to_params, action: feature.pages.account_create.actions.submit, values: [ sources.form.schemas.createAccountInput ] }", "      - { kind: to_params, action: feature.pages.account_create.actions.back, values: [ sources.form.schemas.createAccountInput ] }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "schema createAccountInput in values does not provide any param of action feature.pages.account_create.actions.back") {
			t.Fatalf("unrelated to_params schema must be rejected, got:\n%s", joined)
		}
	})
	t.Run("multiple by_returns actions may share one source", func(t *testing.T) {
		old := "      - { kind: by_returns, action: feature.pages.account_detail.actions.loadDetail, values: [ sources.detail.schemas.account ] }"
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", old, old + "\n      - { kind: by_returns, action: feature.pages.account_detail.actions.edit, values: [ sources.detail.schemas.account ] }"},
		})
		if len(errs) != 0 {
			t.Fatalf("multiple by_returns actions sharing one schema must be allowed, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("one source may feed multiple to_params actions", func(t *testing.T) {
		errs := mutateFeatureRepo(t, nil)
		if len(errs) != 0 {
			t.Fatalf("shared source with multiple to_params actions must be valid, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("empty source.widgets is rejected by schema min_items", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/dictionary_code_detail.yaml", "      bind: [ sources.detail ]\n", ""},
			{"contracts/features/pages/dictionary_code_detail.yaml", "    widgets: [ ui.body.detailWidget ]\n", "    widgets: [ ]\n"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[schema.range]") || !strings.Contains(joined, "sources.detail.widgets: 0 items < min_items 1") {
			t.Fatalf("empty source.widgets must be owned by the schema constraint, got:\n%s", joined)
		}
	})
}

func TestFeatureDisplayBindRequiresSources(t *testing.T) {
	t.Parallel()
	oldBlock := "    - id: detailFields\n      summary: \"账号资料详情\"\n      kind: display\n      widget: _widgets.display.detail.variants.default\n      bind: [ sources.detail ]\n"
	t.Run("display bind is required", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", oldBlock, strings.TrimSuffix(oldBlock, "      bind: [ sources.detail ]\n")},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "display widget ui.body.detailFields must declare bind to sources") {
			t.Fatalf("missing display bind must be rejected, got:\n%s", joined)
		}
	})
	t.Run("display bind must only use sources", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", oldBlock, strings.Replace(oldBlock, "bind: [ sources.detail ]", "bind: [ info.params.default ]", 1)},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "display widget ui.body.detailFields bind info.params.default must reference sources.<sourceKey>") {
			t.Fatalf("display bind to info signature must be rejected, got:\n%s", joined)
		}
	})
}

func TestFeatureLayoutWidgetRules(t *testing.T) {
	t.Parallel()
	t.Run("layout requires container", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/dictionary_detail.yaml", "      container:\n        scroll: vertical\n        overflow: clip\n        stretch: true\n", ""},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-ref]") || !strings.Contains(joined, "layout widget ui.body.detailWidget must declare container") {
			t.Fatalf("layout without container must be rejected, got:\n%s", joined)
		}
	})
	t.Run("non-layout rejects container and children", func(t *testing.T) {
		old := "      widget: _widgets.feedback.empty_state.variants.not_found\n"
		new := old + "      container:\n        scroll: none\n        overflow: clip\n        stretch: false\n"
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/not_found.yaml", old, new},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "widget ui.body.notFoundState may declare container or children only when kind=layout") {
			t.Fatalf("non-layout container must be rejected, got:\n%s", joined)
		}
	})
	t.Run("layout cannot reference iframe", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/dictionary_detail.yaml", "      widget: _widgets.layout.flex.variants.column", "      widget: feature.iframes.attachment_guide"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "kind=layout must reference _widgets.layout, not iframe feature.iframes.attachment_guide") {
			t.Fatalf("layout iframe reference must be rejected, got:\n%s", joined)
		}
	})
}

func TestFeatureTriggerUsedByBidirectionalChecks(t *testing.T) {
	t.Parallel()
	t.Run("used_by widget needs trigger or lifecycle binding", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "      triggers:\n        - { event: click, action: feature.pages.account_detail.actions.openSecurity, summary: \"账号安全\" }\n", ""},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "action openSecurity used_by") || !strings.Contains(joined, "must equal trigger/lifecycle/inits/topic refs []") {
			t.Fatalf("used_by drift after trigger removal must be rejected, got:\n%s", joined)
		}
	})
	t.Run("trigger requires matching used_by widget", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/account_detail.yaml", "    used_by:\n      - feature.pages.account_detail.ui.header.securityBtn\n", "    used_by:\n      - feature.pages.account_detail.info.inits.securityBtn\n"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "must equal trigger/lifecycle/inits/topic refs [feature.pages.account_detail.ui.header.securityBtn]") {
			t.Fatalf("trigger without used_by widget must be rejected, got:\n%s", joined)
		}
	})
}

func TestFeatureIframeWidgetEmbeddingRules(t *testing.T) {
	t.Parallel()
	t.Run("iframe widget target must exist", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/attachment_detail.yaml", "      widget: feature.iframes.attachment_guide", "      widget: feature.iframes.missing_guide"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-ref]") || !strings.Contains(joined, "references unknown iframe feature.iframes.missing_guide") {
			t.Fatalf("missing embedded iframe must be rejected, got:\n%s", joined)
		}
	})
	t.Run("embedded iframe inherits host routes", func(t *testing.T) {
		errs := mutateFeatureRepo(t, []featureMutation{
			{"contracts/features/pages/attachment_detail.yaml", "      widget: feature.iframes.attachment_guide", "      widget: _widgets.feedback.empty_state.variants.default"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "contracts/features/iframes/attachment_guide.yaml: info.routes.entry is stale") ||
			!strings.Contains(joined, "contracts/features/iframes/attachment_guide.yaml: info.routes.exit is stale") {
			t.Fatalf("embedded iframe route inheritance must be reflected in checker, got:\n%s", joined)
		}
	})
}

func TestFeatureEmptyInfoSignatureIsRejected(t *testing.T) {
	t.Parallel()
	errs := mutateFeatureRepo(t, []featureMutation{
		{"contracts/features/pages/account_create.yaml", "info:\n  name: AccountCreatePage\n", "info:\n  name: AccountCreatePage\n  params:\n    default: [ ]\n"},
	})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[page-structure]") || !strings.Contains(joined, "info.params.default must not be an empty signature") {
		t.Fatalf("empty info signature must be rejected, got:\n%s", joined)
	}
}
