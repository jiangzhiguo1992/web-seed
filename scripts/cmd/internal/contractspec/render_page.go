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
	Sources       map[string]pageSourceScaffold   `yaml:"sources"`
	Receivers     map[string]pageReceiverScaffold `yaml:"receivers"`
	Actions       map[string]pageActionScaffold   `yaml:"actions"`
}

type pageInfoScaffold struct {
	Name         string           `yaml:"name"`
	Summary      string           `yaml:"summary"`
	Presentation string           `yaml:"presentation,omitempty"`
	Params       map[string][]any `yaml:"params"`
	Returns      map[string][]any `yaml:"returns"`
	Refs         pageRefsScaffold `yaml:"refs"`
	Topics       []string         `yaml:"topics"`
	Init         []string         `yaml:"init"`
}

type pageReceiverScaffold struct {
	EmittedBy []string `yaml:"emitted_by"`
	Actions   []string `yaml:"actions"`
}

type pageSourceScaffold struct {
	Actions []pageSourceActionScaffold `yaml:"actions"`
	Widgets []string                   `yaml:"widgets"`
}

type pageSourceActionScaffold struct {
	Action string `yaml:"action"`
	From   string `yaml:"from"`
	Field  string `yaml:"field,omitempty"`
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

type pageActionScaffold struct {
	Summary string               `yaml:"summary"`
	Params  []pageParamScaffold  `yaml:"params"`
	Returns []pageReturnScaffold `yaml:"returns"`
	Steps   []pageStepScaffold   `yaml:"steps"`
}

type pageParamScaffold struct {
	ID          string `yaml:"id"`
	Type        string `yaml:"type"`
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
}

type pageReturnScaffold struct {
	ID          string `yaml:"id"`
	Type        string `yaml:"type"`
	Description string `yaml:"description"`
}

type pageStepScaffold struct {
	ID        string                   `yaml:"id"`
	Kind      string                   `yaml:"kind"`
	Summary   string                   `yaml:"summary"`
	Operation string                   `yaml:"operation,omitempty"`
	Broadcast string                   `yaml:"broadcast,omitempty"`
	Views     *pageStepViewsScaffold   `yaml:"views,omitempty"`
	Input     []pageStepInputScaffold  `yaml:"input,omitempty"`
	Output    []pageStepOutputScaffold `yaml:"output,omitempty"`
	Errors    []pageErrorScaffold      `yaml:"errors,omitempty"`
	When      []pageWhenBranchScaffold `yaml:"when,omitempty"`
	Goto      string                   `yaml:"goto"`
}

type pageStepViewsScaffold struct {
	Kind   string `yaml:"kind"`
	Target string `yaml:"target,omitempty"`
	State  string `yaml:"state,omitempty"`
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
	ID          string                            `yaml:"id"`
	Summary     string                            `yaml:"summary,omitempty"`
	Widget      string                            `yaml:"widget"`
	Animation   string                            `yaml:"animation,omitempty"`
	Visible     string                            `yaml:"visible,omitempty"`
	OnCreated   string                            `yaml:"on_created,omitempty"`
	OnDestroyed string                            `yaml:"on_destroyed,omitempty"`
	Props       []pagePropScaffold                `yaml:"props,omitempty"`
	Triggers    []pageTriggerScaffold             `yaml:"triggers,omitempty"`
	States      map[string]pageLocalStateScaffold `yaml:"states,omitempty"`
	Container   string                            `yaml:"container,omitempty"`
	Childrens   []pageWidgetScaffold              `yaml:"childrens,omitempty"`
}

type pagePropScaffold struct {
	Bind   string                  `yaml:"bind,omitempty"`
	Type   string                  `yaml:"type,omitempty"`
	Fields []pagePropFieldScaffold `yaml:"fields,omitempty"`
	Values []pagePropValueScaffold `yaml:"values,omitempty"`
}

type pagePropFieldScaffold struct {
	Name         string `yaml:"name"`
	Type         string `yaml:"type"`
	Nullable     bool   `yaml:"nullable"`
	Edit         bool   `yaml:"edit"`
	Label        string `yaml:"label,omitempty"`
	Widget       string `yaml:"widget,omitempty"`
	Render       string `yaml:"render,omitempty"`
	Enum         string `yaml:"enum,omitempty"`
	Autocomplete string `yaml:"autocomplete,omitempty"`
	Secret       bool   `yaml:"secret,omitempty"`
	MinLength    int    `yaml:"minLength,omitempty"`
	MaxLength    int    `yaml:"maxLength,omitempty"`
}

type pagePropValueScaffold struct {
	Value    string `yaml:"value"`
	Label    string `yaml:"label"`
	Keywords string `yaml:"keywords,omitempty"`
}

type pageStateEffectScaffold struct {
	Visible  *bool `yaml:"visible,omitempty"`
	Disabled *bool `yaml:"disabled,omitempty"`
}

type pageLocalStateScaffold struct {
	Initial   string                             `yaml:"initial"`
	OnChanged map[string][]string                `yaml:"on_changed"`
	Effects   map[string]pageStateEffectScaffold `yaml:"effects,omitempty"`
}

type pageTriggerScaffold struct {
	On      string `yaml:"on"`
	Action  string `yaml:"action"`
	Enable  string `yaml:"enable,omitempty"`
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
		"name": true, "summary": true, "presentation": true, "params": true, "returns": true,
		"refs": true, "topics": true, "init": true,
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
		"id": true, "summary": true, "widget": true, "animation": true, "visible": true,
		"on_created": true, "on_destroyed": true, "props": true,
		"triggers": true, "states": true, "container": true, "childrens": true,
	}, "feature.pages.ui.header"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "props"}, map[string]bool{
		"bind": true, "type": true, "fields": true, "values": true,
	}, "feature.pages.ui.props"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "props", "fields"}, map[string]bool{
		"name": true, "type": true, "nullable": true, "default": true, "expr": true,
		"edit": true, "label": true, "widget": true, "enum": true, "render": true,
		"autocomplete": true, "secret": true, "minLength": true, "maxLength": true,
	}, "feature.pages.ui.props.fields"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "triggers"}, map[string]bool{
		"on": true, "action": true, "enable": true, "summary": true,
	}, "feature.pages.ui.triggers"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "states"}, map[string]bool{
		"initial": true, "on_changed": true, "effects": true,
	}, "feature.pages.ui.states"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "states", "effects"}, map[string]bool{
		"visible": true, "disabled": true, "copy": true,
	}, "feature.pages.ui.states.effects"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources"}, map[string]bool{
		"actions": true, "widgets": true,
	}, "feature.pages.sources"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"sources", "actions"}, map[string]bool{
		"action": true, "from": true, "field": true,
	}, "feature.pages.sources.actions"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"receivers"}, map[string]bool{
		"emitted_by": true, "actions": true,
	}, "feature.pages.receivers"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions"}, map[string]bool{
		"summary": true, "params": true, "returns": true, "steps": true,
	}, "feature.pages.actions"); err != nil {
		return err
	}
	stepFields := map[string]bool{
		"id": true, "kind": true, "summary": true, "operation": true,
		"broadcast": true, "views": true, "input": true, "output": true,
		"errors": true, "when": true, "goto": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps"}, stepFields, "feature.pages.actions.steps"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "views"}, map[string]bool{
		"kind": true, "target": true, "state": true,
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
	content, err := pageScaffold(preset, name)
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
			Name:         name,
			Summary:      summary,
			Presentation: content.Presentation,
			Params:       map[string][]any{},
			Returns:      map[string][]any{},
			Refs:         pageRefsScaffold{Inbound: []any{}, Outbound: []any{}},
			Topics:       content.Topics,
			Init:         content.Init,
		},
		UI: pageUIScaffold{
			Header: content.Header,
			Footer: content.Footer,
			Nav:    content.Nav,
			Aside:  content.Aside,
			Body:   content.Body,
		},
		Sources:   content.Sources,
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
	Presentation string
	Header       []pageWidgetScaffold
	Nav          []pageWidgetScaffold
	Body         []pageWidgetScaffold
	Aside        []pageWidgetScaffold
	Footer       []pageWidgetScaffold
	Sources      map[string]pageSourceScaffold
	Actions      map[string]pageActionScaffold
	Topics       []string
	Init         []string
}

