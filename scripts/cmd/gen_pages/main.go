// gen_pages 为每个 feature.pages 生成 render function；页面结构只来自 feature.pages 契约。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

// pageSlotOrder 是页面槽位的固定渲染顺序。
var pageSlotOrder = []string{"header", "footer", "nav", "aside", "body"}

type pageFile struct {
	ID      string                `yaml:"id"`
	Page    pageIdentity          `yaml:"page"`
	Sources pageSources           `yaml:"sources"`
	Topics  map[string]pageTopic  `yaml:"topics"`
	UI      pageUI                `yaml:"ui"`
	Action  map[string]pageAction `yaml:"actions"`
}

type pageTopic struct {
	Summary   string               `yaml:"summary" json:"summary"`
	Payload   []pageTopicPayload   `yaml:"payload" json:"payload,omitempty"`
	Subscribe []pageTopicSubscribe `yaml:"subscribe" json:"subscribe,omitempty"`
}

type pageTopicPayload struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type"`
	Required bool   `yaml:"required" json:"required"`
}

type pageTopicSubscribe struct {
	Action string `yaml:"action" json:"action"`
}

type pageIdentity struct {
	Name         string                  `yaml:"name"`
	Presentation string                  `yaml:"presentation"`
	Params       map[string][]pageParam  `yaml:"params"`
	Returns      map[string][]pageReturn `yaml:"returns"`
	Init         []pageStep              `yaml:"init"`
	ViewStates   pageViewStates          `yaml:"view_states"`
}

type pageParam struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type"`
	Required bool   `yaml:"required" json:"required"`
}

type pageViewStates struct {
	Copy   *pageCopy            `yaml:"copy"`
	States map[string]pageState `yaml:"states"`
}

type pageCopy struct {
	Title       string `yaml:"title" json:"title"`
	Description string `yaml:"description" json:"description"`
}

type pageReturn struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type"`
	Required bool   `yaml:"required" json:"required"`
}

type pageUI struct {
	Header []pageWidget `yaml:"header"`
	Footer []pageWidget `yaml:"footer"`
	Nav    []pageWidget `yaml:"nav"`
	Aside  []pageWidget `yaml:"aside"`
	Body   []pageWidget `yaml:"body"`
}

func (ui pageUI) slots() map[string][]pageWidget {
	return map[string][]pageWidget{
		"header": ui.Header,
		"footer": ui.Footer,
		"nav":    ui.Nav,
		"aside":  ui.Aside,
		"body":   ui.Body,
	}
}

type pageSources struct {
	Data    map[string]pageSource `yaml:"data"`
	Fields  []pageField           `yaml:"fields"`
	Filters []pageFilter          `yaml:"filters"`
}

type pageWidgetState struct {
	Initial string   `yaml:"initial" json:"initial"`
	Values  []string `yaml:"values" json:"values"`
}

type pageWidgetWhen struct {
	State string `yaml:"state" json:"state"`
	Value string `yaml:"value" json:"value"`
}

type pageSource struct {
	Capability string         `yaml:"capability" json:"capability"`
	Operation  string         `yaml:"operation" json:"operation"`
	Params     map[string]any `yaml:"params" json:"params,omitempty"`
}

type pageWidget struct {
	ID           string                     `yaml:"id"`
	Page         string                     `yaml:"-" json:"-"`
	Summary      string                     `yaml:"summary"`
	Widget       string                     `yaml:"widget"`
	Variant      string                     `yaml:"variant"`
	Variants     map[string]string          `yaml:"variants"`
	Props        map[string]any             `yaml:"props"`
	Triggers     []pageTrigger              `yaml:"triggers"`
	States       []string                   `yaml:"states"`
	WidgetStates map[string]pageWidgetState `yaml:"widget_states"`
	When         []pageWidgetWhen           `yaml:"when"`
	Widgets      []pageWidget               `yaml:"widgets"`
}

type pageTrigger struct {
	On      string       `yaml:"on"`
	Action  string       `yaml:"action"`
	Label   string       `yaml:"label"`
	Confirm *pageConfirm `yaml:"confirm"`
}

type pageConfirm struct {
	Title string `yaml:"title"`
	Body  string `yaml:"body"`
}

type pageField struct {
	Name         string        `yaml:"id"`
	Render       string        `yaml:"render"`
	Widget       string        `yaml:"widget"`
	Label        string        `yaml:"label"`
	Enum         string        `yaml:"enum"`
	Required     bool          `yaml:"required"`
	Optional     bool          `yaml:"optional"`
	MinLength    int           `yaml:"minLength"`
	MaxLength    int           `yaml:"maxLength"`
	Autocomplete string        `yaml:"autocomplete"`
	Secret       bool          `yaml:"secret"`
	Bind         pageFieldBind `yaml:"bind"`
}

type pageFieldBind struct {
	Read  []pageReadSource `yaml:"read"`
	Write string           `yaml:"write"`
	Mode  string           `yaml:"mode"`
	To    []pageBindTarget `yaml:"to"`
}

type pageReadSource struct {
	Source string `yaml:"source"`
	Field  string `yaml:"field"`
}

type pageBindTarget struct {
	Widget string `yaml:"widget"`
	Prop   string `yaml:"prop"`
}

type pageState struct {
	Actions []string  `yaml:"actions" json:"actions,omitempty"`
	Note    string    `yaml:"note" json:"note,omitempty"`
	Copy    *pageCopy `yaml:"copy" json:"copy,omitempty"`
}

type pageAction struct {
	Summary       string         `yaml:"summary"`
	Operation     string         `yaml:"operation"`
	Permission    string         `yaml:"permission"`
	AvailableWhen map[string]any `yaml:"available_when"`
	Steps         []pageStep     `yaml:"steps"`
	Errors        []pageError    `yaml:"errors"`
}

