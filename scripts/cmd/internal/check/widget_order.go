package check

import (
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// _widgets 的 key 顺序是契约的一部分：生成器按固定顺序读取字段，
// 顺序漂移会让 diff 噪音变大并掩盖真正的语义改动。
var (
	pageWidgetKeyOrder = map[string]int{
		"$description": 0, "placements": 1, "interactive": 2, "props": 3,
		"triggers": 4, "required_states": 5, "base": 6, "focus": 7,
		"disabled": 8, "loading": 9, "sizes": 10, "responsive": 11,
		"parts": 12, "variants": 13,
	}
	controlWidgetKeyOrder = map[string]int{
		"$description": 0, "placements": 1, "applies_to": 2, "interactive": 3,
		"base": 4, "focus": 5, "disabled": 6, "required_states": 7,
		"states": 8, "parts": 9, "variants": 10,
	}
	renderWidgetKeyOrder = map[string]int{
		"$description": 0, "placements": 1, "base": 2,
	}
	mixedWidgetKeyOrder = map[string]int{
		"$description": 0, "placements": 1, "applies_to": 2, "interactive": 3,
		"props": 4, "triggers": 5, "base": 6, "focus": 7, "disabled": 8,
		"required_states": 9, "loading": 10, "sizes": 11, "responsive": 12,
		"states": 13, "parts": 14, "variants": 15,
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
