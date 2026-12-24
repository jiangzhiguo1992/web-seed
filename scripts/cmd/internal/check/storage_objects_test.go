package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestStorageObjectsContractBinding(t *testing.T) {
	root := repoRoot(t)
	doc, err := loadYAML(filepath.Join(root, "contracts/data/storage.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	engines := stringSet(asList(doc["supported_objects"]))
	if !engines["huawei_obs"] {
		t.Fatalf("supported_objects must include huawei_obs: %v", sortedStringSetKeys(engines))
	}
	objects, ok := asMap(doc["objects"])
	if !ok {
		t.Fatal("storage.objects missing")
	}
	obs, ok := asMap(objects["huawei_obs"])
	if !ok {
		t.Fatal("storage.objects.huawei_obs missing")
	}
	for _, bucket := range []string{"webseed", "webseed-staging"} {
		bucketObjects, ok := asMap(obs[bucket])
		if !ok {
			t.Fatalf("storage.objects.huawei_obs.%s missing", bucket)
		}
		entry, ok := asMap(bucketObjects["attachment"])
		if !ok {
			t.Fatalf("storage.objects.huawei_obs.%s.attachment missing", bucket)
		}
		if got, _ := entry["table"].(string); got != "data.tables.attachment" {
			t.Fatalf("objects.huawei_obs.%s.attachment.table = %q", bucket, got)
		}
		if got, _ := toInt(entry["max_bytes"]); got != 10485760 {
			t.Fatalf("objects.huawei_obs.%s.attachment.max_bytes = %v, want 10485760", bucket, entry["max_bytes"])
		}
		allowed, ok := asList2(entry["allowed_types"])
		if !ok || len(allowed) != 1 || allowed[0] != "*/*" {
			t.Fatalf("objects.huawei_obs.%s.attachment.allowed_types = %v, want [*/*]", bucket, entry["allowed_types"])
		}
		if got, _ := toInt(entry["url_ttl_min"]); got != 60 {
			t.Fatalf("objects.huawei_obs.%s.attachment.url_ttl_min = %v, want 60", bucket, entry["url_ttl_min"])
		}
		if _, exists := entry["obj_expire_days"]; exists {
			t.Fatalf("objects.huawei_obs.%s.attachment.obj_expire_days must be omitted for unlimited retention", bucket)
		}
		for _, removed := range []string{
			"versioning", "object_lock", "key_prefix", "key_column", "filename_column",
			"content_type_column", "size_column", "visibility_column", "checksum_column",
			"checksum_algorithm", "min_bytes", "allowed_content_types", "presign", "multipart", "lifecycle",
		} {
			if _, exists := entry[removed]; exists {
				t.Fatalf("objects.huawei_obs.%s.attachment must not declare %s", bucket, removed)
			}
		}
	}
}

func TestStorageObjectFieldSetMatchesMeta(t *testing.T) {
	root := repoRoot(t)
	schema, _, err := contractspec.LoadSchemaByType(root, "data.storage")
	if err != nil {
		t.Fatal(err)
	}
	objects, ok := contractspec.FindField(schema.Fields, "objects")
	if !ok {
		t.Fatal("meta data.storage missing objects field")
	}
	names := fieldNameSet(objects.ItemFields)
	for name := range storageObjectFields {
		if !names[name] {
			t.Fatalf("meta objects missing field %q", name)
		}
	}
	for name := range names {
		if !storageObjectFields[name] {
			t.Fatalf("meta objects declares unknown field %q", name)
		}
	}
	c := &Checker{}
	c.checkStorageFieldSubset(schema)
	if len(c.errs) != 0 {
		t.Fatalf("storage field subset out of sync: %v", c.errs)
	}
}

func storageObjectTestRoot(t *testing.T, body string) (string, *Checker) {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, root, "contracts/data/storage.yaml", body)
	columns := map[string]columnMeta{
		"id":            {typ: "_types.basics.integer.64", primaryKey: true},
		"created_at":    {typ: "_types.basics.timestamp.long"},
		"object_key":    {typ: "_types.basics.string"},
		"original_name": {typ: "_types.basics.string"},
		"content_type":  {typ: "_types.basics.string"},
		"size_bytes":    {typ: "_types.basics.integer.64"},
		"sha256":        {typ: "_types.basics.string"},
		"visibility":    {typ: "_types.basics.integer.32"},
	}
	return root, &Checker{
		root:      root,
		baseID:    "data.tables.base",
		tableDocs: map[string]map[string]any{"data.tables.attachment": {"summary": "x"}},
		tableColumns: map[string]map[string]columnMeta{
			"data.tables.attachment": columns,
		},
	}
}

func TestStorageObjectRules(t *testing.T) {
	body := `supported_tables: [postgres]
supported_caches: [redis]
supported_objects: [huawei_obs, minio]
id_generations: [auto_increment]
tables:
  postgres:
    webseed:
      attachment: { table: data.tables.attachment, id_generation: auto_increment, description: "x" }
objects:
  huawei_obs:
    webseed:
      attachment:
        table: data.tables.attachment
        description: "x"
        max_bytes: 0
        allowed_types: [ "image/*", "bad" ]
        url_ttl_min: 0
        obj_expire_days: 0
        checksum_algorithm: sha256
        bogus: 1
  ghost:
    webseed:
      other: { table: data.tables.attachment, description: "x" }
`
	_, c := storageObjectTestRoot(t, body)
	c.checkStorage(map[string]string{"data.tables.attachment": "attachment.yaml"}, nil)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[storage-object-engine]", "objects.minio is required", "objects.ghost is not a supported object engine",
		"[storage-object-fields]", `field "bogus" is not allowed for object entries`,
		`field "checksum_algorithm" is not allowed for object entries`,
		"[storage-object-policy]", "max_bytes must be >= 1",
		"allowed_types item \"bad\" must be MIME type/subtype",
		"url_ttl_min must be >= 1",
		"obj_expire_days must be >= 1",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "supported and not_supported") {
		t.Fatalf("removed not_supported_topologies check still emitted: %s", got)
	}
}

