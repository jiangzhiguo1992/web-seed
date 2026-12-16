// widget_renderers.go 校验 _widgets.renders 的组件是真实存在的 Vue 组件导出。
package check

import (
	"os"
	"path/filepath"
	"sort"

	"github.com/yourorg/web-seed/scripts/cmd/internal/uikit"
)

// checkWidgetRenderers 校验每个 widget 的 renders.component/variants 都能在 ui-kit 的公开导出中找到。
// 组件 name → kind/path 由 apps/web/packages/ui-kit/src/index.ts 自动推导，不维护手抄契约。
// 局部夹具没有 apps/web 时跳过；完整仓库由 CI 覆盖。
func (c *Checker) checkWidgetRenderers() {
	if c.widgetRegistry == nil {
		c.loadWidgetRegistry()
	}
	if c.widgetRegistryErr {
		return
	}
	src := filepath.Join(c.root, filepath.FromSlash(uikit.SourceDir))
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return
	}
	components, err := uikit.Discover(c.root)
	if err != nil {
		c.rulef("page-widget-renderer", "apps/web/packages/ui-kit/src/index.ts: %v", err)
		return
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
		if _, ok := components[renderer]; !ok {
			c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s renders.component %q is not exported by apps/web/packages/ui-kit/src/index.ts", name, renderer)
		}
		for variant, component := range c.widgetRegistry[name].Renders.Variants {
			if _, ok := components[component]; !ok {
				c.rulef("page-widget-renderer", "contracts/_meta/_widgets.yaml: widget %s variant %s component %q is not exported by apps/web/packages/ui-kit/src/index.ts", name, variant, component)
			}
		}
	}
}
