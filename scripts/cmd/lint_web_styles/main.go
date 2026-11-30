// lint_web_styles 扫描 apps/web 的源码，禁止裸色值与任意 Tailwind 值。
//
// 契约层负责基础值 / 换色方案 / 属性词汇 / recipe / 对比度；本工具负责实现层不绕过契约：
//   - 禁止十六进制、rgb()/hsl() 字面量；
//   - 禁止任意 Tailwind 值（bg-[#fff]、w-[13px]、text-[var(--x)] 等）；
//   - 只允许引用 semantics 层变量；--primitive-* / --brand-* 是内部层，禁止出现在页面与应用代码；
//     设计系统实现包（design-system / ui-kit）可以引用 --primitive-*，但仍禁止 --brand-*；
//   - 允许 data-[state=open] / aria-[...] 这类行为变体。
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./lint_web_styles -root ../..
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/styles"
)

// Issue 是一处实现层样式违规。
type Issue struct {
	Path    string
	Line    int
	Column  int
	Message string
}

var (
	htmlCommentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
	blockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	lineCommentRe  = regexp.MustCompile(`(?m)//[^\n]*`)
	hexColorRe     = regexp.MustCompile(`(?i)#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})\b`)
	colorFuncRe    = regexp.MustCompile(`(?i)\b(?:rgb|rgba|hsl|hsla)\s*\(`)
	classAttrRe    = regexp.MustCompile(`(?s)\bclass(?:Name)?\s*=\s*["']([^"']*)["']`)
	styleDoubleRe  = regexp.MustCompile(`(?s)\b(?::|v-bind:)?style\s*=\s*"([^"]*)"`)
	styleSingleRe  = regexp.MustCompile(`(?s)\b(?::|v-bind:)?style\s*=\s*'([^']*)'`)
	quotedRe       = regexp.MustCompile(`["'` + "`" + `]([^"'` + "`" + `]*)["'` + "`" + `]`)
	bracketRe      = regexp.MustCompile(`\[[^\]\n]+\]`)
	inlineLengthRe = regexp.MustCompile(`(?i)\b-?\d+(?:\.\d+)?(?:px|rem|em)\b`)
	paletteClassRe = regexp.MustCompile(`\b(?:bg|text|border|ring|outline|fill|stroke|from|via|to|divide|placeholder|accent|caret|decoration)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|brand)-(?:50|100|200|300|400|500|600|700|800|900|950)\b|\b(?:bg|text|border|ring|outline|fill|stroke|from|via|to|divide|placeholder|accent|caret|decoration)-(?:white|black)\b`)
	cssVarRe       = regexp.MustCompile(`var\((--[a-z0-9-]+)`)
)

var allowedClassDirs = map[string]bool{
	"node_modules":      true,
	"dist":              true,
	"coverage":          true,
	".vite":             true,
	"playwright-report": true,
	"test-results":      true,
}

func main() {
	root := flag.String("root", "../..", "repo root")
	flag.Parse()
	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	allowedVars, err := loadAllowedVars(abs)
	if err != nil {
		fail(err)
	}
	issues, err := scanRoot(abs, allowedVars)
	if err != nil {
		fail(err)
	}
	for _, issue := range issues {
		fmt.Fprintf(os.Stderr, "%s:%d:%d: %s\n", issue.Path, issue.Line, issue.Column, issue.Message)
	}
	if len(issues) > 0 {
		fmt.Fprintf(os.Stderr, "lint-web-styles: %d violation(s)\n", len(issues))
		os.Exit(1)
	}
	fmt.Println("lint-web-styles: OK")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "lint-web-styles:", err)
	os.Exit(1)
}

func loadAllowedVars(root string) (map[string]bool, error) {
	doc, err := styles.Load(filepath.Join(root, "contracts/_meta/_styles.yaml"))
	if err != nil {
		return nil, err
	}
	model, issues := styles.Build(doc)
	if len(issues) > 0 {
		return nil, fmt.Errorf("contracts/_meta/_styles.yaml: %d style issue(s)", len(issues))
	}
	out := map[string]bool{}
	for path := range model.Values {
		if !strings.HasPrefix(path, "semantics.") {
			continue
		}
		out[styles.CSSVar(path)] = true
	}
	return out, nil
}

