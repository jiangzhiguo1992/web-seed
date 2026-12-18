// generrors 从 contracts/platform/errors/*.yaml 生成三端投影：
//   - docs/contracts/generated/errors.md
//   - apps/api/internal/generated/errors_gen.go
//   - apps/web/admin/src/generated/errors.ts
//
// HTTP code 映射来自 contracts/platform/protocol/http/response.yaml，
// 文案来自 contracts/platform/i18n/*.yaml。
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
	"github.com/yourorg/web-seed/scripts/cmd/internal/i18nusage"
	openapispec "github.com/yourorg/web-seed/scripts/cmd/internal/spec"
	"go.yaml.in/yaml/v4"
)

type wireEntry struct {
	Module  string
	Code    string
	BizCode int
	Status  int
	I18n    string
	Message string
}

type frontendEntry struct {
	Module  string
	Code    string
	I18n    string
	Message string
}

type backendEntry struct {
	Module   string
	Code     string
	LogLevel string
	Message  string
	// Wire 是该 backend 错误在边界转换到的 wire 错误；没有转换目标时为空（仅异步/日志错误）。
	Wire string
}

type errorEntry struct {
	Code     string `yaml:"id"`
	Kind     string `yaml:"kind"`
	I18n     string `yaml:"i18n"`
	LogLevel string `yaml:"log_level"`
	Message  string `yaml:"message"`
}

type errorFile struct {
	ID      string       `yaml:"id"`
	Summary string       `yaml:"summary"`
	Errors  []errorEntry `yaml:"errors"`
}

func main() {
	root := flag.String("root", "../..", "repo root")
	check := flag.Bool("check", false, "only verify generated artifacts are up to date")
	flag.Parse()

	abs, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	wire, frontend, backend, err := load(abs)
	if err != nil {
		fail(err)
	}
	files := map[string]string{
		filepath.Join(abs, "docs/contracts/generated/errors.md"):        renderMarkdown(wire, frontend, backend),
		filepath.Join(abs, "apps/api/internal/generated/errors_gen.go"): renderGo(wire, frontend, backend),
		filepath.Join(abs, "apps/web/admin/src/generated/errors.ts"):    renderTS(wire, frontend),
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

// errorFileModule 把错误文件名映射为全路径 ID 的模块段：_base.yaml → base。
func errorFileModule(file string) string {
	stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if stem == "_base" {
		return "base"
	}
	return stem
}

func load(root string) ([]wireEntry, []frontendEntry, []backendEntry, error) {
	policy, err := openapispec.LoadHTTPPolicy(root)
	if err != nil {
		return nil, nil, nil, err
	}
	catalog, err := i18nusage.Load(root)
	if err != nil {
		return nil, nil, nil, err
	}
	dir := filepath.Join(root, "contracts/platform/errors")
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, nil, nil, err
	}
	if len(files) == 0 {
		return nil, nil, nil, fmt.Errorf("%s: no error files", dir)
	}
	var wire []wireEntry
	var frontend []frontendEntry
	var backend []backendEntry
	seen := map[string]bool{}
	backendWire, err := loadWireMappings(root, policy)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, nil, err
		}
		var doc errorFile
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, nil, nil, fmt.Errorf("%s: %w", file, err)
		}
		module := errorFileModule(file)
		for _, entry := range doc.Errors {
			if entry.Code == "" {
				continue
			}
			if seen[entry.Code] {
				return nil, nil, nil, fmt.Errorf("%s: duplicate error code %s", file, entry.Code)
			}
			seen[entry.Code] = true
			full := contractid.ErrorID(module, entry.Code)
			loadText := func() (string, error) {
				message := catalog.Texts[entry.I18n][catalog.DefaultLocale]
				if message == "" {
					return "", fmt.Errorf("%s: error %s i18n %s has no default-locale text", file, full, entry.I18n)
				}
				return message, nil
			}
			switch entry.Kind {
			case "wire":
				mapping, mapped := policy.ErrorCodes.Errors[full]
				message, err := loadText()
				if err != nil {
					return nil, nil, nil, err
				}
				item := wireEntry{Module: module, Code: entry.Code, I18n: entry.I18n, Message: message}
				if mapped {
					item.BizCode = mapping.Code
					item.Status = mapping.Status
				}
				wire = append(wire, item)
			case "frontend":
				message, err := loadText()
				if err != nil {
					return nil, nil, nil, err
				}
				frontend = append(frontend, frontendEntry{Module: module, Code: entry.Code, I18n: entry.I18n, Message: message})
			case "backend":
				backend = append(backend, backendEntry{
					Module:   module,
					Code:     entry.Code,
					LogLevel: entry.LogLevel,
					Message:  entry.Message,
					Wire:     backendWire[full],
				})
			default:
				return nil, nil, nil, fmt.Errorf("%s: error %s has unknown kind %q", file, entry.Code, entry.Kind)
			}
		}
	}
	sort.Slice(wire, func(i, j int) bool {
		if wire[i].BizCode == wire[j].BizCode {
			return wire[i].Code < wire[j].Code
		}
		return wire[i].BizCode < wire[j].BizCode
	})
	sort.Slice(frontend, func(i, j int) bool { return frontend[i].Code < frontend[j].Code })
	sort.Slice(backend, func(i, j int) bool { return backend[i].Code < backend[j].Code })
	return wire, frontend, backend, nil
}

