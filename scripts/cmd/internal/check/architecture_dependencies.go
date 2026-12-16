// architecture_dependencies.go 校验 platform.architecture 的 dependencies：
// 单向依赖树、源码覆盖、祖先链依赖边界、public 访问与 imports 白名单。
package check

import (
	"bufio"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type archDependency struct {
	ID               string
	Description      string
	Imports          []string
	ForbiddenImports []string
	// AllowedOwners 是自身 + 依赖树上的全部祖先节点 ID；节点只能依赖这些作用域。
	AllowedOwners []string
}

type archGoMod struct {
	Module   string
	Go       string
	Requires map[string]string
}

var webImportRe = regexp.MustCompile(`(?s)(?:import\s+(?:[^'"]*?\s+from\s+)?|export\s+[^'"]*?\s+from\s+|import\s*\(\s*|require\s*\(\s*)['"]([^'"]+)['"]`)
var vueScriptRe = regexp.MustCompile(`(?s)<script[^>]*>(.*?)</script>`)

var webSourceExts = map[string]bool{
	".ts": true, ".tsx": true, ".js": true, ".mjs": true, ".cjs": true, ".jsx": true, ".vue": true,
}

func archLanguageForPath(p string) string {
	if filepath.Ext(p) == ".go" {
		return "go"
	}
	if webSourceExts[filepath.Ext(p)] {
		return "web"
	}
	return ""
}

func validArchImportPattern(p string) bool {
	return p != "" && p == strings.TrimSpace(p) && !strings.ContainsAny(p, " \t\r\n") &&
		!strings.HasPrefix(p, "/") && !strings.Contains(p, "\\")
}

func archPathListHas(paths []string, target string) bool {
	for _, p := range paths {
		if p == target {
			return true
		}
	}
	return false
}

// checkArchDependencyDefs 校验单向依赖树：节点 id 即 tree 的 path ID，children 是允许依赖的下层节点。
func (c *Checker) checkArchDependencyDefs(t *archTree, doc map[string]any) []archDependency {
	rel := t.rel
	seenID := map[string]bool{}
	deps := make([]archDependency, 0)
	var walk func(raw any, ancestors []string)
	walk = func(raw any, ancestors []string) {
		item, _ := asMap(raw)
		if item == nil {
			return
		}
		props, _ := asMap(item["props"])
		if props == nil {
			props = map[string]any{}
		}
		d := archDependency{
			ID:               stringValue(item["id"]),
			Description:      stringValue(props["description"]),
			Imports:          archStringList(props["imports"]),
			ForbiddenImports: archStringList(props["forbidden_imports"]),
		}
		allowed := append([]string{}, ancestors...)
		if d.ID != "" {
			allowed = append(allowed, d.ID)
		}
		d.AllowedOwners = allowed
		where := fmt.Sprintf("%s: dependency %q", rel, d.ID)
		if d.ID == "" {
			where = rel + ": dependencies"
		}
		if d.ID == "" {
			c.rulef("architecture-dependency", "%s: id must not be empty", where)
		}
		if seenID[d.ID] {
			c.rulef("architecture-dependency", "%s: duplicate dependency id", where)
		}
		seenID[d.ID] = true
		if strings.TrimSpace(d.Description) == "" {
			c.rulef("architecture-dependency", "%s: description must not be empty", where)
		}
		tn, ok := t.byPath[d.ID]
		if !ok || d.ID == "" {
			c.rulef("architecture-dependency", "%s: id is not declared in tree", where)
		} else if tn.effectiveIgnored {
			c.rulef("architecture-dependency", "%s: id %s must not be ignored by ignore=git/all", where, d.ID)
		}
		if item["props"] == nil {
			c.rulef("architecture-dependency", "%s: missing required props", where)
		} else {
			if _, ok := props["imports"]; !ok {
				c.rulef("architecture-dependency", "%s: missing required field imports", where)
			}
		}
		for _, p := range d.Imports {
			if !validArchImportPattern(p) {
				c.rulef("architecture-dependency", "%s: invalid imports pattern %q", where, p)
			}
		}
		for _, p := range d.ForbiddenImports {
			if !validArchImportPattern(p) {
				c.rulef("architecture-dependency", "%s: invalid forbidden_imports pattern %q", where, p)
			}
		}
		deps = append(deps, d)
		for _, child := range asList(item["children"]) {
			walk(child, d.AllowedOwners)
		}
	}
	for _, raw := range asList(doc["dependencies"]) {
		walk(raw, nil)
	}

	// 受管源码（Go/Web）必须被某个 dependency.id 覆盖；同一作用域取最长路径作为归属。
	for _, n := range t.ordered {
		if n.Kind != "file" || n.effectiveIgnored || archLanguageForPath(n.Path) == "" {
			continue
		}
		if owner := archOwnerDependency(n.Path, deps); owner == nil {
			c.rulef("architecture-dependency", "%s: source file %s is not covered by any dependency scope", rel, n.Path)
		}
	}
	return deps
}

func archOwnerDependency(p string, deps []archDependency) *archDependency {
	var best *archDependency
	for i := range deps {
		d := &deps[i]
		if !isArchPathWithin(p, d.ID) {
			continue
		}
		if best == nil || len(d.ID) > len(best.ID) {
			best = d
		}
	}
	return best
}

func (c *Checker) archCheckPublic(t *archTree, source, target string, targetIsDir bool, rel string) {
	if targetIsDir {
		if isArchPathWithin(source, target) {
			return
		}
		srcDir := archParent(source)
		common := archLCA(srcDir, target)
		for d := target; d != "" && d != common; d = archParent(d) {
			dn := t.byPath[d]
			if dn != nil && !dn.Public {
				c.rulef("architecture-public", "%s: %s cannot access non-public directory %s", rel, source, d)
				return
			}
		}
		return
	}
	tdir := archParent(target)
	sdir := archParent(source)
	if tdir == sdir {
		return
	}
	tn := t.byPath[target]
	if tn != nil && !tn.Public {
		c.rulef("architecture-public", "%s: %s cannot access non-public file %s", rel, source, target)
		return
	}
	common := archLCA(sdir, tdir)
	for d := tdir; d != "" && d != common; d = archParent(d) {
		dn := t.byPath[d]
		if dn != nil && !dn.Public {
			c.rulef("architecture-public", "%s: %s cannot access non-public directory %s", rel, source, d)
			return
		}
	}
}

func archFirstContaining(paths []string, target string) string {
	for _, p := range paths {
		if isArchPathWithin(target, p) {
			return p
		}
	}
	return ""
}

func (c *Checker) archCheckAllowedDependency(rel string, dep, targetDep *archDependency, source, target string) {
	if archPathInList(dep.AllowedOwners, targetDep.ID) {
		return
	}
	c.rulef("architecture-boundary", "%s: dependency %s (%s) may not depend on dependency %s (%s) via %s; only ancestors in the dependency tree may be depended on", rel, dep.ID, dep.ID, targetDep.ID, targetDep.ID, target)
}

func (c *Checker) archCheckExternalImport(rel, source string, dep *archDependency, spec, language string) {
	for _, pat := range dep.ForbiddenImports {
		if archForbiddenImportMatches(pat, spec) {
			c.rulef("architecture-import", "%s: %s imports %s in dependency %s which is forbidden (matched %s)", rel, source, spec, dep.ID, pat)
			return
		}
	}
	if !archPackageAllowed(dep.Imports, spec, language) {
		c.rulef("architecture-import", "%s: %s imports package %s not allowed by dependency %s; add it to imports", rel, source, spec, dep.ID)
	}
}

// checkArchImports 扫描真实 Go/Web import，执行 public、依赖边界与 imports 白名单校验。
func (c *Checker) checkArchImports(t *archTree, deps []archDependency) {
	rel := t.rel
	if len(deps) == 0 {
		return
	}
	allFiles := make([]string, 0)
	for _, n := range t.ordered {
		if n.Kind == "file" && !n.effectiveIgnored {
			allFiles = append(allFiles, n.Path)
		}
	}
	goMods := c.collectGoMods(allFiles)
	for _, n := range t.ordered {
		if n.Kind != "file" || n.effectiveIgnored {
			continue
		}
		lang := archLanguageForPath(n.Path)
		if lang == "" {
			continue
		}
		dep := archOwnerDependency(n.Path, deps)
		if dep == nil {
			continue
		}
		imports, err := c.archImportsForFile(n.Path, lang)
		if err != nil {
			c.rulef("architecture-import", "%s: %s: parse imports: %v", rel, n.Path, err)
			continue
		}
		for _, spec := range imports {
			if lang == "go" {
				modDir, modInfo, hasMod := goModFor(n.Path, goMods)
				mod := modInfo.Module
				if hasMod && (spec == mod || strings.HasPrefix(spec, mod+"/")) {
					rest := strings.TrimPrefix(strings.TrimPrefix(spec, mod), "/")
					targetDir := modDir
					if rest != "" {
						targetDir = path.Join(modDir, rest)
					}
					tn, ok := t.byPath[targetDir]
					if !ok || tn.Kind != "dir" {
						c.rulef("architecture-boundary", "%s: %s imports internal package %s which is not declared in tree", rel, n.Path, spec)
						continue
					}
					c.archCheckPublic(t, n.Path, targetDir, true, rel)
					targetDep := archOwnerDependency(targetDir, deps)
					if targetDep == nil {
						c.rulef("architecture-boundary", "%s: %s imports internal package %s which is not covered by any dependency target", rel, n.Path, targetDir)
						continue
					}
					c.archCheckAllowedDependency(rel, dep, targetDep, n.Path, targetDir)
					continue
				}
				// 标准库与第三方库统一走外部 import 白名单；std 只放行 Go 标准库。
				c.archCheckExternalImport(rel, n.Path, dep, spec, "go")
				continue
			}
			// web
			if strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") {
				target, ok := c.archResolveWebImport(n.Path, spec)
				if !ok {
					c.rulef("architecture-boundary", "%s: %s cannot resolve relative import %s", rel, n.Path, spec)
					continue
				}
				tn, exists := t.byPath[target]
				if !exists {
					c.rulef("architecture-boundary", "%s: %s relative import %s resolves to %s which is not declared in tree", rel, n.Path, spec, target)
					continue
				}
				c.archCheckPublic(t, n.Path, target, tn.Kind == "dir", rel)
				if archLanguageForPath(target) == "" {
					continue
				}
				targetDep := archOwnerDependency(target, deps)
				if targetDep == nil {
					c.rulef("architecture-boundary", "%s: %s relative import %s resolves to unconstrainted source %s", rel, n.Path, spec, target)
					continue
				}
				c.archCheckAllowedDependency(rel, dep, targetDep, n.Path, target)
				continue
			}
			c.archCheckExternalImport(rel, n.Path, dep, spec, "web")
		}
	}
}

