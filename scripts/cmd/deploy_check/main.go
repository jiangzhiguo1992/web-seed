// deploy_check 静态校验部署资产：Dockerfile 构建上下文注释与 COPY 源路径存在性。
//
// 用法：
//
//	go run ./deploy_check -root ../..
//
// 实际的 compose config 与 docker build 由 scripts/check-deploys.sh 执行。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var contextCommentRe = regexp.MustCompile(`^#\s*构建上下文[:：]\s*(\S+)`)

func main() {
	root := flag.String("root", "../..", "repo root")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "deploy-check:", err)
		os.Exit(1)
	}
	errs := run(abs)
	if len(errs) > 0 {
		fmt.Fprintf(os.Stderr, "deploy-check: FAILED (%d error(s))\n", len(errs))
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "  -", e)
		}
		os.Exit(1)
	}
	fmt.Println("deploy-check: OK")
}

func run(root string) []string {
	var errs []string
	for _, rel := range []string{
		"deploys/compose.yaml", "deploys/api/Dockerfile", "deploys/web/Dockerfile",
		"apps/api/.dockerignore", "apps/web/.dockerignore",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			errs = append(errs, "missing deploy asset "+rel)
		}
	}
	for _, rel := range []string{"compose.yaml", "Dockerfile", ".dockerignore", "node_modules", "apps/api/Dockerfile", "apps/web/admin/Dockerfile"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			errs = append(errs, "forbidden root/app deploy artifact still exists: "+rel)
		}
	}
	for _, rel := range []string{"deploys/api/Dockerfile", "deploys/web/Dockerfile"} {
		errs = append(errs, checkDockerfile(root, rel)...)
	}
	sort.Strings(errs)
	return errs
}

func checkDockerfile(root, rel string) []string {
	var errs []string
	f, err := os.Open(filepath.Join(root, rel))
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", rel, err)}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	context := ""
	first := true
	var logical strings.Builder
	var instructions []string
	for sc.Scan() {
		raw := sc.Text()
		if first {
			first = false
			if m := contextCommentRe.FindStringSubmatch(strings.TrimSpace(raw)); len(m) > 1 {
				context = m[1]
			}
		}
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasSuffix(line, "\\") {
			logical.WriteString(strings.TrimSuffix(line, "\\") + " ")
			continue
		}
		logical.WriteString(line)
		instructions = append(instructions, strings.TrimSpace(logical.String()))
		logical.Reset()
	}
	if strings.TrimSpace(logical.String()) != "" {
		instructions = append(instructions, strings.TrimSpace(logical.String()))
	}
	if context == "" {
		errs = append(errs, fmt.Sprintf("%s: missing header comment '# 构建上下文：<repo-relative-path>'", rel))
		return errs
	}
	contextAbs := filepath.Join(root, filepath.FromSlash(context))
	if info, err := os.Stat(contextAbs); err != nil || !info.IsDir() {
		errs = append(errs, fmt.Sprintf("%s: build context %s is not a directory", rel, context))
		return errs
	}
	for _, instr := range instructions {
		fields := strings.Fields(instr)
		if len(fields) == 0 {
			continue
		}
		op := strings.ToUpper(fields[0])
		if op != "COPY" && op != "ADD" {
			continue
		}
		args := fields[1:]
		fromStage := false
		sources := make([]string, 0)
		for _, arg := range args {
			if strings.HasPrefix(arg, "--from=") {
				fromStage = true
				continue
			}
			if strings.HasPrefix(arg, "--") {
				continue
			}
			sources = append(sources, strings.Trim(arg, `"`))
		}
		if fromStage || len(sources) < 2 {
			continue
		}
		for _, src := range sources[:len(sources)-1] {
			if src == "." || src == "./" {
				continue
			}
			if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
				continue
			}
			pattern := filepath.Join(contextAbs, filepath.FromSlash(strings.TrimPrefix(src, "/")))
			matches, _ := filepath.Glob(pattern)
			if len(matches) == 0 {
				if _, err := os.Stat(pattern); err != nil {
					errs = append(errs, fmt.Sprintf("%s: COPY source %q does not exist in build context %s", rel, src, context))
				}
			}
		}
	}
	return errs
}
