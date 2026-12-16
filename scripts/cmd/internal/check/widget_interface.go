// widget_interface.go 把 renders.props/slots 与 ui-kit 组件的真实接口对账。
package check

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/uikit"
)

type componentInterface struct {
	Props       map[string]bool
	Slots       map[string]bool
	DynamicSlot bool
}

var (
	definePropsRe = regexp.MustCompile(`(?s)defineProps<\{([^}]*)\}>`)
	propNameRe    = regexp.MustCompile(`(?m)(?:^|;)\s*([A-Za-z_][A-Za-z0-9_]*)\??\s*:`)
	slotTagRe     = regexp.MustCompile(`(?s)<slot\b([^>]*)>`)
	slotNameRe    = regexp.MustCompile(`\bname="([^"]+)"`)
	propsBlockRe  = regexp.MustCompile(`(?s)props:\s*\{(.*?)\n\s*\},`)
	commonObjRe   = regexp.MustCompile(`(?s)const commonProps = \{(.*?)\n\}`)
)

// componentInterface 从 ui-kit 自动推导出的组件源文件读取 props 与 slots。
func (c *Checker) componentInterface(name string) componentInterface {
	out := componentInterface{Props: map[string]bool{}, Slots: map[string]bool{}}
	if name == "GenericWidget" {
		out.Props["as"] = true
		out.Slots["default"] = true
		return out
	}
	components, err := uikit.Discover(c.root)
	if err != nil {
		return out
	}
	component, ok := components[name]
	if !ok {
		return out
	}
	raw, err := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(component.Path)))
	if err != nil {
		return out
	}
	source := string(raw)
	if component.Kind == uikit.KindSFC {
		if match := definePropsRe.FindStringSubmatch(source); match != nil {
			for _, prop := range propNameRe.FindAllStringSubmatch(match[1], -1) {
				out.Props[prop[1]] = true
			}
		}
		for _, match := range slotTagRe.FindAllStringSubmatch(source, -1) {
			body := match[1]
			if strings.Contains(body, ":name=") || strings.Contains(body, "v-bind:name") {
				out.DynamicSlot = true
				continue
			}
			if named := slotNameRe.FindStringSubmatch(body); named != nil {
				out.Slots[named[1]] = true
				continue
			}
			out.Slots["default"] = true
		}
		return out
	}
	exportName := component.Local
	if exportName == "" {
		exportName = component.Name
	}
	idx := strings.Index(source, "export const "+exportName+" = ")
	if idx < 0 {
		return out
	}
	block := source[idx:]
	if cut := strings.Index(block, "\n\nexport const "); cut >= 0 {
		block = block[:cut]
	}
	if match := propsBlockRe.FindStringSubmatch(block); match != nil {
		for _, prop := range propNameRe.FindAllStringSubmatch(match[1], -1) {
			out.Props[prop[1]] = true
		}
		if strings.Contains(match[1], "...commonProps") {
			if common := commonObjRe.FindStringSubmatch(source); common != nil {
				for _, prop := range propNameRe.FindAllStringSubmatch(common[1], -1) {
					out.Props[prop[1]] = true
				}
			}
		}
	}
	if strings.Contains(block, "slots.default") {
		out.Slots["default"] = true
	}
	if regexp.MustCompile(`h\([^\n]*,\s*slots\)`).MatchString(block) {
		out.DynamicSlot = true
	}
	return out
}

// checkWidgetRenders 校验 renders.props 的每个页面属性都有映射，且目标真实存在；
// renders.slots 的每个 slot 都由对应组件提供（动态 slot 除外）。
func (c *Checker) checkWidgetRenders() {
	if c.widgetRegistry == nil {
		c.loadWidgetRegistry()
	}
	if c.widgetRegistryErr {
		return
	}
	if info, err := os.Stat(filepath.Join(c.root, "apps/web/packages/ui-kit/src")); err != nil || !info.IsDir() {
		return
	}
	cache := map[string]componentInterface{}
	names := make([]string, 0, len(c.widgetRegistry))
	for name := range c.widgetRegistry {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		spec := c.widgetRegistry[name]
		renders := spec.Renders
		iface := cache[renders.Component]
		if iface.Props == nil {
			iface = c.componentInterface(renders.Component)
			cache[renders.Component] = iface
		}
		for _, slot := range renders.Slots {
			if slot == "*" && iface.DynamicSlot {
				continue
			}
			if !iface.Slots[slot] && !iface.DynamicSlot {
				c.rulef("widget-render-interface", "contracts/_meta/_widgets.yaml: widget %s renders.slots.%s is not provided by %s", name, slot, renders.Component)
			}
		}
		for key := range spec.Props {
			if renders.Attrs {
				continue
			}
			if _, ok := renders.Props[key]; !ok {
				c.rulef("widget-render-interface", "contracts/_meta/_widgets.yaml: widget %s props.%s has no renders.props mapping", name, key)
			}
		}
		for key, target := range renders.Props {
			if strings.HasPrefix(target, "slot:") {
				slot := strings.TrimPrefix(target, "slot:")
				if !iface.Slots[slot] && !iface.DynamicSlot {
					c.rulef("widget-render-interface", "contracts/_meta/_widgets.yaml: widget %s renders.props.%s targets missing slot %s", name, key, slot)
				}
				continue
			}
			if !iface.Props[target] {
				c.rulef("widget-render-interface", "contracts/_meta/_widgets.yaml: widget %s renders.props.%s targets missing prop %s", name, key, target)
			}
		}
	}
}
