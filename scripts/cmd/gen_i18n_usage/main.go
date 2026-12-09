// gen_i18n_usage 扫描 contracts 中的 platform.i18n.* 引用，
// 写回 platform.i18n strings[].used_by（契约文件头 ID + 次数，scenarios 不统计）。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./gen_i18n_usage -root ../..
//	go run ./gen_i18n_usage -root ../.. -check
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "only verify used_by is up to date")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	if *check {
		drift, err := i18nusage.Check(abs)
		if err != nil {
			fail(err)
		}
		if len(drift) > 0 {
			for _, line := range drift {
				fmt.Fprintln(os.Stderr, "i18n usage:", line)
			}
			os.Exit(1)
		}
		fmt.Println("i18n usage: OK")
		return
	}
	changed, err := i18nusage.Sync(abs)
	if err != nil {
		fail(err)
	}
	if changed {
		fmt.Println("updated contracts/platform/i18n/*.yaml")
	} else {
		fmt.Println("i18n usage: up to date")
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-i18n-usage:", err)
	os.Exit(1)
}
