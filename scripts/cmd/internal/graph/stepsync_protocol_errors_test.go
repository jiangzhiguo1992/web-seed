package graph

import "testing"

func TestLoadStepClosureIncludesQueueCronAndExternalErrors(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"contracts/_meta/data.queries.yaml":                "id: meta.data.queries\ntargets: { dir: contracts/data/queries, glob: '*.yaml', id: 'data.queries.<file>' }\n",
		"contracts/_meta/data.entities.yaml":               "id: meta.data.entities\ntargets: { dir: contracts/data/entities, glob: '*.yaml', id: 'data.entities.<file>' }\n",
		"contracts/_meta/cap.lifecycles.yaml":              "id: meta.cap.lifecycles\ntargets: { dir: contracts/capabilities/lifecycles, glob: '*.yaml', id: 'cap.lifecycles.<file>' }\n",
		"contracts/_meta/data.tables.yaml":                 "id: meta.data.tables\ntargets: { dir: contracts/data/tables, glob: '*.yaml', id: 'data.tables.<file>' }\n",
		"contracts/_meta/cap.queues.yaml":                  "id: meta.cap.queues\ntargets: { dir: contracts/capabilities, glob: queues.yaml, id: cap.queues }\n",
		"contracts/_meta/cap.crons.yaml":                   "id: meta.cap.crons\ntargets: { dir: contracts/capabilities, glob: crons.yaml, id: cap.crons }\n",
		"contracts/_meta/cap.protocols.external.yaml":      "id: meta.cap.protocols.external\ntargets: { dir: contracts/capabilities/protocols/external, glob: '*.yaml', id: 'cap.protocols.external.<file>' }\n",
		"contracts/_meta/cap.services.yaml":                "id: meta.cap.services\ntargets: { dir: contracts/capabilities/services, glob: '*.yaml', id: 'cap.services.<file>' }\n",
		"contracts/capabilities/queues.yaml":               "id: cap.queues\nqueues:\n  - id: q\n    sync_errors: [ platform.errors.base.errors.QUEUE_SYNC ]\n",
		"contracts/capabilities/crons.yaml":                "id: cap.crons\ncrons:\n  - id: c\n    sync_errors: [ platform.errors.base.errors.CRON_SYNC ]\n",
		"contracts/capabilities/protocols/external/x.yaml": "id: cap.protocols.external.x\noperations:\n  - id: op\n    errors:\n      - { code: E1, platform_error: platform.errors.base.errors.PROTOCOL_SYNC }\n",
		"contracts/capabilities/services/x.yaml": `id: cap.services.x
services:
  - id: s
    steps:
      - { id: emit, kind: queue, queue: cap.queues.queues.q, rules: [], errors: [] }
      - { id: start, kind: cron_start, cron: cap.crons.crons.c, rules: [], errors: [] }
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
	for _, tc := range []struct{ step, code, source string }{
		{"emit", "platform.errors.base.errors.QUEUE_SYNC", "cap.queues.queues.q"},
		{"start", "platform.errors.base.errors.CRON_SYNC", "cap.crons.crons.c"},
		{"call", "platform.errors.base.errors.PROTOCOL_SYNC", "cap.protocols.external.x.operations.op"},
	} {
		if !model.ExpectedErrors("cap.services.x.services.s", tc.step)[tc.code][tc.source] {
			t.Fatalf("step %s missing %s from %s", tc.step, tc.code, tc.source)
		}
	}
}
