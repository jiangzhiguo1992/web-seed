// gen_flow_closure 把 feature.flows 展开为 operation 级调用闭包。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./gen_flow_closure -root ../..
//	go run ./gen_flow_closure -root ../.. -check
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yourorg/web-seed/scripts/cmd/internal/flowclosure"
	"gopkg.in/yaml.v3"
)

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "only verify the closure is up to date")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	doc, err := flowclosure.Build(abs)
	if err != nil {
		fail(err)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		fail(err)
	}
	if err := enc.Close(); err != nil {
		fail(err)
	}
	target := filepath.Join(abs, "contracts/generated/features/flow-closure.yaml")
	if *check {
		got, err := os.ReadFile(target)
		if err != nil {
			fail(fmt.Errorf("%s: %w (run make gen-flow-closure)", target, err))
		}
		if !bytes.Equal(got, buf.Bytes()) {
			fail(fmt.Errorf("%s is not up to date; run make gen-flow-closure", target))
		}
		fmt.Println("flow-closure: OK")
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fail(err)
	}
	if err := os.WriteFile(target, buf.Bytes(), 0o644); err != nil {
		fail(err)
	}
	fmt.Println("generated", target)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-flow-closure:", err)
	os.Exit(1)
}
