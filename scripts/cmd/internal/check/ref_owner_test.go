package check

import (
	"strings"
	"testing"
)

func TestReferenceOwnerConstraints(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/protocols/http/account.yaml", `id: cap.protocols.http.account
summary: "x"
owner_module: platform.registry.modules.account
schema_version: 1
stability: draft
do_not: []
paths: {}
`)
	writeCapFile(t, root, "contracts/capabilities/services/account.yaml", `id: cap.services.account
summary: "x"
owner_module: platform.registry.modules.account
description: "错误引用 platform.errors.common.errors.DICTIONARY_INVALID；文案引用 platform.i18n.common.strings.dictionary；允许 base/system platform.errors.base.errors.COMMON_BAD_REQUEST platform.errors.system.errors.INFRA_DB_UNAVAILABLE platform.i18n.base.strings.ok platform.i18n.system.strings.x"
schema_version: 1
stability: draft
do_not: []
`)
	writeCapFile(t, root, "contracts/features/flows/account.yaml", `id: feature.flows.account
summary: "x"
schema_version: 1
stability: draft
do_not: []
info:
  protocols:
    - cap.protocols.http.account.paths.admin.v1.account.get
operations:
  - id: op
    steps:
      - id: call
        errors:
          - platform.errors.common.errors.DICTIONARY_INVALID
          - platform.errors.account.errors.ACCOUNT_X
          - platform.errors.base.errors.COMMON_BAD_REQUEST
`)
	writeCapFile(t, root, "contracts/features/pages/account.yaml", `id: feature.pages.account
summary: "x"
schema_version: 1
stability: draft
do_not: []
actions:
  op:
    steps:
      - { id: call, operation: feature.flows.account.operations.op, errors: [ platform.i18n.common.strings.dictionary ] }
`)
	writeCapFile(t, root, "contracts/data/queries/account.yaml", `id: data.queries.account
summary: "x"
owner_module: platform.registry.modules.account
description: "platform.errors.common.errors.DICTIONARY_INVALID"
schema_version: 1
stability: draft
do_not: []
`)
	writeCapFile(t, root, "contracts/platform/errors/account.yaml", `id: platform.errors.account
summary: "x"
owner_module: platform.registry.modules.account
schema_version: 1
stability: draft
do_not:
  - "platform.errors.common.errors.DICTIONARY_INVALID"
errors: []
`)
	c := &Checker{root: root}
	c.checkReferenceOwners()
	mustContainRule(t, c.errs, "error-ref-owner")
	mustContainRule(t, c.errs, "i18n-ref-owner")
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[error-ref-owner] contracts/capabilities/services/account.yaml (cap.services.account): error reference platform.errors.common.errors.DICTIONARY_INVALID",
		"[i18n-ref-owner] contracts/capabilities/services/account.yaml (cap.services.account): i18n reference platform.i18n.common.strings.dictionary",
		"[error-ref-owner] contracts/features/flows/account.yaml (feature.flows.account): error reference platform.errors.common.errors.DICTIONARY_INVALID",
		"[i18n-ref-owner] contracts/features/pages/account.yaml (feature.pages.account): i18n reference platform.i18n.common.strings.dictionary",
		"[error-ref-owner] contracts/platform/errors/account.yaml (platform.errors.account): error reference platform.errors.common.errors.DICTIONARY_INVALID",
		"[error-ref-owner] contracts/data/queries/account.yaml (data.queries.account): error reference platform.errors.common.errors.DICTIONARY_INVALID",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	for _, disallowed := range []string{
		"COMMON_BAD_REQUEST",
		"INFRA_DB_UNAVAILABLE",
		"platform.i18n.base.strings.ok",
		"platform.i18n.system.strings.x",
		"platform.errors.account.errors.ACCOUNT_X",
	} {
		if strings.Contains(got, disallowed) {
			t.Fatalf("allowed reference %s reported: %v", disallowed, c.errs)
		}
	}
}