func scanRoot(root string, allowedVars map[string]bool) ([]Issue, error) {
	base := filepath.Join(root, "apps/web")
	var issues []Issue
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if allowedClassDirs[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			rel = path
		}
		if !wantedFile(filepath.ToSlash(rel)) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relRoot, err := filepath.Rel(root, path)
		if err != nil {
			relRoot = path
		}
		issues = append(issues, scanFile(filepath.ToSlash(relRoot), path, string(b), allowedVars)...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Path != issues[j].Path {
			return issues[i].Path < issues[j].Path
		}
		if issues[i].Line != issues[j].Line {
			return issues[i].Line < issues[j].Line
		}
		return issues[i].Column < issues[j].Column
	})
	return issues, nil
}

// internalStylePackage 允许设计系统实现包引用 primitives；页面与应用代码不得引用。
func internalStylePackage(rel string) bool {
	return strings.HasPrefix(rel, "apps/web/packages/design-system/") ||
		strings.HasPrefix(rel, "apps/web/packages/ui-kit/")
}

func wantedFile(rel string) bool {
	if strings.HasPrefix(rel, "packages/design-system/") {
		return false
	}
	if strings.HasPrefix(rel, "packages/api-client/src/generated/") {
		return false
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".vue", ".ts", ".tsx", ".js", ".jsx", ".css":
		return true
	}
	return false
}

func scanFile(rel, path, raw string, allowedVars map[string]bool) []Issue {
	src := stripComments(raw)
	var issues []Issue
	add := func(idx int, message string) {
		line, col := lineColumn(src, idx)
		issues = append(issues, Issue{Path: rel, Line: line, Column: col, Message: message})
	}

	for _, match := range hexColorRe.FindAllStringIndex(src, -1) {
		add(match[0], fmt.Sprintf("hex color %q is not allowed; use a color-role class or CSS variable", src[match[0]:match[1]]))
	}
	for _, match := range colorFuncRe.FindAllStringIndex(src, -1) {
		add(match[0], "rgb()/hsl() literals are not allowed; use a color-role class or CSS variable")
	}
	for _, match := range cssVarRe.FindAllStringSubmatchIndex(src, -1) {
		name := src[match[2]:match[3]]
		if strings.HasPrefix(name, "--brand-") {
			add(match[0], fmt.Sprintf("internal layer variable %q is not allowed in app code; use a semantics token or recipe class", name))
			continue
		}
		if strings.HasPrefix(name, "--primitive-") {
			if !internalStylePackage(rel) {
				add(match[0], fmt.Sprintf("internal layer variable %q is not allowed in app code; use a semantics token or recipe class", name))
			}
			continue
		}
		if allowedVars != nil && !allowedVars[name] {
			add(match[0], fmt.Sprintf("CSS variable %q is not declared in contracts/_meta/_styles.yaml", name))
		}
	}

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".vue":
		for _, match := range classAttrRe.FindAllStringSubmatchIndex(src, -1) {
			checkArbitraryClasses(src, match[2], match[3], add)
			checkPaletteClasses(src, match[2], match[3], add)
		}
		for _, match := range styleDoubleRe.FindAllStringSubmatchIndex(src, -1) {
			checkInlineStyle(src, match[2], match[3], add)
		}
		for _, match := range styleSingleRe.FindAllStringSubmatchIndex(src, -1) {
			checkInlineStyle(src, match[2], match[3], add)
		}
	case ".ts", ".tsx", ".js", ".jsx":
		offset := 0
		for _, line := range strings.SplitAfter(src, "\n") {
			lineStart := offset
			offset += len(line)
			if strings.Contains(line, "style") {
				for _, match := range quotedRe.FindAllStringSubmatchIndex(line, -1) {
					checkInlineStyle(line, match[2], match[3], func(idx int, message string) {
						add(lineStart+idx, message)
					})
				}
			}
			if !strings.Contains(line, "cva(") && !strings.Contains(line, "cn(") && !strings.Contains(line, "clsx(") && !strings.Contains(line, "class:") {
				continue
			}
			for _, match := range quotedRe.FindAllStringSubmatchIndex(line, -1) {
				checkArbitraryClasses(line, match[2], match[3], func(idx int, message string) {
					add(lineStart+idx, message)
				})
				checkPaletteClasses(line, match[2], match[3], func(idx int, message string) {
					add(lineStart+idx, message)
				})
			}
		}
	}
	return issues
}

