// versions_report 打印 platform.versions 摘要，给出 versions-* 漂移提示，
// 并可校验本机 Docker / Docker Compose 版本不低于契约 tools[].version 声明的最低版本。
//
// 用法：
//
//	go run ./versions_report -root ../..
//	go run ./versions_report -root ../.. -check-tools
//
// 发现漂移、规范缺失或工具版本不足时退出码为 1；无问题时退出码为 0。
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/check"
)

var numericVersionRe = regexp.MustCompile(`v?([0-9]+(?:\.[0-9]+)+)`)

func main() {
	root := flag.String("root", "../..", "repo root")
	checkTools := flag.Bool("check-tools", false, "校验本机 docker/docker_compose 版本满足 platform.versions.tools[].version")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "versions-report:", err)
		os.Exit(1)
	}
	if *checkTools {
		errs := checkInstalledTools(abs)
		if len(errs) > 0 {
			fmt.Fprintf(os.Stderr, "versions-report: FAILED (%d tool version problem(s))\n", len(errs))
			for _, e := range errs {
				fmt.Fprintln(os.Stderr, "  -", e)
			}
			os.Exit(1)
		}
		fmt.Println("versions-report: tools OK")
		return
	}
	report, hints := check.VersionReport(abs)
	if report != "" {
		fmt.Print(report)
	}
	if len(hints) == 0 {
		fmt.Println("versions-report: OK")
		return
	}
	fmt.Fprintf(os.Stderr, "versions-report: FAILED (%d drift(s); 同步 contracts/platform/versions.yaml 后重跑)\n", len(hints))
	for _, hint := range hints {
		fmt.Fprintln(os.Stderr, "  -", hint)
	}
	os.Exit(1)
}

func checkInstalledTools(root string) []string {
	tools, err := check.LoadVersionTools(root)
	if err != nil {
		return []string{err.Error()}
	}
	errs := make([]string, 0)
	for _, tool := range tools {
		got, err := installedToolVersion(tool.ID)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", tool.ID, err))
			continue
		}
		if compareNumericVersions(got, tool.Version) < 0 {
			errs = append(errs, fmt.Sprintf("%s %s is below required version %s", tool.ID, got, tool.Version))
			continue
		}
		fmt.Printf("%s %s >= %s\n", tool.ID, got, tool.Version)
	}
	return errs
}

func installedToolVersion(id string) (string, error) {
	switch id {
	case "docker":
		out, err := exec.Command("docker", "--version").CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("docker CLI not found or not runnable: %v", err)
		}
		return parseToolVersion(string(out))
	case "docker_compose":
		out, err := exec.Command("docker", "compose", "version", "--short").CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("docker compose CLI not found or not runnable: %v", err)
		}
		return parseToolVersion(string(out))
	default:
		return "", fmt.Errorf("unknown tool %q", id)
	}
}

func parseToolVersion(output string) (string, error) {
	m := numericVersionRe.FindStringSubmatch(strings.TrimSpace(output))
	if len(m) < 2 {
		return "", fmt.Errorf("cannot parse tool version from %q", strings.TrimSpace(output))
	}
	return m[1], nil
}

// compareNumericVersions 按数字段比较两个点分版本，缺失段按 0 补齐。
func compareNumericVersions(a, b string) int {
	pa := numericVersionParts(a)
	pb := numericVersionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func numericVersionParts(v string) []int {
	parts := make([]int, 0)
	for _, raw := range strings.Split(v, ".") {
		n, err := strconv.Atoi(raw)
		if err != nil {
			n = 0
		}
		parts = append(parts, n)
	}
	return parts
}
