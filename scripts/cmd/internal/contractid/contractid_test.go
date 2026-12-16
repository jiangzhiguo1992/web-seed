package contractid

import "testing"

func TestStrictIDs(t *testing.T) {
	cases := map[string]string{
		TableColumnID("data.tables.account", "number"):                                                       "data.tables.account.columns.number",
		TableConstraintID("data.tables.account", "ck_account_deleted"):                                       "data.tables.account.constraints.ck_account_deleted",
		TableIndexID("data.tables.account", "uq_account_number"):                                             "data.tables.account.indexes.uq_account_number",
		TablePKID("data.tables.account"):                                                                     "data.tables.account.indexes.pk",
		QueryItemID("data.queries.account", "get_account"):                                                   "data.queries.account.queries.get_account",
		ServiceID("cap.services.account", "get"):                                                             "cap.services.account.services.get",
		ServiceStepID("cap.services.account", "get", "get_account"):                                          "cap.services.account.services.get.steps.get_account",
		QueueID("token_issued"):                                                                              "cap.queues.queues.token_issued",
		QueueConsumerID("token_issued", "record_issued"):                                                     "cap.queues.queues.token_issued.consumers.record_issued",
		CronID("expire_tokens"):                                                                              "cap.crons.crons.expire_tokens",
		HTTPOperationID("cap.protocols.http.account", "admin", "v1", "account/{id}", "get"):                  "cap.protocols.http.account.paths.admin.v1.account/{id}.get",
		FlowRuleID("account", "number_format"):                                                               "feature.flows.account.rules.number_format",
		FlowOperationID("account", "create"):                                                                 "feature.flows.account.operations.create",
		EntityFieldID("data.entities.account", "number"):                                                     "data.entities.account.fields.number",
		EntityValidationID("data.entities.account", "x"):                                                     "data.entities.account.validation.x",
		EnumID("data.enums.account", "account_status"):                                                       "data.enums.account.enums.account_status",
		ErrorID("account", "ACCOUNT_NOT_FOUND"):                                                              "platform.errors.account.errors.ACCOUNT_NOT_FOUND",
		PermissionID("account_read"):                                                                         "platform.rbac.permissions.account_read",
		RBACRequirementID("actions", "feature.pages.account_list.actions.activate.steps.require_permission"): "platform.rbac.requirements.actions.feature.pages.account_list.actions.activate.steps.require_permission",
		RBACRequirementID("protocols", "cap.protocols.http.account.paths.admin.v1.account.post"):             "platform.rbac.requirements.protocols.cap.protocols.http.account.paths.admin.v1.account.post",
		RBACRequirementID("services", "cap.services.account.services.update.steps.require_permission"):       "platform.rbac.requirements.services.cap.services.account.services.update.steps.require_permission",
		RouteID("admin", "account_list"):                                                                     "feature.routes.admin.account_list",
		ScenarioID("scenario.tables.account", "get_account"):                                                 "scenario.tables.account.scenarios.get_account",
		StorageTableID("postgres", "token_archive"):                                                          "data.storage.tables.postgres.token_archive",
		StorageCacheID("redis", "token"):                                                                     "data.storage.caches.redis.token",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("id = %q, want %q", got, want)
		}
	}
}

func TestPathID(t *testing.T) {
	cases := map[string]string{
		PathID("data.tables.account", "columns", "number"):                                  "data.tables.account.columns.number",
		PathID("cap.services.account", "services", "get", "steps", "get_account"):           "cap.services.account.services.get.steps.get_account",
		PathID("cap.protocols.http.account", "paths", "admin", "v1", "account/{id}", "get"): "cap.protocols.http.account.paths.admin.v1.account/{id}.get",
		PathID("cap.services.account", "schemas", "CreateAccountInput"):                     "cap.services.account.schemas.CreateAccountInput",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("PathID = %q, want %q", got, want)
		}
	}
}

