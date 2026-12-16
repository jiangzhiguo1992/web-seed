// routes.go 从 cap.http_route 派生 HTTP 版本；版本不再有独立的平台单例契约。
package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// HTTPRouteVersions 返回 cap.http_route 的 current（所有 client 共享的最高 vN）与 supported（全部 vN）。
func HTTPRouteVersions(root string) (string, map[string]bool, error) {
	path := filepath.Join(root, "contracts/capabilities/http_route.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil, nil
		}
		return "", nil, fmt.Errorf("cap.http_route: %w", err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return "", nil, fmt.Errorf("cap.http_route: %w", err)
	}
	supported := map[string]bool{}
	var common map[string]bool
	for _, versions := range doc.Paths {
		clientVersions := map[string]bool{}
		for version := range versions {
			supported[version] = true
			clientVersions[version] = true
		}
		if common == nil {
			common = clientVersions
			continue
		}
		for version := range common {
			if !clientVersions[version] {
				delete(common, version)
			}
		}
	}
	return CurrentAPIVersion(common), supported, nil
}

// HTTPRouteCurrentVersion 返回 cap.http_route 的 current；加载失败时返回空串。
func HTTPRouteCurrentVersion(root string) string {
	current, _, err := HTTPRouteVersions(root)
	if err != nil {
		return ""
	}
	return current
}

// CurrentAPIVersion 返回集合中数值最大的 vN；空集合返回空串。
func CurrentAPIVersion(versions map[string]bool) string {
	current := ""
	currentNumber := -1
	for version := range versions {
		number, ok := apiVersionNumber(version)
		if !ok {
			continue
		}
		if number > currentNumber {
			current = version
			currentNumber = number
		}
	}
	return current
}

func apiVersionNumber(version string) (int, bool) {
	raw, ok := strings.CutPrefix(version, "v")
	if !ok || raw == "" {
		return 0, false
	}
	number, err := strconv.Atoi(raw)
	if err != nil || number < 0 {
		return 0, false
	}
	return number, true
}
