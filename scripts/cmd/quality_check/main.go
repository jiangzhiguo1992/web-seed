// quality_check 校验 scripts/quality/quality.yaml 所声明的质量策略是否仍与仓库一致。
//
// 只保留当前真正可验证且被消费的约束：
//   - coverage.api.packages 对应的 apps/api 子目录存在（Makefile 的 coverage-api 使用同一清单）；
//   - status=required 的 must_test.where 至少匹配一个文件；planned 项不要求文件存在。
//
// 不复制 CI jobs、gates 或 e2e 策略：这些的真相源是 .github/workflows/ci.yml、
// Makefile 与 docs/guides/testing.md。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/qualityconfig"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	if errs := check(abs); len(errs) > 0 {
		for _, err := range errs {
			fmt.Fprintln(os.Stderr, "quality-check:", err)
		}
		os.Exit(1)
	}
	fmt.Println("quality-check: OK")
}

func check(root string) []string {
	policy, err := qualityconfig.Load(root)
	if err != nil {
		return []string{err.Error()}
	}
	var errs []string
	for _, pkg := range policy.Coverage.API.Packages {
		path := filepath.Join(root, "apps/api", filepath.FromSlash(pkg))
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			errs = append(errs, fmt.Sprintf("coverage.api.packages %s does not exist under apps/api", pkg))
		}
	}
	for i, item := range policy.MustTest {
		if item.Status != qualityconfig.StatusRequired {
			continue
		}
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(item.Where)))
		if err != nil {
			errs = append(errs, fmt.Sprintf("must_test[%d] (%s) where %s: %v", i, item.ID, item.Where, err))
			continue
		}
		foundFile := false
		for _, match := range matches {
			if info, statErr := os.Stat(match); statErr == nil && !info.IsDir() {
				foundFile = true
				break
			}
		}
		if !foundFile {
			errs = append(errs, fmt.Sprintf("must_test[%d] (%s) where %s does not match any file", i, item.ID, item.Where))
		}
	}
	return errs
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "quality-check:", err)
	os.Exit(1)
}
