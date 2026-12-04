package contractspec

import (
	"fmt"
	"strings"
)

// pageFileScaffold 是 feature.pages 的最小合法骨架；页面结构只在 ui 的五个槽位中表达。
type pageFileScaffold struct {
	ID            string                          `yaml:"id"`
	Summary       string                          `yaml:"summary"`
	SchemaVersion int                             `yaml:"schema_version"`
	Stability     string                          `yaml:"stability"`
	DoNot         []string                        `yaml:"do_not"`
	Info          pageInfoScaffold                `yaml:"info"`
	UI            pageUIScaffold                  `yaml:"ui"`
	Sources       pageSourcesScaffold             `yaml:"sources"`
	Receivers     map[string]pageReceiverScaffold `yaml:"receivers"`
	Actions       map[string]pageActionScaffold   `yaml:"actions"`
}

type pageInfoScaffold struct {
	Name    string                       `yaml:"name"`
	Summary string                       `yaml:"summary"`
	Params  map[string][]any             `yaml:"params"`
	Returns map[string][]any             `yaml:"returns"`
	Refs    pageRefsScaffold             `yaml:"refs"`
	Topics  map[string]pageTopicScaffold `yaml:"topics,omitempty"`
	Init    []string                     `yaml:"init"`
}

type pageTopicScaffold struct {
	Summary string `yaml:"summary"`
	Payload []any  `yaml:"payload,omitempty"`
}

type pageReceiverScaffold struct {
	EmittedBy []string `yaml:"emitted_by"`
	Actions   []string `yaml:"actions"`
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
	Name     string `yaml:"id"`
	Widget   string `yaml:"widget,omitempty"`
	Required bool   `yaml:"required,omitempty"`
	Optional bool   `yaml:"optional,omitempty"`
	Label    string `yaml:"label,omitempty"`
	Render   string `yaml:"render,omitempty"`
	Secret   bool   `yaml:"secret,omitempty"`
}

type pageActionScaffold struct {
	Summary string             `yaml:"summary"`
	Steps   []pageStepScaffold `yaml:"steps"`
}

type pageStepScaffold struct {
	ID        string                   `yaml:"id"`
	Kind      string                   `yaml:"kind"`
	Summary   string                   `yaml:"summary"`
	Operation string                   `yaml:"operation,omitempty"`
	Source    string                   `yaml:"source,omitempty"`
	Broadcast string                   `yaml:"broadcast,omitempty"`
	Views     *pageStepViewsScaffold   `yaml:"views,omitempty"`
	Input     []pageStepInputScaffold  `yaml:"input,omitempty"`
	Output    []pageStepOutputScaffold `yaml:"output,omitempty"`
	Errors    []pageErrorScaffold      `yaml:"errors,omitempty"`
	When      []pageWhenBranchScaffold `yaml:"when,omitempty"`
	Goto      string                   `yaml:"goto"`
}

