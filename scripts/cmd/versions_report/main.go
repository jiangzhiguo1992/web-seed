// versions_report 打印 platform.versions 摘要，并把 versions-* 漂移以可执行的 YAML 片段提示出来。
//
// 用法：
//
//	go run ./versions_report -root ../..
//
// 发现漂移时退出码为 1；无漂移时退出码为 0。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/check"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "versions-report:", err)
		os.Exit(1)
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
