package check

import (
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// TestReferenceListMinItems 锁定引用列表的非空声明，防止 types 重构再次误删。
func TestReferenceListMinItems(t *testing.T) {
	root := repoRoot(t)
	cases := []struct {
		name  string
		typ   string
		path  []string
		items []bool // path 每一步进入 Fields(false) 还是 ItemFields(true)
	}{
		{"entity.tables", "data.entities", []string{"model", "tables"}, []bool{false, false}},
		{"entity.queries", "data.entities", []string{"model", "queries"}, []bool{false, false}},
		{"query.used_by", "data.queries", []string{"queries", "used_by"}, []bool{true, false}},
		{"table.queries", "data.tables", []string{"table", "queries"}, []bool{false, false}},
		{"service.used_by", "cap.services", []string{"services", "used_by"}, []bool{true, false}},
		{"queue.emitted_by", "cap.queues", []string{"queues", "emitted_by"}, []bool{true, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schema, _, err := contractspec.LoadSchemaByType(root, tc.typ)
			if err != nil {
				t.Fatal(err)
			}
			fields := schema.Fields
			var field Field
			for i, name := range tc.path {
				var ok bool
				field, ok = contractspec.FindField(fields, name)
				if !ok {
					t.Fatalf("%s: field %s not found", tc.typ, name)
				}
				if i < len(tc.path)-1 {
					if tc.items[i] {
						fields = field.ItemFields
					} else {
						fields = field.Fields
					}
				}
			}
			n, ok := toInt(field.MinItems)
			if !ok || n != 1 {
				t.Fatalf("%s: min_items must be 1, got %v", tc.name, field.MinItems)
			}
		})
	}
}

// TestPageStepInputAllowsContextSources 锁定页面 step.input.value 允许的来源根：
// checker 能定位并校验的上下文来源必须同时出现在模板 pattern 里。
func TestPageStepInputAllowsContextSources(t *testing.T) {
	root := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(root, "feature.pages")
	if err != nil {
		t.Fatal(err)
	}
	actions, ok := contractspec.FindField(schema.Fields, "actions")
	if !ok {
		t.Fatal("actions field missing")
	}
	steps, ok := contractspec.FindField(actions.ItemFields, "steps")
	if !ok {
		t.Fatal("actions.steps missing")
	}
	input, ok := contractspec.FindField(steps.ItemFields, "input")
	if !ok {
		t.Fatal("actions.steps.input missing")
	}
	value, ok := contractspec.FindField(input.ItemFields, "value")
	if !ok {
		t.Fatal("actions.steps.input.value missing")
	}
	for _, src := range []string{"params.id", "feature.pages.x.info.params.default.id", "feature.pages.x.actions.a.steps.s.output.o.p"} {
		if !match(value.Pattern, src) {
			t.Fatalf("input value %q must be allowed by %s", src, value.Pattern)
		}
	}
	for _, src := range []string{"form.email", "row.id", "route.params.id", "topic.code", "query.id", "device.file", "user.id", "page.x", "auth.token"} {
		if match(value.Pattern, src) {
			t.Fatalf("input source %q must not be allowed", src)
		}
	}
}

// TestStepKindFieldsReconcile 证明 kind→专属字段白名单与模板字段集双向对账。
func TestStepKindFieldsReconcile(t *testing.T) {
	c := &Checker{}
	steps := Field{Name: "steps", Type: "_types.structures.list<_types.structures.object>", ItemFields: []Field{
		{Name: "id"}, {Name: "kind", Type: "_types.basics.string", Enum: []any{"x"}},
		{Name: "extra"},
	}}
	c.checkStepKindFields("x", steps, map[string]bool{"id": true, "kind": true}, map[string][]string{"x": {"known"}})
	errs := strings.Join(c.errs, "\n")
	if !strings.Contains(errs, `[schema.types]`) ||
		!strings.Contains(errs, `missing "known"`) ||
		!strings.Contains(errs, `declares unknown field "extra"`) {
		t.Fatalf("step kind field drift not reported: %v", c.errs)
	}

	c.errs = nil
	steps.ItemFields[1].Enum = []any{"z"}
	c.checkStepKindFields("x", steps, map[string]bool{"id": true, "kind": true}, map[string][]string{"x": {"known"}})
	if !strings.Contains(strings.Join(c.errs, "\n"), "kind enum z has no step kind entry") {
		t.Fatalf("missing kind enum entry not reported: %v", c.errs)
	}
}

func TestCapabilityContractTemplateHardening(t *testing.T) {
	root := repoRoot(t)

	queueSchema, _, err := contractspec.LoadSchemaByType(root, "cap.queues")
	if err != nil {
		t.Fatal(err)
	}
	queues, ok := contractspec.FindField(queueSchema.Fields, "queues")
	if !ok {
		t.Fatal("cap.queues.queues missing")
	}
	payload, ok := contractspec.FindField(queues.ItemFields, "payload")
	if !ok {
		t.Fatal("cap.queues.queues.payload missing")
	}
	if n, ok := toInt(payload.MinItems); !ok || n != 1 {
		t.Fatalf("cap.queues.queues.payload.min_items must be 1, got %v", payload.MinItems)
	}
	ordering, ok := contractspec.FindField(queues.ItemFields, "ordering")
	if !ok {
		t.Fatal("cap.queues.queues.ordering missing")
	}
	if ordering.Required || len(ordering.Enum) != 0 {
		t.Fatalf("cap.queues.queues.ordering must be optional plain string: %#v", ordering)
	}

	lifecycleSchema, _, err := contractspec.LoadSchemaByType(root, "cap.lifecycles")
	if err != nil {
		t.Fatal(err)
	}
	gates, ok := contractspec.FindField(lifecycleSchema.Fields, "gates")
	if !ok {
		t.Fatal("cap.lifecycles.gates missing")
	}
	if !gates.Required {
		t.Fatal("cap.lifecycles.gates must be required")
	}
	if len(gates.ItemFields) < 2 || gates.ItemFields[0].Name != "id" || gates.ItemFields[1].Name != "description" {
		t.Fatalf("cap.lifecycles.gates must declare id then description, got %#v", gates.ItemFields[:min(len(gates.ItemFields), 2)])
	}
	if !gates.ItemFields[1].Required {
		t.Fatal("cap.lifecycles.gates.description must be required")
	}

	serviceSchema, _, err := contractspec.LoadSchemaByType(root, "cap.services")
	if err != nil {
		t.Fatal(err)
	}
	services, ok := contractspec.FindField(serviceSchema.Fields, "services")
	if !ok {
		t.Fatal("cap.services.services missing")
	}
	steps, ok := contractspec.FindField(services.ItemFields, "steps")
	if !ok {
		t.Fatal("cap.services.services.steps missing")
	}
	kind, ok := contractspec.FindField(steps.ItemFields, "kind")
	if !ok {
		t.Fatal("cap.services.services.steps.kind missing")
	}
	for _, raw := range kind.Enum {
		if raw == "perm" || strings.Contains(raw.(string), "perm") {
			t.Fatalf("cap.services.steps.kind must not contain perm: %v", kind.Enum)
		}
	}
	if _, ok := stepKindFields["perm"]; ok {
		t.Fatal("service stepKindFields must not contain perm")
	}
	for _, name := range []string{"validations", "lifecycles", "permissions"} {
		field, ok := contractspec.FindField(steps.ItemFields, name)
		if !ok {
			t.Fatalf("cap.services.steps.%s missing", name)
		}
		if field.Required {
			t.Fatalf("cap.services.steps.%s must be optional", name)
		}
	}
	rules, ok := contractspec.FindField(steps.ItemFields, "rules")
	if !ok {
		t.Fatal("cap.services.steps.rules missing")
	}
	if !rules.Required {
		t.Fatal("cap.services.steps.rules must be required")
	}
}

// TestHTTPUsedByRequired 记录协议层要求：对外 operation 必须声明页面消费者。
func TestHTTPUsedByRequired(t *testing.T) {
	root := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(root, "cap.protocols.http")
	if err != nil {
		t.Fatal(err)
	}
	paths, ok := contractspec.FindField(schema.Fields, "paths")
	if !ok {
		t.Fatal("paths field missing")
	}
	get, ok := contractspec.FindField(paths.ItemFields, "get")
	if !ok {
		t.Fatal("paths.get missing")
	}
	usedBy, ok := contractspec.FindField(get.Fields, "used_by")
	if !ok {
		t.Fatal("used_by field missing")
	}
	if !usedBy.Required {
		t.Fatal("http used_by must be required")
	}
	if usedBy.MinItems != nil {
		t.Fatalf("http used_by must not require min_items, got %v", usedBy.MinItems)
	}
}
