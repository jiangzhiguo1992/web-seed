// gen_pages 为每个 feature.pages 生成 render function；页面结构只来自 feature.pages 契约。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
	"github.com/yourorg/web-seed/scripts/cmd/internal/pages"
	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

// pageSlotOrder 是页面槽位的固定渲染顺序。
var pageSlotOrder = []string{"header", "footer", "nav", "aside", "body"}

type pageFile struct {
	ID      string                `yaml:"id"`
	Summary string                `yaml:"summary"`
	Info    pageInfo              `yaml:"info"`
	Sources pageSources           `yaml:"sources"`
	UI      pageUI                `yaml:"ui"`
	Action  map[string]pageAction `yaml:"actions"`
	Display pageDisplay           `yaml:"-"`
	// ContainerFamily 是 feature.pages / feature.iframes / feature.popups。
	ContainerFamily string `yaml:"-"`
	// TopicMeta 是 pageMeta 下发给运行时的 {id,consumer} 视图，由 topics.yaml 的 subscribers 推导。
	TopicMeta []pageTopic `yaml:"-"`
	// RouteCodes 是 feature.routes.codes 下发给运行时的公共业务码统一视图处理映射。
	RouteCodes map[string]pageErrorShow `yaml:"-"`
}

// pageDisplay 是字段格式化使用的项目级 locale/timezone，来源是 contracts/project.yaml。
type pageDisplay struct {
	Locale   string
	TimeZone string
}

type pageInfo struct {
	Name    string                     `yaml:"name"`
	Summary string                     `yaml:"summary"`
	Params  map[string][]pageInfoParam `yaml:"params"`
	Returns map[string][]pageReturn    `yaml:"returns"`
	Inits   []string                   `yaml:"inits"`
}

// pageInfoParam 是页面 info.params 的一项；不使用动作参数的 nullable/default。
type pageInfoParam struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type"`
	Required bool   `yaml:"required" json:"required"`
}

type pageTopic struct {
	ID       string `yaml:"id" json:"id"`
	Consumer string `yaml:"consumer" json:"consumer"`
}

type pageParam struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type"`
	Nullable bool   `yaml:"nullable" json:"nullable"`
	Default  any    `yaml:"default" json:"default,omitempty"`
	Required bool   `yaml:"required" json:"required"`
}

type pageReturn struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type"`
	Required bool   `yaml:"required" json:"required"`
}

type pageActionReturn struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type"`
	Value    string `yaml:"value" json:"value"`
	Nullable bool   `yaml:"nullable" json:"nullable"`
}

type pageUI struct {
	Page   string       `yaml:"page"`
	Header []pageWidget `yaml:"header"`
	Footer []pageWidget `yaml:"footer"`
	Nav    []pageWidget `yaml:"nav"`
	Aside  []pageWidget `yaml:"aside"`
	Body   []pageWidget `yaml:"body"`
}

// UnmarshalYAML accepts both slot mappings (feature.pages) and root widget lists
// (feature.iframes / feature.popups). List items are rendered in the body slot.
func (ui *pageUI) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.SequenceNode {
		var items []pageWidget
		if err := node.Decode(&items); err != nil {
			return err
		}
		*ui = pageUI{Body: items}
		return nil
	}
	type plain pageUI
	var value plain
	if err := node.Decode(&value); err != nil {
		return err
	}
	*ui = pageUI(value)
	return nil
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

type pageSources map[string]pageSource

type pageSource struct {
	Actions []pageSourceAction `yaml:"actions" json:"actions"`
	Widgets []string           `yaml:"widgets" json:"widgets"`
	Schemas []pageSourceSchema `yaml:"schemas" json:"schemas"`
}

type pageSourceAction struct {
	Kind   string `yaml:"kind" json:"kind"`
	Action string `yaml:"action" json:"action"`
}

type pageSourceSchema struct {
	Type   string          `yaml:"type" json:"type"`
	Fields []pagePropField `yaml:"fields" json:"fields"`
}