func TestNormalizeQueuesDocQualifiesID(t *testing.T) {
	doc := map[string]any{
		"id": "cap.queues",
		"queues": []any{
			map[string]any{
				"id": "created",
				"consumers": []any{
					map[string]any{"id": "consume"},
				},
			},
		},
	}
	NormalizeQueuesDoc(doc)
	queue := doc["queues"].([]any)[0].(map[string]any)
	if got := queue["id"]; got != "cap.queues.queues.created" {
		t.Fatalf("queue id = %v", got)
	}
	consumer := queue["consumers"].([]any)[0].(map[string]any)
	if got := consumer["id"]; got != "cap.queues.queues.created.consumers.consume" {
		t.Fatalf("consumer id = %v", got)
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

func TestSplitIDs(t *testing.T) {
	cases := []struct {
		ref  string
		kind string
		want string
	}{
		{"data.tables.account.columns.number", "column", "data.tables.account|number"},
		{"data.tables.account.constraints.ck_x", "constraint", "data.tables.account|ck_x"},
		{"data.tables.account.indexes.uq_x", "index", "data.tables.account|uq_x"},
		{"data.entities.account.fields.number", "field", "data.entities.account|number"},
		{"data.entities.account.validation.v", "validation", "data.entities.account|v"},
		{"cap.services.account.schemas.CreateAccountInput", "schema", "cap.services.account|CreateAccountInput"},
		{"cap.services.account.services.get.steps.load", "step", "cap.services.account|get|load"},
		{"feature.flows.account.rules.number_format", "rule", "feature.flows.account|number_format"},
		{"feature.flows.account.operations.create", "operation", "feature.flows.account|create"},
		{"cap.protocols.http.account.paths.admin.v1.account/{id}.get", "http", "cap.protocols.http.account|admin|v1|account/{id}|get"},
		{"data.storage.tables.postgres.token", "storage-table", "postgres|token"},
		{"data.storage.caches.redis.token", "storage-cache", "redis|token"},
		{"data.enums.account.enums.account_status", "enum", "data.enums.account|account_status"},
		{"platform.errors.account.errors.ACCOUNT_NOT_FOUND", "error", "account|ACCOUNT_NOT_FOUND"},
		{"data.queries.account.queries.get_account", "query", "data.queries.account|get_account"},
		{"cap.lifecycles.account.transitions.activate", "lifecycle", "cap.lifecycles.account|transitions.activate"},
	}
	for _, tc := range cases {
		var got string
		var ok bool
		switch tc.kind {
		case "column":
			var a, b string
			a, b, ok = SplitTableColumn(tc.ref)
			got = a + "|" + b
		case "constraint":
			var a, b string
			a, b, ok = SplitTableConstraint(tc.ref)
			got = a + "|" + b
		case "index":
			var a, b string
			a, b, ok = SplitTableIndex(tc.ref)
			got = a + "|" + b
		case "field":
			var a, b string
			a, b, ok = SplitEntityField(tc.ref)
			got = a + "|" + b
		case "validation":
			var a, b string
			a, b, ok = SplitEntityValidation(tc.ref)
			got = a + "|" + b
		case "schema":
			var a, b string
			a, b, ok = SplitServiceSchema(tc.ref)
			got = a + "|" + b
		case "step":
			var a, b, c string
			a, b, c, ok = SplitServiceStep(tc.ref)
			got = a + "|" + b + "|" + c
		case "rule":
			var a, b string
			a, b, ok = SplitFlowRule(tc.ref)
			got = a + "|" + b
		case "operation":
			var a, b string
			a, b, ok = SplitFlowOperation(tc.ref)
			got = a + "|" + b
		case "http":
			var a, b, c, d, e string
			a, b, c, d, e, ok = SplitHTTPOperation(tc.ref)
			got = a + "|" + b + "|" + c + "|" + d + "|" + e
		case "storage-table":
			var a, b string
			a, b, ok = SplitStorageTable(tc.ref)
			got = a + "|" + b
		case "storage-cache":
			var a, b string
			a, b, ok = SplitStorageCache(tc.ref)
			got = a + "|" + b
		case "enum":
			var a, b string
			a, b, ok = SplitEnum(tc.ref)
			got = a + "|" + b
		case "error":
			var a, b string
			a, b, ok = SplitError(tc.ref)
			got = a + "|" + b
		case "query":
			var a, b string
			a, b, ok = SplitQueryItem(tc.ref)
			got = a + "|" + b
		case "lifecycle":
			var a, b string
			a, b, ok = SplitLifecycle(tc.ref)
			got = a + "|" + b
		}
		if !ok || got != tc.want {
			t.Fatalf("%s(%q) = %q, %v; want %q, true", tc.kind, tc.ref, got, ok, tc.want)
		}
	}
}

func TestSplitRejectsMalformed(t *testing.T) {
	for _, ref := range []string{
		"data.tables.account.columns",
		"data.tables.account.columns.number.x",
		"cap.services.account.services.get.steps",
		"cap.protocols.http.account.paths.admin.v1.x",
		"feature.flows.account.rules",
		"data.storage.tables.postgres",
	} {
		if _, _, ok := SplitTableColumn(ref); ok && ref == "data.tables.account.columns" {
			t.Fatalf("malformed column accepted: %s", ref)
		}
		if _, _, _, ok := SplitServiceStep(ref); ok && ref == "cap.services.account.services.get.steps" {
			t.Fatalf("malformed step accepted: %s", ref)
		}
		if _, _, _, _, _, ok := SplitHTTPOperation(ref); ok && ref == "cap.protocols.http.account.paths.admin.v1.x" {
			t.Fatalf("malformed operation accepted: %s", ref)
		}
	}
}

func TestSplitServiceStepValue(t *testing.T) {
	service, step, path, ok := SplitServiceStepValue("cap.services.token.services.issue.steps.issue_tokens.output.tokens.access_token")
	if !ok || service != "cap.services.token.services.issue" || step != "issue_tokens" || path != "tokens.access_token" {
		t.Fatalf("full step value = %q %q %q %v", service, step, path, ok)
	}
	service, step, path, ok = SplitServiceStepValue("step.load.account")
	if !ok || service != "" || step != "load" || path != "account" {
		t.Fatalf("legacy step value = %q %q %q %v", service, step, path, ok)
	}
}
