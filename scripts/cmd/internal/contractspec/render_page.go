package contractspec

import (
	"fmt"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// pageFileScaffold 是 feature.pages 的最小合法骨架；页面结构只在 ui 的五个槽位中表达。
type pageFileScaffold struct {
	ID            string                        `yaml:"id"`
	Summary       string                        `yaml:"summary"`
	SchemaVersion int                           `yaml:"schema_version"`
	Stability     string                        `yaml:"stability"`
	DoNot         []string                      `yaml:"do_not"`
	Page          pageIdentityScaffold          `yaml:"page"`
	UI            pageUIScaffold                `yaml:"ui"`
	Sources       pageSourcesScaffold           `yaml:"sources"`
	Topics        map[string]any                `yaml:"topics,omitempty"`
	Actions       map[string]pageActionScaffold `yaml:"actions,omitempty"`
}

type pageIdentityScaffold struct {
	Name         string                 `yaml:"name"`
	Presentation string                 `yaml:"presentation"`
	Params       map[string][]any       `yaml:"params,omitempty"`
	Returns      map[string][]any       `yaml:"returns,omitempty"`
	Refs         pageRefsScaffold       `yaml:"refs"`
	Init         []pageStepScaffold     `yaml:"init,omitempty"`
	ViewStates   pageViewStatesScaffold `yaml:"view_states"`
}

type pageSourcesScaffold struct {
	Data    map[string]any      `yaml:"data,omitempty"`
	Fields  []pageFieldScaffold `yaml:"fields,omitempty"`
	Filters []any               `yaml:"filters,omitempty"`
}

type pageRefsScaffold struct {
	Inbound  []any `yaml:"inbound"`
	Outbound []any `yaml:"outbound"`
}

type pageUIScaffold struct {
	Header []pageWidgetScaffold `yaml:"header"`
	Footer []pageWidgetScaffold `yaml:"footer"`
	Nav    []pageWidgetScaffold `yaml:"nav"`
	Aside  []pageWidgetScaffold `yaml:"aside"`
	Body   []pageWidgetScaffold `yaml:"body"`
}

type pageFieldScaffold struct {
	Name     string           `yaml:"id"`
	Widget   string           `yaml:"widget,omitempty"`
	Required bool             `yaml:"required,omitempty"`
	Optional bool             `yaml:"optional,omitempty"`
	Label    string           `yaml:"label,omitempty"`
	Render   string           `yaml:"render,omitempty"`
	Secret   bool             `yaml:"secret,omitempty"`
	Bind     pageBindScaffold `yaml:"bind"`
}

type pageBindScaffold struct {
	Read  []pageReadScaffold   `yaml:"read,omitempty"`
	Write string               `yaml:"write,omitempty"`
	Mode  string               `yaml:"mode"`
	To    []pageTargetScaffold `yaml:"to"`
}

type pageReadScaffold struct {
	Source string `yaml:"source"`
	Field  string `yaml:"field"`
}

type pageTargetScaffold struct {
	Widget string `yaml:"widget"`
	Prop   string `yaml:"prop"`
}

type pageActionScaffold struct {
	Summary    string              `yaml:"summary"`
	Operation  string              `yaml:"operation,omitempty"`
	Permission string              `yaml:"permission,omitempty"`
	Steps      []pageStepScaffold  `yaml:"steps"`
	Errors     []pageErrorScaffold `yaml:"errors,omitempty"`
}

type pageStepScaffold struct {
	ID             string                   `yaml:"id"`
	Kind           string                   `yaml:"kind"`
	Summary        string                   `yaml:"summary"`
	Capability     string                   `yaml:"capability,omitempty"`
	Operation      string                   `yaml:"operation,omitempty"`
	Route          string                   `yaml:"route,omitempty"`
	Page           string                   `yaml:"page,omitempty"`
	Topic          string                   `yaml:"topic,omitempty"`
	Target         string                   `yaml:"target,omitempty"`
	Widget         string                   `yaml:"widget,omitempty"`
	State          string                   `yaml:"state,omitempty"`
	Value          string                   `yaml:"value,omitempty"`
	Sources        []string                 `yaml:"sources,omitempty"`
	RefreshOnClose []string                 `yaml:"refresh_on_close,omitempty"`
	Input          []pageStepInputScaffold  `yaml:"input,omitempty"`
	Output         []pageStepOutputScaffold `yaml:"output,omitempty"`
	Errors         []string                 `yaml:"errors,omitempty"`
	Rules          []string                 `yaml:"rules,omitempty"`
	Goto           string                   `yaml:"goto,omitempty"`
}

type pageStepInputScaffold struct {
	ID       string `yaml:"id"`
	Value    string `yaml:"value"`
	Type     string `yaml:"type,omitempty"`
	Required bool   `yaml:"required,omitempty"`
	Optional bool   `yaml:"optional,omitempty"`
	Secret   bool   `yaml:"secret,omitempty"`
}

type pageStepOutputScaffold struct {
	ID   string `yaml:"id"`
	Type string `yaml:"type"`
}

type pageErrorScaffold struct {
	Error string `yaml:"error"`
	Show  string `yaml:"show"`
	Field string `yaml:"field,omitempty"`
}

type pageWidgetScaffold struct {
	ID           string                            `yaml:"id"`
	Widget       string                            `yaml:"widget"`
	Variant      string                            `yaml:"variant,omitempty"`
	Variants     map[string]string                 `yaml:"variants,omitempty"`
	Props        map[string]any                    `yaml:"props,omitempty"`
	Triggers     []pageTriggerScaffold             `yaml:"triggers,omitempty"`
	States       []string                          `yaml:"states,omitempty"`
	WidgetStates map[string]pageLocalStateScaffold `yaml:"widget_states,omitempty"`
	Widgets      []pageWidgetScaffold              `yaml:"widgets,omitempty"`
}

type pageLocalStateScaffold struct {
	Initial string   `yaml:"initial"`
	Values  []string `yaml:"values"`
}

type pageTriggerScaffold struct {
	On     string `yaml:"on"`
	Action string `yaml:"action"`
	Label  string `yaml:"label,omitempty"`
}

type pageCopyScaffold struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
}