// loadWireMappings 汇总平台级的 backend → wire 转换。
// 同一 backend 错误只能映射到一个 wire 错误；冲突时直接失败，避免运行时映射不确定。
func loadWireMappings(root string, policy openapispec.HTTPPolicy) (map[string]string, error) {
	out := map[string]string{}
	add := func(wire, backendErr, where string) error {
		if backendErr == "" || wire == "" {
			return nil
		}
		if prev, ok := out[backendErr]; ok && prev != wire {
			return fmt.Errorf("%s: backend error %s is mapped to both %s and %s", where, backendErr, prev, wire)
		}
		out[backendErr] = wire
		return nil
	}
	for wire, targets := range policy.ErrorCodes.WireMappings {
		for _, target := range targets {
			if err := add(wire, target, "platform.protocol.http.response"); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func wireMapped(e wireEntry) bool { return e.BizCode != 0 }

func hasUnmappedWire(wire []wireEntry) bool {
	for _, e := range wire {
		if !wireMapped(e) {
			return true
		}
	}
	return false
}

func renderMarkdown(wire []wireEntry, frontend []frontendEntry, backend []backendEntry) string {
	var b strings.Builder
	b.WriteString("# 错误码\n\n")
	b.WriteString("> 本文件由 `contracts/platform/errors/*.yaml` + `platform/protocol/http/response.yaml` + `platform/i18n/*.yaml` 生成，禁止手改。生成命令：`make gen-errors`。\n\n")
	b.WriteString("**ID**: `platform.errors`\n\n")
	b.WriteString("## 协议可见错误（wire）\n\n")
	b.WriteString("| code | biz_code | status | i18n | message |\n")
	b.WriteString("|---|---|---|---|---|\n")
	for _, e := range wire {
		if !wireMapped(e) {
			continue
		}
		fmt.Fprintf(&b, "| `%s` | %d | %d | `%s` | %s |\n", contractid.ErrorID(e.Module, e.Code), e.BizCode, e.Status, e.I18n, escape(e.Message))
	}
	if hasUnmappedWire(wire) {
		b.WriteString("\n## 未映射的 wire 错误\n\n")
		b.WriteString("以下 wire 错误尚未登记 HTTP 协议码表。\n\n")
		b.WriteString("| code | i18n | message |\n")
		b.WriteString("|---|---|---|\n")
		for _, e := range wire {
			if wireMapped(e) {
				continue
			}
			fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", contractid.ErrorID(e.Module, e.Code), e.I18n, escape(e.Message))
		}
	}
	b.WriteString("\n## 前端错误（frontend）\n\n")
	b.WriteString("以下错误由前端自产生并展示给用户，不进入 HTTP 协议，因此没有 biz_code/status。\n\n")
	b.WriteString("| code | i18n | message |\n")
	b.WriteString("|---|---|---|\n")
	for _, e := range frontend {
		fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", contractid.ErrorID(e.Module, e.Code), e.I18n, escape(e.Message))
	}
	b.WriteString("\n## 仅后端错误（backend）\n\n")
	b.WriteString("以下错误不会直接进入协议响应；边界在 `cap.protocols.http` 的 `maps_from` 或 `platform.protocol.http.response.wire_mappings` 中映射为 wire 错误，并记录内部 code 与 cause。\n\n")
	b.WriteString("| code | log_level | wire | message |\n")
	b.WriteString("|---|---|---|---|\n")
	for _, e := range backend {
		wire := e.Wire
		if wire == "" {
			wire = "—"
		} else {
			wire = "`" + wire + "`"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", contractid.ErrorID(e.Module, e.Code), e.LogLevel, wire, escape(e.Message))
	}
	return b.String()
}

func renderGo(wire []wireEntry, frontend []frontendEntry, backend []backendEntry) string {
	var b strings.Builder
	b.WriteString("// Code generated by gen-errors from contracts/platform/errors/*.yaml and platform/protocol/http/response.yaml; DO NOT EDIT.\n")
	b.WriteString("package generated\n\n")
	b.WriteString("// ErrorClass 区分协议可见错误、前端错误与仅后端错误。\n")
	b.WriteString("type ErrorClass string\n\n")
	b.WriteString("const (\n")
	b.WriteString("\tClassWire     ErrorClass = \"wire\"\n")
	b.WriteString("\tClassFrontend ErrorClass = \"frontend\"\n")
	b.WriteString("\tClassBackend  ErrorClass = \"backend\"\n")
	b.WriteString(")\n\n")
	b.WriteString("// ErrorCode 是错误目录项。\n")
	b.WriteString("type ErrorCode struct {\n")
	b.WriteString("\tClass     ErrorClass\n")
	b.WriteString("\tBizCode   int\n")
	b.WriteString("\tStatus    int\n")
	b.WriteString("\tI18n      string\n")
	b.WriteString("\tMessage   string\n")
	b.WriteString("\tLogLevel  string\n")
	b.WriteString("}\n\n")
	b.WriteString("const (\n")
	for _, e := range wire {
		if !wireMapped(e) {
			continue
		}
		fmt.Fprintf(&b, "\t%s = %q\n", goName(e.Code), contractid.ErrorID(e.Module, e.Code))
	}
	for _, e := range frontend {
		fmt.Fprintf(&b, "\t%s = %q\n", goName(e.Code), contractid.ErrorID(e.Module, e.Code))
	}
	for _, e := range backend {
		fmt.Fprintf(&b, "\t%s = %q\n", goName(e.Code), contractid.ErrorID(e.Module, e.Code))
	}
	b.WriteString(")\n\n")
	b.WriteString("// ErrorCatalog 以 platform.errors.<module>.errors.<CODE> 为键索引完整错误目录。\n")
	b.WriteString("var ErrorCatalog = map[string]ErrorCode{\n")
	for _, e := range wire {
		if !wireMapped(e) {
			continue
		}
		fmt.Fprintf(&b, "\t%s: {Class: ClassWire, BizCode: %d, Status: %d, I18n: %q, Message: %q},\n",
			goName(e.Code), e.BizCode, e.Status, e.I18n, e.Message)
	}
	for _, e := range frontend {
		fmt.Fprintf(&b, "\t%s: {Class: ClassFrontend, I18n: %q, Message: %q},\n",
			goName(e.Code), e.I18n, e.Message)
	}
	for _, e := range backend {
		fmt.Fprintf(&b, "\t%s: {Class: ClassBackend, Message: %q, LogLevel: %q},\n",
			goName(e.Code), e.Message, e.LogLevel)
	}
	b.WriteString("}\n\n")
	wireNames := map[string]string{}
	for _, e := range wire {
		if wireMapped(e) {
			wireNames[contractid.ErrorID(e.Module, e.Code)] = goName(e.Code)
		}
	}
	b.WriteString("// WireMappings 是 backend 错误在 HTTP 边界的转换表；未登记的 backend 走 CommonInternal。\n")
	b.WriteString("var WireMappings = map[string]string{\n")
	for _, e := range backend {
		if e.Wire == "" {
			continue
		}
		name, ok := wireNames[e.Wire]
		if !ok {
			fail(fmt.Errorf("backend error %s maps to %s without a Go constant", contractid.ErrorID(e.Module, e.Code), e.Wire))
		}
		fmt.Fprintf(&b, "\t%s: %s,\n", goName(e.Code), name)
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

func renderTS(wire []wireEntry, frontend []frontendEntry) string {
	var b strings.Builder
	b.WriteString("// Code generated by gen-errors from contracts/platform/errors/*.yaml and platform/protocol/http/response.yaml; DO NOT EDIT.\n\n")
	b.WriteString("export type ApiError = {\n")
	b.WriteString("  code: string\n")
	if hasUnmappedWire(wire) || len(frontend) > 0 {
		b.WriteString("  bizCode?: number\n")
	} else {
		b.WriteString("  bizCode: number\n")
	}
	b.WriteString("  i18n: string\n")
	b.WriteString("  message: string\n")
	b.WriteString("}\n\n")
	b.WriteString("export const apiErrorsByBizCode: Record<number, ApiError> = {\n")
	for _, e := range wire {
		if !wireMapped(e) {
			continue
		}
		fmt.Fprintf(&b, "  %d: { code: %q, bizCode: %d, i18n: %q, message: %q },\n",
			e.BizCode, contractid.ErrorID(e.Module, e.Code), e.BizCode, e.I18n, e.Message)
	}
	b.WriteString("}\n\n")
	b.WriteString("export const apiErrorsByCode: Record<string, ApiError> = {\n")
	for _, e := range wire {
		code := contractid.ErrorID(e.Module, e.Code)
		if wireMapped(e) {
			fmt.Fprintf(&b, "  %q: { code: %q, bizCode: %d, i18n: %q, message: %q },\n", code, code, e.BizCode, e.I18n, e.Message)
		} else {
			fmt.Fprintf(&b, "  %q: { code: %q, i18n: %q, message: %q },\n", code, code, e.I18n, e.Message)
		}
	}
	for _, e := range frontend {
		code := contractid.ErrorID(e.Module, e.Code)
		fmt.Fprintf(&b, "  %q: { code: %q, i18n: %q, message: %q },\n", code, code, e.I18n, e.Message)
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
