// Package skeleton 计算 kind=contract 代码文件的骨架摘要。
// 骨架只覆盖契约固定的“外壳”（Go 的 package 与导出声明签名、TS 的 export 声明、Vue 的 contract-id 锚点），
// 函数体、内部 helper、import 等由 AI 填充，不计入摘要；AI 改动外壳会让 make contract-check 失败。
package skeleton

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Supported 报告该文件是否属于可提取代码骨架的源文件类型。
func Supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go", ".ts", ".vue":
		return true
	}
	return false
}

// Digest 返回文件的骨架摘要（sha256:<hex>）。不支持的扩展名返回空串。
func Digest(path string, body []byte) (string, error) {
	if !Supported(path) {
		return "", nil
	}
	var (
		lines []string
		err   error
	)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		lines, err = goLines(body)
	case ".ts":
		lines = tsLines(body)
	case ".vue":
		lines = vueLines(body)
	}
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func goLines(body []byte) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "skeleton.go", body, 0)
	if err != nil {
		return nil, err
	}
	packageLine := "package " + file.Name.Name
	var decls []string
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if !s.Name.IsExported() {
						continue
					}
					var typeBuf bytes.Buffer
					if err := printer.Fprint(&typeBuf, fset, s.Type); err != nil {
						return nil, err
					}
					params := ""
					if s.TypeParams != nil {
						params = fieldListText(fset, s.TypeParams)
					}
					decls = append(decls, fmt.Sprintf("type %s%s %s", s.Name.Name, params, collapse(typeBuf.String())))
				case *ast.ValueSpec:
					typeText := ""
					if s.Type != nil {
						var b bytes.Buffer
						if err := printer.Fprint(&b, fset, s.Type); err != nil {
							return nil, err
						}
						typeText = " " + collapse(b.String())
					}
					for _, name := range s.Names {
						if name.IsExported() {
							decls = append(decls, d.Tok.String()+" "+name.Name+typeText)
						}
					}
				}
			}
		case *ast.FuncDecl:
			if !d.Name.IsExported() {
				continue
			}
			var b bytes.Buffer
			if err := printer.Fprint(&b, fset, d.Type); err != nil {
				return nil, err
			}
			sig := collapse(b.String())
			sig = strings.TrimPrefix(sig, "func")
			prefix := "func "
			if d.Recv != nil && len(d.Recv.List) > 0 {
				var rb bytes.Buffer
				if err := printer.Fprint(&rb, fset, d.Recv.List[0].Type); err != nil {
					return nil, err
				}
				prefix = "func (" + collapse(rb.String()) + ") "
			}
			decls = append(decls, prefix+d.Name.Name+sig)
		}
	}
	// 声明顺序不是骨架：排序后只比较声明集合，允许 AI 重排文件结构。
	sort.Strings(decls)
	return append([]string{packageLine}, decls...), nil
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func fieldListText(fset *token.FileSet, list *ast.FieldList) string {
	if list == nil {
		return ""
	}
	var parts []string
	for _, field := range list.List {
		var b bytes.Buffer
		if err := printer.Fprint(&b, fset, field.Type); err != nil {
			continue
		}
		text := collapse(b.String())
		if len(field.Names) > 0 {
			names := make([]string, 0, len(field.Names))
			for _, n := range field.Names {
				names = append(names, n.Name)
			}
			parts = append(parts, strings.Join(names, ", ")+" "+text)
		} else {
			parts = append(parts, text)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// tsLines 提取 TS 的导出骨架：
//   - interface / enum / type 捕获完整声明块（含成员），字段/类型改动会改变摘要；
//   - function / class 只捕获签名头部（到 body 的 { 为止），函数体/方法体仍可自由实现；
//   - const / let / var 只捕获名字与类型标注（到 = 为止），初始值留给实现；
//   - export {..} from / export * from 捕获整条语句，多行列表不会漏。
//
// 注释不参与摘要，空白折叠后比较，导出块排序后再哈希，避免格式化和重排造成误报。
func tsLines(body []byte) []string {
	src := stripTSComments(string(body))
	re := regexp.MustCompile(`(?m)^[ \t]*export\b`)
	var blocks []string
	for _, loc := range re.FindAllStringIndex(src, -1) {
		start := loc[0]
		for start < len(src) && (src[start] == ' ' || src[start] == '\t') {
			start++
		}
		end := tsExportEnd(src, start)
		if end <= start {
			continue
		}
		block := collapse(strings.TrimSpace(src[start:end]))
		if block != "" {
			blocks = append(blocks, block)
		}
	}
	sort.Strings(blocks)
	return blocks
}

// stripTSComments 去掉 // 与 /* */ 注释，保留字符串字面量和换行（只用于骨架文本，不追求完整 TS 词法）。
func stripTSComments(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); {
		c := src[i]
		if c == '\'' || c == '"' || c == '`' {
			j := skipTSString(src, i)
			b.WriteString(src[i:j])
			i = j
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				break
			}
			i += j
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			j := strings.Index(src[i+2:], "*/")
			if j < 0 {
				break
			}
			b.WriteByte(' ')
			i += 2 + j + 2
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func skipTSString(src string, i int) int {
	quote := src[i]
	i++
	for i < len(src) {
		if src[i] == '\\' {
			i += 2
			continue
		}
		if src[i] == quote {
			return i + 1
		}
		i++
	}
	return i
}

func tsExportEnd(src string, start int) int {
	kw := tsExportKeyword(src[start:])
	switch kw {
	case "interface", "enum", "type":
		if open := findTSTopLevelChar(src, start, '{', true); open >= 0 {
			if close := matchTSBrace(src, open); close >= 0 {
				return close + 1
			}
		}
		return tsLineEnd(src, start)
	case "class", "function":
		if open := findTSTopLevelChar(src, start, '{', true); open >= 0 {
			return open
		}
		return tsLineEnd(src, start)
	case "var":
		if eq := findTSTopLevelChar(src, start, '=', false); eq >= 0 {
			// 导出的对象/数组字面量是契约数据表（如路由表），整体锁为骨架；
			// 普通初始值（数字、new 表达式、箭头函数）仍属实现，只锁声明头。
			rest := strings.TrimLeft(src[eq+1:], " \t\r\n")
			if strings.HasPrefix(rest, "{") {
				open := eq + 1 + len(src[eq+1:]) - len(rest)
				if close := matchTSBrace(src, open); close >= 0 {
					return close + 1
				}
			}
			if strings.HasPrefix(rest, "[") {
				open := eq + 1 + len(src[eq+1:]) - len(rest)
				if close := matchTSBracket(src, open); close >= 0 {
					return close + 1
				}
			}
			return eq
		}
		return tsLineEnd(src, start)
	case "list":
		if open := findTSTopLevelChar(src, start, '{', false); open >= 0 {
			if close := matchTSBrace(src, open); close >= 0 {
				return tsLineEnd(src, close+1)
			}
		}
		return tsLineEnd(src, start)
	default:
		return tsLineEnd(src, start)
	}
}

// tsExportKeyword 读取 export 之后的关键字，归一化为 interface/enum/type/class/function/var/list。
func tsExportKeyword(s string) string {
	rest := strings.TrimSpace(strings.TrimPrefix(s, "export"))
	for _, prefix := range []string{"default ", "declare "} {
		if strings.HasPrefix(rest, prefix) {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, prefix))
		}
	}
	if strings.HasPrefix(rest, "async ") {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "async "))
	}
	if strings.HasPrefix(rest, "abstract ") {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "abstract "))
	}
	switch {
	case strings.HasPrefix(rest, "interface "), strings.HasPrefix(rest, "interface\t"):
		return "interface"
	case strings.HasPrefix(rest, "enum "):
		return "enum"
	case strings.HasPrefix(rest, "type "):
		return "type"
	case strings.HasPrefix(rest, "class "):
		return "class"
	case strings.HasPrefix(rest, "function "), strings.HasPrefix(rest, "function("):
		return "function"
	case strings.HasPrefix(rest, "const "), strings.HasPrefix(rest, "let "), strings.HasPrefix(rest, "var "):
		return "var"
	case strings.HasPrefix(rest, "{"):
		return "list"
	case strings.HasPrefix(rest, "*"):
		return "list"
	}
	return ""
}