type pageViewStatesScaffold struct {
	Copy   *pageCopyScaffold            `yaml:"copy,omitempty"`
	States map[string]pageStateScaffold `yaml:"states"`
}

type pageStateScaffold struct {
	Enabled bool              `yaml:"enabled"`
	Note    string            `yaml:"note,omitempty"`
	Copy    *pageCopyScaffold `yaml:"copy,omitempty"`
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
		"do_not": true, "page": true, "sources": true, "topics": true,
		"ui": true, "actions": true,
	}, "feature.pages"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page"}, map[string]bool{
		"name": true, "presentation": true, "params": true, "returns": true,
		"refs": true, "init": true, "view_states": true,
	}, "feature.pages.page"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page", "view_states"}, map[string]bool{
		"copy": true, "states": true,
	}, "feature.pages.page.view_states"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page", "view_states", "copy"}, map[string]bool{
		"title": true, "description": true,
	}, "feature.pages.page.view_states.copy"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page", "view_states", "states"}, map[string]bool{
		"enabled": true, "actions": true, "note": true, "copy": true,
	}, "feature.pages.page.view_states.states"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui"}, map[string]bool{
		"header": true, "footer": true, "nav": true, "aside": true, "body": true,
	}, "feature.pages.ui"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header"}, map[string]bool{
		"id": true, "summary": true, "widget": true, "variant": true, "variants": true,
		"props": true, "triggers": true, "states": true, "widget_states": true,
		"when": true, "widgets": true,
	}, "feature.pages.ui.header"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources"}, map[string]bool{
		"data": true, "fields": true, "filters": true,
	}, "feature.pages.sources"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "data"}, map[string]bool{
		"capability": true, "operation": true, "params": true,
	}, "feature.pages.sources.data"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "fields"}, map[string]bool{
		"id": true, "widget": true, "required": true, "optional": true, "minLength": true,
		"maxLength": true, "label": true, "enum": true, "render": true, "autocomplete": true,
		"secret": true, "bind": true,
	}, "feature.pages.sources.fields"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "fields", "bind"}, map[string]bool{
		"read": true, "write": true, "mode": true, "to": true,
	}, "feature.pages.sources.fields.bind"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "fields", "bind", "read"}, map[string]bool{
		"source": true, "field": true,
	}, "feature.pages.sources.fields.bind.read"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "fields", "bind", "to"}, map[string]bool{
		"widget": true, "prop": true,
	}, "feature.pages.sources.fields.bind.to"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "filters"}, map[string]bool{
		"id": true, "enum": true, "multiple": true, "label": true,
	}, "feature.pages.sources.filters"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions"}, map[string]bool{
		"summary": true, "operation": true, "permission": true, "available_when": true,
		"steps": true, "errors": true,
	}, "feature.pages.actions"); err != nil {
		return err
	}
	stepFields := map[string]bool{
		"id": true, "kind": true, "summary": true, "capability": true, "operation": true,
		"route": true, "page": true, "topic": true, "target": true, "widget": true,
		"state": true, "value": true, "sources": true, "refresh_on_close": true,
		"input": true, "output": true, "errors": true, "rules": true, "when": true, "goto": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps"}, stepFields, "feature.pages.actions.steps"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page", "init"}, stepFields, "feature.pages.page.init"); err != nil {
		return err
	}
	inputFields := map[string]bool{
		"id": true, "value": true, "type": true, "enum": true, "required": true,
		"optional": true, "default": true, "secret": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "input"}, inputFields, "feature.pages.actions.steps.input"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page", "init", "input"}, inputFields, "feature.pages.page.init.input"); err != nil {
		return err
	}
	outputFields := map[string]bool{"id": true, "type": true, "description": true}
	if err := requireSupportedAt(s, []string{"actions", "steps", "output"}, outputFields, "feature.pages.actions.steps.output"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page", "init", "output"}, outputFields, "feature.pages.page.init.output"); err != nil {
		return err
	}
	whenFields := map[string]bool{"input": true, "expr": true, "goto": true}
	if err := requireSupportedAt(s, []string{"actions", "steps", "when"}, whenFields, "feature.pages.actions.steps.when"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"page", "init", "when"}, whenFields, "feature.pages.page.init.when"); err != nil {
		return err
	}
	return nil
}

