package graph

import (
	"fmt"
	"os"
	"path/filepath"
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
		"cap.events":     &sources.Events,
	} {
		target, err := resolveTarget(root, typ)
		if err != nil {
			return nil, nil
		}
		*dst = glob(root, filepath.Join(target.dir, target.glob))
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
		anchors = []string{"lifecycles:", "validations:", "query:", "service:", "events:", "when:", "rules:", "goto:"}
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

// renderRules 把规则项渲染成 flow mapping，保持 rule/source 顺序。
func renderRules(items []stepclosure.RuleRef) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, fmt.Sprintf("{ rule: %s, source: %s }", item.Rule, sourceValue(item.Source)))
	}
	return out
}

// renderErrors 把错误项渲染成 flow mapping。
func renderErrors(items []stepclosure.ErrorRef) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, fmt.Sprintf("{ error: %s, source: %s }", item.Error, sourceValue(item.Source)))
	}
	return out
}

// ruleLines 把契约里的 rules 渲染成与生成器一致的文本。
func ruleLines(raw any) []string {
	out := []string{}
	for _, item := range asList(raw) {
		m, _ := asMap(item)
		rule, _ := m["rule"].(string)
		source, _ := m["source"].(string)
		if rule != "" {
			out = append(out, fmt.Sprintf("{ rule: %s, source: %s }", rule, sourceValue(source)))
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
		source, _ := m["source"].(string)
		if code != "" {
			out = append(out, fmt.Sprintf("{ error: %s, source: %s }", code, sourceValue(source)))
		}
	}
	return out
}

func sourceValue(source string) string {
	if source == "" {
		return `""`
	}
	return source
}
