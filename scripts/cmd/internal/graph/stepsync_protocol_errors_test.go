package graph

import "testing"

func TestLoadStepClosureIncludesExternalProtocolErrors(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"contracts/_meta/data.queries.yaml":                "id: meta.data.queries\ntargets: { dir: contracts/data/queries, glob: '*.yaml', id: 'data.queries.<file>' }\n",
		"contracts/_meta/data.entities.yaml":               "id: meta.data.entities\ntargets: { dir: contracts/data/entities, glob: '*.yaml', id: 'data.entities.<file>' }\n",
		"contracts/_meta/cap.lifecycles.yaml":              "id: meta.cap.lifecycles\ntargets: { dir: contracts/capabilities/lifecycles, glob: '*.yaml', id: 'cap.lifecycles.<file>' }\n",
		"contracts/_meta/data.tables.yaml":                 "id: meta.data.tables\ntargets: { dir: contracts/data/tables, glob: '*.yaml', id: 'data.tables.<file>' }\n",
		"contracts/_meta/cap.protocols.external.yaml":      "id: meta.cap.protocols.external\ntargets: { dir: contracts/capabilities/protocols/external, glob: '*.yaml', id: 'cap.protocols.external.<file>' }\n",
		"contracts/_meta/cap.services.yaml":                "id: meta.cap.services\ntargets: { dir: contracts/capabilities/services, glob: '*.yaml', id: 'cap.services.<file>' }\n",
		"contracts/capabilities/protocols/external/x.yaml": "id: cap.protocols.external.x\noperations:\n  - id: op\n    errors:\n      - { code: E1, platform_error: platform.errors.base.errors.PROTOCOL_SYNC }\n",
		"contracts/capabilities/services/x.yaml": `id: cap.services.x
services:
  - id: s
    steps:
      - { id: call, kind: protocol, protocol: cap.protocols.external.x.operations.op, rules: [], errors: [] }
`,
	} {
		writeFixture(t, root, rel, body)
	}
	target := scanTarget{dir: "contracts/capabilities/services", glob: "*.yaml"}
	model, err := loadStepClosure(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if model == nil {
		t.Fatal("loadStepClosure returned nil")
	}
	if !model.ExpectedErrors("cap.services.x.services.s", "call")["platform.errors.base.errors.PROTOCOL_SYNC"]["cap.protocols.external.x.operations.op"] {
		t.Fatal("external protocol error missing from step closure")
	}
}
