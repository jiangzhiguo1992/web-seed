package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func writeFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, p, body)
}

// writeTestFile 写入已有路径的测试数据；临时目录与文件创建由调用方负责。
func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// writeTargets 为 graph.Compute 提供 _meta targets，避免测试依赖生产回退。
func writeTargets(t *testing.T, root, tableDir, entityDir, queryDir string) {
	t.Helper()
	writeFixture(t, root, "contracts/_meta/data.tables.yaml", fmt.Sprintf("id: meta.data.tables\ntargets:\n  dir: %q\n  glob: \"*.yaml\"\n  id: \"data.tables.<file>\"\n", tableDir))
	writeFixture(t, root, "contracts/_meta/data.entities.yaml", fmt.Sprintf("id: meta.data.entities\ntargets:\n  dir: %q\n  glob: \"*.yaml\"\n  id: \"data.entities.<file>\"\n", entityDir))
	writeFixture(t, root, "contracts/_meta/data.queries.yaml", fmt.Sprintf("id: meta.data.queries\ntargets:\n  dir: %q\n  glob: \"*.yaml\"\n  id: \"data.queries.<file>\"\n", queryDir))
	serviceDir := "contracts/capabilities/services"
	writeFixture(t, root, "contracts/_meta/cap.services.yaml", fmt.Sprintf("id: meta.cap.services\ntargets:\n  dir: %q\n  glob: \"*.yaml\"\n  id: \"cap.services.<file>\"\n", serviceDir))
	pageDir := "contracts/features/pages"
	writeFixture(t, root, "contracts/_meta/feature.pages.yaml", fmt.Sprintf("id: meta.feature.pages\ntargets:\n  dir: %q\n  glob: \"*.yaml\"\n  id: \"feature.pages.<file>\"\n", pageDir))
	writeFixture(t, root, "contracts/features/routes.yaml", "id: feature.routes\nroutes: []\n")
	ensureDirs(t, root, serviceDir, pageDir)
}

func ensureDirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func fixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeTargets(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	writeFixture(t, root, "contracts/data/tables/a.yaml", `# table a
id: data.tables.a
summary: "a"
table:
  comment: "a"
  extends: [ data.tables.base ]
  entities: [ data.entities.e1 ]
  queries: []
columns:
  - { id: id, type: integer, primary_key: true }
  - { id: code, type: _types.basics.string }
constraints:
  - id: ck_a_code
    description: "code 非空"
    on_violation: platform.errors.COMMON_INTERNAL
    used_by: []
indexes:
  - id: uq_a_code
    columns: [ code ]
    unique: true
    comment: "code unique"
    used_by: []
`)
	writeFixture(t, root, "contracts/data/tables/b.yaml", `# table b
id: data.tables.b
summary: "b"
table:
  comment: "b"
  extends: [ data.tables.base ]
  entities: []
  queries: []
columns:
  - { id: id, type: integer, primary_key: true }
  - { id: account_id, type: integer, references: { column: data.tables.a.columns.id, on_delete: cascade } }
`)
	writeFixture(t, root, "contracts/data/entities/e1.yaml", `# entity e1
id: data.entities.e1
model:
  name: e1
  extends: [ data.entities.base ]
  tables: [ data.tables.a ]
  queries: []
  included_by: []
fields:
  - { id: E2, type: data.entities.e2, source: { join: { from: [ data.tables.a.columns.id ], to: [ data.tables.b.columns.id ] } }, description: "e2" }
validation:
  - id: v
    description: "id 大于 0"
    on_violation: platform.errors.COMMON_INTERNAL
    used_by: []
`)
	writeFixture(t, root, "contracts/data/entities/e2.yaml", `# entity e2
id: data.entities.e2
model:
  name: e2
  extends: [ data.entities.base ]
  tables: [ data.tables.b ]
  included_by: []
  queries: []
`)
	writeFixture(t, root, "contracts/data/queries/q.yaml", `id: data.queries.q
crud:
  tables:
    - table: data.tables.a
      archives: [ ]
      caches: [ ]
    - table: data.tables.b
      archives: [ ]
      caches: [ ]
queries:
  - id: get_a
    returns:
      - { id: e1, kind: entity, type: data.entities.e1 }
    tables:
      - { table: data.tables.a, kind: read, columns: [ code ] }
    constraints: [ data.tables.a.constraints.ck_a_code ]
    index_ref:
      - { index: data.tables.a.indexes.uq_a_code, columns: [ code ] }
    used_by: []
  - id: get_b
    returns:
      - { id: exists, kind: scalar, type: boolean }
    tables:
      - { table: data.tables.b, kind: read, columns: [ account_id ] }
    used_by: []
`)
	writeFixture(t, root, "contracts/capabilities/services/x.yaml", `id: cap.services.x
services:
  - id: get
    steps:
      - id: load
        kind: query
        query: { ref: data.queries.q.queries.get_a, tx: none }
        validations: [ data.entities.e1.validation.v ]
`)
	return root
}

