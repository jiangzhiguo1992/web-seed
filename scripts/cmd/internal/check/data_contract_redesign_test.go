package check

import (
	"strings"
	"testing"
)

func TestEntityEnumFieldRequiresLifecycle(t *testing.T) {
	c := &Checker{
		enumLifecycles: map[string]map[string]bool{
			"data.enums.x.enums.state": {},
		},
	}
	e := &entityInfo{Rel: "data.entities.x", Tables: []string{"data.tables.x"}}
	f := entityFieldInfo{
		Name: "Status", Type: "data.enums.x.enums.state", HasType: true,
		SourceExpr: "x", HasSource: true,
	}
	c.checkScalarField(e, f, "data.entities.x: fields.Status", map[string]string{})
	mustContainRule(t, c.errs, "enum-entity-field-lifecycle")

	c.errs = nil
	c.enumLifecycles["data.enums.x.enums.state"]["cap.lifecycles.x"] = true
	c.checkScalarField(e, f, "data.entities.x: fields.Status", map[string]string{})
	if len(c.errs) != 0 {
		t.Fatalf("lifecycle-backed enum reported: %v", c.errs)
	}
}

func TestLifecycleRelatedEnumsFeedEnumLifecycles(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/capabilities/lifecycles/x.yaml", `id: cap.lifecycles.x
enum: data.enums.x.enums.state
related_enums: [ data.enums.x.enums.kind ]
`)
	c := &Checker{root: root}
	usages := c.enumUsages()
	for _, enumID := range []string{"data.enums.x.enums.state", "data.enums.x.enums.kind"} {
		if !usages[enumID].lifecycles["cap.lifecycles.x"] {
			t.Fatalf("enum %s missing related lifecycle: %v", enumID, usages[enumID].lifecycles)
		}
	}
}

func TestQueryConstraintCoverage(t *testing.T) {
	constraintID := "data.tables.x.constraints.ck_x_status"
	c := &Checker{constraintColumns: map[string]map[string]bool{
		constraintID: {"status": true},
	}}
	q := &queryInfo{
		ID: "data.queries.x.queries.write", File: "x.yaml",
		TableRefs: []queryTableRef{{
			Table: "data.tables.x", Kind: "update", Columns: []string{"status"},
		}},
	}
	c.checkQueryConstraintCoverage(q)
	mustContainRule(t, c.errs, "query-constraint-coverage")

	c.errs = nil
	q.Constraints = []string{constraintID}
	c.checkQueryConstraintCoverage(q)
	if len(c.errs) != 0 {
		t.Fatalf("covered constraint reported: %v", c.errs)
	}

	readOnly := &queryInfo{
		ID: "data.queries.x.queries.read", File: "x.yaml",
		TableRefs: []queryTableRef{{
			Table: "data.tables.x", Kind: "read", Columns: []string{"status"},
		}},
	}
	c.errs = nil
	c.checkQueryConstraintCoverage(readOnly)
	if len(c.errs) != 0 {
		t.Fatalf("read query must not require write constraints: %v", c.errs)
	}
}

func TestQueryCacheCoverageForReadQueries(t *testing.T) {
	const cacheRef = "data.storage.caches.redis.x"
	caches := map[string]storageCacheEntry{
		cacheRef: {ref: cacheRef, table: "data.tables.x", key: []string{"data.tables.x.columns.code"}},
	}
	q := &queryInfo{
		ID: "data.queries.x.queries.read", File: "x.yaml",
		Targets:   []string{"data.tables.x"},
		TableRefs: []queryTableRef{{Table: "data.tables.x", Kind: "read"}},
	}
	c := newQueryStorageChecker(q, caches, nil)
	c.checkQueryStorageRefs()
	mustContainRule(t, c.errs, "query-cache-coverage")
	if !strings.Contains(strings.Join(c.errs, "\n"), "must list cache "+cacheRef) {
		t.Fatalf("missing cache %s not reported: %v", cacheRef, c.errs)
	}

	q.Caches = []string{cacheRef}
	q.IndexRef = []queryIndexRef{{Index: "data.tables.x.indexes.uq_x_code", Columns: []string{"code"}}}
	c = newQueryStorageChecker(q, caches, nil)
	c.checkQueryStorageRefs()
	if len(c.errs) != 0 {
		t.Fatalf("covered cache read reported: %v", c.errs)
	}
}

func TestQueryArchiveReadCoverage(t *testing.T) {
	const archiveRef = "data.storage.tables.postgres.webseed.x_archive"
	archives := map[string]storageArchiveEntry{
		archiveRef: {ref: archiveRef, source: "data.tables.x", promotable: false, ageBy: "created_at"},
	}
	q := &queryInfo{
		ID: "data.queries.x.queries.read", File: "x.yaml",
		Targets:   []string{"data.tables.x"},
		TableRefs: []queryTableRef{{Table: "data.tables.x", Kind: "read"}},
	}
	c := newQueryStorageChecker(q, nil, archives)
	c.checkQueryStorageRefs()
	mustContainRule(t, c.errs, "query-archive-read-coverage")

	q.Archive = []queryArchiveRef{{Archive: archiveRef, Promotable: false, HasPromotable: true}}
	c = newQueryStorageChecker(q, nil, archives)
	c.checkQueryStorageRefs()
	if len(c.errs) != 0 {
		t.Fatalf("covered archive read reported: %v", c.errs)
	}
}

func TestConstraintColumnsMustExist(t *testing.T) {
	root := t.TempDir()
	writeTableFixture(t, root, "_base.yaml", `id: data.tables.base
summary: "base"
stability: stable
columns:
  - { id: id, type: _types.basics.integer.64, nullable: false, source: true }
  - { id: status, type: _types.basics.integer.32, nullable: false, source: true }
`)
	writeTableFixture(t, root, "x.yaml", `id: data.tables.x
summary: "x"
owner_module: platform.registry.modules.x
schema_version: 1
stability: draft
do_not: [ ]
table:
  name: x
  extends: [ data.tables.base ]
columns: [ ]
constraints:
  - id: ck_x_status
    description: "status"
    columns: [ missing_column ]
    on_violation: platform.errors.x.errors.X
    used_by: [ ]
indexes: [ ]
`)
	c := &Checker{root: root}
	c.checkTables(&Schema{Targets: testTargets()})
	mustContainRule(t, c.errs, "constraint-columns")
}
