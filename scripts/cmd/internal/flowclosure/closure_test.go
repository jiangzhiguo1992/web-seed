package flowclosure

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildExpandsKindClosure(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("contracts/features/flows/x.yaml", `id: feature.flows.x
summary: "x"
info:
  clients: [ web ]
  pages: [ feature.pages.x ]
  protocols: [ cap.protocols.http.x.paths./x.post ]
  pipelines:
    - { id: main, summary: "main", path: [ create ] }
operations:
  - id: create
    summary: "create"
    params:
      - { id: name, type: _types.basics.string, required: true, description: "name" }
    returns:
      - { id: result, description: "result" }
    steps:
      - id: create
        summary: "create"
        kind: backend
        errors:
          - { error: platform.errors.common.errors.X, sources: [ cap.services.x.services.create.steps.validate ] }
        rules:
          - rule: feature.flows.x.rules.r1
            implemented_by: [ cap.services.x.services.create.steps.validate ]
          - rule: feature.flows.y.rules.r2
            implemented_by: [ cap.services.x.services.create.steps.validate ]
        protocol: cap.protocols.http.x.paths./x.post
rules:
  - id: r1
    summary: "r1"
    used_by: [ feature.flows.x.operations.create ]
`)
	write("contracts/features/flows/y.yaml", `id: feature.flows.y
summary: "y"
rules:
  - id: r2
    summary: "r2"
    used_by: [ feature.flows.x.operations.create ]
`)
	write("contracts/features/pages/x.yaml", `id: feature.pages.x
actions:
  submit:
    summary: "submit"
    steps:
      - id: call
        kind: operations
        summary: "call"
        operation: feature.flows.x.operations.create
        input: [ { id: name, value: form.name, type: _types.basics.string, required: true } ]
        errors: [ { error: platform.errors.common.errors.X, show: toast } ]
        goto: navigate
      - { id: navigate, kind: views, summary: "navigate", views: { kind: navigate, target: feature.routes.web-admin.x }, goto: $end }
`)
	write("contracts/capabilities/protocols/http/x.yaml", `id: cap.protocols.http.x
mount:
  path: /api
paths:
  /x:
    post:
      id: cap.protocols.http.x.paths./x.post
      service: cap.services.x.services.create
`)
	write("contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: create
    steps:
      - id: validate
        kind: logic
        summary: "校验"
        rules:
          - { rule: feature.flows.x.rules.r1, source: [ self ] }
        errors: [ { error: platform.errors.common.errors.X, sources: [ self ] } ]
        goto: write
      - id: write
        kind: query
        summary: "写入"
        query: data.queries.x.queries.create_thing
        lifecycles: [ cap.lifecycles.x.create ]
        errors: [ { error: platform.errors.common.errors.WRITE, sources: [ self ] } ]
        goto: emit
      - id: emit
        kind: events
        events: [ cap.events.x.topics.created ]
        goto: done
      - id: sub
        kind: service
        service: cap.services.y.services.do
        goto: done
      - id: done
        kind: logic
        goto: $end
`)
	write("contracts/capabilities/services/y.yaml", `id: cap.services.y
services:
  - id: do
    steps:
      - id: q
        kind: query
        query: data.queries.y.queries.touch
`)
	write("contracts/data/queries/x.yaml", `id: data.queries.x
queries:
  - id: create_thing
    tables:
      - { table: data.tables.x, write: true }
`)
	write("contracts/data/queries/y.yaml", `id: data.queries.y
queries:
  - id: touch
    tables:
      - { table: data.tables.y, write: true }
`)
	doc, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Flows) != 2 || len(doc.Flows[0].Operations) != 1 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if len(doc.Flows[0].Pipelines) != 1 || len(doc.Flows[0].Pipelines[0].Path) != 1 || doc.Flows[0].Pipelines[0].Path[0] != "create" {
		t.Fatalf("pipelines = %+v", doc.Flows[0].Pipelines)
	}
	kind := doc.Flows[0].Operations[0]
	if len(kind.Rules) != 2 || kind.Rules[0].Summary != "r1" || len(kind.Rules[0].UsedBy) != 1 {
		t.Fatalf("rules = %+v", kind.Rules)
	}
	if kind.Rules[1].ID != "feature.flows.y.rules.r2" || kind.Rules[1].Summary != "r2" {
		t.Fatalf("cross-flow rule = %+v", kind.Rules[1])
	}
	if len(kind.Triggers) != 1 || len(kind.Triggers[0].Calls) != 1 {
		t.Fatalf("triggers = %+v", kind.Triggers)
	}
	if len(kind.Triggers[0].Effects) != 1 || kind.Triggers[0].Effects[0].Effect != "navigate" || kind.Triggers[0].Effects[0].Route != "feature.routes.web-admin.x" {
		t.Fatalf("effects = %+v", kind.Triggers[0].Effects)
	}
	if len(kind.APIs) != 1 || kind.APIs[0].Method != "POST" {
		t.Fatalf("apis = %+v", kind.APIs)
	}
	if kind.APIs[0].Path != "/api/x" {
		t.Fatalf("api path = %q", kind.APIs[0].Path)
	}
	if len(kind.Services) != 2 {
		t.Fatalf("services = %+v", kind.Services)
	}
	create := kind.Services[0]
	if create.ID != "cap.services.x.services.create" {
		t.Fatalf("first service = %s", create.ID)
	}
	if len(create.Queries) != 1 || len(create.Queries[0].Writes) != 1 {
		t.Fatalf("queries = %+v", create.Queries)
	}
	if len(create.Rules) != 1 || create.Rules[0] != "feature.flows.x.rules.r1" {
		t.Fatalf("rules = %+v", create.Rules)
	}
	if len(create.Events) != 1 || len(create.Lifecycles) != 1 || len(create.Errors) != 2 {
		t.Fatalf("events/lifecycles/errors = %+v", create)
	}
	if len(create.Steps) != 2 || create.Steps[0].ID != "cap.services.x.services.create.steps.validate" {
		t.Fatalf("service steps = %+v", create.Steps)
	}
	if create.Steps[0].Summary != "校验" || len(create.Steps[0].Rules) != 1 || len(create.Steps[0].Rules[0].Source) != 1 || create.Steps[0].Rules[0].Source[0] != "self" {
		t.Fatalf("service step rules = %+v", create.Steps[0])
	}
	if len(create.Steps[0].Errors) != 1 || len(create.Steps[0].Errors[0].Sources) != 1 || create.Steps[0].Errors[0].Sources[0] != "self" {
		t.Fatalf("service step errors = %+v", create.Steps[0].Errors)
	}
	written := create.Steps[1]
	if written.ID != "cap.services.x.services.create.steps.write" || written.Query != "data.queries.x.queries.create_thing" || len(written.Lifecycles) != 1 {
		t.Fatalf("service step query/lifecycle = %+v", written)
	}
	if len(kind.Steps) != 1 || kind.Steps[0].ID != "create" || kind.Steps[0].Kind != "backend" {
		t.Fatalf("steps = %+v", kind.Steps)
	}
	step := kind.Steps[0]
	if step.Protocol != "cap.protocols.http.x.paths./x.post" {
		t.Fatalf("step protocol = %+v", step.Protocol)
	}
	if len(step.Rules) != 2 || len(step.Rules[0].ImplementedBy) != 1 || step.Rules[0].ImplementedBy[0] != "cap.services.x.services.create.steps.validate" {
		t.Fatalf("step rules = %+v", step.Rules)
	}
	if len(step.Errors) != 1 || step.Errors[0].Error != "platform.errors.common.errors.X" || len(step.Errors[0].Sources) != 1 {
		t.Fatalf("step errors = %+v", step.Errors)
	}
}
