// Package pagedef 解析并校验 contracts/_meta/_pages.yaml。
//
// 页面注册表拆成两个正交轴：
//   - presentations：页面怎么挂载（route/dialog/drawer）与容器 recipe；
//   - layouts：页面怎么排版（槽位、槽位级 widget 白名单、必填/禁用/数量上限）。
//
// checker、gen_pages 与 contract-new 共用这一份解析结果，避免各维护一套定义。
package pagedef

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Issue 是一条页面注册表问题；checker 统一按 page-presentation/page-layout 规则上报。
type Issue struct {
	Rule    string
	Message string
}

// SlotRule 是某个版式对槽位的约束。
type SlotRule struct {
	Name     string
	Required bool
	Max      int
	Accepts  []string
}

// Layout 是一个版式及其槽位级组件约束。
type Layout struct {
	Slots            []SlotRule
	RequiredWidgets  []string
	ForbiddenWidgets []string
	MaxWidgets       int
}

// Slot 按名称返回槽位约束。
func (l Layout) Slot(name string) (SlotRule, bool) {
	for _, slot := range l.Slots {
		if slot.Name == name {
			return slot, true
		}
	}
	return SlotRule{}, false
}

// SlotOrder 返回版式的槽位顺序；gen_pages 用这个顺序渲染区域。
func (l Layout) SlotOrder() []string {
	out := make([]string, 0, len(l.Slots))
	for _, slot := range l.Slots {
		out = append(out, slot.Name)
	}
	return out
}

// UnacceptedRequiredWidget 返回第一个没有被任何槽位接受的 required widget。
func (l Layout) UnacceptedRequiredWidget() (string, bool) {
	for _, widget := range l.RequiredWidgets {
		accepted := false
		for _, slot := range l.Slots {
			for _, candidate := range slot.Accepts {
				if candidate == widget {
					accepted = true
					break
				}
			}
			if accepted {
				break
			}
		}
		if !accepted {
			return widget, true
		}
	}
	return "", false
}

// Presentation 是页面的挂载形态。
type Presentation struct {
	Container string
	Route     string // required | forbidden
}

// RequiresRoute 判断该展示形态是否必须绑定路由。
func (p Presentation) RequiresRoute() bool { return p.Route == "required" }

// ForbidsRoute 判断该展示形态是否禁止路由。
func (p Presentation) ForbidsRoute() bool { return p.Route == "forbidden" }

// Doc 是 _pages.yaml 的解析结果。
type Doc struct {
	Slots         map[string]bool
	Presentations map[string]Presentation
	Layouts       map[string]Layout
}

