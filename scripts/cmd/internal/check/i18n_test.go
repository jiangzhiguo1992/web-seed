package check

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

const i18nProject = "defaults:\n  locale: zh-CN\n  locales: [ zh-CN, en ]\n  currency: CNY\n"

const i18nBase = `default_locale: zh-CN
locales: [ zh-CN, en ]
fallback: zh-CN
formats:
  - id: datetime
    kind: datetime
    locales:
      zh-CN: { pattern: "YYYY-MM-DD HH:mm:ss" }
      en: { pattern: "MM/DD/YYYY h:mm A" }
    used_by:
      - platform.i18n.common.strings.created_at
  - id: integer
    kind: integer
    locales:
      zh-CN: { style: decimal, min_fraction_digits: 0, max_fraction_digits: 0, rounding: trunc, use_grouping: true, sign: auto }
      en: { style: decimal, min_fraction_digits: 0, max_fraction_digits: 0, rounding: trunc, use_grouping: true, sign: auto }
    used_by:
      - platform.i18n.common.strings.selected_count
  - id: decimal_2
    kind: decimal
    locales:
      zh-CN: { style: decimal, min_fraction_digits: 2, max_fraction_digits: 2, rounding: half_up, use_grouping: true, sign: auto }
      en: { style: decimal, min_fraction_digits: 2, max_fraction_digits: 2, rounding: half_up, use_grouping: true, sign: auto }
    used_by:
      - platform.i18n.common.strings.amount

strings:
  - id: yes
    texts:
      - { locale: zh-CN, text: "是" }
      - { locale: en, text: "Yes" }
    used_by:
      - { id: platform.errors.common, count: 1 }
  - id: selected_count
    texts:
      - { locale: zh-CN, text: "已选择 {count} 项" }
      - { locale: en, text: "{count} selected" }
    params:
      - { name: count, kind: integer, format: formats.integer }
    used_by:
      - { id: platform.errors.common, count: 1 }
  - id: amount
    texts:
      - { locale: zh-CN, text: "金额：{amount}" }
      - { locale: en, text: "Amount: {amount}" }
    params:
      - { name: amount, kind: decimal, format: formats.decimal_2 }
    used_by:
      - { id: platform.errors.common, count: 1 }
  - id: created_at
    texts:
      - { locale: zh-CN, text: "创建时间：{created_at}" }
      - { locale: en, text: "Created: {created_at}" }
    params:
      - { name: created_at, kind: datetime, format: formats.datetime }
    used_by:
      - { id: platform.errors.common, count: 1 }
`

func splitI18n(doc string) (string, string) {
	idx := strings.Index(doc, "strings:\n")
	if idx < 0 {
		return doc, ""
	}
	return strings.TrimSuffix(doc[:idx], "\n"), doc[idx+len("strings:\n"):]
}

func runI18n(t *testing.T, doc, project string) []string {
	t.Helper()
	return runI18nWithOwner(t, doc, project, "common")
}

func runI18nWithOwner(t *testing.T, doc, project, owner string) []string {
	t.Helper()
	root := t.TempDir()
	copyMeta(t, root, "platform.i18n")
	writeCapFile(t, root, "contracts/project.yaml", project)
	base, stringsPart := splitI18n(doc)
	writeCapFile(t, root, "contracts/platform/i18n/_base.yaml", `id: platform.i18n.base
summary: "x"
schema_version: 1
stability: draft
do_not: []
`+base+"\nstrings: []\n")
	writeCapFile(t, root, "contracts/platform/i18n/common.yaml", `id: platform.i18n.common
summary: "x"
owner_module: platform.registry.modules.`+owner+`
schema_version: 1
stability: draft
do_not: []
strings:
`+stringsPart)
	writeCapFile(t, root, "contracts/platform/registry.yaml", `id: platform.registry
modules:
  common:
    summary: "common"
`)
	writeCapFile(t, root, "contracts/platform/errors/common.yaml", `id: platform.errors.common
module: common
refs:
  - platform.i18n.common.strings.yes
  - platform.i18n.common.strings.selected_count
  - platform.i18n.common.strings.amount
  - platform.i18n.common.strings.created_at
`)
	c := &Checker{root: root}
	c.checkI18n()
	return c.errs
}