func tsLineEnd(src string, i int) int {
	for i < len(src) && src[i] != '\n' && src[i] != ';' {
		i++
	}
	return i
}

// findTSTopLevelChar 在字符串之外查找声明顶层的字符 want。
// 它会跳过括号/方括号/花括号与（trackAngle 时）函数/类泛型参数里的内容；
// 到顶层换行或分号仍未找到时返回 -1，避免把下一条声明吞进来。
func findTSTopLevelChar(src string, start int, want byte, trackAngle bool) int {
	paren, bracket, brace, angle := 0, 0, 0, 0
	prevNonSpace := byte(0)
	for i := start; i < len(src); {
		c := src[i]
		if c == '\'' || c == '"' || c == '`' {
			i = skipTSString(src, i)
			prevNonSpace = c
			continue
		}
		if trackAngle && c == '<' && paren == 0 && bracket == 0 && brace == 0 {
			angle++
			i++
			prevNonSpace = c
			continue
		}
		if trackAngle && c == '>' && angle > 0 && prevNonSpace != '=' {
			angle--
			i++
			prevNonSpace = c
			continue
		}
		if paren == 0 && bracket == 0 && brace == 0 && angle == 0 && c == want {
			return i
		}
		switch c {
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case '[':
			bracket++
		case ']':
			if bracket > 0 {
				bracket--
			}
		case '{':
			brace++
		case '}':
			if brace > 0 {
				brace--
			}
		}
		if c == '\n' || c == ';' {
			if paren == 0 && bracket == 0 && brace == 0 && angle == 0 {
				if c == ';' {
					return -1
				}
				// 未找到目标已到顶层换行；允许返回 -1 让调用方各自回退。
				return -1
			}
		}
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			prevNonSpace = c
		}
		i++
	}
	return -1
}

func matchTSBrace(src string, open int) int {
	depth := 0
	for i := open; i < len(src); {
		c := src[i]
		if c == '\'' || c == '"' || c == '`' {
			i = skipTSString(src, i)
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return -1
}

func matchTSBracket(src string, open int) int {
	depth := 0
	for i := open; i < len(src); {
		c := src[i]
		if c == '\'' || c == '"' || c == '`' {
			i = skipTSString(src, i)
			continue
		}
		switch c {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return -1
}

var vueContractID = regexp.MustCompile(`contract-id\s*=\s*["']([^"']+)["']`)

func vueLines(body []byte) []string {
	var lines []string
	for _, m := range vueContractID.FindAllStringSubmatch(string(body), -1) {
		lines = append(lines, "contract-id="+m[1])
	}
	sort.Strings(lines)
	return lines
}
