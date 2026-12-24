package check

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"github.com/yourorg/web-seed/scripts/cmd/internal/contractspec"
)

// featureMaxWidgetDepth 是 page_widget 树允许的最大嵌套层级（契约校验内部约束）。
const featureMaxWidgetDepth = 100

var pageMechanicalCopy = regexp.MustCompile(`^(字段|字段展示|显示|展示)[：:]`)

// featureRoutesDoc 读取 feature.routes 实例；路径来自 _meta targets，夹具缺 meta 时回退到规范路径。
func (c *Checker) featureRoutesDoc() (map[string]any, string, error) {
	rel := filepath.Join("contracts/features", "routes.yaml")
	if schema, err := c.loadSchemaByType("feature.routes"); err == nil {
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

// splitPageInfoParam 解析 feature.pages.<page>.info.params.<signature>.<name>。
func splitPageInfoParam(value string) (pageID, signature, name string, ok bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 7 || parts[0] != "feature" || parts[1] != "pages" || parts[3] != "info" || parts[4] != "params" {
		return "", "", "", false
	}
	return parts[0] + "." + parts[1] + "." + parts[2], parts[5], parts[6], true
}