// Load 读取并校验 _pages.yaml；结构问题以 Issue 返回，文件读取/语法错误以 error 返回。
func Load(root string) (*Doc, []Issue, error) {
	path := filepath.Join(root, "contracts/_meta/_pages.yaml")
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var raw map[string]any
	if err := yaml.Unmarshal(rawBytes, &raw); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if raw == nil {
		return nil, []Issue{{Rule: "page-presentation", Message: "contracts/_meta/_pages.yaml: document must be a mapping"}}, nil
	}
	doc := &Doc{
		Slots:         map[string]bool{},
		Presentations: map[string]Presentation{},
		Layouts:       map[string]Layout{},
	}
	var issues []Issue
	rule := "page-presentation"
	add := func(format string, args ...any) {
		issues = append(issues, Issue{Rule: rule, Message: fmt.Sprintf(format, args...)})
	}

	if id, _ := raw["id"].(string); id != "meta.pages" {
		add("contracts/_meta/_pages.yaml: id must be meta.pages, got %q", id)
	}
	if summary, _ := raw["summary"].(string); strings.TrimSpace(summary) == "" {
		add("contracts/_meta/_pages.yaml: summary must not be empty")
	}

	rule = "page-layout"
	rawSlots, ok := asMap(raw["slots"])
	if !ok || len(rawSlots) == 0 {
		add("contracts/_meta/_pages.yaml: slots must not be empty")
	} else {
		for name, rawSlot := range rawSlots {
			if !nameRe.MatchString(name) {
				add("contracts/_meta/_pages.yaml: slot %q must match %s", name, nameRe.String())
			}
			node, ok := asMap(rawSlot)
			if !ok {
				add("contracts/_meta/_pages.yaml: slot %s must be a mapping", name)
				continue
			}
			for key := range node {
				if key != "description" {
					add("contracts/_meta/_pages.yaml: slot %s has unknown key %q", name, key)
				}
			}
			desc, _ := node["description"].(string)
			if strings.TrimSpace(desc) == "" {
				add("contracts/_meta/_pages.yaml: slot %s missing description", name)
			}
			doc.Slots[name] = true
		}
	}

	rule = "page-presentation"
	rawPresentations, ok := asMap(raw["presentations"])
	if !ok || len(rawPresentations) == 0 {
		add("contracts/_meta/_pages.yaml: presentations must not be empty")
	} else {
		for name, rawPresentation := range rawPresentations {
			if !nameRe.MatchString(name) {
				add("contracts/_meta/_pages.yaml: presentation %q must match %s", name, nameRe.String())
				continue
			}
			node, ok := asMap(rawPresentation)
			if !ok {
				add("contracts/_meta/_pages.yaml: presentation %s must be a mapping", name)
				continue
			}
			for key := range node {
				switch key {
				case "description", "container", "route":
				default:
					add("contracts/_meta/_pages.yaml: presentation %s has unknown key %q", name, key)
				}
			}
			desc, _ := node["description"].(string)
			if strings.TrimSpace(desc) == "" {
				add("contracts/_meta/_pages.yaml: presentation %s missing description", name)
			}
			container, _ := node["container"].(string)
			if !nameRe.MatchString(container) {
				add("contracts/_meta/_pages.yaml: presentation %s container %q must match %s", name, container, nameRe.String())
			}
			route, _ := node["route"].(string)
			if route != "required" && route != "forbidden" {
				add("contracts/_meta/_pages.yaml: presentation %s route %q must be required or forbidden", name, route)
			}
			doc.Presentations[name] = Presentation{Container: container, Route: route}
		}
	}

	rule = "page-layout"
	rawLayouts, ok := asMap(raw["layouts"])
	if !ok || len(rawLayouts) == 0 {
		add("contracts/_meta/_pages.yaml: layouts must not be empty")
	} else {
		for name, rawLayout := range rawLayouts {
			if !nameRe.MatchString(name) {
				add("contracts/_meta/_pages.yaml: layout %q must match %s", name, nameRe.String())
				continue
			}
			layout, layoutIssues := parseLayout(name, rawLayout, doc.Slots)
			issues = append(issues, layoutIssues...)
			doc.Layouts[name] = layout
		}
	}

	for name := range raw {
		switch name {
		case "id", "summary", "slots", "presentations", "layouts":
			continue
		default:
			if strings.HasPrefix(name, "$") {
				continue
			}
			add("contracts/_meta/_pages.yaml: unknown top-level key %q", name)
		}
	}
	return doc, issues, nil
}

