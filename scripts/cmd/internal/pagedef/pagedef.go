// Package pagedef 解析并校验 contracts/_meta/_pages.yaml。
//
// 页面类型现在承载槽位级约束：每个槽位声明是否必填、最多放置多少 widget，
// 以及允许的 widget 白名单。checker 与 gen_pages 共用这一份解析结果，
// 避免页面契约、页面生成器和检查器各维护一套槽位定义。
package pagedef

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Issue 是一条页面类型注册表问题；checker 统一按 page-variant 规则上报。
type Issue struct {
	Message string
}

// SlotRule 是某个页面类型对槽位的约束。
type SlotRule struct {
	Name     string
	Required bool
	Max      int
	Accepts  []string
}

// PageType 是一个页面类型及其槽位级组件约束。
type PageType struct {
	Slots            []SlotRule
	RequiredWidgets  []string
	ForbiddenWidgets []string
	MaxWidgets       int
}

// Slot 按名称返回槽位约束。
func (p PageType) Slot(name string) (SlotRule, bool) {
	for _, slot := range p.Slots {
		if slot.Name == name {
			return slot, true
		}
	}
	return SlotRule{}, false
}

// SlotOrder 返回页面类型的槽位顺序；gen_pages 用这个顺序渲染区域。
func (p PageType) SlotOrder() []string {
	out := make([]string, 0, len(p.Slots))
	for _, slot := range p.Slots {
		out = append(out, slot.Name)
	}
	return out
}

// RequiredPageTypes 是页面类型的固定集合；checker 与 gen_pages 都要求它们存在。
var RequiredPageTypes = []string{"list", "detail", "form", "dashboard", "activity", "auth", "empty"}

// MissingPageTypes 返回 _pages.yaml 中缺失的固定页面类型。
func (d *Doc) MissingPageTypes() []string {
	var missing []string
	for _, name := range RequiredPageTypes {
		if _, ok := d.Types[name]; !ok {
			missing = append(missing, name)
		}
	}
	return missing
}

