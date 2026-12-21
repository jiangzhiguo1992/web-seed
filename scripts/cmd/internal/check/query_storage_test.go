package check

import (
	"strings"
	"testing"
)

func newQueryStorageChecker(q *queryInfo, caches map[string]storageCacheEntry, archives map[string]storageArchiveEntry) *Checker {
	return &Checker{
		queryOrder:     []string{q.ID},
		queries:        map[string]*queryInfo{q.ID: q},
		queryTables:    map[string]map[string]bool{q.ID: q.tableSet()},
		cacheEntries:   caches,
		archiveEntries: archives,
	}
}

func TestQueryCacheRefs(t *testing.T) {
	cacheRef := "data.storage.caches.redis.code"
	caches := map[string]storageCacheEntry{
		cacheRef: {table: "data.tables.x", key: []string{"data.tables.x.columns.code"}},
	}
	readQ := &queryInfo{
		ID: "data.queries.x.queries.q", File: "x.yaml",
		Targets:  []string{"data.tables.x"},
		IndexRef: []queryIndexRef{{Index: "data.tables.x.indexes.idx_x_code", Columns: []string{"code"}}},
		Caches:   []string{cacheRef},
	}

	c := newQueryStorageChecker(readQ, caches, nil)
	c.checkQueryStorageRefs()
	if len(c.errs) != 0 {
		t.Fatalf("valid read-through cache reported: %v", c.errs)
	}

	badRefQ := *readQ
	badRefQ.Caches = []string{"data.storage.caches.redis.missing"}
	c = newQueryStorageChecker(&badRefQ, caches, nil)
	c.checkQueryStorageRefs()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "is not declared in storage.caches") || !strings.Contains(got, "[query-cache-ref]") {
		t.Fatalf("undeclared cache ref not reported: %v", c.errs)
	}

	unboundQ := *readQ
	unboundQ.IndexRef = nil
	unboundQ.Params = []queryParam{{Name: "code"}}
	c = newQueryStorageChecker(&unboundQ, caches, nil)
	c.checkQueryStorageRefs()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must appear in index_ref[].columns") || !strings.Contains(got, "[query-cache-keys]") {
		t.Fatalf("cache key without column source not reported: %v", c.errs)
	}

	indexOnlyQ := unboundQ
	indexOnlyQ.IndexRef = []queryIndexRef{{Index: "data.tables.x.indexes.idx_x_code", Columns: []string{"code"}}}
	c = newQueryStorageChecker(&indexOnlyQ, caches, nil)
	c.checkQueryStorageRefs()
	if len(c.errs) != 0 {
		t.Fatalf("index_ref column as cache key source must be allowed: %v", c.errs)
	}

	writeQ := &queryInfo{
		ID: "data.queries.x.queries.w", File: "x.yaml",
		Targets: []string{"data.tables.x"}, Writes: []string{"data.tables.x"},
	}
	c = newQueryStorageChecker(writeQ, caches, nil)
	c.checkQueryStorageRefs()
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must list cache "+cacheRef) || !strings.Contains(got, "[query-cache-coverage]") {
		t.Fatalf("write cache completeness not reported: %v", c.errs)
	}

	writeWithCacheQ := *writeQ
	writeWithCacheQ.Caches = []string{cacheRef}
	c = newQueryStorageChecker(&writeWithCacheQ, caches, nil)
	c.checkQueryStorageRefs()
	if len(c.errs) != 0 {
		t.Fatalf("write sync cache must not require key in params/index_ref: %v", c.errs)
	}

	unknownQ := *readQ
	unknownQ.Caches = []string{"data.storage.caches.redis.missing"}
	c = newQueryStorageChecker(&unknownQ, caches, nil)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not declared in storage.caches") {
		t.Fatalf("unknown cache not reported: %v", c.errs)
	}

	foreignQ := *readQ
	foreignQ.Targets = []string{"data.tables.y"}
	foreignQ.Caches = []string{cacheRef}
	c = newQueryStorageChecker(&foreignQ, caches, nil)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "which is not in query tables") {
		t.Fatalf("foreign cache table not reported: %v", c.errs)
	}
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not referenced by any query") {
		t.Fatalf("invalid cache ref must not count as a valid reference: %v", c.errs)
	}

	noRefQ := *readQ
	noRefQ.Caches = nil
	c = newQueryStorageChecker(&noRefQ, caches, nil)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not referenced by any query") {
		t.Fatalf("unused cache not reported: %v", c.errs)
	}
}

func TestQueryArchiveRefs(t *testing.T) {
	archiveRef := "data.storage.tables.postgres.webseed.x_archive"
	archive := storageArchiveEntry{source: "data.tables.x", promotable: true, ageBy: "created_at"}
	archives := map[string]storageArchiveEntry{archiveRef: archive}
	readQ := &queryInfo{
		ID: "data.queries.x.queries.q", File: "x.yaml",
		Targets:   []string{"data.tables.x"},
		TableRefs: []queryTableRef{{Table: "data.tables.x", Kind: "read"}},
		Archive:   []string{archiveRef},
	}

	c := newQueryStorageChecker(readQ, nil, archives)
	c.checkQueryStorageRefs()
	if len(c.errs) != 0 {
		t.Fatalf("valid archive ref reported: %v", c.errs)
	}

	unknownQ := *readQ
	unknownQ.Archive = []string{"data.storage.tables.postgres.webseed.y_archive"}
	c = newQueryStorageChecker(&unknownQ, nil, archives)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "is not declared in storage.tables") {
		t.Fatalf("unknown archive not reported: %v", c.errs)
	}

	foreignQ := *readQ
	foreignQ.Targets = []string{"data.tables.y"}
	c = newQueryStorageChecker(&foreignQ, nil, archives)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "archive source data.tables.x is not in query tables") {
		t.Fatalf("foreign archive source not reported: %v", c.errs)
	}

	writeOnlyQ := *readQ
	writeOnlyQ.TableRefs = []queryTableRef{{Table: "data.tables.x", Kind: "update"}}
	c = newQueryStorageChecker(&writeOnlyQ, nil, archives)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "is only allowed when query reads source table") {
		t.Fatalf("archive on non-read query not reported: %v", c.errs)
	}

	noRefQ := *readQ
	noRefQ.Archive = nil
	c = newQueryStorageChecker(&noRefQ, nil, archives)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "must list archive "+archiveRef) {
		t.Fatalf("missing read archive coverage not reported: %v", c.errs)
	}

	unreferencedQ := *readQ
	unreferencedQ.TableRefs = []queryTableRef{{Table: "data.tables.y", Kind: "read"}}
	unreferencedQ.Targets = []string{"data.tables.y"}
	unreferencedQ.Archive = nil
	c = newQueryStorageChecker(&unreferencedQ, nil, archives)
	c.checkQueryStorageRefs()
	if !strings.Contains(strings.Join(c.errs, "\n"), "no query lists it in archive") {
		t.Fatalf("unreferenced promotable archive not reported: %v", c.errs)
	}

	notPromotable := map[string]storageArchiveEntry{archiveRef: {source: "data.tables.x", promotable: false, ageBy: "created_at"}}
	readOnlyQ := *readQ
	c = newQueryStorageChecker(&readOnlyQ, nil, notPromotable)
	c.checkQueryStorageRefs()
	if len(c.errs) != 0 {
		t.Fatalf("valid non-promotable archive ref reported: %v", c.errs)
	}
}
