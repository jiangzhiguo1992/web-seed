package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func schemaFieldNames(fields []Field) []string {
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Name)
	}
	return names
}

// TestViewContractRewriteTemplateShape locks the new view template fields and order.
func TestViewContractRewriteTemplateShape(t *testing.T) {
	root := repoRoot(t)
	for _, typ := range []string{"view.pages", "view.iframes", "view.popups"} {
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
		if params.Required {
			t.Fatalf("%s info.params must be optional so empty signatures are omitted: %+v", typ, params)
		}
		returns := requireField(t, info.Fields, "returns")
		if returns.Required {
			t.Fatalf("%s info.returns must be optional so empty signatures are omitted: %+v", typ, returns)
		}

		node := schema.Nodes["page_widget"]
		bind := requireField(t, node, "bind")
		if !strings.Contains(bind.Pattern, "sources\\.") || !strings.Contains(bind.Pattern, "info\\.(params|returns)") {
			t.Fatalf("%s bind pattern must require full sources/info paths: %+v", typ, bind)
		}
		requireOrder(t, node, "bind", "disabled", "visible")
		if _, ok := contractspec.FindField(node, "enable"); ok {
			t.Fatalf("%s page_widget must remove enable", typ)
		}
		disabled := requireField(t, node, "disabled")
		if disabled.Type != "_types.basics.string" || disabled.Required || disabled.Default != nil || !strings.Contains(disabled.Pattern, "\\.actions\\.") {
			t.Fatalf("%s page_widget.disabled must be the optional action-reference guard: %+v", typ, disabled)
		}
		if _, ok := contractspec.FindField(node, "on_created"); ok {
			t.Fatalf("%s page_widget must not keep on_created", typ)
		}
		if _, ok := contractspec.FindField(node, "on_hided"); !ok {
			t.Fatalf("%s page_widget must expose on_hided", typ)
		}
		triggers := requireField(t, node, "triggers")
		requireOrder(t, triggers.ItemFields, "event", "summary", "action", "params")
		triggerParams := requireField(t, triggers.ItemFields, "params")
		if !triggerParams.Required || triggerParams.Type != "_types.structures.list<_types.basics.string>" || triggerParams.Pattern != "^sources\\.[a-z][a-z0-9_]*\\.schemas\\.[a-z][a-zA-Z0-9]*$" {
			t.Fatalf("%s trigger.params must be a required source-schema path list: %+v", typ, triggerParams)
		}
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
		if !strings.Contains(widget.Pattern, "view\\.iframes") || !strings.Contains(widget.Pattern, "layout") {
			t.Fatalf("%s page_widget.widget must accept _widgets.layout and view.iframes refs: %+v", typ, widget)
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
		routeKeys := map[string][]string{
			"view.pages":   {"entry", "exit", "pages", "iframes", "popups"},
			"view.iframes": {"entry", "exit", "pages", "iframes", "popups"},
			"view.popups":  {"entry", "exit", "pages", "iframes", "popups"},
		}[typ]
		if got := fmt.Sprint(schemaFieldNames(infoRoutes.Fields)); got != fmt.Sprint(routeKeys) {
			t.Fatalf("%s info.routes fields = %s, want %v", typ, got, routeKeys)
		}
		for _, key := range []string{"pages", "iframes", "popups"} {
			route := requireField(t, infoRoutes.Fields, key)
			requireOrder(t, route.ItemFields, "target", "action")
		}
		switch typ {
		case "view.iframes":
			requireOrder(t, requireField(t, infoRoutes.Fields, "entry").ItemFields, "view", "value")
			if view := requireField(t, requireField(t, infoRoutes.Fields, "entry").ItemFields, "view"); !strings.Contains(view.Pattern, "pages|iframes|popups") {
				t.Fatalf("%s iframe entry.view must be a full view ID: %+v", typ, view)
			}
		case "view.popups":
			requireOrder(t, requireField(t, infoRoutes.Fields, "entry").ItemFields, "view", "action", "value")
			if view := requireField(t, requireField(t, infoRoutes.Fields, "entry").ItemFields, "view"); !strings.Contains(view.Pattern, "pages|iframes|popups") {
				t.Fatalf("%s popup entry.view must be a full view ID: %+v", typ, view)
			}
		}
	}
	pageActions := requireField(t, mustSchema(t, root, "view.pages").Fields, "actions")
	steps := requireField(t, pageActions.ItemFields, "steps")
	errors := requireField(t, steps.ItemFields, "errors")
	seqField := requireField(t, requireField(t, errors.ItemFields, "show").Fields, "kind")
	if !strings.Contains(fmt.Sprint(seqField.Enum), "iframes") || strings.Contains(fmt.Sprint(seqField.Enum), "inline") {
		t.Fatalf("errors.show.kind must include iframes and not old inline: %v", seqField.Enum)
	}
	views := requireField(t, steps.ItemFields, "views")
	requireOrder(t, views.Fields, "kind", "target")
	if _, ok := contractspec.FindField(views.Fields, "description"); ok {
		t.Fatal("views.description must be removed with kind=other")
	}
	kind := requireField(t, views.Fields, "kind")
	if !strings.Contains(fmt.Sprint(kind.Enum), "visible") {
		t.Fatalf("views.kind must include visible: %v", kind.Enum)
	}
	for _, want := range []string{"iframe_in", "iframe_out"} {
		if !strings.Contains(fmt.Sprint(kind.Enum), want) {
			t.Fatalf("views.kind must include %s: %v", want, kind.Enum)
		}
	}

	routes := mustSchema(t, root, "view.routes")
	requireOrder(t, routes.Fields, "redirects", "codes", "clients")
	codes := requireField(t, routes.Fields, "codes")
	if _, ok := contractspec.FindField(codes.ItemFields, "kind"); !ok {
		t.Fatalf("view.routes.codes item must declare kind/target: %+v", codes)
	}
	if codesKind := requireField(t, codes.ItemFields, "kind"); !strings.Contains(fmt.Sprint(codesKind.Enum), "iframes") {
		t.Fatalf("view.routes.codes.kind must include iframe branches: %v", codesKind.Enum)
	}
	routeClients := requireField(t, routes.Fields, "clients")
	if _, ok := contractspec.FindField(routeClients.Fields, "iframes"); !ok {
		t.Fatalf("view.routes.clients must mount iframes: %+v", routeClients)
	}
	registry := mustSchema(t, root, "plug.registry")
	registryClients := requireField(t, registry.Fields, "clients")
	if _, ok := contractspec.FindField(registryClients.ItemFields, "iframes"); !ok {
		t.Fatalf("plug.registry.clients must mount iframes: %+v", registryClients)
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

func TestViewContractRewriteBindAndShowRejections(t *testing.T) {
	t.Parallel()
	t.Run("bind requires complete path", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "bind: [sources.list]", "bind: [ list ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "must be sources.<sourceKey> or info.params|returns.<signature>") {
			t.Fatalf("bare bind id must be rejected, got:\n%s", joined)
		}
	})
	t.Run("source.widgets must match widgets binding it", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "    widgets: [ ui.header.numberTitle, ui.header.statusBadge, ui.body.detailFields, ui.body.editForm ]", "    widgets: [ ui.header.numberTitle, ui.header.statusBadge, ui.body.detailFields ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "must equal widgets binding sources.detail") {
			t.Fatalf("source.widgets drift must be rejected, got:\n%s", joined)
		}
	})
	t.Run("widget.bind must name an existing source", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "      bind: [ sources.detail ]", "      bind: [ sources.ghost ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "binds unknown source sources.ghost") {
			t.Fatalf("unknown source bind must be rejected, got:\n%s", joined)
		}
	})
	t.Run("show target must match kind", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "target: view.popups.common_alert }", "target: view.popups.common_toast }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-lifecycle]") || !strings.Contains(joined, "show kind=alert must target view.popups.common_alert") {
			t.Fatalf("invalid show target must be rejected, got:\n%s", joined)
		}
	})
	t.Run("routes.codes filters page errors", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "            code: 60007", "            code: 99999"},
		})
		// 60007 is not the error's mapped code, so the normal code mismatch must still fire.
		if !strings.Contains(strings.Join(errs, "\n"), "must be 60007") {
			t.Fatalf("expected normal biz-code check, got: %v", errs)
		}
		errs = mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "          - error: plug.errors.account.errors.AccountAlreadyDeleted\n            code: 60007", "          - error: plug.errors.account.errors.AuthTokenExpired\n            code: 60021"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-lifecycle]") || !strings.Contains(joined, "handled by view.routes.codes") {
			t.Fatalf("routes.codes handled business code must be filtered from page errors, got:\n%s", joined)
		}
	})
	t.Run("info.flows must be generated and exact", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "    - view.flows.account.operations.browse.steps.load\n", ""},
		})
		if !strings.Contains(strings.Join(errs, "\n"), "info.flows omits referenced flow step") {
			t.Fatalf("missing info.flows entry must be rejected, got: %v", errs)
		}
	})
	t.Run("views.kind=visible accepts a widget target", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "views: {kind: popup_in, target: view.popups.account_filter_drawer}", "views: {kind: visible, target: view.pages.account_list.ui.body.accountTable}"},
		})
		joined := strings.Join(errs, "\n")
		if strings.Contains(joined, "unknown views.kind") || strings.Contains(joined, "must be a widget path") {
			t.Fatalf("views.kind=visible must accept a current-container widget target, got:\n%s", joined)
		}
	})
	t.Run("expanded routes.codes filter page errors", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "          - error: plug.errors.account.errors.AccountAlreadyDeleted\n            code: 60007", "          - error: plug.errors.base.errors.CommonInternal\n            code: 10007"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-lifecycle]") || !strings.Contains(joined, "handled by view.routes.codes") {
			t.Fatalf("expanded routes.codes must filter handled page errors, got:\n%s", joined)
		}
	})
	t.Run("routes.codes target must match kind", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/routes.yaml", `  10007: { kind: alert, target: view.popups.common_alert }`, `  10007: { kind: alert, target: view.popups.common_toast }`},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[route-structure]") || !strings.Contains(joined, "alert target must be view.popups.common_alert") {
			t.Fatalf("invalid routes.codes target must be rejected, got:\n%s", joined)
		}
	})
	t.Run("nested fields require structured parent", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_list.yaml", "value: biz.services.account.schemas.AccountPage.items", "value: biz.services.account.schemas.AccountPage.limit"},
			{"contracts/view/pages/account_list.yaml", "type: _types.structures.list<data.entities.account>", "type: _types.customs.PageLimit"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "not structured and cannot declare nested fields") {
			t.Fatalf("nested fields on scalar parent must be rejected, got:\n%s", joined)
		}
	})
}