func TestI18nRefs(t *testing.T) {
	if errs := runI18n(t, i18nBase, i18nProject); len(errs) != 0 {
		t.Fatalf("valid i18n rejected: %v", errs)
	}
	errs := runI18n(t, strings.Replace(i18nBase, "default_locale: zh-CN", "default_locale: fr-FR", 1), i18nProject)
	if !strings.Contains(strings.Join(errs, "\n"), "default_locale fr-FR is not in locales") {
		t.Fatalf("missing default locale error: %v", errs)
	}
	mustContainRule(t, errs, "i18n-refs")

	errs = runI18n(t, i18nBase, strings.Replace(i18nProject, "locale: zh-CN", "locale: en", 1))
	if !strings.Contains(strings.Join(errs, "\n"), "project.defaults.locale en must equal default_locale zh-CN") {
		t.Fatalf("project locale mismatch accepted: %v", errs)
	}
	mustContainRule(t, errs, "i18n-refs")

	errs = runI18n(t, strings.Replace(i18nBase, "fallback: zh-CN", "fallback: fr-FR", 1), i18nProject)
	if !strings.Contains(strings.Join(errs, "\n"), "fallback fr-FR is not in locales") {
		t.Fatalf("fallback outside locales accepted: %v", errs)
	}
	mustContainRule(t, errs, "i18n-refs")

	errs = runI18n(t, strings.Replace(i18nBase, "fallback: zh-CN", "fallback: en", 1), i18nProject)
	if !strings.Contains(strings.Join(errs, "\n"), "fallback en must equal default_locale zh-CN") {
		t.Fatalf("fallback != default_locale accepted: %v", errs)
	}
	mustContainRule(t, errs, "i18n-refs")
}

func TestI18nCatalog(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want string
		rule string
	}{
		{
			name: "missing locale",
			doc:  strings.Replace(i18nBase, "      - { locale: en, text: \"Yes\" }\n", "", 1),
			want: "missing locale en",
		},
		{
			name: "undeclared placeholder",
			doc:  strings.Replace(i18nBase, "已选择 {count} 项", "已选择 {total} 项", 1),
			want: "placeholder {total} is not declared",
		},
		{
			name: "unused param",
			doc:  strings.Replace(i18nBase, "已选择 {count} 项", "已选择", 1),
			want: "must use placeholder {count}",
		},
		{
			name: "format not registered",
			doc:  strings.Replace(i18nBase, "format: formats.integer", "format: formats.short", 1),
			want: "format formats.short is not in formats",
		},
		{
			name: "duplicate id",
			doc:  strings.Replace(i18nBase, "id: selected_count", "id: yes", 1),
			want: `duplicate "yes"`,
			rule: "schema.unique",
		},
		{
			name: "string param with format",
			doc:  strings.Replace(i18nBase, "kind: integer, format: formats.integer", "kind: string, format: formats.integer", 1),
			want: "string param count must not declare format formats.integer",
		},
		{
			name: "integer param without format",
			doc:  strings.Replace(i18nBase, "kind: integer, format: formats.integer", "kind: integer", 1),
			want: "integer param count requires a format of kind integer",
		},
		{
			name: "integer param with datetime format",
			doc:  strings.Replace(i18nBase, "format: formats.integer", "format: formats.datetime", 1),
			want: "integer param count requires a format of kind integer, got datetime (datetime)",
		},
		{
			name: "datetime param with integer format",
			doc:  strings.Replace(i18nBase, "format: formats.datetime", "format: formats.integer", 1),
			want: "datetime param created_at requires a format of kind datetime, got integer (integer)",
		},
		{
			name: "format value without formats prefix",
			doc:  strings.Replace(i18nBase, "format: formats.integer", "format: integer", 1),
			want: "does not match ^formats\\.[a-z][a-z0-9_]*$",
			rule: "schema.pattern",
		},
		{
			name: "format used_by missing string",
			doc:  strings.Replace(i18nBase, "    used_by:\n      - platform.i18n.common.strings.selected_count\n", "    used_by:\n      - platform.i18n.common.strings.amount\n", 1),
			want: "used_by string platform.i18n.common.strings.amount does not reference formats.integer",
			rule: "i18n-formats",
		},
		{
			name: "format used_by dangling string",
			doc:  strings.Replace(i18nBase, "      - platform.i18n.common.strings.selected_count\n", "      - platform.i18n.common.strings.selected_count\n      - platform.i18n.common.strings.ghost\n", 1),
			want: "used_by references unknown string platform.i18n.common.strings.ghost",
			rule: "i18n-formats",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := runI18n(t, tc.doc, i18nProject)
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, errs)
			}
			rule := tc.rule
			if rule == "" {
				rule = "i18n-catalog"
			}
			mustContainRule(t, errs, rule)
		})
	}
}