// requireSupportedAt 沿字段树找到嵌套字段，再校验其子字段白名单。
func requireSupportedAt(s *Schema, path []string, allowed map[string]bool, where string) error {
	fields := s.Fields
	for _, name := range path {
		f, ok := FindField(fields, name)
		if !ok {
			return fmt.Errorf("%s: missing field %s", where, name)
		}
		fields = f.Fields
		if len(fields) == 0 {
			fields = f.ItemFields
		}
		if len(fields) == 0 {
			fields = f.NodeFields
		}
	}
	return requireSupported(fields, allowed, where)
}

// RenderPage 生成 feature.pages 的最小合法骨架：empty 预设。
func RenderPage(s *Schema, name, summary string) ([]byte, error) {
	return RenderPagePreset(s, "empty", name, summary)
}

// RenderPagePreset 按脚手架预设生成页面骨架；preset 只影响骨架内容，不是契约字段。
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
		Page: pageIdentityScaffold{
			Name:         name,
			Presentation: content.Presentation,
			Refs:         pageRefsScaffold{Inbound: []any{}, Outbound: []any{}},
			ViewStates:   content.ViewStates,
		},
		UI: pageUIScaffold{
			Header: content.Header,
			Footer: content.Footer,
			Nav:    content.Nav,
			Aside:  content.Aside,
			Body:   content.Body,
		},
		Sources: pageSourcesScaffold{Data: content.Sources, Fields: content.Fields},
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
	Header       []pageWidgetScaffold
	Nav          []pageWidgetScaffold
	Body         []pageWidgetScaffold
	Aside        []pageWidgetScaffold
	Footer       []pageWidgetScaffold
	Fields       []pageFieldScaffold
	Sources      map[string]any
	Actions      map[string]pageActionScaffold
	ViewStates   pageViewStatesScaffold
}