func TestViewSurvivingRuleIDs(t *testing.T) {
	tests := []struct {
		name, file, old, new, rule string
	}{
		{"page-widget-ref", "contracts/view/pages/account_list.yaml", "  page: _widgets.page.dashboard.variants.default\n", "  page: _widgets.page.dashboard.variants.missing\n", "page-widget-ref"},
		{"page-returns", "contracts/view/pages/account_create.yaml", "        output: [ ]\n        errors: [ ]\n        views: { kind: page_out, target: view.pages.account_create }\n", "        output: [ { id: value, type: _types.basics.string, nullable: false, description: \"返回值\" } ]\n        errors: [ ]\n        views: { kind: page_out, target: view.pages.account_create }\n", "page-returns"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateViewRepo(t, []viewMutation{{tc.file, tc.old, tc.new}})
			mustContainRule(t, errs, tc.rule)
		})
	}
}

func TestViewTopicTruthAndDataChain(t *testing.T) {
	cases := []struct {
		name, file, old, new, rule, text string
	}{
		{
			"info.topics consumer must be local",
			"contracts/view/pages/account_detail.yaml",
			"consumer: view.pages.account_detail.actions.refreshAfterDelete",
			"consumer: view.pages.account_detail.actions.ghost",
			"page-topics",
			"consumer view.pages.account_detail.actions.ghost must be a local action",
		},
		{
			"info.topics topic must exist",
			"contracts/view/pages/account_detail.yaml",
			"topic: view.topics.client_admin.accountDeleted",
			"topic: view.topics.client_admin.missing",
			"page-topics",
			"is not declared in view.topics",
		},
		{
			"topics subscribers must match info.topics truth source",
			"contracts/view/topics.yaml",
			"      - view.pages.account_detail.actions.refreshAfterDelete\n",
			"      - view.pages.account_detail.actions.ghostSubscriber\n",
			"topic-structure",
			"do not match container info.topics",
		},
		{
			"by_returns action returns must have schema item",
			"contracts/view/pages/account_detail.yaml",
			"- { id: account, type: data.entities.account, value: view.pages.account_detail.actions.loadDetail.steps.load.output.account, nullable: false, description: \"动作产出 account\" }",
			"- { id: account, type: _types.basics.string, value: view.pages.account_detail.actions.loadDetail.steps.load.output.account, nullable: false, description: \"动作产出 account\" }",
			"page-widget-binds",
			"has no corresponding schemas item",
		},
		{
			"to_params action param type must match schema field",
			"contracts/view/pages/account_detail.yaml",
			"      - { id: reason, type: _types.customs.AccountSuspendReason, nullable: false, description: \"表单字段 reason\" }",
			"      - { id: reason, type: _types.basics.integer.32, nullable: false, description: \"表单字段 reason\" }",
			"page-widget-binds",
			"does not match action view.pages.account_detail.actions.suspend param reason type _types.basics.integer.32",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateViewRepo(t, []viewMutation{{tc.file, tc.old, tc.new}})
			mustContainRule(t, errs, tc.rule)
			if !strings.Contains(strings.Join(errs, "\n"), tc.text) {
				t.Fatalf("expected %q, got:\n%s", tc.text, strings.Join(errs, "\n"))
			}
		})
	}
}

