// lint_web_styles 扫描 apps/web 的源码，禁止裸色值与任意 Tailwind 值。
//
// 契约层负责基础值 / 换色方案 / 属性词汇 / recipe / 对比度；本工具负责实现层不绕过契约：
//   - 禁止十六进制、rgb()/hsl() 字面量；
//   - 禁止任意 Tailwind 值（bg-[#fff]、w-[13px]、text-[var(--x)] 等）；
//   - 只允许引用 semantics 层变量；--primitive-* / --brand-* 是内部层，禁止出现在 apps/web 源码；
//   - ui-* 类必须属于 _styles.yaml 生成的封闭词汇；页面实现禁止裸 flex-col / grid-cols-2/3/4；
//   - 扫描 class 属性、cva/cn/clsx 映射与 Vue 绑定表达式；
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
	htmlCommentRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	blockCommentRe  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	lineCommentRe   = regexp.MustCompile(`(?m)//[^\n]*`)
	hexColorRe      = regexp.MustCompile(`(?i)#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})\b`)
	colorFuncRe     = regexp.MustCompile(`(?i)\b(?:rgb|rgba|hsl|hsla)\s*\(`)
	classAttrRe     = regexp.MustCompile(`(?s)\bclass(?:Name)?\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	styleDoubleRe   = regexp.MustCompile(`(?s)\b(?::|v-bind:)?style\s*=\s*"([^"]*)"`)
	styleSingleRe   = regexp.MustCompile(`(?s)\b(?::|v-bind:)?style\s*=\s*'([^']*)'`)
	quotedRe        = regexp.MustCompile(`["'` + "`" + `]([^"'` + "`" + `]*)["'` + "`" + `]`)
	bracketRe       = regexp.MustCompile(`\[[^\]\n]+\]`)
	inlineLengthRe  = regexp.MustCompile(`(?i)\b-?\d+(?:\.\d+)?(?:px|rem|em)\b`)
	paletteClassRe  = regexp.MustCompile(`\b(?:bg|text|border|ring|outline|fill|stroke|from|via|to|divide|placeholder|accent|caret|decoration)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose|brand)-(?:50|100|200|300|400|500|600|700|800|900|950)\b|\b(?:bg|text|border|ring|outline|fill|stroke|from|via|to|divide|placeholder|accent|caret|decoration)-(?:white|black)\b`)
	cssVarRe        = regexp.MustCompile(`var\((--[a-z0-9-]+)`)
	contractClassRe = regexp.MustCompile(`\bui-[a-z][a-z0-9_-]*[a-z0-9_]\b`)
	rawLayoutRe     = regexp.MustCompile(`\b(?:flex-(?:row|col)|grid-cols-[234])\b`)
)

// classVocabulary 是 _styles.yaml 生成的 ui-* 类词汇；未登记的变体/尺寸类会被拒绝。
type classVocabulary struct {
	widgets  map[string]map[string]bool
	controls map[string]bool
	renders  map[string]bool
	texts    map[string]bool
}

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
	vocab, err := loadClassVocabulary(abs)
	if err != nil {
		fail(err)
	}
	issues, err := scanRoot(abs, allowedVars, vocab)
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
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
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

