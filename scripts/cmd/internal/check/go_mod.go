// go_mod.go 解析 go.mod 的 module/go/require，供 plug.versions 对账工具链与依赖版本。
package check

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type goModFile struct {
	Module   string
	Go       string
	Requires map[string]string
}

// parseGoMod 解析 go.mod 中的 module、go 指令与全部 require（含 indirect）。
func parseGoMod(file string) (goModFile, error) {
	f, err := os.Open(file)
	if err != nil {
		return goModFile{}, err
	}
	defer f.Close()
	mod := goModFile{Requires: map[string]string{}}
	sc := bufio.NewScanner(f)
	inRequire := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "module "):
			mod.Module = strings.TrimSpace(strings.TrimPrefix(line, "module "))
		case strings.HasPrefix(line, "go "):
			mod.Go = strings.TrimSpace(strings.TrimPrefix(line, "go "))
		case line == "require (":
			inRequire = true
		case inRequire && line == ")":
			inRequire = false
		case strings.HasPrefix(line, "require "):
			rest := strings.Fields(strings.TrimSpace(strings.TrimPrefix(line, "require ")))
			if len(rest) >= 2 {
				mod.Requires[rest[0]] = rest[1]
			}
		case inRequire:
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				mod.Requires[fields[0]] = fields[1]
			}
		}
	}
	if err := sc.Err(); err != nil {
		return mod, err
	}
	return mod, nil
}

func (c *Checker) collectGoMods(allPaths []string) map[string]goModFile {
	mods := map[string]goModFile{}
	for _, p := range allPaths {
		if path.Base(p) != "go.mod" {
			continue
		}
		mod, err := parseGoMod(filepath.Join(c.root, p))
		if err != nil {
			continue
		}
		mods[p] = mod
	}
	return mods
}

func nonEmptyStringList(v any) []string {
	out := make([]string, 0)
	if list, ok := v.([]string); ok {
		for _, s := range list {
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	for _, raw := range asList(v) {
		if s, ok := raw.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}
