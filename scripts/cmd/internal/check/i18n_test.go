package check

import (
	"strings"
	"testing"
)

func TestI18nRefs(t *testing.T) {
	root := t.TempDir()
	writeCapFile(t, root, "contracts/project.yaml", "defaults:\n  locales: [ zh-CN, en ]\n  currency: CNY\n")
	writeCapFile(t, root, "contracts/platform/i18n/i18n.yaml", `default_locale: zh-CN
locales: [ zh-CN, en ]
fallback: zh-CN
formats: { currency: CNY }
completeness: { required_locales: [ zh-CN, en ] }
`)
	c := &Checker{root: root}
	c.checkI18n()
	if len(c.errs) != 0 {
		t.Fatalf("valid i18n rejected: %v", c.errs)
	}
	c.errs = nil
	writeCapFile(t, root, "contracts/platform/i18n/i18n.yaml", strings.Replace(`default_locale: zh-CN
locales: [ zh-CN, en ]
fallback: zh-CN
formats: { currency: CNY }
completeness: { required_locales: [ zh-CN, en ] }
`, "zh-CN", "fr-FR", 1))
	c = &Checker{root: root}
	c.checkI18n()
	if !strings.Contains(strings.Join(c.errs, "\n"), "default_locale") {
		t.Fatalf("missing default locale error: %v", c.errs)
	}
	mustContainRule(t, c.errs, "i18n-refs")
}