func TestViewSourceDataChainBoundaries(t *testing.T) {
	t.Run("sources.actions must reference a local action", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "      - { kind: by_returns, action: view.pages.account_detail.actions.loadDetail, values: [ sources.detail.schemas.account ] }", "      - { kind: by_returns, action: view.pages.account_detail.actions.ghost, values: [ sources.detail.schemas.account ] }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "unknown local action view.pages.account_detail.actions.ghost") {
			t.Fatalf("unknown local action must be rejected, got:\n%s", joined)
		}
	})
	t.Run("sources.actions.values must resolve to an existing schema", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "values: [ sources.detail.schemas.account ]", "values: [ sources.detail.schemas.ghost ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "references unknown schema ghost") {
			t.Fatalf("dangling schema value must be rejected, got:\n%s", joined)
		}
	})
	t.Run("sources.actions.values cannot cross source keys", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "values: [ sources.detail.schemas.account ]", "values: [ sources.form.schemas.suspendAccountInput ]"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "must stay within source detail") {
			t.Fatalf("cross-source value must be rejected, got:\n%s", joined)
		}
	})
	t.Run("every source schema must be referenced by values", func(t *testing.T) {
		old := "    actions:\n      - { kind: by_returns, action: view.pages.account_detail.actions.loadDetail, values: [ sources.detail.schemas.account ] }"
		extra := "      - id: unusedAccount\n        type: data.entities.account\n        fields:\n          - { id: unusedNickname, description: \"未被引用的账号昵称\", value: data.entities.account.nickname, type: _types.customs.AccountNickname, nullable: false }\n"
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", old, extra + old},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "schema unusedAccount is not referenced by any sources.actions.values") {
			t.Fatalf("unreferenced schema must be rejected, got:\n%s", joined)
		}
	})
	t.Run("by_returns selected schema type must match action returns", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "      - { kind: to_params, action: view.pages.account_detail.actions.suspend, values: [ sources.form.schemas.suspendAccountInput ] }", "      - { kind: by_returns, action: view.pages.account_detail.actions.suspend, values: [ sources.form.schemas.suspendAccountInput ] }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "has no corresponding return in action view.pages.account_detail.actions.suspend") {
			t.Fatalf("by_returns schema/return mismatch must be rejected, got:\n%s", joined)
		}
	})
	t.Run("to_params selected schema must provide an action param", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_create.yaml", "      - { kind: to_params, action: view.pages.account_create.actions.submit, values: [ sources.form.schemas.createAccountInput ] }", "      - { kind: to_params, action: view.pages.account_create.actions.back, values: [ sources.form.schemas.createAccountInput ] }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "schema createAccountInput in values does not provide any param of action view.pages.account_create.actions.back") {
			t.Fatalf("unrelated to_params schema must be rejected, got:\n%s", joined)
		}
	})
	t.Run("multiple by_returns actions may share one source", func(t *testing.T) {
		old := "      - { kind: by_returns, action: view.pages.account_detail.actions.loadDetail, values: [ sources.detail.schemas.account ] }"
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", old, old + "\n      - { kind: by_returns, action: view.pages.account_detail.actions.edit, values: [ sources.detail.schemas.account ] }"},
		})
		if len(errs) != 0 {
			t.Fatalf("multiple by_returns actions sharing one schema must be allowed, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("one source may feed multiple to_params actions", func(t *testing.T) {
		errs := mutateViewRepo(t, nil)
		if len(errs) != 0 {
			t.Fatalf("shared source with multiple to_params actions must be valid, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("empty source.widgets is rejected by schema min_items", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/dictionary_code_detail.yaml", "      bind: [ sources.detail ]\n", ""},
			{"contracts/view/pages/dictionary_code_detail.yaml", "    widgets: [ ui.body.detailWidget ]\n", "    widgets: [ ]\n"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[schema.range]") || !strings.Contains(joined, "sources.detail.widgets: 0 items < min_items 1") {
			t.Fatalf("empty source.widgets must be owned by the schema constraint, got:\n%s", joined)
		}
	})
}

func TestViewDisplayBindRequiresSources(t *testing.T) {
	t.Parallel()
	oldBlock := "    - id: detailFields\n      summary: \"账号资料详情\"\n      kind: display\n      widget: _widgets.display.detail.variants.default\n      bind: [ sources.detail ]\n"
	t.Run("display bind is required", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", oldBlock, strings.TrimSuffix(oldBlock, "      bind: [ sources.detail ]\n")},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "display widget ui.body.detailFields must declare bind to sources") {
			t.Fatalf("missing display bind must be rejected, got:\n%s", joined)
		}
	})
	t.Run("display bind must only use sources", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", oldBlock, strings.Replace(oldBlock, "bind: [ sources.detail ]", "bind: [ info.params.default ]", 1)},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "display widget ui.body.detailFields bind info.params.default must reference sources.<sourceKey>") {
			t.Fatalf("display bind to info signature must be rejected, got:\n%s", joined)
		}
	})
}

func TestViewLayoutWidgetRules(t *testing.T) {
	t.Parallel()
	t.Run("layout requires container", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/dictionary_detail.yaml", "      container:\n        scroll: vertical\n        overflow: clip\n        stretch: true\n", ""},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-ref]") || !strings.Contains(joined, "layout widget ui.body.detailWidget must declare container") {
			t.Fatalf("layout without container must be rejected, got:\n%s", joined)
		}
	})
	t.Run("non-layout rejects container and children", func(t *testing.T) {
		old := "      widget: _widgets.feedback.empty_state.variants.not_found\n"
		new := old + "      container:\n        scroll: none\n        overflow: clip\n        stretch: false\n"
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/not_found.yaml", old, new},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "widget ui.body.notFoundState may declare container or children only when kind=layout") {
			t.Fatalf("non-layout container must be rejected, got:\n%s", joined)
		}
	})
	t.Run("layout cannot reference iframe", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/dictionary_detail.yaml", "      widget: _widgets.layout.flex.variants.column", "      widget: view.iframes.attachment_guide"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "kind=layout must reference _widgets.layout, not iframe view.iframes.attachment_guide") {
			t.Fatalf("layout iframe reference must be rejected, got:\n%s", joined)
		}
	})
}

func TestViewTriggerUsedByBidirectionalChecks(t *testing.T) {
	t.Parallel()
	t.Run("used_by widget needs trigger or lifecycle binding", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "      triggers:\n        - { event: click, summary: \"账号安全\", action: view.pages.account_detail.actions.openSecurity, params: [ ] }\n", ""},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "action openSecurity used_by") || !strings.Contains(joined, "must equal trigger/lifecycle/inits/topic refs []") {
			t.Fatalf("used_by drift after trigger removal must be rejected, got:\n%s", joined)
		}
	})
	t.Run("trigger requires matching used_by widget", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/account_detail.yaml", "    used_by:\n      - view.pages.account_detail.ui.header.securityBtn\n", "    used_by:\n      - view.pages.account_detail.info.inits.securityBtn\n"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "must equal trigger/lifecycle/inits/topic refs [view.pages.account_detail.ui.header.securityBtn]") {
			t.Fatalf("trigger without used_by widget must be rejected, got:\n%s", joined)
		}
	})
}

func TestViewIframeWidgetEmbeddingRules(t *testing.T) {
	t.Parallel()
	t.Run("iframe widget target must exist", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/attachment_detail.yaml", "      widget: view.iframes.attachment_guide", "      widget: view.iframes.missing_guide"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-ref]") || !strings.Contains(joined, "references unknown iframe view.iframes.missing_guide") {
			t.Fatalf("missing embedded iframe must be rejected, got:\n%s", joined)
		}
	})
	t.Run("embedded iframe host view is indexed", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/attachment_detail.yaml", "      widget: view.iframes.attachment_guide", "      widget: _widgets.feedback.empty_state.variants.default"},
			{"contracts/view/pages/attachment_detail.yaml", "views: { kind: iframe_in, target: view.iframes.attachment_guide }", "views: { kind: page_in, target: view.iframes.attachment_guide }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "contracts/view/iframes/attachment_guide.yaml: info.routes.entry is stale") {
			t.Fatalf("embedded iframe host view must be reflected in checker even without iframe_in, got:\n%s", joined)
		}
	})
}

