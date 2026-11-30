// gen_pages 为已有本地入口的页面生成 render function；页面结构只来自 feature.pages 契约。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type pageFile struct {
	Page   string                `yaml:"page"`
	Route  *string               `yaml:"route"`
	UI     pageUI                `yaml:"ui"`
	Layout []pageLayer           `yaml:"layout"`
	Action map[string]pageAction `yaml:"actions"`
}

type pageUI struct {
	Widgets    []pageWidget         `yaml:"widgets"`
	Fields     []pageField          `yaml:"fields"`
	ViewStates map[string]pageState `yaml:"view_states"`
	Filters    []pageFilter         `yaml:"filters"`
	EmptyCopy  *pageEmptyCopy       `yaml:"empty_copy"`
}

type pageWidget struct {
	ID       string            `yaml:"id"`
	Widget   string            `yaml:"widget"`
	Variant  string            `yaml:"variant"`
	Variants map[string]string `yaml:"variants"`
	Parent   string            `yaml:"parent"`
	Slot     string            `yaml:"slot"`
	Props    map[string]any    `yaml:"props"`
	Events   map[string]string `yaml:"events"`
	States   []string          `yaml:"states"`
	Fields   []string          `yaml:"fields"`
}

type pageField struct {
	Name      string `yaml:"name"`
	Render    string `yaml:"render"`
	Widget    string `yaml:"widget"`
	Label     string `yaml:"label"`
	Enum      string `yaml:"enum"`
	Required  bool   `yaml:"required"`
	Optional  bool   `yaml:"optional"`
	MaxLength int    `yaml:"maxLength"`
}

type pageState struct {
	When   string `yaml:"when"`
	Note   string `yaml:"note"`
	Show   string `yaml:"show"`
	Action string `yaml:"action"`
	Retry  bool   `yaml:"retry"`
}

type pageAction struct {
	Label string `yaml:"label"`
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
	ActionLabel string `yaml:"action_label"`
}

type pageLayer struct {
	ID      string                      `yaml:"id"`
	Regions map[string][]pageRegionItem `yaml:"regions"`
}

type pageRegionItem struct {
	Widget string `yaml:"widget"`
}

var regionOrder = []string{"header", "toolbar", "body", "aside", "footer", "overlay"}

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "verify generated files are current")
	flag.Parse()

	files, err := renderPageComponents(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen_pages:", err)
		os.Exit(1)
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

// yamlUnmarshal 保留给 component.go 使用，避免它直接依赖 yaml 包名。
func yamlUnmarshal(raw []byte, out any) error {
	return yaml.Unmarshal(raw, out)
}
