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
	Info          pageInfoScaffold              `yaml:"info"`
	UI            pageUIScaffold                `yaml:"ui"`
	Sources       pageSourcesScaffold           `yaml:"sources"`
	Topics        map[string]any                `yaml:"topics,omitempty"`
	Actions       map[string]pageActionScaffold `yaml:"actions,omitempty"`
}

type pageInfoScaffold struct {
	Name    string             `yaml:"name"`
	Summary string             `yaml:"summary"`
	Params  map[string][]any   `yaml:"params"`
	Returns map[string][]any   `yaml:"returns"`
	Refs    pageRefsScaffold   `yaml:"refs"`
	Init    []pageStepScaffold `yaml:"init"`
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
	Source         string                   `yaml:"source,omitempty"`
	Route          string                   `yaml:"route,omitempty"`
	Page           string                   `yaml:"page,omitempty"`
	Params         string                   `yaml:"params,omitempty"`
	Returns        string                   `yaml:"returns,omitempty"`
	Container      string                   `yaml:"container,omitempty"`
	Topic          string                   `yaml:"topic,omitempty"`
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
	ID        string                            `yaml:"id"`
	Summary   string                            `yaml:"summary,omitempty"`
	Widget    string                            `yaml:"widget"`
	Datas     []pageDataScaffold                `yaml:"datas,omitempty"`
	Triggers  []pageTriggerScaffold             `yaml:"triggers,omitempty"`
	States    map[string]pageLocalStateScaffold `yaml:"states,omitempty"`
	Visible   *bool                             `yaml:"visible,omitempty"`
	Animation string                            `yaml:"animation,omitempty"`
	Widgets   []pageWidgetScaffold              `yaml:"widgets,omitempty"`
}

type pageDataScaffold struct {
	Field string `yaml:"field"`
	Value string `yaml:"value"`
	Role  string `yaml:"role,omitempty"`
}

type pageLocalStateScaffold struct {
	Initial string   `yaml:"initial"`
	Values  []string `yaml:"values"`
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
		"do_not": true, "info": true, "sources": true, "topics": true,
		"ui": true, "actions": true,
	}, "feature.pages"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info"}, map[string]bool{
		"name": true, "summary": true, "params": true, "returns": true,
		"refs": true, "init": true,
	}, "feature.pages.info"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "refs"}, map[string]bool{
		"inbound": true, "outbound": true,
	}, "feature.pages.info.refs"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui"}, map[string]bool{
		"header": true, "footer": true, "nav": true, "aside": true, "body": true,
	}, "feature.pages.ui"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header"}, map[string]bool{
		"id": true, "summary": true, "widget": true, "datas": true,
		"triggers": true, "states": true, "visible": true, "animation": true,
		"widgets": true,
	}, "feature.pages.ui.header"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "datas"}, map[string]bool{
		"field": true, "value": true, "role": true,
	}, "feature.pages.ui.datas"); err != nil {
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
		"secret": true,
	}, "feature.pages.sources.fields"); err != nil {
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
		"source": true, "route": true, "page": true, "params": true, "returns": true,
		"container": true, "topic": true, "widget": true, "state": true, "value": true,
		"sources": true, "refresh_on_close": true, "input": true, "output": true,
		"errors": true, "rules": true, "when": true, "goto": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps"}, stepFields, "feature.pages.actions.steps"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "init"}, stepFields, "feature.pages.info.init"); err != nil {
		return err
	}
	inputFields := map[string]bool{
		"id": true, "value": true, "type": true, "enum": true, "required": true,
		"optional": true, "default": true, "secret": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "input"}, inputFields, "feature.pages.actions.steps.input"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "init", "input"}, inputFields, "feature.pages.info.init.input"); err != nil {
		return err
	}
	outputFields := map[string]bool{"id": true, "type": true, "description": true}
	if err := requireSupportedAt(s, []string{"actions", "steps", "output"}, outputFields, "feature.pages.actions.steps.output"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "init", "output"}, outputFields, "feature.pages.info.init.output"); err != nil {
		return err
	}
	whenFields := map[string]bool{"input": true, "expr": true, "goto": true}
	if err := requireSupportedAt(s, []string{"actions", "steps", "when"}, whenFields, "feature.pages.actions.steps.when"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "init", "when"}, whenFields, "feature.pages.info.init.when"); err != nil {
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
			Init:    content.Init,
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
	Header  []pageWidgetScaffold
	Nav     []pageWidgetScaffold
	Body    []pageWidgetScaffold
	Aside   []pageWidgetScaffold
	Footer  []pageWidgetScaffold
	Fields  []pageFieldScaffold
	Sources map[string]any
	Actions map[string]pageActionScaffold
	Init    []pageStepScaffold
}