type pageStep struct {
	ID             string           `yaml:"id" json:"id"`
	Kind           string           `yaml:"kind" json:"kind"`
	Summary        string           `yaml:"summary" json:"summary"`
	Capability     string           `yaml:"capability" json:"capability,omitempty"`
	Operation      string           `yaml:"operation" json:"operation,omitempty"`
	Route          string           `yaml:"route" json:"route,omitempty"`
	Page           string           `yaml:"page" json:"page,omitempty"`
	Topic          string           `yaml:"topic" json:"topic,omitempty"`
	Target         string           `yaml:"target" json:"target,omitempty"`
	Widget         string           `yaml:"widget" json:"widget,omitempty"`
	State          string           `yaml:"state" json:"state,omitempty"`
	Value          string           `yaml:"value" json:"value,omitempty"`
	Sources        []string         `yaml:"sources" json:"sources,omitempty"`
	RefreshOnClose []string         `yaml:"refresh_on_close" json:"refreshOnClose,omitempty"`
	Input          []pageStepInput  `yaml:"input" json:"input,omitempty"`
	Output         []pageStepOutput `yaml:"output" json:"output,omitempty"`
	Errors         []string         `yaml:"errors" json:"errors,omitempty"`
	Rules          []string         `yaml:"rules" json:"rules,omitempty"`
	When           []pageWhenBranch `yaml:"when" json:"when,omitempty"`
	Goto           string           `yaml:"goto" json:"goto,omitempty"`
}

type pageStepInput struct {
	ID       string `yaml:"id" json:"id"`
	Value    string `yaml:"value" json:"value"`
	Type     string `yaml:"type" json:"type,omitempty"`
	Enum     any    `yaml:"enum" json:"enum,omitempty"`
	Required bool   `yaml:"required" json:"required,omitempty"`
	Optional bool   `yaml:"optional" json:"optional,omitempty"`
	Default  any    `yaml:"default" json:"default,omitempty"`
	Secret   bool   `yaml:"secret" json:"secret,omitempty"`
}

type pageStepOutput struct {
	ID   string `yaml:"id" json:"id"`
	Type string `yaml:"type" json:"type,omitempty"`
}

type pageWhenBranch struct {
	Input string `yaml:"input" json:"input"`
	Expr  string `yaml:"expr" json:"expr"`
	Goto  string `yaml:"goto" json:"goto"`
}

type pageError struct {
	Error string `yaml:"error" json:"error"`
	Show  string `yaml:"show" json:"show"`
	Field string `yaml:"field" json:"field,omitempty"`
}

type pageFilter struct {
	Name     string `yaml:"id"`
	Label    string `yaml:"label"`
	Enum     string `yaml:"enum"`
	Multiple bool   `yaml:"multiple"`
}

type pageRouteInfo struct {
	ID   string
	Path string
}

// loadPageRoutes 返回 page ID -> route；feature.routes 是唯一挂载源。
func loadPageRoutes(root string) (map[string]pageRouteInfo, error) {
	raw, err := os.ReadFile(filepath.Join(root, "contracts/features/routes.yaml"))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Routes []struct {
			ID   string `yaml:"id"`
			Path string `yaml:"path"`
			Page string `yaml:"page"`
		} `yaml:"routes"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]pageRouteInfo{}
	for _, route := range doc.Routes {
		if route.ID == "" || route.Page == "" {
			continue
		}
		out[route.Page] = pageRouteInfo{ID: "feature.routes.routes." + route.ID, Path: route.Path}
	}
	return out, nil
}

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "verify generated files are current")
	coverage := flag.Bool("coverage", false, "report page-placed widgets without a gen_pages renderer")
	flag.Parse()

	if *coverage {
		if err := reportCoverage(*root); err != nil {
			fmt.Fprintln(os.Stderr, "gen_pages:", err)
			os.Exit(1)
		}
		return
	}

	files, err := renderPageComponents(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen_pages:", err)
		os.Exit(1)
	}
	files = append(files, renderPageRegistry(files), renderPageTypes())
	for _, file := range files {
		path := filepath.Join(*root, file.Path)
		if *check {
			current, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(current, file.Body) {
				fmt.Fprintf(os.Stderr, "gen_pages: %s is stale; run make gen-pages\n", file.Path)
				os.Exit(1)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "gen_pages:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(path, file.Body, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "gen_pages:", err)
			os.Exit(1)
		}
		fmt.Printf("generated %s\n", path)
	}
	if *check {
		fmt.Println("pages: OK")
	}
}

// reportCoverage 列出契约声明 page placement、但 gen_pages 仍没有 renderer 的 widget。
func reportCoverage(root string) error {
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		return err
	}
	pageWidgets := doc.PageWidgets()
	names := make([]string, 0, len(pageWidgets))
	for name := range pageWidgets {
		names = append(names, name)
	}
	sort.Strings(names)
	missing := 0
	for _, name := range names {
		if pages.IsRenderable(name) || pages.IsLayoutManaged(name) {
			continue
		}
		missing++
		fmt.Printf("missing renderer: %s\n", name)
	}
	fmt.Printf("page widget renderer coverage: %d/%d\n", len(names)-missing, len(names))
	if missing > 0 {
		return fmt.Errorf("%d page widgets have no renderer or layout-managed classification", missing)
	}
	return nil
}

// yamlUnmarshal 保留给 component.go 使用，避免它直接依赖 yaml 包名。
func yamlUnmarshal(raw []byte, out any) error {
	return yaml.Unmarshal(raw, out)
}
