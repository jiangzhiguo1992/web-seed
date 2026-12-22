// Package i18nusage 扫描 contracts 中的 platform.i18n.* 引用，
// 计算每个文案的 used_by（契约文件 ID + 引用次数），并读取 _base 与按业务域拆分的文案目录。
package i18nusage

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Ref 是一个引用契约及其引用次数。
type Ref struct {
	ID    string `yaml:"id"`
	Count int    `yaml:"count"`
}

// Catalog 是 platform.i18n 的合并视图：locale 策略与全部文案。
type Catalog struct {
	DefaultLocale string
	Locales       []string
	Texts         map[string]map[string]string
}

// I18nRefRe 匹配 platform.i18n 全路径文案 ID。
var I18nRefRe = regexp.MustCompile(`platform\.i18n\.([a-z][a-z0-9_]*)\.strings\.([A-Z][A-Za-z0-9]*(?:\.[A-Z][A-Za-z0-9]*)*)`)

// ErrorRefRe 匹配 platform.errors 全路径错误 ID。
var ErrorRefRe = regexp.MustCompile(`platform\.errors\.[a-z][a-z0-9_]*\.errors\.[A-Z][A-Za-z0-9]*`)

// proseKeys 是不参与 used_by 引用统计的说明性字段；YAML 注释本身不会进入节点树，天然被跳过。
var proseKeys = map[string]bool{
	"description": true, "do_not": true, "summary": true, "comment": true, "note": true,
	"title": true, "label": true, "message": true, "when": true, "text": true,
	"caution": true, "consistency": true, "display_name": true, "error_copy_uniform": true,
	"explanation": true, "generates": true, "handling": true, "id_policy": true,
	"instead": true, "naming": true, "on_failure": true, "ordering": true, "rationale": true,
	"rate_limit_hint": true, "reason": true, "route_label": true, "semantics": true,
	"storage": true, "ui": true, "why": true, "allowed_cases": true, "common_mistakes": true,
	"definition": true, "forbidden": true, "forbidden_usage": true, "global_notes": true,
	"non_breaking": true, "process": true, "scope": true, "examples": true,
}

// Scan 返回 string id -> 引用契约列表（按 id 排序）。
func Scan(root string) (map[string][]Ref, error) {
	return ScanReferences(root, I18nRefRe, []string{
		filepath.Join(root, "contracts/platform/i18n"),
	})
}

// FileReferences 是单个契约文件的引用统计。
type FileReferences struct {
	FileID string
	Path   string
	Counts map[string]int
}

// ScanFileReferences 按文件返回引用统计；includeProse=false 时跳过说明性字段（用于 used_by 计数），
// includeProse=true 时扫描全部 YAML 标量（用于归属校验，YAML 注释永远不算）。
// _meta、generated 与 skipDirs 指定的目录不参与统计。
func ScanFileReferences(root string, re *regexp.Regexp, skipDirs []string, includeProse bool) ([]FileReferences, error) {
	all, err := ScanFileReferencesMulti(root, []*regexp.Regexp{re}, skipDirs, includeProse)
	if err != nil {
		return nil, err
	}
	return all[0], nil
}

