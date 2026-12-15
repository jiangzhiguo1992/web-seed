package graph

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ConfigLineageFile 是由 gen-graph 生成并校验的配置参数血缘视图。
const ConfigLineageFile = "docs/contracts/generated/lineage.md"

// ConfigParamLineage 是 platform.configs 中一个参数及其计划应用位置。
type ConfigParamLineage struct {
	ID        string
	Kind      string
	Persist   string
	AppliesTo []string
}

// loadConfigLineage 读取 platform.configs；文件缺失时返回空集合（测试夹具可只含数据契约）。
func loadConfigLineage(root string) (map[string]ConfigParamLineage, error) {
	path := filepath.Join(root, "contracts/platform/configs.yaml")
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return map[string]ConfigParamLineage{}, nil
		}
		return nil, err
	}
	doc, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	out := map[string]ConfigParamLineage{}
	for _, domain := range []string{"backend", "frontend"} {
		groups, _ := asMap(doc[domain])
		for group, raw := range groups {
			for _, itemRaw := range asList(raw) {
				item, _ := asMap(itemRaw)
				name, _ := item["name"].(string)
				if name == "" {
					continue
				}
				path := domain + "." + group + "." + name
				kind, _ := item["kind"].(string)
				persist, _ := item["persist"].(string)
				out[path] = ConfigParamLineage{
					ID:        "platform.configs." + path,
					Kind:      kind,
					Persist:   persist,
					AppliesTo: stringList(item["applies_to"]),
				}
			}
		}
	}
	return out, nil
}

// configLineageMarkdown 渲染 platform.configs 参数与计划应用位置的双向链路。
func (s *Snapshot) configLineageMarkdown() []byte {
	var b strings.Builder
	b.WriteString("# 契约血缘\n\n")
	b.WriteString("> 由 `make gen-graph` 生成，禁止手写；`make gen-graph-check` 校验是否最新。\n")
	b.WriteString("> 当前覆盖：`platform.configs` 参数与计划应用位置（来自参数 `applies_to`）。\n\n")
	b.WriteString("## 参数 → 应用位置\n\n")
	b.WriteString("| 参数 | kind | persist | applies_to |\n")
	b.WriteString("|---|---|---|---|\n")
	paths := make([]string, 0, len(s.ConfigParams))
	for path := range s.ConfigParams {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	reverse := map[string][]string{}
	for _, path := range paths {
		p := s.ConfigParams[path]
		targets := sortedUnique(p.AppliesTo)
		for _, target := range targets {
			reverse[target] = append(reverse[target], p.ID)
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", p.ID, p.Kind, p.Persist, codeList(targets))
	}
	b.WriteString("\n## 应用位置 → 参数\n\n")
	b.WriteString("| 应用位置 | 参数 |\n")
	b.WriteString("|---|---|\n")
	consumers := make([]string, 0, len(reverse))
	for consumer := range reverse {
		consumers = append(consumers, consumer)
	}
	sort.Strings(consumers)
	for _, consumer := range consumers {
		fmt.Fprintf(&b, "| `%s` | %s |\n", consumer, codeList(sortedUnique(reverse[consumer])))
	}
	return []byte(b.String())
}

func sortedUnique(items []string) []string {
	set := map[string]bool{}
	for _, item := range items {
		set[item] = true
	}
	return sortedKeys(set)
}

func codeList(items []string) string {
	coded := make([]string, len(items))
	for i, item := range items {
		coded[i] = "`" + item + "`"
	}
	return strings.Join(coded, ", ")
}

// WriteConfigLineage 写入 lineage.md；内容未变化时返回 false。
func (s *Snapshot) WriteConfigLineage(root string) (bool, error) {
	path := filepath.Join(root, filepath.FromSlash(ConfigLineageFile))
	want := s.configLineageMarkdown()
	existing, err := os.ReadFile(path)
	if err == nil && bytes.Equal(existing, want) {
		return false, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, want, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// CheckConfigLineage 校验 lineage.md 与当前快照一致；返回漂移说明。
func (s *Snapshot) CheckConfigLineage(root string) ([]string, error) {
	path := filepath.Join(root, filepath.FromSlash(ConfigLineageFile))
	want := s.configLineageMarkdown()
	existing, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{ConfigLineageFile + " is missing; run make gen-graph"}, nil
		}
		return nil, err
	}
	if !bytes.Equal(existing, want) {
		return []string{ConfigLineageFile + " is stale; run make gen-graph"}, nil
	}
	return nil, nil
}
