package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratedFieldsForRework 验证 HTTP used_by/mount.flows、service rules used_by、
// lifecycle states.values/subjects 都能由 gen-graph 写回且 Check 无漂移。
func TestGeneratedFieldsForRework(t *testing.T) {
	root := t.TempDir()
	for _, meta := range []struct{ name, id, dir string }{
		{"biz.services", "biz.services", "contracts/biz/services"},
		{"biz.protocols.http", "biz.protocols.http", "contracts/biz/protocols/http"},
		{"view.flows", "view.flows", "contracts/view/flows"},
		{"biz.lifecycles", "biz.lifecycles", "contracts/biz/lifecycles"},
		{"data.enums", "data.enums", "contracts/data/enums"},
		{"data.entities", "data.entities", "contracts/data/entities"},
	} {
		writeFixture(t, root, "contracts/_meta/"+meta.name+".yaml", "id: meta."+meta.id+"\ntargets:\n  dir: "+meta.dir+"\n  glob: \"*.yaml\"\n  id: \""+meta.id+".<file>\"\n")
	}
	writeFixture(t, root, "contracts/biz/services/x.yaml", `id: biz.services.x
services:
  - id: svc
    kind: protocol
    steps:
      - id: s
        kind: logic
        rules: [ biz.services.x.rules.r1 ]
        errors: [ ]
rules:
  - id: r1
    summary: "x"
    used_by: []
`)
	writeFixture(t, root, "contracts/view/flows/x.yaml", `id: view.flows.x
operations:
  - id: op
    steps:
      - id: s
        kind: backend
        protocol: biz.protocols.http.x.paths.admin.v1.x.get
        rules: [ view.flows.x.rules.fr1 ]
rules:
  - id: fr1
    summary: "x"
    used_by: []
`)
	writeFixture(t, root, "contracts/biz/protocols/http/x.yaml", `id: biz.protocols.http.x
mount:
  services: []
  flows: []
paths:
  admin:
    v1:
      x:
        get:
          service: biz.services.x.services.svc
          used_by: []
`)
	writeFixture(t, root, "contracts/biz/lifecycles/x.yaml", `id: biz.lifecycles.x
enum: data.enums.x.enums.State
states:
  values: [ Active ]
  initial: Active
  final: [ ]
subjects: [ ]
create:
  requires: [ ]
  implemented_by: [ ]
gates: [ ]
`)
	writeFixture(t, root, "contracts/data/enums/x.yaml", `id: data.enums.x
enums:
  - id: State
    values:
      - { value: Active, code: 1, description: "x" }
      - { value: Pending, code: 0, description: "x" }
    lifecycles: [ biz.lifecycles.x ]
`)
	writeFixture(t, root, "contracts/data/entities/x.yaml", `id: data.entities.x
fields:
  - id: Status
    type: data.enums.x.enums.State
`)

	target, err := resolveTarget(root, "biz.services")
	if err != nil {
		t.Fatal(err)
	}
	a, err := computeAnchors(root, target)
	if err != nil {
		t.Fatal(err)
	}
	flowStep := "view.flows.x.operations.op.steps.s"
	httpOp := "biz.protocols.http.x.paths.admin.v1.x.get"
	if got := a.HTTPOperationUsedBy[httpOp]; len(got) != 1 || got[0] != flowStep {
		t.Fatalf("HTTP used_by = %v", got)
	}
	if got := a.MountFlows["contracts/biz/protocols/http/x.yaml"]; len(got) != 1 || got[0] != flowStep {
		t.Fatalf("mount.flows = %v", got)
	}
	if got := a.ServiceRuleUsedBy["biz.services.x.rules.r1"]; len(got) != 1 || got[0] != "biz.services.x.services.svc.steps.s" {
		t.Fatalf("service rule used_by = %v", got)
	}
	if got := a.LifecycleStates["contracts/biz/lifecycles/x.yaml"]; len(got) != 2 || got[0] != "Pending" || got[1] != "Active" {
		t.Fatalf("lifecycle states = %v", got)
	}
	subjects := a.LifecycleSubjects["contracts/biz/lifecycles/x.yaml"]
	if len(subjects) != 1 || subjects[0].ID != "x_status" || subjects[0].Field != "Status" {
		t.Fatalf("lifecycle subjects = %+v", subjects)
	}
	if _, err := a.Write(root); err != nil {
		t.Fatal(err)
	}
	if drift, err := a.Check(root); err != nil {
		t.Fatal(err)
	} else if len(drift) != 0 {
		t.Fatalf("drift after write: %v", drift)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/biz/protocols/http/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	httpText := string(b)
	for _, want := range []string{
		"  flows:\n    - " + flowStep,
		"          used_by:\n            - " + flowStep,
	} {
		if !strings.Contains(httpText, want) {
			t.Fatalf("http contract missing %q:\n%s", want, httpText)
		}
	}
	lc, err := os.ReadFile(filepath.Join(root, "contracts/biz/lifecycles/x.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lc), "  values: [ Pending, Active ]") || !strings.Contains(string(lc), "  - { id: x_status, entity: data.entities.x, field: Status }") {
		t.Fatalf("lifecycle generated fields missing:\n%s", lc)
	}
}