// ScanFileReferencesMulti 一次遍历/解析 contracts，并按多个正则分别统计引用，供归属校验复用同一次扫描。
func ScanFileReferencesMulti(root string, regexps []*regexp.Regexp, skipDirs []string, includeProse bool) ([][]FileReferences, error) {
	skip := map[string]bool{}
	for _, dir := range skipDirs {
		skip[filepath.Clean(dir)] = true
	}
	out := make([][]FileReferences, len(regexps))
	err := filepath.WalkDir(filepath.Join(root, "contracts"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "_meta", "generated":
				return fs.SkipDir
			}
			if skip[filepath.Clean(path)] {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".yaml" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		fileID := topLevelID(&doc)
		if fileID == "" {
			return nil
		}
		counts := make([]map[string]int, len(regexps))
		walkContractScalars(&doc, !includeProse, func(s string) {
			for i, re := range regexps {
				for _, match := range re.FindAllString(s, -1) {
					key := strings.TrimRight(match, ".")
					if key == "" {
						continue
					}
					if counts[i] == nil {
						counts[i] = map[string]int{}
					}
					counts[i][key]++
				}
			}
		})
		for i, count := range counts {
			if len(count) > 0 {
				out[i] = append(out[i], FileReferences{FileID: fileID, Path: path, Counts: count})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		sort.Slice(out[i], func(a, b int) bool { return out[i][a].Path < out[i][b].Path })
	}
	return out, nil
}

// ScanReferences 扫描 contracts 下的 YAML 契约字段，按正则收集引用及契约文件头 ID；
// 说明性文本不计入引用次数。
func ScanReferences(root string, re *regexp.Regexp, skipDirs []string) (map[string][]Ref, error) {
	files, err := ScanFileReferences(root, re, skipDirs, false)
	if err != nil {
		return nil, err
	}
	raw := map[string]map[string]int{}
	for _, f := range files {
		for key, count := range f.Counts {
			if raw[key] == nil {
				raw[key] = map[string]int{}
			}
			raw[key][f.FileID] += count
		}
	}
	out := map[string][]Ref{}
	for key, counts := range raw {
		refs := make([]Ref, 0, len(counts))
		for id, count := range counts {
			refs = append(refs, Ref{ID: id, Count: count})
		}
		sort.Slice(refs, func(i, j int) bool { return refs[i].ID < refs[j].ID })
		out[key] = refs
	}
	return out, nil
}

// Load 读取 _base.yaml 的 locale 策略与全部业务文件的文案。
func Load(root string) (Catalog, error) {
	catalog := Catalog{Texts: map[string]map[string]string{}}
	basePath := filepath.Join(root, "contracts/platform/i18n/_base.yaml")
	b, err := os.ReadFile(basePath)
	if os.IsNotExist(err) {
		return catalog, nil
	}
	if err != nil {
		return Catalog{}, err
	}
	var base struct {
		DefaultLocale string   `yaml:"default_locale"`
		Locales       []string `yaml:"locales"`
	}
	if err := yaml.Unmarshal(b, &base); err != nil {
		return Catalog{}, fmt.Errorf("%s: %w", basePath, err)
	}
	catalog.DefaultLocale = base.DefaultLocale
	catalog.Locales = base.Locales
	files, err := StringFiles(root)
	if err != nil {
		return Catalog{}, err
	}
	for _, file := range files {
		var doc struct {
			Strings []struct {
				ID    string `yaml:"id"`
				Texts []struct {
					Locale string `yaml:"locale"`
					Text   string `yaml:"text"`
				} `yaml:"texts"`
			} `yaml:"strings"`
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return Catalog{}, err
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return Catalog{}, fmt.Errorf("%s: %w", file, err)
		}
		module := stringFileModule(file)
		for _, item := range doc.Strings {
			texts := map[string]string{}
			for _, text := range item.Texts {
				if text.Locale != "" {
					texts[text.Locale] = text.Text
				}
			}
			catalog.Texts["platform.i18n."+module+".strings."+item.ID] = texts
		}
	}
	return catalog, nil
}

// StringFiles 返回全部文案文件（含 _base.yaml）。
func StringFiles(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "contracts/platform/i18n/*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// stringFileModule 把文案文件名映射为全路径 ID 的模块段：_base.yaml → base。
func stringFileModule(file string) string {
	stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if stem == "_base" {
		return "base"
	}
	return stem
}

// Check 比较 contracts 中的实际引用与各文案文件的 used_by，返回漂移描述。
func Check(root string) ([]string, error) {
	usage, err := Scan(root)
	if err != nil {
		return nil, err
	}
	files, err := StringFiles(root)
	if err != nil {
		return nil, err
	}
	var drift []string
	seen := map[string]bool{}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var doc struct {
			Strings []struct {
				ID     string `yaml:"id"`
				UsedBy []Ref  `yaml:"used_by"`
			} `yaml:"strings"`
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		module := stringFileModule(file)
		for _, item := range doc.Strings {
			full := "platform.i18n." + module + ".strings." + item.ID
			seen[full] = true
			want := usage[full]
			if len(want) == 0 {
				drift = append(drift, fmt.Sprintf("%s: has no references", full))
			}
			if !sameRefs(item.UsedBy, want) {
				drift = append(drift, fmt.Sprintf("%s: used_by must be %v, got %v", full, want, item.UsedBy))
			}
		}
	}
	for id := range usage {
		if !seen[id] {
			drift = append(drift, fmt.Sprintf("reference to unknown i18n string %s", id))
		}
	}
	sort.Strings(drift)
	return drift, nil
}

// Sync 把扫描结果写回各文案文件的 strings[].used_by；返回是否有改动。
func Sync(root string) (bool, error) {
	usage, err := Scan(root)
	if err != nil {
		return false, err
	}
	files, err := StringFiles(root)
	if err != nil {
		return false, err
	}
	changed := false
	for _, file := range files {
		ok, err := syncFile(file, usage)
		if err != nil {
			return false, err
		}
		changed = changed || ok
	}
	return changed, nil
}

// syncFile 更新单个文案文件的 used_by 块。
func syncFile(path string, usage map[string][]Ref) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(string(b), "\n")
	start := -1
	for i, line := range lines {
		if line == "strings: []" || line == "strings: [ ]" {
			return false, nil
		}
		if line == "strings:" {
			start = i
			break
		}
	}
	if start < 0 {
		return false, fmt.Errorf("%s: strings: not found", path)
	}
	module := stringFileModule(path)
	type entry struct {
		start int
		id    string
	}
	var entries []entry
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "  - id: ") {
			entries = append(entries, entry{start: i, id: strings.TrimPrefix(lines[i], "  - id: ")})
		}
	}
	changed := false
	for j := len(entries) - 1; j >= 0; j-- {
		e := entries[j]
		end := len(lines)
		if j+1 < len(entries) {
			end = entries[j+1].start
		}
		bodyEnd := end
		for bodyEnd > e.start && strings.TrimSpace(lines[bodyEnd-1]) == "" {
			bodyEnd--
		}
		full := "platform.i18n." + module + ".strings." + e.id
		refs := usage[full]
		if len(refs) == 0 {
			return false, fmt.Errorf("string %s has no references", full)
		}
		block := []string{"    used_by:"}
		for _, ref := range refs {
			block = append(block, fmt.Sprintf("      - { id: %s, count: %d }", ref.ID, ref.Count))
		}
		blockStart := -1
		for k := e.start; k < bodyEnd; k++ {
			if lines[k] == "    used_by:" {
				blockStart = k
				break
			}
		}
		if blockStart >= 0 {
			blockEnd := bodyEnd
			for k := blockStart + 1; k < bodyEnd; k++ {
				trimmed := strings.TrimSpace(lines[k])
				if trimmed == "" {
					continue
				}
				if strings.HasPrefix(lines[k], "    ") && !strings.HasPrefix(lines[k], "      ") {
					blockEnd = k
					break
				}
			}
			lines = append(append(append([]string{}, lines[:blockStart]...), block...), lines[blockEnd:]...)
		} else {
			lines = append(append(append([]string{}, lines[:bodyEnd]...), block...), lines[bodyEnd:]...)
		}
		changed = true
	}
	if !changed {
		return false, nil
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func sameRefs(a, b []Ref) bool {
	as := uniqueRefs(a)
	bs := uniqueRefs(b)
	if len(as) != len(bs) {
		return false
	}
	sort.Slice(as, func(i, j int) bool { return as[i].ID < as[j].ID })
	sort.Slice(bs, func(i, j int) bool { return bs[i].ID < bs[j].ID })
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
}

// uniqueRefs 去掉完全相同的 {id,count} 重复项；完全重复的 used_by 项由契约
// schema 的 unique_key 报告，避免同一条重复既报 schema.unique 又报 used_by 漂移。
func uniqueRefs(refs []Ref) []Ref {
	seen := map[Ref]bool{}
	out := make([]Ref, 0, len(refs))
	for _, ref := range refs {
		if seen[ref] {
			continue
		}
		seen[ref] = true
		out = append(out, ref)
	}
	return out
}

func topLevelID(n *yaml.Node) string {
	if n == nil || len(n.Content) == 0 {
		return ""
	}
	root := n.Content[0]
	if root.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "id" {
			return root.Content[i+1].Value
		}
	}
	return ""
}

func walkContractScalars(n *yaml.Node, skipProse bool, fn func(string)) {
	if n == nil {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, child := range n.Content {
			walkContractScalars(child, skipProse, fn)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, value := n.Content[i], n.Content[i+1]
			if skipProse && key.Kind == yaml.ScalarNode && proseKeys[key.Value] {
				continue
			}
			if key.Kind == yaml.ScalarNode && key.Tag == "!!str" {
				fn(key.Value)
			}
			walkContractScalars(value, skipProse, fn)
		}
	case yaml.ScalarNode:
		if n.Tag == "!!str" {
			fn(n.Value)
		}
	}
}