func TestViewEmptyInfoSignatureIsRejected(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{
		{"contracts/view/pages/account_create.yaml", "info:\n  name: AccountCreatePage\n", "info:\n  name: AccountCreatePage\n  params:\n    default: [ ]\n"},
	})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[page-structure]") || !strings.Contains(joined, "info.params.default must not be an empty signature") {
		t.Fatalf("empty info signature must be rejected, got:\n%s", joined)
	}
}

func TestViewIframeBindSignatureMatching(t *testing.T) {
	t.Parallel()
	param := func(id, typ string, required bool) map[string]any {
		return map[string]any{"id": id, "type": typ, "required": required, "description": "测试参数"}
	}
	params := map[string]any{
		"attachmentView": []any{param("attachment", "data.entities.attachment", true)},
		"dictionaryView": []any{param("dictionary", "data.entities.dictionary", true)},
	}
	sources := map[string]any{
		"attachmentData": map[string]any{"schemas": []any{map[string]any{"id": "attachment", "type": "data.entities.attachment"}}},
		"dictionaryData": map[string]any{"schemas": []any{map[string]any{"id": "dictionary", "type": "data.entities.dictionary"}}},
		"pairData": map[string]any{"schemas": []any{
			map[string]any{"id": "first", "type": "data.entities.attachment"},
			map[string]any{"id": "second", "type": "data.entities.attachment"},
		}},
	}
	tests := []struct {
		name       string
		iframeInfo map[string]any
		binds      []string
		signature  string
		reason     string
	}{
		{"no params and no bind", map[string]any{}, nil, "", ViewBindMatched},
		{"bind selects signature by type", map[string]any{"params": params}, []string{"sources.attachmentData"}, "attachmentView", ViewBindMatched},
		{"different source type selects other signature", map[string]any{"params": params}, []string{"sources.dictionaryData"}, "dictionaryView", ViewBindMatched},
		{"bind without params is rejected", map[string]any{}, []string{"sources.attachmentData"}, "", ViewBindMissingParams},
		{"missing required param is rejected", map[string]any{"params": params}, nil, "", ViewBindNoMatch},
		{"unknown bound type is rejected", map[string]any{"params": params}, []string{"sources.unknownData"}, "", ViewBindNoMatch},
		{"same type but different param id is rejected", map[string]any{"params": map[string]any{
			"wrongName": []any{param("otherAttachment", "data.entities.attachment", true)},
		}}, []string{"sources.attachmentData"}, "", ViewBindNoMatch},
		{"same id but different type is rejected", map[string]any{"params": map[string]any{
			"wrongType": []any{param("attachment", "data.entities.dictionary", true)},
		}}, []string{"sources.attachmentData"}, "", ViewBindNoMatch},
		{"ambiguous signatures are rejected", map[string]any{"params": map[string]any{
			"first":  []any{param("attachment", "data.entities.attachment", true)},
			"second": []any{param("attachment", "data.entities.attachment", true)},
		}}, []string{"sources.attachmentData"}, "", ViewBindAmbiguous},
		{"optional params may be omitted", map[string]any{"params": map[string]any{
			"detail": []any{param("attachment", "data.entities.attachment", true), param("note", "_types.basics.string", false)},
		}}, []string{"sources.attachmentData"}, "detail", ViewBindMatched},
		{"all required bound ids must be present", map[string]any{"params": map[string]any{
			"pair": []any{param("first", "data.entities.attachment", true), param("second", "data.entities.attachment", true)},
		}}, []string{"sources.attachmentData"}, "", ViewBindNoMatch},
		{"multiple bound ids match signature ids", map[string]any{"params": map[string]any{
			"pair": []any{param("first", "data.entities.attachment", true), param("second", "data.entities.attachment", true)},
		}}, []string{"sources.pairData"}, "pair", ViewBindMatched},
		{"host info bind types can match params", map[string]any{"params": map[string]any{
			"stringValue": []any{param("value", "_types.basics.string", true)},
		}}, []string{"info.params.default"}, "stringValue", ViewBindMatched},
	}
	hostInfo := map[string]any{"params": map[string]any{"default": []any{param("value", "_types.basics.string", true)}}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MatchViewIframeBind(hostInfo, sources, tc.iframeInfo, tc.binds)
			if got.Signature != tc.signature || got.Reason != tc.reason {
				t.Fatalf("MatchViewIframeBind() = %+v, want signature=%q reason=%q", got, tc.signature, tc.reason)
			}
		})
	}
}

func TestViewIframeEmbeddingCycleDetected(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{
		{"contracts/view/iframes/attachment_guide.yaml", "    widget: _widgets.feedback.empty_state.variants.default", "    widget: view.iframes.attachment_guide"},
	})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[iframe-structure]") || !strings.Contains(joined, "iframe embedding cycle: view.iframes.attachment_guide -> view.iframes.attachment_guide") {
		t.Fatalf("iframe self-embedding must be rejected, got:\n%s", joined)
	}
}

func TestViewIframeBindErrorsReachChecker(t *testing.T) {
	t.Parallel()
	t.Run("iframe with params rejects host without bind", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/pages/attachment_detail.yaml", "      widget: view.iframes.attachment_guide\n      bind: [ sources.detail ]\n", "      widget: view.iframes.attachment_guide\n"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "bind data types do not match any info.params signature of view.iframes.attachment_guide") {
			t.Fatalf("iframe params without host bind must be rejected, got:\n%s", joined)
		}
	})
	t.Run("host bind rejects iframe without params", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/iframes/attachment_guide.yaml", "  params:\n    attachment:\n      - { id: attachment, type: data.entities.attachment, required: true, description: \"当前附件元数据，用于匹配对应的上传规范内容\" }\n      - { id: standalone, type: _types.basics.boolean, required: false, description: \"是否通过 iframe_in 独立打开；嵌入上下文省略，按 false 处理\" }\n", ""},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-widget-binds]") || !strings.Contains(joined, "embeds view.iframes.attachment_guide with bind data but the iframe declares no info.params") {
			t.Fatalf("host bind to params-less iframe must be rejected, got:\n%s", joined)
		}
	})

}

func TestViewPopupEntryViewActionValueValidation(t *testing.T) {
	t.Parallel()
	t.Run("popup entry view must match actual host view", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/popups/account_filter_drawer.yaml", "- { view: view.pages.account_list, action: view.pages.account_list.actions.openFiltersDrawer.steps.open }", "- { view: view.pages.account_detail, action: view.pages.account_list.actions.openFiltersDrawer.steps.open }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-refs]") || !strings.Contains(joined, "contracts/view/popups/account_filter_drawer.yaml: info.routes.entry is stale") {
			t.Fatalf("stale popup entry view must be rejected, got:\n%s", joined)
		}
	})
	t.Run("popup entry value must point to a params key", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{
			{"contracts/view/popups/account_filter_drawer.yaml", "- { view: view.pages.account_list, action: view.pages.account_list.actions.openFiltersDrawer.steps.open }", "- { view: view.pages.account_list, action: view.pages.account_list.actions.openFiltersDrawer.steps.open, value: default }"},
		})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[page-refs]") || !strings.Contains(joined, "account_filter_drawer.yaml: info.routes.entry is stale") {
			t.Fatalf("popup entry value not backed by params key must be rejected, got:\n%s", joined)
		}
	})
}

