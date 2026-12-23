package check

import (
	"path/filepath"
	"testing"
)

// TestWireNamesStaySnakeCaseWhileCodeNamesAreCamel locks the platform boundary:
// JSON/HTTP/entity wire names stay snake_case, while contract code identifiers are camelCase.
func TestWireNamesStaySnakeCaseWhileCodeNamesAreCamel(t *testing.T) {
	root := repoRoot(t)
	load := func(rel string) map[string]any {
		t.Helper()
		doc, err := loadYAML(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	m := func(v any) map[string]any { out, _ := asMap(v); return out }
	hasStringField := func(items []any, key, want string) bool {
		for _, raw := range items {
			item, _ := asMap(raw)
			if item[key] == want {
				return true
			}
		}
		return false
	}

	// Service schema property ids are JSON wire keys; they stay snake_case.
	serviceDoc := load("contracts/capabilities/services/account.yaml")
	input := m(m(serviceDoc["schemas"])["CreateAccountInput"])
	if !hasStringField(asList(input["properties"]), "id", "user_id") {
		t.Fatalf("service schema JSON property user_id must remain snake_case: %v", input["properties"])
	}

	// HTTP query parameter wire name stays snake_case; the flow step binding uses lowerCamelCase.
	httpDoc := load("contracts/capabilities/protocols/http/attachment.yaml")
	getOp := m(m(m(m(m(httpDoc["paths"])["admin"])["v1"])["attachment"])["get"])
	query := asList(m(getOp["request"])["query"])
	if !hasStringField(query, "name", "owner_table_name") {
		t.Fatalf("HTTP query wire name owner_table_name must remain snake_case: %v", query)
	}
	flowDoc := load("contracts/features/flows/attachment.yaml")
	var protocolInputs []any
	for _, rawOp := range asList(flowDoc["operations"]) {
		op, _ := asMap(rawOp)
		if op["id"] != "list" {
			continue
		}
		for _, rawStep := range asList(op["steps"]) {
			step, _ := asMap(rawStep)
			if step["kind"] == "backend" && step["protocol"] != "" {
				protocolInputs = append(protocolInputs, asList(step["input"])...)
			}
		}
	}
	if !hasStringField(protocolInputs, "id", "ownerTableName") {
		t.Fatalf("flow protocol step input must use the normalized lowerCamelCase name: %v", protocolInputs)
	}

	// Page source ids are lowerCamelCase code names; value keeps the original wire field path.
	detailDoc := load("contracts/features/pages/account_detail.yaml")
	detailSchemas := asList(m(m(detailDoc["sources"])["detail"])["schemas"])
	detailFields := asList(m(detailSchemas[0])["fields"])
	if !hasStringField(detailFields, "id", "userId") || !hasStringField(detailFields, "value", "data.entities.account.user_id") {
		t.Fatalf("display source field must map lowerCamel id to entity JSON field: %v", detailFields)
	}
	formDoc := load("contracts/features/pages/account_create.yaml")
	formSchemas := asList(m(m(formDoc["sources"])["form"])["schemas"])
	formFields := asList(m(formSchemas[0])["fields"])
	if !hasStringField(formFields, "id", "userID") || !hasStringField(formFields, "value", "cap.services.account.schemas.CreateAccountInput.user_id") {
		t.Fatalf("form source field must map action param id to service schema field: %v", formFields)
	}
}
