// openapi_route.go 读取 cap.http_route，为 OpenAPI 生成提供当前版本与认证策略。
package openapibuild

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
)

// loadHTTPRouteIndex 返回当前版本与 client/version/业务路径/method → auth。
func loadHTTPRouteIndex(root string) (string, map[string]string, error) {
	current := loadCurrentAPIVersion(root)
	path := filepath.Join(root, "contracts/capabilities/http_route.yaml")
	doc, err := loadYAML(path)
	if os.IsNotExist(err) {
		return current, nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("cap.http_route: %w", err)
	}
	routes := map[string]string{}
	paths := asMap(doc["paths"])
	for client, rawVersions := range paths {
		versions := asMap(rawVersions)
		for version, rawPaths := range versions {
			businessPaths := asMap(rawPaths)
			for business, rawMethods := range businessPaths {
				methods := asMap(rawMethods)
				for method, rawPolicy := range methods {
					policy := asMap(rawPolicy)
					if policy == nil {
						continue
					}
					auth, _ := policy["auth"].(string)
					routes[routeKey(client, version, business, method)] = auth
				}
			}
		}
	}
	return current, routes, nil
}

func routeKey(client, version, business, method string) string {
	return client + "\x00" + version + "\x00" + business + "\x00" + method
}

// httpAuthRequired 按 paths 的 client/version/业务路径/method 构建 normalizer 的认证映射。
func httpAuthRequired(doc map[string]any, version string, routes map[string]string) map[string]bool {
	out := map[string]bool{}
	contractid.ForEachHTTPOperation(asMap(doc["paths"]), func(client, pathVersion, business, method string, op map[string]any) {
		if version != "" && pathVersion != version {
			return
		}
		out["/"+business+"\x00"+method] = routes[routeKey(client, pathVersion, business, method)] == "Bearer"
	})
	return out
}

func loadCurrentAPIVersion(root string) string {
	doc, err := loadYAML(filepath.Join(root, "contracts/platform/protocol/http/versioning.yaml"))
	if err != nil {
		return ""
	}
	api := asMap(doc["api"])
	current, _ := api["current"].(string)
	if current == "" {
		return "v1"
	}
	return current
}