func TestViewIframeTypedBindRoundTrip(t *testing.T) {
	t.Parallel()
	if errs := mutateViewRepo(t, nil); len(errs) != 0 {
		t.Fatalf("typed iframe bind and matching route value must pass, got:\n%s", strings.Join(errs, "\n"))
	}
	wrong := []viewMutation{{
		"contracts/view/iframes/attachment_guide.yaml",
		"- { view: view.pages.attachment_detail, value: attachment }",
		"- { view: view.pages.attachment_detail, value: missingSignature }",
	}}
	errs := mutateViewRepo(t, wrong)
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[page-refs]") || !strings.Contains(joined, "attachment_guide.yaml: info.routes.entry is stale") {
		t.Fatalf("stale iframe entry value must be rejected, got:\n%s", joined)
	}
}

func TestViewFieldShowRejectsCrossContainerWidget(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{{
		"contracts/view/pages/account_create.yaml",
		`show: { kind: field, title: "昵称长度不合法", target: view.pages.account_create.ui.body.createForm }`,
		`show: { kind: field, title: "昵称长度不合法", target: view.iframes.attachment_guide.ui.guideCopy }`,
	}})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[page-lifecycle]") || !strings.Contains(joined, "show kind=field target view.iframes.attachment_guide.ui.guideCopy must be a widget path in view.pages.account_create") {
		t.Fatalf("cross-container field show must be rejected, got:\n%s", joined)
	}
}

func TestViewIframeRouteCodeBranchAccepted(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{{
		"contracts/view/routes.yaml",
		"  10002: { kind: page, target: view.pages.login }",
		"  10002: { kind: iframes, target: view.iframes.attachment_guide }",
	}})
	if len(errs) != 0 {
		t.Fatalf("iframe route-code branch must be accepted, got:\n%s", strings.Join(errs, "\n"))
	}
}

func TestViewIframeShowTargetAccepted(t *testing.T) {
	t.Parallel()
	c := &Checker{root: repoRoot(t)}
	docs := c.loadViewDocs()
	fd := docs["view.pages.account_create"]
	if fd == nil {
		t.Fatal("account_create contract missing")
	}
	c.checkViewShow(fd, "test", map[string]any{"show": map[string]any{
		"kind": "iframes", "title": "查看附件上传规范", "target": "view.iframes.attachment_guide",
	}})
	if len(c.errs) != 0 {
		t.Fatalf("iframe show target must be accepted, got: %v", c.errs)
	}
}

func TestViewIframeInInputUsesIdAndType(t *testing.T) {
	t.Parallel()
	param := func(id, typ string) map[string]any {
		return map[string]any{"id": id, "type": typ, "required": true, "description": "测试参数"}
	}
	tests := []struct {
		name       string
		actionArgs []any
		inputs     []any
		want       string
	}{
		{
			name:       "matching id and type passes",
			actionArgs: []any{param("attachment", "data.entities.attachment")},
			inputs:     []any{map[string]any{"id": "attachment", "value": "params.attachment"}},
		},
		{
			name:       "matching id with wrong type is rejected",
			actionArgs: []any{param("attachment", "data.entities.dictionary")},
			inputs:     []any{map[string]any{"id": "attachment", "value": "params.attachment"}},
			want:       "input attachment type data.entities.dictionary does not match view.iframes.attachment_guide param type data.entities.attachment",
		},
		{
			name: "missing required target param is rejected",
			want: "missing required input attachment for view.iframes.attachment_guide",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{root: repoRoot(t)}
			fd := c.loadViewDocs()["view.pages.attachment_detail"]
			if fd == nil {
				t.Fatal("attachment_detail contract missing")
			}
			step := parseViewStep(map[string]any{
				"id": "open", "kind": "views",
				"input": tc.inputs,
				"views": map[string]any{"kind": "iframe_in", "target": "view.iframes.attachment_guide"},
			})
			c.checkViewView(fd, map[string]any{"params": tc.actionArgs}, "openGuide", "test", step, nil)
			got := strings.Join(c.errs, "\n")
			if tc.want == "" {
				if got != "" {
					t.Fatalf("iframe_in input should pass, got:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("iframe_in input error = %q, want substring %q", got, tc.want)
			}
		})
	}
}

func TestViewIframeOutStaysCurrentContainerAndUsesReturns(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		target string
		output []any
		want   string
	}{
		{name: "closing current iframe without output passes", target: "view.iframes.attachment_guide"},
		{
			name:   "output on iframe_out is rejected",
			target: "view.iframes.attachment_guide",
			output: []any{map[string]any{"id": "story", "type": "_types.basics.string", "nullable": false}},
			want:   "target view.iframes.attachment_guide declares no returns signature",
		},
		{
			name:   "iframe_out cannot target another container family",
			target: "view.pages.attachment_detail",
			want:   "iframe_out target view.pages.attachment_detail must be an existing iframes contract",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{root: repoRoot(t)}
			fd := c.loadViewDocs()["view.iframes.attachment_guide"]
			if fd == nil {
				t.Fatal("attachment_guide contract missing")
			}
			step := parseViewStep(map[string]any{
				"id": "close", "kind": "views", "output": tc.output,
				"views": map[string]any{"kind": "iframe_out", "target": tc.target},
			})
			c.checkViewView(fd, map[string]any{"params": []any{}}, "closeGuide", "test", step, nil)
			got := strings.Join(c.errs, "\n")
			if tc.want == "" {
				if got != "" {
					t.Fatalf("iframe_out should pass, got:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("iframe_out error = %q, want substring %q", got, tc.want)
			}
		})
	}
	t.Run("declared returns accepts matching output", func(t *testing.T) {
		c := &Checker{root: repoRoot(t)}
		fd := c.loadViewDocs()["view.iframes.attachment_guide"]
		if fd == nil {
			t.Fatal("attachment_guide contract missing")
		}
		fd.Info["returns"] = map[string]any{
			"result": []any{map[string]any{"id": "story", "type": "_types.basics.string", "required": true}},
		}
		step := parseViewStep(map[string]any{
			"id": "close", "kind": "views",
			"input":  []any{map[string]any{"id": "story", "value": "params.story"}},
			"output": []any{map[string]any{"id": "story", "type": "_types.basics.string", "nullable": false}},
			"views":  map[string]any{"kind": "iframe_out", "target": "view.iframes.attachment_guide"},
		})
		action := map[string]any{"params": []any{map[string]any{"id": "story", "type": "_types.basics.string", "nullable": false}}}
		c.checkViewView(fd, action, "closeGuide", "test", step, nil)
		if got := strings.Join(c.errs, "\n"); got != "" {
			t.Fatalf("iframe_out output matching declared returns failed:\n%s", got)
		}
	})
}

func TestViewPageOutOutputTypeAndRequiredReturns(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		output []any
		want   string
	}{
		{
			name: "matching types and required coverage pass",
			output: []any{
				map[string]any{"id": "id", "type": "_types.customs.Id", "nullable": false},
				map[string]any{"id": "code", "type": "_types.basics.string", "nullable": false},
			},
		},
		{
			name: "wrong output type is rejected",
			output: []any{
				map[string]any{"id": "id", "type": "_types.basics.string", "nullable": false},
				map[string]any{"id": "code", "type": "_types.basics.string", "nullable": false},
			},
			want: "output id type _types.basics.string does not match view.pages.dictionary_create return type _types.customs.Id",
		},
		{
			name: "missing required return is rejected",
			output: []any{
				map[string]any{"id": "id", "type": "_types.customs.Id", "nullable": false},
			},
			want: "missing required output code for view.pages.dictionary_create",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{root: repoRoot(t)}
			fd := c.loadViewDocs()["view.pages.dictionary_create"]
			if fd == nil {
				t.Fatal("dictionary_create contract missing")
			}
			inputs, actionParams := []any{}, []any{}
			for _, raw := range tc.output {
				out, _ := asMap(raw)
				id, typ := stringValue(out["id"]), stringValue(out["type"])
				inputs = append(inputs, map[string]any{"id": id, "value": "params." + id})
				actionParams = append(actionParams, map[string]any{"id": id, "type": typ, "nullable": false})
			}
			step := parseViewStep(map[string]any{
				"id": "close", "kind": "views", "input": inputs, "output": tc.output,
				"views": map[string]any{"kind": "page_out", "target": "view.pages.dictionary_create"},
			})
			c.checkViewView(fd, map[string]any{"params": actionParams}, "submit", "test", step, nil)
			got := strings.Join(c.errs, "\n")
			if tc.want == "" {
				if got != "" {
					t.Fatalf("page_out output should pass, got:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("page_out output error = %q, want substring %q", got, tc.want)
			}
		})
	}
}

func TestViewPopupOutUsesDeclaredReturns(t *testing.T) {
	t.Parallel()
	c := &Checker{root: repoRoot(t)}
	fd := c.loadViewDocs()["view.popups.common_alert"]
	if fd == nil {
		t.Fatal("common_alert contract missing")
	}
	fd.Info["returns"] = map[string]any{
		"result": []any{map[string]any{"id": "value", "type": "_types.basics.string", "required": true}},
	}
	step := parseViewStep(map[string]any{
		"id": "close", "kind": "views",
		"input":  []any{map[string]any{"id": "value", "value": "params.value"}},
		"output": []any{map[string]any{"id": "value", "type": "_types.basics.string", "nullable": false}},
		"views":  map[string]any{"kind": "popup_out", "target": "view.popups.common_alert"},
	})
	action := map[string]any{"params": []any{map[string]any{"id": "value", "type": "_types.basics.string", "nullable": false}}}
	c.checkViewView(fd, action, "close", "test", step, nil)
	if got := strings.Join(c.errs, "\n"); got != "" {
		t.Fatalf("popup_out output matching declared returns failed:\n%s", got)
	}
}

func TestViewIframeRouteCategoryValidated(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{{
		"contracts/view/routes.yaml",
		`    - { title: "附件上传规范", id: attachment_guide, path: /attachment/guide, iframe: view.iframes.attachment_guide }`,
		`    - { title: "附件上传规范", id: attachment_guide, path: /attachment/guide, iframe: view.pages.account_list }`,
	}})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[route-structure]") || !strings.Contains(joined, "route category iframes cannot mount view.pages.account_list") {
		t.Fatalf("iframe route target family must be validated, got:\n%s", joined)
	}
}

