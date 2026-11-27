package check

import (
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestCheckFeaturePages(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "cap.services")
	copyMeta(t, root, "cap.lifecycles")
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
states:
  values: [active, deleted]
  initial: active
  final: [deleted]
create:
  requires: [ ]
  implemented_by: [cap.services.x.create.step]
destroy:
  requires: [ ]
  implemented_by: [cap.services.x.delete.step]
transitions:
  - { name: activate, description: "a", from: [active], to: deleted, requires: [ ], implemented_by: [cap.services.x.create.step] }
`)
	writeCapFile(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - name: create
    params:
      - { name: ctx, type: context.Context }
      - { name: status, type: _types.basics.string }
  - name: delete
`)
	writeCapFile(t, root, "contracts/features/routes.yaml", `id: feature.routes
routes:
  - { id: feature.routes.x, page: feature.pages.x }
`)
	writeCapFile(t, root, "contracts/index.yaml", `schema_version: 1
entries:
  - { id: feature.routes, path: features/routes.yaml }
`)
	writeCapFile(t, root, "contracts/platform/security/permissions.yaml", `id: platform.security.permissions
permissions:
  - { code: account_read }
`)
	valid := `id: feature.pages.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
page: x
route: feature.routes.x
data:
  detail:
    capability: cap.services.x.create
    operation: cap.protocols.http.x.get
    params:
      status: { from: query.status, enum: cap.lifecycles.x.states.values }
view_states:
  loading: { when: "true" }
  empty: { when: "false" }
  error: { when: "false" }
  forbidden: { when: "false" }
actions:
  delete:
    calls:
      - capability: cap.services.x.delete
        operation: cap.protocols.http.x.delete
    permission: platform.security.permissions.account_read
    available_when: { transition: cap.lifecycles.x.destroy, state_not: [deleted] }
fields:
  - name: status
    widget: string
    minLength: 1
    maxLength: 10
pagination:
  style: "offset"
  param: "offset"
  limit_default: 20
  limit_max: 100
layout:
  - { id: detail_fields, region: body, kind: detail, fields: [ status ], data: detail }
  - { id: delete_btn, region: footer, kind: button, action: delete }
  - { id: pager, region: footer, kind: pagination, data: detail }
`
	check := func(body string) string {
		writeCapFile(t, root, "contracts/features/pages/x.yaml", body)
		c := &Checker{root: root, httpOps: map[string]httpOpInfo{
			"cap.protocols.http.x.get": {
				Path: "/x", Method: "get", Service: "cap.services.x.create",
				Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
			},
			"cap.protocols.http.x.delete": {
				Path: "/x", Method: "delete", Service: "cap.services.x.delete",
				Statuses: map[int]bool{204: true}, UsedBy: []string{"feature.pages.x"},
			},
		}}
		c.checkFeaturePages()
		return strings.Join(c.errs, "\n")
	}
	if got := check(valid); got != "" {
		t.Fatalf("valid page reported: %s", got)
	}
	cases := []struct {
		name string
		body string
		want string
		rule string
	}{
		{"unknown transition", strings.Replace(valid, "cap.lifecycles.x.destroy", "cap.lifecycles.x.missing", 1), "unknown lifecycle action", "page-refs"},
		{"unknown state", strings.Replace(valid, "state_not: [deleted]", "state_not: [missing]", 1), "unknown state missing", "page-refs"},
		{"unknown capability", strings.Replace(valid, "capability: cap.services.x.create", "capability: cap.services.x.missing", 1), "unknown capability", "page-refs"},
		{"unknown permission", strings.Replace(valid, "platform.security.permissions.account_read", "platform.security.permissions.missing", 1), "unknown permission", "page-refs"},
		{"unknown enum reference", strings.Replace(valid, "enum: cap.lifecycles.x.states.values", "enum: garbage", 1), "must be a data.enums.* or cap.lifecycles.* reference", "page-refs"},
		{"unknown route", strings.Replace(valid, "route: feature.routes.x", "route: feature.routes.missing", 1), "unknown route", "page-refs"},
		{"missing forbidden state", strings.Replace(valid, "  forbidden: { when: \"false\" }\n", "", 1), "view_states missing forbidden", "page-structure"},
		{"page mismatch", strings.Replace(valid, "page: x", "page: y", 1), `page "y" must be "x"`, "page-structure"},
		{"id mismatch", strings.Replace(valid, "id: feature.pages.x", "id: feature.pages.y", 1), `id "feature.pages.y" must be "feature.pages.x"`, "page-structure"},
		{"top-level order", strings.Replace(valid, "id: feature.pages.x\nsummary: \"x\"", "summary: \"x\"\nid: feature.pages.x", 1), "must come before", "schema.field-order"},
		{"limits", strings.Replace(strings.Replace(valid, "limit_default: 20", "limit_default: 200", 1), "minLength: 1", "minLength: 20", 1), "must be <=", "page-limits"},
		{"unbound action", strings.Replace(valid, "  - { id: delete_btn, region: footer, kind: button, action: delete }\n", "", 1), "action delete must be bound", "page-layout"},
		{"unplaced field", strings.Replace(valid, "fields: [ status ]", "fields: [ ]", 1), "field status is not placed", "page-layout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := check(tc.body)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("want %q, got %q", tc.want, got)
			}
			if !strings.Contains(got, "["+tc.rule+"]") {
				t.Fatalf("want rule [%s], got %q", tc.rule, got)
			}
		})
	}
}

