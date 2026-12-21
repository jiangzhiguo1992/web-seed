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
	for _, required := range []string{"supported_tables", "supported_caches", "supported_objects", "id_generations"} {
		if _, ok := contractspec.FindField(storageSchema.Fields, required); !ok {
			t.Fatalf("data.storage missing renamed field %s", required)
		}
	}
	for _, removed := range []string{"supported_engines", "supported_cache_engines", "supported_object_engines", "id_generation_methods", "not_supported_topologies"} {
		if _, ok := contractspec.FindField(storageSchema.Fields, removed); ok {
			t.Fatalf("data.storage must remove old field %s", removed)
		}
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
	for _, removed := range []string{
		"versioning", "object_lock", "key_column", "filename_column", "content_type_column",
		"size_column", "visibility_column", "checksum_column", "checksum_algorithm",
		"min_bytes", "allowed_content_types", "presign", "multipart", "lifecycle",
	} {
		if _, ok := contractspec.FindField(objectsField.ItemFields, removed); ok {
			t.Fatalf("storage.objects.%s must be removed", removed)
		}
	}
	maxBytes, _ := contractspec.FindField(objectsField.ItemFields, "max_bytes")
	allowedTypes, _ := contractspec.FindField(objectsField.ItemFields, "allowed_types")
	if !maxBytes.Required || !allowedTypes.Required {
		t.Fatalf("storage.objects max_bytes/allowed_types must be required: max=%+v allowed=%+v", maxBytes, allowedTypes)
	}
	for _, added := range []string{"url_ttl_min", "obj_expire_days"} {
		field, ok := contractspec.FindField(objectsField.ItemFields, added)
		if !ok || field.Required || field.Type != "_types.basics.integer.32" || field.Min == nil {
			t.Fatalf("storage.objects.%s shape = %+v", added, field)
		}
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
	if !ok || !constraintDesc.Required {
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
	if !ok || !indexComment.Required {
		t.Fatalf("data.tables.indexes.comment shape = %+v", indexComment)
	}
	if _, ok := contractspec.FindField(indexesField.ItemFields, "errors"); ok {
		t.Fatal("data.tables.indexes.errors must be removed")
	}
	indexViolation, ok := contractspec.FindField(indexesField.ItemFields, "on_violation")
	if !ok || indexViolation.Type != "_types.basics.string" || indexViolation.Required {
		t.Fatalf("data.tables.indexes.on_violation shape = %+v", indexViolation)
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
	if _, ok := contractspec.FindField(sourceField.Fields, "expr"); ok {
		t.Fatal("data.entities.fields.source.expr must be removed")
	}
	sourceDesc, ok := contractspec.FindField(sourceField.Fields, "description")
	if !ok || sourceDesc.Required || sourceDesc.Type != "_types.basics.string" {
		t.Fatalf("data.entities.fields.source.description shape = %+v", sourceDesc)
	}
	exportField, ok := contractspec.FindField(fieldsField.ItemFields, "export")
	if !ok || !exportField.Required || exportField.Default != true || exportField.Type != "_types.basics.boolean" {
		t.Fatalf("data.entities.fields.export shape = %+v", exportField)
	}
	var fieldOrder []string
	for _, f := range fieldsField.ItemFields {
		fieldOrder = append(fieldOrder, f.Name)
	}
	if strings.Join(fieldOrder[:4], ",") != "id,type,description,export" {
		t.Fatalf("data.entities.fields order = %v", fieldOrder)
	}
	validationField, _ := contractspec.FindField(entitySchema.Fields, "validation")
	if _, ok := contractspec.FindField(validationField.ItemFields, "expr"); ok {
		t.Fatal("data.entities.validation.expr must be removed")
	}
	validationDesc, ok := contractspec.FindField(validationField.ItemFields, "description")
	if !ok || !validationDesc.Required {
		t.Fatalf("data.entities.validation.description shape = %+v", validationDesc)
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
	paramDesc, _ := contractspec.FindField(paramsField.ItemFields, "description")
	returnDesc, _ := contractspec.FindField(returnsField.ItemFields, "description")
	if !paramDesc.Required || !returnDesc.Required {
		t.Fatalf("data.queries params/returns description must be required: param=%+v return=%+v", paramDesc, returnDesc)
	}
	archiveField, _ := contractspec.FindField(queriesField.ItemFields, "archive")
	queryCachesField, _ := contractspec.FindField(queriesField.ItemFields, "caches")
	if archiveField.Type != "_types.structures.list<_types.basics.string>" || !archiveField.Generated || archiveField.Write != "forbidden" {
		t.Fatalf("data.queries.archive shape = %+v", archiveField)
	}
	if !queryCachesField.Generated || queryCachesField.Write != "forbidden" {
		t.Fatalf("data.queries.caches shape = %+v", queryCachesField)
	}
	crudField, _ := contractspec.FindField(querySchema.Fields, "crud")
	servicesField, ok := contractspec.FindField(crudField.Fields, "services")
	if !ok || !servicesField.Required || !servicesField.Generated || servicesField.MinItems == nil {
		t.Fatalf("data.queries.crud.services shape = %+v", servicesField)
	}
	indexRefField, _ := contractspec.FindField(queriesField.ItemFields, "index_ref")
	indexColumnsField, _ := contractspec.FindField(indexRefField.ItemFields, "columns")
	if !indexColumnsField.Generated || indexColumnsField.Write != "forbidden" {
		t.Fatalf("data.queries.index_ref.columns shape = %+v", indexColumnsField)
	}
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

func TestEnumValuesMustNotBeEmpty(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "data.enums")
	if err != nil {
		t.Fatal(err)
	}
	enumsField, _ := contractspec.FindField(schema.Fields, "enums")
	valuesField, ok := contractspec.FindField(enumsField.ItemFields, "values")
	if !ok || valuesField.MinItems == nil {
		t.Fatalf("data.enums.enums.values min_items missing: %+v", valuesField)
	}
	c := &Checker{}
	c.validateValue([]any{}, valuesField, "enums[0].values")
	got := entityErrs(c)
	if !strings.Contains(got, "[schema.range]") || !strings.Contains(got, "0 items < min_items 1") {
		t.Fatalf("empty enum values not rejected: %v", c.errs)
	}
}