func TestViewViewInputSourceSupportsIframeContainerSources(t *testing.T) {
	t.Parallel()
	fd := &viewContainerDoc{
		ID: "view.iframes.guide",
		Info: map[string]any{"params": map[string]any{
			"default": []any{map[string]any{"id": "attachment", "type": "data.entities.attachment", "required": true}},
		}},
		Actions: map[string]any{"load": map[string]any{"steps": []any{map[string]any{
			"id": "call", "output": []any{map[string]any{"id": "result", "type": "data.entities.attachment", "nullable": false}},
		}}}},
	}
	action := map[string]any{"params": []any{}}
	c := &Checker{}
	typ, nullable, ok := c.viewInputSource(fd, action, "open", nil, "view.iframes.guide.info.params.default.attachment")
	if !ok || typ != "data.entities.attachment" || nullable {
		t.Fatalf("iframe info.params source = (%q, %v, %v)", typ, nullable, ok)
	}
	typ, nullable, ok = c.viewInputSource(fd, action, "open", nil, "view.iframes.guide.actions.load.steps.call.output.result")
	if !ok || typ != "data.entities.attachment" || nullable {
		t.Fatalf("iframe action output source = (%q, %v, %v)", typ, nullable, ok)
	}
}

func TestViewNonCallStepRejectsErrors(t *testing.T) {
	fd := &viewContainerDoc{
		ID: "view.pages.x", Rel: "contracts/view/pages/x.yaml",
		OwnerClient: "plug.registry.clients.admin",
		Actions: map[string]any{
			"show": map[string]any{
				"params": []any{}, "returns": []any{},
				"steps": []any{map[string]any{
					"id": "show", "kind": "views", "summary": "x",
					"input": []any{}, "output": []any{}, "goto": "$end",
					"rules": []any{"view.flows.x.rules.r1"},
					"errors": []any{map[string]any{
						"error": "plug.errors.base.errors.CommonInternal", "sources": []any{"self"},
					}},
					"views": map[string]any{"kind": "refresh", "target": "ui.body.x"},
				}},
			},
		},
	}
	c := &Checker{}
	c.checkViewActions(fd)
	if got := strings.Join(c.errs, "\n"); !hasRule(c.errs, "page-lifecycle") || !strings.Contains(got, "kind=views step must not declare errors") {
		t.Fatalf("non-call page step errors accepted: %v", c.errs)
	}
}

func TestAttachmentGuideCloseButtonIsStandaloneOnly(t *testing.T) {
	t.Parallel()
	c := &Checker{root: repoRoot(t)}
	guide := c.loadViewDocs()["view.iframes.attachment_guide"]
	if guide == nil {
		t.Fatal("attachment_guide contract missing")
	}
	closeBtn := guide.WidgetByID["closeBtn"]
	if closeBtn == nil || closeBtn.Visible != "view.iframes.attachment_guide.actions.canClose" {
		t.Fatalf("closeBtn visible guard = %+v", closeBtn)
	}
	if !viewActionHasBooleanReturn(c.viewAction(guide, "view.iframes.attachment_guide.actions.canClose"), "visible") {
		t.Fatal("canClose must return a boolean visible result")
	}
}

func TestViewPageInTypeRequiredAndSourceBoundaries(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		actionParam []any
		inputs      []any
		want        string
	}{
		{
			name:        "matching type and required coverage passes",
			actionParam: []any{map[string]any{"id": "id", "type": "_types.customs.Id", "nullable": false, "description": "页面参数"}},
			inputs:      []any{map[string]any{"id": "id", "value": "params.id"}},
		},
		{
			name:        "wrong input type is rejected",
			actionParam: []any{map[string]any{"id": "id", "type": "_types.basics.string", "nullable": false, "description": "页面参数"}},
			inputs:      []any{map[string]any{"id": "id", "value": "params.id"}},
			want:        "input id type _types.basics.string does not match view.pages.dictionary_detail param type _types.customs.Id",
		},
		{
			name:   "missing required input is rejected",
			inputs: nil,
			want:   "missing required input id for view.pages.dictionary_detail",
		},
		{
			name:        "unresolvable input source is rejected",
			actionParam: []any{map[string]any{"id": "id", "type": "_types.customs.Id", "nullable": false, "description": "页面参数"}},
			inputs:      []any{map[string]any{"id": "id", "value": "params.missing"}},
			want:        "input id value params.missing is not a resolvable view source",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{root: repoRoot(t)}
			fd := c.loadViewDocs()["view.pages.dictionary_detail"]
			if fd == nil {
				t.Fatal("dictionary_detail contract missing")
			}
			step := parseViewStep(map[string]any{
				"id": "open", "kind": "views",
				"input": tc.inputs,
				"views": map[string]any{"kind": "page_in", "target": "view.pages.dictionary_detail"},
			})
			c.checkViewView(fd, map[string]any{"params": tc.actionParam}, "openSelf", "test", step, nil)
			got := strings.Join(c.errs, "\n")
			if tc.want == "" {
				if got != "" {
					t.Fatalf("valid page_in input should pass, got:\n%s", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("page_in input error = %q, want substring %q", got, tc.want)
			}
		})
	}
}

