package check

import (
	"strings"
	"testing"
)

func TestReferenceOwnerConstraints(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/biz/protocols/http/account.yaml", `id: biz.protocols.http.account
summary: "x"
owner_module: plug.registry.modules.account
schema_version: 1
stability: draft
do_not: []
paths: {}
`)
	writeFixtureFile(t, root, "contracts/biz/services/account.yaml", `id: biz.services.account
summary: "x"
owner_module: plug.registry.modules.account
description: "错误引用 plug.errors.common.errors.DictionaryInvalid；文案引用 plug.i18n.common.strings.Dictionary；允许 base/system plug.errors.base.errors.CommonBadRequest plug.errors.system.errors.InfraDbUnavailable plug.i18n.base.strings.Ok plug.i18n.system.strings.X"
schema_version: 1
stability: draft
do_not: []
`)
	writeFixtureFile(t, root, "contracts/view/flows/account.yaml", `id: view.flows.account
summary: "x"
schema_version: 1
stability: draft
do_not: []
info:
  protocols:
    - biz.protocols.http.account.paths.admin.v1.account.get
operations:
  - id: op
    steps:
      - id: call
        errors:
          - plug.errors.common.errors.DictionaryInvalid
          - plug.errors.account.errors.AccountX
          - plug.errors.base.errors.CommonBadRequest
`)
	writeFixtureFile(t, root, "contracts/view/pages/account.yaml", `id: view.pages.account
summary: "x"
schema_version: 1
stability: draft
do_not: []
actions:
  op:
    steps:
      - { id: call, operation: view.flows.account.operations.op, errors: [ plug.i18n.common.strings.Dictionary ] }
`)
	writeFixtureFile(t, root, "contracts/data/queries/account.yaml", `id: data.queries.account
summary: "x"
owner_module: plug.registry.modules.account
description: "plug.errors.common.errors.DictionaryInvalid"
schema_version: 1
stability: draft
do_not: []
`)
	writeFixtureFile(t, root, "contracts/plug/errors/account.yaml", `id: plug.errors.account
summary: "x"
owner_module: plug.registry.modules.account
schema_version: 1
stability: draft
do_not:
  - "plug.errors.common.errors.DictionaryInvalid"
errors: []
`)
	c := &Checker{root: root}
	c.checkReferenceOwners()
	mustContainRule(t, c.errs, "error-ref-owner")
	mustContainRule(t, c.errs, "i18n-ref-owner")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[error-ref-owner] contracts/biz/services/account.yaml (biz.services.account): error reference plug.errors.common.errors.DictionaryInvalid",
		"[i18n-ref-owner] contracts/biz/services/account.yaml (biz.services.account): i18n reference plug.i18n.common.strings.Dictionary",
		"[error-ref-owner] contracts/view/flows/account.yaml (view.flows.account): error reference plug.errors.common.errors.DictionaryInvalid",
		"[i18n-ref-owner] contracts/view/pages/account.yaml (view.pages.account): i18n reference plug.i18n.common.strings.Dictionary",
		"[error-ref-owner] contracts/plug/errors/account.yaml (plug.errors.account): error reference plug.errors.common.errors.DictionaryInvalid",
		"[error-ref-owner] contracts/data/queries/account.yaml (data.queries.account): error reference plug.errors.common.errors.DictionaryInvalid",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	for _, disallowed := range []string{
		"CommonBadRequest",
		"InfraDbUnavailable",
		"plug.i18n.base.strings.Ok",
		"plug.i18n.system.strings.X",
		"plug.errors.account.errors.AccountX",
	} {
		if strings.Contains(got, disallowed) {
			t.Fatalf("allowed reference %s reported: %v", disallowed, c.errs)
		}
	}
}
