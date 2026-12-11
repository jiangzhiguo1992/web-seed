// http_route.go 校验 cap.http_route：按 client/version/业务路径登记全部 HTTP 入口策略。
package check

import (
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// httpRoutePolicy 是一个 client/version/business path/method 的访问策略。
type httpRoutePolicy struct {
	Auth        string
	Permissions []string
}

// routeKey 是 normalizer 使用的完整 path + method 复合键。
func routeKey(path, method string) string {
	return path + "\x00" + method
}

// routeEntryKey 是 cap.http_route 的 client/version/业务路径/method 复合键。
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

// checkHTTPRoutes 读取并校验 cap.http_route，建立 client/version/业务路径 → policy 索引。
func (c *Checker) checkHTTPRoutes(schema *Schema) bool {
	doc, rel, ok := c.loadAsyncDoc(schema)
	if !ok {
		return false
	}
	c.httpRouteRel = rel
	c.httpRouteVersion = c.loadHTTPCurrentVersion()
	c.httpRouteVersions = map[string]map[string]bool{}
	c.httpRoutes = map[string]httpRoutePolicy{}
	clients := c.validClients()
	paths, _ := asMap(doc["paths"])
	for client, rawVersions := range paths {
		if !clients[client] {
			c.rulef("http-route", "%s: unknown client %s", rel, client)
		}
		versions, _ := asMap(rawVersions)
		if len(versions) == 0 {
			c.rulef("http-route", "%s: client %s must declare at least one version", rel, client)
			continue
		}
		if c.httpRouteVersions[client] == nil {
			c.httpRouteVersions[client] = map[string]bool{}
		}
		for version, rawPaths := range versions {
			if !match(`^v[0-9]+$`, version) {
				c.rulef("http-route", "%s: client %s has invalid version key %q; expected v<number>", rel, client, version)
				continue
			}
			c.httpRouteVersions[client][version] = true
			businessPaths, _ := asMap(rawPaths)
			for business, rawMethods := range businessPaths {
				if business == "" || strings.HasPrefix(business, "/") || !match(`^[A-Za-z0-9_{}-]+(/[A-Za-z0-9_{}-]+)*$`, business) {
					c.rulef("http-route", "%s: %s/%s has invalid business path key %q; must not start with /", rel, client, version, business)
					continue
				}
				methods, _ := asMap(rawMethods)
				for method, rawPolicy := range methods {
					policyDoc, _ := asMap(rawPolicy)
					if policyDoc == nil {
						c.rulef("http-route", "%s: %s/%s/%s %s must be a policy object", rel, client, version, business, method)
						continue
					}
					auth, _ := policyDoc["auth"].(string)
					if auth != "Bearer" && auth != "None" {
						c.rulef("http-route", "%s: %s/%s/%s %s auth=%q must be Bearer or None", rel, client, version, business, method, auth)
					}
					permissions := stringList(policyDoc["permissions"])
					key := routeEntryKey(client, version, business, method)
					for _, permission := range permissions {
						if !c.permissionExists(permission) {
							c.rulef("http-route-access", "%s: %s/%s/%s %s references unknown permission %s", rel, client, version, business, method, permission)
						}
					}
					if len(permissions) > 0 && auth != "Bearer" {
						c.rulef("http-route-access", "%s: %s/%s/%s %s has permissions but auth=%q; permissions require auth: Bearer", rel, client, version, business, method, auth)
					}
					c.httpRoutes[key] = httpRoutePolicy{Auth: auth, Permissions: permissions}
				}
			}
		}
	}
	return true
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
			c.rulef("http-route", "%s: %s/%s/%s %s is exposed by cap.protocols.http but missing from cap.http_route", rel, client, version, business, method)
		}
	}
	for key := range c.httpRoutes {
		if seen[key] {
			continue
		}
		client, version, business, method := splitRouteEntry(key)
		c.rulef("http-route", "%s: %s/%s/%s %s is declared in cap.http_route but has no cap.protocols.http operation", rel, client, version, business, method)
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

// loadHTTPCurrentVersion 读取 platform.http.versioning.api.current。
func (c *Checker) loadHTTPCurrentVersion() string {
	doc, err := loadYAML(filepath.Join(c.root, "contracts/platform/protocol/http/versioning.yaml"))
	if err != nil {
		return ""
	}
	api, _ := asMap(doc["api"])
	current, _ := api["current"].(string)
	return current
}

// checkHTTPRouteVersion 校验每个 client 都包含当前版本。
func (c *Checker) checkHTTPRouteVersion(rel string, current string, supported map[string]bool) {
	if c.httpRouteVersion == "" {
		return
	}
	for client, versions := range c.httpRouteVersions {
		if !versions[c.httpRouteVersion] {
			c.rulef("http-route-version", "%s: client %s is missing current version %s", c.httpRouteRel, client, c.httpRouteVersion)
		}
	}
	if current != "" && c.httpRouteVersion != current {
		c.rulef("http-route-version", "%s: current version %s must equal platform.http.versioning.api.current %s", c.httpRouteRel, c.httpRouteVersion, current)
	}
	if len(supported) > 0 && !supported[c.httpRouteVersion] {
		c.rulef("http-route-version", "%s: current version %s is not in platform.http.versioning.api.supported", c.httpRouteRel, c.httpRouteVersion)
	}
	_ = rel
}
