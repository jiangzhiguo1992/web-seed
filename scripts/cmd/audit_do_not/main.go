// audit_do_not 输出 _meta.do_not 的分类统计与跨 _meta/实例/README 的近似重复提示。
// 近似重复只提示、不阻断；完全重复由 contract-check 拒绝。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/check"
)

func shortRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func entryLabel(e check.DoNotEntry) string {
	if e.Category != "" {
		return fmt.Sprintf("%s [%s]", e.File, e.Category)
	}
	return e.File
}

func main() {
	root := flag.String("root", "../..", "repo root")
	threshold := flag.Float64("threshold", check.DefaultDoNotThreshold, "near-duplicate LCS similarity threshold (0..1)")
	all := flag.Bool("all", false, "also report near-duplicates within concrete instance contracts")
	strict := flag.Bool("strict", false, "exit 1 when near-duplicate hints exist")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "audit-do-not:", err)
		os.Exit(1)
	}
	res, err := check.AuditDoNot(abs, *threshold, *all)
	if err != nil {
		fmt.Fprintln(os.Stderr, "audit-do-not:", err)
		os.Exit(1)
	}
	parts := []string{
		fmt.Sprintf("设计 %d", res.ByCategory["设计"]),
		fmt.Sprintf("流程 %d", res.ByCategory["流程"]),
		fmt.Sprintf("安全 %d", res.ByCategory["安全"]),
	}
	if n := res.ByCategory["未分类"]; n > 0 {
		parts = append(parts, fmt.Sprintf("未分类 %d", n))
	}
	fmt.Printf("audit-do-not: meta %d (%s) | instance %d | README bullets %d\n",
		res.MetaCount, strings.Join(parts, " / "), res.InstanceCount, res.ReadmeCount)
	if len(res.Hints) == 0 {
		fmt.Printf("audit-do-not: OK (0 near-duplicate hints, threshold %.2f)\n", *threshold)
		return
	}
	for i, h := range res.Hints {
		kind := h.Kind
		if kind == "" {
			kind = "lcs"
		}
		fmt.Printf("  [%d] %s %.2f %s <> %s\n      %s\n      %s\n",
			i+1, kind, h.Similarity, entryLabel(h.Left), entryLabel(h.Right),
			shortRunes(h.Left.Text, 160), shortRunes(h.Right.Text, 160))
	}
	fmt.Printf("audit-do-not: %d near-duplicate hint(s), threshold %.2f (review only; use -strict to fail)\n", len(res.Hints), *threshold)
	if *strict {
		os.Exit(1)
	}
}
