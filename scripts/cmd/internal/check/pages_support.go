package check

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// loadPageIndex 解析全部页面为索引；幂等，供 flows/scenario/routes 复用。
func (c *Checker) loadPageIndex() map[string]*pageInfo {
	if c.pages != nil {
		return c.pages
	}
	c.pages = map[string]*pageInfo{}
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		return c.pages
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		id, _ := doc["id"].(string)
		if id == "" {
			continue
		}
		c.pages[id] = buildPageInfo(id, doc)
	}
	return c.pages
}

// routeEntry 是 feature.routes 中一个 client 下的一条路由。
type routeEntry struct {
	Client string
	Item   map[string]any
}

// rootMapEntries 返回 root_map 字段展开在文档顶层的键值；值按字段的 list 类型校验。
func rootMapEntries(doc map[string]any, fields []Field) map[string][]any {
	known := map[string]bool{}
	for _, f := range fields {
		if !f.RootMap {
			known[f.Name] = true
		}
	}
	out := map[string][]any{}
	for key, raw := range doc {
		if known[key] {
			continue
		}
		out[key] = asList(raw)
	}
	return out
}

// pageActionOperationIDs 返回动作引用的 flow operation 去重列表。
func (c *Checker) pageActionOperationIDs(pi *pageInfo, action pageActionInfo) []string {
	seen := map[string]bool{}
	var out []string
	for _, step := range action.Steps {
		if step.Kind != "operations" {
			continue
		}
		operation := step.Operation
		if operation != "" && !seen[operation] {
			seen[operation] = true
			out = append(out, operation)
		}
	}
	sort.Strings(out)
	return out
}

// pageActionProtocols 返回动作全部 operation 的 HTTP protocol 集合。
func (c *Checker) pageActionProtocols(pi *pageInfo, action pageActionInfo) map[string]bool {
	out := map[string]bool{}
	for _, operation := range c.pageActionOperationIDs(pi, action) {
		op := c.pageFlowOps[operation]
		for _, protocol := range op.Protocols {
			out[protocol] = true
		}
	}
	return out
}

// pageActionServiceClosure 返回动作全部 operation 的 service 闭包。
func (c *Checker) pageActionServiceClosure(pi *pageInfo, action pageActionInfo) map[string]bool {
	out := map[string]bool{}
	for operation := range c.pageActionProtocols(pi, action) {
		for service := range c.serviceClosure(map[string]bool{operation: true}) {
			out[service] = true
		}
	}
	return out
}

// pageActionErrorCodes 返回动作步骤声明或 operation 闭包内的错误码集合。
func (c *Checker) pageActionErrorCodes(pi *pageInfo, action pageActionInfo) map[string]bool {
	out := map[string]bool{}
	for _, step := range action.Steps {
		for _, entry := range step.Errors {
			out[entry.Code] = true
		}
	}
	for _, operation := range c.pageActionOperationIDs(pi, action) {
		for code := range c.pageFlowOps[operation].Errors {
			out[code] = true
		}
	}
	return out
}

// actionHasOperation 判断动作是否包含指定 flow operation。
func (c *Checker) actionHasOperation(pi *pageInfo, action pageActionInfo, operation string) bool {
	for _, id := range c.pageActionOperationIDs(pi, action) {
		if id == operation {
			return true
		}
	}
	return false
}

// pageSourceFieldSensitivity 返回 source 字段名 → 敏感级别；未覆盖字段不出现在 map 中。
func (c *Checker) pageSourceFieldSensitivity(key string, pi *pageInfo) map[string]string {
	out := map[string]string{}
	source, ok := pi.Sources[key]
	if !ok {
		return out
	}
	for _, binding := range source.Actions {
		_, actionName, ok := splitPageAction(binding.Action)
		if !ok {
			continue
		}
		action, ok := pi.Actions[actionName]
		if !ok {
			continue
		}
		switch binding.From {
		case "returns":
			if ret := actionReturnByID(action, binding.Field); ret != nil {
				fields := map[string]string{}
				c.collectTypeFields(ret.Type, fields, map[string]bool{})
				for name, sensitivity := range fields {
					if existing, ok := out[name]; !ok || existing == "" {
						out[name] = sensitivity
					}
				}
			}
		case "params":
			for _, param := range action.Params {
				if binding.Field == "" || binding.Field == param.ID {
					out[param.ID] = ""
				}
			}
		}
	}
	return out
}

