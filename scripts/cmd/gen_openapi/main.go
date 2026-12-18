// gen_openapi 把 OpenAPI 投影物写入构建目录；不提供 -check，产物不入库。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/yourorg/web-seed/scripts/cmd/internal/openapibuild"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	outDir := flag.String("out", "apps/build/contracts", "output directory, relative to repo root")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	specs, err := openapibuild.Build(abs)
	if err != nil {
		fail(err)
	}
	out := *outDir
	if !filepath.IsAbs(out) {
		out = filepath.Join(abs, out)
	}
	if err := writeSpecs(out, specs); err != nil {
		fail(err)
	}
}

// writeSpecs 写入 openapi/<app>.yaml，并删除已不在 project.yaml 中的旧 spec。
func writeSpecs(out string, specs map[string][]byte) error {
	specDir := filepath.Join(out, "openapi")
	if err := os.MkdirAll(specDir, 0o755); err != nil {
		return err
	}
	existing, err := filepath.Glob(filepath.Join(specDir, "*.yaml"))
	if err != nil {
		return err
	}
	for _, file := range existing {
		rel := filepath.Join("openapi", filepath.Base(file))
		if _, ok := specs[rel]; !ok {
			if err := os.Remove(file); err != nil {
				return err
			}
			fmt.Println("removed", file)
		}
	}
	for _, path := range sortedKeys(specs) {
		target := filepath.Join(out, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, specs[path], 0o644); err != nil {
			return err
		}
		fmt.Println("generated", target)
	}
	return nil
}

func sortedKeys(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-openapi:", err)
	os.Exit(1)
}
