package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContractFileHeadersStaySingleLine 约束仓库内所有契约 YAML 都以恰好一行
// 文件头注释开头；文件头只做定位，不重复 summary 或已由脚本校验的规则。
func TestContractFileHeadersStaySingleLine(t *testing.T) {
	root := repoRoot(t)
	files := walkYAML(root, "contracts")
	if len(files) == 0 {
		t.Fatal("no contracts yaml found")
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(b), "\n")
		headers := 0
		for _, line := range lines {
			if strings.HasPrefix(line, "#") {
				headers++
				continue
			}
			break
		}
		if headers != 1 {
			rel, _ := filepath.Rel(root, file)
			t.Errorf("%s: must start with exactly one header comment line, got %d", rel, headers)
		}
	}
}