type pageStepViewsScaffold struct {
	Type           string   `yaml:"type"`
	Route          string   `yaml:"route,omitempty"`
	Page           string   `yaml:"page,omitempty"`
	Params         string   `yaml:"params,omitempty"`
	Returns        string   `yaml:"returns,omitempty"`
	Container      string   `yaml:"container,omitempty"`
	Sources        []string `yaml:"sources,omitempty"`
	RefreshOnClose []string `yaml:"refresh_on_close,omitempty"`
	Widget         string   `yaml:"widget,omitempty"`
	State          string   `yaml:"state,omitempty"`
	Value          string   `yaml:"value,omitempty"`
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

type pageWhenBranchScaffold struct {
	Input string `yaml:"input"`
	Expr  string `yaml:"expr"`
	Goto  string `yaml:"goto"`
}

type pageWidgetScaffold struct {
	ID        string                            `yaml:"id"`
	Summary   string                            `yaml:"summary,omitempty"`
	Widget    string                            `yaml:"widget"`
	Animation string                            `yaml:"animation,omitempty"`
	Visible   *bool                             `yaml:"visible,omitempty"`
	Binds     []pageDataScaffold                `yaml:"binds,omitempty"`
	Triggers  []pageTriggerScaffold             `yaml:"triggers,omitempty"`
	States    map[string]pageLocalStateScaffold `yaml:"states,omitempty"`
	Widgets   []pageWidgetScaffold              `yaml:"widgets,omitempty"`
}

type pageDataScaffold struct {
	Field string `yaml:"field"`
	Value string `yaml:"value"`
}

type pageStateEffectScaffold struct {
	Visible *bool `yaml:"visible,omitempty"`
}

type pageLocalStateScaffold struct {
	Initial string                             `yaml:"initial"`
	Values  map[string]pageStateEffectScaffold `yaml:"values"`
}

type pageTriggerScaffold struct {
	On      string `yaml:"on"`
	Action  string `yaml:"action"`
	Summary string `yaml:"summary"`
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
		"do_not": true, "info": true, "sources": true, "receivers": true,
		"ui": true, "actions": true,
	}, "feature.pages"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info"}, map[string]bool{
		"name": true, "summary": true, "params": true, "returns": true,
		"refs": true, "topics": true, "init": true,
	}, "feature.pages.info"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "refs"}, map[string]bool{
		"inbound": true, "outbound": true,
	}, "feature.pages.info.refs"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "topics"}, map[string]bool{
		"summary": true, "payload": true,
	}, "feature.pages.info.topics"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui"}, map[string]bool{
		"header": true, "footer": true, "nav": true, "aside": true, "body": true,
	}, "feature.pages.ui"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header"}, map[string]bool{
		"id": true, "summary": true, "widget": true, "animation": true, "visible": true,
		"binds": true, "triggers": true, "states": true, "widgets": true,
	}, "feature.pages.ui.header"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "binds"}, map[string]bool{
		"field": true, "value": true,
	}, "feature.pages.ui.binds"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "triggers"}, map[string]bool{
		"on": true, "action": true, "summary": true,
	}, "feature.pages.ui.triggers"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "states"}, map[string]bool{
		"initial": true, "values": true,
	}, "feature.pages.ui.states"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "states", "values"}, map[string]bool{
		"visible": true, "disabled": true, "copy": true,
	}, "feature.pages.ui.states.values"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources"}, map[string]bool{
		"data": true, "fields": true, "filters": true,
	}, "feature.pages.sources"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "data"}, map[string]bool{
		"operation": true, "params": true,
	}, "feature.pages.sources.data"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "fields"}, map[string]bool{
		"id": true, "widget": true, "required": true, "optional": true, "minLength": true,
		"maxLength": true, "label": true, "enum": true, "render": true, "autocomplete": true,
		"secret": true,
	}, "feature.pages.sources.fields"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "filters"}, map[string]bool{
		"id": true, "enum": true, "multiple": true, "label": true,
	}, "feature.pages.sources.filters"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"receivers"}, map[string]bool{
		"emitted_by": true, "actions": true,
	}, "feature.pages.receivers"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions"}, map[string]bool{
		"summary": true, "steps": true,
	}, "feature.pages.actions"); err != nil {
		return err
	}
	stepFields := map[string]bool{
		"id": true, "kind": true, "summary": true, "operation": true, "source": true,
		"broadcast": true, "views": true, "input": true, "output": true,
		"errors": true, "when": true, "goto": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps"}, stepFields, "feature.pages.actions.steps"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "views"}, map[string]bool{
		"type": true, "route": true, "page": true, "params": true, "returns": true,
		"container": true, "sources": true, "refresh_on_close": true,
		"widget": true, "state": true, "value": true,
	}, "feature.pages.actions.steps.views"); err != nil {
		return err
	}
	inputFields := map[string]bool{
		"id": true, "value": true, "type": true, "enum": true, "required": true,
		"optional": true, "default": true, "secret": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "input"}, inputFields, "feature.pages.actions.steps.input"); err != nil {
		return err
	}
	outputFields := map[string]bool{"id": true, "type": true, "description": true}
	if err := requireSupportedAt(s, []string{"actions", "steps", "output"}, outputFields, "feature.pages.actions.steps.output"); err != nil {
		return err
	}
	errorFields := map[string]bool{"error": true, "show": true, "field": true}
	if err := requireSupportedAt(s, []string{"actions", "steps", "errors"}, errorFields, "feature.pages.actions.steps.errors"); err != nil {
		return err
	}
	whenFields := map[string]bool{"input": true, "expr": true, "goto": true}
	if err := requireSupportedAt(s, []string{"actions", "steps", "when"}, whenFields, "feature.pages.actions.steps.when"); err != nil {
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
		Info: pageInfoScaffold{
			Name:    name,
			Summary: summary,
			Params:  map[string][]any{},
			Returns: map[string][]any{},
			Refs:    pageRefsScaffold{Inbound: []any{}, Outbound: []any{}},
			Topics:  content.Topics,
			Init:    content.Init,
		},
		UI: pageUIScaffold{
			Header: content.Header,
			Footer: content.Footer,
			Nav:    content.Nav,
			Aside:  content.Aside,
			Body:   content.Body,
		},
		Sources:   pageSourcesScaffold{Data: content.Sources, Fields: content.Fields},
		Receivers: map[string]pageReceiverScaffold{},
		Actions:   content.Actions,
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# %s\n\n", summary)
	if preset != "empty" {
		header += "# TODO: replace TODO operation/fields/triggers and page mount before make contract-check.\n\n"
	}
	return append([]byte(header), b...), nil
}