func TestPageAnalyticsRefs(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "feature.pages")
	writeCapFile(t, root, "contracts/platform/analytics/events.yaml", `events:
  - { name: page.x_viewed, description: "x", trigger: mount, properties: [] }
`)
	writeCapFile(t, root, "contracts/features/pages/x.yaml", `id: feature.pages.x
summary: "x"
schema_version: 1
stability: draft
do_not: []
page: x
route: null
view_states:
  loading: { when: "true" }
  empty: { when: "false" }
  error: { when: "false" }
  forbidden: { when: "false" }
analytics:
  page_view: page.missing_viewed
  actions:
    create: page.x_viewed
    delete: page.missing_clicked
`)
	c := &Checker{root: root}
	c.checkFeaturePages()
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"unknown analytics event page.missing_viewed",
		"actions.delete references unknown event page.missing_clicked",
		"[page-refs]",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "page.x_viewed") && strings.Contains(got, "unknown analytics event page.x_viewed") {
		t.Fatalf("declared event reported as unknown: %v", c.errs)
	}
}

func TestPageTypeCompatibleIntegerWidth(t *testing.T) {
	c := &Checker{
		pageTypeFamilies: map[string]string{"page_limit": "integer", "id": "integer"},
		valueTypes: ValueTypes{CustomTypes: map[string]contractspec.CustomValueType{
			"id":         {Type: "_types.basics.integer.64"},
			"page_limit": {Type: "_types.basics.integer.32"},
		}},
	}
	if c.pageTypeCompatible("_types.basics.integer.32", "_types.basics.id") {
		t.Fatal("integer.32 must not bind to id (integer.64)")
	}
	if !c.pageTypeCompatible("_types.basics.integer.64", "_types.basics.id") {
		t.Fatal("integer.64 must bind to id")
	}
	if !c.pageTypeCompatible("_types.basics.page_limit", "_types.basics.integer.32") {
		t.Fatal("page_limit (integer.32) must bind to integer.32")
	}
	if c.pageTypeCompatible("_types.basics.page_limit", "_types.basics.id") {
		t.Fatal("page_limit (integer.32) must not bind to id (integer.64)")
	}
}

func TestPageProtocolRules(t *testing.T) {
	c := &Checker{httpOps: map[string]httpOpInfo{
		"cap.protocols.http.x.get": {
			Path: "/x", Method: "get", Service: "cap.services.x.get",
			Statuses: map[int]bool{200: true}, UsedBy: []string{"feature.pages.x"},
		},
	}}
	pi := &pageInfo{ID: "feature.pages.x", Data: map[string]pageDataInfo{}, Actions: map[string]pageActionInfo{}}
	c.checkPageProtocol("pages/x.yaml", pi)
	mustContainRule(t, c.errs, "page-protocol")
}
