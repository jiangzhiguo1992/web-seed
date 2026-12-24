// routes.go 从路由版本集合派生 current；版本不再有独立的平台单例契约。
package spec

import (
	"strconv"
	"strings"
)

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