func TestCompute(t *testing.T) {
	root := fixtureRoot(t)
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := snap.Tables["data.tables.a"].Queries; len(got) != 1 || got[0] != "data.queries.q.queries.get_a" {
		t.Fatalf("table a queries = %v", got)
	}
	if got := snap.Tables["data.tables.a"].ReferencedBy; len(got) != 1 || got[0] != "data.tables.b.columns.account_id" {
		t.Fatalf("table a referenced_by = %v", got)
	}
	if got := snap.Tables["data.tables.a"].Entities; len(got) != 1 || got[0] != "data.entities.e1" {
		t.Fatalf("table a entities = %v", got)
	}
	if got := snap.Tables["data.tables.b"].Entities; len(got) != 1 || got[0] != "data.entities.e2" {
		t.Fatalf("table b entities = %v", got)
	}
	if got := snap.Constraints["data.tables.a.constraints.ck_a_code"]; len(got) != 1 || got[0] != "data.queries.q.queries.get_a" {
		t.Fatalf("constraint used_by = %v", got)
	}
	if got := snap.Tables["data.tables.a"].Indexes["uq_a_code"]; len(got) != 1 || got[0] != "data.queries.q.queries.get_a" {
		t.Fatalf("index used_by = %v", got)
	}
	if got := snap.Validations["data.entities.e1.validation.v"]; len(got) != 1 || got[0] != "cap.services.x.services.get.steps.load" {
		t.Fatalf("validation used_by = %v", got)
	}
	if got := snap.Tables["data.tables.b"].References; len(got) != 1 || got[0] != "data.tables.a.columns.id" {
		t.Fatalf("table b references = %v", got)
	}
	if got := snap.Entities["data.entities.e1"].Queries; len(got) != 1 || got[0] != "data.queries.q.queries.get_a" {
		t.Fatalf("entity e1 queries = %v", got)
	}
	if got := snap.Entities["data.entities.e1"].Includes; len(got) != 1 || got[0].Entity != "data.entities.e2" || got[0].Cardinality != "one_to_one" {
		t.Fatalf("entity e1 includes = %v", got)
	}
	if got := snap.Entities["data.entities.e2"].IncludedBy; len(got) != 1 || got[0].Entity != "data.entities.e1" || got[0].Cardinality != "one_to_one" {
		t.Fatalf("entity e2 included_by = %v", got)
	}
	if got := snap.Queries["data.queries.q.queries.get_a"]; len(got) != 1 || got[0] != "cap.services.x.services.get.steps.load" {
		t.Fatalf("query get_a used_by = %v", got)
	}
}

func TestComputeEntityQueriesFollowTables(t *testing.T) {
	root := fixtureRoot(t)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src = []byte(strings.Replace(string(src), "  - id: get_b", `  - id: write_a
    tables:
      - { table: data.tables.a, kind: create, columns: [ code ] }
    returns:
      - { id: affected_rows, kind: scalar, type: _types.basics.integer.32 }
      - { id: err, kind: error }
    used_by: []
  - id: get_b`, 1))
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	got := snap.Entities["data.entities.e1"].Queries
	found := false
	for _, qid := range got {
		if qid == "data.queries.q.queries.write_a" {
			found = true
		}
	}
	if !found {
		t.Fatalf("entity queries must follow query tables, got %v", got)
	}
}

func TestQueryCRUDTableDerivesStorage(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "contracts/data/storage.yaml", `id: data.storage
tables:
  postgres:
    webseed:
      a: { table: data.tables.a, description: "a" }
      a_archive: { archive_of: data.tables.a, description: "a archive", promotable: false, age_by: created_at, after_unit: days, after: 30 }
caches:
  redis:
    web-seed-a: { key: [ data.tables.a.columns.id ], cache_of: data.tables.a, retention: true, unit: days, ttl: 1 }
`)
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	crud := snap.QueryCRUD["contracts/data/queries/q.yaml"]
	if crud == nil || len(crud.Tables) != 2 {
		t.Fatalf("crud tables = %#v", crud)
	}
	if got := crud.Tables[0].Archives; len(got) != 1 || got[0] != "data.storage.tables.postgres.webseed.a_archive" {
		t.Fatalf("table a archives = %v", got)
	}
	if got := crud.Tables[0].Caches; len(got) != 1 || got[0] != "data.storage.caches.redis.web-seed-a" {
		t.Fatalf("table a caches = %v", got)
	}
	if len(crud.Tables[1].Archives) != 0 || len(crud.Tables[1].Caches) != 0 {
		t.Fatalf("table b must have no storage refs: %#v", crud.Tables[1])
	}
}

