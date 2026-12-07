// routes.go 校验 feature.routes 的结构、唯一性与页面/权限/布局引用。
package check

import (
	"fmt"
	"path/filepath"
	"sort"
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
	pages := c.loadPageIndex()
	clients := rootMapEntries(doc, schema.Fields)
	webClients := c.webRouteClients()
	clientNames := make([]string, 0, len(clients))
	for client := range clients {
		clientNames = append(clientNames, client)
	}
	sort.Strings(clientNames)
	ids := map[string]bool{}
	c.routeIDSet = map[string]bool{}
	c.routePaths = map[string]string{}
	paths := map[string]bool{}
	notFound := stringValue(doc["not_found"])
	for _, client := range clientNames {
		if len(webClients) > 0 && !webClients[client] {
			c.rulef("route-structure", "%s: client %s must be a project.yaml web app with routes=feature.routes", rel, client)
		}
		for i, raw := range clients[client] {
			item, _ := asMap(raw)
			where := fmt.Sprintf("%s.%s[%d]", rel, client, i)
			id, _ := item["id"].(string)
			path, _ := item["path"].(string)
			if ids[id] {
				c.rulef("route-structure", "%s: duplicate route id %s", where, id)
			}
			ids[id] = true
			full := contractid.RouteID(client, id)
			c.routeIDSet[full] = true
			c.routePaths[full] = path
			if paths[path] {
				c.rulef("route-structure", "%s: duplicate route path %s", where, path)
			}
			paths[path] = true
			page := stringValue(item["page"])
			if page != "" && pages[page] == nil {
				c.rulef("route-structure", "%s: unknown page %s", where, page)
			}
			if page != "" && page == notFound {
				c.rulef("route-structure", "%s: route must not mount not_found page %s", where, page)
			}
			if pi := pages[page]; pi != nil && !containsString(pi.Clients, client) {
				c.rulef("route-structure", "%s: page %s info.clients must contain %s", where, page, client)
			}
		}
	}
	c.checkRouteRedirects(rel, doc["redirects"], paths)
	if notFound != "" && pages[notFound] == nil {
		c.rulef("route-redirect", "%s: unknown not_found page %s", rel, notFound)
	}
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