// pageScaffold 按预设组装骨架；预设集合是 contract-new 的代码内置词汇，不是契约版式。
func pageScaffold(preset string) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Presentation: "route",
		Header:       []pageWidgetScaffold{},
		Footer:       []pageWidgetScaffold{},
		Nav:          []pageWidgetScaffold{},
		Aside:        []pageWidgetScaffold{},
		Body:         []pageWidgetScaffold{},
		ViewStates: pageViewStatesScaffold{
			Copy: &pageCopyScaffold{Title: "TODO: 页面标题", Description: "TODO: 页面说明"},
			States: map[string]pageStateScaffold{
				"loading":   {Enabled: true},
				"empty":     {Enabled: false},
				"error":     {Enabled: true},
				"forbidden": {Enabled: true},
			},
		},
	}
	add := func(slot string, widget pageWidgetScaffold) {
		switch slot {
		case "header":
			c.Header = append(c.Header, widget)
		case "nav":
			c.Nav = append(c.Nav, widget)
		case "body":
			c.Body = append(c.Body, widget)
		case "aside":
			c.Aside = append(c.Aside, widget)
		case "footer":
			c.Footer = append(c.Footer, widget)
		}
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
	readField := func(name, source string, widget string) pageFieldScaffold {
		return pageFieldScaffold{
			Name:   name,
			Render: "text",
			Bind: pageBindScaffold{
				Read: []pageReadScaffold{{Source: source, Field: name}},
				Mode: "read",
				To:   []pageTargetScaffold{{Widget: widget, Prop: "fields"}},
			},
		}
	}
	writeField := func(name, label, widgetName, form string) pageFieldScaffold {
		return pageFieldScaffold{
			Name:     name,
			Widget:   widgetName,
			Required: true,
			Label:    label,
			Bind: pageBindScaffold{
				Write: "form." + name,
				Mode:  "write",
				To:    []pageTargetScaffold{{Widget: form, Prop: "fields"}},
			},
		}
	}
	scaffoldAction := func(summary string) pageActionScaffold {
		return pageActionScaffold{
			Summary: summary,
			Steps: []pageStepScaffold{
				{ID: "run", Kind: "frontend", Summary: summary, Goto: "$end"},
			},
		}
	}
	formAction := func(summary string, fields ...string) pageActionScaffold {
		step := pageStepScaffold{ID: "run", Kind: "frontend", Summary: summary, Goto: "$end"}
		for _, field := range fields {
			step.Input = append(step.Input, pageStepInputScaffold{ID: field, Value: "form." + field})
		}
		return pageActionScaffold{Summary: summary, Steps: []pageStepScaffold{step}}
	}

	switch preset {
	case "list":
		title()
		add("header", pageWidgetScaffold{ID: "create_btn", Widget: "button", Variant: "primary", Props: map[string]any{"label": "新建"}, Triggers: []pageTriggerScaffold{{On: "click", Action: "create"}}})
		body(pageWidgetScaffold{ID: "data_table", Widget: "table", Props: map[string]any{"source": "items", "fields": []any{"id"}}})
		body(pageWidgetScaffold{ID: "empty_panel", Widget: "empty_state", Variant: "default", States: []string{"empty"}})
		skeleton("table")
		errors()
		add("footer", pageWidgetScaffold{ID: "pager", Widget: "pagination", Props: map[string]any{"source": "items", "limit_default": 20, "limit_max": 100}})
		c.Sources = map[string]any{"items": scaffoldSource("todo.items")}
		c.Fields = []pageFieldScaffold{readField("id", "items", "data_table")}
		c.Actions = map[string]pageActionScaffold{"create": scaffoldAction("新建")}
		c.ViewStates.States["empty"] = pageStateScaffold{Enabled: true}
	case "detail":
		title()
		body(pageWidgetScaffold{ID: "detail_fields", Widget: "detail", Props: map[string]any{"source": "item", "fields": []any{"id"}}})
		skeleton("detail")
		errors()
		c.Sources = map[string]any{"item": scaffoldSource("todo.item")}
		c.Fields = []pageFieldScaffold{readField("id", "item", "detail_fields")}
	case "form":
		title()
		body(pageWidgetScaffold{ID: "main_form", Widget: "form", Props: map[string]any{"fields": []any{"name"}}, Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit"}}})
		skeleton("detail")
		errors()
		c.Fields = []pageFieldScaffold{writeField("name", "名称", "string", "main_form")}
		c.Actions = map[string]pageActionScaffold{"submit": formAction("提交", "name")}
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
			writeField("identifier", "账号", "string", "main_form"),
			func() pageFieldScaffold {
				field := writeField("password", "密码", "password", "main_form")
				field.Secret = true
				return field
			}(),
		}
		c.Actions = map[string]pageActionScaffold{"submit": formAction("提交", "identifier", "password")}
	case "dashboard":
		title()
		body(pageWidgetScaffold{ID: "main_chart", Widget: "chart", Variant: "default", Props: map[string]any{"source": "metrics", "x": "label", "series": []any{"value"}}})
		skeleton("detail")
		errors()
		c.Sources = map[string]any{"metrics": scaffoldSource("todo.metrics")}
		c.Fields = []pageFieldScaffold{
			{
				Name:   "label",
				Render: "text",
				Bind: pageBindScaffold{
					Read: []pageReadScaffold{{Source: "metrics", Field: "label"}},
					Mode: "read",
					To:   []pageTargetScaffold{{Widget: "main_chart", Prop: "x"}},
				},
			},
			{
				Name:   "value",
				Render: "text",
				Bind: pageBindScaffold{
					Read: []pageReadScaffold{{Source: "metrics", Field: "value"}},
					Mode: "read",
					To:   []pageTargetScaffold{{Widget: "main_chart", Prop: "series"}},
				},
			},
		}
	case "activity":
		title()
		body(pageWidgetScaffold{ID: "activity_timeline", Widget: "timeline", Props: map[string]any{"source": "events", "fields": []any{"id"}}})
		skeleton("detail")
		errors()
		c.Sources = map[string]any{"events": scaffoldSource("todo.events")}
		c.Fields = []pageFieldScaffold{readField("id", "events", "activity_timeline")}
	case "dialog":
		c.Presentation = "dialog"
		body(pageWidgetScaffold{ID: "dialog_title", Widget: "text", Variant: "body", Props: map[string]any{"field": "title"}})
		add("footer", pageWidgetScaffold{ID: "cancel_btn", Widget: "button", Variant: "secondary", Props: map[string]any{"label": "关闭"}, Triggers: []pageTriggerScaffold{{On: "click", Action: "cancel"}}})
		c.Actions = map[string]pageActionScaffold{
			"cancel": {
				Summary: "关闭",
				Steps:   []pageStepScaffold{{ID: "close", Kind: "close_page", Summary: "关闭页面", Goto: "$end"}},
			},
		}
		c.ViewStates.States["loading"] = pageStateScaffold{Enabled: false}
		c.ViewStates.States["error"] = pageStateScaffold{Enabled: false}
		c.ViewStates.States["forbidden"] = pageStateScaffold{Enabled: false}
	case "empty":
		body(pageWidgetScaffold{ID: "empty_state", Widget: "empty_state", Variant: "default", States: []string{"empty"}})
		c.ViewStates.States["empty"] = pageStateScaffold{Enabled: true}
		c.ViewStates.States["loading"] = pageStateScaffold{Enabled: false}
		c.ViewStates.States["error"] = pageStateScaffold{Enabled: false}
		c.ViewStates.States["forbidden"] = pageStateScaffold{Enabled: false}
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