// pageSourceFieldTypes 返回 source 字段名 → 字段声明的值类型。
func (c *Checker) pageSourceFieldTypes(key string, pi *pageInfo) map[string]string {
	out := map[string]string{}
	source, ok := pi.Sources[key]
	if !ok {
		return out
	}
	for _, binding := range source.Actions {
		_, actionName, ok := splitPageAction(binding.Action)
		if !ok {
			continue
		}
		action, ok := pi.Actions[actionName]
		if !ok {
			continue
		}
		switch binding.From {
		case "returns":
			if ret := actionReturnByID(action, binding.Field); ret != nil {
				fields := map[string]string{}
				c.collectTypeFieldTypes(ret.Type, fields, map[string]bool{})
				for name, typ := range fields {
					if existing, ok := out[name]; !ok || existing == "" {
						out[name] = typ
					}
				}
			}
		case "params":
			for _, param := range action.Params {
				if binding.Field == "" || binding.Field == param.ID {
					out[param.ID] = param.Type
				}
			}
		}
	}
	return out
}

// pageSourceFieldNullable 返回 source 字段名 → 是否可空；无法静态解析的字段不出现。
func (c *Checker) pageSourceFieldNullable(key string, pi *pageInfo) map[string]bool {
	out := map[string]bool{}
	source, ok := pi.Sources[key]
	if !ok {
		return out
	}
	for _, binding := range source.Actions {
		_, actionName, ok := splitPageAction(binding.Action)
		if !ok {
			continue
		}
		action, ok := pi.Actions[actionName]
		if !ok {
			continue
		}
		switch binding.From {
		case "returns":
			if ret := actionReturnByID(action, binding.Field); ret != nil {
				for name := range c.pageSourceFieldTypes(key, pi) {
					if nullable, known := c.resolveTypeFieldNullable(ret.Type, name); known {
						out[name] = nullable
					}
				}
			}
		case "params":
			for _, param := range action.Params {
				if binding.Field == "" || binding.Field == param.ID {
					out[param.ID] = param.Nullable
				}
			}
		}
	}
	return out
}

// splitPageStepOutput 拆 feature.pages.<page>.actions.<action>.steps.<step>.output.<name>[.<path>]。
func splitPageStepOutput(value string) (pageID, action, step, out, path string, ok bool) {
	const marker = ".output."
	idx := strings.Index(value, marker)
	if idx < 0 {
		return "", "", "", "", "", false
	}
	pageID, action, step, ok = contractid.SplitPageActionStepID(value[:idx])
	if !ok {
		return "", "", "", "", "", false
	}
	rest := value[idx+len(marker):]
	if rest == "" {
		return "", "", "", "", "", false
	}
	if dot := strings.IndexAny(rest, ".["); dot >= 0 {
		out, path = rest[:dot], rest[dot:]
		if dot < len(rest) && rest[dot] == '.' {
			path = rest[dot+1:]
		}
		return pageID, action, step, out, path, true
	}
	return pageID, action, step, rest, "", true
}

// pageStepOutputByRef 在指定页面动作中解析 step 输出；只允许当前动作的前序 step。
func pageStepOutputByRef(pi *pageInfo, actionName string, value string, steps []pageStepInfo, from int) (pageStepOutput, string, bool) {
	pageID, action, stepID, outID, path, ok := splitPageStepOutput(value)
	if !ok || pageID != pi.ID {
		return pageStepOutput{}, "", false
	}
	search := steps
	sameAction := action == actionName
	if !sameAction {
		act, ok := pi.Actions[action]
		if !ok {
			return pageStepOutput{}, "", false
		}
		search = act.Steps
	}
	for i, step := range search {
		if step.ID != stepID || (sameAction && i >= from) {
			continue
		}
		for _, out := range step.Output {
			if out.ID == outID {
				return out, path, true
			}
		}
	}
	return pageStepOutput{}, "", false
}

// splitPageInfoParam 解析 feature.pages.<page>.info.params.<signature>.<name>。
func splitPageInfoParam(value string) (pageID, signature, name string, ok bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 7 || parts[0] != "feature" || parts[1] != "pages" || parts[3] != "info" || parts[4] != "params" {
		return "", "", "", false
	}
	return parts[0] + "." + parts[1] + "." + parts[2], parts[5], parts[6], true
}
