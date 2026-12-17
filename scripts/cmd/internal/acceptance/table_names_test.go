package acceptance

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadTableNamesIncludesStorageIDs(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("contracts/data/tables/account.yaml", `id: data.tables.account
table: { name: accounts }
`)
	write("contracts/data/storage.yaml", `id: data.storage
tables:
  postgres:
    webseed:
      account: { table: data.tables.account, description: "账号主表" }
`)
	got, err := LoadTableNames(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"data.tables.account", "data.storage.tables.postgres.webseed.account"} {
		if got[id] != "accounts" {
			t.Fatalf("%s = %q, want accounts", id, got[id])
		}
	}
}
