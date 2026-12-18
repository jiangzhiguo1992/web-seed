// contract_check 是契约校验命令入口。
//
// 结构校验在 internal/check；OpenAPI 投影由 gen_openapi 构建并校验（make gen / gen-check 覆盖）。
// 命令层只负责 flag、root、输出与 contracts/generated 迁移拒绝。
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
		fmt.Fprintln(os.Stderr, "contract-check:", err)
		os.Exit(1)
	}
	errs := check.Run(abs)
	errs = append(errs, validateNoGeneratedDir(abs)...)
	if len(errs) > 0 {
		fmt.Fprintf(os.Stderr, "contract-check: FAILED (%d error(s))\n", len(errs))
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "  -", e)
		}
		os.Exit(1)
	}
	fmt.Println("contract-check: OK")
}

func validateNoGeneratedDir(root string) []string {
	if _, err := os.Stat(filepath.Join(root, "contracts", "generated")); err == nil {
		return []string{"[schema.generated-dir] contracts/generated must not exist; projections live in apps/build/contracts/ (see docs/adr/0023-contract-projections-outside-contracts.md)"}
	}
	return nil
}
