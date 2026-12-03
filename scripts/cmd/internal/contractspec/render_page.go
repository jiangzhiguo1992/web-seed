package contractspec

import (
	"fmt"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// pageFileScaffold 是 feature.pages 的最小合法骨架；页面骨架只在 ui.slots 中表达。
type pageFileScaffold struct {
	ID            string                        `yaml:"id"`
	Summary       string                        `yaml:"summary"`
	SchemaVersion int                           `yaml:"schema_version"`
	Stability     string                        `yaml:"stability"`
	DoNot         []string                      `yaml:"do_not"`
	Page          string                        `yaml:"page"`
	Presentation  string                        `yaml:"presentation"`
	UI            pageUIScaffold                `yaml:"ui"`
	Actions       map[string]pageActionScaffold `yaml:"actions,omitempty"`
}

type pageUIScaffold struct {
	Sources    map[string]any                  `yaml:"sources,omitempty"`
	Slots      map[string][]pageWidgetScaffold `yaml:"slots"`
	Fields     []pageFieldScaffold             `yaml:"fields,omitempty"`
	Filters    []any                           `yaml:"filters,omitempty"`
	Pagination *pagePaginationScaffold         `yaml:"pagination,omitempty"`
	ViewStates pageViewStatesScaffold          `yaml:"view_states"`
	Copy       pageCopyScaffold                `yaml:"copy,omitempty"`
	EmptyCopy  pageCopyScaffold                `yaml:"empty_copy,omitempty"`
}

type pageFieldScaffold struct {
	Name   string `yaml:"id"`
	Widget string `yaml:"widget,omitempty"`
	Label  string `yaml:"label,omitempty"`
	Render string `yaml:"render,omitempty"`
	Secret bool   `yaml:"secret,omitempty"`
}

type pageActionScaffold struct {
	Label   string               `yaml:"label,omitempty"`
	Effects []pageEffectScaffold `yaml:"effects,omitempty"`
}

type pageEffectScaffold struct {
	Effect string `yaml:"effect"`
}

type pagePaginationScaffold struct {
	LimitDefault int `yaml:"limit_default,omitempty"`
	LimitMax     int `yaml:"limit_max,omitempty"`
}

type pageWidgetScaffold struct {
	ID       string                `yaml:"id"`
	Widget   string                `yaml:"widget"`
	Variant  string                `yaml:"variant,omitempty"`
	Variants map[string]string     `yaml:"variants,omitempty"`
	Props    map[string]any        `yaml:"props,omitempty"`
	Triggers []pageTriggerScaffold `yaml:"triggers,omitempty"`
	States   []string              `yaml:"states,omitempty"`
}

type pageTriggerScaffold struct {
	On     string `yaml:"on"`
	Action string `yaml:"action"`
}

type pageCopyScaffold struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
}

type pageViewStatesScaffold struct {
	Loading   pageStateScaffold `yaml:"loading"`
	Empty     pageStateScaffold `yaml:"empty"`
	Error     pageStateScaffold `yaml:"error"`
	Forbidden pageStateScaffold `yaml:"forbidden"`
}

type pageStateScaffold struct {
	Enabled bool   `yaml:"enabled"`
	Note    string `yaml:"note,omitempty"`
}

// validatePageScaffoldInput 校验 feature.pages 模板与脚手架输入。
func validatePageScaffoldInput(s *Schema, name, summary string) error {
	if s == nil || s.Contract != "feature.pages" {
		return fmt.Errorf("RenderPage: want feature.pages schema")
	}
	if !validName(name) {
		return fmt.Errorf("RenderPage: invalid name")
	}
	if strings.TrimSpace(summary) == "" {
		return fmt.Errorf("RenderPage: summary must not be empty")
	}
	if err := requireSupported(s.Fields, map[string]bool{
		"id": true, "summary": true, "schema_version": true, "stability": true,
		"do_not": true, "page": true, "presentation": true,
		"ui": true, "actions": true, "analytics": true,
	}, "feature.pages"); err != nil {
		return err
	}
	if f, ok := FindField(s.Fields, "ui"); ok {
		if err := requireSupported(f.Fields, map[string]bool{
			"sources": true, "slots": true, "fields": true, "filters": true,
			"pagination": true, "view_states": true, "copy": true, "empty_copy": true,
		}, "feature.pages.ui"); err != nil {
			return err
		}
		if slots, ok := FindField(f.Fields, "slots"); ok {
			if err := requireSupported(slots.ItemFields, map[string]bool{
				"id": true, "widget": true, "variant": true, "variants": true,
				"props": true, "triggers": true, "states": true,
			}, "feature.pages.ui.slots"); err != nil {
				return err
			}
		}
		if states, ok := FindField(f.Fields, "view_states"); ok {
			if err := requireSupported(states.ItemFields, map[string]bool{
				"enabled": true, "when": true, "show": true, "action": true, "retry": true, "note": true,
			}, "feature.pages.ui.view_states"); err != nil {
				return err
			}
		}
	}
	return nil
}