// pageScaffold 按预设组装骨架；预设集合是 contract-new 的代码内置词汇，不是契约版式。
func pageScaffold(preset, name string) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Presentation: "dialog",
		Header:       []pageWidgetScaffold{},
		Footer:       []pageWidgetScaffold{},
		Nav:          []pageWidgetScaffold{},
		Aside:        []pageWidgetScaffold{},
		Body:         []pageWidgetScaffold{},
		Topics:       []string{},
		Sources:      map[string]pageSourceScaffold{},
		Actions:      map[string]pageActionScaffold{},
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
	actionID := func(action string) string {
		return "feature.pages." + name + ".actions." + action
	}
	title := func() {
		body(pageWidgetScaffold{
			ID: "title_copy", Summary: "标题", Widget: "_widgets.display.text.variants.body",
			Props: []pagePropScaffold{{Bind: "info", Type: "_types.structures.object", Fields: []pagePropFieldScaffold{{Name: "summary", Type: "_types.basics.string", Nullable: false, Edit: false}}}},
		})
	}
	whenStep := func(field string) pageStepScaffold {
		return pageStepScaffold{
			ID: "check", Kind: "when", Summary: "TODO: 替换为 operation 调用",
			Input: []pageStepInputScaffold{{ID: field, Value: "params." + field, Type: "_types.basics.string"}},
			When:  []pageWhenBranchScaffold{{Input: field, Expr: "input." + field + " != ''", Goto: "$end"}},
			Goto:  "$end",
		}
	}
	load := func(source, widgetID string, fields ...string) {
		action := "load_" + source
		params := make([]pageParamScaffold, 0, len(fields))
		for _, field := range fields {
			params = append(params, pageParamScaffold{ID: field, Type: "_types.basics.string", Required: true, Description: "TODO: 来源参数"})
		}
		c.Actions[action] = pageActionScaffold{
			Summary: "加载 " + source,
			Params:  params,
			Returns: []pageReturnScaffold{},
			Steps:   []pageStepScaffold{whenStep(fields[0])},
		}
		c.Init = append(c.Init, actionID(action))
		entry := c.Sources[source]
		entry.Actions = []pageSourceActionScaffold{{Action: actionID(action), From: "params"}}
		entry.Widgets = append(entry.Widgets, widgetID)
		c.Sources[source] = entry
	}
	bindSource := func(source, typeName string, fields ...pagePropFieldScaffold) []pagePropScaffold {
		return []pagePropScaffold{{Bind: source, Type: typeName, Fields: fields}}
	}
	readField := func(name string) pagePropFieldScaffold {
		return pagePropFieldScaffold{Name: name, Type: "_types.basics.string", Nullable: true, Edit: false}
	}
	writeField := func(name, widgetName string) pagePropFieldScaffold {
		return pagePropFieldScaffold{Name: name, Type: "_types.basics.string", Nullable: false, Edit: true, Widget: widgetName}
	}
	formAction := func(summary string, fields ...string) pageActionScaffold {
		params := []pageParamScaffold{}
		inputs := []pageStepInputScaffold{}
		branches := []pageWhenBranchScaffold{}
		for _, field := range fields {
			params = append(params, pageParamScaffold{ID: field, Type: "_types.basics.string", Required: true, Description: "TODO: 表单字段"})
			inputs = append(inputs, pageStepInputScaffold{ID: field, Value: "form." + field, Type: "_types.basics.string"})
			branches = append(branches, pageWhenBranchScaffold{Input: field, Expr: "input." + field + " != ''", Goto: "$end"})
		}
		return pageActionScaffold{Summary: summary, Params: params, Returns: []pageReturnScaffold{}, Steps: []pageStepScaffold{
			{ID: "run", Kind: "when", Summary: summary, Input: inputs, When: branches, Goto: "$end"},
		}}
	}
	navAction := func(summary, route string) pageActionScaffold {
		return pageActionScaffold{Summary: summary, Params: []pageParamScaffold{}, Returns: []pageReturnScaffold{}, Steps: []pageStepScaffold{
			{ID: "navigate", Kind: "views", Summary: summary, Views: &pageStepViewsScaffold{Kind: "navigate", Target: route}, Goto: "$end"},
		}}
	}

	switch preset {
	case "list":
		title()
		add("header", pageWidgetScaffold{ID: "create_btn", Summary: "新建", Widget: "_widgets.action.button.variants.primary", Triggers: []pageTriggerScaffold{{On: "click", Action: actionID("create"), Summary: "新建"}}})
		body(pageWidgetScaffold{ID: "data_table", Summary: "列表", Widget: "_widgets.display.table.variants.default", Props: bindSource("items", "_types.structures.object", readField("id"))})
		add("footer", pageWidgetScaffold{ID: "pager", Summary: "分页", Widget: "_widgets.navigation.pagination.variants.default", Props: bindSource("items", "_types.structures.object", readField("id"))})
		c.Actions["create"] = navAction("新建", "feature.routes.routes.todo")
		load("items", "data_table", "id")
		entry := c.Sources["items"]
		entry.Widgets = append(entry.Widgets, "pager")
		c.Sources["items"] = entry
	case "detail":
		title()
		body(pageWidgetScaffold{ID: "detail_fields", Summary: "详情", Widget: "_widgets.display.detail.variants.default", Props: bindSource("item", "_types.structures.object", readField("id"))})
		load("item", "detail_fields", "id")
	case "form":
		title()
		body(pageWidgetScaffold{ID: "main_form", Summary: "表单", Widget: "_widgets.input.form.variants.default", Props: bindSource("form", "_types.structures.object", writeField("name", "string")), Triggers: []pageTriggerScaffold{{On: "submit", Action: actionID("submit"), Summary: "提交"}}})
		c.Actions["submit"] = formAction("提交", "name")
		entry := c.Sources["form"]
		entry.Actions = []pageSourceActionScaffold{{Action: actionID("submit"), From: "params"}}
		entry.Widgets = []string{"main_form"}
		c.Sources["form"] = entry
	case "auth":
		body(pageWidgetScaffold{ID: "main_form", Summary: "登录表单", Widget: "_widgets.input.form.variants.default", Props: bindSource("form", "_types.structures.object", writeField("identifier", "string"), writeField("password", "password")), Triggers: []pageTriggerScaffold{{On: "submit", Action: actionID("submit"), Summary: "登录"}}})
		c.Actions["submit"] = formAction("登录", "identifier", "password")
		entry := c.Sources["form"]
		entry.Actions = []pageSourceActionScaffold{{Action: actionID("submit"), From: "params"}}
		entry.Widgets = []string{"main_form"}
		c.Sources["form"] = entry
	case "dashboard":
		title()
		body(pageWidgetScaffold{ID: "main_chart", Summary: "指标图", Widget: "_widgets.display.chart.variants.default", Props: bindSource("metrics", "_types.structures.object", readField("label"), readField("value"))})
		load("metrics", "main_chart", "label", "value")
	case "activity":
		title()
		body(pageWidgetScaffold{ID: "activity_timeline", Summary: "活动流", Widget: "_widgets.display.timeline.variants.default", Props: bindSource("events", "_types.structures.object", readField("id"))})
		load("events", "activity_timeline", "id")
	case "dialog":
		c.Presentation = "dialog"
		body(pageWidgetScaffold{
			ID: "dialog_title", Summary: "标题", Widget: "_widgets.display.text.variants.body",
			Props: []pagePropScaffold{{Bind: "info", Type: "_types.structures.object", Fields: []pagePropFieldScaffold{{Name: "summary", Type: "_types.basics.string", Nullable: false, Edit: false}}}},
		})
		add("footer", pageWidgetScaffold{ID: "cancel_btn", Summary: "关闭", Widget: "_widgets.action.button.variants.secondary", Triggers: []pageTriggerScaffold{{On: "click", Action: actionID("cancel"), Summary: "关闭"}}})
		c.Actions["cancel"] = pageActionScaffold{
			Summary: "关闭", Params: []pageParamScaffold{}, Returns: []pageReturnScaffold{},
			Steps: []pageStepScaffold{{ID: "close", Kind: "views", Summary: "关闭页面", Views: &pageStepViewsScaffold{Kind: "close_page"}, Goto: "$end"}},
		}
	case "empty":
		title()
	default:
		return nil, fmt.Errorf("unsupported page preset %s", preset)
	}
	return c, nil
}