// loadClassVocabulary 从 _styles.yaml 推导实际生成的 ui-* 类：
// widget 基础类、有样式的 variant/size 类、control/render/text 类。
func loadClassVocabulary(root string) (*classVocabulary, error) {
	doc, err := styles.LoadWithWidgets(filepath.Join(root, "contracts/_meta/_styles.yaml"), filepath.Join(root, "contracts/_meta/_widgets.yaml"))
	if err != nil {
		return nil, err
	}
	if _, issues := styles.Build(doc); len(issues) > 0 {
		return nil, fmt.Errorf("contracts/_meta/_styles.yaml: %d style issue(s)", len(issues))
	}
	vocab := &classVocabulary{
		widgets:  map[string]map[string]bool{},
		controls: map[string]bool{},
		renders:  map[string]bool{},
		texts:    map[string]bool{},
	}
	pageWidgets := doc.PageWidgets()
	for _, group := range doc.WidgetGroups() {
		for name, raw := range group {
			if pageWidgets[name] == nil {
				continue
			}
			node, _ := raw.(map[string]any)
			// default 变体始终作为显式默认标记允许，即使没有额外 CSS。
			allowed := map[string]bool{"default": true}
			for variant, rawVariant := range mapValue(node["variants"]) {
				if strings.HasPrefix(variant, "$") {
					continue
				}
				vnode := mapValue(rawVariant)
				if nonMetaKeys(mapValue(vnode["properties"])) ||
					nonMetaKeys(mapValue(vnode["states"])) ||
					nonMetaKeys(mapValue(node["focus"])) ||
					nonMetaKeys(mapValue(node["disabled"])) ||
					nonMetaKeys(mapValue(node["loading"])) {
					allowed[variant] = true
				}
			}
			for size, rawSize := range mapValue(node["sizes"]) {
				if !strings.HasPrefix(size, "$") && nonMetaKeys(mapValue(rawSize)) {
					allowed[size] = true
				}
			}
			for _, rawPart := range mapValue(node["parts"]) {
				for size, rawSize := range mapValue(mapValue(rawPart)["sizes"]) {
					if !strings.HasPrefix(size, "$") && nonMetaKeys(mapValue(rawSize)) {
						allowed[size] = true
					}
				}
			}
			vocab.widgets[name] = allowed
		}
	}
	for name := range doc.FieldControls() {
		if !strings.HasPrefix(name, "$") {
			vocab.controls[name] = true
		}
	}
	for name := range doc.FieldRenders() {
		if !strings.HasPrefix(name, "$") {
			vocab.renders[name] = true
		}
	}
	for name := range doc.Typography {
		if !strings.HasPrefix(name, "$") {
			vocab.texts[name] = true
		}
	}
	return vocab, nil
}

func mapValue(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func nonMetaKeys(m map[string]any) bool {
	for key := range m {
		if !strings.HasPrefix(key, "$") {
			return true
		}
	}
	return false
}

func scanRoot(root string, allowedVars map[string]bool, vocab *classVocabulary) ([]Issue, error) {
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
		issues = append(issues, scanFile(filepath.ToSlash(relRoot), path, string(b), allowedVars, vocab)...)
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

func scanFile(rel, path, raw string, allowedVars map[string]bool, vocab *classVocabulary) []Issue {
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
			add(match[0], fmt.Sprintf("internal layer variable %q is not allowed in app code; use a semantics token or recipe class", name))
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
			start, end := classAttrContent(match)
			checkArbitraryClasses(src, start, end, add)
			checkPaletteClasses(src, start, end, add)
			if pageLayoutSource(rel) {
				checkRawLayoutClasses(src, start, end, add)
			}
			checkContractClasses(src, start, end, add, vocab)
		}
		for _, match := range styleDoubleRe.FindAllStringSubmatchIndex(src, -1) {
			checkInlineStyle(src, match[2], match[3], add)
		}
		for _, match := range styleSingleRe.FindAllStringSubmatchIndex(src, -1) {
			checkInlineStyle(src, match[2], match[3], add)
		}
		scanClassLikeStrings(src, rel, add, vocab, true)
	case ".ts", ".tsx", ".js", ".jsx":
		scanInlineStyleStrings(src, add)
		scanClassLikeStrings(src, rel, add, vocab, false)
	}
	return issues
}

// classAttrContent 返回 class 属性值在源码中的区间；双引号与单引号二者取其一。
func classAttrContent(match []int) (int, int) {
	if match[2] >= 0 {
		return match[2], match[3]
	}
	return match[4], match[5]
}

// scanInlineStyleStrings 扫描 TS 中可能承载 style 字符串的引号内容。
func scanInlineStyleStrings(src string, add func(int, string)) {
	offset := 0
	for _, line := range strings.SplitAfter(src, "\n") {
		lineStart := offset
		offset += len(line)
		if !strings.Contains(line, "style") {
			continue
		}
		for _, match := range quotedRe.FindAllStringSubmatchIndex(line, -1) {
			checkInlineStyle(line, match[2], match[3], func(idx int, message string) {
				add(lineStart+idx, message)
			})
		}
	}
}

