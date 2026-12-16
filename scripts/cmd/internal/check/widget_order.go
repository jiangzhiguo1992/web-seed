package check

import (
	"os"
	"strings"

	"go.yaml.in/yaml/v4"
)

// _widgets 的 key 顺序是契约的一部分：生成器按固定顺序读取字段，
// 顺序漂移会让 diff 噪音变大并掩盖真正的语义改动。
var (
	pageWidgetKeyOrder = map[string]int{
		"$description": 0, "renders": 1, "placements": 2, "interactive": 3, "props": 4,
		"triggers": 5, "required_states": 6, "base": 7, "focus": 8,
		"disabled": 9, "loading": 10, "sizes": 11, "responsive": 12,
		"parts": 13, "variants": 14,
	}
	controlWidgetKeyOrder = map[string]int{
		"$description": 0, "renders": 1, "placements": 2, "applies_to": 3, "interactive": 4,
		"base": 5, "focus": 6, "disabled": 7, "required_states": 8,
		"states": 9, "parts": 10, "variants": 11,
	}
	renderWidgetKeyOrder = map[string]int{
		"$description": 0, "renders": 1, "placements": 2, "base": 3,
	}
	mixedWidgetKeyOrder = map[string]int{
		"$description": 0, "renders": 1, "placements": 2, "applies_to": 3, "interactive": 4,
		"props": 5, "triggers": 6, "base": 7, "focus": 8, "disabled": 9,
		"required_states": 10, "loading": 11, "sizes": 12, "responsive": 13,
		"states": 14, "parts": 15, "variants": 16,
	}
	variantKeyOrder = map[string]int{
		"$description": 0, "effect": 1, "axis": 2, "properties": 3, "states": 4,
	}
	partKeyOrder = map[string]int{
		"$description": 0, "selector": 1, "base": 2, "sizes": 3, "states": 4,
	}
)

// checkWidgetKeyOrder 读取 _widgets.yaml 的 YAML 节点并校验 key 顺序。
// 未知 key 由字段矩阵负责，这里只比较已声明字段的相对顺序。
func (c *Checker) checkWidgetKeyOrder(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var root yaml.Node
	if err := yaml.Unmarshal(b, &root); err != nil {
		return
	}
	if len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return
	}
	doc := root.Content[0]
	for i := 0; i+1 < len(doc.Content); i += 2 {
		groupName := doc.Content[i].Value
		if groupName == "id" || groupName == "styles" || groupName == "summary" {
			continue
		}
		group := doc.Content[i+1]
		if group.Kind != yaml.MappingNode {
			continue
		}
		c.checkGroupKeyOrder(groupName, group)
		for j := 0; j+1 < len(group.Content); j += 2 {
			name := group.Content[j].Value
			if strings.HasPrefix(name, "$") {
				continue
			}
			widget := group.Content[j+1]
			if widget.Kind != yaml.MappingNode {
				continue
			}
			where := groupName + "." + name
			c.checkNodeKeyOrder(widgetOrderForNode(widget), widget, where)
			for k := 0; k+1 < len(widget.Content); k += 2 {
				switch widget.Content[k].Value {
				case "variants":
					c.checkVariantKeyOrder(where, widget.Content[k+1])
				case "parts":
					c.checkPartKeyOrder(where, widget.Content[k+1])
				}
			}
		}
	}
}

func (c *Checker) checkGroupKeyOrder(groupName string, group *yaml.Node) {
	seenDescription := false
	for i := 0; i+1 < len(group.Content); i += 2 {
		key := group.Content[i].Value
		if key == "$description" {
			seenDescription = true
			continue
		}
		if !seenDescription {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: group %s: key %q (line %d) must come after $description", groupName, key, group.Content[i].Line)
			return
		}
	}
}

func (c *Checker) checkVariantKeyOrder(where string, variants *yaml.Node) {
	if variants.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(variants.Content); i += 2 {
		name := variants.Content[i].Value
		if strings.HasPrefix(name, "$") {
			continue
		}
		node := variants.Content[i+1]
		if node.Kind != yaml.MappingNode {
			continue
		}
		c.checkNodeKeyOrder(variantKeyOrder, node, where+".variants."+name)
	}
}

func (c *Checker) checkPartKeyOrder(where string, parts *yaml.Node) {
	if parts.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(parts.Content); i += 2 {
		name := parts.Content[i].Value
		if strings.HasPrefix(name, "$") {
			continue
		}
		node := parts.Content[i+1]
		if node.Kind != yaml.MappingNode {
			continue
		}
		c.checkNodeKeyOrder(partKeyOrder, node, where+".parts."+name)
	}
}

func (c *Checker) checkNodeKeyOrder(order map[string]int, node *yaml.Node, where string) {
	lastRank := -1
	lastKey := ""
	lastLine := 0
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		rank, ok := order[key]
		if !ok {
			continue
		}
		line := node.Content[i].Line
		if lastRank >= 0 && rank < lastRank {
			c.rulef("page-widget-registry", "contracts/_meta/_widgets.yaml: %s: key %q (line %d) must come before %q (line %d)", where, key, line, lastKey, lastLine)
		}
		lastRank = rank
		lastKey = key
		lastLine = line
	}
}

func widgetOrderForNode(node *yaml.Node) map[string]int {
	placements := map[string]bool{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != "placements" {
			continue
		}
		list := node.Content[i+1]
		if list.Kind != yaml.SequenceNode {
			break
		}
		for _, item := range list.Content {
			placements[item.Value] = true
		}
	}
	if placements["field_control"] && placements["page"] {
		return mixedWidgetKeyOrder
	}
	if placements["field_control"] {
		return controlWidgetKeyOrder
	}
	if placements["page"] {
		return pageWidgetKeyOrder
	}
	return renderWidgetKeyOrder
}
