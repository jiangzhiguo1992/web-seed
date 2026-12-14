// http_codes.go 生成 platform.http.response 的模块码表、wire code 映射与
// internal → wire 转换表；三者都由 platform.errors 与 registry 派生。
package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	"gopkg.in/yaml.v3"
)

type httpResponseCodes struct {
	Ranges         map[string][2]int
	ModuleOrder    []string
	CodesByModule  map[string][]string // module -> wire error IDs in assignment order
	Reserved       map[string][]int    // module -> retired codes
	ErrorCodes     map[string]int
	Status         map[string]int
	InternalTarget map[string]string
	Descriptions   map[string]string
	Fallback       string
}

// SyncHTTPResponseCodes 把 response.yaml 的 code_mapping_rules/codes/wire_mappings
// 重写为 registry + platform.errors 的派生结果。返回是否有改动。
func SyncHTTPResponseCodes(root string) (bool, error) {
	path := filepath.Join(root, "contracts/platform/protocol/http/response.yaml")
	want, err := computeHTTPResponseCodes(root)
	if err != nil {
		return false, err
	}
	return replaceTopLevelBlocks(path, map[string]string{
		"code_mapping_rules": want.codeMappingRulesBlock(),
		"codes":              want.codesBlock(),
		"wire_mappings":      want.wireMappingsBlock(),
	})
}

// CheckHTTPResponseCodes 返回 response.yaml 派生块的漂移描述。
func CheckHTTPResponseCodes(root string) ([]string, error) {
	path := filepath.Join(root, "contracts/platform/protocol/http/response.yaml")
	want, err := computeHTTPResponseCodes(root)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	got := string(b)
	var drift []string
	for key, block := range map[string]string{
		"code_mapping_rules": want.codeMappingRulesBlock(),
		"codes":              want.codesBlock(),
		"wire_mappings":      want.wireMappingsBlock(),
	} {
		current, ok := topLevelBlock(got, key)
		if !ok || current != block {
			drift = append(drift, fmt.Sprintf("contracts/platform/protocol/http/response.yaml: %s must be generated from registry + platform.errors", key))
		}
	}
	sort.Strings(drift)
	return drift, nil
}

func computeHTTPResponseCodes(root string) (httpResponseCodes, error) {
	registryOrder, err := registryModuleOrder(root)
	if err != nil {
		return httpResponseCodes{}, err
	}
	catalog, err := i18nusage.Load(root)
	if err != nil {
		return httpResponseCodes{}, err
	}
	current, err := loadResponseCodesState(root)
	if err != nil {
		return httpResponseCodes{}, err
	}

	out := httpResponseCodes{
		Ranges:         map[string][2]int{},
		ModuleOrder:    append([]string{"base"}, registryOrder...),
		CodesByModule:  map[string][]string{},
		Reserved:       map[string][]int{},
		ErrorCodes:     map[string]int{},
		Status:         map[string]int{},
		InternalTarget: map[string]string{},
		Descriptions:   map[string]string{},
		Fallback:       current.Fallback,
	}
	out.Ranges = assignModuleRanges(registryOrder, current.Ranges)
	files, err := filepath.Glob(filepath.Join(root, "contracts/platform/errors/*.yaml"))
	if err != nil {
		return httpResponseCodes{}, err
	}
	sort.Strings(files)
	wireSeen := map[string]bool{}
	for _, file := range files {
		doc, err := loadYAML(file)
		if err != nil {
			return httpResponseCodes{}, err
		}
		module := errorFileModule(file)
		for _, raw := range asList(doc["errors"]) {
			item, _ := asMap(raw)
			code, _ := item["id"].(string)
			if code == "" {
				continue
			}
			full := "platform.errors." + module + "." + code
			switch kind, _ := item["kind"].(string); kind {
			case "wire":
				wireSeen[full] = true
				out.CodesByModule[module] = append(out.CodesByModule[module], full)
				if i18n, _ := item["i18n"].(string); i18n != "" {
					if text := catalog.Texts[i18n][catalog.DefaultLocale]; text != "" {
						out.Descriptions[full] = text
					}
				}
			case "internal":
				out.InternalTarget[full] = current.WireMappings[full]
			}
		}
	}
	out.Reserved = retiredCodes(out.Ranges, current.ErrorCodes, current.Reserved, wireSeen)
	codes, err := assignHTTPErrorCodes(out.Ranges, out.ModuleOrder, out.CodesByModule, current.ErrorCodes, out.Reserved)
	if err != nil {
		return httpResponseCodes{}, err
	}
	out.ErrorCodes = codes
	// status 优先保留现有值；新错误默认 500（必须存在于 always 基线）。
	for full := range wireSeen {
		if status := current.Status[full]; status != 0 {
			out.Status[full] = status
		} else {
			out.Status[full] = 500
		}
	}
	// wire_mappings 目标必须是已映射且 status 在 status_mapping_rules 中的 wire；否则回落到 fallback。
	fallback := out.Fallback
	if fallback == "" || out.Status[fallback] == 0 {
		fallback = "platform.errors.base.COMMON_INTERNAL"
	}
	out.Fallback = fallback
	for internal, target := range out.InternalTarget {
		if target == "" || out.Status[target] == 0 {
			out.InternalTarget[internal] = fallback
		}
	}
	return out, nil
}

