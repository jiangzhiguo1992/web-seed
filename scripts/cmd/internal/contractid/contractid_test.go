package contractid

import "testing"

func TestItemIDsAreFileQualifiedAndIdempotent(t *testing.T) {
	if got := EventItemID("cap.events.account", "created"); got != "cap.events.account.created" {
		t.Fatalf("event id = %s", got)
	}
	if got := EventItemID("cap.events.account", "cap.events.account.created"); got != "cap.events.account.created" {
		t.Fatalf("event id must be idempotent: %s", got)
	}
	if got := HTTPOperationID("cap.protocols.http.account", "list"); got != "cap.protocols.http.account.list" {
		t.Fatalf("http id = %s", got)
	}
	if got := FlowRuleID("account", "number_format"); got != "feature.flows.rules.account.number_format" {
		t.Fatalf("rule id = %s", got)
	}
}

func TestNormalizeEventDocDerivesIDFromName(t *testing.T) {
	doc := map[string]any{
		"id": "cap.events.account",
		"topics": []any{
			map[string]any{
				"name": "created",
				"subscribe": []any{
					map[string]any{"name": "consume"},
				},
			},
		},
	}
	NormalizeEventDoc(doc)
	topic := doc["topics"].([]any)[0].(map[string]any)
	if got := topic["id"]; got != "cap.events.account.created" {
		t.Fatalf("topic id = %v", got)
	}
	sub := topic["subscribe"].([]any)[0].(map[string]any)
	if got := sub["id"]; got != "cap.events.account.consume" {
		t.Fatalf("subscribe id = %v", got)
	}
}

func TestNormalizeFlowRules(t *testing.T) {
	doc := map[string]any{
		"rules": []any{
			map[string]any{"name": "number_format"},
			map[string]any{"name": "self_only"},
		},
	}
	NormalizeFlowRules(doc, "account")
	rules := doc["rules"].([]any)
	if got := rules[0].(map[string]any)["id"]; got != "feature.flows.rules.account.number_format" {
		t.Fatalf("rule[0] = %v", got)
	}
	if got := rules[1].(map[string]any)["id"]; got != "feature.flows.rules.account.self_only" {
		t.Fatalf("rule[1] must not double-prefix: %v", got)
	}
}
