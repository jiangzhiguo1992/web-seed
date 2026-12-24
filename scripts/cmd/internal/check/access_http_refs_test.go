package check

import (
	"strings"
	"testing"
)

func TestHTTPAppIncludedRule(t *testing.T) {
	root := t.TempDir()
	schema := copyMeta(t, root, "biz.protocols.http")
	writeFixtureFile(t, root, "contracts/project.yaml", `id: project
schema_version: 1
apps:
  admin:
    kind: api
    client: admin
    generated: { spec: openapi/admin.yaml }
    includes: []
`)
	writeFixtureFile(t, root, "contracts/biz/protocols/http/x.yaml", `id: biz.protocols.http.x
summary: "x"
owner_module: plug.registry.modules.x
schema_version: 1
stability: draft
do_not:
  - "x 只用于骨架校验"
mount:
  path: /x
  audience: [ admin ]
paths:
  /admin: {}
`)
	c := &Checker{root: root, strictHTTP: true}
	c.checkHTTPBindings(schema, nil, nil, nil)
	if !strings.Contains(strings.Join(c.errs, "\n"), "[http-app-included]") {
		t.Fatalf("orphan http file not reported: %v", c.errs)
	}
}