// RenderPage 生成 feature.pages 的最小合法骨架：empty 预设。
func RenderPage(s *Schema, name, summary string) ([]byte, error) {
	return RenderPagePreset(s, "empty", name, summary)
}

// RenderPagePreset 按脚手架预设生成页面骨架；preset 只影响骨架内容，不是契约字段。
// 非 empty 预设会写入 TODO capability/operation 与字段占位，需人工替换后再 contract-check。
func RenderPagePreset(s *Schema, preset, name, summary string) ([]byte, error) {
	if err := validatePageScaffoldInput(s, name, summary); err != nil {
		return nil, err
	}
	content, err := pageScaffold(preset)
	if err != nil {
		return nil, err
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderPage: cannot derive id from targets.id")
	}
	doc := pageFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		Stability:     scaffoldStability,
		DoNot:         []string{fmt.Sprintf("TODO: %s 实例级负向约束", name)},
		Page:          name,
		Presentation:  content.Presentation,
		UI: pageUIScaffold{
			Sources:    content.Sources,
			Slots:      content.Slots,
			Fields:     content.Fields,
			Pagination: content.Pagination,
			ViewStates: content.ViewStates,
			Copy:       pageCopyScaffold{Title: "TODO: 页面标题", Description: "TODO: 页面说明"},
		},
		Actions: content.Actions,
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# %s\n\n", summary)
	if preset != "empty" {
		header += "# TODO: replace TODO capability/operation, fields, triggers and page mount before make contract-check.\n\n"
	}
	return append([]byte(header), b...), nil
}

type pageScaffoldContent struct {
	Presentation string
	Slots        map[string][]pageWidgetScaffold
	Fields       []pageFieldScaffold
	Sources      map[string]any
	Actions      map[string]pageActionScaffold
	Pagination   *pagePaginationScaffold
	ViewStates   pageViewStatesScaffold
}