// pageScaffold 按预设组装骨架；预设集合是 contract-new 的代码内置词汇，不是契约版式。
func pageScaffold(preset string) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Header: []pageWidgetScaffold{},
		Footer: []pageWidgetScaffold{},
		Nav:    []pageWidgetScaffold{},
		Aside:  []pageWidgetScaffold{},
		Body:   []pageWidgetScaffold{},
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
		body(pageWidgetScaffold{ID: "title_copy", Widget: "_widgets.display.text.variants.body", Datas: []pageDataScaffold{{Field: "summary", Value: "info.summary"}}})
	}
	load := func(source string) {
		c.Init = append(c.Init, pageStepScaffold{ID: "load_" + source, Kind: "backend", Summary: "加载 " + source, Source: source})
	}
	readField := func(name, source string) pageFieldScaffold {
		return pageFieldScaffold{Name: name, Render: "text"}
	}
	writeField := func(name, widgetName string) pageFieldScaffold {
		return pageFieldScaffold{Name: name, Widget: widgetName, Required: true}
	}
	formDatas := func(fields ...string) []pageDataScaffold {
		var datas []pageDataScaffold
		for _, field := range fields {
			datas = append(datas, pageDataScaffold{Field: field, Value: "form." + field})
		}
		return datas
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
		add("header", pageWidgetScaffold{ID: "create_btn", Widget: "_widgets.action.button.variants.primary", Triggers: []pageTriggerScaffold{{On: "click", Action: "create", Summary: "新建"}}})
		body(pageWidgetScaffold{ID: "data_table", Widget: "_widgets.display.table.variants.default", Datas: []pageDataScaffold{{Field: "id", Value: "init.returns.items"}}})
		add("footer", pageWidgetScaffold{ID: "pager", Widget: "_widgets.navigation.pagination.variants.default", Datas: []pageDataScaffold{{Field: "items", Value: "init.returns.items", Role: "items"}}})
		c.Sources = map[string]any{"items": scaffoldSource("todo.items")}
		c.Fields = []pageFieldScaffold{readField("id", "items")}
		c.Actions = map[string]pageActionScaffold{"create": scaffoldAction("新建")}
		load("items")
	case "detail":
		title()
		body(pageWidgetScaffold{ID: "detail_fields", Widget: "_widgets.display.detail.variants.default", Datas: []pageDataScaffold{{Field: "id", Value: "init.returns.item"}}})
		c.Sources = map[string]any{"item": scaffoldSource("todo.item")}
		c.Fields = []pageFieldScaffold{readField("id", "item")}
		load("item")
	case "form":
		title()
		body(pageWidgetScaffold{ID: "main_form", Widget: "_widgets.input.form.variants.default", Datas: formDatas("name"), Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit", Summary: "提交"}}})
		c.Fields = []pageFieldScaffold{writeField("name", "string")}
		c.Actions = map[string]pageActionScaffold{"submit": formAction("提交", "name")}
	case "auth":
		body(pageWidgetScaffold{ID: "main_form", Widget: "_widgets.input.form.variants.default", Datas: formDatas("identifier", "password"), Triggers: []pageTriggerScaffold{{On: "submit", Action: "submit", Summary: "提交"}}})
		c.Fields = []pageFieldScaffold{writeField("identifier", "string"), writeField("password", "password")}
		c.Actions = map[string]pageActionScaffold{"submit": formAction("提交", "identifier", "password")}
	case "dashboard":
		title()
		body(pageWidgetScaffold{ID: "main_chart", Widget: "_widgets.display.chart.variants.default", Datas: []pageDataScaffold{{Field: "label", Value: "init.returns.metrics", Role: "x"}, {Field: "value", Value: "init.returns.metrics", Role: "series"}}})
		c.Sources = map[string]any{"metrics": scaffoldSource("todo.metrics")}
		c.Fields = []pageFieldScaffold{readField("label", "metrics"), readField("value", "metrics")}
		load("metrics")
	case "activity":
		title()
		body(pageWidgetScaffold{ID: "activity_timeline", Widget: "_widgets.display.timeline.variants.default", Datas: []pageDataScaffold{{Field: "id", Value: "init.returns.events"}}})
		c.Sources = map[string]any{"events": scaffoldSource("todo.events")}
		c.Fields = []pageFieldScaffold{readField("id", "events")}
		load("events")
	case "dialog":
		body(pageWidgetScaffold{ID: "dialog_title", Widget: "_widgets.display.text.variants.body", Datas: []pageDataScaffold{{Field: "summary", Value: "info.summary"}}})
		add("footer", pageWidgetScaffold{ID: "cancel_btn", Widget: "_widgets.action.button.variants.secondary", Triggers: []pageTriggerScaffold{{On: "click", Action: "cancel", Summary: "关闭"}}})
		c.Actions = map[string]pageActionScaffold{
			"cancel": {
				Summary: "关闭",
				Steps:   []pageStepScaffold{{ID: "close", Kind: "close_page", Summary: "关闭页面", Goto: "$end"}},
			},
		}
	case "empty":
		title()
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
