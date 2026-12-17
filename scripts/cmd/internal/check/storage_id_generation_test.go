package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

func TestStorageIDGenerationSchemaOrderAndDefault(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := contractspec.LoadSchemaByType(root, "data.storage")
	if err != nil {
		t.Fatal(err)
	}
	methodsIdx, tablesIdx := -1, -1
	var tables Field
	for i, field := range schema.Fields {
		switch field.Name {
		case "id_generation_methods":
			methodsIdx = i
		case "tables":
			tablesIdx = i
			tables = field
		}
	}
	if methodsIdx < 0 || tablesIdx < 0 {
		t.Fatalf("id_generation_methods or tables field missing: methods=%d tables=%d", methodsIdx, tablesIdx)
	}
	if methodsIdx > tablesIdx {
		t.Fatalf("id_generation_methods must be declared before tables, got indexes %d and %d", methodsIdx, tablesIdx)
	}
	methodsField := schema.Fields[methodsIdx]
	if !methodsField.Required || !methodsField.Unique || methodsField.Pattern == "" {
		t.Fatalf("id_generation_methods must be required, unique and patterned: %#v", methodsField)
	}
	if gen, ok := contractspec.FindField(tables.ItemFields, "id_generation"); !ok {
		t.Fatal("tables item field id_generation missing")
	} else if gen.Default != "auto_increment" {
		t.Fatalf("id_generation default = %#v, want auto_increment", gen.Default)
	}
}

func TestStorageIDGenerationContract(t *testing.T) {
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := loadYAML(filepath.Join(root, "contracts/data/storage.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	methods := stringSet(asList(doc["id_generation_methods"]))
	for _, want := range []string{
		"auto_increment", "database_sequence", "snowflake", "segment",
		"uuid_v7", "nanoid", "objectid",
	} {
		if !methods[want] {
			t.Fatalf("id_generation_methods missing %q: %v", want, sortedStringSetKeys(methods))
		}
	}
	rawTables, ok := asMap(doc["tables"])
	if !ok {
		t.Fatal("storage tables must be a map")
	}
	normal, archives := 0, 0
	for _, engine := range sortedAnyKeys(rawTables) {
		databases, ok := asMap(rawTables[engine])
		if !ok {
			t.Fatalf("tables.%s must be a map keyed by database", engine)
		}
		for _, database := range sortedAnyKeys(databases) {
			entries, ok := asMap(databases[database])
			if !ok {
				t.Fatalf("tables.%s.%s must be a map", engine, database)
			}
			for _, key := range sortedAnyKeys(entries) {
				entry, ok := asMap(entries[key])
				if !ok {
					t.Fatalf("tables.%s.%s.%s must be an object", engine, database, key)
				}
				if _, isArchive := entry["archive_of"]; isArchive {
					archives++
					if _, exists := entry["id_generation"]; exists {
						t.Fatalf("tables.%s.%s.%s is an archive and must not declare id_generation", engine, database, key)
					}
					continue
				}
				normal++
				gen, ok := entry["id_generation"].(string)
				if !ok || gen == "" {
					t.Fatalf("tables.%s.%s.%s must declare id_generation", engine, database, key)
				}
				if !methods[gen] {
					t.Fatalf("tables.%s.%s.%s id_generation %q is not in id_generation_methods", engine, database, key, gen)
				}
				if gen != "auto_increment" {
					t.Fatalf("tables.%s.%s.%s id_generation = %q, want default auto_increment", engine, database, key, gen)
				}
			}
		}
	}
	if normal == 0 || archives == 0 {
		t.Fatalf("storage contract fixture must contain normal and archive entries, got %d normal and %d archive", normal, archives)
	}
}

func TestStorageIDGenerationRule(t *testing.T) {
	root := t.TempDir()
	writeStorage(t, root, `id: data.storage
summary: "x"
schema_version: 1
stability: draft
do_not: []
supported_engines: [postgres]
id_generation_methods: [auto_increment, snowflake]
tables:
  postgres:
    webseed:
      x: { table: data.tables.x, id_generation: auto_increment, description: "x" }
      y: { table: data.tables.y, id_generation: snowflake, description: "y" }
      z: { table: data.tables.z, description: "z" }
      w: { table: data.tables.w, id_generation: bogus, description: "w" }
      x_archive: { archive_of: data.tables.x, id_generation: auto_increment, description: "x archive", promotable: false, age_by: created_at, after_unit: days, after: 30 }
`)
	tableIDs := map[string]string{}
	tableDocs := map[string]map[string]any{}
	tableColumns := map[string]map[string]columnMeta{}
	for _, name := range []string{"x", "y", "z", "w"} {
		id := "data.tables." + name
		tableIDs[id] = name + ".yaml"
		tableDocs[id] = map[string]any{"summary": name}
		tableColumns[id] = map[string]columnMeta{
			"id":         {typ: "integer", primaryKey: true},
			"created_at": {typ: "timestamp"},
			"updated_at": {typ: "timestamp"},
		}
	}
	c := &Checker{
		root:         root,
		baseID:       "data.tables.base",
		tableDocs:    tableDocs,
		tableColumns: tableColumns,
	}
	c.checkStorage(tableIDs, nil)
	got := strings.Join(c.errs, "\n")
	for _, want := range []string{
		`tables.postgres.webseed.z: id_generation is required for normal entries`,
		`tables.postgres.webseed.w: id_generation "bogus" is not declared in id_generation_methods`,
		`tables.postgres.webseed.x_archive: field "id_generation" is not allowed for archive entries`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	mustContainRule(t, c.errs, "storage-id-generation")
	mustContainRule(t, c.errs, "storage-archive-fields")
	if strings.Contains(got, "tables.postgres.webseed.x:") || strings.Contains(got, "tables.postgres.webseed.y:") {
		t.Fatalf("valid normal entries reported: %s", got)
	}
}