func TestI18nKindEnumsMatch(t *testing.T) {
	repoRoot, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := loadYAML(filepath.Join(repoRoot, "contracts/_meta/platform.i18n.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	kindEnum := func(field map[string]any, item string) []string {
		for _, raw := range asList(field["item_fields"]) {
			itemField, _ := asMap(raw)
			if name, _ := itemField["name"].(string); name == item {
				return stringList(itemField["enum"])
			}
		}
		return nil
	}
	var formatEnum, paramEnum []string
	for _, raw := range asList(doc["fields"]) {
		field, _ := asMap(raw)
		switch field["name"] {
		case "formats":
			formatEnum = kindEnum(field, "kind")
		case "strings":
			for _, rawItem := range asList(field["item_fields"]) {
				item, _ := asMap(rawItem)
				if name, _ := item["name"].(string); name == "params" {
					paramEnum = kindEnum(item, "kind")
				}
			}
		}
	}
	if len(formatEnum) == 0 || len(paramEnum) == 0 {
		t.Fatalf("kind enums missing: formats=%v params=%v", formatEnum, paramEnum)
	}
	if strings.Join(formatEnum, ",") != strings.Join(paramEnum, ",") {
		t.Fatalf("formats.kind %v != params.kind %v", formatEnum, paramEnum)
	}
}

func TestI18nFileRegistry(t *testing.T) {
	c := &Checker{}
	c.checkI18nFileRegistry(moduleSet{"account": true, "auth": true}, map[string]bool{"account": true})
	mustContainRule(t, c.errs, "i18n-file-registry")
}

func TestI18nOwnerModule(t *testing.T) {
	errs := runI18nWithOwner(t, i18nBase, i18nProject, "ghost")
	mustContainRule(t, errs, "i18n-owner-module")
	c := &Checker{}
	c.checkI18nOwnerModule("account.yaml", "account", "platform.registry.modules.common", moduleSet{"account": true, "common": true})
	if got := strings.Join(c.errs, "\n"); !strings.Contains(got, "must equal platform.registry.modules.account") {
		t.Fatalf("i18n owner stem mismatch not reported: %v", c.errs)
	}
}

func TestI18nOwner(t *testing.T) {
	root := t.TempDir()
	copyMeta(t, root, "platform.i18n")
	writeCapFile(t, root, "contracts/platform/i18n/_base.yaml", `id: platform.i18n.base
summary: "x"
schema_version: 1
stability: draft
do_not: []
default_locale: zh-CN
locales: [ zh-CN ]
fallback: zh-CN
formats: []
`)
	writeCapFile(t, root, "contracts/platform/i18n/common.yaml", `id: platform.i18n.common
summary: "x"
owner_module: platform.registry.modules.common
schema_version: 1
stability: draft
do_not: []
strings:
  - { id: yes, texts: [ { locale: zh-CN, text: "是" } ], used_by: [ { id: platform.errors.common, count: 1 }, { id: feature.pages.x, count: 1 } ] }
`)
	writeCapFile(t, root, "contracts/platform/errors/common.yaml", `id: platform.errors.common
refs:
  - platform.i18n.common.strings.yes
`)
	writeCapFile(t, root, "contracts/features/pages/x.yaml", `id: feature.pages.x
refs:
  - platform.i18n.common.strings.yes
`)
	c := &Checker{root: root}
	c.checkI18nUsedBy("contracts/platform/i18n")
	if len(c.errs) != 0 {
		t.Fatalf("broad i18n reference reported: %v", c.errs)
	}
}

func TestI18nUsedBy(t *testing.T) {
	errs := runI18n(t, strings.Replace(i18nBase, "count: 1", "count: 2", 1), i18nProject)
	if !strings.Contains(strings.Join(errs, "\n"), "i18n-used-by") {
		t.Fatalf("used_by drift not reported: %v", errs)
	}
	mustContainRule(t, errs, "i18n-used-by")
}

func TestI18nFilePlacement(t *testing.T) {
	c := &Checker{}
	c.checkI18nFilePlacement("x.yaml", "common", map[string]any{
		"owner_module": "platform.registry.modules.common",
		"strings":      []any{},
		"formats":      []any{},
	})
	mustContainRule(t, c.errs, "i18n-file-placement")
}

func TestI18nBaseStrings(t *testing.T) {
	c := &Checker{}
	seen := map[string]bool{}
	doc := map[string]any{"strings": []any{map[string]any{
		"id":    "yes",
		"texts": []any{map[string]any{"locale": "zh-CN", "text": "是"}},
	}}}
	if got := c.checkI18nStrings("_base.yaml", "_base", doc, map[string]bool{"zh-CN": true}, map[string]string{}, map[string]map[string]bool{}, seen); got != 1 {
		t.Fatalf("base string count = %d", got)
	}
	if !seen["platform.i18n.base.strings.yes"] {
		t.Fatalf("base string id not resolved: %v", seen)
	}
	if len(c.errs) != 0 {
		t.Fatalf("valid base string rejected: %v", c.errs)
	}
}

func TestI18nFormats(t *testing.T) {
	errs := runI18n(t, strings.Replace(i18nBase, `zh-CN: { pattern: "YYYY-MM-DD HH:mm:ss" }`, `zh-CN: { pattern: "BAD" }`, 1), i18nProject)
	mustContainRule(t, errs, "i18n-formats")
}

func TestI18nFormatMetaRequiresUsedBy(t *testing.T) {
	schema, _, err := contractspec.LoadSchemaByType(repoRoot(t), "platform.i18n")
	if err != nil {
		t.Fatal(err)
	}
	formats, ok := contractspec.FindField(schema.Fields, "formats")
	if !ok {
		t.Fatal("platform.i18n formats missing")
	}
	if _, ok := contractspec.FindField(formats.ItemFields, "name"); ok {
		t.Fatal("formats item still declares name")
	}
	id, ok := contractspec.FindField(formats.ItemFields, "id")
	if !ok || !id.Required {
		t.Fatalf("formats.id must be required: %+v", id)
	}
	usedBy, ok := contractspec.FindField(formats.ItemFields, "used_by")
	if !ok || !usedBy.Required {
		t.Fatalf("formats.used_by must be required: %+v", usedBy)
	}
	if n, ok := toInt(usedBy.MinItems); !ok || n != 1 {
		t.Fatalf("formats.used_by min_items = %v, want 1", usedBy.MinItems)
	}
	if !strings.HasPrefix(usedBy.Pattern, "^platform\\.i18n\\.") {
		t.Fatalf("formats.used_by pattern = %q, want strings full id path", usedBy.Pattern)
	}
}

func TestI18nUnusedFormatRejected(t *testing.T) {
	doc := strings.Replace(i18nBase, "strings:\n", `  - id: unused
    kind: date
    locales:
      zh-CN: { pattern: "YYYY" }
      en: { pattern: "YYYY" }
    used_by:
      - platform.i18n.common.strings.yes
strings:
`, 1)
	errs := runI18n(t, doc, i18nProject)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "is not referenced by any strings.params.format") || !strings.Contains(got, "does not reference formats.unused") {
		t.Fatalf("unused format drift not reported: %v", errs)
	}
	mustContainRule(t, errs, "i18n-formats")
}

