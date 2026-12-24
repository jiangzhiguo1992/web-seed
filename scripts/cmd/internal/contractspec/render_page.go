package contractspec

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/yamlstyle"
)

// pageFileScaffold 是 view.pages 的最小合法骨架；页面结构只在 ui 五槽位表达。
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
	Name    string             `yaml:"name"`
	Params  map[string][]any   `yaml:"params,omitempty"`
	Returns map[string][]any   `yaml:"returns,omitempty"`
	Routes  pageRoutesScaffold `yaml:"routes"`
	Flows   []string           `yaml:"flows"`
	Topics  []string           `yaml:"topics"`
	Exports []string           `yaml:"exports"`
	Inits   []string           `yaml:"inits"`
}

type pageRoutesScaffold struct {
	Entry   []any `yaml:"entry"`
	Exit    []any `yaml:"exit"`
	Pages   []any `yaml:"pages"`
	Iframes []any `yaml:"iframes"`
	Popups  []any `yaml:"popups"`
}

type pageSourceScaffold struct {
	Schemas []pageSourceSchemaScaffold `yaml:"schemas"`
	Actions []pageSourceActionScaffold `yaml:"actions"`
	Widgets []string                   `yaml:"widgets"`
}

type pageSourceActionScaffold struct {
	Kind   string   `yaml:"kind"`
	Action string   `yaml:"action"`
	Values []string `yaml:"values"`
}

type pageSourceSchemaScaffold struct {
	ID     string                    `yaml:"id"`
	Type   string                    `yaml:"type"`
	Fields []pageSourceFieldScaffold `yaml:"fields"`
}

type pageSourceFieldScaffold struct {
	ID           string                    `yaml:"id"`
	Description  string                    `yaml:"description"`
	Value        string                    `yaml:"value"`
	Type         string                    `yaml:"type"`
	Nullable     bool                      `yaml:"nullable"`
	Default      any                       `yaml:"default,omitempty"`
	Edit         bool                      `yaml:"edit,omitempty"`
	Validation   string                    `yaml:"validation,omitempty"`
	Autocomplete string                    `yaml:"autocomplete,omitempty"`
	Secret       bool                      `yaml:"secret,omitempty"`
	Fields       []pageSourceFieldScaffold `yaml:"fields,omitempty"`
}

type pageUIScaffold struct {
	Page   string               `yaml:"page"`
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
	Provider  string                   `yaml:"provider,omitempty"`
	Views     *pageStepViewsScaffold   `yaml:"views,omitempty"`
	When      []pageWhenBranchScaffold `yaml:"when,omitempty"`
	Async     *pageStepAsyncScaffold   `yaml:"async,omitempty"`
	Goto      string                   `yaml:"goto"`
}

type pageStepViewsScaffold struct {
	Kind        string `yaml:"kind"`
	Target      string `yaml:"target,omitempty"`
	Description string `yaml:"description,omitempty"`
}

