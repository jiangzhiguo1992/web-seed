// routes.go 校验 feature.routes 的结构、唯一性与页面/权限/布局引用。
package check

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

func (c *Checker) checkFeatureRoutes() {
	schema, err := c.loadSchemaByType("feature.routes")
	if err != nil {
		c.rulef("schema.load", "load feature.routes schema: %v", err)
		return
	}
	c.checkRules(schema)
	rel := filepath.Join(schema.Targets.Dir, schema.Targets.Glob)
	doc, err := loadYAML(filepath.Join(c.root, rel))
	if err != nil {
		c.rulef("schema.load", "%s: %v", rel, err)
		return
	}
	c.validateDoc(doc, schema.Fields, rel)
	c.checkFieldOrder(rel, schema.Fields, orderRules{})
	c.checkStability(doc, rel)
	pages := c.featurePageIDs()
	layouts := map[string]bool{}
	layoutMap, _ := asMap(doc["layout"])
	for key := range layoutMap {
		layouts[key] = true
	}
	ids := map[string]bool{}
	c.routeIDSet = map[string]bool{}
	c.routePaths = map[string]string{}
	paths := map[string]bool{}
	names := map[string]bool{}
	for i, raw := range asList(doc["routes"]) {
		item, _ := asMap(raw)
		where := fmt.Sprintf("%s.routes[%d]", rel, i)
		id, _ := item["id"].(string)
		path, _ := item["path"].(string)
		name, _ := item["name"].(string)
		if ids[id] {
			c.rulef("route-structure", "%s: duplicate route id %s", where, id)
		}
		ids[id] = true
		full := contractid.RouteID(id)
		c.routeIDSet[full] = true
		c.routePaths[full] = path
		if paths[path] {
			c.rulef("route-structure", "%s: duplicate route path %s", where, path)
		}
		paths[path] = true
		if names[name] {
			c.rulef("route-structure", "%s: duplicate route name %s", where, name)
		}
		names[name] = true
		if page, _ := item["page"].(string); page != "" && !pages[page] {
			c.rulef("route-structure", "%s: unknown page %s", where, page)
		}
		if layout, _ := item["layout"].(string); layout != "" && !layouts[layout] {
			c.rulef("route-structure", "%s: unknown layout %s", where, layout)
		}
		permission, _ := item["permission"].(string)
		if permission != "" && !c.permissionExists(permission) {
			c.rulef("route-structure", "%s: unknown permission %s", where, permission)
		}
		if meta, _ := asMap(item["meta"]); meta != nil {
			if public, _ := meta["public"].(bool); public && permission != "" {
				c.rulef("route-structure", "%s: public route must not declare permission", where)
			}
		}
	}
	if app, _ := doc["app"].(string); app != "" {
		consumers := c.featureRouteConsumers()
		if len(consumers) > 0 && !containsString(consumers, app) {
			c.rulef("route-structure", "%s: app %s is not in contracts/index.yaml feature.routes.consumers", rel, app)
		}
	}
	c.checkRouteRedirects(rel, doc["redirects"], paths)
	if nf, _ := asMap(doc["not_found"]); nf != nil {
		if page, _ := nf["page"].(string); page != "" && !pages[page] {
			c.rulef("route-redirect", "%s: unknown not_found page %s", rel, page)
		}
		if layout, _ := nf["layout"].(string); layout != "" && !layouts[layout] {
			c.rulef("route-redirect", "%s: unknown not_found layout %s", rel, layout)
		}
	}
}

// featureRouteConsumers 读取 index.yaml 中 feature.routes 的消费者标签。
func (c *Checker) featureRouteConsumers() []string {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/index.yaml"))
	if err != nil {
		return nil
	}
	for _, raw := range asList(doc["entries"]) {
		entry, _ := asMap(raw)
		if id, _ := entry["id"].(string); id == "feature.routes" {
			return stringList(entry["consumers"])
		}
	}
	return nil
}

// featurePageIDs 读取 feature.pages targets 下的页面 ID。
func (c *Checker) featurePageIDs() map[string]bool {
	out := map[string]bool{}
	schema, err := c.loadSchemaByType("feature.pages")
	if err != nil {
		return out
	}
	for _, file := range glob(c.root, filepath.Join(schema.Targets.Dir, schema.Targets.Glob)) {
		doc, err := loadYAML(file)
		if err != nil {
			continue
		}
		if id, _ := doc["id"].(string); id != "" {
			out[id] = true
		}
	}
	return out
}

// checkRouteRedirects 校验 redirects 的目标可解析、不与真实路由冲突且无环。
func (c *Checker) checkRouteRedirects(rel string, raw any, paths map[string]bool) {
	redirects := map[string]string{}
	var order []string
	for i, item := range asList(raw) {
		m, _ := asMap(item)
		from := stringValue(m["from"])
		to := stringValue(m["to"])
		if from == "" || to == "" {
			continue
		}
		where := fmt.Sprintf("%s.redirects[%d]", rel, i)
		if routePathMatchesAny(paths, from) {
			c.rulef("route-redirect", "%s: redirect from %s conflicts with a route path", where, from)
		}
		if prev, ok := redirects[from]; ok {
			c.rulef("route-redirect", "%s: duplicate redirect from %s (already -> %s)", where, from, prev)
			continue
		}
		redirects[from] = to
		order = append(order, from)
	}
	for _, from := range order {
		target := redirects[from]
		seen := map[string]bool{from: true}
		for {
			if routePathMatchesAny(paths, target) {
				break
			}
			next, ok := redirects[target]
			if !ok {
				c.rulef("route-redirect", "%s: redirect %s target %s is not a route path or redirect", rel, from, target)
				break
			}
			if seen[target] {
				c.rulef("route-redirect", "%s: redirect %s contains a cycle through %s", rel, from, target)
				break
			}
			seen[target] = true
			target = next
		}
	}
}

// routePathMatchesAny 判断静态路径是否命中任一路由 path；路由 :param 段匹配任意单段。
func routePathMatchesAny(paths map[string]bool, path string) bool {
	for pattern := range paths {
		if routePathMatches(pattern, path) {
			return true
		}
	}
	return false
}

func routePathMatches(pattern, path string) bool {
	pp := strings.Split(strings.Trim(pattern, "/"), "/")
	ps := strings.Split(strings.Trim(path, "/"), "/")
	if len(pp) != len(ps) {
		return false
	}
	for i := range pp {
		if strings.HasPrefix(pp[i], ":") {
			continue
		}
		if pp[i] != ps[i] {
			return false
		}
	}
	return true
}
