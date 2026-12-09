// generrors 从 contracts/platform/errors/*.yaml 生成三端投影：
//   - docs/contracts/generated/errors.md
//   - apps/api/internal/generated/errors_gen.go
//   - apps/web/admin/src/generated/errors.ts
//
// 用法（在 scripts/cmd 下）：
//
//	go run ./gen_errors -root ../..
//	go run ./gen_errors -root ../.. -check
package main

import (
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yourorg/web-seed/scripts/cmd/internal/contractid"
	"gopkg.in/yaml.v3"
)

type wireEntry struct {
	Code      string `yaml:"id"`
	BizCode   int    `yaml:"biz_code"`
	Status    int    `yaml:"status"`
	Retryable bool   `yaml:"retryable"`
	I18n      string `yaml:"i18n"`
	Message   string `yaml:"message"`
}

type internalEntry struct {
	Code      string `yaml:"id"`
	Retryable bool   `yaml:"retryable"`
	LogLevel  string `yaml:"log_level"`
	I18n      string `yaml:"i18n"`
	Message   string `yaml:"message"`
	MapsTo    string `yaml:"maps_to"`
}

type errorFile struct {
	ID             string          `yaml:"id"`
	Summary        string          `yaml:"summary"`
	Errors         []wireEntry     `yaml:"errors"`
	InternalErrors []internalEntry `yaml:"internal_errors"`
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "only verify generated artifacts are up to date")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	wire, internal, err := load(abs)
	if err != nil {
		fail(err)
	}
	files := map[string]string{
		filepath.Join(abs, "docs/contracts/generated/errors.md"):        renderMarkdown(wire, internal),
		filepath.Join(abs, "apps/api/internal/generated/errors_gen.go"): renderGo(wire, internal),
		filepath.Join(abs, "apps/web/admin/src/generated/errors.ts"):    renderTS(wire),
	}
	if *check {
		for path, want := range files {
			old, err := os.ReadFile(path)
			if err != nil {
				fail(err)
			}
			if string(old) != want {
				fail(fmt.Errorf("%s is stale; run make gen-errors", path))
			}
		}
		fmt.Println("errors artifacts: OK")
		return
	}
	for path, data := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fail(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			fail(err)
		}
		fmt.Println("generated", path)
	}
}

func load(root string) ([]wireEntry, []internalEntry, error) {
	dir := filepath.Join(root, "contracts/platform/errors")
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("%s: no error files", dir)
	}
	var wire []wireEntry
	var internal []internalEntry
	seen := map[string]bool{}
	for _, file := range files {
		if filepath.Base(file) == "_base.yaml" {
			continue
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		var doc errorFile
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, entry := range doc.Errors {
			if entry.Code == "" {
				continue
			}
			if seen[entry.Code] {
				return nil, nil, fmt.Errorf("%s: duplicate error code %s", file, entry.Code)
			}
			seen[entry.Code] = true
			wire = append(wire, entry)
		}
		for _, entry := range doc.InternalErrors {
			if entry.Code == "" {
				continue
			}
			if seen[entry.Code] {
				return nil, nil, fmt.Errorf("%s: duplicate error code %s", file, entry.Code)
			}
			seen[entry.Code] = true
			internal = append(internal, entry)
		}
	}
	sort.Slice(wire, func(i, j int) bool {
		if wire[i].BizCode == wire[j].BizCode {
			return wire[i].Code < wire[j].Code
		}
		return wire[i].BizCode < wire[j].BizCode
	})
	sort.Slice(internal, func(i, j int) bool { return internal[i].Code < internal[j].Code })
	messages, err := loadMessages(root)
	if err != nil {
		return nil, nil, err
	}
	for i := range wire {
		short := strings.TrimPrefix(wire[i].I18n, "platform.i18n.strings.")
		msg, ok := messages[short]
		if !ok {
			return nil, nil, fmt.Errorf("%s: i18n %s is missing from platform.i18n.strings", wire[i].Code, wire[i].I18n)
		}
		wire[i].I18n = short
		wire[i].Message = msg
	}
	for i := range internal {
		short := strings.TrimPrefix(internal[i].I18n, "platform.i18n.strings.")
		msg, ok := messages[short]
		if !ok {
			return nil, nil, fmt.Errorf("%s: i18n %s is missing from platform.i18n.strings", internal[i].Code, internal[i].I18n)
		}
		internal[i].I18n = short
		internal[i].Message = msg
	}
	return wire, internal, nil
}

