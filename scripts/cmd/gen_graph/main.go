// gengraph 计算并写回 table/entity 的 used_by，以及 HTTP 码表的模块键与区间，
// 并生成 platform.configs 参数消费血缘 docs/contracts/generated/lineage.md。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./gen_graph -root ../..
//	go run ./gen_graph -root ../.. -check
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/graph"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "only verify used_by is up to date")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	snap, err := graph.Compute(abs)
	if err != nil {
		fail(err)
	}
	if *check {
		httpDrift, err := graph.CheckHTTPResponseModules(abs)
		if err != nil {
			fail(err)
		}
		if len(httpDrift) > 0 {
			reportDrift(httpDrift)
		}
		drift, err := snap.Check(abs)
		if err != nil {
			fail(err)
		}
		if len(drift) > 0 {
			reportDrift(drift)
		}
		if err := snap.AddEnums(abs); err != nil {
			fail(err)
		}
		drift, err = snap.Check(abs)
		if err != nil {
			fail(err)
		}
		if len(drift) > 0 {
			reportDrift(drift)
		}
		lineageDrift, err := snap.CheckConfigLineage(abs)
		if err != nil {
			fail(err)
		}
		if len(lineageDrift) > 0 {
			reportDrift(lineageDrift)
		}
		fmt.Println("used_by: OK")
		return
	}
	httpChanged, err := graph.SyncHTTPResponseModules(abs)
	if err != nil {
		fail(err)
	}
	written, err := snap.Write(abs)
	if err != nil {
		fail(err)
	}
	var changed []string
	if httpChanged {
		changed = append(changed, "contracts/platform/protocol/http/response.yaml")
	}
	changed = append(changed, written...)
	lineageChanged, err := snap.WriteConfigLineage(abs)
	if err != nil {
		fail(err)
	}
	if lineageChanged {
		changed = append(changed, graph.ConfigLineageFile)
	}
	if err := snap.AddEnums(abs); err != nil {
		fail(err)
	}
	enumChanged, err := snap.Write(abs)
	if err != nil {
		fail(err)
	}
	changed = append(changed, enumChanged...)
	changed = uniqueStrings(changed)
	if len(changed) == 0 {
		fmt.Println("used_by: up to date")
		return
	}
	for _, f := range changed {
		fmt.Println("updated", f)
	}
}

// uniqueStrings 按首次出现顺序去重，避免两次 Write 重复报告同一文件。
func uniqueStrings(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func reportDrift(drift []string) {
	for _, d := range drift {
		fmt.Fprintln(os.Stderr, "graph drift:", d)
	}
	os.Exit(1)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-graph:", err)
	os.Exit(1)
}
