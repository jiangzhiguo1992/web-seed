// i18n.go 校验 platform.i18n 与 project/locale 文件一致。
package check

import (
	"os"
	"path/filepath"
)

func (c *Checker) checkI18n() {
	path := filepath.Join(c.root, "contracts/platform/i18n/i18n.yaml")
	doc, err := loadYAML(path)
	if err != nil {
		return
	}
	rel := relPath(c.root, path)
	locales := map[string]bool{}
	for _, raw := range asList(doc["locales"]) {
		if name, _ := raw.(string); name != "" {
			locales[name] = true
		}
	}
	for _, key := range []string{"default_locale", "fallback"} {
		name, _ := doc[key].(string)
		if name != "" && !locales[name] {
			c.rulef("i18n-refs", "%s: %s %s is not in locales", rel, key, name)
		}
	}
	completeness, _ := asMap(doc["completeness"])
	for _, raw := range asList(completeness["required_locales"]) {
		name, _ := raw.(string)
		if name != "" && !locales[name] {
			c.rulef("i18n-refs", "%s: required_locales %s is not in locales", rel, name)
		}
	}
	if project, err := loadYAML(filepath.Join(c.root, "contracts/project.yaml")); err == nil {
		defaults, _ := asMap(project["defaults"])
		projectLocales := map[string]bool{}
		for _, raw := range asList(defaults["locales"]) {
			if name, _ := raw.(string); name != "" {
				projectLocales[name] = true
			}
		}
		for name := range locales {
			if !projectLocales[name] {
				c.rulef("i18n-refs", "%s: locale %s is not in project.defaults.locales", rel, name)
			}
		}
		for name := range projectLocales {
			if !locales[name] {
				c.rulef("i18n-refs", "%s: project.defaults.locales %s is not in platform.i18n.locales", rel, name)
			}
		}
		formats, _ := asMap(doc["formats"])
		if currency, _ := formats["currency"].(string); currency != "" {
			if want, _ := defaults["currency"].(string); want != "" && currency != want {
				c.rulef("i18n-refs", "%s: formats.currency %s must equal project.defaults.currency %s", rel, currency, want)
			}
		}
	}
	if c.appTreeExists() {
		for name := range locales {
			file := filepath.Join(c.root, "apps/web/admin/src/shared/locales", name+".json")
			if _, err := os.Stat(file); err != nil {
				c.rulef("i18n-refs", "%s: locale file %s is missing", rel, relPath(c.root, file))
			}
		}
	}
}