// loadMessages 读取 platform.i18n.strings 的默认 locale 文案。
func loadMessages(root string) (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(root, "contracts/platform/i18n/i18n.yaml"))
	if err != nil {
		return nil, err
	}
	var doc struct {
		DefaultLocale string `yaml:"default_locale"`
		Strings       []struct {
			ID    string `yaml:"id"`
			Texts []struct {
				Locale string `yaml:"locale"`
				Text   string `yaml:"text"`
			} `yaml:"texts"`
		} `yaml:"strings"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	defaultLocale := doc.DefaultLocale
	if defaultLocale == "" {
		defaultLocale = "zh-CN"
	}
	out := map[string]string{}
	for _, item := range doc.Strings {
		for _, text := range item.Texts {
			if text.Locale == defaultLocale {
				out[item.ID] = text.Text
			}
		}
	}
	return out, nil
}

func renderMarkdown(wire []wireEntry, internal []internalEntry) string {
	var b strings.Builder
	b.WriteString("# 错误码\n\n")
	b.WriteString("> 本文件由 `contracts/platform/errors/*.yaml` 生成，禁止手改。生成命令：`make gen-errors`。\n\n")
	b.WriteString("**ID**: `platform.errors`\n\n")
	b.WriteString("## 协议可见错误\n\n")
	b.WriteString("| code | biz_code | status | retryable | i18n | message |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, e := range wire {
		fmt.Fprintf(&b, "| `%s` | %d | %d | %t | `%s` | %s |\n", contractid.ErrorID(e.Code), e.BizCode, e.Status, e.Retryable, e.I18n, escape(e.Message))
	}
	b.WriteString("\n## 仅后端错误\n\n")
	b.WriteString("以下错误不会进入协议响应；边界按 `maps_to` 映射到协议基线，并记录内部 code 与 cause。\n\n")
	b.WriteString("| code | retryable | log_level | maps_to | message |\n")
	b.WriteString("|---|---|---|---|---|\n")
	for _, e := range internal {
		fmt.Fprintf(&b, "| `%s` | %t | %s | `%s` | %s |\n", contractid.ErrorID(e.Code), e.Retryable, e.LogLevel, e.MapsTo, escape(e.Message))
	}
	return b.String()
}

func renderGo(wire []wireEntry, internal []internalEntry) string {
	var b strings.Builder
	b.WriteString("// Code generated by gen-errors from contracts/platform/errors/*.yaml; DO NOT EDIT.\n")
	b.WriteString("package generated\n\n")
	b.WriteString("// ErrorClass 区分协议可见错误与仅后端错误。\n")
	b.WriteString("type ErrorClass string\n\n")
	b.WriteString("const (\n")
	b.WriteString("\tClassWire     ErrorClass = \"wire\"\n")
	b.WriteString("\tClassInternal ErrorClass = \"internal\"\n")
	b.WriteString(")\n\n")
	b.WriteString("// ErrorCode 是错误目录项。\n")
	b.WriteString("type ErrorCode struct {\n")
	b.WriteString("\tClass     ErrorClass\n")
	b.WriteString("\tBizCode   int\n")
	b.WriteString("\tStatus    int\n")
	b.WriteString("\tRetryable bool\n")
	b.WriteString("\tI18n      string\n")
	b.WriteString("\tMessage   string\n")
	b.WriteString("\tMapsTo    string\n")
	b.WriteString("\tLogLevel  string\n")
	b.WriteString("}\n\n")
	b.WriteString("const (\n")
	for _, e := range wire {
		fmt.Fprintf(&b, "\t%s = %q\n", goName(e.Code), contractid.ErrorID(e.Code))
	}
	for _, e := range internal {
		fmt.Fprintf(&b, "\t%s = %q\n", goName(e.Code), contractid.ErrorID(e.Code))
	}
	b.WriteString(")\n\n")
	b.WriteString("// ErrorCatalog 以 platform.errors.<CODE> 为键索引完整错误目录。\n")
	b.WriteString("var ErrorCatalog = map[string]ErrorCode{\n")
	for _, e := range wire {
		fmt.Fprintf(&b, "\t%s: {Class: ClassWire, BizCode: %d, Status: %d, Retryable: %t, I18n: %q, Message: %q},\n",
			goName(e.Code), e.BizCode, e.Status, e.Retryable, e.I18n, e.Message)
	}
	for _, e := range internal {
		fmt.Fprintf(&b, "\t%s: {Class: ClassInternal, Retryable: %t, I18n: %q, Message: %q, MapsTo: %q, LogLevel: %q},\n",
			goName(e.Code), e.Retryable, e.I18n, e.Message, e.MapsTo, e.LogLevel)
	}
	b.WriteString("}\n\n")
	b.WriteString("// LookupError 返回错误目录项。\n")
	b.WriteString("func LookupError(code string) (ErrorCode, bool) {\n")
	b.WriteString("\tentry, ok := ErrorCatalog[code]\n")
	b.WriteString("\treturn entry, ok\n")
	b.WriteString("}\n")
	out, err := format.Source([]byte(b.String()))
	if err != nil {
		fail(fmt.Errorf("format errors_gen.go: %w", err))
	}
	return string(out)
}

func renderTS(wire []wireEntry) string {
	var b strings.Builder
	b.WriteString("// Code generated by gen-errors from contracts/platform/errors/*.yaml; DO NOT EDIT.\n\n")
	b.WriteString("export type ApiError = {\n")
	b.WriteString("  code: string\n")
	b.WriteString("  bizCode: number\n")
	b.WriteString("  i18n: string\n")
	b.WriteString("  message: string\n")
	b.WriteString("  retryable: boolean\n")
	b.WriteString("}\n\n")
	b.WriteString("export const apiErrorsByBizCode: Record<number, ApiError> = {\n")
	for _, e := range wire {
		fmt.Fprintf(&b, "  %d: { code: %q, bizCode: %d, i18n: %q, message: %q, retryable: %t },\n",
			e.BizCode, contractid.ErrorID(e.Code), e.BizCode, e.I18n, e.Message, e.Retryable)
	}
	b.WriteString("}\n\n")
	b.WriteString("export const apiErrorsByCode: Record<string, ApiError> = {\n")
	for _, e := range wire {
		fmt.Fprintf(&b, "  %q: { code: %q, bizCode: %d, i18n: %q, message: %q, retryable: %t },\n",
			contractid.ErrorID(e.Code), contractid.ErrorID(e.Code), e.BizCode, e.I18n, e.Message, e.Retryable)
	}
	b.WriteString("}\n\n")
	b.WriteString("export function apiError(code: string | undefined): ApiError | undefined {\n")
	b.WriteString("  return code ? apiErrorsByCode[code] : undefined\n")
	b.WriteString("}\n")
	return b.String()
}

// goName 把 COMMON_BAD_REQUEST 转成 CommonBadRequest；错误码全局唯一，失败时由 contract-check 拦截。
func goName(code string) string {
	parts := strings.Split(strings.ToLower(code), "_")
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return b.String()
}

func escape(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gen-errors:", err)
	os.Exit(1)
}
