package contractid

import "testing"

func TestStrictIDs(t *testing.T) {
	cases := map[string]string{
		TableColumnID("data.tables.account", "number"):                      "data.tables.account.columns.number",
		TableConstraintID("data.tables.account", "ck_account_deleted"):      "data.tables.account.constraints.ck_account_deleted",
		TableIndexID("data.tables.account", "uq_account_number"):            "data.tables.account.indexes.uq_account_number",
		TablePKID("data.tables.account"):                                    "data.tables.account.indexes.pk",
		QueryItemID("data.queries.account", "get_account"):                  "data.queries.account.queries.get_account",
		ServiceID("cap.services.account", "get"):                            "cap.services.account.services.get",
		ServiceStepID("cap.services.account", "get", "get_account"):         "cap.services.account.services.get.steps.get_account",
		EventTopicID("cap.events.account", "created"):                       "cap.events.account.topics.created",
		EventSubscribeID("cap.events.account", "created", "consume"):        "cap.events.account.topics.created.subscribe.consume",
		EventCronID("cap.events.token", "expire_tokens"):                    "cap.events.token.crons.expire_tokens",
		EventDispatchID("cap.events.account", "notify_deleted"):             "cap.events.account.dispatches.notify_deleted",
		HTTPOperationID("cap.protocols.http.account", "/admin/{id}", "get"): "cap.protocols.http.account.paths./admin/{id}.get",
		FlowRuleID("account", "number_format"):                              "feature.flows.account.rules.number_format",
		FlowKindID("account", "create"):                                     "feature.flows.account.kinds.create",
		EntityFieldID("data.entities.account", "number"):                    "data.entities.account.fields.number",
		EntityValidationID("data.entities.account", "x"):                    "data.entities.account.validation.x",
		EnumID("data.enums.account", "account_status"):                      "data.enums.account.enums.account_status",
		ErrorID("platform.errors.account", "ACCOUNT_NOT_FOUND"):             "platform.errors.account.errors.ACCOUNT_NOT_FOUND",
		PermissionID("account_read"):                                        "platform.security.permissions.permissions.account_read",
		RoleID("admin"):                                                     "platform.security.roles.roles.admin",
		AnalyticsEventID("page_view"):                                       "platform.analytics.events.events.page_view",
		RouteID("account_list"):                                             "feature.routes.routes.account_list",
		ScenarioID("scenario.tables.account", "get_account"):                "scenario.tables.account.scenarios.get_account",
		StorageTableID("postgres", "token_archive"):                         "data.storage.tables.postgres.token_archive",
		StorageCacheID("redis", "token"):                                    "data.storage.caches.redis.token",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("id = %q, want %q", got, want)
		}
	}
}

func TestPathID(t *testing.T) {
	cases := map[string]string{
		PathID("data.tables.account", "columns", "number"):                        "data.tables.account.columns.number",
		PathID("cap.services.account", "services", "get", "steps", "get_account"): "cap.services.account.services.get.steps.get_account",
		PathID("cap.protocols.http.account", "paths", "/admin/{id}", "get"):       "cap.protocols.http.account.paths./admin/{id}.get",
		PathID("cap.services.account", "schemas", "CreateAccountInput"):           "cap.services.account.schemas.CreateAccountInput",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("PathID = %q, want %q", got, want)
		}
	}
}

func TestNormalizeEventDocQualifiesID(t *testing.T) {
	doc := map[string]any{
		"id": "cap.events.account",
		"topics": []any{
			map[string]any{
				"id": "created",
				"subscribe": []any{
					map[string]any{"id": "consume"},
				},
			},
		},
	}
	NormalizeEventDoc(doc)
	topic := doc["topics"].([]any)[0].(map[string]any)
	if got := topic["id"]; got != "cap.events.account.topics.created" {
		t.Fatalf("topic id = %v", got)
	}
	sub := topic["subscribe"].([]any)[0].(map[string]any)
	if got := sub["id"]; got != "cap.events.account.topics.created.subscribe.consume" {
		t.Fatalf("subscribe id = %v", got)
	}
}

func TestNormalizeFlowRules(t *testing.T) {
	doc := map[string]any{
		"rules": []any{
			map[string]any{"id": "number_format"},
			map[string]any{"id": "self_only"},
		},
	}
	NormalizeFlowRules(doc, "account")
	rules := doc["rules"].([]any)
	if got := rules[0].(map[string]any)["id"]; got != "feature.flows.account.rules.number_format" {
		t.Fatalf("rule[0] = %v", got)
	}
	if got := rules[1].(map[string]any)["id"]; got != "feature.flows.account.rules.self_only" {
		t.Fatalf("rule[1] = %v", got)
	}
}
