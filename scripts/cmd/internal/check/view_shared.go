package check

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// viewMaxWidgetDepth 是 page_widget 树允许的最大嵌套层级（契约校验内部约束）。
const viewMaxWidgetDepth = 100

var pageMechanicalCopy = regexp.MustCompile(`^(字段|字段展示|显示|展示)[：:]`)

// viewPhysicalTriggerEvents 是 view.pages/iframes/popups 认可的物理交互词汇；
// _widgets 的 trigger 只能从这些值中声明，submit 等业务语义不属于这里。
var viewPhysicalTriggerEvents = map[string]bool{
	"click":        true,
	"double_click": true,
	"long_press":   true,
	"drag":         true,
	"scroll":       true,
	"row_click":    true,
}

// viewRoutesDoc 读取 view.routes 实例；路径来自 _meta targets，夹具缺 meta 时回退到规范路径。
func (c *Checker) viewRoutesDoc() (map[string]any, string, error) {
	rel := filepath.Join("contracts/view", "routes.yaml")
	if schema, err := c.loadSchemaByType("view.routes"); err == nil {
		rel = filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	}
	doc, err := c.loadYAML(filepath.Join(c.root, rel))
	return doc, rel, err
}

// boolValue 读取布尔值；非布尔按 false。
func boolValue(raw any) bool {
	value, _ := raw.(bool)
	return value
}

func (c *Checker) pageTypeCompatible(pageType, serviceType string) bool {
	pbase, pbits, pok := c.pageTypeShape(pageType)
	sbase, sbits, sok := c.pageTypeShape(serviceType)
	if pbase == sbase {
		if pbase == "_types.basics.integer" && pok && sok {
			return pbits == sbits
		}
		return true
	}
	if pbase == "_types.basics.string" && strings.HasPrefix(sbase, "data.enums.") {
		return true
	}
	if strings.HasPrefix(pbase, "data.enums.") && sbase == "_types.basics.string" {
		return true
	}
	return false
}

// pageTypeShape 返回页面/服务类型的族名与 integer 位宽；非 integer 时 hasBits=false。
func (c *Checker) pageTypeShape(t string) (base string, bits int, hasBits bool) {
	base = c.pageBaseType(t)
	if base == "_types.basics.integer" {
		if b, ok := c.typeIntegerBits(t); ok {
			return base, b, true
		}
	}
	return base, 0, false
}

func (c *Checker) pageBaseType(t string) string {
	if class, name, ok := contractspec.SplitTypeRef(t); ok && class == contractspec.TypeClassCustom {
		if custom, ok := c.valueTypes.CustomTypes[name]; ok {
			family, _, _ := custom.Basics()
			return "_types.basics." + family
		}
	}
	family, variant, ok := contractspec.SplitBasicsRef(t)
	if !ok {
		return t
	}
	if mapped := c.pageTypeFamilies[family]; mapped != "" {
		return "_types.basics." + mapped
	}
	if variant != "" {
		return "_types.basics." + family
	}
	return t
}

// loadPageTypeFamilies 读取 _types.customs 的 type 所属族。
func (c *Checker) loadPageTypeFamilies() map[string]string {
	out := map[string]string{}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/data/types.yaml"))
	if err != nil {
		return out
	}
	custom, _ := asMap(doc["customs"])
	for name, raw := range custom {
		item, _ := asMap(raw)
		typ, _ := item["type"].(string)
		if family, _, ok := contractspec.SplitBasicsRef(typ); ok {
			out[name] = family
		}
	}
	return out
}

// splitViewStepOutput 拆 view.<family>.<id>.actions.<action>.steps.<step>.output.<name>[.<path>]。
func splitViewStepOutput(value string) (containerID, action, step, out, path string, ok bool) {
	const marker = ".output."
	idx := strings.Index(value, marker)
	if idx < 0 {
		return "", "", "", "", "", false
	}
	parts := strings.Split(value[:idx], ".")
	if len(parts) != 7 || parts[0] != "view" || !viewFamilyPart(parts[1]) ||
		parts[3] != "actions" || parts[5] != "steps" || parts[2] == "" || parts[4] == "" || parts[6] == "" {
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
		return "view." + parts[1] + "." + parts[2], parts[4], parts[6], out, path, true
	}
	return "view." + parts[1] + "." + parts[2], parts[4], parts[6], rest, "", true
}

// splitViewInfoParam 解析 view.<family>.<id>.info.params.<signature>.<name>。
func splitViewInfoParam(value string) (containerID, signature, name string, ok bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 7 || parts[0] != "view" || !viewFamilyPart(parts[1]) ||
		parts[3] != "info" || parts[4] != "params" || parts[2] == "" || parts[5] == "" || parts[6] == "" {
		return "", "", "", false
	}
	return parts[0] + "." + parts[1] + "." + parts[2], parts[5], parts[6], true
}

