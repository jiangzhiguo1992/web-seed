package check

import (
	"path/filepath"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestContractShapeV10Fields(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	load := func(typ string) *contractspec.Schema {
		t.Helper()
		s, _, err := contractspec.LoadSchemaByType(root, typ)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	field := func(fields []contractspec.Field, name string) contractspec.Field {
		t.Helper()
		f, ok := contractspec.FindField(fields, name)
		if !ok {
			t.Fatalf("missing field %s", name)
		}
		return f
	}
	has := func(fields []contractspec.Field, name string) bool {
		_, ok := contractspec.FindField(fields, name)
		return ok
	}

	queuesDoc := load("cap.queues")
	queuesFields := field(queuesDoc.Fields, "queues")
	if has(queuesFields.ItemFields, "version") {
		t.Fatal("cap.queues.queues must not declare version")
	}
	if has(queuesFields.ItemFields, "owner_module") {
		t.Fatal("cap.queues.queues must not declare owner_module")
	}

	services := load("cap.services")
	serviceSteps := field(field(services.Fields, "services").ItemFields, "steps")
	input := field(serviceSteps.ItemFields, "input")
	if !has(input.ItemFields, "default") {
		t.Fatal("cap.services input must declare default")
	}
	errors := field(serviceSteps.ItemFields, "errors")
	if !has(errors.ItemFields, "sources") || has(errors.ItemFields, "source") {
		t.Fatal("cap.services errors must use sources")
	}

	flows := load("feature.flows")
	operations := field(flows.Fields, "operations")
	params := field(operations.ItemFields, "params")
	if !has(params.ItemFields, "nullable") {
		t.Fatal("feature.flows params must declare nullable")
	}
	if !has(params.ItemFields, "default") || has(params.ItemFields, "required") {
		t.Fatal("feature.flows params must use default instead of required")
	}
	flowSteps := field(operations.ItemFields, "steps")
	if !has(field(flowSteps.ItemFields, "input").ItemFields, "default") {
		t.Fatal("feature.flows input must declare default")
	}
	if !has(field(flowSteps.ItemFields, "output").ItemFields, "nullable") {
		t.Fatal("feature.flows output must declare nullable")
	}
	if !has(field(operations.ItemFields, "returns").ItemFields, "nullable") {
		t.Fatal("feature.flows returns must declare nullable")
	}
	flowErrors := field(flowSteps.ItemFields, "errors")
	if !has(flowErrors.ItemFields, "sources") || has(flowErrors.ItemFields, "source") {
		t.Fatal("feature.flows errors must use sources")
	}

	pages := load("feature.pages")
	pageParams := field(field(pages.Fields, "info").Fields, "params")
	if !has(pageParams.ItemFields, "required") || has(pageParams.ItemFields, "nullable") || has(pageParams.ItemFields, "default") {
		t.Fatal("feature.pages info params must use required only")
	}
	pageActions := field(pages.Fields, "actions").ItemFields
	actionParams := field(pageActions, "params")
	if !has(actionParams.ItemFields, "nullable") || !has(actionParams.ItemFields, "default") || has(actionParams.ItemFields, "required") {
		t.Fatal("feature.pages action params must use nullable/default instead of required")
	}
	pageReturns := field(pageActions, "returns").ItemFields
	if !has(pageReturns, "value") || !has(pageReturns, "nullable") {
		t.Fatal("feature.pages action returns must declare value and nullable")
	}
	pageSteps := field(pageActions, "steps")
	views := field(pageSteps.ItemFields, "views")
	if has(views.Fields, "presentation") {
		t.Fatal("feature.pages actions.steps.views must not declare presentation")
	}
}