func TestComputeUsesTargets(t *testing.T) {
	root := t.TempDir()
	writeTargets(t, root, "custom/tables", "custom/entities", "custom/queries")
	writeFixture(t, root, "custom/tables/a.yaml", `id: data.tables.a
table:
  entities: [ data.entities.e1 ]
  queries: []
columns:
  - { id: code, type: _types.basics.string }
`)
	writeFixture(t, root, "custom/entities/e1.yaml", `id: data.entities.e1
model:
  tables: [ data.tables.a ]
  queries: []
  included_by: []
`)
	writeFixture(t, root, "custom/queries/q.yaml", `id: data.queries.q
crud:
  tables:
    - table: data.tables.a
      archives: [ ]
      caches: [ ]
queries:
  - id: get_a
    returns:
      - { id: e1, kind: entity, type: data.entities.e1 }
    tables:
      - { table: data.tables.a, kind: read, columns: [ code ] }
    used_by: []
`)
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := snap.Tables["data.tables.a"].Queries; len(got) != 1 || got[0] != "data.queries.q.queries.get_a" {
		t.Fatalf("custom table queries = %v", got)
	}
	if got := snap.Entities["data.entities.e1"].Queries; len(got) != 1 || got[0] != "data.queries.q.queries.get_a" {
		t.Fatalf("custom entity queries = %v", got)
	}
}

func TestResolveTargetRejectsDuplicate(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "contracts/_meta/a.yaml", "id: meta.data.tables\ntargets:\n  dir: contracts/data/tables\n  glob: \"*.yaml\"\n  id: \"data.tables.<file>\"\n")
	writeFixture(t, root, "contracts/_meta/b.yaml", "id: meta.data.tables\ntargets:\n  dir: contracts/data/tables\n  glob: \"*.yaml\"\n  id: \"data.tables.<file>\"\n")
	if _, err := Compute(root); err == nil || !strings.Contains(err.Error(), "duplicate meta type") {
		t.Fatalf("duplicate meta not reported: %v", err)
	}
}

func TestComputeRejectsMissingTargetDir(t *testing.T) {
	root := t.TempDir()
	writeTargets(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	ensureDirs(t, root, "contracts/data/entities", "contracts/data/queries")
	if _, err := Compute(root); err == nil || !strings.Contains(err.Error(), "missing data.tables target dir") {
		t.Fatalf("missing table target dir not reported: %v", err)
	}
}

func TestWriteAndCheck(t *testing.T) {
	root := fixtureRoot(t)
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	drift, err := snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) == 0 {
		t.Fatal("expected nested queries drift before write")
	}
	changed, err := snap.Write(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("expected files to change")
	}

	a, _ := os.ReadFile(filepath.Join(root, "contracts/data/tables/a.yaml"))
	if !strings.Contains(string(a), "# table a") {
		t.Fatalf("comment lost:\n%s", a)
	}
	if !strings.Contains(string(a), "queries:\n    - data.queries.q.queries.get_a") {
		t.Fatalf("table a queries not written:\n%s", a)
	}
	if !strings.Contains(string(a), "references: [ ]") {
		t.Fatalf("table a references not written:\n%s", a)
	}
	if !strings.Contains(string(a), "referenced_by:\n    - data.tables.b.columns.account_id") {
		t.Fatalf("table a referenced_by not written:\n%s", a)
	}
	if !strings.Contains(string(a), "used_by:\n      - data.queries.q.queries.get_a") {
		t.Fatalf("constraint used_by not written:\n%s", a)
	}
	b, _ := os.ReadFile(filepath.Join(root, "contracts/data/tables/b.yaml"))
	if !strings.Contains(string(b), "references:\n    - data.tables.a.columns.id") {
		t.Fatalf("table b references not written:\n%s", b)
	}
	if !strings.Contains(string(b), "data.queries.q.queries.get_b") {
		t.Fatalf("table b queries not written:\n%s", b)
	}
	if !strings.Contains(string(b), "entities:\n    - data.entities.e2") {
		t.Fatalf("table b entities not written:\n%s", b)
	}
	e1, _ := os.ReadFile(filepath.Join(root, "contracts/data/entities/e1.yaml"))
	if !strings.Contains(string(e1), "{ field: E2, entity: data.entities.e2, cardinality: one_to_one }") {
		t.Fatalf("entity e1 includes not written:\n%s", e1)
	}
	if !strings.Contains(string(e1), "queries:\n    - data.queries.q.queries.get_a") {
		t.Fatalf("entity e1 queries not written:\n%s", e1)
	}
	if !strings.Contains(string(e1), "used_by:\n      - cap.services.x.services.get.steps.load") {
		t.Fatalf("validation used_by not written:\n%s", e1)
	}
	e2, _ := os.ReadFile(filepath.Join(root, "contracts/data/entities/e2.yaml"))
	if !strings.Contains(string(e2), "includes: [ ]") {
		t.Fatalf("entity e2 empty includes not written:\n%s", e2)
	}
	if !strings.Contains(string(e2), "{ entity: data.entities.e1, field: E2, cardinality: one_to_one }") {
		t.Fatalf("entity e2 included_by not written:\n%s", e2)
	}
	q, _ := os.ReadFile(filepath.Join(root, "contracts/data/queries/q.yaml"))
	if !strings.Contains(string(q), "used_by:\n      - cap.services.x.services.get") {
		t.Fatalf("query used_by not written:\n%s", q)
	}

	drift, err = snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("unexpected drift after write: %v", drift)
	}
	changed, err = snap.Write(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 0 {
		t.Fatalf("write is not idempotent: %v", changed)
	}
}

