// cap_routes.go 校验 cap.routes.http：按 client/version/业务路径登记全部 HTTP 入口策略。
package check

import (
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
)

// platformAuthInjectedParams 是 authentication 中间件注入的 service 参数；由平台基线固定。
var platformAuthInjectedParams = []string{"account_id", "access_token"}

// httpRoutePolicy 是一个 client/version/business path/method 的认证与权限策略。
// permissions 是 HTTP 入口的权限要求，与 platform.rbac.requirements.protocols 双向对账。
type httpRoutePolicy struct {
	Auth        string
	Permissions []string
	Deprecated  bool
}

// routeKey 是 normalizer 使用的完整 path + method 复合键。
func routeKey(path, method string) string {
	return path + "\x00" + method
}

// routeEntryKey 是 cap.routes.http 的 client/version/业务路径/method 复合键。
func routeEntryKey(client, version, business, method string) string {
	return client + "\x00" + version + "\x00" + business + "\x00" + method
}

// splitRouteEntry 拆解 routeEntryKey。
func splitRouteEntry(key string) (client, version, business, method string) {
	parts := strings.Split(key, "\x00")
	for len(parts) < 4 {
		parts = append(parts, "")
	}
	return parts[0], parts[1], parts[2], parts[3]
}

func shortRouteClient(id string) string {
	return strings.TrimPrefix(id, "platform.registry.clients.")
}

// checkHTTPRoutes 读取并校验 cap.routes.http，建立 client/version/业务路径 → policy 索引。
func (c *Checker) checkHTTPRoutes(schema *Schema) bool {
	doc, rel, ok := c.loadAsyncDoc(schema)
	if !ok {
		return false
	}
	c.httpRouteRel = rel
	c.httpRouteVersions = map[string]map[string]bool{}
	c.httpRoutes = map[string]httpRoutePolicy{}
	clients := c.validClients()
	paths, _ := asMap(doc["http"])
	for client, rawVersions := range paths {
		if !clients[client] {
			c.rulef("routes-coverage", "%s: unknown client %s", rel, client)
		}
		versions, _ := asMap(rawVersions)
		if len(versions) == 0 {
			c.rulef("routes-coverage", "%s: client %s must declare at least one version", rel, client)
			continue
		}
		if c.httpRouteVersions[client] == nil {
			c.httpRouteVersions[client] = map[string]bool{}
		}
		for version, rawPaths := range versions {
			if !match(`^v[0-9]+$`, version) {
				c.rulef("routes-coverage", "%s: client %s has invalid version key %q; expected v<number>", rel, client, version)
				continue
			}
			c.httpRouteVersions[client][version] = true
			businessPaths, _ := asMap(rawPaths)
			for business, rawMethods := range businessPaths {
				c.checkHTTPPathStyle("routes-coverage", rel, client+"/"+version+"/"+business, business)
				if business == "" || strings.HasPrefix(business, "/") {
					c.rulef("routes-coverage", "%s: %s/%s has invalid business path key %q; must not start with /", rel, client, version, business)
					continue
				}
				methods, _ := asMap(rawMethods)
				for method, rawPolicy := range methods {
					policyDoc, _ := asMap(rawPolicy)
					if policyDoc == nil {
						c.rulef("routes-coverage", "%s: %s/%s/%s %s must be a policy object", rel, client, version, business, method)
						continue
					}
					auth, _ := policyDoc["auth"].(string)
					if auth != "Bearer" && auth != "None" {
						c.rulef("routes-coverage", "%s: %s/%s/%s %s auth=%q must be Bearer or None", rel, client, version, business, method, auth)
					}
					deprecated, _ := policyDoc["deprecated"].(bool)
					permissions := stringList(policyDoc["permissions"])
					key := routeEntryKey(client, version, business, method)
					for _, permission := range permissions {
						if !c.permissionExists(permission) {
							c.rulef("routes-access", "%s: %s/%s/%s %s references unknown permission %s", rel, client, version, business, method, permission)
						}
					}
					if len(permissions) > 0 && auth != "Bearer" {
						c.rulef("routes-access", "%s: %s/%s/%s %s has permissions but auth=%q; permissions require auth: Bearer", rel, client, version, business, method, auth)
					}
					c.httpRoutes[key] = httpRoutePolicy{Auth: auth, Permissions: permissions, Deprecated: deprecated}
				}
			}
		}
	}
	c.httpRouteVersion = openapispec.CurrentAPIVersion(c.commonRouteVersions())
	c.checkHTTPRouteVersion(rel)
	return true
}

// commonRouteVersions 汇总全部 client 共享的版本；current 取其中最高的 vN。
func (c *Checker) commonRouteVersions() map[string]bool {
	var out map[string]bool
	for _, versions := range c.httpRouteVersions {
		if out == nil {
			out = map[string]bool{}
			for version := range versions {
				out[version] = true
			}
			continue
		}
		for version := range out {
			if !versions[version] {
				delete(out, version)
			}
		}
	}
	return out
}

// markSeenRoute 登记 operation 声明的 client/version/业务路径/method。
func (c *Checker) markSeenRoute(seen map[string]bool, client, version, business, method string) {
	seen[routeEntryKey(client, version, business, method)] = true
}

// routePolicyAt 返回 client/version/业务路径/method 的策略；不存在时 ok=false。
func (c *Checker) routePolicyAt(client, version, business, method string) (httpRoutePolicy, bool) {
	policy, ok := c.httpRoutes[routeEntryKey(client, version, business, method)]
	return policy, ok
}