func TestViewPageWidgetDisabledIsActionReference(t *testing.T) {
	t.Parallel()
	const guard = "view.pages.fixture.actions.guard"
	fd := &viewContainerDoc{
		Family:       "pages",
		WidgetByPath: map[string]*viewWidgetInfo{},
		WidgetByID:   map[string]*viewWidgetInfo{},
		Doc: map[string]any{"ui": map[string]any{"body": []any{
			map[string]any{"id": "guarded", "summary": "有守卫的按钮", "kind": "action", "widget": "_widgets.action.button.variants.secondary", "disabled": guard},
			map[string]any{"id": "available", "summary": "无守卫按钮", "kind": "action", "widget": "_widgets.action.button.variants.secondary"},
		}}},
	}
	parseViewWidgets(fd)
	if guarded := fd.WidgetByID["guarded"]; guarded == nil || guarded.Disabled != guard {
		t.Fatalf("disabled action reference was not parsed: %+v", guarded)
	}
	if available := fd.WidgetByID["available"]; available == nil || available.Disabled != "" {
		t.Fatalf("omitted disabled must stay empty: %+v", available)
	}
}

func TestViewPageWidgetDisabledRequiresBooleanEnabledGuard(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{{
		"contracts/view/pages/account_create.yaml",
		`      widget: _widgets.action.button.variants.secondary
      triggers:
        - { event: click, summary: "返回账号列表", action: view.pages.account_create.actions.back, params: [ ] }`,
		`      widget: _widgets.action.button.variants.secondary
      disabled: view.pages.account_create.actions.back
      triggers:
        - { event: click, summary: "返回账号列表", action: view.pages.account_create.actions.back, params: [ ] }`,
	}})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "[page-widget-binding]") || !strings.Contains(joined, "disabled action view.pages.account_create.actions.back must declare a boolean enabled return") {
		t.Fatalf("disabled action guard boolean return must be validated, got:\n%s", joined)
	}
}

func TestViewTriggerParamsMatchBoundSourceActions(t *testing.T) {
	t.Parallel()
	const trigger = `        - { event: click, summary: "创建账号", action: view.pages.account_create.actions.submit, params: [ sources.form.schemas.createAccountInput ] }`
	cases := []struct {
		name, old, new, want string
	}{
		{
			name: "missing to_params schema",
			old:  trigger,
			new:  `        - { event: click, summary: "创建账号", action: view.pages.account_create.actions.submit, params: [ ] }`,
			want: "trigger action view.pages.account_create.actions.submit params [] must equal bound source to_params values [sources.form.schemas.createAccountInput]",
		},
		{
			name: "schema is not bound to widget",
			old:  trigger,
			new:  `        - { event: click, summary: "创建账号", action: view.pages.account_create.actions.submit, params: [ sources.form.schemas.missing ] }`,
			want: "param sources.form.schemas.missing must reference a schema bound to this widget",
		},
		{
			name: "params is required",
			old:  trigger,
			new:  `        - { event: click, summary: "创建账号", action: view.pages.account_create.actions.submit }`,
			want: "missing required field \"params\"",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateViewRepo(t, []viewMutation{{"contracts/view/pages/account_create.yaml", tc.old, tc.new}})
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("trigger params drift must be rejected: want %q, got:\n%s", tc.want, strings.Join(errs, "\n"))
			}
		})
	}
}

func TestViewTriggerEventMustBeDeclaredByWidget(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{{
		"contracts/view/pages/account_create.yaml",
		`        - { event: click, summary: "创建账号", action: view.pages.account_create.actions.submit, params: [ sources.form.schemas.createAccountInput ] }`,
		`        - { event: row_click, summary: "创建账号", action: view.pages.account_create.actions.submit, params: [ sources.form.schemas.createAccountInput ] }`,
	}})
	if !strings.Contains(strings.Join(errs, "\n"), `trigger event "row_click" is not declared by widget form`) {
		t.Fatalf("undeclared widget event must be rejected, got:\n%s", strings.Join(errs, "\n"))
	}
}

func TestViewWidgetTriggerVocabularyIsPhysical(t *testing.T) {
	t.Parallel()
	c := &Checker{root: repoRoot(t)}
	c.loadWidgetRegistry()
	if c.widgetRegistry["form"].Triggers["submit"] {
		t.Fatal("form must not declare semantic submit as a physical trigger")
	}
	if !c.widgetRegistry["form"].Triggers["click"] {
		t.Fatal("form must keep click as its physical trigger")
	}
	c = &Checker{}
	parseWidgetTriggers(c, "fixture", []any{"submit"})
	if !strings.Contains(strings.Join(c.errs, "\n"), `trigger "submit" must be a physical interaction event`) {
		t.Fatalf("semantic submit trigger must be rejected, got:\n%s", strings.Join(c.errs, "\n"))
	}
}

func TestViewClientBoundaryIsEnforced(t *testing.T) {
	t.Parallel()
	t.Run("topic belongs to another client", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{{
			"contracts/view/pages/account_detail.yaml",
			"owner_client: plug.registry.clients.admin",
			"owner_client: plug.registry.clients.web",
		}})
		if !strings.Contains(strings.Join(errs, "\n"), "topic view.topics.client_admin.accountDeleted belongs to client client_admin, not container client client_web") {
			t.Fatalf("cross-client topic subscription must be rejected, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("topic client key requires prefix", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{{
			"contracts/view/topics.yaml",
			"client_admin:\n",
			"admin:\n",
		}})
		if !strings.Contains(strings.Join(errs, "\n"), `map key "admin" does not match`) {
			t.Fatalf("unprefixed topic client key must be rejected, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("iframe embed belongs to another client", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{{
			"contracts/view/iframes/attachment_guide.yaml",
			"owner_client: plug.registry.clients.admin",
			"owner_client: plug.registry.clients.web",
		}})
		if !strings.Contains(strings.Join(errs, "\n"), "embeds iframe view.iframes.attachment_guide from another client") {
			t.Fatalf("cross-client iframe embed must be rejected, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("flow protocol belongs to another client", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{{
			"contracts/view/flows/account.yaml",
			"owner_client: plug.registry.clients.admin",
			"owner_client: plug.registry.clients.web",
		}})
		if !strings.Contains(strings.Join(errs, "\n"), "protocol biz.protocols.http.account.paths.admin.v1.account.post belongs to another client") {
			t.Fatalf("cross-client flow protocol must be rejected, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("flow rule belongs to another client", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{{
			"contracts/view/flows/auth.yaml",
			"owner_client: plug.registry.clients.admin",
			"owner_client: plug.registry.clients.web",
		}})
		if !strings.Contains(strings.Join(errs, "\n"), "flow rule view.flows.auth.rules.auth_binding_rejects_deleted_account belongs to another client") {
			t.Fatalf("cross-client flow rule must be rejected, got:\n%s", strings.Join(errs, "\n"))
		}
	})
	t.Run("missing owner is client binding error", func(t *testing.T) {
		errs := mutateViewRepo(t, []viewMutation{{
			"contracts/view/pages/account_detail.yaml",
			"owner_client: plug.registry.clients.admin\n",
			"",
		}})
		joined := strings.Join(errs, "\n")
		if !strings.Contains(joined, "[client-binding]") || !strings.Contains(joined, "owner_client is required") {
			t.Fatalf("missing owner must be reported by client-binding, got:\n%s", joined)
		}
	})
}