func TestQueryCRUDGenerated(t *testing.T) {
	root := fixtureRoot(t)
	// 预留一张没有查询使用的表：crud.tables 是手写范围，也要生成全空列。
	writeFixture(t, root, "contracts/data/tables/c.yaml", `id: data.tables.c
summary: "c"
table:
  extends: [ data.tables.base ]
  entities: []
  queries: []
columns:
  - { id: id, type: integer, primary_key: true }
`)
	path := filepath.Join(root, "contracts/data/queries/q.yaml")
	qsrc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	qsrc = []byte(strings.Replace(string(qsrc), "    - table: data.tables.b\n      archives: [ ]\n      caches: [ ]\nqueries:", "    - table: data.tables.b\n      archives: [ ]\n      caches: [ ]\n    - table: data.tables.c\n      archives: [ ]\n      caches: [ ]\nqueries:", 1))
	if err := os.WriteFile(path, qsrc, 0o644); err != nil {
		t.Fatal(err)
	}

	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}
	q, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"crud:\n  tables:\n    - { table: data.tables.a, archives: [ ], caches: [ ] }\n    - { table: data.tables.b, archives: [ ], caches: [ ] }\n    - { table: data.tables.c, archives: [ ], caches: [ ] }\n",
		"  read:\n    a.id: [ ]\n    a.code: [ get_a ]\n    b.id: [ ]\n    b.account_id: [ get_b ]\n    c.id: [ ]\n",
		"  create:\n    a.id: [ ]\n    a.code: [ ]\n    b.id: [ ]\n    b.account_id: [ ]\n    c.id: [ ]\n",
		"  update:\n    a.id: [ ]\n    a.code: [ ]\n    b.id: [ ]\n    b.account_id: [ ]\n    c.id: [ ]\n",
	} {
		if !strings.Contains(string(q), want) {
			t.Fatalf("generated crud missing %q:\n%s", want, q)
		}
	}

	drift, err := snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("unexpected drift after write: %v", drift)
	}

	tampered := strings.Replace(string(q), "a.code: [ get_a ]", "a.code: [ ]", 1)
	if err := os.WriteFile(path, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err = snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 1 || !strings.Contains(drift[0], "crud is stale") {
		t.Fatalf("crud drift not reported: %v", drift)
	}
}

func TestQueryCRUDRejectsTableOutsideScope(t *testing.T) {
	_, err := buildQueryCRUD("q.yaml", []QueryCRUDTable{{Table: "data.tables.a"}}, []queryCRUDQuery{{
		Name: "q",
		Refs: []QueryTableRef{{Table: "data.tables.b", Kind: "read", Columns: []string{"id"}}},
	}}, map[string][]string{
		"data.tables.a": {"id"},
		"data.tables.b": {"id"},
	}, nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "not listed in crud.tables") {
		t.Fatalf("table outside hand-written scope not rejected: %v", err)
	}
}

