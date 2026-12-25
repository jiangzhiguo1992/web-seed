// routes.go 校验 view.routes 的结构、唯一性与页面/redirect 引用。
package check

import (
	"fmt"
	"strings"
)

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
		if _, ok := redirects[from]; ok {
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

// routeShape 把 :param 段归一为 ":"，用于发现同一匹配形状的重复路由。
func routeShape(path string) string {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	for i, segment := range segments {
		if strings.HasPrefix(segment, ":") {
			segments[i] = ":"
		}
	}
	return "/" + strings.Join(segments, "/")
}

// duplicatePathParams 返回路由路径内重复出现的参数名；重复参数会让生成器与运行时歧义。
func duplicatePathParams(path string) []string {
	count := map[string]int{}
	var order []string
	for _, segment := range strings.Split(path, "/") {
		if !strings.HasPrefix(segment, ":") {
			continue
		}
		name := strings.TrimPrefix(segment, ":")
		if count[name] == 0 {
			order = append(order, name)
		}
		count[name]++
	}
	var out []string
	for _, name := range order {
		if count[name] > 1 {
			out = append(out, name)
		}
	}
	return out
}

// routePathParams 返回路由路径中声明的 :param 名称集合。
func routePathParams(path string) map[string]bool {
	out := map[string]bool{}
	for _, segment := range strings.Split(strings.Trim(path, "/"), "/") {
		if strings.HasPrefix(segment, ":") && len(segment) > 1 {
			out[strings.TrimPrefix(segment, ":")] = true
		}
	}
	return out
}