// parseGoMod 解析 go.mod 中的 module、go 指令与全部 require（含 indirect）。
func parseGoMod(file string) (archGoMod, error) {
	f, err := os.Open(file)
	if err != nil {
		return archGoMod{}, err
	}
	defer f.Close()
	mod := archGoMod{Requires: map[string]string{}}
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

func (c *Checker) collectGoMods(allPaths []string) map[string]archGoMod {
	mods := map[string]archGoMod{}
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

func goModFor(file string, mods map[string]archGoMod) (string, archGoMod, bool) {
	for d := path.Dir(file); ; d = path.Dir(d) {
		if mod, ok := mods[path.Join(d, "go.mod")]; ok {
			if d == "." {
				return "", mod, true
			}
			return d, mod, true
		}
		if d == "." || d == "/" || d == "" {
			break
		}
	}
	return "", archGoMod{}, false
}

func isGoStdlib(importPath string) bool {
	first := importPath
	if i := strings.Index(first, "/"); i >= 0 {
		first = first[:i]
	}
	return first != "" && !strings.Contains(first, ".")
}

func archPackageAllowed(packages []string, spec, language string) bool {
	for _, p := range packages {
		if p == "std" {
			// std 是 Go 标准库的聚合别名；需要细粒度约束时改为逐个列出标准库包名，
			// 此时不能再同时声明 std，否则聚合别名会放行未列出的标准库包。
			if language == "go" && isGoStdlib(spec) {
				return true
			}
			continue
		}
		if strings.ContainsAny(p, "*?[") {
			if archMatch(p, spec) {
				return true
			}
			continue
		}
		if p == spec || strings.HasPrefix(spec, p+"/") {
			return true
		}
	}
	return false
}

func archForbiddenImportMatches(pattern, spec string) bool {
	if strings.ContainsAny(pattern, "*?[") {
		return archMatch(pattern, spec)
	}
	return pattern == spec || strings.HasPrefix(spec, pattern+"/")
}

func (c *Checker) archImportsForFile(rel, language string) ([]string, error) {
	full := filepath.Join(c.root, rel)
	if language == "go" {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, full, nil, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(file.Imports))
		for _, spec := range file.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			out = append(out, imp)
		}
		sort.Strings(out)
		return out, nil
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	text := string(raw)
	if filepath.Ext(rel) == ".vue" {
		var joined []string
		for _, m := range vueScriptRe.FindAllStringSubmatch(text, -1) {
			if len(m) > 1 {
				joined = append(joined, m[1])
			}
		}
		text = strings.Join(joined, "\n")
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	mask := jsCodeMask(text)
	for _, m := range webImportRe.FindAllStringSubmatchIndex(text, -1) {
		if len(m) < 4 || m[0] >= len(mask) || !mask[m[0]] {
			continue
		}
		spec := text[m[2]:m[3]]
		if seen[spec] {
			continue
		}
		seen[spec] = true
		out = append(out, spec)
	}
	sort.Strings(out)
	return out, nil
}

// jsCodeMask 标记 JS/TS 文本中属于代码（非注释、非字符串、非模板字面量）的字节位置。
func jsCodeMask(src string) []bool {
	mask := make([]bool, len(src))
	const (
		code = iota
		singleQuote
		doubleQuote
		template
		lineComment
		blockComment
	)
	state := code
	for i := 0; i < len(src); i++ {
		ch := src[i]
		switch state {
		case code:
			if ch == '/' && i+1 < len(src) && src[i+1] == '/' {
				state = lineComment
				i++
				continue
			}
			if ch == '/' && i+1 < len(src) && src[i+1] == '*' {
				state = blockComment
				i++
				continue
			}
			switch ch {
			case '\'':
				state = singleQuote
				continue
			case '"':
				state = doubleQuote
				continue
			case '`':
				state = template
				continue
			}
			mask[i] = true
		case singleQuote, doubleQuote, template:
			quote := byte('\'')
			if state == doubleQuote {
				quote = '"'
			} else if state == template {
				quote = '`'
			}
			if ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				state = code
			}
		case lineComment:
			if ch == '\n' {
				state = code
				mask[i] = true
			}
		case blockComment:
			if ch == '*' && i+1 < len(src) && src[i+1] == '/' {
				state = code
				i++
			}
		}
	}
	return mask
}

func (c *Checker) archResolveWebImport(source, spec string) (string, bool) {
	if i := strings.IndexAny(spec, "?#"); i >= 0 {
		spec = spec[:i]
	}
	base := path.Clean(path.Join(path.Dir(source), spec))
	if base == "." || strings.HasPrefix(base, "../") || base == ".." {
		return "", false
	}
	candidates := []string{base}
	for _, ext := range []string{".ts", ".tsx", ".vue", ".js", ".mjs", ".cjs", ".json", ".css"} {
		candidates = append(candidates, base+ext)
	}
	for _, ext := range []string{".ts", ".tsx", ".vue", ".js", ".mjs", ".cjs"} {
		candidates = append(candidates, path.Join(base, "index"+ext))
	}
	for _, cand := range candidates {
		if info, err := os.Stat(filepath.Join(c.root, cand)); err == nil && !info.IsDir() {
			return cand, true
		}
	}
	return "", false
}
