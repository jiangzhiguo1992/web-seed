package graph

import "testing"

func TestLoadStepClosureIncludesExternalProtocolErrors(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"contracts/_meta/data.queries.yaml":           "id: meta.data.queries\ntargets: { dir: contracts/data/queries, glob: '*.yaml', id: 'data.queries.<file>' }\n",
		"contracts/_meta/data.entities.yaml":          "id: meta.data.entities\ntargets: { dir: contracts/data/entities, glob: '*.yaml', id: 'data.entities.<file>' }\n",
		"contracts/_meta/biz.lifecycles.yaml":         "id: meta.biz.lifecycles\ntargets: { dir: contracts/biz/lifecycles, glob: '*.yaml', id: 'biz.lifecycles.<file>' }\n",
		"contracts/_meta/data.tables.yaml":            "id: meta.data.tables\ntargets: { dir: contracts/data/tables, glob: '*.yaml', id: 'data.tables.<file>' }\n",
		"contracts/_meta/biz.protocols.external.yaml": "id: meta.biz.protocols.external\ntargets: { dir: contracts/biz/protocols/external, glob: '*.yaml', id: 'biz.protocols.external.<file>' }\n",
		"contracts/_meta/biz.services.yaml":           "id: meta.biz.services\ntargets: { dir: contracts/biz/services, glob: '*.yaml', id: 'biz.services.<file>' }\n",
		"contracts/biz/protocols/external/x.yaml":     "id: biz.protocols.external.x\noperations:\n  - id: op\n    errors:\n      - { code: E1, plug_error: plug.errors.base.errors.PROTOCOL_SYNC }\n",
		"contracts/biz/services/x.yaml": `id: biz.services.x
services:
  - id: s
    steps:
      - { id: call, kind: protocol, protocol: biz.protocols.external.x.operations.op, rules: [], errors: [] }
`,
	} {
		writeFixture(t, root, rel, body)
	}
	target := scanTarget{dir: "contracts/biz/services", glob: "*.yaml"}
	model, err := loadStepClosure(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if model == nil {
		t.Fatal("loadStepClosure returned nil")
	}
	if !model.ExpectedErrors("biz.services.x.services.s", "call")["plug.errors.base.errors.PROTOCOL_SYNC"]["biz.protocols.external.x.operations.op"] {
		t.Fatal("external protocol error missing from step closure")
	}
}