// checkInlineStyle 禁止在 style / :style 中写绝对长度（px/rem/em）；颜色已由全局扫描捕获。
func checkInlineStyle(src string, start, end int, add func(int, string)) {
	if start < 0 || end > len(src) || start >= end {
		return
	}
	content := src[start:end]
	for _, match := range inlineLengthRe.FindAllStringIndex(content, -1) {
		add(start+match[0], fmt.Sprintf("inline style length %q is not allowed; use a spacing/size value or class", content[match[0]:match[1]]))
	}
}

// checkArbitraryClasses 检查 class 字符串中的任意 Tailwind 值。
func checkArbitraryClasses(src string, start, end int, add func(int, string)) {
	if start < 0 || end > len(src) || start >= end {
		return
	}
	content := src[start:end]
	for _, match := range bracketRe.FindAllStringIndex(content, -1) {
		prefix := content[:match[0]]
		if allowedBracket(prefix) {
			continue
		}
		if variant, ok := arbitraryVariant(prefix, content[match[0]:match[1]]); ok {
			add(start+match[0], fmt.Sprintf("arbitrary Tailwind variant %q is not allowed; use a contract breakpoint or behavior variant", variant))
			continue
		}
		add(start+match[0], fmt.Sprintf("arbitrary Tailwind value %q is not allowed; use a semantic class or recipe class", content[match[0]:match[1]]))
	}
}

// arbitraryVariant 识别常见的任意变体前缀，给出比“任意值”更准确的诊断。
func arbitraryVariant(prefix, bracket string) (string, bool) {
	if strings.HasPrefix(bracket, "[&") {
		return "[&", true
	}
	trimmed := strings.TrimRight(prefix, "-")
	last := trimmed
	if idx := strings.LastIndexAny(trimmed, " :"); idx >= 0 {
		last = trimmed[idx+1:]
	}
	switch last {
	case "min", "max", "supports", "has", "nth", "not", "group", "peer":
		return last, true
	}
	if last == "@" {
		return "@container", true
	}
	return "", false
}

// checkPaletteClasses 禁止绕过语义层直接使用原始色板/默认调色板类。
func checkPaletteClasses(src string, start, end int, add func(int, string)) {
	if start < 0 || end > len(src) || start >= end {
		return
	}
	content := src[start:end]
	for _, match := range paletteClassRe.FindAllStringIndex(content, -1) {
		add(start+match[0], fmt.Sprintf("palette class %q bypasses color roles; use a color-role class", content[match[0]:match[1]]))
	}
}

// allowedBracket 允许 Reka UI / ARIA 的状态变体，例如 data-[state=open]:bg-surface。
func allowedBracket(prefix string) bool {
	prefix = strings.TrimRight(prefix, "-")
	last := prefix
	if idx := strings.LastIndexAny(prefix, " :"); idx >= 0 {
		last = prefix[idx+1:]
	}
	switch last {
	case "data", "aria", "group-data", "peer-data":
		return true
	}
	return false
}

func stripComments(src string) string {
	src = htmlCommentRe.ReplaceAllStringFunc(src, blank)
	src = blockCommentRe.ReplaceAllStringFunc(src, blank)
	src = lineCommentRe.ReplaceAllStringFunc(src, blank)
	return src
}

func blank(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return '\n'
		}
		return ' '
	}, s)
}

func lineColumn(src string, idx int) (int, int) {
	if idx < 0 {
		idx = 0
	}
	if idx > len(src) {
		idx = len(src)
	}
	line := 1 + strings.Count(src[:idx], "\n")
	last := strings.LastIndex(src[:idx], "\n")
	return line, idx - last
}
