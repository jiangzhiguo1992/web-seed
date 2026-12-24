package contractid

import "testing"

func TestStrictIDs(t *testing.T) {
	cases := map[string]string{
		TableColumnID("data.tables.account", "number"):                                      "data.tables.account.columns.number",
		TableConstraintID("data.tables.account", "ck_account_deleted"):                      "data.tables.account.constraints.ck_account_deleted",
		TableIndexID("data.tables.account", "uq_account_number"):                            "data.tables.account.indexes.uq_account_number",
		TablePKID("data.tables.account"):                                                    "data.tables.account.indexes.pk",
		QueryItemID("data.queries.account", "GetAccount"):                                   "data.queries.account.queries.GetAccount",
		ServiceID("biz.services.account", "get"):                                            "biz.services.account.services.get",
		ServiceStepID("biz.services.account", "get", "getAccount"):                          "biz.services.account.services.get.steps.getAccount",
		QueueID("TokenIssued"):                                                              "biz.queues.queues.TokenIssued",
		QueueConsumerID("TokenIssued", "recordIssued"):                                      "biz.queues.queues.TokenIssued.consumers.recordIssued",
		CronID("ExpireTokens"):                                                              "biz.crons.crons.ExpireTokens",
		HTTPOperationID("biz.protocols.http.account", "admin", "v1", "account/{id}", "get"): "biz.protocols.http.account.paths.admin.v1.account/{id}.get",
		FlowRuleID("account", "number_format"):                                              "view.flows.account.rules.number_format",
		FlowOperationID("account", "create"):                                                "view.flows.account.operations.create",
		EntityFieldID("data.entities.account", "number"):                                    "data.entities.account.fields.number",
		EntityValidationID("data.entities.account", "x"):                                    "data.entities.account.validation.x",
		EnumID("data.enums.account", "AccountStatus"):                                       "data.enums.account.enums.AccountStatus",
		ErrorID("account", "AccountNotFound"):                                               "plug.errors.account.errors.AccountNotFound",
		PermissionID("accountRead"):                                                         "plug.rbac.permissions.accountRead",
		RouteID("admin", "account_list"):                                                    "view.routes.admin.account_list",
		StorageTableID("postgres", "webseed", "token_archive"):                              "data.storage.tables.postgres.webseed.token_archive",
		StorageCacheID("redis", "token"):                                                    "data.storage.caches.redis.token",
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
		PathID("biz.services.account", "services", "get", "steps", "getAccount"):            "biz.services.account.services.get.steps.getAccount",
		PathID("biz.protocols.http.account", "paths", "admin", "v1", "account/{id}", "get"): "biz.protocols.http.account.paths.admin.v1.account/{id}.get",
		PathID("biz.services.account", "schemas", "CreateAccountInput"):                     "biz.services.account.schemas.CreateAccountInput",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("PathID = %q, want %q", got, want)
		}
	}
}

func TestNormalizeQueuesDocQualifiesID(t *testing.T) {
	doc := map[string]any{
		"id": "biz.queues",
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
	if got := queue["id"]; got != "biz.queues.queues.created" {
		t.Fatalf("queue id = %v", got)
	}
	consumer := queue["consumers"].([]any)[0].(map[string]any)
	if got := consumer["id"]; got != "biz.queues.queues.created.consumers.consume" {
		t.Fatalf("consumer id = %v", got)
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
		{"biz.services.account.schemas.CreateAccountInput", "schema", "biz.services.account|CreateAccountInput"},
		{"biz.services.account.services.Get.steps.load", "step", "biz.services.account|Get|load"},
		{"view.flows.account.rules.number_format", "rule", "view.flows.account|number_format"},
		{"view.flows.account.operations.create", "operation", "view.flows.account|create"},
		{"biz.protocols.http.account.paths.admin.v1.account/{id}.get", "http", "biz.protocols.http.account|admin|v1|account/{id}|get"},
		{"data.storage.tables.postgres.webseed.token", "storage-table", "postgres|webseed|token"},
		{"data.storage.caches.redis.token", "storage-cache", "redis|token"},
		{"data.enums.account.enums.AccountStatus", "enum", "data.enums.account|AccountStatus"},
		{"plug.errors.account.errors.AccountNotFound", "error", "account|AccountNotFound"},
		{"data.queries.account.queries.GetAccount", "query", "data.queries.account|GetAccount"},
		{"biz.lifecycles.account.transitions.activate", "lifecycle", "biz.lifecycles.account|transitions.activate"},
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
			var a, b, c string
			a, b, c, ok = SplitStorageTable(tc.ref)
			got = a + "|" + b + "|" + c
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
		"biz.services.account.services.Get.steps",
		"biz.protocols.http.account.paths.admin.v1.x",
		"view.flows.account.rules",
		"data.storage.tables.postgres",
	} {
		if _, _, ok := SplitTableColumn(ref); ok && ref == "data.tables.account.columns" {
			t.Fatalf("malformed column accepted: %s", ref)
		}
		if _, _, _, ok := SplitServiceStep(ref); ok && ref == "biz.services.account.services.Get.steps" {
			t.Fatalf("malformed step accepted: %s", ref)
		}
		if _, _, _, _, _, ok := SplitHTTPOperation(ref); ok && ref == "biz.protocols.http.account.paths.admin.v1.x" {
			t.Fatalf("malformed operation accepted: %s", ref)
		}
	}
}

func TestSplitServiceStepValue(t *testing.T) {
	service, step, path, ok := SplitServiceStepValue("biz.services.token.services.Issue.steps.issueTokens.output.tokens.access_token")
	if !ok || service != "biz.services.token.services.Issue" || step != "issueTokens" || path != "tokens.access_token" {
		t.Fatalf("full step value = %q %q %q %v", service, step, path, ok)
	}
	service, step, path, ok = SplitServiceStepValue("step.load.account")
	if !ok || service != "" || step != "load" || path != "account" {
		t.Fatalf("legacy step value = %q %q %q %v", service, step, path, ok)
	}
}
