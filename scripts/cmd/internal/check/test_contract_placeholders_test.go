package check

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTestContractPlaceholders 锁定尚未实现的 test 契约：contracts/test
// 仅允许保留占位目录和 .gitkeep，不得出现 test.*.yaml 的 _meta 模板或索引条目。
func TestTestContractPlaceholders(t *testing.T) {
	root := repoRoot(t)
	testPlaceholders := filepath.Join(root, "contracts/test")
	if _, err := os.Stat(testPlaceholders); err != nil {
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	} else if err := filepath.WalkDir(testPlaceholders, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || entry.Name() == ".gitkeep" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		t.Errorf("%s must not exist while test contracts are not implemented; contracts/test only allows .gitkeep placeholders", filepath.ToSlash(rel))
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	matches, err := filepath.Glob(filepath.Join(root, "contracts/_meta/test.*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("test meta contracts must stay removed: %v", matches)
	}

	body, err := os.ReadFile(filepath.Join(root, "contracts/index.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "id: test.") {
		t.Fatal("contracts/index.yaml must not reintroduce test entries")
	}
}
