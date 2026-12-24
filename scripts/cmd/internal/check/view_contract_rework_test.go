package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func contractFieldIndex(fields []Field, name string) int {
	for i, f := range fields {
		if f.Name == name {
			return i
		}
	}
	return -1
}

func requireField(t *testing.T, fields []Field, name string) Field {
	t.Helper()
	f, ok := contractspec.FindField(fields, name)
	if !ok {
		t.Fatalf("missing field %s", name)
	}
	return f
}

func requireOrder(t *testing.T, fields []Field, names ...string) {
	t.Helper()
	last := -1
	for _, name := range names {
		idx := contractFieldIndex(fields, name)
		if idx < 0 {
			t.Fatalf("missing field %s", name)
		}
		if idx <= last {
			t.Fatalf("field %s must come after previous field in %v", name, names)
		}
		last = idx
	}
}

func TestContractTemplateReworkConstraints(t *testing.T) {
	root := repoRoot(t)

	flows, _, err := contractspec.LoadSchemaByType(root, "view.flows")
	if err != nil {
		t.Fatal(err)
	}
	info := requireField(t, flows.Fields, "info")
	if _, ok := contractspec.FindField(info.Fields, "pipelines"); ok {
		t.Fatal("view.flows.info must not declare pipelines")
	}
	ops := requireField(t, flows.Fields, "operations")
	params := requireField(t, ops.ItemFields, "params")
	validation := requireField(t, params.ItemFields, "validation")
	if !validation.Required || fmt.Sprint(validation.MinLen) != "1" {
		t.Fatalf("flow param validation must be required min_len=1: %+v", validation)
	}
	steps := requireField(t, ops.ItemFields, "steps")
	requireOrder(t, steps.ItemFields, "errors", "rules", "validations", "lifecycles", "permissions", "operation", "protocol", "when")
	when := requireField(t, steps.ItemFields, "when")
	if _, ok := contractspec.FindField(when.ItemFields, "input"); ok {
		t.Fatal("view.flows when must use inputs, not input")
	}
	if _, ok := contractspec.FindField(when.ItemFields, "expr"); ok {
		t.Fatal("view.flows when must not declare expr")
	}
	inputs := requireField(t, when.ItemFields, "inputs")
	if inputs.Type != "_types.structures.list<_types.basics.string>" || !inputs.Required || fmt.Sprint(inputs.MinItems) != "1" {
		t.Fatalf("view.flows when.inputs must be required non-empty list<string>: %+v", inputs)
	}
	description := requireField(t, when.ItemFields, "description")
	if !description.Required {
		t.Fatalf("view.flows when.description must be required: %+v", description)
	}

	bizServices, _, err := contractspec.LoadSchemaByType(root, "biz.services")
	if err != nil {
		t.Fatal(err)
	}
	svc := requireField(t, bizServices.Fields, "services")
	svcSteps := requireField(t, svc.ItemFields, "steps")
	requireOrder(t, svcSteps.ItemFields, "errors", "rules", "validations", "lifecycles", "permissions", "query")
	rules := requireField(t, svcSteps.ItemFields, "rules")
	if !rules.Required || fmt.Sprint(rules.MinItems) != "1" {
		t.Fatalf("biz.services step.rules must be required min_items=1: %+v", rules)
	}
	svcWhen := requireField(t, svcSteps.ItemFields, "when")
	if _, ok := contractspec.FindField(svcWhen.ItemFields, "input"); ok {
		t.Fatal("biz.services when must use inputs, not input")
	}
	svcInputs := requireField(t, svcWhen.ItemFields, "inputs")
	if svcInputs.Type != "_types.structures.list<_types.basics.string>" || !svcInputs.Required || fmt.Sprint(svcInputs.MinItems) != "1" {
		t.Fatalf("biz.services when.inputs must be required non-empty list<string>: %+v", svcInputs)
	}

	for _, typ := range []string{"view.pages", "view.iframes", "view.popups"} {
		schema, _, err := contractspec.LoadSchemaByType(root, typ)
		if err != nil {
			t.Fatal(err)
		}
		pageInfo := requireField(t, schema.Fields, "info")
		requireOrder(t, pageInfo.Fields, "routes", "topics", "flows", "exports", "inits")
		sources := requireField(t, schema.Fields, "sources")
		if _, ok := contractspec.FindField(sources.ItemFields, "schema"); ok {
			t.Fatalf("%s sources must not keep single schema", typ)
		}
		schemas := requireField(t, sources.ItemFields, "schemas")
		if schemas.Type != "_types.structures.list<_types.structures.object>" || !schemas.Required || fmt.Sprint(schemas.MinItems) != "1" {
			t.Fatalf("%s sources.schemas must be required list<object>: %+v", typ, schemas)
		}
		fields := requireField(t, schemas.ItemFields, "fields")
		if fields.NodeRef == "" {
			t.Fatalf("%s source fields must reference the recursive source_field node", typ)
		}
		sourceField := schema.Nodes[fields.NodeRef]
		if _, ok := contractspec.FindField(sourceField, "name"); ok {
			t.Fatalf("%s source field must use id, not name", typ)
		}
		if _, ok := contractspec.FindField(sourceField, "expr"); ok {
			t.Fatalf("%s source field must not declare expr", typ)
		}
		for _, name := range []string{"id", "value"} {
			if f := requireField(t, sourceField, name); !f.Required {
				t.Fatalf("%s source field %s must be required: %+v", typ, name, f)
			}
		}
		if f := requireField(t, sourceField, "validation"); f.Required {
			t.Fatalf("%s source field validation must be optional in schema: %+v", typ, f)
		}
		requireOrder(t, sourceField, "id", "description")
		if f := requireField(t, sourceField, "fields"); f.NodeRef != "source_field" {
			t.Fatalf("%s source field must recursively reference source_field: %+v", typ, f)
		}
		actions := requireField(t, schema.Fields, "actions")
		pageSteps := requireField(t, actions.ItemFields, "steps")
		requireOrder(t, pageSteps.ItemFields, "broadcast", "provider", "views")
		if f := requireField(t, pageSteps.ItemFields, "provider"); f.Type != "_types.basics.string" || f.Required {
			t.Fatalf("%s step.provider must be optional string: %+v", typ, f)
		}
		pageWhen := requireField(t, pageSteps.ItemFields, "when")
		if _, ok := contractspec.FindField(pageWhen.ItemFields, "input"); ok {
			t.Fatalf("%s when must use inputs, not input", typ)
		}
		if _, ok := contractspec.FindField(pageWhen.ItemFields, "expr"); ok {
			t.Fatalf("%s when must not declare expr", typ)
		}
		pageInputs := requireField(t, pageWhen.ItemFields, "inputs")
		if pageInputs.Type != "_types.structures.list<_types.basics.string>" || !pageInputs.Required || fmt.Sprint(pageInputs.MinItems) != "1" {
			t.Fatalf("%s when.inputs must be required non-empty list<string>: %+v", typ, pageInputs)
		}
		if f := requireField(t, pageWhen.ItemFields, "description"); !f.Required {
			t.Fatalf("%s when.description must be required", typ)
		}

		input := requireField(t, schema.Nodes["page_widget"], "kind")
		if !input.Required || fmt.Sprint(input.Enum) != "[layout navigation input display action feedback]" {
			t.Fatalf("%s page_widget.kind must be required enum: %+v", typ, input)
		}
		requireOrder(t, schema.Nodes["page_widget"], "id", "summary", "kind", "widget")
		container := requireField(t, schema.Nodes["page_widget"], "container")
		if _, ok := contractspec.FindField(container.Fields, "layout"); ok {
			t.Fatalf("%s container.layout must be removed: %+v", typ, container)
		}
		requireOrder(t, container.Fields, "scroll", "overflow", "stretch")
	}
	pages, _, err := contractspec.LoadSchemaByType(root, "view.pages")
	if err != nil {
		t.Fatal(err)
	}
	ui := requireField(t, pages.Fields, "ui")
	pageShell := requireField(t, ui.Fields, "page")
	if !pageShell.Required {
		t.Fatalf("view.pages.ui.page must be required: %+v", pageShell)
	}
	requireOrder(t, ui.Fields, "page", "header", "footer", "nav", "aside", "body")
}

