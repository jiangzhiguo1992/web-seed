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
    kind: wire
    i18n: platform.i18n.account.strings.x
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	refs := []i18nusage.Ref{{ID: "cap.protocols.http.account", Count: 1}}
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
	want := "    used_by:\n      - { id: cap.protocols.http.account, count: 1 }\n"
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

func TestSyncErrorUsedByWritesBase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.yaml")
	body := `errors:
  - id: COMMON_INTERNAL
    kind: wire
    i18n: platform.i18n.base.strings.internal
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncErrorUsedBy(path, "COMMON_INTERNAL", []i18nusage.Ref{{ID: "cap.protocols.http.account", Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("COMMON_* must get used_by")
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "- { id: cap.protocols.http.account, count: 1 }") {
		t.Fatalf("COMMON_* used_by missing:\n%s", got)
	}
}

func TestSyncErrorUsedByPreservesBlankLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.yaml")
	body := `errors:
  - id: ACCOUNT_X
    kind: wire
    i18n: platform.i18n.account.strings.x
    used_by:
      - { id: cap.protocols.http.account, count: 1 }

  - id: ACCOUNT_Y
    kind: wire
    i18n: platform.i18n.account.strings.y
    used_by:
      - { id: cap.protocols.http.account, count: 1 }
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := syncErrorUsedBy(path, "ACCOUNT_X", []i18nusage.Ref{{ID: "cap.protocols.http.account", Count: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("unchanged used_by must not rewrite formatting")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Fatalf("blank line not preserved:\n%s", got)
	}
}
