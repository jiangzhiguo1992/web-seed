package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type writerErrorCase struct {
	name string
	src  string
	run  func(path string) (bool, error)
	want string
}

func generatedWriterErrorCases() []writerErrorCase {
	return []writerErrorCase{
		{
			name: "nested-list malformed yaml",
			src:  "table: [\n",
			run: func(path string) (bool, error) {
				return syncNestedListFile(path, "table", "extends", "entities", []string{"data.entities.e"})
			},
			want: "yaml",
		},
		{
			name: "nested-list missing parent",
			src:  "id: data.tables.x\n",
			run: func(path string) (bool, error) {
				return syncNestedListFile(path, "table", "extends", "entities", []string{"data.entities.e"})
			},
			want: "missing table mapping",
		},
		{
			name: "nested-relation malformed yaml",
			src:  "model: [\n",
			run: func(path string) (bool, error) {
				return syncNestedRelationListFile(path, "model", "tables", "includes", []EntityRelation{{Field: "E", Entity: "data.entities.e", Cardinality: "one_to_one"}}, true)
			},
			want: "yaml",
		},
		{
			name: "nested-relation missing model",
			src:  "id: data.entities.x\n",
			run: func(path string) (bool, error) {
				return syncNestedRelationListFile(path, "model", "tables", "includes", nil, true)
			},
			want: "missing model mapping",
		},
		{
			name: "query-used-by malformed yaml",
			src:  "queries: [\n",
			run: func(path string) (bool, error) {
				return syncQueryUsedByFile(path, [][]string{{"cap.services.x.services.q.steps.load"}})
			},
			want: "yaml",
		},
		{
			name: "query-used-by missing queries",
			src:  "id: data.queries.q\n",
			run: func(path string) (bool, error) {
				return syncQueryUsedByFile(path, [][]string{{"cap.services.x.services.q.steps.load"}})
			},
			want: "missing queries[0]",
		},
		{
			name: "enum-fields malformed yaml",
			src:  "enums: [\n",
			run: func(path string) (bool, error) {
				return syncEnumFieldsFile(path, [][]string{{"cap.lifecycles.x"}}, [][]string{{"data.entities.x"}})
			},
			want: "yaml",
		},
		{
			name: "enum-fields missing enums",
			src:  "id: data.enums.x\n",
			run: func(path string) (bool, error) {
				return syncEnumFieldsFile(path, [][]string{{"cap.lifecycles.x"}}, [][]string{{"data.entities.x"}})
			},
			want: "missing enums[0]",
		},
		{
			name: "query-crud malformed yaml",
			src:  "crud: [\n",
			run: func(path string) (bool, error) {
				return syncQueryCRUDFile(path, sampleQueryCRUD())
			},
			want: "yaml",
		},
		{
			name: "query-crud non-mapping document",
			src:  "- not-a-mapping\n",
			run: func(path string) (bool, error) {
				return syncQueryCRUDFile(path, sampleQueryCRUD())
			},
			want: "top-level document must be a mapping",
		},
		{
			name: "query-table malformed yaml",
			src:  "queries: [\n",
			run: func(path string) (bool, error) {
				return syncQueryTableFieldsFile(path, []QueryTableFields{{ID: "q"}})
			},
			want: "yaml",
		},
		{
			name: "query-table missing tables",
			src:  "queries:\n  - id: q\n",
			run: func(path string) (bool, error) {
				return syncQueryTableFieldsFile(path, []QueryTableFields{{ID: "q"}})
			},
			want: "tables must be a list",
		},
		{
			name: "query-table count mismatch",
			src:  "queries:\n  - id: q\n    tables: []\n",
			run: func(path string) (bool, error) {
				return syncQueryTableFieldsFile(path, []QueryTableFields{{ID: "q"}, {ID: "q2"}})
			},
			want: "query count 1 does not match derived query count 2",
		},
		{
			name: "query-storage malformed yaml",
			src:  "queries: [\n",
			run: func(path string) (bool, error) {
				return syncQueryStorageFieldsFile(path, []QueryStorageFields{{ID: "q", Caches: []string{"data.storage.caches.redis.x"}}})
			},
			want: "yaml",
		},
		{
			name: "query-storage missing queries",
			src:  "id: data.queries.q\n",
			run: func(path string) (bool, error) {
				return syncQueryStorageFieldsFile(path, []QueryStorageFields{{ID: "q", Caches: []string{"data.storage.caches.redis.x"}}})
			},
			want: "missing queries[0]",
		},
		{
			name: "item-field block missing list",
			src:  "id: data.tables.x\n",
			run: func(path string) (bool, error) {
				return syncItemFieldBlock(path, "rules", "id", "r1", "used_by", []string{"cap.services.x.services.q.steps.load"})
			},
			want: "list rules not found",
		},
		{
			name: "item-field block missing item",
			src:  "rules:\n  - id: other\n",
			run: func(path string) (bool, error) {
				return syncItemFieldBlock(path, "rules", "id", "r1", "used_by", []string{"cap.services.x.services.q.steps.load"})
			},
			want: "item id=r1 not found",
		},
		{
			name: "item-field block unterminated flow",
			src:  "rules:\n  - { id: r1, foo: [\n",
			run: func(path string) (bool, error) {
				return syncItemFieldBlock(path, "rules", "id", "r1", "used_by", []string{"cap.services.x.services.q.steps.load"})
			},
			want: "unterminated flow mapping",
		},
	}
}

func TestGeneratedFieldWritersRejectInvalidInputWithoutWriting(t *testing.T) {
	for _, tc := range generatedWriterErrorCases() {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "x.yaml")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			changed, err := tc.run(path)
			if err == nil {
				t.Fatalf("expected error, got changed=%v", changed)
			}
			if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != tc.src {
				t.Fatalf("file modified on error:\n%s", got)
			}
			entries, readDirErr := os.ReadDir(filepath.Dir(path))
			if readDirErr != nil {
				t.Fatal(readDirErr)
			}
			for _, entry := range entries {
				if strings.HasPrefix(entry.Name(), ".graph-") {
					t.Fatalf("temporary file left on error: %s", entry.Name())
				}
			}
		})
	}
}

func TestGeneratedFieldWritersMissingFile(t *testing.T) {
	for _, tc := range generatedWriterErrorCases() {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "missing.yaml")
			_, err := tc.run(path)
			if err == nil || !os.IsNotExist(err) && !strings.Contains(err.Error(), "no such file") {
				t.Fatalf("missing file error = %v", err)
			}
		})
	}
}

func TestGeneratedFieldDriftRejectsMalformedYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	src := "queries: [\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := queryCRUDDrift(path, "x.yaml", sampleQueryCRUD()); err == nil {
		t.Fatal("queryCRUDDrift must reject malformed yaml")
	}
	if _, err := queryTableFieldsDrift(path, "x.yaml", []QueryTableFields{{ID: "q"}}); err == nil {
		t.Fatal("queryTableFieldsDrift must reject malformed yaml")
	}
	if _, err := queryStorageDrift(path, "x.yaml", []QueryStorageFields{{ID: "q"}}); err == nil {
		t.Fatal("queryStorageDrift must reject malformed yaml")
	}
	if msg, err := queryCRUDDrift(path, "x.yaml", sampleQueryCRUD()); err == nil || msg != "" {
		t.Fatalf("queryCRUDDrift expected error, got msg=%q err=%v", msg, err)
	}
}