func TestFlowParamValidationMustBeNonPlaceholder(t *testing.T) {
	flow := mustReplace(t, validFlowModelYAML(), "    params: []\n",
		"    params:\n      - { id: input, type: _types.basics.string, description: \"输入\", validation: \"TODO: 待补充\" }\n")
	c := newFlowModelChecker(t, flow)
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "[flow-param-validation]") || !strings.Contains(got, "placeholder") {
		t.Fatalf("placeholder flow param validation not reported: %v", c.errs)
	}
}

func TestServiceWhenAcceptsMultipleInputs(t *testing.T) {
	c := &Checker{}
	step := map[string]any{
		"id": "branch", "kind": "when", "summary": "x",
		"input": []any{
			map[string]any{"id": "a", "value": "params.a", "description": "a"},
			map[string]any{"id": "b", "value": "params.b", "description": "b"},
		},
		"when": []any{map[string]any{"inputs": []any{"a", "b"}, "description": "a 与 b 同时成立时", "goto": "$end"}},
	}
	c.checkStepWhen(step, map[string]any{"a": true, "b": true}, "when", stepTypeContext{}, "x.yaml", "branch", map[string]int{"branch": 0}, 0)
	if len(c.errs) != 0 {
		t.Fatalf("multi-input when rejected: %v", c.errs)
	}
}

func TestFlowWhenAcceptsMultipleInputs(t *testing.T) {
	flow := mustReplace(t, validFlowModelYAML(), `      - id: create
        summary: "x"
        kind: frontend
        input: []
        output: []
        errors: []
        rules: [ view.flows.x.rules.r1 ]
        goto: $end`, `      - id: create
        summary: "x"
        kind: when
        input:
          - { id: a, value: params.a, description: "a" }
          - { id: b, value: params.b, description: "b" }
        output: [ ]
        errors: [ ]
        rules: [ view.flows.x.rules.r1 ]
        when:
          - { inputs: [ a, b ], description: "a 与 b 同时成立时结束", goto: $end }
        goto: $end`)
	flow = mustReplace(t, flow, "    params: []\n", `    params:
      - { id: a, type: _types.basics.string, description: "a", validation: "非空字符串" }
      - { id: b, type: _types.basics.string, description: "b", validation: "非空字符串" }
`)
	c := newFlowModelChecker(t, flow)
	if len(c.errs) != 0 {
		t.Fatalf("multi-input flow when rejected: %v", c.errs)
	}
}
