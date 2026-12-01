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

type pageFile struct {
	ID           string                      `yaml:"id"`
	Page         string                      `yaml:"page"`
	Presentation string                      `yaml:"presentation"`
	Route        *string                     `yaml:"route"`
	Layout       string                      `yaml:"layout"`
	Style        map[string]string           `yaml:"style"`
	UI           pageUI                      `yaml:"ui"`
	Action       map[string]pageAction       `yaml:"actions"`
	Regions      map[string][]pageRegionItem `yaml:"regions"`
}

type pageUI struct {
	Widgets    []pageWidget         `yaml:"widgets"`
	Fields     []pageField          `yaml:"fields"`
	ViewStates map[string]pageState `yaml:"view_states"`
	Filters    []pageFilter         `yaml:"filters"`
	Copy       map[string]string    `yaml:"copy"`
	EmptyCopy  *pageEmptyCopy       `yaml:"empty_copy"`
}

type pageWidget struct {
	ID       string            `yaml:"id"`
	Widget   string            `yaml:"widget"`
	Variant  string            `yaml:"variant"`
	Variants map[string]string `yaml:"variants"`
	Props    map[string]any    `yaml:"props"`
	Style    map[string]string `yaml:"style"`
	Triggers []pageTrigger     `yaml:"triggers"`
	States   []string          `yaml:"states"`
}

type pageTrigger struct {
	On     string `yaml:"on"`
	Action string `yaml:"action"`
}

type pageField struct {
	Name         string `yaml:"name"`
	Render       string `yaml:"render"`
	Widget       string `yaml:"widget"`
	Label        string `yaml:"label"`
	Enum         string `yaml:"enum"`
	Required     bool   `yaml:"required"`
	Optional     bool   `yaml:"optional"`
	MinLength    int    `yaml:"minLength"`
	MaxLength    int    `yaml:"maxLength"`
	Autocomplete string `yaml:"autocomplete"`
	Secret       bool   `yaml:"secret"`
}

type pageState struct {
	Note string `yaml:"note"`
}

type pageAction struct {
	Label      string       `yaml:"label"`
	Confirm    bool         `yaml:"confirm"`
	Danger     bool         `yaml:"danger"`
	Pending    string       `yaml:"pending"`
	Permission string       `yaml:"permission"`
	Effects    []pageEffect `yaml:"effects"`
	OnError    []pageError  `yaml:"on_error"`
	Calls      []pageCall   `yaml:"calls"`
}

type pageCall struct {
	Capability string         `yaml:"capability" json:"capability"`
	Operation  string         `yaml:"operation" json:"operation"`
	Params     map[string]any `yaml:"params" json:"params"`
}

type pageError struct {
	Error string `yaml:"error" json:"error"`
	UI    string `yaml:"ui" json:"ui"`
}

type pageEffect struct {
	Effect         string   `yaml:"effect" json:"effect"`
	Route          string   `yaml:"route" json:"route,omitempty"`
	Page           string   `yaml:"page" json:"page,omitempty"`
	Sources        []string `yaml:"sources" json:"sources,omitempty"`
	RefreshOnClose []string `yaml:"refresh_on_close" json:"refreshOnClose,omitempty"`
}

type pageFilter struct {
	Name     string `yaml:"name"`
	Label    string `yaml:"label"`
	Enum     string `yaml:"enum"`
	Multiple bool   `yaml:"multiple"`
}

type pageEmptyCopy struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
}

type pageRegionItem struct {
	Widget string `yaml:"widget"`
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
	files = append(files, renderPageRegistry(files))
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