type pageStepAsyncScaffold struct {
	Open bool   `yaml:"open"`
	Goto string `yaml:"goto,omitempty"`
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

type pageErrorShowScaffold struct {
	Kind   string `yaml:"kind"`
	Target string `yaml:"target"`
}

type pageErrorScaffold struct {
	Error       string                `yaml:"error"`
	Code        int                   `yaml:"code,omitempty"`
	Description string                `yaml:"description"`
	Show        pageErrorShowScaffold `yaml:"show"`
	Sources     []string              `yaml:"sources"`
}

type pageWhenBranchScaffold struct {
	Inputs      []string `yaml:"inputs"`
	Description string   `yaml:"description"`
	Goto        string   `yaml:"goto"`
}

type pageWidgetScaffold struct {
	ID          string                 `yaml:"id"`
	Summary     string                 `yaml:"summary"`
	Kind        string                 `yaml:"kind"`
	Widget      string                 `yaml:"widget"`
	Bind        []string               `yaml:"bind,omitempty"`
	Disabled    string                 `yaml:"disabled,omitempty"`
	Visible     string                 `yaml:"visible,omitempty"`
	OnShowed    string                 `yaml:"on_showed,omitempty"`
	OnHided     string                 `yaml:"on_hided,omitempty"`
	OnRefreshed string                 `yaml:"on_refreshed,omitempty"`
	Triggers    []pageTriggerScaffold  `yaml:"triggers,omitempty"`
	Container   *pageContainerScaffold `yaml:"container,omitempty"`
	Children    []pageWidgetScaffold   `yaml:"children,omitempty"`
}

type pageContainerScaffold struct {
	Scroll   string `yaml:"scroll"`
	Overflow string `yaml:"overflow"`
	Stretch  bool   `yaml:"stretch"`
}

type pageTriggerScaffold struct {
	Event   string   `yaml:"event"`
	Summary string   `yaml:"summary"`
	Action  string   `yaml:"action"`
	Params  []string `yaml:"params"`
}

func pageRoutesFromActions(fileID string, actions map[string]pageActionScaffold) pageRoutesScaffold {
	routes := pageRoutesScaffold{
		Entry: []any{}, Exit: []any{}, Pages: []any{}, Iframes: []any{}, Popups: []any{},
	}
	for name, action := range actions {
		for _, step := range action.Steps {
			if step.Views == nil {
				continue
			}
			ref := fileID + ".actions." + name + ".steps." + step.ID
			switch step.Views.Kind {
			case "page_in":
				routes.Pages = append(routes.Pages, map[string]any{"action": ref, "target": step.Views.Target})
			case "iframe_in":
				routes.Iframes = append(routes.Iframes, map[string]any{"action": ref, "target": step.Views.Target})
			case "popup_in":
				routes.Popups = append(routes.Popups, map[string]any{"action": ref, "target": step.Views.Target})
			case "page_out":
				if step.Views.Target == fileID {
					routes.Exit = append(routes.Exit, map[string]any{"action": ref})
				}
			case "iframe_out", "popup_out":
				if step.Views.Target == fileID {
					routes.Exit = append(routes.Exit, map[string]any{"action": ref})
				}
			}
		}
	}
	return routes
}

func validatePageScaffoldInput(s *Schema, name, summary string) error {
	if s == nil || s.Contract != "view.pages" {
		return fmt.Errorf("RenderPage: want view.pages schema")
	}
	if !validName(name) {
		return fmt.Errorf("RenderPage: invalid name")
	}
	if strings.TrimSpace(summary) == "" {
		return fmt.Errorf("RenderPage: summary must not be empty")
	}
	return nil
}

// RenderPage 生成 view.pages 的最小合法骨架：empty 预设。
func RenderPage(s *Schema, name, summary string, clients ...string) ([]byte, error) {
	return RenderPagePreset(s, "empty", name, summary, clients...)
}

// RenderPagePreset 按预设生成页面骨架；预设只是 contract-new 的代码内置词汇。
func RenderPagePreset(s *Schema, preset, name, summary string, clients ...string) ([]byte, error) {
	for i, client := range clients {
		if client != "" && !strings.HasPrefix(client, "plug.registry.clients.") {
			clients[i] = "plug.registry.clients." + client
		}
	}
	if len(clients) == 0 {
		return nil, fmt.Errorf("RenderPagePreset: at least one client is required")
	}
	if err := validatePageScaffoldInput(s, name, summary); err != nil {
		return nil, err
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderPage: cannot derive id from targets.id")
	}
	content, err := pageScaffold(preset, name, fileID)
	if err != nil {
		return nil, err
	}
	doc := pageFileScaffold{
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		ID:            fileID,
		Summary:       summary,
		OwnerClient:   clients[0],
		Stability:     scaffoldStability,
		DoNot:         []string{fmt.Sprintf("TODO: %s 实例级负向约束", name)},
		Info: pageInfoScaffold{
			Name:    upperCamel(name) + "Page",
			Exports: []string{},
			Topics:  content.Topics,
			Inits:   content.Inits,
			Routes:  pageRoutesFromActions(fileID, content.Actions),
		},
		UI: pageUIScaffold{
			Page:   "_widgets.page.page.variants.default",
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
	b, err = reorderPageScaffoldBySchema(b, s)
	if err != nil {
		return nil, err
	}
	header := fmt.Sprintf("# %s\n\n", summary)
	if preset != "empty" {
		header += "# TODO: replace TODO operation/fields/triggers and page mount before make contract-check.\n\n"
	}
	return append([]byte(header), b...), nil
}

// reorderPageScaffoldBySchema 让脚手架字段顺序跟随 _meta 模板，而不是 Go struct 字段顺序。
func reorderPageScaffoldBySchema(src []byte, s *Schema) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return src, nil
	}
	root := doc.Content[0]
	reorderMappingNode(root, s.Fields)
	if infoDef, ok := FindField(s.Fields, "info"); ok {
		for i := 0; i+1 < len(root.Content); i += 2 {
			if root.Content[i].Value == "info" && root.Content[i+1].Kind == yaml.MappingNode {
				reorderMappingNode(root.Content[i+1], infoDef.Fields)
			}
		}
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return yamlstyle.SpaceEmptyCollections(out.Bytes()), nil
}

func reorderMappingNode(m *yaml.Node, fields []Field) {
	rank := map[string]int{}
	for i, f := range fields {
		rank[f.Name] = i
	}
	type pair struct{ k, v *yaml.Node }
	pairs := make([]pair, 0, len(m.Content)/2)
	for i := 0; i+1 < len(m.Content); i += 2 {
		pairs = append(pairs, pair{m.Content[i], m.Content[i+1]})
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		ri, iok := rank[pairs[i].k.Value]
		rj, jok := rank[pairs[j].k.Value]
		if iok && jok {
			return ri < rj
		}
		if iok != jok {
			return iok
		}
		return false
	})
	m.Content = m.Content[:0]
	for _, p := range pairs {
		m.Content = append(m.Content, p.k, p.v)
	}
}

type pageScaffoldContent struct {
	Header  []pageWidgetScaffold
	Nav     []pageWidgetScaffold
	Body    []pageWidgetScaffold
	Aside   []pageWidgetScaffold
	Footer  []pageWidgetScaffold
	Sources map[string]pageSourceScaffold
	Actions map[string]pageActionScaffold
	Topics  []string
	Inits   []string
}

// pageScaffold 按预设组装骨架；预设集合是 contract-new 的代码内置词汇，不是契约版式。
func pageScaffold(preset, name, fileID string) (*pageScaffoldContent, error) {
	c := &pageScaffoldContent{
		Header:  []pageWidgetScaffold{},
		Footer:  []pageWidgetScaffold{},
		Nav:     []pageWidgetScaffold{},
		Aside:   []pageWidgetScaffold{},
		Body:    []pageWidgetScaffold{},
		Topics:  []string{},
		Sources: map[string]pageSourceScaffold{},
		Actions: map[string]pageActionScaffold{},
	}
	add := func(slot string, widget pageWidgetScaffold) {
		if widget.Kind == "" {
			if parts := strings.Split(widget.Widget, "."); len(parts) >= 2 {
				widget.Kind = parts[1]
			}
		}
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
	actionID := func(action string) string { return fileID + ".actions." + action }
	notice := func() {
		body(pageWidgetScaffold{
			ID: "emptyState", Summary: "页面空态提示", Widget: "_widgets.feedback.empty_state.variants.default",
		})
	}
	readField := func(name string) pageSourceFieldScaffold {
		return pageSourceFieldScaffold{Description: "TODO: " + name, ID: name, Value: "_types.structures.object." + name, Type: "_types.basics.string", Nullable: true, Edit: false}
	}
	writeField := func(name string) pageSourceFieldScaffold {
		return pageSourceFieldScaffold{Description: "TODO: " + name, ID: name, Value: "_types.structures.object." + name, Type: "_types.basics.string", Nullable: false, Edit: true, Validation: "TODO: 说明输入字段的自然语言校验规则"}
	}
	whenStep := func(fields []string) pageStepScaffold {
		inputs := make([]pageStepInputScaffold, 0, len(fields))
		branches := make([]pageWhenBranchScaffold, 0, len(fields))
		for _, field := range fields {
			inputs = append(inputs, pageStepInputScaffold{ID: field, Value: "params." + field, Description: "TODO: 来源参数"})
			branches = append(branches, pageWhenBranchScaffold{Inputs: []string{field}, Description: "TODO: 说明输入满足什么业务条件时执行本分支", Goto: "$end"})
		}
		return pageStepScaffold{
			ID: "check", Kind: "when", Summary: "TODO: 替换为 operation 调用",
			Input: inputs, When: branches,
			Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Goto: "$end",
		}
	}
	load := func(source, widgetID string, fieldList []string, widgets ...pageSourceFieldScaffold) {
		action := "load" + strings.ToUpper(source[:1]) + source[1:]
		schemaID := source
		params := make([]pageParamScaffold, 0, len(widgets))
		for _, f := range widgets {
			params = append(params, pageParamScaffold{ID: f.ID, Type: f.Type, Nullable: f.Nullable, Description: "TODO: 来源参数"})
		}
		c.Actions[""+action] = pageActionScaffold{
			Summary: "加载 " + source,
			Params:  params,
			Returns: []pageReturnScaffold{},
			Steps:   []pageStepScaffold{whenStep(fieldList)},
		}
		c.Inits = append(c.Inits, actionID(action))
		c.Sources[source] = pageSourceScaffold{
			Actions: []pageSourceActionScaffold{{
				Action: actionID(action), Kind: "to_params",
				Values: []string{"sources." + source + ".schemas." + schemaID},
			}},
			Widgets: []string{widgetID},
			Schemas: []pageSourceSchemaScaffold{{ID: schemaID, Type: "_types.structures.object", Fields: widgets}},
		}
	}
	formAction := func(summary string, fields ...pageSourceFieldScaffold) pageActionScaffold {
		names := make([]string, 0, len(fields))
		params := make([]pageParamScaffold, 0, len(fields))
		inputs := make([]pageStepInputScaffold, 0, len(fields))
		branches := make([]pageWhenBranchScaffold, 0, len(fields))
		for _, f := range fields {
			names = append(names, f.ID)
			params = append(params, pageParamScaffold{ID: f.ID, Type: f.Type, Nullable: f.Nullable, Description: "TODO: 表单字段"})
			inputs = append(inputs, pageStepInputScaffold{ID: f.ID, Value: "params." + f.ID, Description: "TODO: 表单字段"})
			branches = append(branches, pageWhenBranchScaffold{Inputs: []string{f.ID}, Description: "TODO: 说明输入满足什么业务条件时执行本分支", Goto: "$end"})
		}
		_ = names
		return pageActionScaffold{Summary: summary, Params: params, Returns: []pageReturnScaffold{}, Steps: []pageStepScaffold{
			{ID: "run", Kind: "when", Summary: summary, Input: inputs, When: branches, Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Goto: "$end"},
		}}
	}
	navAction := func(summary string) pageActionScaffold {
		return pageActionScaffold{Summary: summary, Params: []pageParamScaffold{}, Returns: []pageReturnScaffold{}, Steps: []pageStepScaffold{
			{ID: "navigate", Kind: "views", Summary: summary, Input: []pageStepInputScaffold{}, Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Views: &pageStepViewsScaffold{Kind: "page_in", Target: fileID}, Goto: "$end"},
		}}
	}

	switch preset {
	case "list":
		add("header", pageWidgetScaffold{ID: "createBtn", Summary: "新建", Widget: "_widgets.action.button.variants.primary", Bind: []string{}, Triggers: []pageTriggerScaffold{{Event: "click", Action: actionID("create"), Summary: "新建"}}})
		body(pageWidgetScaffold{ID: "dataTable", Summary: "列表", Widget: "_widgets.display.table.variants.default", Bind: []string{"sources.items"}})
		add("footer", pageWidgetScaffold{ID: "pager", Summary: "分页", Widget: "_widgets.navigation.pagination.variants.default", Bind: []string{"sources.items"}, Triggers: []pageTriggerScaffold{{Event: "click", Summary: "翻页", Action: actionID("loadItems"), Params: []string{"sources.items.schemas.items"}}}})
		readID := readField("id")
		load("items", "ui.body.dataTable", []string{"id"}, readID)
		entry := c.Sources["items"]
		entry.Widgets = append(entry.Widgets, "ui.footer.pager")
		c.Sources["items"] = entry
		c.Actions["create"] = navAction("新建")
	case "detail":
		body(pageWidgetScaffold{ID: "detailFields", Summary: "详情", Widget: "_widgets.display.detail.variants.default", Bind: []string{"sources.item"}})
		load("item", "ui.body.detailFields", []string{"id"}, readField("id"))
	case "form":
		f := writeField("name")
		body(pageWidgetScaffold{ID: "mainForm", Summary: "表单", Widget: "_widgets.input.form.variants.default", Bind: []string{"sources.form"}, Triggers: []pageTriggerScaffold{{Event: "click", Summary: "提交", Action: actionID("submit"), Params: []string{"sources.form.schemas.form"}}}})
		c.Actions["submit"] = formAction("提交", f)
		c.Sources["form"] = pageSourceScaffold{Actions: []pageSourceActionScaffold{{Action: actionID("submit"), Kind: "to_params", Values: []string{"sources.form.schemas.form"}}}, Widgets: []string{"ui.body.mainForm"}, Schemas: []pageSourceSchemaScaffold{{ID: "form", Type: "_types.structures.object", Fields: []pageSourceFieldScaffold{f}}}}
	case "auth":
		fs := []pageSourceFieldScaffold{writeField("identifier"), writeField("password")}
		body(pageWidgetScaffold{ID: "mainForm", Summary: "登录表单", Widget: "_widgets.input.form.variants.default", Bind: []string{"sources.form"}, Triggers: []pageTriggerScaffold{{Event: "click", Summary: "登录", Action: actionID("submit"), Params: []string{"sources.form.schemas.form"}}}})
		c.Actions["submit"] = formAction("登录", fs...)
		c.Sources["form"] = pageSourceScaffold{Actions: []pageSourceActionScaffold{{Action: actionID("submit"), Kind: "to_params", Values: []string{"sources.form.schemas.form"}}}, Widgets: []string{"ui.body.mainForm"}, Schemas: []pageSourceSchemaScaffold{{ID: "form", Type: "_types.structures.object", Fields: fs}}}
	case "dashboard":
		body(pageWidgetScaffold{ID: "mainChart", Summary: "指标图", Widget: "_widgets.display.chart.variants.default", Bind: []string{"sources.metrics"}})
		load("metrics", "ui.body.mainChart", []string{"label", "value"}, readField("label"), readField("value"))
	case "activity":
		body(pageWidgetScaffold{ID: "activityTimeline", Summary: "活动流", Widget: "_widgets.display.timeline.variants.default", Bind: []string{"sources.events"}})
		load("events", "ui.body.activityTimeline", []string{"id"}, readField("id"))
	case "dialog":
		body(pageWidgetScaffold{ID: "dialogNotice", Summary: "对话框提示", Widget: "_widgets.feedback.empty_state.variants.default"})
		add("footer", pageWidgetScaffold{ID: "cancelBtn", Summary: "关闭", Widget: "_widgets.action.button.variants.secondary", Bind: []string{}, Triggers: []pageTriggerScaffold{{Event: "click", Action: actionID("cancel"), Summary: "关闭"}}})
		c.Actions["cancel"] = pageActionScaffold{
			Summary: "关闭", Params: []pageParamScaffold{}, Returns: []pageReturnScaffold{},
			Steps: []pageStepScaffold{{ID: "close", Kind: "views", Summary: "关闭页面", Input: []pageStepInputScaffold{}, Output: []pageStepOutputScaffold{}, Errors: []pageErrorScaffold{}, Views: &pageStepViewsScaffold{Kind: "page_out", Target: fileID}, Goto: "$end"}},
		}
	case "empty":
		notice()
	default:
		return nil, fmt.Errorf("unsupported page preset %s", preset)
	}
	return c, nil
}