func TestStorageObjectPolicyAndBucketEdges(t *testing.T) {
	body := `supported_tables: [postgres]
supported_caches: [redis]
supported_objects: [huawei_obs]
id_generations: [auto_increment]
tables:
  postgres:
    webseed:
      attachment: { table: data.tables.attachment, id_generation: auto_increment, description: "x" }
objects:
  huawei_obs:
    webseed:
      attachment:
        table: data.tables.attachment
        description: "x"
        max_bytes: 100
        allowed_types: [ ]
        url_ttl_min: 5
        obj_expire_days: 30
    Bad_Bucket:
      attachment:
        table: data.tables.attachment
        description: "x"
        max_bytes: 100
        allowed_types: [ "Image/*" ]
`
	_, c := storageObjectTestRoot(t, body)
	c.checkStorage(map[string]string{"data.tables.attachment": "attachment.yaml"}, nil)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"bucket name must match",
		"allowed_types must be a non-empty list",
		"allowed_types item \"Image/*\" must be MIME type/subtype",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestStorageObjectGenericColumnMapping(t *testing.T) {
	body := `supported_tables: [postgres]
supported_caches: [redis]
supported_objects: [huawei_obs]
id_generations: [auto_increment]
tables:
  postgres:
    webseed:
      attachment: { table: data.tables.attachment, id_generation: auto_increment, description: "x" }
objects:
  huawei_obs:
    webseed:
      attachment:
        table: data.tables.attachment
        description: "x"
        max_bytes: 100
        allowed_types: [ "*/*" ]
`
	_, c := storageObjectTestRoot(t, body)
	c.tableColumns["data.tables.attachment"]["size_bytes"] = columnMeta{typ: "_types.basics.string"}
	delete(c.tableColumns["data.tables.attachment"], "sha256")
	c.checkStorage(map[string]string{"data.tables.attachment": "attachment.yaml"}, nil)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[storage-object-registry]",
		"generic metadata column sha256 is missing from data.tables.attachment",
		"generic metadata column size_bytes on data.tables.attachment must be integer, got string",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