type pageProp struct {
	Bind   string          `yaml:"bind"`
	Type   string          `yaml:"type"`
	Fields []pagePropField `yaml:"fields"`
}

type pagePropField struct {
	Description  string          `yaml:"description" json:"description"`
	ID           string          `yaml:"id" json:"id"`
	Value        string          `yaml:"value" json:"value"`
	Type         string          `yaml:"type" json:"type"`
	Nullable     bool            `yaml:"nullable" json:"nullable"`
	Default      any             `yaml:"default" json:"default,omitempty"`
	Edit         bool            `yaml:"edit" json:"edit"`
	Validation   string          `yaml:"validation" json:"validation,omitempty"`
	Autocomplete string          `yaml:"autocomplete" json:"autocomplete,omitempty"`
	Secret       bool            `yaml:"secret" json:"secret,omitempty"`
	Fields       []pagePropField `yaml:"fields,omitempty" json:"fields,omitempty"`
	Render       string          `yaml:"-" json:"-"`
	Enum         string          `yaml:"-" json:"-"`
	Control      string          `yaml:"-" json:"-"`
	SourcePath   string          `yaml:"-" json:"-"`
}

type pageWidget struct {
	ID          string            `yaml:"id"`
	Page        string            `yaml:"-" json:"-"`
	Summary     string            `yaml:"summary"`
	Widget      string            `yaml:"widget"`
	Group       string            `yaml:"-" json:"-"`
	Variant     string            `yaml:"-" json:"-"`
	Variants    map[string]string `yaml:"-" json:"-"`
	Enable      string            `yaml:"enable"`
	Visible     string            `yaml:"visible"`
	OnShowed    string            `yaml:"on_showed"`
	OnHided     string            `yaml:"on_hided"`
	OnRefreshed string            `yaml:"on_refreshed"`
	Bind        []string          `yaml:"bind"`
	// Props 是绑定解析后的内部字段视图，不是契约字段；由 hydrateBindings 从 bind + sources[].schemas 生成。
	Props     []pageProp     `yaml:"-"`
	Triggers  []pageTrigger  `yaml:"triggers"`
	Container *pageContainer `yaml:"container"`
	Children  []pageWidget   `yaml:"children"`
}

type pageContainer struct {
	Layout   string `yaml:"layout" json:"layout"`
	Scroll   string `yaml:"scroll" json:"scroll"`
	Overflow string `yaml:"overflow" json:"overflow"`
	Stretch  bool   `yaml:"stretch" json:"stretch"`
}

type pageTrigger struct {
	Event   string `yaml:"event"`
	Action  string `yaml:"action"`
	Enable  string `yaml:"enable"`
	Summary string `yaml:"summary"`
}

type pageAction struct {
	Summary string             `yaml:"summary"`
	Params  []pageParam        `yaml:"params"`
	Returns []pageActionReturn `yaml:"returns"`
	Steps   []pageStep         `yaml:"steps"`
}

type pageStep struct {
	ID        string           `yaml:"id" json:"id"`
	Kind      string           `yaml:"kind" json:"kind"`
	Summary   string           `yaml:"summary" json:"summary"`
	Input     []pageStepInput  `yaml:"input" json:"input,omitempty"`
	Output    []pageStepOutput `yaml:"output" json:"output,omitempty"`
	Errors    []pageError      `yaml:"errors" json:"errors,omitempty"`
	Action    string           `yaml:"action" json:"action,omitempty"`
	Operation string           `yaml:"operation" json:"operation,omitempty"`
	Broadcast string           `yaml:"broadcast" json:"broadcast,omitempty"`
	Provider  string           `yaml:"provider" json:"provider,omitempty"`
	Views     *pageStepViews   `yaml:"views" json:"views,omitempty"`
	When      []pageWhenBranch `yaml:"when" json:"when,omitempty"`
	Async     *pageStepAsync   `yaml:"async" json:"async,omitempty"`
	Goto      string           `yaml:"goto" json:"goto"`
}

