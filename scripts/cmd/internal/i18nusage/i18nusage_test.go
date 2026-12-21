package i18nusage

import (
	"os"
	"path/filepath"
	"regexp"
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
	write(t, root, "contracts/features/x.yaml", `id: feature.x
refs:
  - platform.i18n.common.strings.a
  - platform.i18n.common.strings.a
  - platform.i18n.common.strings.b
`)
	usage, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := usage["platform.i18n.common.strings.a"]; len(got) != 1 || got[0].ID != "feature.x" || got[0].Count != 2 {
		t.Fatalf("common.a usage = %+v", got)
	}
	if got := usage["platform.i18n.common.strings.b"]; len(got) != 1 || got[0].ID != "feature.x" || got[0].Count != 1 {
		t.Fatalf("common.b usage = %+v", got)
	}
}

func TestSyncAndCheck(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/platform/i18n/common.yaml", `id: platform.i18n.common
module: common
strings:
  - id: a
    texts:
      - { locale: zh-CN, text: "a" }

  - id: b
    texts:
      - { locale: zh-CN, text: "b" }
`)
	write(t, root, "contracts/features/x.yaml", `id: feature.x
refs:
  - platform.i18n.common.strings.a
  - platform.i18n.common.strings.b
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
	b, err := os.ReadFile(filepath.Join(root, "contracts/platform/i18n/common.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "used_by:") != 2 {
		t.Fatalf("used_by blocks missing:\n%s", b)
	}
}

func TestSyncRejectsOrphan(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/platform/i18n/common.yaml", `id: platform.i18n.common
module: common
strings:
  - id: a
    texts:
      - { locale: zh-CN, text: "a" }

  - id: orphan
    texts:
      - { locale: zh-CN, text: "x" }
`)
	write(t, root, "contracts/features/x.yaml", `id: feature.x
refs:
  - platform.i18n.common.strings.a
`)
	if _, err := Sync(root); err == nil || !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("orphan accepted: %v", err)
	}
}

func TestBaseStrings(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/platform/i18n/_base.yaml", `id: platform.i18n.base
default_locale: zh-CN
locales: [ zh-CN ]
fallback: zh-CN
formats: []
strings:
  - id: yes
    texts:
      - { locale: zh-CN, text: "是" }
`)
	write(t, root, "contracts/platform/errors/_base.yaml", `id: platform.errors.base
refs:
  - platform.i18n.base.strings.yes
`)
	catalog, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Texts["platform.i18n.base.strings.yes"]["zh-CN"] != "是" {
		t.Fatalf("base string not loaded: %+v", catalog.Texts)
	}
	drift, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drift) == 0 {
		t.Fatal("missing base used_by not reported")
	}
	if _, err := Sync(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/platform/i18n/_base.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "{ id: platform.errors.base, count: 1 }") {
		t.Fatalf("base used_by not written:\n%s", b)
	}
}

func TestScanSkipsProseCommentsAndSelf(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/platform/i18n/common.yaml", `id: platform.i18n.common
module: common
description: "self reference platform.i18n.common.strings.a"
strings:
  - id: a
    texts:
      - { locale: zh-CN, text: "a platform.i18n.common.strings.a" }
`)
	write(t, root, "contracts/features/x.yaml", `id: feature.x
summary: "platform.i18n.common.strings.a"
description: "platform.i18n.common.strings.a"
do_not:
  - "platform.i18n.common.strings.a"
# platform.i18n.common.strings.a
refs:
  - platform.i18n.common.strings.a
`)
	write(t, root, "contracts/features/y.yaml", `id: feature.y
# platform.i18n.common.strings.a
do_not:
  - "platform.i18n.common.strings.a"
`)
	usage, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	refs := usage["platform.i18n.common.strings.a"]
	if len(refs) != 1 || refs[0].ID != "feature.x" || refs[0].Count != 1 {
		t.Fatalf("prose/comment/self references counted: %+v", refs)
	}
	files, err := ScanFileReferences(root, I18nRefRe, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	foundDesc := false
	for _, file := range files {
		if file.FileID == "feature.x" && file.Counts["platform.i18n.common.strings.a"] >= 2 {
			foundDesc = true
		}
	}
	if !foundDesc {
		t.Fatalf("includeProse should scan description fields: %+v", files)
	}
}

func TestSameRefsIgnoresExactDuplicates(t *testing.T) {
	if !sameRefs([]Ref{{ID: "a", Count: 1}, {ID: "a", Count: 1}}, []Ref{{ID: "a", Count: 1}}) {
		t.Fatal("exact duplicate refs must compare equal to the canonical list")
	}
	if sameRefs([]Ref{{ID: "a", Count: 1}, {ID: "a", Count: 2}}, []Ref{{ID: "a", Count: 1}}) {
		t.Fatal("conflicting counts must still drift")
	}
}

func TestScanFileReferencesMultiScansBothPatternsInOnePass(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/features/x.yaml", `id: feature.x
refs:
  - platform.i18n.common.strings.a
  - platform.errors.common.errors.NOT_FOUND
`)
	got, err := ScanFileReferencesMulti(root, []*regexp.Regexp{ErrorRefRe, I18nRefRe}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0]) != 1 || len(got[1]) != 1 {
		t.Fatalf("multi scan result = %#v", got)
	}
	if got[0][0].Counts["platform.errors.common.errors.NOT_FOUND"] != 1 {
		t.Fatalf("error refs = %#v", got[0])
	}
	if got[1][0].Counts["platform.i18n.common.strings.a"] != 1 {
		t.Fatalf("i18n refs = %#v", got[1])
	}
}
