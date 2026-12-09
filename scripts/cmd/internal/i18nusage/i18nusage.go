// Package i18nusage 扫描 contracts 中的 platform.i18n.* 引用（scenarios 除外），
// 计算每个文案的 used_by（契约文件 ID + 引用次数），并读取按业务域拆分的文案目录。
package i18nusage

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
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

var refRe = regexp.MustCompile(`platform\.i18n\.([a-z][a-z0-9_]*\.[a-z][a-z0-9_.]*)`)

// ErrorRefRe 匹配 platform.errors 全路径错误 ID。
var ErrorRefRe = regexp.MustCompile(`platform\.errors\.[a-z][a-z0-9_]*\.[A-Z][A-Z0-9_]*`)

// Scan 返回 string id -> 引用契约列表（按 id 排序）；scenarios 不参与统计。
func Scan(root string) (map[string][]Ref, error) {
	return ScanReferences(root, refRe, []string{
		filepath.Join(root, "contracts/platform/i18n"),
		filepath.Join(root, "contracts/scenarios"),
	})
}

// ScanReferences 扫描 contracts 下的 YAML 标量，按正则收集引用及契约文件头 ID。
// _meta、generated、scenarios 与 skipDirs 指定的目录不参与统计。
func ScanReferences(root string, re *regexp.Regexp, skipDirs []string) (map[string][]Ref, error) {
	skip := map[string]bool{}
	for _, dir := range skipDirs {
		skip[filepath.Clean(dir)] = true
	}
	raw := map[string]map[string]int{}
	err := filepath.WalkDir(filepath.Join(root, "contracts"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "_meta", "generated", "scenarios":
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
		walkScalars(&doc, func(s string) {
			for _, match := range re.FindAllString(s, -1) {
				key := strings.TrimRight(match, ".")
				if key == "" {
					continue
				}
				if raw[key] == nil {
					raw[key] = map[string]int{}
				}
				raw[key][fileID]++
			}
		})
		return nil
	})
	if err != nil {
		return nil, err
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
		stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		for _, item := range doc.Strings {
			texts := map[string]string{}
			for _, text := range item.Texts {
				if text.Locale != "" {
					texts[text.Locale] = text.Text
				}
			}
			catalog.Texts["platform.i18n."+stem+"."+item.ID] = texts
		}
	}
	return catalog, nil
}

// StringFiles 返回除 _base.yaml 外的文案文件。
func StringFiles(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "contracts/platform/i18n/*.yaml"))
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(files))
	for _, file := range files {
		if filepath.Base(file) == "_base.yaml" {
			continue
		}
		out = append(out, file)
	}
	sort.Strings(out)
	return out, nil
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
		stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		for _, item := range doc.Strings {
			full := "platform.i18n." + stem + "." + item.ID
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
		if line == "strings: []" {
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
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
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
		full := "platform.i18n." + stem + "." + e.id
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
	if len(a) != len(b) {
		return false
	}
	as := append([]Ref{}, a...)
	bs := append([]Ref{}, b...)
	sort.Slice(as, func(i, j int) bool { return as[i].ID < as[j].ID })
	sort.Slice(bs, func(i, j int) bool { return bs[i].ID < bs[j].ID })
	for i := range as {
		if as[i] != bs[i] {
			return false
		}
	}
	return true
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

func walkScalars(n *yaml.Node, fn func(string)) {
	if n == nil {
		return
	}
	if n.Kind == yaml.ScalarNode {
		if n.Tag == "!!str" {
			fn(n.Value)
		}
		return
	}
	for _, child := range n.Content {
		walkScalars(child, fn)
	}
}
