package contractspec

import (
	"fmt"
	"strings"
)

type errorModuleScaffold struct {
	ID            string   `yaml:"id"`
	Summary       string   `yaml:"summary"`
	OwnerModule   string   `yaml:"owner_module"`
	SchemaVersion int      `yaml:"schema_version"`
	Stability     string   `yaml:"stability"`
	DoNot         []string `yaml:"do_not"`
	Errors        []any    `yaml:"errors"`
}

// RenderErrorsModule 生成模块错误码文件；新模块可以空列表开始，随后由业务错误补充。
func RenderErrorsModule(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "plug.errors" {
		return nil, fmt.Errorf("RenderErrorsModule: want plug.errors schema")
	}
	if err := validateModuleScaffoldInput(name, module, summary); err != nil {
		return nil, err
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderErrorsModule: cannot derive id from targets.id")
	}
	doc := errorModuleScaffold{
		ID:            fileID,
		Summary:       summary,
		OwnerModule:   OwnerModuleRef(module),
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		Stability:     scaffoldStability,
		DoNot:         []string{},
		Errors:        []any{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

type i18nModuleScaffold struct {
	ID            string   `yaml:"id"`
	Summary       string   `yaml:"summary"`
	OwnerModule   string   `yaml:"owner_module"`
	SchemaVersion int      `yaml:"schema_version"`
	Stability     string   `yaml:"stability"`
	DoNot         []string `yaml:"do_not"`
	Strings       []any    `yaml:"strings"`
}

// RenderI18nModule 生成模块文案文件；业务文件允许空 strings，新增文案时再补 locale 文本。
func RenderI18nModule(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "plug.i18n" {
		return nil, fmt.Errorf("RenderI18nModule: want plug.i18n schema")
	}
	if err := validateModuleScaffoldInput(name, module, summary); err != nil {
		return nil, err
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderI18nModule: cannot derive id from targets.id")
	}
	doc := i18nModuleScaffold{
		ID:            fileID,
		Summary:       summary,
		OwnerModule:   OwnerModuleRef(module),
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		Stability:     scaffoldStability,
		DoNot:         []string{},
		Strings:       []any{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

func validateModuleScaffoldInput(name, module, summary string) error {
	if !validName(name) {
		return fmt.Errorf("invalid name %q (snake_case required)", name)
	}
	if strings.TrimPrefix(OwnerModuleRef(module), "plug.registry.modules.") != name {
		return fmt.Errorf("module %q must equal file name %q for module-scoped contracts", module, name)
	}
	if !validName(strings.TrimPrefix(OwnerModuleRef(module), "plug.registry.modules.")) {
		return fmt.Errorf("invalid module %q (snake_case required)", module)
	}
	if strings.TrimSpace(summary) == "" {
		return fmt.Errorf("summary must not be empty")
	}
	return nil
}

type externalTransportScaffold struct {
	Protocol            string `yaml:"protocol"`
	Method              string `yaml:"method"`
	Endpoint            string `yaml:"endpoint"`
	ContentType         string `yaml:"content_type,omitempty"`
	ResponseContentType string `yaml:"response_content_type,omitempty"`
	Idempotent          bool   `yaml:"idempotent"`
}

type externalRequestScaffold struct {
	Body *externalRequestBodyScaffold `yaml:"body,omitempty"`
}

type externalRequestBodyScaffold struct {
	Kind   string                  `yaml:"kind"`
	Fields []externalFieldScaffold `yaml:"fields"`
}

type externalResponseScaffold struct {
	Data *externalResponseDataScaffold `yaml:"data,omitempty"`
}

type externalResponseDataScaffold struct {
	Kind   string                  `yaml:"kind"`
	Fields []externalFieldScaffold `yaml:"fields"`
}

type externalFieldScaffold struct {
	Name        string `yaml:"name"`
	Type        string `yaml:"type"`
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
}

type externalOperationScaffold struct {
	ID       string                                `yaml:"id"`
	Summary  string                                `yaml:"summary"`
	Request  externalRequestScaffold               `yaml:"request"`
	Response map[string][]externalResponseScaffold `yaml:"response"`
}

type externalProtocolScaffold struct {
	ID            string                      `yaml:"id"`
	Summary       string                      `yaml:"summary"`
	OwnerModule   string                      `yaml:"owner_module"`
	SchemaVersion int                         `yaml:"schema_version"`
	Stability     string                      `yaml:"stability"`
	DoNot         []string                    `yaml:"do_not"`
	Transport     externalTransportScaffold   `yaml:"transport"`
	Operations    []externalOperationScaffold `yaml:"operations"`
	Constraints   []string                    `yaml:"constraints"`
}

// RenderExternalProtocol 生成外部协议的最小结构；鉴权与字段由接入方按真实协议补齐。
func RenderExternalProtocol(s *Schema, name, module, summary string) ([]byte, error) {
	if s == nil || s.Contract != "biz.protocols.external" {
		return nil, fmt.Errorf("RenderExternalProtocol: want biz.protocols.external schema")
	}
	if !validName(name) {
		return nil, fmt.Errorf("RenderExternalProtocol: invalid name %q (snake_case required)", name)
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderExternalProtocol: summary must not be empty")
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderExternalProtocol: cannot derive id from targets.id")
	}
	doc := externalProtocolScaffold{
		ID:            fileID,
		Summary:       summary,
		OwnerModule:   OwnerModuleRef(module),
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		Stability:     scaffoldStability,
		DoNot:         []string{},
		Transport: externalTransportScaffold{
			Protocol:            "https",
			Method:              "POST",
			Endpoint:            "https://example.invalid",
			ContentType:         "application/json",
			ResponseContentType: "application/json",
			Idempotent:          false,
		},
		Operations: []externalOperationScaffold{{
			ID:      upperCamel(name) + "Call",
			Summary: "TODO: 外部接口说明",
			Request: externalRequestScaffold{Body: &externalRequestBodyScaffold{
				Kind: "json", Fields: []externalFieldScaffold{},
			}},
			Response: map[string][]externalResponseScaffold{
				"200": {{Data: &externalResponseDataScaffold{Kind: "json", Fields: []externalFieldScaffold{}}}},
			},
		}},
		Constraints: []string{"TODO: 补充对接协议约束"},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}

type listViewFileScaffold struct {
	ID            string                        `yaml:"id"`
	Summary       string                        `yaml:"summary"`
	OwnerClient   string                        `yaml:"owner_client"`
	SchemaVersion int                           `yaml:"schema_version"`
	Stability     string                        `yaml:"stability"`
	DoNot         []string                      `yaml:"do_not"`
	Info          pageInfoScaffold              `yaml:"info"`
	UI            []pageWidgetScaffold          `yaml:"ui"`
	Sources       map[string]pageSourceScaffold `yaml:"sources"`
	Actions       map[string]pageActionScaffold `yaml:"actions"`
}

// RenderListView 生成 iframe/popup 容器的最小合法骨架；其 ui 是 widget 根列表，
// 与页面的 ui 五槽位对象不同，但 info/routes/actions 复用同一套结构。
func RenderListView(s *Schema, name, summary string, clients ...string) ([]byte, error) {
	if s == nil || (s.Contract != "view.iframes" && s.Contract != "view.popups") {
		return nil, fmt.Errorf("RenderListView: want view.iframes or view.popups schema")
	}
	if !validName(name) {
		return nil, fmt.Errorf("RenderListView: invalid name")
	}
	if strings.TrimSpace(summary) == "" {
		return nil, fmt.Errorf("RenderListView: summary must not be empty")
	}
	if len(clients) == 0 {
		return nil, fmt.Errorf("RenderListView: at least one client is required")
	}
	fileID := s.Targets.FileID(name + ".yaml")
	if fileID == "" {
		return nil, fmt.Errorf("RenderListView: cannot derive id from targets.id")
	}
	routes := pageRoutesFromActions(fileID, map[string]pageActionScaffold{})
	doc := listViewFileScaffold{
		ID:            fileID,
		Summary:       summary,
		OwnerClient:   OwnerClientRef(clients[0]),
		SchemaVersion: intConst(s.Fields, "schema_version", 1),
		Stability:     scaffoldStability,
		DoNot:         []string{fmt.Sprintf("TODO: %s 实例级负向约束", name)},
		Info: pageInfoScaffold{
			Name:    upperCamel(name) + "Page",
			Routes:  routes,
			Flows:   []string{},
			Topics:  []string{},
			Exports: []string{},
			Inits:   []string{},
		},
		UI: []pageWidgetScaffold{{
			ID: "emptyState", Summary: "容器空态提示",
			Kind: "feedback", Widget: "_widgets.feedback.empty_state.variants.default",
		}},
		Sources: map[string]pageSourceScaffold{},
		Actions: map[string]pageActionScaffold{},
	}
	b, err := marshal2(doc)
	if err != nil {
		return nil, err
	}
	b, err = reorderPageScaffoldBySchema(b, s)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# %s\n\n", summary)), b...), nil
}
