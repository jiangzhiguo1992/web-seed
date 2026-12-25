// coverage_check 读取 scripts/quality/quality.yaml 的 API 覆盖率门槛与统计范围：
// 对 Go cover profile 做总语句覆盖率比较，并可输出 go test 所需的包模式。
// 只用于 CI/本地门槛，不生成产物；Web 覆盖率尚无执行器，不在此读取。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/qualityconfig"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	profile := flag.String("profile", "", "go cover profile path")
	kind := flag.String("kind", "api", "coverage kind: api")
	printPackages := flag.Bool("print-packages", false, "print go test package patterns for the coverage gate")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	policy, err := qualityconfig.Load(abs)
	if err != nil {
		fail(err)
	}
	if *printPackages {
		patterns, err := packagePatterns(policy, *kind)
		if err != nil {
			fail(err)
		}
		fmt.Println(strings.Join(patterns, " "))
		return
	}
	if *profile == "" {
		fail(fmt.Errorf("-profile is required"))
	}
	threshold, err := threshold(policy, *kind)
	if err != nil {
		fail(err)
	}
	got, err := totalCoverage(*profile)
	if err != nil {
		fail(err)
	}
	if got < float64(threshold) {
		fail(fmt.Errorf("coverage %s %.1f%% is below quality policy threshold %d%%", *kind, got, threshold))
	}
	fmt.Printf("coverage %s: %.1f%% >= %d%%\n", *kind, got, threshold)
}

func loadThreshold(root, kind string) (int, error) {
	policy, err := qualityconfig.Load(root)
	if err != nil {
		return 0, err
	}
	return threshold(policy, kind)
}

func threshold(policy *qualityconfig.Policy, kind string) (int, error) {
	if kind != "api" {
		return 0, fmt.Errorf("coverage kind %q is not configured; only api has a coverage gate", kind)
	}
	return *policy.Coverage.API.Line, nil
}

func packagePatterns(policy *qualityconfig.Policy, kind string) ([]string, error) {
	if kind != "api" {
		return nil, fmt.Errorf("coverage kind %q is not configured; only api has a coverage gate", kind)
	}
	return policy.APIPackagePatterns(), nil
}

// totalCoverage 返回 cover profile 的总语句覆盖率百分比。
func totalCoverage(path string) (float64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	total, covered := 0, 0
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return 0, fmt.Errorf("%s: malformed cover line %q", path, line)
		}
		statements, err := strconv.Atoi(fields[len(fields)-2])
		if err != nil {
			return 0, fmt.Errorf("%s: malformed statement count %q", path, fields[len(fields)-2])
		}
		count, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil {
			return 0, fmt.Errorf("%s: malformed hit count %q", path, fields[len(fields)-1])
		}
		total += statements
		if count > 0 {
			covered += statements
		}
	}
	if total == 0 {
		return 0, fmt.Errorf("%s: no cover statements", path)
	}
	return float64(covered) * 100 / float64(total), nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "coverage-check:", err)
	os.Exit(1)
}