func TestViewFlowErrorCarriesCodeAndError(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{{
		"contracts/view/pages/account_create.yaml",
		"          - error: plug.errors.account.errors.AccountNicknameInvalid\n            code: 60004",
		"          - error: plug.errors.account.errors.AccountNicknameInvalid\n            code: 60005",
	}})
	joined := strings.Join(errs, "\n")
	if !strings.Contains(joined, "error plug.errors.account.errors.AccountNicknameInvalid code 60005 must equal flow code 60004") {
		t.Fatalf("flow error code mismatch must be rejected, got:\n%s", joined)
	}
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "view.flows")
	if err != nil {
		t.Fatal(err)
	}
	operations := requireField(t, schema.Fields, "operations")
	steps := requireField(t, operations.ItemFields, "steps")
	errors := requireField(t, steps.ItemFields, "errors")
	for _, name := range []string{"error", "code", "sources"} {
		if _, ok := contractspec.FindField(errors.ItemFields, name); !ok {
			t.Fatalf("flow step errors must declare %s: %+v", name, errors.ItemFields)
		}
	}
	if _, ok := contractspec.FindField(errors.ItemFields, "err"); ok {
		t.Fatal("flow step errors must not declare i18n field err")
	}
}

func TestViewEffectKindsAndOnFocusedTemplateShape(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	wantKinds := "[page_in page_out iframe_in iframe_out popup_in popup_out disable visible refresh focus animation]"
	for _, typ := range []string{"view.pages", "view.iframes", "view.popups"} {
		schema, _, err := contractspec.LoadSchemaByType(root, typ)
		if err != nil {
			t.Fatal(err)
		}
		actions := requireField(t, schema.Fields, "actions")
		steps := requireField(t, actions.ItemFields, "steps")
		views := requireField(t, steps.ItemFields, "views")
		kind := requireField(t, views.Fields, "kind")
		if got := fmt.Sprint(kind.Enum); got != wantKinds {
			t.Fatalf("%s views.kind = %s, want %s", typ, got, wantKinds)
		}
		node := schema.Nodes["page_widget"]
		onRefreshed := requireField(t, node, "on_refreshed")
		onFocused, ok := contractspec.FindField(node, "on_focused")
		if !ok {
			t.Fatalf("%s page_widget must declare on_focused", typ)
		}
		if onFocused.Type != onRefreshed.Type || onFocused.Pattern != onRefreshed.Pattern || onFocused.Required != onRefreshed.Required || onFocused.Default != onRefreshed.Default {
			t.Fatalf("%s on_focused must have the same value type/constraints as on_refreshed: %+v vs %+v", typ, onFocused, onRefreshed)
		}
	}
}

func TestViewWidgetEffectDeclarationRejections(t *testing.T) {
	t.Parallel()
	const detailFields = "view.pages.account_detail.ui.body.detailFields"
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{
			name: "focus requires on_focused",
			old:  "views: { kind: refresh, target: view.pages.account_detail.ui.body.detailFields }",
			new:  "views: { kind: focus, target: view.pages.account_detail.ui.body.detailFields }",
			want: "focus target view.pages.account_detail.ui.body.detailFields must declare on_focused",
		},
		{
			name: "disable requires disabled",
			old:  "views: { kind: refresh, target: view.pages.account_detail.ui.body.detailFields }",
			new:  "views: { kind: disable, target: view.pages.account_detail.ui.body.detailFields }",
			want: "disable target view.pages.account_detail.ui.body.detailFields must declare disabled",
		},
		{
			name: "visible requires visible",
			old:  "views: { kind: refresh, target: view.pages.account_detail.ui.body.detailFields }",
			new:  "views: { kind: visible, target: view.pages.account_detail.ui.body.detailFields }",
			want: "visible target view.pages.account_detail.ui.body.detailFields must declare visible",
		},
		{
			name: "on_focused requires a focus target",
			old:  "      on_refreshed: view.pages.account_detail.actions.loadDetail",
			new:  "      on_refreshed: view.pages.account_detail.actions.loadDetail\n      on_focused: view.pages.account_detail.actions.loadDetail",
			want: "widget ui.body.detailFields declares on_focused without a views.kind=focus target",
		},
		{
			name: "disabled requires a disable target",
			old:  "      on_refreshed: view.pages.account_detail.actions.loadDetail",
			new:  "      on_refreshed: view.pages.account_detail.actions.loadDetail\n      disabled: view.pages.account_detail.actions.loadDetail",
			want: "widget ui.body.detailFields declares disabled without a views.kind=disable target",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateViewRepo(t, []viewMutation{{
				"contracts/view/pages/account_detail.yaml", tc.old, tc.new,
			}})
			if got := strings.Join(errs, "\n"); !strings.Contains(got, tc.want) {
				t.Fatalf("expected %q, got:\n%s", tc.want, got)
			}
		})
	}
}

func TestVisibleGuardRequiresVisibleEffect(t *testing.T) {
	t.Parallel()
	errs := mutateViewRepo(t, []viewMutation{{
		"contracts/view/iframes/attachment_guide.yaml",
		"views: { kind: visible, target: view.iframes.attachment_guide.ui.closeBtn }",
		"views: { kind: animation, target: view.iframes.attachment_guide.ui.closeBtn }",
	}})
	want := "widget ui.closeBtn declares visible without a views.kind=visible target"
	if got := strings.Join(errs, "\n"); !strings.Contains(got, want) {
		t.Fatalf("expected %q, got:\n%s", want, got)
	}
}

func TestViewFocusHandlerTargetAccepted(t *testing.T) {
	t.Parallel()
	const refresh = "views: { kind: refresh, target: view.pages.account_detail.ui.body.detailFields }"
	const focus = "views: { kind: focus, target: view.pages.account_detail.ui.body.detailFields }"
	errs := mutateViewRepo(t, []viewMutation{
		{"contracts/view/pages/account_detail.yaml", refresh, focus},
		{"contracts/view/pages/account_detail.yaml", refresh, focus},
		{"contracts/view/pages/account_detail.yaml", "      on_refreshed: view.pages.account_detail.actions.loadDetail", "      on_focused: view.pages.account_detail.actions.loadDetail"},
	})
	if len(errs) != 0 {
		t.Fatalf("valid focus target/handler mutation must pass, got:\n%s", strings.Join(errs, "\n"))
	}
}
