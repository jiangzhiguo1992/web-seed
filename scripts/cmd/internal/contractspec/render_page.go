package contractspec

import (
	"fmt"
	"strings"
)

// pageFileScaffold 是 feature.pages 的最小合法骨架；页面结构只在 ui 的五个槽位中表达。
type pageFileScaffold struct {
	ID            string                        `yaml:"id"`
	Summary       string                        `yaml:"summary"`
	OwnerClient   string                        `yaml:"owner_client"`
	SchemaVersion int                           `yaml:"schema_version"`
	Stability     string                        `yaml:"stability"`
	DoNot         []string                      `yaml:"do_not"`
	Info          pageInfoScaffold              `yaml:"info"`
	UI            pageUIScaffold                `yaml:"ui"`
	Sources       map[string]pageSourceScaffold `yaml:"sources"`
	Actions       map[string]pageActionScaffold `yaml:"actions"`
}

type pageInfoScaffold struct {
	Name    string              `yaml:"name"`
	Clients []string            `yaml:"clients"`
	Params  map[string][]any    `yaml:"params"`
	Returns map[string][]any    `yaml:"returns"`
	Routes  pageRoutesScaffold  `yaml:"routes"`
	Topics  []pageTopicScaffold `yaml:"topics"`
	Inits   []string            `yaml:"inits"`
}

type pageRoutesScaffold struct {
	Entry   []any `yaml:"entry"`
	Exit    []any `yaml:"exit"`
	Nav     []any `yaml:"nav"`
	Overlay []any `yaml:"overlay"`
}

type pageTopicScaffold struct {
	ID       string `yaml:"id"`
	Consumer string `yaml:"consumer"`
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
	Nullable    bool   `yaml:"nullable"`
	Default     any    `yaml:"default,omitempty"`
	Description string `yaml:"description"`
}

type pageReturnScaffold struct {
	ID          string `yaml:"id"`
	Type        string `yaml:"type"`
	Value       string `yaml:"value,omitempty"`
	Description string `yaml:"description"`
}

type pageStepScaffold struct {
	ID        string                   `yaml:"id"`
	Kind      string                   `yaml:"kind"`
	Summary   string                   `yaml:"summary"`
	Input     []pageStepInputScaffold  `yaml:"input"`
	Output    []pageStepOutputScaffold `yaml:"output"`
	Errors    []pageErrorScaffold      `yaml:"errors"`
	Operation string                   `yaml:"operation,omitempty"`
	Broadcast string                   `yaml:"broadcast,omitempty"`
	Views     *pageStepViewsScaffold   `yaml:"views,omitempty"`
	When      []pageWhenBranchScaffold `yaml:"when,omitempty"`
	Goto      string                   `yaml:"goto"`
}

type pageStepViewsScaffold struct {
	Kind   string `yaml:"kind"`
	Target string `yaml:"target,omitempty"`
}

type pageStepInputScaffold struct {
	ID          string `yaml:"id"`
	Value       string `yaml:"value"`
	Description string `yaml:"description"`
	Default     any    `yaml:"default,omitempty"`
}

type pageStepOutputScaffold struct {
	ID       string `yaml:"id"`
	Type     string `yaml:"type"`
	Nullable bool   `yaml:"nullable"`
}

type pageErrorScaffold struct {
	Error       string   `yaml:"error"`
	Show        string   `yaml:"show"`
	Description string   `yaml:"description"`
	Sources     []string `yaml:"sources"`
}

type pageWhenBranchScaffold struct {
	Input string `yaml:"input"`
	Expr  string `yaml:"expr"`
	Goto  string `yaml:"goto"`
}

type pageWidgetScaffold struct {
	ID          string                 `yaml:"id"`
	Summary     string                 `yaml:"summary"`
	Widget      string                 `yaml:"widget"`
	Visible     string                 `yaml:"visible,omitempty"`
	OnCreated   string                 `yaml:"on_created,omitempty"`
	OnDestroyed string                 `yaml:"on_destroyed,omitempty"`
	OnRefreshed string                 `yaml:"on_refreshed,omitempty"`
	Props       []pagePropScaffold     `yaml:"props,omitempty"`
	Triggers    []pageTriggerScaffold  `yaml:"triggers,omitempty"`
	Container   *pageContainerScaffold `yaml:"container,omitempty"`
	Children    []pageWidgetScaffold   `yaml:"children,omitempty"`
}