// routePolicyForHTTP 返回 operation 声明的 client/version/业务路径/method 的策略。
func (c *Checker) routePolicyForHTTP(client, version, business, method string) (httpRoutePolicy, bool) {
	return c.routePolicyAt(client, version, business, method)
}

// checkHTTPRouteCoverage 双向校验 route 与 operation 集合一致。
func (c *Checker) checkHTTPRouteCoverage(seen map[string]bool) {
	if c.httpRoutes == nil {
		return
	}
	rel := c.httpRouteRel
	for key := range seen {
		if _, ok := c.httpRoutes[key]; !ok {
			client, version, business, method := splitRouteEntry(key)
			c.rulef("routes-coverage", "%s: %s/%s/%s %s is exposed by cap.protocols.http but missing from cap.routes.http", rel, client, version, business, method)
		}
	}
	for key := range c.httpRoutes {
		if seen[key] {
			continue
		}
		client, version, business, method := splitRouteEntry(key)
		c.rulef("routes-coverage", "%s: %s/%s/%s %s is declared in cap.routes.http but has no cap.protocols.http operation", rel, client, version, business, method)
	}
}

// checkHTTPRouteAuthHeaders 双向校验 cap.routes.http 的 auth 与 operation 的 Authorization 请求头。
func (c *Checker) checkHTTPRouteAuthHeaders(rel string, doc map[string]any) {
	if c.httpRoutes == nil {
		return
	}
	paths, _ := asMap(doc["paths"])
	contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
		route, ok := c.routePolicyForHTTP(client, version, business, method)
		if !ok {
			return // routes-coverage 覆盖校验已报告
		}
		request, _ := asMap(op["request"])
		count := 0
		var authHeader map[string]any
		for _, raw := range asList(request["headers"]) {
			header, _ := asMap(raw)
			if name, _ := header["name"].(string); strings.EqualFold(name, "Authorization") {
				count++
				authHeader = header
			}
		}
		where := client + "/" + version + "/" + business + " " + method
		if count > 1 {
			c.rulef("routes-auth-header", "%s %s: Authorization must be declared at most once", rel, where)
		}
		if count == 1 {
			if required, ok := authHeader["required"].(bool); ok && !required {
				c.rulef("routes-auth-header", "%s %s: Authorization must be required", rel, where)
			}
			if multiple, _ := authHeader["multiple"].(bool); multiple {
				c.rulef("routes-auth-header", "%s %s: Authorization must not allow multiple values", rel, where)
			}
		}
		switch {
		case route.Auth == "Bearer" && count == 0:
			c.rulef("routes-auth-header", "%s %s: auth=Bearer requires Authorization in request.headers", rel, where)
		case route.Auth == "None" && count > 0:
			c.rulef("routes-auth-header", "%s %s: auth=None must not declare Authorization in request.headers", rel, where)
		}
	})
}

// checkRouteDeprecated 双向对账 cap.routes.http 的 deprecated 与 protocol operation 的有效弃用状态。
func (c *Checker) checkRouteDeprecated(rel, client, version, business, method, fileStability string, operationDeprecated bool) {
	route, ok := c.routePolicyForHTTP(client, version, business, method)
	if !ok {
		return // routes-coverage 覆盖校验已报告
	}
	effective := fileStability == "deprecated" || operationDeprecated
	if route.Deprecated != effective {
		c.rulef("routes-deprecated", "%s %s/%s/%s %s: cap.routes.http entry deprecated=%t does not match operation deprecated=%t (file stability=%s, operation.deprecated=%t)", rel, client, version, business, method, route.Deprecated, effective, fileStability, operationDeprecated)
	}
}

// httpAuthRequired 为单个 HTTP 文件构建 normalizer 需要的认证映射。
func (c *Checker) httpAuthRequired(doc map[string]any) map[string]bool {
	if c.httpRoutes == nil {
		return nil
	}
	out := map[string]bool{}
	paths, _ := asMap(doc["paths"])
	contractid.ForEachHTTPOperation(paths, func(client, version, business, method string, op map[string]any) {
		if version != c.httpRouteVersion {
			return
		}
		if policy, ok := c.routePolicyForHTTP(client, version, business, method); ok {
			out[routeKey("/"+business, method)] = policy.Auth == "Bearer"
		}
	})
	return out
}

// serviceHasAuthInjectedParam 报告 service 是否含认证中间件注入参数。
func (c *Checker) serviceHasAuthInjectedParam(target serviceMeta) bool {
	for name := range target.params {
		if c.isAuthInjectedParam(name) {
			return true
		}
	}
	return false
}

// checkHTTPRouteVersion 校验 current 是全部 client 共享的最高版本，且每个 client / api app 都包含 current。
func (c *Checker) checkHTTPRouteVersion(rel string) {
	if c.httpRouteVersion == "" {
		if len(c.httpRouteVersions) > 0 {
			c.rulef("routes-version", "%s: no version is shared by all clients", rel)
		}
		return
	}
	for client, versions := range c.httpRouteVersions {
		if !versions[c.httpRouteVersion] {
			c.rulef("routes-version", "%s: client %s is missing current version %s", rel, client, c.httpRouteVersion)
		}
	}
	for name, app := range c.loadAPIApps() {
		client := shortRouteClient(app.Client)
		if client == "" || len(app.Includes) == 0 {
			continue
		}
		if !c.httpRouteVersions[client][c.httpRouteVersion] {
			c.rulef("routes-version", "contracts/project.yaml: api app %s client %s has no cap.routes.http entry for current version %s", name, client, c.httpRouteVersion)
		}
	}
}
