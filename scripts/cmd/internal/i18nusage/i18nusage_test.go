package i18nusage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanCounts(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/platform/i18n/i18n.yaml", `id: platform.i18n
strings:
  - id: common.a
    texts: []
  - id: common.b
    texts: []
`)
	write(t, root, "contracts/features/x.yaml", `id: feature.x
refs:
  - platform.i18n.strings.common.a
  - platform.i18n.strings.common.a
  - platform.i18n.strings.common.b
`)
	usage, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := usage["common.a"]; len(got) != 1 || got[0].ID != "feature.x" || got[0].Count != 2 {
		t.Fatalf("common.a usage = %+v", got)
	}
	if got := usage["common.b"]; len(got) != 1 || got[0].ID != "feature.x" || got[0].Count != 1 {
		t.Fatalf("common.b usage = %+v", got)
	}
}

func TestSyncAndCheck(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/platform/i18n/i18n.yaml", `id: platform.i18n
strings:
  - id: common.a
    texts:
      - { locale: zh-CN, text: "a" }

  - id: common.b
    texts:
      - { locale: zh-CN, text: "b" }
`)
	write(t, root, "contracts/features/x.yaml", `id: feature.x
refs:
  - platform.i18n.strings.common.a
  - platform.i18n.strings.common.b
`)
	drift, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) == 0 {
		t.Fatal("missing used_by not reported")
	}
	changed, err := Sync(root)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("sync did not change the catalog")
	}
	drift, err = Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) != 0 {
		t.Fatalf("drift after sync: %v", drift)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/platform/i18n/i18n.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "used_by:") != 2 {
		t.Fatalf("used_by blocks missing:\n%s", b)
	}
}

func TestSyncRejectsOrphan(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/platform/i18n/i18n.yaml", `id: platform.i18n
strings:
  - id: common.a
    texts:
      - { locale: zh-CN, text: "a" }

  - id: common.orphan
    texts:
      - { locale: zh-CN, text: "x" }
`)
	write(t, root, "contracts/features/x.yaml", `id: feature.x
refs:
  - platform.i18n.strings.common.a
`)
	if _, err := Sync(root); err == nil || !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("orphan accepted: %v", err)
	}
}