type responseCodesState struct {
	Ranges       map[string][2]int
	ErrorCodes   map[string]int
	Reserved     map[string][]int
	Status       map[string]int
	WireMappings map[string]string
	Fallback     string
}

func loadResponseCodesState(root string) (responseCodesState, error) {
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/response.yaml"))
	if err != nil {
		return responseCodesState{}, err
	}
	out := responseCodesState{
		Ranges:       map[string][2]int{},
		ErrorCodes:   map[string]int{},
		Reserved:     map[string][]int{},
		Status:       map[string]int{},
		WireMappings: map[string]string{},
		Fallback:     stringValue(doc["wire_mapping_fallback"]),
	}
	mapping, _ := asMap(doc["code_mapping_rules"])
	for module, raw := range mapping {
		item, _ := asMap(raw)
		rng, _ := asMap(item["ranges"])
		min, _ := asInt(rng["min"])
		max, _ := asInt(rng["max"])
		out.Ranges[module] = [2]int{min, max}
		for _, rawCode := range asList(item["reserved"]) {
			if code, ok := asInt(rawCode); ok {
				out.Reserved[module] = append(out.Reserved[module], code)
			}
		}
	}
	codes, _ := asMap(doc["codes"])
	for full, raw := range codes {
		item, _ := asMap(raw)
		code, _ := asInt(item["code"])
		if code != 0 {
			out.ErrorCodes[full] = code
		}
		status, _ := asInt(item["status"])
		if status != 0 {
			out.Status[full] = status
		}
	}
	wireMappings, _ := asMap(doc["wire_mappings"])
	for wire, raw := range wireMappings {
		for _, rawInternal := range asList(raw) {
			if internal := stringValue(rawInternal); internal != "" {
				out.WireMappings[internal] = wire
			}
		}
	}
	return out, nil
}