type pageStepAsync struct {
	Open bool   `yaml:"open" json:"open"`
	Goto string `yaml:"goto" json:"goto,omitempty"`
}

type pageStepViews struct {
	Kind        string `yaml:"kind" json:"kind"`
	Target      string `yaml:"target" json:"target,omitempty"`
	Description string `yaml:"description" json:"description,omitempty"`
}

type pageStepInput struct {
	ID          string `yaml:"id" json:"id"`
	Value       string `yaml:"value" json:"value"`
	Description string `yaml:"description" json:"description"`
	Default     any    `yaml:"default" json:"default,omitempty"`
}

type pageStepOutput struct {
	ID       string `yaml:"id" json:"id"`
	Type     string `yaml:"type" json:"type,omitempty"`
	Nullable bool   `yaml:"nullable" json:"nullable"`
}

type pageWhenBranch struct {
	Inputs      []string `yaml:"inputs" json:"inputs"`
	Description string   `yaml:"description" json:"description"`
	Goto        string   `yaml:"goto" json:"goto"`
}

type pageErrorShow struct {
	Kind   string `yaml:"kind" json:"kind"`
	Target string `yaml:"target" json:"target"`
}

type pageError struct {
	Error       string        `yaml:"error" json:"error"`
	Code        int           `yaml:"code,omitempty" json:"code,omitempty"`
	Description string        `yaml:"description" json:"description"`
	Show        pageErrorShow `yaml:"show" json:"show"`
	Sources     []string      `yaml:"sources" json:"sources"`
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

// hydrateBindings derives the internal field render model from widget.bind and
// sources.<key>.schemas[]. It replaces the old inline props field.
func flattenPagePropFields(schemaType string, fields []pagePropField) []pagePropField {
	var out []pagePropField
	for _, field := range fields {
		next := field
		if strings.HasPrefix(next.Value, schemaType+".") {
			next.SourcePath = strings.TrimPrefix(next.Value, schemaType+".")
		}
		out = append(out, next)
		if len(next.Fields) > 0 {
			out = append(out, flattenPagePropFields(schemaType, next.Fields)...)
		}
	}
	return out
}

// hydrateBindings derives the internal field render model from widget.bind and
// sources.<key>.schemas[]. It replaces the old inline props field.
func (f *pageFile) hydrateBindings() {
	var walk func([]pageWidget)
	walk = func(items []pageWidget) {
		for i := range items {
			w := &items[i]
			if len(w.Props) == 0 {
				for _, bind := range w.Bind {
					if strings.HasPrefix(bind, "info.") {
						w.Props = append(w.Props, pageProp{Bind: "info", Type: "_types.structures.object", Fields: []pagePropField{{ID: "summary", Type: "_types.basics.string", Description: "页面标题", Nullable: false}}})
						continue
					}
					key := strings.TrimPrefix(bind, "sources.")
					source, ok := f.Sources[key]
					if !ok {
						continue
					}
					for _, schema := range source.Schemas {
						fields := flattenPagePropFields(schema.Type, schema.Fields)
						w.Props = append(w.Props, pageProp{Bind: key, Type: schema.Type, Fields: fields})
					}
				}
			}
			walk(w.Children)
		}
	}
	walk(f.UI.Header)
	walk(f.UI.Footer)
	walk(f.UI.Nav)
	walk(f.UI.Aside)
	walk(f.UI.Body)
}

func loadPageRoutes(root string) (map[string]pageRouteInfo, string, error) {
	routesPath := filepath.Join(root, "contracts/features/routes.yaml")
	if schema, _, err := contractspec.LoadSchemaByType(root, "feature.routes"); err == nil {
		routesPath = filepath.Join(root, schema.Targets.Dir, schema.Targets.Glob)
	}
	raw, err := os.ReadFile(routesPath)
	if err != nil {
		return nil, "", err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, "", err
	}
	known := map[string]bool{
		"id": true, "summary": true, "schema_version": true, "stability": true,
		"do_not": true, "redirects": true, "not_found": true,
	}
	if schema, _, err := contractspec.LoadSchemaByType(root, "feature.routes"); err == nil {
		known = map[string]bool{}
		for _, f := range schema.Fields {
			if !f.RootMap {
				known[f.Name] = true
			}
		}
	}
	clients := make([]string, 0, len(doc))
	for key := range doc {
		if !known[key] {
			clients = append(clients, key)
		}
	}
	sort.Strings(clients)
	out := map[string]pageRouteInfo{}
	for _, client := range clients {
		group, _ := asMap(doc[client])
		for _, category := range []string{"index", "pages", "iframes", "popups"} {
			for _, rawRoute := range asList(group[category]) {
				route, _ := asMap(rawRoute)
				id, _ := route["id"].(string)
				targetField := map[string]string{"index": "page", "pages": "page", "iframes": "iframe", "popups": "popup"}[category]
				page, _ := route[targetField].(string)
				path, _ := route["path"].(string)
				if id == "" || page == "" {
					continue
				}
				out[page] = pageRouteInfo{ID: "feature.routes." + client + "." + category + "." + id, Path: path}
			}
		}
	}
	notFound, _ := doc["not_found"].(string)
	return out, notFound, nil
}

func loadPageRouteCodes(root string) (map[string]pageErrorShow, error) {
	routesPath := filepath.Join(root, "contracts/features/routes.yaml")
	if schema, _, err := contractspec.LoadSchemaByType(root, "feature.routes"); err == nil {
		routesPath = filepath.Join(root, schema.Targets.Dir, schema.Targets.Glob)
	}
	raw, err := os.ReadFile(routesPath)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Codes map[string]pageErrorShow `yaml:"codes"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", routesPath, err)
	}
	return doc.Codes, nil
}

// asMap/asList are local decoding helpers shared by the page generator.
func asMap(value any) (map[string]any, bool) {
	m, ok := value.(map[string]any)
	return m, ok
}

func asList(value any) []any {
	list, _ := value.([]any)
	return list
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
	redirects, err := loadPageRedirects(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen_pages:", err)
		os.Exit(1)
	}
	files = append(files, renderPageRegistry(files), renderPageTypes(), renderPageRedirects(redirects))
	stale, err := stalePageRenderers(*root, files)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen_pages:", err)
		os.Exit(1)
	}
	if *check {
		for _, path := range stale {
			fmt.Fprintf(os.Stderr, "gen_pages: %s has no page contract; run make gen-pages to remove stale renderer\n", path)
		}
		if len(stale) > 0 {
			os.Exit(1)
		}
	} else {
		for _, path := range stale {
			if err := os.Remove(filepath.Join(*root, path)); err != nil {
				fmt.Fprintln(os.Stderr, "gen_pages:", err)
				os.Exit(1)
			}
			fmt.Printf("removed %s\n", path)
		}
	}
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

// stalePageRenderers 返回 apps/web/admin/src/generated 下没有页面契约对应的 *Page.generated.ts。
// 页面契约删除后必须级联删除对应 renderer；该检查补偿 architecture relations 不再跨 apps/ 的问题。
func stalePageRenderers(root string, files []pageComponentFile) ([]string, error) {
	expected := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file.Path, "Page.generated.ts") {
			expected[filepath.ToSlash(file.Path)] = true
		}
	}
	dir := filepath.Join(root, "apps", "web", "admin", "src", "generated")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stale := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "Page.generated.ts") {
			continue
		}
		rel := filepath.ToSlash(filepath.Join("apps/web/admin/src/generated", entry.Name()))
		if !expected[rel] {
			stale = append(stale, rel)
		}
	}
	sort.Strings(stale)
	return stale, nil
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