func TestI18nFormatUsedByDuplicateOwnedBySchema(t *testing.T) {
	doc := strings.Replace(i18nBase,
		"    used_by:\n      - platform.i18n.common.strings.created_at\n",
		"    used_by:\n      - platform.i18n.common.strings.created_at\n      - platform.i18n.common.strings.created_at\n", 1)
	errs := runI18n(t, doc, i18nProject)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "platform.i18n.common.strings.created_at"`) {
		t.Fatalf("duplicate format used_by must be owned by schema.unique: %v", errs)
	}
	if strings.Contains(got, "[i18n-formats]") {
		t.Fatalf("duplicate format used_by must not also report i18n-formats: %v", errs)
	}
}

func TestI18nStringUsedByDuplicateOwnedBySchema(t *testing.T) {
	doc := strings.Replace(i18nBase,
		"    used_by:\n      - { id: platform.errors.common, count: 1 }\n  - id: selected_count",
		"    used_by:\n      - { id: platform.errors.common, count: 1 }\n      - { id: platform.errors.common, count: 1 }\n  - id: selected_count", 1)
	errs := runI18n(t, doc, i18nProject)
	got := strings.Join(errs, "\n")
	if !strings.Contains(got, "[schema.unique]") || !strings.Contains(got, `duplicate "platform.errors.common"`) {
		t.Fatalf("duplicate string used_by must be owned by schema.unique: %v", errs)
	}
	if strings.Contains(got, "[i18n-used-by]") {
		t.Fatalf("duplicate string used_by must not also report i18n-used-by drift: %v", errs)
	}
}
