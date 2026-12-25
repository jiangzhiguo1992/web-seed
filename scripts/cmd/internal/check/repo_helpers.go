package check

import (
	"os"
	"path/filepath"
	"regexp"
)

// appTreeExists 报告仓库是否包含 apps/（contracts-only 骨架测试不检查应用路径）。
func (c *Checker) appTreeExists() bool {
	info, err := os.Stat(filepath.Join(c.root, "apps"))
	return err == nil && info.IsDir()
}

// contractIDs 读取 contracts/index.yaml 的契约 ID 集合。
func (c *Checker) contractIDs() map[string]bool {
	out := map[string]bool{}
	doc, err := c.loadYAML(filepath.Join(c.root, "contracts/index.yaml"))
	if err != nil {
		return out
	}
	for _, raw := range asList(doc["entries"]) {
		item, _ := asMap(raw)
		if id, _ := item["id"].(string); id != "" {
			out[id] = true
		}
	}
	return out
}

var makeTargetRe = regexp.MustCompile(`(?m)^([A-Za-z0-9_-]+):`)

func makeTargets(path string) map[string]bool {
	out := map[string]bool{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, m := range makeTargetRe.FindAllStringSubmatch(string(b), -1) {
		out[m[1]] = true
	}
	return out
}
