package graph

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/stepclosure"
)

// loadStepClosure 读取 rules/errors 闭包所需的契约文件。
// 局部夹具可能只声明部分 _meta，此时返回 nil，跳过 step 派生字段。
func loadStepClosure(root string, serviceTarget scanTarget) (*stepclosure.Model, error) {
	sources := stepclosure.Sources{
		Services: glob(root, filepath.Join(serviceTarget.dir, serviceTarget.glob)),
	}
	for typ, dst := range map[string]*[]string{
		"data.queries":   &sources.Queries,
		"data.entities":  &sources.Entities,
		"cap.lifecycles": &sources.Lifecycles,
		"data.tables":    &sources.Tables,
	} {
		target, err := resolveTarget(root, typ)
		if err != nil {
			return nil, nil
		}
		*dst = glob(root, filepath.Join(target.dir, target.glob))
	}
	// 队列、cron 与外部协议可有各自独立的同步错误；最小夹具未提供这些
	// 契约类型时按空集合处理，生产仓库仍会全部加载。
	if target, err := resolveSingletonTarget(root, "cap.queues"); err == nil {
		sources.Queues = glob(root, filepath.Join(target.dir, target.glob))
	}
	if target, err := resolveSingletonTarget(root, "cap.crons"); err == nil {
		sources.Crons = glob(root, filepath.Join(target.dir, target.glob))
	}
	if target, err := resolveTarget(root, "cap.protocols.external"); err == nil {
		sources.ExternalProtocols = glob(root, filepath.Join(target.dir, target.glob))
	}
	return stepclosure.Load(sources)
}

// syncStepObjectList 重写 services[].steps[] 下的 rules/errors 列表。
// 保留其余字段的缩进与顺序；空列表写成 field: [ ]。
func syncStepObjectList(path, serviceID, stepID, field string, items []string) (bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	serviceStart, serviceEnd := -1, -1
	for i, line := range lines {
		if strings.HasPrefix(line, "  - id: ") && strings.TrimSpace(strings.TrimPrefix(line, "  - id: ")) == serviceID {
			serviceStart = i
			break
		}
	}
	if serviceStart < 0 {
		return false, fmt.Errorf("%s: service %s not found", path, serviceID)
	}
	for i := serviceStart + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "  - id: ") || (strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ")) {
			serviceEnd = i
			break
		}
	}
	if serviceEnd < 0 {
		serviceEnd = len(lines)
	}
	stepStart, stepEnd := -1, -1
	for i := serviceStart + 1; i < serviceEnd; i++ {
		if strings.HasPrefix(lines[i], "      - id: ") && strings.TrimSpace(strings.TrimPrefix(lines[i], "      - id: ")) == stepID {
			stepStart = i
			break
		}
	}
	if stepStart < 0 {
		return false, fmt.Errorf("%s: service %s step %s not found", path, serviceID, stepID)
	}
	for i := stepStart + 1; i < serviceEnd; i++ {
		indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " "))
		if strings.HasPrefix(lines[i], "      - id: ") || (strings.TrimSpace(lines[i]) != "" && indent <= 4) {
			stepEnd = i
			break
		}
	}
	if stepEnd < 0 {
		stepEnd = serviceEnd
	}
	rendered := []string{"        " + field + ":"}
	if len(items) == 0 {
		rendered = []string{"        " + field + ": [ ]"}
	} else {
		for _, item := range items {
			rendered = append(rendered, "          - "+item)
		}
	}
	fieldLine := -1
	for i := stepStart + 1; i < stepEnd; i++ {
		if strings.HasPrefix(lines[i], "        "+field+":") {
			fieldLine = i
			break
		}
	}
	if fieldLine >= 0 {
		end := fieldLine + 1
		for end < stepEnd {
			if strings.TrimSpace(lines[end]) == "" {
				end++
				continue
			}
			indent := len(lines[end]) - len(strings.TrimLeft(lines[end], " "))
			if indent <= 8 {
				break
			}
			end++
		}
		lines = append(lines[:fieldLine], lines[end:]...)
		stepEnd -= end - fieldLine
	}
	insert := stepEnd
	anchors := []string{"goto:"}
	if field == "errors" {
		anchors = []string{"query:", "service:", "queue:", "cron:", "protocol:", "when:", "validations:", "lifecycles:", "permissions:", "rules:", "goto:"}
	}
	for i := stepStart + 1; i < stepEnd; i++ {
		for _, anchor := range anchors {
			if strings.HasPrefix(lines[i], "        "+anchor) {
				insert = i
				break
			}
		}
		if insert != stepEnd {
			break
		}
	}
	lines = append(lines[:insert], append(rendered, lines[insert:]...)...)
	out := strings.Join(lines, "\n") + "\n"
	if out == string(b) {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(out), 0o644)
}

// renderRules 把规则项渲染成 flow mapping。
func renderRules(items []stepclosure.RuleRef) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, renderRef("{ rule: "+item.Rule, "source", item.Sources))
	}
	return out
}

// renderErrors 把错误项渲染成 flow mapping。
func renderErrors(items []stepclosure.ErrorRef) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, renderRef("{ error: "+item.Error, "sources", item.Sources))
	}
	return out
}

// renderRef 输出来源列表。
func renderRef(head, key string, sources []string) string {
	sources = sortSources(sources)
	if len(sources) == 0 {
		return head + " }"
	}
	return head + ", " + key + ": [ " + strings.Join(sources, ", ") + " ] }"
}

// ruleLines 把契约里的 rules 渲染成与生成器一致的文本。
func ruleLines(raw any) []string {
	out := []string{}
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		rule, _ := m["rule"].(string)
		if rule != "" {
			out = append(out, renderRef("{ rule: "+rule, "source", sourceList(m["source"])))
		}
	}
	return out
}

// errorLines 把契约里的 errors 渲染成与生成器一致的文本。
func errorLines(raw any) []string {
	out := []string{}
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		code, _ := m["error"].(string)
		if code != "" {
			out = append(out, renderRef("{ error: "+code, "sources", sourceList(m["sources"])))
		}
	}
	return out
}

// sourceList 读取字符串或字符串列表；兼容迁移前的单值 source。
func sourceList(raw any) []string {
	switch value := raw.(type) {
	case string:
		if value == "" {
			return nil
		}
		return []string{value}
	case []any:
		var out []string
		for _, item := range value {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func hasSelfSource(sources []string) bool {
	if len(sources) == 0 {
		return true
	}
	for _, source := range sources {
		if source == "" || source == "self" {
			return true
		}
	}
	return false
}

// sortSources 把 self 放在最前，其余按字典序，保证写回稳定。
func sortSources(sources []string) []string {
	out := append([]string(nil), sources...)
	sort.Slice(out, func(i, j int) bool {
		if out[i] == "self" {
			return out[j] != "self"
		}
		if out[j] == "self" {
			return false
		}
		return out[i] < out[j]
	})
	return out
}