func viewFamilyPart(family string) bool {
	return family == "pages" || family == "iframes" || family == "popups"
}

const (
	ViewBindMatched       = ""
	ViewBindMissingParams = "missing-params"
	ViewBindNoMatch       = "no-match"
	ViewBindAmbiguous     = "ambiguous"
)

// ViewIframeBindMatch 是宿主 view 的 widget.bind 对 iframe info.params 的签名匹配结果。
type ViewIframeBindMatch struct {
	Signature string
	Reason    string
}

// MatchViewIframeBind 按宿主 bind 的 {变量 id, 类型} 精确匹配 iframe params 签名。
// 宿主每个绑定值都必须匹配合法 id 与类型；签名中的必填参数必须被绑定。
// 只有唯一签名命中时才返回该签名 key，供 info.routes.entry.value 写回。
func MatchViewIframeBind(hostInfo, hostSources, iframeInfo map[string]any, binds []string) ViewIframeBindMatch {
	signatures := asMapValue(iframeInfo["params"])
	if len(signatures) == 0 {
		if len(binds) == 0 {
			return ViewIframeBindMatch{Reason: ViewBindMatched}
		}
		return ViewIframeBindMatch{Reason: ViewBindMissingParams}
	}
	boundValues := viewBindValues(hostInfo, hostSources, binds)
	if len(binds) > 0 && len(boundValues) == 0 {
		return ViewIframeBindMatch{Reason: ViewBindNoMatch}
	}
	matched := []string{}
	for name, raw := range signatures {
		params := asList(raw)
		if len(params) == 0 {
			continue
		}
		if viewBindCoversParams(params, boundValues) {
			matched = append(matched, name)
		}
	}
	if len(matched) == 0 {
		return ViewIframeBindMatch{Reason: ViewBindNoMatch}
	}
	if len(matched) > 1 {
		return ViewIframeBindMatch{Reason: ViewBindAmbiguous}
	}
	return ViewIframeBindMatch{Signature: matched[0], Reason: ViewBindMatched}
}

type viewBindValue struct {
	id  string
	typ string
}

func viewBindValues(hostInfo, hostSources map[string]any, binds []string) []viewBindValue {
	var out []viewBindValue
	for _, bind := range binds {
		parts := strings.Split(bind, ".")
		switch {
		case len(parts) == 2 && parts[0] == "sources":
			source, _ := asMap(hostSources[parts[1]])
			for _, rawSchema := range asList(source["schemas"]) {
				schema, _ := asMap(rawSchema)
				id, typ := strings.TrimSpace(stringValue(schema["id"])), strings.TrimSpace(stringValue(schema["type"]))
				if id != "" && typ != "" {
					out = append(out, viewBindValue{id: id, typ: typ})
				}
			}
		case len(parts) == 3 && parts[0] == "info" && (parts[1] == "params" || parts[1] == "returns"):
			signatures := asMapValue(hostInfo[parts[1]])
			for _, rawParam := range asList(signatures[parts[2]]) {
				param, _ := asMap(rawParam)
				id, typ := strings.TrimSpace(stringValue(param["id"])), strings.TrimSpace(stringValue(param["type"]))
				if id != "" && typ != "" {
					out = append(out, viewBindValue{id: id, typ: typ})
				}
			}
		}
	}
	return out
}

func viewBindCoversParams(params []any, boundValues []viewBindValue) bool {
	bound := map[string][]string{}
	for _, value := range boundValues {
		bound[value.id] = append(bound[value.id], value.typ)
	}
	matched := map[string]bool{}
	for _, raw := range params {
		param, _ := asMap(raw)
		id := strings.TrimSpace(stringValue(param["id"]))
		typ := strings.TrimSpace(stringValue(param["type"]))
		if id == "" || typ == "" {
			return false
		}
		types := bound[id]
		if len(types) > 1 {
			return false
		}
		if len(types) == 1 {
			if types[0] != typ {
				return false
			}
			matched[id] = true
		}
		if boolValue(param["required"]) && len(types) == 0 {
			return false
		}
	}
	for id := range bound {
		if !matched[id] {
			return false
		}
	}
	return true
}

// viewValueReferencesPath 判断全限定值引用是否等于 target 或沿字段/数组下标继续深入。
// 只做字符串边界匹配，不解析类型；存在性由调用方的类型解析负责。
func viewValueReferencesPath(value, target string) bool {
	if value == target {
		return true
	}
	if !strings.HasPrefix(value, target) {
		return false
	}
	rest := value[len(target):]
	return strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "[")
}