// ExtraPageTypes 返回固定集合之外的页面类型；排序保证输出稳定。
func (d *Doc) ExtraPageTypes() []string {
	var extra []string
	for name := range d.Types {
		if !IsRequiredPageType(name) {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	return extra
}

// IsRequiredPageType 判断页面类型是否属于固定集合。
func IsRequiredPageType(name string) bool {
	for _, required := range RequiredPageTypes {
		if name == required {
			return true
		}
	}
	return false
}

// Doc 是 _pages.yaml 的解析结果。
type Doc struct {
	Types map[string]PageType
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
		return nil, []Issue{{Message: "contracts/_meta/_pages.yaml: document must be a mapping"}}, nil
	}
	doc := &Doc{Types: map[string]PageType{}}
	slots := map[string]bool{}
	var issues []Issue
	add := func(format string, args ...any) {
		issues = append(issues, Issue{Message: fmt.Sprintf(format, args...)})
	}

	if id, _ := raw["id"].(string); id != "meta.pages" {
		add("contracts/_meta/_pages.yaml: id must be meta.pages, got %q", id)
	}
	if summary, _ := raw["summary"].(string); strings.TrimSpace(summary) == "" {
		add("contracts/_meta/_pages.yaml: summary must not be empty")
	}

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
			slots[name] = true
		}
	}

	for name, rawType := range raw {
		if name == "id" || name == "summary" || name == "slots" || strings.HasPrefix(name, "$") {
			continue
		}
		if !nameRe.MatchString(name) {
			add("contracts/_meta/_pages.yaml: page type %q must match %s", name, nameRe.String())
			continue
		}
		node, ok := asMap(rawType)
		if !ok {
			add("contracts/_meta/_pages.yaml: page type %s must be a mapping", name)
			continue
		}
		for key := range node {
			switch key {
			case "description", "slots", "required_widgets", "forbidden_widgets", "max_widgets":
			default:
				add("contracts/_meta/_pages.yaml: page type %s has unknown key %q", name, key)
			}
		}
		desc, _ := node["description"].(string)
		if strings.TrimSpace(desc) == "" {
			add("contracts/_meta/_pages.yaml: page type %s missing description", name)
		}
		rawRules, ok := asList(node["slots"])
		if !ok || len(rawRules) == 0 {
			add("contracts/_meta/_pages.yaml: page type %s slots must not be empty", name)
			continue
		}
		spec := PageType{}
		seen := map[string]bool{}
		for _, rawRule := range rawRules {
			ruleNode, ok := asMap(rawRule)
			if !ok {
				add("contracts/_meta/_pages.yaml: page type %s slot rule must be a mapping", name)
				continue
			}
			for key := range ruleNode {
				switch key {
				case "name", "required", "max", "accepts":
				default:
					add("contracts/_meta/_pages.yaml: page type %s slot rule has unknown key %q", name, key)
				}
			}
			slotName, _ := ruleNode["name"].(string)
			if slotName == "" {
				add("contracts/_meta/_pages.yaml: page type %s slot rule name is required", name)
				continue
			}
			if !slots[slotName] {
				add("contracts/_meta/_pages.yaml: page type %s references unknown slot %q", name, slotName)
				continue
			}
			if seen[slotName] {
				add("contracts/_meta/_pages.yaml: page type %s duplicates slot %s", name, slotName)
			}
			seen[slotName] = true
			required, ok := boolValue(ruleNode["required"])
			if !ok {
				add("contracts/_meta/_pages.yaml: page type %s slot %s required must be a boolean", name, slotName)
			}
			max, ok := toInt(ruleNode["max"])
			if !ok || max < 1 {
				add("contracts/_meta/_pages.yaml: page type %s slot %s max must be >= 1", name, slotName)
			}
			accepts, ok := stringList(ruleNode["accepts"])
			if !ok || len(accepts) == 0 {
				add("contracts/_meta/_pages.yaml: page type %s slot %s accepts must not be empty", name, slotName)
			}
			accepted := map[string]bool{}
			for _, widget := range accepts {
				if accepted[widget] {
					add("contracts/_meta/_pages.yaml: page type %s slot %s duplicates accepted widget %s", name, slotName, widget)
				}
				accepted[widget] = true
			}
			spec.Slots = append(spec.Slots, SlotRule{Name: slotName, Required: required, Max: max, Accepts: accepts})
		}
		requiredWidgets, ok := stringList(node["required_widgets"])
		if !ok {
			add("contracts/_meta/_pages.yaml: page type %s required_widgets must be a string list", name)
		}
		forbiddenWidgets, ok := stringList(node["forbidden_widgets"])
		if !ok {
			add("contracts/_meta/_pages.yaml: page type %s forbidden_widgets must be a string list", name)
		}
		maxWidgets, ok := toInt(node["max_widgets"])
		if !ok || maxWidgets < 1 {
			add("contracts/_meta/_pages.yaml: page type %s max_widgets must be >= 1", name)
		}
		if maxWidgets > 0 && maxWidgets < len(requiredWidgets) {
			add("contracts/_meta/_pages.yaml: page type %s max_widgets must be >= required_widgets", name)
		}
		requiredSlots := 0
		for _, slot := range spec.Slots {
			if slot.Required {
				requiredSlots++
			}
		}
		if maxWidgets > 0 && maxWidgets < requiredSlots {
			add("contracts/_meta/_pages.yaml: page type %s max_widgets must be >= required slots", name)
		}
		required := map[string]bool{}
		for _, widget := range requiredWidgets {
			if required[widget] {
				add("contracts/_meta/_pages.yaml: page type %s duplicates required widget %s", name, widget)
			}
			required[widget] = true
		}
		forbidden := map[string]bool{}
		for _, widget := range forbiddenWidgets {
			if forbidden[widget] {
				add("contracts/_meta/_pages.yaml: page type %s duplicates forbidden widget %s", name, widget)
			}
			forbidden[widget] = true
			if required[widget] {
				add("contracts/_meta/_pages.yaml: page type %s widget %s cannot be required and forbidden", name, widget)
			}
		}
		spec.RequiredWidgets = requiredWidgets
		spec.ForbiddenWidgets = forbiddenWidgets
		spec.MaxWidgets = maxWidgets
		if widget, ok := spec.UnacceptedRequiredWidget(); ok {
			add("contracts/_meta/_pages.yaml: page type %s required widget %s is not accepted by any slot", name, widget)
		}
		doc.Types[name] = spec
	}
	if len(doc.Types) == 0 {
		add("contracts/_meta/_pages.yaml: page types must not be empty")
	}
	return doc, issues, nil
}

// UnacceptedRequiredWidget 返回第一个没有被任何槽位接受的 required widget。
func (p PageType) UnacceptedRequiredWidget() (string, bool) {
	for _, widget := range p.RequiredWidgets {
		accepted := false
		for _, slot := range p.Slots {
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