func TestComputeCrossModuleValidation(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "contracts/capabilities/services/other.yaml", `id: cap.services.other
services:
  - id: get
    steps:
      - id: load
        kind: query
        query: { ref: data.queries.q.queries.get_a, tx: none }
        validations: [ data.entities.e1.validation.v ]
`)
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	got := snap.Validations["data.entities.e1.validation.v"]
	if len(got) != 2 || got[0] != "cap.services.other.services.get.steps.load" || got[1] != "cap.services.x.services.get.steps.load" {
		t.Fatalf("cross-module validation step attribution = %v", got)
	}
}

func TestWriteOrphanGeneratedUsedBy(t *testing.T) {
	root := t.TempDir()
	writeTargets(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	ensureDirs(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	writeFixture(t, root, "contracts/data/tables/a.yaml", `id: data.tables.a
table:
  extends: [ data.tables.base ]
  entities: [ data.entities.e1 ]
constraints:
  - id: ck_a_orphan
    description: "code 非空"
    on_violation: platform.errors.COMMON_INTERNAL
    used_by: []
`)
	writeFixture(t, root, "contracts/data/entities/e1.yaml", `id: data.entities.e1
model:
  name: e1
  extends: [ data.entities.base ]
  tables: [ data.tables.a ]
  queries: []
  included_by: []
validation:
  - id: v
    description: "id 大于 0"
    on_violation: platform.errors.COMMON_INTERNAL
    used_by: []
`)
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Constraints["data.tables.a.constraints.ck_a_orphan"]) != 0 {
		t.Fatalf("orphan constraint must have empty used_by: %v", snap.Constraints["data.tables.a.constraints.ck_a_orphan"])
	}
	if len(snap.Validations["data.entities.e1.validation.v"]) != 0 {
		t.Fatalf("orphan validation must have empty used_by: %v", snap.Validations["data.entities.e1.validation.v"])
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}
	table, _ := os.ReadFile(filepath.Join(root, "contracts/data/tables/a.yaml"))
	if !strings.Contains(string(table), "used_by: [ ]") {
		t.Fatalf("orphan constraint used_by not written:\n%s", table)
	}
	entity, _ := os.ReadFile(filepath.Join(root, "contracts/data/entities/e1.yaml"))
	if !strings.Contains(string(entity), "used_by: [ ]") {
		t.Fatalf("orphan validation used_by not written:\n%s", entity)
	}
	drift, err := snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("orphan generated used_by drift: %v", drift)
	}
}

func TestWriteIndexUsedBy(t *testing.T) {
	root := fixtureRoot(t)
	snap, err := Compute(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := snap.Write(root); err != nil {
		t.Fatal(err)
	}
	table, _ := os.ReadFile(filepath.Join(root, "contracts/data/tables/a.yaml"))
	if !strings.Contains(string(table), "used_by:\n      - data.queries.q.queries.get_a") {
		t.Fatalf("index used_by not written:\n%s", table)
	}
	drift, err := snap.Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("index used_by drift: %v", drift)
	}
}

