package check

import (
	"path/filepath"
	"strings"
	"testing"
)

const i18nProject = "defaults:\n  locale: zh-CN\n  locales: [ zh-CN, en ]\n  currency: CNY\n"

const i18nBase = `default_locale: zh-CN
locales: [ zh-CN, en ]
fallback: zh-CN
formats:
  - name: date
    kind: date
    locales:
      zh-CN: { pattern: "YYYY-MM-DD" }
      en: { pattern: "MM/DD/YYYY" }
  - name: datetime
    kind: datetime
    locales:
      zh-CN: { pattern: "YYYY-MM-DD HH:mm:ss" }
      en: { pattern: "MM/DD/YYYY h:mm A" }
  - name: integer
    kind: integer
    locales:
      zh-CN: { style: decimal, min_fraction_digits: 0, max_fraction_digits: 0, rounding: trunc, use_grouping: true, sign: auto }
      en: { style: decimal, min_fraction_digits: 0, max_fraction_digits: 0, rounding: trunc, use_grouping: true, sign: auto }
  - name: decimal_2
    kind: decimal
    locales:
      zh-CN: { style: decimal, min_fraction_digits: 2, max_fraction_digits: 2, rounding: half_up, use_grouping: true, sign: auto }
      en: { style: decimal, min_fraction_digits: 2, max_fraction_digits: 2, rounding: half_up, use_grouping: true, sign: auto }
strings:
  - id: common.yes
    texts:
      - { locale: zh-CN, text: "是" }
      - { locale: en, text: "Yes" }
    used_by:
      - { id: platform.errors.fixture, count: 1 }
  - id: common.selected_count
    texts:
      - { locale: zh-CN, text: "已选择 {count} 项" }
      - { locale: en, text: "{count} selected" }
    params:
      - { name: count, kind: integer, format: integer }
    used_by:
      - { id: platform.errors.fixture, count: 1 }
  - id: common.amount
    texts:
      - { locale: zh-CN, text: "金额：{amount}" }
      - { locale: en, text: "Amount: {amount}" }
    params:
      - { name: amount, kind: decimal, format: decimal_2 }
    used_by:
      - { id: platform.errors.fixture, count: 1 }
  - id: common.created_at
    texts:
      - { locale: zh-CN, text: "创建时间：{created_at}" }
      - { locale: en, text: "Created: {created_at}" }
    params:
      - { name: created_at, kind: datetime, format: datetime }
    used_by:
      - { id: platform.errors.fixture, count: 1 }
`

