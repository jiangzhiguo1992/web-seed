// gen_widget_usage 把页面 ui 的 widget 引用投影为 contracts/features/widgets.yaml。
//
// feature.widgets 只记录“哪个页面使用了哪个 widget”；widget 定义、renders、
// placements 与 variants 都留在 contracts/_meta/_widgets.yaml。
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
)

type widgetDef struct {
	Name     string
	Variants []string
}

type groupDef struct {
	Name    string
	Widgets []widgetDef
}

type usage struct {
	paths map[string]bool
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "verify widgets.yaml is up to date")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	groups, err := loadWidgets(filepath.Join(abs, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		fail(err)
	}
	used, err := loadUsage(abs)
	if err != nil {
		fail(err)
	}
	body := render(groups, used)
	path := filepath.Join(abs, "contracts/features/widgets.yaml")
	if *check {
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, body) {
			fmt.Fprintln(os.Stderr, "gen_widget_usage: contracts/features/widgets.yaml is stale; run make gen-widget-usage")
			os.Exit(1)
		}
		fmt.Println("widget-usage: OK")
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("generated", path)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen_widget_usage:", err)
	os.Exit(1)
}

func loadWidgets(path string) ([]groupDef, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: top-level map required", path)
	}
	top := root.Content[0]
	out := make([]groupDef, 0)
	for i := 0; i+1 < len(top.Content); i += 2 {
		groupName := top.Content[i].Value
		if groupName == "id" || groupName == "styles" || groupName == "summary" || strings.HasPrefix(groupName, "$") {
			continue
		}
		groupNode := top.Content[i+1]
		if groupNode.Kind != yaml.MappingNode {
			continue
		}
		group := groupDef{Name: groupName}
		for j := 0; j+1 < len(groupNode.Content); j += 2 {
			name := groupNode.Content[j].Value
			if strings.HasPrefix(name, "$") {
				continue
			}
			wd := widgetDef{Name: name}
			wn := groupNode.Content[j+1]
			if wn.Kind == yaml.MappingNode {
				for k := 0; k+1 < len(wn.Content); k += 2 {
					if wn.Content[k].Value != "variants" {
						continue
					}
					vn := wn.Content[k+1]
					if vn.Kind == yaml.MappingNode {
						for m := 0; m+1 < len(vn.Content); m += 2 {
							v := vn.Content[m].Value
							if !strings.HasPrefix(v, "$") {
								wd.Variants = append(wd.Variants, v)
							}
						}
					}
				}
			}
			group.Widgets = append(group.Widgets, wd)
		}
		out = append(out, group)
	}
	return out, nil
}

func loadUsage(root string) (map[string]*usage, error) {
	out := map[string]*usage{}
	for _, typ := range []string{"feature.pages", "feature.iframes", "feature.popups"} {
		dir := "contracts/features/" + strings.TrimPrefix(typ, "feature.")
		files, _ := filepath.Glob(filepath.Join(root, dir, "*.yaml"))
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			var doc map[string]any
			if err := yaml.Unmarshal(raw, &doc); err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			id, _ := doc["id"].(string)
			ui, _ := doc["ui"].(map[string]any)
			if typ == "feature.pages" {
				recordUsage(stringValue(ui["page"]), id, "ui.page", out)
				for _, slot := range []string{"header", "footer", "nav", "aside", "body"} {
					walkUsage(ui[slot], id, "ui."+slot, out)
				}
			} else {
				if list, ok := doc["ui"].([]any); ok {
					walkUsage(list, id, "ui", out)
				} else if ui != nil {
					return nil, fmt.Errorf("%s: ui must be a list", file)
				}
			}
		}
	}
	return out, nil
}

func walkUsage(raw any, pageID, prefix string, out map[string]*usage) {
	for _, item := range asList(raw) {
		entry, _ := item.(map[string]any)
		if entry == nil {
			continue
		}
		id, _ := entry["id"].(string)
		path := prefix + "." + id
		ref, _ := entry["widget"].(string)
		recordUsage(ref, pageID, path, out)
		walkUsage(entry["children"], pageID, path+".children", out)
	}
}

func recordUsage(ref, pageID, prefix string, out map[string]*usage) {
	parts := strings.Split(ref, ".")
	if len(parts) >= 5 && parts[0] == "_widgets" && parts[3] == "variants" {
		key := parts[1] + "." + parts[2] + "." + parts[4]
		if out[key] == nil {
			out[key] = &usage{paths: map[string]bool{}}
		}
		out[key].paths[pageID+"."+prefix] = true
	}
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func render(groups []groupDef, used map[string]*usage) []byte {
	var b strings.Builder
	b.WriteString("# 页面 widget 使用注册；由 make gen-widget-usage 从页面 ui 生成。\n\n")
	b.WriteString("id: feature.widgets\nsummary: \"页面 widget 使用注册\"\nschema_version: 1\nstability: draft\n")
	b.WriteString("do_not:\n")
	b.WriteString("  - \"widget 定义、renders、placements 与 variants 只在 _meta/_widgets.yaml；本文件只记录页面使用实例\"\n")
	b.WriteString("  - \"本文件由 make gen-widget-usage 生成；不要手改路径，改页面后重新生成\"\n\n")
	b.WriteString("widgets:\n")
	for _, group := range groups {
		fmt.Fprintf(&b, "  %s:\n", group.Name)
		for _, widget := range group.Widgets {
			if len(widget.Variants) == 0 {
				fmt.Fprintf(&b, "    %s: { }\n", widget.Name)
				continue
			}
			fmt.Fprintf(&b, "    %s:\n", widget.Name)
			for _, variant := range widget.Variants {
				key := group.Name + "." + widget.Name + "." + variant
				paths := sortedKeys(used[key])
				if len(paths) == 0 {
					fmt.Fprintf(&b, "      %s: [ ]\n", variant)
					continue
				}
				fmt.Fprintf(&b, "      %s:\n", variant)
				for _, path := range paths {
					fmt.Fprintf(&b, "        - %s\n", path)
				}
			}
		}
		b.WriteString("\n")
	}
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

func sortedKeys(u *usage) []string {
	if u == nil {
		return nil
	}
	out := make([]string, 0, len(u.paths))
	for key := range u.paths {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func asList(value any) []any {
	if list, ok := value.([]any); ok {
		return list
	}
	return nil
}
