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
		requireOrder(t, info.Fields, "routes", "flows", "topics", "exports", "inits")
		topics := requireField(t, info.Fields, "topics")
		if topics.Type != "_types.structures.list<_types.basics.string>" || !topics.Generated {
			t.Fatalf("%s info.topics must be generated list<string>: %+v", typ, topics)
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
			{"contracts/features/routes.yaml", `  "10007": { kind: alert, target: feature.popups.common_alert }`, `  "10007": { kind: alert, target: feature.popups.common_toast }`},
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
		{"page-topics", "contracts/features/pages/account_list.yaml", "  topics: [ ]\n", "  topics: [ feature.topics.broadcasts.accountDeleted ]\n", "page-topics"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := mutateFeatureRepo(t, []featureMutation{{tc.file, tc.old, tc.new}})
			mustContainRule(t, errs, tc.rule)
		})
	}
}