type pagePropScaffold struct {
	Bind   string                  `yaml:"bind"`
	Type   string                  `yaml:"type"`
	Fields []pagePropFieldScaffold `yaml:"fields"`
}

type pagePropFieldScaffold struct {
	Description  string `yaml:"description"`
	Name         string `yaml:"name"`
	Type         string `yaml:"type"`
	Nullable     bool   `yaml:"nullable"`
	Edit         bool   `yaml:"edit"`
	Autocomplete string `yaml:"autocomplete,omitempty"`
	Secret       bool   `yaml:"secret,omitempty"`
}

type pageContainerScaffold struct {
	Scroll   string                      `yaml:"scroll"`
	Overflow string                      `yaml:"overflow"`
	Stretch  bool                        `yaml:"stretch"`
	Items    []pageContainerItemScaffold `yaml:"items"`
}

type pageContainerItemScaffold struct {
	ID     string `yaml:"id"`
	Layout string `yaml:"layout"`
}

type pageTriggerScaffold struct {
	Event   string `yaml:"event"`
	Action  string `yaml:"action"`
	Enable  string `yaml:"enable,omitempty"`
	Summary string `yaml:"summary"`
}

func pageRoutesFromActions(fileID string, actions map[string]pageActionScaffold) pageRoutesScaffold {
	routes := pageRoutesScaffold{
		Entry:   []any{},
		Exit:    []any{},
		Nav:     []any{},
		Overlay: []any{},
	}
	hasExit := false
	for name, action := range actions {
		for _, step := range action.Steps {
			if step.Views == nil {
				continue
			}
			ref := fileID + ".actions." + name + ".steps." + step.ID
			switch step.Views.Kind {
			case "navigate":
				routes.Nav = append(routes.Nav, map[string]any{"action": ref, "target": step.Views.Target})
			case "open_page":
				routes.Overlay = append(routes.Overlay, map[string]any{"action": ref, "target": step.Views.Target})
			case "close_self":
				if !hasExit {
					routes.Exit = []any{}
					hasExit = true
				}
				routes.Exit = append(routes.Exit, map[string]any{"action": ref})
			}
		}
	}
	return routes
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
		"id": true, "summary": true, "owner_client": true, "schema_version": true, "stability": true,
		"do_not": true, "info": true, "sources": true, "ui": true, "actions": true,
	}, "feature.pages"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info"}, map[string]bool{
		"name": true, "summary": true, "clients": true, "params": true, "returns": true,
		"routes": true, "topics": true, "inits": true,
	}, "feature.pages.info"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "routes"}, map[string]bool{
		"entry": true, "exit": true, "nav": true, "overlay": true,
	}, "feature.pages.info.routes"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "params"}, map[string]bool{
		"id": true, "type": true, "required": true, "description": true,
	}, "feature.pages.info.params"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"info", "returns"}, map[string]bool{
		"id": true, "type": true, "required": true, "description": true,
	}, "feature.pages.info.returns"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui"}, map[string]bool{
		"header": true, "footer": true, "nav": true, "aside": true, "body": true,
	}, "feature.pages.ui"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header"}, map[string]bool{
		"id": true, "summary": true, "widget": true, "visible": true,
		"on_created": true, "on_destroyed": true, "on_refreshed": true, "props": true,
		"triggers": true, "container": true, "children": true,
	}, "feature.pages.ui.header"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "props"}, map[string]bool{
		"bind": true, "type": true, "fields": true,
	}, "feature.pages.ui.props"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "props", "fields"}, map[string]bool{
		"description": true, "name": true, "type": true, "nullable": true, "default": true,
		"expr": true, "edit": true, "autocomplete": true, "secret": true,
	}, "feature.pages.ui.props.fields"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "triggers"}, map[string]bool{
		"event": true, "action": true, "enable": true, "summary": true,
	}, "feature.pages.ui.triggers"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "container"}, map[string]bool{
		"scroll": true, "overflow": true, "stretch": true, "items": true,
	}, "feature.pages.ui.container"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "container", "items"}, map[string]bool{
		"id": true, "layout": true,
	}, "feature.pages.ui.container.items"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"ui", "header", "children"}, map[string]bool{
		"id": true, "summary": true, "widget": true, "visible": true,
		"on_created": true, "on_destroyed": true, "on_refreshed": true, "props": true,
		"triggers": true, "container": true, "children": true,
	}, "feature.pages.ui.children"); err != nil {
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
	if err := requireSupportedAt(s, []string{"actions"}, map[string]bool{
		"summary": true, "params": true, "returns": true, "steps": true,
	}, "feature.pages.actions"); err != nil {
		return err
	}
	stepFields := map[string]bool{
		"id": true, "kind": true, "summary": true, "input": true, "output": true,
		"errors": true, "operation": true, "broadcast": true, "views": true,
		"when": true, "goto": true,
	}
	if err := requireSupportedAt(s, []string{"actions", "steps"}, stepFields, "feature.pages.actions.steps"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "views"}, map[string]bool{
		"kind": true, "target": true,
	}, "feature.pages.actions.steps.views"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "input"}, map[string]bool{
		"id": true, "value": true, "description": true, "default": true,
	}, "feature.pages.actions.steps.input"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "output"}, map[string]bool{
		"id": true, "type": true, "nullable": true, "description": true,
	}, "feature.pages.actions.steps.output"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "errors"}, map[string]bool{
		"error": true, "show": true, "description": true, "sources": true,
	}, "feature.pages.actions.steps.errors"); err != nil {
		return err
	}
	if err := requireSupportedAt(s, []string{"actions", "steps", "when"}, map[string]bool{
		"input": true, "expr": true, "goto": true,
	}, "feature.pages.actions.steps.when"); err != nil {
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
func RenderPage(s *Schema, name, summary string, clients ...string) ([]byte, error) {
	return RenderPagePreset(s, "empty", name, summary, clients...)
}

// RenderPagePreset 按预设生成页面骨架；预设只是 contract-new 的代码内置词汇。
func RenderPagePreset(s *Schema, preset, name, summary string, clients ...string) ([]byte, error) {
	for i, client := range clients {
		if client != "" && !strings.HasPrefix(client, "platform.registry.clients.") {
			clients[i] = "platform.registry.clients." + client
		}
	}
	if len(clients) == 0 {
		return nil, fmt.Errorf("RenderPagePreset: at least one client is required")
	}
	if err := validatePageScaffoldInput(s, name, summary); err != nil {
		return nil, err
	}
	routeClient := strings.TrimPrefix(clients[0], "platform.registry.clients.")
	content, err := pageScaffold(preset, name, routeClient)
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
		OwnerClient:   clients[0],
		Stability:     scaffoldStability,
		DoNot:         []string{fmt.Sprintf("TODO: %s 实例级负向约束", name)},
		Info: pageInfoScaffold{
			Name:    name,
			Clients: clients,
			Params:  map[string][]any{},
			Returns: map[string][]any{},
			Routes:  pageRoutesFromActions(fileID, content.Actions),
			Topics:  content.Topics,
			Inits:   content.Inits,
		},
		UI: pageUIScaffold{
			Header: content.Header,
			Footer: content.Footer,
			Nav:    content.Nav,
			Aside:  content.Aside,
			Body:   content.Body,
		},
		Sources: content.Sources,
		Actions: content.Actions,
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
	Sources map[string]pageSourceScaffold
	Actions map[string]pageActionScaffold
	Topics  []pageTopicScaffold
	Inits   []string
}

// pageScaffold 按预设组装骨架；预设集合是 contract-new 的代码内置词汇，不是契约版式。
func pageScaffold(preset, name, client string) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Header:  []pageWidgetScaffold{},
		Footer:  []pageWidgetScaffold{},
		Nav:     []pageWidgetScaffold{},
		Aside:   []pageWidgetScaffold{},
		Body:    []pageWidgetScaffold{},
		Topics:  []pageTopicScaffold{},
		Sources: map[string]pageSourceScaffold{},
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
	actionID := func(action string) string {
		return "feature.pages." + name + ".actions." + action
	}
	title := func() {
		body(pageWidgetScaffold{
			ID: "title_copy", Summary: "标题", Widget: "_widgets.display.text.variants.body",
			Props: []pagePropScaffold{{Bind: "info", Type: "_types.structures.object", Fields: []pagePropFieldScaffold{{Description: "页面标题", Name: "summary", Type: "_types.basics.string", Nullable: false, Edit: false}}}},
		})
	}
	whenStep := func(field string) pageStepScaffold {
		return pageStepScaffold{
			ID: "check", Kind: "when", Summary: "TODO: 替换为 operation 调用",
			Input:  []pageStepInputScaffold{{ID: field, Value: "params." + field, Description: "TODO: 来源参数"}},
			When:   []pageWhenBranchScaffold{{Input: field, Expr: "input." + field + " != ''", Goto: "$end"}},
			Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Goto: "$end",
		}
	}
	load := func(source, widgetID string, fields ...string) {
		action := "load_" + source
		params := make([]pageParamScaffold, 0, len(fields))
		for _, field := range fields {
			params = append(params, pageParamScaffold{ID: field, Type: "_types.basics.string", Nullable: false, Description: "TODO: 来源参数"})
		}
		c.Actions[action] = pageActionScaffold{
			Summary: "加载 " + source,
			Params:  params,
			Returns: []pageReturnScaffold{},
			Steps:   []pageStepScaffold{whenStep(fields[0])},
		}
		c.Inits = append(c.Inits, actionID(action))
		entry := c.Sources[source]
		entry.Actions = []pageSourceActionScaffold{{Action: actionID(action), From: "params"}}
		entry.Widgets = append(entry.Widgets, widgetID)
		c.Sources[source] = entry
	}
	bindSource := func(source, typeName string, fields ...pagePropFieldScaffold) []pagePropScaffold {
		return []pagePropScaffold{{Bind: source, Type: typeName, Fields: fields}}
	}
	readField := func(name string) pagePropFieldScaffold {
		return pagePropFieldScaffold{Description: "TODO: " + name, Name: name, Type: "_types.basics.string", Nullable: true, Edit: false}
	}
	writeField := func(name string) pagePropFieldScaffold {
		return pagePropFieldScaffold{Description: "TODO: " + name, Name: name, Type: "_types.basics.string", Nullable: false, Edit: true}
	}
	formAction := func(summary string, fields ...string) pageActionScaffold {
		params := []pageParamScaffold{}
		inputs := []pageStepInputScaffold{}
		branches := []pageWhenBranchScaffold{}
		for _, field := range fields {
			params = append(params, pageParamScaffold{ID: field, Type: "_types.basics.string", Nullable: false, Description: "TODO: 表单字段"})
			inputs = append(inputs, pageStepInputScaffold{ID: field, Value: "params." + field, Description: "TODO: 表单字段"})
			branches = append(branches, pageWhenBranchScaffold{Input: field, Expr: "input." + field + " != ''", Goto: "$end"})
		}
		return pageActionScaffold{Summary: summary, Params: params, Returns: []pageReturnScaffold{}, Steps: []pageStepScaffold{
			{ID: "run", Kind: "when", Summary: summary, Input: inputs, When: branches, Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Goto: "$end"},
		}}
	}
	navAction := func(summary, route string) pageActionScaffold {
		return pageActionScaffold{Summary: summary, Params: []pageParamScaffold{}, Returns: []pageReturnScaffold{}, Steps: []pageStepScaffold{
			{ID: "navigate", Kind: "views", Summary: summary, Input: []pageStepInputScaffold{}, Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Views: &pageStepViewsScaffold{Kind: "navigate", Target: route}, Goto: "$end"},
		}}
	}

	switch preset {
	case "list":
		title()
		add("header", pageWidgetScaffold{ID: "create_btn", Summary: "新建", Widget: "_widgets.action.button.variants.primary", Triggers: []pageTriggerScaffold{{Event: "click", Action: actionID("create"), Summary: "新建"}}})
		body(pageWidgetScaffold{ID: "data_table", Summary: "列表", Widget: "_widgets.display.table.variants.default", Props: bindSource("items", "_types.structures.object", readField("id"))})
		add("footer", pageWidgetScaffold{ID: "pager", Summary: "分页", Widget: "_widgets.navigation.pagination.variants.default", Props: bindSource("items", "_types.structures.object", readField("id"))})
		c.Actions["create"] = navAction("新建", "feature.routes."+client+".todo")
		load("items", "ui.body.data_table", "id")
		entry := c.Sources["items"]
		entry.Widgets = append(entry.Widgets, "ui.footer.pager")
		c.Sources["items"] = entry
	case "detail":
		title()
		body(pageWidgetScaffold{ID: "detail_fields", Summary: "详情", Widget: "_widgets.display.detail.variants.default", Props: bindSource("item", "_types.structures.object", readField("id"))})
		load("item", "ui.body.detail_fields", "id")
	case "form":
		title()
		body(pageWidgetScaffold{ID: "main_form", Summary: "表单", Widget: "_widgets.input.form.variants.default", Props: bindSource("form", "_types.structures.object", writeField("name")), Triggers: []pageTriggerScaffold{{Event: "click", Action: actionID("submit"), Summary: "提交"}}})
		c.Actions["submit"] = formAction("提交", "name")
		entry := c.Sources["form"]
		entry.Actions = []pageSourceActionScaffold{{Action: actionID("submit"), From: "params"}}
		entry.Widgets = []string{"ui.body.main_form"}
		c.Sources["form"] = entry
	case "auth":
		body(pageWidgetScaffold{ID: "main_form", Summary: "登录表单", Widget: "_widgets.input.form.variants.default", Props: bindSource("form", "_types.structures.object", writeField("identifier"), writeField("password")), Triggers: []pageTriggerScaffold{{Event: "click", Action: actionID("submit"), Summary: "登录"}}})
		c.Actions["submit"] = formAction("登录", "identifier", "password")
		entry := c.Sources["form"]
		entry.Actions = []pageSourceActionScaffold{{Action: actionID("submit"), From: "params"}}
		entry.Widgets = []string{"ui.body.main_form"}
		c.Sources["form"] = entry
	case "dashboard":
		title()
		body(pageWidgetScaffold{ID: "main_chart", Summary: "指标图", Widget: "_widgets.display.chart.variants.default", Props: bindSource("metrics", "_types.structures.object", readField("label"), readField("value"))})
		load("metrics", "ui.body.main_chart", "label", "value")
	case "activity":
		title()
		body(pageWidgetScaffold{ID: "activity_timeline", Summary: "活动流", Widget: "_widgets.display.timeline.variants.default", Props: bindSource("events", "_types.structures.object", readField("id"))})
		load("events", "ui.body.activity_timeline", "id")
	case "dialog":
		body(pageWidgetScaffold{
			ID: "dialog_title", Summary: "标题", Widget: "_widgets.display.text.variants.body",
			Props: []pagePropScaffold{{Bind: "info", Type: "_types.structures.object", Fields: []pagePropFieldScaffold{{Description: "页面标题", Name: "summary", Type: "_types.basics.string", Nullable: false, Edit: false}}}},
		})
		add("footer", pageWidgetScaffold{ID: "cancel_btn", Summary: "关闭", Widget: "_widgets.action.button.variants.secondary", Triggers: []pageTriggerScaffold{{Event: "click", Action: actionID("cancel"), Summary: "关闭"}}})
		c.Actions["cancel"] = pageActionScaffold{
			Summary: "关闭", Params: []pageParamScaffold{}, Returns: []pageReturnScaffold{},
			Steps: []pageStepScaffold{{ID: "close", Kind: "views", Summary: "关闭页面", Input: []pageStepInputScaffold{}, Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Views: &pageStepViewsScaffold{Kind: "close_self"}, Goto: "$end"}},
		}
	case "empty":
		title()
	default:
		return nil, fmt.Errorf("unsupported page preset %s", preset)
	}
	return c, nil
}
