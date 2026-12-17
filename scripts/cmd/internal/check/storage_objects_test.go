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
	engines := stringSet(asList(doc["supported_object_engines"]))
	if !engines["huawei_obs"] {
		t.Fatalf("supported_object_engines must include huawei_obs: %v", sortedStringSetKeys(engines))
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
		if _, exists := entry["key_prefix"]; exists {
			t.Fatalf("objects.huawei_obs.%s.attachment must not declare key_prefix", bucket)
		}
		want := map[string]string{
			"table":               "data.tables.attachment",
			"key_column":          "data.tables.attachment.columns.object_key",
			"filename_column":     "data.tables.attachment.columns.original_name",
			"content_type_column": "data.tables.attachment.columns.content_type",
			"size_column":         "data.tables.attachment.columns.size_bytes",
			"checksum_column":     "data.tables.attachment.columns.sha256",
			"visibility_column":   "data.tables.attachment.columns.visibility",
			"checksum_algorithm":  "sha256",
			"storage_class":       "standard",
			"encryption":          "sse_obs",
			"versioning":          "disabled",
		}
		for field, expected := range want {
			if got, _ := entry[field].(string); got != expected {
				t.Fatalf("objects.huawei_obs.%s.attachment.%s = %q, want %q", bucket, field, got, expected)
			}
		}
		if got, _ := toInt(entry["max_bytes"]); got != 10485760 {
			t.Fatalf("objects.huawei_obs.%s.attachment.max_bytes = %v, want 10485760", bucket, entry["max_bytes"])
		}
		if lock, ok := entry["object_lock"].(bool); !ok || lock {
			t.Fatalf("objects.huawei_obs.%s.attachment.object_lock = %v, want false", bucket, entry["object_lock"])
		}
		presign, ok := asMap(entry["presign"])
		if !ok {
			t.Fatalf("objects.huawei_obs.%s.attachment.presign missing", bucket)
		}
		if upload, _ := toInt(presign["upload_ttl_seconds"]); upload != 900 {
			t.Fatalf("presign.upload_ttl_seconds = %v, want 900", presign["upload_ttl_seconds"])
		}
		if download, _ := toInt(presign["download_ttl_seconds"]); download != 300 {
			t.Fatalf("presign.download_ttl_seconds = %v, want 300", presign["download_ttl_seconds"])
		}
		if maxTTL, _ := toInt(presign["max_ttl_seconds"]); maxTTL != 3600 {
			t.Fatalf("presign.max_ttl_seconds = %v, want 3600", presign["max_ttl_seconds"])
		}
		multipart, ok := asMap(entry["multipart"])
		if !ok {
			t.Fatalf("objects.huawei_obs.%s.attachment.multipart missing", bucket)
		}
		if threshold, _ := toInt(multipart["threshold_bytes"]); threshold != 8388608 {
			t.Fatalf("multipart.threshold_bytes = %v, want 8388608", multipart["threshold_bytes"])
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
	writeCapFile(t, root, "contracts/data/storage.yaml", body)
	columns := map[string]columnMeta{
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
	body := `supported_engines: [postgres]
supported_cache_engines: [redis]
supported_object_engines: [huawei_obs, minio]
not_supported_topologies: [huawei_obs]
id_generation_methods: [auto_increment]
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
        key_column: data.tables.attachment.columns.object_key
        filename_column: data.tables.attachment.columns.original_name
        content_type_column: data.tables.attachment.columns.content_type
        size_column: data.tables.attachment.columns.size_bytes
        checksum_column: data.tables.attachment.columns.sha256
        visibility_column: data.tables.attachment.columns.visibility
        checksum_algorithm: sha256
        max_bytes: 100
        allowed_content_types: [ "image/*", "bad" ]
        presign: { upload_ttl_seconds: 100, max_ttl_seconds: 50 }
        multipart: { threshold_bytes: 30, part_size_bytes: 40, max_parts: 2 }
        lifecycle: { noncurrent_version_after_days: 7 }
        bogus: 1
  ghost:
    webseed:
      other: { table: data.tables.attachment, description: "x", key_column: data.tables.attachment.columns.object_key }
`
	root, c := storageObjectTestRoot(t, body)
	_ = root
	c.checkStorage(map[string]string{"data.tables.attachment": "attachment.yaml"}, nil)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[storage-object-engine]", "objects.minio is required", "objects.ghost is not a supported object engine",
		"huawei_obs cannot be both supported and not_supported",
		"[storage-object-fields]", `field "bogus" is not allowed for object entries`,
		"[storage-object-policy]", "allowed_content_types item \"bad\" must be MIME type/subtype",
		"max_ttl_seconds must not be less than upload/download TTL",
		"threshold_bytes must not be less than part_size_bytes",
		"part_size_bytes * max_parts must cover max_bytes",
		"noncurrent_version_after_days requires versioning enabled or suspended",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "key_prefix") {
		t.Fatalf("legacy key_prefix still referenced: %s", got)
	}
}

func TestStorageObjectPolicyAndBucketEdges(t *testing.T) {
	body := `supported_engines: [postgres]
supported_cache_engines: [redis]
supported_object_engines: [huawei_obs]
id_generation_methods: [auto_increment]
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
        key_column: data.tables.attachment.columns.object_key
        max_bytes: 100
        presign: { upload_ttl_seconds: 100 }
        multipart: { threshold_bytes: 200, part_size_bytes: 10, max_parts: 2 }
    Bad_Bucket:
      attachment:
        table: data.tables.attachment
        description: "x"
        key_column: data.tables.attachment.columns.object_key
`
	_, c := storageObjectTestRoot(t, body)
	c.checkStorage(map[string]string{"data.tables.attachment": "attachment.yaml"}, nil)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"bucket name must match",
		"max_ttl_seconds is required when upload/download TTL is declared",
		"threshold_bytes must not exceed max_bytes",
		"part_size_bytes * max_parts must cover max_bytes",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestStorageObjectColumnMappingErrors(t *testing.T) {
	body := `supported_engines: [postgres]
supported_cache_engines: [redis]
supported_object_engines: [huawei_obs]
id_generation_methods: [auto_increment]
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
        key_column: data.tables.attachment.columns.missing
        filename_column: data.tables.attachment.columns.object_key
        content_type_column: data.tables.attachment.columns.original_name
        size_column: data.tables.attachment.columns.content_type
        checksum_algorithm: sha256
    webseed-staging:
      missing_table:
        table: data.tables.nope
        description: "x"
        key_column: data.tables.attachment.columns.object_key
`
	_, c := storageObjectTestRoot(t, body)
	c.checkStorage(map[string]string{"data.tables.attachment": "attachment.yaml"}, nil)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		"[storage-object-registry]",
		"key_column data.tables.attachment.columns.missing is not a column of data.tables.attachment",
		"data.tables.nope is not a registered authority table",
		"[storage-object-policy]", "checksum_algorithm is only allowed with checksum_column",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}
