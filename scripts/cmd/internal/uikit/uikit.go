// Package uikit 从 @webseed/ui-kit 的公开索引导出组件清单，不维护手抄清单。
package uikit

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	// SourceDir 是 ui-kit 源根目录（仓库相对路径）。
	SourceDir = "apps/web/packages/ui-kit/src"

	KindSFC       = "sfc"
	KindGenerated = "generated"
)

// Component 是 ui-kit 公开导出的一个组件；Path 是源文件仓库相对路径。
type Component struct {
	Name  string
	Local string
	Kind  string
	Path  string
}

var (
	reexportRe   = regexp.MustCompile(`export\s*\{([^}]*)\}\s*from\s*['"]([^'"]+)['"]`)
	starExportRe = regexp.MustCompile(`(?m)^\s*export\s+(?:type\s+)?\*`)
	directDeclRe = regexp.MustCompile(`(?m)^\s*export\s+(?:default|const|let|var|function|class)\b`)
	identifierRe = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
	pascalCaseRe = regexp.MustCompile(`^[A-Z][A-Za-z0-9_]*$`)
)

// Discover 读取 ui-kit 的 index.ts 并解析组件公开导出：
// name 是包对外导出的名字，Local 是源模块中的导出名，Path/Kind 由真实源文件推导。
func Discover(root string) (map[string]Component, error) {
	srcDir := filepath.Join(root, filepath.FromSlash(SourceDir))
	indexPath := filepath.Join(srcDir, "index.ts")
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		return nil, fmt.Errorf("read ui-kit index: %w", err)
	}
	source := string(raw)
	if starExportRe.MatchString(source) {
		return nil, fmt.Errorf("ui-kit index must explicitly re-export components; export * is not supported")
	}
	if directDeclRe.MatchString(source) {
		return nil, fmt.Errorf("ui-kit index must re-export components from source modules; direct declarations are not supported")
	}

	components := map[string]Component{}
	for _, block := range reexportRe.FindAllStringSubmatch(source, -1) {
		module := block[2]
		for _, rawSpec := range strings.Split(block[1], ",") {
			spec := strings.TrimSpace(rawSpec)
			if spec == "" {
				continue
			}
			fields := strings.Fields(spec)
			if len(fields) > 0 && fields[0] == "type" {
				continue
			}
			local, name := "", ""
			switch len(fields) {
			case 1:
				local, name = fields[0], fields[0]
			case 3:
				if fields[1] != "as" {
					return nil, fmt.Errorf("ui-kit export specifier %q from %s is invalid", spec, module)
				}
				local, name = fields[0], fields[2]
			default:
				return nil, fmt.Errorf("ui-kit export specifier %q from %s is invalid", spec, module)
			}
			if !identifierRe.MatchString(local) || !identifierRe.MatchString(name) {
				return nil, fmt.Errorf("ui-kit export specifier %q from %s has an invalid identifier", spec, module)
			}
			if !pascalCaseRe.MatchString(name) {
				continue
			}
			if _, exists := components[name]; exists {
				return nil, fmt.Errorf("ui-kit exports duplicate component %s", name)
			}
			file, err := resolveModule(srcDir, module)
			if err != nil {
				return nil, err
			}
			kind, err := componentKind(srcDir, file, local)
			if err != nil {
				return nil, fmt.Errorf("ui-kit export %s from %s: %w", name, module, err)
			}
			rel, err := filepath.Rel(root, file)
			if err != nil {
				return nil, fmt.Errorf("ui-kit export %s: %w", name, err)
			}
			components[name] = Component{
				Name:  name,
				Local: local,
				Kind:  kind,
				Path:  filepath.ToSlash(rel),
			}
		}
	}
	return components, nil
}

func resolveModule(srcDir, spec string) (string, error) {
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") {
		return "", fmt.Errorf("ui-kit export module %q must be a relative path", spec)
	}
	base := filepath.Clean(filepath.Join(srcDir, filepath.FromSlash(spec)))
	rel, err := filepath.Rel(srcDir, base)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("ui-kit export module %q escapes the ui-kit source directory", spec)
	}
	candidates := []string{base}
	if filepath.Ext(base) == "" {
		candidates = nil
		for _, ext := range []string{".ts", ".tsx", ".js", ".mjs"} {
			candidates = append(candidates, base+ext)
		}
		for _, ext := range []string{".ts", ".tsx", ".js"} {
			candidates = append(candidates, filepath.Join(base, "index"+ext))
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("ui-kit export module %q does not resolve to a source file", spec)
}

func componentKind(srcDir, file, local string) (string, error) {
	rel, err := filepath.Rel(srcDir, file)
	if err != nil {
		return "", err
	}
	relSlash := filepath.ToSlash(rel)
	switch strings.ToLower(filepath.Ext(file)) {
	case ".vue":
		if local != "default" {
			return "", fmt.Errorf("SFC exports must use `default as <Component>`")
		}
		return KindSFC, nil
	case ".ts", ".tsx":
		if !strings.HasPrefix(relSlash, "generated/") {
			return "", fmt.Errorf("component source %s must be an SFC or live under src/generated/", relSlash)
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		want := regexp.MustCompile(`(?m)^\s*export\s+(?:const|let|var|function|class)\s+` + regexp.QuoteMeta(local) + `\b`)
		if !want.Match(raw) {
			return "", fmt.Errorf("%s does not export a value named %s", relSlash, local)
		}
		return KindGenerated, nil
	default:
		return "", fmt.Errorf("unsupported component source %s", relSlash)
	}
}

// ImportLine 返回从 fromDir（仓库相对目录）直接导入该组件的 TypeScript import 语句。
// generated 组件沿用仓库约定省略 .ts 扩展名；SFC 保留 .vue。
func (c Component) ImportLine(fromDir string) (string, error) {
	rel, err := filepath.Rel(filepath.FromSlash(fromDir), filepath.FromSlash(c.Path))
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if !strings.HasPrefix(rel, ".") {
		rel = "./" + rel
	}
	if c.Kind == KindSFC {
		return fmt.Sprintf("import %s from '%s'", c.Name, rel), nil
	}
	rel = strings.TrimSuffix(rel, filepath.Ext(rel))
	if c.Local == "" || c.Local == c.Name {
		return fmt.Sprintf("import { %s } from '%s'", c.Name, rel), nil
	}
	return fmt.Sprintf("import { %s as %s } from '%s'", c.Local, c.Name, rel), nil
}

// Names 返回排序后的全部公开组件名，供测试与诊断输出稳定顺序。
func Names(components map[string]Component) []string {
	names := make([]string, 0, len(components))
	for name := range components {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