// scanClassLikeStrings 扫描 cva/cn/clsx/class: 行内的引号类名；.vue 还需覆盖
// <script> 里的 cva 映射，因此传入 skipClassAttrs=true 避免与 class 属性重复报告。
func scanClassLikeStrings(src, rel string, add func(int, string), vocab *classVocabulary, skipClassAttrs bool) {
	offset := 0
	for _, line := range strings.SplitAfter(src, "\n") {
		lineStart := offset
		offset += len(line)
		if skipClassAttrs && (strings.Contains(line, "class=") || strings.Contains(line, ":class=")) {
			continue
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
			if pageLayoutSource(rel) {
				checkRawLayoutClasses(line, match[2], match[3], func(idx int, message string) {
					add(lineStart+idx, message)
				})
			}
			checkContractClasses(line, match[2], match[3], func(idx int, message string) {
				add(lineStart+idx, message)
			}, vocab)
		}
	}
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
	if strings.ContainsAny(content, "\"'`") {
		for _, match := range quotedRe.FindAllStringSubmatchIndex(content, -1) {
			checkArbitraryClasses(content, match[2], match[3], func(idx int, message string) {
				add(start+idx, message)
			})
		}
		return
	}
	trimmed := strings.TrimSpace(content)
	if (strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]")) ||
		(strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")) {
		return
	}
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

// pageLayoutSource 限定裸布局禁令只作用于页面实现；ui-kit 内部布局可以用工具类。
func pageLayoutSource(rel string) bool {
	return strings.HasPrefix(rel, "apps/web/admin/src/")
}

// checkRawLayoutClasses 禁止页面实现用裸 Tailwind 方向/列数工具绕过 flex/grid 变体：
// 只拦截契约已声明等价变体的值（flex row/column、grid-cols-2/3/4），避免把契约未覆盖的布局也判错。
func checkRawLayoutClasses(src string, start, end int, add func(int, string)) {
	if start < 0 || end > len(src) || start >= end {
		return
	}
	content := src[start:end]
	for _, match := range rawLayoutRe.FindAllStringIndex(content, -1) {
		token := content[match[0]:match[1]]
		if strings.HasPrefix(token, "flex-") {
			add(start+match[0], fmt.Sprintf("raw flex direction %q bypasses the flex variant; use ui-flex--row/column", token))
			continue
		}
		add(start+match[0], fmt.Sprintf("raw grid columns %q bypasses the grid variant; use ui-grid--two/three/four", token))
	}
}

// checkContractClasses 校验 ui-* 类是否属于契约生成的封闭词汇；未知 base 视为自定义组件类。
func checkContractClasses(src string, start, end int, add func(int, string), vocab *classVocabulary) {
	if vocab == nil || start < 0 || end > len(src) || start >= end {
		return
	}
	content := src[start:end]
	for _, match := range contractClassRe.FindAllStringIndex(content, -1) {
		token := content[match[0]:match[1]]
		if message, bad := vocab.violation(token); bad {
			add(start+match[0], message)
		}
	}
}

func (v *classVocabulary) violation(token string) (string, bool) {
	rest := strings.TrimPrefix(token, "ui-")
	if name, ok := strings.CutPrefix(rest, "text-"); ok && !strings.HasPrefix(name, "-") {
		if !v.texts[name] {
			return fmt.Sprintf("text style class %q is not declared in semantics.typography", token), true
		}
		return "", false
	}
	if name, ok := strings.CutPrefix(rest, "render-"); ok {
		if !v.renders[name] {
			return fmt.Sprintf("render class %q is not declared in _widgets.display field renders", token), true
		}
		return "", false
	}
	base, suffix, hasSuffix := strings.Cut(rest, "--")
	if v.controls[base] {
		if hasSuffix {
			return fmt.Sprintf("control class %q must not carry a variant/size suffix", token), true
		}
		return "", false
	}
	if allowed, ok := v.widgets[base]; ok {
		if hasSuffix && !allowed[suffix] {
			return fmt.Sprintf("class %q uses a variant/size not declared for widget %q", token, base), true
		}
		return "", false
	}
	return "", false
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
