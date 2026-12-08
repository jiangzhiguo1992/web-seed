// Package styles 的 widget 字段矩阵：checker 用它拒绝“声明了但生成器不消费”的字段。
package styles

// widgetPageFields 是页面放置条目支持的字段。
// 对应 gen_styles 的 page widget 循环：base/responsive/sizes/variants/parts。
// focus/disabled/loading 只在 variant 循环内生成，所以 checker 还要求条目至少有一个 variant。
var widgetPageFields = map[string]bool{
	"$description":    true,
	"renders":         true,
	"placements":      true,
	"interactive":     true,
	"props":           true,
	"triggers":        true,
	"required_states": true,
	"base":            true,
	"focus":           true,
	"disabled":        true,
	"loading":         true,
	"sizes":           true,
	"responsive":      true,
	"parts":           true,
	"variants":        true,
}

// widgetControlFields 是字段控件条目支持的字段。
// 对应 gen_styles 的 controls 循环：base/focus/disabled/states/parts；不渲染 variants。
var widgetControlFields = map[string]bool{
	"$description":    true,
	"renders":         true,
	"placements":      true,
	"applies_to":      true,
	"interactive":     true,
	"required_states": true,
	"base":            true,
	"focus":           true,
	"disabled":        true,
	"states":          true,
	"parts":           true,
}

// widgetRenderFields 是字段展示条目支持的字段。
// 对应 gen_styles 的 renders 循环：只渲染 base。
var widgetRenderFields = map[string]bool{
	"$description": true,
	"renders":      true,
	"placements":   true,
	"base":         true,
}

// AllowedWidgetFields 按 placements 返回条目可声明的字段并集。
// 同时具备 page + field_control 的条目（如 switch）取并集。
func AllowedWidgetFields(node map[string]any) map[string]bool {
	allowed := map[string]bool{}
	placements := Placements(node)
	if len(placements) == 0 {
		return allWidgetFields()
	}
	for _, placement := range placements {
		switch placement {
		case "page":
			for key := range widgetPageFields {
				allowed[key] = true
			}
		case "field_control":
			for key := range widgetControlFields {
				allowed[key] = true
			}
		case "field_render":
			for key := range widgetRenderFields {
				allowed[key] = true
			}
		}
	}
	if len(allowed) == 0 {
		return allWidgetFields()
	}
	return allowed
}

// allWidgetFields 返回三个分节的并集；只在 placements 缺失或非法时兜底，避免级联报错。
func allWidgetFields() map[string]bool {
	allowed := map[string]bool{}
	for key := range widgetPageFields {
		allowed[key] = true
	}
	for key := range widgetControlFields {
		allowed[key] = true
	}
	for key := range widgetRenderFields {
		allowed[key] = true
	}
	return allowed
}
