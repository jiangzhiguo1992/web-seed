// platform_components.go 校验 platform.architecture.components 与 ui-kit 实际导出精确一致。
package check

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type uiKitComponent struct {
	Kind string
	Path string
}

var componentExportRe = regexp.MustCompile(`export\s+const\s+([A-Z][A-Za-z0-9_]*)`)

func (c *Checker) actualUiKitComponents() map[string]uiKitComponent {
	out := map[string]uiKitComponent{}
	base := filepath.Join(c.root, "apps/web/packages/ui-kit/src")
	if _, err := os.Stat(base); err != nil {
		return out
	}
	files, _ := filepath.Glob(filepath.Join(base, "*.vue"))
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".vue")
		out[name] = uiKitComponent{Kind: "sfc", Path: relPath(c.root, file)}
	}
	generated, _ := filepath.Glob(filepath.Join(base, "generated/*.ts"))
	for _, file := range generated {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		for _, match := range componentExportRe.FindAllStringSubmatch(string(raw), -1) {
			name := match[1]
			if _, exists := out[name]; !exists {
				out[name] = uiKitComponent{Kind: "generated", Path: relPath(c.root, file)}
			}
		}
	}
	return out
}

func (c *Checker) checkPlatformComponents(rel string, doc map[string]any) {
	expected := c.actualUiKitComponents()
	seen := map[string]bool{}
	actual := map[string]uiKitComponent{}
	for _, raw := range asList(doc["items"]) {
		entry, _ := asMap(raw)
		if entry == nil {
			c.rulef("component-registry", "%s: items entries must be mappings", rel)
			continue
		}
		name := stringValue(entry["name"])
		if name == "" {
			c.rulef("component-registry", "%s: component name is required", rel)
			continue
		}
		if seen[name] {
			c.rulef("component-registry", "%s: duplicate component %s", rel, name)
		}
		seen[name] = true
		kind := stringValue(entry["kind"])
		if kind != "sfc" && kind != "generated" {
			c.rulef("component-registry", "%s: component %s kind must be sfc or generated", rel, name)
		}
		path := stringValue(entry["path"])
		if path == "" {
			c.rulef("component-registry", "%s: component %s path is required", rel, name)
		} else if len(expected) > 0 {
			if info, err := os.Stat(filepath.Join(c.root, path)); err != nil || info.IsDir() {
				c.rulef("component-registry", "%s: component %s path %s does not exist", rel, name, path)
			}
		}
		actual[name] = uiKitComponent{Kind: kind, Path: path}
	}
	if len(expected) == 0 {
		return
	}
	names := make([]string, 0, len(expected))
	for name := range expected {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry, ok := actual[name]
		if !ok {
			c.rulef("component-registry", "%s: component %s is exported by ui-kit but missing from platform.architecture.components", rel, name)
			continue
		}
		want := expected[name]
		if entry.Kind != want.Kind {
			c.rulef("component-registry", "%s: component %s kind must be %s", rel, name, want.Kind)
		}
		if entry.Path != want.Path {
			c.rulef("component-registry", "%s: component %s path must be %s", rel, name, want.Path)
		}
	}
	for name := range actual {
		if _, ok := expected[name]; !ok {
			c.rulef("component-registry", "%s: component %s is not exported by ui-kit", rel, name)
		}
	}
	if c.widgetRegistry == nil {
		c.loadWidgetRegistry()
	}
	if c.widgetRegistryErr {
		return
	}
	for widget, spec := range c.widgetRegistry {
		if spec.Renders.Component != "" && actual[spec.Renders.Component].Kind == "" {
			c.rulef("component-registry", "%s: widget %s renders.component %s is not registered", rel, widget, spec.Renders.Component)
		}
		for variant, component := range spec.Renders.Variants {
			if actual[component].Kind == "" {
				c.rulef("component-registry", "%s: widget %s variant %s component %s is not registered", rel, widget, variant, component)
			}
		}
	}
}