func runI18n(t *testing.T, doc, project string) []string {
	t.Helper()
	root := t.TempDir()
	writeCapFile(t, root, "contracts/project.yaml", project)
	writeCapFile(t, root, "contracts/platform/i18n/i18n.yaml", doc)
	writeCapFile(t, root, "contracts/platform/registry.yaml", `id: platform.registry
modules:
  common:
    summary: "common"
`)
	writeCapFile(t, root, "contracts/platform/errors/fixture.yaml", `id: platform.errors.fixture
refs:
  - platform.i18n.strings.common.yes
  - platform.i18n.strings.common.selected_count
  - platform.i18n.strings.common.amount
  - platform.i18n.strings.common.created_at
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
}

func TestI18nCatalog(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want string
		rule string
	}{
		{
			name: "unknown module",
			doc:  strings.Replace(i18nBase, "id: common.yes", "id: other.yes", 1),
			want: "module other is not in platform.registry.modules",
			rule: "i18n-module",
		},
		{
			name: "too few segments",
			doc:  strings.Replace(i18nBase, "id: common.yes", "id: yes", 1),
			want: "must be <module>.<business>",
			rule: "i18n-module",
		},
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
			doc:  strings.Replace(i18nBase, "format: integer", "format: short", 1),
			want: "format short is not in formats",
		},
		{
			name: "duplicate id",
			doc:  strings.Replace(i18nBase, "id: common.selected_count", "id: common.yes", 1),
			want: "duplicate string id common.yes",
		},
		{
			name: "string param with format",
			doc:  strings.Replace(i18nBase, "kind: integer, format: integer", "kind: string, format: integer", 1),
			want: "string param count must not declare format integer",
		},
		{
			name: "integer param without format",
			doc:  strings.Replace(i18nBase, "kind: integer, format: integer", "kind: integer", 1),
			want: "integer param count requires a format of kind integer",
		},
		{
			name: "integer param with date format",
			doc:  strings.Replace(i18nBase, "format: integer", "format: date", 1),
			want: "integer param count requires a format of kind integer, got date (date)",
		},
		{
			name: "datetime param with integer format",
			doc:  strings.Replace(i18nBase, "format: datetime", "format: integer", 1),
			want: "datetime param created_at requires a format of kind datetime, got integer (integer)",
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

func TestI18nModule(t *testing.T) {
	errs := runI18n(t, strings.Replace(i18nBase, "id: common.yes", "id: other.yes", 1), i18nProject)
	mustContainRule(t, errs, "i18n-module")
}

func TestI18nOwner(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/platform/i18n/i18n.yaml", i18nBase)
	writeCapFile(t, root, "contracts/platform/errors/fixture.yaml", `id: platform.errors.fixture
refs:
  - platform.i18n.strings.common.yes
`)
	writeCapFile(t, root, "contracts/features/pages/x.yaml", `id: feature.pages.x
refs:
  - platform.i18n.strings.common.yes
`)
	c := &Checker{root: root}
	c.checkI18nUsedBy("contracts/platform/i18n/i18n.yaml")
	mustContainRule(t, c.errs, "i18n-owner")
}

func TestI18nUsedBy(t *testing.T) {
	errs := runI18n(t, strings.Replace(i18nBase, "count: 1", "count: 2", 1), i18nProject)
	if !strings.Contains(strings.Join(errs, "\n"), "i18n-used-by") {
		t.Fatalf("used_by drift not reported: %v", errs)
	}
	mustContainRule(t, errs, "i18n-used-by")
}

func TestI18nFormats(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want string
		rule string
	}{
		{
			name: "missing date locale",
			doc:  strings.Replace(i18nBase, "      en: { pattern: \"MM/DD/YYYY\" }\n", "", 1),
			want: "formats[0] (date) locale en is missing",
		},
		{
			name: "unknown date locale",
			doc:  strings.Replace(i18nBase, "      en: { pattern: \"MM/DD/YYYY\" }\n", "      en: { pattern: \"MM/DD/YYYY\" }\n      fr: { pattern: \"DD/MM/YYYY\" }\n", 1),
			want: "formats[0] (date) locale fr is not in locales",
		},
		{
			name: "unknown date token",
			doc:  strings.Replace(i18nBase, "\"YYYY-MM-DD\"", "\"YYYY-MM-QQ\"", 1),
			want: "unknown token",
		},
		{
			name: "unknown datetime token",
			doc:  strings.Replace(i18nBase, "\"YYYY-MM-DD HH:mm:ss\"", "\"YYYY-MM-DD HH:mm:ss Q\"", 1),
			want: "unknown token",
		},
		{
			name: "number range",
			doc:  strings.Replace(i18nBase, "min_fraction_digits: 0, max_fraction_digits: 0", "min_fraction_digits: 1, max_fraction_digits: 0", 1),
			want: "min_fraction_digits 1 must be <= max_fraction_digits 0",
		},
		{
			name: "number missing rounding",
			doc:  strings.Replace(i18nBase, ", rounding: trunc", "", 1),
			want: "requires rounding for kind integer",
		},
		{
			name: "number with pattern",
			doc:  strings.Replace(i18nBase, "zh-CN: { style: decimal, min_fraction_digits: 0", "zh-CN: { pattern: \"0\", style: decimal, min_fraction_digits: 0", 1),
			want: "must not declare pattern for kind integer",
		},
		{
			name: "date with number field",
			doc:  strings.Replace(i18nBase, "zh-CN: { pattern: \"YYYY-MM-DD\" }", "zh-CN: { pattern: \"YYYY-MM-DD\", style: decimal }", 1),
			want: "must not declare style for kind date",
		},
		{
			name: "duplicate format name",
			doc:  strings.Replace(i18nBase, "  - name: datetime\n", "  - name: date\n", 1),
			want: "duplicate format name date",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := runI18n(t, tc.doc, i18nProject)
			if !strings.Contains(strings.Join(errs, "\n"), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, errs)
			}
			mustContainRule(t, errs, "i18n-formats")
		})
	}
}