type pageScaffoldContent struct {
	Header  []pageWidgetScaffold
	Nav     []pageWidgetScaffold
	Body    []pageWidgetScaffold
	Aside   []pageWidgetScaffold
	Footer  []pageWidgetScaffold
	Fields  []pageFieldScaffold
	Sources map[string]any
	Actions map[string]pageActionScaffold
	Topics  map[string]pageTopicScaffold
	Init    []string
}

// pageScaffold 按预设组装骨架；预设集合是 contract-new 的代码内置词汇，不是契约版式。
func pageScaffold(preset string) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Header:  []pageWidgetScaffold{},
		Footer:  []pageWidgetScaffold{},
		Nav:     []pageWidgetScaffold{},
		Aside:   []pageWidgetScaffold{},
		Body:    []pageWidgetScaffold{},
		Topics:  map[string]pageTopicScaffold{},
		Actions: map[string]pageActionScaffold{},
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
		body(pageWidgetScaffold{ID: "title_copy", Widget: "_widgets.display.text.variants.body", Binds: []pageDataScaffold{{Field: "summary", Value: "sources.info.summary"}}})
	}
	load := func(source string) {
		action := "load_" + source
		c.Actions[action] = pageActionScaffold{
			Summary: "加载 " + source,
			Steps: []pageStepScaffold{
				{ID: "load", Kind: "operations", Summary: "加载 " + source, Source: source, Goto: "$end"},
			},
		}
		c.Init = append(c.Init, action)
	}
	readField := func(name string) pageFieldScaffold {
		return pageFieldScaffold{Name: name, Render: "text"}
	}
	writeField := func(name, widgetName string) pageFieldScaffold {
		return pageFieldScaffold{Name: name, Widget: widgetName, Required: true}
	}
	formBinds := func(fields ...string) []pageDataScaffold {
		var binds []pageDataScaffold
		for _, field := range fields {
			binds = append(binds, pageDataScaffold{Field: field, Value: "sources.fields." + field})
		}
		return binds
	}
	formAction := func(summary string, fields ...string) pageActionScaffold {
		step := pageStepScaffold{ID: "run", Kind: "operations", Summary: summary, Operation: "feature.flows.todo.operations.todo", Goto: "$end"}
		for _, field := range fields {
			step.Input = append(step.Input, pageStepInputScaffold{ID: field, Value: "form." + field})
		}
		return pageActionScaffold{Summary: summary, Steps: []pageStepScaffold{step}}
	}
	navAction := func(summary, route string) pageActionScaffold {
		return pageActionScaffold{Summary: summary, Steps: []pageStepScaffold{
			{ID: "navigate", Kind: "views", Summary: summary, Views: &pageStepViewsScaffold{Type: "navigate", Route: route}, Goto: "$end"},
		}}
	}

	switch preset {
	case "list":
		title()
		add("header", pageWidgetScaffold{ID: "create_btn", Widget: "_widgets.action.button.variants.primary", Triggers: []pageTriggerScaffold{{On: "click", Action: "create", Summary: "新建"}}})
		body(pageWidgetScaffold{ID: "data_table", Widget: "_widgets.display.table.variants.default", Binds: []pageDataScaffold{{Field: "id", Value: "sources.data.items"}}})
		add("footer", pageWidgetScaffold{ID: "pager", Widget: "_widgets.navigation.pagination.variants.default", Binds: []pageDataScaffold{{Field: "items", Value: "sources.data.items"}}})
		c.Sources = map[string]any{"items": scaffoldSource("list_items")}
		c.Fields = []pageFieldScaffold{readField("id")}
		c.Actions = map[string]pageActionScaffold{"create": navAction("新建", "feature.routes.routes.todo")}
		load("items")
	case "detail":
		title()
		body(pageWidgetScaffold{ID: "detail_fields", Widget: "_widgets.display.detail.variants.default", Binds: []pageDataScaffold{{Field: "id", Value: "sources.data.item"}}})
		c.Sources = map[string]any{"item": scaffoldSource("get_item")}
		c.Fields = []pageFieldScaffold{readField("id")}
		load("item")
	case "form":
		title()
		body(pageWidgetScaffold{ID: "main_form", Widget: "_widgets.input.form.variants.default", Binds: formBinds("name"), Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit", Summary: "提交"}}})
		c.Fields = []pageFieldScaffold{writeField("name", "string")}
		c.Actions = map[string]pageActionScaffold{"submit": formAction("提交", "name")}
	case "auth":
		body(pageWidgetScaffold{ID: "main_form", Widget: "_widgets.input.form.variants.default", Binds: formBinds("identifier", "password"), Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit", Summary: "提交"}}})
		c.Fields = []pageFieldScaffold{writeField("identifier", "string"), writeField("password", "password")}
		c.Actions = map[string]pageActionScaffold{"submit": formAction("提交", "identifier", "password")}
	case "dashboard":
		title()
		body(pageWidgetScaffold{ID: "main_chart", Widget: "_widgets.display.chart.variants.default", Binds: []pageDataScaffold{{Field: "label", Value: "sources.data.metrics"}, {Field: "value", Value: "sources.data.metrics"}}})
		c.Sources = map[string]any{"metrics": scaffoldSource("list_metrics")}
		c.Fields = []pageFieldScaffold{readField("label"), readField("value")}
		load("metrics")
	case "activity":
		title()
		body(pageWidgetScaffold{ID: "activity_timeline", Widget: "_widgets.display.timeline.variants.default", Binds: []pageDataScaffold{{Field: "id", Value: "sources.data.events"}}})
		c.Sources = map[string]any{"events": scaffoldSource("list_events")}
		c.Fields = []pageFieldScaffold{readField("id")}
		load("events")
	case "dialog":
		body(pageWidgetScaffold{ID: "dialog_title", Widget: "_widgets.display.text.variants.body", Binds: []pageDataScaffold{{Field: "summary", Value: "sources.info.summary"}}})
		add("footer", pageWidgetScaffold{ID: "cancel_btn", Widget: "_widgets.action.button.variants.secondary", Triggers: []pageTriggerScaffold{{On: "click", Action: "cancel", Summary: "关闭"}}})
		c.Actions = map[string]pageActionScaffold{
			"cancel": {
				Summary: "关闭",
				Steps: []pageStepScaffold{
					{ID: "close", Kind: "views", Summary: "关闭页面", Views: &pageStepViewsScaffold{Type: "close_page"}, Goto: "$end"},
				},
			},
		}
	case "empty":
		title()
	default:
		return nil, fmt.Errorf("unsupported page preset %s", preset)
	}
	return c, nil
}

func scaffoldSource(operation string) map[string]any {
	return map[string]any{"operation": "feature.flows.todo.operations." + operation}
}