func TestEmptyRoot(t *testing.T) {
	root := t.TempDir()
	writeTargets(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	ensureDirs(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	if _, err := Compute(root); err != nil {
		t.Fatalf("empty tables dir should be valid: %v", err)
	}
	missing := t.TempDir()
	writeTargets(t, missing, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	ensureDirs(t, missing, "contracts/data/entities", "contracts/data/queries")
	if _, err := Compute(missing); err == nil {
		t.Fatal("missing contracts/data/tables should fail")
	}
}

func TestDuplicateQueryIDs(t *testing.T) {
	root := t.TempDir()
	writeTargets(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	ensureDirs(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	writeFixture(t, root, "contracts/data/queries/a.yaml", "queries:\n  - id: get_account\n    tables: [ { table: data.tables.a, kind: read, columns: [ id ] } ]\n  - id: get_account\n    tables: [ { table: data.tables.a, kind: read, columns: [ id ] } ]\n")
	if _, err := Compute(root); err == nil || !strings.Contains(err.Error(), "duplicate query id") {
		t.Fatalf("duplicate derived query id not reported: %v", err)
	}
}

func TestMalformedYAML(t *testing.T) {
	root := t.TempDir()
	writeTargets(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	ensureDirs(t, root, "contracts/data/tables", "contracts/data/entities", "contracts/data/queries")
	writeFixture(t, root, "contracts/data/tables/a.yaml", "id: [\n")
	if _, err := Compute(root); err == nil {
		t.Fatal("malformed YAML should fail")
	}
}

func TestApplyNestedListReplacesAndInserts(t *testing.T) {
	src := []byte("id: data.tables.a\ntable:\n  name: a\n  entities: []\n\ncolumns: []\n")
	out, err := applyNestedList(src, "table", "entities", "queries", []string{"data.queries.q.queries.get_a"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "entities: [ ]\n  queries:\n    - data.queries.q.queries.get_a\n\ncolumns: [ ]") {
		t.Fatalf("nested queries not inserted after entities:\n%s", text)
	}
	out, err = applyNestedList(out, "table", "entities", "queries", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "queries: [ ]") {
		t.Fatalf("nested queries not replaced with empty list:\n%s", out)
	}
	if !strings.HasSuffix(string(out), "\n") {
		t.Fatalf("output must end with newline:\n%s", out)
	}
}

func TestSyncEnumUsedByFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "e.yaml")
	src := "enums:\n  - name: x\n    values:\n      - { value: a, code: 0 }\n    used_by:\n      - data.entities.old\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncEnumFieldsFile(path, [][]string{{}}, [][]string{{"data.entities.a", "data.entities.b"}})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("enum used_by drift not written")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "used_by:\n      - data.entities.a\n      - data.entities.b") {
		t.Fatalf("used_by not replaced:\n%s", got)
	}
	changed, err = syncEnumFieldsFile(path, [][]string{{}}, [][]string{{"data.entities.a", "data.entities.b"}})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("up-to-date enum rewritten")
	}
}

func TestComputeRejectsUnknownReferenceTarget(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "contracts/data/tables/b.yaml", `# table b
id: data.tables.b
summary: "b"
table:
  comment: "b"
  extends: [ data.tables.base ]
  entities: []
  queries: []
columns:
  - { id: account_id, type: integer, references: { column: data.tables.missing.columns.id, on_delete: cascade } }
`)
	if _, err := Compute(root); err == nil || !strings.Contains(err.Error(), "is not a data.tables contract") {
		t.Fatalf("unknown reference target not reported: %v", err)
	}
}

func TestRelationCardinalityCompositeJoin(t *testing.T) {
	field := map[string]any{"source": map[string]any{"join": map[string]any{
		"from": []any{"data.tables.a.columns.code", "data.tables.a.columns.region"},
		"to":   []any{"data.tables.b.columns.a_code", "data.tables.b.columns.a_region"},
	}}}
	sets := map[string][][]string{
		"data.tables.a": {{"id"}, {"code", "region"}},
		"data.tables.b": {{"id"}},
	}
	if got := relationCardinalityFromDoc(field, sets); got != "one_to_many" {
		t.Fatalf("composite one_to_many = %q", got)
	}
	sets["data.tables.b"] = append(sets["data.tables.b"], []string{"a_region", "a_code"})
	if got := relationCardinalityFromDoc(field, sets); got != "one_to_one" {
		t.Fatalf("composite one_to_one = %q", got)
	}
	field["source"] = map[string]any{"join": map[string]any{
		"from": []any{"data.tables.a.columns.code"},
		"to":   []any{"data.tables.b.columns.a_code", "data.tables.b.columns.a_region"},
	}}
	if got := relationCardinalityFromDoc(field, sets); got != "" {
		t.Fatalf("mismatched column count should be invalid, got %q", got)
	}
}

func TestComputeRelationCardinalityUniqueScope(t *testing.T) {
	cases := []struct {
		name      string
		indexLine string
		want      string
	}{
		{"live_only unique excluded", "    unique: true\n    live_only: true\n", "many_to_one"},
		{"global unique included", "    unique: true\n", "one_to_one"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtureRoot(t)
			writeFixture(t, root, "contracts/data/tables/a.yaml", `# table a
id: data.tables.a
summary: "a"
table:
  comment: "a"
  extends: [ data.tables.base ]
  entities: [ data.entities.e1 ]
  queries: []
columns:
  - { id: id, type: integer, primary_key: true }
  - { id: code, type: _types.basics.string }
  - { id: deleted_at, type: _types.basics.timestamp.long, nullable: true }
constraints:
  - id: ck_a_code
    description: "code 非空"
    on_violation: platform.errors.COMMON_INTERNAL
    used_by: []
indexes:
  - id: uq_a_code
    columns: [ code ]
`+tc.indexLine+`    comment: "code unique"
    used_by: []
`)
			writeFixture(t, root, "contracts/data/tables/b.yaml", `# table b
id: data.tables.b
summary: "b"
table:
  comment: "b"
  extends: [ data.tables.base ]
  entities: []
  queries: []
columns:
  - { id: id, type: integer, primary_key: true }
  - { id: code, type: _types.basics.string }
  - { id: deleted_at, type: _types.basics.timestamp.long, nullable: true }
  - { id: account_id, type: integer, references: { column: data.tables.a.columns.id, on_delete: cascade } }
indexes:
  - id: uq_b_code
    columns: [ code ]
    unique: true
    comment: "code unique"
    used_by: []
`)
			writeFixture(t, root, "contracts/data/entities/e1.yaml", `# entity e1
id: data.entities.e1
model:
  name: e1
  extends: [ data.entities.base ]
  tables: [ data.tables.a ]
  queries: []
  included_by: []
fields:
  - { id: E2, type: data.entities.e2, source: { join: { from: [ data.tables.a.columns.code ], to: [ data.tables.b.columns.code ] } }, description: "e2" }
validation:
  - id: v
    description: "id 大于 0"
    on_violation: platform.errors.COMMON_INTERNAL
    used_by: []
`)
			snap, err := Compute(root)
			if err != nil {
				t.Fatal(err)
			}
			got := snap.Entities["data.entities.e1"].Includes
			if len(got) != 1 || got[0].Entity != "data.entities.e2" || got[0].Cardinality != tc.want {
				t.Fatalf("e1 includes = %v, want %s", got, tc.want)
			}
		})
	}
}

func sampleQueryCRUD() *QueryCRUD {
	return &QueryCRUD{
		Tables: []QueryCRUDTable{{Table: "data.tables.a"}},
		Kinds: map[string]map[string][]string{
			"create": {"a.id": {"q"}},
			"delete": {"a.id": {}},
			"update": {"a.id": {}},
			"read":   {"a.id": {"q"}},
		},
		Keys: map[string][]string{
			"create": {"a.id"},
			"delete": {"a.id"},
			"update": {"a.id"},
			"read":   {"a.id"},
		},
		Services: []string{"cap.services.x.services.q.steps.load"},
	}
}

func TestSyncQueryCRUDFileFlowAndInsertion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "q.yaml")
	canonical := strings.Join(renderQueryCRUDBlock(sampleQueryCRUD()), "\n")
	flow := `# top
id: data.queries.q
crud: {
  tables: [ { table: data.tables.a, archives: [], caches: [] } ],
  create: { a.id: [ q ] },
  delete: { a.id: [] },
  update: { a.id: [] },
  read: { a.id: [ q ] },
  services: [ cap.services.x.services.q.steps.load ]
}
queries:
  - id: q
`
	if err := os.WriteFile(path, []byte(flow), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := queryCRUDDrift(path, "q.yaml", sampleQueryCRUD()); err != nil || !strings.Contains(msg, "crud is stale") {
		t.Fatalf("flow crud must be stale, got %q, %v", msg, err)
	}
	changed, err := syncQueryCRUDFile(path, sampleQueryCRUD())
	if err != nil || !changed {
		t.Fatalf("flow crud sync failed: changed=%v err=%v", changed, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !strings.Contains(text, canonical) {
		t.Fatalf("crud block not canonicalized:\n%s", text)
	}
	if !strings.Contains(text, "# top\n") || !strings.HasSuffix(text, "queries:\n  - id: q\n") {
		t.Fatalf("surrounding content not preserved:\n%s", text)
	}
	if strings.Contains(text, "\n}\n") {
		t.Fatalf("flow closing brace left behind:\n%s", text)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("rewritten document invalid: %v\n%s", err, text)
	}
	if msg, err := queryCRUDDrift(path, "q.yaml", sampleQueryCRUD()); err != nil || msg != "" {
		t.Fatalf("drift after sync: %q, %v", msg, err)
	}
	if changed, err := syncQueryCRUDFile(path, sampleQueryCRUD()); err != nil || changed {
		t.Fatalf("second crud sync must be idempotent: changed=%v err=%v", changed, err)
	}

	// crud 缺失时必须插到 queries 之前。
	missing := "id: data.queries.q\nqueries:\n  - id: q\n"
	if err := os.WriteFile(path, []byte(missing), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := queryCRUDDrift(path, "q.yaml", sampleQueryCRUD()); err != nil || !strings.Contains(msg, "crud is missing") {
		t.Fatalf("missing crud drift = %q, %v", msg, err)
	}
	if changed, err := syncQueryCRUDFile(path, sampleQueryCRUD()); err != nil || !changed {
		t.Fatalf("missing crud insert failed: changed=%v err=%v", changed, err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text = string(got)
	if !(strings.Index(text, "crud:") < strings.Index(text, "queries:")) {
		t.Fatalf("crud not inserted before queries:\n%s", text)
	}
	if err := yaml.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("inserted document invalid: %v\n%s", err, text)
	}
}

func TestSyncQueryCRUDCommentAfterBlockPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "q.yaml")
	crud := sampleQueryCRUD()
	commentSrc := strings.Join(renderQueryCRUDBlock(crud), "\n") + "\n\n# keep me\nqueries:\n  - id: q\n"
	if err := os.WriteFile(path, []byte(commentSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	crud.Kinds["create"]["a.id"] = []string{"q", "q2"}
	changed, err := syncQueryCRUDFile(path, crud)
	if err != nil || !changed {
		t.Fatalf("crud update failed: changed=%v err=%v", changed, err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "\n\n# keep me\nqueries:") {
		t.Fatalf("comment after crud block lost:\n%s", got)
	}
}

func TestSyncModelIncludesFormatsAndInsertionOrder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "e.yaml")
	src := `model:
  name: e1
  tables:
    - data.tables.a
  includes:
    - index: not-relation
  included_by: [ ]
  queries: [ ]
`
	// includes 是生成字段：块式/非标准字段内容应被替换为标准 flow relation list。
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	rels := []EntityRelation{{Field: "E2", Entity: "data.entities.e2", Cardinality: "one_to_one"}}
	changed, err := syncNestedRelationListFile(path, "model", "tables", "includes", rels, true)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("stale model.includes was not rewritten")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "  includes:\n    - { field: E2, entity: data.entities.e2, cardinality: one_to_one }\n") {
		t.Fatalf("model.includes malformed rewrite:\n%s", got)
	}
	changed, err = syncNestedRelationListFile(path, "model", "tables", "includes", rels, true)
	if err != nil || changed {
		t.Fatalf("model.includes must be idempotent: changed=%v err=%v", changed, err)
	}

	// 缺失 model.includes 时必须插在 tables 与 included_by 之间，维持字段顺序。
	missing := `model:
  name: e1
  tables:
    - data.tables.a
  included_by: [ ]
  queries: [ ]
`
	if err := os.WriteFile(path, []byte(missing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := syncNestedRelationListFile(path, "model", "tables", "includes", rels, true); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	if !(strings.Index(text, "  tables:") < strings.Index(text, "  includes:") &&
		strings.Index(text, "  includes:") < strings.Index(text, "  included_by:")) {
		t.Fatalf("model.includes insertion order wrong:\n%s", text)
	}
}

func TestApplyNestedListReplacesNonEmptyFlowList(t *testing.T) {
	src := []byte("table:\n  name: a\n  entities: [ data.entities.old ]\n  queries: [ ]\n")
	out, err := applyNestedList(src, "table", "extends", "entities", []string{"data.entities.new"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "  entities:\n    - data.entities.new\n") || strings.Contains(string(out), "data.entities.old") {
		t.Fatalf("flow list replacement failed:\n%s", out)
	}
}

func TestApplyNestedListReplacesMultilineFlowList(t *testing.T) {
	src := []byte(`table:
  name: a
  entities: [
    data.entities.old,
    data.entities.old2
  ]
  queries: []
`)
	out, err := applyNestedList(src, "table", "extends", "entities", []string{"data.entities.new"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "  entities:\n    - data.entities.new\n") || strings.Contains(text, "data.entities.old") {
		t.Fatalf("multiline flow list replacement failed:\n%s", text)
	}
	if strings.Contains(text, "\n  ]\n") {
		t.Fatalf("closing bracket left behind:\n%s", text)
	}
}

func TestApplyListItemListReplacesMultilineFlowList(t *testing.T) {
	src := []byte(`queries:
  - id: q
    used_by: [
      cap.services.x.steps.a,
      cap.services.x.steps.b
    ]
    returns: []
`)
	out, err := applyListItemList(src, "queries", 0, "used_by", "index_ref", "    ", []string{"cap.services.x.steps.c"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "    used_by:\n      - cap.services.x.steps.c\n") || strings.Contains(text, "steps.a") {
		t.Fatalf("multiline flow item field replacement failed:\n%s", text)
	}
	if strings.Contains(text, "\n    ]\n") {
		t.Fatalf("closing bracket left behind:\n%s", text)
	}
}

func TestApplyQueryStorageListReplacesMultilineFlowList(t *testing.T) {
	src := []byte(`queries:
  - id: q
    tables: []
    archive: [
      data.storage.tables.postgres.webseed.old
    ]
    used_by: []
`)
	out, err := applyQueryStorageList(src, 0, "archive", "tables", []string{"data.storage.tables.postgres.webseed.new"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "    archive:\n      - data.storage.tables.postgres.webseed.new\n") || strings.Contains(text, ".old") {
		t.Fatalf("multiline flow storage list replacement failed:\n%s", text)
	}
	if strings.Contains(text, "\n    ]\n") {
		t.Fatalf("closing bracket left behind:\n%s", text)
	}
}