func parseLayout(name string, raw any, slots map[string]bool) (Layout, []Issue) {
	var issues []Issue
	rule := "page-layout"
	add := func(format string, args ...any) {
		issues = append(issues, Issue{Rule: rule, Message: fmt.Sprintf(format, args...)})
	}
	node, ok := asMap(raw)
	if !ok {
		add("contracts/_meta/_pages.yaml: layout %s must be a mapping", name)
		return Layout{}, issues
	}
	for key := range node {
		switch key {
		case "description", "slots", "required_widgets", "forbidden_widgets", "max_widgets":
		default:
			add("contracts/_meta/_pages.yaml: layout %s has unknown key %q", name, key)
		}
	}
	desc, _ := node["description"].(string)
	if strings.TrimSpace(desc) == "" {
		add("contracts/_meta/_pages.yaml: layout %s missing description", name)
	}
	rawRules, ok := asList(node["slots"])
	if !ok || len(rawRules) == 0 {
		add("contracts/_meta/_pages.yaml: layout %s slots must not be empty", name)
		return Layout{}, issues
	}
	layout := Layout{}
	seen := map[string]bool{}
	for _, rawRule := range rawRules {
		ruleNode, ok := asMap(rawRule)
		if !ok {
			add("contracts/_meta/_pages.yaml: layout %s slot rule must be a mapping", name)
			continue
		}
		for key := range ruleNode {
			switch key {
			case "name", "required", "max", "accepts":
			default:
				add("contracts/_meta/_pages.yaml: layout %s slot rule has unknown key %q", name, key)
			}
		}
		slotName, _ := ruleNode["name"].(string)
		if slotName == "" {
			add("contracts/_meta/_pages.yaml: layout %s slot rule name is required", name)
			continue
		}
		if !slots[slotName] {
			add("contracts/_meta/_pages.yaml: layout %s references unknown slot %q", name, slotName)
			continue
		}
		if seen[slotName] {
			add("contracts/_meta/_pages.yaml: layout %s duplicates slot %s", name, slotName)
		}
		seen[slotName] = true
		required, ok := boolValue(ruleNode["required"])
		if !ok {
			add("contracts/_meta/_pages.yaml: layout %s slot %s required must be a boolean", name, slotName)
		}
		max, ok := toInt(ruleNode["max"])
		if !ok || max < 1 {
			add("contracts/_meta/_pages.yaml: layout %s slot %s max must be >= 1", name, slotName)
		}
		accepts, ok := stringList(ruleNode["accepts"])
		if !ok || len(accepts) == 0 {
			add("contracts/_meta/_pages.yaml: layout %s slot %s accepts must not be empty", name, slotName)
		}
		accepted := map[string]bool{}
		for _, widget := range accepts {
			if accepted[widget] {
				add("contracts/_meta/_pages.yaml: layout %s slot %s duplicates accepted widget %s", name, slotName, widget)
			}
			accepted[widget] = true
		}
		layout.Slots = append(layout.Slots, SlotRule{Name: slotName, Required: required, Max: max, Accepts: accepts})
	}
	requiredWidgets, ok := stringList(node["required_widgets"])
	if !ok {
		add("contracts/_meta/_pages.yaml: layout %s required_widgets must be a string list", name)
	}
	forbiddenWidgets, ok := stringList(node["forbidden_widgets"])
	if !ok {
		add("contracts/_meta/_pages.yaml: layout %s forbidden_widgets must be a string list", name)
	}
	maxWidgets, ok := toInt(node["max_widgets"])
	if !ok || maxWidgets < 1 {
		add("contracts/_meta/_pages.yaml: layout %s max_widgets must be >= 1", name)
	}
	if maxWidgets > 0 && maxWidgets < len(requiredWidgets) {
		add("contracts/_meta/_pages.yaml: layout %s max_widgets must be >= required_widgets", name)
	}
	requiredSlots := 0
	for _, slot := range layout.Slots {
		if slot.Required {
			requiredSlots++
		}
	}
	if maxWidgets > 0 && maxWidgets < requiredSlots {
		add("contracts/_meta/_pages.yaml: layout %s max_widgets must be >= required slots", name)
	}
	required := map[string]bool{}
	for _, widget := range requiredWidgets {
		if required[widget] {
			add("contracts/_meta/_pages.yaml: layout %s duplicates required widget %s", name, widget)
		}
		required[widget] = true
	}
	forbidden := map[string]bool{}
	for _, widget := range forbiddenWidgets {
		if forbidden[widget] {
			add("contracts/_meta/_pages.yaml: layout %s duplicates forbidden widget %s", name, widget)
		}
		forbidden[widget] = true
		if required[widget] {
			add("contracts/_meta/_pages.yaml: layout %s widget %s cannot be required and forbidden", name, widget)
		}
	}
	layout.RequiredWidgets = requiredWidgets
	layout.ForbiddenWidgets = forbiddenWidgets
	layout.MaxWidgets = maxWidgets
	if widget, ok := layout.UnacceptedRequiredWidget(); ok {
		add("contracts/_meta/_pages.yaml: layout %s required widget %s is not accepted by any slot", name, widget)
	}
	return layout, issues
}

func asMap(value any) (map[string]any, bool) {
	node, ok := value.(map[string]any)
	return node, ok
}

func asList(value any) ([]any, bool) {
	node, ok := value.([]any)
	return node, ok
}

func stringList(value any) ([]string, bool) {
	raw, ok := asList(value)
	if !ok {
		if value == nil {
			return nil, true
		}
		return nil, false
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		text, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

func boolValue(value any) (bool, bool) {
	if value == nil {
		return false, true
	}
	result, ok := value.(bool)
	return result, ok
}

func toInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case uint64:
		return int(v), true
	}
	return 0, false
}
