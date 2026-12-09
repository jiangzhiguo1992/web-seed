// Package i18nusage 扫描 contracts 中的 platform.i18n.strings.* 引用，
// 计算每个文案的 used_by（契约文件 ID + 引用次数）。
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

var refRe = regexp.MustCompile(`platform\.i18n\.strings\.([a-z][a-z0-9_.]*)`)

// Scan 返回 string id -> 引用契约列表（按 id 排序）。
func Scan(root string) (map[string][]Ref, error) {
	raw := map[string]map[string]int{}
	err := filepath.WalkDir(filepath.Join(root, "contracts"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "_meta", "generated":
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".yaml" {
			return nil
		}
		if filepath.ToSlash(path) == filepath.ToSlash(filepath.Join(root, "contracts/platform/i18n/i18n.yaml")) {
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
			for _, match := range refRe.FindAllStringSubmatch(s, -1) {
				key := strings.TrimRight(match[1], ".")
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

// Check 比较 contracts 中的实际引用与 i18n.yaml 的 used_by，返回漂移描述。
func Check(root string) ([]string, error) {
	usage, err := Scan(root)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Strings []struct {
			ID     string `yaml:"id"`
			UsedBy []Ref  `yaml:"used_by"`
		} `yaml:"strings"`
	}
	b, err := os.ReadFile(filepath.Join(root, "contracts/platform/i18n/i18n.yaml"))
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	var drift []string
	seen := map[string]bool{}
	for _, item := range doc.Strings {
		seen[item.ID] = true
		want := usage[item.ID]
		if len(want) == 0 {
			drift = append(drift, fmt.Sprintf("%s: has no references", item.ID))
		}
		if !sameRefs(item.UsedBy, want) {
			drift = append(drift, fmt.Sprintf("%s: used_by must be %v, got %v", item.ID, want, item.UsedBy))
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

// Sync 把扫描结果写回 i18n.yaml 的 strings[].used_by；返回是否有改动。
func Sync(root string) (bool, error) {
	usage, err := Scan(root)
	if err != nil {
		return false, err
	}
	path := filepath.Join(root, "contracts/platform/i18n/i18n.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(string(b), "\n")
	start := -1
	for i, line := range lines {
		if line == "strings:" {
			start = i
			break
		}
	}
	if start < 0 {
		return false, fmt.Errorf("%s: strings: not found", path)
	}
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
		refs := usage[e.id]
		if len(refs) == 0 {
			return false, fmt.Errorf("string %s has no references", e.id)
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