func assignModuleRanges(order []string, current map[string][2]int) map[string][2]int {
	out := map[string][2]int{"base": {10000, 19999}}
	bands := map[int]bool{10000: true}
	for _, module := range order {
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

func (c httpResponseCodes) codeMappingRulesBlock() string {
	var b strings.Builder
	b.WriteString("code_mapping_rules:\n")
	for _, module := range c.ModuleOrder {
		bounds := c.Ranges[module]
		fmt.Fprintf(&b, "  %s:\n", module)
		fmt.Fprintf(&b, "    ranges: { min: %d, max: %d }\n", bounds[0], bounds[1])
		items := c.CodesByModule[module]
		if len(items) == 0 {
			b.WriteString("    codes: [ ]\n")
		} else {
			b.WriteString("    codes:\n")
			for _, full := range items {
				fmt.Fprintf(&b, "      - { code: %d, description: %q }\n", c.ErrorCodes[full], c.description(full))
			}
		}
		if reserved := c.Reserved[module]; len(reserved) > 0 {
			values := make([]string, 0, len(reserved))
			for _, code := range reserved {
				values = append(values, fmt.Sprintf("%d", code))
			}
			fmt.Fprintf(&b, "    reserved: [ %s ]\n", strings.Join(values, ", "))
		}
	}
	return b.String()
}

func (c httpResponseCodes) codesBlock() string {
	var b strings.Builder
	b.WriteString("codes:\n")
	keys := make([]string, 0, len(c.ErrorCodes))
	for full := range c.ErrorCodes {
		keys = append(keys, full)
	}
	sort.Strings(keys)
	for _, full := range keys {
		fmt.Fprintf(&b, "  %s: { code: %d, status: %d }\n", full, c.ErrorCodes[full], c.Status[full])
	}
	return b.String()
}

func (c httpResponseCodes) wireMappingsBlock() string {
	byTarget := map[string][]string{}
	for internal, target := range c.InternalTarget {
		byTarget[target] = append(byTarget[target], internal)
	}
	var b strings.Builder
	b.WriteString("wire_mappings:\n")
	targets := make([]string, 0, len(byTarget))
	for target := range byTarget {
		targets = append(targets, target)
	}
	sort.Strings(targets)
	for _, target := range targets {
		values := byTarget[target]
		sort.Strings(values)
		fmt.Fprintf(&b, "  %s:\n", target)
		for _, value := range values {
			fmt.Fprintf(&b, "    - %s\n", value)
		}
	}
	return b.String()
}

// assignHTTPErrorCodes 保留已分配的 code，只给新错误分配模块区间内最小的空闲 code。
func assignHTTPErrorCodes(ranges map[string][2]int, order []string, byModule map[string][]string, current map[string]int, reserved map[string][]int) (map[string]int, error) {
	out := map[string]int{}
	wanted := map[string]bool{}
	for _, list := range byModule {
		for _, full := range list {
			wanted[full] = true
		}
	}
	used := map[string]map[int]bool{}
	for module, codes := range reserved {
		for _, code := range codes {
			if used[module] == nil {
				used[module] = map[int]bool{}
			}
			used[module][code] = true
		}
	}
	for _, full := range sortedErrorCodeKeys(current) {
		code := current[full]
		if !wanted[full] {
			continue
		}
		module := errorCodeModule(full)
		bounds, ok := ranges[module]
		if !ok || code < bounds[0] || code > bounds[1] {
			continue
		}
		out[full] = code
		if used[module] == nil {
			used[module] = map[int]bool{}
		}
		used[module][code] = true
	}
	for _, module := range order {
		bounds := ranges[module]
		if used[module] == nil {
			used[module] = map[int]bool{}
		}
		next := bounds[0] + 1
		for next <= bounds[1] && used[module][next] {
			next++
		}
		for _, full := range byModule[module] {
			if out[full] != 0 {
				continue
			}
			for next <= bounds[1] && used[module][next] {
				next++
			}
			if next > bounds[1] {
				return nil, fmt.Errorf("%s: module %s code range [%d,%d] is too small", full, module, bounds[0], bounds[1])
			}
			out[full] = next
			used[module][next] = true
		}
	}
	return out, nil
}

// retiredCodes 保留已删除错误的 code，避免新错误复用旧码。
func retiredCodes(ranges map[string][2]int, current map[string]int, existing map[string][]int, wireSeen map[string]bool) map[string][]int {
	out := map[string][]int{}
	seen := map[string]map[int]bool{}
	active := map[string]map[int]bool{}
	for full, code := range current {
		if !wireSeen[full] {
			continue
		}
		module := errorCodeModule(full)
		bounds, ok := ranges[module]
		if !ok || code < bounds[0] || code > bounds[1] {
			continue
		}
		if active[module] == nil {
			active[module] = map[int]bool{}
		}
		active[module][code] = true
	}
	add := func(module string, code int) {
		bounds, ok := ranges[module]
		if !ok || code < bounds[0] || code > bounds[1] {
			return
		}
		if active[module][code] {
			return
		}
		if seen[module] == nil {
			seen[module] = map[int]bool{}
		}
		if seen[module][code] {
			return
		}
		seen[module][code] = true
		out[module] = append(out[module], code)
	}
	for module, codes := range existing {
		for _, code := range codes {
			add(module, code)
		}
	}
	for full, code := range current {
		if wireSeen[full] {
			continue
		}
		add(errorCodeModule(full), code)
	}
	for module := range out {
		sort.Ints(out[module])
	}
	return out
}

func sortedErrorCodeKeys(codes map[string]int) []string {
	out := make([]string, 0, len(codes))
	for full := range codes {
		out = append(out, full)
	}
	sort.Strings(out)
	return out
}

func errorCodeModule(full string) string {
	parts := strings.Split(full, ".")
	if len(parts) < 4 {
		return ""
	}
	return parts[2]
}

func (c httpResponseCodes) description(full string) string {
	if text := c.Descriptions[full]; text != "" {
		return text
	}
	return full
}

// registryModuleOrder 按 registry.yaml 的声明顺序返回 modules 键。
func registryModuleOrder(root string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(root, "contracts/platform/registry.yaml"))
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("registry.yaml: top-level mapping required")
	}
	rootNode := doc.Content[0]
	for i := 0; i+1 < len(rootNode.Content); i += 2 {
		if rootNode.Content[i].Value != "modules" {
			continue
		}
		modules := rootNode.Content[i+1]
		if modules.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("registry.yaml: modules must be a mapping")
		}
		out := make([]string, 0, len(modules.Content)/2)
		for j := 0; j+1 < len(modules.Content); j += 2 {
			out = append(out, modules.Content[j].Value)
		}
		return out, nil
	}
	return nil, fmt.Errorf("registry.yaml: modules is required")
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
