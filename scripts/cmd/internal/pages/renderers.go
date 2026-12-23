// Package pages 共享 gen_pages 的页面渲染能力清单，避免生成器与 checker 各维护一份。
package pages

// MaxWidgetDepth 是页面 widget 树的最大深度；checker 与 gen_pages 共用。
const MaxWidgetDepth = 100

// Renderable 是 gen_pages 当前能生成 render function 的页面 widget。
// 新增 renderer 时同时更新这里；页面契约在生成页里使用未列出的 widget 会被 checker 拒绝。
var Renderable = map[string]bool{
	"page":            true,
	"auth":            true,
	"dashboard":       true,
	"detail":          true,
	"button":          true,
	"skeleton":        true,
	"alert":           true,
	"tabs":            true,
	"command_palette": true,
	"date_picker":     true,
	"switch":          true,
	"progress":        true,
	"spinner":         true,
	"flex":            true,
	"table":           true,
	"drawer":          true,
	"text":            true,
	"accordion":       true,
	"anchor":          true,
	"avatar":          true,
	"back_top":        true,
	"badge":           true,
	"breadcrumb":      true,
	"carousel":        true,
	"chart":           true,
	"dropdown_menu":   true,
	"empty_state":     true,
	"menu":            true,
	"pagination":      true,
	"steps":           true,
	"timeline":        true,
	"toggle":          true,
	"form":            true,
	"field":           true,
	"filters":         true,
}

// LayoutManaged 是页面结构/全局浮层，由槽位/全局组件承载，gen_pages 不生成独立 renderer。
var LayoutManaged = map[string]bool{
	"section":      true,
	"grid":         true,
	"divider":      true,
	"splitter":     true,
	"navbar":       true,
	"sidebar":      true,
	"page_header":  true,
	"button_group": true,
	"toast":        true,
	"tooltip":      true,
	"popover":      true,
	"hover_card":   true,
	"dialog":       true,
}

// IsRenderable 判断页面 widget 是否有 gen_pages renderer。
func IsRenderable(name string) bool {
	return Renderable[name]
}

// IsLayoutManaged 判断页面 widget 是否由 layout 区域或全局浮层承载。
func IsLayoutManaged(name string) bool {
	return LayoutManaged[name]
}
