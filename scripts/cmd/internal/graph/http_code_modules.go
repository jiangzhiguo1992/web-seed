// http_code_modules.go 只维护 platform.protocol.http.response 的 code_mapping_rules 模块键与区间。
// codes/reserved 是手工维护的第一真相源，生成器不得改写。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

const httpResponseContract = "contracts/platform/protocol/http/response.yaml"

// SyncHTTPResponseModules 补齐 code_mapping_rules 的模块键：key 集合等于 base 加
// platform.registry.modules，缺失模块按 10000 宽分配空闲区间；已有 codes/reserved 原样保留。
func SyncHTTPResponseModules(root string) (bool, error) {
	want, err := renderCodeMappingRules(root)
	if err != nil {
		return false, err
	}
	return replaceTopLevelBlocks(filepath.Join(root, httpResponseContract), map[string]string{
		"code_mapping_rules": want,
	})
}

// CheckHTTPResponseModules 返回 code_mapping_rules 模块键/区间的漂移描述。
func CheckHTTPResponseModules(root string) ([]string, error) {
	want, err := renderCodeMappingRules(root)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(root, httpResponseContract))
	if err != nil {
		return nil, err
	}
	current, ok := topLevelBlock(string(b), "code_mapping_rules")
	if !ok || current != want {
		return []string{httpResponseContract + ": code_mapping_rules module keys/ranges must be generated from platform.registry"}, nil
	}
	return nil, nil
}

func renderCodeMappingRules(root string) (string, error) {
	path := filepath.Join(root, httpResponseContract)
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	current, ok := topLevelBlock(string(b), "code_mapping_rules")
	if !ok {
		return "", fmt.Errorf("%s: top-level code_mapping_rules block not found", path)
	}
	doc, err := loadYAML(path)
	if err != nil {
		return "", err
	}
	registryOrder, err := registryModuleOrder(root)
	if err != nil {
		return "", err
	}
	order := []string{"base"}
	seen := map[string]bool{"base": true}
	for _, module := range registryOrder {
		if seen[module] {
			continue
		}
		seen[module] = true
		order = append(order, module)
	}
	ranges := allocateModuleRanges(order, currentModuleRanges(doc))
	chunks := splitModuleChunks(current)
	var out strings.Builder
	out.WriteString("code_mapping_rules:\n")
	for _, module := range order {
		bounds := ranges[module]
		chunk, ok := chunks[module]
		if !ok {
			fmt.Fprintf(&out, "  %s:\n    ranges: { min: %d, max: %d }\n    codes: [ ]\n", module, bounds[0], bounds[1])
			continue
		}
		updated, err := rewriteModuleRanges(module, chunk, bounds)
		if err != nil {
			return "", err
		}
		out.WriteString(updated)
	}
	return out.String(), nil
}

func currentModuleRanges(doc map[string]any) map[string][2]int {
	out := map[string][2]int{}
	for module, raw := range asStringMap(doc["code_mapping_rules"]) {
		item, _ := asMap(raw)
		rng, _ := asMap(item["ranges"])
		min, okMin := asInt(rng["min"])
		max, okMax := asInt(rng["max"])
		if okMin && okMax {
			out[module] = [2]int{min, max}
		}
	}
	return out
}

// splitModuleChunks 按 2 空格缩进的模块键切分块；模块内容原样保留。
func splitModuleChunks(block string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	current := ""
	for i, line := range lines {
		if i == 0 {
			continue
		}
		if name, ok := moduleHeader(line); ok {
			current = name
			out[name] = line + "\n"
			continue
		}
		if current != "" {
			out[current] += line + "\n"
		}
	}
	return out
}

func moduleHeader(line string) (string, bool) {
	if !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "    ") || !strings.HasSuffix(line, ":") {
		return "", false
	}
	name := strings.TrimSuffix(strings.TrimSpace(line), ":")
	return name, name != ""
}

// rewriteModuleRanges 只替换模块块内的 ranges，保留 codes/reserved 的原始排版。
func rewriteModuleRanges(module, chunk string, bounds [2]int) (string, error) {
	lines := strings.Split(chunk, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "    ranges:") {
			start = i
			break
		}
	}
	if start < 0 {
		return "", fmt.Errorf("%s: code_mapping_rules.%s.ranges not found", httpResponseContract, module)
	}
	end := start + 1
	if strings.TrimSpace(lines[start]) == "ranges:" {
		for end < len(lines) && (strings.HasPrefix(lines[end], "      ") || strings.TrimSpace(lines[end]) == "") {
			end++
		}
	}
	replacement := fmt.Sprintf("    ranges: { min: %d, max: %d }", bounds[0], bounds[1])
	out := append([]string{}, lines[:start]...)
	out = append(out, replacement)
	out = append(out, lines[end:]...)
	return strings.Join(out, "\n"), nil
}

func allocateModuleRanges(order []string, current map[string][2]int) map[string][2]int {
	out := map[string][2]int{}
	bands := map[int]bool{}
	if containsModule(order, "base") {
		out["base"] = [2]int{10000, 19999}
		bands[10000] = true
	}
	for _, module := range order {
		if module == "base" {
			continue
		}
		if bounds, ok := current[module]; ok && bounds[1]-bounds[0]+1 == 10000 && !bands[bounds[0]] {
			out[module] = bounds
			bands[bounds[0]] = true
		}
	}
	nextMin := 20000
	for _, module := range order {
		if _, ok := out[module]; ok {
			continue
		}
		for bands[nextMin] {
			nextMin += 10000
		}
		out[module] = [2]int{nextMin, nextMin + 9999}
		bands[nextMin] = true
	}
	return out
}

func containsModule(order []string, want string) bool {
	for _, module := range order {
		if module == want {
			return true
		}
	}
	return false
}

// registryModuleOrder 按 registry.yaml 的声明顺序返回 modules 键。
func registryModuleOrder(root string) ([]string, error) {
	path := filepath.Join(root, "contracts/platform/registry.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: top-level mapping required", path)
	}
	rootNode := doc.Content[0]
	for i := 0; i+1 < len(rootNode.Content); i += 2 {
		if rootNode.Content[i].Value != "modules" {
			continue
		}
		modules := rootNode.Content[i+1]
		if modules.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s: modules must be a mapping", path)
		}
		out := make([]string, 0, len(modules.Content)/2)
		for j := 0; j+1 < len(modules.Content); j += 2 {
			out = append(out, modules.Content[j].Value)
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s: modules is required", path)
}

// replaceTopLevelBlocks 替换顶层 key 块；块结束于下一个顶格 key。
func replaceTopLevelBlocks(path string, blocks map[string]string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text := string(b)
	changed := false
	for key, block := range blocks {
		current, ok := topLevelBlock(text, key)
		if !ok {
			return false, fmt.Errorf("%s: top-level %s block not found", path, key)
		}
		if current == block {
			continue
		}
		text = strings.Replace(text, current, block, 1)
		changed = true
	}
	if !changed {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(text), 0o644)
}

// topLevelBlock 返回顶格 key 到下一个顶格 key 之前的文本。
func topLevelBlock(text, key string) (string, bool) {
	lines := strings.Split(text, "\n")
	start := -1
	for i, line := range lines {
		if line == key+":" {
			start = i
			break
		}
	}
	if start < 0 {
		return "", false
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		line := lines[i]
		if line != "" && !strings.HasPrefix(line, " ") && strings.Contains(line, ":") {
			end = i
			break
		}
	}
	block := strings.Join(lines[start:end], "\n")
	return strings.TrimSuffix(block, "\n") + "\n", true
}

func asInt(v any) (int, bool) {
	switch value := v.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	}
	return 0, false
}
