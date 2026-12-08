// widget_renderers.go 校验 _widgets.renders 的组件是真实存在的 Vue 组件导出。
package check

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	rendererDefaultExportRe = regexp.MustCompile(`export\s*\{\s*default\s+as\s+([A-Z][A-Za-z0-9_]*)`)
	rendererListExportRe    = regexp.MustCompile(`export\s*\{([^}]*)\}`)
	rendererConstExportRe   = regexp.MustCompile(`export\s+const\s+([A-Z][A-Za-z0-9_]*)`)
	rendererExportTokenRe   = regexp.MustCompile(`\b([A-Z][A-Za-z0-9_]*)\b`)
)

// checkWidgetRenderers 校验每个 widget 的 renders.component/variants 都能在 ui-kit 的源码导出中找到。
// 局部夹具没有 apps/web 时跳过；完整仓库由 CI 覆盖。
func (c *Checker) checkWidgetRenderers() {
	if c.widgetRegistry == nil {
		c.loadWidgetRegistry()
	}
	if c.widgetRegistryErr {
		return
	}
	src := filepath.Join(c.root, "apps/web/packages/ui-kit/src")
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return
	}
	exports := map[string]bool{}
	if b, err := os.ReadFile(filepath.Join(src, "index.ts")); err == nil {
		addRendererExports(exports, string(b))
	}
	for _, file := range glob(src, "generated/*.ts") {
		if b, err := os.ReadFile(file); err == nil {
			addRendererExports(exports, string(b))
		}
	}
	for _, file := range glob(src, "*.vue") {
		exports[strings.TrimSuffix(filepath.Base(file), ".vue")] = true
	}
	names := make([]string, 0, len(c.widgetRegistry))
	for name := range c.widgetRegistry {
		names = append(names, name)
	}
	sort.Strings(names)
	seen := map[string]string{}
	for _, name := range names {
		renderer := c.widgetRegistry[name].Renders.Component
		if renderer == "" {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s must declare renders.component", name)
			continue
		}
		if renderer != "GenericWidget" {
			if previous, ok := seen[renderer]; ok {
				c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: renders.component %q is shared by widgets %s and %s", renderer, previous, name)
			}
			seen[renderer] = name
		}
		if !exports[renderer] {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.component %q is not exported by apps/web/packages/ui-kit/src", name, renderer)
		}
		for variant, component := range c.widgetRegistry[name].Renders.Variants {
			if !exports[component] {
				c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s variant %s component %q is not exported by apps/web/packages/ui-kit/src", name, variant, component)
			}
		}
	}
}

// addRendererExports 收集 export 语句中的 PascalCase 组件名。
func addRendererExports(out map[string]bool, source string) {
	for _, match := range rendererDefaultExportRe.FindAllStringSubmatch(source, -1) {
		out[match[1]] = true
	}
	for _, match := range rendererListExportRe.FindAllStringSubmatch(source, -1) {
		for _, token := range rendererExportTokenRe.FindAllStringSubmatch(match[1], -1) {
			out[token[1]] = true
		}
	}
	for _, match := range rendererConstExportRe.FindAllStringSubmatch(source, -1) {
		out[match[1]] = true
	}
}
