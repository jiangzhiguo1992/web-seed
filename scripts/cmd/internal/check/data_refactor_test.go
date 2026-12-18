package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestDataMetaRefactorShape(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	storageSchema, _, err := contractspec.LoadSchemaByType(root, "data.storage")
	if err != nil {
		t.Fatal(err)
	}
	tablesField, _ := contractspec.FindField(storageSchema.Fields, "tables")
	tableItem := fieldNameSet(tablesField.ItemFields)
	for name := range map[string]bool{"retention_age_by": true, "retention_unit": true, "retention_ttl": true} {
		if !tableItem[name] {
			t.Fatalf("storage.tables is missing %s", name)
		}
	}
	for _, removed := range []string{"unit", "ttl"} {
		if tableItem[removed] {
			t.Fatalf("storage.tables must not keep %s", removed)
		}
	}
	retentionAgeBy, _ := contractspec.FindField(tablesField.ItemFields, "retention_age_by")
	if retentionAgeBy.Default != "created_at" || len(retentionAgeBy.Enum) != 0 {
		t.Fatalf("storage.tables.retention_age_by shape = %+v", retentionAgeBy)
	}
	ageBy, _ := contractspec.FindField(tablesField.ItemFields, "age_by")
	if ageBy.Required || ageBy.Default != "created_at" || len(ageBy.Enum) != 0 {
		t.Fatalf("storage.tables.age_by shape = %+v", ageBy)
	}
	cachesField, _ := contractspec.FindField(storageSchema.Fields, "caches")
	if _, ok := contractspec.FindField(cachesField.ItemFields, "ttl"); !ok {
		t.Fatal("storage.caches.ttl missing")
	}
	if _, ok := contractspec.FindField(cachesField.ItemFields, "cache_ttl"); ok {
		t.Fatal("storage.caches.cache_ttl must be removed")
	}
	objectsField, _ := contractspec.FindField(storageSchema.Fields, "objects")
	for _, removed := range []string{"versioning", "object_lock"} {
		if _, ok := contractspec.FindField(objectsField.ItemFields, removed); ok {
			t.Fatalf("storage.objects.%s must be removed", removed)
		}
	}
	lifecycleField, _ := contractspec.FindField(objectsField.ItemFields, "lifecycle")
	if _, ok := contractspec.FindField(lifecycleField.Fields, "noncurrent_version_after_days"); ok {
		t.Fatal("storage.objects.lifecycle.noncurrent_version_after_days must be removed")
	}

	tableSchema, _, err := contractspec.LoadSchemaByType(root, "data.tables")
	if err != nil {
		t.Fatal(err)
	}
	constraintsField, _ := contractspec.FindField(tableSchema.Fields, "constraints")
	if _, ok := contractspec.FindField(constraintsField.ItemFields, "expr"); ok {
		t.Fatal("data.tables.constraints.expr must be removed")
	}
	constraintDesc, ok := contractspec.FindField(constraintsField.ItemFields, "description")
	if !ok || !constraintDesc.Required || constraintDesc.Soft {
		t.Fatalf("data.tables.constraints.description shape = %+v", constraintDesc)
	}
	indexesField, _ := contractspec.FindField(tableSchema.Fields, "indexes")
	if _, ok := contractspec.FindField(indexesField.ItemFields, "expression"); ok {
		t.Fatal("data.tables.indexes.expression must be removed")
	}
	if _, ok := contractspec.FindField(indexesField.ItemFields, "description"); ok {
		t.Fatal("data.tables.indexes.description must be removed")
	}
	indexComment, ok := contractspec.FindField(indexesField.ItemFields, "comment")
	if !ok || indexComment.Soft || !indexComment.Required {
		t.Fatalf("data.tables.indexes.comment shape = %+v", indexComment)
	}

	entitySchema, _, err := contractspec.LoadSchemaByType(root, "data.entities")
	if err != nil {
		t.Fatal(err)
	}
	fieldsField, _ := contractspec.FindField(entitySchema.Fields, "fields")
	sourceField, _ := contractspec.FindField(fieldsField.ItemFields, "source")
	if _, ok := contractspec.FindField(sourceField.Fields, "computed"); ok {
		t.Fatal("data.entities.fields.source.computed must be removed")
	}
	if _, ok := contractspec.FindField(sourceField.Fields, "soft"); ok {
		t.Fatal("data.entities.fields.source.soft must be removed")
	}
	exprField, ok := contractspec.FindField(sourceField.Fields, "expr")
	if !ok || exprField.Required || !exprField.Soft {
		t.Fatalf("data.entities.fields.source.expr shape = %+v", exprField)
	}

	querySchema, _, err := contractspec.LoadSchemaByType(root, "data.queries")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := contractspec.FindField(querySchema.Fields, "order_by"); ok {
		t.Fatal("data.queries.order_by must be removed")
	}
	queriesField, _ := contractspec.FindField(querySchema.Fields, "queries")
	paramsField, _ := contractspec.FindField(queriesField.ItemFields, "params")
	if got := fieldNameSet(paramsField.ItemFields); len(got) != 5 || !got["id"] || !got["type"] || !got["nullable"] || !got["default"] || !got["description"] {
		t.Fatalf("data.queries.params fields = %v", got)
	}
	returnsField, _ := contractspec.FindField(queriesField.ItemFields, "returns")
	kindField, _ := contractspec.FindField(returnsField.ItemFields, "kind")
	for _, value := range kindField.Enum {
		if value == "affected_rows" {
			t.Fatal("data.queries.returns.kind must not contain affected_rows")
		}
	}
}

func TestStorageRetentionAgeByChecks(t *testing.T) {
	c := &Checker{tableColumns: map[string]map[string]columnMeta{
		"data.tables.x": {"created_at": {typ: "timestamp"}, "updated_at": {typ: "timestamp"}},
	}}
	c.checkTableRetentionAgeBy(map[string]any{"retention_age_by": "updated_at"}, "data.tables.x", "w")
	if len(c.errs) != 0 {
		t.Fatalf("existing retention_age_by column reported: %v", c.errs)
	}
	c.errs = nil
	c.checkTableRetentionAgeBy(map[string]any{"retention_age_by": "missing"}, "data.tables.x", "w")
	if !strings.Contains(entityErrs(c), "retention_age_by column missing not found on data.tables.x") {
		t.Fatalf("unknown retention_age_by column not reported: %v", c.errs)
	}
}

func TestStorageArchiveAgeByAcceptsAnySourceColumn(t *testing.T) {
	c, registered, tableIDs := archiveEntryChecker()
	a := validArchiveEntry()
	a.ageBy = "updated_at"
	c.checkStorageArchives([]storageArchiveEntry{a}, registered, tableIDs)
	if len(c.errs) != 0 {
		t.Fatalf("updated_at age_by reported: %v", c.errs)
	}
	c.errs = nil
	a.ageBy = "missing"
	c.checkStorageArchives([]storageArchiveEntry{a}, registered, tableIDs)
	if !strings.Contains(entityErrs(c), "age_by column missing not found") {
		t.Fatalf("unknown age_by column not reported: %v", c.errs)
	}
}