// pageScaffold 按预设组装骨架；预设集合是 contract-new 的代码内置词汇，不是契约版式。
func pageScaffold(preset string) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Presentation: "route",
		Slots:        map[string][]pageWidgetScaffold{},
		ViewStates: pageViewStatesScaffold{
			Loading:   pageStateScaffold{Enabled: true},
			Empty:     pageStateScaffold{Enabled: false},
			Error:     pageStateScaffold{Enabled: true},
			Forbidden: pageStateScaffold{Enabled: true},
		},
	}
	add := func(slot string, widget pageWidgetScaffold) {
		c.Slots[slot] = append(c.Slots[slot], widget)
	}
	body := func(widget pageWidgetScaffold) { add("body", widget) }
	title := func() {
		body(pageWidgetScaffold{ID: "title_copy", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}})
	}
	errors := func() {
		body(pageWidgetScaffold{ID: "error_panel", Widget: "alert", Variant: "error", States: []string{"error"}})
		body(pageWidgetScaffold{ID: "forbidden_panel", Widget: "alert", Variant: "forbidden", States: []string{"forbidden"}})
	}
	skeleton := func(variant string) {
		body(pageWidgetScaffold{ID: "loading_skeleton", Widget: "skeleton", Variant: variant, States: []string{"loading"}})
	}

	switch preset {
	case "list":
		title()
		add("toolbar", pageWidgetScaffold{ID: "create_btn", Widget: "button", Variant: "primary", Triggers: []pageTriggerScaffold{{On: "click", Action: "create"}}})
		body(pageWidgetScaffold{ID: "data_table", Widget: "table", Props: map[string]any{"source": "items", "fields": []any{"id"}}})
		body(pageWidgetScaffold{ID: "empty_panel", Widget: "empty_state", Variant: "default", States: []string{"empty"}})
		skeleton("table")
		errors()
		add("footer", pageWidgetScaffold{ID: "pager", Widget: "pagination", Props: map[string]any{"source": "items"}})
		c.Sources = map[string]any{"items": scaffoldSource("todo.items")}
		c.Fields = []pageFieldScaffold{{Name: "id", Render: "text"}}
		c.Pagination = &pagePaginationScaffold{LimitDefault: 20, LimitMax: 100}
		c.Actions = map[string]pageActionScaffold{"create": {Label: "新建"}}
		c.ViewStates.Empty = pageStateScaffold{Enabled: true}
	case "detail":
		title()
		body(pageWidgetScaffold{ID: "detail_fields", Widget: "detail", Props: map[string]any{"source": "item", "fields": []any{"id"}}})
		skeleton("detail")
		errors()
		c.Sources = map[string]any{"item": scaffoldSource("todo.item")}
		c.Fields = []pageFieldScaffold{{Name: "id", Render: "text"}}
	case "form":
		title()
		body(pageWidgetScaffold{ID: "main_form", Widget: "form", Props: map[string]any{"fields": []any{"name"}}, Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit"}}})
		skeleton("detail")
		errors()
		c.Fields = []pageFieldScaffold{{Name: "name", Widget: "string", Label: "名称"}}
		c.Actions = map[string]pageActionScaffold{"submit": {Label: "提交"}}
	case "auth":
		body(pageWidgetScaffold{
			ID:       "main_form",
			Widget:   "form",
			Props:    map[string]any{"fields": []any{"identifier", "password"}},
			Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit"}},
			States:   []string{"loading"},
		})
		errors()
		c.Fields = []pageFieldScaffold{
			{Name: "identifier", Widget: "string", Label: "账号"},
			{Name: "password", Widget: "password", Label: "密码", Secret: true},
		}
		c.Actions = map[string]pageActionScaffold{"submit": {Label: "提交"}}
	case "dashboard":
		title()
		body(pageWidgetScaffold{ID: "main_chart", Widget: "chart", Variant: "default", Props: map[string]any{"source": "metrics", "x": "label", "series": []any{"value"}}})
		skeleton("detail")
		errors()
		c.Sources = map[string]any{"metrics": scaffoldSource("todo.metrics")}
		c.Fields = []pageFieldScaffold{
			{Name: "label", Render: "text"},
			{Name: "value", Render: "text"},
		}
	case "activity":
		title()
		body(pageWidgetScaffold{ID: "activity_timeline", Widget: "timeline", Props: map[string]any{"source": "events", "fields": []any{"id"}}})
		skeleton("detail")
		errors()
		c.Sources = map[string]any{"events": scaffoldSource("todo.events")}
		c.Fields = []pageFieldScaffold{{Name: "id", Render: "text"}}
	case "dialog":
		c.Presentation = "dialog"
		body(pageWidgetScaffold{ID: "dialog_title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}})
		add("footer", pageWidgetScaffold{ID: "cancel_btn", Widget: "button", Variant: "secondary", Triggers: []pageTriggerScaffold{{On: "click", Action: "cancel"}}})
		c.Actions = map[string]pageActionScaffold{"cancel": {Label: "关闭", Effects: []pageEffectScaffold{{Effect: "close_page"}}}}
		c.ViewStates.Loading.Enabled = false
		c.ViewStates.Error.Enabled = false
		c.ViewStates.Forbidden.Enabled = false
	case "empty":
		body(pageWidgetScaffold{ID: "empty_state", Widget: "empty_state", Variant: "default", States: []string{"empty"}})
		c.ViewStates.Empty = pageStateScaffold{Enabled: true}
		c.ViewStates.Loading.Enabled = false
		c.ViewStates.Error.Enabled = false
		c.ViewStates.Forbidden.Enabled = false
	default:
		return nil, fmt.Errorf("unsupported page preset %s", preset)
	}
	return c, nil
}

func scaffoldSource(item string) map[string]any {
	parts := strings.Split(item, ".")
	file, name := parts[0], parts[len(parts)-1]
	return map[string]any{
		"capability": contractid.ServiceID(contractid.PrefixID("cap.services.", file), name),
		"operation":  contractid.HTTPOperationID(contractid.PrefixID("cap.protocols.http.", file), "/"+name, "get"),
	}
}
