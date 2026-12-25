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
