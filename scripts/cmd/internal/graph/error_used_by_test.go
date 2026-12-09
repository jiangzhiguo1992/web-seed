package graph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
)

func TestSyncErrorUsedByBlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.yaml")
	body := `errors:
  - id: ACCOUNT_X
    exposure: wire
    i18n: platform.i18n.account.x
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	refs := []i18nusage.Ref{{ID: "cap.protocols.http.account.paths./admin.get", Count: 1}}
	changed, err := syncErrorUsedBy(path, "ACCOUNT_X", refs)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected used_by write")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "    used_by:\n      - id: cap.protocols.http.account.paths./admin.get\n        count: 1\n"
	if !strings.Contains(string(got), want) {
		t.Fatalf("missing block used_by:\n%s", got)
	}
	changed, err = syncErrorUsedBy(path, "ACCOUNT_X", refs)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("second write must be idempotent")
	}
}

func TestSyncErrorUsedBySkipsCommon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.yaml")
	body := `errors:
  - id: COMMON_INTERNAL
    exposure: wire
    i18n: platform.i18n.common.internal
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncErrorUsedBy(path, "COMMON_INTERNAL", []i18nusage.Ref{{ID: "cap.protocols.http.account.paths./admin.get", Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("COMMON_* must not get used_by")
	}
	got, _ := os.ReadFile(path)
	if strings.Contains(string(got), "used_by") {
		t.Fatalf("COMMON_* used_by written:\n%s", got)
	}
}
